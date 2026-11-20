//go:build linux

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Synthetic collector requests; the two API processes, SQL state, and metric exports are real.
func TestTEL021LiveAPIReplacement(t *testing.T) {
	if os.Getenv("NOC_TEST_TEL021") != "disposable-lab" {
		t.Skip("dedicated loopback PostgreSQL and VictoriaMetrics required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := monitoringLoopOrigin(os.Getenv("NOC_TEST_MONITORING_TELEMETRY_URL"))
	if err != nil {
		t.Fatal(err)
	}
	vm, err := NewVictoriaMetrics(endpoint.String(), os.Getenv("NOC_TEST_MONITORING_TELEMETRY_PASSWORD"), []string{endpoint.Hostname()}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Client.CloseIdleConnections()
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	api, baseURL, _, client := startReplayLabAPI(t, ctx, t.TempDir(), store, vm)
	defer api.stop(false)
	auth := NewAuth(store)
	op, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, ver int64, status int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, baseURL, actor, method, base+path, body, ver, "", status)
	}
	c := call(op, "POST", "/connectors", Object{"name": "TEL-021 lab", "kind": "telegraf", "site": "Replay lab"}, 0, 201)
	id, token := Str(c, "id"), Str(c, "credential_token")
	path := "/connectors/" + id
	asset := call(op, "POST", "/assets", Object{"name": "Controlled replay host", "source_id": "replay-host", "connector_id": id, "site": "Replay lab", "type": "server"}, 0, 201)
	c = call(op, "POST", path+"/collector-propose", Object{"template": "host_linux", "asset_id": asset["id"], "settings_json": "{}", "max_age_seconds": "180", "reason": "Verify delayed evidence across API replacement"}, Num(c, "version"), 200)
	c = call(reviewer, "POST", path+"/collector-approve", Object{}, Num(c, "version"), 200)
	rule := numericRule()
	rule.FireSeconds, rule.RecoverySeconds = 0, 0
	c = call(op, "POST", path+"/condition-propose", conditionProposal(c, rule), Num(c, "version"), 200)
	c = call(reviewer, "POST", path+"/condition-approve", Object{"definition_hash": Str(monitoringProfile(c, "condition_candidate"), "definition_hash")}, Num(c, "version"), 200)
	older := time.Now().UTC()
	time.Sleep(3 * time.Millisecond)
	newest := time.Now().UTC()
	breach, clear := conditionBatch(c, newest, 5), conditionBatch(c, older, 90)
	send := func(raw json.RawMessage) {
		t.Helper()
		monitoringLoopCall(t, ctx, client, baseURL, monitoringLoopActor{}, "POST", "/api/v1/ingest/"+id+"/telegraf", raw, 0, token, 204)
	}
	raw := json.RawMessage(Marshal(breach))
	send(raw)
	state := func() Object {
		return metricState(monitoringProfile(call(op, "GET", path, nil, 0, 200), "condition_states")[rule.Key])
	}
	before := state()
	alertID := Str(before, "alert_id")
	if alertID == "" || Str(before, "phase") != "firing" || Str(before, "last_sample_at") != Stamp(newest) || Str(before, "last_sample_hash") == "" {
		t.Fatal("missing original firing evidence", before)
	}
	api.stop(false)
	client.CloseIdleConnections()
	api.start(false)
	send(raw)
	send(Marshal(clear))
	if !bytes.Equal(Marshal(before), Marshal(state())) || Str(call(op, "GET", "/alerts/"+alertID, nil, 0, 200), "state") != "firing" {
		t.Fatal("replacement API changed firing occurrence or accepted evidence")
	}
	wanted := map[string]string{"out_of_order": Stamp(older), "exact_replay": Stamp(newest)}
	var audit []Object
	if err := json.Unmarshal(Marshal(call(op, "GET", "/audit", nil, 0, 200)["items"]), &audit); err != nil {
		t.Fatal(err)
	}
	for _, row := range audit {
		if Str(row, "resource_id") != id || Str(row, "action") != "condition.evidence_rejected" {
			continue
		}
		d := metricState(row["data"])
		reason := Str(d, "reason")
		clock, ok := wanted[reason]
		if !ok || Str(d, "rule_key") != rule.Key || clock != Str(d, "sampled_at") || !inventoryHash.MatchString(Str(d, "sample_hash")) || (reason == "exact_replay" && Str(d, "sample_hash") != Str(before, "last_sample_hash")) {
			t.Fatal("incorrect audit evidence", d)
		}
		delete(wanted, reason)
	}
	if len(wanted) != 0 {
		t.Fatal("missing rejection evidence", wanted)
	}
	var expected []TelemetrySample
	for _, batch := range []TelegrafBatch{breach, clear} {
		samples, _, _, err := normalizeTelegraf(batch, CoreWorkspace, c, monitoringProfile(c, "collector_config"), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		expected = append(expected, samples...)
	}
	exported := commitLabExport(t, ctx, vm, id, expected)
	dec := json.NewDecoder(bytes.NewReader(exported))
	n := 0
	for dec.More() {
		var row TelemetrySample
		if err := dec.Decode(&row); err != nil {
			t.Fatal(err)
		}
		n += len(row.Values)
	}
	if n != len(expected) {
		t.Fatalf("store exported %d points, want %d", n, len(expected))
	}
}
