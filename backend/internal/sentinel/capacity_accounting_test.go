package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"noc.local/platform/internal/spoolpublish"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestCapacityAccountingPersistsRefusalsWithoutAdvancingSamples(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := openTestOutbox(t, cfg)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	before, _ := q.Next()
	for i := 0; i < 3; i++ {
		if _, err := q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueCapacity) {
			t.Fatal(err)
		}
	}
	a := q.Stats().CapacityAccounting
	if a.Validate() != nil || a.RejectedSamplesLowerBound != "3" || a.RejectedValuesLowerBound != "3" || a.Uncertain || a.UncleanRestarts != "0" {
		t.Fatal(a)
	}
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	q = openTestOutbox(t, cfg)
	b := q.Stats().CapacityAccounting
	after, _ := q.Next()
	if b.RejectedSamplesLowerBound != "3" || b.Uncertain || !b.Since.Equal(a.Since) || before.SHA256 != after.SHA256 || !bytes.Equal(before.Canonical, after.Canonical) {
		t.Fatal("clean restart changed accounting/original", b)
	}
	if err := q.Acknowledge(after, acceptedReceipt(after)); err != nil {
		t.Fatal(err)
	}
	req, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil || req.Sample.Sequence != "2" || q.Stats().CapacityAccounting.RejectedSamplesLowerBound != "3" {
		t.Fatal(req, err)
	}
}

func TestCapacityAccountingCancellationInvalidSamplesAndConcurrentRefusals(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := openTestOutbox(t, cfg)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Enqueue(ctx, validLocalSample()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	bad := validLocalSample()
	bad.Collector = "invalid collector"
	if _, err := q.Enqueue(context.Background(), bad); err == nil {
		t.Fatal("invalid sample accepted")
	}
	const count = 32
	results := make(chan error, count)
	for i := 0; i < count; i++ {
		go func() { _, err := q.Enqueue(context.Background(), validLocalSample()); results <- err }()
	}
	for i := 0; i < count; i++ {
		if err := <-results; !errors.Is(err, ErrQueueCapacity) {
			t.Fatal(err)
		}
	}
	if a := q.Stats().CapacityAccounting; a.RejectedSamplesLowerBound != "32" || a.RejectedValuesLowerBound != "32" {
		t.Fatal(a)
	}
}

func abandonOutbox(t *testing.T, q *Outbox) {
	t.Helper()
	if err := errors.Join(q.lock.Close(), q.directory.Close()); err != nil {
		t.Fatal(err)
	}
	q.closed = true // model process death without a clean-session commit
}

func TestCapacityAccountingUncleanRestartAndLegacyBaselineDiscloseGaps(t *testing.T) {
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	abandonOutbox(t, q)
	q = openTestOutbox(t, cfg)
	a := q.Stats().CapacityAccounting
	if !a.Uncertain || a.UncleanRestarts != "1" {
		t.Fatal(a)
	}
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	q = openTestOutbox(t, cfg)
	if a := q.Stats().CapacityAccounting; !a.Uncertain || a.UncleanRestarts != "1" {
		t.Fatal(a)
	}
	q.Close()
	// Explicit pre-bootstrap-seal fixture; completed v2 damage is tested separately.
	if err := os.Remove(filepath.Join(cfg.Directory, spoolpublish.BootstrapComplete)); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(cfg.Directory, "instance.lock"), 0); err != nil {
		t.Fatal(err)
	}
	q = openTestOutbox(t, cfg)
	if a := q.Stats().CapacityAccounting; !a.Uncertain || a.UncleanRestarts != "0" {
		t.Fatal("legacy/missing metadata was presented as complete", a)
	}
}

func TestCapacityAccountingCorruptLatestSlotRecoversOnlyWithUncertainty(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := openTestOutbox(t, cfg)
	q.Enqueue(context.Background(), validLocalSample())
	q.Enqueue(context.Background(), validLocalSample())
	revision := q.accounting.revision
	baseline := q.Stats().CapacityAccounting.Since
	abandonOutbox(t, q)
	p := filepath.Join(cfg.Directory, "instance.lock")
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte{0}, int64(revision%2*capacitySlotBytes)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	q = openTestOutbox(t, cfg)
	if a := q.Stats().CapacityAccounting; !a.Uncertain || a.UncleanRestarts != "1" || a.RejectedSamplesLowerBound != "0" || a.Since.Equal(baseline) {
		t.Fatal("backup counted an unproven latest refusal", a)
	}
	q.Close()
	q = openTestOutbox(t, cfg)
	if !q.Stats().CapacityAccounting.Uncertain {
		t.Fatal("recovery baseline did not reopen")
	}
	q.Close()
	raw, _ := os.ReadFile(p)
	raw[0] ^= 1
	raw[capacitySlotBytes] ^= 1
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if q, err := OpenOutbox(cfg, testAgent, testFingerprint); !errors.Is(err, ErrQueueIntegrity) {
		if q != nil {
			q.Close()
		}
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(raw, after) {
		t.Fatal("corruption inspection rewrote originals")
	}
}

type failedCapacityIO struct {
	file *os.File
	sync bool
}

func (f failedCapacityIO) WriteAt(p []byte, at int64) (int, error) {
	if !f.sync {
		return 0, syscall.ENOSPC
	}
	return f.file.WriteAt(p, at)
}
func (f failedCapacityIO) Sync() error { return syscall.EIO }

func TestCapacityAccountingWriteSyncAndCloseFailuresFailClosed(t *testing.T) {
	for _, mode := range []string{"write", "sync", "close"} {
		t.Run(mode, func(t *testing.T) {
			cfg := queueTestConfig(t)
			cfg.MaxEvents = 1
			q := openTestOutbox(t, cfg)
			q.Enqueue(context.Background(), validLocalSample())
			before, _ := q.Next()
			q.accounting.file = failedCapacityIO{q.lock, mode != "write"}
			var err error
			if mode == "close" {
				err = q.Close()
			} else {
				_, err = q.Enqueue(context.Background(), validLocalSample())
			}
			if !errors.Is(err, ErrQueueIntegrity) {
				t.Fatal("uncertain accounting returned ordinary success/capacity", err)
			}
			if a := q.Stats().CapacityAccounting; !a.Uncertain || a.RejectedSamplesLowerBound != "0" {
				t.Fatal(a)
			}
			if mode != "close" {
				q.Close()
			}
			q = openTestOutbox(t, cfg)
			after, err := q.Next()
			if err != nil || before.SHA256 != after.SHA256 || !q.Stats().CapacityAccounting.Uncertain {
				t.Fatal("failure erased original/gap", err)
			}
		})
	}
}

func TestCapacityAccountingForeignMACAndOverflowRefuseMutation(t *testing.T) {
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	l := q.accounting
	l.state.RejectedSamples = math.MaxUint64
	at := time.Now().UTC()
	l.state.LastRejectionAt = &at
	if err := l.reject(1); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal(err)
	}
	if l.state.RejectedSamples != math.MaxUint64 {
		t.Fatal("counter wrapped")
	}
	raw, err := l.slot(l.state, 1)
	if err != nil {
		t.Fatal(err)
	}
	foreign := *l
	foreign.binding += "foreign"
	if _, _, ok := foreign.readSlot(raw); ok {
		t.Fatal("foreign agent/producer metadata authenticated")
	}
}

func TestCapacityAccountingWireBoundsAndMonotonicity(t *testing.T) {
	a := capacityState{Since: time.Now().UTC()}.report()
	if a.Validate() != nil {
		t.Fatal(a)
	}
	for _, value := range []string{"", "-1", "01", "1.0", "18446744073709551616"} {
		b := a
		b.RejectedValuesLowerBound = value
		if b.Validate() == nil {
			t.Fatal(value)
		}
	}
	b := a
	b.Uncertain = true
	b.UncleanRestarts = "1"
	if a.Follows(b) || !b.Follows(a) {
		t.Fatal("uncertainty decreased")
	}
	b.Since = b.Since.Add(time.Second)
	if !b.Follows(a) {
		t.Fatal("disclosed new baseline rejected")
	}
	b.Uncertain = false
	b.UncleanRestarts = "0"
	if b.Follows(a) {
		t.Fatal("new complete baseline erased old accounting")
	}
}

func TestCapacityAccountingCorruptionPreservesOrphanCheckpointAndMissingState(t *testing.T) {
	for _, mode := range []string{"orphan checkpoint", "missing state"} {
		t.Run(mode, func(t *testing.T) {
			cfg := queueTestConfig(t)
			q := openTestOutbox(t, cfg)
			if mode == "orphan checkpoint" {
				if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
					t.Fatal(err)
				}
			}
			abandonOutbox(t, q)
			statePath := filepath.Join(cfg.Directory, "state.json")
			if mode == "orphan checkpoint" {
				state := q.state
				state.NextSequence = 1 // admitted sequence1, prepublication checkpoint
				raw, err := json.Marshal(state)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(statePath, raw, 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(statePath); err != nil {
				t.Fatal(err)
			}
			lockPath := filepath.Join(cfg.Directory, "instance.lock")
			raw, err := os.ReadFile(lockPath)
			if err != nil {
				t.Fatal(err)
			}
			raw[0] ^= 1
			raw[capacitySlotBytes] ^= 1
			if err = os.WriteFile(lockPath, raw, 0600); err != nil {
				t.Fatal(err)
			}
			before := map[string][]byte{}
			entries, err := os.ReadDir(cfg.Directory)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				before[entry.Name()], err = os.ReadFile(filepath.Join(cfg.Directory, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
			}
			opened, err := OpenOutbox(cfg, testAgent, testFingerprint)
			if opened != nil {
				opened.Close()
			}
			if !errors.Is(err, ErrQueueIntegrity) {
				t.Fatal("invalid accounting admitted recovery", err)
			}
			after, err := os.ReadDir(cfg.Directory)
			if err != nil || len(after) != len(before) {
				t.Fatal("inspection created/deleted spool state", err)
			}
			for _, entry := range after {
				raw, err := os.ReadFile(filepath.Join(cfg.Directory, entry.Name()))
				if err != nil || !bytes.Equal(raw, before[entry.Name()]) {
					t.Fatal("inspection rewrote retained spool state", entry.Name(), err)
				}
			}
		})
	}
}

func TestCapacityAccountingRecoveredSlotStartsReceiverCompatibleBaseline(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := openTestOutbox(t, cfg)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueCapacity) {
			t.Fatal(err)
		}
	}
	previous := *q.Stats().CapacityAccounting
	revision := q.accounting.revision
	abandonOutbox(t, q)
	path := filepath.Join(cfg.Directory, "instance.lock")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[revision%2*capacitySlotBytes] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	q = openTestOutbox(t, cfg)
	current := *q.Stats().CapacityAccounting
	if !current.Follows(previous) || current.Since.Equal(previous.Since) || !current.Uncertain || current.RejectedSamplesLowerBound != "2" || current.RejectedValuesLowerBound != "2" || current.LastRejectionAt == nil {
		t.Fatal("recovered slot cannot resume receiver contact", previous, current)
	}
	// A second crash leaves adjacent authenticated slots on opposite sides of
	// the disclosed baseline transition. They must remain readable.
	abandonOutbox(t, q)
	q = openTestOutbox(t, cfg)
	if next := q.Stats().CapacityAccounting; !next.Since.Equal(current.Since) || !next.Uncertain || next.UncleanRestarts != "2" {
		t.Fatal("baseline transition did not survive another crash", next)
	}
}
