#!/usr/bin/env python3
"""Validate the stopped native queue; --apply imports an approved backfill archive.

Old queue bytes, acknowledgements, source enablement and quarantined receipts are
never changed. Raw originals travel only through a private child pipe and the
existing loopback development ingestion API. No plaintext archive is printed.
"""
import argparse
import base64
import datetime
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shlex
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

SPEC=importlib.util.spec_from_file_location('uf',Path(__file__).with_name('configure-local-splunk-forwarder.py'))
uf=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(uf)
DIRECTORY=uf.LOCAL/'log-recovery'

def receipt_id(ws,source,producer):
    raw=bytearray(hashlib.sha256((ws+'\0'+source+'\0'+producer).encode()).digest()[:16])
    raw[6]=(raw[6]&15)|0x50;raw[8]=(raw[8]&63)|0x80
    return str(uuid.UUID(bytes=bytes(raw)))

def retained():
    native=json.loads(uf.setup.private_read(uf.LOCAL/'sentinel-dev/enrollment.json'))
    # Source authority is retained in the queue, not guessed from a display name.
    queue=Path(json.loads(uf.setup.private_read(uf.LOCAL/'sentinel-dev/log-queue-location.json'))['directory'])
    source=json.loads(uf.setup.private_read(queue/'state.json'))['source_id'];uuid.UUID(source)
    process=subprocess.Popen([str(uf.ROOT/'bin/noc-log-archive'),'--queue',str(queue),'--source',source,'--max-events','10000','--emit-originals'],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
    records=[];summary=None;total=0
    try:
        while True:
            line=process.stdout.readline(160000)
            if not line:break
            total+=len(line)
            if len(line)>=160000 or total>256<<20:raise RuntimeError('Retained snapshot exceeds reviewed bound')
            item=json.loads(line)
            if 'snapshot' in item:summary=item['snapshot'];continue
            if summary is not None or len(records)>=10000:raise RuntimeError('Unexpected snapshot continuation')
            event=item['event'];raw=base64.b64decode(event['raw_base64'],validate=True)
            if event['source_id']!=source or hashlib.sha256(raw).hexdigest()!=event['raw_sha256']:raise RuntimeError('Snapshot original mismatch')
            records.append(item)
        if process.wait(timeout=30)!=0:raise RuntimeError('Native snapshot failed; queue retained')
    finally:
        if process.poll() is None:process.terminate();process.wait(timeout=10)
    if not summary or summary['events']!=len(records) or summary['source_id']!=source:raise RuntimeError('Incomplete retained snapshot')
    return native,queue,source,records,summary

def original_receipts(ws,source,ids):
    # Read-only, explicit source/ID census from this local development API owner's
    # existing PostgreSQL. Credentials never appear in arguments or output.
    processes=uf.setup.local.project_snapshot()
    apis=[(pid,p)for pid,p in processes.items()if uf.setup.local.project_process_kind(p)=='api'and uf.setup.local.process_has_listener(pid,uf.setup.local.listening_inodes())]
    if len(apis)!=1:raise RuntimeError('One local API owner required for receipt census')
    env=dict(x.split('=',1)for x in(Path('/proc')/str(apis[0][0])/'environ').read_text().split('\0')if '='in x)
    pg={}
    for part in shlex.split(env['NOC_DATABASE_URL']):
        key,value=part.split('=',1)
        if key not in {'host','port','dbname','user','password','sslmode','sslrootcert'}:raise RuntimeError('Unsupported local database connection format')
        pg['PGDATABASE'if key=='dbname'else'PG'+key.upper()]=value
    safe=[str(uuid.UUID(x))for x in ids];uuid.UUID(ws);uuid.UUID(source)
    sql="BEGIN READ ONLY; SELECT set_config('app.workspace_id','"+ws+"',true); SELECT json_build_object('id',id,'payload',data->>'payload_sha256','metadata',data->>'collector_metadata_sha256','state',data->>'state') FROM log_records WHERE workspace_id='"+ws+"' AND kind='receipt' AND data->>'source_id'='"+source+"' AND id=ANY(ARRAY["+','.join("'"+x+"'::uuid"for x in safe)+"]); ROLLBACK;"
    result=subprocess.run(['psql','-XAtq','-v','ON_ERROR_STOP=1'],input=sql,text=True,capture_output=True,timeout=30,env={**os.environ,**pg,'PGCONNECT_TIMEOUT':'5','PGOPTIONS':'-c default_transaction_read_only=on -c statement_timeout=20000'})
    if result.returncode or len(result.stdout)>8<<20:raise RuntimeError('Read-only original receipt census failed')
    return {r['id']:r for line in result.stdout.splitlines()if line.startswith('{')for r in[json.loads(line)]}

def archive_input(event,old_source):
    producer='retained-native:'+old_source+':'+event['event_id']
    metadata={'input_id':event['input_id'],'input_generation':event['generation'],'observed_timestamp':event['observed_at'],
        'incomplete':event['incomplete'],'incomplete_reason':event.get('reason',''),'collection_mode':'backfill',
        'start_offset':event['start_offset'],'end_offset':event['end_offset'],'journal_cursor':event['checkpoint'].get('cursor',''),'journal_boot_id':event['checkpoint'].get('boot_id','')}
    return {'event_id':producer,'raw_base64':event['raw_base64'],'collector_metadata':metadata}

def token_ingest(state,events):
    raw=json.dumps({'source_id':state['source_id'],'events':events},separators=(',',':')).encode()
    if len(raw)>900000:raise RuntimeError('Archive request exceeds bound')
    request=urllib.request.Request(uf.setup.local.ORIGIN+'/api/v1/logs/ingest/batch',data=raw,headers={'Origin':uf.setup.local.ORIGIN,'Authorization':'Bearer '+state['credential_token'],'Content-Type':'application/json'})
    opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),uf.setup.local.NoRedirect())
    try:
        with opener.open(request,timeout=30)as response:body=response.read(1<<20)
    except urllib.error.HTTPError as error:raise RuntimeError('Archive ingestion refused with HTTP '+str(error.code))from None
    return json.loads(body)

def run(apply=False):
    api=uf.setup.local.API()
    if not api.available()or not api.ready():raise RuntimeError('Ready local development Atlas required')
    api.login();native,queue,old_source,records,summary=retained();ws=native['workspace_id'];base='/api/v1/workspaces/'+ws
    old_ids=[receipt_id(ws,old_source,r['event']['event_id'])for r in records]
    known=original_receipts(ws,old_source,old_ids)
    for item,old_id in zip(records,old_ids):
        old=known.get(old_id)
        if old and(old['payload']!=item['event']['raw_sha256']or old['metadata']!=item['original_metadata_sha256']):
            raise RuntimeError('Known receipt conflicts with retained original/provenance; nothing imported')
    proof={'recorded_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'snapshot':summary,'known_receipts_checked':len(known),'source_scope':{k:native[k]for k in['workspace_id','asset_id','site']},'historical_source_id':old_source,'mode':'validated historical archive; old receipts/queue untouched'}
    if not apply:print(json.dumps(proof));return
    uf.private(DIRECTORY);state_path=DIRECTORY/'state.json'
    if state_path.exists():
        state=json.loads(uf.setup.private_read(state_path))
        if state['snapshot_sha256']!=summary['manifest_sha256']or state['historical_source_id']!=old_source:raise RuntimeError('Retained recovery identity differs')
        source=api.request(base+'/logs/sources/'+state['source_id'])
    else:
        source=api.request(base+'/logs/sources',{'name':'Recovered native archive · local host','site':native['site'],'asset_id':native['asset_id'],'source_type':'linux','timezone':'UTC','description':'Historical archive import from encrypted retired queue; backfill only. Original source '+old_source+'. Exact raw bytes preserved; native provenance remains in retained identity manifest, not forged as new mTLS attestation.'},key=str(uuid.uuid5(uuid.NAMESPACE_URL,'atlas-recovery:'+summary['manifest_sha256'])))
        state={'source_id':source['id'],'credential_token':source['credential_token'],'snapshot_sha256':summary['manifest_sha256'],'historical_source_id':old_source,'workspace_id':ws}
        uf.publish(state_path,json.dumps(state,indent=2)+'\n')
    if source['asset_id']!=native['asset_id']or source['site']!=native['site']:raise RuntimeError('Archive source scope changed')
    if source['state']=='draft':
        reviewer,_=uf.setup.reviewer_api();source=reviewer.request(base+'/logs/sources/'+state['source_id']+'/enable',{'reason':'User-authorized historical recovery; exact queue/known receipt hashes checked; backfill excluded from live detection. Development two-account review only.'},source['version'])
    if source['state']!='enabled':raise RuntimeError('Archive source disabled; no automatic reactivation')
    uf.publish(DIRECTORY/'snapshot-proof.json',json.dumps(proof,indent=2)+'\n',replace=True)
    mappings=[];pending=[];already=0
    for item,old_id in zip(records,old_ids):
        event=item['event'];existing=False
        if old_id in known:
            try:
                original=api.request(base+'/logs/events/'+old_id+'/original')
                if original['raw_sha256']!=event['raw_sha256']or base64.b64decode(original['raw_base64'],validate=True)!=base64.b64decode(event['raw_base64'],validate=True):raise RuntimeError('Existing protected original conflicts')
                existing=True
            except uf.setup.local.APIHTTPError as error:
                if error.status!=404:raise
        if existing:central=old_id;already+=1
        else:
            payload=archive_input(event,old_source);central=receipt_id(ws,state['source_id'],payload['event_id']);pending.append(payload)
        mappings.append({'old_event_id':event['event_id'],'old_receipt_id':old_id,'central_event_id':central,'raw_sha256':event['raw_sha256'],'original_metadata_sha256':item['original_metadata_sha256'],'original_native_provenance':event.get('sentinel'),'action':'already_retained'if existing else'backfill_archive'})
    uf.publish(DIRECTORY/'identity-manifest.json',json.dumps({'proof':proof,'archive_source_id':state['source_id'],'mappings':mappings},indent=2)+'\n',replace=True)
    imported=0
    for offset in range(0,len(pending),32):
        batch=pending[offset:offset+32]
        if len(json.dumps(batch))>850000:raise RuntimeError('Reviewed archive batch exceeds bound')
        for attempt in range(12):
            reply=token_ingest(state,batch)
            if reply.get('accepted')==len(batch):break
            if any(item.get('retryable')is False for item in reply.get('items',[])if item.get('state')not in['accepted','indexed']):raise RuntimeError('Non-retryable archive rejection')
            time.sleep(min(3,attempt+1))
        else:raise RuntimeError('Archive acceptance deadline; original queue retained and import is idempotent')
        imported+=len(batch)
        if offset%256==0:print(json.dumps({'archive_accepted':imported,'remaining':len(pending)-imported}),flush=True)
    verified=0;digest=hashlib.sha256()
    for mapping,item in zip(mappings,records):
        original=api.request(base+'/logs/events/'+mapping['central_event_id']+'/original')
        raw=base64.b64decode(original['raw_base64'],validate=True)
        if raw!=base64.b64decode(item['event']['raw_base64'],validate=True)or original['raw_sha256']!=mapping['raw_sha256']:raise RuntimeError('Central reread differs from retained original')
        digest.update((mapping['central_event_id']+':'+original['raw_sha256']+'\n').encode());verified+=1
        if verified%1000==0:print(json.dumps({'central_originals_verified':verified}),flush=True)
    _,_,_,_,after=retained()
    if after!=summary:raise RuntimeError('Legacy snapshot changed during archive')
    result={**proof,'archive_source_id':state['source_id'],'already_retained':already,'archive_accepted':imported,'central_originals_exact_reread':verified,'central_reread_manifest_sha256':digest.hexdigest(),'legacy_queue_unchanged':True,'indexing':'asynchronous; exact protected-original reread does not claim all projections are indexed','native_quarantine':'retained historical state; archive does not repair original receipt identity'}
    uf.publish(DIRECTORY/'completed.json',json.dumps(result,indent=2)+'\n',replace=True)
    out=uf.ROOT/'artifacts/verification/log-custody-20261121';out.mkdir(parents=True,exist_ok=True);(out/'archive-recovery.json').write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps(result),flush=True)

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--apply',action='store_true');args=parser.parse_args();os.umask(0o077);run(args.apply)
