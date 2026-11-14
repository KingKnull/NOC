package platform

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func flowSettings() Object {
	return Object{"listen_ip": "127.0.0.1", "port": "2055", "exporter_ip": "127.0.0.1", "observation_domain_id": "42", "template_id": "256", "sampling_status": "unknown"}
}
func flowFixture(t *testing.T) (*fixture, Object, string, *time.Time) {
	t.Helper()
	f, source, token := telegrafFixture(t)
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "flow_ipfix", "asset_id": f.asset, "settings_json": string(Marshal(flowSettings())), "max_age_seconds": "180", "reason": "Isolated native IPFIX profile"})
	source = approveTelegraf(t, f, source)
	now := time.Now().UTC().Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	return f, source, token, &now
}
func flowMetric(definition Object, now time.Time, id uint64, bytes uint64) TelegrafMetric {
	fields := Object{"src": "10.0.0.5", "dst": "10.0.0.10", "src_port": 50100, "dst_port": 443, "protocol": "tcp", "in_bytes": bytes, "in_packets": 2, "flow_start_ms": now.Add(-10 * time.Second).UnixMilli(), "flow_end_ms": now.UnixMilli(), "flow_id": id, "observation_domain_id": 42, "template_id": 256, "in_snmp": 1, "out_snmp": 2}
	raw := map[string]json.RawMessage{}
	for k, v := range fields {
		raw[k] = Marshal(v)
	}
	return TelegrafMetric{Name: "netflow", Tags: map[string]string{"source": "127.0.0.1", "version": "IPFIX", "noc_config_revision": Str(definition, "definition_hash")}, Fields: raw, Timestamp: now.UnixNano()}
}
func sendFlow(f *fixture, token string, metrics ...TelegrafMetric) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/flows", strings.NewReader(string(Marshal(TelegrafBatch{Metrics: metrics}))))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func flowQuery(t *testing.T, f *fixture, query string) Object {
	t.Helper()
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/flows"+query, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func TestFlowExactCountersOriginalReceiptsAndScopedTopTalkers(t *testing.T) {
	f, source, token, now := flowFixture(t)
	def := monitoringProfile(source, "collector_config")
	a := flowMetric(def, *now, 1, 9007199254740993)
	b := flowMetric(def, *now, 2, 7)
	b.Fields["src"] = Marshal("2001:db8::5")
	b.Fields["dst"] = Marshal("2001:db8::10")
	if r := sendFlow(f, token, a, b); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	snapshot := flowQuery(t, f, "")
	if Str(snapshot, "bytes") != "9007199254741000" || Num(snapshot, "records") != 2 || Str(objectRows(snapshot, "top_talkers")[0], "key") != "10.0.0.5" {
		t.Fatal("counter rounding or ranking error", snapshot)
	}
	*now = now.Add(20 * time.Second)
	a.Timestamp = now.UnixNano()
	b.Timestamp = now.UnixNano()
	if r := sendFlow(f, token, a, b); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	again := flowQuery(t, f, "")
	if string(Marshal(snapshot["items"])) != string(Marshal(again["items"])) {
		t.Fatal("redecoded/retried flow refreshed original evidence")
	}
	if Num(flowQuery(t, f, "?src=2001:db8::5&dst_port=443&interface=1&group=conversation"), "records") != 1 {
		t.Fatal("scoped exact filter mismatch")
	}
	if Num(flowQuery(t, f, "?interface=999"), "records") != 0 {
		t.Fatal("interface filter ignored")
	}
	*now = now.Add(181 * time.Second)
	if Str(flowQuery(t, f, ""), "visibility") != "stale_records" {
		t.Fatal("stale export implied current traffic")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	if r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/flows", nil, 0, true); r.Code != 404 {
		t.Fatal("foreign site flow exposed", r.Code)
	}
}
func TestFlowMalformedIdentityConflictAndRetentionBudget(t *testing.T) {
	f, source, token, now := flowFixture(t)
	def := monitoringProfile(source, "collector_config")
	for _, mutate := range []func(*TelegrafMetric){func(m *TelegrafMetric) { m.Tags["source"] = "10.0.0.99" }, func(m *TelegrafMetric) { m.Tags["version"] = "NetFlowV9" }, func(m *TelegrafMetric) { m.Fields["in_bytes"] = json.RawMessage("1.5") }, func(m *TelegrafMetric) { m.Fields["in_bytes"] = json.RawMessage("18446744073709551616") }, func(m *TelegrafMetric) { m.Fields["observation_domain_id"] = Marshal(43) }, func(m *TelegrafMetric) { delete(m.Fields, "flow_id") }, func(m *TelegrafMetric) { m.Fields["in_total_bytes"] = Marshal(10) }} {
		m := flowMetric(def, *now, 1, 100)
		mutate(&m)
		if r := sendFlow(f, token, m); r.Code != 400 {
			t.Fatal("malformed flow accepted", r.Code, r.Body.String())
		}
		if Num(flowQuery(t, f, ""), "records") != 0 {
			t.Fatal("invalid flow changed evidence")
		}
	}
	a := flowMetric(def, *now, 1, 100)
	if r := sendFlow(f, token, a); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	before := flowQuery(t, f, "")
	conflict := flowMetric(def, *now, 1, 200)
	newRecord := flowMetric(def, *now, 2, 5)
	if r := sendFlow(f, token, newRecord, conflict); r.Code != 412 {
		t.Fatal("same identity changed content accepted", r.Code)
	}
	if string(Marshal(before["items"])) != string(Marshal(flowQuery(t, f, "")["items"])) {
		t.Fatal("failed batch partially committed")
	}
	for _, query := range []string{"?q=arbitrary", "?window=1h&window=6h", "?dst_port=0443", "?src=example.test", "?group=unknown"} {
		if r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/flows"+query, nil, 0, true); r.Code != 400 {
			t.Fatal("unsafe flow query accepted", query, r.Code)
		}
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 2; i <= flowRecordLimit; i++ {
			row := Clone(objectRows(before, "items")[0])
			row["record_key"] = HashToken(string(Marshal(i)))
			if err := tx.insertFlow(context.Background(), row); err != nil {
				return err
			}
		}
		return nil
	})
	if r := sendFlow(f, token, flowMetric(def, *now, 5001, 1)); r.Code != 422 {
		t.Fatal("retained flow budget bypassed", r.Code)
	}
}
func TestFlowSettingsRenderAndRetainedCorruption(t *testing.T) {
	settings := flowSettings()
	if validateFlowSettings(settings) != nil {
		t.Fatal("valid profile rejected")
	}
	for _, change := range []Object{{"listen_ip": "0.0.0.0"}, {"exporter_ip": "example.test"}, {"port": "053"}, {"template_id": "255"}, {"observation_domain_id": "-1"}, {"sampling_status": "scale_all"}} {
		bad := Clone(settings)
		for k, v := range change {
			bad[k] = v
		}
		if validateFlowSettings(bad) == nil {
			t.Fatal("unsafe settings accepted", change)
		}
	}
	f, source, token, now := flowFixture(t)
	def := monitoringProfile(source, "collector_config")
	config := renderTelegraf("https://noc.test", source, def, false)
	for _, part := range []string{"[[inputs.netflow]]", "protocol = \"ipfix\"", "namepass = [\"netflow\"]", "/flows", "namepass = [\"internal_*\"]", "omit_hostname = true"} {
		if !strings.Contains(config, part) {
			t.Fatal("native flow route missing", part)
		}
	}
	if r := sendFlow(f, token, flowMetric(def, *now, 1, 5)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, row := range tx.mem.Rows[CoreWorkspace]["flow_records"] {
			row["in_bytes"] = "999"
		}
		return nil
	})
	if r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/flows", nil, 0, true); r.Code != 412 {
		t.Fatal("corrupt retained flow presented as measured traffic", r.Code)
	}
}

func TestFlowBatchBoundsAndApprovedRevisionFence(t *testing.T) {
	f, source, token, now := flowFixture(t)
	definition := monitoringProfile(source, "collector_config")
	metrics := make([]TelegrafMetric, 101)
	for i := range metrics {
		metrics[i] = flowMetric(definition, *now, uint64(i+1), 1)
	}
	for _, batch := range [][]TelegrafMetric{nil, metrics} {
		if response := sendFlow(f, token, batch...); response.Code != 400 {
			t.Fatal("flow batch count bypassed", response.Code)
		}
		if Num(flowQuery(t, f, ""), "retained_records") != 0 {
			t.Fatal("rejected batch changed retained evidence")
		}
	}
	original := flowMetric(definition, *now, 1, 7)
	if response := sendFlow(f, token, original); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	source = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "flow_ipfix", "asset_id": f.asset, "settings_json": string(Marshal(flowSettings())), "max_age_seconds": "180", "reason": "Independently reviewed replacement flow revision"})
	source = approveTelegraf(t, f, source)
	view := flowQuery(t, f, "")
	if Num(view, "records") != 0 || Num(view, "retained_records") != 1 || Str(view, "visibility") != "not_observed" {
		t.Fatal("old revision implied current flow evidence", view)
	}
	if response := sendFlow(f, token, original); response.Code != 400 {
		t.Fatal("old revision replay accepted", response.Code)
	}
	*now = now.Add(time.Second)
	if response := sendFlow(f, token, flowMetric(monitoringProfile(source, "collector_config"), *now, 1, 7)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if view := flowQuery(t, f, ""); Num(view, "records") != 1 || Num(view, "retained_records") != 2 {
		t.Fatal("revision retention/query boundary failed", view)
	}
}
