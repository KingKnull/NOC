#!/usr/bin/env python3
"""Commission one reviewed local custody rule and exercise labelled fixtures only.

No operational original is removed. Only the exact event emitted by this run is
briefly moved to a private backup, then restored in finally. Existing rule states
are preserved. Refuses configured outbound paging transports.
"""
import argparse
import base64
import datetime
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import time
import urllib.parse
import uuid

SPEC=importlib.util.spec_from_file_location('uf',Path(__file__).with_name('configure-local-splunk-forwarder.py'))
uf=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(uf)
D=uf.LOCAL/'log-custody'

def stamp():return datetime.datetime.now(datetime.timezone.utc)
def records():return[json.loads(line)for line in uf.setup.private_read(D/'events.log',64<<20).splitlines()]
def wait_for(check,description,seconds=180):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        result=check()
        if result:return result
        time.sleep(2)
    raise RuntimeError('Deadline: '+description)

def no_outbound(api,base):
    if api.request(base+'/notification_routes')['items']:raise RuntimeError('Review notification routes before running fixture alerts')
    processes=uf.setup.local.project_snapshot();owners=0
    for pid,info in processes.items():
        if uf.setup.local.project_process_kind(info)not in['api','worker']:continue
        env=dict(v.split('=',1)for v in(Path('/proc')/str(pid)/'environ').read_text().split('\0')if '='in v)
        if any(env.get(k)or env.get(k+'_FILE')for k in['NOC_PAGING_URL','NOC_FALLBACK_PAGING_URL']):raise RuntimeError('Outbound paging configured; no fixture alert emitted')
        owners+=1
    if not owners:raise RuntimeError('Could not inspect local transport configuration')

def run():
    os.umask(0o077)
    api=uf.setup.local.API()
    if not api.available()or not api.ready():raise RuntimeError('Ready local development Atlas required')
    api.login();state=json.loads(uf.setup.private_read(uf.DIRECTORY/'state.json'));base='/api/v1/workspaces/'+state['workspace_id']
    no_outbound(api,base)
    def ready():
        rows=records();started=next((r['sequence']for r in reversed(rows)if r['event_type']=='monitor_started'),0)
        stopped=next((r['sequence']for r in reversed(rows)if r['event_type']=='monitor_stopped'),0)
        return started>stopped and subprocess.run(['systemctl','--user','is-active','--quiet','aether-log-custody.service']).returncode==0
    wait_for(ready,'custody monitor ready',300)
    run_id=str(uuid.uuid4());fixture=D/'fixtures/source.log';before=uf.setup.private_read(fixture,binary=True)
    # Exceed UF's initial CRC window so this new tiny fixture is eligible for
    # tailing without changing global monitor behavior or existing checkpoints.
    marker='ATLAS_CUSTODY_SOURCE_FIXTURE_'+run_id+'_'+'fixture_padding_'*24;started=stamp();seq=records()[-1]['sequence']
    def search(query,**extra):
        return api.request(base+'/logs/search?'+urllib.parse.urlencode({'q':'source_id:'+state['source_id']+' AND '+query,'limit':10,**extra}))
    def original(event):
        value=api.request(base+'/logs/events/'+event['event_id']+'/original');raw=base64.b64decode(value['raw_base64'],validate=True)
        if hashlib.sha256(raw).hexdigest()!=value['raw_sha256']:raise RuntimeError('Central original hash mismatch')
        return raw,value['raw_sha256']
    def observed(code,path,after):
        return next((r for r in reversed(records())if r['sequence']>after and r['event_type']==code and r['path']==str(path)),None)
    def write_fixture(raw):
        fd=os.open(fixture,os.O_WRONLY|os.O_TRUNC|os.O_NOFOLLOW)
        with os.fdopen(fd,'wb')as f:f.write(raw);f.flush();os.fsync(f.fileno())
    proof={'run_id':run_id,'recorded_at':started.isoformat(),'scope':'labelled local fixtures; no remote/production or root-proof claim'}
    moved=None;central=None
    try:
        next_probe=0
        def probe():
            nonlocal next_probe
            if time.monotonic()>=next_probe:
                with fixture.open('ab')as f:f.write((marker+'\n').encode());f.flush();os.fsync(f.fileno())
                next_probe=time.monotonic()+10
            return next(iter(search('"'+marker+'"')['events']),None)
        event=wait_for(probe,'UF fixture searchable')
        raw,digest=original(event)
        if raw.strip()!=marker.encode():raise RuntimeError('Unexpected fixture original; no central file touched')
        time.sleep(3)
        if any(r['sequence']>seq and r['path']==str(fixture)for r in records()):raise RuntimeError('Normal fixture append incorrectly flagged')
        write_fixture(b'ATLAS_CUSTODY_SOURCE_FIXTURE truncated\n')
        truncation=wait_for(lambda:observed('source_truncated',fixture,seq),'source truncation observation')
        fixture.unlink()
        missing=wait_for(lambda:observed('source_missing',fixture,truncation['sequence']),'source deletion observation')
        retained,retained_hash=original(event)
        if retained!=raw or retained_hash!=digest:raise RuntimeError('Central original changed after source deletion')
        proof.update(fixture_event_id=event['event_id'],fixture_raw_sha256=digest,normal_append_not_tampering=True,source_truncation_sequence=truncation['sequence'],source_deletion_sequence=missing['sequence'],central_copy_survived_source_deletion=True)
        print(json.dumps({'stage':'source_deletion_survival_verified','fixture_event_id':event['event_id']}),flush=True)
        uf.publish(fixture,before)
        wait_for(lambda:observed('source_reappeared',fixture,missing['sequence']),'source restoration')
        # Historical test first; the new rule remains separate from the 33 drafts.
        query='source_id:'+state['source_id']+' AND "ATLAS_LOG_CUSTODY" AND ('+' OR '.join('"'+c+'"'for c in['central_original_missing','central_original_modified','central_original_unreadable','source_missing','source_truncated','source_prefix_rewritten','source_unreadable','monitor_unavailable','monitor_event_queue_overflow','central_watch_lost'])+')'
        indexed=wait_for(lambda:next(iter(search('("source_truncated" OR "source_missing")',**{'from':started.isoformat()})['events']),None),'forwarded custody event')
        rules=api.request(base+'/logs/rules')['items'];before_rules={r['id']:(r['state'],r['definition_sha256'])for r in rules if r.get('catalogue_id')!='LOCAL-CUSTODY-001'}
        own=[r for r in rules if r.get('catalogue_id')=='LOCAL-CUSTODY-001']
        if len(own)>1:raise RuntimeError('Duplicate custody rules require review')
        if own:
            rule=own[0]
            if rule['definition']['query']!=query or rule['site']!=state['site']:raise RuntimeError('Existing custody rule differs; preserved')
        else:
            definition={'name':'Local log custody observations','description':'Local custody changes; includes explicitly labelled commissioning fixtures. Review rotation, retention and administrator actions before attributing malicious activity.','type':'match','query':query,'group_by':['source_id'],'threshold':1,'window_seconds':120,'interval_seconds':5,'cooldown_seconds':60,'allowed_lateness_seconds':20,'severity':'critical','data_requirements':[],'required_fields':[],'false_positive_notes':'Rotation, retention, permission changes and legitimate administration may explain observations. No attacker or root-proof claim.','create_incident':True}
            rule=api.request(base+'/logs/rules',{'site':state['site'],'catalogue_id':'LOCAL-CUSTODY-001','definition':definition},key=str(uuid.uuid5(uuid.NAMESPACE_URL,'atlas:local-custody:'+state['source_id'])))
        if rule['state']in['draft','testing']:
            observed_at=datetime.datetime.fromisoformat(indexed['timestamp'].replace('Z','+00:00'))
            result=api.request(base+'/logs/rules/'+rule['id']+'/test',{'from':(observed_at-datetime.timedelta(seconds=3)).isoformat(),'to':(observed_at+datetime.timedelta(seconds=5)).isoformat()},rule['version'])
            if result.get('complete')is not True or not result.get('detections'):raise RuntimeError('Historical custody test incomplete or unmatched')
            rule=api.request(base+'/logs/rules/'+rule['id']);reviewer,_=uf.setup.reviewer_api()
            no_outbound(api,base)
            rule=reviewer.request(base+'/logs/rules/'+rule['id']+'/enable',{'reason':'User-authorized local custody protection. Exact UF/central source deletion fixture and complete historical test reviewed. Separate development reviewer account; no production human qualification.'},rule['version'])
        if rule['state']!='enabled':raise RuntimeError('Custody rule is disabled; no automatic override')
        proof['rule_id']=rule['id'];proof['review']='two development identities; no independent human production acceptance'
        print(json.dumps({'stage':'reviewed_custody_rule_enabled','rule_id':rule['id']}),flush=True)
        # Move only this run's explicitly labelled encrypted original, after
        # validating its exact raw identity above. Always restore it in finally.
        config=json.loads(uf.setup.private_read(D/'config.json'));central=Path(config['central_directory'])/(str(uuid.UUID(event['event_id']))+'.log')
        ciphertext=uf.setup.private_read(central,2<<20,binary=True);cipherhash=hashlib.sha256(ciphertext).hexdigest()
        moved=D/'fixtures'/('encrypted-original-'+run_id+'.backup');seq=records()[-1]['sequence']
        os.rename(central,moved)
        central_missing=wait_for(lambda:observed('central_original_missing',central,seq),'central deletion observation')
        os.rename(moved,central);moved=None
        wait_for(lambda:observed('central_original_restored',central,central_missing['sequence']),'exact central restoration')
        if hashlib.sha256(uf.setup.private_read(central,2<<20,binary=True)).hexdigest()!=cipherhash or original(event)!=(raw,digest):raise RuntimeError('Central fixture restoration mismatch')
        proof['central_deletion_sequence']=central_missing['sequence'];proof['central_exact_restoration']=True
        print(json.dumps({'stage':'central_deletion_and_exact_restoration_verified'}),flush=True)
        def detection():
            return next((r for r in api.request(base+'/logs/detections')['items']if r['rule_id']==rule['id']and r.get('incident_id')and r.get('alert_id')),None)
        finding=wait_for(detection,'scheduled rule creates alert and incident',240)
        alert=api.request(base+'/alerts/'+finding['alert_id']);incident=api.request(base+'/incidents/'+finding['incident_id'])
        if alert.get('log_rule_id')!=rule['id']or incident.get('log_rule_id')!=rule['id']:raise RuntimeError('Detection relationship mismatch')
        evidence=api.request(base+'/logs/evidence',{'incident_id':incident['id'],'event_ids':[event['event_id'],*finding['event_ids'][:10]],'reason':'Labelled local source/central custody commissioning fixture; exact central restoration verified','custody_reference':'local-custody:'+run_id})
        bundle=api.request(base+'/logs/evidence/'+evidence['id']+'/download')
        bundle_path=D/'fixtures'/('evidence-'+run_id+'.json');uf.publish(bundle_path,json.dumps(bundle,separators=(',',':'))+'\n')
        result=subprocess.run([str(uf.ROOT/'bin/noc-log-evidence-verify'),'--input',str(bundle_path),'--expected-sha256',evidence['manifest_sha256'],'--integrity-only'],capture_output=True,text=True,timeout=30)
        if result.returncode:raise RuntimeError('Offline evidence integrity verification failed')
        after_rules=api.request(base+'/logs/rules')['items']
        if any(before_rules.get(r['id'])!=(r['state'],r['definition_sha256'])for r in after_rules if r['id']in before_rules):raise RuntimeError('Other rule configuration changed during verification; review concurrent work')
        proof.update(detection_id=finding['id'],alert_id=alert['id'],incident_id=incident['id'],evidence_id=evidence['id'],manifest_sha256=evidence['manifest_sha256'],evidence_verification=json.loads(result.stdout),existing_rule_configurations_preserved=len(before_rules),outbound_paging='unconfigured; no external message sent')
        out=uf.ROOT/'artifacts/verification/log-custody-20261121';out.mkdir(parents=True,exist_ok=True)
        uf.publish(D/'verified.json',json.dumps(proof,indent=2)+'\n',replace=True);(out/'installed-custody.json').write_text(json.dumps(proof,indent=2)+'\n');print(json.dumps(proof),flush=True)
    finally:
        if moved and moved.exists():os.rename(moved,central)
        if not fixture.exists():uf.publish(fixture,before)
        elif uf.setup.private_read(fixture,binary=True)!=before:write_fixture(before)

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--apply',action='store_true');args=parser.parse_args()
    if not args.apply:parser.error('--apply required for labelled fixture operations and reviewed local rule enablement')
    run()
