#!/usr/bin/env python3
"""Preserve a finite, encrypted journal export; this does not index the archive."""
import datetime
import gzip
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('host_history', ROOT / 'scripts/configure-local-host-logs.py')
host = importlib.util.module_from_spec(spec)
spec.loader.exec_module(host)
MAX_BYTES = 16 << 30


def archive():
    os.umask(0o077)
    profile = json.loads(host.setup.private_read(host.PROFILE))
    host.STORAGE = Path(profile['directory'])
    host.private_tree(host.STORAGE)
    state = json.loads(host.setup.private_read(host.STATE, 1 << 20))
    # Live collection begins at this fixed boundary; archive older history.
    until = datetime.datetime.fromisoformat(state['journal_live_since'])
    manifest = host.DIRECTORY / 'journal-history-archive.json'
    if manifest.exists():
        saved = json.loads(host.setup.private_read(manifest))
        if saved['until'] != until.isoformat() or host.digest(Path(saved['path'])) != saved['ciphertext_sha256']:
            raise RuntimeError('Retained journal archive differs; preserve it for review')
        print(json.dumps(saved), flush=True)
        return
    target = host.STORAGE / 'archives/journal-history.json.gz.gpg'
    temporary = target.with_suffix('.partial')
    if target.exists() or temporary.exists():
        raise RuntimeError('Unconfirmed journal archive retained; do not overwrite it')
    command, key_fd = host.archive_command()
    export_args = ['/usr/bin/journalctl', '--no-pager', '--all', '--output=json',
                   '--until=' + until.astimezone(datetime.timezone.utc).strftime('%Y-%m-%d %H:%M:%S.%f UTC')]
    total = count = 0
    digest = hashlib.sha256()
    progress = time.monotonic()
    env = {**os.environ, 'LANG': 'C', 'LC_ALL': 'C', 'SYSTEMD_PAGER': '', 'SYSTEMD_COLORS': '0'}
    try:
        with subprocess.Popen(export_args, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env) as journal:
            with subprocess.Popen(command + ['--output', str(temporary)], stdin=subprocess.PIPE,
                                  stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, pass_fds=(key_fd,)) as cipher:
                with gzip.GzipFile(fileobj=cipher.stdin, mode='wb', mtime=0) as compressed:
                    for chunk in iter(lambda: journal.stdout.read(1 << 20), b''):
                        total += len(chunk); count += chunk.count(b'\n'); digest.update(chunk)
                        if total > MAX_BYTES or host.shutil.disk_usage(host.STORAGE).free < 2 << 30:
                            raise RuntimeError('Journal archive reached its byte/disk bound; partial preserved')
                        compressed.write(chunk)
                        if time.monotonic() - progress >= 10:
                            print(f'Archiving retained journal: {count} records, {total} bytes', flush=True)
                            progress = time.monotonic()
                cipher.stdin.close()
                if cipher.wait(timeout=120) != 0: raise RuntimeError('Journal encryption failed; partial preserved')
            error = journal.stderr.read(65536)
            if journal.wait(timeout=30) != 0: raise RuntimeError('Journal export failed; partial preserved')
            if error: raise RuntimeError('Journal export reported an access/source diagnostic; partial preserved')
    finally:
        os.close(key_fd)
    if not count: raise RuntimeError('No retained journal records exported; partial preserved')
    print(f'Exported {count} records; independently verifying decrypted bytes.', flush=True)
    command, key_fd = host.archive_command(True)
    verified = hashlib.sha256()
    verified_bytes = verified_count = 0
    try:
        with subprocess.Popen(command + ['--decrypt', str(temporary)], stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL, pass_fds=(key_fd,)) as decrypt:
            with gzip.GzipFile(fileobj=decrypt.stdout, mode='rb') as uncompressed:
                for chunk in iter(lambda: uncompressed.read(1 << 20), b''):
                    verified_bytes += len(chunk); verified_count += chunk.count(b'\n'); verified.update(chunk)
                    if verified_bytes > total: raise RuntimeError('Archive verification exceeded original size')
            if decrypt.wait(timeout=120) != 0: raise RuntimeError('Archive decryption failed')
    finally:
        os.close(key_fd)
    if verified_bytes != total or verified_count != count or verified.hexdigest() != digest.hexdigest():
        raise RuntimeError('Journal archive original verification failed; partial preserved')
    with temporary.open('rb') as archive_file: os.fsync(archive_file.fileno())
    os.replace(temporary, target)
    directory_fd = os.open(target.parent, os.O_RDONLY | os.O_DIRECTORY)
    try: os.fsync(directory_fd)
    finally: os.close(directory_fd)
    report = {'scope': 'Finite readable all-units journal export; encrypted preservation, not searchable indexing',
              'until': until.isoformat(), 'path': str(target), 'records': count, 'bytes': total,
              'sha256': digest.hexdigest(), 'ciphertext_sha256': host.digest(target),
              'ciphertext_bytes': target.stat().st_size, 'decrypted_original_verified': True,
              'searchable': False, 'production_qualified': False}
    host.setup.local.private_write(manifest, json.dumps(report, indent=2) + '\n')
    print(json.dumps(report), flush=True)


if __name__ == '__main__':
    archive()
