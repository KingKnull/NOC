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

	"noc.local/platform/internal/sentinelrecords"
)

type recordQueueState struct {
	Format              int                      `json:"format"`
	AgentID             string                   `json:"agent_id"`
	ProducerID          string                   `json:"producer_id"`
	CertificateSHA256   string                   `json:"certificate_sha256"`
	CaptureCertificates []string                 `json:"capture_certificates"`
	NextSequence        uint64                   `json:"next_sequence"`
	LastAcknowledged    uint64                   `json:"last_acknowledged"`
	LastReceipt         *sentinelrecords.Receipt `json:"last_receipt,omitempty"`
	Key                 []byte                   `json:"key"`
}

// This durable marker distinguishes a never-used directory from a lost queue
// checkpoint even after every record has been acknowledged and removed.
type recordQueueMarker struct {
	Format     int    `json:"format"`
	AgentID    string `json:"agent_id"`
	ProducerID string `json:"producer_id"`
	KeySHA256  string `json:"key_sha256"`
}

// RecordOutbox is a separate typed events stream under an endpoint-owned queue
// directory. Its producer is the persistent numeric-channel producer, but its
// sequence and encryption key are independent. It never resets lost state.
type RecordOutbox struct {
	mu                          sync.Mutex
	directory, lock             *os.File
	config                      QueueConfig
	state                       recordQueueState
	aead                        cipher.AEAD
	events                      int
	bytes                       int64
	fault                       error
	closed, capacity, ambiguous bool
}
type PendingRecord struct {
	Request   sentinelrecords.Request
	Canonical []byte
	SHA256    string
	name      string
	size      int64
}

func OpenRecordOutbox(cfg QueueConfig, agentID, producerID, fingerprint string, history []string) (*RecordOutbox, error) {
	if !IsUUID(agentID) || !IsUUID(producerID) || !validCertificateHistory(history, fingerprint) || cfg.MaxEvents < 1 || cfg.MaxEvents > 100000 || cfg.MaxBytes < queueMetadataReserve || cfg.MaxBytes > 16<<30 || cfg.ReserveBytes < 0 || cfg.ReserveBytes > 1<<40 {
		return nil, ErrQueueIntegrity
	}
	dir, lock, err := lockedDirectory(cfg.Directory, "instance.lock")
	if err != nil {
		return nil, err
	}
	q := &RecordOutbox{directory: dir, lock: lock, config: cfg, bytes: queueMetadataReserve}
	fail := func(err error) (*RecordOutbox, error) { q.Close(); return nil, err }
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
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return fail(err)
		}
		q.state = recordQueueState{Format: 1, AgentID: agentID, ProducerID: producerID, CertificateSHA256: fingerprint, CaptureCertificates: append([]string(nil), history...), NextSequence: 1, Key: key}
		if err = q.persist(false); err != nil {
			return fail(err)
		}
		marker, marshalErr := json.Marshal(q.marker())
		if marshalErr != nil {
			return fail(marshalErr)
		}
		if err = atomicPrivateWrite(dir, "initialized.json", marker, false); err != nil {
			return fail(err)
		}
	} else if err != nil || DecodeStrictJSON(raw, &q.state, queueMetadataReserve) != nil {
		return fail(ErrQueueIntegrity)
	}
	if q.state.Format != 1 || q.state.AgentID != agentID || q.state.ProducerID != producerID || !validCertificateHistory(q.state.CaptureCertificates, q.state.CertificateSHA256) || !historyExtends(q.state.CaptureCertificates, history) || q.state.NextSequence == 0 || q.state.LastAcknowledged >= q.state.NextSequence || len(q.state.Key) != 32 || (q.state.LastAcknowledged == 0) != (q.state.LastReceipt == nil) {
		return fail(ErrQueueIntegrity)
	}
	if q.state.LastReceipt != nil {
		r := q.state.LastReceipt
		if r.ProtocolVersion != 1 || r.Format != sentinelrecords.Format || !sentinelrecords.IsCategory(r.Category) || r.Stream != sentinelrecords.Stream || r.AgentID != agentID || r.ProducerID != producerID || r.Sequence != strconv.FormatUint(q.state.LastAcknowledged, 10) || !IsUUID(r.EventID) || !IsUUID(r.ReceiptID) || !IsSHA256(r.SHA256) || r.State != "accepted" {
			return fail(ErrQueueIntegrity)
		}
	}
	markerRaw, err := readPrivateAt(dir, "initialized.json", 1024)
	var marker recordQueueMarker
	if err != nil || DecodeStrictJSON(markerRaw, &marker, 1024) != nil || marker != q.marker() {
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
	maximum := q.state.LastAcknowledged
	var acknowledged *PendingRecord
	if err = q.walk(func(name string) error {
		if name == "state.json" || name == "initialized.json" || name == "instance.lock" {
			return nil
		}
		sequence, err := typedRecordSequence(name)
		if err != nil {
			return err
		}
		p, err := q.load(name)
		if err != nil {
			return err
		}
		if sequence <= q.state.LastAcknowledged {
			if sequence != q.state.LastAcknowledged || q.state.LastReceipt == nil || !sentinelrecords.Matches(*q.state.LastReceipt, p.Request, p.SHA256) {
				return ErrQueueIntegrity
			}
			acknowledged = p
			return nil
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
	// Strictly FIFO acknowledgments make every pending sequence contiguous. A
	// missing original is a loss/integrity failure, never an empty successful queue.
	expected := maximum - q.state.LastAcknowledged
	if expected != uint64(q.events) {
		return fail(ErrQueueIntegrity)
	}
	if maximum >= q.state.NextSequence {
		if maximum != q.state.NextSequence || maximum == math.MaxUint64 {
			return fail(ErrQueueIntegrity)
		}
		q.state.NextSequence = maximum + 1
		if err = q.persist(true); err != nil {
			return fail(err)
		}
	}
	if uint64(q.events) != q.state.NextSequence-q.state.LastAcknowledged-1 {
		return fail(ErrQueueIntegrity)
	}
	// An ACK checkpoint can precede unlink across a crash. Its full matching
	// receipt authorizes finishing deletion of only that acknowledged original.
	if acknowledged != nil {
		if err = syscall.Unlinkat(int(dir.Fd()), acknowledged.name); err != nil {
			return fail(err)
		}
		if err = dir.Sync(); err != nil {
			return fail(err)
		}
	}
	if err = q.rebind(fingerprint, history); err != nil {
		return fail(err)
	}
	return q, nil
}
func typedRecordSequence(name string) (uint64, error) {
	if len(name) != 27 || !strings.HasSuffix(name, ".record") || !allDigits(name[:20]) {
		return 0, ErrQueueIntegrity
	}
	n, err := strconv.ParseUint(name[:20], 10, 64)
	if err != nil || n == 0 {
		return 0, ErrQueueIntegrity
	}
	return n, nil
}
func (q *RecordOutbox) walk(visit func(string) error) error {
	f, err := openAt(q.directory, ".", syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer f.Close()
	for {
		entries, e := f.ReadDir(64)
		for _, entry := range entries {
			if err = visit(entry.Name()); err != nil {
				return err
			}
		}
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
	}
}
func (q *RecordOutbox) persist(replace bool) error {
	raw, err := json.Marshal(q.state)
	if err != nil || len(raw) > queueMetadataReserve {
		return ErrQueueIntegrity
	}
	return atomicPrivateWrite(q.directory, "state.json", raw, replace)
}
func (q *RecordOutbox) marker() recordQueueMarker {
	return recordQueueMarker{Format: 1, AgentID: q.state.AgentID, ProducerID: q.state.ProducerID, KeySHA256: sentinelrecords.Hash(append([]byte("noc/sentinel-record-queue-key/v1\n"), q.state.Key...))}
}
func (q *RecordOutbox) associatedData(name string) []byte {
	return []byte("noc/sentinel-record-outbox/v1\n" + q.state.AgentID + "\n" + q.state.ProducerID + "\n" + name)
}
func (q *RecordOutbox) load(name string) (*PendingRecord, error) {
	sequence, err := typedRecordSequence(name)
	if err != nil {
		return nil, err
	}
	raw, err := readPrivateAt(q.directory, name, sentinelrecords.MaxBytes+64)
	if err != nil {
		return nil, ErrQueueIntegrity
	}
	n := q.aead.NonceSize()
	if len(raw) < 1+n+q.aead.Overhead() || raw[0] != 1 {
		return nil, ErrQueueIntegrity
	}
	plain, err := q.aead.Open(nil, raw[1:1+n], raw[1+n:], q.associatedData(name))
	if err != nil {
		return nil, ErrQueueIntegrity
	}
	var request sentinelrecords.Request
	if DecodeStrictJSON(plain, &request, sentinelrecords.MaxBytes) != nil {
		return nil, ErrQueueIntegrity
	}
	canonical, err := sentinelrecords.Canonical(request)
	if err != nil || !bytes.Equal(canonical, plain) || request.AgentID != q.state.AgentID || request.ProducerID != q.state.ProducerID || request.Sequence != strconv.FormatUint(sequence, 10) || !slices.Contains(q.state.CaptureCertificates, request.CertificateSHA256) {
		return nil, ErrQueueIntegrity
	}
	return &PendingRecord{request, plain, sentinelrecords.Hash(plain), name, int64(len(raw))}, nil
}
func (q *RecordOutbox) check() error {
	if q.closed {
		return errors.New("sentinel_record_queue_closed")
	}
	return q.fault
}
func (q *RecordOutbox) poison(err error) error {
	q.fault = errors.Join(ErrQueueIntegrity, err)
	return q.fault
}
func (q *RecordOutbox) markUncertain(err error) error {
	q.ambiguous = true
	return q.poison(err)
}

// Enqueue stamps queue-owned event/sequence and current identity exactly once.
// Conflicting caller authority is rejected rather than silently rewritten.
func (q *RecordOutbox) Enqueue(ctx context.Context, request sentinelrecords.Request) (sentinelrecords.Request, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var empty sentinelrecords.Request
	if err := q.check(); err != nil {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if q.state.NextSequence == math.MaxUint64 {
		return empty, ErrQueueIntegrity
	}
	category := sentinelrecords.CategorySoftware
	if request.FileIntegrity != nil {
		category = sentinelrecords.CategoryFIM
	}
	if request.EventID != "" || request.Sequence != "" || request.AgentID != "" && request.AgentID != q.state.AgentID || request.ProducerID != "" && request.ProducerID != q.state.ProducerID || request.CertificateSHA256 != "" && request.CertificateSHA256 != q.state.CertificateSHA256 || request.ProtocolVersion != 0 && request.ProtocolVersion != 1 || request.Format != "" && request.Format != sentinelrecords.Format || request.Category != "" && request.Category != category || request.Stream != "" && request.Stream != sentinelrecords.Stream {
		return empty, sentinelrecords.ErrInvalid
	}
	id, err := sentinelrecords.NewUUID()
	if err != nil {
		return empty, err
	}
	request.ProtocolVersion, request.Format, request.Category, request.Stream = 1, sentinelrecords.Format, category, sentinelrecords.Stream
	request.EventID, request.AgentID, request.ProducerID, request.Sequence, request.CertificateSHA256 = id, q.state.AgentID, q.state.ProducerID, strconv.FormatUint(q.state.NextSequence, 10), q.state.CertificateSHA256
	canonical, err := sentinelrecords.Canonical(request)
	if err != nil {
		return empty, err
	}
	var stored sentinelrecords.Request
	if DecodeStrictJSON(canonical, &stored, sentinelrecords.MaxBytes) != nil {
		return empty, sentinelrecords.ErrInvalid
	}
	name := fmt.Sprintf("%020d.record", q.state.NextSequence)
	nonce := make([]byte, q.aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return empty, err
	}
	encrypted := append([]byte{1}, nonce...)
	encrypted = q.aead.Seal(encrypted, nonce, canonical, q.associatedData(name))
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
		return empty, q.markUncertain(err)
	}
	q.events++
	q.bytes += int64(len(encrypted))
	q.state.NextSequence++
	if err = q.persist(true); err != nil {
		return empty, q.markUncertain(err)
	}
	q.capacity = false
	return stored, nil
}
func (q *RecordOutbox) peek() (*PendingRecord, error) {
	oldest := ""
	count := 0
	if err := q.walk(func(name string) error {
		if name == "state.json" || name == "initialized.json" || name == "instance.lock" {
			return nil
		}
		if _, err := typedRecordSequence(name); err != nil {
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
	if p.Request.Sequence != strconv.FormatUint(q.state.LastAcknowledged+1, 10) {
		return nil, q.poison(ErrQueueIntegrity)
	}
	return p, nil
}
func (q *RecordOutbox) Peek() (*PendingRecord, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return nil, err
	}
	return q.peek()
}
func (q *RecordOutbox) Ack(receipt sentinelrecords.Receipt) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return err
	}
	if q.state.LastReceipt != nil && *q.state.LastReceipt == receipt {
		return nil
	}
	p, err := q.peek()
	if err != nil {
		return err
	}
	if p == nil || !sentinelrecords.Matches(receipt, p.Request, p.SHA256) {
		return errors.New("sentinel_record_receipt_unconfirmed")
	}
	sequence, _ := typedRecordSequence(p.name)
	q.state.LastAcknowledged, q.state.LastReceipt = sequence, &receipt
	if err = q.persist(true); err != nil {
		return q.markUncertain(err)
	}
	if err = syscall.Unlinkat(int(q.directory.Fd()), p.name); err != nil {
		return q.markUncertain(err)
	}
	if err = q.directory.Sync(); err != nil {
		return q.markUncertain(err)
	}
	q.events--
	q.bytes -= p.size
	q.capacity = false
	return nil
}
func (q *RecordOutbox) rebind(fingerprint string, history []string) error {
	if !validCertificateHistory(history, fingerprint) || !historyExtends(q.state.CaptureCertificates, history) {
		return ErrQueueIntegrity
	}
	if fingerprint == q.state.CertificateSHA256 {
		return nil
	}
	q.state.CertificateSHA256, q.state.CaptureCertificates = fingerprint, append([]string(nil), history...)
	if err := q.persist(true); err != nil {
		return q.markUncertain(err)
	}
	return nil
}
func (q *RecordOutbox) Rebind(fingerprint string, history []string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return err
	}
	return q.rebind(fingerprint, history)
}
func (q *RecordOutbox) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	state := "ready"
	if q.fault != nil {
		state = "integrity_failure"
		if q.ambiguous {
			state = "uncertain"
		}
	} else if q.closed {
		state = "closed"
	} else if q.capacity || q.events >= q.config.MaxEvents || q.bytes+queueMetadataReserve >= q.config.MaxBytes {
		state = "capacity"
	}
	return QueueStats{Events: q.events, Bytes: q.bytes, MaxEvents: q.config.MaxEvents, MaxBytes: q.config.MaxBytes, State: state}
}
func (q *RecordOutbox) Close() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil
	}
	q.closed = true
	return errors.Join(q.lock.Close(), q.directory.Close())
}
