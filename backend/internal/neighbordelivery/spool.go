package neighbordelivery

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/topology"
)

type SpoolOptions struct {
	Directory  string
	Identity   Identity
	MaxRecords int
	MaxBytes   int64
}

type Record struct {
	SchemaVersion   int                     `json:"schema_version"`
	BatchID         string                  `json:"batch_id"`
	Identity        Identity                `json:"identity"`
	Options         neighborcapture.Options `json:"options"`
	WirePayload     []byte                  `json:"wire_payload"`
	WireSHA256      string                  `json:"wire_sha256"`
	OriginalCapture []byte                  `json:"original_capture"`
	OriginalSHA256  string                  `json:"original_sha256"`
}

type receiptArchive struct {
	SchemaVersion int       `json:"schema_version"`
	BatchID       string    `json:"batch_id"`
	PayloadSHA256 string    `json:"payload_sha256"`
	Receipt       []byte    `json:"receipt"`
	ReceiptSHA256 string    `json:"receipt_sha256"`
	ConfirmedAt   time.Time `json:"confirmed_at"`
}

// KernelAccounting describes only validated captures retained in this local
// spool, including acknowledged originals. Samples are observed uint32 modulo
// socket windows; sums are not exhaustive network/protocol loss totals.
type KernelAccounting struct {
	Scope                  string `json:"scope"`
	CounterSemantics       string `json:"counter_semantics"`
	MeasuredRecords        int    `json:"measured_records"`
	UnsupportedRecords     int    `json:"unsupported_records"`
	UnavailableRecords     int    `json:"unavailable_records"`
	LegacyUnknownRecords   int    `json:"legacy_unknown_records"`
	MeasuredSocketReceived uint64 `json:"measured_socket_received"`
	MeasuredSocketDropped  uint64 `json:"measured_socket_dropped"`
}

func (k *KernelAccounting) add(sample *neighborcapture.KernelStats) {
	if sample == nil {
		k.LegacyUnknownRecords++
		return
	}
	switch sample.State {
	case "measured":
		k.MeasuredRecords++
		// Validated originals bound each sample to uint32 and this namespace
		// to500 records, so these aggregate uint64 additions cannot overflow.
		k.MeasuredSocketReceived += *sample.Received
		k.MeasuredSocketDropped += *sample.Dropped
	case "unsupported":
		k.UnsupportedRecords++
	case "unavailable":
		// Current validation refuses failed accounting as an original. Keep
		// this category explicit without reclassifying failure as measured.
		k.UnavailableRecords++
	}
}

type Stats struct {
	Pending           int              `json:"pending"`
	Acknowledged      int              `json:"acknowledged"`
	Records           int              `json:"records"`
	RetainedBytes     int64            `json:"retained_bytes"`
	MaxRecords        int              `json:"max_records"`
	MaxBytes          int64            `json:"max_bytes"`
	OriginalsRetained bool             `json:"originals_retained"`
	KernelAccounting  KernelAccounting `json:"kernel_accounting"`
}

type Spool struct {
	mu             sync.Mutex
	opts           SpoolOptions
	directory      *os.File
	lock           *os.File
	closed         bool
	identitySHA256 string
}

func same(a, b any) bool {
	x, e1 := json.Marshal(a)
	y, e2 := json.Marshal(b)
	return e1 == nil && e2 == nil && string(x) == string(y)
}

func OpenSpool(opts SpoolOptions) (*Spool, error) {
	if !validPath(opts.Directory) || opts.Identity.Validate() != nil || opts.MaxRecords < 1 || opts.MaxRecords > 500 || opts.MaxBytes < 1<<20 || opts.MaxBytes > 1<<30 {
		return nil, ErrConfig
	}
	parent, err := logcollector.OpenNoFollow(filepath.Dir(opts.Directory), syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, ErrIntegrity
	}
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return nil, ErrIntegrity
	}
	if err = syscall.Mkdirat(int(parent.Fd()), filepath.Base(opts.Directory), 0700); err != nil && !errors.Is(err, syscall.EEXIST) {
		return nil, ErrIntegrity
	}
	if err = parent.Sync(); err != nil {
		return nil, ErrIntegrity
	}
	fd, err := syscall.Openat(int(parent.Fd()), filepath.Base(opts.Directory), syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrIntegrity
	}
	dir := os.NewFile(uintptr(fd), "neighbor-spool-directory")
	fail := func() (*Spool, error) { dir.Close(); return nil, ErrIntegrity }
	info, err = dir.Stat()
	meta, ok := fileMetadata(info)
	if err != nil || !ok || !info.IsDir() || meta.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return fail()
	}
	fd, err = syscall.Openat(int(dir.Fd()), ".neighbor.lock", syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return fail()
	}
	lock := os.NewFile(uintptr(fd), "neighbor-spool-lock")
	info, err = lock.Stat()
	meta, ok = fileMetadata(info)
	if err != nil || !ok || !info.Mode().IsRegular() || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 || info.Mode().Perm()&0177 != 0 {
		lock.Close()
		return fail()
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		dir.Close()
		return nil, ErrConcurrent
	}
	s := &Spool{opts: opts, directory: dir, lock: lock}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	raw, err := spoolpublish.ReadPrivate(dir, "identity.json", 64<<10)
	initializing := false
	if errors.Is(err, os.ErrNotExist) {
		// Initialize only a truly new, empty namespace. A missing identity in a
		// retained spool cannot silently replace or rebind its original records.
		names, e := s.names()
		if e != nil || len(names) != 1 || names[0] != ".neighbor.lock" || info.Size() != 0 {
			return nil, ErrIntegrity
		}
		raw, _ = json.Marshal(opts.Identity)
		if err = s.publish("identity.json", raw); err != nil {
			return nil, err
		}
		initializing = true
	} else if err != nil {
		return nil, ErrIntegrity
	}
	var identity Identity
	if evidence.Strict(raw, &identity) != nil || !same(identity, opts.Identity) {
		return nil, ErrIntegrity
	}
	s.identitySHA256 = evidence.Hash(raw)
	if initializing {
		if n, e := lock.WriteAt([]byte(s.identitySHA256), 0); e != nil || n != 64 {
			return nil, ErrIntegrity
		}
		if err = lock.Sync(); err != nil {
			return nil, ErrIntegrity
		}
	}
	marker := make([]byte, 65)
	n, e := lock.ReadAt(marker, 0)
	if e != nil && e != io.EOF || n != 64 || string(marker[:n]) != s.identitySHA256 {
		return nil, ErrIntegrity
	}
	if _, _, err = s.scan(0); err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}

func fileMetadata(info os.FileInfo) (*syscall.Stat_t, bool) {
	if info == nil {
		return nil, false
	}
	s, ok := info.Sys().(*syscall.Stat_t)
	return s, ok
}

func (s *Spool) fence() error {
	current, err := logcollector.OpenNoFollow(s.opts.Directory, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return ErrIntegrity
	}
	defer current.Close()
	a, e1 := current.Stat()
	b, e2 := s.directory.Stat()
	meta, ok := fileMetadata(a)
	if e1 != nil || e2 != nil || !ok || !os.SameFile(a, b) || meta.Uid != uint32(os.Geteuid()) || a.Mode().Perm()&0077 != 0 {
		return ErrIntegrity
	}
	fd, err := syscall.Openat(int(s.directory.Fd()), ".neighbor.lock", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ErrIntegrity
	}
	f := os.NewFile(uintptr(fd), "neighbor-current-lock")
	defer f.Close()
	a, e1 = f.Stat()
	b, e2 = s.lock.Stat()
	meta, ok = fileMetadata(a)
	if e1 != nil || e2 != nil || !ok || !os.SameFile(a, b) || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 || a.Mode().Perm()&0177 != 0 || a.Size() != 64 {
		return ErrIntegrity
	}
	marker := make([]byte, 64)
	if n, e := f.ReadAt(marker, 0); e != nil || n != 64 || string(marker) != s.identitySHA256 {
		return ErrIntegrity
	}
	return nil
}

func (s *Spool) names() ([]string, error) {
	fd, err := syscall.Openat(int(s.directory.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrIntegrity
	}
	f := os.NewFile(uintptr(fd), "neighbor-spool-scan")
	defer f.Close()
	entries, err := f.ReadDir(s.opts.MaxRecords*2 + 4)
	if err != nil && err != io.EOF || len(entries) > s.opts.MaxRecords*2+2 {
		return nil, ErrCapacity
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil, ErrIntegrity
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func (r Record) Validate(identity Identity) error {
	_, err := r.validatedOriginal(identity)
	return err
}

// validatedOriginal returns only fully validated retained capture data. Scanning
// can derive summaries without decoding or retaining a second full original.
func (r Record) validatedOriginal(identity Identity) (neighborcapture.Result, error) {
	var original neighborcapture.Result
	if r.SchemaVersion != 1 || !uuid.MatchString(r.BatchID) || r.Options.BatchID != r.BatchID || !same(r.Identity, identity) || !same(r.Options.Profile, identity.Profile) || !same(r.Options.Binding, identity.Binding) || r.Options.ProfileHash != identity.ProfileHash || r.Options.Validate() != nil || len(r.WirePayload) < 1 || len(r.WirePayload) > MaxWireBytes || len(r.OriginalCapture) < 1 || len(r.OriginalCapture) > MaxOriginalBytes || evidence.Hash(r.WirePayload) != r.WireSHA256 || evidence.Hash(r.OriginalCapture) != r.OriginalSHA256 {
		return original, ErrIntegrity
	}
	var batch topology.Batch
	if evidence.Strict(r.WirePayload, &batch) != nil || evidence.Strict(r.OriginalCapture, &original) != nil || !same(batch, original.Batch) || batch.BatchID != r.BatchID || batch.ProfileHash != identity.ProfileHash || batch.Complete || original.Validate(r.Options) != nil {
		return neighborcapture.Result{}, ErrIntegrity
	}
	return original, nil
}

// scan validates the complete namespace while retaining only the requested
// pending prefix. Acknowledged originals are never accumulated in memory.
func (s *Spool) scan(pendingLimit int) ([]Record, Stats, error) {
	stats := Stats{MaxRecords: s.opts.MaxRecords, MaxBytes: s.opts.MaxBytes, OriginalsRetained: true, RetainedBytes: 64, KernelAccounting: KernelAccounting{Scope: "retained_local_captures", CounterSemantics: "observed_uint32_modulo_socket_samples_may_wrap"}}
	if s.closed || s.fence() != nil {
		return nil, stats, ErrIntegrity
	}
	names, err := s.names()
	if err != nil {
		return nil, stats, err
	}
	recordNames := make([]string, 0, s.opts.MaxRecords)
	receiptNames := map[string]bool{}
	identityPresent := false
	for _, name := range names {
		switch {
		case name == ".neighbor.lock":
		case name == "identity.json":
			identityPresent = true
		case strings.HasSuffix(name, ".record") && uuid.MatchString(strings.TrimSuffix(name, ".record")):
			recordNames = append(recordNames, name)
		case strings.HasSuffix(name, ".receipt") && uuid.MatchString(strings.TrimSuffix(name, ".receipt")):
			receiptNames[strings.TrimSuffix(name, ".receipt")] = true
		default:
			return nil, stats, ErrIntegrity
		}
	}
	if !identityPresent {
		return nil, stats, ErrIntegrity
	}
	stats.Records = len(recordNames)
	if stats.Records > s.opts.MaxRecords {
		return nil, stats, ErrCapacity
	}
	read := func(name string, limit int) ([]byte, error) {
		raw, err := spoolpublish.ReadPrivate(s.directory, name, limit)
		if err != nil {
			return nil, ErrIntegrity
		}
		stats.RetainedBytes += int64(len(raw))
		if stats.RetainedBytes > s.opts.MaxBytes {
			return nil, ErrCapacity
		}
		return raw, nil
	}
	raw, err := read("identity.json", 64<<10)
	if err != nil {
		return nil, stats, err
	}
	var identity Identity
	if evidence.Strict(raw, &identity) != nil || !same(identity, s.opts.Identity) || evidence.Hash(raw) != s.identitySHA256 {
		return nil, stats, ErrIntegrity
	}
	pending := make([]Record, 0, pendingLimit)
	// names() sorts filenames, so the retained prefix is in batch-ID order.
	// Every later pending/acknowledged original still undergoes full validation.
	for _, name := range recordNames {
		raw, err := read(name, MaxRecordBytes)
		if err != nil {
			return nil, stats, err
		}
		var r Record
		if evidence.Strict(raw, &r) != nil || name != r.BatchID+".record" {
			return nil, stats, ErrIntegrity
		}
		original, err := r.validatedOriginal(s.opts.Identity)
		if err != nil {
			return nil, stats, err
		}
		stats.KernelAccounting.add(original.Stats.Kernel)
		if !receiptNames[r.BatchID] {
			stats.Pending++
			if len(pending) < pendingLimit {
				pending = append(pending, r)
			}
			continue
		}
		raw, err = read(r.BatchID+".receipt", MaxReceiptBytes*2)
		if err != nil {
			return nil, stats, err
		}
		var a receiptArchive
		if evidence.Strict(raw, &a) != nil || a.SchemaVersion != 1 || a.BatchID != r.BatchID || a.ConfirmedAt.IsZero() || a.ConfirmedAt.After(time.Now().Add(30*time.Second)) || evidence.Hash(a.Receipt) != a.ReceiptSHA256 || a.PayloadSHA256 != r.WireSHA256 || ValidateReceipt(a.Receipt, r, time.Now()) != nil {
			return nil, stats, ErrIntegrity
		}
		stats.Acknowledged++
		delete(receiptNames, r.BatchID)
	}
	if len(receiptNames) != 0 {
		return nil, stats, ErrIntegrity
	}
	return pending, stats, nil
}

func (s *Spool) publish(name string, raw []byte) error {
	f, err := spoolpublish.OpenAnonymous(s.directory)
	if err != nil {
		return ErrIntegrity
	}
	defer f.Close()
	if n, e := f.Write(raw); e != nil || n != len(raw) {
		return ErrIntegrity
	}
	if err = f.Sync(); err != nil {
		return ErrIntegrity
	}
	if err = spoolpublish.LinkAnonymous(f, s.directory, name); err != nil {
		return ErrIntegrity
	}
	if err = s.directory.Sync(); err != nil {
		return ErrIntegrity
	}
	if err = f.Close(); err != nil {
		return ErrIntegrity
	}
	return nil
}

func (s *Spool) Enqueue(opts neighborcapture.Options, result neighborcapture.Result) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var empty Record
	if s.closed || result.Validate(opts) != nil {
		return empty, ErrIntegrity
	}
	wire, err := json.Marshal(result.Batch)
	if err != nil {
		return empty, ErrIntegrity
	}
	original, err := json.Marshal(result)
	if err != nil {
		return empty, ErrIntegrity
	}
	r := Record{SchemaVersion: 1, BatchID: opts.BatchID, Identity: s.opts.Identity, Options: opts, WirePayload: wire, WireSHA256: evidence.Hash(wire), OriginalCapture: original, OriginalSHA256: evidence.Hash(original)}
	if r.Validate(s.opts.Identity) != nil {
		return empty, ErrIntegrity
	}
	raw, err := json.Marshal(r)
	if err != nil || len(raw) > MaxRecordBytes {
		return empty, ErrCapacity
	}
	_, stats, err := s.scan(0)
	if err != nil {
		return empty, err
	}
	old, err := spoolpublish.ReadPrivate(s.directory, r.BatchID+".record", MaxRecordBytes)
	if err == nil {
		if string(old) != string(raw) {
			return empty, ErrIntegrity
		}
		return r, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return empty, ErrIntegrity
	}
	// Reserve a maximum-size receipt for every retained unconfirmed record so
	// local acknowledgement never exceeds a previously accepted spool budget.
	if stats.Records >= s.opts.MaxRecords || stats.RetainedBytes+int64(len(raw))+int64((stats.Pending+1)*MaxReceiptBytes*2) > s.opts.MaxBytes {
		return empty, ErrCapacity
	}
	if err = s.publish(r.BatchID+".record", raw); err != nil {
		return empty, err
	}
	return r, nil
}

func (s *Spool) Pending(limit int) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit < 1 || limit > 100 {
		return nil, ErrConfig
	}
	pending, _, err := s.scan(limit)
	if err != nil {
		return nil, err
	}
	return pending, nil
}

func (s *Spool) Stats() (Stats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, stats, err := s.scan(0)
	return stats, err
}

func (s *Spool) Acknowledge(batchID string, receipt []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !uuid.MatchString(batchID) {
		return ErrIntegrity
	}
	_, stats, err := s.scan(0)
	if err != nil {
		return err
	}
	raw, err := spoolpublish.ReadPrivate(s.directory, batchID+".record", MaxRecordBytes)
	if err != nil {
		return ErrIntegrity
	}
	var r Record
	if evidence.Strict(raw, &r) != nil || r.Validate(s.opts.Identity) != nil || ValidateReceipt(receipt, r, time.Now()) != nil {
		return ErrReceipt
	}
	prior, err := spoolpublish.ReadPrivate(s.directory, batchID+".receipt", MaxReceiptBytes*2)
	if err == nil {
		var a receiptArchive
		if evidence.Strict(prior, &a) != nil || string(a.Receipt) != string(receipt) {
			return ErrIntegrity
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return ErrIntegrity
	}
	a := receiptArchive{SchemaVersion: 1, BatchID: batchID, PayloadSHA256: r.WireSHA256, Receipt: append([]byte(nil), receipt...), ReceiptSHA256: evidence.Hash(receipt), ConfirmedAt: time.Now().UTC()}
	raw, err = json.Marshal(a)
	if err != nil || len(raw) > MaxReceiptBytes*2 || stats.RetainedBytes+int64(len(raw)) > s.opts.MaxBytes {
		return ErrCapacity
	}
	return s.publish(batchID+".receipt", raw)
}

func (s *Spool) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	err := syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
	err = errors.Join(err, s.lock.Close(), s.directory.Close())
	if err != nil {
		return ErrIntegrity
	}
	return nil
}
