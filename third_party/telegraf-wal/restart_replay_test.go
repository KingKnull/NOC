package wal

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// WAL entries are opaque. These fixtures model arrival order, not Telegraf wire encoding.
func TestTEL021SyncedReplayAfterProcessExit(t *testing.T) {
	const latest = "cpu host=fixture idle=12 1795169700123456789"
	entries := []string{"acknowledged-prefix", latest, "cpu host=fixture idle=5 1795169600123456789", latest}
	// Force rotation so replay traverses segment boundaries as well as the active tail.
	opts := &Options{SegmentSize: 16, NoSync: false}
	if os.Getenv("TEL021_WAL_CHILD") == "write" {
		log, err := Open("spool", opts)
		if err != nil {
			t.Fatal(err)
		}
		for i, entry := range entries {
			if err := log.Write(uint64(i+1), []byte(entry)); err != nil {
				t.Fatal(err)
			}
		}
		if err := log.TruncateFront(2); err != nil {
			t.Fatal(err)
		}
		// Exit without Close: recovery must not rely on graceful writer shutdown.
		os.Exit(0)
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestTEL021SyncedReplayAfterProcessExit$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TEL021_WAL_CHILD=write")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("writer failed: %v: %s", err, out)
	}
	log, err := Open(filepath.Join(dir, "spool"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if first, err := log.FirstIndex(); err != nil || first != 2 {
		t.Fatalf("first=%d err=%v", first, err)
	}
	if last, err := log.LastIndex(); err != nil || last != uint64(len(entries)) {
		t.Fatalf("last=%d err=%v", last, err)
	}
	for i, want := range entries[1:] {
		index := uint64(i + 2)
		got, err := log.Read(index)
		if err != nil || string(got) != want {
			t.Fatalf("entry %d: got %q err=%v; want %q", index, got, err, want)
		}
	}
}
