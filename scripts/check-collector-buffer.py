#!/usr/bin/env python3
"""Inspect local Telegraf disk-buffer capacity without reading WAL contents or changing collection."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import sys
import time
import tomllib
import uuid


class Unverified(Exception):
    pass


def open_directory(path):
    path = Path(path)
    if not path.is_absolute() or '..' in path.parts:
        raise Unverified('invalid_buffer_path')
    descriptor = os.open('/', os.O_RDONLY | os.O_DIRECTORY)
    try:
        for component in path.parts[1:]:
            child = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=descriptor)
            os.close(descriptor)
            descriptor = child
        return descriptor
    except BaseException:
        os.close(descriptor)
        raise


def scan(directory, max_entries, deadline_seconds, max_depth=16):
    started = time.monotonic()
    observed = {'entries': 0, 'files': 0, 'logical_bytes': 0, 'allocated_bytes': 0,
                'directory_allocated_bytes': os.fstat(directory).st_blocks * 512}
    device = os.fstat(directory).st_dev
    seen = set()

    def visit(descriptor, depth):
        if depth > max_depth:
            raise Unverified('scan_depth_exceeded')
        with os.scandir(descriptor) as entries:
            for entry in entries:
                observed['entries'] += 1
                if observed['entries'] > max_entries or time.monotonic() - started > deadline_seconds:
                    raise Unverified('scan_budget_exceeded')
                info = entry.stat(follow_symlinks=False)
                if info.st_dev != device or stat.S_ISLNK(info.st_mode):
                    raise Unverified('unsafe_buffer_entry')
                identity = (info.st_dev, info.st_ino)
                if identity in seen:
                    raise Unverified('repeated_buffer_identity')
                seen.add(identity)
                if stat.S_ISDIR(info.st_mode):
                    observed['directory_allocated_bytes'] += info.st_blocks * 512
                    child = os.open(entry.name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=descriptor)
                    try:
                        actual = os.fstat(child)
                        if (actual.st_dev, actual.st_ino) != identity:
                            raise Unverified('buffer_changed_during_scan')
                        visit(child, depth + 1)
                    finally:
                        os.close(child)
                elif stat.S_ISREG(info.st_mode):
                    observed['files'] += 1
                    observed['logical_bytes'] += info.st_size
                    observed['allocated_bytes'] += info.st_blocks * 512
                else:
                    raise Unverified('unsafe_buffer_entry')

    visit(directory, 0)
    if time.monotonic() - started > deadline_seconds:
        raise Unverified('scan_budget_exceeded')
    space = os.fstatvfs(directory)
    if time.monotonic() - started > deadline_seconds:
        raise Unverified('scan_budget_exceeded')
    observed['available_filesystem_bytes'] = space.f_bavail * space.f_frsize
    observed['available_filesystem_inodes'] = space.f_favail
    observed['duration_seconds'] = round(time.monotonic() - started, 6)
    return observed


def configuration(config, expected_binding=None):
    descriptor = os.open(config, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(descriptor, 'rb') as stream:
        before = os.fstat(stream.fileno())
        if not stat.S_ISREG(before.st_mode):
            raise Unverified('invalid_configuration')
        raw = stream.read(65537)
        after = os.fstat(stream.fileno())
    if (before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns, before.st_ctime_ns) != (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_ctime_ns):
        raise Unverified('configuration_changed_during_read')
    if len(raw) > 65536:
        raise Unverified('configuration_over_budget')
    definition = tomllib.loads(raw.decode('utf8'))
    agent = definition.get('agent', {})
    path = Path(agent.get('buffer_directory', ''))
    revision = definition.get('global_tags', {}).get('noc_config_revision', '')
    if agent.get('buffer_strategy') != 'disk' or agent.get('buffer_disk_sync') is not True or not isinstance(revision, str) or not re.fullmatch('[0-9a-f]{64}', revision) or path.name != revision or path.parent.parent.name != 'buffer':
        raise Unverified('invalid_buffer_configuration')
    collector = str(uuid.UUID(path.parent.name))
    if collector != path.parent.name:
        raise Unverified('invalid_collector_identity')
    binding = dict(configuration_sha256=hashlib.sha256(raw).hexdigest(), collector_id=collector, config_revision=revision)
    if expected_binding is not None and (not isinstance(expected_binding, dict)
            or set(expected_binding) != set(binding)
            or any(binding[key] != value for key, value in expected_binding.items())):
        raise Unverified('configuration_binding_changed')
    return raw, path, binding


def check(config, storage_budget_bytes, reserve_free_bytes, max_entries=10000, deadline_seconds=5, expected_binding=None):
    result = {'status': 'unverified', 'recorded_at': datetime.now(timezone.utc).isoformat(),
              'scope': 'Local filesystem capacity only; no queue emptiness, sample freshness, delivery or device-health verification',
              'declared_limits': {'storage_budget_bytes': storage_budget_bytes, 'reserve_free_bytes': reserve_free_bytes},
              'sample_age_verification': 'unverified', 'queue_empty_verification': 'unverified',
              'enforces_quota': False, 'observation': None}
    try:
        if not all(type(value) is int for value in (storage_budget_bytes, reserve_free_bytes, max_entries)) or min(storage_budget_bytes, reserve_free_bytes, max_entries) < 1 or max_entries > 100000 or not 0 < deadline_seconds <= 30:
            raise Unverified('invalid_limits')
        _, path, binding = configuration(config, expected_binding)
        result.update(binding)
        descriptor = open_directory(path)
        try:
            observed = scan(descriptor, max_entries, deadline_seconds)
        finally:
            os.close(descriptor)
        result['observation'] = observed
        used = max(observed['logical_bytes'], observed['allocated_bytes']) + observed['directory_allocated_bytes']
        observed['observed_headroom_ceiling_bytes'] = min(max(0, storage_budget_bytes - used), max(0, observed['available_filesystem_bytes'] - reserve_free_bytes))
        attention = used >= storage_budget_bytes or observed['available_filesystem_bytes'] <= reserve_free_bytes or observed['available_filesystem_inodes'] == 0
        result['status'] = 'capacity_attention' if attention else 'capacity_within_declared_limits'
    except Unverified as error:
        result['error_class'] = str(error)
    except (OSError, ValueError, TypeError, AttributeError):
        result['error_class'] = 'inspection_unavailable'
    return result


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--config', required=True, type=Path)
    parser.add_argument('--storage-budget-bytes', required=True, type=int)
    parser.add_argument('--reserve-free-bytes', required=True, type=int)
    parser.add_argument('--output', type=Path, help='New private evidence file; refuses overwrite')
    args = parser.parse_args(argv)
    try:
        if args.output and args.output.exists():
            raise FileExistsError()
        result = check(args.config, args.storage_budget_bytes, args.reserve_free_bytes)
        raw = json.dumps(result, indent=2) + '\n'
        if args.output:
            descriptor = os.open(args.output, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(descriptor, 'w') as stream:
                stream.write(raw)
                stream.flush()
                os.fsync(stream.fileno())
        print(raw, end='')
        return {'capacity_within_declared_limits': 0, 'capacity_attention': 1, 'unverified': 2}[result['status']]
    except OSError:
        print('Capacity evidence could not be written. Check permissions and use a new output file.', file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
