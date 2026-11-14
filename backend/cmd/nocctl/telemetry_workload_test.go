package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"noc.local/platform/internal/evidence"
)

func TestTelemetryWorkloadCommandPrivateExactAndExclusive(t *testing.T) {
	folder := t.TempDir()
	raw, err := os.ReadFile("../../../deployment/telemetry-workload.example.json")
	if err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(folder, "input.json"), filepath.Join(folder, "output.json")
	if err = os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--input", input, "--output", output, "--expected-sha256", evidence.Hash(raw)}
	fit, err := telemetryWorkloadCommand(args)
	if err != nil || !fit {
		t.Fatal(fit, err)
	}
	result, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(output)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	var report map[string]any
	if json.Unmarshal(result, &report) != nil || report["input_sha256"] != evidence.Hash(raw) || report["production_ready"] != false || report["full_g1_accepted"] != false {
		t.Fatal(string(result))
	}
	if _, err := telemetryWorkloadCommand(args); err == nil {
		t.Fatal("existing report overwritten")
	}
	unchanged, _ := os.ReadFile(output)
	if string(unchanged) != string(result) {
		t.Fatal("existing evidence changed")
	}
	entries, _ := os.ReadDir(folder)
	if len(entries) != 2 {
		t.Fatal("temporary artifacts leaked", entries)
	}
}

func TestTelemetryWorkloadCommandRejectsChangedHashUnsafeInputAndUnknownOptions(t *testing.T) {
	folder := t.TempDir()
	input, output := filepath.Join(folder, "input.json"), filepath.Join(folder, "output.json")
	raw, err := os.ReadFile("../../../deployment/telemetry-workload.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = telemetryWorkloadCommand([]string{"--input", input, "--output", output, "--expected-sha256", strings.Repeat("0", 64)}); err == nil {
		t.Fatal("wrong input hash accepted")
	}
	linked := filepath.Join(folder, "linked")
	if err = os.Symlink(input, linked); err != nil {
		t.Fatal(err)
	}
	if _, err = telemetryWorkloadCommand([]string{"--input", linked, "--output", output}); err == nil {
		t.Fatal("symlink input accepted")
	}
	fifo := filepath.Join(folder, "fifo")
	if err = syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = telemetryWorkloadCommand([]string{"--input", fifo, "--output", output}); err == nil {
		t.Fatal("FIFO input accepted")
	}
	if _, err = telemetryWorkloadCommand([]string{"--input", input, "--output", output, "extra"}); err == nil {
		t.Fatal("extra positional accepted")
	}
	if _, err = telemetryWorkloadCommand([]string{"--input", input, "--output", output, "--bypass"}); err == nil {
		t.Fatal("unknown option accepted")
	}
	if _, err = telemetryWorkloadCommand([]string{"--help"}); err != flag.ErrHelp {
		t.Fatal(err)
	}
	if _, err = os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("failed command published report")
	}
}

func TestTelemetryWorkloadInputStabilityRejectsContentAndModeChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	after, _ := os.Stat(path)
	if !workloadInputStable(before, after) {
		t.Fatal("stable input rejected")
	}
	if err := os.WriteFile(path, []byte("changed input"), 0600); err != nil {
		t.Fatal(err)
	}
	after, _ = os.Stat(path)
	if workloadInputStable(before, after) {
		t.Fatal("changed input accepted")
	}
	before = after
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	after, _ = os.Stat(path)
	if workloadInputStable(before, after) {
		t.Fatal("changed mode accepted")
	}
}
