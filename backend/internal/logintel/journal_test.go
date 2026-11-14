package logintel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func protectedTestID(n int) string { return fmt.Sprintf("20000000-0000-4000-8000-%012x", n) }
func protectedTestOptions(t *testing.T) JournalOptions {
	t.Helper()
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	return JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{0x59}, 32), MaxBytes: 32 << 20, MaxEvents: 1000}
}
func protectedTestEvent(t *testing.T, id, ws string, raw []byte) Event {
	t.Helper()
	e, err := Normalize(raw, NormalizeOptions{EventID: id, WorkspaceID: ws, Site: "site-one", SourceID: "test-source", ReceivedAt: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func protectedTestJournal(t *testing.T, opts JournalOptions) *Journal {
	t.Helper()
	j, err := NewJournal(opts)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJournalWorkspaceQuotaAcrossHandlesAndRestart(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	opts.MaxWorkspaceEvents = 2
	one, two := protectedTestJournal(t, opts), protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	other := "10000000-0000-4000-8000-000000000002"
	for i, j := range []*Journal{one, two} {
		if _, _, err := j.Put(ctx, protectedTestEvent(t, protectedTestID(i+1), ws, []byte("per-workspace budget"))); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := two.Put(ctx, protectedTestEvent(t, protectedTestID(3), ws, []byte("blocked"))); !errors.Is(err, ErrCapacity) {
		t.Fatal("workspace quota bypassed", err)
	}
	if _, _, err := one.Put(ctx, protectedTestEvent(t, protectedTestID(3), other, []byte("healthy workspace"))); err != nil {
		t.Fatal("one workspace consumed another workspace's allocation", err)
	}
	reopened := protectedTestJournal(t, opts)
	usage, err := reopened.WorkspaceUsage(ctx, ws)
	if err != nil || usage.Events != 2 || usage.MaxEvents != 2 {
		t.Fatalf("scope quota restart mismatch %+v %v", usage, err)
	}
	global, err := two.Usage(ctx)
	if err != nil || global.Events != 3 {
		t.Fatalf("cross-handle durable accounting %+v %v", global, err)
	}
}

func TestJournalRecoversSyncedUnpublishedOriginal(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	event := protectedTestEvent(t, protectedTestID(1), ws, []byte("unconfirmed source record"))
	plain, _ := json.Marshal(event)
	raw, err := j.encryptProtected(plain, ws+"/"+event.EventID)
	if err != nil {
		t.Fatal(err)
	}
	err = j.withLock(ctx, func() error {
		if err := j.reserveQuota(ctx, ws, int64(len(raw)), false); err != nil {
			return err
		}
		dir := filepath.Join(opts.Directory, ws)
		if err := ensurePrivateDirectory(dir); err != nil {
			return err
		}
		file, err := os.CreateTemp(dir, ".publish-"+event.EventID+"-")
		if err != nil {
			return err
		}
		if _, err = file.Write(raw); err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return syncDirectory(dir)
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened := protectedTestJournal(t, opts)
	got, err := reopened.Get(ctx, Scope{WorkspaceID: ws}, event.EventID)
	if err != nil || got.RawSHA256 != event.RawSHA256 {
		t.Fatalf("synced unconfirmed original was lost %+v %v", got, err)
	}
	usage, err := reopened.Usage(ctx)
	if err != nil || usage.Events != 1 || usage.UnconfirmedFiles != 0 {
		t.Fatalf("crash recovery double-counted temporary %+v %v", usage, err)
	}
	entries, err := os.ReadDir(filepath.Join(opts.Directory, ws))
	if err != nil || len(entries) != 1 {
		t.Fatalf("verified original left duplicate temps %v %v", entries, err)
	}
}

func TestJournalPreservesAndChargesUnknownLegacyTemporary(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	dir := filepath.Join(opts.Directory, ws)
	if err := ensurePrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".publish-legacy-unknown-identity")
	original := []byte("opaque unconfirmed legacy ciphertext")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := j.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.UnconfirmedFiles != 1 || usage.Bytes != int64(len(original)) {
		t.Fatalf("legacy bytes were ignored %+v %v", usage, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("sole legacy original was deleted or changed")
	}
}

func TestJournalReservationCrashReclaimsOnlyUnpublishedSlots(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	if err := j.withLock(ctx, func() error { return j.reserveQuota(ctx, ws, 1024, false) }); err != nil {
		t.Fatal(err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.Events != 1 {
		t.Fatal("reservation not durable")
	}
	reopened := protectedTestJournal(t, opts)
	usage, err = reopened.Usage(ctx)
	if err != nil || usage.Events != 0 || usage.Bytes != 0 {
		t.Fatalf("unused reservation not reconciled %+v %v", usage, err)
	}
}

func TestJournalProtectedNumericFieldsRemainExact(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	event := protectedTestEvent(t, protectedTestID(1), ws, []byte(`{"message":"exact counter","counter":9007199254740993}`))
	if _, _, err := j.Put(ctx, event); err != nil {
		t.Fatal(err)
	}
	reopened := protectedTestJournal(t, opts)
	got, err := reopened.Get(ctx, Scope{WorkspaceID: ws}, event.EventID)
	if err != nil {
		t.Fatal(err)
	}
	number, ok := got.StructuredFields["counter"].(json.Number)
	if !ok || number.String() != "9007199254740993" {
		t.Fatalf("protected round trip rounded an integer: %v", got.StructuredFields["counter"])
	}
}

func TestJournalRejectsSpecialFilesWithoutBlocking(t *testing.T) {
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	path, _ := j.path(ws, protectedTestID(1))
	if err := ensurePrivateDirectory(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := j.Get(context.Background(), Scope{WorkspaceID: ws}, protectedTestID(1)); err == nil {
		t.Fatal("FIFO was accepted as protected event")
	}
	if time.Since(start) > time.Second {
		t.Fatal("special-file open blocked")
	}
}

func TestJournalRejectsWorkspaceDirectorySymlink(t *testing.T) {
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(opts.Directory, ws)); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Get(context.Background(), Scope{WorkspaceID: ws}, protectedTestID(1)); err == nil {
		t.Fatal("workspace ancestor symlink was followed")
	}
}

func TestJournalWrongKeyAndQuotaTamperFailStartup(t *testing.T) {
	opts := protectedTestOptions(t)
	protectedTestJournal(t, opts)
	wrong := opts
	wrong.Key = bytes.Repeat([]byte{0x60}, 32)
	if _, err := NewJournal(wrong); err == nil {
		t.Fatal("wrong key accepted protected quota")
	}
	path := filepath.Join(opts.Directory, ".quota")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJournal(opts); err == nil {
		t.Fatal("quota tamper silently reconstructed state")
	}
}

func TestJournalVerifiesOriginalHashBeforeRetry(t *testing.T) {
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	event := protectedTestEvent(t, protectedTestID(1), ws, []byte("immutable original"))
	if _, _, err := j.Put(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	event.RawBase64 = "Y2hhbmdlZA=="
	if _, duplicate, err := j.Put(context.Background(), event); err == nil || duplicate {
		t.Fatal("retry trusted caller-supplied hash without checking original bytes")
	}
}

func TestJournalRetryRecoversPendingOriginalWithoutNewReservation(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	ws := "10000000-0000-4000-8000-000000000001"
	event := protectedTestEvent(t, protectedTestID(1), ws, []byte("first unconfirmed interpretation"))
	plain, _ := json.Marshal(event)
	raw, err := j.encryptProtected(plain, ws+"/"+event.EventID)
	if err != nil {
		t.Fatal(err)
	}
	err = j.withLock(ctx, func() error {
		if err := j.reserveQuota(ctx, ws, int64(len(raw)), false); err != nil {
			return err
		}
		dir := filepath.Join(opts.Directory, ws)
		if err := ensurePrivateDirectory(dir); err != nil {
			return err
		}
		file, err := openNoFollow(filepath.Join(dir, ".publish-"+event.EventID), syscall.O_CREAT|syscall.O_EXCL|syscall.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if _, err = file.Write(raw); err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return syncDirectory(dir)
	})
	if err != nil {
		t.Fatal(err)
	}
	retry := event
	retry.ReceivedTimestamp = retry.ReceivedTimestamp.Add(time.Hour)
	retry.Timestamp = retry.Timestamp.Add(time.Hour)
	stored, duplicate, err := j.Put(ctx, retry)
	if err != nil || !duplicate || !stored.ReceivedTimestamp.Equal(event.ReceivedTimestamp) || !stored.Timestamp.Equal(event.Timestamp) {
		t.Fatalf("pending retry replaced first provenance %+v %v %v", stored, duplicate, err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.Events != 1 {
		t.Fatalf("retry reserved a second event slot %+v %v", usage, err)
	}
	reopened := protectedTestJournal(t, opts)
	stored, err = reopened.Get(ctx, Scope{WorkspaceID: ws}, event.EventID)
	if err != nil || stored.RawSHA256 != event.RawSHA256 {
		t.Fatal("pending retry could not reopen after recovery", err)
	}
}
