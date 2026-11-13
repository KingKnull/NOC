"""Local filesystem, durable alarm/outbox and configuration-fencing regressions."""
import contextlib
from dataclasses import replace
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('capacity_watchdog', ROOT / 'watchdog/watchdog.py')
watchdog = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = watchdog
spec.loader.exec_module(watchdog)


class Transport:
    def __init__(self, accepted=False):
        self.accepted = accepted
        self.sent = []

    def send(self, payload):
        self.sent.append(payload)
        return self.accepted

    def probe(self, probe):
        return False, 'probe_unavailable'


class CollectorCapacityWatchdog(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix='noc-capacity-watchdog-')
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.collector = '10000000-0000-4000-8000-000000000001'
        self.revision = 'a' * 64
        self.spool = self.root / 'buffer' / self.collector / self.revision
        self.spool.mkdir(parents=True)
        self.wal = self.spool / 'private.wal'
        self.wal.write_bytes(b'private-source-data' * 100)
        self.telegraf = self.root / 'telegraf.conf'
        self.telegraf.write_text(f'[global_tags]\nnoc_config_revision="{self.revision}"\n[agent]\nbuffer_strategy="disk"\nbuffer_disk_sync=true\nbuffer_directory="{self.spool}"\n')
        self.raw = json.loads((ROOT / 'watchdog/config.example.json').read_text())
        for key in ('state_path', 'token_file', 'ca_file'):
            self.raw[key] = str(self.root / key)
        self.raw['capacity_probes'] = [{
            'name': 'collector-local-capacity', 'config_file': str(self.telegraf),
            'configuration_sha256': hashlib.sha256(self.telegraf.read_bytes()).hexdigest(),
            'collector_id': self.collector, 'config_revision': self.revision,
            'storage_budget_bytes': 1, 'reserve_free_bytes': 1,
        }]
        self.config_file = self.root / 'watchdog.json'
        self.cfg = self.load()
        self.probe = self.cfg.capacity_probes[0]

    def load(self):
        self.config_file.write_text(json.dumps(self.raw))
        return watchdog.Config.load(self.config_file)

    def state(self, cfg=None):
        state = watchdog.State(cfg or self.cfg)
        self.addCleanup(state.close)
        return state

    def observe(self, state, now, probe=None):
        probe = probe or self.probe
        return state.observe(probe, *watchdog.check_capacity(probe), now)

    def test_local_pressure_alarm_is_durable_when_platform_and_fallback_are_down(self):
        before = self.wal.read_bytes()
        state = watchdog.State(self.cfg)
        for now in (100, 110):
            self.assertIsNone(self.observe(state, now))
        state.close()
        state = self.state()
        self.assertEqual(self.observe(state, 120), 'firing')
        self.assertIsNone(self.observe(state, 130))
        for endpoint in self.cfg.probes:
            state.observe(endpoint, False, 'probe_unavailable', 130)
        transport = Transport()
        state.flush(transport, 130)
        self.assertEqual(len(transport.sent), 1)
        payload = transport.sent[0]
        self.assertEqual(payload['kind'], 'collector_capacity_watchdog')
        self.assertEqual(payload['error_class'], 'capacity_attention')
        self.assertEqual(payload['collector_id'], self.collector)
        self.assertEqual(state.report()['pending_notifications'], 1)
        self.assertEqual(state.report()['probes'][0]['probe_kind'], 'collector_capacity')
        self.assertIn('no enforced quota', state.report()['capacity_claim'])
        for private in (str(self.root), 'private.wal', 'private-source-data'):
            self.assertNotIn(private, json.dumps(payload))
        self.assertEqual(self.wal.read_bytes(), before)

    def test_missing_unreadable_or_replaced_configuration_cannot_clear_capacity_alarm(self):
        # Start with a generous declared budget, then a real scan failure.
        probe = replace(self.probe, storage_budget_bytes=10**9)
        cfg = replace(self.cfg, capacity_probes=(probe,))
        state = self.state(cfg)
        original = self.telegraf.read_bytes()
        self.telegraf.write_bytes(original + b'# different configuration\n')
        for now in (100, 110, 120):
            self.observe(state, now, probe)
        self.assertEqual(state.report()['probes'][0]['status'], 'alarm')
        self.telegraf.write_bytes(original)
        self.assertIsNone(self.observe(state, 130, probe))
        self.telegraf.unlink()
        self.assertIsNone(self.observe(state, 140, probe))
        self.assertEqual(state.report()['probes'][0]['status'], 'alarm')
        self.telegraf.write_bytes(original)
        self.wal.unlink()
        self.wal.symlink_to(self.root)
        self.assertIsNone(self.observe(state, 145, probe))
        self.wal.unlink()
        self.spool.rmdir()
        self.assertIsNone(self.observe(state, 150, probe))
        self.spool.mkdir()
        self.assertIsNone(self.observe(state, 160, probe))
        self.assertEqual(self.observe(state, 170, probe), 'recovered')
        phases = state.db.execute('SELECT episode_id,phase FROM outbox ORDER BY sequence').fetchall()
        self.assertEqual([r['phase'] for r in phases], ['firing', 'recovered'])
        self.assertEqual(phases[0]['episode_id'], phases[1]['episode_id'])

    def test_recovery_waits_for_original_alarm_acceptance_and_retries_keep_identity(self):
        state = watchdog.State(self.cfg)
        for now in (100, 110, 120):
            self.observe(state, now)
        transport = Transport()
        state.flush(transport, 120)
        original = transport.sent[0]
        # Trusted capacity evidence can clear only after the recovery threshold.
        for now in (121, 122):
            state.observe(self.probe, True, 'capacity_within_declared_limits', now)
        state.close()
        state = self.state()
        self.assertEqual(state.flush(transport, 123), 0)
        transport.accepted = True
        self.assertEqual(state.flush(transport, 130), 1)
        self.assertEqual(transport.sent[1], original)
        self.assertEqual(state.flush(transport, 130), 1)
        self.assertEqual(transport.sent[2]['state'], 'recovered')
        self.assertEqual(transport.sent[2]['occurrence_id'], original['occurrence_id'])
        self.assertEqual(state.report()['pending_notifications'], 0)

    def test_capacity_identity_revision_and_budget_changes_require_state_reconciliation(self):
        state = watchdog.State(self.cfg)
        state.close()
        for key, value in [
            ('storage_budget_bytes', 1000), ('reserve_free_bytes', 1000),
            ('config_revision', 'b'*64), ('configuration_sha256', 'b'*64),
            ('collector_id', '20000000-0000-4000-8000-000000000001'),
            ('config_file', self.root/'other.conf'),
        ]:
            changed = replace(self.probe, **{key: value})
            with self.subTest(key=key), self.assertRaises(ValueError):
                watchdog.State(replace(self.cfg, capacity_probes=(changed,)))

    def test_rejects_unbounded_ambiguous_or_unbound_capacity_configuration(self):
        original = self.raw['capacity_probes'][0].copy()
        for changed in [
            {'storage_budget_bytes': True}, {'storage_budget_bytes': 0},
            {'reserve_free_bytes': -1}, {'reserve_free_bytes': 2**63},
            {'configuration_sha256': ''}, {'config_revision': 'X'*64},
            {'collector_id': 'not-a-uuid'}, {'collector_id': 1},
            {'config_file': 'relative.conf'}, {'config_file': '/tmp/../private.conf'},
            {'name': 'noc-readiness'}, {'name': 'private/path'}, {'command': '/bin/sh'},
        ]:
            self.raw['capacity_probes'] = [original | changed]
            with self.subTest(changed=changed), self.assertRaises(ValueError):
                self.load()
        self.raw['capacity_probes'] = [original]*17
        with self.assertRaises(ValueError):
            self.load()

    def test_endpoint_only_policy_fingerprint_remains_compatible(self):
        self.raw.pop('capacity_probes')
        cfg = self.load()
        original_policy = {'id': cfg.watchdog_id, 'route': cfg.fallback_route,
                           'gateway': cfg.fallback_url,
                           'probes': [(p.name,p.url,p.expected_status) for p in cfg.probes]}
        original_digest = hashlib.sha256(json.dumps(original_policy, sort_keys=True).encode()).hexdigest()
        self.assertEqual(cfg.routing_fingerprint(), original_digest)
        state = self.state(cfg)
        self.assertNotIn('capacity_claim', state.report())

    def test_duplicate_policy_keys_and_oversized_configuration_are_rejected(self):
        raw = self.config_file.read_text().replace('"storage_budget_bytes": 1', '"storage_budget_bytes": 1, "storage_budget_bytes": 1000000000')
        self.config_file.write_text(raw)
        with self.assertRaisesRegex(ValueError, 'Duplicate'):
            watchdog.Config.load(self.config_file)
        self.config_file.write_text(' '*(watchdog.MAX_RESPONSE+1))
        with self.assertRaisesRegex(ValueError, 'byte budget'):
            watchdog.Config.load(self.config_file)

    def test_missing_bundled_inspector_is_an_unverified_observation(self):
        with patch.object(watchdog.importlib.util, 'module_from_spec', side_effect=FileNotFoundError('private-install-path')):
            self.assertEqual(watchdog.check_capacity(self.probe), (False, 'capacity_unverified'))

    def test_malformed_health_conclusions_cannot_recover_an_alarm(self):
        state = self.state()
        for now in (100,110,120):
            self.observe(state, now)
        for now, error in [(130,'healthy'), (140,'capacity_attention'), (150,'untrusted-source')]:
            state.observe(self.probe, True, error, now)
        self.assertEqual(state.report()['probes'][0]['status'], 'alarm')
        self.assertEqual(state.report()['pending_notifications'], 1)

    def test_once_runs_capacity_checks_and_status_never_inspects_or_sends(self):
        transport = Transport()
        for _ in range(self.cfg.failure_threshold):
            with patch.object(sys,'argv',['watchdog.py','--config',str(self.config_file),'--once']), patch.object(watchdog,'HTTPS',return_value=transport), patch.object(watchdog.signal,'signal'):
                self.assertEqual(watchdog.main(), 0)
        self.assertTrue(any(p['kind']=='collector_capacity_watchdog' for p in transport.sent))
        output = io.StringIO()
        with patch.object(sys,'argv',['watchdog.py','--config',str(self.config_file),'--status']), patch.object(watchdog,'HTTPS',side_effect=AssertionError('status must not send')), patch.object(watchdog,'check_capacity',side_effect=AssertionError('status must not inspect')), contextlib.redirect_stdout(output):
            self.assertEqual(watchdog.main(),0)
        self.assertIn('capacity_claim',json.loads(output.getvalue()))


if __name__ == '__main__':
    unittest.main()
