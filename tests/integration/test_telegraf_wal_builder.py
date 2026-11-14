"""Adversarial source/test evidence checks; fixtures qualify no collector."""
import importlib.util
import json
from pathlib import Path
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location('wal_candidate_builder', ROOT/'scripts/build-telegraf-wal-candidate.py')
BUILD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BUILD)


def model_fixture(skip=True):
    events = []
    for test in sorted(BUILD.REQUIRED_MODELS):
        events.append({'Package': BUILD.MODEL_PACKAGE, 'Action': 'run', 'Test': test})
        if test == 'TestDiskBufferSuite' and skip:
            child = test+'/TestBufferMaximumCapacity'
            events.extend([{'Package': BUILD.MODEL_PACKAGE, 'Action': 'run', 'Test': child},
                           {'Package': BUILD.MODEL_PACKAGE, 'Action': 'output', 'Test': child,
                            'Output': 'tested buffer does not have a maximum capacity\n'},
                           {'Package': BUILD.MODEL_PACKAGE, 'Action': 'skip', 'Test': child}])
        events.append({'Package': BUILD.MODEL_PACKAGE, 'Action': 'pass', 'Test': test})
    events.append({'Package': BUILD.MODEL_PACKAGE, 'Action': 'pass'})
    return events


class CandidateBuilderEvidence(unittest.TestCase):
    def validate(self, events):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'models.jsonl'
            path.write_text('\n'.join(json.dumps(event) for event in events)+'\n')
            return BUILD.model_results(path)

    def test_complete_fixture_itemizes_capacity_skip_without_qualifying_queue(self):
        result = self.validate(model_fixture())
        self.assertEqual(result['required_passed'], sorted(BUILD.REQUIRED_MODELS))
        self.assertEqual(len(result['skipped']), 1)
        self.assertFalse(result['bounded_native_queue_qualified'])

    def test_missing_required_or_package_result_rejected(self):
        events = model_fixture()
        with self.assertRaises(ValueError):
            self.validate(events[:-1])
        excluded = sorted(BUILD.REQUIRED_MODELS)[0]
        with self.assertRaises(ValueError):
            self.validate([event for event in events if event.get('Test') != excluded])

    def test_unknown_skip_and_required_skip_rejected(self):
        for change in ('required', 'reason'):
            events = model_fixture()
            if change == 'required':
                next(event for event in events if event.get('Test') == 'TestDiskBufferEmptyClose'
                     and event['Action'] == 'pass')['Action'] = 'skip'
            else:
                next(event for event in events if event['Action'] == 'output')['Output'] = 'unexpected environment unavailable'
            with self.assertRaises(ValueError):
                self.validate(events)

    def test_failed_duplicate_or_terminal_without_run_rejected(self):
        for change in ('failure', 'duplicate', 'no_run'):
            events = model_fixture()
            if change == 'failure':
                next(event for event in events if event.get('Test') and event['Action'] == 'pass')['Action'] = 'fail'
            elif change == 'duplicate':
                events.insert(0, dict(events[0]))
            else:
                events.pop(0)
            with self.assertRaises(ValueError):
                self.validate(events)

    def test_source_snapshot_rejects_symlink_without_following_it(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root/'outside').write_text('must not follow')
            source = root/'source'
            source.mkdir()
            (source/'escape').symlink_to(root/'outside')
            with self.assertRaises(ValueError):
                BUILD.manifest(source)

    def test_archive_retains_exact_bytes_and_refuses_overwrite(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root/'source'
            source.mkdir()
            (source/'wal.go').write_bytes(b'SYNTHETIC source\n')
            hashes = BUILD.manifest(source)
            archive = root/'source.tar.gz'
            BUILD.archive(source, hashes, archive)
            with tarfile.open(archive) as bundle:
                self.assertEqual(bundle.getnames(), ['wal.go'])
                self.assertEqual(bundle.extractfile('wal.go').read(), (source/'wal.go').read_bytes())
            before = archive.read_bytes()
            with self.assertRaises(FileExistsError):
                BUILD.archive(source, hashes, archive)
            self.assertEqual(archive.read_bytes(), before)


if __name__ == '__main__':
    unittest.main()
