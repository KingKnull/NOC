import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('collector_buffer_check', ROOT / 'scripts/check-collector-buffer.py')
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


class CollectorBufferCapacity(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix='noc-buffer-capacity-')
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.collector = '10000000-0000-4000-8000-000000000001'
        self.revision = 'a' * 64
        self.spool = self.root / 'buffer' / self.collector / self.revision
        self.spool.mkdir(parents=True)
        self.config = self.root / 'telegraf.conf'
        self.config.write_text('[global_tags]\nnoc_config_revision="' + self.revision + '"\n[agent]\nbuffer_strategy="disk"\nbuffer_disk_sync=true\nbuffer_directory="' + str(self.spool) + '"\n[[outputs.http]]\nurl="https://private.invalid/secret"\n[outputs.http.headers]\nAuthorization="Bearer private-token"\n')

    def inspect(self, **kwargs):
        return check.check(self.config, 10**9, 1, **kwargs)

    def test_reads_metadata_only_preserves_files_and_redacts_private_configuration(self):
        output = self.spool / 'plugin'
        output.mkdir()
        wal = output / 'private-filename.wal'
        wal.write_bytes(b'private-buffer-content' * 50)
        before = wal.read_bytes()
        with patch.object(Path, 'read_bytes', side_effect=AssertionError('WAL contents must not be read')), patch.object(check.os, 'open', wraps=os.open) as opened:
            result = self.inspect()
        self.assertFalse(any('private-filename.wal' in str(call.args[0]) for call in opened.call_args_list))
        self.assertEqual(result['status'], 'capacity_within_declared_limits')
        self.assertEqual(result['observation']['files'], 1)
        self.assertEqual(result['observation']['logical_bytes'], len(before))
        self.assertEqual(result['sample_age_verification'], 'unverified')
        self.assertEqual(result['queue_empty_verification'], 'unverified')
        self.assertFalse(result['enforces_quota'])
        self.assertGreaterEqual(result['observation']['observed_headroom_ceiling_bytes'], 0)
        encoded = json.dumps(result)
        for secret in ['private-token', 'private-buffer-content', 'private-filename', 'private.invalid', str(self.root)]:
            self.assertNotIn(secret, encoded)
        self.assertEqual(wal.read_bytes(), before)

    def test_empty_directory_does_not_claim_an_empty_queue(self):
        result = self.inspect()
        self.assertEqual(result['observation']['files'], 0)
        self.assertEqual(result['queue_empty_verification'], 'unverified')
        self.assertEqual(result['sample_age_verification'], 'unverified')

    def test_expected_binding_is_checked_before_any_spool_inspection(self):
        original = self.inspect()
        binding = {key: original[key] for key in ('configuration_sha256', 'collector_id', 'config_revision')}
        self.assertEqual(self.inspect(expected_binding=binding)['status'], 'capacity_within_declared_limits')
        for changed in (binding | {'collector_id': 'different'}, binding | {'config_revision': 'b'*64}, {}, None):
            if changed is None:
                self.config.write_text(self.config.read_text() + '# replacement\n')
                changed = binding
            with self.subTest(binding=changed), patch.object(check, 'open_directory', side_effect=AssertionError('Mismatched config must not scan')):
                result = self.inspect(expected_binding=changed)
            self.assertEqual(result['status'], 'unverified')
            self.assertEqual(result['error_class'], 'configuration_binding_changed')
            self.assertIsNone(result['observation'])

    def test_capacity_and_filesystem_headroom_trigger_attention(self):
        wal = self.spool / 'data.wal'
        wal.write_bytes(b'x' * 512)
        self.assertEqual(check.check(self.config, 512, 1)['status'], 'capacity_attention')
        self.assertEqual(check.check(self.config, 10**9, 10**30)['status'], 'capacity_attention')

    def test_sparse_file_cannot_understate_declared_capacity(self):
        with (self.spool / 'sparse.wal').open('wb') as stream:
            stream.truncate(10**7)
        result = check.check(self.config, 10**6, 1)
        self.assertEqual(result['status'], 'capacity_attention')
        self.assertEqual(result['observation']['logical_bytes'], 10**7)

    def test_symlinked_entries_and_buffer_ancestors_are_unverified(self):
        (self.spool / 'escape').symlink_to(self.root)
        result = self.inspect()
        self.assertEqual(result['status'], 'unverified')
        self.assertIsNone(result['observation'])
        (self.spool / 'escape').unlink()
        real = self.root / 'real'
        self.spool.rename(real)
        self.spool.symlink_to(real, target_is_directory=True)
        self.assertEqual(self.inspect()['status'], 'unverified')

    def test_hardlinks_special_entries_and_incomplete_scans_cannot_clear_attention(self):
        first = self.spool / 'first'
        first.write_bytes(b'x')
        os.link(first, self.spool / 'second')
        self.assertEqual(self.inspect()['status'], 'unverified')
        (self.spool / 'second').unlink()
        os.mkfifo(self.spool / 'fifo')
        self.assertEqual(self.inspect()['status'], 'unverified')
        (self.spool / 'fifo').unlink()
        (self.spool / 'second').write_bytes(b'x')
        result = self.inspect(max_entries=1)
        self.assertEqual(result['error_class'], 'scan_budget_exceeded')
        self.assertIsNone(result['observation'])
        with patch.object(check.time, 'monotonic', side_effect=[0, 6]):
            self.assertEqual(self.inspect()['status'], 'unverified')

    def test_missing_or_unreadable_buffer_and_mismatched_revision_are_unverified(self):
        with patch.object(check, 'open_directory', side_effect=PermissionError('private-path')):
            result = self.inspect()
        self.assertEqual(result['status'], 'unverified')
        self.assertNotIn('private-path', json.dumps(result))
        self.config.write_text(self.config.read_text().replace(self.revision, 'b' * 64, 1))
        self.assertEqual(self.inspect()['error_class'], 'invalid_buffer_configuration')

    def test_new_private_evidence_refuses_overwrite_and_symlink_destinations(self):
        output = self.root / 'report.json'
        args = ['--config', str(self.config), '--storage-budget-bytes', '1', '--reserve-free-bytes', '1', '--output', str(output)]
        # Guarantee an attention result independently of empty-directory block allocation.
        (self.spool / 'data.wal').write_bytes(b'x')
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(check.main(args), 1)
        self.assertEqual(output.stat().st_mode & 0o777, 0o600)
        before = output.read_bytes()
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(check.main(args), 2)
        self.assertEqual(output.read_bytes(), before)
        output.unlink()
        output.symlink_to(self.root / 'missing-target')
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(check.main(args), 2)
        self.assertFalse((self.root / 'missing-target').exists())

    def test_memory_mode_bad_limits_and_excessive_depth_remain_unverified(self):
        self.assertEqual(check.check(self.config, True, 1)['error_class'], 'invalid_limits')
        self.assertEqual(check.check(self.config, 0, 1)['error_class'], 'invalid_limits')
        current = self.spool
        for _ in range(17):
            current = current / 'child'
            current.mkdir()
        self.assertEqual(self.inspect()['error_class'], 'scan_depth_exceeded')
        self.config.write_text(self.config.read_text().replace('buffer_strategy="disk"', 'buffer_strategy="memory"'))
        self.assertEqual(self.inspect()['error_class'], 'invalid_buffer_configuration')


if __name__ == '__main__':
    unittest.main()
