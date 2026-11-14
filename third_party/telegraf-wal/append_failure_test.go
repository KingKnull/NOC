package wal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// faultFile writes to an actual private file before returning the injected
// failure. Tests inspect bytes and reopen the WAL, rather than only checking
// that an error was returned.
type faultFile struct {
	*os.File
	limit       int
	writeErr    error
	truncateErr error
	seekErr     error
	syncErr     error
	closeErr    error
	closed      bool
}

func (f *faultFile) Write(raw []byte) (int, error) {
	if f.limit < 0 {
		return f.File.Write(raw)
	}
	if f.limit > len(raw) {
		panic("invalid test write limit")
	}
	n, err := f.File.Write(raw[:f.limit])
	if err != nil {
		return n, err
	}
	return n, f.writeErr
}

func (f *faultFile) Truncate(size int64) error {
	if f.truncateErr != nil {
		return f.truncateErr
	}
	return f.File.Truncate(size)
}

func (f *faultFile) Seek(offset int64, whence int) (int64, error) {
	if f.seekErr != nil {
		return 0, f.seekErr
	}
	return f.File.Seek(offset, whence)
}

func (f *faultFile) Sync() error {
	if f.syncErr != nil {
		return f.syncErr
	}
	return f.File.Sync()
}

func (f *faultFile) Close() error {
	if f.closeErr != nil {
		return f.closeErr
	}
	f.closed = true
	return f.File.Close()
}

func seedLog(t *testing.T, format LogFormat) (*Log, *faultFile, []byte) {
	t.Helper()
	opts := *DefaultOptions
	opts.LogFormat = format
	l, err := Open(t.TempDir(), &opts)
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range [][]byte{[]byte("original-one"), []byte("original-two")} {
		if err := l.Write(uint64(i+1), raw); err != nil {
			t.Fatal(err)
		}
	}
	f := &faultFile{File: l.sfile.(*os.File), limit: -1}
	l.sfile = f
	t.Cleanup(func() { f.File.Close() })
	raw, err := os.ReadFile(l.segments[0].path)
	if err != nil {
		t.Fatal(err)
	}
	return l, f, raw
}

func verifyOriginals(t *testing.T, l *Log) {
	t.Helper()
	for i, expected := range [][]byte{[]byte("original-one"), []byte("original-two")} {
		actual, err := l.Read(uint64(i + 1))
		if err != nil || !bytes.Equal(actual, expected) {
			t.Fatalf("original %d: %q %v", i+1, actual, err)
		}
	}
}

func TestFailedAppendRestoresBytesIndexesAndRetry(t *testing.T) {
	for _, format := range []LogFormat{Binary, JSON} {
		for _, test := range []struct {
			name    string
			limit   int
			failure error
			want    error
		}{{"enospc-partial", 5, syscall.ENOSPC, syscall.ENOSPC},
			{"edquot-partial", 3, syscall.EDQUOT, syscall.EDQUOT},
			{"short-without-error", 2, nil, io.ErrShortWrite},
			{"zero-without-error", 0, nil, io.ErrShortWrite}} {
			t.Run(fmt.Sprintf("%s-format-%d", test.name, format), func(t *testing.T) {
				l, f, before := seedLog(t, format)
				f.limit, f.writeErr = test.limit, test.failure
				var batch Batch
				batch.Write(3, bytes.Repeat([]byte("new-three"), 128))
				batch.Write(4, []byte("new-four"))
				if err := l.WriteBatch(&batch); !errors.Is(err, test.want) {
					t.Fatalf("append failure: %v", err)
				}
				after, err := os.ReadFile(l.segments[0].path)
				if err != nil || !bytes.Equal(after, before) || l.lastIndex != 2 || len(l.segments[0].epos) != 2 {
					t.Fatalf("failed append changed original bytes or indexes: %v", err)
				}
				verifyOriginals(t, l)
				f.limit = -1
				if err := l.WriteBatch(&batch); err != nil {
					t.Fatalf("same-index retry: %v", err)
				}
				if err := l.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := Open(l.path, &l.opts)
				if err != nil {
					t.Fatalf("reopen: %v", err)
				}
				defer reopened.Close()
				verifyOriginals(t, reopened)
				last, err := reopened.LastIndex()
				if err != nil || last != 4 {
					t.Fatalf("reopened indexes: %d %v", last, err)
				}
			})
		}
	}
}

func TestUnverifiedRollbackFailsClosedAndRetainsOriginalPrefix(t *testing.T) {
	for _, phase := range []string{"truncate", "seek", "sync"} {
		t.Run(phase, func(t *testing.T) {
			l, f, before := seedLog(t, Binary)
			f.limit, f.writeErr = 3, syscall.ENOSPC
			switch phase {
			case "truncate":
				f.truncateErr = syscall.EIO
			case "seek":
				f.seekErr = syscall.EIO
			case "sync":
				f.syncErr = syscall.EIO
			}
			if err := l.Write(3, []byte("uncommitted-three")); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("unverified rollback: %v", err)
			}
			after, err := os.ReadFile(l.segments[0].path)
			if err != nil || !bytes.HasPrefix(after, before) {
				t.Fatalf("original prefix lost: %v", err)
			}
			if _, err := l.Read(1); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("read admitted: %v", err)
			}
			if err := l.Write(3, []byte("retry")); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("write admitted: %v", err)
			}
			if _, err := l.LastIndex(); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("index admitted: %v", err)
			}
			l.Close()
			if !f.closed {
				t.Fatal("owned descriptor remained open")
			}
		})
	}
}

func TestUncertainSuccessfulWriteSyncDoesNotEraseRecordsOrAdvanceIndex(t *testing.T) {
	l, f, before := seedLog(t, Binary)
	f.syncErr = syscall.EIO
	if err := l.Write(3, []byte("complete-but-unacknowledged")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("uncertain sync: %v", err)
	}
	after, err := os.ReadFile(l.segments[0].path)
	if err != nil || !bytes.HasPrefix(after, before) || len(after) <= len(before) || l.lastIndex != 2 {
		t.Fatalf("uncertain write erased bytes or advanced index: %v", err)
	}
	l.Close()
	if !f.closed {
		t.Fatal("sync failure leaked descriptor")
	}
}

func TestRotationAllocationFailureKeepsValidTailOpen(t *testing.T) {
	l, _, before := seedLog(t, Binary)
	l.opts.SegmentSize = 1
	next := filepath.Join(l.path, segmentName(3))
	if err := os.Mkdir(next, 0700); err != nil {
		t.Fatal(err)
	}
	if err := l.Write(3, []byte("next")); err == nil {
		t.Fatal("allocation failure admitted")
	}
	verifyOriginals(t, l)
	after, err := os.ReadFile(l.segments[0].path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rotation damaged original: %v", err)
	}
	if err := os.Remove(next); err != nil {
		t.Fatal(err)
	}
	if err := l.Write(3, []byte("next")); err != nil {
		t.Fatalf("rotation retry: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(l.path, &l.opts)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	verifyOriginals(t, reopened)
}

func TestRotationNeverTruncatesExistingSegment(t *testing.T) {
	l, _, before := seedLog(t, Binary)
	l.opts.SegmentSize = 1
	next := filepath.Join(l.path, segmentName(3))
	existing := []byte("retained unexplained native file")
	if err := os.WriteFile(next, existing, 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Write(3, []byte("next")); err == nil {
		t.Fatal("existing segment admitted")
	}
	actual, err := os.ReadFile(next)
	if err != nil || !bytes.Equal(actual, existing) {
		t.Fatal("existing segment was truncated")
	}
	actual, err = os.ReadFile(l.segments[0].path)
	if err != nil || !bytes.Equal(actual, before) {
		t.Fatal("original segment changed")
	}
	verifyOriginals(t, l)
	l.Close()
}
