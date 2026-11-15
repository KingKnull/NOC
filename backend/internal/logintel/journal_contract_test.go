package logintel

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"syscall"
	"testing"
	"time"
)

const journalTestWorkspace = "10000000-0000-4000-8000-000000000001"
const journalTestEventID = "20000000-0000-4000-8000-000000000001"

func journalTestOptions(t *testing.T) JournalOptions {
	t.Helper()
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	return JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{0x42}, 32), MaxBytes: 8 << 20, MaxEvents: 100}
}

func openTestJournal(t *testing.T, opts JournalOptions) *Journal {
	t.Helper()
	j, err := NewJournal(opts)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func journalTestEvent(t *testing.T, id string, raw []byte) Event {
	t.Helper()
	e, err := Normalize(raw, NormalizeOptions{EventID: id, WorkspaceID: journalTestWorkspace, Site: "tripoli", SourceID: "30000000-0000-4000-8000-000000000001", SourceName: "linux-one", ReceivedAt: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestJournalSurvivesWriterProcessExit(t *testing.T) {
	opts := journalTestOptions(t)
	command := exec.Command(os.Args[0], "-test.run=^TestJournalSubprocessWriter$")
	command.Env = append(os.Environ(), "NOC_LOG_JOURNAL_TEST_DIR="+opts.Directory)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("writer subprocess failed: %v\n%s", err, output)
	}
	// A new process and a newly opened journal must recover the exact record.
	j := openTestJournal(t, opts)
	got, err := j.Get(context.Background(), Scope{WorkspaceID: journalTestWorkspace, Sites: []string{"tripoli"}}, journalTestEventID)
	if err != nil {
		t.Fatal(err)
	}
	want := journalTestEvent(t, journalTestEventID, []byte("protected password=sentinel-secret\n"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened journal changed accepted event: got %+v want %+v", got, want)
	}
	path, err := j.path(journalTestWorkspace, journalTestEventID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("sentinel-secret")) || bytes.Contains(raw, []byte(want.RawBase64)) {
		t.Fatal("protected source bytes are stored in plaintext")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("journal record is not private: info=%v err=%v", info, err)
	}
}

func TestJournalSubprocessWriter(t *testing.T) {
	directory := os.Getenv("NOC_LOG_JOURNAL_TEST_DIR")
	if directory == "" {
		return
	}
	opts := JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{0x42}, 32), MaxBytes: 8 << 20, MaxEvents: 100}
	j := openTestJournal(t, opts)
	e := journalTestEvent(t, journalTestEventID, []byte("protected password=sentinel-secret\n"))
	if _, duplicate, err := j.Put(context.Background(), e); err != nil || duplicate {
		t.Fatalf("writer failed durable publication: duplicate=%v err=%v", duplicate, err)
	}
	// Exit immediately, without relying on an application shutdown flush.
	os.Exit(0)
}

func TestJournalRetryAndSeparateIdenticalOccurrences(t *testing.T) {
	j := openTestJournal(t, journalTestOptions(t))
	ctx := context.Background()
	one := journalTestEvent(t, journalTestEventID, []byte("identical legitimate message"))
	if _, duplicate, err := j.Put(ctx, one); err != nil || duplicate {
		t.Fatalf("first event: duplicate=%v err=%v", duplicate, err)
	}
	retry := one
	retry.ReceivedTimestamp = one.ReceivedTimestamp.Add(time.Hour)
	stored, duplicate, err := j.Put(ctx, retry)
	if err != nil || !duplicate || !stored.ReceivedTimestamp.Equal(one.ReceivedTimestamp) {
		t.Fatalf("retry replaced original receipt: duplicate=%v err=%v event=%+v", duplicate, err, stored)
	}
	two := journalTestEvent(t, "20000000-0000-4000-8000-000000000002", []byte("identical legitimate message"))
	if _, duplicate, err := j.Put(ctx, two); err != nil || duplicate {
		t.Fatalf("separate occurrence was deduplicated by message: duplicate=%v err=%v", duplicate, err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.Events != 2 {
		t.Fatalf("wrong occurrence count: %+v err=%v", usage, err)
	}
	for _, field := range []string{"content", "source", "site"} {
		t.Run(field, func(t *testing.T) {
			changed := one
			switch field {
			case "content":
				changed = journalTestEvent(t, journalTestEventID, []byte("changed content"))
			case "source":
				changed.SourceID = "30000000-0000-4000-8000-000000000002"
			case "site":
				changed.Site = "benghazi"
			}
			if _, duplicate, err := j.Put(ctx, changed); !errors.Is(err, ErrIdentityConflict) || duplicate {
				t.Fatalf("conflicting identity accepted: duplicate=%v err=%v", duplicate, err)
			}
		})
	}
}

func TestJournalScopeAndCiphertextBinding(t *testing.T) {
	opts := journalTestOptions(t)
	j := openTestJournal(t, opts)
	ctx := context.Background()
	e := journalTestEvent(t, journalTestEventID, []byte("workspace private"))
	if _, _, err := j.Put(ctx, e); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []Scope{{WorkspaceID: "10000000-0000-4000-8000-000000000002"}, {WorkspaceID: journalTestWorkspace, Sites: []string{"benghazi"}}, {WorkspaceID: "../"}} {
		if _, err := j.Get(ctx, scope, e.EventID); !errors.Is(err, ErrEventNotFound) {
			t.Fatalf("unauthorized scope disclosed a record: scope=%+v err=%v", scope, err)
		}
	}
	original, err := j.path(journalTestWorkspace, journalTestEventID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	reboundID := "20000000-0000-4000-8000-000000000002"
	rebound, err := j.path(journalTestWorkspace, reboundID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rebound, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Get(ctx, Scope{WorkspaceID: journalTestWorkspace}, reboundID); err == nil {
		t.Fatal("ciphertext was accepted under a different event identity")
	}
	opts.Key = bytes.Repeat([]byte{0x43}, 32)
	wrongKeyJournal, err := NewJournal(opts)
	// Startup may validate an encrypted quota or recovery envelope before any
	// event read. Both early failure and authenticated read rejection fail closed.
	if err == nil {
		if _, err := wrongKeyJournal.Get(ctx, Scope{WorkspaceID: journalTestWorkspace}, journalTestEventID); err == nil {
			t.Fatal("journal accepted a record under the wrong encryption key")
		}
	}
}

func TestJournalRejectsTamperingAndTruncation(t *testing.T) {
	for _, mutation := range []string{"tamper", "truncate"} {
		t.Run(mutation, func(t *testing.T) {
			j := openTestJournal(t, journalTestOptions(t))
			e := journalTestEvent(t, journalTestEventID, []byte("preserved source record"))
			if _, _, err := j.Put(context.Background(), e); err != nil {
				t.Fatal(err)
			}
			path, _ := j.path(e.WorkspaceID, e.EventID)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if mutation == "tamper" {
				raw[len(raw)-1] ^= 0x01
			} else {
				raw = raw[:3]
			}
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := j.Get(context.Background(), Scope{WorkspaceID: e.WorkspaceID}, e.EventID); err == nil {
				t.Fatal("corrupt ciphertext returned an event")
			}
			if _, duplicate, err := j.Put(context.Background(), e); err == nil || duplicate {
				t.Fatalf("retry silently replaced a corrupt record: duplicate=%v err=%v", duplicate, err)
			}
		})
	}
}

func TestJournalCapacityAndDiskReserveRejectBeforePublication(t *testing.T) {
	ctx := context.Background()
	for _, limit := range []string{"events", "bytes", "filesystem_reserve"} {
		t.Run(limit, func(t *testing.T) {
			opts := journalTestOptions(t)
			raw := []byte("bounded record")
			expectedEvents := 1
			switch limit {
			case "events":
				opts.MaxEvents = 1
			case "bytes":
				opts.MaxBytes = 1 << 20
				raw = bytes.Repeat([]byte{'x'}, 200<<10)
			case "filesystem_reserve":
				var fs syscall.Statfs_t
				if err := syscall.Statfs(opts.Directory, &fs); err != nil {
					t.Fatal(err)
				}
				// Reserve the entire filesystem so unrelated concurrent disk
				// activity cannot make this rejection fixture nondeterministic.
				opts.ReserveBytes = fs.Blocks * uint64(fs.Bsize)
				expectedEvents = 0
			}
			j := openTestJournal(t, opts)
			first := journalTestEvent(t, journalTestEventID, raw)
			if expectedEvents == 1 {
				if _, _, err := j.Put(ctx, first); err != nil {
					t.Fatal(err)
				}
				if _, duplicate, err := j.Put(ctx, first); err != nil || !duplicate {
					t.Fatalf("capacity prevented retry lookup: duplicate=%v err=%v", duplicate, err)
				}
			}
			denied := journalTestEvent(t, "20000000-0000-4000-8000-000000000002", raw)
			if _, duplicate, err := j.Put(ctx, denied); !errors.Is(err, ErrCapacity) || duplicate {
				t.Fatalf("unsafe acceptance: duplicate=%v err=%v", duplicate, err)
			}
			if _, err := j.Get(ctx, Scope{WorkspaceID: denied.WorkspaceID}, denied.EventID); !errors.Is(err, ErrEventNotFound) {
				t.Fatalf("rejected event was published: %v", err)
			}
			usage, err := j.Usage(ctx)
			if err != nil || usage.Events != expectedEvents || usage.Bytes > opts.MaxBytes {
				t.Fatalf("capacity accounting changed on rejection: %+v err=%v", usage, err)
			}
		})
	}
}

func TestJournalConcurrentHandlesPublishOneIdentity(t *testing.T) {
	opts := journalTestOptions(t)
	one, two := openTestJournal(t, opts), openTestJournal(t, opts)
	e := journalTestEvent(t, journalTestEventID, []byte("retry arriving through two processes"))
	var wg sync.WaitGroup
	type outcome struct {
		duplicate bool
		err       error
	}
	results := make(chan outcome, 16)
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			j := one
			if index%2 != 0 {
				j = two
			}
			_, duplicate, err := j.Put(context.Background(), e)
			results <- outcome{duplicate, err}
		}(i)
	}
	wg.Wait()
	close(results)
	publications := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if !result.duplicate {
			publications++
		}
	}
	if publications != 1 {
		t.Fatalf("concurrent retries published %d copies", publications)
	}
	usage, err := one.Usage(context.Background())
	if err != nil || usage.Events != 1 {
		t.Fatalf("concurrent usage %+v err=%v", usage, err)
	}
}

func TestJournalStartupDeadlinePreservesOriginalAndCanRetry(t *testing.T) {
	opts := journalTestOptions(t)
	j := openTestJournal(t, opts)
	e := journalTestEvent(t, journalTestEventID, []byte("retained original across startup timeout"))
	if _, _, err := j.Put(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	quotaPath := filepath.Join(opts.Directory, ".quota")
	before, err := os.ReadFile(quotaPath)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(opts.Directory, ".lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	opts.StartupTimeout = 30 * time.Millisecond
	started := time.Now()
	if _, err := NewJournal(opts); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("startup ignored its deadline: %v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("startup lock ignored configured deadline")
	}
	after, err := os.ReadFile(quotaPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed startup changed retained quota")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	opts.StartupTimeout = time.Second
	reopened := openTestJournal(t, opts)
	got, err := reopened.Get(context.Background(), Scope{WorkspaceID: e.WorkspaceID}, e.EventID)
	if err != nil || got.RawSHA256 != e.RawSHA256 || got.RawBase64 != e.RawBase64 {
		t.Fatal("startup retry lost retained original", err)
	}
	for _, timeout := range []time.Duration{-time.Second, 11 * time.Minute} {
		opts.StartupTimeout = timeout
		if _, err := NewJournal(opts); err == nil {
			t.Fatal("unbounded startup timeout accepted")
		}
	}
}

func TestJournalLockContentionHonorsCancellation(t *testing.T) {
	opts := journalTestOptions(t)
	j := openTestJournal(t, opts)
	lock, err := os.OpenFile(filepath.Join(opts.Directory, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, _, err = j.Put(ctx, journalTestEvent(t, journalTestEventID, []byte("lock contention")))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("canceled request reached acceptance: %v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("lock contention ignored request deadline")
	}
}
