package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalCLIQuarantineStrictRequestAndPreservedOutput(t *testing.T) {
	for _, name := range []string{"physical-quarantine", "physical-reconcile"} {
		t.Run(name, func(t *testing.T) { testPhysicalAuthorityCLI(t, name) })
	}
}

func testPhysicalAuthorityCLI(t *testing.T, name string) {
	t.Helper()
	if !isPhysicalRecoveryCommand(name) {
		t.Fatal("physical quarantine loads deployment secrets")
	}
	if err := physicalRecoveryCommand(context.Background(), name, []string{"-h"}); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), name, nil); err == nil {
		t.Fatal("missing inputs admitted")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	request, output := filepath.Join(dir, "request.json"), filepath.Join(dir, "receipt.json")
	args := []string{"--request", request, "--connection-file", filepath.Join(dir, "missing-connection"), "--output", output}
	for _, raw := range []string{
		`{"schema_version":1,"kind":"noc.physical-quarantine-request","unknown":true}`,
		`{"schema_version":1,"schema_version":1,"kind":"noc.physical-quarantine-request"}`,
		`{"schema_version":2,"kind":"noc.physical-quarantine-request"}`,
		`{"schema_version":1,"kind":"noc.physical-quarantine-request","checkpoints":[]}`,
		`{"schema_version":1,"kind":"noc.physical-quarantine-request","checkpoints":[{"workspace_id":"70000000-0000-4000-8000-000000000001"}]}`,
	} {
		if err := os.WriteFile(request, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if err := physicalRecoveryCommand(context.Background(), name, args); err == nil {
			t.Fatal("untrusted quarantine admitted")
		}
		if _, err := os.Lstat(output); !os.IsNotExist(err) {
			t.Fatal("refusal published a receipt")
		}
	}
	retained := []byte("preserved original receipt")
	if err := os.WriteFile(output, retained, 0600); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), name, args); err == nil {
		t.Fatal("existing output admitted")
	}
	raw, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(raw, retained) {
		t.Fatal("original receipt overwritten", err)
	}
}
