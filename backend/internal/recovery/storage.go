package recovery

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/evidence"
)

type StorageOptions struct {
	Directory string
	GPGBin    string
	PGBin     string
	Reason    string
}

type boundedFileWriter struct {
	file  *os.File
	size  int64
	limit int64
}

func (w *boundedFileWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.limit-w.size {
		return 0, fmt.Errorf("encrypted backup output exceeds its bound")
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

type archiveHasher struct {
	sum        hash.Hash
	size       int64
	limit      int64
	prefix     [5]byte
	prefixSize int
	output     io.Writer
}

func newArchiveHasher(size int64, out io.Writer) *archiveHasher {
	return &archiveHasher{sum: sha256.New(), limit: size, output: out}
}
func (h *archiveHasher) Write(p []byte) (int, error) {
	if int64(len(p)) > h.limit-h.size {
		return 0, fmt.Errorf("decrypted archive exceeds independently signed size")
	}
	if h.prefixSize < 5 {
		h.prefixSize += copy(h.prefix[h.prefixSize:], p)
	}
	if h.output != nil {
		n, err := h.output.Write(p)
		if err != nil {
			return n, err
		}
		if n != len(p) {
			return n, io.ErrShortWrite
		}
	}
	h.sum.Write(p)
	h.size += int64(len(p))
	return len(p), nil
}
func (h *archiveHasher) matches(source BackupSource) error {
	if h.size != source.ArchiveSize || hex.EncodeToString(h.sum.Sum(nil)) != source.ArchiveSHA256 || h.prefixSize != 5 || string(h.prefix[:]) != "PGDMP" {
		return fmt.Errorf("decrypted archive differs from the independently signed logical backup")
	}
	return nil
}

func ciphertextOpen(path string) (*os.File, os.FileInfo, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 5 || info.Size() > MaxCipherBytes {
		file.Close()
		return nil, nil, fmt.Errorf("encrypted archive must be a bounded regular file")
	}
	return file, info, nil
}

func ciphertextDigest(ctx context.Context, file *os.File) (string, int64, error) {
	if _, err := file.Seek(0, 0); err != nil {
		return "", 0, err
	}
	sum := sha256.New()
	size := int64(0)
	buffer := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		n, err := file.Read(buffer)
		if n > 0 {
			size += int64(n)
			if size > MaxCipherBytes {
				return "", 0, fmt.Errorf("encrypted archive exceeds bound")
			}
			sum.Write(buffer[:n])
		}
		if err == io.EOF {
			return hex.EncodeToString(sum.Sum(nil)), size, nil
		}
		if err != nil {
			return "", 0, err
		}
	}
}

func artifactID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}
func syncDirectory(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}

// ProtectBackup creates a new encrypted bundle and performs a real decrypt-to-
// hash round trip before publishing its source. It retains no plaintext copy in
// that bundle. Independently seal the resulting storage source afterwards.
func ProtectBackup(ctx context.Context, archivePath string, verified VerifiedBackup, key StorageKey, options StorageOptions) (StorageSource, error) {
	return protectBackup(ctx, archivePath, verified, key, options, runGPG)
}
func protectBackup(ctx context.Context, archivePath string, verified VerifiedBackup, key StorageKey, options StorageOptions, run storageRunner) (StorageSource, error) {
	var out StorageSource
	source, err := verified.Authenticated()
	if err != nil {
		return out, err
	}
	if err = key.authenticated(); err != nil {
		return out, err
	}
	if options.Directory == "" || strings.TrimSpace(options.Reason) == "" || len(options.Reason) > 4000 {
		return out, fmt.Errorf("new encrypted bundle directory and reason required")
	}
	input, info, err := archiveOpen(archivePath)
	if err != nil {
		return out, err
	}
	defer input.Close()
	digest, size, err := archiveDigest(ctx, input)
	if err != nil {
		return out, err
	}
	if digest != source.ArchiveSHA256 || size != source.ArchiveSize || info.Size() != size {
		return out, fmt.Errorf("source archive differs from independently signed backup")
	}
	if err = archiveList(ctx, options.PGBin, input); err != nil {
		return out, err
	}
	if _, err = input.Seek(0, 0); err != nil {
		return out, err
	}
	if err = os.Mkdir(options.Directory, 0700); err != nil {
		return out, err
	}
	cipherPath := filepath.Join(options.Directory, "database.dump.gpg")
	manifestPath := filepath.Join(options.Directory, "backup-manifest.json")
	sourcePath := filepath.Join(options.Directory, "storage-source.json")
	complete := false
	defer func() {
		if !complete {
			os.Remove(cipherPath)
			os.Remove(manifestPath)
			os.Remove(sourcePath)
			os.Remove(options.Directory)
		}
	}()
	output, err := os.OpenFile(cipherPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return out, err
	}
	bounded := &boundedFileWriter{file: output, limit: MaxCipherBytes}
	err = run(ctx, options.GPGBin, false, input, bounded, key)
	if err == nil {
		err = output.Sync()
	}
	closeErr := output.Close()
	if err != nil {
		return out, err
	}
	if closeErr != nil {
		return out, closeErr
	}
	after, err := input.Stat()
	if err != nil {
		return out, err
	}
	if after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return out, fmt.Errorf("source archive changed during encryption")
	}
	cipher, ci, err := ciphertextOpen(cipherPath)
	if err != nil {
		return out, err
	}
	defer cipher.Close()
	out.CiphertextSHA256, out.CiphertextSize, err = ciphertextDigest(ctx, cipher)
	if err != nil {
		return out, err
	}
	if out.CiphertextSize != ci.Size() {
		return out, fmt.Errorf("ciphertext changed during protection")
	}
	if _, err = cipher.Seek(0, 0); err != nil {
		return out, err
	}
	recovered := newArchiveHasher(source.ArchiveSize, nil)
	if err = run(ctx, options.GPGBin, true, cipher, recovered, key); err != nil {
		return out, err
	}
	if err = recovered.matches(source); err != nil {
		return out, err
	}
	post, err := cipher.Stat()
	if err != nil {
		return out, err
	}
	if post.Size() != ci.Size() || !post.ModTime().Equal(ci.ModTime()) {
		return out, fmt.Errorf("ciphertext changed during round-trip verification")
	}
	out.SchemaVersion = 1
	out.Kind = "noc.encrypted-backup-source"
	out.ID, err = artifactID()
	if err != nil {
		return out, err
	}
	out.InstallationID = source.InstallationID
	out.DatabaseSchema = source.DatabaseSchema
	out.BackupID = source.ID
	out.BackupManifestSHA256 = verified.SHA256
	out.ArchiveSHA256 = source.ArchiveSHA256
	out.ArchiveSize = source.ArchiveSize
	out.Encryption = StorageEncryption
	out.StorageKeyID = key.ID()
	out.ProtectedAt = time.Now().UTC().Format(time.RFC3339Nano)
	out.ProtectedBy = "uid:" + strconv.Itoa(os.Geteuid())
	out.Reason = options.Reason
	if err = out.Validate(); err != nil {
		return out, err
	}
	raw, err := verified.AuthenticatedManifest()
	if err != nil {
		return out, err
	}
	if err = evidence.Write(manifestPath, raw); err != nil {
		return out, err
	}
	raw, err = json.MarshalIndent(out, "", "  ")
	if err != nil {
		return out, err
	}
	if err = evidence.Write(sourcePath, raw); err != nil {
		return out, err
	}
	if err = syncDirectory(filepath.Dir(options.Directory)); err != nil {
		return out, err
	}
	complete = true
	return out, nil
}

func bindStorage(source StorageSource, verified VerifiedBackup, key StorageKey) (BackupSource, error) {
	if err := source.Validate(); err != nil {
		return BackupSource{}, err
	}
	if err := key.authenticated(); err != nil {
		return BackupSource{}, err
	}
	backup, err := verified.Authenticated()
	if err != nil {
		return backup, err
	}
	if source.StorageKeyID != key.ID() || source.BackupManifestSHA256 != verified.SHA256 || source.BackupID != backup.ID || source.InstallationID != backup.InstallationID || source.DatabaseSchema != backup.DatabaseSchema || source.ArchiveSHA256 != backup.ArchiveSHA256 || source.ArchiveSize != backup.ArchiveSize {
		return backup, fmt.Errorf("storage key/manifest/installation/archive binding differs")
	}
	at, _ := time.Parse(time.RFC3339Nano, source.ProtectedAt)
	completed, _ := time.Parse(time.RFC3339Nano, backup.CompletedAt)
	if completed.After(at.Add(5 * time.Minute)) {
		return backup, fmt.Errorf("storage proof precedes original backup completion")
	}
	return backup, nil
}

// inspectStorage also powers independent sealing, so it accepts unsigned source
// metadata only alongside an independently verified original backup. Decryption
// checks require a signed storage wrapper and reuse this internal inspection.
func inspectStorage(ctx context.Context, directory, bin string, source StorageSource, verified VerifiedBackup, key StorageKey, output io.Writer, run storageRunner) error {
	backup, err := bindStorage(source, verified, key)
	if err != nil {
		return err
	}
	cipher, info, err := ciphertextOpen(filepath.Join(directory, "database.dump.gpg"))
	if err != nil {
		return err
	}
	defer cipher.Close()
	digest, size, err := ciphertextDigest(ctx, cipher)
	if err != nil {
		return err
	}
	if digest != source.CiphertextSHA256 || size != source.CiphertextSize || info.Size() != size {
		return fmt.Errorf("encrypted archive differs from the signed storage proof")
	}
	if _, err = cipher.Seek(0, 0); err != nil {
		return err
	}
	recovered := newArchiveHasher(backup.ArchiveSize, output)
	if err = run(ctx, bin, true, cipher, recovered, key); err != nil {
		return err
	}
	if err = recovered.matches(backup); err != nil {
		return err
	}
	after, err := cipher.Stat()
	if err != nil {
		return err
	}
	if after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("encrypted archive changed during verification")
	}
	return nil
}

func CheckStorageSource(ctx context.Context, directory, bin string, source StorageSource, verified VerifiedBackup, key StorageKey) error {
	return inspectStorage(ctx, directory, bin, source, verified, key, nil, runGPG)
}
func CheckProtectedBackup(ctx context.Context, directory, bin string, storage VerifiedStorage, backup VerifiedBackup, key StorageKey) error {
	source, err := storage.Authenticated()
	if err != nil {
		return err
	}
	return inspectStorage(ctx, directory, bin, source, backup, key, nil, runGPG)
}

// DecryptBackup publishes a new private plaintext bundle only after signed
// ciphertext/key/original-backup binding, GnuPG integrity and exact recovered
// archive bytes/TOC all pass. The restored database is inspected separately.
func DecryptBackup(ctx context.Context, directory string, storage VerifiedStorage, backup VerifiedBackup, key StorageKey, options StorageOptions) error {
	return decryptBackup(ctx, directory, storage, backup, key, options, runGPG)
}
func decryptBackup(ctx context.Context, directory string, storage VerifiedStorage, backup VerifiedBackup, key StorageKey, options StorageOptions, run storageRunner) error {
	source, err := storage.Authenticated()
	if err != nil {
		return err
	}
	original, err := bindStorage(source, backup, key)
	if err != nil {
		return err
	}
	if options.Directory == "" {
		return fmt.Errorf("new private plaintext recovery directory required")
	}
	if err = os.Mkdir(options.Directory, 0700); err != nil {
		return err
	}
	complete := false
	archivePath := filepath.Join(options.Directory, "database.dump")
	manifestPath := filepath.Join(options.Directory, "backup-manifest.json")
	sourcePath := filepath.Join(options.Directory, "backup-source.json")
	defer func() {
		if !complete {
			os.Remove(archivePath)
			os.Remove(manifestPath)
			os.Remove(sourcePath)
			os.Remove(options.Directory)
		}
	}()
	// Plaintext stays in a private staging file until integrity and provenance
	// finish. A late failure never publishes database.dump or completion metadata.
	staged, err := os.CreateTemp(options.Directory, ".noc-recovered-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	defer staged.Close()
	if err = inspectStorage(ctx, directory, options.GPGBin, source, backup, key, staged, run); err != nil {
		return err
	}
	if err = staged.Sync(); err != nil {
		return err
	}
	if err = staged.Close(); err != nil {
		return err
	}
	if err = CheckArchive(ctx, staged.Name(), options.PGBin, original.ArchiveSHA256, original.ArchiveSize); err != nil {
		return err
	}
	if err = os.Link(staged.Name(), archivePath); err != nil {
		return err
	}
	if err = os.Remove(staged.Name()); err != nil {
		return err
	}
	raw, err := backup.AuthenticatedManifest()
	if err != nil {
		return err
	}
	if err = evidence.Write(manifestPath, raw); err != nil {
		return err
	}
	raw, err = json.MarshalIndent(original, "", "  ")
	if err != nil {
		return err
	}
	if err = evidence.Write(sourcePath, raw); err != nil {
		return err
	}
	if err = syncDirectory(filepath.Dir(options.Directory)); err != nil {
		return err
	}
	complete = true
	return nil
}
