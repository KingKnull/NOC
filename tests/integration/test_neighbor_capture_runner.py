"""Evidence acceptance rejects omitted native tests and nonpassing execution."""
import importlib.util
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location(
    'neighbor_capture_runner', ROOT / 'scripts/run-neighbor-capture-lab.py')
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


class NativeAcceptanceTests(unittest.TestCase):
    def test_complete_execution(self):
        listing = 'TestNativeReceive\nTestNativeSaturation\n'
        output = ('=== RUN   TestNativeReceive\n--- PASS: TestNativeReceive (0.02s)\n'
                  '=== RUN   TestNativeSaturation\n--- PASS: TestNativeSaturation (0.1s)\nPASS\n')
        self.assertEqual(RUNNER.native_acceptance(listing, output),
                         ['TestNativeReceive', 'TestNativeSaturation'])

    def test_incomplete_or_unqualified_execution(self):
        listing = 'TestNativeReceive\nTestNativeSaturation\n'
        one = '--- PASS: TestNativeReceive (0.02s)\n'
        both = one + '--- PASS: TestNativeSaturation (0.1s)\n'
        cases = {
            'omitted_test': (listing, one + 'PASS\n'),
            'nested_pass_only': (listing, one + '    --- PASS: TestNativeSaturation/sub (0.1s)\nPASS\n'),
            'skip': (listing, both + '--- SKIP: TestNativeSaturation/sub (0.0s)\nPASS\n'),
            'fail': (listing, both + '--- FAIL: TestNativeSaturation/sub (0.0s)\nFAIL\n'),
            'no_terminal_pass': (listing, both),
            'no_tests': ('', 'PASS\n'),
            'duplicate_execution': (listing, both + one + 'PASS\n'),
            'duplicate_listing': (listing + 'TestNativeReceive\n', both + 'PASS\n'),
            'unlisted_test': (listing, both + '--- PASS: TestNativeOther (0.0s)\nPASS\n'),
        }
        for name, (registered, output) in cases.items():
            with self.subTest(name=name), self.assertRaises(RuntimeError):
                RUNNER.native_acceptance(registered, output)


if __name__ == '__main__':
    unittest.main()
