package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// Uses separately isolated PostgreSQL/VM/VL with labeled test inputs. No API mocks.
func TestOperatorInstalledStoresAndConsole(t *testing.T) {
	if os.Getenv("NOC_OPERATOR_TEST") != "disposable-lab" {
		t.Skip("explicit operator disposable-lab runner required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	store, second := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_LOGS_URL", "")
	t.Setenv("NOC_TELEMETRY_URL", "")
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1", FrontendDir: filepath.Join(root, "frontend/dist")}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	password, err := os.ReadFile(os.Getenv("NOC_OPERATOR_STORE_PASSWORD_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	vl, err := logintel.NewVictoriaLogs(os.Getenv("NOC_OPERATOR_VL_URL"), string(password), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer vl.Client.CloseIdleConnections()
	vm, err := NewVictoriaMetrics(os.Getenv("NOC_OPERATOR_VM_URL"), string(password), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Client.CloseIdleConnections()
	s.Telemetry = vm
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(t.TempDir(), "originals"), Key: bytes.Repeat([]byte{7}, 32), MaxEvents: 100, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	s.Logs = &LogRuntime{Backend: vl, Journal: journal}
	api := httptest.NewTLSServer(s)
	defer api.Close()
	s.Config.PublicURL = api.URL
	client := api.Client()
	defer client.CloseIdleConnections()
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	source := call(requester, "POST", base+"/connectors", Object{"name": "Operator pilot fixture Linux collector", "kind": "telegraf", "site": "Operator pilot"}, 0, 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Operator pilot fixture host", "source_id": "lab:operator:host", "connector_id": Str(source, "id"), "type": "Server", "site": "Operator pilot"}, 0, 201)
	sourcePath := base + "/connectors/" + Str(source, "id")
	token := Str(source, "credential_token")
	source = call(requester, "POST", sourcePath+"/collector-propose", Object{"template": "host_linux", "asset_id": Str(asset, "id"), "settings_json": "{}", "max_age_seconds": "3600", "reason": "Disposable operator query fixture"}, Num(source, "version"), 200)
	source = call(reviewer, "POST", sourcePath+"/collector-approve", Object{}, Num(source, "version"), 200)
	rule := numericRule()
	rule.IdentityTags = map[string]string{"cpu": "cpu-total"}
	source = call(requester, "POST", sourcePath+"/condition-propose", conditionProposal(source, rule), Num(source, "version"), 200)
	source = call(reviewer, "POST", sourcePath+"/condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")}, Num(source, "version"), 200)
	now := time.Now().UTC()
	batch := telegrafPayload(monitoringProfile(source, "collector_config"), now, true)
	batch.Metrics[0].Tags["cpu"] = "cpu-total"
	batch.Metrics[0].Fields["usage_idle"] = json.RawMessage("98")
	memory := batch.Metrics[0]
	memory.Name = "mem"
	memory.Tags = map[string]string{}
	for key, value := range batch.Metrics[0].Tags {
		if key != "cpu" {
			memory.Tags[key] = value
		}
	}
	memory.Fields = map[string]json.RawMessage{"used_percent": json.RawMessage("42")}
	batch.Metrics = append(batch.Metrics, memory)
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/ingest/"+Str(source, "id")+"/telegraf", batch, 0, token, 204)
	preset := call(requester, "POST", base+"/runbooks", Object{"record_type": "incident_template", "name": "Operator pilot response", "summary": "Operator pilot fixture incident", "content": "Confirm impact. Preserve logs. Verify restoration.", "priority": "P2", "site": "Operator pilot"}, 0, 201)
	preset = call(reviewer, "POST", base+"/runbooks/"+Str(preset, "id")+"/template-approve", Object{"reason": "Independently reviewed fixture instructions"}, Num(preset, "version"), 200)
	incident := call(requester, "POST", base+"/incidents", Object{"template_id": Str(preset, "id"), "template_version": fmt.Sprint(Num(preset, "version"))}, 0, 201)
	// Reopen through an independent pgx pool to prove committed template/incident data.
	reopened, err := Open(ctx, Config{DatabaseURL: store.Pool.Config().ConnString()})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Pool.Close()
	if err = reopened.With(ctx, CoreWorkspace, func(tx *Tx) error {
		current, e := tx.Get(ctx, "incidents", Str(incident, "id"))
		if e != nil {
			return e
		}
		if current["template_provenance"] == nil || Str(current, "description") != "Confirm impact. Preserve logs. Verify restoration." {
			return fmt.Errorf("template provenance not persisted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	event, err := logintel.Normalize([]byte("Operator pilot fixture SSH failure"), logintel.NormalizeOptions{EventID: ID(), WorkspaceID: CoreWorkspace, SourceID: Str(source, "id"), SourceName: "Operator pilot fixture logs", Site: "Operator pilot", ReceivedAt: now, SourceType: "application"})
	if err != nil {
		t.Fatal(err)
	}
	event.Application = "sshd"
	event.Severity = "error"
	event.Hostname = "Operator pilot fixture host"
	event.StructuredFields = map[string]any{"process.name": "sshd", "exit_code": 0}

	for attempt := 0; attempt < 3; attempt++ {
		err = vl.Write(ctx, []logintel.Event{event})
		if err == nil {
			break
		}
		if attempt == 2 {
			t.Fatal(err)
		}
		// Retry the identical fixture identity/payload after ambiguous visibility.
		// Exact indexed hashes and count_uniq still have to pass.
		time.Sleep(500 * time.Millisecond)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.logPut(ctx, "rule", NewObject(now, Object{"name": "Operator pilot unevaluated error fixture", "site": "Operator pilot", "state": "enabled", "execution_state": "incomplete"}), 0)
	}); err != nil {
		t.Fatal(err)
	}
	health := call(requester, "GET", base+"/alerts/rule-health", nil, 0, 200)
	if Num(monitoringProfile(health, "counts"), "total") != 2 {
		t.Fatal("actual configured rule count", health)
	}
	params := "?q=application:sshd&from=" + now.Add(-time.Minute).Format(time.RFC3339Nano) + "&to=" + now.Add(time.Minute).Format(time.RFC3339Nano)
	deadline := time.Now().Add(15 * time.Second)
	for {
		result := call(requester, "GET", base+"/logs/analytics/overview"+params, nil, 0, 200)
		if Num(result, "total_events") == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual log index visibility missing")
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, metric := range []string{"telegraf_cpu_usage_idle", "telegraf_mem_used_percent"} {
		deadline := time.Now().Add(50 * time.Second)
		for {
			reading := call(requester, "GET", sourcePath+"/telemetry?metric="+metric+"&window=15m", nil, 0, 200)
			series := monitoringProfile(monitoringProfile(reading, "series"), "data")
			rows, _ := series["result"].([]any)
			if len(rows) > 0 {
				break
			}
			if time.Now().After(deadline) {
				raw, e := vm.Query(ctx, metric, now.Add(-time.Minute), time.Now().Add(time.Second), 1)
				t.Log("isolated direct metric diagnostic", string(raw), e)
				t.Fatal("actual metric visibility missing", metric, reading)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	secret := filepath.Join(t.TempDir(), "browser-session.json")
	if err = os.WriteFile(secret, Marshal(Object{"origin": api.URL, "cookie": requester.cookie.Value, "workspace": CoreWorkspace, "preset_id": Str(preset, "id"), "collector_id": Str(source, "id"), "from": Stamp(now.Add(-time.Minute)), "to": Stamp(now.Add(time.Minute))}), 0600); err != nil {
		t.Fatal(err)
	}
	node := os.Getenv("NOC_NODE")
	if node == "" {
		node = "node"
	}
	command := exec.CommandContext(ctx, node, filepath.Join(root, "frontend/scripts/live-operator.mjs"))
	command.Dir = root
	command.Env = append(os.Environ(), "NOC_OPERATOR_BROWSER_SESSION_FILE="+secret)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("actual operator browser: %s", output)
	}
	fmt.Print(string(output))
	call(requester, "POST", base+"/runbooks/"+Str(preset, "id")+"/template-retire", Object{"reason": "Retirement preserves fixture incident provenance"}, Num(preset, "version"), 200)
	call(requester, "POST", base+"/incidents", Object{"template_id": Str(preset, "id"), "template_version": fmt.Sprint(Num(preset, "version"))}, 0, 412)
	fmt.Println("OPERATOR_INSTALLED_RESULT persistence=passed rule_health=passed actual_metric_log_queries=passed retirement=passed production_qualified=false")
}
