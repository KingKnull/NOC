package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"noc.local/platform/internal/spoolpublish"
)

func checkpointSnapshot(t *testing.T, path string) map[string]string {
	t.Helper()
	result := map[string]string{}
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(path, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		result[e.Name()] = PayloadSHA256(raw)
	}
	return result
}
func metricCheckpointFixture(t *testing.T) (QueueConfig, queueState, []byte, []byte, string) {
	t.Helper()
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	prior := append([]byte(nil), q.checkpointRaw...)
	old := q.state
	first, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	next := append([]byte(nil), q.checkpointRaw...)
	if err = q.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg.Directory, "state.json"), prior, 0600); err != nil {
		t.Fatal(err)
	}
	return cfg, old, prior, next, first.SHA256
}
func prepareCheckpoint(t *testing.T, path string, prior, next, key []byte, binding string) string {
	t.Helper()
	dir, err := privateDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	c, err := spoolpublish.Prepare(dir, "state.json", prior, next, key, binding, queueMetadataReserve)
	if err != nil {
		t.Fatal(err)
	}
	return c.Name()
}

func TestMetricCheckpointRecoveryExactRecordsAndNextSequence(t *testing.T) {
	cfg, old, prior, next, firstHash := metricCheckpointFixture(t)
	q := &Outbox{state: old}
	name := prepareCheckpoint(t, cfg.Directory, prior, next, old.Key, q.checkpointBinding())
	before := checkpointSnapshot(t, cfg.Directory)
	reopened, err := OpenOutbox(cfg, testAgent, testFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	p, err := reopened.Next()
	if err != nil || p.SHA256 != firstHash || reopened.state.NextSequence != 3 || reopened.Stats().Events != 2 || !bytes.Equal(reopened.checkpointRaw, next) {
		t.Fatal("metric checkpoint recovery changed provenance", err)
	}
	for n, h := range before {
		if n == name || n == "state.json" || n == "instance.lock" {
			continue
		}
		if checkpointSnapshot(t, cfg.Directory)[n] != h {
			t.Fatal("recovery changed original")
		}
	}
	r, err := reopened.Enqueue(context.Background(), validLocalSample())
	if err != nil || r.Sample.Sequence != "3" {
		t.Fatal("recovered sequence reused", err)
	}
}

func TestMetricCheckpointInvalidSignedStateAndOriginalPreserved(t *testing.T) {
	for _, scenario := range []string{"producer", "key", "rollback", "missing_next_record", "advance_without_basis", "corrupt_record", "corrupt_accounting", "unknown_field", "malformed", "history"} {
		t.Run(scenario, func(t *testing.T) {
			cfg, old, prior, next, _ := metricCheckpointFixture(t)
			var state queueState
			if json.Unmarshal(next, &state) != nil {
				t.Fatal("fixture decode")
			}
			switch scenario {
			case "producer":
				state.ProducerID = recordTestProducer
			case "key":
				state.Key = bytes.Repeat([]byte{0x45}, 32)
			case "rollback":
				state.NextSequence = 1
			case "advance_without_basis":
				state.NextSequence = 9
			case "history":
				state.CertificateSHA256 = testFingerprint[:63] + "b"
			}
			next, _ = json.Marshal(state)
			if scenario == "unknown_field" {
				next = append(next[:len(next)-1], []byte(",\"unexpected\":true}")...)
			}
			if scenario == "malformed" {
				next = []byte("{truncated")
			}
			q := &Outbox{state: old}
			prepareCheckpoint(t, cfg.Directory, prior, next, old.Key, q.checkpointBinding())
			switch scenario {
			case "missing_next_record":
				if err := os.Remove(filepath.Join(cfg.Directory, "00000000000000000002.sample")); err != nil {
					t.Fatal(err)
				}
			case "corrupt_record":
				if err := os.WriteFile(filepath.Join(cfg.Directory, "00000000000000000001.sample"), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			case "corrupt_accounting":
				if err := os.WriteFile(filepath.Join(cfg.Directory, "instance.lock"), bytes.Repeat([]byte{0x31}, capacityFileBytes), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := checkpointSnapshot(t, cfg.Directory)
			opened, err := OpenOutbox(cfg, testAgent, testFingerprint)
			if opened != nil {
				opened.Close()
			}
			if !errors.Is(err, ErrQueueIntegrity) {
				t.Fatal("invalid metric candidate admitted", err)
			}
			if !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
				t.Fatal("failed metric inspection mutated originals/checkpoint/accounting")
			}
		})
	}
}

func typedCheckpointFixture(t *testing.T) (QueueConfig, recordQueueState, []byte, []byte, *PendingRecord) {
	t.Helper()
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	prior := append([]byte(nil), q.checkpointRaw...)
	old := q.state
	first, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Enqueue(context.Background(), recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	next := append([]byte(nil), q.checkpointRaw...)
	if err = q.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg.Directory, "state.json"), prior, 0600); err != nil {
		t.Fatal(err)
	}
	return cfg, old, prior, next, first
}
func TestTypedCheckpointRecoveryEnqueueAndConfirmedACK(t *testing.T) {
	for _, operation := range []string{"enqueue", "ack"} {
		t.Run(operation, func(t *testing.T) {
			cfg, old, prior, next, first := typedCheckpointFixture(t)
			var state recordQueueState
			if json.Unmarshal(next, &state) != nil {
				t.Fatal("fixture decode")
			}
			if operation == "ack" {
				old = state
				prior = next
				receipt := recordAccepted(first)
				state.LastAcknowledged = 1
				state.LastReceipt = &receipt
				next, _ = json.Marshal(state)
				if err := os.WriteFile(filepath.Join(cfg.Directory, "state.json"), prior, 0600); err != nil {
					t.Fatal(err)
				}
			}
			q := &RecordOutbox{state: old}
			prepareCheckpoint(t, cfg.Directory, prior, next, old.Key, q.checkpointBinding())
			reopened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			p, err := reopened.Peek()
			if err != nil || p == nil || reopened.state.NextSequence != 3 {
				t.Fatal("typed checkpoint recovery failed", err)
			}
			if operation == "enqueue" && (p.SHA256 != first.SHA256 || reopened.Stats().Events != 2) {
				t.Fatal("typed originals changed")
			}
			if operation == "ack" {
				if p.Request.Sequence != "2" || reopened.Stats().Events != 1 {
					t.Fatal("ack did not preserve next original")
				}
				if _, err = os.Stat(filepath.Join(cfg.Directory, first.name)); !os.IsNotExist(err) {
					t.Fatal("confirmed head not reconciled")
				}
			}
		})
	}
}

func TestTypedCheckpointInvalidReceiptStateAndMissingOriginalPreserved(t *testing.T) {
	for _, scenario := range []string{"producer", "key", "rollback", "jump", "receipt_mismatch", "ack_head_missing", "corrupt_record", "corrupt_accounting", "marker", "unknown_field"} {
		t.Run(scenario, func(t *testing.T) {
			cfg, old, prior, next, first := typedCheckpointFixture(t)
			var state recordQueueState
			if json.Unmarshal(next, &state) != nil {
				t.Fatal("fixture decode")
			}
			switch scenario {
			case "producer":
				state.ProducerID = testSource
			case "key":
				state.Key = bytes.Repeat([]byte{0x45}, 32)
			case "rollback":
				state.NextSequence = 1
			case "jump":
				state.NextSequence = 9
			case "receipt_mismatch", "ack_head_missing":
				old = state
				prior = next
				receipt := recordAccepted(first)
				if scenario == "receipt_mismatch" {
					receipt.SHA256 = testFingerprint
				}
				state.LastAcknowledged = 1
				state.LastReceipt = &receipt
				if err := os.WriteFile(filepath.Join(cfg.Directory, "state.json"), prior, 0600); err != nil {
					t.Fatal(err)
				}
			}
			next, _ = json.Marshal(state)
			if scenario == "unknown_field" {
				next = append(next[:len(next)-1], []byte(",\"unexpected\":true}")...)
			}
			q := &RecordOutbox{state: old}
			prepareCheckpoint(t, cfg.Directory, prior, next, old.Key, q.checkpointBinding())
			switch scenario {
			case "ack_head_missing":
				if err := os.Remove(filepath.Join(cfg.Directory, first.name)); err != nil {
					t.Fatal(err)
				}
			case "corrupt_record":
				if err := os.WriteFile(filepath.Join(cfg.Directory, first.name), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			case "corrupt_accounting":
				if err := os.WriteFile(filepath.Join(cfg.Directory, "instance.lock"), bytes.Repeat([]byte{0x31}, capacityFileBytes), 0600); err != nil {
					t.Fatal(err)
				}
			case "marker":
				if err := os.WriteFile(filepath.Join(cfg.Directory, "initialized.json"), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := checkpointSnapshot(t, cfg.Directory)
			opened, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
			if opened != nil {
				opened.Close()
			}
			if !errors.Is(err, ErrQueueIntegrity) {
				t.Fatal("invalid typed candidate admitted", err)
			}
			if !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
				t.Fatal("failed typed inspection mutated originals/checkpoint/accounting")
			}
		})
	}
}
