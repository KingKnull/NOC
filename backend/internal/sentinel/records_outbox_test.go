package sentinel

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

const recordTestProducer = "55555555-5555-4555-8555-555555555555"

func recordLocalObservation() sentinelrecords.Request {
	return sentinelrecords.Request{ConfigRevision: "9007199254740993", ConfigSHA256: strings.Repeat("b", 64), ObservedAt: time.Now(), Software: sentinelrecords.SoftwareSnapshot{Manager: "dpkg", SourceID: "dpkg-status", SourceGeneration: strings.Repeat("c", 64), State: "complete", Packages: []sentinelrecords.Package{{Manager: "dpkg", Name: "zlib1g", Architecture: "amd64", Version: "1:1.3.dfsg-2ubuntu1", Status: "installed"}, {Manager: "dpkg", Name: "bash", Architecture: "amd64", Version: "5.2.21-2ubuntu4.1", Status: "installed"}}}}
}
func recordTestQueue(t *testing.T, cfg QueueConfig) *RecordOutbox {
	t.Helper()
	q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	return q
}
func recordAccepted(p *PendingRecord) sentinelrecords.Receipt {
	return sentinelrecords.Receipt{ProtocolVersion: 1, Format: p.Request.Format, Category: p.Request.Category, Stream: p.Request.Stream, EventID: p.Request.EventID, AgentID: p.Request.AgentID, ProducerID: p.Request.ProducerID, Sequence: p.Request.Sequence, SHA256: p.SHA256, ReceiptID: testSource, State: "accepted"}
}

func TestRecordOutboxEncryptedRestartStableProducerAndMatchingReceipt(t *testing.T) {
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	request, err := q.Enqueue(context.Background(), recordLocalObservation())
	if err != nil {
		t.Fatal(err)
	}
	if request.Sequence != "1" || request.ProducerID != recordTestProducer || request.ConfigRevision != "9007199254740993" || request.Software.Packages[0].Name != "bash" {
		t.Fatal("record provenance/canonical sorting lost")
	}
	p, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := os.ReadFile(filepath.Join(cfg.Directory, p.name))
	if err != nil || bytes.Contains(encrypted, []byte("zlib1g")) || bytes.Contains(encrypted, []byte("software_inventory")) {
		t.Fatal("record persisted plaintext", err)
	}
	if second, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint}); !errors.Is(err, ErrInstanceActive) {
		if second != nil {
			second.Close()
		}
		t.Fatal("second record writer permitted", err)
	}
	q.Close()
	q = recordTestQueue(t, cfg)
	replay, err := q.Peek()
	if err != nil || !bytes.Equal(p.Canonical, replay.Canonical) || p.SHA256 != replay.SHA256 || request.EventID != replay.Request.EventID {
		t.Fatal("record restart changed original", err)
	}
	for name, mutate := range map[string]func(*sentinelrecords.Receipt){"protocol": func(r *sentinelrecords.Receipt) { r.ProtocolVersion = 2 }, "format": func(r *sentinelrecords.Receipt) { r.Format = "wrong" }, "category": func(r *sentinelrecords.Receipt) { r.Category = "metrics" }, "stream": func(r *sentinelrecords.Receipt) { r.Stream = "logs" }, "event": func(r *sentinelrecords.Receipt) { r.EventID = testAsset }, "agent": func(r *sentinelrecords.Receipt) { r.AgentID = testAsset }, "producer": func(r *sentinelrecords.Receipt) { r.ProducerID = testAsset }, "sequence": func(r *sentinelrecords.Receipt) { r.Sequence = "2" }, "hash": func(r *sentinelrecords.Receipt) { r.SHA256 = strings.Repeat("0", 64) }, "receipt": func(r *sentinelrecords.Receipt) { r.ReceiptID = "" }, "state": func(r *sentinelrecords.Receipt) { r.State = "queued" }} {
		t.Run(name, func(t *testing.T) {
			r := recordAccepted(replay)
			mutate(&r)
			if q.Ack(r) == nil || q.Stats().Events != 1 {
				t.Fatal("unconfirmed receipt deleted original")
			}
			head, err := q.Peek()
			if err != nil || head.SHA256 != p.SHA256 {
				t.Fatal("unconfirmed receipt changed head", err)
			}
		})
	}
	receipt := recordAccepted(replay)
	if err = q.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	if err = q.Ack(receipt); err != nil {
		t.Fatal("idempotent local receipt replay failed", err)
	}
	q.Close()
	q = recordTestQueue(t, cfg)
	if q.Stats().Events != 0 {
		t.Fatal("acknowledged record resurrected")
	}
	next, err := q.Enqueue(context.Background(), recordLocalObservation())
	if err != nil || next.Sequence != "2" || next.ProducerID != recordTestProducer {
		t.Fatal("record sequence/producer reset", err)
	}
}
func TestRecordOutboxCapacityCancellationAndForeignAuthorityPreserveSequence(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 1
	q := recordTestQueue(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Enqueue(ctx, recordLocalObservation()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	foreign := recordLocalObservation()
	foreign.AgentID = testAsset
	if _, err := q.Enqueue(context.Background(), foreign); err == nil {
		t.Fatal("foreign authority silently rewritten")
	}
	if first, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil || first.Sequence != "1" {
		t.Fatal("rejected intent advanced sequence", err)
	}
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); !errors.Is(err, ErrQueueCapacity) {
		t.Fatal("queue event cap ignored", err)
	}
	head, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if q.Stats().State != "capacity" {
		t.Fatal("capacity not reported")
	}
	if err = q.Ack(recordAccepted(head)); err != nil {
		t.Fatal(err)
	}
	second, err := q.Enqueue(context.Background(), recordLocalObservation())
	if err != nil || second.Sequence != "2" {
		t.Fatal("full queue discarded head or advanced sequence", err)
	}
}

func TestRecordOutboxInterruptedCheckpointAndAcknowledgmentRecovery(t *testing.T) {
	t.Run("published before enqueue checkpoint", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		q.state.NextSequence = 1
		if err := q.persist(true); err != nil {
			t.Fatal(err)
		}
		q.Close()
		q = recordTestQueue(t, cfg)
		head, err := q.Peek()
		if err != nil || head.Request.Sequence != "1" {
			t.Fatal("interrupted enqueue original lost", err)
		}
		second, err := q.Enqueue(context.Background(), recordLocalObservation())
		if err != nil || second.Sequence != "2" {
			t.Fatal("authenticated publication checkpoint not recovered", err)
		}
	})
	t.Run("ACK checkpoint before unlink", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, err := q.Peek()
		if err != nil {
			t.Fatal(err)
		}
		receipt := recordAccepted(head)
		q.state.LastAcknowledged, q.state.LastReceipt = 1, &receipt
		if err = q.persist(true); err != nil {
			t.Fatal(err)
		}
		q.Close()
		q = recordTestQueue(t, cfg)
		if q.Stats().Events != 0 {
			t.Fatal("durably acknowledged leftover resurrected")
		}
		if _, err = os.Stat(filepath.Join(cfg.Directory, head.name)); !os.IsNotExist(err) {
			t.Fatal("verified receipt leftover not cleaned", err)
		}
		next, err := q.Enqueue(context.Background(), recordLocalObservation())
		if err != nil || next.Sequence != "2" {
			t.Fatal("ACK checkpoint reset sequence", err)
		}
	})
	t.Run("missing pending original", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, _ := q.Peek()
		q.Close()
		if err := os.Remove(filepath.Join(cfg.Directory, head.name)); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(filepath.Join(cfg.Directory, "state.json"))
		reopened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if reopened != nil {
			reopened.Close()
		}
		if !errors.Is(err, ErrQueueIntegrity) {
			t.Fatal("missing record treated as empty successful queue", err)
		}
		after, _ := os.ReadFile(filepath.Join(cfg.Directory, "state.json"))
		if !bytes.Equal(before, after) {
			t.Fatal("missing original reset state")
		}
	})
	t.Run("lost state retains originals", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, _ := q.Peek()
		q.Close()
		if err := os.Remove(filepath.Join(cfg.Directory, "state.json")); err != nil {
			t.Fatal(err)
		}
		reopened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if reopened != nil {
			reopened.Close()
		}
		if !errors.Is(err, ErrQueueIntegrity) {
			t.Fatal("lost record key/state reset queue", err)
		}
		if _, err = os.Stat(filepath.Join(cfg.Directory, head.name)); err != nil {
			t.Fatal("lost state erased original", err)
		}
	})
	t.Run("lost state on acknowledged empty queue", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, err := q.Peek()
		if err != nil {
			t.Fatal(err)
		}
		if err = q.Ack(recordAccepted(head)); err != nil {
			t.Fatal(err)
		}
		q.Close()
		if err = os.Remove(filepath.Join(cfg.Directory, "state.json")); err != nil {
			t.Fatal(err)
		}
		reopened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if reopened != nil {
			reopened.Close()
		}
		if !errors.Is(err, ErrQueueIntegrity) {
			t.Fatal("lost empty-queue checkpoint reset event sequence", err)
		}
		if _, err = os.Stat(filepath.Join(cfg.Directory, "state.json")); !os.IsNotExist(err) {
			t.Fatal("lost state silently regenerated", err)
		}
	})
}

func TestRecordOutboxRenewalPreservesImmutableCiphertextAndProducer(t *testing.T) {
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	head, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(cfg.Directory, head.name))
	key := append([]byte(nil), q.state.Key...)
	nextFP := strings.Repeat("d", 64)
	if err = q.Rebind(nextFP, []string{nextFP}); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("unverified identity replacement accepted", err)
	}
	if err = q.Rebind(nextFP, []string{testFingerprint, nextFP}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(cfg.Directory, head.name))
	if !bytes.Equal(before, after) || !bytes.Equal(key, q.state.Key) {
		t.Fatal("renewal rewrote record/key")
	}
	second, err := q.Enqueue(context.Background(), recordLocalObservation())
	if err != nil || second.Sequence != "2" || second.CertificateSHA256 != nextFP {
		t.Fatal("new record did not use current capture identity", err)
	}
	q.Close()
	q, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, nextFP, []string{testFingerprint, nextFP})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	replay, err := q.Peek()
	if err != nil || replay.Request.CertificateSHA256 != testFingerprint || !bytes.Equal(replay.Canonical, head.Canonical) {
		t.Fatal("renewal restart rewrote historical capture", err)
	}
	if err = q.Ack(recordAccepted(replay)); err != nil {
		t.Fatal(err)
	}
	current, err := q.Peek()
	if err != nil || current.Request.EventID != second.EventID || current.Request.ProducerID != recordTestProducer {
		t.Fatal("old receipt removed new capture", err)
	}
}

func TestRecordOutboxRejectsFIFOAndSymlinkAndPoisonsTamperedOriginal(t *testing.T) {
	t.Run("FIFO state", func(t *testing.T) {
		cfg := queueTestConfig(t)
		if err := os.Mkdir(cfg.Directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(cfg.Directory, "state.json"), 0600); err != nil {
			t.Fatal(err)
		}
		q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if q != nil {
			q.Close()
		}
		if err == nil {
			t.Fatal("FIFO state accepted")
		}
	})
	t.Run("symlink original", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, _ := q.Peek()
		q.Close()
		path := filepath.Join(cfg.Directory, head.name)
		target := filepath.Join(t.TempDir(), "private-record")
		if err := os.Rename(path, target); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		reopen, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if reopen != nil {
			reopen.Close()
		}
		if err == nil {
			t.Fatal("symlink original accepted")
		}
	})
	t.Run("tampered active head", func(t *testing.T) {
		cfg := queueTestConfig(t)
		q := recordTestQueue(t, cfg)
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
			t.Fatal(err)
		}
		head, _ := q.Peek()
		path := filepath.Join(cfg.Directory, head.name)
		raw, _ := os.ReadFile(path)
		raw[len(raw)-1] ^= 1
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := q.Peek(); !errors.Is(err, ErrQueueIntegrity) {
			t.Fatal("tampered record accepted", err)
		}
		if q.Stats().State != "integrity_failure" {
			t.Fatal("tamper not reported")
		}
		if _, err := q.Enqueue(context.Background(), recordLocalObservation()); !errors.Is(err, ErrQueueIntegrity) {
			t.Fatal("poisoned queue continued capture", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("tamper evidence deleted", err)
		}
	})
}

func TestRecordOutboxUncertainPublicationPreservesPriorOriginalAndStopsCapture(t *testing.T) {
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	head, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	prior, err := os.ReadFile(filepath.Join(cfg.Directory, head.name))
	if err != nil {
		t.Fatal(err)
	}
	// An unexpected already-present destination makes exclusive publication
	// fail after the temporary encrypted original has been fsynced. The spool
	// must preserve both attempts for inspection rather than overwrite/reset.
	conflict := filepath.Join(cfg.Directory, "00000000000000000002.record")
	if err = os.WriteFile(conflict, []byte("explicit disposable publication conflict"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Enqueue(context.Background(), recordLocalObservation()); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("uncertain publication reported success", err)
	}
	if q.Stats().State != "uncertain" {
		t.Fatal("publication uncertainty hidden", q.Stats().State)
	}
	if _, err = q.Enqueue(context.Background(), recordLocalObservation()); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("uncertain instance continued capture", err)
	}
	after, err := os.ReadFile(filepath.Join(cfg.Directory, head.name))
	if err != nil || !bytes.Equal(prior, after) {
		t.Fatal("publication conflict damaged original", err)
	}
	q.Close()
	reopened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
	if reopened != nil {
		reopened.Close()
	}
	if err == nil {
		t.Fatal("uncertain retained files were silently reset on restart")
	}
}
