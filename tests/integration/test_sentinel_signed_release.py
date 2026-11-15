"""Offline lifecycle qualification. The installed tests require an explicit owned lab.

Prerequisites: Linux, non-root user, dpkg/dpkg-deb/dpkg-query, O_TMPFILE/linkat/
renameat2 filesystem, two signed versions built by sentinel-release.py and a
development publisher. SENTINEL_SIGNED_LAB points to a private directory holding
nocctl, publisher-{private,public}.pem and release-{0.1.0,0.1.1}. Never uses host dpkg.
Mutable bytes are labelled opaque fixtures; this does not qualify enrollment.
"""
import contextlib
import fcntl
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import signal
import stat
import subprocess
import tempfile
import unittest

REPO = Path(__file__).resolve().parents[2]
SCRIPT = REPO/'scripts/sentinel-release.py'
spec = importlib.util.spec_from_file_location('sentinel_release', SCRIPT)
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ReleaseValidationTests(unittest.TestCase):
    def test_untrusted_json_shapes_fail_closed(self):
        for value in [None, [], True, {}, {'format': []}]:
            with self.subTest(value=value), self.assertRaises(release.Error):
                release.validate_receipt(value)
            with self.subTest(value=value), self.assertRaises(release.Error):
                release.validate_metadata(value)
        for raw in [b'{"a":1,"a":2}', b'{', b'\xff']:
            with self.assertRaises(release.Error):
                release.parse(raw)
        for value in ['01.1.0', '1.2', '1.2.3-rc', True, [], '../1.2.3']:
            with self.assertRaises(release.Error):
                release.version(value)
        self.assertFalse(release.uuid_valid('-'*36))
        self.assertFalse(release.uuid_valid('ABCDEFAB-ABCD-ABCD-ABCD-ABCDEFABCDEF'))

    def test_descriptor_creation_and_reads_refuse_links_and_special_files(self):
        with tempfile.TemporaryDirectory() as scratch:
            root = Path(scratch)
            (root/'link').symlink_to(root, target_is_directory=True)
            with self.assertRaises(OSError):
                release.private_dir(root/'link/child')
            self.assertFalse((root/'child').exists())
            fd = release.private_dir(root/'owned/child')
            try:
                release.publish(fd, 'complete.json', b'{"complete":true}\n')
                with self.assertRaises(FileExistsError):
                    release.publish(fd, 'complete.json', b'changed')
                self.assertEqual(release.read_at(fd, 'complete.json', private=True), b'{"complete":true}\n')
            finally:
                os.close(fd)
            os.mkfifo(root/'fifo', 0o600)
            with self.assertRaises(release.Error):
                release.read(root/'fifo')


@unittest.skipUnless(os.environ.get('SENTINEL_SIGNED_LAB'), 'explicit private signed-release lab required')
class SignedReleaseInstalledTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.lab = Path(os.environ['SENTINEL_SIGNED_LAB'])
        fd = release.open_path(cls.lab, os.O_RDONLY | os.O_DIRECTORY)
        try:
            s = os.fstat(fd)
            if os.geteuid() == 0 or s.st_uid != os.geteuid() or s.st_mode & 0o077:
                raise RuntimeError('non-root private lab required')
        finally:
            os.close(fd)
        for name in ['nocctl', 'publisher-private.pem', 'publisher-public.pem', 'release-0.1.0', 'release-0.1.1']:
            if not (cls.lab/name).exists():
                raise RuntimeError('missing signed-release lab prerequisite: '+name)

    def setUp(self):
        self.scratch = tempfile.TemporaryDirectory(prefix='case-', dir=self.lab)
        self.addCleanup(self.scratch.cleanup)
        self.root = Path(self.scratch.name)/'root'
        self.root.mkdir(mode=0o700)
        self.public = self.lab/'publisher-public.pem'
        self.old = self.lab/'release-0.1.0'
        self.new = self.lab/'release-0.1.1'
        self.control = self.root/'var/lib/aether-sentinel-release'

    def argv(self, action, target=None, key=None):
        args = ['--nocctl', str(self.lab/'nocctl'), action, '--root', str(self.root), '--public-key', str(key or self.public), '--disposable-root', '--apply']
        if target:
            args += ['--release', str(target)]
        return args

    def invoke(self, action, target=None, error=None, key=None):
        result = subprocess.run(['python3', str(SCRIPT), *self.argv(action, target, key)], capture_output=True, timeout=45)
        self.assertEqual(result.stderr, b'', result.stderr.decode(errors='replace'))
        parsed = json.loads(result.stdout)
        if error:
            self.assertEqual(result.returncode, 1, parsed)
            self.assertFalse(parsed['confirmed'])
            self.assertIn(error, parsed['error'])
        else:
            self.assertEqual(result.returncode, 0, parsed)
            self.assertTrue(parsed['confirmed'])
        return parsed

    def seed_mutable(self):
        config = self.root/'etc/aether-sentinel/sentinel.yaml'
        config.parent.mkdir(parents=True, mode=0o700)
        config.write_text('schema_version: 1\nrevision: 1\nsystem: {enabled: true}\ncontrol_plane: {origin: https://atlas.invalid, allowed_hosts: [atlas.invalid], workspace_id: 11111111-1111-4111-8111-111111111111, server_ca_file: /etc/aether-sentinel/ca.pem, identity_directory: /var/lib/aether-sentinel/identity, request_timeout: 1s, max_bytes_per_second: 1024}\nqueue: {directory: /var/lib/aether-sentinel/metrics, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\nlog_queue: {directory: /var/lib/aether-sentinel/logs, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\nrecords_queue: {directory: /var/lib/aether-sentinel/records, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n')
        config.chmod(0o600)
        for kind, lock in [('identity', 'instance.lock'), ('metrics', 'instance.lock'), ('logs', '.collector.lock'), ('records', 'instance.lock')]:
            directory = self.root/'var/lib/aether-sentinel'/kind
            directory.mkdir(parents=True, mode=0o700)
            directory.chmod(0o700)
            for name in [lock, 'opaque-fixture-key', 'opaque-fixture-state', 'opaque-fixture-original']:
                path = directory/name
                path.write_bytes(b'LABELLED OPAQUE PACKAGE PRESERVATION FIXTURE\x00'+os.urandom(256))
                path.chmod(0o600)
        return self.mutable_snapshot()

    def mutable_snapshot(self):
        result = {}
        for base in [self.root/'etc/aether-sentinel', self.root/'var/lib/aether-sentinel']:
            for path in base.rglob('*'):
                s = path.stat(follow_symlinks=False)
                result[str(path.relative_to(self.root))] = (stat.S_IMODE(s.st_mode), s.st_ino, hashlib.sha256(path.read_bytes()).hexdigest() if path.is_file() else None)
        return result

    def clone_signed(self, name, mutate):
        target = Path(self.scratch.name)/name
        shutil.copytree(self.new, target)
        mutate(target)
        (target/'manifest.json').unlink()
        (target/'manifest.sig').unlink()
        subprocess.run([str(self.lab/'nocctl'), 'bundle-seal', '--directory', str(target), '--release', 'aether-sentinel@0.1.1', '--key', str(self.lab/'publisher-private.pem')], check=True, stdout=subprocess.DEVNULL, timeout=10)
        return target

    def crash(self, action, target, boundary):
        # Lab-only monkeypatches kill the owned wrapper at real durable boundaries.
        # Production code has no fault switches; dpkg operations remain actual.
        source = '''import importlib.util,os,signal,sys
s=importlib.util.spec_from_file_location("release",sys.argv[1]);m=importlib.util.module_from_spec(s);s.loader.exec_module(m)
boundary=sys.argv[2]
original_publish=m.publish
original_run=m.Executable.run
def publish(directory,name,raw,replace=False):
    original_publish(directory,name,raw,replace)
    if (boundary=="pending" and name=="pending.json") or (boundary=="receipt" and name=="current.json") or (boundary=="history" and name.endswith(".json") and name not in ("pending.json","current.json")):
        os.kill(os.getpid(),signal.SIGKILL)
def run(self,args,*a,**kw):
    result=original_run(self,args,*a,**kw)
    if boundary=="dpkg" and self.path=="/usr/bin/dpkg": os.kill(os.getpid(),signal.SIGKILL)
    return result
m.publish=publish;m.Executable.run=run
sys.argv=[sys.argv[1],*sys.argv[3:]]
m.main()
'''
        result = subprocess.run(['python3', '-c', source, str(SCRIPT), boundary, *self.argv(action, target)], capture_output=True, timeout=45)
        self.assertEqual(result.returncode, -signal.SIGKILL, (result.stdout, result.stderr))
        self.assertTrue((self.control/'pending.json').is_file())

    def test_actual_install_update_rollback_uninstall_preserves_all_mutable_bytes(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        self.invoke('install', self.new)
        self.invoke('rollback', self.old)
        self.invoke('uninstall')
        self.assertEqual(self.mutable_snapshot(), before)
        self.assertFalse((self.root/'usr/lib/aether-sentinel/aether-sentinel').exists())
        self.assertEqual(len(list((self.control/'history').glob('*.json'))), 4)
        self.assertFalse((self.control/'pending.json').exists())
        self.invoke('install', self.old, error='version_high_water')
        self.invoke('install', self.new)
        self.assertEqual(self.mutable_snapshot(), before)

    def test_active_lock_denies_before_pending_or_dpkg(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        path = self.root/'var/lib/aether-sentinel/identity/instance.lock'
        with path.open('rb') as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            self.invoke('install', self.new, error='collector_instance_active')
        self.assertEqual(self.mutable_snapshot(), before)
        self.assertFalse((self.control/'pending.json').exists())

    def test_tampering_foreign_signer_extra_files_and_downgrade_denied(self):
        self.invoke('install', self.old)
        target = Path(self.scratch.name)/'tampered'
        shutil.copytree(self.new, target)
        with (target/'aether-sentinel.deb').open('ab') as out:
            out.write(b'tamper')
        self.invoke('install', target, error='owned_command_failed')
        (target/'extra').write_text('untrusted')
        self.invoke('install', target, error='exact_signed_release_directory')
        private = Path(self.scratch.name)/'foreign-private.pem'
        public = Path(self.scratch.name)/'foreign-public.pem'
        subprocess.run([str(self.lab/'nocctl'), 'bundle-keygen', '--private', str(private), '--public', str(public)], check=True, stdout=subprocess.DEVNULL)
        self.invoke('install', self.new, error='publisher_change', key=public)
        foreign = Path(self.scratch.name)/'foreign-release'
        shutil.copytree(self.new, foreign)
        (foreign/'manifest.json').unlink()
        (foreign/'manifest.sig').unlink()
        subprocess.run([str(self.lab/'nocctl'), 'bundle-seal', '--directory', str(foreign), '--release', 'aether-sentinel@0.1.1', '--key', str(private)], check=True, stdout=subprocess.DEVNULL)
        self.invoke('install', foreign, error='signature verification failed')
        self.invoke('install', self.old, error='increasing_release_version')
        self.assertFalse((self.control/'pending.json').exists())

    def test_incompatible_and_malformed_signed_metadata_denied(self):
        self.invoke('install', self.old)
        def incompatible(target):
            meta = json.loads((target/'release.json').read_bytes())
            meta['state_contract'] = 'unsupported'
            (target/'release.json').write_bytes(release.canonical(meta))
        target = self.clone_signed('incompatible', incompatible)
        self.invoke('install', target, error='state_contract')
        def malformed(target):
            meta = json.loads((target/'release.json').read_bytes())
            meta['payload'][0]['path'] = []
            (target/'release.json').write_bytes(release.canonical(meta))
        target = self.clone_signed('malformed', malformed)
        self.invoke('install', target, error='invalid_release_payload')

    def test_signed_control_scripts_are_rejected_without_execution(self):
        self.invoke('install', self.old)
        def add_script(target):
            stage = Path(self.scratch.name)/'evil-package'
            subprocess.run(['/usr/bin/dpkg-deb', '--raw-extract', str(target/'aether-sentinel.deb'), str(stage)], check=True)
            (stage/'DEBIAN/postinst').write_text('#!/bin/sh\nexit 0\n')
            (stage/'DEBIAN/postinst').chmod(0o755)
            subprocess.run(['/usr/bin/dpkg-deb', '--build', '--root-owner-group', str(stage), str(target/'aether-sentinel.deb')], check=True, stdout=subprocess.DEVNULL)
        target = self.clone_signed('scripted', add_script)
        self.invoke('install', target, error='scripts_triggers_or_extra_control_forbidden')
        self.assertFalse((self.control/'pending.json').exists())

    def test_signed_package_relationship_directives_are_rejected(self):
        self.invoke('install', self.old)
        def add_directive(target):
            stage = Path(self.scratch.name)/'relationship-package'
            subprocess.run(['/usr/bin/dpkg-deb', '--raw-extract', str(target/'aether-sentinel.deb'), str(stage)], check=True)
            with (stage/'DEBIAN/control').open('ab') as out:
                out.write(b'Replaces: unrelated-package\n')
            subprocess.run(['/usr/bin/dpkg-deb', '--build', '--root-owner-group', str(stage), str(target/'aether-sentinel.deb')], check=True, stdout=subprocess.DEVNULL)
        target = self.clone_signed('relationship', add_directive)
        self.invoke('install', target, error='noncanonical_or_unsafe_package_control')
        self.assertFalse((self.control/'pending.json').exists())

    def test_database_script_file_list_and_unknown_payload_denied(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        info = self.root/'var/lib/dpkg/info'
        script = info/'aether-sentinel.prerm'
        script.write_text('#!/bin/sh\nexit 0\n')
        script.chmod(0o755)
        self.invoke('uninstall', error='unexpected_installed_package_control_file')
        script.unlink()
        listing = info/'aether-sentinel.list'
        raw = listing.read_bytes()
        listing.write_bytes(raw+b'/etc/aether-sentinel/sentinel.yaml\n')
        self.invoke('uninstall', error='file_list_disagrees')
        listing.write_bytes(raw)
        binary = self.root/'usr/lib/aether-sentinel/aether-sentinel'
        with binary.open('ab') as out:
            out.write(b'unknown')
        self.invoke('uninstall', error='installed_bytes_changed')
        self.assertEqual(self.mutable_snapshot(), before)

    def test_database_version_and_unsafe_or_missing_used_state_are_preserved(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        status = self.root/'var/lib/dpkg/status'
        original = status.read_bytes()
        status.write_bytes(original.replace(b'Version: 0.1.0', b'Version: 0.9.0'))
        self.invoke('install', self.new, error='database_disagrees')
        self.assertEqual(status.read_bytes(), original.replace(b'Version: 0.1.0', b'Version: 0.9.0'))
        status.write_bytes(original)
        lock = self.root/'var/lib/aether-sentinel/metrics/instance.lock'
        lock.chmod(0o644)
        self.invoke('install', self.new, error='unsafe_state_lock')
        lock.chmod(0o600)
        lock.rename(lock.with_name('held-lock'))
        self.invoke('install', self.new, error='missing_used_state_lock')
        lock.with_name('held-lock').rename(lock)
        config = self.root/'etc/aether-sentinel/sentinel.yaml'
        config.rename(config.with_name('held-config'))
        self.invoke('install', self.new, error='configuration_missing_with_retained_state')
        config.with_name('held-config').rename(config)
        self.assertEqual(self.mutable_snapshot(), before)
        self.assertFalse((self.control/'pending.json').exists())

    def test_unsafe_paths_cache_binding_and_pending_uuid_denied(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        queue = self.root/'var/lib/aether-sentinel/metrics'
        queue.rename(queue.with_name('metrics-held'))
        queue.symlink_to(queue.with_name('metrics-held'), target_is_directory=True)
        self.invoke('install', self.new, error='Not a directory')
        queue.unlink()
        queue.with_name('metrics-held').rename(queue)
        self.crash('install', self.new, 'pending')
        pending = self.control/'pending.json'
        original = pending.read_bytes()
        value = json.loads(original)
        value['operation_id'] = '-'*36
        pending.write_bytes(release.canonical(value))
        self.invoke('resume', error='invalid_pending_release_operation')
        pending.write_bytes(original)
        current = self.control/'current.json'
        original = current.read_bytes()
        value = json.loads(original)
        wrong = '0.0.1-'+value['cache'].split('-')[1]
        shutil.copytree(self.control/'cache'/value['cache'], self.control/'cache'/wrong)
        value['cache'] = wrong
        current.write_bytes(release.canonical(value))
        self.invoke('resume', error='cache_name_disagrees')
        current.write_bytes(original)
        self.invoke('resume')
        self.assertEqual(self.mutable_snapshot(), before)

    def test_real_sigkill_recovery_at_pending_dpkg_receipt_and_history(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        for boundary in ['pending', 'dpkg', 'receipt', 'history']:
            with self.subTest(boundary=boundary):
                self.crash('install', self.new, boundary)
                self.invoke('install', self.new, error='explicit_resume')
                self.invoke('resume')
                self.assertFalse((self.control/'pending.json').exists())
                self.assertEqual(self.mutable_snapshot(), before)
                self.invoke('rollback', self.old)

    def test_initial_install_and_uninstall_sigkill_resume(self):
        self.crash('install', self.old, 'pending')
        self.invoke('resume')
        before = self.seed_mutable()
        self.crash('uninstall', None, 'dpkg')
        self.invoke('resume')
        self.assertEqual(self.mutable_snapshot(), before)

    def test_actual_dpkg_lock_failure_retains_pending_for_explicit_resume(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        with (self.root/'var/lib/dpkg/lock-frontend').open('r+b') as lock:
            fcntl.lockf(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            self.invoke('install', self.new, error='owned_command_failed_2')
        self.assertTrue((self.control/'pending.json').is_file())
        self.invoke('resume')
        self.assertEqual(self.mutable_snapshot(), before)

    def test_signed_partial_replacement_resumes_but_unknown_replacement_is_preserved(self):
        self.invoke('install', self.old)
        before = self.seed_mutable()
        old_binary = (self.root/'usr/lib/aether-sentinel/aether-sentinel').read_bytes()
        self.crash('install', self.new, 'dpkg')
        binary = self.root/'usr/lib/aether-sentinel/aether-sentinel'
        binary.write_bytes(b'unknown executable; labelled negative fixture')
        self.invoke('resume', error='unknown_installed_bytes')
        self.assertEqual(binary.read_bytes(), b'unknown executable; labelled negative fixture')
        binary.write_bytes(old_binary)
        self.invoke('resume')
        self.assertEqual(self.mutable_snapshot(), before)


if __name__ == '__main__':
    unittest.main()
