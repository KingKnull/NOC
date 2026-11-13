"""Acceptance evidence must not be green when Go skipped or never ran the lab."""

import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("monitoring_loop_runner", ROOT / "scripts/qualify-monitoring-loop.py")
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


def stream():
    events = [{"Action": "run", "Test": RUNNER.TEST}]
    for stage in RUNNER.STAGES:
        detail = {"production_ready": False, "full_g1_accepted": False} if stage == "complete" else {}
        record = {"stage": stage, "detail": detail, "recorded_at": "2026-11-13T00:00:00Z"}
        events.append({"Action": "output", "Test": RUNNER.TEST,
                       "Output": "    test.go:1: " + RUNNER.MARKER + json.dumps(record) + "\n"})
    events += [{"Action": "pass", "Test": RUNNER.TEST}, {"Action": "pass"}]
    return [{**event, "Package": RUNNER.PACKAGE} for event in events]


class MonitoringLoopQualificationEvidence(unittest.TestCase):
    def interpret(self, events, code=0):
        return RUNNER.interpret_go_events("\n".join(json.dumps(e) for e in events), code)

    def test_exact_pass_requires_all_ordered_stages(self):
        stages, errors = self.interpret(stream())
        self.assertFalse(errors)
        self.assertEqual(len(stages), len(RUNNER.STAGES))

    def test_zero_exit_with_skip_or_no_test_never_qualifies(self):
        for events in ([{"Action": "skip", "Test": RUNNER.TEST}, {"Action": "pass"}],
                       [{"Action": "pass"}], []):
            with self.subTest(events=events):
                self.assertTrue(self.interpret(events)[1])

    def test_late_cleanup_failure_invalidates_complete_marker(self):
        self.assertTrue(self.interpret(stream() + [{"Action": "fail"}], 1)[1])

    def test_missing_duplicate_reordered_or_foreign_stages_rejected(self):
        cases = [stream()[1:], stream()[:1] + stream(), list(reversed(stream()))]
        foreign = stream()
        foreign[1]["Test"] = "OtherTest"
        cases.append(foreign)
        for events in cases:
            self.assertTrue(self.interpret(events)[1])

    def test_component_evidence_cannot_promote_production(self):
        events = stream()
        record = {"stage": "complete", "recorded_at": "now", "detail": {"production_ready": True, "full_g1_accepted": True}}
        events[-3]["Output"] = RUNNER.MARKER + json.dumps(record)
        self.assertTrue(self.interpret(events)[1])

    def test_malformed_event_and_nonzero_command_rejected(self):
        self.assertTrue(RUNNER.interpret_go_events("broken", 0)[1])
        self.assertTrue(self.interpret(stream(), 1)[1])

    def test_secret_files_private_bounded_and_never_mutate_parent_environment(self):
        with tempfile.TemporaryDirectory() as directory:
            secret = Path(directory) / "secret"
            secret.write_text("a" * 32 + "\n")
            secret.chmod(0o600)
            parent = {"NOC_LAB_POSTGRES_PASSWORD_FILE": str(secret)}
            child, errors = RUNNER.lab_environment(parent)
            self.assertFalse(errors)
            self.assertEqual(child["PGPASSWORD"], "a" * 32)
            self.assertNotIn("PGPASSWORD", parent)
            for mode, content in ((0o644, "a" * 32), (0o600, "a" * 5000), (0o600, "a" * 32 + "\nbad")):
                os.chmod(secret, mode)
                secret.write_text(content)
                self.assertTrue(RUNNER.lab_environment(parent)[1])


if __name__ == "__main__":
    unittest.main()
