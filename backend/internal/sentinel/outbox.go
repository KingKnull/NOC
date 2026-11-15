package sentinel

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"noc.local/platform/internal/spoolpublish"
)

const queueMetadataReserve = 16384
const maxEncryptedRecord = MaxSampleBytes + 64

type queueState struct {
	Format              int      `json:"format"`
	AgentID             string   `json:"agent_id"`
	CertificateSHA256   string   `json:"certificate_sha256"`
	ProducerID          string   `json:"producer_id"`
	NextSequence        uint64   `json:"next_sequence"`
	Key                 []byte   `json:"key"`
	CaptureCertificates []string `json:"capture_certificates,omitempty"`
}

// Outbox is a single-writer private AES-GCM spool. A successful Enqueue means
// record and checkpoint fsync completed; it does not mean host-loss durability.
// Corrupt/uncertain writes poison this instance and preserve all originals.
type Outbox struct {
	mu              sync.Mutex
	directory, lock *os.File
	config          QueueConfig
	state           queueState
	aead            cipher.AEAD
	events          int
	bytes           int64
	fault           error
	closed          bool
	capacity        bool
	accounting      *capacityLedger
	checkpointRaw   []byte
}
type PendingSample struct {
	Request   SampleRequest
	Canonical []byte
	SHA256    string
	name      string
	size      int64
}

func OpenOutbox(cfg QueueConfig, agentID, certificateSHA256 string) (*Outbox, error) {
	return OpenOutboxWithHistory(cfg, agentID, certificateSHA256, []string{certificateSHA256})
}

// Verified identity history permits a restartable metadata-only v1 upgrade.
// Encrypted records and their captured certificate remain byte-identical.
func OpenOutboxWithHistory(cfg QueueConfig, agentID, certificateSHA256 string, history []string) (*Outbox, error) {
	if !IsUUID(agentID) || !validCertificateHistory(history, certificateSHA256) || cfg.MaxEvents < 1 || cfg.MaxEvents > 100000 || cfg.MaxBytes < queueMetadataReserve || cfg.MaxBytes > 16<<30 || cfg.ReserveBytes < 0 || cfg.ReserveBytes > 1<<40 {
		return nil, ErrQueueIntegrity
	}
	dir, lock, err := lockedDirectory(cfg.Directory, "instance.lock")
	if err != nil {
		return nil, err
	}
	q := &Outbox{directory: dir, lock: lock, config: cfg, bytes: queueMetadataReserve}
	fail := func(err error) (*Outbox, error) { q.Close(); return nil, err }
	bootstrapped, err := spoolpublish.ResumeLockedBootstrap(dir, lock, "instance.lock", metricBootstrapBinding(agentID), metricBootstrapValidator(agentID, history), metricLockedBootstrapValidator(agentID, history))
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	raw, err := readPrivateAt(dir, "state.json", queueMetadataReserve)
	existing := !bootstrapped && !errors.Is(err, syscall.ENOENT)
	if errors.Is(err, syscall.ENOENT) {
		// Retained accounting without its spool identity/key must be inspected;
		// never create replacement state before authenticating that metadata.
		info, err := lock.Stat()
		if err != nil || info.Size() != 0 {
			return fail(errors.Join(ErrQueueIntegrity, err))
		}
		if err = q.walk(func(name string) error {
			if name != "instance.lock" {
				return ErrQueueIntegrity
			}
			return nil
		}); err != nil {
			return fail(err)
		}
		producer, err := newUUID()
		if err != nil {
			return fail(err)
		}
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return fail(err)
		}
		q.state = queueState{Format: 1, AgentID: agentID, CertificateSHA256: certificateSHA256, ProducerID: producer, NextSequence: 1, Key: key}
		if len(history) > 1 {
			q.state.Format = 2
			q.state.CaptureCertificates = append([]string(nil), history...)
		}
		if err = q.beginBootstrap(agentID, history); err != nil {
			return fail(err)
		}
		raw, err = readPrivateAt(dir, "state.json", queueMetadataReserve)
		if err != nil {
			return fail(err)
		}
	} else {
		if err != nil || DecodeStrictJSON(raw, &q.state, queueMetadataReserve) != nil {
			return fail(ErrQueueIntegrity)
		}
	}
	if !validMetricQueueState(q.state, agentID, history) {
		return fail(ErrQueueIntegrity)
	}
	q.checkpointRaw = append([]byte(nil), raw...)
	if err = spoolpublish.VerifyBootstrap(dir, metricBootstrapBinding(agentID), q.state.Key, "instance.lock"); err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	previous := q.state
	candidate, err := spoolpublish.Inspect(dir, "state.json", q.checkpointRaw, q.state.Key, q.checkpointBinding(), queueMetadataReserve)
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	if candidate != nil {
		var next queueState
		if DecodeStrictJSON(candidate.Bytes(), &next, queueMetadataReserve) != nil || !validMetricQueueState(next, agentID, history) || !metricCheckpointFollows(previous, next) {
			return fail(ErrQueueIntegrity)
		}
		q.state = next
	}
	block, err := aes.NewCipher(q.state.Key)
	if err != nil {
		return fail(err)
	}
	q.aead, err = cipher.NewGCM(block)
	if err != nil {
		return fail(err)
	}
	maximum := uint64(0)
	if err = q.walk(func(name string) error {
		if candidate != nil && name == candidate.Name() {
			return nil
		}
		if name == "state.json" || name == "instance.lock" || name == spoolpublish.BootstrapComplete {
			return nil
		}
		sequence, err := recordSequence(name)
		if err != nil {
			return err
		}
		p, err := q.load(name)
		if err != nil {
			return err
		}
		maximum = max(maximum, sequence)
		q.events++
		q.bytes += p.size
		if q.events > cfg.MaxEvents || q.bytes > cfg.MaxBytes {
			return ErrQueueCapacity
		}
		return nil
	}); err != nil {
		return fail(err)
	}
	if candidate != nil && q.state.NextSequence > previous.NextSequence && (maximum == math.MaxUint64 || q.state.NextSequence != maximum+1) {
		return fail(ErrQueueIntegrity)
	}
	// Reject an exhausted authenticated sequence before mutating accounting.
	if maximum == math.MaxUint64 {
		return fail(ErrQueueIntegrity)
	}
	q.accounting, err = openCapacityLedger(lock, q.state.Key, agentID, q.state.ProducerID, existing)
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	if candidate != nil {
		if err = candidate.Commit(); err != nil {
			return fail(q.poison(err))
		}
		q.checkpointRaw = candidate.Bytes()
	}
	// A record may have been published before a crash interrupted checkpoint
	// advancement. Authenticate it before recovering the next sequence.
	if maximum >= q.state.NextSequence {
		if maximum == math.MaxUint64 {
			return fail(ErrQueueIntegrity)
		}
		q.state.NextSequence = maximum + 1
		if err = q.persistState(true); err != nil {
			return fail(q.poison(err))
		}
	}
	if err = q.adoptHistory(agentID, certificateSHA256, history); err != nil {
		return fail(err)
	}
	return q, nil
}

func (q *Outbox) history() []string {
	return q.state.history()
}

func (s queueState) history() []string {
	if s.Format == 1 {
		return []string{s.CertificateSHA256}
	}
	return s.CaptureCertificates
}
func validMetricQueueState(s queueState, agent string, history []string) bool {
	return (s.Format == 1 || s.Format == 2) && s.AgentID == agent && validCertificateHistory(s.history(), s.CertificateSHA256) && historyExtends(s.history(), history) && (s.Format != 1 || len(s.CaptureCertificates) == 0) && IsUUID(s.ProducerID) && s.NextSequence > 0 && len(s.Key) == 32
}
func metricCheckpointFollows(old, next queueState) bool {
	return old.AgentID == next.AgentID && old.ProducerID == next.ProducerID && bytes.Equal(old.Key, next.Key) && next.Format >= old.Format && next.NextSequence >= old.NextSequence && historyExtends(old.history(), next.history())
}
func (q *Outbox) checkpointBinding() string {
	return "aether/sentinel/metric-checkpoint/v1\x00" + q.state.AgentID + "\x00" + q.state.ProducerID
}
func (q *Outbox) adoptHistory(agent, current string, history []string) error {
	if q.state.AgentID != agent || !validCertificateHistory(history, current) || !historyExtends(q.history(), history) {
		return ErrQueueIntegrity
	}
	if q.state.CertificateSHA256 == current {
		return nil
	}
	q.state.Format, q.state.CertificateSHA256, q.state.CaptureCertificates = 2, current, append([]string(nil), history...)
	if err := q.persistState(true); err != nil {
		return q.poison(err)
	}
	return nil
}
func (q *Outbox) AdoptIdentity(i *Identity) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return err
	}
	return q.adoptHistory(i.Enrollment.AgentID, i.CertificateSHA256, i.History())
}

// walk keeps at most 64 directory entries in memory regardless of backlog.
func (q *Outbox) walk(visit func(string) error) error {
	f, err := openAt(q.directory, ".", syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer f.Close()
	for {
		entries, err := f.ReadDir(64)
		for _, entry := range entries {
			if err := visit(entry.Name()); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
func recordSequence(name string) (uint64, error) {
	if len(name) != 27 || !strings.HasSuffix(name, ".sample") || !allDigits(name[:20]) {
		return 0, ErrQueueIntegrity
	}
	n, err := strconv.ParseUint(name[:20], 10, 64)
	if err != nil || n == 0 {
		return 0, ErrQueueIntegrity
	}
	return n, nil
}
func (q *Outbox) persistState(replace bool) error {
	raw, err := json.Marshal(q.state)
	if err != nil {
		return err
	}
	if replace {
		err = spoolpublish.Replace(q.directory, "state.json", q.checkpointRaw, raw, q.state.Key, q.checkpointBinding(), queueMetadataReserve)
	} else {
		return ErrQueueIntegrity
	}
	if err == nil {
		q.checkpointRaw = append([]byte(nil), raw...)
	}
	return err
}
func (q *Outbox) load(name string) (*PendingSample, error) {
	seq, err := recordSequence(name)
	if err != nil {
		return nil, err
	}
	raw, err := readPrivateAt(q.directory, name, maxEncryptedRecord)
	if err != nil {
		return nil, ErrQueueIntegrity
	}
	n := q.aead.NonceSize()
	if len(raw) < 1+n+q.aead.Overhead() || raw[0] != 1 {
		return nil, ErrQueueIntegrity
	}
	plain, err := q.aead.Open(nil, raw[1:1+n], raw[1+n:], []byte(name))
	if err != nil {
		return nil, ErrQueueIntegrity
	}
	var request SampleRequest
	if DecodeStrictJSON(plain, &request, MaxSampleBytes) != nil {
		return nil, ErrQueueIntegrity
	}
	canonical, err := CanonicalSampleBytes(request)
	if err != nil || !bytes.Equal(canonical, plain) || request.Sample.Sequence != strconv.FormatUint(seq, 10) || request.Sample.AgentID != q.state.AgentID || request.Sample.ProducerID != q.state.ProducerID || !slices.Contains(q.history(), request.Sample.CertificateSHA256) {
		return nil, ErrQueueIntegrity
	}
	return &PendingSample{Request: request, Canonical: plain, SHA256: PayloadSHA256(plain), name: name, size: int64(len(raw))}, nil
}
func (q *Outbox) check() error {
	if q.closed {
		return errors.New("sentinel_queue_closed")
	}
	return q.fault
}
func (q *Outbox) poison(err error) error {
	q.fault = errors.Join(ErrQueueIntegrity, err)
	if q.accounting != nil {
		state := q.accounting.state
		state.Uncertain = true
		q.fault = errors.Join(q.fault, q.accounting.commit(state))
		// Even a failed accounting write must disclose local uncertainty. The
		// last synced active marker makes a subsequent restart disclose a gap.
		q.accounting.state.Uncertain = true
	}
	return q.fault
}

func (q *Outbox) rejectCapacity(sample Sample) error {
	q.capacity = true
	if err := q.accounting.reject(len(sample.Measurements)); err != nil {
		return q.poison(err)
	}
	return ErrQueueCapacity
}

func (q *Outbox) Enqueue(ctx context.Context, sample Sample) (SampleRequest, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var empty SampleRequest
	if err := q.check(); err != nil {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if q.state.NextSequence == math.MaxUint64 {
		return empty, ErrQueueIntegrity
	}
	id, err := newUUID()
	if err != nil {
		return empty, err
	}
	sample.IdentityState = "enrolled"
	sample.AgentID = q.state.AgentID
	sample.ProducerID = q.state.ProducerID
	sample.CertificateSHA256 = q.state.CertificateSHA256
	sample.Sequence = strconv.FormatUint(q.state.NextSequence, 10)
	req := SampleRequest{EventID: id, Sample: sample}
	raw, err := CanonicalSampleBytes(req)
	if err != nil {
		return empty, err
	}
	name := fmt.Sprintf("%020d.sample", q.state.NextSequence)
	nonce := make([]byte, q.aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return empty, err
	}
	encrypted := append([]byte{1}, nonce...)
	encrypted = q.aead.Seal(encrypted, nonce, raw, []byte(name))
	needed := int64(len(encrypted)) + queueMetadataReserve
	if q.events >= q.config.MaxEvents || q.bytes+needed > q.config.MaxBytes {
		return empty, q.rejectCapacity(sample)
	}
	var fs syscall.Statfs_t
	if err = syscall.Fstatfs(int(q.directory.Fd()), &fs); err != nil {
		return empty, err
	}
	if fs.Bsize <= 0 || fs.Bavail > math.MaxInt64/uint64(fs.Bsize) || int64(fs.Bavail)*fs.Bsize < needed+q.config.ReserveBytes {
		return empty, q.rejectCapacity(sample)
	}
	if err = ctx.Err(); err != nil {
		return empty, err
	}
	if err = anonymousPrivateWrite(q.directory, name, encrypted); err != nil {
		return empty, q.poison(err)
	}
	q.events++
	q.bytes += int64(len(encrypted))
	q.state.NextSequence++
	if err = q.persistState(true); err != nil {
		return empty, q.poison(err)
	}
	q.capacity = false
	return req, nil
}
func (q *Outbox) Publish(ctx context.Context, sample Sample) error {
	_, err := q.Enqueue(ctx, sample)
	return err
}
func (q *Outbox) ProducerID() string { q.mu.Lock(); defer q.mu.Unlock(); return q.state.ProducerID }
func (q *Outbox) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	state := "ready"
	if q.fault != nil {
		state = "integrity_failure"
	} else if q.closed {
		state = "closed"
	} else if q.capacity || q.events >= q.config.MaxEvents || q.bytes+queueMetadataReserve >= q.config.MaxBytes {
		state = "capacity"
	}
	stats := QueueStats{Events: q.events, Bytes: q.bytes, MaxEvents: q.config.MaxEvents, MaxBytes: q.config.MaxBytes, State: state}
	if q.accounting != nil {
		accounting := q.accounting.state.report()
		stats.CapacityAccounting = &accounting
	}
	return stats
}
func (q *Outbox) Next() (*PendingSample, error) {
	return q.nextMetricPending(0, false)
}

// A zero boundary retains the public FIFO inspection contract. Delivery uses
// exact sequence comparisons while validating every retained name/count.
func (q *Outbox) nextMetricPending(boundary uint64, currentRun bool) (*PendingSample, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return nil, err
	}
	oldest := ""
	count := 0
	if err := q.walk(func(name string) error {
		if name == "state.json" || name == "instance.lock" || name == spoolpublish.BootstrapComplete {
			return nil
		}
		sequence, err := recordSequence(name)
		if err != nil {
			return err
		}
		count++
		if (boundary == 0 || (sequence >= boundary) == currentRun) && (oldest == "" || name < oldest) {
			oldest = name
		}
		return nil
	}); err != nil {
		return nil, q.poison(err)
	}
	if count != q.events {
		return nil, q.poison(ErrQueueIntegrity)
	}
	if oldest == "" {
		return nil, nil
	}
	p, err := q.load(oldest)
	if err != nil {
		return nil, q.poison(err)
	}
	return p, nil
}

// Only a verified server's explicit matching durable acceptance removes data.
// Invalid, partial, conflicting and ambiguous receipts retain the original.
func (q *Outbox) Acknowledge(p *PendingSample, receipt SampleReceipt) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return err
	}
	if p == nil || receipt.State != "accepted" || receipt.EventID != p.Request.EventID || receipt.SHA256 != p.SHA256 || !IsUUID(receipt.ReceiptID) || !utcTime(receipt.ReceivedAt) {
		return errors.New("sentinel_receipt_unconfirmed")
	}
	current, err := q.load(p.name)
	if err != nil {
		return q.poison(err)
	}
	if current.Request.EventID != receipt.EventID || current.SHA256 != receipt.SHA256 {
		return errors.New("sentinel_receipt_conflict")
	}
	if err = syscall.Unlinkat(int(q.directory.Fd()), p.name); err != nil {
		return q.poison(err)
	}
	if err = q.directory.Sync(); err != nil {
		return q.poison(err)
	}
	q.events--
	q.bytes -= current.size
	q.capacity = false
	return nil
}
func (q *Outbox) Close() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil
	}
	q.closed = true
	var accountingErr error
	if q.accounting != nil && q.fault == nil {
		state := q.accounting.state
		state.Active = false
		accountingErr = q.accounting.commit(state)
		if accountingErr != nil {
			accountingErr = q.poison(accountingErr)
		}
	}
	return errors.Join(accountingErr, q.lock.Close(), q.directory.Close())
}
