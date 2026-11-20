package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogAnomalyValidationWritesPrivateReportAndPreservesInputs(t *testing.T) {
	input := "../../../docs/log-intelligence/anomaly-cohort.example.json"
	output := filepath.Join(t.TempDir(), "report.json")
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := logAnomalyValidationCommand([]string{"--input", input, "--output", output}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"true_positive": 1`) || strings.Contains(string(raw), "Synthetic validation example; no operational log") {
		t.Fatal("report lacks measured outcomes or exposes raw messages")
	}
	info, err := os.Stat(output)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("report is not private")
	}
	if err := logAnomalyValidationCommand([]string{"--input", input, "--output", output}); err == nil {
		t.Fatal("existing output replaced")
	}
	after, _ := os.ReadFile(input)
	if string(before) != string(after) {
		t.Fatal("validation changed input data")
	}
	unchanged, _ := os.ReadFile(output)
	if string(raw) != string(unchanged) {
		t.Fatal("retry changed existing report")
	}
}
func TestLogAnomalyValidationRejectsUnsafeInputAndDigestMismatch(t *testing.T) {
	folder := t.TempDir()
	input := filepath.Join(folder, "input.json")
	output := filepath.Join(folder, "report.json")
	if err := os.Symlink("../../../docs/log-intelligence/anomaly-cohort.example.json", input); err != nil {
		t.Fatal(err)
	}
	if err := logAnomalyValidationCommand([]string{"--input", input, "--output", output}); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := logAnomalyValidationCommand([]string{"--input", "../../../docs/log-intelligence/anomaly-cohort.example.json", "--output", output, "--expected-sha256", strings.Repeat("0", 64)}); err == nil {
		t.Fatal("wrong source digest accepted")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("invalid input published output")
	}
}
