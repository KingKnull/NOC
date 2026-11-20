package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/zeekintel"
)

var testHash = strings.Repeat("ab", 32)

func validConfig(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "conn.log")
	window := time.Now().UTC()
	line := fmt.Sprintf(`{"uid":"C1","id_orig_h":"192.0.2.10","id_resp_h":"192.0.2.20","service":"http","orig_bytes":100,"resp_bytes":200,"orig_pkts":5,"ts":%d}`,
		window.Add(-30*time.Second).Unix())
	if err := os.WriteFile(logPath, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Config{SchemaVersion: 1, ServerURL: "https://noc.example",
		WorkspaceID: "10000000-0000-4000-8000-000000000001",
		SensorKey:   "sensor-1", KeyID: "sensor-1-key-1",
		PrivateKeyFile: filepath.Join(dir, "sensor.key"), Deployment: "prod-core",
		ScriptHash: testHash, LogPath: logPath, Paths: []string{"core-a:eth1"},
		CaptureSeconds: 600, IntervalSeconds: 300}
}

func TestConfigValidationRefusesGuesses(t *testing.T) {
	if err := validConfig(t).Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Config){
		"schema":      func(c *Config) { c.SchemaVersion = 2 },
		"no server":   func(c *Config) { c.ServerURL = "" },
		"no sensor":   func(c *Config) { c.SensorKey = "" },
		"no deploy":   func(c *Config) { c.Deployment = "" },
		"short hash":  func(c *Config) { c.ScriptHash = "abc" },
		"no paths":    func(c *Config) { c.Paths = nil },
		"unsafe path": func(c *Config) { c.Paths[0] = "a\nb" },
		"capture":     func(c *Config) { c.CaptureSeconds = 5 },
		"interval":    func(c *Config) { c.IntervalSeconds = 5 },
		"no log":      func(c *Config) { c.LogPath = "" },
	}
	for name, mutate := range cases {
		config := validConfig(t)
		mutate(&config)
		if err := config.Validate(); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
	// A configuration that names the sensor and points at its key is not for other
	// users to read.
	config := validConfig(t)
	raw, _ := json.Marshal(config)
	path := filepath.Join(t.TempDir(), "sensor.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatal("a world-readable configuration must be refused")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureReadsRealLogLinesAndReportsWhatItDropped(t *testing.T) {
	config := validConfig(t)
	window := time.Now().UTC()
	// One usable record, one malformed line, one record outside the window, one
	// record missing an endpoint.
	good := fmt.Sprintf(`{"uid":"C1","id_orig_h":"192.0.2.10","id_resp_h":"192.0.2.20","service":"http","orig_bytes":100,"resp_bytes":200,"orig_pkts":5,"ts":%d}`,
		window.Add(-30*time.Second).Unix())
	old := fmt.Sprintf(`{"uid":"C2","id_orig_h":"192.0.2.30","id_resp_h":"192.0.2.40","orig_bytes":1,"resp_bytes":1,"orig_pkts":1,"ts":%d}`,
		window.Add(-10*time.Hour).Unix())
	partial := fmt.Sprintf(`{"uid":"C3","id_orig_h":"192.0.2.50","orig_bytes":1,"resp_bytes":1,"orig_pkts":1,"ts":%d}`,
		window.Add(-30*time.Second).Unix())
	if err := os.WriteFile(config.LogPath, []byte(good+"\nnot json\n"+old+"\n"+partial+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := capture(config, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Observation.Sessions) != 1 || result.Observation.Sessions[0].UID != "C1" {
		t.Fatalf("only the usable record is evidence: %+v", result.Observation.Sessions)
	}
	if result.Excluded["malformed log line"] != 1 ||
		result.Excluded["outside the capture window"] != 1 ||
		result.Excluded["incomplete five-tuple"] != 1 {
		t.Fatalf("every exclusion must be counted: %v", result.Excluded)
	}
	// A capture that dropped anything is truncated, so correlation will not treat
	// it as a complete account of the hour.
	if !result.Observation.Truncated {
		t.Fatal("a capture with exclusions must be truncated")
	}
	if result.Observation.State != zeekintel.ObservedFinal {
		t.Fatalf("a closed window is final: %q", result.Observation.State)
	}
	// The run key names the window, so a retry targets the same run.
	if !strings.HasPrefix(result.Observation.RunKey, "zk-") {
		t.Fatalf("run key: %q", result.Observation.RunKey)
	}
}

func TestMissingLogIsAnErrorNotAnEmptyCapture(t *testing.T) {
	config := validConfig(t)
	config.LogPath = filepath.Join(t.TempDir(), "absent.log")
	if _, err := capture(config, 1, true); err == nil {
		t.Fatal("a missing log must be an error, never an empty observation")
	}
}

func TestSubmitSignsWithTheSensorDomain(t *testing.T) {
	var received []byte
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(r.Body)
		received = body.Bytes()
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"run-1"}`))
	}))
	server.StartTLS()
	defer server.Close()

	config := validConfig(t)
	config.ServerURL = server.URL
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := capture(config, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := sealAndSubmit(context.Background(), server.Client(), config, private, 1,
		result.Observation); err != nil {
		t.Fatal(err)
	}
	// The envelope is a sensor envelope: verifying it as osquery must fail, which
	// is what keeps one host's two families of evidence apart.
	if _, err := agentproof.Verify(agentproof.DomainOsquery, received, agentproof.Key{
		HostKey: "sensor-1", KeyID: "sensor-1-key-1", Public: private.Public().(ed25519.PublicKey)},
		time.Now().UTC(), false); err == nil {
		t.Fatal("a sensor envelope must not verify as an osquery envelope")
	}
	// And the payload carries the run with unknown loss: the sensor reads files, so
	// it cannot measure interface drops and must not claim zero.
	var payload struct {
		Run zeekintel.RunProposal `json:"run"`
	}
	envelope, err := agentproof.PeekEnvelope(agentproof.DomainZeek, received)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(envelope.PayloadBase64)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Run.Packets.State != "unknown" {
		t.Fatalf("a file-reading sensor reports unknown loss, never zero: %+v", payload.Run.Packets)
	}
	if payload.Run.Deployment != "prod-core" || payload.Run.ScriptHash != testHash {
		t.Fatalf("the run must name its deployment and script set: %+v", payload.Run)
	}
	// A refusing platform must produce an error the supervisor sees.
	refusing := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"invalid_zeek_sensor_transport"}`))
	}))
	refusing.StartTLS()
	defer refusing.Close()
	config.ServerURL = refusing.URL
	if err := sealAndSubmit(context.Background(), refusing.Client(), config, private, 2,
		result.Observation); err == nil {
		t.Fatal("a refused submission must be an error")
	}
}

func TestGenerateKeyAndUsage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sensor.key")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"generate-key", "--out", path}, &out, &diagnostics); code != 0 {
		t.Fatalf("generate-key must succeed: %d %s", code, diagnostics.String())
	}
	var printed map[string]any
	if err := json.Unmarshal(out.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	// Only the public half is printed; the private key never leaves the file.
	secret, _ := os.ReadFile(path)
	if strings.Contains(out.String(), strings.TrimSpace(string(secret))) {
		t.Fatal("the private key must never be printed")
	}
	if printed["public_key"] == "" {
		t.Fatal("the public key must be printed for enrollment")
	}
	out.Reset()
	if code := run([]string{"generate-key", "--out", path}, &out, &diagnostics); code != 1 {
		t.Fatal("generate-key must refuse to overwrite")
	}
	if code := run([]string{"generate-key"}, &out, &diagnostics); code != 2 {
		t.Fatal("generate-key without --out is a usage error")
	}
	if code := run(nil, &out, &diagnostics); code != 2 {
		t.Fatal("missing command is a usage error")
	}
	if code := run([]string{"bogus", "--config", "/tmp/x"}, &out, &diagnostics); code != 2 {
		t.Fatal("an unknown command must be refused")
	}
	if code := run([]string{"submit", "--config", "/tmp/absent"}, &out, &diagnostics); code != 1 {
		t.Fatal("an unreadable configuration must fail")
	}
	out.Reset()
	if code := run([]string{"version"}, &out, &diagnostics); code != 0 {
		t.Fatal("version must succeed")
	}
	if !strings.Contains(out.String(), "aether/zeek-sensor-build/v1") {
		t.Fatalf("version output: %s", out.String())
	}
}

func TestSelfTestReportsTheLocalPathAndNeverSubmits(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "sensor.key")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"generate-key", "--out", keyPath}, &out, &diagnostics); code != 0 {
		t.Fatal(diagnostics.String())
	}
	config := validConfig(t)
	config.PrivateKeyFile = keyPath
	configPath := filepath.Join(dir, "sensor.json")
	raw, _ := json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diagnostics.Reset()
	// No server is running: the self-test must still pass, because it submits
	// nothing. A self-test that needed the platform would confound transport with
	// local correctness.
	if code := run([]string{"selftest", "--config", configPath}, &out, &diagnostics); code != 0 {
		t.Fatalf("selftest must pass without a server: %d %s", code, diagnostics.String())
	}
	var evidence map[string]any
	if err := json.Unmarshal(out.Bytes(), &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence["binary"] != "noc-zeek-sensor" || evidence["failed"].(float64) != 0 {
		t.Fatalf("record: %v", evidence)
	}
	names := map[string]bool{}
	for _, raw := range evidence["checks"].([]any) {
		check := raw.(map[string]any)
		names[check["name"].(string)] = check["pass"].(bool)
	}
	for _, want := range []string{"configuration", "key", "capture", "envelope"} {
		if pass, ok := names[want]; !ok || !pass {
			t.Fatalf("%s must pass: %v", want, names)
		}
	}
	// The record proves the local path only.
	proves := evidence["proves"].([]any)
	for _, raw := range proves {
		if strings.Contains(strings.ToLower(raw.(string)), "accepted") {
			t.Fatalf("a self-test must not claim acceptance: %v", proves)
		}
	}
	// A missing log is a real local failure.
	config.LogPath = filepath.Join(dir, "absent.log")
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"selftest", "--config", configPath}, &out, &diagnostics); code != 1 {
		t.Fatal("a missing log must fail the self-test")
	}
}
