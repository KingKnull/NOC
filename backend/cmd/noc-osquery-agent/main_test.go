package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/osquery"
)

func validConfig(t *testing.T) Config {
	t.Helper()
	return Config{SchemaVersion: 1, ServerURL: "https://noc.example", WorkspaceID: "10000000-0000-4000-8000-000000000001",
		HostKey: "host-agent", KeyID: "key-1", PrivateKeyFile: "/nonexistent",
		PackID: "20000000-0000-4000-8000-000000000001", PackRevision: 1,
		PackHash: strings.Repeat("a", 64), OsqueryPath: "/usr/bin/osqueryi", IntervalSeconds: 300,
		Queries: []osquery.Query{{ID: "packages", SQL: "SELECT name, version FROM deb_packages",
			Columns: []string{"name", "version"}, Key: "name", Interval: 3600, Fresh: 1440}}}
}

func TestConfigValidationRefusesGuesses(t *testing.T) {
	if err := validConfig(t).Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Config){
		"schema":        func(c *Config) { c.SchemaVersion = 2 },
		"empty server":  func(c *Config) { c.ServerURL = "" },
		"no host":       func(c *Config) { c.HostKey = "" },
		"revision":      func(c *Config) { c.PackRevision = 0 },
		"hash":          func(c *Config) { c.PackHash = "short" },
		"no queries":    func(c *Config) { c.Queries = nil },
		"interval":      func(c *Config) { c.IntervalSeconds = 5 },
		"unsafe path":   func(c *Config) { c.OsqueryPath = "a\nb" },
		"write query":   func(c *Config) { c.Queries[0].SQL = "DELETE FROM deb_packages" },
		"no interval":   func(c *Config) { c.Queries[0].Interval = 0 },
		"keyless query": func(c *Config) { c.Queries[0].Key = "not-a-column" },
	}
	for name, mutate := range cases {
		config := validConfig(t)
		mutate(&config)
		if err := config.Validate(); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
	// A configuration file that is group or world readable is refused, because
	// it names the host and points at a private key.
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	raw, _ := json.Marshal(validConfig(t))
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

func TestMissingOsqueryBinaryIsAnErrorNotAnAbsence(t *testing.T) {
	config := validConfig(t)
	config.OsqueryPath = filepath.Join(t.TempDir(), "no-such-osqueryi")
	proposal, err := capture(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	// Every declared query is reported, and every one is an error. Reporting
	// "missing" here would claim the host was examined and had nothing, which is
	// a different and false fact.
	if len(proposal.Results) != 1 || proposal.Results[0].State != "error" {
		t.Fatalf("an unrunnable binary is an error: %+v", proposal.Results)
	}
	if proposal.Results[0].Reason == "" {
		t.Fatal("an error must carry a reason")
	}
	if err := proposal.Validate(); err != nil {
		t.Fatalf("the capture must still be valid evidence: %v", err)
	}
}

func TestCaptureExecutesRealQueriesAndKeepsStatesDistinct(t *testing.T) {
	dir := t.TempDir()
	// A stub osqueryi: one query returns rows, one returns none, one fails. The
	// three states must stay distinct end to end.
	stub := filepath.Join(dir, "osqueryi")
	script := `#!/bin/sh
case "$2" in
*rows*) printf '[{"name":"bash","version":"5.2","port":22}]\n' ;;
*empty*) printf '[]\n' ;;
*fail*) printf 'boom\n' >&2; exit 1 ;;
*) printf '[]\n' ;;
esac
`
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	config := validConfig(t)
	config.OsqueryPath = stub
	config.Queries = []osquery.Query{
		{ID: "rows", SQL: "SELECT * FROM rows", Columns: []string{"name"}, Interval: 60, Fresh: 60},
		{ID: "empty", SQL: "SELECT * FROM empty", Columns: []string{"name"}, Interval: 60, Fresh: 60},
		{ID: "fail", SQL: "SELECT * FROM fail", Columns: []string{"name"}, Interval: 60, Fresh: 60},
	}
	proposal, err := capture(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, result := range proposal.Results {
		states[result.QueryID] = result.State
	}
	if states["rows"] != "value" {
		t.Fatalf("rows must be a value: %v", states)
	}
	if states["empty"] != "missing" {
		t.Fatalf("no rows must be missing, never value: %v", states)
	}
	if states["fail"] != "error" {
		t.Fatalf("a failed command must be error, never missing: %v", states)
	}
	// Values keep every reported column, including ones the revision did not
	// declare, so drift is visible to the server rather than silently dropped.
	for _, result := range proposal.Results {
		if result.QueryID != "rows" {
			continue
		}
		joined := strings.Join(result.Columns, ",")
		if !strings.Contains(joined, "port") {
			t.Fatalf("an undeclared column must survive to be reported as drift: %v", result.Columns)
		}
		if len(result.Rows) != 1 || result.Rows[0][0] != "bash" {
			t.Fatalf("cell values are verbatim text: %v", result.Rows)
		}
	}
}

func TestDueHonoursTheDeclaredInterval(t *testing.T) {
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	queries := []osquery.Query{
		{ID: "often", Interval: 300, Fresh: 60},
		{ID: "rare", Interval: 3600, Fresh: 60},
	}
	last := map[string]time.Time{"often": now.Add(-301 * time.Second), "rare": now.Add(-600 * time.Second)}
	due := osquery.Due(queries, last, now)
	if len(due) != 1 || due[0].ID != "often" {
		t.Fatalf("only the elapsed query is due: %v", due)
	}
	// Never-run queries are due immediately; the order is stable.
	due = osquery.Due(queries, map[string]time.Time{}, now)
	if len(due) != 2 || due[0].ID != "often" {
		t.Fatalf("never-run queries are due, in stable order: %v", due)
	}
}

func TestSubmitSealsAndRefusalIsNotSilent(t *testing.T) {
	var gotSequence int64
	var received []byte
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(r.Body)
		received = body.Bytes()
		var envelope struct {
			Sequence int64 `json:"sequence"`
		}
		_ = json.Unmarshal(received, &envelope)
		gotSequence = envelope.Sequence
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"run-1"}`))
	}))
	server.StartTLS()
	defer server.Close()

	config := validConfig(t)
	config.ServerURL = server.URL
	key := newTestKey(t)
	proposal, err := capture(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	if err := submit(context.Background(), server.Client(), config, key, 1, proposal); err != nil {
		t.Fatal(err)
	}
	if gotSequence != 1 {
		t.Fatalf("the envelope must carry the sequence: %d", gotSequence)
	}
	// The submitted bytes are a signed envelope, not a bare proposal: the host
	// key appears inside the signed message.
	if !strings.Contains(string(received), `"host_key":"host-agent"`) || !strings.Contains(string(received), `"signature"`) {
		t.Fatalf("submission must be a signed envelope: %s", received)
	}
	// A refusing server must produce an error the supervisor sees, never a
	// silent success.
	refusing := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"invalid_osquery_evidence"}`))
	}))
	refusing.StartTLS()
	defer refusing.Close()
	config.ServerURL = refusing.URL
	if err := submit(context.Background(), refusing.Client(), config, key, 2, proposal); err == nil {
		t.Fatal("a refused submission must be an error")
	}
}

func TestRunVersionAndUsage(t *testing.T) {
	var out, diagnostics bytes.Buffer
	if code := run([]string{"version"}, &out, &diagnostics); code != 0 {
		t.Fatal("version must succeed", code)
	}
	if !strings.Contains(out.String(), "aether/osquery-agent-build/v1") {
		t.Fatalf("version output: %s", out.String())
	}
	out.Reset()
	diagnostics.Reset()
	if code := run(nil, &out, &diagnostics); code != 2 {
		t.Fatal("missing command must be a usage error")
	}
	diagnostics.Reset()
	if code := run([]string{"bogus", "--config", "/tmp/x"}, &out, &diagnostics); code != 2 {
		t.Fatal("unknown command must be refused")
	}
	diagnostics.Reset()
	if code := run([]string{"check-config"}, &out, &diagnostics); code != 2 {
		t.Fatal("a command without a config must be refused")
	}
}

func TestSelfTestProvesOnlyTheLocalPath(t *testing.T) {
	// A working host: every check passes, and the record still says what it does
	// not prove, so it cannot be cited as installed evidence.
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "agent.key")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"generate-key", "--out", keyPath}, &out, &diagnostics); code != 0 {
		t.Fatal(diagnostics.String())
	}
	stub := filepath.Join(dir, "osqueryi")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '[]\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := validConfig(t)
	config.PrivateKeyFile, config.OsqueryPath = keyPath, stub
	configPath := filepath.Join(dir, "agent.json")
	raw, _ := json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diagnostics.Reset()
	if code := run([]string{"selftest", "--config", configPath}, &out, &diagnostics); code != 0 {
		t.Fatalf("selftest must pass on a working host: %d %s", code, diagnostics.String())
	}
	var evidence map[string]any
	if err := json.Unmarshal(out.Bytes(), &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence["failed"].(float64) != 0 || evidence["passed"].(float64) < 3 {
		t.Fatalf("every local check must run: %v", evidence)
	}
	// The envelope check must be real: it sealed and verified with this key.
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
	if evidence["digest"] == "" || evidence["digest"] == nil {
		t.Fatal("the record must be sealed")
	}
	// The scope statement is what stops a self-test being cited as enrollment or
	// acceptance evidence.
	if len(evidence["does_not_prove"].([]any)) < 3 {
		t.Fatalf("the record must say what it does not prove: %v", evidence["does_not_prove"])
	}
	// A broken key is a failing check, never a silent pass.
	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"selftest", "--config", configPath}, &out, &diagnostics); code != 1 {
		t.Fatal("a world-readable key must fail the self-test")
	}
	var failed map[string]any
	if err := json.Unmarshal(out.Bytes(), &failed); err != nil {
		t.Fatal(err)
	}
	if failed["failed"].(float64) < 1 {
		t.Fatalf("a failing check must be reported: %v", failed)
	}
}
