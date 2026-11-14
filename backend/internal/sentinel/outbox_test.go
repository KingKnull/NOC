package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testAgent = "11111111-1111-4111-8111-111111111111"
const testWorkspace = "22222222-2222-4222-8222-222222222222"
const testSource = "33333333-3333-4333-8333-333333333333"
const testAsset = "44444444-4444-4444-8444-444444444444"

var testFingerprint = strings.Repeat("a", 64)

func validLocalSample() Sample {
	return Sample{Format: SampleFormat, Collector: "system", IdentityState: "unenrolled", Sequence: "1", ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64), Collection: Collection{ObservedAt: time.Now().UTC(), Measurements: []Measurement{{Name: "system.memory.total_bytes", Kind: "gauge", Unit: "bytes", Value: "9007199254740993", Source: "memory"}}, Capabilities: []Capability{{Source: "memory", State: "available"}}}}
}
func queueTestConfig(t *testing.T) QueueConfig {
	return QueueConfig{Directory: filepath.Join(t.TempDir(), "outbox"), MaxBytes: 1 << 20, MaxEvents: 100, ReserveBytes: 0}
}
func openTestOutbox(t *testing.T, c QueueConfig) *Outbox {
	t.Helper()
	q, err := OpenOutbox(c, testAgent, testFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	return q
}
func acceptedReceipt(p *PendingSample) SampleReceipt {
	return SampleReceipt{EventID: p.Request.EventID, SHA256: p.SHA256, State: "accepted", ReceiptID: testSource, ReceivedAt: time.Now().UTC()}
}
func TestOutboxEncryptedRestartStableIdentityAndExplicitReceipt(t *testing.T) {
	c := queueTestConfig(t)
	q := openTestOutbox(t, c)
	r, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil {
		t.Fatal(err)
	}
	p, err := q.Next()
	if err != nil || p.Request.EventID != r.EventID || p.Request.Sample.Sequence != "1" {
		t.Fatalf("pending: %+v %v", p, err)
	}
	raw, err := os.ReadFile(filepath.Join(c.Directory, p.name))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("system.memory.total_bytes")) || json.Valid(raw) {
		t.Fatal("plaintext persisted")
	}
	if _, err = OpenOutbox(c, testAgent, testFingerprint); !errors.Is(err, ErrInstanceActive) {
		t.Fatalf("second instance %v", err)
	}
	producer := q.ProducerID()
	q.Close()
	q = openTestOutbox(t, c)
	retry, err := q.Next()
	if err != nil || !bytes.Equal(p.Canonical, retry.Canonical) || retry.SHA256 != p.SHA256 || q.ProducerID() != producer {
		t.Fatalf("retry identity changed %v", err)
	}
	for _, change := range []func(*SampleReceipt){func(r *SampleReceipt) { r.State = "queued" }, func(r *SampleReceipt) { r.EventID = testAsset }, func(r *SampleReceipt) { r.SHA256 = strings.Repeat("0", 64) }, func(r *SampleReceipt) { r.ReceiptID = "" }, func(r *SampleReceipt) { r.ReceivedAt = time.Time{} }} {
		receipt := acceptedReceipt(retry)
		change(&receipt)
		if q.Acknowledge(retry, receipt) == nil {
			t.Fatal("unconfirmed receipt removed original")
		}
		if q.Stats().Events != 1 {
			t.Fatal("original removed")
		}
	}
	if err = q.Acknowledge(retry, acceptedReceipt(retry)); err != nil {
		t.Fatal(err)
	}
	q.Close()
	q = openTestOutbox(t, c)
	if q.Stats().Events != 0 {
		t.Fatal("acked event resurrected")
	}
	r, err = q.Enqueue(context.Background(), validLocalSample())
	if err != nil || r.Sample.Sequence != "2" || r.Sample.ProducerID != producer {
		t.Fatalf("persistent sequence %+v %v", r, err)
	}
}
func TestOutboxRecoversPublishedRecordBeforeCheckpoint(t *testing.T) {
	c := queueTestConfig(t)
	q := openTestOutbox(t, c)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	q.state.NextSequence = 1 // model a crash between record fsync and checkpoint
	if err := q.persistState(true); err != nil {
		t.Fatal(err)
	}
	producer := q.ProducerID()
	q.Close()
	q = openTestOutbox(t, c)
	r, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil || r.Sample.Sequence != "2" || r.Sample.ProducerID != producer {
		t.Fatalf("checkpoint recovery %+v %v", r, err)
	}
}
func TestOutboxCapacityPreservesBacklogAndSequence(t *testing.T) {
	c := queueTestConfig(t)
	c.MaxEvents = 1
	q := openTestOutbox(t, c)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueCapacity) {
		t.Fatalf("capacity: %v", err)
	}
	p, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Acknowledge(p, acceptedReceipt(p)); err != nil {
		t.Fatal(err)
	}
	r, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil || r.Sample.Sequence != "2" {
		t.Fatalf("rejected sample advanced sequence %+v %v", r, err)
	}
	c = queueTestConfig(t)
	c.MaxBytes = queueMetadataReserve + 10
	q = openTestOutbox(t, c)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueCapacity) {
		t.Fatal("disk budget exceeded")
	}
	c = queueTestConfig(t)
	c.ReserveBytes = 1 << 40
	q = openTestOutbox(t, c)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueCapacity) {
		t.Fatal("free disk reserve ignored")
	}
}
func TestOutboxCorruptionAndIncompletePublicationPreserveFiles(t *testing.T) {
	for _, which := range []string{"ciphertext", "state", "temp", "symlink", "unknown"} {
		t.Run(which, func(t *testing.T) {
			c := queueTestConfig(t)
			q := openTestOutbox(t, c)
			if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
				t.Fatal(err)
			}
			p, err := q.Next()
			if err != nil {
				t.Fatal(err)
			}
			q.Close()
			path := filepath.Join(c.Directory, p.name)
			switch which {
			case "ciphertext":
				raw, _ := os.ReadFile(path)
				raw[len(raw)-1] ^= 1
				if err = os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "state":
				path = filepath.Join(c.Directory, "state.json")
				if err = os.WriteFile(path, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			case "temp":
				path = filepath.Join(c.Directory, ".state-incomplete.tmp")
				if err = os.WriteFile(path, []byte("partial"), 0600); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				path = filepath.Join(c.Directory, "unexpected")
				if err = os.WriteFile(path, []byte("retain"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				path = filepath.Join(c.Directory, "00000000000000000002.sample")
				if err = os.Symlink(filepath.Join(c.Directory, p.name), path); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = OpenOutbox(c, testAgent, testFingerprint); !errors.Is(err, ErrQueueIntegrity) {
				t.Fatalf("corruption accepted: %v", err)
			}
			if _, err = os.Lstat(path); err != nil {
				t.Fatalf("corrupt original deleted %v", err)
			}
		})
	}
}
func TestOutboxRuntimeCorruptionPoisonsWithoutDeletion(t *testing.T) {
	c := queueTestConfig(t)
	q := openTestOutbox(t, c)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	p, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(c.Directory, p.name), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Next(); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatalf("runtime corrupt: %v", err)
	}
	if _, err = q.Enqueue(context.Background(), validLocalSample()); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("poison ignored")
	}
	if q.Stats().Events != 1 || q.Stats().State != "integrity_failure" {
		t.Fatal("original lost")
	}
}

func TestStrictJSONProtocolAmbiguityRejected(t *testing.T) {
	for _, tc := range []struct {
		raw string
		out any
	}{
		{`{"protocol_version":1,"csr_pem":"first","csr_pem":"second"}`, &EnrollmentRequest{}},
		{`{"agent_id":"first","agent_id":"second"}`, &EnrollmentResponse{}},
		{`{"event_id":"first","event_id":"second"}`, &SampleRequest{}},
		{`{"event_id":"first","EVENT_ID":"second"}`, &SampleRequest{}},
		{`{"sample":{"agent_id":"first","agent_id":"second"}}`, &SampleRequest{}},
		{`{"sample":{"measurements":[{"labels":{"interface":"a","interface":"b"}}]}}`, &SampleRequest{}},
		{`{"state":"accepted","state":"rejected"}`, &SampleReceipt{}},
		{`{"state":"accepted","unknown":true}`, &SampleReceipt{}},
		{`{} {}`, &SampleReceipt{}},
		{strings.Repeat("[", 26) + "0" + strings.Repeat("]", 26), new(any)},
	} {
		if err := DecodeStrictJSON([]byte(tc.raw), tc.out, MaxSampleBytes); err == nil {
			t.Fatalf("ambiguous JSON accepted %s", tc.raw)
		}
	}
	q := openTestOutbox(t, queueTestConfig(t))
	r, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalSampleBytes(r)
	if err != nil {
		t.Fatal(err)
	}
	var decoded SampleRequest
	if err = DecodeStrictJSON(raw, &decoded, MaxSampleBytes); err != nil {
		t.Fatalf("valid JSON rejected %v", err)
	}
	if decoded.Sample.Measurements[0].Value != "9007199254740993" {
		t.Fatal("exact value rounded")
	}
}
