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
	"syscall"
)

var ErrCapacity = errors.New("log journal capacity exhausted")
var ErrIdentityConflict = errors.New("event identity reused with changed content")
var ErrEventNotFound = errors.New("log event unavailable")
var journalID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type JournalOptions struct {
	Directory    string
	Key          []byte
	MaxBytes     int64
	MaxEvents    int
	ReserveBytes uint64
}
type Journal struct {
	opts JournalOptions
	aead cipher.AEAD
}
type JournalUsage struct {
	Bytes     int64 `json:"bytes"`
	Events    int   `json:"events"`
	MaxBytes  int64 `json:"max_bytes"`
	MaxEvents int   `json:"max_events"`
}

// NewJournal opens a private, bounded Linux spool. All mutations use an
// interprocess lock; publication fsyncs both the file and containing directory.
func NewJournal(opts JournalOptions) (*Journal, error) {
	if !filepath.IsAbs(opts.Directory) || len(opts.Key) != 32 || opts.MaxBytes < 1048576 || opts.MaxEvents < 1 || opts.MaxEvents > 1000000 {
		return nil, fmt.Errorf("invalid journal configuration")
	}
	if err := os.MkdirAll(opts.Directory, 0700); err != nil {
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
	return &Journal{opts: opts, aead: aead}, nil
}
func (j *Journal) withLock(ctx context.Context, fn func() error) error {
	f, err := os.OpenFile(filepath.Join(j.opts.Directory, ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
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
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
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
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(raw)) > max {
		return nil, fmt.Errorf("invalid protected log length")
	}
	return raw, nil
}
func (j *Journal) get(ws, id string) (Event, error) {
	path, err := j.path(ws, id)
	if err != nil {
		return Event{}, err
	}
	raw, err := privateRead(path, 2<<20)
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
	if err = json.Unmarshal(plain, &e); err != nil {
		return e, err
	}
	if e.WorkspaceID != ws || e.EventID != id {
		return Event{}, fmt.Errorf("journal event scope mismatch")
	}
	return e, nil
}
func (j *Journal) Get(ctx context.Context, scope Scope, id string) (Event, error) {
	if err := ctx.Err(); err != nil {
		return Event{}, err
	}
	e, err := j.get(scope.WorkspaceID, id)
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
	out := JournalUsage{MaxBytes: j.opts.MaxBytes, MaxEvents: j.opts.MaxEvents}
	err := filepath.WalkDir(j.opts.Directory, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in journal")
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".log" && filepath.Ext(path) != ".evidence" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out.Bytes += info.Size()
		out.Events++
		return nil
	})
	return out, err
}
func (j *Journal) Usage(ctx context.Context) (JournalUsage, error) {
	var out JournalUsage
	err := j.withLock(ctx, func() error { var err error; out, err = j.usage(); return err })
	return out, err
}
func syncPublish(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("invalid private journal directory")
	}
	f, err := os.CreateTemp(dir, ".publish-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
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
	if err = os.Link(name, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Put is idempotent by producer identity plus immutable payload hash. Equal
// message bytes with distinct identities remain separate events.
func (j *Journal) Put(ctx context.Context, e Event) (Event, bool, error) {
	var stored Event
	duplicate := false
	err := j.withLock(ctx, func() error {
		path, err := j.path(e.WorkspaceID, e.EventID)
		if err != nil {
			return err
		}
		old, err := j.get(e.WorkspaceID, e.EventID)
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
		usage, err := j.usage()
		if err != nil {
			return err
		}
		if usage.Events >= j.opts.MaxEvents || int64(len(raw)) > j.opts.MaxBytes-usage.Bytes {
			return ErrCapacity
		}
		var fs syscall.Statfs_t
		if err = syscall.Statfs(j.opts.Directory, &fs); err != nil {
			return err
		}
		available := fs.Bavail * uint64(fs.Bsize)
		if available < j.opts.ReserveBytes+uint64(len(raw)) {
			return ErrCapacity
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
		if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		d, err := os.Open(filepath.Dir(path))
		if err != nil {
			return err
		}
		defer d.Close()
		return d.Sync()
	})
}
