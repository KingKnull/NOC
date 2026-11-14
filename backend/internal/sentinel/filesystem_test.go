package sentinel

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestFilesystemMountSelectionAndRemoteRefusal(t *testing.T) {
	raw := []byte("1 0 8:1 / / rw - ext4 /dev/sda1 rw\n2 1 0:2 / /mnt/space\\040name rw - tmpfs tmpfs rw\n3 1 0:3 / /remote rw - nfs server:/export rw\n")
	mounts, err := selectedMounts(raw, []string{"/", "/mnt/space name"})
	if err != nil || mounts["/"].filesystem != "ext4" || mounts["/mnt/space name"].device != "0:2" {
		t.Fatalf("mount selection wrong: %+v %v", mounts, err)
	}
	if _, err := selectedMounts(raw, []string{"/remote"}); !errors.Is(err, errUnsupportedFilesystem) {
		t.Fatalf("remote mount not rejected: %v", err)
	}
	if _, err := selectedMounts(raw, []string{"/absent"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unavailable mount invented: %v", err)
	}
	if _, err := selectedMounts([]byte("broken"), []string{"/"}); err == nil {
		t.Fatal("malformed mountinfo accepted")
	}
	if _, err := selectedMounts([]byte("1 0 8:1 / /bad\\999 rw - ext4 /dev/sda1 rw\n"), []string{"/"}); err == nil {
		t.Fatal("unknown mount escape accepted")
	}
}

func TestFilesystemBytesAndInodesAreExact(t *testing.T) {
	identity := mountIdentity{filesystem: "ext4", device: "8:1"}
	stats := syscall.Statfs_t{Bsize: 4096, Blocks: 9007199254740993, Bfree: 100, Bavail: 90, Files: 200, Ffree: 100}
	if _, err := filesystemMeasurements("/", identity, stats); err == nil {
		t.Fatal("byte multiplication overflow accepted")
	}
	stats.Bsize = 1
	metrics, err := filesystemMeasurements("/", identity, stats)
	if err != nil {
		t.Fatal(err)
	}
	if metrics[0].Value != "9007199254740993" || metrics[2].Value != "90" || metrics[5].Value != "100" || metrics[0].Kind != "gauge" {
		t.Fatalf("capacity rounded or mislabeled: %+v", metrics)
	}
	stats.Bfree = stats.Blocks + 1
	if _, err := filesystemMeasurements("/", identity, stats); err == nil {
		t.Fatal("inconsistent capacity accepted")
	}
}
