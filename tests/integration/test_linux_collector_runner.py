"""Adversarial evidence validation; synthetic fixtures prove no installed path."""
import copy
import importlib.util
import json
from pathlib import Path
import unittest
from collector_fixture import current_contract_fixture

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location('linux_collector', ROOT / 'scripts/qualify-linux-collector.py')
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)
LOOP = RUNNER.LOOP


def fixture():
    source = current_contract_fixture(ROOT / 'tests/integration/fixtures/monitoring-loop-stage-current-v2.json', LOOP.required_database_schema())
    db = copy.deepcopy(source['stages'][1]['detail'])
    stamp = lambda second: f'2026-11-13T10:00:{second:02}Z'
    collector = {'template': 'host_linux', 'settings': {}, 'asset_id': '40000000-0000-4000-8000-000000000091',
                 'source_asset_id': 'lab:linux:host', 'max_age_seconds': 3600, 'buffer_mode': 'disk',
                 'buffer_evidence': 'SYNTHETIC fixture; no live qualification', 'reason': 'Fixture only',
                 'requested_by': db['requester_id'], 'requested_at': stamp(1), 'revision': 1}
    collector['definition_hash'] = LOOP.sha(LOOP.go_json(collector))
    collector.update(approved_by=db['reviewer_id'], approved_at=stamp(2))
    frame_specs = [(3, 3, 204, 'online'), (5, 5, 503, 'api_outage'), (8, 5, 204, 'online'),
                   (9, 9, 503, 'store_outage'), (12, 9, 204, 'online'),
                   (14, 5, 204, 'online'), (15, 5, 204, 'online'), (16, 5, 204, 'online')]
    frames = []
    for received, sampled, status, phase in frame_specs:
        batch = {'metrics': [{'name': name, 'tags': {'host': 'SYNTHETIC-host', 'noc_config_revision': collector['definition_hash']},
                            'fields': {field: 42}, 'timestamp': LOOP.clock(stamp(sampled))}
                            for name, (field, _) in RUNNER.FIELDS.items()]}
        raw = LOOP.go_json(batch)
        frames.append({'frame': len(frames)+1, 'batch_json': raw, 'batch_json_sha256': LOOP.sha(raw),
                       'batch_json_bytes': len(raw.encode()), 'received_at': stamp(received),
                       'http_status': status, 'phase': phase})
    freshness = lambda second: {'last_seen': stamp(second), 'last_sample_at': stamp(second)}
    cycles = [{'name': name, 'before': freshness(before), 'offline_after': freshness(before),
               'rejected_frame': rejected, 'crashed_at': stamp(crash), 'reconnected_at': stamp(reconnect),
               'wal': {'files': 1, 'bytes': 1024, 'sha256': LOOP.sha('SYNTHETIC WAL')}, 'replay_frames': [replayed]}
              for name, before, rejected, crash, reconnect, replayed in
              [('api_outage', 3, 2, 6, 7, 3), ('store_outage', 5, 4, 10, 11, 5)]]
    details = [
        {'telegraf': 'Telegraf 1.40.3 SYNTHETIC', 'telegraf_sha256': LOOP.sha('SYNTHETIC binary'),
         'store_metrics_sha256': LOOP.sha('SYNTHETIC metrics'), 'host_profile': {'os': 'linux'}},
        db,
        {'connector_id': '30000000-0000-4000-8000-000000000091', 'asset_id': collector['asset_id'],
         'collector': collector, 'tls_verification_enabled': True,
         'configuration_sha256': LOOP.sha('SYNTHETIC applied config'),
         'exported_configuration_sha256': LOOP.sha('SYNTHETIC exported config')},
        {'cycles': cycles, 'duplicate_before': freshness(9), 'duplicate_after': freshness(9), 'duplicate_statuses': [204, 204, 204]},
        {'verified_metrics': [f'telegraf_{name}_{field}' for name, (field, _) in RUNNER.FIELDS.items()],
         'verified_units': {f'telegraf_{name}_{field}': unit for name, (field, unit) in RUNNER.FIELDS.items()},
         'exact_source_samples_present': True, 'value_relative_tolerance': 1e-12, 'value_absolute_tolerance': 1e-12,
         'export_sha256': LOOP.sha('SYNTHETIC export'), 'export_samples': 7},
        {'production_ready': False, 'full_g1_accepted': False, 'ingress_trace': frames,
         'negative_statuses': {'wrong_token': 401, 'reserved_workspace': 400, 'site_scope': 404,
                              'retired_token': 401, 'new_token': 204, 'disabled_token': 401}},
    ]
    run_id, manifest = LOOP.sha('SYNTHETIC run'), LOOP.sha('SYNTHETIC source')
    records = [{'format': 'monitoring-loop-stage-v2', 'run_id': run_id, 'source_manifest_sha256': manifest,
                'stage': stage, 'recorded_at': stamp(at), 'detail': detail}
               for stage, at, detail in zip(RUNNER.STAGES, (0, 1, 3, 17, 18, 20), details)]
    options = {'run_id': run_id, 'source_manifest_sha256': manifest,
               'started_at': LOOP.clock(stamp(0)), 'finished_at': LOOP.clock(stamp(21)),
               'telegraf_hash': details[0]['telegraf_sha256'], 'test': RUNNER.TEST, 'validator': RUNNER.validate_stages}
    return records, options


class LinuxCollectorEvidence(unittest.TestCase):
    def test_old_or_incomplete_database_ledger_never_qualifies(self):
        current = LOOP.required_database_schema()
        for version, ledger in ((21, list(range(1, 22))),
                                (current, list(range(2, current + 1))),
                                (current, [True] + list(range(2, current + 1))),
                                (current + 1, list(range(1, current + 2))),
                                (current, None)):
            self.reject(lambda s: s[1]['detail'].update(schema_version=version, schema_versions=ledger))

    def interpret(self, records=None, skip=False):
        expected, options = fixture()
        records = expected if records is None else records
        events = [{'Action': 'run', 'Test': RUNNER.TEST}]
        events += [{'Action': 'output', 'Test': RUNNER.TEST,
                    'Output': LOOP.MARKER + json.dumps(record) + '\n'} for record in records]
        events += [{'Action': 'skip' if skip else 'pass', 'Test': RUNNER.TEST}, {'Action': 'pass'}]
        return LOOP.interpret_go_events('\n'.join(json.dumps({**event, 'Package': LOOP.PACKAGE}) for event in events), 0, **options)

    def reject(self, edit):
        records, _ = fixture()
        edit(records)
        self.assertTrue(self.interpret(records)[1])

    def test_complete_synthetic_trace_and_skip_boundary(self):
        self.assertFalse(self.interpret()[1])
        self.assertTrue(self.interpret(skip=True)[1])

    def test_missing_reordered_empty_or_foreign_stages_fail_closed(self):
        for edit in (lambda r: r.pop(), lambda r: r.reverse(),
                     lambda r: r[3].update(detail={}), lambda r: r[0].update(run_id='0'*64)):
            self.reject(edit)

    def test_replay_requires_native_bytes_original_values_and_original_clocks(self):
        self.reject(lambda r: r[3]['detail']['cycles'][0]['wal'].update(bytes=0))
        self.reject(lambda r: r[3]['detail']['cycles'][0].update(replay_frames=[1]))
        for member, value in [('timestamp', LOOP.clock('2026-11-13T10:00:07Z')), ('fields', {'usage_idle': 43})]:
            def edit(records):
                frame = records[-1]['detail']['ingress_trace'][2]
                batch = LOOP.strict_json(frame['batch_json'])
                batch['metrics'][0][member] = value
                raw = LOOP.go_json(batch)
                frame.update(batch_json=raw, batch_json_sha256=LOOP.sha(raw), batch_json_bytes=len(raw.encode()))
            self.reject(edit)

    def test_wire_hash_and_byte_cost_cannot_be_forged_or_truncated(self):
        self.reject(lambda r: r[-1]['detail']['ingress_trace'][1].update(batch_json_sha256='0'*64))
        self.reject(lambda r: r[-1]['detail']['ingress_trace'][1].update(batch_json_bytes=1))
        self.reject(lambda r: r[-1]['detail']['ingress_trace'].pop(2))

    def test_failed_or_duplicate_delivery_cannot_refresh_health(self):
        self.reject(lambda r: r[3]['detail']['cycles'][0]['offline_after'].update(last_seen='2026-11-13T10:00:06Z'))
        self.reject(lambda r: r[3]['detail']['duplicate_after'].update(last_sample_at='2026-11-13T10:00:16Z'))

    def test_revocation_tls_scope_and_production_claims_cannot_be_skipped(self):
        self.reject(lambda r: r[2]['detail'].update(tls_verification_enabled=False))
        self.reject(lambda r: r[-1]['detail']['negative_statuses'].update(retired_token=204))
        self.reject(lambda r: r[-1]['detail'].update(production_ready=True))
        self.reject(lambda r: r[2]['detail']['collector'].update(asset_id='40000000-0000-4000-8000-000000000092'))

    def test_query_coverage_and_precision_cannot_be_weakened(self):
        self.reject(lambda r: r[4]['detail']['verified_metrics'].pop())
        self.reject(lambda r: r[4]['detail'].update(exact_source_samples_present=False))
        self.reject(lambda r: r[4]['detail'].update(value_relative_tolerance=1e-3))
        self.reject(lambda r: r[4]['detail']['verified_units'].update(telegraf_net_bytes_recv='kilobytes'))

    def test_malformed_nested_values_never_escape_as_a_passing_trace(self):
        for edit in (lambda r: r[3]['detail'].update(cycles=None),
                     lambda r: r[-1]['detail'].update(ingress_trace=['broken']),
                     lambda r: r[4]['detail'].update(verified_metrics=None)):
            self.reject(edit)


if __name__ == '__main__':
    unittest.main()
