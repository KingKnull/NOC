package logcollector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// This opt-in test starts only a uniquely named, test-owned user service. It
// neither changes system services nor reads unrelated host journal sources.
func TestJournalInstalledUserServiceCursorRestart(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_SYSTEMD") != "disposable-user-unit" {
		t.Skip("requires an explicitly selected disposable user-unit systemd lab")
	}
	if os.Geteuid() == 0 {
		t.Fatal("non-root user manager required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	unit := "noc-sentinel-journal-" + id + ".service"
	marker := "SENTINEL_DISPOSABLE_JOURNAL_" + id
	since := time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
	code := "import sys,time;print(sys.argv[1]+' first',flush=True);time.sleep(2);print(sys.argv[1]+' second',flush=True);time.sleep(8)"
	command := exec.CommandContext(ctx, "/usr/bin/systemd-run", "--user", "--quiet", "--unit="+unit,
		"--property=Type=exec", "--property=RuntimeMaxSec=15", "--property=CollectMode=inactive-or-failed",
		"/usr/bin/python3", "-u", "-c", code, marker)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("owned user-unit start failed: %v %s", err, out)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if out, err := exec.CommandContext(cleanupCtx, "/usr/bin/systemctl", "--user", "stop", unit).CombinedOutput(); err != nil {
			t.Errorf("owned user-unit stop failed: %v %s", err, out)
		}
		out, _ := exec.CommandContext(cleanupCtx, "/usr/bin/systemctl", "--user", "is-active", unit).CombinedOutput()
		if bytes.Equal(bytes.TrimSpace(out), []byte("active")) {
			t.Error("owned user unit remains active")
		}
	})
	opts := testOptions(t)
	store := testStore(t, opts)
	input := JournalInput{ID: "owned-user-unit", UserUnits: []string{unit}, Since: since, Mode: "live_recovery", JournalctlPath: "/usr/bin/journalctl"}
	reader, err := NewJournalReader(store, input)
	if err != nil {
		t.Fatal(err)
	}
	wait := func(reader *JournalReader, store *Store, message string) {
		t.Helper()
		for {
			if _, err := reader.Poll(ctx, 1); err != nil {
				t.Fatal("actual journal polling failed", err)
			}
			for _, event := range pending(t, store) {
				var record map[string]any
				if json.Unmarshal(original(t, event), &record) == nil && record["MESSAGE"] == message {
					return
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("owned journal entry did not arrive")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	wait(reader, store, marker+" first")
	first := pending(t, store)
	if len(first) < 1 {
		t.Fatal("missing selected journal entries")
	}
	validate := func(event Event) string {
		t.Helper()
		var record map[string]any
		raw := original(t, event)
		if json.Unmarshal(raw, &record) != nil || (record["_SYSTEMD_USER_UNIT"] != unit && record["USER_UNIT"] != unit) || record["_UID"] != strconv.Itoa(os.Geteuid()) || record["__CURSOR"] != event.Checkpoint.Cursor || record["_BOOT_ID"] != event.Checkpoint.BootID || Hash(raw) != event.RawSHA256 {
			t.Fatal("journal source/original/cursor/boot binding changed")
		}
		message, _ := record["MESSAGE"].(string)
		return message
	}
	originals := map[string][]byte{}
	for _, event := range first {
		validate(event)
		originals[event.EventID] = original(t, event)
	}
	store.Close()
	store = testStore(t, opts)
	retained := pending(t, store)
	if len(retained) != len(first) {
		t.Fatal("reopen changed exact journal original")
	}
	for _, event := range retained {
		if !bytes.Equal(originals[event.EventID], original(t, event)) {
			t.Fatal("reopen changed exact journal bytes or occurrence")
		}
	}
	reader, err = NewJournalReader(store, input)
	if err != nil {
		t.Fatal(err)
	}
	wait(reader, store, marker+" second")
	events := pending(t, store)
	if len(events) <= len(first) {
		t.Fatal("restart duplicated or lost journal occurrence")
	}
	counts := map[string]int{}
	ids := map[string]bool{}
	for _, event := range events {
		counts[validate(event)]++
		if ids[event.EventID] || event.Generation != first[0].Generation {
			t.Fatal("journal cursor/generation did not resume uniquely")
		}
		ids[event.EventID] = true
	}
	if counts[marker+" first"] != 1 || counts[marker+" second"] != 1 {
		t.Fatal("restart duplicated or lost stdout messages")
	}
	if n, err := reader.Poll(ctx, 8); n != 0 || err != nil {
		t.Fatal("settled journal replay duplicated events", n, err)
	}
	fmt.Printf("SENTINEL_SYSTEMD_JOURNAL %s originals=%d messages=2\n", unit, len(events))
}
