"""Actual CLI exercise entry: preserve answers, privacy and pending review."""

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "scripts/sec503-exercises.py"


class SEC503Interactive(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="noc-exercise-test-")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.dataset = self.root / "dataset.json"
        # Explicit training fixture: exact integers beyond float64, no live source.
        rows = [{"kind": "conn", "protocol": "tcp", "dst_port": "80",
                 "observed_at": f"2026-11-15T10:0{i}:00Z", "fields": {"orig_bytes": value}}
                for i, value in enumerate(["9007199254740993", "9007199254740995", "42"])]
        rows += [{"kind": "dns", "fields": {"query": "missing.atlas.test", "rcode": "NXDOMAIN"}},
                 {"kind": "tls", "fields": {"server_name": "fixture.atlas.test"}}]
        self.dataset.write_text(json.dumps({"records": {"zeek": [{"record": row} for row in rows],
                                                       "suricata": [{"record": {"kind": "alert", "fields": {"signature_id": "1"}}}]}}))
        self.answers, self.report, self.review = [self.root / name for name in ["answers.json", "score.json", "review.json"]]
        self.template = self.root / "review-template.json"
        self.template.write_text(json.dumps({"acceptance": "PENDING", "reviewer_name": None, "reviewed_at": None,
                                            "native_dataset_sha256": hashlib.sha256(self.dataset.read_bytes()).hexdigest(),
                                            "pilot_evidence_sha256": "a" * 64, "notes": "Fixture template only"}))

    def run_guide(self, input_text, extra=()):
        return subprocess.run([sys.executable, str(SCRIPT), "--interactive", "--dataset", str(self.dataset),
                               "--answers", str(self.answers), "--report", str(self.report),
                               "--review-template", str(self.template), "--review-draft", str(self.review), *extra],
                              input=input_text, text=True, capture_output=True, timeout=10)

    def submitted_input(self):
        return "\n".join(["Fixture سامي", "WRONG", "", "wrong, dimensions", "true", "false", "2",
                          "18446744073709551615", "9007199254740995", "999", "unknown", "wrong, actions",
                          "false", "false"]) + "\n"

    def test_guided_entry_preserves_exact_unknown_and_unsafe_answers_without_acceptance(self):
        original = self.dataset.read_bytes()
        result = self.run_guide(self.submitted_input())
        self.assertEqual(result.returncode, 0, result.stderr)
        answers = json.loads(self.answers.read_text())
        score = json.loads(self.report.read_text())
        review = json.loads(self.review.read_text())
        self.assertEqual(len(answers), 13)
        self.assertIsNone(answers["tls_server_name"])
        self.assertIs(answers["production_visibility_proven"], True)
        self.assertEqual(answers["baseline_median_bytes"], "18446744073709551615")
        self.assertEqual(answers["baseline_history_records"], 2)
        self.assertLess(score["score"], score["maximum"])
        self.assertFalse(score["operator_identity_verified"])
        self.assertEqual(score["human_acceptance"], "PENDING")
        self.assertEqual(review["acceptance"], "PENDING")
        self.assertIsNone(review["reviewer_name"])
        self.assertIsNone(review["reviewed_at"])
        self.assertEqual(review["operator_name"], "Fixture سامي")
        self.assertEqual(review["answers_sha256"], hashlib.sha256(self.answers.read_bytes()).hexdigest())
        self.assertEqual(review["score_report_sha256"], hashlib.sha256(self.report.read_bytes()).hexdigest())
        for path in [self.answers, self.report, self.review]:
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.dataset.read_bytes(), original)
        self.assertNotIn("fixture.atlas.test", result.stdout)  # No answer key in prompts.
        self.assertIn('"qualification": false', result.stdout)

    def test_incomplete_input_writes_no_answers_score_or_review(self):
        result = self.run_guide("Fixture operator\nWRONG\n")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no answers or report were written", result.stderr)
        self.assertFalse(any(path.exists() for path in [self.answers, self.report, self.review]))

    def test_existing_answers_and_aliased_outputs_are_preserved(self):
        self.answers.write_bytes(b"retained operator work")
        result = self.run_guide(self.submitted_input())
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.answers.read_bytes(), b"retained operator work")
        self.assertFalse(self.report.exists())
        alias_result = self.run_guide(self.submitted_input(), ["--report", str(self.answers)])
        self.assertNotEqual(alias_result.returncode, 0)
        self.assertIn("different output paths", alias_result.stderr)

    def test_mismatched_or_completed_review_template_is_rejected_before_entry(self):
        template = json.loads(self.template.read_text())
        for change in [{"native_dataset_sha256": "b" * 64}, {"acceptance": "ACCEPTED"}, {"reviewer_name": "Fixture reviewer"}]:
            self.template.write_text(json.dumps({**template, **change}))
            result = self.run_guide(self.submitted_input())
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn("Operator name", result.stdout)
            self.assertFalse(any(path.exists() for path in [self.answers, self.report, self.review]))

    def test_type_errors_reprompt_without_guessing_or_replacing_unknown(self):
        text = self.submitted_input().replace("\ntrue\n", "\nperhaps\nfalse\n", 1).replace("\n2\n", "\n2.0\n2\n", 1)
        result = self.run_guide(text)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Use true/false", result.stdout)
        self.assertIn("canonical non-negative decimal", result.stdout)
        answers = json.loads(self.answers.read_text())
        self.assertIs(answers["production_visibility_proven"], False)
        self.assertIsNone(answers["tls_server_name"])
        self.assertEqual(answers["baseline_history_records"], 2)

    def test_manual_scoring_stays_available_and_bad_list_elements_are_incorrect(self):
        spec = importlib.util.spec_from_file_location("exercise", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        answers = {key: None for key in module.QUESTIONS}
        answers["join_scope"] = [{}, "sensor", "analysis_run", "tuple", "time"]
        self.answers.write_text(json.dumps(answers))
        result = subprocess.run([sys.executable, str(SCRIPT), "--dataset", str(self.dataset),
                                 "--answers", str(self.answers), "--report", str(self.report)],
                                capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, 0, result.stderr)
        score = json.loads(self.report.read_text())
        self.assertEqual(score["score"], 0)
        self.assertFalse(self.review.exists())
        self.assertEqual(score["answers_sha256"], hashlib.sha256(self.answers.read_bytes()).hexdigest())

    def test_one_command_uses_only_the_retained_packet_in_its_own_repository(self):
        isolated = self.root / "isolated-repository"
        scripts = isolated / "scripts"
        packet = isolated / "artifacts/verification/sec503-real-store-operator"
        native = isolated / "artifacts/verification/network-native-pilot-final"
        for path in [scripts, packet, native]:
            path.mkdir(parents=True)
        script = scripts / SCRIPT.name
        script.write_bytes(SCRIPT.read_bytes())
        (native / "native-data.json").write_bytes(self.dataset.read_bytes())
        (packet / "review-template.json").write_bytes(self.template.read_bytes())
        result = subprocess.run([sys.executable, str(script), "--interactive"], input=self.submitted_input(),
                                capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads((packet / "review.json").read_text())["acceptance"], "PENDING")
        self.assertEqual(len(json.loads((packet / "answers.json").read_text())), 13)
        self.assertFalse(self.answers.exists())


if __name__ == "__main__":
    unittest.main()
