package logcollector

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Script execution is injected solely by tests; production requires a pinned
// root-owned ELF and rejects scripts and writable path components.
func fixtureJournalCommand(r *JournalReader) {
	r.command = func(ctx context.Context, args []string) (*exec.Cmd, io.Closer, error) {
		return exec.CommandContext(ctx, r.Input.JournalctlPath, args...), io.NopCloser(strings.NewReader("")), nil
	}
}

func TestJournalRejectsUntrustedHelper(t *testing.T) {
	s := testStore(t, testOptions(t))
	script := filepath.Join(t.TempDir(), "helper")
	write(t, script, []byte("#!/bin/sh\necho executed\n"))
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	r, err := NewJournalReader(s, JournalInput{ID: "j", Since: "2026-11-15T00:00:00Z", Mode: "backfill", JournalctlPath: script})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := r.Poll(context.Background(), 1); n != 0 || err == nil || len(pending(t, s)) != 0 {
		t.Fatal(n, err)
	}
}

func TestJournalBlankOutputHasIndependentByteBudget(t *testing.T) {
	s := testStore(t, testOptions(t))
	script := filepath.Join(t.TempDir(), "blank-helper")
	write(t, script, []byte("#!/usr/bin/python3\nimport sys,time\nsys.stdout.write('\\n'*300000)\nsys.stdout.flush()\ntime.sleep(10)\n"))
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	r, err := NewJournalReader(s, JournalInput{ID: "j", Since: "2026-11-15T00:00:00Z", Mode: "backfill", JournalctlPath: script})
	if err != nil {
		t.Fatal(err)
	}
	fixtureJournalCommand(r)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := time.Now()
	if n, err := r.Poll(ctx, 1); n != 0 || err == nil || err.Error() != "journal_stream_byte_limit" || time.Since(started) >= 2*time.Second || len(pending(t, s)) != 0 {
		t.Fatal("blank output was unbounded or became an original", n, err)
	}
}

func TestJournalEnvironmentAndDescendantCancellation(t *testing.T) {
	s := testStore(t, testOptions(t))
	dir := t.TempDir()
	script, pidFile := filepath.Join(dir, "helper"), filepath.Join(dir, "child")
	write(t, script, []byte("#!/usr/bin/python3\nimport os,sys,time,json\nassert 'LD_PRELOAD' not in os.environ and 'PYTHONPATH' not in os.environ\npid=os.fork()\nif pid==0:\n time.sleep(60)\n sys.exit(0)\nwith open(sys.argv[1],'w') as f: f.write(str(pid))\nprint(json.dumps({'__CURSOR':'c','_BOOT_ID':'b','MESSAGE':'owned fixture'}),flush=True)\nos.waitpid(pid,0)\n"))
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LD_PRELOAD", "/nonexistent/injected")
	t.Setenv("PYTHONPATH", dir)
	r, err := NewJournalReader(s, JournalInput{ID: "j", Since: "2026-11-15T00:00:00Z", Mode: "backfill", JournalctlPath: script})
	if err != nil {
		t.Fatal(err)
	}
	r.command = func(ctx context.Context, args []string) (*exec.Cmd, io.Closer, error) {
		return exec.CommandContext(ctx, script, pidFile), io.NopCloser(strings.NewReader("")), nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := r.Poll(ctx, 8); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	var pid int
	for time.Now().Before(deadline) {
		if raw, e := os.ReadFile(pidFile); e == nil {
			pid, _ = strconv.Atoi(string(raw))
			if pid > 0 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid < 1 {
		t.Fatal("fixture descendant did not start")
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	// The helper writes its child PID before printing the event. Process
	// readiness does not establish durable admission; cancellation there can
	// legitimately prevent Enqueue without advancing the journal cursor.
	// Synchronize with the actual retained original before testing that
	// descendant cancellation preserves an admitted event.
	admitted := false
	for time.Now().Before(deadline) {
		if len(pending(t, s)) == 1 {
			admitted = true
			break
		}
		select {
		case err := <-done:
			t.Fatal("journal exited before original admission", err)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !admitted {
		t.Fatal("fixture original was not durably admitted")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("journal cancellation did not reap helper")
	}
	// A killed orphan may briefly remain a zombie until the host reaps it, and
	// the sampled /proc entry can show a mid-exit run state for a few
	// milliseconds; require death or zombie within a bounded settle window.
	deadline = time.Now().Add(2 * time.Second)
	for {
		raw, e := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if e != nil {
			if !errors.Is(e, os.ErrNotExist) && !errors.Is(e, syscall.ESRCH) {
				t.Fatal(e)
			}
			break
		}
		if strings.Contains(string(raw), ") Z ") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("journal descendant survived cancellation: %s", strings.TrimSpace(string(raw)))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pending(t, s)) != 1 {
		t.Fatal("original lost during cancellation")
	}
}
