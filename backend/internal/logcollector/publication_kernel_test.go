package logcollector

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

func requirePublicationTmpfs(t *testing.T) {
	t.Helper()
	raw, e := os.ReadFile("/proc/self/mountinfo")
	if e != nil {
		t.Fatal(e)
	}
	valid := false
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 6 && fields[4] == "/pressure" && strings.Contains(line, " - tmpfs tmpfs ") && strings.Contains(line, "size=32768k") && strings.Contains(line, "nr_inodes=512") {
			valid = true
		}
	}
	var fs syscall.Statfs_t
	if os.Geteuid() == 0 || !valid || syscall.Statfs("/pressure", &fs) != nil || fs.Type != 0x01021994 || fs.Blocks*uint64(fs.Bsize) != 32<<20 || fs.Files != 512 {
		t.Fatal("refusing anything except owned unprivileged32MiB/512-inode tmpfs")
	}
}
func fillLogPublicationTmpfs(t *testing.T, dir, mode string) []string {
	t.Helper()
	paths := []string{}
	buffer := make([]byte, 64<<10)
	for i := 0; i < 1024; i++ {
		name := filepath.Join(dir, fmt.Sprintf("pressure-%04d", i))
		f, e := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(e, syscall.ENOSPC) {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		paths = append(paths, name)
		if mode == "bytes" {
			for {
				_, e = f.Write(buffer)
				if errors.Is(e, syscall.ENOSPC) {
					break
				}
				if e != nil {
					t.Fatal(e)
				}
			}
			if e = f.Sync(); e != nil {
				t.Fatal(e)
			}
			if e = f.Close(); e != nil {
				t.Fatal(e)
			}
			break
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
	}
	var fs syscall.Statfs_t
	if e := syscall.Statfs("/pressure", &fs); e != nil {
		t.Fatal(e)
	}
	if mode == "bytes" && (fs.Bavail != 0 || fs.Ffree == 0) || mode == "inodes" && (fs.Ffree != 0 || fs.Bavail == 0) {
		t.Fatal("intended kernel resource was not exhausted")
	}
	t.Logf("actual_kernel_ENOSPC=%s free_blocks=%d free_inodes=%d", mode, fs.Bavail, fs.Ffree)
	return paths
}
func TestLogCheckpointKernelRecovery(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires log-checkpoint-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	requirePublicationTmpfs(t)
	t.Setenv("TMPDIR", "/pressure")
	for _, kind := range []string{"file", "journald"} {
		for _, operation := range []string{"repair", "candidate"} {
			for _, mode := range []string{"bytes", "inodes"} {
				t.Run(kind+"_"+operation+"_"+mode, func(t *testing.T) {
					f := logPublicationFixture(t, kind, true)
					if operation == "candidate" {
						f.prepare(t, f.next)
					}
					before := logPublicationSnapshot(t, f.opts.Directory)
					paths := fillLogPublicationTmpfs(t, filepath.Dir(f.opts.Directory), mode)
					s, e := Open(f.opts)
					if operation == "repair" {
						if s != nil || !errors.Is(e, syscall.ENOSPC) {
							if s != nil {
								s.Close()
							}
							t.Fatal("repair requiring new inode did not return actual ENOSPC", e)
						}
						after := logPublicationSnapshot(t, f.opts.Directory)
						delete(before, ".collector.lock")
						delete(after, ".collector.lock")
						if !reflect.DeepEqual(before, after) {
							t.Fatal("failed recovery changed original/checkpoint or left truncated candidate")
						}
					} else {
						if e != nil {
							t.Fatal("complete candidate could not reconcile on full tmpfs", e)
						}
						assertLogOriginals(t, s, f)
						if e = s.Close(); e != nil {
							t.Fatal(e)
						}
					}
					for _, path := range paths {
						if e = os.Remove(path); e != nil {
							t.Fatal(e)
						}
					}
					s, e = Open(f.opts)
					if e != nil {
						t.Fatal("recovery after released pressure failed", e)
					}
					defer s.Close()
					assertLogOriginals(t, s, f)
					if !bytes.Equal(s.checkpointRaw, f.next) {
						t.Fatal("source checkpoint differs after recovery")
					}
					after := logPublicationSnapshot(t, f.opts.Directory)
					for _, event := range []Event{f.first, f.second} {
						name := event.EventID + ".event"
						if before[name] != after[name] {
							t.Fatal("unacknowledged ciphertext changed")
						}
					}
					t.Logf("kind=%s operation=%s exact_raw_occurrence_cursor_ciphertext=true pending=2 cursor_does_not_imply_ACK=true", kind, operation)
				})
			}
		}
	}
}
