#!/usr/bin/env python3
"""Qualify real collector retry across PostgreSQL COMMIT failure and API SIGKILL."""
import importlib.util
import json
from pathlib import Path
import signal

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('commit_loop', ROOT / 'scripts/qualify-monitoring-loop.py')
LOOP = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(LOOP)
TEST = 'TestCollectorCommitCrashLiveInstalledComponents'
STAGES = ('prerequisites', 'database', 'enrollment', 'replay', 'complete')


def freshness(value):
    LOOP.require(LOOP.exact(value, ('last_seen', 'last_sample_at')), 'complete source clocks required')
    return {key: LOOP.clock(clock) for key, clock in value.items()}


def original_samples(cycle, enrollment):
    raw = cycle.get('batch_json')
    LOOP.require(isinstance(raw, str) and 0 < len(raw.encode()) <= 262144
                 and cycle.get('batch_sha256') == LOOP.sha(raw), 'original request bytes/hash required')
    batch = LOOP.strict_json(raw)
    LOOP.require(LOOP.exact(batch, ('metrics',)) and isinstance(batch['metrics'], list)
                 and len(batch['metrics']) == 2, 'original two-metric request required')
    wanted = {}
    for metric in batch['metrics']:
        LOOP.require(LOOP.exact(metric, ('name', 'tags', 'fields', 'timestamp'))
                     and metric['name'] in ('cpu', 'internal_agent')
                     and LOOP.integer(metric['timestamp'], 1)
                     and metric['timestamp'] == cycle['source_timestamp_ns']
                     and isinstance(metric['tags'], dict) and len(metric['tags']) <= 32
                     and metric['tags'].get('noc_config_revision') == enrollment['collector']['definition_hash'],
                     'original metric identity/source clock differs')
        field = 'usage_idle' if metric['name'] == 'cpu' else 'metrics_gathered'
        LOOP.require(LOOP.exact(metric['fields'], (field,))
                     and type(metric['fields'][field]) in (int, float)
                     and metric['fields'][field] == (42.5 if field == 'usage_idle' else 2),
                     'declared synthetic metric values differ')
        labels = {'workspace_id': LOOP.CORE, 'connector_id': enrollment['connector_id'],
                  'asset_id': enrollment['asset_id'], 'site': 'Commit lab',
                  '__name__': 'telegraf_' + metric['name'] + '_' + field}
        for key, value in metric['tags'].items():
            LOOP.require(key in ('host', 'cpu', 'noc_config_revision') and isinstance(value, str),
                         'unexpected synthetic source tag')
            if key != 'noc_config_revision':
                labels[key] = value
        identity = (LOOP.go_json(labels), metric['timestamp'] // 1000000)
        LOOP.require(identity not in wanted, 'duplicate original sample identity')
        wanted[identity] = metric['fields'][field]
    LOOP.require(len(wanted) == 2, 'two distinct original metric identities required')
    return wanted


def stored_samples(cycle, prefix, wanted):
    raw = cycle.get(prefix + '_export')
    LOOP.require(isinstance(raw, str) and 0 < len(raw.encode()) <= 4 << 20
                 and cycle.get(prefix + '_sha256') == LOOP.sha(raw), 'store export bytes/hash differ')
    found = {}
    for line in raw.splitlines():
        if not line:
            continue
        sample = LOOP.strict_json(line)
        LOOP.require(LOOP.exact(sample, ('metric', 'values', 'timestamps'))
                     and isinstance(sample['metric'], dict)
                     and isinstance(sample['values'], list)
                     and isinstance(sample['timestamps'], list)
                     and len(sample['values']) == len(sample['timestamps']), 'store sample framing differs')
        for value, timestamp in zip(sample['values'], sample['timestamps']):
            LOOP.require(LOOP.integer(timestamp, 1), 'integer store timestamp in milliseconds required')
            identity = (LOOP.go_json(sample['metric']), timestamp)
            if identity in wanted:
                LOOP.require(type(value) in (int, float) and value == wanted[identity],
                             'original stored value differs')
                found[identity] = found.get(identity, 0) + 1
    LOOP.require(set(found) == set(wanted), 'original stored labels/timestamps missing')
    # The installed profile configures 1ms store deduplication. Verify one
    # exported logical sample for each original series/clock after retries.
    LOOP.require(all(count == 1 for count in found.values()), 'duplicate logical store samples remain')


def validate_stages(stages, run_id, manifest, started_at, finished_at, telegraf_hash=None):
    LOOP.require(LOOP.digest(run_id) and LOOP.digest(manifest) and len(stages) == len(STAGES),
                 'complete current commit/crash stages required')
    details, previous = {}, started_at
    for name, record in zip(STAGES, stages):
        LOOP.require(LOOP.exact(record, ('format', 'run_id', 'source_manifest_sha256', 'stage', 'recorded_at', 'detail'))
                     and record['format'] == 'monitoring-loop-stage-v2'
                     and record['run_id'] == run_id and record['source_manifest_sha256'] == manifest
                     and record['stage'] == name and isinstance(record['detail'], dict), 'stage identity/order differs')
        at = LOOP.clock(record['recorded_at'])
        LOOP.require(previous <= at <= finished_at, 'stage clock outside current command')
        previous = at
        details[name] = record['detail']
    pre, db, en = (details[name] for name in STAGES[:3])
    LOOP.require(pre.get('telegraf_sha256') == telegraf_hash and LOOP.digest(telegraf_hash)
                 and pre.get('telegraf', '').startswith('Telegraf 1.40.3 ')
                 and pre.get('api_topology') == 'separate test executable process with actual API/domain code'
                 and pre.get('inputs') == 'synthetic two-metric file; installed Telegraf disk WAL and HTTPS output',
                 'installed collector and separate process scope required')
    LOOP.require(db.get('non_owner') is True and db.get('superuser') is False and db.get('bypass_rls') is False
                 and LOOP.current_database_profile(db) and LOOP.integer(db.get('server_version_num'), 170000, 179999)
                 and LOOP.identifier(db.get('requester_id')) and LOOP.identifier(db.get('reviewer_id'))
                 and db['requester_id'] != db['reviewer_id'], 'non-owner PostgreSQL/separate approval required')
    collector = en.get('collector', {})
    LOOP.require(LOOP.identifier(en.get('connector_id')) and LOOP.identifier(en.get('asset_id'))
                 and collector.get('asset_id') == en['asset_id'] and collector.get('template') == 'host_linux'
                 and collector.get('buffer_mode') == 'disk' and collector.get('requested_by') == db['requester_id']
                 and collector.get('approved_by') == db['reviewer_id'] and en.get('tls_verification_enabled') is True
                 and LOOP.digest(en.get('exported_configuration_sha256'))
                 and LOOP.digest(en.get('applied_configuration_sha256')), 'approved collector/TLS binding required')
    definition = {k: v for k, v in collector.items() if k not in ('definition_hash', 'approved_by', 'approved_at')}
    LOOP.require(LOOP.sha(LOOP.go_json(definition)) == collector.get('definition_hash'), 'definition hash differs')
    baseline = freshness(en.get('baseline'))
    recovery = details['replay']
    cycles = recovery.get('cycles')
    LOOP.require(isinstance(cycles, list) and len(cycles) == 2
                 and [c.get('mode') for c in cycles] == ['deferred_commit_failure', 'api_sigkill_after_store'],
                 'both COMMIT rejection and API crash/retry required')
    for cycle in cycles:
        before, failed, replay = (freshness(cycle.get(key)) for key in ('before', 'after_failure', 'after_replay'))
        source = cycle.get('source_timestamp_ns')
        LOOP.require(LOOP.integer(source, 1) and max(before.values()) < source <= previous
                     and before == baseline and before == failed and set(replay.values()) == {source},
                     'failed or replayed batch fabricated source freshness')
        LOOP.require(LOOP.digest(cycle.get('before_domain_sha256'))
                     and cycle['before_domain_sha256'] == cycle.get('failed_domain_sha256')
                     and LOOP.digest(cycle.get('recovered_domain_sha256'))
                     and cycle['recovered_domain_sha256'] != cycle['before_domain_sha256']
                     and cycle['recovered_domain_sha256'] == cycle.get('duplicate_domain_sha256')
                     and cycle.get('duplicate_statuses') == [204, 204, 204], 'failed/duplicate domain projections changed')
        tables = cycle.get('workspace_tables')
        LOOP.require(isinstance(tables, list) and len(set(tables)) == len(tables)
                     and {'connectors', 'observation_receipts', 'check_observations', 'audit_records', 'ui_changes', 'ui_cursors'} <= set(tables)
                     and not {'telemetry_admission_buckets', 'telemetry_series_registry'} & set(tables),
                     'operational snapshot must include receipts, clocks and journals separately from capacity')
        wal = cycle.get('wal', {})
        LOOP.require(LOOP.integer(wal.get('files'), 1, 10000) and LOOP.integer(wal.get('bytes'), 1, 32 << 20)
                     and LOOP.digest(wal.get('sha256')) and cycle.get('original_store_samples_present') is True
                     and cycle.get('sample_count') == 2, 'persisted original WAL/store evidence required')
        wanted = original_samples(cycle, en)
        admission = cycle.get('failed_admission', {})
        policy = admission.get('policy', {})
        policy_hash = LOOP.capacity_policy(policy)
        LOOP.require(admission.get('policy_sha256') == policy_hash and admission.get('sample_cost') == 2
                     and admission.get('byte_cost') == len(cycle['batch_json'].encode()), 'actual admission costs required')
        before_quota, after_quota = admission.get('before'), admission.get('after')
        LOOP.quota_snapshot(before_quota, policy, policy_hash)
        LOOP.quota_snapshot(after_quota, policy, policy_hash)
        LOOP.require(before_quota['series_counts'] == after_quota['series_counts'], 'failed retry changed series count')
        for scope in ('workspace', 'collector'):
            old, new, limits = before_quota[scope], after_quota[scope], policy[scope]
            interval = LOOP.clock(new['updated_at']) - LOOP.clock(old['updated_at'])
            LOOP.require(0 <= interval <= 240*10**9, 'admission reservation clock differs')
            for key, rate, burst, cost in [('sample_tokens', 'samples_per_second', 'sample_burst', 'sample_cost'),
                                         ('byte_tokens', 'bytes_per_second', 'byte_burst', 'byte_cost')]:
                expected = min(limits[burst]*1000000, old[key] + interval//1000*limits[rate]) - admission[cost]*1000000
                LOOP.require(new[key] == expected, 'failed attempt admission reservation refunded/changed')
        stored_samples(cycle, 'store_before_retry', wanted)
        stored_samples(cycle, 'store_after_retry', wanted)
        LOOP.require(cycle.get('replay_batch_sha256') == cycle['batch_sha256'], 'automatic WAL retry changed original bytes')
        if cycle['mode'] == 'deferred_commit_failure':
            LOOP.require(cycle.get('failure_http_status') == 500 and cycle.get('postgresql_sqlstate') == '23514'
                         and cycle.get('trigger_deferrable') is True, 'actual deferred PostgreSQL commit error required')
        else:
            barrier = cycle.get('barrier', {})
            LOOP.require(cycle.get('failure_http_status') == 0 and cycle.get('api_exit_signal') == 'SIGKILL'
                         and barrier.get('samples') == 2 and LOOP.digest(barrier.get('samples_sha256'))
                         and source <= LOOP.clock(barrier.get('accepted_at')) <= previous,
                         'store acceptance before an actual API SIGKILL required')
        baseline = replay
    final = details['complete']
    LOOP.require(final.get('production_ready') is False and final.get('full_g1_accepted') is False
                 and LOOP.integer(final.get('api_processes_started'), 4, 10)
                 and final['api_processes_started'] == final.get('api_processes_reaped')
                 and final.get('collector_processes_started') == 5
                 and final['collector_processes_started'] == final.get('collector_processes_reaped'),
                 'all started child processes must be reaped; production gate remains open')


def main(argv=None):
    return LOOP.main(argv, test=TEST, validator=validate_stages, format_name='collector-commit-recovery-run-v1',
                     scope='Actual separate API processes, PostgreSQL deferred COMMIT rejection/API SIGKILL, VictoriaMetrics and Telegraf native WAL; synthetic numeric input',
                     extra_sources=(Path(__file__), ROOT / 'scripts/run-collector-lab.py'),
                     limitations=['Synthetic CPU/internal-agent source values; this does not qualify host collection or self-health',
                                  'Private test-process TLS server; production OIDC/Caddy/systemd/HA remain unqualified',
                                  'Controlled deferred constraint failure and API SIGKILL; no database power loss, ENOSPC, WAL corruption or sustained fleet replay',
                                  'Numeric storage remains float64/millisecond resolution; no exact uint64 storage claim',
                                  'No native Sentinel enrollment/mTLS or production readiness claim'])


def terminate(signum, frame):
    raise KeyboardInterrupt


if __name__ == '__main__':
    signal.signal(signal.SIGTERM, terminate)
    raise SystemExit(main())
