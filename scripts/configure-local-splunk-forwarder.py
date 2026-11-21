#!/usr/bin/env python3
"""Commission the supplied UF package against the existing local Atlas API.

--connect selects raw mutual TLS, uses the two existing development identities
for source approval, replaces local Sentinel autostart and starts a user service.
Historical native queues/keys/receipts are retained; raw TLS has no indexer ACK.
"""
import argparse
import base64
import configparser
import datetime
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import secrets
import signal
import ssl
import stat
import subprocess
import time
import urllib.parse
import uuid

ROOT = Path(__file__).resolve().parents[1]
LOCAL = ROOT / '.local'
DIRECTORY = LOCAL / 'splunk-forwarder'
HOME = DIRECTORY / 'package/opt/splunkforwarder'
NODE = Path('/home/maverick/.nvm/versions/node/v24.16.0/bin/node')
GO = Path('/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go')
spec = importlib.util.spec_from_file_location('local_setup', ROOT / 'scripts/configure-local-sentinel.py')
setup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(setup)

def private(path):
    path.mkdir(parents=True, exist_ok=True, mode=0o700)
    info = path.lstat()
    if not stat.S_ISDIR(info.st_mode) or path.resolve() != path or info.st_uid != os.getuid():
        raise RuntimeError('Private owned non-symlink profile directory required')
    path.chmod(0o700)

def publish(path, value, replace=False):
    data = value.encode() if isinstance(value, str) else value
    if path.exists() or path.is_symlink():
        previous = setup.private_read(path, 1 << 20, binary=True)
        if previous == data: return
        if not replace: raise RuntimeError('Retained configuration differs: '+path.name)
    temporary = path.parent / ('.publish-'+str(uuid.uuid4()))
    with open(temporary, 'xb') as target:
        os.chmod(temporary, 0o600);target.write(data);target.flush();os.fsync(target.fileno())
    os.replace(temporary, path)

def command(args, timeout=120, cwd=None):
    env = {**os.environ, 'SPLUNK_HOME': str(HOME), 'SPLUNK_OS_USER': str(os.getuid()),
           'PATH': str(NODE.parent)+':'+str(GO.parent)+':'+os.environ.get('PATH','/usr/bin:/bin'),
           'GOTOOLCHAIN':'local','GOTELEMETRY':'off','GOCACHE':str(ROOT/'.cache/go-build')}
    log = DIRECTORY / 'commissioning.log'
    fd = os.open(log, os.O_WRONLY|os.O_CREAT|os.O_APPEND|os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd,'ab') as output:
        result = subprocess.run([str(a) for a in args], cwd=cwd or ROOT, env=env,
                                stdin=subprocess.DEVNULL, stdout=output, stderr=output, timeout=timeout)
    if result.returncode: raise RuntimeError(Path(args[0]).name+' failed; inspect private commissioning.log (exit '+str(result.returncode)+')')

def prepare(package):
    private(LOCAL);private(DIRECTORY)
    metadata = subprocess.check_output(['dpkg-deb','-f',str(package),'Package','Version','Architecture'],text=True)
    if metadata != 'Package: splunkforwarder\nVersion: 10.6.2.5\nArchitecture: amd64\n':
        raise RuntimeError('The reviewed local package must be splunkforwarder 10.6.2.5 amd64')
    digest = hashlib.sha256(package.read_bytes()).hexdigest()
    if digest != '0853b8e0adfdf626f7a2561859002cdbdbe5222c6375e3a402142cc1534ef922':
        raise RuntimeError('Package hash differs from the reviewed local download')
    if not (HOME/'bin/splunkd').exists():
        private(DIRECTORY/'package');command(['dpkg-deb','-x',package,DIRECTORY/'package'])
    publish(DIRECTORY/'package.json',json.dumps({'package':'splunkforwarder','version':'10.6.2.5','sha256':digest},indent=2)+'\n')
    conf = HOME/'etc/system/local';private(conf)
    launch = HOME/'etc/splunk-launch.conf'
    text = launch.read_text()
    if '\nSPLUNK_OS_USER=' not in text:
        text += '\nSPLUNK_OS_USER='+str(os.getuid())+'\n'
        launch.chmod(0o600);launch.write_text(text)
    certs = ['ca-key.pem','ca.pem','server-key.pem','server.pem','client-key.pem','client.pem','client-combined.pem']
    exists = [(DIRECTORY/name).exists() for name in certs]
    if any(exists) and not all(exists): raise RuntimeError('Incomplete retained TLS profile; do not regenerate keys')
    if not any(exists):
        command(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-keyout',DIRECTORY/'ca-key.pem','-out',DIRECTORY/'ca.pem','-days','90','-subj','/CN=Atlas local forwarder CA','-addext','basicConstraints=critical,CA:TRUE','-addext','keyUsage=critical,keyCertSign,cRLSign'])
        for name,usage in [('server','serverAuth'),('client','clientAuth')]:
            command(['openssl','req','-newkey','rsa:2048','-nodes','-keyout',DIRECTORY/(name+'-key.pem'),'-out',DIRECTORY/(name+'.csr'),'-subj','/CN=atlas-local-forwarder'])
            extensions='basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage='+usage+'\n'
            if name=='server': extensions+='subjectAltName=DNS:localhost,IP:127.0.0.1\n'
            publish(DIRECTORY/(name+'.ext'),extensions)
            command(['openssl','x509','-req','-in',DIRECTORY/(name+'.csr'),'-CA',DIRECTORY/'ca.pem','-CAkey',DIRECTORY/'ca-key.pem','-set_serial','0x'+secrets.token_hex(16),'-out',DIRECTORY/(name+'.pem'),'-days','30','-extfile',DIRECTORY/(name+'.ext')])
        publish(DIRECTORY/'client-combined.pem',(DIRECTORY/'client.pem').read_bytes()+(DIRECTORY/'client-key.pem').read_bytes()+(DIRECTORY/'ca.pem').read_bytes())
    for name in certs:
        (DIRECTORY/name).chmod(0o600);setup.private_read(DIRECTORY/name,65536)
    if not (HOME/'etc/passwd').exists() and not (conf/'user-seed.conf').exists():
        password=secrets.token_urlsafe(36)+'aA1!'
        publish(conf/'user-seed.conf','[user_info]\nUSERNAME = atlas-local-admin\nPASSWORD = '+password+'\n')
        publish(DIRECTORY/'admin-credentials.json',json.dumps({'username':'atlas-local-admin','password':password})+'\n')
    server='[general]\nserverName = atlas-local-forwarder\n[httpServer]\ndisableDefaultPort = true\nmgmtMode = none\n[sslConfig]\nsslRootCAPath = '+str(DIRECTORY/'ca.pem')+'\n'
    if (conf/'server.conf').exists():
        expected=configparser.RawConfigParser();expected.read_string(server)
        retained=configparser.RawConfigParser();retained.read_string(setup.private_read(conf/'server.conf'))
        if any(retained.get(section,key,fallback=None)!=value for section in expected.sections() for key,value in expected.items(section)):
            raise RuntimeError('Retained server identity/security configuration differs')
        # Preserve splunkd-generated passwords and license-pool state.
    else:publish(conf/'server.conf',server)
    publish(conf/'web.conf','[settings]\nstartwebserver = 0\n')
    publish(conf/'telemetry.conf','[general]\nsendLicenseUsage = false\nsendAnonymizedUsage = false\nsendSupportUsage = false\n')
    publish(conf/'outputs.conf','[tcpout]\ndefaultGroup = atlas\nindexAndForward = false\nsendCookedData = false\nsslVerifyServerCert = true\nsslVerifyServerName = true\nforwardedindex.0.whitelist = ^main$\nforwardedindex.1.blacklist = .*\nforwardedindex.2.whitelist = ^main$\n[tcpout:atlas]\nserver = 127.0.0.1:17414\nconnectionsPerTarget = 1\nsendCookedData = false\nuseACK = false\ncompressed = false\nuseSSL = true\nclientCert = '+str(DIRECTORY/'client-combined.pem')+'\nsslVerifyServerCert = true\nsslVerifyServerName = true\nsslCommonNameToCheck = atlas-local-forwarder\nsslVersions = tls1.2,tls1.3\ndropEventsOnQueueFull = -1\nmaxQueueSize = 16MB\n',replace=True)
    publish(conf/'limits.conf','[thruput]\nmaxKBps = 1024\n')
    for name in ['api.log','probe.log']:
        if not (DIRECTORY/name).exists():publish(DIRECTORY/name,'')

def configure_source(api):
    path=DIRECTORY/'state.json'
    native=json.loads(setup.private_read(LOCAL/'sentinel-dev/enrollment.json'))
    base='/api/v1/workspaces/'+native['workspace_id']
    if path.exists():
        state=json.loads(setup.private_read(path))
        if any(state[k]!=native[k] for k in ['workspace_id','asset_id','site']):
            raise RuntimeError('Retained forwarder source scope differs')
        source=api.request(base+'/logs/sources/'+str(uuid.UUID(state['source_id'])))
    else:
        source=api.request(base+'/logs/sources',{'name':'Splunk UF · local host','site':native['site'],'asset_id':native['asset_id'],'source_type':'linux','timezone':'Africa/Tripoli','description':'Splunk Universal Forwarder raw mutual TLS. No Splunk indexer acknowledgement; legacy Sentinel backlog retained separately.'})
        state={k:native[k] for k in ['workspace_id','asset_id','site']};state['source_id']=source['id']
        publish(path,json.dumps(state,indent=2)+'\n')
    if source['site']!=state['site'] or source['asset_id']!=state['asset_id'] or source['source_type']!='linux':
        raise RuntimeError('Forwarder source identity changed')
    if source['state']=='draft':
        reviewer,_=setup.reviewer_api()
        source=reviewer.request(base+'/logs/sources/'+source['id']+'/enable',{'reason':'Development two-account source review for user-selected Splunk UF raw mTLS migration; not independent production qualification'},source['version'])
    if source['state']!='enabled':raise RuntimeError('Forwarder source must be explicitly enabled')
    return state

def inputs(api, follow):
    state=json.loads(setup.private_read(LOCAL/'sentinel-dev/enrollment.json'))
    detail=api.request('/api/v1/workspaces/'+state['workspace_id']+'/sentinel/agents/'+state['agent_id'])
    agent=detail['agent'];cfg=next(c for c in detail['configurations'] if c['revision']==agent['desired_config_revision'])
    managed=json.loads(cfg['configuration_yaml'])
    paths=[str(DIRECTORY/'api.log'),str(DIRECTORY/'probe.log')]
    custody=LOCAL/'log-custody/enabled.json'
    if custody.exists():
        expected=LOCAL/'log-custody/events.log'
        if json.loads(setup.private_read(custody))!={'monitor':str(expected)}:raise RuntimeError('Invalid custody monitor selection')
        for selected in [expected,LOCAL/'log-custody/fixtures/source.log']:
            info=selected.lstat()
            if not stat.S_ISREG(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1:raise RuntimeError('Private custody log required')
            paths.append(str(selected))
    skipped=[]
    for item in managed['logs']['files']:
        if not item['id'].startswith('host-file-'):continue
        p=Path(item['path'])
        if p.is_file() and not p.is_symlink() and os.access(p,os.R_OK):paths.append(str(p))
        else:skipped.append(str(p))
    text='[default]\nindex = main\nhost = '+os.uname().nodename+'\n'
    for path in paths:
        if any(ch in path for ch in '\r\n]'):raise RuntimeError('Invalid monitored file path')
        text+='\n[monitor://'+path+']\ndisabled = false\nindex = main\nsourcetype = atlas_raw\nfollowTail = '+str(int(follow))+'\ncrcSalt = <SOURCE>\n'
    # Explicitly disable every vendor file/script input, including app-specific
    # children which override the broad internal-log monitor. Never use batch
    # inputs: their sinkhole policy deletes files after reading.
    defaults=[HOME/'etc/system/default/inputs.conf',*sorted((HOME/'etc/apps').glob('*/default/inputs.conf'))]
    disabled=set()
    for path in defaults:
        config=configparser.RawConfigParser(strict=False)
        config.read(path)
        disabled.update(section for section in config.sections() if section.startswith(('monitor://','batch://','script://','fschange:')))
    for section in sorted(disabled):text+='\n['+section+']\ndisabled = true\n'
    boundary=DIRECTORY/'input-boundary.json'
    if not boundary.exists():
        publish(boundary,json.dumps({'initial_since_utc':datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%d %H:%M:%S UTC'),'file_initialization':'one-time followTail; existing file history intentionally excluded; interrupted initialization may replay history'},indent=2)+'\n')
    native_ready=(DIRECTORY/'native-journald-activated.json').exists()
    if native_ready:
        checkpoint=HOME/'var/lib/splunk/modinputs/journald/atlas_local.checkpoint'
        if not setup.private_read(checkpoint,65536):
            raise RuntimeError('Retained native journal checkpoint missing; no replay/reset authorized')
    # Use Splunk's packaged modular input. Plain script stdout fragmented
    # journal JSON through raw output in the installed check; keep its cursor
    # and old queue, but never run that superseded script again.
    old_script=HOME/'etc/apps/atlas_forwarder/bin/atlas-journal.sh'
    text+='\n[script://'+str(old_script)+']\ndisabled = true\n'
    text+='\n[journald://atlas_local]\ndisabled = false\nindex = main\nsourcetype = atlas_journal\ninterval = 5\njournalctl-quiet = true\njournalctl-priority = 7\n'
    if not native_ready:text+='journalctl-identifier = atlas-uf-commissioning\n'
    publish(HOME/'etc/system/local/inputs.conf',text,replace=True)
    scope={'monitored_files':paths,'unreadable_or_symlink_files':skipped,'journal':'Splunk packaged journald modular input; vendor checkpoint retained; raw output omits S2S metadata/cursor; '+('readable host journal' if native_ready else 'commissioning identifier only until exact marker verification'),'initial_boundary':json.loads(setup.private_read(boundary))}
    publish(DIRECTORY/'input-scope.json',json.dumps(scope,indent=2)+'\n',replace=True)
    return scope

def restart_atlas():
    processes=setup.local.project_snapshot()
    running=[(pid,p) for pid,p in processes.items() if setup.local.project_process_kind(p)=='api' and setup.local.process_has_listener(pid,setup.local.listening_inodes())]
    if len(running)!=1:raise RuntimeError('Expected one local development API owner')
    api_pid,info=running[0];owner=info['parent'];launcher=processes.get(owner)
    if not launcher or setup.local.project_process_kind(launcher)!='launcher':raise RuntimeError('Unexpected API owner; no process stopped')
    env={os.fsdecode(k):os.fsdecode(v) for e in (Path('/proc')/str(owner)/'environ').read_bytes().split(b'\0') for k,sep,v in [e.partition(b'=')] if sep}
    api_env={os.fsdecode(k):os.fsdecode(v) for e in (Path('/proc')/str(api_pid)/'environ').read_bytes().split(b'\0') for k,sep,v in [e.partition(b'=')] if sep}
    if api_env.get('NOC_MANAGED_PG')!='1':env['NOC_DATABASE_URL']=api_env['NOC_DATABASE_URL']
    env={k:v for k,v in env.items() if not k.startswith('NOC_SENTINEL_')}
    env['NOC_GO']=str(GO);env['PATH']=str(NODE.parent)+':'+str(GO.parent)+':'+env.get('PATH','/usr/bin:/bin')
    setup.local.signal_process(owner,launcher,signal.SIGTERM)
    deadline=time.monotonic()+35
    while setup.local.process_running(owner,launcher['started']):
        if time.monotonic()>deadline:raise RuntimeError('Launcher shutdown incomplete; no duplicate started')
        time.sleep(.2)
    setup.local.wait_local_ports()
    fd=os.open(DIRECTORY/'launcher.log',os.O_WRONLY|os.O_APPEND|os.O_CREAT|os.O_NOFOLLOW,0o600)
    with os.fdopen(fd,'ab') as log:
        child=subprocess.Popen([str(NODE),'scripts/dev.mjs'],cwd=ROOT,env=env,stdin=subprocess.DEVNULL,stdout=log,stderr=log,start_new_session=True)
    deadline=time.monotonic()+390
    api=setup.local.API()
    while time.monotonic()<deadline:
        if child.poll() is not None:raise RuntimeError('Atlas launcher exited; inspect private launcher.log')
        if api.ready():return child.pid
        time.sleep(1)
    raise RuntimeError('Atlas readiness deadline exceeded; retained data preserved')

def listener_binding(state):
    """The one deployment-owned raw TLS binding; shared with status inspection."""
    client=ssl.PEM_cert_to_DER_cert(setup.private_read(DIRECTORY/'client.pem'))
    return {'workspace_id':state['workspace_id'],'source_id':state['source_id'],'network':'tls-raw','address':'127.0.0.1:17414','peer_cidrs':['127.0.0.1/32'],'certificate_sha256':hashlib.sha256(client).hexdigest(),'certificate_file':str(DIRECTORY/'server.pem'),'key_file':str(DIRECTORY/'server-key.pem'),'client_ca_file':str(DIRECTORY/'ca.pem'),'framing':'newline'}

def connect():
    api=setup.local.API()
    if not api.available():raise RuntimeError('Existing local development Atlas required')
    api.login();state=configure_source(api)
    binding=listener_binding(state)
    publish(DIRECTORY/'listeners.json',json.dumps([binding],indent=2)+'\n')
    selection=LOCAL/'collector-selection.json'
    initialization=DIRECTORY/'file-initialization-started.json'
    first=not initialization.exists()
    if first:
        publish(initialization,json.dumps({'started_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'retry_policy':'never apply followTail again; preserve fishbucket and queues'})+'\n')
    scope=inputs(api,first)
    command([GO,'build','-buildvcs=false','-o',DIRECTORY/'noc-api-preflight','./cmd/noc-api'],cwd=ROOT/'backend',timeout=180)
    command([HOME/'bin/splunk','btool','check'])
    publish(selection,json.dumps({'provider':'splunk-universal-forwarder'})+'\n')
    print('Selecting UF and restarting only the local development stack; legacy queue retained.',flush=True)
    launcher=restart_atlas()
    api=setup.local.API();api.login()
    # First startup initializes file positions at the declared cutover boundary.
    unit=Path.home()/'.config/systemd/user/aether-splunk-forwarder.service'
    unit.parent.mkdir(parents=True,exist_ok=True,mode=0o700)
    if unit.parent.is_symlink() or unit.parent.stat().st_uid!=os.getuid():raise RuntimeError('Owned systemd user directory required')
    service='[Unit]\nDescription=Splunk Universal Forwarder to local AETHER ATLAS\nAfter=network.target\n[Service]\nType=forking\nPIDFile='+str(HOME/'var/run/splunk/splunkd.pid')+'\nExecStart='+str(HOME/'bin/splunk')+' start --accept-license --answer-yes --no-prompt\nExecStop='+str(HOME/'bin/splunk')+' stop\nWorkingDirectory='+str(HOME)+'\nEnvironment=SPLUNK_HOME='+str(HOME)+' SPLUNK_OS_USER='+str(os.getuid())+'\nRestart=on-failure\nRestartSec=5\nTimeoutStartSec=90\nTimeoutStopSec=40\nUMask=0077\nNoNewPrivileges=true\nLimitCORE=0\n[Install]\nWantedBy=default.target\n'
    publish(unit,service)
    command(['systemctl','--user','daemon-reload'])
    command(['systemctl','--user','enable','aether-splunk-forwarder.service'])
    command(['systemctl','--user','restart','aether-splunk-forwarder.service'],timeout=120)
    if first:
        time.sleep(10)
        inputs(api,False)
        command(['systemctl','--user','restart','aether-splunk-forwarder.service'],timeout=120)
    activate_native_journal(api,state)
    scope=inputs(api,False)
    verify_delivery(api,state,scope,launcher)
    retire_native_source(api,state)

def activate_native_journal(api,state):
    record=DIRECTORY/'native-journald-activated.json'
    if record.exists():return json.loads(setup.private_read(record))
    marker='ATLAS_UF_NATIVE_JOURNAL_TEST_'+str(uuid.uuid4())
    base='/api/v1/workspaces/'+state['workspace_id']
    deadline=time.monotonic()+180;next_probe=0
    while time.monotonic()<deadline:
        if time.monotonic()>=next_probe:
            command(['/usr/bin/logger','-t','atlas-uf-commissioning',marker])
            next_probe=time.monotonic()+10
        query=urllib.parse.urlencode({'q':'source_id:'+state['source_id']+' AND "'+marker+'"','limit':10})
        result=api.request(base+'/logs/search?'+query)
        for event in result['events']:
            original=api.request(base+'/logs/events/'+event['event_id']+'/original')
            raw=base64.b64decode(original['raw_base64'],validate=True)
            if raw.strip()!=marker.encode():continue
            if hashlib.sha256(raw).hexdigest()!=original['raw_sha256']:raise RuntimeError('Native journal original mismatch')
            proof={'recorded_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'event_id':event['event_id'],'raw_sha256':original['raw_sha256'],'exact_MESSAGE_bytes':True,'native_checkpoint':str(HOME/'var/lib/splunk/modinputs/journald/atlas_local.checkpoint'),'scope_boundary':'Native input broadened from commissioning identifier at this checkpoint; earlier scripted fragments retained as diagnostic history, no gap-free claim'}
            publish(record,json.dumps(proof,indent=2)+'\n')
            inputs(api,False)
            command(['systemctl','--user','restart','aether-splunk-forwarder.service'],timeout=120)
            return proof
        time.sleep(2)
    raise RuntimeError('Native journald input not verified; kept in labelled commissioning-only scope')

def retire_native_source(api,state):
    native=json.loads(setup.private_read(LOCAL/'sentinel-dev/enrollment.json'))
    if any(native[key]!=state[key] for key in ['workspace_id','asset_id','site']):
        raise RuntimeError('Native retirement scope differs; no source disabled')
    base='/api/v1/workspaces/'+state['workspace_id']
    agent=api.request(base+'/sentinel/agents/'+str(uuid.UUID(native['agent_id'])))['agent']
    if agent['asset_id']!=state['asset_id'] or agent['site']!=state['site'] or agent['source_id']==state['source_id']:
        raise RuntimeError('Native agent retirement identity changed')
    path=base+'/logs/sources/'+str(uuid.UUID(agent['source_id']))
    source=api.request(path)
    if source['asset_id']!=state['asset_id'] or source['site']!=state['site']:
        raise RuntimeError('Native retirement identity changed')
    if source['state']=='enabled':
        source=api.request(path+'/disable',{'reason':'User-requested local Sentinel retirement after exact UF delivery verification. Keep identity, encrypted backlog, receipts and historical originals for separate recovery.'},source['version'])
    if source['state']!='disabled':raise RuntimeError('Native source retirement requires review of its current state')
    record={'source_id':source['id'],'state':source['state'],'version':source['version'],'recorded_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'historical_records':'retained; no queue deletion or replay'}
    publish(DIRECTORY/'native-retirement.json',json.dumps(record,indent=2)+'\n',replace=True)
    return record

def verify_delivery(api,state,scope=None,launcher=None):
    command(['systemctl','--user','is-active','--quiet','aether-splunk-forwarder.service'])
    source=api.request('/api/v1/workspaces/'+state['workspace_id']+'/logs/sources/'+state['source_id'])
    if source['state']!='enabled' or source['asset_id']!=state['asset_id'] or source['site']!=state['site']:
        raise RuntimeError('Forwarder source authority changed')
    marker='ATLAS_SPLUNK_UF_CUTOVER_TEST_'+str(uuid.uuid4())
    with open(DIRECTORY/'probe.log','a') as output:output.write(marker+'\n');output.flush();os.fsync(output.fileno())
    deadline=time.monotonic()+300;found=None;base='/api/v1/workspaces/'+state['workspace_id']
    next_probe=time.monotonic()+10
    while time.monotonic()<deadline:
        query=urllib.parse.urlencode({'q':'source_id:'+state['source_id']+' AND "'+marker+'"','limit':10})
        result=api.request(base+'/logs/search?'+query)
        if result['events']:
            event=result['events'][0];original=api.request(base+'/logs/events/'+event['event_id']+'/original')
            raw=base64.b64decode(original['raw_base64'],validate=True)
            if raw!=marker.encode() or hashlib.sha256(raw).hexdigest()!=original['raw_sha256']:raise RuntimeError('Forwarded original mismatch')
            found={'event_id':event['event_id'],'raw_sha256':original['raw_sha256']};break
        if time.monotonic()>=next_probe:
            with open(DIRECTORY/'probe.log','a') as output:output.write(marker+'\n');output.flush();os.fsync(output.fileno())
            next_probe=time.monotonic()+10
        time.sleep(2)
    if not found:raise RuntimeError('UF source not searchable yet; inspect service/private logs; no delivery success claimed')
    report={'recorded_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'provider':'Splunk Universal Forwarder','version':'10.6.2.5','destination':'Atlas raw mutual TLS 127.0.0.1:17414','source_id':state['source_id'],'launcher_pid':launcher,'source_scope':scope,'exact_test_original':found,'delivery_boundary':'raw TLS; no Splunk indexer or per-event application ACK','legacy_sentinel_queue':'retained unchanged for separate recovery','qualification':'local cutover only; no production/fleet/lossless qualification'}
    out=ROOT/'artifacts/verification/splunk-forwarder-cutover-20261121';out.mkdir(parents=True,exist_ok=True)
    (out/'activation.json').write_text(json.dumps(report,indent=2)+'\n')
    print(json.dumps(report),flush=True)

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--package',type=Path)
    mode=parser.add_mutually_exclusive_group()
    mode.add_argument('--connect',action='store_true')
    mode.add_argument('--verify',action='store_true',help='Verify current UF delivery without restarting Atlas')
    args=parser.parse_args();os.umask(0o077)
    if args.verify:
        api=setup.local.API()
        if not api.available():raise RuntimeError('Existing local development Atlas required')
        api.login();state=json.loads(setup.private_read(DIRECTORY/'state.json'))
        scope=json.loads(setup.private_read(DIRECTORY/'input-scope.json')) if (DIRECTORY/'input-scope.json').exists() else None
        verify_delivery(api,state,scope)
    else:
        if not args.package:parser.error('--package is required for preparation/connection')
        prepare(args.package.resolve())
        if args.connect:connect()
        else:print('Private UF package/TLS/configuration prepared; use --connect for the authorized local cutover.')

if __name__=='__main__':main()
