// Package logcollector supplies bounded Linux collection and durable delivery.
package logcollector

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/spoolpublish"
)

var ErrCapacity = errors.New("collector_buffer_full")
var ErrIntegrity = errors.New("collector_buffer_integrity_failure")
var ErrConcurrent = errors.New("collector_already_running")
var ErrInputGap = errors.New("collector_input_gap")
var ErrOversized = errors.New("collector_event_quarantined_at_limit")
var ErrRewriteGap = errors.New("copytruncate_or_rewrite_gap_detected")
var ErrRotationScanLimit = errors.New("rotation_directory_budget_exceeded")
var ErrJournalSource = errors.New("journal_cursor_or_access_unavailable")
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const MaxEventBytes = 64 << 10
const MaxPositions = 128

type Options struct {
	Directory           string
	SourceID            string
	MaxBytes            int64
	MaxEvents           int
	ReserveBytes        uint64
	Sentinel            *SentinelProvenance
	CaptureCertificates []string
}

// SentinelProvenance is captured with the original, never rewritten on retry.
type SentinelProvenance struct {
	AgentID           string `json:"agent_id"`
	CertificateSHA256 string `json:"certificate_sha256"`
	ConfigRevision    string `json:"config_revision"`
	ConfigSHA256      string `json:"config_sha256"`
}

func (p SentinelProvenance) Validate() error {
	n, err := strconv.ParseUint(p.ConfigRevision, 10, 64)
	if !uuidPattern.MatchString(p.AgentID) || err != nil || n == 0 || strconv.FormatUint(n, 10) != p.ConfigRevision {
		return ErrIntegrity
	}
	for _, hash := range []string{p.CertificateSHA256, p.ConfigSHA256} {
		if len(hash) != 64 || strings.ToLower(hash) != hash {
			return ErrIntegrity
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return ErrIntegrity
		}
	}
	return nil
}

type Position struct {
	InputID      string `json:"input_id"`
	Generation   string `json:"generation"`
	Kind         string `json:"kind"`
	Path         string `json:"path,omitempty"`
	Device       uint64 `json:"device,omitempty"`
	Inode        uint64 `json:"inode,omitempty"`
	Offset       int64  `json:"offset"`
	PrefixSHA256 string `json:"prefix_sha256,omitempty"`
	PrefixBytes  int    `json:"prefix_bytes,omitempty"`
	AnchorSHA256 string `json:"anchor_sha256,omitempty"`
	AnchorBytes  int    `json:"anchor_bytes,omitempty"`
	Cursor       string `json:"cursor,omitempty"`
	BootID       string `json:"boot_id,omitempty"`
	Superseded   bool   `json:"superseded,omitempty"`
}
type Event struct {
	Format      string              `json:"format"`
	EventID     string              `json:"event_id"`
	SourceID    string              `json:"source_id"`
	RawBase64   string              `json:"raw_base64"`
	RawSHA256   string              `json:"raw_sha256"`
	ObservedAt  string              `json:"observed_at"`
	InputID     string              `json:"input_id"`
	Generation  string              `json:"generation"`
	StartOffset int64               `json:"start_offset"`
	EndOffset   int64               `json:"end_offset"`
	Incomplete  bool                `json:"incomplete"`
	Reason      string              `json:"reason,omitempty"`
	Mode        string              `json:"mode"`
	Checkpoint  Position            `json:"checkpoint"`
	Sentinel    *SentinelProvenance `json:"sentinel,omitempty"`
}
type diskState struct {
	Format                    string              `json:"format"`
	SourceID                  string              `json:"source_id"`
	Namespace                 string              `json:"namespace"`
	SentinelAgentID           string              `json:"sentinel_agent_id,omitempty"`
	SentinelCertificateSHA256 string              `json:"sentinel_certificate_sha256,omitempty"`
	CaptureCertificates       []string            `json:"capture_certificates,omitempty"`
	Positions                 map[string]Position `json:"positions"`
	Active                    map[string]string   `json:"active"`
}
type Stats struct {
	QueuedEvents      int         `json:"queued_events"`
	QueuedBytes       int64       `json:"queued_bytes"`
	MaxEvents         int         `json:"max_events"`
	MaxBytes          int64       `json:"max_bytes"`
	DeliveryGuarantee string      `json:"delivery_guarantee"`
	State             string      `json:"state"`
	Accounting        *Accounting `json:"accounting,omitempty"`
}
type Store struct {
	mu            sync.Mutex
	opts          Options
	lock          *os.File
	aead          cipher.AEAD
	state         diskState
	events        map[string]Event
	sizes         map[string]int64
	bytes         int64
	closed        bool
	fault         error
	capacity      bool
	accounting    *accountingLedger
	directory     *os.File
	key           []byte
	checkpointRaw []byte
	deliveryAfter string // volatile fair-attempt cursor; never checkpoint authority
}

func Hash(raw []byte) string { x := sha256.Sum256(raw); return hex.EncodeToString(x[:]) }
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	x := hex.EncodeToString(b[:])
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:], nil
}
func identity(namespace, input, generation string, start, end int64, cursor string) string {
	x := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%d\x00%s", namespace, input, generation, start, end, cursor)))
	b := x[:16]
	b[6] = (b[6] & 15) | 80
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// OpenNoFollow rejects symlinks in every component and special-file blocking.
func OpenNoFollow(path string, flags int, mode uint32) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrIntegrity
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts[:len(parts)-1] {
		next, e := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if e != nil {
			return nil, e
		}
		fd = next
	}
	last, e := syscall.Openat(fd, parts[len(parts)-1], flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, mode)
	syscall.Close(fd)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(last), path), nil
}
func syncDir(path string) error {
	f, err := OpenNoFollow(path, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func privateDir(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ErrIntegrity
	}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err = privateDir(filepath.Dir(path)); err != nil {
			return err
		}
		if err = os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err = syncDir(filepath.Dir(path)); err != nil {
			return err
		}
	}
	f, err := OpenNoFollow(path, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.IsDir() {
		return ErrIntegrity
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uint32(os.Geteuid()) {
		return ErrIntegrity
	}
	return nil
}
func ReadFile(path string, max int64, private bool) ([]byte, error) {
	f, err := OpenNoFollow(path, syscall.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > max || private && info.Mode().Perm()&0077 != 0 {
		return nil, ErrIntegrity
	}
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(raw)) > max {
		return nil, ErrIntegrity
	}
	return raw, nil
}
func StrictJSON(raw []byte, out any) error {
	if !utf8.Valid(raw) {
		return ErrIntegrity
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	nodes := 0
	var visit func(int) error
	visit = func(depth int) error {
		nodes++
		if depth > 24 || nodes > 10000 {
			return ErrIntegrity
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			if delim == '{' {
				keys := map[string]bool{}
				for d.More() {
					k, err := d.Token()
					s, ok := k.(string)
					if err != nil || !ok || keys[s] {
						return ErrIntegrity
					}
					keys[s] = true
					if err = visit(depth + 1); err != nil {
						return err
					}
				}
			} else if delim == '[' {
				for d.More() {
					if err = visit(depth + 1); err != nil {
						return err
					}
				}
			} else {
				return ErrIntegrity
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := visit(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return ErrIntegrity
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out)
}

func publish(path string, raw []byte, exclusive bool) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".publish-")
	if err != nil {
		return err
	}
	tmp := temp.Name()
	defer os.Remove(tmp)
	if err = temp.Chmod(0600); err == nil {
		_, err = temp.Write(raw)
	}
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if exclusive {
		err = os.Link(tmp, path)
	} else {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		return err
	}
	if exclusive {
		if err = os.Remove(tmp); err != nil {
			return err
		}
	}
	return syncDir(dir)
}
func (s *Store) save() error {
	raw, err := json.Marshal(s.state)
	if err != nil || len(raw) > 1<<20 {
		return s.poison(ErrIntegrity)
	}
	if bytes.Equal(raw, s.checkpointRaw) {
		return nil
	}
	if len(s.checkpointRaw) == 0 {
		return s.poison(ErrIntegrity)
	} else {
		err = spoolpublish.Replace(s.directory, "state.json", s.checkpointRaw, raw, s.key, s.checkpointBinding(), 1<<20)
	}
	if err != nil {
		return s.poison(err)
	}
	s.checkpointRaw = append([]byte(nil), raw...)
	return nil
}
func validCaptureHistory(history []string, current string) bool {
	if len(history) < 1 || len(history) > 64 || history[len(history)-1] != current {
		return false
	}
	seen := map[string]bool{}
	for _, hash := range history {
		if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" || seen[hash] {
			return false
		}
		seen[hash] = true
	}
	return true
}
func (s *Store) captureHistory() []string {
	if s.state.Format == "noc/log-collector-state/v1" {
		return []string{s.state.SentinelCertificateSHA256}
	}
	return s.state.CaptureCertificates
}
func (s *Store) historyAllowed(opts Options) bool {
	prior := s.captureHistory()
	if s.state.Format == "noc/log-collector-state/v1" && len(s.state.CaptureCertificates) != 0 || !validCaptureHistory(prior, s.state.SentinelCertificateSHA256) {
		return false
	}
	if len(opts.CaptureCertificates) == 0 {
		return s.state.Format == "noc/log-collector-state/v1" && s.state.SentinelCertificateSHA256 == opts.Sentinel.CertificateSHA256
	}
	return len(prior) <= len(opts.CaptureCertificates) && slices.Equal(prior, opts.CaptureCertificates[:len(prior)])
}

func Open(opts Options) (*Store, error) {
	if opts.Sentinel != nil {
		if err := opts.Sentinel.Validate(); err != nil {
			return nil, err
		}
		copy := *opts.Sentinel
		opts.Sentinel = &copy
	}
	if len(opts.CaptureCertificates) > 0 {
		if opts.Sentinel == nil || !validCaptureHistory(opts.CaptureCertificates, opts.Sentinel.CertificateSHA256) {
			return nil, ErrIntegrity
		}
		opts.CaptureCertificates = append([]string(nil), opts.CaptureCertificates...)
	}
	if !uuidPattern.MatchString(opts.SourceID) || opts.MaxBytes < 1<<20 || opts.MaxBytes > 1<<40 || opts.MaxEvents < 1 || opts.MaxEvents > 1000000 {
		return nil, errors.New("invalid_collector_storage_config")
	}
	if err := privateDir(opts.Directory); err != nil {
		return nil, err
	}
	info, err := os.Stat(opts.Directory)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		return nil, ErrIntegrity
	}
	directory, err := OpenNoFollow(opts.Directory, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Openat(int(directory.Fd()), ".collector.lock", syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0600)
	if err != nil {
		directory.Close()
		return nil, err
	}
	lock := os.NewFile(uintptr(fd), "log-spool-lock")
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		directory.Close()
		lock.Close()
		return nil, ErrConcurrent
	}
	lockInfo, err := lock.Stat()
	meta, ok := lockInfoSys(lockInfo)
	if err != nil || !lockInfo.Mode().IsRegular() || lockInfo.Mode().Perm()&0077 != 0 || !ok || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 {
		directory.Close()
		lock.Close()
		return nil, ErrIntegrity
	}
	s := &Store{opts: opts, lock: lock, directory: directory, events: map[string]Event{}, sizes: map[string]int64{}}
	success := false
	defer func() {
		if !success {
			s.Close()
		}
	}()
	bootstrapped, err := spoolpublish.ResumeLockedBootstrap(directory, lock, ".collector.lock", s.bootstrapBinding(), s.bootstrapValidator, s.lockedBootstrapValidator)
	if err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	key, err := s.readPrivate("buffer.key", 32)
	raw, stateErr := s.readPrivate("state.json", 1<<20)
	existing := !bootstrapped && !errors.Is(stateErr, os.ErrNotExist)
	if errors.Is(err, os.ErrNotExist) || errors.Is(stateErr, os.ErrNotExist) {
		// Missing identity/checkpoints in an existing spool must never silently
		// become a new key/namespace, even after all events were acknowledged.
		if !errors.Is(err, os.ErrNotExist) || !errors.Is(stateErr, os.ErrNotExist) || lockInfo.Size() != 0 {
			return nil, ErrIntegrity
		}
		if e := s.walk(func(name string) error {
			if name != ".collector.lock" {
				return ErrIntegrity
			}
			return nil
		}); e != nil {
			return nil, e
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, ErrIntegrity
	}
	s.key = append([]byte(nil), key...)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s.aead, err = cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if errors.Is(stateErr, os.ErrNotExist) {
		namespace, e := NewID()
		if e != nil {
			return nil, e
		}
		s.state = diskState{Format: "noc/log-collector-state/v1", SourceID: opts.SourceID, Namespace: namespace, Positions: map[string]Position{}, Active: map[string]string{}}
		if opts.Sentinel != nil {
			s.state.SentinelAgentID = opts.Sentinel.AgentID
			s.state.SentinelCertificateSHA256 = opts.Sentinel.CertificateSHA256
			if len(opts.CaptureCertificates) > 1 {
				s.state.Format = "noc/log-collector-state/v2"
				s.state.CaptureCertificates = append([]string(nil), opts.CaptureCertificates...)
			}
		}
		if err = s.beginBootstrap(); err != nil {
			return nil, err
		}
		raw, stateErr = s.readPrivate("state.json", 1<<20)
		if stateErr != nil {
			return nil, stateErr
		}
	} else if stateErr != nil || StrictJSON(raw, &s.state) != nil {
		return nil, ErrIntegrity
	}
	if !s.validState(s.state) {
		return nil, ErrIntegrity
	}
	s.checkpointRaw = append([]byte(nil), raw...)
	if err = spoolpublish.VerifyBootstrap(directory, s.bootstrapBinding(), key, ".collector.lock"); err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	previous := cloneState(s.state)
	candidate, err := spoolpublish.Inspect(s.directory, "state.json", s.checkpointRaw, key, s.checkpointBinding(), 1<<20)
	if err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	if candidate != nil {
		var next diskState
		if StrictJSON(candidate.Bytes(), &next) != nil || !s.validState(next) {
			return nil, ErrIntegrity
		}
		s.state = next
	}
	if err = s.walk(func(name string) error {
		if candidate != nil && name == candidate.Name() {
			return nil
		}
		if name == "state.json" || name == "buffer.key" || name == ".collector.lock" || name == spoolpublish.BootstrapComplete {
			return nil
		}
		if strings.HasPrefix(name, ".publish-") {
			return errors.New("collector_unconfirmed_publication_requires_review")
		}
		if !strings.HasSuffix(name, ".event") {
			return ErrIntegrity
		}
		id := strings.TrimSuffix(name, ".event")
		if !uuidPattern.MatchString(id) {
			return ErrIntegrity
		}
		event, err := s.readEvent(id)
		if err != nil {
			return err
		}
		ciphertext, err := s.readPrivate(name, MaxEventBytes*2+8192)
		if err != nil {
			return err
		}
		metadata := event
		metadata.RawBase64 = ""
		s.events[id] = metadata
		s.sizes[id] = int64(len(ciphertext))
		s.bytes += int64(len(ciphertext))
		if s.bytes > opts.MaxBytes || len(s.events) > opts.MaxEvents {
			return ErrCapacity
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if candidate != nil && !s.checkpointFollows(previous, s.state) {
		return nil, ErrIntegrity
	}
	// Authenticate every cursor/offset chain before any accounting mutation.
	for _, event := range s.ordered(opts.MaxEvents + 1) {
		if err = s.advance(event); err != nil {
			return nil, err
		}
	}
	s.accounting, err = openAccounting(lock, key, opts.SourceID, s.state.Namespace, s.state.SentinelAgentID, existing)
	if err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	if candidate != nil {
		if err = candidate.Commit(); err != nil {
			return nil, s.poison(err)
		}
		s.checkpointRaw = candidate.Bytes()
	}
	if opts.Sentinel != nil && s.state.SentinelCertificateSHA256 != opts.Sentinel.CertificateSHA256 {
		s.state.Format = "noc/log-collector-state/v2"
		s.state.SentinelCertificateSHA256 = opts.Sentinel.CertificateSHA256
		s.state.CaptureCertificates = append([]string(nil), opts.CaptureCertificates...)
	}
	if err = s.save(); err != nil {
		return nil, err
	}
	success = true
	return s, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	accountingErr := s.fault
	if s.accounting != nil && s.fault == nil {
		state := s.accounting.state
		state.Active = false
		accountingErr = s.accounting.commit(state)
		if accountingErr != nil {
			accountingErr = s.poison(accountingErr)
		}
	}
	var lockErr, dirErr error
	if s.lock != nil {
		syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
		lockErr = s.lock.Close()
	}
	if s.directory != nil {
		dirErr = s.directory.Close()
	}
	return errors.Join(accountingErr, lockErr, dirErr)
}
func (s *Store) validate(e Event) error {
	if !validPosition(e.Checkpoint) || !validObservedTime(e.ObservedAt) || (e.Sentinel == nil) != (s.opts.Sentinel == nil) {
		return ErrIntegrity
	}
	if e.Sentinel != nil && (e.Sentinel.Validate() != nil || e.Sentinel.AgentID != s.opts.Sentinel.AgentID || !slices.Contains(s.captureHistory(), e.Sentinel.CertificateSHA256)) {
		return ErrIntegrity
	}
	raw, err := base64.StdEncoding.DecodeString(e.RawBase64)
	if err != nil || len(raw) < 1 || len(raw) > MaxEventBytes || Hash(raw) != e.RawSHA256 || e.Format != "noc/log-collector-event/v1" || e.SourceID != s.opts.SourceID || !uuidPattern.MatchString(e.EventID) || !uuidPattern.MatchString(e.Generation) || e.EventID != identity(s.state.Namespace, e.InputID, e.Generation, e.StartOffset, e.EndOffset, e.Checkpoint.Cursor) || e.Checkpoint.InputID != e.InputID || e.Checkpoint.Generation != e.Generation || e.StartOffset < 0 || e.EndOffset < e.StartOffset || e.Mode != "backfill" && e.Mode != "live_recovery" {
		return ErrIntegrity
	}
	if e.Checkpoint.Offset != e.EndOffset || e.Checkpoint.Kind == "file" && e.EndOffset-e.StartOffset != int64(len(raw)) || e.Checkpoint.Kind == "journald" && (e.EndOffset-e.StartOffset != 1 || e.Checkpoint.Cursor == "") {
		return ErrIntegrity
	}
	return nil
}
func (s *Store) advance(e Event) error {
	p, ok := s.state.Positions[e.Generation]
	if !ok {
		return ErrIntegrity
	}
	if p.InputID != e.InputID || !samePositionSource(p, e.Checkpoint) {
		return ErrIntegrity
	}
	if p.Kind == "file" {
		if p.Offset < e.EndOffset {
			if p.Offset < e.StartOffset {
				return ErrIntegrity
			}
			next := e.Checkpoint
			next.Superseded = p.Superseded
			s.state.Positions[e.Generation] = next
		}
	} else if p.Kind == "journald" {
		if p.Offset < e.EndOffset {
			if p.Offset < e.StartOffset {
				return ErrIntegrity
			}
			next := e.Checkpoint
			next.Superseded = p.Superseded
			s.state.Positions[e.Generation] = next
		}
	} else {
		return ErrIntegrity
	}
	return nil
}
func (s *Store) Positions(input string) []Position {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Position{}
	for _, p := range s.state.Positions {
		if p.InputID == input {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Generation < out[j].Generation })
	return out
}
func (s *Store) Active(input string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Active[input]
}
func (s *Store) Begin(p Position, supersede bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return err
	}
	if len(s.state.Positions) >= MaxPositions {
		return ErrCapacity
	}
	if !validPosition(p) || p.Superseded {
		return ErrIntegrity
	}
	if _, exists := s.state.Positions[p.Generation]; exists {
		return ErrIntegrity
	}
	old := s.state.Active[p.InputID]
	if supersede && old != "" {
		v := s.state.Positions[old]
		v.Superseded = true
		s.state.Positions[old] = v
	}
	s.state.Positions[p.Generation] = p
	s.state.Active[p.InputID] = p.Generation
	return s.save()
}
func (s *Store) Enqueue(ctx context.Context, raw []byte, p Position, start int64, incomplete bool, reason, mode string) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return Event{}, err
	}
	if err := ctx.Err(); err != nil {
		return Event{}, err
	}
	e := Event{Format: "noc/log-collector-event/v1", SourceID: s.opts.SourceID, RawBase64: base64.StdEncoding.EncodeToString(raw), RawSHA256: Hash(raw), ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), InputID: p.InputID, Generation: p.Generation, StartOffset: start, EndOffset: p.Offset, Incomplete: incomplete, Reason: reason, Mode: mode, Checkpoint: p}
	if s.opts.Sentinel != nil {
		copy := *s.opts.Sentinel
		e.Sentinel = &copy
	}
	e.EventID = identity(s.state.Namespace, e.InputID, e.Generation, start, p.Offset, p.Cursor)
	if err := s.validate(e); err != nil {
		return Event{}, err
	}
	if old, ok := s.events[e.EventID]; ok {
		if old.RawSHA256 != e.RawSHA256 {
			return Event{}, s.poison(ErrIntegrity)
		}
		loaded, readErr := s.readEvent(e.EventID)
		if readErr != nil {
			return Event{}, s.poison(readErr)
		}
		old = loaded
		if err := s.advance(old); err != nil {
			return Event{}, s.poison(err)
		}
		return old, s.save()
	}
	plain, err := json.Marshal(e)
	if err != nil {
		return Event{}, err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return Event{}, err
	}
	ciphertext := s.aead.Seal(nonce, nonce, plain, []byte(s.state.Namespace+"/"+e.EventID))
	var fs syscall.Statfs_t
	if err = syscall.Statfs(s.opts.Directory, &fs); err != nil {
		return Event{}, err
	}
	available := fs.Bavail * uint64(fs.Bsize)
	needed := uint64(len(ciphertext)) + uint64(1<<20)
	if fs.Bsize <= 0 || fs.Bavail > math.MaxUint64/uint64(fs.Bsize) || len(s.events) >= s.opts.MaxEvents || int64(len(ciphertext)) > s.opts.MaxBytes-s.bytes || available < needed || available-needed < s.opts.ReserveBytes {
		s.capacity = true
		if err = s.accounting.block(e, len(raw)); err != nil {
			return Event{}, s.poison(err)
		}
		return Event{}, ErrCapacity
	}
	if err = s.publishRecord(e.EventID+".event", ciphertext); err != nil {
		return Event{}, s.poison(err)
	}
	metadata := e
	metadata.RawBase64 = ""
	s.events[e.EventID] = metadata
	s.sizes[e.EventID] = int64(len(ciphertext))
	s.bytes += int64(len(ciphertext))
	if err = s.advance(e); err != nil {
		return Event{}, s.poison(err)
	}
	if err = s.save(); err != nil {
		return Event{}, err
	}
	s.capacity = false
	return e, nil
}
func (s *Store) ordered(limit int) []Event {
	events := []Event{}
	for _, event := range s.events {
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].InputID != events[j].InputID {
			return events[i].InputID < events[j].InputID
		}
		if events[i].Generation != events[j].Generation {
			return events[i].Generation < events[j].Generation
		}
		return events[i].StartOffset < events[j].StartOffset
	})
	if len(events) > limit {
		events = events[:limit]
	}
	return events
}
func (s *Store) readEvent(id string) (Event, error) {
	raw, err := s.readPrivate(id+".event", MaxEventBytes*2+8192)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return Event{}, ErrIntegrity
	}
	plain, err := s.aead.Open(nil, raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():], []byte(s.state.Namespace+"/"+id))
	var e Event
	if err != nil || StrictJSON(plain, &e) != nil || e.EventID != id || s.validate(e) != nil {
		return Event{}, ErrIntegrity
	}
	return e, nil
}
func (s *Store) Pending(limit int) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 256 {
		return nil, ErrCapacity
	}
	events := s.ordered(limit)
	for i, e := range events {
		loaded, err := s.readEvent(e.EventID)
		if err != nil {
			return nil, s.poison(err)
		}
		events[i] = loaded
	}
	return events, nil
}
func (s *Store) Acknowledge(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return err
	}
	e, ok := s.events[id]
	if !ok {
		return nil
	}
	if err := s.advance(e); err != nil {
		return err
	}
	if err := s.save(); err != nil {
		return err
	}
	if err := syscall.Unlinkat(int(s.directory.Fd()), id+".event"); err != nil {
		return s.poison(err)
	}
	if err := s.directory.Sync(); err != nil {
		return s.poison(err)
	}
	s.bytes -= s.sizes[id]
	delete(s.sizes, id)
	delete(s.events, id)
	s.capacity = false
	return nil
}
func (s *Store) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	stats := Stats{QueuedEvents: len(s.events), QueuedBytes: s.bytes, MaxEvents: s.opts.MaxEvents, MaxBytes: s.opts.MaxBytes, DeliveryGuarantee: "durable local outbox; server receipt-confirmed at-least-once attempts", State: "ready"}
	if s.fault != nil {
		stats.State = "integrity_failure"
	} else if s.closed {
		stats.State = "closed"
	} else if s.capacity || len(s.events) >= s.opts.MaxEvents || s.bytes >= s.opts.MaxBytes {
		stats.State = "capacity"
	}
	if s.accounting != nil {
		a := s.accounting.state.Report.clone()
		stats.Accounting = &a
	}
	return stats
}

// ReceiptID matches the existing workspace/source-scoped log receipt identity.
func ReceiptID(workspace, source, event string) string {
	sum := sha256.Sum256([]byte(workspace + "\x00" + source + "\x00" + event))
	b := sum[:16]
	b[6] = (b[6] & 15) | 0x50
	b[8] = (b[8] & 63) | 0x80
	x := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", x[:8], x[8:12], x[12:16], x[16:20], x[20:])
}
