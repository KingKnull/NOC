package sentinel

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ErrQueueCapacity  = errors.New("sentinel_queue_capacity")
	ErrQueueIntegrity = errors.New("sentinel_queue_integrity")
	ErrInstanceActive = errors.New("sentinel_instance_active")
)

func newUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 15) | 64
	raw[8] = (raw[8] & 63) | 128
	hexed := hex.EncodeToString(raw[:])
	return hexed[:8] + "-" + hexed[8:12] + "-" + hexed[12:16] + "-" + hexed[16:20] + "-" + hexed[20:], nil
}

func safeAbsolute(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && path != "/" && len(path) <= 4096 && !strings.ContainsAny(path, "\x00\r\n")
}

// openPath walks each component without following symlinks. Parent ownership
// and the host administrator remain trust boundaries; final objects are checked.
func openPath(path string, flags int, mode uint32) (*os.File, error) {
	if !safeAbsolute(path) {
		return nil, ErrQueueIntegrity
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts[:len(parts)-1] {
		next, err := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	last, err := syscall.Openat(fd, parts[len(parts)-1], flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, mode)
	syscall.Close(fd)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(last), path), nil
}

func privateDirectory(path string) (*os.File, error) {
	if !safeAbsolute(path) {
		return nil, ErrQueueIntegrity
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		next, err := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if errors.Is(err, syscall.ENOENT) {
			if err = syscall.Mkdirat(fd, part, 0700); err != nil && !errors.Is(err, syscall.EEXIST) {
				syscall.Close(fd)
				return nil, err
			}
			if err = syscall.Fsync(fd); err != nil {
				syscall.Close(fd)
				return nil, err
			}
			next, err = syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		}
		syscall.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, ErrQueueIntegrity
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		f.Close()
		return nil, ErrQueueIntegrity
	}
	return f, nil
}

func openAt(directory *os.File, name string, flags int) (*os.File, error) {
	if name == "" || strings.Contains(name, "/") || name == ".." {
		return nil, ErrQueueIntegrity
	}
	fd, err := syscall.Openat(int(directory.Fd()), name, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func readFileBounded(f *os.File, limit int, private bool) ([]byte, error) {
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > int64(limit) || private && before.Mode().Perm()&0077 != 0 || !private && before.Mode().Perm()&0022 != 0 {
		return nil, ErrQueueIntegrity
	}
	stat, ok := before.Sys().(*syscall.Stat_t)
	if !ok || private && stat.Uid != uint32(os.Geteuid()) {
		return nil, ErrQueueIntegrity
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || int64(len(raw)) != before.Size() || len(raw) > limit || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return nil, ErrQueueIntegrity
	}
	return raw, nil
}

func readPrivateAt(directory *os.File, name string, limit int) ([]byte, error) {
	f, err := openAt(directory, name, syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readFileBounded(f, limit, true)
}

func readSafeFile(path string, limit int, private bool) ([]byte, error) {
	f, err := openPath(path, syscall.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readFileBounded(f, limit, private)
}

func lockedDirectory(path, lockName string) (*os.File, *os.File, error) {
	directory, err := privateDirectory(path)
	if err != nil {
		return nil, nil, err
	}
	lock, err := openAt(directory, lockName, syscall.O_RDWR|syscall.O_CREAT)
	if err != nil {
		directory.Close()
		return nil, nil, err
	}
	info, err := lock.Stat()
	if err != nil {
		lock.Close()
		directory.Close()
		return nil, nil, ErrQueueIntegrity
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || !ok || stat.Uid != uint32(os.Geteuid()) {
		lock.Close()
		directory.Close()
		return nil, nil, ErrQueueIntegrity
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		directory.Close()
		return nil, nil, ErrInstanceActive
	}
	if err = directory.Sync(); err != nil {
		lock.Close()
		directory.Close()
		return nil, nil, err
	}
	return directory, lock, nil
}

// atomicPrivateWrite publishes only a fully fsynced private file. Known failures
// before publication clean only this writer's staging; publication ambiguity and
// unknown staging remain for inspection. Callers still fail closed on failure.
func atomicPrivateWrite(directory *os.File, name string, raw []byte, replace bool) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	temp := ".state-" + id + ".tmp"
	f, err := openAt(directory, temp, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL)
	if err != nil {
		return err
	}
	n, err := f.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		// No link/rename has been attempted: this exact exclusive staging file
		// cannot be an admitted original. Never apply this cleanup after a
		// publication attempt, or during startup to another writer's staging.
		removeErr := syscall.Unlinkat(int(directory.Fd()), temp)
		return errors.Join(err, closeErr, removeErr, directory.Sync())
	}
	if replace {
		err = syscall.Renameat(int(directory.Fd()), temp, int(directory.Fd()), name)
	} else {
		err = linkAt(int(directory.Fd()), temp, name)
		if err == nil {
			err = syscall.Unlinkat(int(directory.Fd()), temp)
		}
	}
	if err != nil {
		return err
	}
	return directory.Sync()
}

func linkAt(fd int, oldName, newName string) error {
	old, err := syscall.BytePtrFromString(oldName)
	if err != nil {
		return err
	}
	new, err := syscall.BytePtrFromString(newName)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, uintptr(fd), uintptr(unsafe.Pointer(old)), uintptr(fd), uintptr(unsafe.Pointer(new)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func clockMonotonic(ts *syscall.Timespec) error {
	_, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 1, uintptr(unsafe.Pointer(ts)), 0)
	if errno != 0 {
		return errno
	}
	return nil
}
