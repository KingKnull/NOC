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
