package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

type failWriter struct{}

func TestGenerateTransportTokenCommandPrintsOnlyFingerprintAndNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "token")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"generate-transport-token", "--transport-token-file", path}, &out, &diagnostics); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if json.Unmarshal(out.Bytes(), &result) != nil || len(result) != 1 || result["token_sha256"] != sentinel.PayloadSHA256(bytes.TrimSuffix(raw, []byte("\n"))) || bytes.Contains(out.Bytes(), bytes.TrimSpace(raw)) {
		t.Fatal("token disclosed or wrong fingerprint")
	}
	out.Reset()
	diagnostics.Reset()
	if code := run([]string{"generate-transport-token", "--transport-token-file", path}, &out, &diagnostics); code != 1 || out.Len() != 0 {
		t.Fatal("overwrite success", code)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(raw, after) {
		t.Fatal("token file overwritten")
	}
}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("test output unavailable") }

type cancellingHealthWriter struct {
	cancel context.CancelFunc
	bytes  chan []byte
}

func (w cancellingHealthWriter) Write(raw []byte) (int, error) {
	w.cancel()
	time.Sleep(time.Millisecond)
	w.bytes <- append([]byte(nil), raw...)
	return len(raw), nil
}
func TestRuntimeHealthCompletesStartedOutputAcrossShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := cancellingHealthWriter{cancel, make(chan []byte, 1)}
	if err := publishRuntimeHealth(ctx, w, sentinel.RuntimeHealth{State: "connected"}); err != nil {
		t.Fatal("confirmed status became shutdown failure", err)
	}
	var h sentinel.RuntimeHealth
	if err := json.Unmarshal(<-w.bytes, &h); err != nil || h.State != "connected" {
		t.Fatal("status bytes changed", err)
	}
}
func TestRuntimeHealthShutdownStartsNoNewOutputAndRetainsWriteFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := publishRuntimeHealth(ctx, &out, sentinel.RuntimeHealth{}); err != nil || out.Len() != 0 {
		t.Fatal("shutdown emitted new status", err)
	}
	if err := publishRuntimeHealth(context.Background(), failWriter{}, sentinel.RuntimeHealth{}); err == nil {
		t.Fatal("failed status writer claimed success")
	}
	w := blockedWriter{release: make(chan struct{})}
	defer close(w.release)
	start := time.Now()
	if err := publishRuntimeHealth(context.Background(), w, sentinel.RuntimeHealth{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("stalled status claimed success", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("status drain exceeded its bound")
	}
}

func commandConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sentinel.yaml")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type blockedWriter struct{ release chan struct{} }

func (w blockedWriter) Write(raw []byte) (int, error) { <-w.release; return len(raw), nil }

func TestStalledPublicationIsBoundedAndUnconfirmed(t *testing.T) {
	w := blockedWriter{release: make(chan struct{})}
	defer close(w.release)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := publishJSON(ctx, w, sentinel.Sample{Format: sentinel.SampleFormat}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled output became success: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("stalled publication held collector")
	}
}

func TestCheckConfigShowsUnenrolledProvenance(t *testing.T) {
	path := commandConfig(t, "schema_version: 1\nrevision: 9007199254740993\nsystem: {enabled: true}\n")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"check-config", "--config", path}, &out, &diagnostics); code != 0 {
		t.Fatalf("valid config failed: %d %s", code, diagnostics.String())
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["identity_state"] != "unenrolled" || result["revision"] != "9007199254740993" || result["valid"] != true {
		t.Fatalf("wrong check response: %+v", result)
	}
	if code := run([]string{"check-config", "--config", path}, failWriter{}, &diagnostics); code == 0 {
		t.Fatal("output failure claimed success")
	}
}

func TestCLIRejectsMissingUnsafeAndUnsupportedWork(t *testing.T) {
	var out, diagnostics bytes.Buffer
	for _, args := range [][]string{nil, {"register"}, {"collect-once"}, {"collect-once", "--config", "/does/not/exist"}} {
		if code := run(args, &out, &diagnostics); code == 0 {
			t.Fatalf("invalid operation claimed success: %v", args)
		}
	}
	path := commandConfig(t, "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\n")
	if code := run([]string{"collect-once", "--config", path}, &out, &diagnostics); code == 0 {
		t.Fatal("disabled collector produced success")
	}
}

func TestCLIReportsUnsafeConfigurationReason(t *testing.T) {
	path := commandConfig(t, "schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n")
	if err := os.Chmod(path, 0660); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	if code := run([]string{"check-config", "--config", path}, &out, &diagnostics); code == 0 {
		t.Fatal("group-writable configuration accepted")
	}
	if got := diagnostics.String(); got != "sentinel_configuration_invalid: sentinel_config_file_unsafe\n" {
		t.Fatalf("configuration failure cause not reported: %q", got)
	}
}

func TestCLIEnrollmentCannotUseLocalObservationOrTokenArguments(t *testing.T) {
	path := commandConfig(t, "schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n")
	var out, diagnostics bytes.Buffer
	for _, args := range [][]string{
		{"enroll", "--config", path, "--token-file", "/protected/missing"},
		{"run", "--config", path},
		{"observe", "--config", path, "--token-file", "/protected/missing"},
		{"enroll", "--config", path, "--token", "must-never-be-an-argument"},
	} {
		if code := run(args, &out, &diagnostics); code == 0 {
			t.Fatalf("local/argument enrollment allowed %+v", args)
		}
	}
}

func TestCLIProcessesAndServicesParticipateWithoutSystemCollector(t *testing.T) {
	path := commandConfig(t, fmt.Sprintf("schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nprocesses: {enabled: true, pids: [%d]}\nservices: {enabled: true, units: [systemd-journald.service]}\n", os.Getpid()))
	var out, diagnostics bytes.Buffer
	if code := run([]string{"collect-once", "--config", path}, &out, &diagnostics); code != 0 {
		t.Fatalf("optional-only collectors rejected %d %s", code, diagnostics.String())
	}
	decoder := json.NewDecoder(&out)
	seen := map[string]bool{}
	for decoder.More() {
		var sample sentinel.Sample
		if err := decoder.Decode(&sample); err != nil {
			t.Fatal(err)
		}
		seen[sample.Collector] = true
		if sample.Collector == "processes" && len(sample.Measurements) == 0 {
			t.Fatal("current process unobserved")
		}
		if sample.IdentityState != "unenrolled" {
			t.Fatal("local command invented identity")
		}
	}
	if !seen["processes"] || !seen["services"] || seen["system"] {
		t.Fatalf("wrong CLI schedules %+v", seen)
	}
}

func TestCLIProbeOnlyPublishesActualConnection(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			conn.Close()
		}
	}()
	address := netip.MustParseAddrPort(listener.Addr().String())
	path := commandConfig(t, fmt.Sprintf("schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nprobes:\n  enabled: true\n  allowed_hosts: [127.0.0.1]\n  allowed_addresses: ['%s']\n  targets: [{id: local_tcp, kind: tcp, host: 127.0.0.1, port: %d}]\n", address.String(), address.Port()))
	var out, diagnostics bytes.Buffer
	if code := run([]string{"collect-once", "--config", path}, &out, &diagnostics); code != 0 {
		t.Fatalf("real probe CLI failed %d %s", code, diagnostics.String())
	}
	var sample sentinel.Sample
	if err = json.Unmarshal(out.Bytes(), &sample); err != nil {
		t.Fatal(err)
	}
	if sample.Collector != "probes" || sample.IdentityState != "unenrolled" {
		t.Fatal("wrong local probe provenance")
	}
	found := false
	for _, m := range sample.Measurements {
		if m.Name == "probe.tcp_connected" && m.Value == "1" {
			found = true
		}
	}
	if !found {
		t.Fatal("local CLI invented/missed real probe connection")
	}
}
