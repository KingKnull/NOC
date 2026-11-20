#!/usr/bin/env python3
"""Backfill retained host text logs and keep the enrolled Sentinel collecting.

Normal desktop user only. --connect moves local log storage by copying it while
the development stack is stopped (old copies retained), submits approved native
configurations, and waits for finite file backfills. Protected sources need the
separate reviewed host-log-access.py sudo command. No firewall changes.
"""
import argparse
import datetime
import gzip
import hashlib
import hmac
import importlib.util
import json
import lzma
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import time
import urllib.parse

ROOT = Path(__file__).resolve().parents[1]
def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / filename)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result

setup = module('sentinel_setup', 'configure-local-sentinel.py')
access = module('host_access', 'host-log-access.py')
DIRECTORY = setup.DIRECTORY
STORAGE = Path.home() / '.local/share/aether-atlas/host-logs'
STATE = DIRECTORY / 'host-logs.json'
PROFILE = ROOT / '.local/logs-dev/host-history.json'
QUEUE_PROFILE = DIRECTORY / 'log-queue-location.json'
MAX_SNAPSHOT_BYTES = 128 << 20
MAX_TOTAL_BYTES = 512 << 20

def archive_command(decrypt=False):
    key = bytes.fromhex(setup.private_read(ROOT / '.local/logs-dev/storage-key').strip())
    derived = hmac.new(key, b'noc/local-host-log-archives/v1', hashlib.sha256).hexdigest().encode() + b'\n'
    read_fd, write_fd = os.pipe()
    os.write(write_fd, derived); os.close(write_fd)
    command = ['/usr/bin/gpg', '--homedir', str(STORAGE / 'archive-gnupg'), '--batch', '--no-tty',
               '--pinentry-mode', 'loopback', '--passphrase-fd', str(read_fd)]
    if not decrypt: command += ['--symmetric', '--cipher-algo', 'AES256', '--compress-algo', 'none']
    return command, read_fd

def archive_original(entry):
    """Bounded OpenPGP archive, independently decrypted to verify exact bytes.

    This is preserved material awaiting import, not searchable central events.
    A current large file ends at a verified complete-line boundary. The same
    archived-prefix hash fences the native collector's first ongoing offset.
    """
    source = Path(entry['path'])
    length = source.stat().st_size
    if not entry['historical']:
        with source.open('rb') as f:
            f.seek(max(0, length - 65536))
            tail = f.read(min(length, 65536))
        end = tail.rfind(b'\n')
        if end < 0: raise RuntimeError('Large source lacks a complete-line archive boundary')
        length = max(0, length - 65536) + end + 1
    if length > 1 << 30: raise RuntimeError('Single encrypted host archive exceeds 1 GiB bound')
    def hash_prefix():
        h = hashlib.sha256(); remaining = length
        fd = os.open(source, os.O_RDONLY | os.O_NOFOLLOW)
        with os.fdopen(fd, 'rb') as f:
            while remaining:
                chunk = f.read(min(1 << 20, remaining))
                if not chunk: raise RuntimeError('Archive source shrank')
                remaining -= len(chunk); h.update(chunk)
        return h.hexdigest()
    plaintext_hash = hash_prefix()
    identity = hashlib.sha256((str(source) + plaintext_hash).encode()).hexdigest()[:24]
    target = STORAGE / 'archives' / (identity + '.gpg')
    if not target.exists():
        if sum(p.stat().st_size for p in target.parent.iterdir()) + length > 1536 << 20:
            raise RuntimeError('Encrypted host archives exceed the reviewed 1.5 GiB budget')
        temporary = target.with_suffix('.partial')
        if temporary.exists(): raise RuntimeError('Partial encrypted archive retained for review')
        command, key_fd = archive_command()
        try:
            with subprocess.Popen(command + ['--output', str(temporary)], stdin=subprocess.PIPE,
                                  stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, pass_fds=(key_fd,)) as child:
                remaining = length
                with source.open('rb') as f:
                    while remaining:
                        chunk = f.read(min(1 << 20, remaining))
                        if not chunk: raise RuntimeError('Archive source shrank during encryption')
                        remaining -= len(chunk); child.stdin.write(chunk)
                child.stdin.close()
                if child.wait(timeout=120) != 0: raise RuntimeError('Host archive encryption failed')
            if hash_prefix() != plaintext_hash: raise RuntimeError('Archived source prefix changed')
            os.replace(temporary, target)
        finally: os.close(key_fd)
    command, key_fd = archive_command(True)
    try:
        actual = hashlib.sha256(); total = 0
        with subprocess.Popen(command + ['--decrypt', str(target)], stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL, pass_fds=(key_fd,)) as child:
            for chunk in iter(lambda: child.stdout.read(1 << 20), b''):
                total += len(chunk)
                if total > length: raise RuntimeError('Host archive decrypt exceeded its bound')
                actual.update(chunk)
            if child.wait(timeout=120) != 0 or total != length or actual.hexdigest() != plaintext_hash:
                raise RuntimeError('Encrypted archive original verification failed')
    finally: os.close(key_fd)
    return {'source': str(source), 'path': str(target), 'bytes': length, 'sha256': plaintext_hash,
            'ciphertext_sha256': digest(target), 'historical': entry['historical'],
            'encrypted': True, 'decrypted_original_verified': True, 'searchable': False,
            'reason': 'Large retained ClickHouse material archived separately; complete historical indexing is not claimed under the one-million-event protected-original quota'}

def private_tree(path):
    if path.is_symlink() or path.resolve() != path: raise RuntimeError('Storage paths cannot contain symlinks')
    path.mkdir(parents=True, exist_ok=True, mode=0o700)
    info = path.lstat()
    if info.st_uid != os.getuid() or info.st_mode & 0o077: raise RuntimeError('Storage requires a private owned directory')

def digest(path):
    h = hashlib.sha256()
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, 'rb') as source:
        if not stat.S_ISREG(os.fstat(source.fileno()).st_mode): raise RuntimeError('Expected regular log material')
        for chunk in iter(lambda: source.read(1 << 20), b''): h.update(chunk)
    return h.hexdigest()

def inventory():
    files, _, denied = access.sources()
    result = []
    for path in files:
        info = path.lstat()
        result.append({'path': str(path), 'bytes': info.st_size, 'readable': os.access(path, os.R_OK),
                       'mtime': datetime.datetime.fromtimestamp(info.st_mtime, datetime.timezone.utc).isoformat(),
                       'historical': 'installer' in path.parts or bool(re.search(r'(\.\d+|\.gz|\.xz)$', path.name))})
    journal = Path('/var/log/journal')
    system = list(journal.glob('*/system*.journal*'))
    return {'files': result, 'inaccessible_directories': denied,
            'system_journal_readable': bool(system) and all(os.access(p, os.R_OK) for p in system),
            'system_journal_files': len(system), 'firewall_file_present': any(Path(f['path']).name.startswith('ufw.log') for f in result)}

def file_input(path, identity, mode):
    item = {'id': identity, 'path': str(path), 'max_lines': 1, 'assembly_timeout_seconds': 1, 'mode': mode}
    if Path(path).name.startswith('history.log') or 'apt-history' in identity:
        item.update(start_pattern=r'^Start-Date:', max_lines=64)
    # APT terminal sessions commonly exceed the original-event byte/line
    # contract. Keep exact individual lines instead of one oversized session.
    return item

def snapshot(entry):
    source = Path(entry['path'])
    # Stable source content identity makes resumed imports reuse checkpoints.
    source_hash = digest(source)
    identity = 'history-' + hashlib.sha256((str(source) + source_hash).encode()).hexdigest()[:24]
    if source.parent.name == 'apt': identity = 'apt-' + source.name.split('.')[0] + '-' + identity
    target = STORAGE / 'backfill' / (identity + '.log')
    if not target.exists():
        temporary = target.with_suffix('.partial')
        if temporary.exists(): raise RuntimeError('Retained partial snapshot needs review: ' + str(temporary))
        open_source = gzip.open if source.suffix == '.gz' else lzma.open if source.suffix == '.xz' else open
        fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        try:
            with open_source(source, 'rb') as input_file, os.fdopen(fd, 'wb') as output:
                total = 0
                retained = sum(p.stat().st_size for p in target.parent.iterdir() if p != temporary)
                for chunk in iter(lambda: input_file.read(1 << 20), b''):
                    total += len(chunk)
                    if total > MAX_SNAPSHOT_BYTES or retained + total > MAX_TOTAL_BYTES:
                        raise RuntimeError('Historical snapshot exceeds the reviewed staging bounds')
                    if shutil.disk_usage(STORAGE).free < 2 << 30:
                        raise RuntimeError('Historical snapshot reached the disk reserve')
                    output.write(chunk)
                output.flush(); os.fsync(output.fileno())
            if digest(source) != source_hash: raise RuntimeError('Historical source changed during snapshot')
            os.replace(temporary, target)
        except BaseException:
            # Preserve partial material; never publish it as a complete source.
            raise
    return {'source': str(source), 'source_sha256': source_hash, 'path': str(target),
            'sha256': digest(target), 'bytes': target.stat().st_size, 'id': identity}

def current_snapshot(entry):
    """Preserve a complete, pinned prefix before starting a current file's tail."""
    source = Path(entry['path'])
    fd = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, 'rb') as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode): raise RuntimeError('Current source must be a regular file')
        length = info.st_size
        if not length: return None
        stream.seek(max(0, length - 65536))
        tail = stream.read(min(length, 65536))
        end = tail.rfind(b'\n')
        if end < 0: return None
        length = max(0, length - 65536) + end + 1
        if length > MAX_SNAPSHOT_BYTES: raise RuntimeError('Current prefix exceeds staging bounds')
        stream.seek(0)
        raw = stream.read(length)
        if len(raw) != length: raise RuntimeError('Current source shrank during capture')
        source_hash = hashlib.sha256(raw).hexdigest()
        identity = 'history-' + hashlib.sha256((str(source) + source_hash).encode()).hexdigest()[:24]
        if source.parent.name == 'apt': identity = 'apt-' + source.name.split('.')[0] + '-' + identity
        target = STORAGE / 'backfill' / (identity + '.log')
        if not target.exists():
            retained = sum(p.stat().st_size for p in target.parent.iterdir())
            if retained + length > MAX_TOTAL_BYTES or shutil.disk_usage(STORAGE).free < (2 << 30) + length:
                raise RuntimeError('Current snapshots exceed staging capacity')
            temporary = target.with_suffix('.partial')
            out_fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(out_fd, 'wb') as output:
                output.write(raw); output.flush(); os.fsync(output.fileno())
            stream.seek(0)
            if hashlib.sha256(stream.read(length)).hexdigest() != source_hash:
                raise RuntimeError('Current captured prefix changed; partial preserved')
            os.replace(temporary, target)
        if digest(target) != source_hash: raise RuntimeError('Retained prefix snapshot changed')
    return {'source': str(source), 'source_sha256': source_hash, 'path': str(target),
            'sha256': source_hash, 'bytes': length, 'id': identity}

def migrate():
    private_tree(STORAGE)
    for name in ('data', 'journal', 'backfill', 'archives', 'archive-gnupg'): private_tree(STORAGE / name)
    if PROFILE.exists():
        if json.loads(setup.private_read(PROFILE)) != {'directory': str(STORAGE), 'retention_days': 365}:
            raise RuntimeError('Retained host storage profile differs')
        return
    if shutil.disk_usage(STORAGE).free < 24 << 30: raise RuntimeError('Host-history storage needs at least 24 GiB free before activation')
    # All log writers must be stopped before copying the original/index pair.
    original_env, _ = setup.local.stop_project_noc(); setup.local.wait_local_ports()
    for key, value in original_env.items():
        if not key.startswith(('NOC_LOGS_', 'NOC_SENTINEL_')): os.environ[key] = value
    old = ROOT / '.local/logs-dev'
    for name in ('data', 'journal'):
        target = STORAGE / name
        if any(target.iterdir()): raise RuntimeError('Migration target has retained data; recover rather than overwrite')
        if any(p.is_symlink() for p in (old / name).rglob('*')):
            raise RuntimeError('Retained log storage contains a symlink; no migration performed')
        shutil.copytree(old / name, target, dirs_exist_ok=True, symlinks=False)
        old_files = sorted(p for p in (old / name).rglob('*') if p.is_file())
        for source in old_files:
            if source.is_symlink() or digest(source) != digest(target / source.relative_to(old / name)):
                raise RuntimeError('Storage copy verification failed')
    setup.local.private_write(PROFILE, json.dumps({'directory': str(STORAGE), 'retention_days': 365}) + '\n')
    node = '/home/maverick/.nvm/versions/node/v24.16.0/bin/node'
    env = setup.command([node, '--input-type=module', '-e',
                         "import {localLogsEnvironment} from './scripts/local-logs.mjs'; console.log(JSON.stringify(localLogsEnvironment(process.cwd()+'/.local')))"])
    setup.local.private_write(old / 'runtime.json', env)

def native_queue():
    return STORAGE / 'native-log-queue' if QUEUE_PROFILE.exists() else DIRECTORY / 'log-queue'

def migrate_native_queue():
    if QUEUE_PROFILE.exists():
        if json.loads(setup.private_read(QUEUE_PROFILE)) != {'directory': str(STORAGE / 'native-log-queue')}:
            raise RuntimeError('Retained native queue location differs')
        return False
    old, target = DIRECTORY / 'log-queue', STORAGE / 'native-log-queue'
    private_tree(target)
    if any(target.iterdir()): raise RuntimeError('Native queue copy target has retained material; recover it before retrying')
    endpoint = setup.private_read(DIRECTORY / 'sentinel.yaml')
    old_value = 'directory: ' + json.dumps(str(old))
    if endpoint.count(old_value) != 1: raise RuntimeError('Endpoint queue location differs; no configuration replaced')
    setup.local.stop_project_noc(); setup.local.wait_local_ports()
    if any(p.is_symlink() for p in old.rglob('*')): raise RuntimeError('Retained native queue contains symlinks')
    shutil.copytree(old, target, dirs_exist_ok=True)
    identities = {}
    for source in sorted(p for p in old.rglob('*') if p.is_file()):
        expected = digest(source)
        if expected != digest(target / source.relative_to(old)): raise RuntimeError('Native queue copy verification failed')
        identities[str(source.relative_to(old))] = expected
    setup.local.private_write(DIRECTORY / 'native-queue-copy.json', json.dumps(identities, indent=2) + '\n')
    setup.local.private_write(DIRECTORY / 'sentinel.yaml', endpoint.replace(old_value, 'directory: ' + json.dumps(str(target))))
    setup.local.private_write(QUEUE_PROFILE, json.dumps({'directory': str(target)}) + '\n')
    return True

def managed(revision, inputs, journal):
    # Preserve the first API input's exact identity and scope.
    files = [file_input(DIRECTORY / 'api.log', 'aether-api-log-v1', 'live_recovery'), *inputs]
    result = {'schema_version': 1, 'revision': revision, 'system': {'enabled': False},
              'logs': {'enabled': True, 'poll_milliseconds': 1000, 'files': files, 'journals': []}}
    if journal:
        since = json.loads(setup.private_read(STATE, 1 << 20))['journal_live_since']
        result['logs']['journals'] = [{'id': 'host-journal-live-v1', 'units': [], 'all_units': True,
                                     'since': since, 'mode': 'live_recovery',
                                     'journalctl_path': '/usr/bin/journalctl'}]
    # JSON is valid YAML; the native parser canonicalizes and validates it.
    return json.dumps(result)

def approve(api, reviewer, base, agent, inputs, journal):
    detail = api.request(base + '/sentinel/agents/' + agent)
    configs = detail['configurations']
    active = next((c for c in configs if c['revision'] == detail['agent'].get('desired_config_revision')), None)
    # Idempotent final resume: do not use a new revision for an identical scope.
    if active:
        try:
            prior = json.loads(active['configuration_yaml'])
            desired = json.loads(managed(int(active['revision']), inputs, journal))
            if prior == desired: return active['revision']
        except json.JSONDecodeError: pass
    revision = max([int(c['revision']) for c in configs] + [0]) + 1
    raw = managed(revision, inputs, journal)
    candidate = DIRECTORY / 'host-candidate.json'
    endpoint = raw + '\n'  # Managed validation occurs at the real API boundary.
    setup.local.private_write(candidate, endpoint)
    api.request(base + '/sentinel/agents/' + agent + '/configurations', {'configuration_yaml': raw})
    reviewer.request(base + '/sentinel/agents/' + agent + f'/configurations/{revision}/approve', {})
    deadline = time.monotonic() + 90
    while time.monotonic() < deadline:
        detail = api.request(base + '/sentinel/agents/' + agent)['agent']
        if detail.get('applied_config_revision') == str(revision): return str(revision)
        time.sleep(1)
    raise RuntimeError('Approved host configuration not applied; retained previous identity/queue')

def completed(entries):
    entries = [entry for entry in entries if entry['bytes']]
    if not entries: return True
    # Atomic native replacement can unlink the opened prior inode before its
    # fstat. Retry the private read; do not weaken retained-file validation.
    for attempt in range(10):
        try:
            disk = json.loads(setup.private_read(native_queue() / 'state.json', 1 << 20))
            break
        except RuntimeError:
            if attempt == 9: raise
            time.sleep(0.05)
    positions = list(disk['positions'].values())
    return all(any(p['input_id'] == entry['id'] and p['offset'] >= entry['bytes'] for p in positions) for entry in entries)

def connect(restart=False):
    os.umask(0o077)
    if os.getuid() == 0: raise RuntimeError('Run this setup as the normal desktop user')
    state = json.loads(setup.private_read(DIRECTORY / 'enrollment.json'))
    migrate()
    queue_moved = migrate_native_queue()
    # Reuse an already rebuilt/running stack. First migration requires restart.
    api = setup.local.API()
    if restart or queue_moved or not api.ready(): api, _ = setup.restart_dev()
    api.login()
    reviewer, _ = setup.reviewer_api()
    discovered = inventory()
    retained = json.loads(setup.private_read(STATE, 1 << 20)) if STATE.exists() else {}
    retained.setdefault('journal_live_since', datetime.datetime.now(datetime.timezone.utc).isoformat())
    archives = {a['source']: a for a in retained.get('archives', [])}
    old_snapshots = {s['source']: s for s in retained.get('snapshots', [])}
    snapshots, current, unreadable = [], [], []
    for entry in discovered['files']:
        if not entry['readable']:
            unreadable.append(entry['path'])
            if not entry['historical']:
                identity = 'host-file-' + hashlib.sha256(entry['path'].encode()).hexdigest()[:24]
                current.append(file_input(entry['path'], identity, 'live_recovery'))
            continue
        if Path(entry['path']).parent.name == 'clickhouse-server' and entry['bytes'] > 64 << 20:
            if entry['path'] not in archives:
                archives[entry['path']] = archive_original(entry)
                retained['archives'] = list(archives.values())
                setup.local.private_write(STATE, json.dumps(retained, indent=2) + '\n')
            archive = archives[entry['path']]
            if not entry['historical']:
                identity = 'host-file-' + hashlib.sha256(entry['path'].encode()).hexdigest()[:24]
                item = file_input(entry['path'], identity, 'live_recovery')
                item.update(initial_offset=archive['bytes'], initial_sha256=archive['sha256'])
                current.append(item)
            continue
        if entry['historical']:
            snapshots.append(snapshot(entry))
        else:
            identity = 'host-file-' + hashlib.sha256(entry['path'].encode()).hexdigest()[:24]
            item = file_input(entry['path'], identity, 'live_recovery')
            prefix = old_snapshots.get(entry['path']) or current_snapshot(entry)
            if prefix:
                snapshots.append(prefix)
                item.update(initial_offset=prefix['bytes'], initial_sha256=prefix['source_sha256'])
            current.append(item)
    total = sum(s['bytes'] for s in snapshots)
    if total > MAX_TOTAL_BYTES: raise RuntimeError('Historical files exceed the reviewed 512 MiB staging budget')
    if len(snapshots) + len(current) + 2 > 120: raise RuntimeError('Host source/checkpoint count exceeds native capacity; no silent omission')
    journal = discovered['system_journal_readable']
    if len(current) + int(journal) + 1 >= 32: raise RuntimeError('Live host source count leaves no bounded historical input slots')
    base = '/api/v1/workspaces/' + state['workspace_id']
    slots = 32 - len(current) - int(journal) - 1
    snapshots.sort(key=lambda s: (0 if '/installer/' in s['source'] else 1 if '/apt/' in s['source'] else 2,
                                  0 if Path(s['source']).name in ('syslog', 'partman') else 1, s['source']))
    pending = [entry for entry in snapshots if not completed([entry])]
    evidence = {'captured_at': datetime.datetime.now(datetime.timezone.utc).isoformat(), 'storage': str(STORAGE),
                'retention_days': 365, 'discovery': discovered, 'snapshots': snapshots,
                'unreadable_files': unreadable, 'archives': list(archives.values()),
                'journal_live_since': retained['journal_live_since'],
                'journal_history_pending': 'All-units live collection starts at journal_live_since; older journal requires separately measured archive/import evidence under the one-million-event protected-original quota',
                'production_qualified': False}
    setup.local.private_write(STATE, json.dumps(evidence, indent=2) + '\n')
    # Keep every live source active while finite history uses the remaining
    # input slots. Current prefixes have already been preserved as snapshots.
    live_revision = approve(api, reviewer, base, state['agent_id'], current, journal)
    print(f'All readable current sources enabled at revision {live_revision}; {len(pending)} finite snapshots pending', flush=True)
    for start in range(0, len(pending), slots):
        batch = pending[start:start+slots]
        inputs = [*current, *[file_input(s['path'], s['id'], 'backfill') for s in batch]]
        revision = approve(api, reviewer, base, state['agent_id'], inputs, journal)
        deadline = time.monotonic() + 1800
        while not completed(batch):
            if not api.ready(): raise RuntimeError('Development stack stopped during backfill')
            if time.monotonic() >= deadline: raise RuntimeError('Backfill paused at retained checkpoints; inspect input/storage health')
            print(f'Host backfill revision {revision}: waiting for {len(batch)} retained file checkpoints', flush=True)
            time.sleep(10)
    revision = approve(api, reviewer, base, state['agent_id'], current, journal)
    evidence.update(revision=revision, finite_file_backfill_captured=completed(snapshots),
                    live_files=len(current), whole_journal_enabled=journal,
                    note='File checkpoints prove local durable capture; central receipt/index verification is separate. Missing/deleted history cannot be recovered. No firewall rules changed.')
    setup.local.private_write(STATE, json.dumps(evidence, indent=2) + '\n')
    print(json.dumps({k: evidence[k] for k in ('revision', 'live_files', 'whole_journal_enabled', 'finite_file_backfill_captured', 'unreadable_files')}, indent=2))

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--connect', action='store_true')
    parser.add_argument('--restart', action='store_true', help='Rebuild/restart the development stack before applying current collector contracts')
    parser.add_argument('--storage-directory', type=Path, help='Explicit new private storage destination; existing data is never overwritten')
    args = parser.parse_args()
    if args.storage_directory:
        if not args.storage_directory.is_absolute() or args.storage_directory.resolve() != args.storage_directory:
            raise RuntimeError('Storage directory must be a canonical absolute path')
        STORAGE = args.storage_directory
    elif PROFILE.exists():
        STORAGE = Path(json.loads(setup.private_read(PROFILE))['directory'])
    if args.connect: connect(args.restart)
    else: print(json.dumps(inventory(), indent=2))
