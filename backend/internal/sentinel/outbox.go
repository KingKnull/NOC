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
	"strconv"
	"strings"
	"sync"
	"syscall"
)

const queueMetadataReserve = 4096
const maxEncryptedRecord = MaxSampleBytes + 64

type queueState struct {
	Format            int    `json:"format"`
	AgentID           string `json:"agent_id"`
	CertificateSHA256 string `json:"certificate_sha256"`
	ProducerID        string `json:"producer_id"`
	NextSequence      uint64 `json:"next_sequence"`
	Key               []byte `json:"key"`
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
}
type PendingSample struct {
	Request   SampleRequest
	Canonical []byte
	SHA256    string
	name      string
	size      int64
}

func OpenOutbox(cfg QueueConfig, agentID, certificateSHA256 string) (*Outbox, error) {
	if !IsUUID(agentID) || !IsSHA256(certificateSHA256) || cfg.MaxEvents < 1 || cfg.MaxEvents > 100000 || cfg.MaxBytes < queueMetadataReserve || cfg.MaxBytes > 16<<30 || cfg.ReserveBytes < 0 || cfg.ReserveBytes > 1<<40 {
		return nil, ErrQueueIntegrity
	}
	dir, lock, err := lockedDirectory(cfg.Directory, "instance.lock")
	if err != nil {
		return nil, err
	}
	q := &Outbox{directory: dir, lock: lock, config: cfg, bytes: queueMetadataReserve}
	fail := func(err error) (*Outbox, error) { q.Close(); return nil, err }
	raw, err := readPrivateAt(dir, "state.json", queueMetadataReserve)
	if errors.Is(err, syscall.ENOENT) {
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
		if err = q.persistState(false); err != nil {
			return fail(err)
		}
	} else {
		if err != nil || DecodeStrictJSON(raw, &q.state, queueMetadataReserve) != nil {
			return fail(ErrQueueIntegrity)
		}
	}
	if q.state.Format != 1 || q.state.AgentID != agentID || q.state.CertificateSHA256 != certificateSHA256 || !IsUUID(q.state.ProducerID) || q.state.NextSequence == 0 || len(q.state.Key) != 32 {
		return fail(ErrQueueIntegrity)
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
		if name == "state.json" || name == "instance.lock" {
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
	// A record may have been published before a crash interrupted checkpoint
	// advancement. Authenticate it before recovering the next sequence.
	if maximum >= q.state.NextSequence {
		if maximum == math.MaxUint64 {
			return fail(ErrQueueIntegrity)
		}
		q.state.NextSequence = maximum + 1
		if err = q.persistState(true); err != nil {
			return fail(err)
		}
	}
	return q, nil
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
	return atomicPrivateWrite(q.directory, "state.json", raw, replace)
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
	if err != nil || !bytes.Equal(canonical, plain) || request.Sample.Sequence != strconv.FormatUint(seq, 10) || request.Sample.AgentID != q.state.AgentID || request.Sample.ProducerID != q.state.ProducerID || request.Sample.CertificateSHA256 != q.state.CertificateSHA256 {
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
	return q.fault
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
		q.capacity = true
		return empty, ErrQueueCapacity
	}
	var fs syscall.Statfs_t
	if err = syscall.Fstatfs(int(q.directory.Fd()), &fs); err != nil {
		return empty, err
	}
	if fs.Bsize <= 0 || fs.Bavail > math.MaxInt64/uint64(fs.Bsize) || int64(fs.Bavail)*fs.Bsize < needed+q.config.ReserveBytes {
		q.capacity = true
		return empty, ErrQueueCapacity
	}
	if err = ctx.Err(); err != nil {
		return empty, err
	}
	if err = atomicPrivateWrite(q.directory, name, encrypted, false); err != nil {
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
	return QueueStats{Events: q.events, Bytes: q.bytes, MaxEvents: q.config.MaxEvents, MaxBytes: q.config.MaxBytes, State: state}
}
func (q *Outbox) Next() (*PendingSample, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return nil, err
	}
	oldest := ""
	count := 0
	if err := q.walk(func(name string) error {
		if name == "state.json" || name == "instance.lock" {
			return nil
		}
		if _, err := recordSequence(name); err != nil {
			return err
		}
		count++
		if oldest == "" || name < oldest {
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
	return errors.Join(q.lock.Close(), q.directory.Close())
}
