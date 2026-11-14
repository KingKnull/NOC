package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func capacityHTTPFixture(t *testing.T) (*fixture, Object, string, *time.Time) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	return f, source, token, &now
}
func capacityPath(f *fixture) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/admission-capacity"
}
func capacityHTTPResult(t *testing.T, f *fixture) Object {
	t.Helper()
	source := conditionSource(t, f)
	response := f.do("GET", capacityPath(f), nil, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}

func TestTelemetryCapacitySnapshotProjectsWithoutChangingAnyRecords(t *testing.T) {
	f, source, token, now := capacityHTTPFixture(t)
	before := collectorDomainSnapshot(t, f)
	empty := capacityHTTPResult(t, f)
	own := monitoringProfile(empty, "collector")
	if Str(own, "bucket_status") != "unreserved" || Num(own, "active_attempted_series") != 0 || own["last_reservation_at"] != nil || Num(own, "available_sample_tokens") != f.s.TelemetryCapacity.Collector.SampleBurst*telemetryTokenUnit || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(empty)
	}
	batch := telegrafPayload(monitoringProfile(source, "collector_config"), *now, true)
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	before = collectorDomainSnapshot(t, f)
	*now = now.Add(time.Millisecond)
	report := capacityHTTPResult(t, f)
	own = monitoringProfile(report, "collector")
	wire := len(Marshal(batch))
	limits := f.s.TelemetryCapacity.Collector
	if Num(own, "available_sample_tokens") != (limits.SampleBurst-2)*telemetryTokenUnit+500000 || Num(own, "available_byte_tokens") != min(limits.ByteBurst*telemetryTokenUnit, (limits.ByteBurst-int64(wire))*telemetryTokenUnit+1048576000) || Num(own, "active_attempted_series") != 2 || Str(own, "bucket_status") != "current" || report["operational_changes"] != false || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(report)
	}
	if path := os.Getenv("NOC_TELEMETRY_CAPACITY_FIXTURE"); path != "" {
		def := monitoringProfile(source, "collector_config")
		fixture := Object{"scope": "Actual httptest/MemoryStore endpoint; configured-budget evidence, not installed capacity", "connector": Object{"id": f.connector, "version": report["connector_version"], "site": source["site"], "collector_config": Object{"asset_id": def["asset_id"], "source_asset_id": def["source_asset_id"], "definition_hash": def["definition_hash"]}}, "response": report}
		if err := os.WriteFile(path, Marshal(fixture), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, scope := range []string{"workspace", "collector:" + f.connector} {
		key := CoreWorkspace + ":" + scope
		saved := f.store.mem.TelemetryBuckets[key]
		delete(f.store.mem.TelemetryBuckets, key)
		missing := collectorDomainSnapshot(t, f)
		snapshot := capacityHTTPResult(t, f)
		if Str(snapshot, "retained_state_status") != "invalid_retained_state" || !bytes.Equal(missing, collectorDomainSnapshot(t, f)) {
			t.Fatal("missing quota state projected new full burst", snapshot)
		}
		f.store.mem.TelemetryBuckets[key] = saved
	}
	*now = now.Add(-time.Hour)
	rollback := capacityHTTPResult(t, f)
	own = monitoringProfile(rollback, "collector")
	if Str(own, "bucket_status") != "clock_rollback" || Num(own, "available_sample_tokens") != (limits.SampleBurst-2)*telemetryTokenUnit || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(rollback)
	}
	*now = now.Add(time.Duration(f.s.TelemetryCapacity.SeriesRetentionSeconds+7200) * time.Second)
	expired := capacityHTTPResult(t, f)
	if Num(monitoringProfile(expired, "collector"), "active_attempted_series") != 0 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("read extended/deleted series", expired)
	}
}

func TestTelemetryCapacitySnapshotRestrictsWorkspaceAggregatesAndRechecksAuthority(t *testing.T) {
	f, source, token, now := capacityHTTPFixture(t)
	if r := f.sendTelegraf(token, telegrafPayload(monitoringProfile(source, "collector_config"), *now, true)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.store.mu.Lock()
	other := ID()
	f.store.mem.TelemetrySeries[CoreWorkspace+":"+other+":"+HashToken("hidden")] = telemetrySeriesEntry{CoreWorkspace, other, *now}
	f.store.mu.Unlock()
	setMember := func(role string, sites []string) {
		f.auth.mu.Lock()
		defer f.auth.mu.Unlock()
		members := f.auth.Memberships[f.user.ID]
		for i := range members {
			if members[i].ID == CoreWorkspace {
				members[i].Role = role
				members[i].Sites = sites
			}
		}
		f.auth.Memberships[f.user.ID] = members
	}
	before := collectorDomainSnapshot(t, f)
	setMember("engineer", []string{Str(source, "site")})
	report := capacityHTTPResult(t, f)
	if report["workspace"] != nil || Str(report, "workspace_visibility") != "restricted" || Num(monitoringProfile(report, "collector"), "active_attempted_series") != 2 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(report)
	}
	setMember("engineer", nil)
	whole := capacityHTTPResult(t, f)
	if Num(monitoringProfile(whole, "workspace"), "active_attempted_series") != 3 {
		t.Fatal(whole)
	}
	setMember("engineer", []string{"unavailable-site"})
	if r := f.do("GET", capacityPath(f), nil, Num(conditionSource(t, f), "version"), true); r.Code != 404 {
		t.Fatal(r.Code, r.Body.String())
	}
	setMember("operator", nil)
	if r := f.do("GET", capacityPath(f), nil, Num(conditionSource(t, f), "version"), true); r.Code != 403 {
		t.Fatal(r.Code, r.Body.String())
	}
	setMember("engineer", nil)
	// Scope was checked before Store.With reads its clock; mutate live membership
	// there to prove the transactional recheck does not reuse earlier authority.
	changed := false
	f.store.Clock = func() time.Time {
		if !changed {
			changed = true
			setMember("operator", nil)
		}
		return *now
	}
	currentVersion := Num(source, "version") + 1 // one successful ingress metadata commit
	if r := f.do("GET", capacityPath(f), nil, currentVersion, true); r.Code != 404 {
		t.Fatal(r.Code, r.Body.String())
	}
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("authority rejection wrote records")
	}
}

func TestTelemetryCapacitySnapshotDisclosesMismatchAndCorruptStateWithoutReset(t *testing.T) {
	f, _, _, now := capacityHTTPFixture(t)
	p := f.s.TelemetryCapacity
	key := CoreWorkspace + ":collector:" + f.connector
	f.store.mem.TelemetryBuckets = map[string]telemetryBucket{key: {HashToken("retained other profile"), 0, 0, *now}, CoreWorkspace + ":workspace": {p.hash(), p.Workspace.SampleBurst * telemetryTokenUnit, p.Workspace.ByteBurst * telemetryTokenUnit, *now}}
	before := collectorDomainSnapshot(t, f)
	report := capacityHTTPResult(t, f)
	own := monitoringProfile(report, "collector")
	if Str(report, "retained_state_status") != "policy_mismatch" || own["available_sample_tokens"] != nil || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(report)
	}
	f.store.mem.TelemetryBuckets[key] = telemetryBucket{p.hash(), -1, 0, *now}
	before = collectorDomainSnapshot(t, f)
	report = capacityHTTPResult(t, f)
	if Str(report, "retained_state_status") != "invalid_retained_state" || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(report)
	}
	f.store.mem.TelemetryBuckets = nil
	f.store.mem.TelemetrySeries = map[string]telemetrySeriesEntry{CoreWorkspace + ":" + f.connector + ":" + HashToken("bad"): {CoreWorkspace, f.connector, time.Time{}}}
	before = collectorDomainSnapshot(t, f)
	report = capacityHTTPResult(t, f)
	own = monitoringProfile(report, "collector")
	if own["active_attempted_series"] != nil || Str(own, "series_status") != "invalid_retained_state" || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(report)
	}
}

func TestTelemetryCapacityHTTPPreservesCostsAcrossStoreFailureAndReplay(t *testing.T) {
	f, source, token, now := capacityHTTPFixture(t)
	batch := telegrafPayload(monitoringProfile(source, "collector_config"), *now, true)
	store := f.s.Telemetry.(*testTelemetryStore)
	store.Fail = true
	wire := len(Marshal(batch))
	limits := f.s.TelemetryCapacity.Collector
	for i := int64(1); i <= 2; i++ {
		r := f.sendTelegraf(token, batch)
		if r.Code != 503 {
			t.Fatal(r.Code, r.Body.String())
		}
		b := f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector]
		if b.Samples != (limits.SampleBurst-2*i)*telemetryTokenUnit || b.Bytes != (limits.ByteBurst-int64(wire)*i)*telemetryTokenUnit || len(f.store.mem.TelemetrySeries) != 2 || store.Writes != int(i) {
			t.Fatal("failed attempt refunded/lost costs", b)
		}
		if current := conditionSource(t, f); Str(current, "last_sample_at") != "" {
			t.Fatal("failure published coverage", current)
		}
	}
	store.Fail = false
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	b := f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector]
	if b.Samples != (limits.SampleBurst-8)*telemetryTokenUnit || len(f.store.mem.TelemetrySeries) != 2 {
		t.Fatal("replay free or inflated registry", b)
	}
	b.Samples = 0
	f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector] = b
	before := collectorDomainSnapshot(t, f)
	writes := store.Writes
	r := f.sendTelegraf(token, batch)
	if r.Code != 429 || r.Header().Get("Retry-After") == "" || !strings.Contains(r.Body.String(), "collector_sample_rate") || store.Writes != writes || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(r.Code, r.Body.String())
	}
	b.Policy = HashToken("different")
	f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector] = b
	before = collectorDomainSnapshot(t, f)
	r = f.sendTelegraf(token, batch)
	if r.Code != 503 || !strings.Contains(r.Body.String(), "telemetry_capacity_policy") || store.Writes != writes || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(r.Code, r.Body.String())
	}
}

func TestTelemetryCapacityHTTPFullEnvelopeAndPermanentlyImpossibleBatch(t *testing.T) {
	f, source, token, now := capacityHTTPFixture(t)
	batch := TelegrafBatch{}
	for i := 0; i < 16; i++ {
		fields := map[string]json.RawMessage{}
		for j := 0; j < 125; j++ {
			fields[fmt.Sprintf("field_%03d", j)] = json.RawMessage("1")
		}
		batch.Metrics = append(batch.Metrics, TelegrafMetric{Name: "cpu", Tags: map[string]string{"noc_config_revision": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "host": fmt.Sprint(i)}, Fields: fields, Timestamp: now.UnixNano()})
	}
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if f.s.Telemetry.(*testTelemetryStore).Writes != 1 || len(f.store.mem.TelemetrySeries) != 2000 {
		t.Fatal("full ingress envelope not reserved")
	}
	// New policy intentionally differs from no retained buckets; impossible costs
	// must remain preserved and explicit instead of an endless Retry-After.
	f.store.mem.TelemetryBuckets = nil
	f.store.mem.TelemetrySeries = nil
	f.s.TelemetryCapacity.Collector.SampleBurst = 1000
	before := collectorDomainSnapshot(t, f)
	r := f.sendTelegraf(token, batch)
	if r.Code != 422 || r.Header().Get("Retry-After") != "" || !strings.Contains(r.Body.String(), "telemetry_batch_capacity") || f.s.Telemetry.(*testTelemetryStore).Writes != 1 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(r.Code, r.Body.String())
	}
	for name, version := range map[string]int64{"missing": 0, "obsolete": Num(conditionSource(t, f), "version") - 1} {
		t.Run(name, func(t *testing.T) {
			r := f.do("GET", capacityPath(f), nil, version, true)
			expected := 412
			if version == 0 {
				expected = 428
			}
			if r.Code != expected {
				t.Fatal(r.Code, r.Body.String())
			}
		})
	}
	if r := f.do("GET", capacityPath(f)+"?reset=true", nil, Num(conditionSource(t, f), "version"), true); r.Code != 400 {
		t.Fatal(r.Code)
	}
	if r := f.do("GET", capacityPath(f), nil, Num(conditionSource(t, f), "version"), false); r.Code != 401 {
		t.Fatal(r.Code)
	}
	// Recovery guarantees are unchanged by a diagnostic read.
	f.store.mem.RecoveryQuarantined = true
	if r := f.do("GET", capacityPath(f), nil, Num(source, "version"), true); r.Code != 503 {
		t.Fatal(r.Code, r.Body.String())
	}
}
