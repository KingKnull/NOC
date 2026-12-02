//go:build linux

package platform

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func snmpTrustedOwner(stat *syscall.Stat_t) bool {
	return stat.Uid == 0 || stat.Uid == uint32(os.Geteuid())
}
func snmpDirectory(fd int, private bool) error {
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) != nil || st.Mode&syscall.S_IFMT != syscall.S_IFDIR || !snmpTrustedOwner(&st) {
		return errSNMPProvision
	}
	if private {
		if st.Mode&0077 != 0 {
			return errSNMPProvision
		}
	} else if st.Mode&0022 != 0 && !(st.Uid == 0 && st.Mode&syscall.S_ISVTX != 0) {
		return errSNMPProvision
	}
	return nil
}

func readSNMPCredentialFile(path string) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n") {
		return nil, errSNMPProvision
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, errSNMPProvision
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for _, part := range parts[:len(parts)-1] {
		if err = snmpDirectory(fd, false); err != nil {
			syscall.Close(fd)
			return nil, err
		}
		next, e := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if e != nil {
			return nil, errSNMPProvision
		}
		fd = next
	}
	if err = snmpDirectory(fd, true); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	last, err := syscall.Openat(fd, parts[len(parts)-1], syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	syscall.Close(fd)
	if err != nil {
		return nil, errSNMPProvision
	}
	file := os.NewFile(uintptr(last), "SNMP credentials")
	defer file.Close()
	var before, after syscall.Stat_t
	if syscall.Fstat(last, &before) != nil || before.Mode&syscall.S_IFMT != syscall.S_IFREG || before.Mode&07177 != 0 || before.Nlink != 1 || !snmpTrustedOwner(&before) || before.Size < 1 || before.Size > snmpCredentialBytes {
		return nil, errSNMPProvision
	}
	raw, err := io.ReadAll(io.LimitReader(file, snmpCredentialBytes+1))
	// Ignore atime: a legitimate read may update it. Check every security and
	// content-version field on the pinned descriptor rather than reopening a path.
	if err != nil || len(raw) > snmpCredentialBytes || int64(len(raw)) != before.Size || syscall.Fstat(last, &after) != nil || before.Dev != after.Dev || before.Ino != after.Ino || before.Mode != after.Mode || before.Uid != after.Uid || before.Gid != after.Gid || before.Nlink != after.Nlink || before.Size != after.Size || before.Mtim != after.Mtim || before.Ctim != after.Ctim {
		clear(raw)
		return nil, errSNMPProvision
	}
	return raw, nil
}
