"""Synthetic adversarial evidence checks; these fixtures qualify no live system."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


RUNNER = module('commit_qualification', ROOT / 'scripts/qualify-collector-commit.py')
FREEZE = module('commit_freeze', ROOT / 'scripts/run-collector-commit-lab.py')
LOOP = RUNNER.LOOP


def fixture():
    stamp = lambda second: f'2026-11-14T10:00:{second:02}Z'
    ids = [f'{number:08}-0000-4000-8000-000000000001' for number in (2, 3, 4, 5)]
    requester, reviewer, connector, asset = ids
    collector = {'template': 'host_linux', 'asset_id': asset, 'buffer_mode': 'disk',
                 'requested_by': requester}
    collector['definition_hash'] = LOOP.sha(LOOP.go_json(collector))
    collector['approved_by'] = reviewer
    freshness = lambda second: {'last_seen': stamp(second), 'last_sample_at': stamp(second)}
    enrollment = {'connector_id': connector, 'asset_id': asset, 'collector': collector,
                  'tls_verification_enabled': True, 'baseline': freshness(1),
                  'exported_configuration_sha256': LOOP.sha('SYNTHETIC export'),
                  'applied_configuration_sha256': LOOP.sha('SYNTHETIC applied file')}
    cycles = []
    for index, mode in enumerate(('deferred_commit_failure', 'api_sigkill_after_store')):
        second = 3 + 2*index
        batch = {'metrics': [{'name': name, 'timestamp': LOOP.clock(stamp(second)),
                             'tags': {'noc_config_revision': collector['definition_hash']},
                             'fields': {field: value}}
                            for name, field, value in [('cpu', 'usage_idle', 42.5), ('internal_agent', 'metrics_gathered', 2)]]}
        raw = LOOP.go_json(batch)
        export = '\n'.join(json.dumps({'metric': {'workspace_id': LOOP.CORE, 'connector_id': connector,
                         'asset_id': asset, 'site': 'Commit lab', '__name__': f'telegraf_{m["name"]}_{next(iter(m["fields"]))}'},
                         'values': list(m['fields'].values()), 'timestamps': [m['timestamp']//1000000]})
                         for m in batch['metrics']) + '\n'
        before, recovered = LOOP.sha('SYNTHETIC before'+mode), LOOP.sha('SYNTHETIC recovered'+mode)
        cycle = {'mode': mode, 'failure_http_status': 500 if index == 0 else 0,
                 'batch_json': raw, 'batch_sha256': LOOP.sha(raw), 'source_timestamp_ns': LOOP.clock(stamp(second)),
                 'before': freshness(1 if index == 0 else 3), 'after_failure': freshness(1 if index == 0 else 3),
                 'after_replay': freshness(second), 'before_domain_sha256': before, 'failed_domain_sha256': before,
                 'recovered_domain_sha256': recovered, 'duplicate_domain_sha256': recovered,
                 'duplicate_statuses': [204, 204, 204], 'sample_count': 2,
                 'workspace_tables': ['connectors', 'observation_receipts', 'check_observations', 'audit_records', 'ui_changes', 'ui_cursors'],
                 'wal': {'files': 1, 'bytes': 1000, 'sha256': LOOP.sha('SYNTHETIC WAL')},
                 'original_store_samples_present': True, 'replay_batch_sha256': LOOP.sha(raw),
                 'store_before_retry_export': export, 'store_after_retry_export': export,
                 'store_before_retry_sha256': LOOP.sha(export), 'store_after_retry_sha256': LOOP.sha(export)}
        limits = {'samples_per_second': 500, 'sample_burst': 5000, 'bytes_per_second': 1048576,
                  'byte_burst': 2097152, 'max_series': 10000}
        policy = {'version': 1, 'workspace': copy.deepcopy(limits), 'collector': copy.deepcopy(limits),
                  'series_retention_seconds': 86400}
        policy_hash = LOOP.capacity_policy(policy)
        before_quota = {scope: {'policy_sha256': policy_hash, 'sample_tokens': 5000*1000000,
                               'byte_tokens': 2097152*1000000, 'updated_at': stamp(1)}
                        for scope in ('workspace', 'collector')}
        before_quota['series_counts'] = {'workspace': 2, 'collector': 2}
        after_quota = copy.deepcopy(before_quota)
        for scope in ('workspace', 'collector'):
            after_quota[scope].update(sample_tokens=(5000-2)*1000000,
                                     byte_tokens=(2097152-len(raw.encode()))*1000000, updated_at=stamp(second))
        cycle['failed_admission'] = {'policy': policy, 'policy_sha256': policy_hash, 'before': before_quota,
                                    'after': after_quota, 'sample_cost': 2, 'byte_cost': len(raw.encode())}
        if index == 0:
            cycle.update(postgresql_sqlstate='23514', trigger_deferrable=True)
        else:
            cycle.update(api_exit_signal='SIGKILL', barrier={'samples': 2, 'samples_sha256': LOOP.sha('SYNTHETIC samples'),
                                                           'accepted_at': stamp(6)})
        cycles.append(cycle)
    details = [
        {'telegraf': 'Telegraf 1.40.3 SYNTHETIC', 'telegraf_sha256': LOOP.sha('SYNTHETIC binary'),
         'api_topology': 'separate test executable process with actual API/domain code',
         'inputs': 'synthetic two-metric file; installed Telegraf disk WAL and HTTPS output'},
        {'non_owner': True, 'superuser': False, 'bypass_rls': False, 'schema_version': LOOP.required_database_schema(), 'schema_versions': list(range(1, LOOP.required_database_schema()+1)),
         'server_version_num': 170011, 'requester_id': requester, 'reviewer_id': reviewer}, enrollment,
        {'cycles': cycles, 'value_relative_tolerance': 1e-12, 'value_absolute_tolerance': 1e-12},
        {'production_ready': False, 'full_g1_accepted': False, 'api_processes_started': 5, 'api_processes_reaped': 5,
         'collector_processes_started': 5, 'collector_processes_reaped': 5}]
    run, manifest = LOOP.sha('SYNTHETIC run'), LOOP.sha('SYNTHETIC manifest')
    stages = [{'format': 'monitoring-loop-stage-v2', 'run_id': run, 'source_manifest_sha256': manifest,
               'stage': name, 'recorded_at': stamp(second), 'detail': detail}
              for name, second, detail in zip(RUNNER.STAGES, (0, 1, 2, 7, 8), details)]
    return stages, (run, manifest, LOOP.clock(stamp(0)), LOOP.clock(stamp(9)), details[0]['telegraf_sha256'])


class CommitEvidence(unittest.TestCase):
    def reject(self, edit):
        stages, args = fixture()
        edit(stages)
        with self.assertRaises((ValueError, TypeError, KeyError)):
            RUNNER.validate_stages(stages, *args)

    def test_complete_synthetic_fixture(self):
        stages, args = fixture()
        RUNNER.validate_stages(stages, *args)

    def test_old_or_incomplete_database_ledger_never_qualifies(self):
        current = LOOP.required_database_schema()
        for version, ledger in ((21, list(range(1, 22))),
                                (current, list(range(2, current + 1))),
                                (current, [True] + list(range(2, current + 1))),
                                (current + 1, list(range(1, current + 2))),
                                (current, None)):
            self.reject(lambda s: s[1]['detail'].update(schema_version=version, schema_versions=ledger))

    def test_wrong_source_clock_or_fabricated_freshness_rejected(self):
        self.reject(lambda s: s[3]['detail']['cycles'][0]['after_failure'].update(last_seen='2026-11-14T10:00:03Z'))
        self.reject(lambda s: s[3]['detail']['cycles'][1].update(source_timestamp_ns=1))
        self.reject(lambda s: s[3]['detail']['cycles'][1]['after_replay'].update(last_sample_at='2026-11-14T10:00:06Z'))

    def test_statement_failure_or_missing_crash_barrier_rejected(self):
        self.reject(lambda s: s[3]['detail']['cycles'][0].update(trigger_deferrable=False))
        self.reject(lambda s: s[3]['detail']['cycles'][1].update(api_exit_signal='SIGTERM'))
        self.reject(lambda s: s[3]['detail']['cycles'][1].pop('barrier'))

    def test_changed_or_duplicate_store_export_rejected(self):
        def edit(stages, duplicate=False):
            cycle = stages[3]['detail']['cycles'][0]
            raw = cycle['store_after_retry_export']
            raw = raw + raw if duplicate else raw.replace('42.5', '43.5')
            cycle.update(store_after_retry_export=raw, store_after_retry_sha256=LOOP.sha(raw))
        self.reject(edit)
        self.reject(lambda s: edit(s, True))

    def test_float_clocks_do_not_qualify_as_integer_evidence(self):
        # Python compares an exactly representable float equal to an integer;
        # neither the ns collector payload nor the ms export permits that type.
        def change(stages, key):
            cycle = stages[3]['detail']['cycles'][0]
            if key == 'batch_json':
                batch = json.loads(cycle[key])
                batch['metrics'][0]['timestamp'] = float(batch['metrics'][0]['timestamp'])
                raw = json.dumps(batch)
                cycle.update(batch_json=raw, batch_sha256=LOOP.sha(raw), replay_batch_sha256=LOOP.sha(raw))
                # Exercise the original-body oracle directly, not admission byte cost.
                return RUNNER.original_samples(cycle, stages[2]['detail'])
            rows = [json.loads(line) for line in cycle[key + '_export'].splitlines()]
            rows[0]['timestamps'][0] = float(rows[0]['timestamps'][0])
            raw = '\n'.join(map(json.dumps, rows))
            cycle[key + '_export'] = raw
            cycle[key + '_sha256'] = LOOP.sha(raw)
            RUNNER.stored_samples(cycle, key, RUNNER.original_samples(cycle, stages[2]['detail']))

        for key in ('batch_json', 'store_before_retry', 'store_after_retry'):
            with self.subTest(key=key), self.assertRaises(ValueError):
                change(fixture()[0], key)

    def test_incomplete_snapshot_or_unreaped_process_rejected(self):
        self.reject(lambda s: s[3]['detail']['cycles'][0]['workspace_tables'].remove('observation_receipts'))
        self.reject(lambda s: s[3]['detail']['cycles'][0].update(duplicate_domain_sha256=LOOP.sha('changed')))
        self.reject(lambda s: s[4]['detail'].update(api_processes_reaped=4))
        self.reject(lambda s: s[4]['detail'].update(production_ready=True))

    def test_missing_stage_or_other_run_rejected(self):
        self.reject(lambda s: s.pop())
        self.reject(lambda s: s[3].update(run_id=LOOP.sha('other')))

    def test_refunded_or_incorrect_attempt_cost_rejected(self):
        self.reject(lambda s: s[3]['detail']['cycles'][0]['failed_admission'].update(byte_cost=1))
        self.reject(lambda s: s[3]['detail']['cycles'][0]['failed_admission']['after']['collector'].update(sample_tokens=5000*1000000))

    def test_snapshot_is_independent_and_archive_has_exact_source_bytes(self):
        with tempfile.TemporaryDirectory() as folder:
            root, frozen = Path(folder)/'root', Path(folder)/'frozen'
            embedded = ('backend/internal/logintel/attack_mappings.json',
                        'backend/internal/platform/testdata/schema043_runtime_grants.sql',
                        'backend/internal/evidence/testdata/checkpoint.json')
            for name in ('backend/go.mod', 'backend/go.sum', 'backend/sample.go', 'backend/db/example.sql',
                         'deployment/monitoring-loop.lab.yaml', 'scripts/runner.py',
                         'third_party/telegraf-wal/wal.go', 'third_party/telegraf-wal/LICENSE',
                          'third_party/telegraf-wal/UPSTREAM.json', *embedded):
                p = root/name
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text('original '+name)
            manifest = FREEZE.freeze(root, frozen)
            self.assertTrue(set(embedded).issubset(manifest),
                            'snapshot omitted embedded backend JSON/SQL data')
            (root/'backend/sample.go').write_text('concurrent edit')
            self.assertEqual((frozen/'backend/sample.go').read_text(), 'original backend/sample.go')
            bundle = Path(folder)/'source.tar.gz'
            FREEZE.archive(frozen, manifest, bundle)
            import tarfile
            with tarfile.open(bundle) as archive:
                self.assertEqual(set(archive.getnames()), set(manifest))
                for name, digest in manifest.items():
                    import hashlib
                    self.assertEqual(hashlib.sha256(archive.extractfile(name).read()).hexdigest(), digest)
            with self.assertRaises(FileExistsError):
                FREEZE.archive(frozen, manifest, bundle)


if __name__ == '__main__':
    unittest.main()
