"""Real Ed25519 CLI, Linux locks/exchange/crash; explicit API/gob doubles."""
from datetime import datetime,timedelta,timezone
import importlib.util
import json
import os
from pathlib import Path
import signal
import time
import unittest
import uuid
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[2]
def module(name,path):
    spec=importlib.util.spec_from_file_location(name,path);result=importlib.util.module_from_spec(spec);spec.loader.exec_module(result);return result
b=module('backout_tests',ROOT/'scripts/collector-backout.py')
selected=module('backout_selected_fixtures',ROOT/'tests/integration/test_collector_selected.py')
CLI=selected.base.fixtures.CLI

@unittest.skipUnless(CLI.is_file(),'Build matching nocctl and set NOC_TEST_COLLECTOR_AUTHORITY_CLI')
class CollectorBackout(unittest.TestCase):
    @classmethod
    def setUpClass(cls):selected.CollectorSelected.setUpClass()
    @classmethod
    def tearDownClass(cls):selected.CollectorSelected.tearDownClass()
    def setUp(self):
        self.s=selected.CollectorSelected();self.s.setUp();self.addCleanup(self.s.doCleanups)
        self.a=self.s.a;self.f=self.s.f;self.folder=self.a.folder
        self.s.execute();self.quarantine_id=self.a.source['id'];self.retained=self.s.b.retained()
        self.original=self.files(self.retained);self.original_inode=b.host.inode(self.retained.stat())
        self.current_inode=b.host.inode(self.f.spool.stat());self.fence=(self.folder/'fence.json').read_bytes()
        # Preserve the ACTUAL current data, not the original selected rebuild.
        plugin=next(self.f.spool.iterdir());segment=next(plugin.iterdir());segment.write_bytes(b'\x01z')
        artifact=plugin/'00000000000000000001.START';artifact.write_bytes(b'unchanged unresolved recovery artifact');artifact.chmod(0o600)
        self.current=self.files(self.f.spool);self.snapshot=self.a.root/'backout-current.json'
        self.plan=b.plan(self.f.config,self.f.binding,self.f.control,json.loads(self.fence)['nonce'],self.quarantine_id,
            self.s.b.archive,self.s.b.selection,self.snapshot,'Full preservation fixture; no duplicate/replay acceptance')
        self.sign()
    def files(self,path):return {str(p.relative_to(path)):p.read_bytes() for p in path.rglob('*') if p.is_file()}
    def sign(self):
        a=self.a;f=self.f
        challenge=b.authority.create_challenge(f.config,f.binding,f.control,self.plan['fence_nonce'],'backout',f.binary,f.binary_hash,a.observation)
        now=datetime.now(timezone.utc)
        a.source.update(id=str(uuid.uuid4()),operation='backout',requested_by=f.collector,proposer_id=f.collector,source_version=a.source['source_version']+2,
            executor_id=f.collector,execution_sha256=self.plan['quarantine_report_sha256'],released_by='',released_at='',
            challenge_json=challenge['challenge_json'],challenge_sha256=challenge['challenge_sha256'],captured_at=now.isoformat(),expires_at=challenge['challenge']['expires_at'])
        self.s.b.sign(self.plan)
    def response(self,origin,ca,session,source,raw,digest,nonce):
        self.assertEqual(source,self.a.source);self.assertEqual(digest,self.a.signed_hash)
        now=datetime.now(timezone.utc)
        return {'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],'operation':'backout',
                'challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,'claim_nonce':nonce,'claimed_by':source['requested_by'],
                'claimed_at':now.isoformat(),'valid_until':(now+timedelta(seconds=30)).isoformat(),'source_version':source['source_version'],
                'connector_version':source['source_version']+1,'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
    def execute(self,response=None):
        a=self.a;f=self.f
        with b.Backout(self.s.b.archive,self.s.b.selection,self.snapshot,getattr(self,'retry_evidence',None)) as executor,patch.object(b.authority,'api_claim',side_effect=response or self.response):
            return b.authority.claim(f.config,f.binding,f.control,a.signed,a.signed_hash,CLI,a.verifier_hash,a.public,a.key_id,
                f.binary,f.binary_hash,a.observation,'https://noc.example',a.root/'unused-ca',a.session,a.workspace,a.installation,executor=executor)
    def inspect(self):return b.inspect(self.f.config,self.f.binding,self.f.control,self.a.source['id'],self.s.b.archive,self.s.b.selection)
    def preserved(self,restored):
        self.assertEqual(self.files(self.f.spool),self.original if restored else self.current)
        self.assertEqual(self.files(self.retained),self.current if restored else self.original)
        self.assertEqual((self.folder/'fence.json').read_bytes(),self.fence)
        self.assertTrue(b.host.status(self.f.config,self.f.binding,self.f.control)['restart_fenced'])
    def test_exact_original_restoration_preserves_changed_current_artifacts_and_both_inodes(self):
        result=self.execute();self.assertEqual(result['host_execution_status'],'backout_committed');self.preserved(True)
        self.assertEqual(b.host.inode(self.f.spool.stat()),self.original_inode);self.assertEqual(b.host.inode(self.retained.stat()),self.current_inode)
        self.assertEqual(result['duplicate_delivery_status'],'unverified');self.assertEqual(result['local_fence_release_status'],'not_performed')
        before=self.files(self.folder);self.assertEqual(self.inspect()['outcome'],'backout_commit_observed');self.assertEqual(before,self.files(self.folder))
        with self.assertRaisesRegex(b.Error,'already_claimed'):self.execute()
    def test_current_or_original_or_archive_snapshot_report_changes_reject_before_api(self):
        targets=[next(p for p in self.f.spool.rglob('*') if p.is_file()),next(p for p in self.retained.rglob('*') if p.is_file()),
                 self.s.b.archive,self.s.b.selection,self.snapshot,self.folder/('quarantine-complete-'+self.quarantine_id+'.json')]
        for path in targets:
            original=path.read_bytes();path.write_bytes(original+b'bad')
            with self.subTest(path=path),self.assertRaises((b.Error,ValueError)):
                self.execute(lambda *args:self.fail('must not contact API'))
            path.write_bytes(original);self.preserved(False)
        self.assertFalse((self.folder/('authorization-claim-'+self.a.source['id']+'.json')).exists())
    def test_snapshot_output_cannot_mutate_either_spool_or_control_namespace(self):
        for output in [self.f.spool/'plan.json',self.retained/'plan.json',self.folder/'plan.json']:
            with self.subTest(output=output),self.assertRaisesRegex(b.Error,'artifact_output_inside_managed_state'):
                b.plan(self.f.config,self.f.binding,self.f.control,self.plan['fence_nonce'],self.quarantine_id,self.s.b.archive,self.s.b.selection,output,'read-only snapshot')
            self.assertFalse(output.exists());self.preserved(False)
    def test_unsafe_current_files_never_get_accepted_as_preservation_snapshot(self):
        plugin=next(self.f.spool.iterdir());file=next(plugin.iterdir());other=self.a.root/'held'
        for kind in ('hardlink','symlink','directory','public'):
            if kind=='hardlink':os.link(file,other)
            elif kind=='symlink':(plugin/'unsafe').symlink_to(file)
            elif kind=='directory':(plugin/'unsafe').mkdir()
            else:file.chmod(0o644)
            with self.subTest(kind=kind),self.assertRaises((b.Error,OSError)):b.current_tree(self.f.spool)
            if kind=='hardlink':other.unlink()
            elif kind=='symlink':(plugin/'unsafe').unlink()
            elif kind=='directory':(plugin/'unsafe').rmdir()
            else:file.chmod(0o600)
    def crash(self,after):
        actual=b.q.exchange;pid=os.fork()
        if pid==0:
            def interrupted(*args):
                if after:actual(*args)
                os.kill(os.getpid(),signal.SIGKILL)
            try:
                with patch.object(b.q,'exchange',side_effect=interrupted):self.execute()
            except BaseException:os._exit(3)
            os._exit(4)
        _,status=os.waitpid(pid,0);self.assertTrue(os.WIFSIGNALED(status));self.assertEqual(os.WTERMSIG(status),signal.SIGKILL)
        self.assertFalse((self.folder/('backout-complete-'+self.a.source['id']+'.json')).exists())
    def test_sigkill_before_exchange_preserves_current_and_never_resumes_saved_claim(self):
        self.crash(False);self.preserved(False);before=self.files(self.folder)
        result=self.inspect();self.assertEqual(result['outcome'],'backout_not_observed');self.assertFalse(result['claim_resumed'])
        self.assertEqual(before,self.files(self.folder));self.assertFalse(result['production_ready'])
    def test_sigkill_after_exchange_keeps_both_spools_and_observes_backout(self):
        self.crash(True);self.preserved(True);self.assertEqual(self.inspect()['outcome'],'backout_commit_observed')
    def test_current_change_during_claim_consumes_authority_without_exchange(self):
        def response(*args):
            value=self.response(*args);next(p for p in self.f.spool.rglob('*') if p.is_file()).write_bytes(b'\x01q');return value
        with self.assertRaises(b.Error):self.execute(response)
        self.assertEqual(b.host.inode(self.f.spool.stat()),self.current_inode);self.assertEqual(self.files(self.retained),self.original)
        self.assertTrue((self.folder/('authorization-claim-'+self.a.source['id']+'.json')).exists())
    def test_expired_monotonic_deadline_does_not_exchange(self):
        actual=b.Backout.execute
        def delayed(executor,guard,source,claim):
            guard.claim_monotonic_deadline=time.monotonic()-1;return actual(executor,guard,source,claim)
        with patch.object(b.Backout,'execute',delayed),self.assertRaisesRegex(b.Error,'claim_expired'):self.execute()
        self.preserved(False)
    def test_failed_precommit_intent_publication_preserves_both_spools(self):
        actual=b.host.publish
        def fail(directory,name,value,*args,**kwargs):
            if name.startswith('backout-intent-'):raise OSError('intent publication failed')
            return actual(directory,name,value,*args,**kwargs)
        with patch.object(b.host,'publish',side_effect=fail),self.assertRaises(OSError):self.execute()
        self.preserved(False);self.assertFalse(list(self.folder.glob('backout-complete-*')))
    def test_corrupt_missing_or_linked_control_evidence_cannot_certify_backout(self):
        self.execute()
        paths=[self.folder/('backout-intent-'+self.a.source['id']+'.json'),self.folder/('backout-current-'+self.a.source['id']+'.json'),
               self.folder/('backout-authorization-'+self.a.source['id']+'.json'),self.folder/('authorization-claim-'+self.a.source['id']+'.json'),
               self.folder/('backout-fence-'+self.quarantine_id+'.json')]
        for path in paths:
            raw=path.read_bytes();held=path.with_name('held-'+path.name);path.rename(held)
            with self.subTest(path=path,kind='missing'),self.assertRaises((b.Error,OSError)):self.inspect()
            held.rename(path);os.link(path,held)
            with self.subTest(path=path,kind='linked'),self.assertRaises(b.Error):self.inspect()
            held.unlink();path.write_bytes(raw+b'corrupt')
            with self.subTest(path=path,kind='corrupt'),self.assertRaises((b.Error,ValueError)):self.inspect()
            path.write_bytes(raw)
    def test_postcommit_deadline_uncertainty_cannot_issue_completion(self):
        actual=b.q.exchange
        def delayed(*args):actual(*args);time.sleep(0.15)
        def short(*args):
            value=self.response(*args);value['valid_until']=(datetime.now(timezone.utc)+timedelta(seconds=0.1)).isoformat();return value
        with patch.object(b.q,'exchange',side_effect=delayed),self.assertRaisesRegex(b.Error,'commit_observed_deadline_uncertain'):self.execute(short)
        self.preserved(True);self.assertEqual(self.inspect()['outcome'],'backout_commit_observed')
    def test_postexchange_sync_failure_has_no_false_completion(self):
        actual=b.q.exchange;sync=b.os.fsync;committed=False
        def exchange(*args):
            nonlocal committed
            actual(*args);committed=True
        def fail(fd):
            if committed:raise OSError('postcommit durability uncertainty')
            return sync(fd)
        with patch.object(b.q,'exchange',side_effect=exchange),patch.object(b.os,'fsync',side_effect=fail),self.assertRaises(OSError):self.execute()
        self.preserved(True);self.assertEqual(self.inspect()['outcome'],'backout_commit_observed')
    def test_changed_retained_current_or_original_fails_postbackout_inspection(self):
        self.execute()
        for path in [next(p for p in self.f.spool.rglob('*') if p.is_file()),next(p for p in self.retained.rglob('*') if p.is_file())]:
            before=path.read_bytes();path.write_bytes(before+b'changed')
            with self.subTest(path=path),self.assertRaises(b.Error):self.inspect()
            path.write_bytes(before)
    def test_old_release_executor_cannot_release_a_backout_attempt(self):
        self.crash(False)
        # The old operation's original and exact rebuilt data may otherwise
        # still look releasable. Its durable backout block takes precedence.
        with b.host.CaptureGuard(self.f.config,self.f.binding,self.f.control,self.plan['fence_nonce']) as guard:
            with self.assertRaisesRegex(b.Error,'superseded_by_backout'):
                b.r.Release(self.quarantine_id,self.s.b.archive,self.s.b.selection).prepare(guard,{'operation':'release'}, {})


    def interrupted_for_retry(self,point='exchange'):
        def short(*args):
            value=self.response(*args);value['valid_until']=(datetime.now(timezone.utc)+timedelta(seconds=0.1)).isoformat();return value
        if point=='exchange':
            with patch.object(b.q,'exchange',side_effect=OSError('preexchange interruption')):
                with self.assertRaises((OSError,b.Error)):self.execute(short)
        else:
            with patch.object(b.r,'raw_publish',side_effect=OSError('preintent interruption')):
                with self.assertRaises(OSError):self.execute(short)
        time.sleep(0.12);self.preserved(False)
        self.prior_id=self.a.source['id'];self.prior_signed=self.a.signed.read_bytes()
        self.proof_path=self.a.root/'retry-evidence.json'
        return b.retry_proof(self.f.config,self.f.binding,self.f.control,self.a.signed,self.snapshot,
                            self.s.b.archive,self.s.b.selection,self.proof_path)
    def sign_retry(self,proof):
        self.retry_evidence=self.proof_path
        now=datetime.now(timezone.utc)
        review={'format':'collector-backout-retry-review-v1','authority_id':proof['authority_id'],'repair_id':proof['repair_id'],
                'plan_sha256':proof['plan_sha256'],'claim_nonce':proof['claim_nonce'],'prior_claim_sha256':proof['prior_claim_sha256'],
                'signed_sha256':proof['signed_sha256'],'evidence_json':self.proof_path.read_text(),
                'evidence_sha256':b.q.hashed(self.proof_path.read_bytes()),'reviewed_by':self.a.workspace,'reviewed_at':now.isoformat(),
                'reviewed_connector_version':self.a.source['source_version']+2,
                'verification_status':'operator_report_only','decision_authority':'fresh_backout_capture_only'}
        self.a.source['backout_retry']=review
        self.a.source['source_version']+=1
        self.sign()
    def test_reviewed_retry_after_preexchange_failure_uses_fresh_claim_and_preserves_initial_block(self):
        proof=self.interrupted_for_retry();root=self.folder/('backout-fence-'+self.quarantine_id+'.json');block=root.read_bytes()
        old_receipt=(self.folder/('authorization-claim-'+self.prior_id+'.json')).read_bytes()
        self.sign_retry(proof);result=self.execute()
        self.assertEqual(result['host_execution_status'],'backout_committed');self.preserved(True)
        self.assertEqual(root.read_bytes(),block)
        self.assertEqual((self.folder/('authorization-claim-'+self.prior_id+'.json')).read_bytes(),old_receipt)
        self.assertEqual(self.inspect()['outcome'],'backout_commit_observed')
        with self.assertRaisesRegex(b.Error,'already_claimed'):self.execute()
    def test_reviewed_retry_recovers_claim_consumed_before_any_backout_intent(self):
        proof=self.interrupted_for_retry('preintent')
        self.assertFalse((self.folder/('backout-intent-'+self.prior_id+'.json')).exists())
        self.sign_retry(proof);self.execute();self.preserved(True)
        self.assertEqual(self.inspect()['outcome'],'backout_commit_observed')
    def test_retry_proof_never_qualifies_committed_backout_or_live_claim(self):
        self.execute()
        with self.assertRaisesRegex(b.Error,'expired_backout_claim'):
            b.retry_proof(self.f.config,self.f.binding,self.f.control,self.a.signed,self.snapshot,self.s.b.archive,self.s.b.selection,self.a.root/'too-soon.json')
        # Expire only the local observation clock: no old claim is executed.
        future=(datetime.now(timezone.utc)+timedelta(seconds=31)).isoformat()
        with patch.object(b.host,'stamp',return_value=future),self.assertRaisesRegex(b.Error,'uncommitted_current_layout'):
            b.retry_proof(self.f.config,self.f.binding,self.f.control,self.a.signed,self.snapshot,self.s.b.archive,self.s.b.selection,self.a.root/'committed.json')
        self.preserved(True)
    def test_changed_retry_evidence_receipt_prior_source_or_tree_rejects_before_api(self):
        proof=self.interrupted_for_retry();self.sign_retry(proof)
        paths=[self.proof_path,self.folder/('backout-retry-source-'+self.prior_id+'.json'),
               self.folder/('authorization-claim-'+self.prior_id+'.json'),next(p for p in self.f.spool.rglob('*') if p.is_file())]
        for path in paths:
            old=path.read_bytes();path.write_bytes(old+b'changed')
            with self.subTest(path=path),self.assertRaises((b.Error,ValueError)):
                self.execute(lambda *args:self.fail('changed retry must reject before claim'))
            path.write_bytes(old)
        self.preserved(False)
    def test_missing_signed_retry_evidence_cannot_bypass_existing_attempt(self):
        proof=self.interrupted_for_retry();self.sign_retry(proof);self.retry_evidence=None
        with self.assertRaisesRegex(b.Error,'signed_retry_evidence_required'):
            self.execute(lambda *args:self.fail('missing proof must reject before claim'))
        self.preserved(False)

    def test_retry_receipt_changed_during_new_claim_consumes_new_authority_without_exchange(self):
        proof=self.interrupted_for_retry();self.sign_retry(proof)
        receipt=self.folder/('authorization-claim-'+self.prior_id+'.json')
        def changed(*args):
            value=self.response(*args);receipt.write_bytes(receipt.read_bytes()+b'changed');return value
        with self.assertRaises((b.Error,ValueError)):self.execute(changed)
        self.preserved(False)
        self.assertTrue((self.folder/('authorization-claim-'+self.a.source['id']+'.json')).exists())

if __name__=='__main__':unittest.main()

