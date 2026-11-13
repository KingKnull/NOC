"""Real signature/ELF/locks/rename/SIGKILL; API and gob are explicit doubles."""
import base64
from datetime import datetime, timedelta, timezone
import importlib.util
import json
import os
from pathlib import Path
import signal
import subprocess
import time
import unittest
import uuid
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[2]
def module(name,path):
    spec=importlib.util.spec_from_file_location(name,path)
    value=importlib.util.module_from_spec(spec);spec.loader.exec_module(value);return value
r=module('release_test_module',ROOT/'scripts/collector-release.py')
selected=module('release_selected_fixtures',ROOT/'tests/integration/test_collector_selected.py')
CLI=selected.base.fixtures.CLI

@unittest.skipUnless(CLI.is_file(),'Build current nocctl and set NOC_TEST_COLLECTOR_AUTHORITY_CLI')
class CollectorRelease(unittest.TestCase):
    @classmethod
    def setUpClass(cls):selected.CollectorSelected.setUpClass()
    @classmethod
    def tearDownClass(cls):selected.CollectorSelected.tearDownClass()
    def setUp(self):
        self.b=selected.CollectorSelected();self.b.setUp();self.addCleanup(self.b.doCleanups)
        self.a=self.b.a;self.f=self.b.f;self.folder=self.a.folder
        self.report=self.b.execute();self.quarantine_id=self.a.source['id']
        self.retained=self.b.b.retained();self.originals=self.files(self.retained)
        self.rebuilt=self.files(self.f.spool);self.fence_raw=(self.folder/'fence.json').read_bytes()
        self.fence_inode=r.host.inode((self.folder/'fence.json').stat())
        self.new_source()
    def files(self,path):return {str(p.relative_to(path)):p.read_bytes() for p in path.rglob('*') if p.is_file()}
    def new_source(self):
        a=self.a;f=self.f
        challenge=r.authority.create_challenge(f.config,f.binding,f.control,json.loads(self.fence_raw)['nonce'],
            'release',f.binary,f.binary_hash,a.observation)
        now=datetime.now(timezone.utc)
        a.source.update(id=str(uuid.uuid4()),operation='release',source_version=a.source['source_version']+2,
            execution_sha256=r.q.hashed((self.folder/('quarantine-complete-'+self.quarantine_id+'.json')).read_bytes()),
            executor_id=f.collector,released_by=a.workspace,requested_by=a.workspace,
            released_at=now.isoformat(),captured_at=now.isoformat(),expires_at=challenge['challenge']['expires_at'],
            challenge_json=challenge['challenge_json'],challenge_sha256=challenge['challenge_sha256'])
        self.b.b.sign(json.loads(a.source['plan_json']))
    def response(self,origin,ca,session,source,raw,digest,nonce):
        self.assertEqual(source,self.a.source);self.assertEqual(digest,self.a.signed_hash)
        self.assertEqual(json.loads((self.folder/('claim-intent-'+source['id']+'.json')).read_text())['claim_nonce'],nonce)
        now=datetime.now(timezone.utc)
        return {'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],
            'operation':source['operation'],'challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,
            'claim_nonce':nonce,'claimed_by':source['requested_by'],'claimed_at':now.isoformat(),
            'valid_until':(now+timedelta(seconds=30)).isoformat(),'source_version':source['source_version'],
            'connector_version':source['source_version']+1,'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
    def execute(self,response=None):
        a=self.a;f=self.f
        with patch.object(r.authority,'api_claim',side_effect=response or self.response):
            return r.authority.claim(f.config,f.binding,f.control,a.signed,a.signed_hash,CLI,a.verifier_hash,
                a.public,a.key_id,f.binary,f.binary_hash,a.observation,'https://noc.example',a.root/'unused-ca',
                a.session,a.workspace,a.installation,executor=r.Release(self.quarantine_id,self.b.b.archive,self.b.b.selection))
    def inspect(self):return r.inspect(self.f.config,self.f.binding,self.f.control)
    def abort(self):return r.abort(self.f.config,self.f.binding,self.f.control,self.a.source['id'])
    def preserved(self):
        self.assertEqual(self.files(self.retained),self.originals);self.assertEqual(self.files(self.f.spool),self.rebuilt)
    def blocked(self):
        try:value=r.host.status(self.f.config,self.f.binding,self.f.control)
        except (r.Error,ValueError):return # Unsafe namespace prevents launcher initialization too.
        self.assertTrue(value['restart_fenced'])
    def test_release_permits_real_managed_elf_launch_and_preserves_data(self):
        result=self.execute();self.assertFalse(result['collector_started']);self.assertFalse(result['production_ready'])
        self.assertTrue(result['local_release_commit_observed']);self.preserved()
        self.assertFalse((self.folder/'fence.json').exists())
        saved=self.folder/('released-fence-'+json.loads(self.fence_raw)['nonce']+'.json')
        self.assertEqual(saved.read_bytes(),self.fence_raw);self.assertEqual(r.host.inode(saved.stat()),self.fence_inode)
        before=self.files(self.folder);self.assertEqual(self.inspect()['outcome'],'release_commit_observed')
        self.assertEqual(self.files(self.folder),before)
        process,record,copied=self.f.launch();self.assertEqual(copied.read_bytes(),self.f.config.read_bytes())
        self.assertEqual(record['binary_sha256'],self.f.binary_hash)
    def test_never_released_unfenced_legacy_control_is_not_release_evidence(self):
        legacy=self.a.root/'legacy-control'
        with r.host.Control(legacy,self.f.collector):pass
        with self.assertRaisesRegex(r.Error,'release_commit_not_established'):r.inspect(self.f.config,self.f.binding,legacy)
    def test_report_plan_archive_selection_original_or_rebuilt_change_rejected_before_api(self):
        targets=[self.folder/('quarantine-complete-'+self.quarantine_id+'.json'),self.folder/('quarantine-intent-'+self.quarantine_id+'.json'),
                 self.b.b.archive,self.b.b.selection,next(p for p in self.retained.rglob('*') if p.is_file()),
                 next(p for p in self.f.spool.rglob('*') if p.is_file())]
        for path in targets:
            before=path.read_bytes();path.write_bytes(before+b'bad')
            with self.subTest(path=path),self.assertRaises((r.Error,ValueError)):
                self.execute(lambda *args:self.fail('must not contact API'))
            path.write_bytes(before);self.blocked()
        self.assertFalse((self.folder/('authorization-claim-'+self.a.source['id']+'.json')).exists());self.preserved()
    def crash(self,after):
        actual=r.move;pid=os.fork()
        if pid==0:
            def interrupted(directory,source,target):
                if source=='fence.json':
                    if after:actual(directory,source,target)
                    os.kill(os.getpid(),signal.SIGKILL)
                actual(directory,source,target)
            try:
                with patch.object(r,'move',side_effect=interrupted):self.execute()
            except BaseException:os._exit(3)
            os._exit(4)
        _,status=os.waitpid(pid,0)
        self.assertTrue(os.WIFSIGNALED(status));self.assertEqual(os.WTERMSIG(status),signal.SIGKILL)
        self.assertFalse((self.folder/('release-observed-'+self.a.source['id']+'.json')).exists());self.preserved()
    def test_sigkill_before_commit_remains_blocked_inspection_never_resumes(self):
        self.crash(False);self.blocked();before=self.files(self.folder)
        result=self.inspect();self.assertEqual(result['outcome'],'active_fence_retained');self.assertFalse(result['claim_resumed'])
        self.assertEqual(before,self.files(self.folder))
        with self.assertRaisesRegex(r.Error,'already_claimed'):self.execute()
        result=self.abort();self.assertFalse(result['prior_release_commit_observed']);self.preserved();self.blocked()
    def test_sigkill_after_commit_is_observed_and_abort_restores_exact_block(self):
        self.crash(True);self.assertEqual(self.inspect()['outcome'],'release_commit_observed')
        result=self.abort();self.assertTrue(result['prior_release_commit_observed']);self.assertTrue(result['fence_restored'])
        self.assertEqual((self.folder/'fence.json').read_bytes(),self.fence_raw)
        self.assertEqual(r.host.inode((self.folder/'fence.json').stat()),self.fence_inode);self.preserved();self.blocked()
        before=self.files(self.folder);self.assertEqual(self.abort(),result);self.assertEqual(before,self.files(self.folder))
    def test_interrupted_abort_retry_preserves_uncertain_prior_commit_history(self):
        self.crash(True);actual=r.move;pid=os.fork()
        if pid==0:
            def interrupted(directory,source,target):
                actual(directory,source,target)
                if target=='fence.json':os.kill(os.getpid(),signal.SIGKILL)
            try:
                with patch.object(r,'move',side_effect=interrupted):self.abort()
            except BaseException:os._exit(3)
            os._exit(4)
        _,status=os.waitpid(pid,0);self.assertTrue(os.WIFSIGNALED(status));self.assertEqual(os.WTERMSIG(status),signal.SIGKILL)
        result=self.abort();self.assertIsNone(result['prior_release_commit_observed'])
        self.assertEqual(result['prior_release_commit_status'],'unverified');self.blocked();self.preserved()
    def test_precommit_publication_failure_stays_blocked_and_preserves_claim(self):
        actual=r.host.publish
        def fail(directory,name,value,*args,**kwargs):
            if name=='release-intent.json':raise OSError('intent publication unavailable')
            return actual(directory,name,value,*args,**kwargs)
        with patch.object(r.host,'publish',side_effect=fail),self.assertRaises(OSError):self.execute()
        self.blocked();self.preserved();self.assertTrue((self.folder/('authorization-claim-'+self.a.source['id']+'.json')).exists())
        with self.assertRaisesRegex(r.Error,'already_claimed'):self.execute()
    def test_expired_monotonic_claim_cannot_commit(self):
        actual=r.Release.execute
        def delayed(executor,guard,source,claim):
            guard.claim_monotonic_deadline=time.monotonic()-1;return actual(executor,guard,source,claim)
        with patch.object(r.Release,'execute',delayed),self.assertRaisesRegex(r.Error,'claim_expired'):self.execute()
        self.blocked();self.preserved();self.assertFalse((self.folder/'release-intent.json').exists())
    def test_postcommit_sync_failure_is_committed_uncertainty_not_false_completion(self):
        move=r.move;sync=r.os.fsync;committed=False
        def commit(directory,source,target):
            nonlocal committed
            move(directory,source,target)
            if source=='fence.json':committed=True
        def fail(fd):
            if committed:raise OSError('postcommit sync uncertainty')
            return sync(fd)
        with patch.object(r,'move',side_effect=commit),patch.object(r.os,'fsync',side_effect=fail),self.assertRaises(OSError):self.execute()
        self.assertEqual(self.inspect()['outcome'],'release_commit_observed');self.preserved()
        self.assertFalse((self.folder/('release-observed-'+self.a.source['id']+'.json')).exists())
    def test_postcommit_deadline_expiry_is_reported_without_completion(self):
        actual=r.move
        def delayed(directory,source,target):
            actual(directory,source,target)
            if source=='fence.json':time.sleep(0.15)
        def short(*args):
            value=self.response(*args);value['valid_until']=(datetime.now(timezone.utc)+timedelta(seconds=0.1)).isoformat();return value
        with patch.object(r,'move',side_effect=delayed),self.assertRaisesRegex(r.Error,'commit_observed_deadline_uncertain'):self.execute(short)
        self.assertEqual(self.inspect()['outcome'],'release_commit_observed');self.preserved()
    def test_missing_changed_linked_or_replaced_lineage_cannot_restart(self):
        self.execute()
        for path in [self.folder/'release-protocol.json',self.folder/'release-intent.json',
                     self.folder/('release-ready-'+self.a.source['id']+'.json'),
                     self.folder/('release-authorization-'+self.a.source['id']+'.json'),
                     self.folder/('authorization-claim-'+self.a.source['id']+'.json'),
                     self.folder/('quarantine-complete-'+self.quarantine_id+'.json')]:
            before=path.read_bytes();hidden=path.with_name('held-'+path.name)
            path.rename(hidden)
            with self.subTest(path=path,kind='missing'):self.blocked()
            hidden.rename(path);path.write_bytes(before+b'bad')
            with self.subTest(path=path,kind='changed'):self.blocked()
            path.write_bytes(before);os.link(path,hidden)
            with self.subTest(path=path,kind='hardlinked'):self.blocked()
            hidden.unlink()
        ready=self.folder/('release-ready-'+self.a.source['id']+'.json');old=ready.with_name('replaced-ready')
        ready.rename(old);ready.write_bytes(old.read_bytes());ready.chmod(0o600);self.blocked()
    def test_abort_rejects_identical_bytes_on_substituted_fence_inode(self):
        self.execute();name=self.folder/('released-fence-'+json.loads(self.fence_raw)['nonce']+'.json')
        name.rename(name.with_name('substituted-fence'));name.write_bytes(self.fence_raw);name.chmod(0o600)
        with self.assertRaisesRegex(r.Error,'retained_fence_identity_changed'):self.abort()
        self.blocked();self.preserved();self.assertFalse((self.folder/'fence.json').exists())
    def test_null_and_boolean_release_records_fail_closed_with_matching_hashes(self):
        self.execute();intent_path=self.folder/'release-intent.json';intent_raw=intent_path.read_bytes()
        ready_path=self.folder/('release-ready-'+self.a.source['id']+'.json');ready_raw=ready_path.read_bytes()
        for scenario in ('null_claim','null_source','boolean_version','wrong_namespace'):
            intent=json.loads(intent_raw);ready=json.loads(ready_raw)
            if scenario=='null_claim':ready['claim']=None
            elif scenario=='null_source':ready['source']=None
            elif scenario=='boolean_version':ready['claim']['source_version']=True
            else:ready['binding']['collector_id']=str(uuid.uuid4())
            ready_path.write_bytes(r.q.encoded(ready));intent['ready_sha256']=r.q.hashed(ready_path.read_bytes())
            intent_path.write_bytes(r.q.encoded(intent))
            with self.subTest(scenario=scenario):self.blocked()
            ready_path.write_bytes(ready_raw);intent_path.write_bytes(intent_raw)
        self.assertEqual(self.inspect()['outcome'],'release_commit_observed')
    def test_aborted_claim_requires_fresh_authority_and_retains_previous_records(self):
        self.execute();old=self.a.source['id'];self.abort();self.blocked()
        with self.assertRaisesRegex(r.Error,'already_claimed'):self.execute()
        self.new_source();self.execute();self.preserved()
        self.assertTrue((self.folder/('release-aborted-intent-'+old+'.json')).exists())
        self.assertTrue((self.folder/('authorization-claim-'+old+'.json')).exists())
    def test_new_repair_episode_archives_prior_intent_and_preserves_both_originals(self):
        self.execute();old_id=self.a.source['id'];old_intent=(self.folder/'release-intent.json').read_bytes()
        first_original=self.retained;first_hashes=self.files(first_original)
        a=self.a;f=self.f;q=r.q
        observations=set(self.folder.glob('fence-observation-*.json'));f.repair=str(uuid.uuid4())
        fenced=r.host.request_fence(f.config,f.binding,f.control,f.repair)
        a.observation=next(iter(set(self.folder.glob('fence-observation-*.json'))-observations)).name
        self.fence_raw=(self.folder/'fence.json').read_bytes()
        challenge=r.authority.create_challenge(f.config,f.binding,f.control,fenced['fence_nonce'],'quarantine',f.binary,f.binary_hash,a.observation)
        archive=a.root/'second-capture.tar';selection=a.root/'second-selection.json'
        metric={'name':'fixture','tags':{'noc_config_revision':f.revision},'fields':{'value':1},'timestamp':1794510000123456790}
        with r.host.CaptureGuard(f.config,f.binding,f.control,fenced['fence_nonce']) as guard:
            with patch.object(q.export,'decode',return_value=[metric]):
                q.export.capture(f.config,archive,a.root/'unused-decoder',{k:v for k,v in f.actual.items() if k!='buffer_mode'},'d'*64,managed_guard=guard)
        packet=q.capture_packet(archive,q.hashed(archive.read_bytes()));selection.write_bytes(q.encoded(packet['selection']));selection.chmod(0o600)
        self.b.b.archive=archive;self.b.b.selection=selection
        plan=json.loads(a.source['plan_json']);plan.update(archive_sha256=q.hashed(archive.read_bytes()),manifest_sha256=packet['manifest_sha256'],
            selection_sha256=q.hashed(selection.read_bytes()),local_fence_sha256=challenge['challenge']['fence_observation_sha256'],
            native_record_count=1,quarantine_record_count=1,replay_record_count=0,disposition='quarantine_all')
        now=datetime.now(timezone.utc)
        a.source.update(id=str(uuid.uuid4()),operation='quarantine',repair_id=f.repair,repair_generation=2,
            source_version=a.source['source_version']+2,requested_by=f.collector,execution_sha256='',executor_id='',released_by='',released_at='',
            captured_at=now.isoformat(),expires_at=challenge['challenge']['expires_at'],challenge_json=challenge['challenge_json'],challenge_sha256=challenge['challenge_sha256'])
        self.b.b.sign(plan);self.b.b.run_quarantine(self.response)
        self.quarantine_id=a.source['id'];self.new_source();self.execute()
        self.assertEqual((self.folder/('release-intent-'+old_id+'.json')).read_bytes(),old_intent)
        self.assertEqual(self.files(first_original),first_hashes)
        self.assertEqual(self.inspect()['outcome'],'release_commit_observed')

if __name__=='__main__':unittest.main()
