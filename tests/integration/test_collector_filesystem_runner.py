"""Adversarial fixture assertions; these tests do not qualify a live filesystem."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location('filesystem_runner', ROOT / 'scripts/qualify-collector-filesystem.py')
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


def metric():
    return {'name': 'cpu', 'timestamp': 1794668000123456789,
            'tags': {'cpu': 'cpu-total', 'host': 'SYNTHETIC'}, 'fields': {'usage_idle': 75.25}}


class FilesystemEvidence(unittest.TestCase):
    def test_final_diagnostics_preserve_zero_byte_native_files(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            segment = root/'00000000000000000001'
            segment.write_bytes(b'')
            with self.assertRaises(AssertionError):
                RUNNER.inventory(root)
            self.assertEqual(RUNNER.inventory(root, allow_empty=True), {segment.name: RUNNER.sha(segment)})

    def test_incomplete_or_failed_recovery_cannot_qualify_combined_run(self):
        cases = [{'container_exit_code': 0, 'case': {'mode': mode, 'kernel_exhaustion': {'errno': 28},
                  'unacknowledged_original_batch_recovered': True}} for mode in ('bytes', 'inodes')]
        self.assertTrue(RUNNER.case_summary(cases)['unacknowledged_original_batches_recovered'])
        self.assertFalse(RUNNER.case_summary(cases[:1])['kernel_exhaustion_cases_completed'])
        for edit in (lambda c: c[0].update(container_exit_code=1),
                     lambda c: c[0]['case'].update(unacknowledged_original_batch_recovered=False),
                     lambda c: c[0]['case'].update(unacknowledged_original_batch_recovered=1),
                     lambda c: c[0]['case'].update(mode='inodes'),
                     lambda c: c[0]['case']['kernel_exhaustion'].update(errno=5)):
            altered = copy.deepcopy(cases)
            edit(altered)
            self.assertFalse(RUNNER.case_summary(altered)['unacknowledged_original_batches_recovered'])

    def test_corruption_and_drop_flags_remain_visible_with_successful_inode_case(self):
        cases = [{'container_exit_code': 1, 'case': {'mode': 'bytes', 'kernel_exhaustion': {'errno': 28},
                  'native_corrupt_wal_rejected': True, 'collector_loss_detected': True}},
                 {'container_exit_code': 0, 'case': {'mode': 'inodes', 'kernel_exhaustion': {'errno': 28},
                  'unacknowledged_original_batch_recovered': True}}]
        result = RUNNER.case_summary(cases)
        self.assertTrue(result['kernel_exhaustion_cases_completed'])
        self.assertTrue(result['native_corrupt_wal_rejected'])
        self.assertTrue(result['collector_loss_detected'])
        self.assertFalse(result['unacknowledged_original_batches_recovered'])
        self.assertFalse(result['loss_free_recovery_qualified'])

    def test_read_only_native_inspection_reports_truncation_without_repair(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root/'segment'
            for raw, valid in ((b'\x01x', True), (b'\x02x', False), (b'\x80', False)):
                source.write_bytes(raw)
                result = RUNNER.native_framing(root, {'segment': RUNNER.sha(source)})
                self.assertEqual(result[0]['framing_valid'], valid)
                self.assertEqual(source.read_bytes(), raw)
            with self.assertRaises(AssertionError):
                RUNNER.native_framing(root, {'segment': 'a'*64})

    def test_original_requires_exact_clock_tags_and_value(self):
        original = metric()
        for change in (lambda m: m.update(timestamp=m['timestamp'] + 1),
                       lambda m: m['tags'].update(host='other'),
                       lambda m: m['fields'].update(usage_idle=75.26)):
            altered = copy.deepcopy(original)
            change(altered)
            with self.assertRaises(AssertionError):
                RUNNER.recovery_observation([original], [altered], [])

    def test_duplicate_originals_require_matching_multiplicity(self):
        original = metric()
        with self.assertRaises(AssertionError):
            RUNNER.recovery_observation([original, original], [original], [])
        with self.assertRaises(AssertionError):
            RUNNER.recovery_observation([], [original], [])

    def test_supplied_fixture_gap_does_not_claim_unacknowledged_loss(self):
        original = metric()
        point = {'cpu': 'pressure-1', 'timestamp': original['timestamp'] + 1}
        result = RUNNER.recovery_observation([original], [original], [point])
        self.assertTrue(result['unacknowledged_original_batch_recovered'])
        self.assertEqual(result['unobserved_supplied_pressure_points'], [point])
        self.assertTrue(result['supplied_fixture_observation_gap'])
        self.assertEqual(result['other_unacknowledged_history_preserved'], 'unverified')
        self.assertEqual(result['queue_empty_status'], 'unverified')
        self.assertNotIn('unacknowledged_history_loss_free', result)

    def test_observed_supply_still_does_not_establish_queue_emptiness(self):
        original = metric()
        point = {'cpu': original['tags']['cpu'], 'timestamp': original['timestamp']}
        result = RUNNER.recovery_observation([original], [original], [point])
        self.assertFalse(result['supplied_fixture_observation_gap'])
        self.assertEqual(result['queue_empty_status'], 'unverified')

    def test_only_final_incomplete_append_is_ignored(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'accepted.jsonl'
            line = json.dumps({'metrics': [metric()]}).encode() + b'\n'
            path.write_bytes(line + b'{"metrics":')
            self.assertEqual(RUNNER.recovered_metrics(path), [metric()])
            path.write_bytes(line + b'{broken}\n')
            with self.assertRaises(AssertionError):
                RUNNER.recovered_metrics(path)

    def test_malformed_completed_batch_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'accepted.jsonl'
            for batch in ({}, {'metrics': []}, {'metrics': 'bad'}, {'metrics': [True]},
                          {'metrics': [dict(metric(), timestamp=True)]},
                          {'metrics': [dict(metric(), tags=[])]}):
                path.write_text(json.dumps(batch) + '\n')
                with self.assertRaises(AssertionError):
                    RUNNER.recovered_metrics(path)


if __name__ == '__main__':
    unittest.main()
