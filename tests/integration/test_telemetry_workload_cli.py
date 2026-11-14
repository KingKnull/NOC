"""Execute the offline model CLI; these checks do not benchmark infrastructure.

Build current nocctl and set NOC_TEST_TELEMETRY_WORKLOAD_CLI explicitly.
No database, sockets, collector processes or real credentials are used.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
CLI = Path(os.environ.get("NOC_TEST_TELEMETRY_WORKLOAD_CLI", "/tmp/noc-telemetry-workload-cli"))


@unittest.skipUnless(CLI.is_file(), "Build current nocctl and set NOC_TEST_TELEMETRY_WORKLOAD_CLI")
class TelemetryWorkloadCLI(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="noc-workload-cli-")
        self.addCleanup(self.temporary.cleanup)
        self.folder = Path(self.temporary.name)
        self.input = self.folder / "input.json"
        self.output = self.folder / "analysis.json"
        self.raw = (ROOT / "deployment/telemetry-workload.example.json").read_bytes()
        self.input.write_bytes(self.raw)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("NOC_")}
        # All deliberately unavailable: the offline branch must never load them.
        for key in ("NOC_DEV_REVIEWER_PASSWORD", "NOC_DATABASE_URL", "NOC_OIDC_CLIENT_SECRET"):
            self.env[key + "_FILE"] = str(self.folder / "absent-secret")

    def run_cli(self, *args, expected=0):
        result = subprocess.run([str(CLI), *map(str, args)], env=self.env,
                                capture_output=True, text=True, timeout=5)
        self.assertEqual(result.returncode, expected, result.stdout + result.stderr)
        return result

    def analyze(self, expected=0, **kwargs):
        return self.run_cli("telemetry-workload", "--input", self.input,
                            "--output", self.output, expected=expected, **kwargs)

    def test_exact_private_report_and_exclusive_publication(self):
        digest = hashlib.sha256(self.raw).hexdigest()
        result = self.run_cli("telemetry-workload", "--input", self.input,
                              "--output", self.output, "--expected-sha256", digest)
        raw = self.output.read_bytes()
        report = json.loads(raw)
        self.assertEqual(report["input_sha256"], digest)
        self.assertIn(hashlib.sha256(raw).hexdigest(), result.stdout)
        self.assertEqual(self.output.stat().st_mode & 0o777, 0o600)
        self.assertEqual(report["qualification_state"], "unqualified")
        for key in ("production_ready", "full_g1_accepted", "enforces_quota"):
            self.assertIs(report[key], False)
        profile = report["workspaces"][0]["profiles"][0]
        self.assertEqual(profile["conditional_ideal_recovery_seconds_ceiling"]["exact"], "62")
        self.assertEqual(report["constraint_count"], 0)
        self.analyze(expected=1)
        self.assertEqual(self.output.read_bytes(), raw)
        self.assertEqual(set(p.name for p in self.folder.iterdir()), {"input.json", "analysis.json"})

    def test_valid_non_draining_model_exports_constraints_and_exit_two(self):
        workload = json.loads(self.raw)
        workload["workspaces"][0]["profiles"][0]["recovery_delivery_batches_per_second_ppm"] = 0
        self.input.write_text(json.dumps(workload))
        self.analyze(expected=2)
        report = json.loads(self.output.read_bytes())
        self.assertIs(report["necessary_constraints_satisfied"], False)
        self.assertIn("recovery_not_faster_than_live", {row["code"] for row in report["constraints"]})
        self.assertIsNone(report["workspaces"][0]["profiles"][0]["conditional_ideal_recovery_seconds_ceiling"])
        self.assertIs(report["production_ready"], False)

    def test_malformed_hash_and_unsafe_inputs_publish_nothing(self):
        self.run_cli("telemetry-workload", "--input", self.input, "--output", self.output,
                     "--expected-sha256", "0" * 64, expected=1)
        for raw in (b"{}", self.raw + b" {}", b"x" * (512 * 1024 + 1)):
            self.input.write_bytes(raw)
            self.analyze(expected=1)
            self.assertFalse(self.output.exists())
        self.input.write_bytes(self.raw)
        link = self.folder / "linked"
        link.symlink_to(self.input)
        fifo = self.folder / "fifo"
        os.mkfifo(fifo, 0o600)
        for path in (link, fifo, self.folder):
            self.run_cli("telemetry-workload", "--input", path,
                         "--output", self.output, expected=1)
            self.assertFalse(self.output.exists())

    def test_output_symlink_is_preserved(self):
        target = self.folder / "existing-evidence"
        target.write_bytes(b"preserve original")
        self.output.symlink_to(target)
        self.analyze(expected=1)
        self.assertTrue(self.output.is_symlink())
        self.assertEqual(target.read_bytes(), b"preserve original")

    def test_help_and_option_errors_are_secret_independent(self):
        result = self.run_cli("telemetry-workload", "--help")
        self.assertIn("--input".lstrip("-"), result.stderr)
        self.run_cli("telemetry-workload", expected=1)
        self.run_cli("telemetry-workload", "--input", self.input,
                     "--output", self.output, "--bypass", expected=1)
        self.run_cli("telemetry-workload", "--input", self.input,
                     "--output", self.output, "extra", expected=1)
        self.assertFalse(self.output.exists())
        # A live administrative command must retain its original secret check.
        result = self.run_cli("status", expected=1)
        self.assertIn("cannot read NOC_DEV_REVIEWER_PASSWORD_FILE", result.stderr)


if __name__ == "__main__":
    unittest.main()
