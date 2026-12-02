//go:build !linux

package state

import (
	"errors"
	"os"
)

func platformSupported() error {
	return errors.New("private state and runtime lease are not yet implemented for this operating system")
}

func owned(os.FileInfo) bool { return false }

type Lease struct{}

func (*Store) Acquire() (*Lease, error)     { return nil, platformSupported() }
func (*Store) acquire(bool) (*Lease, error) { return nil, platformSupported() }
func (*Lease) Close() error                 { return nil }
