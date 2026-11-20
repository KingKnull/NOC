"""Acceptance evidence must not be green when Go skipped or never ran the lab."""

import importlib.util
import json
import os
import copy
import contextlib
import io
import subprocess
import sys
from unittest.mock import patch
from pathlib import Path
import tempfile
import unittest
from collector_fixture import current_contract_fixture

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("monitoring_loop_runner", ROOT / "scripts/qualify-monitoring-loop.py")
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


FIXTURE = current_contract_fixture(ROOT/'tests/integration/fixtures/monitoring-loop-stage-current-v2.json', RUNNER.required_database_schema())
OPTIONS={key:FIXTURE[key] for key in ('run_id','source_manifest_sha256','started_at','finished_at','telegraf_hash')}


def stream(stages=None):
    events=[{"Action":"run","Test":RUNNER.TEST}]
    for record in (FIXTURE['stages'] if stages is None else stages):
        events.append({"Action":"output","Test":RUNNER.TEST,"Output":"    test.go:1: "+RUNNER.MARKER+json.dumps(record)+"\n"})
    events+=[{"Action":"pass","Test":RUNNER.TEST},{"Action":"pass"}]
    return [{**event,"Package":RUNNER.PACKAGE} for event in events]


class MonitoringLoopQualificationEvidence(unittest.TestCase):
    def interpret(self, events, code=0):
        return RUNNER.interpret_go_events("\n".join(json.dumps(e) for e in events), code, **OPTIONS)

    def test_exact_pass_requires_all_ordered_stages(self):
        stages, errors = self.interpret(stream())
        self.assertFalse(errors)
        self.assertEqual(len(stages), len(RUNNER.STAGES))

    def test_database_evidence_requires_exact_current_migration_ledger(self):
        current = RUNNER.required_database_schema()
        self.assertEqual(FIXTURE['stages'][1]['detail']['schema_version'], current)
        for version, ledger in (
            (21, list(range(1, 22))),
            (current - 1, list(range(1, current))),
            (current + 1, list(range(1, current + 2))),
            (current, list(range(2, current + 1))),
            (current, [1] + list(range(1, current + 1))),
            (current, list(reversed(range(1, current + 1)))),
            (current, [True] + list(range(2, current + 1))),
            (current, None),
            (True, list(range(1, current + 1))),
        ):
            with self.subTest(version=version, ledger=ledger):
                records = copy.deepcopy(FIXTURE['stages'])
                records[1]['detail'].update(schema_version=version, schema_versions=ledger)
                self.assertTrue(self.interpret(stream(records))[1])
        records = copy.deepcopy(FIXTURE['stages'])
        records[1]['detail'].pop('schema_versions')
        self.assertTrue(self.interpret(stream(records))[1])

    def test_source_schema_contract_refuses_missing_duplicate_future_migrations(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            contract = root / 'backend/internal/dbschema/schema.go'
            contract.parent.mkdir(parents=True)
            contract.write_text('package dbschema\nconst Current = 3\n')
            migrations = root / 'backend/db/migrations'
            migrations.mkdir(parents=True)
            for version in range(1, 4):
                (migrations / f'{version:03}_fixture.sql').write_text('SELECT 1;')
            with patch.object(RUNNER, 'ROOT', root):
                self.assertEqual(RUNNER.required_database_schema(), 3)
                missing = migrations / '002_fixture.sql'
                missing.unlink()
                with self.assertRaises(ValueError): RUNNER.required_database_schema()
                missing.write_text('SELECT 1;')
                for name in ('003_duplicate.sql', '004_future.sql', 'invalid.sql'):
                    extra = migrations / name
                    extra.write_text('SELECT 1;')
                    with self.assertRaises(ValueError): RUNNER.required_database_schema()
                    extra.unlink()
                contract.write_text('package dbschema\nconst Current = 3\nconst Current = 4\n')
                with self.assertRaises(ValueError): RUNNER.required_database_schema()

    def test_test2json_fragments_are_reassembled_before_stage_validation(self):
        events = []
        for event in stream():
            if event.get('Action') == 'output':
                output = event['Output']
                events.extend({**event, 'Output': output[offset:offset+127]}
                              for offset in range(0, len(output), 127))
            else:
                events.append(event)
        stages, errors = self.interpret(events)
        self.assertFalse(errors)
        self.assertEqual(len(stages), len(RUNNER.STAGES))

    def test_unfinished_fragment_and_cross_test_continuation_cannot_qualify(self):
        events = stream()
        events[-3]['Output'] = events[-3]['Output'].rstrip('\n')
        self.assertTrue(self.interpret(events)[1])
        events = stream()
        output = events[1]['Output']
        events[1]['Output'] = output[:40]
        events.insert(2, {**events[1], 'Test': 'OtherTest', 'Output': output[40:]})
        self.assertTrue(self.interpret(events)[1])

    def test_safe_failure_diagnostics_discard_dynamic_secret_messages(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / 'backend/internal/platform/fixture_live_test.go'
            source.parent.mkdir(parents=True)
            source.write_text('t.Fatal("safe fixture failure")\n')
            events = [
                {'Test': RUNNER.TEST, 'Action': 'output', 'Output': 'fixture_live_test.go:1: safe fixture failure\n'},
                {'Test': RUNNER.TEST, 'Action': 'output', 'Output': 'fixture_live_test.go:2: password=private-value\n'},
                {'Test': RUNNER.TEST, 'Action': 'output', 'Output': 'fixture_live_test.go:3: safe fixture failure private-value\n'},
            ]
            with patch.object(RUNNER, 'ROOT', root):
                messages = RUNNER.safe_test_diagnostics('\n'.join(json.dumps(e) for e in events) + '\nbroken', RUNNER.TEST)
            self.assertEqual(messages, ['safe fixture failure'])

    def test_zero_exit_with_skip_or_no_test_never_qualifies(self):
        for events in ([{"Action": "skip", "Test": RUNNER.TEST}, {"Action": "pass"}],
                       [{"Action": "pass"}], []):
            with self.subTest(events=events):
                self.assertTrue(self.interpret(events)[1])

    def test_late_cleanup_failure_invalidates_complete_marker(self):
        self.assertTrue(self.interpret(stream() + [{"Action": "fail"}], 1)[1])

    def test_missing_duplicate_reordered_or_foreign_stages_rejected(self):
        cases = [stream()[1:], stream()[:1] + stream(), list(reversed(stream()))]
        foreign = stream()
        foreign[1]["Test"] = "OtherTest"
        cases.append(foreign)
        for events in cases:
            self.assertTrue(self.interpret(events)[1])

    def test_component_evidence_cannot_promote_production(self):
        events = stream()
        record = {"stage": "complete", "recorded_at": "now", "detail": {"production_ready": True, "full_g1_accepted": True}}
        events[-3]["Output"] = RUNNER.MARKER + json.dumps(record)
        self.assertTrue(self.interpret(events)[1])

    def test_malformed_event_and_nonzero_command_rejected(self):
        self.assertTrue(RUNNER.interpret_go_events("broken", 0)[1])
        self.assertTrue(self.interpret(stream(), 1)[1])

    def test_empty_ordered_stage_records_can_never_qualify(self):
        records=copy.deepcopy(FIXTURE['stages'])
        for record in records: record['detail']={}
        records[-1]['detail']={'production_ready':False,'full_g1_accepted':False}
        self.assertTrue(self.interpret(stream(records))[1])

    def test_go_fixture_has_real_canonical_hash_and_exact_raw_nanoseconds(self):
        stages,errors=self.interpret(stream())
        self.assertFalse(errors)
        self.assertIn('SYNTHETIC',FIXTURE['scope'])
        self.assertEqual(stages[2]['detail']['collector']['definition_hash'],RUNNER.sha(RUNNER.go_json({k:v for k,v in stages[2]['detail']['collector'].items() if k not in ('definition_hash','approved_at','approved_by')})))
        trace=stages[-1]['detail']['ingress_trace']
        self.assertTrue(all(type(json.loads(frame['batch_json'])['metrics'][0]['timestamp']) is int for frame in trace))
        self.assertFalse(stages[-1]['detail']['production_ready'])

    def test_wrong_run_source_binary_or_stale_stage_clock_rejected(self):
        for change in ({'run_id':'0'*64},{'source_manifest_sha256':'0'*64},{'telegraf_hash':'0'*64},{'started_at':FIXTURE['finished_at']},{'finished_at':FIXTURE['started_at']}):
            options={**OPTIONS,**change}
            self.assertTrue(RUNNER.interpret_go_events('\n'.join(json.dumps(e) for e in stream()),0,**options)[1])
        self.assertTrue(RUNNER.interpret_go_events('\n'.join(json.dumps(e) for e in stream()),0)[1])

    def test_definition_scope_policy_windows_and_closure_must_connect(self):
        def reject(edit):
            records=copy.deepcopy(FIXTURE['stages']);edit(records)
            self.assertTrue(self.interpret(stream(records))[1])
        for edit in [
            lambda r:r[1]['detail'].update(schema_version=20),
            lambda r:r[1]['detail'].update(non_owner=False),
            lambda r:r[1]['detail'].update(reviewer_id=r[1]['detail']['requester_id']),
            lambda r:r[2]['detail']['collector'].update(reason='unbound edit'),
            lambda r:r[2]['detail']['rule'].update(fire_seconds=0),
            lambda r:r[3]['detail']['alert'].update(asset_id=r[2]['detail']['connector_id']),
            lambda r:r[3]['detail']['notification'].update(delivery_state='delivered'),
            lambda r:r[4]['detail'].update(after_sample_at='2026-11-13T10:00:10Z'),
            lambda r:r[5]['detail']['acknowledged'].update(ack_deadline_at='2026-11-13T11:00:00Z'),
            lambda r:r[6]['detail']['alert'].update(occurrence_id='another'),
            lambda r:r[6]['detail']['incident'].update(resolution_summary='different'),
            lambda r:r[6]['detail']['before_assessment'].update(restoration_evidence='already restored'),
            lambda r:r[8]['detail']['audit_counts'].update(firing=True),
        ]: reject(edit)

    def test_replay_costs_cannot_be_refunded_rounded_omitted_or_different_bytes(self):
        for scope,key in [('collector','sample_tokens'),('workspace','byte_tokens')]:
            records=copy.deepcopy(FIXTURE['stages']);r=records[4]['detail']['admission']['reservations'][0][scope];r[key]+=1000000
            self.assertTrue(self.interpret(stream(records))[1])
        for edit in [lambda a:a.update(sample_cost=True),lambda a:a.update(byte_cost=a['byte_cost']+1),lambda a:a['reservations'].pop(),lambda a:a['before'].pop('collector')]:
            records=copy.deepcopy(FIXTURE['stages']);edit(records[4]['detail']['admission']);self.assertTrue(self.interpret(stream(records))[1])

    def test_store_evidence_must_match_selected_resource_and_both_states(self):
        for edit in [
            lambda rows:rows[0]['metric'].update(host='other-resource'),
            lambda rows:rows[0]['metric'].update(__name__='another_metric'),
            lambda rows:rows[0]['values'].pop(),
            lambda rows:rows[0]['values'].append(rows[0]['values'][-1]),
            lambda rows:rows[0]['values'][0].__setitem__(1,'NaN'),
        ]:
            records=copy.deepcopy(FIXTURE['stages']);edit(records[7]['detail']['validated_store_series']['data']['result']);self.assertTrue(self.interpret(stream(records))[1])

    def test_raw_trace_cannot_be_truncated_reencoded_or_replace_original_window_points(self):
        for edit in [
            lambda r:r[-1]['detail']['ingress_trace'].pop(),
            lambda r:r[-1]['detail']['ingress_trace'][0].update(batch_json=' {}'),
            lambda r:r[-1]['detail']['ingress_trace'][4].update(batch_json_sha256='f'*64),
            lambda r:r[-1]['detail']['ingress_trace'][2].update(http_status=503),
            lambda r:r[-1]['detail']['ingress_trace'][1].update(received_at='2026-11-13T09:00:00Z'),
        ]:
            records=copy.deepcopy(FIXTURE['stages']);edit(records);self.assertTrue(self.interpret(stream(records))[1])
        # Preserve all JSON/hash bindings while removing the original breach
        # source clock; a declaration of a sampled window is then insufficient.
        records=copy.deepcopy(FIXTURE['stages']);frame=records[-1]['detail']['ingress_trace'][1]
        batch=json.loads(frame['batch_json']);batch['metrics'][0]['timestamp']+=1000000
        raw=json.dumps(batch,separators=(',',':'));frame.update(batch_json=raw,batch_json_bytes=len(raw.encode()),batch_json_sha256=RUNNER.sha(raw))
        self.assertTrue(self.interpret(stream(records))[1])

    def test_duplicate_json_nonfinite_and_excessive_depth_are_rejected_before_qualification(self):
        for raw in ('{"Package":"x","Package":"y"}','{"Elapsed":1e999}','['*65+']'*65):
            self.assertTrue(RUNNER.interpret_go_events(raw,0,**OPTIONS)[1])
        raw='\n'.join(json.dumps(e) for e in stream())
        self.assertTrue(RUNNER.interpret_go_events(raw+'\n',1,**OPTIONS)[1])

    def test_malformed_nested_types_fail_closed_without_crashing(self):
        for value in (None, [], 1, True, 'invalid'):
            for edit in (
                lambda r: r[-1]['detail']['ingress_trace'].__setitem__(0, value),
                lambda r: r[2]['detail'].__setitem__('collector', value),
                lambda r: r[3]['detail'].__setitem__('alert', value),
                lambda r: r[4]['detail']['admission'].__setitem__('before', value),
                lambda r: r[4]['detail']['admission']['reservations'].__setitem__(0, value),
                lambda r: r[6]['detail'].__setitem__('incident', value),
                lambda r: r[7]['detail']['validated_store_series']['data']['result'].__setitem__(0, value),
            ):
                records = copy.deepcopy(FIXTURE['stages'])
                edit(records)
                self.assertTrue(self.interpret(stream(records))[1])
        for key in ('metrics',):
            records = copy.deepcopy(FIXTURE['stages'])
            frame = records[-1]['detail']['ingress_trace'][0]
            raw = json.dumps({key: [None]})
            frame.update(batch_json=raw, batch_json_bytes=len(raw.encode()), batch_json_sha256=RUNNER.sha(raw))
            self.assertTrue(self.interpret(stream(records))[1])

    def test_whole_frame_counts_cannot_use_float_aliases(self):
        for edit in (
            lambda r: r[4]['detail'].update(frames_after=float(r[4]['detail']['frames_after'])),
            lambda r: r[-1]['detail']['ingress_trace'][0].update(batch_json_bytes=float(r[-1]['detail']['ingress_trace'][0]['batch_json_bytes'])),
        ):
            records = copy.deepcopy(FIXTURE['stages'])
            edit(records)
            self.assertTrue(self.interpret(stream(records))[1])

    def test_process_pipes_are_bounded_and_stderr_is_only_hashed(self):
        secret='fixture-secret-not-to-be-retained'
        process=subprocess.Popen([sys.executable,'-c','import sys;sys.stdout.write("ok");sys.stderr.write('+repr(secret)+')'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,start_new_session=True)
        output,metadata,errors=RUNNER.read_process_output(process,timeout=5)
        self.assertEqual(output,'ok');self.assertFalse(errors);self.assertEqual(metadata['stderr_bytes'],len(secret));self.assertNotIn(secret,str(metadata))
        process=subprocess.Popen([sys.executable,'-c','import sys;sys.stdout.write("x"*4096)'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,start_new_session=True)
        output,metadata,errors=RUNNER.read_process_output(process,timeout=5,max_stdout=1024)
        self.assertEqual(len(output),1024);self.assertTrue(errors)
        process=subprocess.Popen([sys.executable,'-c','import sys;sys.stderr.write("x"*4096)'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,start_new_session=True)
        self.assertTrue(RUNNER.read_process_output(process,timeout=5,max_stderr=1024)[2])

    def test_process_timeout_kills_group_and_cannot_report_success(self):
        process=subprocess.Popen([sys.executable,'-c','import time;time.sleep(10)'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,start_new_session=True)
        output,metadata,errors=RUNNER.read_process_output(process,timeout=0.1)
        self.assertTrue(errors);self.assertIsNotNone(process.returncode)

    def test_main_rejects_changed_sources_and_unfinished_or_unbounded_process_evidence(self):
        # Isolated subprocess-control fixture only. No services are contacted;
        # every record stays inside TemporaryDirectory and is discarded.
        for outcome in ('source_changed','identity_missing','pipe_budget','nonzero','stable_fixture'):
            with self.subTest(outcome=outcome), tempfile.TemporaryDirectory() as directory:
                sources={'backend/example.go':'a'*64}
                binaries={'go':{'path':'/fixture/go','sha256':'b'*64},'telegraf':{'path':'/fixture/telegraf','sha256':FIXTURE['telegraf_hash']}}
                child={}
                class Process:
                    returncode=1 if outcome=='nonzero' else 0
                def launch(*args,**kwargs):
                    child.update(kwargs['env']);return Process()
                def read(*args,**kwargs):
                    stages=copy.deepcopy(FIXTURE['stages'])
                    # Patch wall-clock limits below to this fixture's known
                    # window; command flags/current generated nonce remain real.
                    for stage in stages:
                        stage['run_id']=child['NOC_MONITORING_LOOP_RUN_ID'];stage['source_manifest_sha256']=child['NOC_MONITORING_LOOP_SOURCE_SHA256']
                    errors=['Go stdout exceeded runner budget'] if outcome=='pipe_budget' else []
                    return '\n'.join(json.dumps(e) for e in stream(stages)),{'stdout_bytes':100,'stderr_bytes':0,'stderr_sha256':RUNNER.sha('')},errors
                after=OSError('identity unavailable') if outcome=='identity_missing' else ({**sources,'backend/changed.go':'c'*64} if outcome=='source_changed' else sources)
                with contextlib.redirect_stdout(io.StringIO()), patch.object(RUNNER,'lab_environment',return_value=({},[])),patch.object(RUNNER,'prerequisites',return_value=[]),patch.object(RUNNER,'source_hashes',side_effect=[sources,after]),patch.object(RUNNER,'binary_hashes',return_value=binaries),patch.object(RUNNER.subprocess,'Popen',side_effect=launch),patch.object(RUNNER,'read_process_output',side_effect=read),patch.object(RUNNER.time,'time_ns',side_effect=[FIXTURE['started_at'],FIXTURE['finished_at']]):
                    evidence=Path(directory)/'run.json';code=RUNNER.main(['--run','--evidence',str(evidence)]);record=json.loads(evidence.read_text())
                self.assertEqual(code,0 if outcome=='stable_fixture' else 1)
                self.assertEqual(record['component_path_passed'],outcome=='stable_fixture')
                self.assertFalse(record['production_ready']);self.assertFalse(record['full_g1_accepted'])
                self.assertTrue(record['command_attempted']);self.assertTrue(record['live_test_executed'])
                self.assertNotIn('PGPASSWORD',record)

    def test_evidence_path_exclusive_and_preflight_cannot_qualify(self):
        with tempfile.TemporaryDirectory() as directory:
            evidence=Path(directory)/'record.json'
            with patch.object(RUNNER,'lab_environment',return_value=({},[])),patch.object(RUNNER,'prerequisites',return_value=['loopback unavailable']),patch.object(RUNNER,'source_hashes',return_value={'sample.go':'a'*64}),patch.object(RUNNER,'binary_hashes',return_value={}):
                self.assertEqual(RUNNER.main(['--evidence',str(evidence)]),2)
            original=evidence.read_bytes();record=json.loads(original)
            self.assertFalse(record['command_attempted']);self.assertFalse(record['component_path_passed'])
            self.assertEqual(record['required_database_schema'], RUNNER.required_database_schema())
            with self.assertRaises(SystemExit):RUNNER.main(['--evidence',str(evidence)])
            self.assertEqual(original,evidence.read_bytes())

    def test_source_manifest_covers_shared_engines_admission_and_module_dependencies(self):
        sources=RUNNER.source_hashes()
        for name in ('backend/internal/platform/metric_condition_engine.go','backend/internal/platform/metric_gap_engine.go','backend/internal/platform/telemetry_capacity.go','backend/internal/platform/store.go','backend/go.mod','backend/go.sum','backend/db/migrations/021_telemetry_admission.sql'):
            self.assertIn(name,sources)

    def test_secret_files_private_bounded_and_never_mutate_parent_environment(self):
        with tempfile.TemporaryDirectory() as directory:
            secret = Path(directory) / "secret"
            secret.write_text("a" * 32 + "\n")
            secret.chmod(0o600)
            parent = {"NOC_LAB_POSTGRES_PASSWORD_FILE": str(secret)}
            child, errors = RUNNER.lab_environment(parent)
            self.assertFalse(errors)
            self.assertEqual(child["PGPASSWORD"], "a" * 32)
            self.assertNotIn("PGPASSWORD", parent)
            for mode, content in ((0o644, "a" * 32), (0o600, "a" * 5000), (0o600, "a" * 32 + "\nbad")):
                os.chmod(secret, mode)
                secret.write_text(content)
                self.assertTrue(RUNNER.lab_environment(parent)[1])


if __name__ == "__main__":
    unittest.main()
