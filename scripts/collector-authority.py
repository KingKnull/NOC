#!/usr/bin/env python3
"""Create managed host challenges and record fresh one-use signed API claims.

No spool execution or local fence release. Failed/uncertain operations retain
the restart fence, original data and claim intent for investigation.
"""
import argparse
from datetime import datetime, timedelta, timezone
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import resource
import signal
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.request
import urllib.parse
import uuid

spec=importlib.util.spec_from_file_location('authority_host',Path(__file__).with_name('collector-host.py'))
host=importlib.util.module_from_spec(spec);spec.loader.exec_module(host)
Error=host.Error


def external(path,limit=65536,secret=False):
    parent=host.capacity.open_directory(path.parent)
    try:
        fd=os.open(path.name,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=parent)
        with os.fdopen(fd,'rb') as stream:
            before=os.fstat(fd)
            if (not host.stat.S_ISREG(before.st_mode) or before.st_nlink!=1 or before.st_mode&0o022
                    or secret and not host.private(before)):
                raise Error('unsafe_authority_input')
            raw=stream.read(limit+1)
            if len(raw)>limit or host.ident(before)!=host.ident(os.fstat(fd)):raise Error('authority_input_changed_or_over_budget')
            return raw
    finally:os.close(parent)


def parse(raw):
    return json.loads(raw,object_pairs_hook=host.unique,parse_constant=lambda _:(_ for _ in ()).throw(Error('nonfinite_authority_field')))


def utc(raw):
    value=datetime.fromisoformat(raw)
    if value.tzinfo is None:raise Error('authority_clock_requires_timezone')
    return value


def observation(guard,name):
    if not re.fullmatch(r'fence-observation-[0-9a-f-]{36}\.json',name):raise Error('invalid_fence_observation_name')
    raw=host.read_at(guard.control.directory,name)
    value=parse(raw);now=datetime.now(timezone.utc)
    if (value.get('format')!='collector-local-fence-observation-v1' or value.get('repair_id')!=guard.fence['repair_id']
            or value.get('fence_nonce')!=guard.nonce or value.get('binding')!=guard.actual
            or value.get('locks')!=guard.control.registry['locks'] or value.get('boot_id')!=host.boot_id()
            or value.get('restart_fenced') is not True or value.get('managed_lease_exclusive') is not True
            or utc(value['observed_at'])>now or now-utc(value['observed_at'])>timedelta(minutes=5)):
        raise Error('current_bound_fence_observation_required')
    return raw


def create_challenge(config,binding,control_root,nonce,operation,binary,binary_digest,observation_name):
    if operation not in ('quarantine','release','backout'):raise Error('unsupported_host_authority_operation')
    with host.CaptureGuard(config,binding,control_root,nonce) as guard:
        if guard.actual['buffer_mode']!='disk':raise Error('disk_configuration_required')
        raw_observation=observation(guard,observation_name)
        binary_fd=host.binary_open(binary,binary_digest)
        try:host.verified_version(binary,binary_fd)
        finally:os.close(binary_fd)
        now=datetime.now(timezone.utc);identifier=str(uuid.uuid4())
        challenge={'format':'collector-host-challenge-v1','id':identifier,'operation':operation,
                   'collector_id':guard.actual['collector_id'],'config_revision':guard.actual['config_revision'],
                   'configuration_sha256':guard.actual['configuration_sha256'],'collector_binary_sha256':binary_digest,
                   'repair_id':guard.fence['repair_id'],'fence_nonce':nonce,
                   'fence_sha256':hashlib.sha256(host.read_at(guard.control.directory,'fence.json')).hexdigest(),
                   'fence_observation_sha256':hashlib.sha256(raw_observation).hexdigest(),
                   'boot_id':host.boot_id(),'locks':guard.control.registry['locks'],
                   'created_at':now.isoformat(),'expires_at':(now+timedelta(minutes=5)).isoformat()}
        name='challenge-'+identifier+'.json'
        guard.evidence({key:value for key,value in guard.actual.items() if key!='buffer_mode'})
        host.publish(guard.control.directory,name,challenge)
        raw=host.read_at(guard.control.directory,name)
        return {'challenge':challenge,'challenge_json':raw.decode('utf8'),'challenge_sha256':hashlib.sha256(raw).hexdigest(),
                'control_file_name':name,'host_execution_status':'not_started','local_fence_release_status':'not_performed'}


def verifier_limits():
    resource.setrlimit(resource.RLIMIT_CORE,(0,0))
    resource.setrlimit(resource.RLIMIT_AS,(2<<30,2<<30))
    resource.setrlimit(resource.RLIMIT_CPU,(10,10))
    resource.setrlimit(resource.RLIMIT_FSIZE,(131072,131072))


def verify_packet(raw,expected,binary,binary_digest,key,key_id):
    if not host.SHA.fullmatch(expected) or hashlib.sha256(raw).hexdigest()!=expected or not host.SHA.fullmatch(key_id):
        raise Error('invalid_authorization_identity')
    key_bytes=external(key,8192)
    descriptor=host.binary_open(binary,binary_digest)
    try:
        with tempfile.TemporaryDirectory(prefix='noc-host-authority-verify-') as temporary:
            folder=Path(temporary);source=folder/'signed.json';public=folder/'public.pem';result=folder/'verified.json'
            for path,content in ((source,raw),(public,key_bytes)):
                fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
                with os.fdopen(fd,'wb') as stream:stream.write(content)
            with tempfile.TemporaryFile() as output:
                child=subprocess.Popen([str(binary),'collector-repair-verify','--input',str(source),'--expected-sha256',expected,
                                        '--key',str(public),'--key-id',key_id,'--output',str(result)],
                                       executable=f'/proc/self/fd/{descriptor}',pass_fds=(descriptor,),
                                       stdin=subprocess.DEVNULL,stdout=output,stderr=output,start_new_session=True,
                                       preexec_fn=verifier_limits,env={'LANG':'C','GOMEMLIMIT':'64MiB'})
                try:child.wait(timeout=12)
                except BaseException:
                    if child.poll() is None:os.killpg(child.pid,signal.SIGKILL)
                    child.wait();raise
                if child.returncode!=0:raise Error('signed_authority_verification_failed')
            verified=parse(external(result))
            if (verified.get('envelope_sha256')!=expected or verified.get('key_id')!=key_id
                    or verified.get('current_authority_claim_required') is not True):raise Error('invalid_authority_verifier_result')
            return verified['source']
    finally:os.close(descriptor)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):raise Error('authority_redirect_forbidden')


def request_claim(origin,ca,session_file,source,raw,digest,nonce):
    parsed=urllib.parse.urlsplit(origin)
    if (parsed.scheme!='https' or not parsed.hostname or parsed.username is not None or parsed.password is not None
            or parsed.path not in ('','/') or parsed.query or parsed.fragment or any(c.isspace() for c in origin)):
        raise Error('independently_configured_https_origin_required')
    credentials=parse(external(session_file,4096,secret=True))
    if (set(credentials)!={'session_cookie','csrf_token'} or any(not isinstance(v,str) or not re.fullmatch('[A-Za-z0-9_-]{32,256}',v) for v in credentials.values())):
        raise Error('invalid_private_authority_session')
    # Default certificate/hostname validation, explicit CA and no proxies or
    # redirects. Session secrets never enter argv, stdout or retained receipts.
    context=ssl.create_default_context(cadata=external(ca,65536).decode('ascii'))
    opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect(),urllib.request.HTTPSHandler(context=context))
    suffix='/collector-repair-backout-claim' if source['operation']=='backout' else '/collector-repair-claim'
    url=origin.rstrip('/')+'/api/v1/workspaces/'+source['binding']['workspace_id']+'/connectors/'+source['binding']['collector_id']+suffix
    body=json.dumps({'signed_json':raw.decode('utf8'),'signed_sha256':digest,'claim_nonce':nonce},separators=(',',':')).encode()
    if len(body)>65536:raise Error('authority_claim_body_budget')
    request=urllib.request.Request(url,data=body,method='POST',headers={'Content-Type':'application/json','Origin':origin.rstrip('/'),
                                     'Cookie':'noc_session='+credentials['session_cookie'],'X-CSRF-Token':credentials['csrf_token'],
                                     'If-Match':str(source['source_version'])})
    deadline=time.monotonic()+10
    with opener.open(request,timeout=10) as response:
        if response.status!=200:raise Error('current_authority_claim_rejected')
        chunks=[];total=0
        while True:
            if time.monotonic()>=deadline:raise Error('authority_claim_response_deadline')
            # read1 performs at most one underlying read, so slow trickles
            # cannot hide indefinitely inside a read-all loop.
            chunk=response.read1(min(4096,65537-total))
            if not chunk:break
            total+=len(chunk)
            if total>65536:raise Error('authority_claim_response_budget')
            chunks.append(chunk)
        result=b''.join(chunks)
    return parse(result)


def api_claim(origin,ca,session_file,source,raw,digest,nonce):
    # A separate bounded worker covers DNS/connect/TLS/header/body stalls;
    # per-socket timeouts alone do not bound a slow-trickling header.
    request={'origin':origin,'ca':str(ca),'session_file':str(session_file),'source':source,
             'signed_json':raw.decode('utf8'),'signed_sha256':digest,'claim_nonce':nonce}
    encoded=json.dumps(request,separators=(',',':')).encode()
    if len(encoded)>262144:raise Error('authority_worker_input_budget')
    with tempfile.TemporaryFile() as input_file,tempfile.TemporaryFile() as output:
        input_file.write(encoded);input_file.seek(0)
        child=subprocess.Popen([sys.executable,str(Path(__file__)),'--http-worker'],stdin=input_file,stdout=output,
                               stderr=subprocess.DEVNULL,start_new_session=True,preexec_fn=verifier_limits,env={'LANG':'C'})
        try:child.wait(timeout=12)
        except BaseException:
            if child.poll() is None:os.killpg(child.pid,signal.SIGKILL)
            child.wait();raise
        if child.returncode!=0:raise Error('current_authority_transport_incomplete')
        output.seek(0);result=output.read(65537)
        if len(result)>65536:raise Error('authority_worker_output_budget')
    return parse(result)


def claim(config,binding,control_root,authorization,digest,verifier,verifier_digest,key,key_id,
          binary,binary_digest,observation_name,origin,ca,session_file,workspace,installation,executor=None):
    raw=external(authorization)
    source=verify_packet(raw,digest,verifier,verifier_digest,key,key_id)
    if (source.get('kind')!='noc.collector-repair-authority-source-v1' or source['binding']['workspace_id']!=workspace
            or source['installation_id']!=installation or source['binding']['collector_id']!=binding['collector']):
        raise Error('independent_installation_workspace_binding_changed')
    challenge=parse(source['challenge_json'])
    if not host.canonical_uuid(challenge['id']) or not host.canonical_uuid(source['id']):raise Error('invalid_authority_id')
    with host.CaptureGuard(config,binding,control_root,challenge['fence_nonce']) as guard:
        guard.authority_envelope=raw
        guard.authority_envelope_sha256=digest
        if guard.actual['buffer_mode']!='disk':raise Error('disk_configuration_required')
        actual={key:value for key,value in guard.actual.items() if key!='buffer_mode'}
        guard.evidence(actual)
        retained=host.read_at(guard.control.directory,'challenge-'+challenge['id']+'.json')
        if (retained.decode('utf8')!=source['challenge_json'] or hashlib.sha256(retained).hexdigest()!=source['challenge_sha256']
                or challenge['locks']!=guard.control.registry['locks'] or challenge['boot_id']!=host.boot_id()
                or challenge['configuration_sha256']!=actual['configuration_sha256'] or challenge['config_revision']!=actual['config_revision']
                or challenge['repair_id']!=guard.fence['repair_id'] or challenge['collector_binary_sha256']!=binary_digest
                or challenge['fence_sha256']!=hashlib.sha256(host.read_at(guard.control.directory,'fence.json')).hexdigest()
                or challenge['fence_observation_sha256']!=hashlib.sha256(observation(guard,observation_name)).hexdigest()
                or datetime.now(timezone.utc)>=utc(source['expires_at'])):
            raise Error('current_local_authority_binding_changed')
        binary_fd=host.binary_open(binary,binary_digest);os.close(binary_fd)
        receipt_name='authorization-claim-'+source['id']+'.json'
        if host.read_json(guard.control.directory,receipt_name) is not None:raise Error('local_authority_already_claimed')
        intent_name='claim-intent-'+source['id']+'.json'
        intent=host.read_json(guard.control.directory,intent_name)
        if intent is None:
            intent={'format':'collector-host-claim-intent-v1','authority_id':source['id'],'signed_sha256':digest,
                    'challenge_sha256':source['challenge_sha256'],'claim_nonce':str(uuid.uuid4()),'boot_id':host.boot_id()}
            host.publish(guard.control.directory,intent_name,intent)
        if (set(intent)!={'format','authority_id','signed_sha256','challenge_sha256','claim_nonce','boot_id'}
                or intent.get('format')!='collector-host-claim-intent-v1' or intent.get('authority_id')!=source['id']
                or intent.get('signed_sha256')!=digest or intent.get('challenge_sha256')!=source['challenge_sha256']
                or intent.get('boot_id')!=host.boot_id() or not host.canonical_uuid(intent.get('claim_nonce'))):
            raise Error('retained_claim_intent_changed')
        # The supported local executor validates exact originals before the
        # network decision, then consumes that decision under these same locks.
        # A saved receipt never authorizes a later execution.
        if executor is not None:executor.prepare(guard,source,intent)
        result=api_claim(origin,ca,session_file,source,raw,digest,intent['claim_nonce'])
        now=datetime.now(timezone.utc)
        expected={'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                  'operation':source['operation'],'challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,
                  'claim_nonce':intent['claim_nonce'],'claimed_by':source['requested_by'],'source_version':source['source_version'],
                  'connector_version':source['source_version']+1,'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
        if (set(result)!=set(expected)|{'claimed_at','valid_until'} or any(result[k]!=v for k,v in expected.items())
                or type(result.get('source_version')) is not int or type(result.get('connector_version')) is not int
                or utc(result['claimed_at'])<utc(source['captured_at'])
                or utc(result['claimed_at'])>now or not now<utc(result['valid_until'])
                or not utc(result['claimed_at'])<utc(result['valid_until'])
                or utc(result['valid_until'])-utc(result['claimed_at'])>timedelta(seconds=30)
                or utc(result['valid_until'])>utc(source['expires_at'])):
            raise Error('fresh_bound_api_claim_required')
        # Start the nonrenewable local deadline when the reply is validated,
        # before durable publication can stall or the wall clock can rewind.
        guard.claim_monotonic_deadline=time.monotonic()+min(30,max(0,(utc(result['valid_until'])-now).total_seconds()))
        guard.evidence(actual)
        receipt={'format':'collector-host-authority-receipt-v1','claim':result,'recorded_at':now.isoformat(),'boot_id':host.boot_id(),
                 'configuration_binding':guard.actual,'fence_nonce':guard.nonce,'host_execution_status':'not_started',
                 'local_fence_release_status':'not_performed','service_recovery_status':'unverified'}
        host.publish(guard.control.directory,receipt_name,receipt)
        if executor is not None:return executor.execute(guard,source,result)
        return receipt


def main(argv=None):
    arguments=sys.argv[1:] if argv is None else argv
    if arguments==['--http-worker']:
        try:
            raw=sys.stdin.buffer.read(262145)
            if len(raw)>262144:raise Error('authority_worker_input_budget')
            request=parse(raw)
            if set(request)!={'origin','ca','session_file','source','signed_json','signed_sha256','claim_nonce'}:raise Error('invalid_authority_worker_input')
            result=request_claim(request['origin'],Path(request['ca']),Path(request['session_file']),request['source'],
                                 request['signed_json'].encode('utf8'),request['signed_sha256'],request['claim_nonce'])
            print(json.dumps(result,separators=(',',':'),ensure_ascii=False));return 0
        except Exception:
            return 2
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation',choices=['challenge','claim'])
    for name in ('collector','revision','configuration-sha256','control-root','config','binary-sha256','fence-observation'):
        parser.add_argument('--'+name,required=True,type=Path if name in ('control-root','config') else str)
    parser.add_argument('--binary',type=Path,default=Path('/usr/bin/telegraf'))
    parser.add_argument('--fence-nonce');parser.add_argument('--purpose',choices=['quarantine','release','backout'])
    for name in ('authorization','verifier','public-key','ca','session-file'):parser.add_argument('--'+name,type=Path)
    for name in ('authorization-sha256','verifier-sha256','key-id','api-origin','workspace','installation'):parser.add_argument('--'+name)
    args=parser.parse_args(arguments)
    binding={'collector':args.collector,'revision':args.revision,'digest':args.configuration_sha256}
    try:
        if args.operation=='challenge':
            if args.fence_nonce is None or args.purpose is None:raise Error('challenge_arguments_required')
            result=create_challenge(args.config,binding,args.control_root,args.fence_nonce,args.purpose,args.binary,args.binary_sha256,args.fence_observation)
        else:
            required=('authorization','authorization_sha256','verifier','verifier_sha256','public_key','key_id','api_origin','ca','session_file','workspace','installation')
            if any(getattr(args,name) is None for name in required):raise Error('claim_arguments_required')
            result=claim(args.config,binding,args.control_root,args.authorization,args.authorization_sha256,args.verifier,args.verifier_sha256,
                         args.public_key,args.key_id,args.binary,args.binary_sha256,args.fence_observation,args.api_origin,args.ca,args.session_file,args.workspace,args.installation)
        print(json.dumps(result,sort_keys=True));return 0
    except Error as error:
        print('Collector authority operation incomplete: '+str(error)+'. Preserve the restart fence, intent and original data.',file=sys.stderr);return 2
    except (OSError,ValueError,TypeError,KeyError,AttributeError,subprocess.SubprocessError):
        print('Collector authority operation incomplete. Preserve the restart fence, intent and original data; review binding, signing trust, clocks and current authority.',file=sys.stderr);return 2


if __name__=='__main__':sys.exit(main())
