package platform

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCollectorDiskBufferRequiresReviewedEvidence(t *testing.T) {
	f, connector, _ := telegrafFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	proposal := Object{"template": "host_linux", "asset_id": f.asset, "settings_json": "{}", "max_age_seconds": "180", "reason": "Qualify collector outage recovery", "buffer_mode": "disk"}
	for _, evidence := range []string{"", " \n\t", strings.Repeat("x", 4001)} {
		proposal["buffer_evidence"] = evidence
		if response := f.do("POST", path+"/collector-propose", proposal, Num(connector, "version"), true); response.Code != 400 {
			t.Fatal("unreviewable disk proposal accepted", response.Code, response.Body.String())
		}
	}
	proposal["buffer_evidence"] = "Dedicated storage, local disk alerts and installed restart exercise recorded by the collector owner"
	proposal["buffer_mode"] = "../other"
	if response := f.do("POST", path+"/collector-propose", proposal, Num(connector, "version"), true); response.Code != 400 {
		t.Fatal("arbitrary buffer mode accepted", response.Code)
	}
	proposal["buffer_mode"] = "disk"
	response := f.do("POST", path+"/collector-propose", proposal, Num(connector, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	proposed := decodeObject(t, response)
	candidate := monitoringProfile(proposed, "collector_candidate")
	if Str(candidate, "buffer_mode") != "disk" || Str(candidate, "buffer_evidence") != Str(proposal, "buffer_evidence") {
		t.Fatal("buffer decision not retained", candidate)
	}
	if response := f.do("POST", path+"/collector-approve", Object{}, Num(proposed, "version"), true); response.Code != 403 {
		t.Fatal("self-approved disk config", response.Code)
	}
	approved := approveTelegraf(t, f, proposed)
	definition := monitoringProfile(approved, "collector_config")
	if Str(definition, "definition_hash") != collectorDefinitionHash(definition) {
		t.Fatal("buffer decision not authenticated")
	}
	response = f.do("GET", path+"/collector-config", nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	exported := decodeObject(t, response)
	if Str(exported, "buffer_mode") != "disk" || Str(exported, "telegraf_qualification_target") != "1.40.3" || Str(exported, "buffer_directory") != collectorBufferDirectory(approved, definition) {
		t.Fatal("missing install contract", exported)
	}
	changed := Clone(definition)
	changed["buffer_evidence"] = "Altered assertion"
	if collectorDefinitionHash(changed) == Str(definition, "definition_hash") {
		t.Fatal("buffer evidence not bound to approval")
	}
	// An older client changing other settings must not silently downgrade an
	// approved persistent buffer simply because it does not know the new fields.
	delete(proposal, "buffer_mode")
	delete(proposal, "buffer_evidence")
	response = f.do("POST", path+"/collector-propose", proposal, Num(approved, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	candidate = monitoringProfile(decodeObject(t, response), "collector_candidate")
	if Str(candidate, "buffer_mode") != "disk" || Str(candidate, "buffer_evidence") != Str(definition, "buffer_evidence") {
		t.Fatal("legacy update discarded approved persistence", candidate)
	}
}

func TestCollectorBufferRevisionIsolationAndLegacyMode(t *testing.T) {
	connector := Object{"id": ID()}
	definition := Object{"template": "host_linux", "settings": Object{}, "definition_hash": HashToken("original"), "revision": 1}
	legacy := renderTelegraf("https://noc.local", connector, definition, false)
	if mode, err := collectorBufferMode(definition); err != nil || mode != "memory" || strings.Contains(legacy, "buffer_strategy") {
		t.Fatal("legacy installation silently changed", mode, err, legacy)
	}
	definition["buffer_mode"], definition["buffer_evidence"] = "disk", "Reviewed host evidence"
	first := collectorBufferDirectory(connector, definition)
	config := renderTelegraf("https://noc.local", connector, definition, false)
	for _, expected := range []string{`buffer_strategy = "disk"`, `buffer_disk_sync = true`, first, `tls_ca = "/etc/telegraf/noc-ca.pem"`, `${NOC_INGRESS_TOKEN}`} {
		if !strings.Contains(config, expected) {
			t.Fatal("missing disk contract", expected)
		}
	}
	definition["definition_hash"] = HashToken("replacement")
	if collectorBufferDirectory(connector, definition) == first {
		t.Fatal("replacement reused the retired revision's spool")
	}
	if collectorBufferDirectory(Object{"id": ID()}, definition) == collectorBufferDirectory(connector, definition) {
		t.Fatal("different collectors share a spool")
	}
}

func TestCollectorNativeDiskBufferCrashRecovery(t *testing.T) {
	binary := os.Getenv("NOC_TEST_TELEGRAF")
	if binary == "" {
		t.Skip("Set NOC_TEST_TELEGRAF to the approved Telegraf 1.40.3 binary for the native WAL restart exercise")
	}
	directory := t.TempDir()
	f, source, token := telegrafFixture(t)
	proposal := Object{"template": "host_linux", "asset_id": f.asset, "settings_json": "{}", "max_age_seconds": "180", "reason": "Native disk qualification fixture", "buffer_mode": "disk", "buffer_evidence": "Isolated installed-binary crash/restart exercise; real host/storage qualification remains"}
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-propose", proposal, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	source = approveTelegraf(t, f, decodeObject(t, response))
	definition := monitoringProfile(source, "collector_config")
	config := filepath.Join(directory, "telegraf.conf")
	if err := os.WriteFile(config, []byte(renderTelegraf("https://noc.invalid", source, definition, false)), 0600); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(directory, "report.json")
	command := exec.Command("python3", "../../../scripts/smoke-telegraf-buffer.py", "--telegraf", binary, "--config", config, "--report", report)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatal("native buffering failed", err, string(output))
	} else {
		t.Log(string(output))
	}
	raw, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Cases []struct {
			Mode    string           `json:"mode"`
			Metrics []TelegrafMetric `json:"metrics"`
			Batches []TelegrafBatch  `json:"batches"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Cases) != 2 {
		t.Fatal("invalid qualification record", err)
	}
	for _, scenario := range result.Cases {
		if len(scenario.Batches) == 0 {
			t.Fatal("native delivery batches missing", scenario.Mode)
		}
		for _, batch := range scenario.Batches {
			samples, _, _, err := normalizeTelegraf(batch, CoreWorkspace, source, definition, time.Now())
			if err != nil || len(samples) != len(batch.Metrics) {
				t.Fatal("native recovered batch rejected by actual NOC normalization", scenario.Mode, err, samples)
			}
		}
	}
	// The actual retained batch must follow ordinary credential/scope/revision
	// ingress and source-clock alarm semantics, even after another late replay.
	f.s.Telemetry = &testTelemetryStore{}
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	for _, batch := range result.Cases[0].Batches {
		if response := f.sendTelegraf(token, batch); response.Code != 204 {
			t.Fatal("native disk replay rejected by actual ingress", response.Code, response.Body.String())
		}
	}
	now = now.Add(700 * time.Second)
	f.evaluateAlarms(t)
	now = now.Add(61 * time.Second)
	f.evaluateAlarms(t)
	for _, batch := range result.Cases[0].Batches {
		if response := f.sendTelegraf(token, batch); response.Code != 204 {
			t.Fatal("native retained retry rejected", response.Code, response.Body.String())
		}
	}
	alarms := f.nativeAlarms(t)
	if len(alarms) != 2 {
		t.Fatal("native replay did not leave both gap alarms", alarms)
	}
	for _, alarm := range alarms {
		if Str(alarm, "state") != "firing" {
			t.Fatal("old native disk replay falsely recovered a missing stream", alarm)
		}
	}
}
