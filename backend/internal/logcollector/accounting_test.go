package logcollector

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/spoolslot"
)

func abandonLogStore(t *testing.T, s *Store) {
	t.Helper()
	if err := s.lock.Close(); err != nil {
		t.Fatal(err)
	}
	s.closed = true
}

func TestLogAccountingPressureRetainsCheckpointAndRetryBytes(t *testing.T) {
	opts := testOptions(t)
	opts.MaxEvents = 1
	s := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "bounded.log")
	write(t, path, []byte("one\ntwo\n"))
	r := testReader(t, s, path)
	n, err := r.Poll(context.Background(), time.Now(), 64)
	if n != 1 || !errors.Is(err, ErrCapacity) {
		t.Fatal(n, err)
	}
	for i := 0; i < 2; i++ {
		if n, err = r.Poll(context.Background(), time.Now(), 64); n != 0 || !errors.Is(err, ErrCapacity) {
			t.Fatal(n, err)
		}
	}
	a := s.Stats().Accounting
	if a.Validate() != nil || a.AdmissionBlocksLowerBound != "3" || a.AdmissionBytesLowerBound != "12" || a.SourceGapObservationsLowerBound != "0" || a.Uncertain || a.LastBlock.StartOffset != "4" || a.LastBlock.EndOffset != "8" {
		t.Fatal(a)
	}
	head := pending(t, s)[0]
	r.Close()
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = testStore(t, opts)
	r = testReader(t, s, path)
	b := s.Stats().Accounting
	if !b.Follows(*a) || !b.Since.Equal(a.Since) || b.Uncertain {
		t.Fatal(b)
	}
	if err = s.Acknowledge(head.EventID); err != nil {
		t.Fatal(err)
	}
	if n, err = r.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	next := pending(t, s)[0]
	if string(original(t, next)) != "two\n" || next.StartOffset != 4 || s.Stats().Accounting.AdmissionBlocksLowerBound != "3" {
		t.Fatal("unread bytes were skipped")
	}
	r.Close()
	abandonLogStore(t, s)
	s = testStore(t, opts)
	b = s.Stats().Accounting
	if !b.Uncertain || b.UncleanRestarts != "1" || b.AdmissionBlocksLowerBound != "3" || pending(t, s)[0].EventID != next.EventID {
		t.Fatal("restart lost accounting/original", b)
	}
}

func TestLogAccountingGapAndOversizedRemainAfterSuccessfulPoll(t *testing.T) {
	s := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "source.log")
	write(t, path, []byte("old longer source\n"))
	r := testReader(t, s, path)
	if _, err := r.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	write(t, path, []byte("new\n"))
	if n, err := r.Poll(context.Background(), time.Now(), 64); n != 1 || !errors.Is(err, ErrRewriteGap) {
		t.Fatal(n, err)
	}
	if _, err := r.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	a := s.Stats().Accounting
	if !a.Uncertain || a.SourceGapObservationsLowerBound != "1" || a.LastGap.Code != "copytruncate_or_rewrite" {
		t.Fatal("successful poll erased gap", a)
	}
	appendFile(t, path, []byte(strings.Repeat("x", MaxEventBytes+1)))
	if _, err := r.Poll(context.Background(), time.Now(), 64); !errors.Is(err, ErrOversized) {
		t.Fatal(err)
	}
	b := s.Stats().Accounting
	if b.OversizedObservationsLowerBound != "1" || b.LastOversized.CheckpointOffset != "4" {
		t.Fatal(b)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Poll(context.Background(), time.Now(), 64); !errors.Is(err, ErrInputGap) {
		t.Fatal(err)
	}
	if s.Stats().Accounting.SourceGapObservationsLowerBound != "2" {
		t.Fatal("unavailable source was concealed")
	}
}

func TestLogAccountingRetainedGenerationGapSurvivesCurrentCapacity(t *testing.T) {
	opts := testOptions(t)
	opts.MaxEvents = 2
	s := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "rotating.log")
	write(t, path, []byte("one\ntwo\n"))
	r := testReader(t, s, path)
	if n, err := r.Poll(context.Background(), time.Now(), 1); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	old := pending(t, s)[0]
	r.Close()
	// Allocate a different inode before removing the retained source.
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	write(t, path, []byte("current\n"))
	if err := os.Remove(path + ".1"); err != nil {
		t.Fatal(err)
	}
	r = testReader(t, s, path)
	if _, err := r.Poll(context.Background(), time.Now(), 8); err == nil {
		t.Fatal("missing retained generation concealed")
	}
	a := s.Stats().Accounting
	if a.LastGap == nil || a.LastGap.Generation != old.Generation || a.LastGap.CheckpointOffset != "4" || a.SourceGapObservationsLowerBound != "1" || !a.Uncertain {
		t.Fatal("gap pointed to healthy current generation", a)
	}
	appendFile(t, path, []byte("another\n"))
	if _, err := r.Poll(context.Background(), time.Now(), 8); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if s.Stats().Accounting.LastGap.Generation != old.Generation {
		t.Fatal("capacity cleared retained-generation gap")
	}
	found := false
	for _, e := range pending(t, s) {
		if e.EventID == old.EventID {
			found = true
		}
	}
	if !found {
		t.Fatal("old original was removed")
	}
}

type failingAccountingIO struct {
	file *os.File
	sync bool
}

func (f failingAccountingIO) WriteAt(raw []byte, at int64) (int, error) {
	if !f.sync {
		return 0, syscall.ENOSPC
	}
	return f.file.WriteAt(raw, at)
}
func (f failingAccountingIO) Sync() error { return syscall.EIO }

func TestLogAccountingWriteSyncCloseFailClosedAndPreserveOriginal(t *testing.T) {
	for _, mode := range []string{"write", "sync", "close"} {
		t.Run(mode, func(t *testing.T) {
			opts := testOptions(t)
			opts.MaxEvents = 1
			s := testStore(t, opts)
			path := filepath.Join(t.TempDir(), "full.log")
			write(t, path, []byte("one\ntwo\n"))
			r := testReader(t, s, path)
			if n, err := r.Poll(context.Background(), time.Now(), 1); n != 1 || err != nil {
				t.Fatal(n, err)
			}
			head := pending(t, s)[0]
			s.accounting.file = failingAccountingIO{s.lock, mode != "write"}
			var err error
			if mode == "close" {
				err = s.Close()
			} else {
				_, err = r.Poll(context.Background(), time.Now(), 64)
			}
			if !errors.Is(err, ErrIntegrity) || !s.Stats().Accounting.Uncertain || s.Stats().Accounting.AdmissionBlocksLowerBound != "0" {
				t.Fatal("uncertain write claimed durable count", err)
			}
			if mode != "close" {
				if _, err = s.Pending(8); !errors.Is(err, ErrIntegrity) {
					t.Fatal("poisoned queue allowed delivery", err)
				}
			}
			r.Close()
			s.Close()
			s = testStore(t, opts)
			if !s.Stats().Accounting.Uncertain || pending(t, s)[0].EventID != head.EventID {
				t.Fatal("reopen lost original/gap")
			}
		})
	}
}

func TestLogAccountingCorruptionInspectionAndLegacyState(t *testing.T) {
	opts := testOptions(t)
	opts.MaxEvents = 1
	s := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "log")
	write(t, path, []byte("one\ntwo\n"))
	r := testReader(t, s, path)
	if _, err := r.Poll(context.Background(), time.Now(), 64); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	baseline := s.Stats().Accounting.Since
	revision := s.accounting.revision
	lockPath := filepath.Join(opts.Directory, ".collector.lock")
	r.Close()
	abandonLogStore(t, s)
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	raw[revision%2*spoolslot.Bytes] ^= 1
	if err = os.WriteFile(lockPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s = testStore(t, opts)
	a := s.Stats().Accounting
	if !a.Uncertain || a.Since.Equal(baseline) || a.AdmissionBlocksLowerBound != "0" || a.UncleanRestarts != "1" {
		t.Fatal("backup invented latest block", a)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(opts.Directory, "state.json")
	state, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 1
	raw[spoolslot.Bytes] ^= 1
	if err = os.WriteFile(lockPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if opened, err := Open(opts); opened != nil || !errors.Is(err, ErrIntegrity) {
		t.Fatal("invalid accounting repaired checkpoint", err)
	}
	after, _ := os.ReadFile(statePath)
	slots, _ := os.ReadFile(lockPath)
	if !bytes.Equal(after, state) || !bytes.Equal(slots, raw) {
		t.Fatal("failed inspection rewrote state")
	}
	// Explicit pre-bootstrap-seal fixture; completed v2 damage is tested separately.
	if err = os.Remove(filepath.Join(opts.Directory, spoolpublish.BootstrapComplete)); err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(lockPath, 0); err != nil {
		t.Fatal(err)
	}
	s = testStore(t, opts)
	if !s.Stats().Accounting.Uncertain {
		t.Fatal("legacy metadata presented as loss-free")
	}
	s.Close()
}

func TestLogAccountingMissingKeyOrStateCannotReinitializeEmptyQueue(t *testing.T) {
	for _, name := range []string{"buffer.key", "state.json"} {
		t.Run(name, func(t *testing.T) {
			opts := testOptions(t)
			s := testStore(t, opts)
			s.Close()
			path := filepath.Join(opts.Directory, name)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if opened, err := Open(opts); opened != nil || !errors.Is(err, ErrIntegrity) {
				t.Fatal("existing identity silently recreated", err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("inspection created replacement")
			}
		})
	}
}

func TestLogAccountingInvalidCancelledAndOverflowDoNotClaimRefusals(t *testing.T) {
	s := testStore(t, testOptions(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Enqueue(ctx, []byte("x"), Position{}, 0, false, "", "live_recovery"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Enqueue(context.Background(), []byte("x"), Position{}, 0, false, "", "live_recovery"); !errors.Is(err, ErrIntegrity) {
		t.Fatal(err)
	}
	if s.Stats().Accounting.AdmissionBlocksLowerBound != "0" {
		t.Fatal("invalid/cancelled input counted")
	}
	state := s.accounting.state
	state.Report.UncleanRestarts = strconv.FormatUint(math.MaxUint64, 10)
	state.Report.Uncertain = true
	if err := s.accounting.commit(state); err != nil {
		t.Fatal(err)
	}
	abandonLogStore(t, s)
	if opened, err := Open(s.opts); opened != nil || !errors.Is(err, ErrIntegrity) {
		t.Fatal("unclean counter wrapped", err)
	}
}

func TestLogAccountingMaximumValidReportFitsAuthenticatedSlot(t *testing.T) {
	s := testStore(t, testOptions(t))
	for _, input := range []string{strings.Repeat("<", 128), strings.Repeat("\\", 128), strings.Repeat("\"", 128)} {
		state := s.accounting.state
		a := &state.Report
		a.AdmissionBlocksLowerBound = "18446744073709551615"
		a.AdmissionBytesLowerBound = "18446744073709551615"
		a.SourceGapObservationsLowerBound = "18446744073709551615"
		a.OversizedObservationsLowerBound = "18446744073709551615"
		a.UncleanRestarts = "18446744073709551615"
		a.Uncertain = true
		generation, err := NewID()
		if err != nil {
			t.Fatal(err)
		}
		a.LastBlock = &BlockBoundary{time.Now().UTC(), input, generation, "file", "9223372036854775803", "9223372036854775807"}
		a.LastGap = &InputIssue{time.Now().UTC(), input, generation, "file", "9223372036854775807", "file_checkpoint_or_source_unavailable"}
		a.LastOversized = &InputIssue{time.Now().UTC(), input, generation, "file", "9223372036854775807", "oversized_record"}
		if err = a.Validate(); err != nil {
			t.Fatal(err)
		}
		raw, err := s.accounting.encode(state, 100)
		if err != nil {
			t.Fatal("bounded valid report exceeded slot", err)
		}
		decoded, revision, ok := s.accounting.decode(raw)
		if !ok || revision != 100 || decoded.Report.LastBlock.InputID != input {
			t.Fatal("slot changed valid boundary")
		}
	}
}

func TestLogAccountingJournaldPressureOversizeAndGapPersistWithoutCursorAdvance(t *testing.T) {
	opts := testOptions(t)
	opts.MaxEvents = 1
	s := testStore(t, opts)
	script := filepath.Join(t.TempDir(), "journalctl-fixture")
	code := `#!/usr/bin/python3
import json,sys
args=sys.argv[1:]
cursor=next((a.split('=',1)[1] for a in args if a.startswith('--after-cursor=')),None)
rows=[{'__CURSOR':'c1','_BOOT_ID':'b1','MESSAGE':'first'},{'__CURSOR':'c2','_BOOT_ID':'b1','MESSAGE':'second'}]
for row in rows[(0 if cursor is None else 1 if cursor=='c1' else 2):]: print(json.dumps(row))
`
	write(t, script, []byte(code))
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	input := JournalInput{ID: "journal", Units: []string{"sshd.service"}, Since: "2026-11-14T00:00:00Z", Mode: "backfill", JournalctlPath: script}
	r, err := NewJournalReader(s, input)
	if err != nil {
		t.Fatal(err)
	}
	fixtureJournalCommand(r)
	if n, err := r.Poll(context.Background(), 8); n != 1 || !errors.Is(err, ErrCapacity) {
		t.Fatal(n, err)
	}
	a := s.Stats().Accounting
	if a.AdmissionBlocksLowerBound != "1" || a.LastBlock.Kind != "journald" || a.LastBlock.StartOffset != "1" || a.LastBlock.EndOffset != "2" || pending(t, s)[0].Checkpoint.Cursor != "c1" {
		t.Fatal(a)
	}
	write(t, script, []byte("#!/usr/bin/python3\nprint('x'*70000)\n"))
	if _, err = r.Poll(context.Background(), 8); !errors.Is(err, ErrOversized) {
		t.Fatal(err)
	}
	write(t, script, []byte("#!/usr/bin/python3\nimport sys\nsys.exit(1)\n"))
	if _, err = r.Poll(context.Background(), 8); err == nil {
		t.Fatal("unavailable cursor accepted")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = testStore(t, opts)
	a = s.Stats().Accounting
	if a.OversizedObservationsLowerBound != "1" || a.SourceGapObservationsLowerBound != "1" || !a.Uncertain || a.LastGap.CheckpointOffset != "1" {
		t.Fatal("restart erased source warnings", a)
	}
	if err = s.Acknowledge(pending(t, s)[0].EventID); err != nil {
		t.Fatal(err)
	}
	write(t, script, []byte(code))
	r, err = NewJournalReader(s, input)
	if err != nil {
		t.Fatal(err)
	}
	fixtureJournalCommand(r)
	if n, err := r.Poll(context.Background(), 8); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if pending(t, s)[0].Checkpoint.Cursor != "c2" || s.Stats().Accounting.SourceGapObservationsLowerBound != "1" || s.Stats().Accounting.OversizedObservationsLowerBound != "1" {
		t.Fatal("retry skipped source or cleared warnings")
	}
}
