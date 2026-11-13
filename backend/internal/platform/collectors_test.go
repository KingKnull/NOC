package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type testTelemetryStore struct {
	Samples   []TelemetrySample
	Writes    int
	Fail      bool
	Selector  string
	Response  json.RawMessage
	QueryHook func()
	WriteHook func()
}

func (store *testTelemetryStore) Write(_ context.Context, samples []TelemetrySample) error {
	store.Writes++
	if store.Fail {
		return fmt.Errorf("store unavailable")
	}
	store.Samples = append(store.Samples, samples...)
	if store.WriteHook != nil {
		store.WriteHook()
	}
	return nil
}
func (store *testTelemetryStore) Query(_ context.Context, selector string, _, _ time.Time, _ int) (json.RawMessage, error) {
	store.Selector = selector
	if store.QueryHook != nil {
		store.QueryHook()
	}
	if store.Response != nil {
		return store.Response, nil
	}
	return json.RawMessage(`{"status":"success","data":{"resultType":"matrix","result":[]}}`), nil
}

func telegrafFixture(t *testing.T) (*fixture, Object, string) {
	t.Helper()
	f := newFixture(t)
	f.monitoringAsset(t)
	var connector Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		connector, err = tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		connector["kind"] = "telegraf"
		connector["state"] = "awaiting_approval"
		connector["last_seen"] = ""
		return tx.Put(context.Background(), "connectors", connector, Num(connector, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	token := Token()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	return f, connector, token
}
func proposeTelegraf(t *testing.T, f *fixture, connector Object) Object {
	t.Helper()
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-propose", Object{"template": "host_linux", "asset_id": f.asset, "settings_json": "{}", "max_age_seconds": "180", "reason": "Approve this monitored Linux host and heartbeat policy"}, Num(connector, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func approveTelegraf(t *testing.T, f *fixture, connector Object) Object {
	t.Helper()
	other := f.coverage(t)
	restore := f.asUser(t, other)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-approve", Object{}, Num(connector, "version"), true)
	restore()
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func telegrafPayload(config Object, at time.Time, internal bool) TelegrafBatch {
	metrics := []TelegrafMetric{{Name: "cpu", Tags: map[string]string{"noc_config_revision": Str(config, "definition_hash"), "host": "approved-host", "cpu": "cpu-total"}, Fields: map[string]json.RawMessage{"usage_idle": json.RawMessage("75.25")}, Timestamp: at.UnixNano()}}
	if internal {
		metrics = append(metrics, TelegrafMetric{Name: "internal_agent", Tags: map[string]string{"noc_config_revision": Str(config, "definition_hash")}, Fields: map[string]json.RawMessage{"metrics_gathered": json.RawMessage("100")}, Timestamp: at.UnixNano()})
	}
	return TelegrafBatch{Metrics: metrics}
}
func (f *fixture) sendTelegraf(token string, body any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	request := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/telegraf", bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	f.s.ServeHTTP(response, request)
	return response
}

func TestTelegrafEnrollmentApprovalConfigAndCredentialBoundary(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	if response := f.sendTelegraf(token, TelegrafBatch{}); response.Code != 412 {
		t.Fatal("unenrolled ingress allowed", response.Code, response.Body.String())
	}
	connector = proposeTelegraf(t, f, connector)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	if response := f.do("POST", path+"/collector-approve", Object{}, Num(connector, "version"), true); response.Code != 403 {
		t.Fatal("self approval", response.Code, response.Body.String())
	}
	connector = approveTelegraf(t, f, connector)
	if response := f.do("POST", path+"/collector-approve", Object{}, Num(connector, "version")-1, true); response.Code != 412 {
		t.Fatal("stale approval allowed", response.Code)
	}
	response := f.do("GET", path+"/collector-config", nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	body := decodeObject(t, response)
	config := Str(body, "config")
	for _, required := range []string{"[[inputs.internal]]", "[[inputs.cpu]]", "[[inputs.mem]]", "[[inputs.disk]]", "${NOC_INGRESS_TOKEN}", "json_timestamp_units = \"1ns\"", f.connector, Str(monitoringProfile(connector, "collector_config"), "definition_hash")} {
		if !strings.Contains(config, required) {
			t.Fatal("generated config missing", required, config)
		}
	}
	if strings.Contains(config, token) {
		t.Fatal("stored credential exported")
	}
	generic := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/heartbeat", strings.NewReader(`{"source_time":"2026-11-03T00:00:00Z"}`))
	generic.Header.Set("Authorization", "Bearer "+token)
	generic.Header.Set("Content-Type", "application/json")
	denied := httptest.NewRecorder()
	f.s.ServeHTTP(denied, generic)
	if denied.Code != 403 {
		t.Fatal("generic heartbeat could impersonate metric heartbeat", denied.Code)
	}
}

func TestTelegrafSampleStorageOutageReplayAndHeartbeatSilence(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	config := monitoringProfile(connector, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(config, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	store := &testTelemetryStore{Fail: true}
	f.s.Telemetry = store
	batch := telegrafPayload(config, now, true)
	if response := f.sendTelegraf(token, batch); response.Code != 503 {
		t.Fatal(response.Code, response.Body.String())
	}
	page := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/telemetry", nil, 0, true)
	if Str(decodeObject(t, page), "last_seen") != "" {
		t.Fatal("failed store refreshed heartbeat")
	}
	store.Fail = false
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	for _, sample := range store.Samples {
		if sample.Metric["workspace_id"] != CoreWorkspace || sample.Metric["asset_id"] != f.asset || sample.Metric["connector_id"] != f.connector || sample.Metric["site"] != "Tripoli DC" {
			t.Fatal("sample lost authoritative scope", sample)
		}
	}
	f.evaluateAlarms(t)
	now = now.Add(700 * time.Second)
	f.evaluateAlarms(t)
	now = now.Add(61 * time.Second)
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 2 {
		t.Fatal("silent agent/sample stream did not alert", alarms)
	}
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal("retry", response.Code, response.Body.String())
	}
	page = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/telemetry", nil, 0, true)
	if Str(decodeObject(t, page), "heartbeat_status") != "silent" {
		t.Fatal("replayed old heartbeat refreshed agent")
	}
	for _, alarm := range f.nativeAlarms(t) {
		if Str(alarm, "state") != "firing" {
			t.Fatal("old replay recovered alarm")
		}
	}
	// An operational sample stream alone must not recover an absent internal heartbeat.
	if response := f.sendTelegraf(token, telegrafPayload(config, now, false)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	firing := 0
	for _, alarm := range f.nativeAlarms(t) {
		if Str(alarm, "state") == "firing" {
			firing++
			if Str(alarm, "check_key") != "telegraf:heartbeat" {
				t.Fatal(alarm)
			}
		}
	}
	if firing != 1 {
		t.Fatal("samples falsely proved agent liveness", firing)
	}
	now = now.Add(time.Second)
	if response := f.sendTelegraf(token, telegrafPayload(config, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	for _, alarm := range f.nativeAlarms(t) {
		if Str(alarm, "state") != "recovered" {
			t.Fatal("fresh heartbeat failed recovery", alarm)
		}
	}
}

func TestTelegrafRevisionScopeAndStoreQueryBoundaries(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	config := monitoringProfile(connector, "collector_config")
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	batch := telegrafPayload(config, time.Now(), true)
	batch.Metrics[0].Tags["workspace_id"] = LabWorkspace
	if response := f.sendTelegraf(token, batch); response.Code != 400 || store.Writes != 0 {
		t.Fatal("spoofed scope reached store", response.Code)
	}
	delete(batch.Metrics[0].Tags, "workspace_id")
	batch.Metrics[0].Tags["noc_config_revision"] = "old"
	if response := f.sendTelegraf(token, batch); response.Code != 400 || store.Writes != 0 {
		t.Fatal("wrong revision reached store", response.Code)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	response := f.do("GET", path+"/telemetry?metric=telegraf_cpu_usage_idle", nil, 0, true)
	if response.Code != 200 || !strings.Contains(store.Selector, `workspace_id="`+CoreWorkspace+`"`) || !strings.Contains(store.Selector, `asset_id="`+f.asset+`"`) || !strings.Contains(store.Selector, `site="Tripoli DC"`) {
		t.Fatal("unscoped store query", response.Code, store.Selector)
	}
	if response := f.do("GET", path+"/telemetry?metric=up%7B%7D", nil, 0, true); response.Code != 400 {
		t.Fatal("query injection", response.Code)
	}
	other := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[other][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, other)
	for _, suffix := range []string{"/telemetry", "/collector-config"} {
		if response := f.do("GET", path+suffix, nil, 0, true); response.Code != 404 {
			t.Fatal("collector scope leak", suffix, response.Code)
		}
	}
	restore()
	if response := f.sendTelegraf("invalid-token", batch); response.Code != 401 {
		t.Fatal("bad credential", response.Code)
	}
	if response := f.do("POST", path+"/disable", Object{}, Num(connector, "version"), true); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if response := f.sendTelegraf(token, batch); response.Code != 401 {
		t.Fatal("disabled collector wrote samples", response.Code)
	}
}

func TestTelegrafApprovedTemplatesAndUnsafeSettings(t *testing.T) {
	cases := map[string]string{"host_linux": "{}", "vsphere": `{"endpoint":"https://vcenter.local/sdk"}`, "snmp_v3": `{"address":"10.0.0.1","username":"monitor"}`, "probe_http": `{"url":"https://service.local/health"}`, "probe_tcp": `{"address":"10.0.0.2","port":"443"}`}
	for template, text := range cases {
		settings, err := collectorSettings(template, text)
		if err != nil {
			t.Fatal(template, err)
		}
		config := Object{"template": template, "settings": settings, "revision": 1, "definition_hash": "test"}
		output := renderTelegraf("https://noc.local", Object{"id": ID()}, config, false)
		if !strings.Contains(output, "[[inputs.internal]]") || !strings.Contains(output, "tls_ca") {
			t.Fatal(output)
		}
	}
	for _, test := range []struct{ template, text string }{{"exec", "{}"}, {"host_linux", `{"command":"touch /tmp/file"}`}, {"vsphere", `{"endpoint":"http://vcenter.local/sdk"}`}, {"probe_http", `{"url":"https://user:secret@service.local/"}`}, {"probe_http", `{"url":"https://service.local/\n[[inputs.exec]]"}`}, {"probe_tcp", `{"address":"10.0.0.1","port":"0"}`}, {"snmp_v3", `{"address":"0.0.0.0","username":"monitor"}`}} {
		if _, err := collectorSettings(test.template, test.text); err == nil {
			t.Fatal("unsafe template setting accepted", test)
		}
	}
	source := Object{"id": ID()}
	config := Object{"asset_id": ID(), "template": "host_linux", "definition_hash": "approved"}
	now := time.Now()
	invalid := telegrafPayload(config, now.Add(2*time.Minute), true)
	if _, _, _, err := normalizeTelegraf(invalid, CoreWorkspace, source, config, now); err == nil {
		t.Fatal("future sample accepted")
	}
	duplicate := telegrafPayload(config, now, true)
	duplicate.Metrics = append(duplicate.Metrics, duplicate.Metrics[0])
	if _, _, _, err := normalizeTelegraf(duplicate, CoreWorkspace, source, config, now); err == nil {
		t.Fatal("duplicate series accepted")
	}
}

func TestTelegrafTemplatesParseAsTOMLAndKeepDeviceIdentity(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python 3.11+ TOML parser unavailable")
	}
	for template, settings := range map[string]Object{"host_linux": {}, "vsphere": {"endpoint": "https://vcenter.local/sdk"}, "snmp_v3": {"address": "10.0.0.1", "username": "monitor\"quoted"}, "probe_http": {"url": "https://service.local/health"}, "probe_tcp": {"address": "::1", "port": "443"}} {
		config := renderTelegraf("https://noc.local", Object{"id": ID()}, Object{"template": template, "settings": settings, "definition_hash": "approved", "revision": 1}, false)
		command := exec.Command(python, "-c", "import sys,tomllib; c=tomllib.loads(sys.stdin.read()); assert c['outputs']['http'][0]['json_timestamp_units']=='1ns'; assert 'internal' in c['inputs']")
		command.Stdin = strings.NewReader(config)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatal(template, err, string(output))
		}
	}
	config := Object{"template": "host_linux", "asset_id": ID(), "definition_hash": "approved"}
	now := time.Now()
	batch := TelegrafBatch{Metrics: []TelegrafMetric{}}
	for _, device := range []string{"sda", "sdb"} {
		batch.Metrics = append(batch.Metrics, TelegrafMetric{Name: "diskio", Tags: map[string]string{"name": device, "noc_config_revision": "approved"}, Fields: map[string]json.RawMessage{"reads": json.RawMessage("10")}, Timestamp: now.UnixNano()})
	}
	samples, _, _, err := normalizeTelegraf(batch, CoreWorkspace, Object{"id": ID()}, config, now)
	if err != nil || len(samples) != 2 || samples[0].Metric["name"] == samples[1].Metric["name"] {
		t.Fatal("disk identities collapsed", samples, err)
	}
}

func TestTelegrafInternalPluginSeriesKeepIdentity(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	config := monitoringProfile(connector, "collector_config")
	at, _ := time.Parse(time.RFC3339Nano, Str(config, "approved_at"))
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	batch := telegrafPayload(config, at, false)
	for _, series := range []struct{ name, tag, value string }{
		{"internal_gather", "input", "cpu"},
		{"internal_gather", "input", "mem"},
		{"internal_gather", "input", "disk"},
		{"internal_gather", "input", "diskio"},
		{"internal_gather", "input", "net"},
		{"internal_gather", "input", "system"},
		{"internal_gather", "input", "internal"},
		{"internal_write", "output", "http"},
		{"internal_write", "output", "file"},
		{"internal_serializer", "type", "json"},
		{"internal_serializer", "type", "influx"},
	} {
		batch.Metrics = append(batch.Metrics, TelegrafMetric{
			Name: series.name, Timestamp: at.UnixNano(),
			Tags:   map[string]string{"host": "approved-host", "noc_config_revision": Str(config, "definition_hash"), series.tag: series.value},
			Fields: map[string]json.RawMessage{"errors": json.RawMessage("0")},
		})
	}
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal("real internal plugin identities rejected", response.Code, response.Body.String())
	}
	if len(store.Samples) != len(batch.Metrics) {
		t.Fatal("internal series lost", len(store.Samples))
	}
	for _, metric := range batch.Metrics[1:] {
		found := false
		for _, sample := range store.Samples {
			if sample.Metric["__name__"] != "telegraf_"+metric.Name+"_errors" {
				continue
			}
			for _, tag := range []string{"input", "output", "type"} {
				if metric.Tags[tag] != "" && sample.Metric[tag] == metric.Tags[tag] {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("plugin identity dropped", metric.Name, metric.Tags)
		}
	}
	batch.Metrics = append(batch.Metrics, batch.Metrics[1])
	if _, _, _, err := normalizeTelegraf(batch, CoreWorkspace, connector, config, at); err == nil {
		t.Fatal("duplicate plugin series timestamp allowed")
	}
}

func TestTelegrafConfigRevisionFencesOldBatches(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	old := monitoringProfile(connector, "collector_config")
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	proposeTelegraf(t, f, connector)
	if response := f.sendTelegraf(token, telegrafPayload(old, time.Now(), true)); response.Code != 204 {
		t.Fatal("pending change stopped active configuration", response.Code, response.Body.String())
	}
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true)
	connector = approveTelegraf(t, f, decodeObject(t, response))
	current := monitoringProfile(connector, "collector_config")
	if Num(current, "revision") != 2 || Str(current, "definition_hash") == Str(old, "definition_hash") {
		t.Fatal("revision did not change", current)
	}
	writes := store.Writes
	if response := f.sendTelegraf(token, telegrafPayload(old, time.Now(), true)); response.Code != 400 || store.Writes != writes {
		t.Fatal("old approved revision reached store", response.Code)
	}
	if response := f.sendTelegraf(token, telegrafPayload(current, time.Now(), true)); response.Code != 204 {
		t.Fatal("new approved revision rejected", response.Code, response.Body.String())
	}
}

func TestOnlyTelegrafCanBeEnrolledForProduction(t *testing.T) {
	f := newFixture(t)
	f.s.Config.Dev = false
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors"
	response := f.do("POST", path, Object{"name": "Production host collector", "kind": "telegraf", "site": "Tripoli DC"}, 0, true)
	if response.Code != 201 || Str(decodeObject(t, response), "state") != "awaiting_approval" {
		t.Fatal(response.Code, response.Body.String())
	}
	for _, kind := range []string{"removed_source", "lab"} {
		if response := f.do("POST", path, Object{"name": "Unsupported source", "kind": kind, "site": "Tripoli DC"}, 0, true); response.Code != 400 {
			t.Fatal("unsupported production source enrolled", kind, response.Code)
		}
	}
}

type telemetryRoundTrip func(*http.Request) (*http.Response, error)

func (fn telemetryRoundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}
func TestVictoriaMetricsAuthenticationFramingAndFailure(t *testing.T) {
	client, err := NewVictoriaMetrics("https://telemetry.local", "unique-test-password-at-least-24", []string{"telemetry.local"}, false)
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	client.Client.Transport = telemetryRoundTrip(func(request *http.Request) (*http.Response, error) {
		user, password, ok := request.BasicAuth()
		if !ok || user != "noc" || password != client.Password {
			t.Fatal("store authentication missing")
		}
		if request.Method == "POST" {
			writes++
			raw, _ := io.ReadAll(request.Body)
			if !strings.Contains(string(raw), `"timestamps":[1000]`) {
				t.Fatal("wrong import framing", string(raw))
			}
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		if request.URL.Query().Get("query") != "metric{workspace_id=\"test\"}" {
			t.Fatal(request.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"result":[]}}`)), Header: http.Header{}}, nil
	})
	if err := client.Write(context.Background(), []TelemetrySample{{Metric: map[string]string{"__name__": "metric"}, Values: []float64{5}, Timestamps: []int64{1000}}}); err != nil || writes != 1 {
		t.Fatal(err, writes)
	}
	if _, err := client.Query(context.Background(), `metric{workspace_id="test"}`, time.Now().Add(-time.Hour), time.Now(), 60); err != nil {
		t.Fatal(err)
	}
	client.Client.Transport = telemetryRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("secret-store-error"))}, nil
	})
	if err := client.Write(context.Background(), nil); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("store failure falsely succeeded/leaked", err)
	}
	for _, url := range []string{"http://telemetry.local", "https://other.local", "https://user:pass@telemetry.local", "https://telemetry.local/path", "https://telemetry.local?query=up"} {
		if _, err := NewVictoriaMetrics(url, client.Password, []string{"telemetry.local"}, false); err == nil {
			t.Fatal("unsafe store origin accepted", url)
		}
	}
}
