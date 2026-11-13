"""Selected native-frame preservation/exchange oracles with explicit API/gob doubles."""
import copy
from datetime import datetime, timedelta, timezone
import importlib.util
import json
import os
from pathlib import Path
import signal
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec); spec.loader.exec_module(result)
    return result
q = module('selected_quarantine_module', ROOT / 'scripts/collector-quarantine.py')
base = module('selected_quarantine_fixtures', ROOT / 'tests/integration/test_collector_quarantine.py')

@unittest.skipUnless(base.fixtures.CLI.is_file(), 'Build current nocctl and set NOC_TEST_COLLECTOR_AUTHORITY_CLI')
class CollectorSelected(unittest.TestCase):
    @classmethod
    def setUpClass(cls): base.CollectorQuarantine.setUpClass()
    @classmethod
    def tearDownClass(cls): base.CollectorQuarantine.tearDownClass()
    def setUp(self):
        self.b = base.CollectorQuarantine(); self.b.setUp(); self.addCleanup(self.b.doCleanups)
        b = self.b; self.a = b.a; self.f = b.a.f
        selection = q.authority.parse(b.selection.read_bytes()); selection['disposition'] = 'quarantine_selected'
        selection['records'][1]['disposition'] = 'replay'
        b.selection.write_bytes(q.encoded(selection))
        plan = json.loads(self.a.source['plan_json'])
        plan.update(disposition='quarantine_selected', quarantine_record_count=1, replay_record_count=1,
                    selection_sha256=q.hashed(b.selection.read_bytes()))
        b.sign(plan)
    def execute(self, response=None):
        a = self.a; f = self.f; b = self.b
        with q.QuarantineSelected(b.archive, b.selection) as executor, patch.object(q.authority, 'api_claim', side_effect=response or a.response):
            return q.authority.claim(f.config, f.binding, f.control, a.signed, a.signed_hash, base.fixtures.CLI, a.verifier_hash,
                a.public, a.key_id, f.binary, f.binary_hash, a.observation, 'https://noc.example', a.root / 'unused-ca', a.session,
                a.workspace, a.installation, executor=executor)
    def inspect(self): return q.inspect(self.f.config, self.f.binding, self.f.control, self.a.source['id'], self.b.archive, self.b.selection)
    def test_selected_exchange_preserves_original_and_only_stages_exact_second_record(self):
        report = self.execute()
        self.assertEqual(report['host_execution_status'], 'quarantine_selected_committed')
        self.assertEqual(report['quarantined_record_count'], 1); self.assertEqual(report['staged_replay_record_count'], 1)
        self.assertEqual(report['replayed_record_count'], 0); self.assertEqual(report['replay_delivery_status'], 'not_started')
        staged = self.f.spool / self.f.plugin.name / f'{1:020d}'
        self.assertEqual(staged.read_bytes(), b'\x01y')
        self.assertEqual((self.b.retained() / self.f.plugin.name / self.f.segment.name).read_bytes(), b'\x01x\x01y')
        self.assertEqual(q.authority.parse(self.b.selection.read_bytes())['records'][1]['index'], 2)
        self.assertTrue((self.a.folder / 'fence.json').exists()); self.assertFalse(report['production_ready'])
        observed = self.inspect(); self.assertEqual(observed['outcome'], 'quarantine_exchange_observed')
        self.assertFalse(observed['replacement_empty_observed']); self.assertTrue(observed['replacement_native_bytes_verified'])
        self.assertEqual(observed['staged_replay_record_count'], 1)
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.execute()
    def test_selection_identity_order_count_and_type_changes_rejected_before_api(self):
        original = self.b.selection.read_bytes()
        for kind in ('missing', 'duplicate', 'order', 'index', 'boolean', 'hash', 'alias', 'disposition', 'all_replay', 'all_quarantine'):
            value = q.authority.parse(original)
            if kind == 'missing': value['records'].pop()
            elif kind == 'duplicate': value['records'][1] = value['records'][0]
            elif kind == 'order': value['records'].reverse()
            elif kind == 'index': value['records'][1]['index'] = 5
            elif kind == 'boolean': value['records'][0]['index'] = True
            elif kind == 'hash': value['records'][1]['frame_sha256'] = 'f' * 64
            elif kind == 'alias': value['records'][1]['Index'] = value['records'][1].pop('index')
            elif kind == 'disposition': value['records'][1]['disposition'] = 'discard'
            elif kind == 'all_replay': value['records'][0]['disposition'] = 'replay'
            else: value['records'][1]['disposition'] = 'quarantine'
            raw = q.encoded(value); self.b.selection.write_bytes(raw)
            plan = json.loads(self.a.source['plan_json']); plan['selection_sha256'] = q.hashed(raw); self.b.sign(plan)
            before = set(os.listdir('/proc/self/fd'))
            with self.subTest(kind=kind), self.assertRaises(q.Error): self.execute(response=lambda *a: self.fail('must not contact API'))
            self.assertEqual(set(os.listdir('/proc/self/fd')), before); self.b.unchanged()
        self.b.selection.write_bytes(original)
    def test_changed_rebuilt_file_membership_or_journal_fail_inspection(self):
        self.execute(); staged = self.f.spool / self.f.plugin.name / f'{1:020d}'
        original = staged.read_bytes(); staged.write_bytes(b'\x01z')
        with self.assertRaises(q.Error): self.inspect()
        staged.write_bytes(original); extra = staged.with_name('00000000000000000002.START'); extra.write_bytes(b'recovery')
        with self.assertRaises(q.Error): self.inspect()
        extra.unlink()
        path = self.a.folder / ('quarantine-intent-' + self.a.source['id'] + '.json'); raw = path.read_bytes()
        for kind in ('count', 'hash', 'alias', 'null'):
            value = q.authority.parse(raw)
            if kind == 'count': value['staged_replay_record_count'] = True
            elif kind == 'hash': value['replacement_sha256'] = 'f' * 64
            elif kind == 'alias': value['Disposition'] = value.pop('disposition')
            else: value['replacement_sha256'] = None
            path.write_bytes(q.encoded(value))
            with self.subTest(kind=kind), self.assertRaises(q.Error): self.inspect()
            path.write_bytes(raw)
        self.assertTrue(self.inspect()['replacement_native_bytes_verified'])
    def crash(self, after):
        actual = q.exchange; pid = os.fork()
        if pid == 0:
            def interrupted(*args):
                if after: actual(*args)
                os.kill(os.getpid(), signal.SIGKILL)
            try:
                with patch.object(q, 'exchange', side_effect=interrupted): self.execute()
            except BaseException: os._exit(3)
            os._exit(4)
        _, status = os.waitpid(pid, 0)
        self.assertTrue(os.WIFSIGNALED(status)); self.assertEqual(os.WTERMSIG(status), signal.SIGKILL)
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
        self.assertTrue((self.a.folder / 'fence.json').is_file())
    def test_sigkill_before_selected_exchange_keeps_original_and_exact_staging(self):
        self.crash(False); self.b.unchanged()
        self.assertEqual(self.inspect()['outcome'], 'exchange_not_observed')
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.execute()
    def test_sigkill_after_selected_exchange_preserves_both_versions_without_resuming(self):
        self.crash(True); result = self.inspect()
        self.assertEqual(result['outcome'], 'quarantine_exchange_observed'); self.assertFalse(result['claim_resumed'])
        self.assertEqual((self.f.spool / self.f.plugin.name / f'{1:020d}').read_bytes(), b'\x01y')
        self.assertEqual((self.b.retained() / self.f.plugin.name / self.f.segment.name).read_bytes(), self.b.original_bytes)
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.execute()
    def test_partial_stage_write_failure_retains_original_and_consumed_claim(self):
        actual = q.os.fsync
        def failed_sync(fd):
            path = os.readlink(f'/proc/self/fd/{fd}')
            if '.noc-quarantine-' in path and path.endswith(f'{1:020d}'): raise OSError('stage sync failure')
            return actual(fd)
        with patch.object(q.os, 'fsync', side_effect=failed_sync), self.assertRaises(OSError): self.execute()
        self.b.unchanged(); self.assertTrue(list(self.a.folder.glob('authorization-claim-*')))
        self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
        with self.assertRaisesRegex(q.Error, 'already_claimed'): self.execute()
    def test_validated_monotonic_deadline_cannot_renew_after_wall_clock_rewind(self):
        actual = q.QuarantineSelected.execute
        class Rewound:
            @staticmethod
            def now(zone): return datetime.now(zone) - timedelta(hours=1)
        def delayed(executor, guard, source, claim):
            time.sleep(0.04)
            with patch.object(q, 'datetime', Rewound): return actual(executor, guard, source, claim)
        def response(*args):
            result = self.a.response(*args)
            result['valid_until'] = (datetime.now(timezone.utc) + timedelta(seconds=0.02)).isoformat()
            return result
        with patch.object(q.QuarantineSelected, 'execute', delayed), self.assertRaisesRegex(q.Error, 'claim_expired'):
            self.execute(response)
        self.b.unchanged(); self.assertFalse(list(self.a.folder.glob('quarantine-complete-*')))
    def test_cli_selected_command_uses_current_claim_and_keeps_fence(self):
        a = self.a; f = self.f; b = self.b
        args = ['quarantine-selected', '--archive', str(b.archive), '--selection', str(b.selection), '--config', str(f.config),
                '--collector', f.collector, '--revision', f.revision, '--configuration-sha256', f.binding['digest'], '--control-root', str(f.control),
                '--authorization', str(a.signed), '--authorization-sha256', a.signed_hash, '--verifier', str(base.fixtures.CLI),
                '--verifier-sha256', a.verifier_hash, '--public-key', str(a.public), '--key-id', a.key_id,
                '--binary', str(f.binary), '--binary-sha256', f.binary_hash, '--fence-observation', a.observation,
                '--api-origin', 'https://noc.example', '--ca', str(a.root / 'unused-ca'), '--session-file', str(a.session),
                '--workspace', a.workspace, '--installation', a.installation]
        with patch.object(q.authority, 'api_claim', side_effect=a.response): self.assertEqual(q.main(args), 0)
        self.assertTrue(self.inspect()['replacement_native_bytes_verified'])

class SelectedFraming(unittest.TestCase):
    def packet(self, native):
        records = [record for output, segments in native.items() for name, raw in segments.items()
                   for record in q.record_identities(raw, output, int(name))]
        return {'native': native, 'selection': {'format': 'collector-quarantine-selection-v1', 'archive_sha256': 'a' * 64,
                'manifest_sha256': 'b' * 64, 'disposition': 'quarantine_all', 'records': records}}
    def test_multiple_outputs_segments_nonzero_indices_and_duplicate_frames_remain_distinct(self):
        packet = self.packet({'out-a': {f'{4:020d}': b'\x01x\x01x', f'{6:020d}': b'\x01y'},
                              'out-b': {f'{10:020d}': b'\x01u\x01v'}})
        selection = copy.deepcopy(packet['selection']); selection['disposition'] = 'quarantine_selected'
        for i in (1, 2, 4): selection['records'][i]['disposition'] = 'replay'
        rebuilt, count = q.selected_native(packet, q.encoded(selection), 'quarantine_selected')
        self.assertEqual(count, 3); self.assertEqual(rebuilt, {'out-a': {f'{1:020d}': b'\x01x\x01y'}, 'out-b': {f'{1:020d}': b'\x01v'}})
        self.assertEqual(selection['records'][0]['frame_sha256'], selection['records'][1]['frame_sha256'])
        self.assertNotEqual(selection['records'][0]['index'], selection['records'][1]['index'])
    def test_resegmentation_keeps_exact_prefixes_and_contiguous_indices(self):
        packet = self.packet({'out': {f'{3:020d}': b'\x01x\x01y\x01z'}})
        selection = copy.deepcopy(packet['selection']); selection['disposition'] = 'quarantine_selected'
        for i in (0, 2): selection['records'][i]['disposition'] = 'replay'
        with patch.object(q, 'REBUILD_SEGMENT_BYTES', 3): rebuilt, count = q.selected_native(packet, q.encoded(selection), 'quarantine_selected')
        self.assertEqual(rebuilt, {'out': {f'{1:020d}': b'\x01x', f'{2:020d}': b'\x01z'}}); self.assertEqual(count, 2)
    def test_malformed_native_frames_return_controlled_errors(self):
        for raw in (b'\x80', b'\x81\x00x', b'\x02x', b'\x00'):
            with self.subTest(raw=raw), self.assertRaises(q.Error): list(q.framed_records(raw))

if __name__ == '__main__': unittest.main()
