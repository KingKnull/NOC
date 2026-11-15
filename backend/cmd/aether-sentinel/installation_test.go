package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"noc.local/platform/internal/sentinel"
)

func TestVersionNeedsNoConfigurationAndReportsDevelopmentIdentity(t *testing.T) {
	var out, diagnostics bytes.Buffer
	if code := run([]string{"version"}, &out, &diagnostics); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	var result map[string]string
	if json.Unmarshal(out.Bytes(), &result) != nil || result["version"] != "development" || result["state_contract"] != sentinel.LocalStateContract || result["format"] != "aether/sentinel-build/v1" {
		t.Fatal(out.String())
	}
	if run([]string{"version", "--config", "/missing"}, &out, &diagnostics) != 2 || run([]string{"version"}, failWriter{}, &diagnostics) != 1 {
		t.Fatal("invalid flags or failed output became success")
	}
}

func TestInstallationInspectionNeverOpensCredentialsOrCreatesState(t *testing.T) {
	root := t.TempDir()
	// Missing credentials/identity deliberately prevent enrollment or state opening.
	base := fmt.Sprintf("schema_version: 1\nrevision: 1\nsystem: {enabled: true}\ncontrol_plane: {origin: https://atlas.invalid, allowed_hosts: [atlas.invalid], workspace_id: 11111111-1111-4111-8111-111111111111, server_ca_file: %s/absent-ca.pem, identity_directory: %s/identity, request_timeout: 1s, max_bytes_per_second: 1024}\n", root, root)
	queue := fmt.Sprintf("queue: {directory: %s/metrics, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n", root)
	logs := fmt.Sprintf("log_queue: {directory: %s/logs, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\nrecords_queue: {directory: %s/records, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n", root, root)
	path := commandConfig(t, base+queue+logs)
	var out, diagnostics bytes.Buffer
	if code := run([]string{"inspect-installation", "--config", path}, &out, &diagnostics); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	var view sentinel.InstallationView
	if json.Unmarshal(out.Bytes(), &view) != nil || len(view.Locks) != 4 || view.Locks[2].Name != ".collector.lock" {
		t.Fatal(out.String())
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("inspection created state", entries, err)
	}
	for _, bad := range []string{
		"schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n",
		base + fmt.Sprintf("queue: {directory: %s/identity/nested, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n", root),
		base + fmt.Sprintf("queue: {directory: %s, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n", filepath.Clean(root)),
	} {
		out.Reset()
		if run([]string{"inspect-installation", "--config", commandConfig(t, bad)}, &out, &diagnostics) != 1 || out.Len() != 0 {
			t.Fatal("unenrolled/overlapping inspection became success")
		}
	}
	if run([]string{"inspect-installation", "--config", path}, failWriter{}, &diagnostics) != 1 {
		t.Fatal("failed output became success")
	}
}
