"""Managed storage-stop process tests; the ELF collector is explicitly synthetic."""
import json
import importlib.util
import os
from pathlib import Path
import select
import signal
import subprocess
import time
import unittest
from unittest.mock import patch

fixture_path = Path(__file__).with_name('test_collector_host.py')
fixture_spec = importlib.util.spec_from_file_location('storage_guard_host_fixtures', fixture_path)
fixtures = importlib.util.module_from_spec(fixture_spec)
fixture_spec.loader.exec_module(fixtures)

host = fixtures.host


class CollectorStorageGuard(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        fixtures.CollectorHost.setUpClass.__func__(cls)

    @classmethod
    def tearDownClass(cls):
        fixtures.CollectorHost.tearDownClass.__func__(cls)

    bind = fixtures.CollectorHost.bind
    disk = fixtures.CollectorHost.disk
    command = fixtures.CollectorHost.command
    launch = fixtures.CollectorHost.launch

    def setUp(self):
        fixtures.CollectorHost.setUp(self)
        self.policy = {'version': 1, 'storage_budget_bytes': 1048576, 'reserve_free_bytes': 1,
                       'stop_headroom_bytes': 65536, 'resume_headroom_bytes': 262144,
                       'poll_milliseconds': 250, 'scan_milliseconds': 500, 'max_entries': 100}
        self.policy_path = self.root / 'storage-policy.json'
        self.policy_path.write_text(json.dumps(self.policy))
        self.policy_path.chmod(0o600)

    def enroll(self):
        return host.storage_operation(self.config, self.binding, self.control, policy_path=self.policy_path)

    def resume(self, event):
        return host.storage_operation(self.config, self.binding, self.control, resume_event=event)

    def state(self):
        with host.Control(self.control, self.collector, create=False) as control:
            with control.coordinated():
                return host.StorageGuard.read(control, self.actual)

    def namespace(self):
        return {p.name: p.read_bytes() for p in (self.control / self.collector).iterdir()}

    def test_policy_exact_bounded_private_and_no_float_or_boolean_aliases(self):
        for field in self.policy:
            for value in (None, True, 1.5, '1', -1, 1 << 60):
                with self.subTest(field=field, value=value), self.assertRaises(host.Error):
                    host.storage_policy(self.policy | {field: value})
            missing = dict(self.policy)
            del missing[field]
            with self.assertRaises(host.Error):
                host.storage_policy(missing)
        for raw in (json.dumps(self.policy)[:-1] + ',"version":1}',
                    json.dumps(self.policy | {'Version': 1}), '{}', '[]', ' ' * 8193):
            self.policy_path.write_text(raw)
            with self.assertRaises((host.Error, ValueError)):
                host.load_storage_policy(self.policy_path)
        self.policy_path.write_text(json.dumps(self.policy))
        self.policy_path.chmod(0o644)
        with self.assertRaises(host.Error):
            host.load_storage_policy(self.policy_path)
        self.policy_path.chmod(0o600)
        linked = self.root / 'linked-policy'
        os.link(self.policy_path, linked)
        with self.assertRaises(host.Error):
            host.load_storage_policy(self.policy_path)
        linked.unlink()
        linked.symlink_to(self.policy_path)
        with self.assertRaises(OSError):
            host.load_storage_policy(linked)

    def test_memory_enrollment_refused_before_namespace_changes(self):
        with self.assertRaisesRegex(host.Error, 'requires_disk'):
            self.enroll()
        self.assertFalse(self.control.exists())

    def test_enrollment_is_immutable_and_same_policy_retry_never_resets_state(self):
        self.disk()
        initial = self.enroll()
        before = self.namespace()
        self.assertFalse(initial['enforces_quota'])
        self.assertEqual(initial['event']['operation'], 'armed')
        self.assertEqual(self.enroll(), initial)
        self.assertEqual(self.namespace(), before)
        self.policy_path.write_text(json.dumps(self.policy | {'poll_milliseconds': 500}))
        with self.assertRaisesRegex(host.Error, 'reconciliation_required'):
            self.enroll()
        self.assertEqual(self.namespace(), before)

    def test_low_or_unverified_initial_headroom_cannot_enroll(self):
        self.disk()
        pressure = self.spool / 'synthetic-pressure'
        pressure.write_bytes(b'x' * self.policy['storage_budget_bytes'])
        with self.assertRaisesRegex(host.Error, 'headroom_unverified'):
            self.enroll()
        self.assertFalse((self.control / self.collector / 'storage-protocol.json').exists())
        pressure.unlink()
        (self.spool / 'unsafe').symlink_to(self.segment)
        with self.assertRaisesRegex(host.Error, 'headroom_unverified'):
            self.enroll()

    def test_missing_changed_or_unsafe_guard_records_cannot_reinitialize_or_start(self):
        self.disk()
        enrolled = self.enroll()
        directory = self.control / self.collector
        state = directory / 'storage-state.json'
        saved = state.read_bytes()
        state.unlink()
        with self.assertRaisesRegex(host.Error, 'state_incomplete'):
            self.enroll()
        self.assertFalse(state.exists())
        state.write_bytes(saved)
        state.chmod(0o600)
        event = directory / ('storage-event-' + enrolled['event']['event_id'] + '.json')
        original = event.read_bytes()
        changed = json.loads(original)
        changed['reason'] = 'edited'
        event.write_text(json.dumps(changed))
        with self.assertRaisesRegex(host.Error, 'event_changed'):
            self.state()
        event.write_bytes(original)
        event.chmod(0o644)
        with self.assertRaisesRegex(host.Error, 'unsafe_control_file'):
            self.state()

    def test_start_requires_resume_margin_and_leaves_armed_event_unchanged(self):
        self.disk()
        self.enroll()
        (self.spool / 'synthetic-pressure').write_bytes(b'x' * 800000)
        before = self.namespace()
        process = subprocess.run(self.command(), capture_output=True, text=True, timeout=8)
        self.assertEqual(process.returncode, 2)
        self.assertIn('headroom_unverified', process.stderr)
        self.assertEqual(self.namespace(), before)

    def test_live_pressure_stops_preserves_wal_and_requires_explicit_fresh_resume(self):
        self.disk()
        self.enroll()
        original = self.segment.read_bytes()
        process, _, _ = self.launch()
        pressure = self.spool / 'synthetic-pressure'
        pressure.write_bytes(b'x' * self.policy['storage_budget_bytes'])
        process.wait(timeout=8)
        self.assertEqual(process.returncode, 2)
        protocol, stopped = self.state()
        self.assertEqual(stopped['operation'], 'stop_requested')
        self.assertEqual(stopped['reason'], 'storage_pressure_or_unverified')
        self.assertEqual(stopped['observation']['status'], 'capacity_attention')
        self.assertEqual(self.segment.read_bytes(), original)
        stopped_files = self.namespace()
        retry = subprocess.run(self.command(), capture_output=True, text=True, timeout=8)
        self.assertEqual(retry.returncode, 2)
        self.assertIn('restart_fenced', retry.stderr)
        self.assertEqual(self.namespace(), stopped_files)
        with self.assertRaisesRegex(host.Error, 'headroom_unverified'):
            self.resume(stopped['event_id'])
        self.assertEqual(self.namespace(), stopped_files)
        # Only the synthetic extra file is removed by the test. No guard code
        # deletes, truncates or repairs a native WAL record.
        pressure.unlink()
        resumed = self.resume(stopped['event_id'])
        self.assertEqual(resumed['event']['previous_event_id'], stopped['event_id'])
        self.assertEqual(resumed['event']['operation'], 'resumed')
        self.assertEqual(self.resume(stopped['event_id']), resumed)
        self.assertEqual(self.segment.read_bytes(), original)
        process, _, _ = self.launch()
        process.send_signal(signal.SIGTERM)
        process.wait(timeout=8)
        self.assertEqual(self.state()[1]['reason'], 'operator_stop_requested')
        for name, raw in stopped_files.items():
            if name not in ('storage-state.json', 'running.json'):
                self.assertEqual((self.control / self.collector / name).read_bytes(), raw)

    def test_unverified_running_inspection_stops_without_touching_originals(self):
        self.disk()
        self.enroll()
        original = self.segment.read_bytes()
        process, _, _ = self.launch()
        (self.spool / 'unsafe').symlink_to(self.segment)
        process.wait(timeout=8)
        stopped = self.state()[1]
        self.assertEqual(stopped['observation']['status'], 'unverified')
        self.assertEqual(stopped['observation']['error_class'], 'unsafe_buffer_entry')
        self.assertEqual(self.segment.read_bytes(), original)

    def test_stop_intent_does_not_claim_quiescence_before_forced_shutdown(self):
        self.disk()
        self.enroll()
        process, _, _ = self.launch(ignore_term=True)
        (self.spool / 'synthetic-pressure').write_bytes(b'x' * self.policy['storage_budget_bytes'])
        deadline = time.monotonic() + 4
        while self.state()[1]['operation'] != 'stop_requested':
            self.assertLess(time.monotonic(), deadline)
            time.sleep(0.02)
        status = host.status(self.config, self.binding, self.control)
        self.assertFalse(status['managed_lease_available'])
        self.assertTrue(status['restart_fenced'])
        self.assertIsNone(process.poll())
        process.wait(timeout=8)
        self.assertTrue(host.status(self.config, self.binding, self.control)['managed_lease_available'])

    def test_resume_cannot_race_live_lease_or_use_an_obsolete_event(self):
        self.disk()
        self.enroll()
        process, _, _ = self.launch()
        running = self.state()[1]
        before = self.namespace()
        with self.assertRaises(BlockingIOError):
            self.resume(running['event_id'])
        self.assertEqual(self.namespace(), before)
        process.send_signal(signal.SIGTERM)
        process.wait(timeout=8)
        with self.assertRaisesRegex(host.Error, 'event_changed'):
            self.resume(running['event_id'])

    def test_supervisor_sigkill_stops_child_and_preserves_interrupted_launch_intent(self):
        self.disk()
        self.enroll()
        process, record, _ = self.launch()
        running = self.state()[1]
        child_fd = os.pidfd_open(record['child_pid'])
        try:
            process.kill()
            process.wait(timeout=5)
            self.assertTrue(select.select([child_fd], [], [], 5)[0], 'child survived guarded supervisor death')
            self.assertEqual(self.state()[1], running)
            status = host.status(self.config, self.binding, self.control)
            self.assertTrue(status['managed_lease_available'])
            self.assertTrue(status['restart_fenced'])
            resumed = self.resume(running['event_id'])
            self.assertEqual(resumed['event']['operation'], 'resumed')
        finally:
            os.close(child_fd)

    def test_storage_resume_preserves_existing_repair_fence_and_originals(self):
        self.disk()
        self.enroll()
        process, _, _ = self.launch()
        process.send_signal(signal.SIGTERM)
        process.wait(timeout=8)
        stopped = self.state()[1]
        host.request_fence(self.config, self.binding, self.control, self.repair)
        before = self.namespace()
        original = self.segment.read_bytes()
        with self.assertRaisesRegex(host.Error, 'repair_restart_fenced'):
            self.resume(stopped['event_id'])
        self.assertEqual(self.namespace(), before)
        self.assertEqual(self.segment.read_bytes(), original)

    def test_failed_child_launch_retains_intent_and_requires_resume(self):
        self.disk()
        self.enroll()
        with patch.object(host, 'verified_version', return_value='Telegraf 1.40.3 (fixture)'), \
                patch.object(host.subprocess, 'Popen', side_effect=OSError('fixture launch failed')):
            with self.assertRaises(OSError):
                host.managed_run(self.config, self.binding, self.binary, self.binary_hash, self.control)
        running = self.state()[1]
        self.assertEqual(running['operation'], 'running')
        self.assertTrue(host.status(self.config, self.binding, self.control)['restart_fenced'])
        self.assertEqual(self.resume(running['event_id'])['event']['operation'], 'resumed')

    def test_binary_capability_uncertainty_cannot_launch_or_consume_armed_event(self):
        self.disk()
        self.enroll()
        before = self.namespace()
        for value in (b'file-capabilities-fixture', OSError(13, 'permission fixture')):
            options = {'side_effect': value} if isinstance(value, OSError) else {'return_value': value}
            with patch.object(host.os, 'getxattr', **options), self.assertRaises(host.Error):
                host.managed_run(self.config, self.binding, self.binary, self.binary_hash, self.control)
            self.assertEqual(self.namespace(), before)

    def test_boolean_inode_alias_and_changed_predecessor_fail_closed(self):
        self.disk()
        self.enroll()
        process, _, _ = self.launch()
        process.send_signal(signal.SIGTERM)
        process.wait(timeout=8)
        protocol, stopped = self.state()
        directory = self.control / self.collector
        state = directory / 'storage-state.json'
        saved = state.read_bytes()
        forged = json.loads(saved)
        forged['event_inode'][0] = True
        state.write_text(json.dumps(forged))
        with self.assertRaisesRegex(host.Error, 'state_incomplete'):
            self.state()
        state.write_bytes(saved)
        previous = directory / ('storage-event-' + stopped['previous_event_id'] + '.json')
        previous.write_bytes(previous.read_bytes().replace(b'managed_launch_intent', b'changed_launch_intent'))
        with self.assertRaisesRegex(host.Error, 'lineage_changed'):
            self.resume(stopped['event_id'])


if __name__ == '__main__':
    unittest.main()
