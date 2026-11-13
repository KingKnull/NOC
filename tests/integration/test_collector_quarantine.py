"""Real Linux exchange/SIGKILL and Ed25519 CLI; explicit API/gob decode doubles."""
from datetime import datetime, timedelta, timezone
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import signal
import subprocess
import tarfile
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec); spec.loader.exec_module(result)
    return result
q = module('collector_quarantine_tests', ROOT / 'scripts/collector-quarantine.py')
fixtures = module('quarantine_signed_fixtures', ROOT / 'tests/integration/test_collector_authority.py')

@unittest.skipUnless(fixtures.CLI.is_file(), 'Build current nocctl and set NOC_TEST_COLLECTOR_AUTHORITY_CLI')
class CollectorQuarantine(unittest.TestCase):
    @classmethod
    def setUpClass(cls): fixtures.CollectorAuthority.setUpClass()
    @classmethod
    def tearDownClass(cls): fixtures.CollectorAuthority.tearDownClass()
    def setUp(self):
        self.a = fixtures.CollectorAuthority(); self.a.setUp(); self.addCleanup(self.a.doCleanups)
        a = self.a; f = a.f
        f.spool.parent.chmod(0o700); f.spool.chmod(0o700); f.plugin.chmod(0o700); f.segment.chmod(0o600)
        f.segment.write_bytes(b'\x01x\x01y')
        self.original_bytes = f.segment.read_bytes(); self.original_inode = q.host.inode(f.spool.stat())
        self.archive = a.root / 'capture.tar'; self.selection = a.root / 'selection.json'
        metrics = [{'name': 'fixture', 'tags': {'noc_config_revision': f.revision}, 'fields': {'value': n},
                    'timestamp': 1794510000123456789 + n} for n in (0, 1)]
        with q.host.CaptureGuard(f.config, f.binding, f.control, a.challenge['challenge']['fence_nonce']) as guard:
            with patch.object(q.export, 'decode', return_value=metrics):
                q.export.capture(f.config, self.archive, a.root / 'unused-decoder',
                    {k: v for k, v in f.actual.items() if k != 'buffer_mode'}, 'd' * 64, managed_guard=guard)
        self.archive_hash = q.hashed(self.archive.read_bytes())
        self.packet = q.capture_packet(self.archive, self.archive_hash)
        self.selection.write_bytes(q.encoded(self.packet['selection'])); self.selection.chmod(0o600)
        plan = json.loads(a.source['plan_json'])
        plan.update(archive_sha256=self.archive_hash, manifest_sha256=self.packet['manifest_sha256'],
                    selection_sha256=q.hashed(self.selection.read_bytes()), disposition='quarantine_all',
                    quarantine_record_count=2, replay_record_count=0)
        self.sign(plan)
    def sign(self, plan):
        a = self.a
        a.source['plan_json'] = fixtures.encoded(plan).decode(); a.source['plan_sha256'] = q.hashed(fixtures.encoded(plan))
        raw = fixtures.encoded(a.source); path = a.root / 'current-source.json'; path.write_bytes(raw); path.chmod(0o600)
        a.signed.unlink()
        r = subprocess.run([str(fixtures.CLI), 'collector-repair-seal', '--input', str(path), '--expected-sha256', q.hashed(raw),
                            '--key', str(a.private), '--output', str(a.signed)], capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0, r.stderr); a.signed_hash = q.hashed(a.signed.read_bytes())
    def run_quarantine(self, response=None):
        a = self.a; f = a.f
        with q.QuarantineAll(self.archive, self.selection) as executor:
            with patch.object(q.authority, 'api_claim', side_effect=response or a.response):
                return q.authority.claim(f.config, f.binding, f.control, a.signed, a.signed_hash, fixtures.CLI, a.verifier_hash,
                    a.public, a.key_id, f.binary, f.binary_hash, a.observation, 'https://noc.example', a.root / 'unused-ca',
                    a.session, a.workspace, a.installation, executor=executor)
    def inspect(self):
        a = self.a; f = a.f
        return q.inspect(f.config, f.binding, f.control, a.source['id'], self.archive, self.selection)
    def retained(self): return self.a.f.spool.with_name('.noc-quarantine-' + self.a.source['id'])
    def unchanged(self):
        self.assertEqual(q.host.inode(self.a.f.spool.stat()), self.original_inode)
        self.assertEqual(self.a.f.segment.read_bytes(), self.original_bytes)
        self.assertTrue((self.a.folder / 'fence.json').is_file())
    def test_complete_exchange_preserves_exact_originals_and_fence_without_replay(self):
        report = self.run_quarantine()
        self.assertEqual(report['host_execution_status'], 'quarantine_all_committed')
        self.assertEqual(report['quarantined_record_count'], 2); self.assertEqual(report['replayed_record_count'], 0)
        self.assertEqual(list(self.a.f.spool.iterdir()), [])
        self.assertEqual(q.host.inode(self.retained().stat()), self.original_inode)
        self.assertEqual((self.retained() / self.a.f.plugin.name / self.a.f.segment.name).read_bytes(), self.original_bytes)
        self.assertTrue((self.a.folder / 'fence.json').is_file()); self.assertFalse(report['production_ready'])
        self.assertEqual(report['global_source_quiescence'], 'unverified')
        self.assertEqual(report['local_fence_release_status'], 'not_performed')
        self.assertEqual(self.inspect()['outcome'], 'quarantine_exchange_observed')
        for name in ('quarantine-intent-', 'quarantine-complete-'):
            self.assertEqual((self.a.folder / (name + self.a.source['id'] + '.json')).stat().st_mode & 0o777, 0o600)
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.run_quarantine()
    def test_mismatched_selection_or_archive_rejected_before_api_without_source_changes(self):
        for kind in ('selection', 'archive'):
            path = self.selection if kind == 'selection' else self.archive; before = path.read_bytes(); path.write_bytes(before + b'bad')
            with self.subTest(kind=kind), patch.object(q.authority, 'api_claim', side_effect=AssertionError('must not contact API')):
                with self.assertRaises(q.Error): self.run_quarantine(response=lambda *a: (_ for _ in ()).throw(AssertionError('must not contact API')))
            self.unchanged(); path.write_bytes(before)
            self.assertFalse(list(self.a.folder.glob('authorization-claim-*')))
    def test_selected_replay_plan_cannot_use_quarantine_all_executor(self):
        plan = json.loads(self.a.source['plan_json']); plan.update(disposition='quarantine_selected', quarantine_record_count=1, replay_record_count=1)
        self.sign(plan)
        with self.assertRaisesRegex(q.Error, 'only_quarantine_all'): self.run_quarantine(response=lambda *a: self.fail('must not contact API'))
        self.unchanged()
    def test_changed_bytes_and_extra_recovery_files_fail_before_api(self):
        for kind in ('bytes', 'recovery', 'hardlink', 'permissions', 'output'):
            f = self.a.f; extra = f.plugin / '00000000000000000001.START'
            if kind == 'bytes': f.segment.write_bytes(b'\x01z\x01y')
            elif kind == 'recovery': extra.write_bytes(b'original unresolved recovery')
            elif kind == 'hardlink': os.link(f.segment, self.a.root / 'hardlinked')
            elif kind == 'permissions': f.segment.chmod(0o644)
            else: (f.spool / 'unexpected').mkdir()
            before = set(os.listdir('/proc/self/fd'))
            with self.subTest(kind=kind), self.assertRaises(q.Error): self.run_quarantine(response=lambda *a: self.fail('must not contact API'))
            self.assertEqual(set(os.listdir('/proc/self/fd')), before)
            self.assertEqual(q.host.inode(f.spool.stat()), self.original_inode)
            f.segment.write_bytes(self.original_bytes); f.segment.chmod(0o600)
            if extra.exists(): extra.unlink()
            if (self.a.root / 'hardlinked').exists(): (self.a.root / 'hardlinked').unlink()
            if (f.spool / 'unexpected').exists(): (f.spool / 'unexpected').rmdir()
    def test_source_change_during_claim_consumes_decision_but_never_exchanges(self):
        def response(*args):
            result = self.a.response(*args); self.a.f.segment.write_bytes(b'\x01z\x01y'); return result
        with self.assertRaisesRegex(q.Error, 'original_native_bytes_changed|unsafe_or_changed_native|spool_output_replaced_or_changed'):
            self.run_quarantine(response)
        self.assertEqual(q.host.inode(self.a.f.spool.stat()), self.original_inode)
        self.assertTrue(list(self.a.folder.glob('authorization-claim-*')))
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
    def test_expired_claim_cannot_start_saved_execution(self):
        actual = q.QuarantineAll.execute
        def delayed(executor, guard, source, claim):
            time.sleep(0.03); return actual(executor, guard, source, claim)
        def response(*args):
            result = self.a.response(*args); result['valid_until'] = (datetime.now(timezone.utc) + timedelta(seconds=0.02)).isoformat(); return result
        with patch.object(q.QuarantineAll, 'execute', delayed), self.assertRaisesRegex(q.Error, 'claim_expired'):
            self.run_quarantine(response)
        self.unchanged(); self.assertFalse(self.retained().exists())
    def crash(self, after):
        actual = q.exchange; pid = os.fork()
        if pid == 0:
            def interrupted(*args):
                if after: actual(*args)
                os.kill(os.getpid(), signal.SIGKILL)
            try:
                with patch.object(q, 'exchange', side_effect=interrupted): self.run_quarantine()
            except BaseException: os._exit(3)
            os._exit(4)
        _, status = os.waitpid(pid, 0)
        self.assertTrue(os.WIFSIGNALED(status)); self.assertEqual(os.WTERMSIG(status), signal.SIGKILL)
        self.assertTrue(list(self.a.folder.glob('quarantine-intent-*')))
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
        self.assertTrue((self.a.folder / 'fence.json').is_file())
    def test_sigkill_before_exchange_keeps_original_path_and_inspection_never_resumes(self):
        self.crash(False); self.unchanged()
        result = self.inspect(); self.assertEqual(result['outcome'], 'exchange_not_observed')
        self.assertFalse(result['mutation_performed']); self.assertFalse(result['claim_resumed'])
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.run_quarantine()
    def test_sigkill_after_atomic_exchange_preserves_originals_and_reports_uncertainty(self):
        self.crash(True)
        result = self.inspect(); self.assertEqual(result['outcome'], 'quarantine_exchange_observed')
        self.assertEqual(list(self.a.f.spool.iterdir()), []); self.assertFalse(result['production_ready'])
        self.assertEqual((self.retained() / self.a.f.plugin.name / self.a.f.segment.name).read_bytes(), self.original_bytes)
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.run_quarantine()
    def test_failed_exchange_preserves_both_paths_and_journal_for_inspection(self):
        with patch.object(q, 'exchange', side_effect=OSError('exchange unavailable')), self.assertRaises(OSError): self.run_quarantine()
        self.unchanged(); self.assertEqual(self.inspect()['outcome'], 'exchange_not_observed')
    def test_failed_post_exchange_sync_retains_originals_without_completion_receipt(self):
        actual_exchange = q.exchange; actual_sync = q.os.fsync; exchanged = False
        def exchange(*args):
            nonlocal exchanged
            actual_exchange(*args); exchanged = True
        def sync(fd):
            if exchanged: raise OSError('post-exchange sync uncertainty')
            return actual_sync(fd)
        with patch.object(q, 'exchange', side_effect=exchange), patch.object(q.os, 'fsync', side_effect=sync), self.assertRaises(OSError):
            self.run_quarantine()
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
        self.assertEqual(self.inspect()['outcome'], 'quarantine_exchange_observed')
    def test_expiry_after_exchange_keeps_originals_without_false_completion(self):
        actual = q.exchange
        def delayed(*args): actual(*args); time.sleep(0.04)
        def response(*args):
            result = self.a.response(*args); result['valid_until'] = (datetime.now(timezone.utc) + timedelta(seconds=0.03)).isoformat(); return result
        with patch.object(q, 'exchange', side_effect=delayed), self.assertRaisesRegex(q.Error, 'claim_expired'): self.run_quarantine(response)
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
        self.assertEqual(self.inspect()['outcome'], 'quarantine_exchange_observed')
    def test_changed_retained_originals_or_inode_mapping_cannot_be_certified(self):
        self.run_quarantine(); segment = self.retained() / self.a.f.plugin.name / self.a.f.segment.name
        segment.write_bytes(b'\x01z\x01y')
        with self.assertRaises(q.Error): self.inspect()
        segment.write_bytes(self.original_bytes)
        self.a.f.spool.rename(self.a.root / 'replacement-moved'); self.a.f.spool.mkdir(mode=0o700)
        with self.assertRaisesRegex(q.Error, 'unexpected_quarantine_inode_mapping'): self.inspect()
    def test_archive_links_duplicate_and_unaccounted_members_are_rejected(self):
        for kind in ('symlink', 'duplicate', 'extra'):
            buffer = io.BytesIO()
            with tarfile.open(fileobj=buffer, mode='w') as output:
                with tarfile.open(self.archive) as source:
                    for member in source:
                        stream = source.extractfile(member)
                        with stream: output.addfile(member, io.BytesIO(stream.read()))
                member = tarfile.TarInfo('manifest.json' if kind == 'duplicate' else 'batches/999999.json')
                if kind == 'symlink': member.type = tarfile.SYMTYPE; member.linkname = '/etc/passwd'; output.addfile(member)
                else: member.size = 2; output.addfile(member, io.BytesIO(b'{}'))
            path = self.a.root / ('bad-' + kind + '.tar'); path.write_bytes(buffer.getvalue()); path.chmod(0o600)
            with self.subTest(kind=kind), self.assertRaises(q.Error): q.capture_packet(path, q.hashed(path.read_bytes()))
    def test_malformed_journal_cannot_certify_a_retained_exchange(self):
        self.run_quarantine(); path = self.a.folder / ('quarantine-intent-' + self.a.source['id'] + '.json')
        original = path.read_bytes()
        for kind in ('alias', 'null', 'boolean_inode', 'count'):
            value = json.loads(original)
            if kind == 'alias': value['Authority_id'] = value.pop('authority_id')
            elif kind == 'null': value['original_inode'] = None
            elif kind == 'boolean_inode': value['original_inode'][0] = True
            else: value['native_record_count'] = 3
            path.write_bytes(q.encoded(value))
            with self.subTest(kind=kind), self.assertRaises(q.Error): self.inspect()
            path.write_bytes(original)
        self.assertEqual(self.inspect()['outcome'], 'quarantine_exchange_observed')
    def test_selection_builder_refuses_overwrite_and_grants_no_authority(self):
        output = self.a.root / 'new-selection.json'
        args = ['selection-all', '--archive', str(self.archive), '--archive-sha256', self.archive_hash, '--output', str(output)]
        self.assertEqual(q.main(args), 0); self.assertEqual(output.read_bytes(), self.selection.read_bytes())
        before = output.read_bytes(); self.assertEqual(q.main(args), 2); self.assertEqual(output.read_bytes(), before)
        self.unchanged(); self.assertFalse(list(self.a.folder.glob('authorization-claim-*')))

if __name__ == '__main__': unittest.main()
