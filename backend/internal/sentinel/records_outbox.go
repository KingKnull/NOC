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
	"noc.local/platform/internal/spoolpublish"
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
	accounting                  *capacityLedger
	closed, capacity, ambiguous bool
	checkpointRaw               []byte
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
	bootstrapped, err := spoolpublish.ResumeLockedBootstrap(dir, lock, "instance.lock", recordBootstrapBinding(agentID, producerID), recordBootstrapValidator(agentID, producerID, history), recordLockedBootstrapValidator(agentID, producerID, history))
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	raw, err := readPrivateAt(dir, "state.json", queueMetadataReserve)
	existing := !bootstrapped && !errors.Is(err, syscall.ENOENT)
	if errors.Is(err, syscall.ENOENT) {
		info, statErr := lock.Stat()
		if statErr != nil || info.Size() != 0 {
			return fail(errors.Join(ErrQueueIntegrity, statErr))
		}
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
		if err = q.beginBootstrap(agentID, producerID, history); err != nil {
			return fail(err)
		}
		raw, err = readPrivateAt(dir, "state.json", queueMetadataReserve)
		if err != nil {
			return fail(err)
		}
	} else if err != nil || DecodeStrictJSON(raw, &q.state, queueMetadataReserve) != nil {
		return fail(ErrQueueIntegrity)
	}
	if !validRecordQueueState(q.state, agentID, producerID, history) {
		return fail(ErrQueueIntegrity)
	}
	markerRaw, err := readPrivateAt(dir, "initialized.json", 1024)
	var marker recordQueueMarker
	if err != nil || DecodeStrictJSON(markerRaw, &marker, 1024) != nil || marker != q.marker() {
		return fail(ErrQueueIntegrity)
	}
	q.checkpointRaw = append([]byte(nil), raw...)
	if err = spoolpublish.VerifyBootstrap(dir, recordBootstrapBinding(agentID, producerID), q.state.Key, "instance.lock"); err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	previous := q.state
	candidate, err := spoolpublish.Inspect(dir, "state.json", q.checkpointRaw, q.state.Key, q.checkpointBinding(), queueMetadataReserve)
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	if candidate != nil {
		var next recordQueueState
		if DecodeStrictJSON(candidate.Bytes(), &next, queueMetadataReserve) != nil || !validRecordQueueState(next, agentID, producerID, history) || !recordCheckpointFollows(previous, next) {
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
	maximum := q.state.LastAcknowledged
	var acknowledged *PendingRecord
	if err = q.walk(func(name string) error {
		if candidate != nil && name == candidate.Name() {
			return nil
		}
		if name == "state.json" || name == "initialized.json" || name == "instance.lock" || name == spoolpublish.BootstrapComplete {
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
	if candidate != nil && (q.state.NextSequence > previous.NextSequence && (maximum == math.MaxUint64 || q.state.NextSequence != maximum+1) || q.state.LastAcknowledged > previous.LastAcknowledged && acknowledged == nil) {
		return fail(ErrQueueIntegrity)
	}
	predictedNext := q.state.NextSequence
	if maximum >= predictedNext {
		if maximum != predictedNext || maximum == math.MaxUint64 {
			return fail(ErrQueueIntegrity)
		}
		predictedNext = maximum + 1
	}
	if uint64(q.events) != predictedNext-q.state.LastAcknowledged-1 {
		return fail(ErrQueueIntegrity)
	}
	q.accounting, err = openScopedCapacityLedger(lock, q.state.Key, agentID, producerID, existing, typedCapacityScope)
	if err != nil {
		return fail(errors.Join(ErrQueueIntegrity, err))
	}
	if candidate != nil {
		if err = candidate.Commit(); err != nil {
			return fail(q.markUncertain(err))
		}
		q.checkpointRaw = candidate.Bytes()
	}
	if maximum >= q.state.NextSequence {
		if maximum != q.state.NextSequence || maximum == math.MaxUint64 {
			return fail(ErrQueueIntegrity)
		}
		q.state.NextSequence = maximum + 1
		if err = q.persist(true); err != nil {
			return fail(q.markUncertain(err))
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
func (q *RecordOutbox) checkpointBinding() string {
	return "aether/sentinel/record-checkpoint/v1\x00" + q.state.AgentID + "\x00" + q.state.ProducerID
}
func validRecordQueueState(s recordQueueState, agent, producer string, history []string) bool {
	if s.Format != 1 || s.AgentID != agent || s.ProducerID != producer || !validCertificateHistory(s.CaptureCertificates, s.CertificateSHA256) || !historyExtends(s.CaptureCertificates, history) || s.NextSequence == 0 || s.LastAcknowledged >= s.NextSequence || len(s.Key) != 32 || (s.LastAcknowledged == 0) != (s.LastReceipt == nil) {
		return false
	}
	if s.LastReceipt == nil {
		return true
	}
	r := s.LastReceipt
	return r.ProtocolVersion == 1 && r.Format == sentinelrecords.Format && sentinelrecords.IsCategory(r.Category) && r.Stream == sentinelrecords.Stream && r.AgentID == agent && r.ProducerID == producer && r.Sequence == strconv.FormatUint(s.LastAcknowledged, 10) && IsUUID(r.EventID) && IsUUID(r.ReceiptID) && IsSHA256(r.SHA256) && r.State == "accepted"
}
func recordCheckpointFollows(old, next recordQueueState) bool {
	if old.AgentID != next.AgentID || old.ProducerID != next.ProducerID || !bytes.Equal(old.Key, next.Key) || !historyExtends(old.CaptureCertificates, next.CaptureCertificates) || next.NextSequence < old.NextSequence || next.NextSequence-old.NextSequence > 1 || next.LastAcknowledged < old.LastAcknowledged || next.LastAcknowledged-old.LastAcknowledged > 1 {
		return false
	}
	if next.NextSequence > old.NextSequence && next.LastAcknowledged > old.LastAcknowledged {
		return false
	}
	if next.LastAcknowledged == old.LastAcknowledged {
		if old.LastReceipt == nil || next.LastReceipt == nil {
			return old.LastReceipt == nil && next.LastReceipt == nil
		}
		return *old.LastReceipt == *next.LastReceipt
	}
	return true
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
	if q.accounting != nil {
		state := q.accounting.state
		state.Uncertain = true
		q.fault = errors.Join(q.fault, q.accounting.commit(state))
		q.accounting.state.Uncertain = true
	}
	return q.fault
}
func (q *RecordOutbox) markUncertain(err error) error {
	q.ambiguous = true
	return q.poison(err)
}

func (q *RecordOutbox) rejectCapacity(category string) error {
	q.capacity = true
	if err := q.accounting.rejectTyped(category); err != nil {
		return q.poison(err)
	}
	return ErrQueueCapacity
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
		return empty, q.rejectCapacity(category)
	}
	var fs syscall.Statfs_t
	if err = syscall.Fstatfs(int(q.directory.Fd()), &fs); err != nil {
		return empty, err
	}
	if fs.Bsize <= 0 || fs.Bavail > math.MaxInt64/uint64(fs.Bsize) || int64(fs.Bavail)*fs.Bsize < needed+q.config.ReserveBytes {
		return empty, q.rejectCapacity(category)
	}
	if err = ctx.Err(); err != nil {
		return empty, err
	}
	if err = anonymousPrivateWrite(q.directory, name, encrypted); err != nil {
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
		if name == "state.json" || name == "initialized.json" || name == "instance.lock" || name == spoolpublish.BootstrapComplete {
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
	stats := QueueStats{Events: q.events, Bytes: q.bytes, MaxEvents: q.config.MaxEvents, MaxBytes: q.config.MaxBytes, State: state}
	if q.accounting != nil {
		accounting := q.accounting.state.typedReport()
		stats.TypedCapacityAccounting = &accounting
	}
	return stats
}
func (q *RecordOutbox) Close() error {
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
