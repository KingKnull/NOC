package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalCLIReviewStrictInputsAndNoFalseOutput(t *testing.T) {
	for _, operation := range []string{"physical-review", "physical-review-seal", "physical-review-verify", "physical-review-check"} {
		t.Run(operation, func(t *testing.T) {
			if !isPhysicalRecoveryCommand(operation) {
				t.Fatal("loads deployment credentials")
			}
			if err := physicalRecoveryCommand(context.Background(), operation, []string{"-h"}); err != nil {
				t.Fatal(err)
			}
			if err := physicalRecoveryCommand(context.Background(), operation, nil); err == nil {
				t.Fatal("missing origins accepted")
			}
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			request, output := filepath.Join(dir, "request.json"), filepath.Join(dir, "output.json")
			if err := os.WriteFile(request, []byte(`{"schema_version":1,"kind":"noc.physical-quarantine-request","checkpoints":[]}`), 0600); err != nil {
				t.Fatal(err)
			}
			if err := physicalRecoveryCommand(context.Background(), operation, []string{"--request", request, "--output", output}); err == nil {
				t.Fatal("untrusted review accepted")
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatal("refusal published output")
			}
		})
	}
}
