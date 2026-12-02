package sentinelcontrol

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinel"
)

var ErrCapacity = errors.New("sentinel_journal_capacity")
var ErrConflict = errors.New("sentinel_original_identity_conflict")

type Journal struct {
	directory   string
	aead        cipher.AEAD
	maxBytes    int64
	maxRecords  int
	observation journalObservation
}

func NewJournal(directory string, key []byte, maxBytes int64, maxRecords int) (*Journal, error) {
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || len(key) != 32 || maxBytes < 8<<20 || maxBytes > 1<<40 || maxRecords < 1 || maxRecords > 100000 {
		return nil, errors.New("sentinel_journal_configuration_invalid")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil || resolved != directory {
		return nil, errors.New("sentinel_journal_symlink_rejected")
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("sentinel_journal_private_directory_required")
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("sentinel_journal_owner_invalid")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	j := &Journal{directory: directory, aead: aead, maxBytes: maxBytes, maxRecords: maxRecords}
	err = j.withLock(context.Background(), func() error { _, _, err := j.usage(); return err })
	return j, err
}
func (j *Journal) withLock(ctx context.Context, fn func() error) error {
	f, err := os.OpenFile(filepath.Join(j.directory, ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("sentinel_journal_lock_unsafe")
	}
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
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
func (j *Journal) usage() (size int64, count int, err error) {
	complete, pending := false, 0
	defer func() { j.observeCapacity(size, count, pending, complete) }()
	dir, err := os.OpenFile(j.directory, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return 0, 0, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(j.maxRecords + 1025)
	if err != nil && err != io.EOF {
		return 0, 0, err
	}
	if len(entries) > j.maxRecords+1024 {
		return 0, 0, ErrCapacity
	}
	for _, entry := range entries {
		if entry.Name() == ".lock" {
			continue
		}
		info, e := entry.Info()
		if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || !strings.HasPrefix(entry.Name(), ".pending-") && !(len(entry.Name()) == 68 && strings.HasSuffix(entry.Name(), ".enc") && sentinel.IsSHA256(strings.TrimSuffix(entry.Name(), ".enc"))) {
			return 0, 0, errors.New("sentinel_journal_unrecognized_or_unsafe_file")
		}
		size += info.Size()
		count++
		if strings.HasPrefix(entry.Name(), ".pending-") {
			pending++
		}
	}
	complete = true
	if size > j.maxBytes || count > j.maxRecords {
		return size, count, ErrCapacity
	}
	return size, count, nil
}
func originalKey(workspace, agent, event string) (string, error) {
	if !sentinel.IsUUID(workspace) || !sentinel.IsUUID(agent) || !sentinel.IsUUID(event) {
		return "", errors.New("sentinel_journal_scope_invalid")
	}
	return sentinel.PayloadSHA256([]byte("noc/sentinel-sample/v1\n" + workspace + "\n" + agent + "\n" + event)), nil
}
func (j *Journal) read(key string) ([]byte, error) {
	f, err := os.OpenFile(filepath.Join(j.directory, key+".enc"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	before, err := f.Stat()
	limit := int64(sentinel.MaxSampleBytes + 128)
	if err != nil || !before.Mode().IsRegular() || before.Mode().Perm()&0077 != 0 || before.Size() < int64(j.aead.NonceSize()+j.aead.Overhead()) || before.Size() > limit {
		return nil, errors.New("sentinel_journal_original_unsafe")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	after, e := f.Stat()
	if err != nil || e != nil || len(raw) != int(before.Size()) || !before.ModTime().Equal(after.ModTime()) || before.Size() != after.Size() {
		return nil, errors.New("sentinel_journal_original_changed")
	}
	plain, err := j.aead.Open(nil, raw[:j.aead.NonceSize()], raw[j.aead.NonceSize():], []byte(key))
	if err != nil {
		return nil, errors.New("sentinel_journal_original_authentication_failed")
	}
	return plain, nil
}

// Put publishes the exact canonical 4MiB-bounded original before domain commit.
// A durable orphan after SQL rollback is retained and reused on exact retry.
func (j *Journal) Put(ctx context.Context, workspace, agent, event string, raw []byte) (string, error) {
	key, err := originalKey(workspace, agent, event)
	if err != nil || len(raw) < 1 || len(raw) > sentinel.MaxSampleBytes {
		return "", errors.New("sentinel_journal_original_limit")
	}
	return j.putOriginal(ctx, key, raw)
}

// putOriginal retains the existing sample publication/byte layout while typed
// record callers supply a separately derived scope/event namespace.
func (j *Journal) putOriginal(ctx context.Context, key string, raw []byte) (string, error) {
	err := j.withLock(ctx, func() (result error) {
		publishing := false
		defer func() {
			if publishing && result != nil {
				j.invalidateCapacityObservation()
			}
		}()
		existing, e := j.read(key)
		if e == nil {
			if !bytes.Equal(existing, raw) {
				return ErrConflict
			}
			return j.syncDirectory()
		}
		if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		size, count, e := j.usage()
		if e != nil {
			return e
		}
		needed := int64(len(raw) + j.aead.NonceSize() + j.aead.Overhead())
		if count >= j.maxRecords || size+needed > j.maxBytes {
			return ErrCapacity
		}
		var fs syscall.Statfs_t
		if e = syscall.Statfs(j.directory, &fs); e != nil {
			return e
		}
		if fs.Bavail*uint64(fs.Bsize) < uint64(needed)+(8<<20) {
			return ErrCapacity
		}
		nonce := make([]byte, j.aead.NonceSize())
		if _, e = io.ReadFull(rand.Reader, nonce); e != nil {
			return e
		}
		encrypted := j.aead.Seal(nonce, nonce, raw, []byte(key))
		f, e := os.CreateTemp(j.directory, ".pending-")
		if e != nil {
			return e
		}
		publishing = true
		temp := f.Name()
		defer os.Remove(temp)
		defer f.Close()
		if _, e = f.Write(encrypted); e != nil {
			return e
		}
		if e = f.Sync(); e != nil {
			return e
		}
		if e = f.Close(); e != nil {
			return e
		}
		if e = os.Link(temp, filepath.Join(j.directory, key+".enc")); e != nil {
			return e
		}
		if e = os.Remove(temp); e != nil {
			return e
		}
		if e = j.syncDirectory(); e != nil {
			return e
		}
		j.observeCapacityAppend(needed)
		return nil
	})
	return key, err
}
func (j *Journal) syncDirectory() error {
	dir, err := os.OpenFile(j.directory, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func (j *Journal) Get(ctx context.Context, workspace, agent, event, hash string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := originalKey(workspace, agent, event)
	if err != nil {
		return nil, err
	}
	raw, err := j.read(key)
	if err != nil {
		return nil, err
	}
	if sentinel.PayloadSHA256(raw) != hash {
		return nil, errors.New("sentinel_journal_payload_hash_mismatch")
	}
	return raw, nil
}
