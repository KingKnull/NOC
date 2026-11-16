package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalCLIBaseCommandsRejectMissingUnsafeAndFalseSources(t *testing.T) {
	for _, name := range []string{"physical-base-capture", "physical-base-seal", "physical-base-verify"} {
		if err := physicalBaseCommand(context.Background(), name, []string{"-h"}); err != nil {
			t.Fatal(err)
		}
		if err := physicalBaseCommand(context.Background(), name, nil); err == nil {
			t.Fatal("base command accepted missing inputs")
		}
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "base")
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".source.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "manifest")
	if err := physicalBaseCommand(context.Background(), "physical-base-seal", []string{"--directory", base, "--pg-bin", "/usr/lib/postgresql/17/bin", "--key", filepath.Join(dir, "absent-key"), "--output", output}); err == nil {
		t.Fatal("false base source was sealed")
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatal("failed sealing produced an artifact")
	}
	if err := physicalBaseCommand(context.Background(), "physical-base-capture", []string{"--directory", base, "--pg-bin", "/usr/lib/postgresql/17/bin", "--connection-file", filepath.Join(dir, "absent-credential"), "--reason", "fixture"}); err == nil {
		t.Fatal("capture reused an existing base directory")
	}
}
