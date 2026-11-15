package sentinel

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"noc.local/platform/internal/spoolpublish"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func refusedFIMObservation() sentinelrecords.Request {
	s := sentinelrecords.FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: strings.Repeat("a", 64), State: "complete", Files: []sentinelrecords.FIMEntry{{ID: "missing", Path: "/etc/explicit-capacity-fixture", State: "missing", ParentDevice: "1", ParentInode: "2"}}}
	s.SourceGeneration = sentinelrecords.FileIntegrityGeneration(s)
	return sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64), ObservedAt: time.Now().UTC(), FileIntegrity: &s}
}

func abandonRecordOutbox(t *testing.T, q *RecordOutbox) {
	t.Helper()
	if err := errors.Join(q.lock.Close(), q.directory.Close()); err != nil {
		t.Fatal(err)
	}
	q.closed = true
}

func TestTypedCapacityMixedRefusalsRestartAndFIFO(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	head, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []sentinelrecords.Request{recordLocalObservation(), refusedFIMObservation(), refusedFIMObservation()} {
		if _, err := q.Enqueue(context.Background(), r); !errors.Is(err, ErrQueueCapacity) {
			t.Fatal(err)
		}
	}
	a := q.Stats().TypedCapacityAccounting
	if a == nil || a.Validate() != nil || a.RejectedSoftwareSnapshotsLowerBound != "1" || a.RejectedFileIntegritySnapshotsLowerBound != "2" || a.Uncertain {
		t.Fatal(a)
	}
	if q.collectorStats().TypedCapacityAccounting != nil {
		t.Fatal("shared accounting duplicated into collector view")
	}
	if err = q.Close(); err != nil {
		t.Fatal(err)
	}
	q = recordTestQueue(t, cfg)
	replayed, err := q.Peek()
	b := q.Stats().TypedCapacityAccounting
	if err != nil || b == nil || !b.Follows(*a) || !b.Since.Equal(a.Since) || b.Uncertain || !bytes.Equal(head.Canonical, replayed.Canonical) {
		t.Fatal("clean restart altered counts/original", err, b)
	}
	if err = q.Ack(recordAccepted(replayed)); err != nil {
		t.Fatal(err)
	}
	r, err := q.Enqueue(context.Background(), refusedFIMObservation())
	if err != nil || r.Sequence != "2" {
		t.Fatal("refusal advanced sequence", err)
	}
	abandonRecordOutbox(t, q)
	q = recordTestQueue(t, cfg)
	b = q.Stats().TypedCapacityAccounting
	if !b.Uncertain || b.UncleanRestarts != "1" || b.RejectedSoftwareSnapshotsLowerBound != "1" || b.RejectedFileIntegritySnapshotsLowerBound != "2" {
		t.Fatal("unclean session concealed", b)
	}
}

func TestTypedCapacityConcurrentInvalidCancelledAndOverflow(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Enqueue(ctx, refusedFIMObservation()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	bad := refusedFIMObservation()
	bad.Category = sentinelrecords.CategorySoftware
	if _, err := q.Enqueue(context.Background(), bad); err == nil {
		t.Fatal("invalid request accepted")
	}
	const n = 24
	results := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() { _, err := q.Enqueue(context.Background(), refusedFIMObservation()); results <- err }()
	}
	for i := 0; i < n; i++ {
		if err := <-results; !errors.Is(err, ErrQueueCapacity) {
			t.Fatal(err)
		}
	}
	a := q.Stats().TypedCapacityAccounting
	if a.RejectedSoftwareSnapshotsLowerBound != "0" || a.RejectedFileIntegritySnapshotsLowerBound != "24" {
		t.Fatal(a)
	}
	q.accounting.state.RejectedFIM = math.MaxUint64
	before := q.accounting.revision
	if err := q.accounting.rejectTyped(sentinelrecords.CategoryFIM); !errors.Is(err, ErrQueueIntegrity) || before != q.accounting.revision || q.accounting.state.RejectedFIM != math.MaxUint64 {
		t.Fatal("overflow mutated ledger", err)
	}
}

func TestTypedCapacityFailedAccountingPreservesOriginalAndGap(t *testing.T) {
	for _, mode := range []string{"write", "sync", "close"} {
		t.Run(mode, func(t *testing.T) {
			cfg := queueTestConfig(t)
			cfg.MaxEvents = 1
			q := recordTestQueue(t, cfg)
			if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
				t.Fatal(err)
			}
			head, err := q.Peek()
			if err != nil {
				t.Fatal(err)
			}
			q.accounting.file = failedCapacityIO{q.lock, mode != "write"}
			if mode == "close" {
				err = q.Close()
			} else {
				_, err = q.Enqueue(context.Background(), refusedFIMObservation())
			}
			if !errors.Is(err, ErrQueueIntegrity) {
				t.Fatal("ordinary capacity concealed accounting failure", err)
			}
			a := q.Stats().TypedCapacityAccounting
			if !a.Uncertain || a.RejectedFileIntegritySnapshotsLowerBound != "0" {
				t.Fatal("failed fsync claimed count", a)
			}
			q.Close()
			q = recordTestQueue(t, cfg)
			replayed, err := q.Peek()
			if err != nil || !bytes.Equal(head.Canonical, replayed.Canonical) || !q.Stats().TypedCapacityAccounting.Uncertain {
				t.Fatal("original/gap lost", err)
			}
		})
	}
}

func TestTypedCapacityRecoveryAndCorruptionBeforeCheckpointMutation(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Enqueue(context.Background(), refusedFIMObservation()); !errors.Is(err, ErrQueueCapacity) {
		t.Fatal(err)
	}
	baseline := q.Stats().TypedCapacityAccounting.Since
	path := filepath.Join(cfg.Directory, "instance.lock")
	revision := q.accounting.revision
	abandonRecordOutbox(t, q)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[revision%2*capacitySlotBytes] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	q = recordTestQueue(t, cfg)
	a := q.Stats().TypedCapacityAccounting
	if !a.Uncertain || a.Since.Equal(baseline) || a.RejectedFileIntegritySnapshotsLowerBound != "0" || a.UncleanRestarts != "1" {
		t.Fatal("backup recovery invented latest count", a)
	}
	q.state.NextSequence = 1 // authenticated published original, unrepaired checkpoint
	if err = q.persist(true); err != nil {
		t.Fatal(err)
	}
	if err = q.Close(); err != nil {
		t.Fatal(err)
	}
	state, err := os.ReadFile(filepath.Join(cfg.Directory, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 1
	raw[capacitySlotBytes] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if opened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint}); opened != nil || !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("both-invalid metadata accepted", err)
	}
	after, _ := os.ReadFile(filepath.Join(cfg.Directory, "state.json"))
	afterSlots, _ := os.ReadFile(path)
	if !bytes.Equal(state, after) || !bytes.Equal(raw, afterSlots) {
		t.Fatal("failed inspection rewrote accounting/checkpoint")
	}
	if err = os.Remove(filepath.Join(cfg.Directory, "state.json")); err != nil {
		t.Fatal(err)
	}
	if opened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint}); opened != nil || !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("missing state recreated", err)
	}
	if _, err = os.Stat(filepath.Join(cfg.Directory, "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspection recreated key/state")
	}
}

func TestTypedCapacityLegacyAndDomainIsolation(t *testing.T) {
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	// Explicit pre-bootstrap-seal fixture; completed v2 damage is tested separately.
	if err := os.Remove(filepath.Join(cfg.Directory, spoolpublish.BootstrapComplete)); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(cfg.Directory, "instance.lock"), 0); err != nil {
		t.Fatal(err)
	}
	q = recordTestQueue(t, cfg)
	if !q.Stats().TypedCapacityAccounting.Uncertain {
		t.Fatal("old metadata claimed historical coverage")
	}
	raw, err := q.accounting.slot(q.accounting.state, 1)
	if err != nil {
		t.Fatal(err)
	}
	foreign := *q.accounting
	foreign.binding = "aether/sentinel/capacity/v1\x00" + testAgent + "\x00" + recordTestProducer
	foreign.scope = ""
	if _, _, ok := foreign.readSlot(raw); ok {
		t.Fatal("metric scope authenticated typed state")
	}
	if binary.BigEndian.Uint64(raw[8:16]) != 1 {
		t.Fatal("slot revision invalid")
	}
}

func TestTypedCapacityWireValidationAndMonotonicity(t *testing.T) {
	a := capacityState{Scope: typedCapacityScope, Since: time.Now().UTC()}.typedReport()
	if a.Validate() != nil {
		t.Fatal(a)
	}
	for _, value := range []string{"", "01", "-1", "1.0", "18446744073709551616"} {
		b := a
		b.RejectedSoftwareSnapshotsLowerBound = value
		if b.Validate() == nil {
			t.Fatal(value)
		}
	}
	b := a
	b.Uncertain = true
	b.UncleanRestarts = "1"
	if a.Follows(b) || !b.Follows(a) {
		t.Fatal("gap cleared")
	}
	b.Since = b.Since.Add(time.Second)
	if !b.Follows(a) {
		t.Fatal("disclosed new baseline rejected")
	}
	b.Uncertain = false
	b.UncleanRestarts = "0"
	if b.Follows(a) {
		t.Fatal("undisclosed new baseline accepted")
	}
}
