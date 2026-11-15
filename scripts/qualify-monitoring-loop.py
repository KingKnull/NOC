#!/usr/bin/env python3
"""Run the opt-in controlled-component lab; skipped Go tests never qualify it."""

import argparse
import datetime as dt
import hashlib
import json
import math
import os
import re
import selectors
import secrets
import time
from pathlib import Path
import signal
import shutil
import socket
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
TEST = "TestMonitoringLoopLiveInstalledComponents"
PACKAGE = "noc.local/platform/internal/platform"
MARKER = "NOC_MONITORING_LOOP_EVIDENCE "
STAGES = (
    "prerequisites", "database", "enrollment", "fault_and_acceptance", "replay",
    "delivery_and_engagement", "recovery_and_closure", "store_query", "complete",
)
SCOPE = "Actual installed components with controlled probe, test gateway and SQL fixture identities; in-process API/workers"


def go_executable(environ):
    return environ.get("NOC_GO") or shutil.which("go") or "/usr/local/go/bin/go"


class EvidenceError(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise EvidenceError(message)


def strict_json(text):
    def object_pairs(pairs):
        value = {}
        for key, item in pairs:
            if key in value:
                raise EvidenceError('duplicate JSON field')
            value[key] = item
        return value
    def constant(_):
        raise EvidenceError('nonfinite JSON constant')

    depth, quoted, escaped = 0, False, False
    for char in text:
        if quoted:
            if escaped:
                escaped = False
            elif char == '\\':
                escaped = True
            elif char == '"':
                quoted = False
        elif char == '"':
            quoted = True
        elif char in '[{':
            depth += 1
            require(depth <= 64, 'JSON evidence depth exceeded')
        elif char in ']}':
            depth -= 1

    def floating(token):
        value = float(token)
        require(math.isfinite(value), 'nonfinite JSON number')
        return value

    return json.loads(text, object_pairs_hook=object_pairs, parse_constant=constant, parse_float=floating)


def exact(value, keys):
    return isinstance(value, dict) and set(value) == set(keys)


def integer(value, minimum=0, maximum=2**63-1):
    return type(value) is int and minimum <= value <= maximum


def required_database_schema():
    """Use the backend contract, never a highest-migration approximation."""
    try:
        source = (ROOT / 'backend/internal/dbschema/schema.go').read_text()
    except OSError:
        raise EvidenceError('current database schema contract unavailable') from None
    declarations = re.findall(r'^const Current = ([1-9][0-9]*)$', source, re.MULTILINE)
    require(len(declarations) == 1, 'current database schema contract unavailable')
    current = int(declarations[0])
    require(integer(current, 1, 10000), 'invalid current database schema')
    versions = []
    for path in (ROOT / 'backend/db/migrations').glob('*.sql'):
        match = re.fullmatch(r'([0-9]+)_[A-Za-z0-9_]+\.sql', path.name)
        require(match is not None, 'invalid migration filename')
        versions.append(int(match[1]))
    require(sorted(versions) == list(range(1, current + 1)),
            'current database migration set incomplete or unsupported')
    return current


def current_database_profile(database):
    current = required_database_schema()
    versions = database.get('schema_versions')
    return (type(database.get('schema_version')) is int
            and database['schema_version'] == current
            and isinstance(versions, list)
            and all(type(version) is int for version in versions)
            and versions == list(range(1, current + 1)))


def digest(value):
    return isinstance(value, str) and re.fullmatch(r'[a-f0-9]{64}', value) is not None


def identifier(value):
    return isinstance(value, str) and re.fullmatch(r'[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}', value) is not None


def clock(value):
    if not isinstance(value, str):
        raise EvidenceError('canonical UTC clock required')
    match = re.fullmatch(r'(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z', value)
    require(match is not None and not (match[2] or '').endswith('0'), 'canonical UTC clock required')
    parsed = dt.datetime.strptime(match[1], '%Y-%m-%dT%H:%M:%S').replace(tzinfo=dt.timezone.utc)
    return int((parsed - dt.datetime(1970, 1, 1, tzinfo=dt.timezone.utc)).total_seconds())*10**9 + int((match[2]
        or '').ljust(9, '0')
        or '0')


def go_json(value):
    # Match Go's canonical map JSON for these finite, bounded evidence values.
    def normalize(v):
        if isinstance(v, dict):
            return {k: normalize(x) for k, x in v.items()}
        if isinstance(v, list):
            return [normalize(x) for x in v]
        if type(v) is float:
            require(math.isfinite(v), 'nonfinite evidence number')
            return int(v) if v.is_integer() else v
        return v
    return json.dumps(normalize(value), sort_keys=True, separators=(',', ':'), ensure_ascii=False, allow_nan=False).replace('&', r'\u0026').replace('<', r'\u003c').replace('>', r'\u003e').replace('\u2028', r'\u2028').replace('\u2029', r'\u2029')


def sha(text):
    return hashlib.sha256(text.encode('utf-8')).hexdigest()


IDENTITY_TAGS = set('host input output type cpu disk device name fstype mode interface if_index agent_host vmname moid uuid instance source vcenter esxhostname dcname clustername datastore path server url port protocol method'.split())
CORE = '10000000-0000-4000-8000-000000000001'
METRIC = 'telegraf_http_response_http_response_code'


def capacity_policy(policy):
    require(exact(policy, ('version', 'workspace', 'collector', 'series_retention_seconds'))
        and type(policy['version']) is int
        and policy['version'] == 1
        and integer(policy['series_retention_seconds'], 86400, 2678400), 'complete admission policy required')
    bounds = {'samples_per_second': (1,1000000), 'sample_burst': (1000,10000000), 'bytes_per_second': (1,1073741824), 'byte_burst': (262144,1073741824), 'max_series': (1000,1000000)}
    for scope in ('workspace', 'collector'):
        require(exact(policy[scope], bounds), 'exact admission limits required')
        for key, (low, high) in bounds.items(): require(integer(policy[scope][key], low, high), 'invalid admission limit')
    for key in bounds: require(policy['collector'][key] <= policy['workspace'][key], 'collector limits exceed workspace')
    # Admission policy uses typed struct order, unlike canonical domain maps.
    def ordered(scope): return {key: scope[key] for key in bounds}
    return sha(json.dumps({'version':1,'workspace':ordered(policy['workspace']),'collector':ordered(policy['collector']),'series_retention_seconds':policy['series_retention_seconds']}, separators=(',', ':')))


def quota_snapshot(snapshot, policy, policy_hash):
    require(exact(snapshot, ('workspace', 'collector', 'series_counts'))
        and exact(snapshot['series_counts'], ('workspace','collector')), 'complete retained quota snapshot required')
    counts = snapshot['series_counts']
    require(integer(counts['collector'],1,policy['collector']['max_series'])
        and integer(counts['workspace'],counts['collector'],policy['workspace']['max_series']), 'invalid series counts')
    for scope in ('workspace','collector'):
        value, limits = snapshot[scope], policy[scope]
        require(exact(value, ('policy_sha256','sample_tokens','byte_tokens','updated_at'))
            and value['policy_sha256'] == policy_hash, 'retained quota policy mismatch')
        require(integer(value['sample_tokens'],0,limits['sample_burst']*1000000)
            and integer(value['byte_tokens'],0,limits['byte_burst']*1000000), 'invalid retained credit balance')
        clock(value['updated_at'])


def replay_accounting(admission, stage_at):
    require(exact(admission, ('policy','policy_sha256','sample_cost','byte_cost','before','reservations')), 'complete replay admission evidence required')
    policy_hash = capacity_policy(admission['policy'])
    require(admission['policy_sha256'] == policy_hash
        and integer(admission['sample_cost'],1,2000)
        and integer(admission['byte_cost'],1,262144), 'invalid replay policy/cost')
    reservations = admission['reservations']
    require(isinstance(reservations,list) and len(reservations)==3, 'three retained reservations required')
    previous = admission['before']
    quota_snapshot(previous, admission['policy'], policy_hash)
    for next_state in reservations:
        quota_snapshot(next_state, admission['policy'], policy_hash)
        require(previous['series_counts']==next_state['series_counts'], 'replay changed series identity/counts')
        for scope in ('workspace','collector'):
            old, new, limits = previous[scope], next_state[scope], admission['policy'][scope]
            before_at, after_at = clock(old['updated_at']),clock(new['updated_at'])
            require(0<=after_at-before_at<=240*10**9 and after_at<=stage_at, 'retained replay clock ordering invalid')
            micros=(after_at-before_at)//1000
            for key,rate,burst,cost in [('sample_tokens','samples_per_second','sample_burst','sample_cost'),('byte_tokens','bytes_per_second','byte_burst','byte_cost')]:
                expected=min(limits[burst]*1000000, old[key]+micros*limits[rate])-admission[cost]*1000000
                require(expected>=0 and new[key]==expected,'replay attempted-write debit/refill differs')
        previous=next_state


def raw_batch(frame, rule, collector_hash):
    require(exact(frame, ('frame','batch_json','batch_json_sha256','batch_json_bytes','received_at','http_status'))
        and integer(frame['frame'],1,512)
        and frame['http_status']==204
        and type(frame['http_status']) is int, 'complete accepted ingress frame required')
    raw = frame['batch_json']
    require(isinstance(raw,str)
        and 0<len(raw.encode('utf-8'))<=262144
        and integer(frame['batch_json_bytes'],1,262144)
        and frame['batch_json_bytes']==len(raw.encode('utf-8'))
        and sha(raw)==frame['batch_json_sha256'], 'exact ingress frame bytes/hash differ')
    received=clock(frame['received_at'])
    batch=strict_json(raw)
    require(exact(batch, ('metrics',))
        and isinstance(batch['metrics'],list)
        and 1<=len(batch['metrics'])<=100,'actual ingress envelope required')
    count, codes,points,seen=0,set(),set(),set()
    for metric in batch['metrics']:
        require(exact(metric, ('name','tags','fields','timestamp'))
            and isinstance(metric['tags'],dict)
            and isinstance(metric['fields'],dict)
            and 1<=len(metric['fields'])<=128
            and len(metric['tags'])<=32,'invalid captured metric shape')
        require(isinstance(metric['name'],str)
            and (metric['name']=='http_response'
            or metric['name'].startswith('internal_'))
            and re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]{0,63}',metric['name']) is not None,'captured template differs')
        require(integer(metric['timestamp'],1,2**63-1)
            and received-86400*10**9<=metric['timestamp']<=received+60*10**9,'captured source clock invalid')
        require(metric['tags'].get('noc_config_revision')==collector_hash,'captured configuration differs')
        for key,value in metric['tags'].items():
            require(re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]{0,63}',key) is not None
                and isinstance(value,str)
                and len(value.encode('utf-8'))<=256
                and not any(c in value for c in '\r\n\0')
                and key not in ('workspace_id','connector_id','asset_id','site','config_revision'),'invalid captured tags')
        for key,value in metric['fields'].items():
            require(re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]{0,63}',key) is not None,'invalid captured field')
            if value is None or isinstance(value,str): continue
            require(type(value) in (int,float,bool) and math.isfinite(float(value)),'invalid captured numeric field')
            identity=(metric['name']+'_'+key,go_json({k:v for k,v in metric['tags'].items() if k in IDENTITY_TAGS|{'result','status_code'}}),metric['timestamp']//1000000)
            require(identity not in seen,'duplicate normalized series/source timestamp in captured batch');seen.add(identity)
            count+=1
        if metric['name']=='http_response':
            selected={k:v for k,v in metric['tags'].items() if k in IDENTITY_TAGS}
            require(selected==rule['identity_tags'],'captured probe resource differs from approved rule')
            code=metric['fields'].get('http_response_code')
            require(type(code) in (int,float) and code in (200,503),'controlled probe status absent/unsupported')
            codes.add(code);points.add((metric['timestamp'],code))
    require(1<=count<=2000,'captured numeric cost outside ingress budget')
    return count,codes,received,points


def store_values(series, rule, connector, asset):
    require(exact(series, ('status','data'))
        and series['status']=='success'
        and exact(series['data'], ('resultType','result'))
        and series['data']['resultType']=='matrix','complete sanitized store matrix required')
    rows=series['data']['result']
    require(isinstance(rows,list) and 1<=len(rows)<=256,'bounded nonempty store result required')
    observed=set()
    for row in rows:
        require(exact(row, ('metric','values')) and isinstance(row['metric'],dict),'store series shape invalid')
        labels=row['metric']
        require(labels.get('workspace_id')==CORE
            and labels.get('connector_id')==connector
            and labels.get('asset_id')==asset
            and labels.get('site')=='Loop lab'
            and labels.get('__name__')==METRIC,'store scope/measurement differs')
        require({k:v for k,v in labels.items() if k in IDENTITY_TAGS}==rule['identity_tags'],'store resource differs from approved rule')
        require(set(labels)<=IDENTITY_TAGS|{'result','status_code','__name__','workspace_id','connector_id','asset_id','site'}
            and all(isinstance(v,str) for v in labels.values()),'unsupported store labels')
        values=row['values']
        require(isinstance(values,list) and 1<=len(values)<=310,'bounded store points required')
        previous=0
        for pair in values:
            require(isinstance(pair,list)
                and len(pair)==2
                and type(pair[0]) in (int,float)
                and math.isfinite(pair[0])
                and pair[0]>previous
                and isinstance(pair[1],str),'store point clock/order invalid')
            previous=pair[0]
            value=float(pair[1]); require(math.isfinite(value),'store value nonfinite')
            observed.add(value)
    require({200,503}<=observed,'both fault and clear store values required')


def validate_stages(stages, run_id, manifest, started_at, finished_at, telegraf_hash=None):
    require(digest(run_id) and digest(manifest),'current run and source manifest required')
    require(len(stages)==len(STAGES),'complete ordered monitoring stage evidence required')
    clocks=[]
    for index,record in enumerate(stages):
        require(exact(record, ('format','run_id','source_manifest_sha256','stage','recorded_at','detail'))
            and record['format']=='monitoring-loop-stage-v2'
            and record['run_id']==run_id
            and record['source_manifest_sha256']==manifest
            and record['stage']==STAGES[index], 'current bound ordered stage envelope required')
        at=clock(record['recorded_at']); require(started_at<=at<=finished_at
            and (not clocks
            or at>=clocks[-1]),'stage clock outside this run or out of order')
        clocks.append(at)
        require(isinstance(record['detail'],dict) and record['detail'],'nonempty stage detail required')
    details={r['stage']:r['detail'] for r in stages}
    pre=details['prerequisites']
    require(exact(pre, ('telegraf','telegraf_sha256','store_metrics_sha256','store','profile'))
        and isinstance(pre['telegraf'],str)
        and pre['telegraf'].startswith('Telegraf 1.40.3 ')
        and digest(pre['telegraf_sha256'])
        and digest(pre['store_metrics_sha256'])
        and pre['store']=='actual authenticated VictoriaMetrics HTTP endpoint'
        and pre['profile']=='disposable controlled-component lab','installed prerequisite evidence absent')
    if telegraf_hash is not None: require(pre['telegraf_sha256']==telegraf_hash,'agent binary differs from preflight identity')
    db=details['database']
    require(exact(db, ('database','runtime_role','non_owner','superuser','bypass_rls','identity_scope','server_version_num','schema_version','schema_versions','requester_id','reviewer_id'))
        and isinstance(db['database'],str)
        and re.fullmatch(r'noc_loop_[A-Za-z0-9_-]{12}',db['database']) is not None
        and isinstance(db['runtime_role'],str)
        and re.fullmatch(r'noc_loop_runtime_[A-Za-z0-9_-]{12}',db['runtime_role']) is not None
        and db['non_owner'] is True
        and db['superuser'] is False
        and db['bypass_rls'] is False
        and integer(db['server_version_num'],170000,179999)
        and current_database_profile(db)
        and identifier(db['requester_id'])
        and identifier(db['reviewer_id'])
        and db['requester_id']!=db['reviewer_id']
        and db['identity_scope']=='separate fixture identities; no IdP qualification','disposable non-owner PostgreSQL profile/authority evidence absent')
    en=details['enrollment']
    require(exact(en, ('connector_id','asset_id','collector','policy','rule','tls','test_overrides','configuration_sha256','exported_configuration_sha256','baseline_batch_sha256'))
        and identifier(en['connector_id'])
        and identifier(en['asset_id'])
        and all(digest(en[k]) for k in ('configuration_sha256','exported_configuration_sha256','baseline_batch_sha256')),'complete enrollment identities/configuration required')
    require(en['tls']=='trusted ephemeral lab certificate; verification enabled'
        and en['test_overrides']=={'interval_seconds':2,'flush_seconds':1,'ca_path':'ephemeral lab CA'},'declared TLS/cadence differs')
    collector,policy,rule=en['collector'],en['policy'],en['rule']
    require(isinstance(collector,dict)
        and isinstance(policy,dict)
        and isinstance(rule,dict),'approved definition evidence absent')
    fields=('key','name','measurement','field','identity_tags','unit','direction','fire_threshold','clear_threshold','fire_seconds','recovery_seconds','max_age_seconds','severity')
    require(exact(rule,fields)
        and rule['key']=='controlled_http'
        and rule['measurement']=='http_response'
        and rule['field']=='http_response_code'
        and rule['unit']=='HTTP status code'
        and rule['direction']=='above'
        and rule['severity']=='critical'
        and isinstance(rule['name'],str)
        and rule['name']
        and isinstance(rule['identity_tags'],dict)
        and 1<=len(rule['identity_tags'])<=16
        and set(rule['identity_tags'])<=IDENTITY_TAGS
        and all(isinstance(v,str)
        and len(v.encode('utf-8'))<=256 for v in rule['identity_tags'].values()),'exact controlled numeric rule/identity required')
    for key,expected in [('fire_threshold',500),('clear_threshold',299),('fire_seconds',4),('recovery_seconds',4),('max_age_seconds',60)]: require(type(rule[key]) in (int,float)
        and rule[key]==expected,'reviewed numeric semantics differ')
    for definition in (collector,policy):
        require(definition.get('asset_id')==en['asset_id']
            and definition.get('source_asset_id')=='lab:monitoring:probe'
            and definition.get('requested_by')==db['requester_id']
            and definition.get('approved_by')==db['reviewer_id']
            and integer(definition.get('revision'),1)
            and digest(definition.get('definition_hash')),'definition approval/scope differs')
        require(clock(definition['requested_at'])<=clock(definition['approved_at'])<=clocks[2],'definition approval clocks invalid')
    require(collector.get('template')=='probe_http'
        and collector.get('buffer_mode')=='memory'
        and collector.get('max_age_seconds')==3600
        and policy.get('site')=='Loop lab'
        and policy.get('state')=='active'
        and policy.get('rules')==[rule]
        and policy.get('collector_definition_hash')==collector['definition_hash'],'collector/policy/rule binding differs')
    require(sha(go_json({k:v for k,v in collector.items() if k not in ('definition_hash','approved_by','approved_at')}))==collector['definition_hash'],'collector definition fingerprint differs')
    projection=('rules','collector_definition_hash','asset_id','source_asset_id','site','revision','requested_by','requested_at','reason','qualification_evidence')
    require(all(k in policy for k in projection)
        and sha(go_json({k:policy[k] for k in projection}))==policy['definition_hash'],'policy definition fingerprint differs')
    fault=details['fault_and_acceptance']; require(exact(fault, ('alert','notification','gateway_requests'))
        and type(fault['gateway_requests']) is int
        and fault['gateway_requests']==1,'one fault/page acceptance required')
    alert,notice=fault['alert'],fault['notification']
    require(isinstance(alert,dict)
        and identifier(alert.get('id'))
        and alert.get('state')=='firing'
        and type(alert.get('state_version')) is int
        and alert['state_version']==1
        and alert.get('origin')=='metric_condition'
        and alert.get('connector_id')==en['connector_id']
        and alert.get('asset_id')==en['asset_id']
        and alert.get('site')=='Loop lab'
        and alert.get('condition_policy_hash')==policy['definition_hash']
        and alert.get('condition_key')=='noc:metric:controlled_http'
        and isinstance(alert.get('occurrence_id'),str)
        and identifier(alert['occurrence_id'].removeprefix('noc:metric:')),'fault occurrence/approved scope differs')
    evidence=alert.get('evidence',{}); require(isinstance(evidence,dict)
        and evidence.get('rule')==rule
        and evidence.get('value')==503
        and evidence.get('policy_hash')==policy['definition_hash']
        and evidence.get('collector_definition_hash')==collector['definition_hash'],'numeric fault source evidence differs')
    require(clock(evidence['sampled_at'])-clock(evidence['breach_since'])>=4*10**9
        and clock(evidence['sampled_at'])<=clocks[3],'sampled fault window absent')
    require(isinstance(notice,dict)
        and identifier(notice.get('id'))
        and notice.get('alert_id')==alert['id']
        and notice.get('recipient_id')==db['requester_id']
        and notice.get('state')=='gateway_accepted'
        and notice.get('delivery_state')!='delivered'
        and notice.get('ack_state')!='acknowledged','acceptance confused with delivery/engagement')
    clock(notice['ack_deadline_at'])
    replay=details['replay']
    require(exact(replay, ('serialized_batch_hash','repeats','before_sample_at','after_sample_at','occurrences','notifications','before_heartbeat_at','after_heartbeat_at','before_detector_sha256','after_detector_sha256','frames_before','frames_after','admission'))
        and digest(replay['serialized_batch_hash'])
        and type(replay['repeats']) is int
        and replay['repeats']==3
        and type(replay['occurrences']) is int
        and replay['occurrences']==1
        and type(replay['notifications']) is int
        and replay['notifications']==1
        and integer(replay['frames_before'],1,509)
        and replay['frames_after']==replay['frames_before']+3,'exact replay occurrence/frame accounting required')
    require(integer(replay['frames_after'],4,512), 'whole replay frame count required')
    require(replay['before_sample_at']==replay['after_sample_at']
        and replay['before_heartbeat_at']==replay['after_heartbeat_at']
        and replay['before_detector_sha256']==replay['after_detector_sha256']
        and digest(replay['before_detector_sha256'])
        and clock(replay['before_sample_at'])<=clocks[4]
        and clock(replay['before_heartbeat_at'])<=clocks[4],'replay advanced source/detector evidence')
    replay_accounting(replay['admission'],clocks[4])
    delivery=details['delivery_and_engagement']; require(exact(delivery, ('delivered','acknowledged','recipient_scope'))
        and delivery['recipient_scope']=='SQL fixture identity; no independent human or external delivery','delivery scope missing')
    for row in (delivery['delivered'],delivery['acknowledged']):
        require(isinstance(row,dict)
            and row.get('id')==notice['id']
            and row.get('alert_id')==alert['id']
            and row.get('recipient_id')==db['requester_id']
            and row.get('delivery_state')=='delivered'
            and row.get('ack_deadline_at')==notice['ack_deadline_at'],'delivery identity/deadline differs')
    require(delivery['delivered'].get('ack_state')!='acknowledged'
        and delivery['acknowledged'].get('ack_state')=='acknowledged','separate delivery/engagement evidence absent')
    recovery=details['recovery_and_closure']; require(exact(recovery, ('alert','incident','independent_controlled_observation_at','body_hash','before_assessment','evidence_free_resolution_status','recovery_batch_sha256'))
        and digest(recovery['recovery_batch_sha256'])
        and recovery['body_hash']==sha('controlled monitoring-loop probe\n')
        and type(recovery['evidence_free_resolution_status']) is int
        and recovery['evidence_free_resolution_status']==400,'independent controlled recovery/assessment evidence required')
    restored,incident,before=recovery['alert'],recovery['incident'],recovery['before_assessment']
    require(isinstance(restored,dict)
        and all(restored.get(key)==alert.get(key) for key in ('id','origin','connector_id','asset_id','site','condition_policy_hash','condition_key','occurrence_id'))
        and restored.get('state')=='recovered'
        and type(restored.get('state_version')) is int
        and restored['state_version']==2
        and restored.get('recovery_reason')=='approved_numeric_clear'
        and isinstance(restored.get('recovery_evidence'),dict)
        and restored['recovery_evidence'].get('value')==200
        and clock(restored['observed_at'])>=clock(evidence['sampled_at']),'same numeric occurrence did not recover')
    require(isinstance(before,dict)
        and isinstance(incident,dict)
        and identifier(incident.get('id'))
        and before.get('id')==incident['id']
        and before.get('state')=='monitoring'
        and not before.get('restoration_evidence')
        and incident.get('alert_id')==alert['id']
        and incident.get('state')=='closed'
        and isinstance(incident.get('restoration_evidence'),str)
        and incident['restoration_evidence']
        and incident.get('resolution_summary')==incident['restoration_evidence'],'scripted assessment/closure retained separately required')
    recovered_evidence=restored['recovery_evidence']
    require(recovered_evidence.get('rule')==rule
        and recovered_evidence.get('policy_hash')==policy['definition_hash']
        and recovered_evidence.get('sampled_at')==restored['observed_at']
        and clock(recovered_evidence['sampled_at'])-clock(recovered_evidence['recovery_since'])>=4*10**9,'sampled recovery window absent')
    require(clock(recovery['independent_controlled_observation_at'])<=clocks[6],'independent observation clock invalid')
    query=details['store_query']; require(exact(query, ('operator_telemetry','validated_store_series','test_query_step_seconds'))
        and type(query['test_query_step_seconds']) is int
        and query['test_query_step_seconds']==1,'store query evidence absent')
    telemetry=query['operator_telemetry']; require(isinstance(telemetry,dict)
        and telemetry.get('connector_id')==en['connector_id']
        and telemetry.get('asset_id')==en['asset_id']
        and telemetry.get('definition_hash')==collector['definition_hash']
        and telemetry.get('store_configured') is True
        and isinstance(telemetry.get('series'),dict),'current scoped operator query absent')
    store_values(query['validated_store_series'],rule,en['connector_id'],en['asset_id'])
    final=details['complete']; require(exact(final, ('production_ready','full_g1_accepted','scope','audit_counts','ingress_trace'))
        and final['production_ready'] is False
        and final['full_g1_accepted'] is False
        and final['scope']=='actual component transport with controlled probe/gateway/local identities; in-process API and workers'
        and final['audit_counts']=={'firing':1,'recovered':1,'callbacks':2,'incident_transitions':4}
        and all(type(v) is int for v in final['audit_counts'].values()),'durable audit/open G1 gates required')
    frames=final['ingress_trace']; require(isinstance(frames,list)
        and replay['frames_after']<len(frames)<=512,'complete accepted ingress trace required')
    frame_codes={}; source_points=set(); last=started_at
    for index,frame in enumerate(frames):
        require(isinstance(frame, dict) and frame.get('frame')==index+1,'trace frame sequence invalid')
        count,codes,received,points=raw_batch(frame,rule,collector['definition_hash']);source_points.update(points)
        require(last<=received<=clocks[8],'ingress receipt clocks outside run/order'); last=received
        frame_codes.setdefault(frame['batch_json_sha256'],set()).update(codes)
        if replay['frames_before']<=index<replay['frames_after']:
            require(frame['batch_json_sha256']==replay['serialized_batch_hash']
                and count==replay['admission']['sample_cost']
                and frame['batch_json_bytes']==replay['admission']['byte_cost'],'replay raw bytes differ from reserved cost')
    require((clock(evidence['breach_since']),503) in source_points
        and (clock(evidence['sampled_at']),503) in source_points
        and (clock(recovered_evidence['recovery_since']),200) in source_points
        and (clock(recovered_evidence['sampled_at']),200) in source_points,'original sampled breach/recovery window points absent')
    require(200 in frame_codes.get(en['baseline_batch_sha256'],set())
        and 503 in frame_codes.get(replay['serialized_batch_hash'],set())
        and 200 in frame_codes.get(recovery['recovery_batch_sha256'],set()),'baseline/fault/recovery original frames absent')


def interpret_go_events(output, returncode, *, run_id=None, source_manifest_sha256=None,
                        started_at=0, finished_at=0, telegraf_hash=None,
                        test=None, validator=None):
    """Validate current process evidence; source fixtures never qualify a live gate."""
    test = TEST if test is None else test
    validator = validate_stages if validator is None else validator
    stages, test_runs, test_passes, package_passes, failures = [],0,0,0,[]
    if len(output.encode('utf-8')) > 16 << 20: return [],['Go evidence exceeded runner budget']
    active=False
    pending=''
    for line in output.splitlines():
        try:
            event=strict_json(line); require(isinstance(event,dict),'invalid event')
            require(event.get('Package')==PACKAGE,'unexpected Go package')
            action=event.get('Action')
            if event.get('Test') not in (None,test): failures.append('unexpected Go test in evidence stream')
            if action=='run' and event.get('Test')==test:
                test_runs+=1;active=True
            if action in ('fail','skip','build-fail'): failures.append('Go test failure/skip; no component qualification')
            if action=='pass':
                require(not pending, 'incomplete Go output line at test completion')
                if event.get('Test')==test: test_passes+=1;active=False
                elif 'Test' not in event:
                    package_passes+=1
                    require(test_passes==1,'package pass precedes test completion')
            if action=='output' and event.get('Test')==test:
                require(active and isinstance(event.get('Output'),str), 'output outside exact active test')
                pending += event['Output']
                require(len(pending.encode('utf-8')) <= 16 << 20, 'Go output line exceeded budget')
                while '\n' in pending:
                    message,pending=pending.split('\n',1)
                    if MARKER in message:
                        record=strict_json(message.split(MARKER,1)[1].strip())
                        require(isinstance(record,dict),'invalid stage record')
                        stages.append(record)
            elif action=='output' and MARKER in event.get('Output',''):
                raise EvidenceError('stage outside exact active test')
        except (ValueError,TypeError,KeyError,OverflowError): failures.append('invalid Go JSON or monitoring stage stream')
    if returncode!=0: failures.append('Go command failed')
    if pending: failures.append('incomplete Go output line; no component qualification')
    if test_runs!=1 or test_passes!=1 or package_passes!=1: failures.append('exact uncached live test and package passes required')
    try: validator(stages,run_id,source_manifest_sha256,started_at,finished_at,telegraf_hash)
    except (ValueError,TypeError,KeyError,OverflowError) as error:
        failures.append(str(error) if isinstance(error,EvidenceError) else 'incomplete or invalid stage evidence')
    return stages,sorted(set(failures))


def prerequisites(environ):
    problems = []
    for key in ("NOC_TEST_ADMIN_URL", "NOC_TEST_MONITORING_TELEMETRY_URL",
                "NOC_TEST_MONITORING_TELEMETRY_PASSWORD"):
        if not environ.get(key):
            problems.append(key + " absent")
    if environ.get("NOC_TEST_MONITORING_LOOP") != "disposable-lab":
        problems.append("NOC_TEST_MONITORING_LOOP=disposable-lab required")
    go = go_executable(environ)
    if not shutil.which(go):
        problems.append("Go executable unavailable")
    telegraf = environ.get("NOC_TEST_TELEGRAF", "/usr/bin/telegraf")
    if not shutil.which(telegraf):
        problems.append("Telegraf executable unavailable")
    # Bind only a local ephemeral socket; never contact a database or gateway
    # during this preflight. Full endpoint/binding checks belong to the Go test.
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
            listener.bind(("127.0.0.1", 0))
            listener.listen(1)
    except OSError as error:
        problems.append("loopback TCP unavailable (errno " + str(error.errno) + ")")
    return problems


def lab_environment(environ):
    """Optional secret files avoid putting passwords in shell history/DSNs."""
    result, errors = dict(environ), []
    for path_key, value_key in (("NOC_LAB_POSTGRES_PASSWORD_FILE", "PGPASSWORD"),
                                ("NOC_LAB_TELEMETRY_PASSWORD_FILE", "NOC_TEST_MONITORING_TELEMETRY_PASSWORD")):
        if not environ.get(path_key):
            continue
        try:
            path = Path(environ[path_key])
            if not path.is_file() or path.stat().st_mode & 0o077:
                raise ValueError()
            with path.open("rb") as stream:
                raw = stream.read(4097)
            secret = raw.decode("utf-8").removesuffix("\n")
            if len(raw) > 4096 or len(secret) < 24 or any(c in secret for c in "\r\n\x00"):
                raise ValueError()
            result[value_key] = secret
        except (OSError, ValueError, UnicodeError):
            errors.append(path_key + " must name a readable private file containing one 24+ character secret")
    return result, errors


def source_hashes():
    paths = [ROOT/'scripts/qualify-monitoring-loop.py', ROOT/'deployment/monitoring-loop.lab.yaml',
             ROOT/'backend/go.mod',ROOT/'backend/go.sum']
    paths += sorted((ROOT/'backend').rglob('*.go'))
    paths += sorted((ROOT/'backend/db').rglob('*.sql'))
    return {str(path.relative_to(ROOT)): file_digest(path) for path in sorted(set(paths))}


def file_digest(path):
    require(path.is_file(),'source or executable file unavailable')
    value=hashlib.sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1<<20),b''): value.update(chunk)
    return value.hexdigest()


def binary_hashes(environ):
    result={}
    for name,path in [('go',go_executable(environ)),('telegraf',environ.get('NOC_TEST_TELEGRAF','/usr/bin/telegraf'))]:
        resolved=shutil.which(path)
        require(resolved is not None,'required executable unavailable')
        result[name]={'path':str(Path(resolved).resolve()),'sha256':file_digest(Path(resolved))}
    return result


def read_process_output(process, timeout=360, max_stdout=16<<20, max_stderr=1<<20):
    """Bound both pipes during execution; never retain raw stderr/secrets."""
    output = bytearray()
    stderr_hash = hashlib.sha256()
    stderr_bytes, problems = 0, []
    deadline = time.monotonic() + timeout
    with selectors.DefaultSelector() as selector:
        selector.register(process.stdout, selectors.EVENT_READ, 'stdout')
        selector.register(process.stderr, selectors.EVENT_READ, 'stderr')
        try:
            while selector.get_map():
                if time.monotonic() >= deadline:
                    problems.append('live Go command exceeded runner deadline')
                    break
                for key, _ in selector.select(min(0.5, max(0, deadline-time.monotonic()))):
                    chunk = os.read(key.fd, 32768)
                    if not chunk:
                        selector.unregister(key.fileobj)
                        continue
                    if key.data == 'stdout':
                        room = max_stdout - len(output)
                        output.extend(chunk[:max(0, room)])
                        if len(chunk) > room:
                            problems.append('Go stdout exceeded runner budget')
                    else:
                        stderr_bytes += len(chunk)
                        stderr_hash.update(chunk)
                        if stderr_bytes > max_stderr:
                            problems.append('Go stderr exceeded runner budget')
                if problems:
                    break
        except (OSError, KeyboardInterrupt):
            problems.append('live Go pipe reading interrupted/unavailable')
    if problems:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
    try:
        process.wait(timeout=max(0.1, min(10, deadline-time.monotonic())))
    except subprocess.TimeoutExpired:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        process.wait(timeout=10)
        problems.append('live Go process did not finish')
    finally:
        process.stdout.close()
        process.stderr.close()
    try:
        decoded = output.decode('utf-8')
    except UnicodeDecodeError as error:
        decoded = output[:error.start].decode('utf-8')
        problems.append('Go stdout was not UTF-8')
    metadata = {'stdout_bytes': len(output), 'stderr_bytes': stderr_bytes,
                'stderr_sha256': stderr_hash.hexdigest()}
    return decoded, metadata, problems


def safe_test_diagnostics(output, test):
    """Retain only complete literal test failures, never dynamic messages."""
    literals = set()
    for path in (ROOT / 'backend/internal/platform').glob('*live_test.go'):
        literals.update(re.findall(r't\.(?:Fatal|Error)\("([^"\\\n]+)"\)', path.read_text()))
    messages = set()
    for line in output.splitlines():
        try:
            event = strict_json(line)
            if event.get('Test') != test or event.get('Action') != 'output':
                continue
            for literal in literals:
                if event.get('Output', '').rstrip().endswith(': ' + literal):
                    messages.add(literal)
        except (ValueError, TypeError, AttributeError):
            continue
    return sorted(messages)


def safe_http_diagnostics(output, test):
    failures, sample_codes = set(), set()
    normalizer_messages = set(re.findall(r'invalidTelegraf\("[a-z_]+", "([^"\\\n]+)"\)',
        (ROOT / 'backend/internal/platform/collectors.go').read_text()))
    for line in output.splitlines():
        try:
            event = strict_json(line)
            if event.get('Test') != test or event.get('Action') != 'output':
                continue
            message = event.get('Output', '')
            for expected, received, code in re.findall(r'expected (\d{3}), received (\d{3}) \(([a-z0-9_]{1,64})\)', message):
                failures.add((int(expected), int(received), code))
            if 'NOC_LAB_SAMPLE_FAILURE ' in message:
                literal = message.split('NOC_LAB_SAMPLE_FAILURE ', 1)[1].strip()
                if literal in normalizer_messages:
                    sample_codes.add(literal)
        except (ValueError, TypeError, AttributeError):
            continue
    return sorted(failures), sorted(sample_codes)


def main(argv=None, *, test=TEST, scope=SCOPE, validator=None,
         format_name='monitoring-loop-run-v2', extra_sources=(), limitations=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true", help="execute against explicitly opted-in disposable services")
    parser.add_argument("--race", action="store_true", help="run the actual Go scenario under the race detector")
    parser.add_argument("--evidence", type=Path, required=True, help="new JSON evidence path; existing records are preserved")
    args = parser.parse_args(argv)
    if args.evidence.exists():
        parser.error("evidence path already exists; choose a new record")
    environment, secret_errors = lab_environment(os.environ)
    source_errors=[]; sources={}; binaries={}; required_schema=None
    def selected_sources():
        hashes = source_hashes()
        for path in extra_sources:
            hashes[str(path.relative_to(ROOT))] = file_digest(path)
        return hashes
    try: sources=selected_sources();binaries=binary_hashes(environment)
    except (OSError,ValueError): source_errors.append('source/executable identity unavailable')
    try: required_schema=required_database_schema()
    except (OSError,ValueError): source_errors.append('current database schema/migration contract unavailable')
    run_id=secrets.token_hex(32)
    manifest=sha(go_json(sources))
    environment['NOC_MONITORING_LOOP_RUN_ID']=run_id
    environment['NOC_MONITORING_LOOP_SOURCE_SHA256']=manifest
    record = {
        "format":format_name,
        "run_id":run_id,
        "source_manifest_sha256":manifest,
        "executable_sha256":binaries,
        "recorded_at": dt.datetime.now(dt.timezone.utc).isoformat(),
        "scope": scope,
        "status": "not_executed",
        "live_test_executed": False,
        "command_attempted": False,
        "race_detector_enabled": args.race,
        "component_path_passed": False,
        "full_g1_accepted": False,
        "production_ready": False,
        "limitations": limitations if limitations is not None else [
            "Controlled HTTP target, test-only gateway and SQL fixture identities",
            "No independently confirmed human delivery or real service/device recovery",
            "Ephemeral TLS certificate, accelerated collector cadence and sampled windows",
            "API and worker code run in-process; deployment, IdP, HA, load and outage/drain acceptance remain open",
            "VictoriaMetrics data volume must be disposable; uniquely scoped samples are retained there",
        ],
        "source_sha256": sources,
        "required_database_schema":required_schema,
        "database_migrations_present_through":max((int(match[1])
            for path in (ROOT/'backend/db/migrations').glob('*.sql')
            if (match := re.fullmatch(r'([0-9]+)_[A-Za-z0-9_]+\.sql', path.name))), default=0),
        "stages": [],
        "blocking_conditions": source_errors + secret_errors + prerequisites(environment),
    }
    code = 2
    if args.run and not record["blocking_conditions"]:
        command = [go_executable(environment), "test", "./internal/platform",
                   "-run", "^" + test + "$", "-count=1", "-timeout=5m", "-json"]
        if args.race:
            command.insert(2, '-race')
        record["command_attempted"] = True
        started_at=time.time_ns()
        record["command_started_at_ns"]=started_at
        process = None
        try:
            process = subprocess.Popen(command, cwd=ROOT / "backend", env=environment,
                                       stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                       start_new_session=True)
            output,pipe_metadata,pipe_errors=read_process_output(process)
            finished_at=time.time_ns()
            record["command_finished_at_ns"]=finished_at
            record["pipe_metadata"]=pipe_metadata
            failure_locations = set()
            for line in output.splitlines():
                try:
                    event = json.loads(line)
                    if isinstance(event, dict) and event.get("Action") == "run" and event.get("Test") == test:
                        record["live_test_executed"] = True
                    if isinstance(event, dict) and event.get('Test') == test:
                        failure_locations.update(re.findall(r'\b([a-zA-Z0-9_]+_test\.go:\d+):', event.get('Output', '')))
                except (ValueError, TypeError):
                    pass
            # Locations are useful for failed tests without retaining messages,
            # DSNs, environment values or raw subprocess output.
            record['test_source_locations'] = sorted(failure_locations)
            record['test_failure_literals'] = safe_test_diagnostics(output, test)
            record['test_http_failures'], record['test_sample_failure_literals'] = safe_http_diagnostics(output, test)
            record["stages"], errors = interpret_go_events(output, process.returncode,run_id=run_id,source_manifest_sha256=manifest,started_at=started_at,finished_at=finished_at,telegraf_hash=binaries['telegraf']['sha256'],test=test,validator=validator)
            if process.returncode or errors:
                # Raw diagnostics may contain endpoint data. Keep them private
                # and outside the public evidence record.
                diagnostic = args.evidence.with_name(args.evidence.name + '.private.log')
                diagnostic.parent.mkdir(parents=True, exist_ok=True)
                descriptor = os.open(diagnostic, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(descriptor, 'w') as stream:
                    stream.write(output)
            errors+=pipe_errors
            try:
                after_sources,after_binaries=selected_sources(),binary_hashes(environment)
                record['source_sha256_after']=after_sources
                record['executable_sha256_after']=after_binaries
                if after_sources!=sources or after_binaries!=binaries: errors.append('source/executable changed during execution; evidence invalidated')
            except (OSError,ValueError): errors.append('source/executable identity unavailable after execution')
            errors=sorted(set(errors))
            record["command_exit_code"] = process.returncode
            record["blocking_conditions"] = errors
            record["status"] = "failed" if errors else "controlled_component_path_passed"
            record["component_path_passed"] = not errors
            code = 1 if errors else 0
        except (OSError, subprocess.TimeoutExpired, KeyboardInterrupt):
            if process is not None:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait(timeout=10)
            record["status"] = "failed"
            record["blocking_conditions"] = ["live Go command could not complete"]
            code = 1
    elif not args.run:
        record["blocking_conditions"].append("--run absent; preflight only")
    record["finished_at"] = dt.datetime.now(dt.timezone.utc).isoformat()
    args.evidence.parent.mkdir(parents=True, exist_ok=True)
    # Exclusive creation keeps an older accepted record intact even on a race.
    with args.evidence.open("x") as stream:
        json.dump(record, stream, indent=2)
        stream.write("\n")
    print(record["status"] + ": " + str(args.evidence))
    for problem in record["blocking_conditions"]:
        print("  " + problem)
    for literal in record.get('test_failure_literals', []):
        print('  test: ' + literal)
    for expected, received, code in record.get('test_http_failures', []):
        print(f'  HTTP: expected {expected}, received {received} ({code})')
    for literal in record.get('test_sample_failure_literals', []):
        print('  sample: ' + literal)
    return code


if __name__ == "__main__":
    sys.exit(main())
