"""Process supervision tests; no live ingestion or production qualification."""
import importlib.util
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("log_receipt_runner", ROOT / "scripts/run-ipfix-pilot.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class ReceiptRunner(unittest.TestCase):
    def test_clean_exit_and_failure_remain_distinct(self):
        result = runner.run_owned([sys.executable, "-c", "print('completed')"], timeout=3)
        self.assertEqual(result.returncode, 0)
        self.assertFalse(result.timed_out)
        self.assertEqual(result.stdout.strip(), b"completed")
        failed = runner.run_owned([sys.executable, "-c", "raise SystemExit(7)"], timeout=3)
        self.assertEqual(failed.returncode, 7)

    def test_timeout_stops_descendant_holding_output_pipe(self):
        code = "import subprocess,sys,time; subprocess.Popen([sys.executable,'-c','import time; time.sleep(30)']); print('started',flush=True); time.sleep(30)"
        result = runner.run_owned([sys.executable, "-c", code], timeout=0.2)
        self.assertEqual(result.returncode, 124)
        self.assertTrue(result.timed_out)
        self.assertIn(b"started", result.stdout)

    def test_log_scenario_requires_its_actual_named_test(self):
        self.assertEqual(runner.LOG_TESTS, ["TestSentinelLogPostgresDurableReceipts"])
        self.assertNotEqual(runner.LOG_TESTS, runner.TESTS)
