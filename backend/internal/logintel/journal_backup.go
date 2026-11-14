package logintel

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const MaxJournalBackupFiles = 1110000
const MaxJournalBackupManifestBytes = 256 << 20

type JournalBackupFile struct {
	Path   string `json:"path"`
	Bytes  string `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type JournalBackupManifest struct {
	Format              string              `json:"format"`
	CapturedAt          string              `json:"captured_at"`
	FileCount           string              `json:"file_count"`
	TotalBytes          string              `json:"total_bytes"`
	ContentRoot         string              `json:"content_root"`
	Encryption          string              `json:"encryption"`
	KeyMaterialIncluded bool                `json:"key_material_included"`
	Completeness        string              `json:"completeness"`
	Files               []JournalBackupFile `json:"files"`
	ManifestSHA256      string              `json:"-"`
}

func backupRoot(files []JournalBackupFile) (string, error) {
	var out bytes.Buffer
	out.WriteString("noc/log-journal-backup-inventory/v1\x00")
	for _, file := range files {
		raw, err := canonicalLogJSON(file)
		if err != nil {
			return "", err
		}
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(raw)))
		out.Write(length[:])
		out.Write(raw)
	}
	return evidenceHash(out.Bytes()), nil
}
func backupRelative(path string) bool {
	if filepath.IsAbs(path) || path != filepath.Clean(path) || strings.HasPrefix(path, "..") || strings.Contains(path, "\\") {
		return false
	}
	if path == ".quota" {
		return true
	}
	parts := strings.Split(path, "/")
	name := ""
	if len(parts) == 3 && (parts[0] == ".evidence" || parts[0] == ".exports") && journalID.MatchString(parts[1]) {
		name = parts[2]
		extension := ".evidence"
		if parts[0] == ".exports" {
			extension = ".export"
		}
		return strings.HasSuffix(name, extension) && journalID.MatchString(strings.TrimSuffix(name, extension)) || strings.HasPrefix(name, ".publish-")
	}
	if len(parts) == 2 && journalID.MatchString(parts[0]) {
		name = parts[1]
		return strings.HasSuffix(name, ".log") && journalID.MatchString(strings.TrimSuffix(name, ".log")) || strings.HasPrefix(name, ".publish-")
	}
	return false
}
func newBackupDirectory(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("backup destination must be an absolute clean path")
	}
	if err := ensurePrivateDirectory(filepath.Dir(path)); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0700); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}
func backupSpace(directory string, cost int64, reserve uint64) error {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(directory, &fs); err != nil {
		return err
	}
	if cost < 0 || fs.Bsize <= 0 || fs.Bavail > ^uint64(0)/uint64(fs.Bsize) {
		return ErrCapacity
	}
	available := fs.Bavail * uint64(fs.Bsize)
	if available < reserve || available-reserve < uint64(cost)+3*uint64(fs.Bsize) {
		return ErrCapacity
	}
	return nil
}

// ExportBackup freezes originals, quota and preserved evidence with the same
// interprocess barrier as ingestion/deletion. Ciphertext is copied; keys are not.
// PostgreSQL/VictoriaLogs coordination is a separate commissioned restore gate.
func (j *Journal) ExportBackup(ctx context.Context, destination string) (JournalBackupManifest, error) {
	manifest := JournalBackupManifest{Format: "noc/log-journal-backup/v1", CapturedAt: evidenceStamp(time.Now()), Encryption: "AES-256-GCM", Completeness: "all_journal_files_under_lock", Files: []JournalBackupFile{}}
	if !filepath.IsAbs(destination) || filepath.Clean(destination) != destination || destination == j.opts.Directory || strings.HasPrefix(destination, j.opts.Directory+string(filepath.Separator)) {
		return manifest, fmt.Errorf("backup destination must be separate from journal")
	}
	err := j.withLock(ctx, func() error {
		if err := j.initializeQuota(ctx); err != nil {
			return err
		}
		if err := newBackupDirectory(destination); err != nil {
			return err
		}
		var total int64
		err := filepath.WalkDir(j.opts.Directory, func(path string, d os.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("backup source contains symlink")
			}
			if d.IsDir() {
				return nil
			}
			if d.Name() == ".lock" {
				return nil
			}
			rel, err := filepath.Rel(j.opts.Directory, path)
			if err != nil || !backupRelative(rel) {
				return fmt.Errorf("unsupported backup source path")
			}
			if len(manifest.Files) >= MaxJournalBackupFiles {
				return ErrCapacity
			}
			raw, err := privateReadContext(ctx, path, maxProtectedExportBytes)
			if err != nil {
				return err
			}
			if err = backupSpace(destination, int64(len(raw)), j.opts.ReserveBytes); err != nil {
				return err
			}
			if err = syncPublish(filepath.Join(destination, rel), raw); err != nil {
				return err
			}
			total += int64(len(raw))
			manifest.Files = append(manifest.Files, JournalBackupFile{Path: rel, Bytes: strconv.Itoa(len(raw)), SHA256: evidenceHash(raw)})
			return nil
		})
		if err != nil {
			return err
		}
		sort.Slice(manifest.Files, func(i, j int) bool { return manifest.Files[i].Path < manifest.Files[j].Path })
		manifest.FileCount = strconv.Itoa(len(manifest.Files))
		manifest.TotalBytes = strconv.FormatInt(total, 10)
		manifest.ContentRoot, err = backupRoot(manifest.Files)
		if err != nil {
			return err
		}
		raw, err := canonicalLogJSON(manifest)
		if err != nil || len(raw) > MaxJournalBackupManifestBytes {
			return ErrCapacity
		}
		manifest.ManifestSHA256 = evidenceHash(raw)
		return syncPublish(filepath.Join(destination, "manifest.json"), raw)
	})
	return manifest, err
}

func VerifyJournalBackup(ctx context.Context, directory, expectedManifestSHA256 string) (JournalBackupManifest, error) {
	var manifest JournalBackupManifest
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || !validDigest(expectedManifestSHA256) {
		return manifest, fmt.Errorf("independent backup digest and absolute directory required")
	}
	raw, err := privateReadContext(ctx, filepath.Join(directory, "manifest.json"), MaxJournalBackupManifestBytes)
	if err != nil {
		return manifest, err
	}
	if evidenceHash(raw) != expectedManifestSHA256 {
		return manifest, fmt.Errorf("journal backup manifest differs from trusted digest")
	}
	if err = protectedJSONLimit(raw, &manifest, 8*MaxJournalBackupFiles); err != nil {
		return manifest, err
	}
	canonical, err := canonicalLogJSON(manifest)
	if err != nil || !bytes.Equal(canonical, raw) {
		return manifest, fmt.Errorf("journal backup manifest is not canonical")
	}
	if manifest.Format != "noc/log-journal-backup/v1" || manifest.Encryption != "AES-256-GCM" || manifest.KeyMaterialIncluded || manifest.Completeness != "all_journal_files_under_lock" {
		return manifest, fmt.Errorf("unsupported journal backup format")
	}
	if _, err := time.Parse(orderedTimestampLayout, manifest.CapturedAt); err != nil {
		return manifest, fmt.Errorf("invalid journal backup capture timestamp")
	}
	count, err := parseCount(manifest.FileCount, MaxJournalBackupFiles)
	if err != nil || count != len(manifest.Files) || count < 1 {
		return manifest, fmt.Errorf("journal backup census mismatch")
	}
	expected := map[string]JournalBackupFile{}
	directories := map[string]bool{}
	var total int64
	for i, file := range manifest.Files {
		if err := ctx.Err(); err != nil {
			return manifest, err
		}
		if !backupRelative(file.Path) || i > 0 && file.Path <= manifest.Files[i-1].Path || !validDigest(file.SHA256) {
			return manifest, fmt.Errorf("invalid, duplicate or reordered backup inventory")
		}
		raw, err := privateReadContext(ctx, filepath.Join(directory, file.Path), maxProtectedExportBytes)
		if err != nil {
			return manifest, err
		}
		cost, err := strconv.ParseInt(file.Bytes, 10, 64)
		if err != nil || cost != int64(len(raw)) || strconv.FormatInt(cost, 10) != file.Bytes || evidenceHash(raw) != file.SHA256 {
			return manifest, fmt.Errorf("journal backup record length/hash mismatch")
		}
		total += cost
		expected[file.Path] = file
		for parent := filepath.Dir(file.Path); parent != "."; parent = filepath.Dir(parent) {
			directories[parent] = true
		}
	}
	if manifest.TotalBytes != strconv.FormatInt(total, 10) {
		return manifest, fmt.Errorf("journal backup byte census mismatch")
	}
	root, err := backupRoot(manifest.Files)
	if err != nil || root != manifest.ContentRoot {
		return manifest, fmt.Errorf("journal backup inventory root mismatch")
	}
	err = filepath.WalkDir(directory, func(path string, d os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if path == directory {
			return nil
		}
		rel, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in journal backup")
		}
		if d.IsDir() {
			if !directories[rel] {
				return fmt.Errorf("unlisted directory in journal backup")
			}
			return nil
		}
		if rel == "manifest.json" {
			return nil
		}
		if _, ok := expected[rel]; !ok {
			return fmt.Errorf("unlisted file in journal backup")
		}
		return nil
	})
	if err != nil {
		return manifest, err
	}
	manifest.ManifestSHA256 = expectedManifestSHA256
	return manifest, nil
}

// RestoreJournalBackup publishes into a new directory only. It never replaces
// a runtime journal or grants operational release/current source authority.
func RestoreJournalBackup(ctx context.Context, source, destination, expectedManifestSHA256 string, reserveBytes uint64) error {
	manifest, err := VerifyJournalBackup(ctx, source, expectedManifestSHA256)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(destination) || filepath.Clean(destination) != destination || destination == source || strings.HasPrefix(destination, source+string(filepath.Separator)) {
		return fmt.Errorf("restore destination must be separate")
	}
	if err = newBackupDirectory(destination); err != nil {
		return err
	}
	for _, file := range manifest.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := privateReadContext(ctx, filepath.Join(source, file.Path), maxProtectedExportBytes)
		if err != nil {
			return err
		}
		if evidenceHash(raw) != file.SHA256 {
			return fmt.Errorf("backup changed during restore")
		}
		if err = backupSpace(destination, int64(len(raw)), reserveBytes); err != nil {
			return err
		}
		if err = syncPublish(filepath.Join(destination, file.Path), raw); err != nil {
			return err
		}
	}
	return syncDirectory(destination)
}
