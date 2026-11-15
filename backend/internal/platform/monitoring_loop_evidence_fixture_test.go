package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
)

// Actual Go encoding, normalization and MemoryStore accounting interoperability.
// This entire trace is a labelled fixture. It proves no installed component path.
func TestMonitoringLoopEvidenceFixtureInteroperability(t *testing.T) {
	base := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	stamp := func(seconds int) string { return Stamp(base.Add(time.Duration(seconds) * time.Second)) }
	connector := "30000000-0000-4000-8000-000000000091"
	asset := "40000000-0000-4000-8000-000000000091"
	reviewer := "20000000-0000-4000-8000-000000000091"
	alertID := "50000000-0000-4000-8000-000000000091"
	noticeID := "60000000-0000-4000-8000-000000000091"
	incidentID := "70000000-0000-4000-8000-000000000091"
	definition := Object{"template": "probe_http", "settings": Object{"url": "http://127.0.0.1:19091"}, "asset_id": asset, "source_asset_id": "lab:monitoring:probe", "max_age_seconds": 3600, "buffer_mode": "memory", "buffer_evidence": "", "reason": "Fixture <target> & scope", "requested_by": BootstrapUser, "requested_at": stamp(0), "approved_by": reviewer, "approved_at": stamp(1), "revision": 1}
	definition["definition_hash"] = collectorDefinitionHash(definition)
	rule := MetricConditionRule{Key: "controlled_http", Name: "Controlled fixture", Measurement: "http_response", Field: "http_response_code", IdentityTags: map[string]string{"host": "fixture-host", "server": "http://127.0.0.1:19091"}, Unit: "HTTP status code", Direction: "above", FireThreshold: 500, ClearThreshold: 299, FireSeconds: 4, RecoverySeconds: 4, MaxAgeSeconds: 60, Severity: "critical"}
	policy := Object{"rules": []MetricConditionRule{rule}, "collector_definition_hash": definition["definition_hash"], "asset_id": asset, "source_asset_id": "lab:monitoring:probe", "site": "Loop lab", "revision": 1, "requested_by": BootstrapUser, "requested_at": stamp(2), "approved_by": reviewer, "approved_at": stamp(2), "reason": "Fixture rule", "qualification_evidence": "Fixture only", "state": "active"}
	policy["definition_hash"] = metricConditionHash(policy)
	source := Object{"id": connector, "site": "Loop lab", "kind": "telegraf", "collector_config": definition}
	batch := func(seconds, code int) TelegrafBatch {
		return TelegrafBatch{Metrics: []TelegrafMetric{{Name: "http_response", Tags: map[string]string{"noc_config_revision": Str(definition, "definition_hash"), "host": "fixture-host", "server": "http://127.0.0.1:19091"}, Fields: map[string]json.RawMessage{"http_response_code": json.RawMessage(fmt.Sprint(code))}, Timestamp: base.Add(time.Duration(seconds) * time.Second).UnixNano()}, {Name: "internal_agent", Tags: map[string]string{"noc_config_revision": Str(definition, "definition_hash"), "host": "fixture-host"}, Fields: map[string]json.RawMessage{"metrics_gathered": json.RawMessage("1")}, Timestamp: base.Add(time.Duration(seconds) * time.Second).UnixNano()}}}
	}
	store := NewMemory()
	now := base
	store.Clock = func() time.Time { return now }
	capacity := defaultTelemetryCapacity()
	frames := []Object{}
	ingest := func(received int, b TelegrafBatch) {
		t.Helper()
		now = base.Add(time.Duration(received) * time.Second)
		samples, _, _, err := normalizeTelegraf(b, CoreWorkspace, source, definition, now)
		if err != nil {
			t.Fatal(err)
		}
		raw := string(Marshal(b))
		if err := capacityReserve(store, connector, capacity, samples, len(raw)); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, Object{"frame": len(frames) + 1, "batch_json": raw, "batch_json_sha256": HashToken(raw), "batch_json_bytes": len(raw), "received_at": stamp(received), "http_status": 204})
	}
	ingest(3, batch(3, 200))
	for _, seconds := range []int{5, 7, 9} {
		ingest(seconds, batch(seconds, 503))
	}
	before, err := monitoringLoopQuota(context.Background(), store, connector)
	if err != nil {
		t.Fatal(err)
	}
	reservations := []Object{}
	for _, second := range []int{12, 13, 14} {
		ingest(second, batch(9, 503))
		value, err := monitoringLoopQuota(context.Background(), store, connector)
		if err != nil {
			t.Fatal(err)
		}
		previous := before
		if len(reservations) > 0 {
			previous = reservations[len(reservations)-1]
		}
		if !monitoringLoopQuotaDebit(previous, value, capacity, 2, len(Marshal(batch(9, 503)))) {
			t.Fatal("fixture actual debit did not interoperate")
		}
		reservations = append(reservations, value)
	}
	for _, second := range []int{20, 22, 24} {
		ingest(second, batch(second, 200))
	}
	alert := Object{"id": alertID, "state": "firing", "state_version": 1, "origin": "metric_condition", "connector_id": connector, "asset_id": asset, "site": "Loop lab", "condition_policy_hash": policy["definition_hash"], "condition_key": "noc:metric:controlled_http", "occurrence_id": "noc:metric:80000000-0000-4000-8000-000000000091", "evidence": Object{"rule": rule, "value": 503, "policy_hash": policy["definition_hash"], "collector_definition_hash": definition["definition_hash"], "breach_since": stamp(5), "sampled_at": stamp(9)}}
	notice := Object{"id": noticeID, "alert_id": alertID, "recipient_id": BootstrapUser, "state": "gateway_accepted", "delivery_state": "accepted", "ack_state": "pending", "ack_deadline_at": stamp(300)}
	delivered := Clone(notice)
	delivered["delivery_state"] = "delivered"
	engaged := Clone(delivered)
	engaged["ack_state"] = "acknowledged"
	recovered := Clone(alert)
	recovered["state"] = "recovered"
	recovered["state_version"] = 2
	recovered["observed_at"] = stamp(24)
	recovered["recovery_reason"] = "approved_numeric_clear"
	recovered["recovery_evidence"] = Object{"rule": rule, "value": 200, "sampled_at": stamp(24), "recovery_since": stamp(20), "policy_hash": policy["definition_hash"]}
	incident := Object{"id": incidentID, "alert_id": alertID, "state": "closed", "restoration_evidence": "Fixture controlled assessment only", "resolution_summary": "Fixture controlled assessment only"}
	beforeAssessment := Object{"id": incidentID, "alert_id": alertID, "state": "monitoring", "restoration_evidence": ""}
	labels := Object{"workspace_id": CoreWorkspace, "connector_id": connector, "asset_id": asset, "site": "Loop lab", "__name__": "telegraf_http_response_http_response_code", "host": "fixture-host", "server": "http://127.0.0.1:19091"}
	matrix := Object{"status": "success", "data": Object{"resultType": "matrix", "result": []any{Object{"metric": labels, "values": []any{[]any{base.Add(5 * time.Second).Unix(), "503"}, []any{base.Add(24 * time.Second).Unix(), "200"}}}}}}
	rawMatrix, err := collectorQueryEvidence(Marshal(matrix), "telegraf_http_response_http_response_code", map[string]string{"workspace_id": CoreWorkspace, "connector_id": connector, "asset_id": asset, "site": "Loop lab"}, base, base.Add(30*time.Second), 1)
	if err != nil {
		t.Fatal(err)
	}
	versions := make([]int, dbschema.Current)
	for i := range versions {
		versions[i] = i + 1
	}
	details := []Object{
		{"telegraf": "Telegraf 1.40.3 fixture", "telegraf_sha256": HashToken("fixture binary"), "store_metrics_sha256": HashToken("fixture metrics"), "store": "actual authenticated VictoriaMetrics HTTP endpoint", "profile": "disposable controlled-component lab"},
		{"database": "noc_loop_fixture00001", "runtime_role": "noc_loop_runtime_fixture00001", "non_owner": true, "superuser": false, "bypass_rls": false, "identity_scope": "separate fixture identities; no IdP qualification", "server_version_num": 170001, "schema_version": dbschema.Current, "schema_versions": versions, "requester_id": BootstrapUser, "reviewer_id": reviewer},
		{"connector_id": connector, "asset_id": asset, "collector": definition, "policy": policy, "rule": rule, "tls": "trusted ephemeral lab certificate; verification enabled", "test_overrides": Object{"interval_seconds": 2, "flush_seconds": 1, "ca_path": "ephemeral lab CA"}, "configuration_sha256": HashToken("fixture applied config"), "exported_configuration_sha256": HashToken("fixture exported config"), "baseline_batch_sha256": frames[0]["batch_json_sha256"]},
		{"alert": alert, "notification": notice, "gateway_requests": 1},
		{"serialized_batch_hash": frames[3]["batch_json_sha256"], "repeats": 3, "before_sample_at": stamp(9), "after_sample_at": stamp(9), "occurrences": 1, "notifications": 1, "before_heartbeat_at": stamp(9), "after_heartbeat_at": stamp(9), "before_detector_sha256": HashToken("fixture state"), "after_detector_sha256": HashToken("fixture state"), "frames_before": 4, "frames_after": 7, "admission": Object{"policy": capacity, "policy_sha256": capacity.hash(), "sample_cost": 2, "byte_cost": len(Marshal(batch(9, 503))), "before": before, "reservations": reservations}},
		{"delivered": delivered, "acknowledged": engaged, "recipient_scope": "SQL fixture identity; no independent human or external delivery"},
		{"alert": recovered, "incident": incident, "before_assessment": beforeAssessment, "independent_controlled_observation_at": stamp(25), "body_hash": HashToken("controlled monitoring-loop probe\n"), "evidence_free_resolution_status": 400, "recovery_batch_sha256": frames[9]["batch_json_sha256"]},
		{"operator_telemetry": Object{"connector_id": connector, "asset_id": asset, "definition_hash": definition["definition_hash"], "store_configured": true, "series": matrix}, "validated_store_series": json.RawMessage(rawMatrix), "test_query_step_seconds": 1},
		{"production_ready": false, "full_g1_accepted": false, "scope": "actual component transport with controlled probe/gateway/local identities; in-process API and workers", "audit_counts": Object{"firing": 1, "recovered": 1, "callbacks": 2, "incident_transitions": 4}, "ingress_trace": frames},
	}
	run, manifest := HashToken("fixture run"), HashToken("fixture source manifest")
	stages := []Object{}
	for i, name := range []string{"prerequisites", "database", "enrollment", "fault_and_acceptance", "replay", "delivery_and_engagement", "recovery_and_closure", "store_query", "complete"} {
		second := []int{0, 1, 4, 11, 16, 17, 26, 27, 28}[i]
		row, err := monitoringLoopStageRecord(run, manifest, name, details[i], base.Add(time.Duration(second)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		stages = append(stages, row)
	}
	fixture := Object{"scope": "SYNTHETIC fixture using actual Go JSON, normalization, MemoryStore accounting and query validator; no installed path or qualification", "run_id": run, "source_manifest_sha256": manifest, "started_at": base.Add(-time.Second).UnixNano(), "finished_at": base.Add(29 * time.Second).UnixNano(), "telegraf_hash": HashToken("fixture binary"), "stages": stages}
	if path := os.Getenv("NOC_MONITORING_EVIDENCE_FIXTURE"); path != "" {
		if err := os.WriteFile(path, Marshal(fixture), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
