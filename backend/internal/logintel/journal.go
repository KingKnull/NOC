package logintel

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var ErrCapacity = errors.New("log journal capacity exhausted")
var ErrIdentityConflict = errors.New("event identity reused with changed content")
var ErrEventNotFound = errors.New("log event unavailable")
var journalID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type JournalOptions struct {
	Directory          string
	StartupTimeout     time.Duration
	Key                []byte
	MaxBytes           int64
	MaxEvents          int
	ReserveBytes       uint64
	MaxWorkspaceBytes  int64
	MaxWorkspaceEvents int
	MaxEvidenceBytes   int64
	MaxEvidenceEvents  int
	MaxExportBytes     int64
	MaxExportEvents    int
}
type Journal struct {
	opts JournalOptions
	aead cipher.AEAD
}
type JournalUsage struct {
	Bytes            int64 `json:"bytes"`
	Events           int   `json:"events"`
	MaxBytes         int64 `json:"max_bytes"`
	MaxEvents        int   `json:"max_events"`
	EvidenceBytes    int64 `json:"evidence_bytes"`
	EvidenceEvents   int   `json:"evidence_events"`
	UnconfirmedFiles int   `json:"unconfirmed_files"`
	ExportBytes      int64 `json:"export_bytes"`
	ExportEvents     int   `json:"export_events"`
}

// NewJournal opens a private, bounded Linux spool. All mutations use an
// interprocess lock; publication fsyncs both the file and containing directory.
func NewJournal(opts JournalOptions) (*Journal, error) {
	if opts.StartupTimeout == 0 {
		opts.StartupTimeout = 30 * time.Second
	}
	if opts.StartupTimeout < 0 || opts.StartupTimeout > 10*time.Minute {
		return nil, fmt.Errorf("invalid journal startup timeout")
	}
	if !filepath.IsAbs(opts.Directory) || len(opts.Key) != 32 || opts.MaxBytes < 1048576 || opts.MaxEvents < 1 || opts.MaxEvents > 1000000 {
		return nil, fmt.Errorf("invalid journal configuration")
	}
	if opts.MaxWorkspaceBytes == 0 {
		opts.MaxWorkspaceBytes = opts.MaxBytes
	}
	if opts.MaxWorkspaceEvents == 0 {
		opts.MaxWorkspaceEvents = opts.MaxEvents
	}
	if opts.MaxEvidenceBytes == 0 {
		opts.MaxEvidenceBytes = opts.MaxBytes
	}
	if opts.MaxEvidenceEvents == 0 {
		opts.MaxEvidenceEvents = 10000
	}
	if opts.MaxExportBytes == 0 {
		opts.MaxExportBytes = opts.MaxBytes
	}
	if opts.MaxExportEvents == 0 {
		opts.MaxExportEvents = 10000
	}
	if opts.MaxExportBytes < 1 || opts.MaxExportBytes > opts.MaxBytes || opts.MaxExportEvents < 1 || opts.MaxExportEvents > 100000 {
		return nil, fmt.Errorf("invalid export journal quotas")
	}
	if opts.MaxWorkspaceBytes < 1 || opts.MaxWorkspaceBytes > opts.MaxBytes || opts.MaxWorkspaceEvents < 1 || opts.MaxWorkspaceEvents > opts.MaxEvents || opts.MaxEvidenceBytes < 1 || opts.MaxEvidenceBytes > opts.MaxBytes || opts.MaxEvidenceEvents < 1 || opts.MaxEvidenceEvents > 100000 {
		return nil, fmt.Errorf("invalid scoped journal quotas")
	}
	opts.Directory = filepath.Clean(opts.Directory)
	if err := ensurePrivateDirectory(opts.Directory); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(opts.Directory)
	if err != nil || resolved != filepath.Clean(opts.Directory) {
		return nil, fmt.Errorf("journal path must not contain symlinks")
	}
	info, err := os.Stat(opts.Directory)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("journal directory must have private permissions")
	}
	block, err := aes.NewCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	opts.Key = nil
	j := &Journal{opts: opts, aead: aead}
	ctx, cancel := context.WithTimeout(context.Background(), opts.StartupTimeout)
	defer cancel()
	if err := j.withLock(ctx, func() error { return j.initializeQuota(ctx) }); err != nil {
		return nil, fmt.Errorf("protected journal startup validation: %w", err)
	}
	return j, nil
}
func (j *Journal) withLock(ctx context.Context, fn func() error) error {
	f, err := openNoFollow(filepath.Join(j.opts.Directory, ".lock"), syscall.O_CREAT|syscall.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("invalid private journal lock")
	}
	// Nonblocking acquisition honors request cancellation under contention.
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if err != syscall.EWOULDBLOCK {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-journalRetry():
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
func (j *Journal) path(ws, id string) (string, error) {
	if !journalID.MatchString(ws) || !journalID.MatchString(id) {
		return "", ErrEventNotFound
	}
	return filepath.Join(j.opts.Directory, ws, id+".log"), nil
}
func privateRead(path string, max int64) ([]byte, error) {
	return privateReadContext(context.Background(), path, max)
}
func privateReadContext(ctx context.Context, path string, max int64) ([]byte, error) {
	f, err := openNoFollow(path, syscall.O_RDONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > max {
		return nil, fmt.Errorf("invalid protected log file")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("protected file belongs to another user")
	}
	raw, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, reader: f}, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > max {
		return nil, fmt.Errorf("invalid protected log length")
	}
	return raw, nil
}
func (j *Journal) get(ws, id string) (Event, error) {
	return j.getContext(context.Background(), ws, id)
}
func (j *Journal) getContext(ctx context.Context, ws, id string) (Event, error) {
	path, err := j.path(ws, id)
	if err != nil {
		return Event{}, err
	}
	raw, err := privateReadContext(ctx, path, 2<<20)
	if err != nil {
		return Event{}, err
	}
	n := j.aead.NonceSize()
	if len(raw) < n {
		return Event{}, fmt.Errorf("corrupt log journal")
	}
	plain, err := j.aead.Open(nil, raw[:n], raw[n:], []byte(ws+"/"+id))
	if err != nil {
		return Event{}, fmt.Errorf("log journal integrity failure")
	}
	var e Event
	if err = protectedJSON(plain, &e); err != nil {
		return e, err
	}
	if e.WorkspaceID != ws || e.EventID != id {
		return Event{}, fmt.Errorf("journal event scope mismatch")
	}
	if err = validateJournalEvent(e); err != nil {
		return Event{}, err
	}
	return e, nil
}
func (j *Journal) Get(ctx context.Context, scope Scope, id string) (Event, error) {
	if err := ctx.Err(); err != nil {
		return Event{}, err
	}
	e, err := j.getContext(ctx, scope.WorkspaceID, id)
	if err != nil {
		return e, err
	}
	if len(scope.Sites) > 0 {
		allowed := false
		for _, s := range scope.Sites {
			if s == e.Site {
				allowed = true
			}
		}
		if !allowed {
			return Event{}, ErrEventNotFound
		}
	}
	return e, nil
}
func (j *Journal) usage() (JournalUsage, error) {
	q, err := j.readQuota(context.Background())
	return quotaPresentation(q.Usage, j.opts.MaxBytes, j.opts.MaxEvents), err
}
func (j *Journal) Usage(ctx context.Context) (JournalUsage, error) {
	var out JournalUsage
	err := j.withLock(ctx, func() error {
		quota, err := j.readQuota(ctx)
		out = quotaPresentation(quota.Usage, j.opts.MaxBytes, j.opts.MaxEvents)
		return err
	})
	return out, err
}
func syncPublish(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := ensurePrivateDirectory(dir); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("invalid private journal directory")
	}
	prefix := ".publish-"
	id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var f *os.File
	if journalID.MatchString(id) {
		f, err = openNoFollow(filepath.Join(dir, prefix+id), syscall.O_CREAT|syscall.O_EXCL|syscall.O_WRONLY, 0600)
	} else {
		f, err = os.CreateTemp(dir, prefix)
	}
	if err != nil {
		return err
	}
	name := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Once the complete temporary original is synchronized, a failed/ambiguous
	// publication leaves it for authenticated startup reconciliation.
	cleanup = false
	if err = os.Link(name, path); err != nil {
		return err
	}
	if err = syncDirectory(dir); err != nil {
		return err
	}
	if err = os.Remove(name); err != nil {
		return err
	}
	cleanup = true
	return syncDirectory(dir)
}

// Put is idempotent by producer identity plus immutable payload hash. Equal
// message bytes with distinct identities remain separate events.
func (j *Journal) Put(ctx context.Context, e Event) (Event, bool, error) {
	var stored Event
	duplicate := false
	err := j.withLock(ctx, func() error {
		if err := validateJournalEvent(e); err != nil {
			return err
		}
		path, err := j.path(e.WorkspaceID, e.EventID)
		if err != nil {
			return err
		}
		if err = j.recoverPending(ctx, e.WorkspaceID, e.EventID, false); err != nil {
			return err
		}
		old, err := j.getContext(ctx, e.WorkspaceID, e.EventID)
		if err == nil {
			if old.RawSHA256 != e.RawSHA256 || old.SourceID != e.SourceID || old.Site != e.Site {
				return ErrIdentityConflict
			}
			stored = old
			duplicate = true
			return nil
		}
		if !errors.Is(err, ErrEventNotFound) {
			return err
		}
		plain, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if len(plain) > 1<<20 {
			return fmt.Errorf("event exceeds journal limit")
		}
		nonce := make([]byte, j.aead.NonceSize())
		if _, err = rand.Read(nonce); err != nil {
			return err
		}
		raw := j.aead.Seal(nonce, nonce, plain, []byte(e.WorkspaceID+"/"+e.EventID))
		if err = j.reserveQuota(ctx, e.WorkspaceID, int64(len(raw)), false); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = syncPublish(path, raw); err != nil {
			return err
		}
		stored = e
		return nil
	})
	return stored, duplicate, err
}

// Delete requires the caller to atomically authorize retention and holds before
// invoking this operation. Preserved evidence uses a separate directory.
func (j *Journal) Delete(ctx context.Context, ws, id string) error {
	return j.withLock(ctx, func() error {
		path, err := j.path(ws, id)
		if err != nil {
			return err
		}
		raw, err := privateReadContext(ctx, path, 2<<20)
		if errors.Is(err, ErrEventNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = j.getContext(ctx, ws, id); err != nil {
			return err
		}
		quota, err := j.readQuota(ctx)
		if err != nil {
			return err
		}
		scope := quota.Workspaces[ws]
		cost := int64(len(raw))
		if quota.Usage.Bytes < cost || quota.Usage.Events < 1 || scope.Bytes < cost || scope.Events < 1 {
			return fmt.Errorf("journal quota/file divergence")
		}
		if err = os.Remove(path); err != nil {
			return err
		}
		if err = syncDirectory(filepath.Dir(path)); err != nil {
			return err
		}
		quota.Usage.Bytes -= cost
		quota.Usage.Events--
		scope.Bytes -= cost
		scope.Events--
		quota.Workspaces[ws] = scope
		return j.writeQuota(quota)
	})
}
