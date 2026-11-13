import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("watchdog_readiness_check", ROOT / "scripts/check-watchdog-readiness.py")
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


class ProbeOnlyTransport:
    def __init__(self, result=(True, "healthy")):
        self.result = result
        self.probes = []

    def probe(self, probe):
        self.probes.append(probe.name)
        return self.result

    def send(self, payload):
        raise AssertionError("Readiness qualification must not dispatch pages")


class WatchdogReadinessCheck(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="noc-readiness-check-")
        self.addCleanup(self.temp.cleanup)
        self.path = Path(self.temp.name)
        raw = json.loads((ROOT / "watchdog/config.example.json").read_text())
        for key in ("state_path", "ca_file", "token_file"):
            raw[key] = str(self.path / key)
        self.config = self.path / "config.json"
        self.config.write_text(json.dumps(raw))
        self.cfg = check.Config.load(self.config)

    def test_checks_only_probes_and_does_not_read_credentials_or_change_state(self):
        transport = ProbeOnlyTransport()
        result = check.check_readiness(self.cfg, transport)
        self.assertEqual(transport.probes, [p.name for p in self.cfg.probes])
        self.assertEqual(result["status"], "passed")
        self.assertEqual(result["protocol"], "challenge-v1")
        self.assertEqual(result["routing_sha256"], self.cfg.routing_fingerprint())
        self.assertFalse(self.cfg.state_path.exists())
        self.assertFalse(self.cfg.token_file.exists())
        self.assertNotIn("https://", json.dumps(result))
        self.assertNotIn(str(self.path), json.dumps(result))

    def test_unverified_probe_returns_failure_and_private_evidence_without_overwriting(self):
        output = self.path / "readiness.json"
        transport = ProbeOnlyTransport((False, "health_freshness_unverified"))
        with patch.object(check, "HTTPS", return_value=transport), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(check.main(["--config", str(self.config), "--output", str(output)]), 1)
        result = json.loads(output.read_text())
        self.assertEqual(result["status"], "failed")
        self.assertTrue(all(not row["ready"] for row in result["checks"]))
        self.assertEqual(output.stat().st_mode & 0o777, 0o600)
        before = output.read_bytes()
        transport.probes.clear()
        with patch.object(check, "HTTPS", return_value=transport), contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(check.main(["--config", str(self.config), "--output", str(output)]), 2)
        self.assertEqual(output.read_bytes(), before)
        self.assertEqual(transport.probes, [])
        self.assertFalse(self.cfg.state_path.exists())


if __name__ == "__main__":
    unittest.main()
