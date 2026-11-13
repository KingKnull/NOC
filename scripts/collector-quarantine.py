#!/usr/bin/env python3
"""Preserve an approved original spool and stage exact selected replay frames.

Linux renameat2 exchange only. Native replay is staged behind the restart fence;
no local release, delivery, deletion or rollback is performed. Inspection after
interruption never resumes a consumed claim.
"""
import argparse
import ctypes
from datetime import datetime, timezone
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tarfile
import time
import uuid

def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    result = importlib.util.module_from_spec(spec); spec.loader.exec_module(result)
    return result

authority = module('quarantine_authority', 'collector-authority.py')
export = module('quarantine_export', 'export-collector-wal.py')
host = authority.host
Error = host.Error
MAX_ARCHIVE = 256 << 20
MAX_SELECTION = 32 << 20
REBUILD_SEGMENT_BYTES = 16 << 20

def hashed(raw):
    return hashlib.sha256(raw).hexdigest()

def encoded(value):
    return (json.dumps(value, sort_keys=True, separators=(',', ':'), allow_nan=False) + '\n').encode()

def inventory(directory):
    try: return export.inventory(directory)
    except export.capacity.Unverified as error: raise Error(str(error)) from error

def framed_records(raw):
    # Validate canonical bounded length-prefix framing before finding the exact
    # complete frame bytes. No gob decoding or metric rewriting is performed.
    try: export.frames(raw)
    except export.capacity.Unverified as error: raise Error(str(error)) from error
    offset = 0
    while offset < len(raw):
        start = offset; size = 0; shift = 0
        while True:
            part = raw[offset]; offset += 1; size |= (part & 127) << shift
            if part < 128: break
            shift += 7
        offset += size
        yield raw[start:offset]

def record_identities(raw, output, first):
    return [{'output_id': output, 'index': first + number, 'frame_sha256': hashed(frame), 'disposition': 'quarantine'}
            for number, frame in enumerate(framed_records(raw))]

def selected_native(packet, raw, disposition):
    selection = authority.parse(raw); original = packet['selection']
    if (not isinstance(selection, dict) or set(selection) != set(original)
            or selection.get('format') != original['format'] or selection.get('archive_sha256') != original['archive_sha256']
            or selection.get('manifest_sha256') != original['manifest_sha256'] or selection.get('disposition') != disposition
            or not isinstance(selection.get('records'), list) or len(selection['records']) != len(original['records'])):
        raise Error('exact_complete_quarantine_selection_required')
    replay = {}; count = 0; cursor = 0
    for output, segments in packet['native'].items():
        new_index = first_index = 1; buffer = bytearray(); rebuilt = {}
        for segment, native_raw in segments.items():
            for frame in framed_records(native_raw):
                supplied = selection['records'][cursor]; expected = original['records'][cursor]; cursor += 1
                if (not isinstance(supplied, dict) or set(supplied) != set(expected) or type(supplied.get('index')) is not int
                        or any(supplied.get(k) != expected[k] for k in ('output_id', 'index', 'frame_sha256'))
                        or supplied.get('disposition') not in ('quarantine', 'replay')):
                    raise Error('exact_complete_quarantine_selection_required')
                if supplied['disposition'] == 'replay':
                    if buffer and len(buffer) + len(frame) > REBUILD_SEGMENT_BYTES:
                        rebuilt[f'{first_index:020d}'] = bytes(buffer); buffer.clear(); first_index = new_index
                    buffer.extend(frame); new_index += 1; count += 1
        if buffer: rebuilt[f'{first_index:020d}'] = bytes(buffer)
        if rebuilt: replay[output] = rebuilt
    if (disposition == 'quarantine_all' and count != 0
            or disposition == 'quarantine_selected' and not 0 < count < cursor
            or disposition not in ('quarantine_all', 'quarantine_selected')):
        raise Error('selection_disposition_counts_mismatch')
    if sum(len(parts) for parts in replay.values()) > export.MAX_FILES: raise Error('rebuild_segment_count_budget')
    return replay, count

def native_digest(native):
    return hashed(encoded({output: {name: hashed(raw) for name, raw in segments.items()} for output, segments in native.items()}))

def capture_packet(path, expected):
    if not isinstance(expected, str) or not host.SHA.fullmatch(expected): raise Error('invalid_archive_digest')
    raw = authority.external(path, MAX_ARCHIVE, secret=True)
    if hashed(raw) != expected: raise Error('archive_digest_changed')
    files = {}; total = 0
    # Read members directly, never extract names to disk. Reject extension
    # headers, links, directories, duplicates and unbounded declared sizes.
    with tarfile.open(fileobj=io.BytesIO(raw), mode='r:') as archive:
        for member in archive:
            if (len(files) >= 20000 or not member.isfile() or member.type != tarfile.REGTYPE
                    or member.pax_headers or member.name in files or member.name not in ('manifest.json', 'configuration.toml')
                    and not re.fullmatch(r'(native/output-[0-9]{4}/[0-9]{20}|batches/[0-9]{6}\.json)', member.name)
                    or member.size < 0 or member.size > MAX_ARCHIVE - total):
                raise Error('unsupported_or_oversized_archive_member')
            total += member.size
            stream = archive.extractfile(member)
            with stream: content = stream.read(member.size + 1)
            if len(content) != member.size: raise Error('incomplete_archive_member')
            files[member.name] = content
    if not {'manifest.json', 'configuration.toml'} <= files.keys(): raise Error('incomplete_native_archive')
    manifest = authority.parse(files['manifest.json'])
    if (not isinstance(manifest, dict) or manifest.get('format') != 'telegraf-1.40.3-native-capture-v1'
            or manifest.get('capture_status') != 'complete_observed_files'
            or type(manifest.get('native_record_count')) is not int
            or not 0 <= manifest['native_record_count'] <= export.MAX_RECORDS
            or type(manifest.get('native_bytes')) is not int
            or not 0 <= manifest['native_bytes'] <= export.MAX_BYTES
            or not isinstance(manifest.get('source_files'), list)
            or not 0 < len(manifest['source_files']) <= export.MAX_FILES
            or not isinstance(manifest.get('batch_files'), list)):
        raise Error('unsupported_native_manifest')
    expected_files = {'manifest.json', 'configuration.toml'}; native = {}; records = []; outputs = {}; native_bytes = 0
    for position, source in enumerate(manifest['source_files']):
        if (not isinstance(source, dict) or set(source) != {'archive_name', 'output_id', 'first_index', 'record_count', 'bytes', 'sha256'}
                or not isinstance(source['output_id'], str) or not re.fullmatch('[A-Za-z0-9_-]{1,64}', source['output_id'])
                or any(type(source[k]) is not int for k in ('first_index', 'record_count', 'bytes'))
                or not 1 <= source['first_index'] < 2**64):
            raise Error('invalid_native_source_identity')
        name = source['archive_name']; output = source['output_id']
        number = outputs.setdefault(output, len(outputs) + 1)
        if name != f'native/output-{number:04d}/{source["first_index"]:020d}' or name in expected_files or name not in files:
            raise Error('duplicate_or_mismatched_native_source')
        content = files[name]
        if len(content) != source['bytes'] or hashed(content) != source['sha256']: raise Error('native_archive_integrity_failed')
        ids = record_identities(content, output, source['first_index'])
        if len(ids) != source['record_count'] or source['first_index'] + len(ids) > 2**64:
            raise Error('native_count_or_index_mismatch')
        segments = native.setdefault(output, {})
        if segments:
            last_index, last_raw = next(reversed(segments.items()))
            if not last_raw or source['first_index'] != int(last_index) + export.frames(last_raw):
                raise Error('native_index_gap_or_nonterminal_empty_segment')
        segments[f'{source["first_index"]:020d}'] = content
        expected_files.add(name); native_bytes += len(content); records.extend(ids)
    if (list(outputs) != sorted(outputs) or len(records) != manifest['native_record_count']
            or len(records) > export.MAX_RECORDS or native_bytes != manifest['native_bytes']
            or type(manifest.get('native_output_count')) is not int or len(outputs) != manifest['native_output_count']
            or type(manifest.get('serialized_batch_count')) is not int
            or len(manifest['batch_files']) != manifest['serialized_batch_count']):
        raise Error('native_manifest_totals_mismatch')
    for number, batch in enumerate(manifest['batch_files'], 1):
        if (not isinstance(batch, dict) or set(batch) != {'archive_name', 'bytes', 'sha256'}
                or batch['archive_name'] != f'batches/{number:06d}.json' or type(batch['bytes']) is not int):
            raise Error('invalid_archive_batch_identity')
        name = batch['archive_name']
        if name not in files or batch['bytes'] != len(files[name]) or batch['sha256'] != hashed(files[name]):
            raise Error('archive_batch_integrity_failed')
        expected_files.add(name)
    if set(files) != expected_files: raise Error('unaccounted_archive_members')
    selection = {'format': 'collector-quarantine-selection-v1', 'archive_sha256': expected,
                 'manifest_sha256': hashed(files['manifest.json']), 'disposition': 'quarantine_all', 'records': records}
    return {'manifest': manifest, 'manifest_sha256': selection['manifest_sha256'], 'configuration': files['configuration.toml'],
            'native': native, 'selection': selection, 'archive_sha256': expected}

def exchange(parent, first, second):
    function = getattr(ctypes.CDLL(None, use_errno=True), 'renameat2', None)
    if function is None: raise Error('linux_atomic_exchange_unavailable')
    function.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    function.restype = ctypes.c_int
    if function(parent, first.encode('ascii'), parent, second.encode('ascii'), 2):
        code = ctypes.get_errno(); raise OSError(code, os.strerror(code))

class Tree:
    def __init__(self, spool, native):
        self.spool = spool; self.native = native; self.parent = self.root = None; self.outputs = {}
        try:
            self.parent = host.capacity.open_directory(spool.parent)
            parent_info = os.fstat(self.parent)
            if parent_info.st_uid != os.geteuid() or parent_info.st_mode & 0o022: raise Error('unsafe_spool_parent')
            self.root = os.open(spool.name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=self.parent)
            self.original = host.inode(os.fstat(self.root))
            if not host.private(os.fstat(self.root), True): raise Error('private_owned_spool_required')
            self.entries = inventory(self.root)
            if set(self.entries) != set(native): raise Error('spool_output_membership_changed')
            for output, segments in native.items():
                child = os.open(output, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=self.root)
                self.outputs[output] = (child, None)
                info = os.fstat(child)
                if not host.private(info, True) or info.st_dev != parent_info.st_dev or export.identity(info) != self.entries[output]:
                    raise Error('unsafe_or_changed_spool_output')
                entries = inventory(child)
                if set(entries) != set(segments): raise Error('spool_segment_membership_changed')
                self.outputs[output] = (child, entries)
            self.check(spool.name)
        except BaseException: self.close(); raise

    def check(self, name, tick=lambda: None, sync=False):
        tick()
        parent = host.capacity.open_directory(self.spool.parent)
        try:
            current_parent = os.fstat(parent)
            if (host.inode(current_parent) != host.inode(os.fstat(self.parent)) or current_parent.st_uid != os.geteuid()
                    or current_parent.st_mode & 0o022): raise Error('spool_parent_replaced_or_unsafe')
        finally: os.close(parent)
        current = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=self.parent)
        try:
            if host.inode(os.fstat(current)) != self.original or not host.private(os.fstat(current), True):
                raise Error('original_spool_path_replaced_or_unsafe')
        finally: os.close(current)
        if inventory(self.root) != self.entries: raise Error('spool_output_membership_changed')
        for output, (child, entries) in self.outputs.items():
            tick()
            if (inventory(child) != entries or export.identity(os.fstat(child)) != self.entries[output]
                    or export.identity(os.stat(output, dir_fd=self.root, follow_symlinks=False)) != self.entries[output]):
                raise Error('spool_output_replaced_or_changed')
            for segment, content in self.native[output].items():
                tick()
                fd = os.open(segment, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=child)
                with os.fdopen(fd, 'rb') as stream:
                    info = os.fstat(fd)
                    if (not host.private(info) or info.st_dev != self.original[0]
                            or export.identity(info) != entries[segment]): raise Error('unsafe_or_changed_native_original')
                    raw = stream.read(export.MAX_BYTES + 1)
                    if raw != content or export.identity(os.fstat(fd)) != entries[segment]: raise Error('original_native_bytes_changed')
                    if sync: os.fsync(fd)
            if inventory(child) != entries: raise Error('native_membership_changed_during_check')
            if sync: os.fsync(child)
        if inventory(self.root) != self.entries: raise Error('spool_changed_during_check')
        if host.inode(os.stat(name, dir_fd=self.parent, follow_symlinks=False)) != self.original:
            raise Error('original_spool_replaced_during_check')
        if sync: os.fsync(self.root)
        tick()

    def close(self):
        for child, _ in self.outputs.values(): os.close(child)
        self.outputs = {}
        if self.root is not None: os.close(self.root); self.root = None
        if self.parent is not None: os.close(self.parent); self.parent = None

class Quarantine:
    disposition = None
    def __init__(self, archive, selection):
        self.archive = archive; self.selection = selection; self.tree = None

    def __enter__(self): return self
    def __exit__(self, *args):
        if self.tree is not None: self.tree.close(); self.tree = None

    def prepare(self, guard, source, intent):
        plan = authority.parse(source['plan_json'])
        if source['operation'] != 'quarantine' or plan['disposition'] != self.disposition:
            raise Error('only_' + str(self.disposition) + '_is_supported')
        packet = capture_packet(self.archive, plan['archive_sha256'])
        manifest = packet['manifest']; raw_selection = authority.external(self.selection, MAX_SELECTION, secret=True)
        if (hashed(raw_selection) != plan['selection_sha256'] or packet['manifest_sha256'] != plan['manifest_sha256']
                or manifest['native_record_count'] != plan['native_record_count']
                or manifest['native_record_count'] != plan['quarantine_record_count'] + plan['replay_record_count']):
            raise Error('exact_complete_quarantine_selection_required')
        self.rebuilt, replay_count = selected_native(packet, raw_selection, self.disposition)
        if replay_count != plan['replay_record_count']: raise Error('selection_plan_counts_mismatch')
        raw_config, spool, actual = host.capacity.configuration(guard.config, {k: v for k, v in guard.actual.items() if k != 'buffer_mode'})
        if (packet['configuration'] != raw_config or plan['configuration_sha256'] != guard.actual['configuration_sha256']
                or any(manifest.get(k) != v for k, v in actual.items())): raise Error('archive_configuration_binding_changed')
        fenced = manifest.get('managed_fence', {})
        for phase in ('capture_start', 'capture_end'):
            value = fenced.get(phase, {})
            if (value.get('format') != 'collector-managed-capture-v1' or value.get('repair_id') != source['repair_id']
                    or value.get('fence_nonce') != guard.nonce or value.get('binding') != guard.actual
                    or value.get('boot_id') != host.boot_id() or value.get('locks') != guard.control.registry['locks']
                    or value.get('restart_fenced') is not True or value.get('managed_lease_exclusive') is not True):
                raise Error('matching_managed_capture_required')
        for name in ('quarantine-intent-', 'quarantine-complete-'):
            if host.read_json(guard.control.directory, name + source['id'] + '.json') is not None:
                raise Error('quarantine_already_started_inspect_without_resuming')
        self.tree = Tree(spool, packet['native']); self.packet = packet; self.plan = plan
        self.claim_intent = intent
        guard.evidence(actual)

    def execute(self, guard, source, claim):
        tree = self.tree
        deadline = guard.claim_monotonic_deadline
        def tick():
            if time.monotonic() >= deadline or datetime.now(timezone.utc) >= authority.utc(claim['valid_until']):
                raise Error('quarantine_claim_expired_preserve_fence')
            guard.evidence({k: v for k, v in guard.actual.items() if k != 'buffer_mode'})
        tick(); tree.check(tree.spool.name, tick, sync=True)
        stage_name = '.noc-quarantine-' + source['id']
        os.mkdir(stage_name, 0o700, dir_fd=tree.parent)
        stage = os.open(stage_name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=tree.parent)
        staged_tree = None
        try:
            replacement_inode = host.inode(os.fstat(stage))
            for output, segments in self.rebuilt.items():
                tick(); os.mkdir(output, 0o700, dir_fd=stage)
                child = os.open(output, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=stage)
                try:
                    for name, raw in segments.items():
                        tick(); fd = os.open(name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=child)
                        with os.fdopen(fd, 'wb') as stream: stream.write(raw); stream.flush(); os.fsync(stream.fileno())
                    os.fsync(child)
                finally: os.close(child)
            os.fsync(stage); os.fsync(tree.parent)
            staged_tree = Tree(tree.spool.with_name(stage_name), self.rebuilt)
            if staged_tree.original != replacement_inode: raise Error('replacement_stage_changed')
            journal = {'format': 'collector-quarantine-intent-v1', 'authority_id': source['id'], 'repair_id': source['repair_id'],
                       'plan_sha256': source['plan_sha256'], 'archive_sha256': self.plan['archive_sha256'],
                       'manifest_sha256': self.plan['manifest_sha256'], 'selection_sha256': self.plan['selection_sha256'],
                       'configuration_binding': guard.actual, 'fence_nonce': guard.nonce,
                       'fence_sha256': hashed(host.read_at(guard.control.directory, 'fence.json')),
                       'locks': guard.control.registry['locks'], 'boot_id': host.boot_id(),
                       'claim': claim, 'original_inode': tree.original, 'replacement_inode': replacement_inode,
                       'retained_name': stage_name, 'recorded_at': host.stamp(),
                       'native_record_count': self.plan['native_record_count']}
            if self.disposition == 'quarantine_selected':
                journal.update(format='collector-quarantine-intent-v2', disposition=self.disposition,
                               staged_replay_record_count=self.plan['replay_record_count'], replacement_sha256=native_digest(self.rebuilt))
            host.publish(guard.control.directory, 'quarantine-intent-' + source['id'] + '.json', journal)
            tree.check(tree.spool.name, tick)
            staged_tree.check(stage_name, tick)
            tick()
            # Both directory names change in one same-filesystem operation;
            # originals survive at the retained name even if the process dies.
            exchange(tree.parent, tree.spool.name, stage_name)
            os.fsync(tree.parent)
            tree.check(stage_name, tick)
            staged_tree.check(tree.spool.name, tick)
            tick()
            report = {'format': 'collector-quarantine-complete-v1', 'authority_id': source['id'], 'repair_id': source['repair_id'],
                      'journal_sha256': hashed(host.read_at(guard.control.directory, 'quarantine-intent-' + source['id'] + '.json')),
                      'plan_sha256': source['plan_sha256'], 'completed_at': host.stamp(),
                      'original_inode': tree.original, 'replacement_inode': replacement_inode, 'retained_name': stage_name,
                      'quarantined_record_count': self.plan['quarantine_record_count'], 'replayed_record_count': 0,
                      'host_execution_status': self.disposition + '_committed', 'local_fence_release_status': 'not_performed',
                      'managed_restart_fenced': True, 'scope': 'managed launchers and inherited lease holders only',
                      'global_source_quiescence': 'unverified', 'service_recovery_status': 'unverified', 'production_ready': False}
            if self.disposition == 'quarantine_selected':
                report.update(format='collector-quarantine-complete-v2', staged_replay_record_count=self.plan['replay_record_count'],
                              replacement_sha256=native_digest(self.rebuilt), wal_index_policy='contiguous_from_one_per_output',
                              original_index_evidence='exact_retained_selection', replay_delivery_status='not_started')
            host.publish(guard.control.directory, 'quarantine-complete-' + source['id'] + '.json', report)
            return report
        finally:
            if staged_tree is not None: staged_tree.close()
            os.close(stage)

class QuarantineAll(Quarantine):
    disposition = 'quarantine_all'

class QuarantineSelected(Quarantine):
    disposition = 'quarantine_selected'

def journal_at(directory, identifier):
    if not host.canonical_uuid(identifier): raise Error('invalid_quarantine_authority_id')
    journal = host.read_json(directory, 'quarantine-intent-' + identifier + '.json')
    base_fields = {'format', 'authority_id', 'repair_id', 'plan_sha256', 'archive_sha256', 'manifest_sha256',
                'selection_sha256', 'configuration_binding', 'fence_nonce', 'fence_sha256', 'locks', 'boot_id', 'claim',
                'original_inode', 'replacement_inode', 'retained_name', 'recorded_at', 'native_record_count'}
    selected = isinstance(journal, dict) and journal.get('format') == 'collector-quarantine-intent-v2'
    if (not isinstance(journal, dict) or journal.get('format') not in ('collector-quarantine-intent-v1', 'collector-quarantine-intent-v2')
            or set(journal) != base_fields | ({'disposition', 'staged_replay_record_count', 'replacement_sha256'} if selected else set())
            or journal.get('authority_id') != identifier or journal.get('retained_name') != '.noc-quarantine-' + identifier
            or type(journal.get('native_record_count')) is not int
            or not 0 <= journal['native_record_count'] <= export.MAX_RECORDS
            or any(not isinstance(journal[k], str) or not host.SHA.fullmatch(journal[k])
                   for k in ('plan_sha256', 'archive_sha256', 'manifest_sha256', 'selection_sha256', 'fence_sha256'))
            or any(not isinstance(journal[k], list) or len(journal[k]) != 2
                   or any(type(v) is not int or v < 0 for v in journal[k]) for k in ('original_inode', 'replacement_inode'))
            or journal['original_inode'] == journal['replacement_inode']):
        raise Error('bound_quarantine_journal_required')
    if selected and (journal['disposition'] != 'quarantine_selected' or type(journal['staged_replay_record_count']) is not int
            or not 0 < journal['staged_replay_record_count'] < journal['native_record_count']
            or not isinstance(journal['replacement_sha256'], str) or not host.SHA.fullmatch(journal['replacement_sha256'])):
        raise Error('bound_selected_quarantine_journal_required')
    return journal

def inspect_locked(guard, identifier, archive, selection):
    journal=journal_at(guard.control.directory,identifier)
    selected=journal["format"]=="collector-quarantine-intent-v2"
    retained = host.read_json(guard.control.directory, 'quarantine-intent-' + identifier + '.json')
    if (retained != journal or journal['configuration_binding'] != guard.actual or journal['repair_id'] != guard.fence['repair_id']
            or journal['locks'] != guard.control.registry['locks']
            or journal['fence_sha256'] != hashed(host.read_at(guard.control.directory, 'fence.json'))):
        raise Error('quarantine_journal_binding_changed')
    packet = capture_packet(archive, journal['archive_sha256'])
    selection_raw = authority.external(selection, MAX_SELECTION, secret=True)
    if (hashed(selection_raw) != journal['selection_sha256'] or packet['manifest_sha256'] != journal['manifest_sha256']
            or len(packet['selection']['records']) != journal['native_record_count']): raise Error('quarantine_inspection_evidence_changed')
    rebuilt, replay_count = selected_native(packet, selection_raw, 'quarantine_selected' if selected else 'quarantine_all')
    if selected and (replay_count != journal['staged_replay_record_count'] or native_digest(rebuilt) != journal['replacement_sha256']):
        raise Error('quarantine_rebuilt_binding_changed')
    raw, spool, _ = host.capacity.configuration(guard.config, {k: v for k, v in guard.actual.items() if k != 'buffer_mode'})
    if raw != packet['configuration']: raise Error('quarantine_archive_config_changed')
    parent = host.capacity.open_directory(spool.parent)
    try:
        current = host.inode(os.stat(spool.name, dir_fd=parent, follow_symlinks=False))
        saved = host.inode(os.stat(journal['retained_name'], dir_fd=parent, follow_symlinks=False))
        if (current, saved) == (journal['original_inode'], journal['replacement_inode']):
            outcome = 'exchange_not_observed'; original_path = spool; replacement_path = spool.with_name(journal['retained_name'])
        elif (current, saved) == (journal['replacement_inode'], journal['original_inode']):
            outcome = 'quarantine_exchange_observed'; original_path = spool.with_name(journal['retained_name']); replacement_path = spool
        else: raise Error('unexpected_quarantine_inode_mapping')
        replacement = Tree(replacement_path, rebuilt)
        try:
            if replacement.original != journal['replacement_inode']: raise Error('replacement_inode_changed')
            replacement.check(replacement_path.name)
        finally: replacement.close()
        tree = Tree(original_path, packet['native'])
        try:
            if tree.original != journal['original_inode']: raise Error('retained_original_inode_changed')
            tree.check(original_path.name)
        finally: tree.close()
        if (host.inode(os.stat(spool.name, dir_fd=parent, follow_symlinks=False)) != current
                or host.inode(os.stat(journal['retained_name'], dir_fd=parent, follow_symlinks=False)) != saved):
            raise Error('quarantine_mapping_changed_during_inspection')
    finally: os.close(parent)
    guard.evidence({k: v for k, v in guard.actual.items() if k != 'buffer_mode'})
    return {'format': 'collector-quarantine-inspection-v1', 'authority_id': identifier, 'observed_at': host.stamp(),
            'outcome': outcome, 'original_bytes_verified': True, 'replacement_empty_observed': not rebuilt,
            'replacement_native_bytes_verified': True, 'staged_replay_record_count': replay_count,
            'mutation_performed': False, 'claim_resumed': False, 'managed_restart_fenced': True,
            'local_fence_release_status': 'not_performed', 'scope': 'managed launchers and inherited lease holders only',
            'global_source_quiescence': 'unverified', 'service_recovery_status': 'unverified', 'production_ready': False}


def inspect(config, binding, control_root, identifier, archive, selection):
    with host.Control(control_root,binding["collector"],create=False) as control:
        journal=journal_at(control.directory,identifier)
    with host.CaptureGuard(config,binding,control_root,journal["fence_nonce"]) as guard:
        return inspect_locked(guard,identifier,archive,selection)

def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=['selection-all', 'quarantine-all', 'quarantine-selected', 'inspect'])
    for name in ('archive', 'selection', 'output', 'config', 'control-root', 'authorization', 'verifier', 'public-key', 'binary', 'ca', 'session-file'):
        parser.add_argument('--' + name, type=Path)
    for name in ('archive-sha256', 'collector', 'revision', 'configuration-sha256', 'authorization-sha256', 'verifier-sha256',
                 'key-id', 'binary-sha256', 'fence-observation', 'api-origin', 'workspace', 'installation', 'authority-id'):
        parser.add_argument('--' + name)
    args = parser.parse_args(argv)
    def require(*names):
        if any(getattr(args, name.replace('-', '_')) is None for name in names): raise Error('required_quarantine_arguments_missing')
    try:
        require('archive')
        if args.operation == 'selection-all':
            require('archive-sha256', 'output')
            packet = capture_packet(args.archive, args.archive_sha256)
            raw = encoded(packet['selection'])
            if len(raw) > MAX_SELECTION: raise Error('selection_byte_budget')
            parent = host.capacity.open_directory(args.output.parent)
            try:
                fd = os.open(args.output.name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=parent)
                with os.fdopen(fd, 'wb') as stream: stream.write(raw); stream.flush(); os.fsync(stream.fileno())
                os.fsync(parent)
            finally: os.close(parent)
            result = {'selection_sha256': hashed(raw), 'native_record_count': len(packet['selection']['records']), 'approval_granted': False}
        else:
            require('config', 'collector', 'revision', 'configuration-sha256', 'control-root', 'selection')
            binding = {'collector': args.collector, 'revision': args.revision, 'digest': args.configuration_sha256}
            if args.operation == 'inspect':
                require('authority-id')
                result = inspect(args.config, binding, args.control_root, args.authority_id, args.archive, args.selection)
            else:
                require('authorization', 'authorization-sha256', 'verifier', 'verifier-sha256', 'public-key', 'key-id',
                        'binary', 'binary-sha256', 'fence-observation', 'api-origin', 'ca', 'session-file', 'workspace', 'installation')
                executor_type = QuarantineAll if args.operation == 'quarantine-all' else QuarantineSelected
                with executor_type(args.archive, args.selection) as executor:
                    result = authority.claim(args.config, binding, args.control_root, args.authorization, args.authorization_sha256,
                        args.verifier, args.verifier_sha256, args.public_key, args.key_id, args.binary, args.binary_sha256,
                        args.fence_observation, args.api_origin, args.ca, args.session_file, args.workspace, args.installation, executor=executor)
        print(json.dumps(result, sort_keys=True)); return 0
    except Error as error:
        print('Collector quarantine incomplete: ' + str(error) + '. Preserve both directories, journals, claim intent and restart fence.', file=sys.stderr); return 2
    except (OSError, ValueError, TypeError, KeyError, AttributeError, tarfile.TarError, OverflowError, subprocess.SubprocessError):
        print('Collector quarantine incomplete. Preserve both directories, journals, claim intent and restart fence; inspect before any further action.', file=sys.stderr); return 2

if __name__ == '__main__': sys.exit(main())
