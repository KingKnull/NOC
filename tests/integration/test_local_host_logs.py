"""Finite archive staging evidence; no root access or live collection implied."""
import gzip
import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('host_log_setup', ROOT / 'scripts/configure-local-host-logs.py')
host = importlib.util.module_from_spec(spec)
spec.loader.exec_module(host)

class HostLogArchives(unittest.TestCase):
    def test_compressed_snapshot_preserves_bytes_and_resume_identity(self):
        with tempfile.TemporaryDirectory(dir='/tmp') as directory:
            previous = host.STORAGE
            try:
                host.STORAGE = Path(directory)
                (host.STORAGE / 'backfill').mkdir()
                source = Path(directory) / 'auth.log.1.gz'
                raw = b'Jun  1 00:00:00 host sshd: retained record\nsecond line\n'
                source.write_bytes(gzip.compress(raw))
                # Component staging uses a declared free-space fixture; /tmp on
                # this host has its own nearly full tmpfs, unrelated to storage.
                with patch.object(host.shutil, 'disk_usage', return_value=SimpleNamespace(free=8 << 30)):
                    first = host.snapshot({'path': str(source)})
                self.assertEqual(Path(first['path']).read_bytes(), raw)
                self.assertEqual(host.snapshot({'path': str(source)}), first)
                self.assertEqual(Path(first['path']).stat().st_mode & 0o777, 0o600)
            finally: host.STORAGE = previous

    def test_archive_overflow_preserves_partial_and_never_publishes_complete(self):
        with tempfile.TemporaryDirectory(dir='/tmp') as directory:
            previous, maximum = host.STORAGE, host.MAX_SNAPSHOT_BYTES
            try:
                host.STORAGE, host.MAX_SNAPSHOT_BYTES = Path(directory), 16
                (host.STORAGE / 'backfill').mkdir()
                source = Path(directory) / 'test.log.gz'
                source.write_bytes(gzip.compress(b'x' * 32))
                with self.assertRaises(RuntimeError): host.snapshot({'path': str(source)})
                self.assertEqual(list((host.STORAGE / 'backfill').glob('*.log')), [])
                self.assertEqual(len(list((host.STORAGE / 'backfill').glob('*.partial'))), 1)
            finally: host.STORAGE, host.MAX_SNAPSHOT_BYTES = previous, maximum

    def test_selected_sources_exclude_binary_journals_installer_secrets_and_databases(self):
        for name in ['/var/log/installer/cdebconf/questions.dat', '/var/log/sysstat/sa15', '/var/log/apt/eipp.log.xz', '/var/log/journal/machine/system.journal']:
            self.assertFalse(host.access.selected(Path(name)), name)
        for name in ['/var/log/installer/syslog', '/var/log/apt/history.log.2.gz', '/var/log/nginx/error.log', '/var/log/ufw.log']:
            self.assertTrue(host.access.selected(Path(name)), name)

if __name__ == '__main__': unittest.main()
