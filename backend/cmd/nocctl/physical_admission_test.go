package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalCLIAdmissionRequestBoundsAndNoOutput(t *testing.T) {
	if !isPhysicalRecoveryCommand("physical-admission-check") {
		t.Fatal("admission dispatch does not bypass deployment secret loading")
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-admission-check", []string{"-h"}); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-admission-check", nil); err == nil {
		t.Fatal("missing admission request accepted")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	request, output := filepath.Join(dir, "request.json"), filepath.Join(dir, "check.json")
	for _, raw := range []string{
		`{"schema_version":1,"kind":"noc.physical-admission-request","unknown":true}`,
		`{"schema_version":1,"schema_version":1,"kind":"noc.physical-admission-request"}`,
		`{"schema_version":2,"kind":"noc.physical-admission-request"}`,
		`{"schema_version":1,"kind":"noc.physical-admission-request","bundle":"/absent","inventory":"/absent","reference_log":"/absent","inspection_log":"/absent"}`,
	} {
		if err := os.WriteFile(request, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if err := physicalAdmissionCommand(context.Background(), []string{"--request", request, "--output", output}); err == nil {
			t.Fatal("invalid/untrusted request accepted")
		}
		if _, err := os.Lstat(output); !os.IsNotExist(err) {
			t.Fatal("failed admission produced an output")
		}
	}
	retained := []byte("preserved existing completion")
	if err := os.WriteFile(output, retained, 0600); err != nil {
		t.Fatal(err)
	}
	if err := physicalAdmissionCommand(context.Background(), []string{"--request", request, "--output", output}); err == nil {
		t.Fatal("existing completion admitted")
	}
	after, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(after, retained) {
		t.Fatal("existing completion overwritten", err)
	}
}
