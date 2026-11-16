package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalCLIArchiveMissingInputsAndExclusiveOutputs(t *testing.T) {
	for _, name := range []string{"physical-archive-publish", "physical-archive-seal", "physical-archive-verify", "physical-archive-extract"} {
		if !isPhysicalRecoveryCommand(name) {
			t.Fatal("archive command not dispatched before secret loading")
		}
		if err := physicalArchiveCommand(context.Background(), name, []string{"-h"}); err != nil {
			t.Fatal(err)
		}
		if err := physicalArchiveCommand(context.Background(), name, nil); err == nil {
			t.Fatal("missing archive inputs accepted")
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
	args := []string{"--directory", base, "--base-manifest", filepath.Join(dir, "absent"), "--base-key", filepath.Join(dir, "absent-key"), "--expected-base-sha256", "invalid", "--storage-key", filepath.Join(dir, "absent-secret"), "--pg-bin", "/usr/lib/postgresql/17/bin", "--base-directory", base, "--wal-directory", base, "--end-lsn", "0/1000000", "--reason", "fixture"}
	if err := physicalArchiveCommand(context.Background(), "physical-archive-publish", args); err == nil {
		t.Fatal("publication reused existing destination")
	}
	if _, err := os.Stat(filepath.Join(base, "archive-source.json")); !os.IsNotExist(err) {
		t.Fatal("failed CLI published source")
	}
}
