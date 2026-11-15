// Package localexec pins deployment-owned read-only Linux helper executables.
package localexec

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// OpenTrustedELF walks every component without symlinks and retains the verified
// inode. The configured name is never looked up again during process execution.
func OpenTrustedELF(path string) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("local_helper_path_invalid")
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	dir := os.NewFile(uintptr(fd), "helper-root")
	defer func() { dir.Close() }()
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for index, part := range parts {
		flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC | syscall.O_NONBLOCK
		if index != len(parts)-1 {
			flags |= syscall.O_DIRECTORY
		}
		fd, err = syscall.Openat(int(dir.Fd()), part, flags, 0)
		if err != nil {
			return nil, err
		}
		file := os.NewFile(uintptr(fd), part)
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return nil, err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 {
			file.Close()
			return nil, errors.New("local_helper_owner_or_mode_untrusted")
		}
		if index == len(parts)-1 {
			var magic [4]byte
			if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
				file.Close()
				return nil, errors.New("local_helper_not_executable")
			}
			if _, err = file.ReadAt(magic[:], 0); err != nil || !bytes.Equal(magic[:], []byte{127, 'E', 'L', 'F'}) {
				file.Close()
				return nil, errors.New("local_helper_not_elf")
			}
			return file, nil
		}
		dir.Close()
		dir = file
	}
	return nil, errors.New("local_helper_path_invalid")
}
