// Package spoolpublish implements private Linux file publication. Queue owners
// retain schema, sequence, receipt and key/identity validation and their locks.
package spoolpublish

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const Prefix = ".replace-v1~"
const linuxOTmpfile = 0x400000 | syscall.O_DIRECTORY

var ErrIntegrity = errors.New("spool_publication_integrity")
var ErrUnavailable = errors.New("spool_publication_unavailable")

func OpenAnonymous(directory *os.File) (*os.File, error) {
	fd, err := syscall.Openat(int(directory.Fd()), ".", linuxOTmpfile|syscall.O_WRONLY|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, errors.Join(ErrUnavailable, err)
	}
	return os.NewFile(uintptr(fd), "anonymous-private-publication"), nil
}

// Proc-fd linking requires no CAP_DAC_READ_SEARCH; it links the caller's exact
// descriptor exclusively under the pinned directory, never follows a destination.
func LinkAnonymous(file, directory *os.File, name string) error {
	if !safeName(name, 255) {
		return ErrIntegrity
	}
	old, err := syscall.BytePtrFromString("/proc/self/fd/" + strconv.FormatUint(uint64(file.Fd()), 10))
	if err != nil {
		return err
	}
	newName, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	atFDCWD := -100
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, uintptr(atFDCWD), uintptr(unsafe.Pointer(old)), uintptr(directory.Fd()), uintptr(unsafe.Pointer(newName)), 0x400, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func safeName(name string, max int) bool {
	return name != "" && name != "." && name != ".." && len(name) <= max && !strings.ContainsAny(name, "/\x00")
}
func targetName(name string) bool {
	if !safeName(name, 32) || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for _, c := range name {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}
func hash(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func digest(value string) bool {
	return len(value) == 64 && strings.Trim(value, "0123456789abcdef") == ""
}
func nameMAC(name string, key []byte, binding string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("aether/spool-replacement/v1\x00" + binding + "\x00" + name))
	return hex.EncodeToString(mac.Sum(nil))
}
func stagingName(target string, prior, raw, key []byte, binding string) (string, error) {
	if !targetName(target) || len(key) != 32 || binding == "" || len(binding) > 512 || len(prior) == 0 || len(raw) == 0 {
		return "", ErrIntegrity
	}
	name := Prefix + target + "~" + hash(prior) + "~" + hash(raw)
	return name + "~" + nameMAC(name, key, binding), nil
}

// Candidate is a complete authenticated metadata proposal. Inspect does not
// authorize committing it: its owner must first validate its domain invariants.
type Candidate struct {
	directory             *os.File
	name, target, binding string
	key, current, raw     []byte
	limit                 int
	duplicate             bool
}

func (c *Candidate) Name() string    { return c.name }
func (c *Candidate) Bytes() []byte   { return append([]byte(nil), c.raw...) }
func (c *Candidate) Duplicate() bool { return c.duplicate }

// ReadPrivate reads a bounded private single-link regular file under the pinned
// directory without following symlinks or mutating it. Owners validate its schema.
func ReadPrivate(directory *os.File, name string, limit int) ([]byte, error) {
	if !safeName(name, 255) || limit < 1 || limit > 1<<20 {
		return nil, ErrIntegrity
	}
	return read(directory, name, limit)
}

func read(directory *os.File, name string, limit int) ([]byte, error) {
	fd, err := syscall.Openat(int(directory.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 1 || info.Size() > int64(limit) {
		return nil, ErrIntegrity
	}
	meta, ok := info.Sys().(*syscall.Stat_t)
	if !ok || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 {
		return nil, ErrIntegrity
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || int64(len(raw)) != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return nil, ErrIntegrity
	}
	return raw, nil
}

func candidateNames(directory *os.File) ([]string, error) {
	fd, err := syscall.Openat(int(directory.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "replacement-scan")
	defer f.Close()
	var names []string
	for {
		entries, err := f.ReadDir(64)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".replace-") {
				names = append(names, entry.Name())
				if len(names) > 1 {
					return nil, ErrIntegrity
				}
			}
		}
		if err == io.EOF {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// Inspect authenticates the full candidate and exact current-state fence without
// writing files or removing unknown staging. At most one candidate is admitted.
func Inspect(directory *os.File, target string, current, key []byte, binding string, limit int) (*Candidate, error) {
	if !targetName(target) || len(key) != 32 || binding == "" || len(binding) > 512 || limit < 1 || limit > 1<<20 || len(current) == 0 || len(current) > limit {
		return nil, ErrIntegrity
	}
	disk, err := read(directory, target, limit)
	if err != nil || !bytes.Equal(disk, current) {
		return nil, errors.Join(ErrIntegrity, err)
	}
	names, err := candidateNames(directory)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	name := names[0]
	parts := strings.Split(name, "~")
	if len(parts) != 5 || parts[0] != ".replace-v1" || parts[1] != target || !digest(parts[2]) || !digest(parts[3]) || !digest(parts[4]) {
		return nil, ErrIntegrity
	}
	prefix := strings.Join(parts[:4], "~")
	if !hmac.Equal([]byte(parts[4]), []byte(nameMAC(prefix, key, binding))) {
		return nil, ErrIntegrity
	}
	raw, err := read(directory, name, limit)
	if err != nil || hash(raw) != parts[3] {
		return nil, errors.Join(ErrIntegrity, err)
	}
	duplicate := hash(current) == parts[3] && bytes.Equal(current, raw)
	if hash(current) != parts[2] && !duplicate {
		return nil, ErrIntegrity
	}
	return &Candidate{directory: directory, name: name, target: target, key: append([]byte(nil), key...), binding: binding,
		current: append([]byte(nil), current...), raw: raw, limit: limit, duplicate: duplicate}, nil
}

// Prepare publishes only a complete fsynced candidate. Death while filling the
// unnamed inode cannot create a truncated visible proposal. Owner locks apply.
func Prepare(directory *os.File, target string, prior, raw, key []byte, binding string, limit int) (*Candidate, error) {
	if limit < 1 || limit > 1<<20 || len(prior) > limit || len(raw) > limit {
		return nil, ErrIntegrity
	}
	name, err := stagingName(target, prior, raw, key, binding)
	if err != nil {
		return nil, err
	}
	existing, err := Inspect(directory, target, prior, key, binding, limit)
	if err != nil || existing != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	f, err := OpenAnonymous(directory)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	n, err := f.Write(raw)
	if err != nil || n != len(raw) {
		return nil, errors.Join(err, io.ErrShortWrite)
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	if err = LinkAnonymous(f, directory, name); err != nil {
		return nil, err
	}
	if err = directory.Sync(); err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	return &Candidate{directory: directory, name: name, target: target, key: append([]byte(nil), key...), binding: binding,
		current: append([]byte(nil), prior...), raw: append([]byte(nil), raw...), limit: limit, duplicate: bytes.Equal(prior, raw)}, nil
}

// Commit rechecks both exact files immediately before rename/removing a verified
// duplicate. It is called only after owner validation, under the owner lock.
func (c *Candidate) Commit() error {
	verified, err := Inspect(c.directory, c.target, c.current, c.key, c.binding, c.limit)
	if err != nil || verified == nil || verified.name != c.name || !bytes.Equal(verified.raw, c.raw) {
		return errors.Join(ErrIntegrity, err)
	}
	if verified.duplicate {
		err = syscall.Unlinkat(int(c.directory.Fd()), c.name)
	} else {
		err = syscall.Renameat(int(c.directory.Fd()), c.name, int(c.directory.Fd()), c.target)
	}
	if err != nil {
		return err
	}
	return c.directory.Sync()
}

func Replace(directory *os.File, target string, prior, raw, key []byte, binding string, limit int) error {
	candidate, err := Prepare(directory, target, prior, raw, key, binding, limit)
	if err != nil {
		return err
	}
	return candidate.Commit()
}
