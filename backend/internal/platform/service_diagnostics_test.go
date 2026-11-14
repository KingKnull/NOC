package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func serviceProbeSettings() Object {
	return Object{"url": "https://service.test/health", "resolver": "10.0.0.53", "record_type": "A", "expected_http_status": "200", "certificate_warning_days": "30", "tls_trust": "system"}
}

func serviceProbeFixture(t *testing.T) (*fixture, Object, string, *time.Time) {
	t.Helper()
	f, source, token := telegrafFixture(t)
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "probe_service", "asset_id": f.asset, "settings_json": string(Marshal(serviceProbeSettings())), "max_age_seconds": "180", "reason": "Review service path and selected resolver"})
	source = approveTelegraf(t, f, source)
	now := time.Now().UTC().Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	return f, source, token, &now
}

func serviceProbeBatch(definition Object, at time.Time) TelegrafBatch {
	hash := Str(definition, "definition_hash")
	metric := func(name string, tags map[string]string, fields Object) TelegrafMetric {
		tags["noc_config_revision"] = hash
		raw := map[string]json.RawMessage{}
		for key, value := range fields {
			raw[key] = Marshal(value)
		}
		return TelegrafMetric{Name: name, Tags: tags, Fields: raw, Timestamp: at.UnixNano()}
	}
	return TelegrafBatch{Metrics: []TelegrafMetric{
		metric("dns_query", map[string]string{"server": "10.0.0.53", "domain": "service.test", "record_type": "A"}, Object{"result_code": 0, "rcode_value": 0, "query_time_ms": 2.5}),
		metric("net_response", map[string]string{"server": "service.test", "port": "443", "protocol": "tcp"}, Object{"result_code": 0, "response_time": 0.01}),
		metric("x509_cert", map[string]string{"source": "tcp://service.test:443"}, Object{"verification_code": 0, "expiry": 90 * 86400, "startdate": at.Add(-time.Hour).Unix(), "enddate": at.Add(90 * 24 * time.Hour).Unix()}),
		metric("http_response", map[string]string{"server": "https://service.test/health", "method": "GET"}, Object{"result_code": 0, "http_response_code": 200, "response_status_code_match": 1, "response_time": 0.1}),
		metric("internal_agent", map[string]string{}, Object{"metrics_gathered": 4}),
	}}
}

func serviceProbeSnapshot(t *testing.T, f *fixture) Object {
	t.Helper()
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/diagnostics", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func probeStage(snapshot Object, stage string) Object {
	for _, item := range objectRows(snapshot, "stages") {
		if Str(item, "stage") == stage {
			return item
		}
	}
	return nil
}

func TestServiceProbeApprovalValidationAndFixedConfig(t *testing.T) {
	settings := serviceProbeSettings()
	if _, err := collectorSettings("probe_service", string(Marshal(settings))); err != nil {
		t.Fatal(err)
	}
	for _, change := range []Object{{"url": "http://service.test"}, {"url": "https://127.0.0.1"}, {"url": "https://user:secret@service.test"}, {"url": "https://service.test/?token=x"}, {"url": "https://-bad.test"}, {"url": "https://service.test:0"}, {"resolver": "dns.test"}, {"resolver": "0.0.0.0"}, {"resolver": "224.0.0.1"}, {"record_type": "TXT"}, {"expected_http_status": "0200"}, {"certificate_warning_days": "0"}, {"tls_trust": "skip_verify"}, {"exec": "bad"}} {
		bad := Clone(settings)
		for key, value := range change {
			bad[key] = value
		}
		if _, err := collectorSettings("probe_service", string(Marshal(bad))); err == nil {
			t.Fatal("unsafe settings accepted", change)
		}
	}
	f, source, _, _ := serviceProbeFixture(t)
	definition := monitoringProfile(source, "collector_config")
	config := renderTelegraf("https://noc.test", source, definition, false)
	for _, want := range []string{"[[inputs.dns_query]]", "[[inputs.net_response]]", "[[inputs.x509_cert]]", "[[inputs.http_response]]", "exclude_root_certs = true", "insecure_skip_verify = false", "follow_redirects = false", "omit_hostname = true", "response_body_max_size = \"64KiB\"", "response_status_code = 200", "servers = [\"10.0.0.53\"]"} {
		if !strings.Contains(config, want) {
			t.Fatal("config missing", want)
		}
	}
	if strings.Contains(config, "verification_error") || strings.Contains(config, "response_body_field") {
		t.Fatal("payload export enabled")
	}
	var asset Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(context.Background(), "assets", f.asset); return nil })
	if len(profileChecks(monitoringProfile(asset, "monitoring_profile"))) != 6 {
		t.Fatal("stage coverage not approved", asset)
	}
	before := collectorDomainSnapshot(t, f)
	serviceProbeSnapshot(t, f)
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("read-only diagnosis changed operational state")
	}
}

func TestServiceProbeRetainsStageEvidenceAndReplayDoesNotRefresh(t *testing.T) {
	f, source, token, now := serviceProbeFixture(t)
	definition := monitoringProfile(source, "collector_config")
	initial := serviceProbeSnapshot(t, f)
	for _, stage := range serviceProbeStages {
		if Str(probeStage(initial, stage), "outcome") != "unavailable" {
			t.Fatal("unobserved probe presented as success", initial)
		}
	}
	batch := serviceProbeBatch(definition, *now)
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	snapshot := serviceProbeSnapshot(t, f)
	want := map[string]string{"dns": "noerror", "tcp": "connected", "tls": "verified", "http": "expected_status"}
	for stage, outcome := range want {
		item := probeStage(snapshot, stage)
		if Str(item, "outcome") != outcome || Str(item, "coverage_state") != "current" || Str(item, "receipt_id") == "" {
			t.Fatal("stage evidence missing", item)
		}
	}
	*now = now.Add(20 * time.Second)
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	replayed := serviceProbeSnapshot(t, f)
	if string(Marshal(snapshot["stages"])) != string(Marshal(replayed["stages"])) {
		t.Fatal("replay refreshed original stage evidence", snapshot, replayed)
	}
	history := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+f.asset+"/coverage-history?check_key=telegraf:probe:dns", nil, 0, true)
	if history.Code != 200 || len(objectRows(decodeObject(t, history), "items")) != 1 || !strings.Contains(history.Body.String(), "sample_sha256") {
		t.Fatal("original diagnostic history lost or duplicated", history.Body.String())
	}
	*now = now.Add(181 * time.Second)
	for _, item := range objectRows(serviceProbeSnapshot(t, f), "stages") {
		if Str(item, "outcome") != "unavailable" || monitoringProfile(item, "evidence") == nil {
			t.Fatal("stale probe implied health or lost historical evidence", item)
		}
	}
}

func TestServiceProbeRejectsWrongTargetsAndInvalidEvidenceBeforeStoreWrite(t *testing.T) {
	f, source, token, now := serviceProbeFixture(t)
	definition := monitoringProfile(source, "collector_config")
	for _, mutate := range []func(*TelegrafBatch){
		func(b *TelegrafBatch) { b.Metrics[0].Tags["server"] = "10.0.0.54" },
		func(b *TelegrafBatch) { b.Metrics[0].Tags["domain"] = "other.test" },
		func(b *TelegrafBatch) { b.Metrics[0].Tags["host"] = "extra" },
		func(b *TelegrafBatch) { b.Metrics[0].Fields["rcode_value"] = json.RawMessage("-1") },
		func(b *TelegrafBatch) { b.Metrics[0].Fields["result_code"] = json.RawMessage("true") },
		func(b *TelegrafBatch) { b.Metrics[0].Fields["result_code"] = json.RawMessage("0.5") },
		func(b *TelegrafBatch) { b.Metrics[1].Fields["result_code"] = json.RawMessage("3") },
		func(b *TelegrafBatch) { b.Metrics[2].Fields["verification_error"] = json.RawMessage(`"private error"`) },
		func(b *TelegrafBatch) { delete(b.Metrics[2].Fields, "expiry") },
		func(b *TelegrafBatch) { b.Metrics[3].Fields["http_response_code"] = json.RawMessage("503") },
		func(b *TelegrafBatch) { b.Metrics[3].Tags["server"] = "https://other.test/health" },
	} {
		batch := serviceProbeBatch(definition, *now)
		mutate(&batch)
		before := collectorDomainSnapshot(t, f)
		if r := f.sendTelegraf(token, batch); r.Code != 400 {
			t.Fatal("invalid probe accepted", r.Code, r.Body.String())
		}
		if f.s.Telemetry.(*testTelemetryStore).Writes != 0 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal("rejected evidence changed state or store")
		}
	}
}

func TestServiceProbeFailuresMissingTLSAndCommitRollback(t *testing.T) {
	f, source, token, now := serviceProbeFixture(t)
	batch := serviceProbeBatch(monitoringProfile(source, "collector_config"), *now)
	batch.Metrics[0].Fields["result_code"] = json.RawMessage("2")
	batch.Metrics[0].Fields["rcode_value"] = json.RawMessage("2")
	batch.Metrics[1].Fields["result_code"] = json.RawMessage("1")
	batch.Metrics[3].Fields["result_code"] = json.RawMessage("6")
	batch.Metrics[3].Fields["http_response_code"] = json.RawMessage("503")
	batch.Metrics[3].Fields["response_status_code_match"] = json.RawMessage("0")
	batch.Metrics = append(batch.Metrics[:2], batch.Metrics[3:]...) // No certificate was obtained.
	store := f.s.Telemetry.(*testTelemetryStore)
	store.Fail = true
	if r := f.sendTelegraf(token, batch); r.Code != 503 {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, stage := range serviceProbeStages {
		if Str(probeStage(serviceProbeSnapshot(t, f), stage), "outcome") != "unavailable" {
			t.Fatal("failed store write published evidence")
		}
	}
	store.Fail = false
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	snapshot := serviceProbeSnapshot(t, f)
	if Str(probeStage(snapshot, "dns"), "outcome") != "dns_response_error" || !strings.Contains(Str(probeStage(snapshot, "dns"), "summary"), "SERVFAIL") || Str(probeStage(snapshot, "tcp"), "outcome") != "timeout" || Str(probeStage(snapshot, "http"), "outcome") != "unexpected_status" || Str(probeStage(snapshot, "tls"), "outcome") != "unavailable" {
		t.Fatal("failure categories collapsed", snapshot)
	}
	*now = now.Add(time.Second)
	conflict := serviceProbeBatch(monitoringProfile(source, "collector_config"), *now)
	if r := f.sendTelegraf(token, conflict); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	previous := serviceProbeSnapshot(t, f)
	conflict.Metrics[3].Fields["response_time"] = json.RawMessage("0.2")
	if r := f.sendTelegraf(token, conflict); r.Code != 409 {
		t.Fatal("same-clock changed observation accepted", r.Code, r.Body.String())
	}
	if string(Marshal(previous["stages"])) != string(Marshal(serviceProbeSnapshot(t, f)["stages"])) {
		t.Fatal("rejected conflict partially committed stage evidence")
	}
}

func TestServiceProbeScopeCorruptionAndConfigurationReplacement(t *testing.T) {
	f, source, token, now := serviceProbeFixture(t)
	if r := f.sendTelegraf(token, serviceProbeBatch(monitoringProfile(source, "collector_config"), *now)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/diagnostics"
	if f.do("GET", path+"?url=https://other.test", nil, 0, true).Code != 400 {
		t.Fatal("arbitrary diagnostic target accepted")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	if f.do("GET", path, nil, 0, true).Code != 404 {
		t.Fatal("cross-site diagnostic evidence exposed")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = nil
	f.auth.mu.Unlock()
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		sample := tx.mem.CheckObservations[CoreWorkspace+":"+f.asset][serviceProbeCheck("dns")]
		probe := monitoringProfile(sample, "diagnostic")
		monitoringProfile(probe, "fields")["result_code"] = float64(2)
		return nil
	})
	if Str(probeStage(serviceProbeSnapshot(t, f), "dns"), "coverage_state") != "evidence_unverified" {
		t.Fatal("corrupted evidence remained trusted")
	}
	*now = now.Add(time.Second)
	source = conditionSource(t, f)
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "probe_service", "asset_id": f.asset, "settings_json": string(Marshal(serviceProbeSettings())), "max_age_seconds": "180", "reason": "Independently reviewed revision"})
	approveTelegraf(t, f, source)
	for _, stage := range serviceProbeStages {
		if Str(probeStage(serviceProbeSnapshot(t, f), stage), "outcome") != "unavailable" {
			t.Fatal("old evidence became current after replacement")
		}
	}
}

func TestServiceProbeNumericAlertCarriesDiagnosisIntoIncident(t *testing.T) {
	f, source, token, now := serviceProbeFixture(t)
	settings := serviceProbeSettings()
	rule := MetricConditionRule{Key: "dns_response", Name: "Selected resolver response error", Measurement: "dns_query", Field: "rcode_value", IdentityTags: map[string]string{"server": Str(settings, "resolver"), "domain": "service.test", "record_type": "A"}, Unit: "code", Direction: "above", FireThreshold: 1, ClearThreshold: 0, FireSeconds: 0, RecoverySeconds: 0, MaxAgeSeconds: 180, Severity: "warning"}
	source = conditionAction(t, f, source, "condition-propose", conditionProposal(source, rule))
	restore := f.asUser(t, f.coverage(t))
	source = conditionAction(t, f, source, "condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")})
	restore()
	batch := serviceProbeBatch(monitoringProfile(source, "collector_config"), *now)
	batch.Metrics[0].Fields["result_code"] = json.RawMessage("2")
	batch.Metrics[0].Fields["rcode_value"] = json.RawMessage("2")
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "firing" {
		t.Fatal("approved DNS rule did not fire", alerts)
	}
	alert := alerts[0]
	base := "/api/v1/workspaces/" + CoreWorkspace
	r := f.do("GET", base+"/alerts/"+Str(alert, "id")+"/response", nil, 0, true)
	if r.Code != 200 || len(objectRows(decodeObject(t, r), "service_diagnostics")) != 1 {
		t.Fatal("alert diagnosis absent", r.Body.String())
	}
	r = f.do("POST", base+"/incidents", Object{"summary": "Resolver investigation", "priority": "P2", "alert_id": Str(alert, "id")}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	incident := decodeObject(t, r)
	r = f.do("GET", base+"/incidents/"+Str(incident, "id")+"/response", nil, 0, true)
	if r.Code != 200 || len(objectRows(decodeObject(t, r), "service_diagnostics")) != 1 || !strings.Contains(r.Body.String(), "SERVFAIL") {
		t.Fatal("incident diagnosis absent", r.Body.String())
	}
}

func TestServiceProbeCertificateOutcomesUseValidityAndCurrentTime(t *testing.T) {
	now := time.Now().UTC()
	for _, test := range []struct {
		code, start, end int64
		want             string
	}{{0, now.Add(-time.Hour).Unix(), now.Add(-time.Second).Unix(), "expired"}, {1, now.Add(time.Hour).Unix(), now.Add(90 * 24 * time.Hour).Unix(), "not_yet_valid"}, {1, now.Add(-time.Hour).Unix(), now.Add(90 * 24 * time.Hour).Unix(), "verification_failed"}, {0, now.Add(-time.Hour).Unix(), now.Add(time.Hour).Unix(), "expiring"}, {0, now.Add(-time.Hour).Unix(), now.Add(90 * 24 * time.Hour).Unix(), "verified"}} {
		outcome, _ := probeOutcome("tls", Object{"verification_code": test.code, "startdate": test.start, "enddate": test.end}, serviceProbeSettings(), now, now)
		if outcome != test.want {
			t.Fatal(fmt.Sprint(test), outcome)
		}
	}
}
