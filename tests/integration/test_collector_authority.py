"""Real Ed25519 CLI, local kernel locks and an explicit API transport double."""
from datetime import datetime,timedelta,timezone
import fcntl,hashlib,importlib.util,json,os,subprocess,unittest,uuid
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[2]
def module(name,path):
    spec=importlib.util.spec_from_file_location(name,path);result=importlib.util.module_from_spec(spec);spec.loader.exec_module(result);return result
authority=module('collector_authority_test_module',ROOT/'scripts/collector-authority.py')
fixtures=module('collector_authority_host_fixtures',ROOT/'tests/integration/test_collector_host.py')
CLI=Path(os.environ.get('NOC_TEST_COLLECTOR_AUTHORITY_CLI','/tmp/noc-collector-authority-cli'))
def hashed(raw):return hashlib.sha256(raw).hexdigest()
def encoded(value):return json.dumps(value,separators=(',',':')).encode()

@unittest.skipUnless(CLI.is_file(),'Build nocctl and set NOC_TEST_COLLECTOR_AUTHORITY_CLI')
class CollectorAuthority(unittest.TestCase):
    @classmethod
    def setUpClass(cls):fixtures.CollectorHost.setUpClass()
    @classmethod
    def tearDownClass(cls):fixtures.CollectorHost.tearDownClass()
    def setUp(self):
        self.f=fixtures.CollectorHost();self.f.setUp();self.addCleanup(self.f.doCleanups);self.f.disk();f=self.f
        self.root=f.root;self.folder=f.control/f.collector
        report=authority.host.request_fence(f.config,f.binding,f.control,f.repair)
        self.observation=next(self.folder.glob('fence-observation-*.json')).name
        self.challenge=authority.create_challenge(f.config,f.binding,f.control,report['fence_nonce'],'quarantine',f.binary,f.binary_hash,self.observation)
        self.private=self.root/'private.pem';self.public=self.root/'public.pem'
        subprocess.run(['openssl','genpkey','-algorithm','ED25519','-out',str(self.private)],check=True,capture_output=True);self.private.chmod(0o600)
        subprocess.run(['openssl','pkey','-in',str(self.private),'-pubout','-out',str(self.public)],check=True,capture_output=True)
        self.public.chmod(0o644)
        der=subprocess.run(['openssl','pkey','-in',str(self.private),'-pubout','-outform','DER'],check=True,capture_output=True).stdout
        self.assertEqual(der[:12],bytes.fromhex('302a300506032b6570032100'));self.key_id=hashed(der[12:]);self.verifier_hash=hashed(CLI.read_bytes())
        self.workspace='30000000-0000-4000-8000-000000000003';self.installation='40000000-0000-4000-8000-000000000004'
        now=datetime.now(timezone.utc);c=self.challenge['challenge']
        plan={'format':'collector-quarantine-plan-v1','archive_sha256':'a'*64,'manifest_sha256':'b'*64,'configuration_sha256':f.binding['digest'],'local_fence_sha256':c['fence_observation_sha256'],'selection_sha256':'e'*64,'native_record_count':2,'quarantine_record_count':1,'replay_record_count':1,'disposition':'quarantine_selected','custody_reference':'synthetic authority fixture only'}
        binding={'workspace_id':self.workspace,'collector_id':f.collector,'site':'Tripoli','asset_id':f.collector,'source_asset_id':'fixture-host','collector_definition_hash':f.revision,'credential_generation':0,'credential_fingerprint':'a'*64,'monitoring_profile_sha256':'b'*64}
        self.source={'kind':'noc.collector-repair-authority-source-v1','id':str(uuid.uuid4()),'installation_id':self.installation,'database_schema':21,'operation':'quarantine','repair_id':f.repair,'source_version':5,'repair_generation':1,'binding':binding,'binding_sha256':hashed(encoded(binding)),'plan_json':encoded(plan).decode(),'plan_sha256':hashed(encoded(plan)),'challenge_json':self.challenge['challenge_json'],'challenge_sha256':self.challenge['challenge_sha256'],'requested_by':f.collector,'proposer_id':f.collector,'approver_id':self.workspace,'approved_at':(now-timedelta(seconds=30)).isoformat(),'approval_expires_at':(now+timedelta(minutes=30)).isoformat(),'execution_sha256':'','executor_id':'','released_by':'','released_at':'','captured_at':now.isoformat(),'expires_at':c['expires_at']}
        source_file=self.root/'source.json';raw=encoded(self.source);source_file.write_bytes(raw);source_file.chmod(0o600);self.signed=self.root/'signed.json'
        r=subprocess.run([str(CLI),'collector-repair-seal','--input',str(source_file),'--expected-sha256',hashed(raw),'--key',str(self.private),'--output',str(self.signed)],capture_output=True,text=True,timeout=10)
        self.assertEqual(r.returncode,0,r.stderr);self.signed_hash=hashed(self.signed.read_bytes())
        self.session=self.root/'session.json';self.session.write_bytes(encoded({'session_cookie':'A'*64,'csrf_token':'B'*64}));self.session.chmod(0o600)
    def response(self,origin,ca,session,source,raw,digest,nonce):
        self.assertEqual(source,self.source);self.assertEqual(digest,self.signed_hash)
        for name in ('lease.lock','coordination.lock'):
            fd=os.open(self.folder/name,os.O_RDONLY)
            try:
                with self.assertRaises(BlockingIOError):fcntl.flock(fd,fcntl.LOCK_SH|fcntl.LOCK_NB)
            finally:os.close(fd)
        self.assertEqual(json.loads(next(self.folder.glob('claim-intent-*.json')).read_text())['claim_nonce'],nonce)
        now=datetime.now(timezone.utc)
        return {'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],'operation':source['operation'],'challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,'claim_nonce':nonce,'claimed_by':source['requested_by'],'claimed_at':now.isoformat(),'valid_until':(now+timedelta(seconds=30)).isoformat(),'source_version':source['source_version'],'connector_version':source['source_version']+1,'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
    def claim(self):
        f=self.f
        return authority.claim(f.config,f.binding,f.control,self.signed,self.signed_hash,CLI,self.verifier_hash,self.public,self.key_id,f.binary,f.binary_hash,self.observation,'https://noc.example',self.root/'unused-fixture-ca',self.session,self.workspace,self.installation)
    def test_real_signed_verifier_and_locked_claim_record_no_execution(self):
        before=self.f.segment.read_bytes()
        with patch.object(authority,'api_claim',side_effect=self.response) as transport:result=self.claim();self.assertEqual(transport.call_count,1)
        self.assertEqual(result['host_execution_status'],'not_started');self.assertEqual(result['local_fence_release_status'],'not_performed')
        self.assertEqual(self.f.segment.read_bytes(),before);self.assertTrue((self.folder/'fence.json').exists())
        path=next(self.folder.glob('authorization-claim-*'));self.assertEqual(path.stat().st_mode&0o777,0o600);self.assertNotIn('session_cookie',path.read_text())
        with patch.object(authority,'api_claim',side_effect=AssertionError('must not renew')):
            with self.assertRaisesRegex(authority.Error,'already_claimed'):self.claim()
    def test_uncertain_api_result_retains_intent_and_retry_uses_same_nonce(self):
        with patch.object(authority,'api_claim',side_effect=OSError('response lost')):
            with self.assertRaises(OSError):self.claim()
        intent=next(self.folder.glob('claim-intent-*'));raw=intent.read_bytes();self.assertFalse(list(self.folder.glob('authorization-claim-*')))
        with patch.object(authority,'api_claim',side_effect=self.response):self.claim()
        self.assertEqual(intent.read_bytes(),raw)
    def test_replaced_config_observation_or_challenge_cannot_claim(self):
        for path in (self.folder/self.observation,self.folder/self.challenge['control_file_name'],self.f.config):
            original=path.read_bytes();path.write_bytes(original+b' ')
            with self.subTest(path=path),patch.object(authority,'api_claim',side_effect=AssertionError('must not call API')):
                with self.assertRaises(authority.Error):self.claim()
            path.write_bytes(original)
    def test_wrong_key_or_digest_fail_before_api_and_intent(self):
        for field in ('key_id','signed_hash'):
            original=getattr(self,field);setattr(self,field,'f'*64)
            with self.subTest(field=field),patch.object(authority,'api_claim',side_effect=AssertionError('must not call API')):
                with self.assertRaises(authority.Error):self.claim()
            setattr(self,field,original)
        self.assertFalse(list(self.folder.glob('claim-intent-*')))
    def test_expired_foreign_actor_extended_or_released_response_rejected(self):
        for scenario in ('expired','actor','deadline','released'):
            def changed(*args):
                r=self.response(*args)
                if scenario=='expired':r['valid_until']=(datetime.now(timezone.utc)-timedelta(seconds=1)).isoformat()
                elif scenario=='actor':r['claimed_by']=str(uuid.uuid4())
                elif scenario=='deadline':r['valid_until']=(datetime.now(timezone.utc)+timedelta(seconds=60)).isoformat()
                else:r['local_fence_release_status']='released'
                return r
            with self.subTest(scenario=scenario),patch.object(authority,'api_claim',side_effect=changed):
                with self.assertRaisesRegex(authority.Error,'fresh_bound_api_claim_required'):self.claim()
        self.assertFalse(list(self.folder.glob('authorization-claim-*')))
    def test_fence_change_after_api_success_keeps_uncertain_intent(self):
        path=self.folder/'fence.json'
        def changed(*args):
            r=self.response(*args);fence=json.loads(path.read_text());fence['nonce']=str(uuid.uuid4());path.write_bytes(encoded(fence));return r
        with patch.object(authority,'api_claim',side_effect=changed):
            with self.assertRaises(authority.Error):self.claim()
        self.assertTrue(list(self.folder.glob('claim-intent-*')));self.assertFalse(list(self.folder.glob('authorization-claim-*')));self.assertTrue(path.exists())
    def test_headers_origin_and_redirect_guards_precede_network(self):
        for origin in ('http://noc.example','https://user@noc.example','https://noc.example/path','https://noc.example?redirect=x'):
            with self.subTest(origin=origin),self.assertRaises(authority.Error):authority.api_claim(origin,self.root/'missing',self.session,self.source,b'{}','a'*64,str(uuid.uuid4()))
        self.session.write_bytes(encoded({'session_cookie':'A'*32+'\r\nHeader: x','csrf_token':'B'*64}))
        with self.assertRaises(authority.Error):authority.api_claim('https://noc.example',self.root/'missing',self.session,self.source,b'{}','a'*64,str(uuid.uuid4()))
        with self.assertRaises(authority.Error):authority.NoRedirect().redirect_request(None,None,None,None,None,None)
    def test_independent_installation_and_workspace_bindings_required(self):
        for field in ('workspace','installation'):
            original=getattr(self,field);setattr(self,field,str(uuid.uuid4()))
            with self.subTest(field=field),patch.object(authority,'api_claim',side_effect=AssertionError('must not call API')):
                with self.assertRaisesRegex(authority.Error,'independent_installation_workspace'):self.claim()
            setattr(self,field,original)

    def test_stalled_http_worker_is_killed_and_reaped_with_no_fd_leak(self):
        popen=authority.subprocess.Popen;children=[]
        def stalled(*args,**kwargs):
            child=popen(['/usr/bin/sleep','30'],start_new_session=True)
            children.append(child);wait=child.wait;first=True
            def timeout_once(*args,**kwargs):
                nonlocal first
                if first:first=False;raise subprocess.TimeoutExpired('worker',12)
                return wait(*args,**kwargs)
            child.wait=timeout_once
            return child
        before=set(os.listdir('/proc/self/fd'))
        with patch.object(authority.subprocess,'Popen',side_effect=stalled):
            with self.assertRaises(subprocess.TimeoutExpired):authority.api_claim('https://noc.example',self.root/'unused',self.session,self.source,self.signed.read_bytes(),self.signed_hash,str(uuid.uuid4()))
        self.assertEqual(len(children),1);self.assertIsNotNone(children[0].poll());self.assertEqual(set(os.listdir('/proc/self/fd')),before)

if __name__=='__main__':unittest.main()
