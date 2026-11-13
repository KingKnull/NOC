#!/usr/bin/env python3
"""Capture bounded Telegraf 1.40.3 native records into a new private offline archive.

Never opens the mutating WAL library, admits/replays samples or changes spools.
Capture of observed files cannot establish a stopped writer or a live queue.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import resource
import signal
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import uuid

spec = importlib.util.spec_from_file_location('wal_capacity_config', Path(__file__).with_name('check-collector-buffer.py'))
capacity = importlib.util.module_from_spec(spec)
spec.loader.exec_module(capacity)
MAX_BYTES = 64 << 20
MAX_RECORD = 1 << 20
MAX_RECORDS = 100000
MAX_FILES = 1024


def identity(info):
    return (info.st_dev, info.st_ino, info.st_mode, info.st_nlink, info.st_size, info.st_mtime_ns, info.st_ctime_ns)


def inventory(directory):
    found = {}
    with os.scandir(directory) as entries:
        for entry in entries:
            if len(found) >= MAX_FILES:
                raise capacity.Unverified('native_file_budget')
            found[entry.name] = identity(entry.stat(follow_symlinks=False))
    return found


def read_file(directory, name, expected, limit):
    descriptor = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
    with os.fdopen(descriptor, 'rb') as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or identity(info) != expected:
            raise capacity.Unverified('unsafe_or_changed_native_file')
        raw = stream.read(limit + 1)
        if len(raw) > limit or identity(os.fstat(stream.fileno())) != expected:
            raise capacity.Unverified('native_file_budget_or_change')
    return raw


def frames(raw):
    offset, count = 0, 0
    while offset < len(raw):
        size = 0
        for shift in range(0, 70, 7):
            if offset == len(raw):
                raise capacity.Unverified('truncated_native_frame')
            part = raw[offset]
            offset += 1
            size |= (part & 127) << shift
            if part < 128:
                if shift and part == 0:
                    raise capacity.Unverified('noncanonical_native_frame')
                break
        else:
            raise capacity.Unverified('invalid_native_frame')
        if size == 0 or size > MAX_RECORD or size > len(raw) - offset:
            raise capacity.Unverified('native_record_budget_or_truncation')
        offset += size
        count += 1
        if count > MAX_RECORDS:
            raise capacity.Unverified('native_record_count_budget')
    return count


def decoder_limits():
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    resource.setrlimit(resource.RLIMIT_AS, (2 << 30, 2 << 30))
    resource.setrlimit(resource.RLIMIT_CPU, (30, 30))
    resource.setrlimit(resource.RLIMIT_FSIZE, (128 << 20, 128 << 20))
    resource.setrlimit(resource.RLIMIT_NOFILE, (32, 32))


def decode(binary, digest, raw, revision):
    if not binary.is_absolute() or not re.fullmatch('[0-9a-f]{64}', digest):
        raise capacity.Unverified('invalid_decoder_binding')
    parent = capacity.open_directory(binary.parent)
    try:
        info = os.stat(binary.name, dir_fd=parent, follow_symlinks=False)
        if not stat.S_ISREG(info.st_mode) or info.st_mode & 0o022:
            raise capacity.Unverified('unsafe_decoder')
        descriptor = os.open(binary.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        with os.fdopen(descriptor, 'rb') as executable:
            if info.st_nlink != 1 or identity(os.fstat(descriptor)) != identity(info):
                raise capacity.Unverified('unsafe_or_changed_decoder')
            before = executable.read((32 << 20) + 1)
            if len(before) > 32 << 20 or hashlib.sha256(before).hexdigest() != digest:
                raise capacity.Unverified('decoder_binding_changed')
            if identity(os.fstat(descriptor)) != identity(info):
                raise capacity.Unverified('decoder_changed_during_capture')
            with tempfile.TemporaryFile() as input_file, tempfile.TemporaryFile() as output_file, tempfile.TemporaryFile() as error_file:
                input_file.write(raw)
                input_file.seek(0)
                # Linux executes the hashed open inode, even if an ancestor or
                # pathname is replaced between inspection and process launch.
                process = subprocess.Popen([str(binary), '--revision', revision], executable=f'/proc/self/fd/{descriptor}',
                                           pass_fds=(descriptor,), stdin=input_file, stdout=output_file,
                                           stderr=error_file, start_new_session=True, preexec_fn=decoder_limits,
                                           env={'LANG': 'C', 'GOMEMLIMIT': '64MiB'})
                try:
                    process.wait(timeout=35)
                except BaseException:
                    if process.poll() is None:
                        os.killpg(process.pid, signal.SIGKILL)
                    process.wait()
                    raise
                if process.returncode != 0:
                    raise capacity.Unverified('native_decode_incomplete')
                output_file.seek(0)
                encoded = output_file.read((128 << 20) + 1)
                if len(encoded) > 128 << 20:
                    raise capacity.Unverified('decoded_byte_budget')
            executable.seek(0)
            if (executable.read((32 << 20) + 1) != before or identity(os.fstat(descriptor)) != identity(info)
                    or identity(os.stat(binary.name, dir_fd=parent, follow_symlinks=False)) != identity(info)):
                raise capacity.Unverified('decoder_changed_during_capture')
        return [json.loads(line) for line in encoded.splitlines()]
    finally:
        os.close(parent)


def batch_files(metrics):
    batches, batch = [], []
    def encoded(items):
        return (json.dumps({'metrics': items}, ensure_ascii=False, allow_nan=False, separators=(',', ':')) + '\n').encode()
    for metric in metrics:
        if len(batch) == 100 or len(encoded(batch + [metric])) > 65536:
            if not batch:
                raise capacity.Unverified('serialized_metric_over_review_budget')
            batches.append(encoded(batch))
            batch = []
        batch.append(metric)
        if len(encoded(batch)) > 65536:
            raise capacity.Unverified('serialized_metric_over_review_budget')
    if batch:
        batches.append(encoded(batch))
    return batches


def publish(output, files, before_publish=None):
    parent = capacity.open_directory(output.parent)
    temporary = '.noc-wal-export-' + uuid.uuid4().hex
    descriptor = None
    try:
        descriptor = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=parent)
        with os.fdopen(descriptor, 'wb') as stream:
            descriptor = None
            with tarfile.open(fileobj=stream, mode='w') as archive:
                for name, raw in files.items():
                    header = tarfile.TarInfo(name)
                    header.size, header.mode = len(raw), 0o600
                    archive.addfile(header, io.BytesIO(raw))
            stream.flush()
            os.fsync(stream.fileno())
        # linkat refuses an existing file, directory or symlink atomically.
        if before_publish is not None:
            before_publish()
        os.link(temporary, output.name, src_dir_fd=parent, dst_dir_fd=parent, follow_symlinks=False)
        os.fsync(parent)
    finally:
        if descriptor is not None:
            os.close(descriptor)
        try:
            os.unlink(temporary, dir_fd=parent)
        except FileNotFoundError:
            pass
        os.close(parent)


def managed_observation(guard, binding):
    # Invoke the reviewed verifier, not a caller-supplied evidence method. The
    # verifier checks real retained descriptors, fdinfo locks and named state.
    # A fabricated object or JSON assertion cannot attest kernel ownership.
    module_spec = importlib.util.spec_from_file_location('wal_host_verifier', Path(__file__).with_name('collector-host.py'))
    verifier = importlib.util.module_from_spec(module_spec)
    module_spec.loader.exec_module(verifier)
    try:
        return verifier.CaptureGuard.evidence(guard, binding)
    except (verifier.Error, AttributeError, OSError, ValueError, TypeError, KeyError) as error:
        raise capacity.Unverified('managed_capture_guard_unverified') from error


def capture(config, output, binary, binding, binary_digest, managed_guard=None):
    started = time.monotonic()
    raw_config, spool, actual_binding = capacity.configuration(config, binding)
    managed_start = None
    if managed_guard is not None:
        # The host CLI supplies a live context holding both kernel locks. JSON
        # observations are never accepted as a substitute for that context.
        if not callable(getattr(managed_guard, 'evidence', None)):
            raise capacity.Unverified('managed_capture_requires_live_guard')
        managed_start = managed_observation(managed_guard, actual_binding)
    if not output.is_absolute() or output.is_relative_to(spool.parent.parent) or output.name in ('', '.', '..'):
        raise capacity.Unverified('invalid_export_destination')
    root = capacity.open_directory(spool)
    outputs, sources, files = [], [], {'configuration.toml': raw_config}
    seen, records, total_bytes = set(), 0, 0
    try:
        initial = inventory(root)
        if not initial:
            raise capacity.Unverified('uninitialized_native_spool')
        for number, name in enumerate(sorted(initial), 1):
            info = os.stat(name, dir_fd=root, follow_symlinks=False)
            if (not re.fullmatch('[A-Za-z0-9_-]{1,64}', name) or not stat.S_ISDIR(info.st_mode)
                    or info.st_dev != os.fstat(root).st_dev):
                raise capacity.Unverified('unsupported_native_output')
            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=root)
            try:
                segments = inventory(child)
                directory_identity = identity(os.fstat(child))
            except BaseException:
                os.close(child)
                raise
            outputs.append((child, name, segments, directory_identity))
            if identity(os.fstat(child)) != initial[name]:
                raise capacity.Unverified('native_directory_changed')
            previous_end = None
            if not segments:
                raise capacity.Unverified('uninitialized_native_output')
            for segment in sorted(segments):
                if not re.fullmatch('[0-9]{20}', segment) or not 1 <= int(segment) < 2**64:
                    raise capacity.Unverified('unsupported_native_recovery_file')
                expected = segments[segment]
                if expected[0] != os.fstat(root).st_dev or expected[:2] in seen:
                    raise capacity.Unverified('unsafe_native_identity')
                seen.add(expected[:2])
                raw = read_file(child, segment, expected, MAX_BYTES - total_bytes)
                count = frames(raw)
                if previous_end is not None and int(segment) != previous_end:
                    raise capacity.Unverified('native_segment_index_gap')
                if not count and segment != max(segments):
                    raise capacity.Unverified('empty_nonterminal_native_segment')
                previous_end = int(segment) + count
                if previous_end > 2**64:
                    raise capacity.Unverified('native_index_overflow')
                records += count
                total_bytes += len(raw)
                if records > MAX_RECORDS or len(sources) >= MAX_FILES or time.monotonic() - started > 60:
                    raise capacity.Unverified('native_capture_budget')
                archive_name = f'native/output-{number:04d}/{segment}'
                files[archive_name] = raw
                sources.append({'archive_name': archive_name, 'output_id': name, 'first_index': int(segment),
                                'record_count': count, 'bytes': len(raw), 'sha256': hashlib.sha256(raw).hexdigest()})
        metrics = decode(binary, binary_digest, b''.join(files[s['archive_name']] for s in sources), binding['config_revision'])
        if len(metrics) != records:
            raise capacity.Unverified('native_decoded_count_mismatch')
        batches = batch_files(metrics)
        for number, raw in enumerate(batches, 1):
            files[f'batches/{number:06d}.json'] = raw
        # Recheck every observed native file and all directory membership after
        # decoding. A mutating collector cannot be treated as a frozen queue.
        for child, name, entries, directory_identity in outputs:
            if inventory(child) != entries or identity(os.fstat(child)) != directory_identity:
                raise capacity.Unverified('native_directory_changed')
            for source in (s for s in sources if s['output_id'] == name):
                segment = source['archive_name'].rsplit('/', 1)[1]
                if hashlib.sha256(read_file(child, segment, entries[segment], MAX_BYTES)).hexdigest() != source['sha256']:
                    raise capacity.Unverified('native_file_changed')
            if identity(os.stat(name, dir_fd=root, follow_symlinks=False)) != initial[name]:
                raise capacity.Unverified('native_directory_replaced')
        if inventory(root) != initial or capacity.configuration(config, binding)[0] != raw_config or time.monotonic() - started > 60:
            raise capacity.Unverified('native_capture_changed_or_over_budget')
        current_root = capacity.open_directory(spool)
        try:
            if identity(os.fstat(current_root)) != identity(os.fstat(root)):
                raise capacity.Unverified('native_spool_replaced')
        finally:
            os.close(current_root)
        clocks = [m['timestamp'] for m in metrics]
        manifest = {'format': 'telegraf-1.40.3-native-capture-v1', 'recorded_at': datetime.now(timezone.utc).isoformat(),
                    **actual_binding, 'decoder_sha256': binary_digest, 'capture_status': 'complete_observed_files',
                    'native_output_count': len(outputs), 'native_record_count': records, 'native_bytes': total_bytes,
                    'source_files': sources, 'serialized_batch_count': len(batches),
                    'batch_files': [{'archive_name': name, 'bytes': len(raw), 'sha256': hashlib.sha256(raw).hexdigest()}
                                    for name, raw in files.items() if name.startswith('batches/')],
                    'captured_oldest_timestamp_ns': min(clocks) if clocks else None,
                    'captured_newest_timestamp_ns': max(clocks) if clocks else None,
                    'source_quiescence': 'not_established', 'live_queue_empty_status': 'unverified',
                    'live_backlog_age_status': 'unverified', 'admission_status': 'not_attempted',
                    'repair_authorization': 'not_granted', 'production_ready': False}
        if managed_guard is not None:
            manifest['managed_fence'] = {'capture_start': managed_start,
                                         'capture_end': managed_observation(managed_guard, actual_binding)}
        files['manifest.json'] = (json.dumps(manifest, indent=2) + '\n').encode()
        publish(output, files, None if managed_guard is None else lambda: managed_observation(managed_guard, actual_binding))
        return manifest
    finally:
        for child, *_ in outputs:
            os.close(child)
        os.close(root)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--config', required=True, type=Path)
    parser.add_argument('--configuration-sha256', required=True)
    parser.add_argument('--collector', required=True)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--decoder', required=True, type=Path)
    parser.add_argument('--decoder-sha256', required=True)
    parser.add_argument('--output', required=True, type=Path, help='New private native/batch TAR; refuses overwrite')
    args = parser.parse_args(argv)
    try:
        binding = {'configuration_sha256': args.configuration_sha256, 'collector_id': args.collector, 'config_revision': args.revision}
        manifest = capture(args.config, args.output, args.decoder, binding, args.decoder_sha256)
        print(f"Captured {manifest['native_record_count']} observed native records in {manifest['serialized_batch_count']} review batches. Live queue, delivery and repair remain unverified.")
        return 0
    except capacity.Unverified as error:
        print('Native capture did not complete: ' + str(error) + '. Preserve the source spool.', file=sys.stderr)
        return 2
    except (OSError, ValueError, TypeError, KeyError, capacity.Unverified, subprocess.SubprocessError):
        print('Native capture did not complete. Preserve the source spool; check configuration, format, decoder, budgets and a new private destination.', file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
