package sentinel

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// Known local kernel filesystems only. A configured remote/FUSE mount is refused
// before opening it or issuing a potentially blocking remote statfs request.
var localFilesystems = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true,
	"tmpfs": true, "ramfs": true, "overlay": true, "f2fs": true,
}

var errUnsupportedFilesystem = errors.New("unsupported_filesystem")

var filesystemTypes = map[string]uint64{
	"ext2": 0xef53, "ext3": 0xef53, "ext4": 0xef53, "xfs": 0x58465342,
	"btrfs": 0x9123683e, "tmpfs": 0x01021994, "ramfs": 0x858458f6,
	"overlay": 0x794c7630, "f2fs": 0xf2f52010,
}

type mountIdentity struct{ filesystem, device string }

func decodeMountPath(raw string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			out.WriteByte(raw[i])
			continue
		}
		if i+3 >= len(raw) {
			return "", errMalformed
		}
		escape := raw[i+1 : i+4]
		switch escape {
		case "040":
			out.WriteByte(' ')
		case "011":
			out.WriteByte('\t')
		case "012":
			out.WriteByte('\n')
		case "134":
			out.WriteByte('\\')
		default:
			return "", errMalformed
		}
		i += 3
	}
	return out.String(), nil
}

func selectedMounts(raw []byte, paths []string) (map[string]mountIdentity, error) {
	wanted := map[string]bool{}
	for _, path := range paths {
		wanted[path] = true
	}
	out := map[string]mountIdentity{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		left, right, ok := strings.Cut(line, " - ")
		if !ok {
			return nil, errMalformed
		}
		fields, detail := strings.Fields(left), strings.Fields(right)
		if len(fields) < 6 || len(detail) < 3 {
			return nil, errMalformed
		}
		path, err := decodeMountPath(fields[4])
		if err != nil {
			return nil, err
		}
		if !wanted[path] {
			continue
		}
		if _, exists := out[path]; exists {
			return nil, errMalformed
		}
		major, minor, ok := strings.Cut(fields[2], ":")
		if !ok {
			return nil, errMalformed
		}
		if _, err := integer(major); err != nil {
			return nil, err
		}
		if _, err := integer(minor); err != nil {
			return nil, err
		}
		if !localFilesystems[detail[0]] {
			return nil, errUnsupportedFilesystem
		}
		out[path] = mountIdentity{filesystem: detail[0], device: fields[2]}
	}
	for _, path := range paths {
		if _, exists := out[path]; !exists {
			return nil, os.ErrNotExist
		}
	}
	return out, nil
}

func filesystemMeasurements(path string, identity mountIdentity, stats syscall.Statfs_t) ([]Measurement, error) {
	if stats.Bsize <= 0 || stats.Bfree > stats.Blocks || stats.Bavail > stats.Bfree || stats.Ffree > stats.Files {
		return nil, errMalformed
	}
	blockSize := uint64(stats.Bsize)
	if stats.Blocks > ^uint64(0)/blockSize {
		return nil, errMalformed
	}
	labels := map[string]string{"mount": path, "fstype": identity.filesystem, "major_minor": identity.device}
	values := []struct {
		name, unit string
		value      uint64
	}{
		{"total", "bytes", stats.Blocks * blockSize},
		{"free", "bytes", stats.Bfree * blockSize},
		{"available", "bytes", stats.Bavail * blockSize},
		{"used", "bytes", (stats.Blocks - stats.Bfree) * blockSize},
		{"inodes_total", "count", stats.Files},
		{"inodes_free", "count", stats.Ffree},
	}
	out := make([]Measurement, 0, len(values))
	for _, value := range values {
		out = append(out, metric("filesystem."+value.name, "gauge", value.unit, strconv.FormatUint(value.value, 10), labels))
	}
	return out, nil
}

func (c *SystemCollector) parseFilesystems(ctx context.Context, raw []byte) ([]Measurement, error) {
	mounts, err := selectedMounts(raw, c.config.Filesystems)
	if err != nil {
		return nil, err
	}
	out := []Measurement{}
	for _, path := range c.config.Filesystems {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return nil, err
		}
		var stats syscall.Statfs_t
		err = syscall.Fstatfs(fd, &stats)
		syscall.Close(fd)
		if err != nil {
			return nil, err
		}
		if uint64(stats.Type) != filesystemTypes[mounts[path].filesystem] {
			return nil, errUnsupportedFilesystem
		}
		// The endpoint administrator owns mount changes. Re-read mount metadata
		// next cycle; collection is not an atomic system/mount snapshot.
		measurements, err := filesystemMeasurements(path, mounts[path], stats)
		if err != nil {
			return nil, err
		}
		out = append(out, measurements...)
	}
	return out, ctx.Err()
}
