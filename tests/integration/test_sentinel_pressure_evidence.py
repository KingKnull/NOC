"""Qualification must survive real Go JSON chunking and fail on incomplete data."""
import importlib.util
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("sentinel_pressure_runner", ROOT / "scripts/run-sentinel-storage-pressure.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


def event(test, output=None, action="output"):
    row = {"Package": "native", "Test": test, "Action": action}
    if output is not None:
        row["Output"] = output
    return json.dumps(row)


class PressureEvidenceTests(unittest.TestCase):
    def test_long_interleaved_go_output_preserves_both_complete_records(self):
        root = "TestSentinelStoragePressureInstalled"
        records = {mode: "    source.go:42: SENTINEL_PRESSURE_EVIDENCE " + json.dumps({"mode": mode, "queue_file_sha256": {str(i): "a" * 64 for i in range(20)}}) + "\n" for mode in ["bytes", "inodes"]}
        chunks = []
        for offset in range(0, max(map(len, records.values())), 1024):
            for mode, text in records.items():
                if offset < len(text):
                    chunks.append(event(root + "/" + mode, text[offset:offset+1024]))
        chunks += [event(name, action="pass") for name in [root, root+"/bytes", root+"/inodes"]]
        events, evidence, errors = runner.parse_installed_events("\n".join(chunks))
        self.assertTrue(runner.installed_passed(0, events, evidence, errors))
        self.assertEqual([len(e["queue_file_sha256"]) for e in evidence], [20, 20])
        self.assertFalse(runner.installed_passed(143, events, evidence, errors))

    def test_truncation_malformed_and_duplicate_evidence_cannot_qualify(self):
        for text in ['SENTINEL_PRESSURE_EVIDENCE {"mode":"bytes"', 'SENTINEL_PRESSURE_EVIDENCE {broken}\n']:
            with self.subTest(text=text):
                events, evidence, errors = runner.parse_installed_events(event("case", text))
                self.assertTrue(errors)
                self.assertFalse(runner.installed_passed(0, events, evidence, errors))
        root = "TestSentinelStoragePressureInstalled"
        events = [{"test": name, "action": "pass"} for name in [root, root+"/bytes", root+"/inodes"]]
        evidence = [{"mode": "bytes"}, {"mode": "inodes"}]
        self.assertFalse(runner.installed_passed(0, events, evidence + evidence[:1], []))
        self.assertFalse(runner.installed_passed(0, events[:-1] + [{"test": root+"/inodes", "action": "skip"}], evidence, []))


if __name__ == "__main__":
    unittest.main()
