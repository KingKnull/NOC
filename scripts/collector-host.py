#!/usr/bin/env python3
"""Manage the reviewed collector launch path and retain local restart fences.

Linux only. No spool repair, replay, repair-fence release or API approval occurs
here. An enrolled storage guard resumes only its own local stop intent.
Direct launches/privileged host changes are outside the managed lease contract.
"""
import argparse
import base64
import ctypes
import errno
from contextlib import contextmanager
from datetime import datetime, timezone
import fcntl
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import resource
import signal
import stat
import subprocess
import sys
import tempfile
import threading
import time
import tomllib
import uuid

spec = importlib.util.spec_from_file_location('host_capacity', Path(__file__).with_name('check-collector-buffer.py'))
capacity = importlib.util.module_from_spec(spec)
spec.loader.exec_module(capacity)
Error = capacity.Unverified
SHA = re.compile('[0-9a-f]{64}')
SUPPORTED_VERSION = 'Telegraf 1.40.3 '


def stamp():
    return datetime.now(timezone.utc).isoformat()


def unique(pairs):
    value = {}
    for key, item in pairs:
        if key in value:
            raise Error('duplicate_control_field')
        value[key] = item
    return value


def ident(info):
    return (info.st_dev, info.st_ino, info.st_mode, info.st_nlink, info.st_size, info.st_mtime_ns, info.st_ctime_ns)


def inode(info):
    return [info.st_dev, info.st_ino]


def exclusive_held(descriptor, expected):
    info = os.fstat(descriptor)
    if inode(info) != expected:raise Error('held_lock_identity_changed')
    # Linux fdinfo describes this open-file description's flock, rather than
    # merely reporting that somebody has locked the named inode.
    with open(f'/proc/self/fdinfo/{descriptor}', 'r') as stream:
        raw = stream.read(4097)
    if len(raw) > 4096:raise Error('lock_observation_budget')
    for line in raw.splitlines():
        fields = line.split()
        if (len(fields) == 9 and fields[0] == 'lock:' and fields[2:5] == ['FLOCK','ADVISORY','WRITE']
                and fields[5] == str(os.getpid()) and fields[7:] == ['0','EOF']):
            device = fields[6].split(':')
            if (len(device) == 3 and [int(device[0],16),int(device[1],16),int(device[2])]
                    == [os.major(info.st_dev),os.minor(info.st_dev),info.st_ino]):
                return
    raise Error('managed_exclusive_lock_not_held')


def canonical_uuid(value):
    try:return isinstance(value, str) and str(uuid.UUID(value)) == value
    except (ValueError,AttributeError):return False


def private(info, directory=False):
    return (stat.S_ISDIR(info.st_mode) if directory else stat.S_ISREG(info.st_mode)) and info.st_uid == os.geteuid() and not info.st_mode & 0o077 and (directory or info.st_nlink == 1)


def read_at(directory, name, limit=65536):
    fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
    with os.fdopen(fd, 'rb') as stream:
        before = os.fstat(fd)
        if not private(before):
            raise Error('unsafe_control_file')
        raw = stream.read(limit + 1)
        if len(raw) > limit or ident(before) != ident(os.fstat(fd)):
            raise Error('changed_or_oversized_control_file')
    return raw


def read_json(directory, name):
    try:
        value = json.loads(read_at(directory, name), object_pairs_hook=unique)
    except FileNotFoundError:
        return None
    if not isinstance(value, dict):
        raise Error('invalid_control_object')
    return value


def publish(directory, name, value, replace=False):
    raw = (json.dumps(value, sort_keys=True, separators=(',', ':'), allow_nan=False) + '\n').encode()
    if len(raw) > 65536:
        raise Error('control_byte_budget')
    temporary = '.host-' + uuid.uuid4().hex
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=directory)
    try:
        with os.fdopen(fd, 'wb') as stream:
            stream.write(raw);stream.flush();os.fsync(stream.fileno())
        if replace:
            # Replacement is only used for transient running metadata, under
            # the coordination lock. A fence is never overwritten or deleted.
            previous = read_json(directory, name)
            if previous is not None:
                os.replace(temporary, name, src_dir_fd=directory, dst_dir_fd=directory)
            else:
                os.link(temporary, name, src_dir_fd=directory, dst_dir_fd=directory, follow_symlinks=False)
        else:
            os.link(temporary, name, src_dir_fd=directory, dst_dir_fd=directory, follow_symlinks=False)
        os.fsync(directory)
    finally:
        try:
            os.unlink(temporary, dir_fd=directory)
            os.fsync(directory)
        except FileNotFoundError:pass


def configuration(path, collector, revision, digest):
    if str(uuid.UUID(collector)) != collector or not SHA.fullmatch(revision) or not SHA.fullmatch(digest) or not path.is_absolute():
        raise Error('invalid_host_binding')
    parent = capacity.open_directory(path.parent)
    try:
        fd = os.open(path.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        with os.fdopen(fd, 'rb') as stream:
            before = os.fstat(fd)
            if not stat.S_ISREG(before.st_mode) or before.st_nlink != 1 or before.st_mode & 0o022:
                raise Error('unsafe_configuration')
            raw = stream.read(65537)
            if len(raw) > 65536 or ident(before) != ident(os.fstat(fd)) or hashlib.sha256(raw).hexdigest() != digest:
                raise Error('configuration_binding_changed')
    finally:
        os.close(parent)
    parsed = tomllib.loads(raw.decode('utf8'))
    agent = parsed.get('agent', {})
    mode = agent.get('buffer_strategy', 'memory')
    if parsed.get('global_tags', {}).get('noc_config_revision') != revision or mode not in ('memory', 'disk'):
        raise Error('unsupported_configuration')
    if mode == 'disk':
        _, spool, binding = capacity.configuration(path, {'collector_id': collector, 'config_revision': revision, 'configuration_sha256': digest})
        if agent.get('buffer_disk_sync') is not True or spool.parent.parent.name != 'buffer':
            raise Error('invalid_disk_binding')
    return raw, {'collector_id': collector, 'config_revision': revision, 'configuration_sha256': digest, 'buffer_mode': mode}


def control_location(raw, root):
    if not root.is_absolute() or '..' in root.parts or root.name in ('', '.', '..'):
        raise Error('invalid_control_root')
    agent = tomllib.loads(raw.decode('utf8')).get('agent', {})
    if 'buffer_directory' in agent:
        spool = Path(agent['buffer_directory'])
        if not spool.is_absolute() or '..' in spool.parts:
            raise Error('invalid_buffer_path')
        tree = spool.parent.parent if agent.get('buffer_strategy') == 'disk' else spool
        if root.is_relative_to(tree):
            raise Error('control_root_inside_buffer_tree')


def valid_binding(binding):
    return (isinstance(binding, dict)
            and set(binding) == {'collector_id', 'config_revision', 'configuration_sha256', 'buffer_mode'}
            and canonical_uuid(binding['collector_id'])
            and isinstance(binding['config_revision'], str) and SHA.fullmatch(binding['config_revision'])
            and isinstance(binding['configuration_sha256'], str) and SHA.fullmatch(binding['configuration_sha256'])
            and binding['buffer_mode'] in ('disk', 'memory'))


def valid_locks(value):
    return (isinstance(value, dict) and set(value) == {'coordination.lock', 'lease.lock'}
            and all(isinstance(item, list) and len(item) == 2
                    and all(type(number) is int and number >= 0 for number in item)
                    for item in value.values()) and value['coordination.lock'] != value['lease.lock'])


def validate_fence(value, locks):
    if (not isinstance(value, dict) or value.get('format') != 'collector-local-fence-v1'
            or set(value) != {'format','repair_id','nonce','binding','locks','requested_at','boot_id','restart_fenced'}
            or not canonical_uuid(value.get('repair_id')) or not canonical_uuid(value.get('nonce'))
            or not canonical_uuid(value.get('boot_id')) or not valid_binding(value.get('binding'))
            or value.get('restart_fenced') is not True or value.get('locks') != locks
            or not isinstance(value.get('requested_at'), str)):
        raise Error('invalid_immutable_fence')
    if datetime.fromisoformat(value['requested_at']).tzinfo is None:raise Error('invalid_fence_time')
    return value


def validate_running(value, locks):
    if (not isinstance(value, dict) or value.get('format') != 'collector-managed-running-v1'
            or set(value) != {'format','binding','binary_sha256','telegraf_version','locks','boot_id',
                              'broker_pid','broker_ticks','broker_lease_fd','child_pid','child_ticks','child_lease_fd','started_at'}
            or not valid_binding(value.get('binding')) or value.get('locks') != locks
            or not canonical_uuid(value.get('boot_id'))
            or not isinstance(value.get('binary_sha256'), str) or not SHA.fullmatch(value['binary_sha256'])
            or not isinstance(value.get('telegraf_version'), str) or not value['telegraf_version'].startswith(SUPPORTED_VERSION)):
        raise Error('invalid_running_record')
    if not isinstance(value.get('started_at'),str) or datetime.fromisoformat(value['started_at']).tzinfo is None:
        raise Error('invalid_running_time')
    for role in ('broker', 'child'):
        if (type(value.get(role + '_pid')) is not int or value[role + '_pid'] <= 1
                or type(value.get(role + '_lease_fd')) is not int or value[role + '_lease_fd'] < 3
                or not isinstance(value.get(role + '_ticks'), str)
                or not re.fullmatch('[0-9]+', value[role + '_ticks'])):
            raise Error('invalid_running_identity')
    return value


def boot_id():
    value = Path('/proc/sys/kernel/random/boot_id').read_text().strip()
    if str(uuid.UUID(value)) != value:
        raise Error('invalid_boot_identity')
    return value


def process_ticks(pid):
    raw = Path(f'/proc/{pid}/stat').read_text()
    fields = raw[raw.rfind(')') + 2:].split()
    return fields[19]


class Control:
    def __init__(self, root, collector, create=True):
        self.root = self.directory = None
        self.coordination_fd = None
        if str(uuid.UUID(collector)) != collector:
            raise Error('invalid_collector_identity')
        if not root.is_absolute() or '..' in root.parts or not root.name:
            raise Error('invalid_control_root')
        parent = capacity.open_directory(root.parent)
        try:
            if create:
                try:os.mkdir(root.name, 0o700, dir_fd=parent)
                except FileExistsError:pass
                os.fsync(parent)
        finally:os.close(parent)
        self.root = capacity.open_directory(root)
        try:
            if not private(os.fstat(self.root), True):raise Error('unsafe_control_directory')
            created = False
            if create:
                try:
                    os.mkdir(collector, 0o700, dir_fd=self.root)
                    created = True
                    os.fsync(self.root)
                except FileExistsError:pass
            self.directory = os.open(collector, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=self.root)
            if not private(os.fstat(self.directory), True):raise Error('unsafe_collector_directory')
            self.root_path, self.collector = root, collector
            # Only the atomic namespace creator initializes locks. Interrupted
            # initialization fails closed; existing locks are never recreated.
            if created:
                locks = {}
                for name in ('coordination.lock', 'lease.lock'):
                    fd = os.open(name, os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=self.directory)
                    try:
                        os.fsync(fd)
                        locks[name] = inode(os.fstat(fd))
                    finally:os.close(fd)
                publish(self.directory, 'locks.json', {'format': 'collector-managed-locks-v1', 'locks': locks})
            registry = read_json(self.directory, 'locks.json')
            if registry is None or registry.get('format') != 'collector-managed-locks-v1' or not valid_locks(registry.get('locks')):
                raise Error('uninitialized_or_invalid_lock_registry')
            self.registry = registry
            self.registry_identity = ident(os.stat('locks.json', dir_fd=self.directory, follow_symlinks=False))
            self.check()
        except BaseException:
            self.close();raise

    def check(self):
        current = capacity.open_directory(self.root_path / self.collector)
        try:
            if not private(os.fstat(current),True) or inode(os.fstat(current)) != inode(os.fstat(self.directory)):
                raise Error('control_directory_replaced')
        finally:os.close(current)
        current_root = capacity.open_directory(self.root_path)
        try:
            if not private(os.fstat(current_root),True) or inode(os.fstat(current_root)) != inode(os.fstat(self.root)):
                raise Error('control_root_replaced')
        finally:os.close(current_root)
        if (read_json(self.directory, 'locks.json') != self.registry
                or ident(os.stat('locks.json', dir_fd=self.directory, follow_symlinks=False)) != self.registry_identity):
            raise Error('lock_registry_changed')
        for name, expected in self.registry['locks'].items():
            info = os.stat(name, dir_fd=self.directory, follow_symlinks=False)
            if not private(info) or info.st_size != 0 or inode(info) != expected:
                raise Error('lock_identity_changed')
        fence = read_json(self.directory, 'fence.json')
        running = read_json(self.directory, 'running.json')
        if fence is not None:validate_fence(fence, self.registry['locks'])
        if running is not None:validate_running(running, self.registry['locks'])
        protocol=read_json(self.directory,'release-protocol.json')
        if protocol is not None and (set(protocol)!={'format','collector_id','locks'}
                or protocol.get('format')!='collector-release-protocol-v1' or protocol.get('collector_id')!=self.collector
                or protocol.get('locks')!=self.registry['locks']):raise Error('invalid_local_release_protocol')
        StorageGuard.read(self)

    def release_record(self):
        """Validate trusted private control-state lineage; no current API claim.

        Normal restart uses the committed decision, not a saved authorization
        as a new claim. Privileged control-namespace changes are outside scope.
        """
        protocol=read_json(self.directory,'release-protocol.json')
        intent=read_json(self.directory,'release-intent.json')
        if protocol is None:
            if intent is not None:raise Error('local_release_protocol_missing')
            return None
        if (set(protocol)!={'format','collector_id','locks'} or protocol.get('format')!='collector-release-protocol-v1'
                or protocol.get('collector_id')!=self.collector or protocol.get('locks')!=self.registry['locks']):
            raise Error('invalid_local_release_protocol')
        required={'format','authority_id','repair_id','fence_nonce','binding','locks','fence_sha256','fence_inode',
                  'ready_name','ready_sha256','ready_inode','signed_name','signed_sha256','signed_inode'}
        if (not isinstance(intent,dict) or set(intent)!=required or intent.get('format')!='collector-local-release-intent-v1'
                or not canonical_uuid(intent.get('authority_id')) or not canonical_uuid(intent.get('repair_id'))
                or not canonical_uuid(intent.get('fence_nonce')) or not valid_binding(intent.get('binding'))
                or intent.get('locks')!=self.registry['locks'] or intent['binding']['collector_id']!=self.collector
                or any(not isinstance(intent[k],str) or not SHA.fullmatch(intent[k]) for k in ('fence_sha256','ready_sha256','signed_sha256'))
                or any(not isinstance(intent.get(k),list) or len(intent[k])!=2
                       or any(type(v) is not int or v<0 for v in intent[k]) for k in ('fence_inode','ready_inode','signed_inode'))
                or intent['ready_name']!='release-ready-'+intent['authority_id']+'.json'
                or intent['signed_name']!='release-authorization-'+intent['authority_id']+'.json'):
            raise Error('local_release_intent_incomplete')
        ready_raw=read_at(self.directory,intent['ready_name'])
        signed_raw=read_at(self.directory,intent['signed_name'])
        if (hashlib.sha256(ready_raw).hexdigest()!=intent['ready_sha256']
                or hashlib.sha256(signed_raw).hexdigest()!=intent['signed_sha256']
                or inode(os.stat(intent['ready_name'],dir_fd=self.directory,follow_symlinks=False))!=intent['ready_inode']
                or inode(os.stat(intent['signed_name'],dir_fd=self.directory,follow_symlinks=False))!=intent['signed_inode']):
            raise Error('local_release_record_changed')
        ready=json.loads(ready_raw,object_pairs_hook=unique)
        expected={'format','authority_id','repair_id','fence_nonce','binding','locks','fence_sha256','fence_inode','source','claim',
                  'issued_at','quarantine_authority_id','quarantine_report_sha256','quarantine_journal_sha256','signed_sha256'}
        if (not isinstance(ready,dict) or set(ready)!=expected or ready.get('format')!='collector-local-release-ready-v1'
                or any(ready.get(k)!=intent[k] for k in ('authority_id','repair_id','fence_nonce','binding','locks','fence_sha256','fence_inode','signed_sha256'))
                or not canonical_uuid(ready.get('quarantine_authority_id'))):raise Error('local_release_ready_changed')
        source=ready['source'];claim=ready['claim']
        envelope=json.loads(signed_raw,object_pairs_hook=unique)
        if (not isinstance(source,dict) or not isinstance(claim,dict) or not isinstance(envelope,dict)
                or set(envelope)!={'kind','key_id','signed_at','payload_sha256','payload_base64','signature'}
                or any(not isinstance(v,str) for v in envelope.values())):raise Error('local_release_authority_shape_changed')
        payload=base64.b64decode(envelope['payload_base64'],validate=True)
        if (envelope.get('kind')!='noc.collector-repair-authority-v1' or hashlib.sha256(payload).hexdigest()!=envelope.get('payload_sha256')
                or json.loads(payload,object_pairs_hook=unique)!=source):raise Error('local_release_signed_source_changed')
        if (source.get('kind')!='noc.collector-repair-authority-source-v1' or source.get('operation')!='release'
                or source.get('id')!=ready['authority_id'] or source.get('repair_id')!=ready['repair_id']
                or source.get('execution_sha256')!=ready['quarantine_report_sha256']
                or source.get('requested_by')!=source.get('released_by') or source.get('released_by') in (source.get('proposer_id'),source.get('executor_id'))
                or claim.get('format')!='collector-host-claim-v1' or claim.get('operation')!='release'
                or claim.get('authority_id')!=source['id'] or claim.get('repair_id')!=source['repair_id']
                or claim.get('claimed_by')!=source['requested_by'] or claim.get('signed_sha256')!=intent['signed_sha256']
                or type(source.get('source_version')) is not int or type(claim.get('source_version')) is not int
                or type(claim.get('connector_version')) is not int or claim.get('source_version')!=source['source_version']
                or claim.get('connector_version')!=source['source_version']+1):raise Error('local_release_authority_lineage_changed')
        challenge=json.loads(source['challenge_json'],object_pairs_hook=unique)
        plan=json.loads(source['plan_json'],object_pairs_hook=unique)
        if (not isinstance(challenge,dict) or not isinstance(plan,dict) or not isinstance(source.get('binding'),dict)
                or source['binding'].get('collector_id')!=self.collector
                or source['binding'].get('collector_definition_hash')!=ready['binding']['config_revision']
                or challenge.get('format')!='collector-host-challenge-v1' or challenge.get('operation')!='release'
                or challenge.get('collector_id')!=self.collector or challenge.get('repair_id')!=ready['repair_id']
                or not canonical_uuid(challenge.get('id')) or not canonical_uuid(claim.get('claim_nonce'))
                or claim.get('host_execution_status')!='not_observed' or claim.get('local_fence_release_status')!='not_performed'
                or plan.get('configuration_sha256')!=ready['binding']['configuration_sha256']
                or hashlib.sha256(source['challenge_json'].encode()).hexdigest()!=source['challenge_sha256']
                or hashlib.sha256(source['plan_json'].encode()).hexdigest()!=source['plan_sha256']
                or claim.get('challenge_sha256')!=source['challenge_sha256'] or challenge.get('fence_nonce')!=ready['fence_nonce']
                or challenge.get('fence_sha256')!=ready['fence_sha256'] or challenge.get('locks')!=ready['locks']
                or challenge.get('configuration_sha256')!=ready['binding']['configuration_sha256']
                or challenge.get('config_revision')!=ready['binding']['config_revision']):raise Error('local_release_binding_changed')
        clocks=[datetime.fromisoformat(v) for v in (claim['claimed_at'],claim['valid_until'],ready['issued_at'],source['expires_at'])]
        if (any(v.tzinfo is None for v in clocks) or not clocks[0]<=clocks[2]<clocks[1]<=clocks[3]
                or (clocks[1]-clocks[0]).total_seconds()>30):raise Error('local_release_issue_deadline_changed')
        receipt=read_json(self.directory,'authorization-claim-'+source['id']+'.json')
        if (receipt is None or receipt.get('format')!='collector-host-authority-receipt-v1'
                or receipt.get('claim')!=claim or receipt.get('configuration_binding')!=ready['binding']
                or receipt.get('fence_nonce')!=ready['fence_nonce']):
            raise Error('local_release_claim_receipt_changed')
        for name,expected_sha in [('quarantine-complete-'+ready['quarantine_authority_id']+'.json',ready['quarantine_report_sha256']),
                                  ('quarantine-intent-'+ready['quarantine_authority_id']+'.json',ready['quarantine_journal_sha256'])]:
            if hashlib.sha256(read_at(self.directory,name)).hexdigest()!=expected_sha:raise Error('local_release_repair_record_changed')
        return intent,ready,challenge

    def restart_allowed(self, actual, binary_digest=None):
        storage = StorageGuard.read(self, actual)
        if storage is not None and storage[1]['operation'] in ('running', 'stop_requested'):
            return False
        return self.repair_restart_allowed(actual, binary_digest)

    def repair_restart_allowed(self, actual, binary_digest=None):
        if read_json(self.directory,'fence.json') is not None:return False
        record=self.release_record()
        if record is None:return True
        intent,ready,challenge=record
        if intent['binding']!=actual or binary_digest is not None and challenge['collector_binary_sha256']!=binary_digest:
            raise Error('released_configuration_or_binary_changed')
        name='released-fence-'+intent['fence_nonce']+'.json'
        raw=read_at(self.directory,name);fence=json.loads(raw,object_pairs_hook=unique)
        validate_fence(fence,self.registry['locks'])
        if (hashlib.sha256(raw).hexdigest()!=intent['fence_sha256'] or inode(os.stat(name,dir_fd=self.directory,follow_symlinks=False))!=intent['fence_inode']
                or fence['nonce']!=intent['fence_nonce'] or fence['repair_id']!=intent['repair_id'] or fence['binding']!=actual):
            raise Error('released_fence_identity_changed')
        return True

    def lock(self, name):
        self.check()
        fd = os.open(name, os.O_RDWR | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=self.directory)
        if not private(os.fstat(fd)) or inode(os.fstat(fd)) != self.registry['locks'][name]:
            os.close(fd);raise Error('unsafe_control_lock')
        return fd

    @contextmanager
    def coordinated(self, timeout=10):
        if self.coordination_fd is not None:raise Error('coordination_context_already_held')
        fd = self.lock('coordination.lock')
        try:
            deadline = time.monotonic() + timeout
            while True:
                try:fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB);break
                except BlockingIOError:
                    if time.monotonic() >= deadline:raise Error('coordination_timeout')
                    time.sleep(0.02)
            self.check()
            if inode(os.fstat(fd)) != self.registry['locks']['coordination.lock']:
                raise Error('coordination_identity_changed')
            self.coordination_fd = fd
            yield
            self.check()
        finally:
            self.coordination_fd = None
            os.close(fd)

    def lease(self):
        fd = self.lock('lease.lock')
        try:fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BaseException:os.close(fd);raise
        return fd

    def close(self):
        if self.directory is not None:os.close(self.directory);self.directory=None
        if self.root is not None:os.close(self.root);self.root=None

    def __enter__(self):return self
    def __exit__(self,*args):self.close()


STORAGE_POLICY_BOUNDS = {
    'version': (1, 1),
    'storage_budget_bytes': (1, 1 << 50),
    'reserve_free_bytes': (1, 1 << 50),
    'stop_headroom_bytes': (1, 1 << 50),
    'resume_headroom_bytes': (1, 1 << 50),
    'poll_milliseconds': (250, 10000),
    'scan_milliseconds': (100, 1000),
    'max_entries': (1, 100000),
}


def storage_policy(value):
    if not isinstance(value, dict) or set(value) != set(STORAGE_POLICY_BOUNDS):
        raise Error('complete_storage_policy_required')
    for key, (low, high) in STORAGE_POLICY_BOUNDS.items():
        if type(value[key]) is not int or not low <= value[key] <= high:
            raise Error('invalid_storage_policy_limit')
    if not value['stop_headroom_bytes'] < value['resume_headroom_bytes'] < value['storage_budget_bytes']:
        raise Error('invalid_storage_headroom_hysteresis')
    return value


def storage_hash(value):
    raw = json.dumps(value, sort_keys=True, separators=(',', ':'), allow_nan=False).encode()
    return hashlib.sha256(raw).hexdigest()


def load_storage_policy(path):
    parent = capacity.open_directory(path.parent)
    try:
        return storage_policy(json.loads(read_at(parent, path.name, 8192), object_pairs_hook=unique))
    finally:
        os.close(parent)


class StorageGuard:
    """A managed stop/inspection protocol, never an atomic filesystem quota.

    The private namespace is trusted like the existing lease/repair controls.
    Latest and immediate predecessor events are checked; original event files
    are retained, without claiming independent custody or full-history proof.
    """

    @staticmethod
    def event(control, protocol, identifier):
        if not canonical_uuid(identifier):
            raise Error('invalid_storage_event_identity')
        name = 'storage-event-' + identifier + '.json'
        raw = read_at(control.directory, name)
        value = json.loads(raw, object_pairs_hook=unique)
        required = {'format', 'event_id', 'sequence', 'operation', 'binding', 'locks',
                    'policy_sha256', 'recorded_at', 'previous_event_id',
                    'previous_event_sha256', 'reason', 'observation'}
        if (not isinstance(value, dict) or set(value) != required
                or value['format'] != 'collector-storage-event-v1' or value['event_id'] != identifier
                or type(value['sequence']) is not int or not 1 <= value['sequence'] < (1 << 63)
                or value['operation'] not in ('armed', 'running', 'stop_requested', 'resumed')
                or value['binding'] != protocol['binding'] or value['locks'] != protocol['locks']
                or value['policy_sha256'] != protocol['policy_sha256']
                or not isinstance(value['reason'], str) or not 1 <= len(value['reason']) <= 128
                or not isinstance(value['observation'], dict)):
            raise Error('invalid_storage_event')
        if not isinstance(value['recorded_at'], str):
            raise Error('invalid_storage_event_clock')
        at = datetime.fromisoformat(value['recorded_at'])
        if at.utcoffset() != timezone.utc.utcoffset(at):
            raise Error('invalid_storage_event_clock')
        if value['sequence'] == 1:
            if value['operation'] != 'armed' or value['previous_event_id'] is not None or value['previous_event_sha256'] is not None:
                raise Error('invalid_initial_storage_event')
        elif (not canonical_uuid(value['previous_event_id'])
              or not isinstance(value['previous_event_sha256'], str)
              or not SHA.fullmatch(value['previous_event_sha256'])):
            raise Error('invalid_storage_predecessor')
        return value, hashlib.sha256(raw).hexdigest(), inode(os.stat(name, dir_fd=control.directory, follow_symlinks=False))

    @classmethod
    def read(cls, control, actual=None):
        protocol = read_json(control.directory, 'storage-protocol.json')
        state = read_json(control.directory, 'storage-state.json')
        if protocol is None:
            if state is not None:
                raise Error('storage_protocol_missing')
            return None
        required = {'format', 'binding', 'locks', 'policy', 'policy_sha256'}
        if (set(protocol) != required or protocol.get('format') != 'collector-storage-protocol-v1'
                or not valid_binding(protocol.get('binding')) or protocol['binding']['buffer_mode'] != 'disk'
                or protocol['binding']['collector_id'] != control.collector
                or protocol['locks'] != control.registry['locks']
                or storage_hash(storage_policy(protocol['policy'])) != protocol['policy_sha256']):
            raise Error('invalid_storage_protocol')
        if actual is not None and actual != protocol['binding']:
            raise Error('storage_configuration_binding_changed')
        if (not isinstance(state, dict) or set(state) != {'format', 'event_id', 'event_sha256', 'event_inode'}
                or state.get('format') != 'collector-storage-state-v1'
                or not isinstance(state.get('event_sha256'), str) or not SHA.fullmatch(state['event_sha256'])
                or not isinstance(state.get('event_inode'), list) or len(state['event_inode']) != 2
                or any(type(number) is not int or number < 0 for number in state['event_inode'])):
            raise Error('storage_state_incomplete')
        event, digest, identity = cls.event(control, protocol, state['event_id'])
        if digest != state['event_sha256'] or identity != state['event_inode']:
            raise Error('storage_event_changed')
        if event['sequence'] > 1:
            previous, previous_hash, _ = cls.event(control, protocol, event['previous_event_id'])
            allowed = {'running': ('armed', 'resumed'), 'stop_requested': ('running',), 'resumed': ('running', 'stop_requested')}
            if (previous_hash != event['previous_event_sha256'] or previous['sequence'] + 1 != event['sequence']
                    or previous['operation'] not in allowed.get(event['operation'], ())
                    or datetime.fromisoformat(event['recorded_at']) < datetime.fromisoformat(previous['recorded_at'])):
                raise Error('storage_event_lineage_changed')
        return protocol, event

    @classmethod
    def append(cls, control, protocol, previous, operation, reason, observation):
        if control.coordination_fd is None:
            raise Error('storage_coordination_required')
        identifier = str(uuid.uuid4())
        event = {'format': 'collector-storage-event-v1', 'event_id': identifier,
                 'sequence': 1 if previous is None else previous['sequence'] + 1,
                 'operation': operation, 'binding': protocol['binding'], 'locks': protocol['locks'],
                 'policy_sha256': protocol['policy_sha256'], 'recorded_at': stamp(),
                 'previous_event_id': None if previous is None else previous['event_id'],
                 'previous_event_sha256': None if previous is None else cls.event(control, protocol, previous['event_id'])[1],
                 'reason': reason, 'observation': observation}
        if previous is not None and datetime.fromisoformat(event['recorded_at']) < datetime.fromisoformat(previous['recorded_at']):
            raise Error('storage_clock_moved_backwards')
        name = 'storage-event-' + identifier + '.json'
        publish(control.directory, name, event)
        _, digest, identity = cls.event(control, protocol, identifier)
        publish(control.directory, 'storage-state.json', {'format': 'collector-storage-state-v1',
                'event_id': identifier, 'event_sha256': digest, 'event_inode': identity}, replace=True)
        return event

    @staticmethod
    def inspect(config, protocol):
        policy = protocol['policy']
        binding = {k: v for k, v in protocol['binding'].items() if k != 'buffer_mode'}
        return capacity.check(config, policy['storage_budget_bytes'], policy['reserve_free_bytes'],
                              policy['max_entries'], policy['scan_milliseconds'] / 1000, binding)

    @staticmethod
    def ready(observation, policy, resume=False):
        observed = observation.get('observation')
        headroom = observed.get('observed_headroom_ceiling_bytes') if isinstance(observed, dict) else None
        boundary = policy['resume_headroom_bytes'] if resume else policy['stop_headroom_bytes']
        return (observation.get('status') == 'capacity_within_declared_limits'
                and type(headroom) is int and (headroom >= boundary if resume else headroom > boundary))

    @staticmethod
    def report(protocol, event):
        return {'format': 'collector-storage-observation-v1', 'binding': protocol['binding'],
                'policy': protocol['policy'], 'policy_sha256': protocol['policy_sha256'],
                'event': event, 'restart_fenced': event['operation'] in ('running', 'stop_requested'),
                'scope': 'Managed stop intent/resume only; running/stop_requested events do not prove quiescence; periodic inspection is not an atomic filesystem quota',
                'enforces_quota': False, 'queue_empty_status': 'unverified', 'service_recovery_status': 'unverified'}


def storage_operation(config, binding, control_root, policy_path=None, resume_event=None):
    raw, actual = configuration(config, **binding)
    if actual['buffer_mode'] != 'disk':
        raise Error('storage_guard_requires_disk')
    control_location(raw, control_root)
    policy = load_storage_policy(policy_path) if policy_path is not None else None
    with Control(control_root, actual['collector_id']) as control:
        lease = control.lease()
        try:
            with control.coordinated():
                if not control.repair_restart_allowed(actual):
                    raise Error('repair_restart_fenced')
                retained = StorageGuard.read(control, actual)
                if policy is not None:
                    if retained is not None:
                        if retained[0]['policy'] != policy:
                            raise Error('storage_policy_reconciliation_required')
                        return StorageGuard.report(*retained)
                    protocol = {'format': 'collector-storage-protocol-v1', 'binding': actual,
                                'locks': control.registry['locks'], 'policy': policy, 'policy_sha256': storage_hash(policy)}
                    observation = StorageGuard.inspect(config, protocol)
                    if not StorageGuard.ready(observation, policy, resume=True):
                        raise Error('storage_resume_headroom_unverified')
                    configuration(config, **binding)
                    publish(control.directory, 'storage-protocol.json', protocol)
                    event = StorageGuard.append(control, protocol, None, 'armed', 'explicit_local_enrollment', observation)
                else:
                    if retained is None or not canonical_uuid(resume_event):
                        raise Error('current_storage_event_required')
                    protocol, previous = retained
                    if not (previous['event_id'] == resume_event and previous['operation'] in ('running', 'stop_requested')
                            or previous['operation'] == 'resumed' and previous['previous_event_id'] == resume_event):
                        raise Error('storage_resume_event_changed')
                    observation = StorageGuard.inspect(config, protocol)
                    if not StorageGuard.ready(observation, protocol['policy'], resume=True):
                        raise Error('storage_resume_headroom_unverified')
                    configuration(config, **binding)
                    event = previous if previous['operation'] == 'resumed' else StorageGuard.append(
                        control, protocol, previous, 'resumed', 'explicit_local_resume_after_inspection', observation)
                return StorageGuard.report(protocol, event)
        finally:
            os.close(lease)


def storage_parent_watch(parent):
    # This CLI is single-threaded. Avoid preexec_fn in an embedded threaded
    # caller; retain the interrupted running event if startup cannot complete.
    if threading.active_count() != 1:
        raise Error('storage_guard_requires_single_threaded_launcher')
    libc = ctypes.CDLL(None, use_errno=True)
    def watch():
        if libc.prctl(1, signal.SIGKILL, 0, 0, 0) != 0 or os.getppid() != parent:
            os._exit(125)
    return watch


def binary_open(path, digest):
    if not path.is_absolute() or not SHA.fullmatch(digest):raise Error('invalid_binary_binding')
    parent = capacity.open_directory(path.parent)
    try:fd = os.open(path.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
    finally:os.close(parent)
    try:
        before = os.fstat(fd)
        if not stat.S_ISREG(before.st_mode) or before.st_nlink != 1 or before.st_mode & 0o022 or not before.st_mode & 0o111 or before.st_size > 512 << 20:
            raise Error('unsafe_collector_binary')
        hasher = hashlib.sha256()
        total, deadline = 0, time.monotonic() + 10
        while chunk := os.read(fd, min(1 << 20, (512 << 20) - total + 1)):
            total += len(chunk)
            if total > 512 << 20 or time.monotonic() > deadline:
                raise Error('collector_binary_read_budget')
            hasher.update(chunk)
        if hasher.hexdigest() != digest or ident(before) != ident(os.fstat(fd)):
            raise Error('collector_binary_binding_changed')
        os.lseek(fd,0,os.SEEK_SET)
        if os.read(fd,4) != b'\x7fELF':raise Error('collector_binary_must_be_elf')
        return fd
    except BaseException:os.close(fd);raise


def version_limits():
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    resource.setrlimit(resource.RLIMIT_FSIZE, (8192, 8192))


def verified_version(binary, descriptor):
    before = ident(os.fstat(descriptor))
    with tempfile.TemporaryFile() as output:
        child = subprocess.Popen([str(binary), 'version'], executable=f'/proc/self/fd/{descriptor}',
                                 pass_fds=(descriptor,), stdin=subprocess.DEVNULL, stdout=output, stderr=output,
                                 start_new_session=True, preexec_fn=version_limits,
                                 env={'LANG': 'C', 'PATH': '/usr/bin:/bin'})
        try:
            child.wait(timeout=5)
        except BaseException:
            if child.poll() is None:child.kill()
            child.wait()
            raise
        output.seek(0)
        raw = output.read(8193)
    version = raw.decode('utf8').strip()
    if (child.returncode != 0 or len(raw) > 8192 or '\n' in version
            or not version.startswith(SUPPORTED_VERSION) or ident(os.fstat(descriptor)) != before):
        raise Error('unsupported_or_changed_telegraf_binary')
    return version


def pinned_config(raw):
    fd = os.memfd_create('noc-reviewed-config', os.MFD_CLOEXEC | os.MFD_ALLOW_SEALING)
    try:
        written = 0
        while written < len(raw):written += os.write(fd,raw[written:])
        os.lseek(fd,0,os.SEEK_SET)
        fcntl.fcntl(fd,fcntl.F_ADD_SEALS,fcntl.F_SEAL_SEAL | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_GROW | fcntl.F_SEAL_WRITE)
        return fd
    except BaseException:os.close(fd);raise


def signal_owned(record, role, lease_info, sig):
    """A pid file alone never authorizes a signal; pin kernel process + lease FD."""
    if record.get('boot_id') != boot_id():return False
    pid, ticks, descriptor = record.get(role+'_pid'), record.get(role+'_ticks'), record.get(role+'_lease_fd')
    if type(pid) is not int or pid <= 1 or type(descriptor) is not int or descriptor < 3 or not isinstance(ticks,str):raise Error('invalid_running_identity')
    try:pidfd=os.pidfd_open(pid)
    except ProcessLookupError:return False
    try:
        try:
            observed=os.stat(f'/proc/{pid}/fd/{descriptor}')
            fdinfo=Path(f'/proc/self/fdinfo/{pidfd}').read_text()
            if process_ticks(pid)!=ticks or (observed.st_dev,observed.st_ino)!=lease_info or f'Pid:\t{pid}\n' not in fdinfo:
                raise Error('running_identity_changed')
            signal.pidfd_send_signal(pidfd,sig)
            return True
        except (FileNotFoundError,ProcessLookupError):return False
    finally:os.close(pidfd)


def managed_run(config, binding, binary, binary_digest, control_root, stop_seconds=5):
    if not 0 < stop_seconds <= 30:raise Error('invalid_stop_deadline')
    raw, actual=configuration(config,**binding)
    control_location(raw, control_root)
    binary_fd=config_fd=lease=child=child_pidfd=None
    stop_requested=False
    def stop(signum,frame):
        nonlocal stop_requested
        stop_requested=True
    previous={}
    storage = None
    storage_event = None
    last_inspection = None
    storage_stopped = False
    try:
        binary_fd=binary_open(binary,binary_digest)
        binary_identity=ident(os.fstat(binary_fd))
        version=verified_version(binary,binary_fd)
        config_fd=pinned_config(raw)
        for sig in (signal.SIGTERM,signal.SIGINT):previous[sig]=signal.signal(sig,stop)
        with Control(control_root,actual['collector_id']) as control:
            with control.coordinated():
                if not control.restart_allowed(actual,binary_digest):raise Error('collector_restart_fenced')
                try:lease=control.lease()
                except BlockingIOError:raise Error('collector_already_managed') from None
                if stop_requested:raise Error('startup_stop_requested')
                if ident(os.fstat(binary_fd)) != binary_identity:raise Error('collector_binary_binding_changed')
                storage = StorageGuard.read(control, actual)
                watch = None
                if storage is not None:
                    if os.fstat(binary_fd).st_mode & (stat.S_ISUID | stat.S_ISGID):
                        raise Error('storage_guard_privileged_binary_unsupported')
                    try:
                        capabilities = os.getxattr(binary_fd, 'security.capability')
                    except OSError as error:
                        # ENODATA/EOPNOTSUPP mean no file capabilities. Other
                        # inspection failures cannot establish this launch path.
                        if error.errno not in (errno.ENODATA, errno.EOPNOTSUPP):
                            raise Error('storage_binary_capabilities_unverified') from None
                    else:
                        if capabilities:
                            raise Error('storage_guard_file_capabilities_unsupported')
                    watch = storage_parent_watch(os.getpid())
                    last_inspection = StorageGuard.inspect(config, storage[0])
                    if not StorageGuard.ready(last_inspection, storage[0]['policy'], resume=True):
                        raise Error('storage_resume_headroom_unverified')
                    storage_event = StorageGuard.append(control, storage[0], storage[1], 'running',
                                                        'managed_launch_intent', last_inspection)
                child=subprocess.Popen([str(binary),'--config',f'/proc/self/fd/{config_fd}'],executable=f'/proc/self/fd/{binary_fd}',pass_fds=(binary_fd,lease,config_fd),start_new_session=True,preexec_fn=watch)
                child_pidfd=os.pidfd_open(child.pid)
                record={'format':'collector-managed-running-v1','binding':actual,'binary_sha256':binary_digest,'telegraf_version':version,'locks':control.registry['locks'],'boot_id':boot_id(),'broker_pid':os.getpid(),'broker_ticks':process_ticks(os.getpid()),'broker_lease_fd':lease,'child_pid':child.pid,'child_ticks':process_ticks(child.pid),'child_lease_fd':lease,'started_at':stamp()}
                # Refuse unsupported launchers that close the inherited lease.
                info=os.stat(f'/proc/{child.pid}/fd/{lease}')
                if (info.st_dev,info.st_ino)!=(os.fstat(lease).st_dev,os.fstat(lease).st_ino):raise Error('child_lease_not_inherited')
                publish(control.directory,'running.json',record,replace=True)
            stopping=None
            next_inspection = time.monotonic()
            while child.poll() is None:
                if storage is not None and stopping is None and time.monotonic() >= next_inspection:
                    with control.coordinated():
                        retained = StorageGuard.read(control, actual)
                        if retained[1]['event_id'] != storage_event['event_id']:
                            raise Error('storage_running_event_changed')
                        last_inspection = StorageGuard.inspect(config, storage[0])
                        if not StorageGuard.ready(last_inspection, storage[0]['policy']):
                            storage_event = StorageGuard.append(control, storage[0], storage_event, 'stop_requested',
                                                                'storage_pressure_or_unverified', last_inspection)
                            storage_stopped = True
                            stop_requested = True
                    next_inspection = time.monotonic() + storage[0]['policy']['poll_milliseconds'] / 1000
                if stop_requested and stopping is None:
                    if storage is not None and not storage_stopped:
                        with control.coordinated():
                            storage_event = StorageGuard.append(control, storage[0], storage_event, 'stop_requested',
                                                                'operator_stop_requested', last_inspection)
                            storage_stopped = True
                    try:signal.pidfd_send_signal(child_pidfd,signal.SIGTERM)
                    except ProcessLookupError:pass
                    stopping=time.monotonic()
                if stopping is not None and time.monotonic()-stopping>=stop_seconds:
                    try:signal.pidfd_send_signal(child_pidfd,signal.SIGKILL)
                    except ProcessLookupError:pass
                time.sleep(0.03)
            if storage is not None and not storage_stopped:
                with control.coordinated():
                    StorageGuard.append(control, storage[0], storage_event, 'stop_requested',
                                        'collector_exit_observed', last_inspection)
            if storage is not None:
                return 2
            return child.wait()
    finally:
        if child is not None and child.poll() is None:
            if child_pidfd is not None:
                try:signal.pidfd_send_signal(child_pidfd,signal.SIGKILL)
                except ProcessLookupError:pass
            else:
                # Popen still owns an unreaped child. This startup-only fallback
                # cannot target a recycled PID; persisted metadata never uses it.
                child.kill()
            child.wait(timeout=10)
        for sig,handler in previous.items():signal.signal(sig,handler)
        for fd in (child_pidfd,lease,config_fd,binary_fd):
            if fd is not None:os.close(fd)


def request_fence(config,binding,control_root,repair_id,timeout=15):
    if str(uuid.UUID(repair_id))!=repair_id or not 0<timeout<=30:raise Error('invalid_fence_request')
    raw,actual=configuration(config,**binding)
    control_location(raw, control_root)
    with Control(control_root,actual['collector_id']) as control:
        with control.coordinated():
            fence=read_json(control.directory,'fence.json')
            if fence is None:
                fence={'format':'collector-local-fence-v1','repair_id':repair_id,'nonce':str(uuid.uuid4()),'binding':actual,'locks':control.registry['locks'],'requested_at':stamp(),'boot_id':boot_id(),'restart_fenced':True}
                publish(control.directory,'fence.json',fence)
            validate_fence(fence, control.registry['locks'])
            if fence.get('binding')!=actual or fence.get('repair_id')!=repair_id or fence.get('format')!='collector-local-fence-v1':raise Error('existing_fence_binding_conflict')
            record=read_json(control.directory,'running.json')
            lease_info=tuple(control.registry['locks']['lease.lock'])
            fence_identity=ident(os.stat('fence.json',dir_fd=control.directory,follow_symlinks=False))
        deadline=time.monotonic()+timeout
        if record is not None:
            if record.get('binding')!=actual:raise Error('running_configuration_differs_preserve_fence')
            if not signal_owned(record,'broker',lease_info,signal.SIGTERM):
                signal_owned(record,'child',lease_info,signal.SIGTERM)
        while True:
            try:lease=control.lease();break
            except BlockingIOError:
                if time.monotonic()>=deadline:raise Error('managed_lease_still_held_preserve_fence')
                time.sleep(0.03)
        try:
            with control.coordinated():
                if read_json(control.directory,'fence.json')!=fence or ident(os.stat('fence.json',dir_fd=control.directory,follow_symlinks=False))!=fence_identity:raise Error('fence_changed')
                if configuration(config,**binding)[1]!=actual:raise Error('configuration_binding_changed')
                report={'format':'collector-local-fence-observation-v1','repair_id':repair_id,'fence_nonce':fence['nonce'],'binding':actual,'locks':control.registry['locks'],'boot_id':boot_id(),'observed_at':stamp(),'restart_fenced':True,'managed_lease_exclusive':True,'scope':'managed launchers and inherited lease holders only','global_source_quiescence':'unverified','queue_empty_status':'unverified','service_recovery_status':'unverified'}
                # This report is an observation, never permission to repair or
                # resume. The durable intent remains immutable across retries.
                publish(control.directory,'fence-observation-'+str(uuid.uuid4())+'.json',report)
                return report
        finally:os.close(lease)


class CaptureGuard:
    def __init__(self,config,binding,control_root,nonce):
        self.config,self.expected,self.nonce=config,binding,nonce
        if not canonical_uuid(nonce):raise Error('invalid_fence_nonce')
        raw,self.actual=configuration(config,**binding)
        control_location(raw, control_root)
        self.control_root=control_root
        self.control=None;self.lease=None;self.context=None;self.entered=False

    def __enter__(self):
        if self.entered:raise Error('managed_capture_context_already_held')
        try:
            self.control=Control(self.control_root,self.actual['collector_id'],create=False)
            self.context=self.control.coordinated();self.context.__enter__();self.entered=True
            self.lease=self.control.lease()
            self.fence=read_json(self.control.directory,'fence.json')
            if self.fence is None:raise Error('managed_capture_requires_fence')
            validate_fence(self.fence,self.control.registry['locks'])
            self.fence_identity=ident(os.stat('fence.json',dir_fd=self.control.directory,follow_symlinks=False))
            self.evidence({key:value for key,value in self.actual.items() if key!='buffer_mode'})
            return self
        except BaseException:self.__exit__(*sys.exc_info());raise

    def evidence(self,binding):
        if not self.entered or self.control is None or self.lease is None:raise Error('managed_capture_guard_not_held')
        Control.check(self.control)
        if self.control.coordination_fd is None:raise Error('managed_capture_guard_not_held')
        exclusive_held(self.control.coordination_fd,self.control.registry['locks']['coordination.lock'])
        exclusive_held(self.lease,self.control.registry['locks']['lease.lock'])
        raw,actual=configuration(self.config,**self.expected)
        control_location(raw,self.control.root_path)
        if self.fence.get('nonce')!=self.nonce or self.fence.get('binding')!=actual or read_json(self.control.directory,'fence.json')!=self.fence or ident(os.stat('fence.json',dir_fd=self.control.directory,follow_symlinks=False))!=self.fence_identity:
            raise Error('managed_capture_fence_changed')
        if set(binding)!={'collector_id','config_revision','configuration_sha256'} or any(actual[key]!=value for key,value in binding.items()):raise Error('managed_capture_binding_changed')
        # Check the named lease inode still is the one retained exclusively.
        current=os.stat('lease.lock',dir_fd=self.control.directory,follow_symlinks=False)
        held=os.fstat(self.lease)
        if (current.st_dev,current.st_ino)!=(held.st_dev,held.st_ino):raise Error('lease_identity_changed')
        return {'format':'collector-managed-capture-v1','repair_id':self.fence['repair_id'],'fence_nonce':self.nonce,'binding':actual,'locks':self.control.registry['locks'],'observed_at':stamp(),'boot_id':boot_id(),'restart_fenced':True,'managed_lease_exclusive':True,'scope':'managed launchers and inherited lease holders only','global_source_quiescence':'unverified'}

    def __exit__(self,*args):
        if self.lease is not None:os.close(self.lease);self.lease=None
        try:
            if self.entered:self.context.__exit__(*args)
        finally:
            self.entered=False;self.context=None
            if self.control is not None:self.control.close();self.control=None


def status(config,binding,control_root):
    raw,actual=configuration(config,**binding)
    control_location(raw, control_root)
    with Control(control_root,actual['collector_id'],create=False) as control:
        with control.coordinated():
            fence=read_json(control.directory,'fence.json')
            try:lease=control.lease()
            except BlockingIOError:exclusive=False
            else:exclusive=True;os.close(lease)
            try:restart_allowed=control.restart_allowed(actual)
            except (Error,OSError,ValueError,TypeError,KeyError,AttributeError):restart_allowed=False
            storage = StorageGuard.read(control, actual)
            return {'binding':actual,'restart_fenced':not restart_allowed,'managed_lease_available':exclusive,'global_source_quiescence':'unverified','queue_empty_status':'unverified','service_recovery_status':'unverified','storage_guard':None if storage is None else StorageGuard.report(*storage)}


def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation',choices=['run','fence','status','capture','storage-enroll','storage-resume'])
    parser.add_argument('--config',required=True,type=Path)
    parser.add_argument('--collector',required=True)
    parser.add_argument('--revision',required=True)
    parser.add_argument('--configuration-sha256',required=True)
    parser.add_argument('--control-root',type=Path,default=Path('/var/lib/telegraf-noc/control'))
    parser.add_argument('--binary',type=Path,default=Path('/usr/bin/telegraf'))
    parser.add_argument('--binary-sha256')
    parser.add_argument('--repair-id')
    parser.add_argument('--fence-nonce')
    parser.add_argument('--decoder',type=Path)
    parser.add_argument('--decoder-sha256')
    parser.add_argument('--output',type=Path)
    parser.add_argument('--storage-policy',type=Path)
    parser.add_argument('--storage-event-id')
    args=parser.parse_args(argv)
    binding={'collector':args.collector,'revision':args.revision,'digest':args.configuration_sha256}
    try:
        if args.storage_policy is not None and args.operation != 'storage-enroll':
            raise Error('storage_policy_only_for_enrollment')
        if args.storage_event_id is not None and args.operation != 'storage-resume':
            raise Error('storage_event_only_for_resume')
        if args.operation=='run':
            if args.binary_sha256 is None:raise Error('reviewed_binary_sha256_required')
            code=managed_run(args.config,binding,args.binary,args.binary_sha256,args.control_root)
            return code if 0<=code<=255 else 1
        if args.operation == 'storage-enroll':
            if args.storage_policy is None:raise Error('storage_policy_required')
            result = storage_operation(args.config, binding, args.control_root, policy_path=args.storage_policy)
        elif args.operation == 'storage-resume':
            result = storage_operation(args.config, binding, args.control_root, resume_event=args.storage_event_id)
        elif args.operation=='fence':result=request_fence(args.config,binding,args.control_root,args.repair_id)
        elif args.operation=='status':result=status(args.config,binding,args.control_root)
        else:
            if args.fence_nonce is None or args.decoder is None or args.decoder_sha256 is None or args.output is None:raise Error('capture_arguments_required')
            module_spec=importlib.util.spec_from_file_location('managed_wal_export',Path(__file__).with_name('export-collector-wal.py'))
            exporter=importlib.util.module_from_spec(module_spec);module_spec.loader.exec_module(exporter)
            with CaptureGuard(args.config,binding,args.control_root,args.fence_nonce) as guard:
                expected={key:value for key,value in guard.actual.items() if key!='buffer_mode'}
                try:
                    result=exporter.capture(args.config,args.output,args.decoder,expected,args.decoder_sha256,managed_guard=guard)
                except exporter.capacity.Unverified as error:
                    raise Error(str(error)) from None
        print(json.dumps(result,sort_keys=True));return 0
    except Error as error:print('Collector host operation incomplete: '+str(error)+'. Preserve the fence and original data.',file=sys.stderr);return 2
    except (OSError,ValueError,TypeError,KeyError,subprocess.SubprocessError):
        print('Collector host operation incomplete. Preserve the fence and original data; review binding, permissions and managed process state.',file=sys.stderr);return 2


if __name__=='__main__':sys.exit(main())
