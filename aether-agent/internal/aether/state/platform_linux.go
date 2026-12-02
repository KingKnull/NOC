//go:build linux

package state

import (
	"errors"
	"os"
	"syscall"
)

func platformSupported() error { return nil }

func owned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid())
}

// Lease uses the kernel's process-lifetime lock, not a PID/status-file guess.
type Lease struct{ file *os.File }

func (s *Store) Acquire() (*Lease, error) {
	return s.acquire(true)
}

func (s *Store) acquire(create bool) (*Lease, error) {
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	f, err := s.root.OpenFile("run.lock", flags, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	pathInfo, pathErr := s.root.Lstat("run.lock")
	if err != nil || pathErr != nil || !safeFile(info) || !safeFile(pathInfo) || !os.SameFile(info, pathInfo) {
		f.Close()
		return nil, errors.New("runtime lease must be a private owned regular file")
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrInUse
		}
		return nil, err
	}
	return &Lease{file: f}, nil
}

func (l *Lease) Close() error { return l.file.Close() }
