package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func fimCollectorConfig(files ...FileIntegrityFile) FileIntegrityConfig {
	c := DefaultFileIntegrityConfig()
	c.Enabled, c.Files = true, files
	return c
}

func fimWriteFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestFileIntegrityActualMetadataContentReplacementMissingAndReappeared(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "configuration")
	content := "private-fixture-content=never-send-this-value"
	fimWriteFixture(t, path, content)
	c := fimCollectorConfig(FileIntegrityFile{ID: "configuration", Path: path})
	first, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || first.State != "complete" || len(first.Files) != 1 || first.Files[0].State != "present" || first.Files[0].SHA256 != sentinelrecords.Hash([]byte(content)) {
		t.Fatal("actual file hash failed", first, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	e := first.Files[0]
	if e.Size != strconv.Itoa(len(content)) || e.Inode != strconv.FormatUint(stat.Ino, 10) || e.UID != strconv.FormatUint(uint64(stat.Uid), 10) || e.GID != strconv.FormatUint(uint64(stat.Gid), 10) || e.Mode != "0600" || e.ParentInode == "" || e.LinkCount != "1" {
		t.Fatal("actual metadata changed", e)
	}
	raw, err := json.Marshal(first)
	if err != nil || strings.Contains(string(raw), content) {
		t.Fatal("file contents leaked into typed observation", err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	modified, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || modified.Files[0].Mode != "0640" || modified.SourceGeneration == first.SourceGeneration || modified.Files[0].SHA256 != first.Files[0].SHA256 {
		t.Fatal("metadata change not observed", err)
	}
	fimWriteFixture(t, path, "updated content")
	changed, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || changed.Files[0].SHA256 == first.Files[0].SHA256 || changed.SourceGeneration == modified.SourceGeneration {
		t.Fatal("content change not observed", err)
	}
	replacement := filepath.Join(dir, "replacement")
	fimWriteFixture(t, replacement, "updated content")
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	replaced, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || replaced.Files[0].Inode == changed.Files[0].Inode || replaced.SourceGeneration == changed.SourceGeneration {
		t.Fatal("same-path/same-content replacement hidden", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	missing, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || missing.State != "complete" || missing.Files[0].State != "missing" || missing.Files[0].ParentInode == "" || missing.Files[0].SHA256 != "" || missing.Files[0].Inode != "" {
		t.Fatal("stable parent absence misreported", missing, err)
	}
	fimWriteFixture(t, path, "reappeared")
	reappeared, err := CollectFileIntegrity(context.Background(), c)
	if err != nil || reappeared.Files[0].State != "present" || reappeared.SourceGeneration == missing.SourceGeneration {
		t.Fatal("reappeared file hidden", err)
	}
	if err := sentinelrecords.ValidateFileIntegrity(reappeared); err != nil {
		t.Fatal("collector violated payload contract", err)
	}
}

func TestFileIntegrityAncestorMissingUnsafeAndFinalTypes(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	fimWriteFixture(t, regular, "data")
	link := filepath.Join(dir, "symlink")
	if err := os.Symlink(regular, link); err != nil {
		t.Fatal(err)
	}
	parentLink := filepath.Join(dir, "parent-link")
	if err := os.Symlink(dir, parentLink); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ path, state string }{
		"ancestor missing": {filepath.Join(dir, "absent-parent", "file"), "unreadable"},
		"ancestor symlink": {filepath.Join(parentLink, "regular"), "unreadable"},
		"final symlink":    {link, "unsupported"},
		"fifo":             {fifo, "unsupported"},
		"directory":        {dir, "unsupported"},
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			s, err := CollectFileIntegrity(context.Background(), fimCollectorConfig(FileIntegrityFile{ID: "file", Path: test.path}))
			if err == nil || s.State != "unavailable" || s.Files[0].State != test.state || s.Files[0].SHA256 != "" || s.Files[0].Inode != "" || time.Since(start) > time.Second {
				t.Fatal("unsafe/uncovered source treated as absence or blocking read", s, err)
			}
			if err := sentinelrecords.ValidateFileIntegrity(s); err != nil {
				t.Fatal("failure snapshot violated schema", err)
			}
		})
	}
}

func TestFileIntegrityReadDeniedNoHashOrFileMetadata(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses ordinary read mode permissions")
	}
	path := filepath.Join(t.TempDir(), "private")
	fimWriteFixture(t, path, "content")
	if err := os.Chmod(path, 0000); err != nil {
		t.Fatal(err)
	}
	s, err := CollectFileIntegrity(context.Background(), fimCollectorConfig(FileIntegrityFile{ID: "private", Path: path}))
	if !errors.Is(err, os.ErrPermission) || s.State != "unavailable" || s.Files[0].State != "unreadable" || s.Files[0].Reason != "permission_denied" || s.Files[0].SHA256 != "" || s.Files[0].UID != "" || s.Files[0].Mode != "" {
		t.Fatal("unreadable file claimed stable metadata", s, err)
	}
}

func TestFileIntegrityPinnedAndPostHashMutationDiscardDigest(t *testing.T) {
	for _, change := range []string{"content", "restore mtime", "metadata", "replace after pin", "symlink after pin", "replace parent", "reappear during missing"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file")
			if change != "reappear during missing" {
				fimWriteFixture(t, path, "original")
			}
			hooks := fimHooks{}
			mutate := func(FileIntegrityFile) {
				var err error
				switch change {
				case "content":
					err = os.WriteFile(path, []byte("modified"), 0600)
				case "restore mtime":
					before, e := os.Stat(path)
					if e != nil {
						t.Fatal(e)
					}
					err = os.WriteFile(path, []byte("modified"), 0600)
					if err == nil {
						err = os.Chtimes(path, before.ModTime(), before.ModTime())
					}
				case "metadata":
					err = os.Chmod(path, 0644)
				case "replace after pin":
					newPath := filepath.Join(dir, "new")
					fimWriteFixture(t, newPath, "replacement")
					err = os.Rename(newPath, path)
				case "symlink after pin":
					err = os.Remove(path)
					if err == nil {
						err = os.Symlink("/dev/zero", path)
					}
				case "replace parent":
					err = os.Rename(dir, dir+".old")
					if err == nil {
						err = os.Mkdir(dir, 0700)
					}
					if err == nil {
						err = os.WriteFile(path, []byte("replacement"), 0600)
					}
				case "reappear during missing":
					err = os.WriteFile(path, []byte("reappeared"), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if change == "replace after pin" || change == "symlink after pin" {
				hooks.afterPin = mutate
			} else if change == "reappear during missing" {
				hooks.beforeMissingCheck = mutate
			} else {
				hooks.afterRead = mutate
			}
			s, err := collectFileIntegrity(context.Background(), fimCollectorConfig(FileIntegrityFile{ID: "file", Path: path}), hooks)
			if err == nil || s.State != "unavailable" || s.Files[0].State != "unstable" || s.Files[0].SHA256 != "" || s.Files[0].Inode != "" || s.SourceGeneration != "" {
				t.Fatal("changing file retained a misleading hash/absence", s, err)
			}
		})
	}
}

func TestFileIntegrityLimitsEmptyFilesAndMixedCoverage(t *testing.T) {
	dir := t.TempDir()
	a, b, empty := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "empty")
	fimWriteFixture(t, a, "12345678")
	fimWriteFixture(t, b, "12345678")
	fimWriteFixture(t, empty, "")
	c := fimCollectorConfig(FileIntegrityFile{ID: "a", Path: a}, FileIntegrityFile{ID: "b", Path: b})
	c.MaxTotalBytes = 8
	s, err := CollectFileIntegrity(context.Background(), c)
	if err == nil || s.State != "partial" || s.Files[0].State != "present" || s.Files[1].State != "unreadable" || s.Files[1].Reason != "total_byte_limit" || s.SourceGeneration != "" {
		t.Fatal("total budget produced false complete coverage", s, err)
	}
	c.Files, c.MaxFileBytes = []FileIntegrityFile{{ID: "b", Path: b}}, 7
	s, err = CollectFileIntegrity(context.Background(), c)
	if err == nil || s.State != "unavailable" || s.Files[0].Reason != "file_byte_limit" || s.Files[0].SHA256 != "" {
		t.Fatal("per-file budget produced hash", s, err)
	}
	s, err = CollectFileIntegrity(context.Background(), fimCollectorConfig(FileIntegrityFile{ID: "empty", Path: empty}))
	if err != nil || s.State != "complete" || s.Files[0].Size != "0" || s.Files[0].SHA256 != sentinelrecords.Hash(nil) {
		t.Fatal("valid empty regular file unavailable", s, err)
	}
}

func TestFileIntegrityCancellationDeadlineAndDisabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	fimWriteFixture(t, path, "data")
	c := fimCollectorConfig(FileIntegrityFile{ID: "file", Path: path})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s, err := CollectFileIntegrity(ctx, c)
	if !errors.Is(err, context.Canceled) || s.State != "unavailable" || s.Files[0].Reason != "collection_canceled" {
		t.Fatal("initial cancellation mishandled", s, err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	s, err = collectFileIntegrity(ctx, c, fimHooks{afterRead: func(FileIntegrityFile) { cancel() }})
	if !errors.Is(err, context.Canceled) || s.Files[0].SHA256 != "" || s.Files[0].State != "unreadable" {
		t.Fatal("cancelled hash promoted to success", s, err)
	}
	c.Timeout = Duration(100 * time.Millisecond)
	s, err = collectFileIntegrity(context.Background(), c, fimHooks{afterRead: func(FileIntegrityFile) { time.Sleep(150 * time.Millisecond) }})
	if !errors.Is(err, context.DeadlineExceeded) || s.Files[0].SHA256 != "" || s.State != "unavailable" {
		t.Fatal("deadline hash promoted to success", s, err)
	}
	s, err = CollectFileIntegrity(context.Background(), DefaultFileIntegrityConfig())
	if err != nil || s.State != "unavailable" || s.Reason != "disabled" || s.Files == nil || len(s.Files) != 0 {
		t.Fatal("disabled FIM started collection", s, err)
	}
}

func TestFileIntegrityIndependentConcurrentCollection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	fimWriteFixture(t, path, "concurrent regular content")
	c := fimCollectorConfig(FileIntegrityFile{ID: "file", Path: path})
	type result struct {
		s   sentinelrecords.FileIntegritySnapshot
		err error
	}
	results := make(chan result, 8)
	for i := 0; i < cap(results); i++ {
		go func() { s, err := CollectFileIntegrity(context.Background(), c); results <- result{s, err} }()
	}
	var generation string
	for i := 0; i < cap(results); i++ {
		r := <-results
		if r.err != nil || r.s.State != "complete" {
			t.Fatal("independent collection failed", r.err)
		}
		if generation != "" && generation != r.s.SourceGeneration {
			t.Fatal("unchanged source generations diverged")
		}
		generation = r.s.SourceGeneration
	}
}
