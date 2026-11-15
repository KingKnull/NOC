#!/usr/bin/env python3
"""Qualify real Linux host collection and durable replay through ATLAS.

Reuses the existing monitoring-loop runner's private secret loading, bounded
process capture, exact test-pass checks and before/after source identities.
The live path requires disposable PostgreSQL 17 and authenticated VictoriaMetrics.
"""
from collections import Counter
import importlib.util
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('monitoring_loop', ROOT / 'scripts/qualify-monitoring-loop.py')
LOOP = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(LOOP)
TEST = 'TestLinuxCollectorReliabilityLiveInstalledComponents'
STAGES = ('prerequisites', 'database', 'enrollment', 'replay', 'store_query', 'complete')
FIELDS = {'cpu': ('usage_idle', 'percent'), 'mem': ('used_percent', 'percent'),
          'disk': ('used_percent', 'percent'), 'diskio': ('reads', 'operations'),
          'net': ('bytes_recv', 'bytes'), 'system': ('uptime', 'seconds'),
          'internal_agent': ('metrics_gathered', 'metrics')}


def frame_metrics(frame, definition, stage_at):
    LOOP.require(LOOP.exact(frame, ('frame', 'batch_json', 'batch_json_sha256',
        'batch_json_bytes', 'received_at', 'http_status', 'phase')), 'complete ingress frame required')
    raw = frame['batch_json']
    LOOP.require(isinstance(raw, str) and 0 < len(raw.encode()) <= 262144
        and frame['batch_json_bytes'] == len(raw.encode())
        and type(frame['batch_json_bytes']) is int
        and frame['batch_json_sha256'] == LOOP.sha(raw)
        and type(frame['http_status']) is int and frame['http_status'] in (204, 503)
        and frame['phase'] in ('online', 'api_outage', 'store_outage'), 'ingress bytes/status differ')
    received = LOOP.clock(frame['received_at'])
    LOOP.require(received <= stage_at, 'ingress received after complete stage')
    batch = LOOP.strict_json(raw)
    LOOP.require(LOOP.exact(batch, ('metrics',)) and isinstance(batch['metrics'], list)
        and 1 <= len(batch['metrics']) <= 100, 'bounded Telegraf batch required')
    for metric in batch['metrics']:
        LOOP.require(LOOP.exact(metric, ('name', 'tags', 'fields', 'timestamp'))
            and isinstance(metric['name'], str)
            and (metric['name'] in FIELDS or metric['name'].startswith('internal_'))
            and isinstance(metric['tags'], dict) and len(metric['tags']) <= 32
            and metric['tags'].get('noc_config_revision') == definition
            and isinstance(metric['fields'], dict) and 1 <= len(metric['fields']) <= 128
            and LOOP.integer(metric['timestamp'], 1)
            and received - 24*3600*10**9 <= metric['timestamp'] <= received + 60*10**9,
            'host metric/source clock/approved definition differs')
        for value in metric['fields'].values():
            LOOP.require(type(value) in (int, float, str, bool)
                and (type(value) is not float or math.isfinite(value)), 'invalid host field')
    return batch['metrics']


def snapshot(value):
    LOOP.require(LOOP.exact(value, ('last_seen', 'last_sample_at')), 'complete freshness snapshot required')
    for clock in value.values():
        LOOP.clock(clock)
    return value


def validate_stages(stages, run_id, manifest, started_at, finished_at, telegraf_hash=None):
    LOOP.require(LOOP.digest(run_id) and LOOP.digest(manifest) and len(stages) == len(STAGES),
                 'complete current Linux qualification evidence required')
    details, previous = {}, started_at
    for stage, record in zip(STAGES, stages):
        LOOP.require(LOOP.exact(record, ('format', 'run_id', 'source_manifest_sha256',
            'stage', 'recorded_at', 'detail')) and record['format'] == 'monitoring-loop-stage-v2'
            and record['run_id'] == run_id and record['source_manifest_sha256'] == manifest
            and record['stage'] == stage and isinstance(record['detail'], dict)
            and record['detail'], 'Linux stage envelope/order differs')
        at = LOOP.clock(record['recorded_at'])
        LOOP.require(previous <= at <= finished_at, 'Linux stage clock outside current run')
        previous = at
        details[stage] = record['detail']
    pre, db, enrollment = (details[name] for name in STAGES[:3])
    LOOP.require(pre.get('telegraf_sha256') == telegraf_hash and LOOP.digest(telegraf_hash)
        and pre.get('telegraf', '').startswith('Telegraf 1.40.3 ')
        and LOOP.digest(pre.get('store_metrics_sha256'))
        and isinstance(pre.get('host_profile'), dict)
        and pre['host_profile'].get('os') == 'linux', 'actual host/component identity required')
    LOOP.require(db.get('non_owner') is True and db.get('superuser') is False
        and db.get('bypass_rls') is False and LOOP.current_database_profile(db)
        and LOOP.integer(db.get('server_version_num'), 170000, 179999)
        and LOOP.identifier(db.get('requester_id')) and LOOP.identifier(db.get('reviewer_id'))
        and db['requester_id'] != db['reviewer_id'], 'non-owner SQL and separate reviewers required')
    collector = enrollment.get('collector', {})
    LOOP.require(isinstance(collector, dict), 'collector definition required')
    definition = collector.get('definition_hash')
    LOOP.require(LOOP.identifier(enrollment.get('connector_id')) and LOOP.identifier(enrollment.get('asset_id'))
        and collector.get('asset_id') == enrollment['asset_id']
        and collector.get('template') == 'host_linux' and collector.get('buffer_mode') == 'disk'
        and collector.get('requested_by') == db['requester_id']
        and collector.get('approved_by') == db['reviewer_id']
        and LOOP.digest(definition) and enrollment.get('tls_verification_enabled') is True
        and LOOP.digest(enrollment.get('configuration_sha256'))
        and LOOP.digest(enrollment.get('exported_configuration_sha256')), 'approved disk/host/TLS binding required')
    LOOP.require(LOOP.sha(LOOP.go_json({k: v for k, v in collector.items()
        if k not in ('definition_hash', 'approved_at', 'approved_by')})) == definition,
        'collector definition fingerprint differs')
    complete = details['complete']
    LOOP.require(complete.get('production_ready') is False and complete.get('full_g1_accepted') is False,
                 'component evidence cannot approve a production release')
    trace = complete.get('ingress_trace')
    LOOP.require(isinstance(trace, list) and 1 <= len(trace) <= 512, 'complete bounded ingress trace required')
    frames, metrics = {}, {}
    for index, frame in enumerate(trace, 1):
        LOOP.require(isinstance(frame, dict) and type(frame.get('frame')) is int and frame['frame'] == index, 'ingress trace sequence differs')
        frames[index] = frame
        metrics[index] = frame_metrics(frame, definition, LOOP.clock(stages[-1]['recorded_at']))
    replay = details['replay']
    cycles = replay.get('cycles')
    LOOP.require(isinstance(cycles, list) and all(isinstance(c, dict) for c in cycles)
        and [c.get('name') for c in cycles] == ['api_outage', 'store_outage'],
                 'API and real store-transport outage cycles required')
    for cycle in cycles:
        rejected = cycle.get('rejected_frame')
        LOOP.require(LOOP.integer(rejected, 1, len(trace)) and frames[rejected]['http_status'] == 503
            and frames[rejected]['phase'] == cycle['name'], 'actual failed delivery frame required')
        before, after = snapshot(cycle.get('before')), snapshot(cycle.get('offline_after'))
        LOOP.require(before == after, 'failed delivery advanced operational freshness')
        crash, reconnect = LOOP.clock(cycle.get('crashed_at')), LOOP.clock(cycle.get('reconnected_at'))
        LOOP.require(LOOP.clock(frames[rejected]['received_at']) <= crash <= reconnect,
                     'outage/crash/reconnect clocks differ')
        wal = cycle.get('wal', {})
        LOOP.require(isinstance(wal, dict) and LOOP.integer(wal.get('files'), 1, 10000) and LOOP.integer(wal.get('bytes'), 1, 32 << 20)
            and LOOP.digest(wal.get('sha256')), 'nonempty bounded native WAL evidence required')
        replay_frames = cycle.get('replay_frames')
        LOOP.require(isinstance(replay_frames, list) and replay_frames
            and all(type(index) is int for index in replay_frames)
            and len(set(replay_frames)) == len(replay_frames),
                     'actual acknowledged replay frames required')
        recovered = Counter()
        for index in replay_frames:
            LOOP.require(LOOP.integer(index, rejected + 1, len(trace)) and frames[index]['http_status'] == 204
                and frames[index]['phase'] == 'online'
                and LOOP.clock(frames[index]['received_at']) >= reconnect, 'acknowledged replay did not follow restart')
            recovered.update(LOOP.go_json(metric) for metric in metrics[index])
        original = Counter(LOOP.go_json(metric) for metric in metrics[rejected])
        LOOP.require(all(recovered[key] >= count for key, count in original.items()),
                     'restart replay changed/lost original metrics or timestamps')
    LOOP.require(snapshot(replay.get('duplicate_before')) == snapshot(replay.get('duplicate_after')),
                 'old duplicate replay advanced freshness')
    LOOP.require(replay.get('duplicate_statuses') == [204, 204, 204], 'three acknowledged exact retries required')
    query = details['store_query']
    expected = {f'telegraf_{name}_{field}' for name, (field, _) in FIELDS.items()}
    expected_units = {f'telegraf_{name}_{field}': unit for name, (field, unit) in FIELDS.items()}
    LOOP.require(isinstance(query.get('verified_metrics'), list)
        and all(isinstance(name, str) for name in query['verified_metrics'])
        and set(query['verified_metrics']) == expected
        and query.get('verified_units') == expected_units
        and query.get('exact_source_samples_present') is True
        and query.get('value_relative_tolerance') == 1e-12
        and query.get('value_absolute_tolerance') == 1e-12
        and LOOP.digest(query.get('export_sha256')) and LOOP.integer(query.get('export_samples'), 1),
        'queryable host fields and exact original stored samples required')
    negatives = complete.get('negative_statuses')
    LOOP.require(negatives == {'wrong_token': 401, 'reserved_workspace': 400, 'site_scope': 404,
        'retired_token': 401, 'disabled_token': 401, 'new_token': 204}, 'live authorization/revocation negatives required')


def main(argv=None):
    return LOOP.main(argv, test=TEST, scope='Actual Linux host inputs, native WAL crash/replay, trusted HTTPS and disposable PostgreSQL/VictoriaMetrics; in-process API',
        validator=validate_stages, format_name='linux-collector-run-v1', extra_sources=(Path(__file__),),
        limitations=[
            'Telegraf owns collection; this is not a native Atlas Sentinel or mTLS implementation',
            'Accelerated 2s cadence, temporary spool and ephemeral trusted API certificate',
            'API and store transport HTTP 503 failures are injected gates; no actual store process crash or power loss',
            'SQL fixture identities; production OIDC, Windows, service-user/systemd and enterprise release remain unqualified',
            'Bounded transport-outage exercise; no full-disk, hard-quota or sustained capacity guarantee',
            'Original timestamps checked through authenticated raw export; values allow relative/absolute decimal error of at most 1e-12',
        ])


if __name__ == '__main__':
    raise SystemExit(main())
