package sentinelcontrol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func TestJournalCapacityObservationOriginalsPendingReopenAndRetry(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "journal")
	key := bytes.Repeat([]byte{31}, 32)
	j, err := NewJournal(dir, key, 8<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	initial := j.CapacityObservation()
	if !initial.Valid || initial.Files != 0 || initial.EncryptedBytes != 0 || initial.ObservedAt.IsZero() || initial.MaxFiles != 5 || initial.MaxBytes != 8<<20 {
		t.Fatal("initial complete empty observation unavailable")
	}
	raw := []byte("explicit opaque original observation fixture")
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, journalTestEvent, raw); err != nil {
		t.Fatal(err)
	}
	first := j.CapacityObservation()
	if !first.Valid || first.Files != 1 || first.EncryptedBytes != int64(len(raw)+j.aead.NonceSize()+j.aead.Overhead()) {
		t.Fatal("confirmed original missing from observation")
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, journalTestEvent, raw); err != nil {
		t.Fatal(err)
	}
	if j.CapacityObservation() != first {
		t.Fatal("exact retry refreshed an unmeasured quota snapshot")
	}
	copy := first
	copy.Files, copy.MaxFiles, copy.Valid = 0, 0, false
	if j.CapacityObservation() != first {
		t.Fatal("caller changed the journal observation")
	}
	canonical, err := sentinelrecords.Canonical(recordJournalRequest())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.PutRecord(ctx, journalTestWS, journalTestAgent, journalTestEvent, canonical); err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(dir, ".pending-observation-fixture")
	if err := os.WriteFile(pending, []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", raw); err != nil {
		t.Fatal(err)
	}
	observed := j.CapacityObservation()
	if !observed.Valid || observed.Files != 4 || observed.PendingFiles != 1 {
		t.Fatal("pending/typed paths were not conservatively counted")
	}
	other, err := NewJournal(dir, key, 8<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000003", raw); err != nil {
		t.Fatal(err)
	}
	if j.CapacityObservation() != observed || other.CapacityObservation().Files != 5 {
		t.Fatal("other handle fabricated this handle's current observation")
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000004", raw); !errors.Is(err, ErrCapacity) {
		t.Fatal("stale observation bypassed authoritative admission", err)
	}
	full := j.CapacityObservation()
	if !full.Valid || full.Files != 5 || full.PendingFiles != 1 {
		t.Fatal("complete at-capacity scan became unknown or empty")
	}
	typed, err := j.GetRecord(ctx, journalTestWS, journalTestAgent, journalTestEvent, sentinelrecords.Hash(canonical))
	if err != nil || !bytes.Equal(typed, canonical) {
		t.Fatal("observation changed typed original", err)
	}
	got, err := j.Get(ctx, journalTestWS, journalTestAgent, journalTestEvent, sentinel.PayloadSHA256(raw))
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("observation changed sample original", err)
	}
	if got, err := os.ReadFile(pending); err != nil || string(got) != "kept" {
		t.Fatal("observation removed a conservative pending path", err)
	}
}

func TestJournalCapacityObservationUnknownScanAndRetryStayUnknown(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := NewJournal(dir, bytes.Repeat([]byte{32}, 32), 8<<20, 10)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("preserved observation fixture")
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, journalTestEvent, raw); err != nil {
		t.Fatal(err)
	}
	before := j.CapacityObservation()
	unsafe := filepath.Join(dir, "unknown-do-not-delete")
	if err := os.WriteFile(unsafe, []byte("preserved unknown file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", raw); err == nil {
		t.Fatal("unsafe scan accepted")
	}
	unknown := j.CapacityObservation()
	if unknown.Valid || !unknown.ObservedAt.Equal(before.ObservedAt) {
		t.Fatal("failed scan fabricated a fresh/valid observation")
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, journalTestEvent, raw); err != nil {
		t.Fatal(err)
	}
	if j.CapacityObservation() != unknown {
		t.Fatal("duplicate fabricated healing without a complete scan")
	}
	if got, err := os.ReadFile(unsafe); err != nil || string(got) != "preserved unknown file" {
		t.Fatal("unsafe path was removed", err)
	}
	if err := os.Remove(unsafe); err != nil {
		t.Fatal(err)
	} // Only this test-owned fixture.
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", raw); err != nil {
		t.Fatal(err)
	}
	if got := j.CapacityObservation(); !got.Valid || got.Files != 2 || got.ObservedAt.Before(before.ObservedAt) {
		t.Fatal("new complete observation did not recover")
	}
}

func TestJournalCapacityObservationPartialScanNeverInventsZero(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := NewJournal(dir, bytes.Repeat([]byte{33}, 32), 8<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, journalTestEvent, []byte("kept")); err != nil {
		t.Fatal(err)
	}
	before := j.CapacityObservation()
	for i := 0; i < 1027; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf(".pending-fixture-%d", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := j.Put(ctx, journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", []byte("new")); !errors.Is(err, ErrCapacity) {
		t.Fatal("partial over-capacity scan accepted", err)
	}
	if got := j.CapacityObservation(); got.Valid || !got.ObservedAt.Equal(before.ObservedAt) {
		t.Fatal("truncated scan became zero or a fresh complete count")
	}
}

func TestJournalCapacityObservationReadsAvoidKernelLockAndFilesystem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := NewJournal(dir, bytes.Repeat([]byte{34}, 32), 8<<20, 10)
	if err != nil {
		t.Fatal(err)
	}
	before := j.CapacityObservation()
	lock, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if err := os.WriteFile(filepath.Join(dir, "unknown-external-fixture"), []byte("not scanned"), 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan CapacityObservation, 1)
	go func() { done <- j.CapacityObservation() }()
	select {
	case got := <-done:
		if got != before {
			t.Fatal("observation read performed a filesystem scan or changed time")
		}
	case <-time.After(time.Second):
		t.Fatal("observation waited for the journal kernel lock")
	}
	if allocations := testing.AllocsPerRun(50, func() { _ = j.CapacityObservation() }); allocations != 0 {
		t.Fatal("fixed-size snapshot read allocated", allocations)
	}
}

func TestJournalCapacityObservationConcurrentCopiesAndAppend(t *testing.T) {
	j, err := NewJournal(filepath.Join(t.TempDir(), "journal"), bytes.Repeat([]byte{35}, 32), 8<<20, 200)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	errorsSeen := make(chan string, 8)
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			last := 0
			for {
				select {
				case <-done:
					return
				default:
				}
				got := j.CapacityObservation()
				if !got.Valid || got.Files < last || got.Files > 100 || got.PendingFiles != 0 || got.MaxFiles != 200 {
					errorsSeen <- "inconsistent concurrent observation"
					return
				}
				last = got.Files
			}
		}()
	}
	for i := 1; i <= 100; i++ {
		if _, err := j.Put(context.Background(), journalTestWS, journalTestAgent, fmt.Sprintf("30000000-0000-4000-8000-%012x", i), []byte("race fixture")); err != nil {
			t.Error(err)
			break
		}
	}
	close(done)
	group.Wait()
	close(errorsSeen)
	for message := range errorsSeen {
		t.Error(message)
	}
	if got := j.CapacityObservation(); !got.Valid || got.Files != 100 {
		t.Fatal("confirmed append observations were lost")
	}
}

func TestJournalCapacityObservationActualPublicationFailure(t *testing.T) {
	const environment = "NOC_NATIVE_OBSERVATION_FAULT_DIR"
	if dir := os.Getenv(environment); dir != "" {
		if !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "journal-observation-fault-") {
			t.Fatal("owned child fixture required")
		}
		j, err := NewJournal(dir, bytes.Repeat([]byte{36}, 32), 8<<20, 10)
		if err != nil {
			t.Fatal(err)
		}
		raw := []byte("preserved confirmed original")
		key, err := j.Put(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, raw)
		if err != nil {
			t.Fatal(err)
		}
		ciphertext, err := os.ReadFile(filepath.Join(dir, key+".enc"))
		if err != nil {
			t.Fatal(err)
		}
		var old syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil || old.Cur < 1024 {
			t.Fatal("child file-size prerequisite unavailable", err)
		}
		limited := old
		limited.Cur = 1024
		signal.Ignore(syscall.SIGXFSZ)
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limited); err != nil {
			t.Fatal(err)
		}
		defer syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)
		_, writeErr := j.Put(context.Background(), journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", bytes.Repeat([]byte{'x'}, 2048))
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
			t.Fatal(err)
		}
		if !errors.Is(writeErr, syscall.EFBIG) || j.CapacityObservation().Valid {
			t.Fatal("actual incomplete write fabricated a successful observation", writeErr)
		}
		preserved, err := os.ReadFile(filepath.Join(dir, key+".enc"))
		if err != nil || !bytes.Equal(preserved, ciphertext) {
			t.Fatal("publication failure changed original", err)
		}
		got, err := j.Get(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, sentinel.PayloadSHA256(raw))
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatal("original unreadable after incomplete write", err)
		}
		data, _ := json.Marshal(map[string]any{"actual_efbig": errors.Is(writeErr, syscall.EFBIG), "observation_valid": j.CapacityObservation().Valid, "original_unchanged": bytes.Equal(preserved, ciphertext), "rlimit_child_only": true})
		t.Logf("NATIVE_OBSERVATION_WRITE_FAULT %s", data)
		return
	}
	dir, err := os.MkdirTemp(t.TempDir(), "journal-observation-fault-")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestJournalCapacityObservationActualPublicationFailure$", "-test.v", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), environment+"="+dir)
	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("NATIVE_OBSERVATION_WRITE_FAULT ")) {
		t.Fatalf("isolated write-fault child failed: %v\n%s", err, output)
	}
	t.Log(string(output))
}
