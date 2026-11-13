package recovery

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"noc.local/platform/internal/evidence"
)

func TestRowFingerprintMultiplicityContentAndTableDomain(t *testing.T) {
	hash := func(name string, rows ...string) string {
		h := newRowHasher(name)
		for _, row := range rows {
			if err := h.add(row); err != nil {
				t.Fatal(err)
			}
		}
		return hex.EncodeToString(h.sum.Sum(nil))
	}
	a, b := `{"id":1}`, `{"id":2}`
	original := hash("users", a, b)
	for _, changed := range []string{hash("users", a), hash("users", a, a, b), hash("users", a, `{"id":3}`), hash("memberships", a, b)} {
		if changed == original {
			t.Fatal("row/table/multiplicity change left fingerprint intact")
		}
	}
	// Length framing distinguishes concatenations that share the same bytes.
	if hash("users", "a", "bc") == hash("users", "ab", "c") {
		t.Fatal("unframed rows")
	}
}
func TestRowFingerprintOrderAndBudgets(t *testing.T) {
	h := newRowHasher("users")
	h.add("b")
	if err := h.add("a"); err == nil {
		t.Fatal("unsorted stream accepted")
	}
	h = newRowHasher("users")
	h.rows = MaxRows
	if err := h.add("x"); err == nil {
		t.Fatal("row budget bypass")
	}
	h = newRowHasher("users")
	h.bytes = MaxDataBytes
	if err := h.add("x"); err == nil {
		t.Fatal("data budget bypass")
	}
	h = newRowHasher("users")
	if err := h.add(strings.Repeat("x", (16<<20)+1)); err == nil {
		t.Fatal("oversized row accepted")
	}
}
func TestArchiveDigestFileBoundsAndCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.dump")
	raw := []byte("PGDMPbounded-archive-bytes")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	f, info, err := archiveOpen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	hash, size, err := archiveDigest(context.Background(), f)
	if err != nil || hash != evidence.Hash(raw) || size != info.Size() {
		t.Fatal(hash, size, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err = archiveDigest(ctx, f); err == nil {
		t.Fatal("cancelled archive read succeeded")
	}
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(path, link)
	if ff, _, err := archiveOpen(link); err == nil {
		ff.Close()
		t.Fatal("symlink archive accepted")
	}
	if err = CheckArchive(context.Background(), path, "", strings.Repeat("0", 64), size); err == nil {
		t.Fatal("wrong archive bytes accepted")
	}
	if err = CheckArchive(context.Background(), path, "", hash, size+1); err == nil {
		t.Fatal("wrong archive size accepted")
	}
	if err = os.WriteFile(path, []byte("wrong-header"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = archiveDigest(context.Background(), f); err == nil {
		t.Fatal("non custom archive accepted")
	}
	if ff, _, err := archiveOpen(filepath.Dir(path)); err == nil {
		ff.Close()
		t.Fatal("directory archive accepted")
	}
}
func TestArchiveTOCUsesHashedDescriptorAndRejectsFailures(t *testing.T) {
	// Fake tooling checks descriptor behavior only, not a PostgreSQL restore.
	root := t.TempDir()
	tool := filepath.Join(root, "pg_restore")
	script := "#!/bin/sh\n[ \"$1\" = --list ] && [ \"$2\" = /proc/self/fd/3 ] || exit 2\nIFS= read -r body < /proc/self/fd/3\n[ \"$body\" = PGDMParchive-bytes ] || exit 3\n"
	if err := os.WriteFile(tool, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "database.dump")
	raw := []byte("PGDMParchive-bytes\n")
	os.WriteFile(path, raw, 0600)
	if err := CheckArchive(context.Background(), path, root, evidence.Hash(raw), int64(len(raw))); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(tool, []byte("#!/bin/sh\nexit 1\n"), 0700)
	if err := CheckArchive(context.Background(), path, root, evidence.Hash(raw), int64(len(raw))); err == nil {
		t.Fatal("failed TOC ignored")
	}
	sink := &boundedDiscard{}
	sink.bytes = 16 << 20
	if _, err := sink.Write([]byte("x")); err == nil {
		t.Fatal("unbounded TOC")
	}
}
func TestBackupFailureNeverOverwritesExistingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bundle")
	os.Mkdir(dir, 0700)
	marker := filepath.Join(dir, "database.dump")
	os.WriteFile(marker, []byte("existing"), 0600)
	if _, err := CaptureBackup(context.Background(), "invalid", BackupOptions{Directory: dir}); err == nil {
		t.Fatal("overwrote existing backup")
	}
	raw, _ := os.ReadFile(marker)
	if string(raw) != "existing" {
		t.Fatal("existing archive changed")
	}
	failed := filepath.Join(t.TempDir(), "failed")
	if _, err := CaptureBackup(context.Background(), "not a PostgreSQL connection URI", BackupOptions{Directory: failed}); err == nil {
		t.Fatal("invalid DSN succeeded")
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Fatal("failed backup published completion directory")
	}
}
