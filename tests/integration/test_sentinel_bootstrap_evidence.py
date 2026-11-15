import copy
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("bootstrap_runner", ROOT / "scripts/run-sentinel-bootstrap-crashes.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)

class BootstrapEvidenceTests(unittest.TestCase):
    def valid(self):
        return [dict(family=f, mode=m, target=t, phase=p, writer_reaped=True, stopped_state_confirmed=True,
                     stopped_files_unchanged=True, initial_bytes_preserved=True, identity_preserved=True,
                     restart_stable=True, never_used_state_verified=True, completion_marker_validated=True,
                     opened=True, failure_exit=-9, events=0, inspection_exit=0, next_sequence=1)
                for f, m, t, p in sorted(runner.expected_cases())]

    def test_complete_matrix_required(self):
        cases = self.valid()
        self.assertEqual(len(cases), 170)
        self.assertTrue(runner.qualify(cases))
        self.assertFalse(runner.qualify(cases[:-1]))
        cases[-1] = cases[0]
        self.assertFalse(runner.qualify(cases))

    def test_every_preservation_and_exit_claim_required(self):
        for field in ["writer_reaped", "stopped_state_confirmed", "stopped_files_unchanged", "initial_bytes_preserved", "identity_preserved", "restart_stable", "never_used_state_verified", "completion_marker_validated", "opened", "failure_exit", "events", "inspection_exit", "next_sequence"]:
            with self.subTest(field=field):
                cases = copy.deepcopy(self.valid())
                index = next(n for n, c in enumerate(cases) if c["family"] != "log") if field == "next_sequence" else 0
                cases[index][field] = False if isinstance(cases[index][field], bool) else 2
                self.assertFalse(runner.qualify(cases))

    def test_unknown_and_recovery_cases_required(self):
        cases = self.valid()
        cases[0]["mode"] = "unknown"
        self.assertFalse(runner.qualify(cases))
        self.assertFalse(runner.qualify([c for c in self.valid() if c["mode"] != "recovery"]))

if __name__ == "__main__":
    unittest.main()
