"""Evidence validator negatives, not renewal or operating-system qualification."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("sentinel_renewal_crashes", ROOT / "scripts/run-sentinel-renewal-crashes.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)

class RenewalEvidenceTests(unittest.TestCase):
    def cases(self):
        return [dict(target=target, phase=phase, signal="SIGKILL", writer_reaped=True,
                     stopped_state_confirmed=True, stopped_files_unchanged=True,
                     durable_prior_preserved=True, retained_key_csr_preserved=True,
                     issued_identity_preserved=True, restart_stable=True,
                     stopped_sha256={"instance.lock": "a" * 64},
                     final_sha256={"identity.json": "b" * 64, "renewal.json": "c" * 64}, receipt_scope="component_fixture")
                for target, phases in runner.PHASES.items() for phase in phases]

    def test_requires_all_distinct_boundaries(self):
        cases = self.cases()
        self.assertTrue(runner.qualify(cases))
        self.assertFalse(runner.qualify([]))
        self.assertFalse(runner.qualify(cases[:-1]))
        self.assertFalse(runner.qualify(cases + cases[:1]))
        cases[0]["phase"] = "unobserved"
        self.assertFalse(runner.qualify(cases))

    def test_requires_signal_reap_and_preservation(self):
        for key in ["writer_reaped", "stopped_state_confirmed", "stopped_files_unchanged", "durable_prior_preserved", "retained_key_csr_preserved", "issued_identity_preserved", "restart_stable"]:
            with self.subTest(key=key):
                cases = self.cases(); cases[0][key] = False
                self.assertFalse(runner.qualify(cases))
        cases = self.cases(); cases[0]["signal"] = "SIGTERM"
        self.assertFalse(runner.qualify(cases))

    def test_requires_finished_identity_hash_and_no_pending(self):
        for value in [{}, {"pending.json": "a" * 64}, {"identity.json": "invalid"}, {"identity.json": "a" * 64}]:
            with self.subTest(value=value):
                cases = self.cases(); cases[0]["final_sha256"] = value
                self.assertFalse(runner.qualify(cases))

if __name__ == "__main__": unittest.main()
