"""Exercise real Go JSON output fragmentation and fail-closed evidence parsing."""
import importlib.util
import json
from pathlib import Path
import unittest

SCRIPT = Path(__file__).resolve().parents[2] / "scripts/run-ipfix-pilot.py"
SPEC = importlib.util.spec_from_file_location("pilot_runner", SCRIPT)
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


class PilotEvidenceTests(unittest.TestCase):
    def test_split_long_line_and_interleaved_tests(self):
        evidence = {"accepted": 33, "checks": ["long actual evidence"] * 100}
        text = "test.go:42: NETWORK_PILOT_EVIDENCE " + json.dumps(evidence) + "\n"
        events = [{"Test": "network", "Action": "output", "Output": text[:1024]},
                  {"Test": "other", "Action": "output", "Output": "other diagnostic\n"},
                  {"Test": "network", "Action": "output", "Output": text[1024:]},
                  {"Test": "network", "Action": "pass"}]
        outcomes, details, diagnostic, errors = RUNNER.parse_go_output(
            b"\n".join(json.dumps(e).encode() for e in events))
        self.assertEqual(outcomes, {"network": "pass"})
        self.assertEqual(details, [evidence])
        self.assertIn("other diagnostic", diagnostic)
        self.assertEqual(errors, [])

    def test_malformed_evidence_does_not_hide_behind_valid_evidence(self):
        event = {"Test": "network", "Action": "output", "Output":
                 'NETWORK_PILOT_EVIDENCE {"valid":true}\nNETWORK_PILOT_EVIDENCE {"truncated":\n'}
        _, details, _, errors = RUNNER.parse_go_output(json.dumps(event).encode())
        self.assertEqual(details, [{"valid": True}])
        self.assertEqual(errors, ["malformed pilot evidence"])


if __name__ == "__main__":
    unittest.main()
