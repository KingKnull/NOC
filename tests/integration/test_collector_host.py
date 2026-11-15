"""Managed Linux lease/fence tests. The ELF fixture is not a device/Telegraf qualification."""
import fcntl
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]


def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / filename)
    value = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(value)
    return value


host = module('collector_host_test', 'collector-host.py')
export = module('collector_host_export_test', 'export-collector-wal.py')


class CollectorHost(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.binary_dir = tempfile.TemporaryDirectory(prefix='noc-managed-elf-')
        folder = Path(cls.binary_dir.name)
        source = folder / 'fixture.c'
        source.write_text(r'''#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <signal.h>
#include <unistd.h>
int main(int argc, char **argv) {
    if (argc == 2 && strcmp(argv[1], "version") == 0) {
        puts("Telegraf 1.40.3 (fixture, not real Telegraf)"); return 0;
    }
    if (argc != 3 || strcmp(argv[1], "--config")) return 3;
    if (getenv("NOC_FIXTURE_IGNORE_TERM")) signal(SIGTERM, SIG_IGN);
    int fd = open(argv[2], O_RDONLY), out = -1;
    if (getenv("NOC_FIXTURE_COPY")) out = open(getenv("NOC_FIXTURE_COPY"), O_WRONLY|O_CREAT|O_TRUNC, 0600);
    if (fd < 0) return 4;
    char raw[4096]; ssize_t count;
    while ((count = read(fd, raw, sizeof(raw))) > 0) if (out >= 0 && write(out, raw, count) != count) return 5;
    close(fd); if (out >= 0) close(out);
    while (1) pause();
}''')
        cls.binary = folder / 'fixture'
        subprocess.run(['cc', '-O2', '-o', str(cls.binary), str(source)], check=True, capture_output=True)
        cls.binary.chmod(0o755)
        cls.binary_hash = hashlib.sha256(cls.binary.read_bytes()).hexdigest()

    @classmethod
    def tearDownClass(cls):
        cls.binary_dir.cleanup()

    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix='noc-host-test-')
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.collector = '10000000-0000-4000-8000-000000000001'
        self.revision = 'a' * 64
        self.repair = '20000000-0000-4000-8000-000000000002'
        self.control = self.root / 'control'
        self.config = self.root / 'reviewed.conf'
        self.config.write_text(f'[global_tags]\nnoc_config_revision="{self.revision}"\n[agent]\nbuffer_strategy="memory"\n')
        self.config.chmod(0o600)
        self.bind()

    def bind(self):
        self.binding = {'collector': self.collector, 'revision': self.revision,
                        'digest': hashlib.sha256(self.config.read_bytes()).hexdigest()}
        self.actual = host.configuration(self.config, **self.binding)[1]

    def initialize(self):
        with host.Control(self.control, self.collector):pass

    def fence(self, timeout=2):
        return host.request_fence(self.config, self.binding, self.control, self.repair, timeout)

    def command(self):
        return [sys.executable, str(ROOT / 'scripts/collector-host.py'), 'run', '--config', str(self.config),
                '--collector', self.collector, '--revision', self.revision,
                '--configuration-sha256', self.binding['digest'], '--control-root', str(self.control),
                '--binary', str(self.binary), '--binary-sha256', self.binary_hash]

    def launch(self, ignore_term=False):
        copied = self.root / ('copied-' + str(time.time_ns()))
        env = os.environ | {'NOC_FIXTURE_COPY': str(copied)}
        if ignore_term:env['NOC_FIXTURE_IGNORE_TERM'] = '1'
        process = subprocess.Popen(self.command(), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                   start_new_session=True, env=env)
        record_file = self.control / self.collector / 'running.json'
        record = None
        deadline = time.monotonic() + 8
        while time.monotonic() < deadline:
            if process.poll() is not None:self.fail('Fixture supervisor exited before launch')
            if record_file.exists() and copied.exists():
                # File visibility precedes unlink/fsync of the publication's
                # hardlinked staging name. These tests stop a settled launcher,
                # so inspect the private record after its coordination lock is
                # released; a SIGKILL during publication is a separate boundary.
                directory = host.capacity.open_directory(self.control / self.collector)
                coordination = None
                try:
                    coordination = os.open('coordination.lock', os.O_RDWR | os.O_NOFOLLOW, dir_fd=directory)
                    try:fcntl.flock(coordination, fcntl.LOCK_EX | fcntl.LOCK_NB)
                    except BlockingIOError:pass
                    else:
                        with host.Control(self.control, self.collector, create=False) as control:
                            host.exclusive_held(coordination, control.registry['locks']['coordination.lock'])
                            value = host.read_json(control.directory, 'running.json')
                            if value['broker_pid'] == process.pid:
                                record = value
                                break
                finally:
                    if coordination is not None:os.close(coordination)
                    os.close(directory)
            time.sleep(0.02)
        if record is None:
            process.kill();process.wait()
            self.fail('Fixture managed launch timed out')
        child_pidfd = os.pidfd_open(record['child_pid'])
        def cleanup():
            try:signal.pidfd_send_signal(child_pidfd, signal.SIGKILL)
            except ProcessLookupError:pass
            if process.poll() is None:process.kill()
            process.wait(timeout=5)
            os.close(child_pidfd)
        self.addCleanup(cleanup)
        return process, record, copied

    def disk(self):
        self.spool = self.root / 'buffer' / self.collector / self.revision
        self.plugin = self.spool / 'exec-123'
        self.plugin.mkdir(parents=True)
        self.segment = self.plugin / f'{1:020d}'
        self.segment.write_bytes(b'\x01x')
        self.config.write_text(f'[global_tags]\nnoc_config_revision="{self.revision}"\n[agent]\nbuffer_strategy="disk"\nbuffer_disk_sync=true\nbuffer_directory="{self.spool}"\n')
        self.bind()

    def test_binding_and_buffer_overlap_fail_before_launch_or_control_mutation(self):
        bad = self.binding | {'digest': 'b' * 64}
        with patch.object(host.subprocess, 'Popen', side_effect=AssertionError('must not launch')):
            with self.assertRaises(host.Error):host.managed_run(self.config, bad, self.binary, self.binary_hash, self.control)
            self.disk()
            for root in (self.root/'buffer', self.spool/'control', self.spool.parent/'control'):
                with self.subTest(root=root), self.assertRaisesRegex(host.Error, 'inside_buffer'):
                    host.managed_run(self.config, self.binding, self.binary, self.binary_hash, root)
        self.assertFalse(self.control.exists())

    def test_configuration_symlink_hardlink_and_write_permissions_are_rejected(self):
        original = self.config.read_bytes()
        for kind in ('symlink', 'hardlink', 'writable'):
            alternate = self.root / 'alternate'
            if kind == 'symlink':alternate.symlink_to(self.config)
            elif kind == 'hardlink':os.link(self.config, alternate)
            else:shutil.copyfile(self.config, alternate);alternate.chmod(0o666)
            with self.subTest(kind=kind), self.assertRaises((OSError, host.Error)):
                host.configuration(alternate, **self.binding)
            alternate.unlink()
        self.assertEqual(self.config.read_bytes(), original)

    def test_binary_hash_elf_symlink_hardlink_and_permissions_are_checked(self):
        for kind in ('symlink', 'hardlink', 'writable', 'nonelf', 'hash'):
            alternate = self.root / 'alternate'
            if kind == 'symlink':alternate.symlink_to(self.binary)
            elif kind == 'hardlink':os.link(self.binary, alternate)
            elif kind == 'nonelf':alternate.write_bytes(b'#!/bin/sh\nexit 0\n');alternate.chmod(0o755)
            else:shutil.copyfile(self.binary, alternate);alternate.chmod(0o775 if kind == 'writable' else 0o755)
            digest = hashlib.sha256(alternate.read_bytes()).hexdigest() if kind != 'hash' else 'f'*64
            with self.subTest(kind=kind), self.assertRaises((OSError, host.Error)):host.binary_open(alternate, digest)
            alternate.unlink()

    def test_status_is_read_only_and_does_not_initialize_missing_namespace(self):
        with self.assertRaises(FileNotFoundError):host.status(self.config, self.binding, self.control)
        self.assertFalse(self.control.exists())
        self.initialize()
        before = {p.name:p.read_bytes() for p in (self.control/self.collector).iterdir()}
        result = host.status(self.config, self.binding, self.control)
        self.assertTrue(result['managed_lease_available'])
        self.assertFalse(result['restart_fenced'])
        self.assertEqual(before, {p.name:p.read_bytes() for p in (self.control/self.collector).iterdir()})

    def test_private_control_namespace_and_symlink_ancestors_are_required(self):
        self.control.mkdir(mode=0o755)
        self.control.chmod(0o755) # Exercise unsafe permissions regardless of the caller's umask.
        with self.assertRaisesRegex(host.Error, 'unsafe_control_directory'):self.initialize()
        self.control.rmdir()
        other=self.root/'other';other.mkdir(mode=0o700);self.control.symlink_to(other)
        with self.assertRaises(OSError):self.initialize()
        self.assertEqual(list(other.iterdir()), [])

    def test_deleted_replaced_and_hardlinked_locks_cannot_be_recreated(self):
        self.initialize()
        for name in ('lease.lock', 'coordination.lock'):
            path = self.control/self.collector/name
            preserved = path.with_suffix('.preserved')
            path.rename(preserved)
            for replacement in ('missing', 'file', 'hardlink', 'symlink'):
                if replacement == 'file':path.touch(mode=0o600)
                elif replacement == 'hardlink':os.link(preserved, path)
                elif replacement == 'symlink':path.symlink_to(preserved)
                with self.subTest(name=name, replacement=replacement), self.assertRaises((OSError, host.Error)):
                    self.initialize()
                if replacement != 'missing':path.unlink()
                else:self.assertFalse(path.exists())
            preserved.rename(path)

    def test_replacing_registry_and_locks_cannot_hide_saved_fence_identity(self):
        self.fence()
        folder = self.control/self.collector
        for name in ('lease.lock', 'coordination.lock'):
            path=folder/name;path.rename(folder/(name+'.old'));path.touch(mode=0o600)
        registry={'format':'collector-managed-locks-v1', 'locks':{name:host.inode((folder/name).stat()) for name in ('lease.lock','coordination.lock')}}
        (folder/'locks.json').write_text(json.dumps(registry))
        with self.assertRaisesRegex(host.Error, 'invalid_immutable_fence'):self.initialize()

    def test_live_context_rejects_registry_replacement_directory_move_and_permission_change(self):
        self.initialize()
        with host.Control(self.control,self.collector) as control:
            folder=self.control/self.collector
            folder.chmod(0o755)
            with self.assertRaises(host.Error):control.check()
            folder.chmod(0o700)
            moved=self.control/'moved';folder.rename(moved);folder.mkdir(mode=0o700)
            with self.assertRaises(host.Error):control.check()
            folder.rmdir();moved.rename(folder)
            path=folder/'locks.json';raw=path.read_bytes();path.rename(folder/'locks.old')
            path.write_bytes(raw);path.chmod(0o600)
            with self.assertRaisesRegex(host.Error,'lock_registry_changed'):control.check()

    def test_incomplete_initialization_never_recreates_missing_registry_or_locks(self):
        self.control.mkdir(mode=0o700)
        (self.control/self.collector).mkdir(mode=0o700)
        with self.assertRaisesRegex(host.Error,'uninitialized_or_invalid_lock_registry'):self.initialize()
        self.assertEqual(list((self.control/self.collector).iterdir()),[])

    def test_fence_persists_and_same_binding_retry_keeps_nonce_and_original_bytes(self):
        report = self.fence()
        path = self.control/self.collector/'fence.json'
        raw = path.read_bytes()
        report2 = self.fence()
        self.assertEqual(report['fence_nonce'], report2['fence_nonce'])
        self.assertEqual(raw, path.read_bytes())
        result = subprocess.run(self.command(), capture_output=True, timeout=8)
        self.assertEqual(result.returncode, 2)
        self.assertIn(b'collector_restart_fenced', result.stderr)
        self.assertEqual(report['global_source_quiescence'], 'unverified')
        self.assertEqual(report['queue_empty_status'], 'unverified')
        with self.assertRaisesRegex(host.Error, 'binding_conflict'):
            host.request_fence(self.config, self.binding, self.control, '30000000-0000-4000-8000-000000000003')
        self.assertEqual(raw, path.read_bytes())

    def test_malformed_existing_fence_and_duplicate_fields_fail_closed(self):
        self.fence()
        path = self.control/self.collector/'fence.json'
        original = path.read_bytes()
        for field, value in (('nonce', 'invalid'), ('repair_id', None), ('restart_fenced', False), ('locks', {}), ('binding', {})):
            record = json.loads(original);record[field] = value;path.write_text(json.dumps(record))
            with self.subTest(field=field), self.assertRaises((host.Error, ValueError)):host.status(self.config, self.binding, self.control)
        path.write_bytes(b'{"format":"x","format":"y"}')
        with self.assertRaisesRegex(host.Error, 'duplicate_control_field'):self.initialize()

    def test_shared_collector_lease_blocks_launch_under_another_revision(self):
        process, record, copied = self.launch()
        self.revision = 'b' * 64
        self.config = self.root/'next.conf'
        self.config.write_text(f'[global_tags]\nnoc_config_revision="{self.revision}"\n[agent]\n')
        self.config.chmod(0o600);self.bind()
        result = subprocess.run(self.command(), capture_output=True, timeout=8)
        self.assertEqual(result.returncode, 2)
        self.assertIn(b'collector_already_managed', result.stderr)
        self.assertIsNone(process.poll())
        self.assertEqual(json.loads((self.control/self.collector/'running.json').read_text()), record)

    def test_supervisor_sigkill_leaves_child_lease_and_fence_stops_owned_orphan(self):
        process, record, copied = self.launch()
        process.kill();process.wait(timeout=5)
        self.assertFalse(host.status(self.config, self.binding, self.control)['managed_lease_available'])
        result = subprocess.run(self.command(), capture_output=True, timeout=8)
        self.assertIn(b'collector_already_managed', result.stderr)
        report = self.fence()
        self.assertTrue(report['managed_lease_exclusive'])
        self.assertTrue(host.status(self.config, self.binding, self.control)['restart_fenced'])

    def test_fence_forwards_stop_through_live_supervisor(self):
        process, record, copied = self.launch()
        self.fence()
        self.assertEqual(process.wait(timeout=5), 1)  # fixture exits on SIGTERM
        self.assertTrue(host.status(self.config, self.binding, self.control)['managed_lease_available'])

    def test_stale_or_foreign_pid_metadata_cannot_signal_unrelated_lease_holder(self):
        process, record, copied = self.launch()
        lease_info = tuple(record['locks']['lease.lock'])
        with self.assertRaisesRegex(host.Error, 'running_identity_changed'):
            host.signal_owned(record | {'child_ticks':'0'}, 'child', lease_info, signal.SIGTERM)
        self.assertFalse(host.signal_owned(record | {'child_lease_fd':record['child_lease_fd']+1000},'child',lease_info,signal.SIGTERM))
        self.assertIsNone(process.poll())
        self.assertFalse(host.signal_owned(record | {'boot_id':str(__import__('uuid').uuid4())}, 'child', lease_info, signal.SIGTERM))
        with self.assertRaisesRegex(host.Error, 'running_identity_changed'):
            host.signal_owned(record, 'child', (0,0), signal.SIGTERM)
        self.assertIsNone(process.poll())

    def test_timeout_retains_durable_fence_and_original_spool(self):
        self.disk()
        original = self.segment.read_bytes()
        configuration = self.config.read_bytes()
        process, record, copied = self.launch(ignore_term=True)
        process.kill();process.wait(timeout=5)
        with self.assertRaisesRegex(host.Error, 'still_held_preserve_fence'):self.fence(timeout=0.15)
        fence = json.loads((self.control/self.collector/'fence.json').read_text())
        self.assertTrue(fence['restart_fenced'])
        result = subprocess.run(self.command(), capture_output=True, timeout=8)
        self.assertIn(b'collector_restart_fenced', result.stderr)
        self.assertEqual(self.segment.read_bytes(), original)
        self.assertEqual(self.config.read_bytes(), configuration)
        self.assertEqual(copied.read_bytes(), configuration)

    def test_sealed_configuration_survives_source_change_and_rejects_writes(self):
        raw = self.config.read_bytes()
        descriptor = host.pinned_config(raw)
        try:
            with self.assertRaises(OSError):os.write(descriptor,b'bad')
            with self.assertRaises(OSError):os.ftruncate(descriptor,0)
            self.assertEqual(os.read(descriptor,65536),raw)
        finally:os.close(descriptor)
        process, record, copied = self.launch()
        self.config.write_bytes(b'changed source after launch')
        self.assertEqual(copied.read_bytes(),raw)
        self.assertIsNone(process.poll())

    def test_startup_memfd_or_pidfd_failure_closes_fds_and_reaps_owned_child(self):
        before = set(os.listdir('/proc/self/fd'))
        with patch.object(host, 'pinned_config', side_effect=OSError('memfd unavailable')):
            with self.assertRaises(OSError):host.managed_run(self.config,self.binding,self.binary,self.binary_hash,self.control)
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)
        popen=host.subprocess.Popen;spawned=[]
        def track(*args, **kwargs):
            value=popen(*args,**kwargs);spawned.append(value);return value
        with patch.object(host.subprocess,'Popen',side_effect=track), patch.object(host.os,'pidfd_open',side_effect=OSError('pidfd unavailable')):
            with self.assertRaises(OSError):host.managed_run(self.config,self.binding,self.binary,self.binary_hash,self.control)
        self.assertEqual(len(spawned),2)  # version and managed launch
        self.assertIsNotNone(spawned[-1].poll())
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)

    def test_unsupported_binary_version_fails_before_namespace_creation(self):
        alternate=self.root/'true';shutil.copyfile('/usr/bin/true',alternate);alternate.chmod(0o755)
        with self.assertRaisesRegex(host.Error,'unsupported_or_changed_telegraf'):
            host.managed_run(self.config,self.binding,alternate,hashlib.sha256(alternate.read_bytes()).hexdigest(),self.control)
        self.assertFalse(self.control.exists())

    def test_capture_holds_both_locks_and_preserves_scoped_uncertainty(self):
        self.disk();report=self.fence()
        binding={key:value for key,value in self.actual.items() if key!='buffer_mode'}
        metric={'name':'cpu','fields':{'usage_idle':0},'tags':{'noc_config_revision':self.revision},'timestamp':1794510000123456789}
        with host.CaptureGuard(self.config,self.binding,self.control,report['fence_nonce']) as guard:
            for name in ('lease.lock','coordination.lock'):
                fd=os.open(self.control/self.collector/name,os.O_RDONLY)
                try:
                    with self.assertRaises(BlockingIOError):fcntl.flock(fd,fcntl.LOCK_SH|fcntl.LOCK_NB)
                finally:os.close(fd)
            with patch.object(export,'decode',return_value=[metric]):
                result=export.capture(self.config,self.root/'archive.tar',self.root/'decoder',binding,'b'*64,managed_guard=guard)
            self.assertEqual(result['source_quiescence'],'not_established')
            self.assertEqual(result['managed_fence']['capture_end']['fence_nonce'],report['fence_nonce'])
            self.assertEqual(result['live_queue_empty_status'],'unverified')
            with tarfile.open(self.root/'archive.tar') as archive:
                self.assertEqual(archive.extractfile('configuration.toml').read(),self.config.read_bytes())
        with self.assertRaisesRegex(host.Error,'guard_not_held'):guard.evidence(binding)

    def test_changed_fence_lock_or_config_during_decode_prevents_publication(self):
        self.disk();report=self.fence()
        binding={key:value for key,value in self.actual.items() if key!='buffer_mode'}
        fence=self.control/self.collector/'fence.json';original=fence.read_bytes()
        metric={'name':'cpu','fields':{'v':0},'tags':{'noc_config_revision':self.revision},'timestamp':1}
        for kind in ('fence','lease','configuration'):
            def mutate(*args):
                if kind=='fence':fence.rename(fence.with_suffix('.old'));fence.write_bytes(original);fence.chmod(0o600)
                elif kind=='lease':
                    path=self.control/self.collector/'lease.lock';path.rename(path.with_suffix('.old'));path.touch(mode=0o600)
                else:self.config.write_bytes(self.config.read_bytes()+b'# changed\n')
                return [metric]
            with self.subTest(kind=kind),host.CaptureGuard(self.config,self.binding,self.control,report['fence_nonce']) as guard:
                with patch.object(export,'decode',side_effect=mutate),self.assertRaises((host.Error,export.capacity.Unverified)):
                    export.capture(self.config,self.root/'archive.tar',self.root/'decoder',binding,'b'*64,managed_guard=guard)
                self.assertFalse((self.root/'archive.tar').exists())
                self.assertEqual(self.segment.read_bytes(),b'\x01x')
                # Restore before context cleanup, which also checks identities.
                if kind=='fence':fence.unlink();fence.with_suffix('.old').rename(fence)
                elif kind=='lease':
                    path=self.control/self.collector/'lease.lock';path.unlink();path.with_suffix('.old').rename(path)
                else:self.config.write_bytes(self.config.read_bytes().split(b'# changed')[0])

    def test_missing_wrong_nonce_and_contended_capture_clean_up_context_fds(self):
        self.initialize();before=set(os.listdir('/proc/self/fd'))
        with self.assertRaisesRegex(host.Error,'requires_fence'):
            with host.CaptureGuard(self.config,self.binding,self.control,str(__import__('uuid').uuid4())):pass
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)
        report=self.fence()
        with self.assertRaisesRegex(host.Error,'fence_changed'):
            with host.CaptureGuard(self.config,self.binding,self.control,str(__import__('uuid').uuid4())):pass
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)
        with host.Control(self.control,self.collector) as control:
            lease=control.lease()
            try:
                held=set(os.listdir('/proc/self/fd'))
                with self.assertRaises(BlockingIOError):
                    with host.CaptureGuard(self.config,self.binding,self.control,report['fence_nonce']):pass
                self.assertEqual(set(os.listdir('/proc/self/fd')),held)
            finally:os.close(lease)

    def test_lost_kernel_locks_cannot_be_replaced_by_retained_boolean_assertions(self):
        report=self.fence()
        binding={key:value for key,value in self.actual.items() if key!='buffer_mode'}
        with host.CaptureGuard(self.config,self.binding,self.control,report['fence_nonce']) as guard:
            for fd in (guard.lease,guard.control.coordination_fd):
                fcntl.flock(fd,fcntl.LOCK_UN)
                with self.assertRaisesRegex(host.Error,'exclusive_lock_not_held'):guard.evidence(binding)
                fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
            self.assertTrue(guard.evidence(binding)['managed_lease_exclusive'])
            with self.assertRaisesRegex(host.Error,'context_already_held'):guard.__enter__()

    def test_guard_revalidation_immediately_before_publication_rejects_late_state_change(self):
        self.disk();report=self.fence()
        binding={key:value for key,value in self.actual.items() if key!='buffer_mode'}
        metric={'name':'cpu','fields':{'v':0},'tags':{'noc_config_revision':self.revision},'timestamp':1}
        with host.CaptureGuard(self.config,self.binding,self.control,report['fence_nonce']) as guard:
            publish=export.publish
            def lost_lock(output,files,before_publish=None):
                fcntl.flock(guard.lease,fcntl.LOCK_UN)
                return publish(output,files,before_publish)
            with patch.object(export,'decode',return_value=[metric]),patch.object(export,'publish',side_effect=lost_lock):
                with self.assertRaisesRegex(export.capacity.Unverified,'guard_unverified'):
                    export.capture(self.config,self.root/'archive.tar',self.root/'decoder',binding,'b'*64,managed_guard=guard)
            self.assertFalse((self.root/'archive.tar').exists())
            self.assertFalse(list(self.root.glob('.noc-wal-export-*')))
            fcntl.flock(guard.lease,fcntl.LOCK_EX|fcntl.LOCK_NB)

    def test_json_observation_cannot_substitute_for_capture_guard(self):
        self.disk();binding={key:value for key,value in self.actual.items() if key!='buffer_mode'}
        with self.assertRaisesRegex(export.capacity.Unverified,'live_guard'):
            export.capture(self.config,self.root/'archive.tar',self.root/'decoder',binding,'b'*64,managed_guard={'managed_lease_exclusive':True})
        class AssertionOnly:
            def evidence(self, binding):return {'managed_lease_exclusive':True}
        with self.assertRaisesRegex(export.capacity.Unverified,'guard_unverified'):
            export.capture(self.config,self.root/'archive.tar',self.root/'decoder',binding,'b'*64,managed_guard=AssertionOnly())

    def test_cli_native_recovery_failure_preserves_source_and_reports_exit_two(self):
        self.disk();report=self.fence()
        recovery=self.plugin/(self.segment.name+'.START');recovery.write_bytes(b'original recovery state')
        command=self.command();command[2]='capture'
        command+=['--fence-nonce',report['fence_nonce'],'--decoder',str(self.root/'decoder'),
                  '--decoder-sha256','b'*64,'--output',str(self.root/'archive.tar')]
        result=subprocess.run(command,capture_output=True,text=True,timeout=5)
        self.assertEqual(result.returncode,2,result.stderr)
        self.assertIn('unsupported_native_recovery_file',result.stderr)
        self.assertNotIn('Traceback',result.stderr)
        self.assertEqual(recovery.read_bytes(),b'original recovery state')
        self.assertFalse((self.root/'archive.tar').exists())

    def test_executable_read_elapsed_budget_fails_and_closes_descriptor(self):
        before=set(os.listdir('/proc/self/fd'))
        with patch.object(host.time,'monotonic',side_effect=[0,11]):
            with self.assertRaisesRegex(host.Error,'collector_binary_read_budget'):
                host.binary_open(self.binary,self.binary_hash)
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)

    def test_lease_available_without_global_quiescence_when_unmanaged_writer_runs(self):
        # A real process launched directly takes no managed lease. This control
        # establishes the limitation rather than asserting universal exclusion.
        self.initialize();fd=host.pinned_config(self.config.read_bytes())
        try:
            process=subprocess.Popen([str(self.binary),'--config',f'/proc/self/fd/{fd}'],pass_fds=(fd,),
                                     stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,start_new_session=True)
            try:
                result=self.fence()
                self.assertIsNone(process.poll())
                self.assertTrue(result['managed_lease_exclusive'])
                self.assertEqual(result['global_source_quiescence'],'unverified')
            finally:
                if process.poll() is None:process.kill()
                process.wait(timeout=5)
        finally:os.close(fd)


if __name__=='__main__':unittest.main()
