#!/usr/bin/env python3
"""Bounded private file operations for the disposable PostgreSQL WAL drill.

No deployment integration or production targets. PostgreSQL's archive/restore
commands call this frozen helper in a predeclared /var/tmp/noc-pitr-* directory.
The independent caller retains the inventory/bundle digest before recovery.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import tarfile
import tempfile
import time

MAX_BYTES = 1 << 30
WAL_NAME = re.compile(r'(?:[0-9A-F]{24}|[0-9A-F]{8}\.history|[0-9A-F]{24}\.[0-9A-F]{8}\.backup)')


def digest(path):
    result = hashlib.sha256()
    with path.open('rb') as stream:
        for block in iter(lambda: stream.read(1 << 20), b''):
            result.update(block)
    return result.hexdigest()


def private_root(path):
    if not path.is_absolute() or path.resolve() != path or path.parent != Path('/var/tmp') or not re.fullmatch(r'noc-pitr-[a-zA-Z0-9_-]+', path.name):
        raise ValueError('owned private PITR directory required')
    info = path.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise ValueError('private directory ownership/mode differs')


def regular(path, limit=MAX_BYTES):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077 or info.st_size > limit:
        raise ValueError('private bounded regular artifact required')
    return info


def sync_directory(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def copy(source, destination, exclusive):
    regular(source, 16 << 20)
    temporary = None
    try:
        fd, name = tempfile.mkstemp(prefix='.pitr-copy-', dir=destination.parent)
        temporary = Path(name)
        with os.fdopen(fd, 'wb') as out, source.open('rb') as inp:
            for block in iter(lambda: inp.read(1 << 20), b''):
                out.write(block)
            out.flush()
            os.fsync(out.fileno())
        if digest(source) != digest(temporary):
            raise ValueError('copy differs from immutable source')
        if exclusive:
            try:
                os.link(temporary, destination)
            except FileExistsError:
                regular(destination)
                if digest(destination) != digest(temporary):
                    raise ValueError('archive name already has different content')
        else:
            os.replace(temporary, destination)
        sync_directory(destination.parent)
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)


def inventory(directory):
    result, total = {}, 0
    for parent, directories, files in os.walk(directory, followlinks=False):
        for name in directories:
            info = (Path(parent) / name).lstat()
            if not stat.S_ISDIR(info.st_mode) or info.st_mode & 0o077:
                raise ValueError('unsafe bundle directory')
        for name in files:
            path = Path(parent) / name
            info = regular(path)
            total += info.st_size
            if total > MAX_BYTES or len(result) >= 10000:
                raise ValueError('lab bundle exceeds declared census/budget')
            result[str(path.relative_to(directory))] = {'bytes': info.st_size, 'sha256': digest(path)}
    return dict(sorted(result.items()))


def manifest(root, expected):
    path = root / 'bundle-inventory.json'
    regular(path, 4 << 20)
    if not expected or not re.fullmatch(r'[0-9a-f]{64}', expected) or digest(path) != expected:
        raise ValueError('independently expected inventory digest required')
    value = json.loads(path.read_text())
    if value.get('schema_version') == 1 and value.get('kind') == 'noc.physical-archive-inventory':
        # Product extraction admitted this exact canonical inventory against its
        # independently signed archive/base. This helper only copies reviewed
        # WAL into an owned target; it does not authenticate product admission.
        entries = value.get('entries')
        if not isinstance(entries, list) or not 5 <= len(entries) <= 20000:
            raise ValueError('bounded product inventory entries required')
        base, wal = {}, {}
        for entry in entries:
            if entry.get('kind') != 'file':
                continue
            name = entry.get('path', '')
            if name.startswith('base-backup/'):
                base[name[len('base-backup/'):]] = {'bytes': entry['bytes'], 'sha256': entry['sha256']}
            elif name.startswith('wal-complete/') and WAL_NAME.fullmatch(name[len('wal-complete/'):]):
                wal[name[len('wal-complete/'):]] = {'bytes': entry['bytes'], 'sha256': entry['sha256']}
            else:
                raise ValueError('unsupported product inventory namespace')
        if not base or not wal:
            raise ValueError('complete product base/WAL inventory required')
        return {'base_files': base, 'wal_files': wal, 'product_inventory': True}
    if value.get('format') != 'pitr-lab-bundle-inventory-v1' or value.get('production_release') is not False:
        raise ValueError('unsupported lab inventory')
    return value


def archive(root, source, name):
    if not WAL_NAME.fullmatch(name):
        raise ValueError('unsupported archive name')
    resolved = source.resolve()
    if resolved != root / 'pg-source' / 'pg_wal' / name:
        raise ValueError('archive source outside owned primary WAL')
    copy(resolved, root / 'wal-complete' / name, exclusive=True)


def restore(root, source, name, destination, expected, wait_name=None):
    if not WAL_NAME.fullmatch(name) or source not in [root / 'wal-complete', root / 'wal-missing', root / 'wal-corrupt']:
        raise ValueError('owned archive/name required')
    # PostgreSQL asks for RECOVERYXLOG/RECOVERYHISTORY temporary paths, not
    # necessarily the requested final WAL name. Never target the live source.
    resolved = destination.resolve()
    if resolved.parent.name != 'pg_wal' or resolved.parent.parent.parent != root / 'targets' or resolved.name not in ('RECOVERYXLOG', 'RECOVERYHISTORY'):
        raise ValueError('restore path outside predeclared target WAL')
    if wait_name is not None:
        if not WAL_NAME.fullmatch(wait_name) or resolved.parent.parent.name != 'manual':
            raise ValueError('manual-pause gate is restricted to the owned manual clone')
        if name == wait_name:
            gate = root / 'manual-replay-gate'
            deadline = time.monotonic() + 30
            while gate.exists():
                regular(gate, 1)
                if time.monotonic() > deadline:
                    raise ValueError('manual-pause lab gate expired')
                time.sleep(0.05)
    row = manifest(root, expected)['wal_files'].get(name)
    if row is None:
        raise FileNotFoundError('requested WAL absent from retained inventory')
    path = source / name
    info = regular(path, 16 << 20)
    if info.st_size != row['bytes'] or digest(path) != row['sha256']:
        raise ValueError('requested WAL differs from trusted inventory')
    copy(path, resolved, exclusive=False)


def pack(root):
    base, wal = inventory(root / 'base-backup'), inventory(root / 'wal-complete')
    if not base or not wal or any(not WAL_NAME.fullmatch(n) for n in wal):
        raise ValueError('complete nonempty base/WAL inventory required')
    value = {'format': 'pitr-lab-bundle-inventory-v1', 'base_files': base, 'wal_files': wal, 'production_release': False}
    with (root / 'bundle-inventory.json').open('x') as out:
        json.dump(value, out, sort_keys=True, separators=(',', ':'))
        out.flush(); os.fsync(out.fileno())
    with (root / 'bundle.tar.gz').open('xb') as output, tarfile.open(fileobj=output, mode='w:gz') as bundle:
        bundle.add(root / 'base-backup', arcname='base-backup')
        bundle.add(root / 'wal-complete', arcname='wal-complete')
    if inventory(root / 'base-backup') != base or inventory(root / 'wal-complete') != wal:
        raise ValueError('backup changed during bundle capture')
    return {'inventory_sha256': digest(root / 'bundle-inventory.json'), 'bundle_sha256': digest(root / 'bundle.tar.gz'), 'base_files': len(base), 'wal_files': len(wal)}


def unpack(root, expected, bundle_digest):
    value = manifest(root, expected)
    path = root / 'recovered.tar.gz'; regular(path)
    if not bundle_digest or not re.fullmatch(r'[0-9a-f]{64}', bundle_digest) or digest(path) != bundle_digest:
        raise ValueError('recovered bundle differs from independently retained digest')
    destination = root / 'recovered'
    destination.mkdir(mode=0o700)
    expected_files = {prefix + '/' + name: row for prefix, key in [('base-backup', 'base_files'), ('wal-complete', 'wal_files')] for name, row in value[key].items()}
    seen, total = set(), 0
    with tarfile.open(path, 'r:gz') as bundle:
        for member in bundle:
            relative = Path(member.name)
            if relative.is_absolute() or str(relative) != member.name or '..' in relative.parts or not relative.parts or relative.parts[0] not in ('base-backup', 'wal-complete'):
                raise ValueError('bundle path escaped owned destination')
            target = destination / relative
            if member.isdir():
                target.mkdir(parents=True, exist_ok=True, mode=0o700)
                continue
            if not member.isfile() or member.name not in expected_files or member.name in seen:
                raise ValueError('unlisted/duplicate/special bundle member')
            row = expected_files[member.name]
            total += member.size
            if member.size != row['bytes'] or total > MAX_BYTES:
                raise ValueError('bundle size/census differs')
            target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
            with bundle.extractfile(member) as inp, target.open('xb') as out:
                for block in iter(lambda: inp.read(1 << 20), b''):
                    out.write(block)
            if digest(target) != row['sha256']:
                raise ValueError('recovered bundle member differs')
            seen.add(member.name)
    if seen != set(expected_files):
        raise ValueError('recovered bundle missing files')
    return {'recovered_files': len(seen), 'exact_inventory_verified': True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('--action', required=True, choices=['archive', 'restore', 'pack', 'unpack'])
    parser.add_argument('--source', type=Path)
    parser.add_argument('--name')
    parser.add_argument('--destination', type=Path)
    parser.add_argument('--expected-inventory')
    parser.add_argument('--expected-bundle')
    parser.add_argument('--wait-name')
    args = parser.parse_args()
    old = os.umask(0o077)
    try:
        private_root(args.root)
        if args.action == 'archive':
            archive(args.root, args.source, args.name); value = {'archived': True}
        elif args.action == 'restore':
            restore(args.root, args.source, args.name, args.destination, args.expected_inventory, args.wait_name); value = {'restored': True}
        elif args.action == 'pack':
            value = pack(args.root)
        else:
            value = unpack(args.root, args.expected_inventory, args.expected_bundle)
        if args.action in ('pack', 'unpack'):
            print(json.dumps(value))
        return 0
    except (OSError, ValueError, TypeError, tarfile.TarError) as error:
        print('Private PITR file operation refused: ' + str(error), file=__import__('sys').stderr)
        return 1
    finally:
        os.umask(old)


if __name__ == '__main__':
    raise SystemExit(main())
