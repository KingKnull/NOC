package recovery

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/evidence"
)

type PhysicalArchiveOptions struct {
	Directory string // new private publication or plaintext staging directory
	PGBin     string
	GPGBin    string
	EndLSN    string // publication's explicit exclusive retained-WAL end
	Reason    string
}

// A failed directory sync can leave a visible completion link whose durability
// is unknown. Preserve every file and report that state explicitly; no caller
// may translate it into a successful publication or blindly reuse the path.
func writePhysicalCompletion(path string, raw []byte) error {
	err := evidence.Write(path, raw)
	if err == nil {
		return nil
	}
	if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
		return fmt.Errorf("physical completion publication outcome ambiguous; preserve private destination and recheck all inputs: %w", err)
	}
	return err
}

func reservePhysicalArchiveDirectory(directory string, excluded ...string) error {
	parent, err := physicalDirectory(filepath.Dir(directory))
	if err != nil {
		return err
	}
	defer parent.Close()
	if !physicalPath(directory) {
		return fmt.Errorf("new canonical private physical archive directory required")
	}
	for _, source := range excluded {
		rel, err := filepath.Rel(source, directory)
		if err != nil || (rel != ".." && !strings.HasPrefix(rel, "../")) {
			return fmt.Errorf("physical publication/staging must be outside original input directories")
		}
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		return err
	}
	return parent.Sync()
}

func physicalHeader(entry PhysicalFileEntry) *tar.Header {
	h := &tar.Header{Name: entry.Path, Size: entry.Bytes, Typeflag: tar.TypeReg, Mode: 0600, Format: tar.FormatUSTAR, ModTime: time.Unix(0, 0).UTC()}
	if entry.Kind == "directory" {
		h.Name += "/"
		h.Typeflag, h.Mode = tar.TypeDir, 0700
	}
	return h
}

func physicalArchiveMemberFile(path string, size int64) (*os.File, error) {
	if !physicalPath(path) || size < 0 || size > MaxArchiveBytes {
		return nil, fmt.Errorf("canonical bounded physical archive member required")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil {
		err = physicalPrivateInfo(info, false)
	}
	if err == nil {
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Nlink != 1 || info.Size() != size {
			err = fmt.Errorf("physical archive member size/alias differs")
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func writePhysicalArchive(ctx context.Context, baseDirectory, walDirectory string, inventory PhysicalFileInventory, out io.Writer) error {
	zipped := gzip.NewWriter(out)
	tw := tar.NewWriter(zipped)
	for _, e := range inventory.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := tw.WriteHeader(physicalHeader(e)); err != nil {
			return fmt.Errorf("physical archive member exceeds supported USTAR profile")
		}
		if e.Kind != "file" {
			continue
		}
		parts := strings.SplitN(e.Path, "/", 2)
		directory := baseDirectory
		if parts[0] == "wal-complete" {
			directory = walDirectory
		}
		f, err := physicalArchiveMemberFile(filepath.Join(directory, parts[1]), e.Bytes)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.CopyN(io.MultiWriter(tw, h), physicalContextReader{ctx, f}, e.Bytes)
		f.Close()
		if err != nil || n != e.Bytes || hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
			return fmt.Errorf("physical archive input differs from authenticated census")
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zipped.Close()
}

type physicalBoundedReader struct {
	reader io.Reader
	ctx    context.Context
	limit  int64
	size   int64
}

func (r *physicalBoundedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > r.limit-r.size+1 {
		p = p[:r.limit-r.size+1]
	}
	n, err := r.reader.Read(p)
	if int64(n) > r.limit-r.size {
		return 0, fmt.Errorf("uncompressed physical archive exceeds signed bound")
	}
	r.size += int64(n)
	return n, err
}

// Input compressed bytes are hash-checked before this parser. It accepts the
// exact canonical USTAR stream we publish, including a complete directory census
// and exactly one gzip member, then verifies the gzip trailer/CRC and both bounds.
func readPhysicalArchive(ctx context.Context, in *os.File, source PhysicalArchiveSource, destination string) error {
	if err := source.Validate(); err != nil {
		return err
	}
	if _, err := in.Seek(0, 0); err != nil {
		return err
	}
	compressed := bufio.NewReader(physicalContextReader{ctx, io.LimitReader(in, source.ArchiveBytes+1)})
	zipped, err := gzip.NewReader(compressed)
	if err != nil {
		return fmt.Errorf("physical archive gzip header is invalid")
	}
	defer zipped.Close()
	zipped.Multistream(false)
	bounded := &physicalBoundedReader{reader: zipped, ctx: ctx, limit: source.TarBytes}
	reader := tar.NewReader(bounded)
	var root *os.Root
	if destination != "" {
		root, err = os.OpenRoot(destination)
		if err != nil {
			return err
		}
		defer root.Close()
	}
	for _, e := range source.Inventory.Entries {
		h, err := reader.Next()
		expected := physicalHeader(e)
		if err != nil || h.Name != expected.Name || h.Size != expected.Size || h.Typeflag != expected.Typeflag || h.Mode != expected.Mode || h.Uid != 0 || h.Gid != 0 || h.Linkname != "" || len(h.PAXRecords) != 0 || h.Format != tar.FormatUSTAR || h.ModTime.Unix() != 0 {
			return fmt.Errorf("physical archive missing/duplicate/unlisted/unsafe member")
		}
		if e.Kind == "directory" {
			if root != nil {
				if err := root.Mkdir(e.Path, 0700); err != nil {
					return err
				}
			}
			continue
		}
		hash := sha256.New()
		var f *os.File
		var out io.Writer = hash
		if root != nil {
			f, err = root.OpenFile(e.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
			if err != nil {
				return err
			}
			out = io.MultiWriter(f, hash)
		}
		n, err := io.CopyN(out, reader, e.Bytes)
		if f != nil {
			if err == nil {
				err = f.Sync()
			}
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
		}
		if err != nil || n != e.Bytes || hex.EncodeToString(hash.Sum(nil)) != e.SHA256 {
			return fmt.Errorf("physical archive member content differs from signed census")
		}
	}
	if _, err = reader.Next(); err != io.EOF {
		return fmt.Errorf("physical archive extra/truncated member or terminator")
	}
	var extra [1]byte
	if n, err := bounded.Read(extra[:]); n != 0 || err != io.EOF || bounded.size != source.TarBytes {
		return fmt.Errorf("physical archive gzip/trailer/uncompressed length differs")
	}
	if _, err := compressed.ReadByte(); err != io.EOF {
		return fmt.Errorf("physical archive trailing bytes or extra gzip member")
	}
	return nil
}

func physicalCompressedHashMatches(h *archiveHasher, expected string, size int64) error {
	if h.size != size || hex.EncodeToString(h.sum.Sum(nil)) != expected || h.prefixSize < 2 || h.prefix[0] != 0x1f || h.prefix[1] != 0x8b {
		return fmt.Errorf("physical archive compressed plaintext hash/size differs")
	}
	return nil
}

func ProtectPhysicalArchive(ctx context.Context, baseDirectory, walDirectory string, verified VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions) (PhysicalArchiveSource, error) {
	return protectPhysicalArchive(ctx, baseDirectory, walDirectory, verified, key, options, runGPG)
}

func protectPhysicalArchive(ctx context.Context, baseDirectory, walDirectory string, verified VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions, run storageRunner) (PhysicalArchiveSource, error) {
	var s PhysicalArchiveSource
	base, err := verified.Authenticated()
	if err != nil {
		return s, err
	}
	if err = key.authenticated(); err != nil {
		return s, err
	}
	if strings.TrimSpace(options.Reason) == "" || len(options.Reason) > 4000 {
		return s, fmt.Errorf("physical archive publication reason required")
	}
	if err = CheckPhysicalBase(ctx, baseDirectory, options.PGBin, verified); err != nil {
		return s, err
	}
	wal, err := CapturePhysicalWAL(ctx, walDirectory, options.PGBin, verified, options.EndLSN)
	if err != nil {
		return s, err
	}
	inventory := physicalArchiveInventory(base, wal)
	if err = inventory.Validate(); err != nil {
		return s, err
	}
	if err = reservePhysicalArchiveDirectory(options.Directory, base.Origin.Directory, baseDirectory, walDirectory); err != nil {
		return s, err
	}
	plainPath := filepath.Join(options.Directory, ".physical.tar.gz.partial")
	plain, err := os.OpenFile(plainPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return s, err
	}
	defer plain.Close()
	if err = writePhysicalArchive(ctx, baseDirectory, walDirectory, inventory, &boundedFileWriter{file: plain, limit: MaxArchiveBytes}); err != nil {
		return s, err
	}
	if err = plain.Sync(); err != nil {
		return s, err
	}
	if _, err = plain.Seek(0, 0); err != nil {
		return s, err
	}
	s.ArchiveSHA256, s.ArchiveBytes, err = physicalHashFile(ctx, plain, MaxArchiveBytes)
	if err != nil {
		return s, err
	}
	if _, err = plain.Seek(0, 0); err != nil {
		return s, err
	}
	cipherPath := filepath.Join(options.Directory, "physical.tar.gz.gpg")
	cipher, err := os.OpenFile(cipherPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return s, err
	}
	defer cipher.Close()
	if err = run(ctx, options.GPGBin, false, plain, &boundedFileWriter{file: cipher, limit: MaxCipherBytes}, key); err != nil {
		return s, err
	}
	if err = cipher.Sync(); err != nil {
		return s, err
	}
	s.CiphertextSHA256, s.CiphertextBytes, err = ciphertextDigest(ctx, cipher)
	if err != nil {
		return s, err
	}
	if _, err = cipher.Seek(0, 0); err != nil {
		return s, err
	}
	roundTrip := newArchiveHasher(s.ArchiveBytes, nil)
	if err = run(ctx, options.GPGBin, true, cipher, roundTrip, key); err != nil {
		return s, err
	}
	if err = physicalCompressedHashMatches(roundTrip, s.ArchiveSHA256, s.ArchiveBytes); err != nil {
		return s, err
	}
	s.SchemaVersion, s.Kind = 1, "noc.physical-archive-source"
	s.ID, err = artifactID()
	if err != nil {
		return s, err
	}
	s.BaseManifestSHA256, s.Base, s.WAL, s.Inventory = verified.SHA256, base, wal, inventory
	inventoryRaw, err := evidence.Canonical(inventory)
	if err != nil {
		return s, err
	}
	s.InventorySHA256, s.Format = evidence.Hash(inventoryRaw), PhysicalArchiveFormat
	s.TarBytes, err = physicalTarBytes(inventory)
	if err != nil {
		return s, err
	}
	s.Encryption, s.StorageKeyID, s.ProtectedAt = StorageEncryption, key.ID(), time.Now().UTC().Format(time.RFC3339Nano)
	s.ProtectedBy, s.Reason, s.RoundTripVerified = "uid:"+strconv.Itoa(os.Geteuid()), options.Reason, true
	if err = readPhysicalArchive(ctx, plain, s, ""); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = CheckPhysicalBase(ctx, baseDirectory, options.PGBin, verified); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = CheckPhysicalWALSource(ctx, walDirectory, options.PGBin, verified, wal); err != nil {
		return PhysicalArchiveSource{}, err
	}
	finalCipherHash, finalCipherBytes, err := ciphertextDigest(ctx, cipher)
	if err != nil || finalCipherHash != s.CiphertextSHA256 || finalCipherBytes != s.CiphertextBytes {
		return PhysicalArchiveSource{}, fmt.Errorf("physical ciphertext changed during publication")
	}
	baseRaw, err := verified.AuthenticatedManifest()
	if err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = evidence.Write(filepath.Join(options.Directory, "base-manifest.json"), baseRaw); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = evidence.Write(filepath.Join(options.Directory, "archive-inventory.json"), inventoryRaw); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = plain.Close(); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = cipher.Close(); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = os.Remove(plainPath); err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = syncDirectory(options.Directory); err != nil {
		return PhysicalArchiveSource{}, err
	}
	s.ProtectedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err = s.Validate(); err != nil {
		return PhysicalArchiveSource{}, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return PhysicalArchiveSource{}, err
	}
	if err = writePhysicalCompletion(filepath.Join(options.Directory, "archive-source.json"), raw); err != nil {
		return PhysicalArchiveSource{}, err
	}
	return s, nil
}

func bindPhysicalArchive(s PhysicalArchiveSource, verified VerifiedPhysicalBase, key StorageKey) error {
	base, err := verified.Authenticated()
	if err != nil {
		return err
	}
	if err = s.Validate(); err != nil {
		return err
	}
	if err = key.authenticated(); err != nil {
		return err
	}
	x, e1 := evidence.Canonical(base)
	y, e2 := evidence.Canonical(s.Base)
	if e1 != nil || e2 != nil || string(x) != string(y) || s.BaseManifestSHA256 != verified.SHA256 || s.StorageKeyID != key.ID() {
		return fmt.Errorf("physical archive independent base/storage-key binding differs")
	}
	return nil
}

func inspectPhysicalArchive(ctx context.Context, directory string, source PhysicalArchiveSource, verified VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions, complete bool, archiveManifestHash string, run storageRunner) error {
	if complete && !digest.MatchString(archiveManifestHash) {
		return fmt.Errorf("authenticated archive manifest digest required for extraction receipt")
	}
	if err := bindPhysicalArchive(source, verified, key); err != nil {
		return err
	}
	inputDir, err := physicalDirectory(directory)
	if err != nil {
		return err
	}
	inputDir.Close()
	cipher, info, err := physicalFile(filepath.Join(directory, "physical.tar.gz.gpg"), MaxCipherBytes)
	if err != nil {
		return err
	}
	defer cipher.Close()
	h, n, err := ciphertextDigest(ctx, cipher)
	if err != nil || h != source.CiphertextSHA256 || n != source.CiphertextBytes || info.Size() != n {
		return fmt.Errorf("physical archive ciphertext differs from authenticated declaration")
	}
	baseRaw, err := verified.AuthenticatedManifest()
	if err != nil {
		return err
	}
	if _, err = physicalFileHash(ctx, filepath.Join(directory, "base-manifest.json"), evidence.Hash(baseRaw), evidence.MaxBytes); err != nil {
		return err
	}
	if _, err = physicalFileHash(ctx, filepath.Join(directory, "archive-inventory.json"), source.InventorySHA256, MaxPhysicalInventoryBytes); err != nil {
		return err
	}
	if err = reservePhysicalArchiveDirectory(options.Directory, source.Base.Origin.Directory, directory); err != nil {
		return err
	}
	plainPath := filepath.Join(options.Directory, ".physical.tar.gz.partial")
	plain, err := os.OpenFile(plainPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer plain.Close()
	if _, err = cipher.Seek(0, 0); err != nil {
		return err
	}
	recovered := newArchiveHasher(source.ArchiveBytes, plain)
	if err = run(ctx, options.GPGBin, true, cipher, recovered, key); err != nil {
		return err
	}
	if err = physicalCompressedHashMatches(recovered, source.ArchiveSHA256, source.ArchiveBytes); err != nil {
		return err
	}
	if err = plain.Sync(); err != nil {
		return err
	}
	if err = readPhysicalArchive(ctx, plain, source, options.Directory); err != nil {
		return err
	}
	if err = CheckPhysicalBase(ctx, filepath.Join(options.Directory, "base-backup"), options.PGBin, verified); err != nil {
		return err
	}
	if err = CheckPhysicalWALSource(ctx, filepath.Join(options.Directory, "wal-complete"), options.PGBin, verified, source.WAL); err != nil {
		return err
	}
	finalCipherHash, finalCipherBytes, err := ciphertextDigest(ctx, cipher)
	if err != nil || finalCipherHash != source.CiphertextSHA256 || finalCipherBytes != source.CiphertextBytes {
		return fmt.Errorf("physical ciphertext changed during extraction")
	}
	if _, err = physicalFileHash(ctx, filepath.Join(directory, "base-manifest.json"), evidence.Hash(baseRaw), evidence.MaxBytes); err != nil {
		return err
	}
	if _, err = physicalFileHash(ctx, filepath.Join(directory, "archive-inventory.json"), source.InventorySHA256, MaxPhysicalInventoryBytes); err != nil {
		return err
	}
	for i := len(source.Inventory.Entries) - 1; i >= 0; i-- {
		if e := source.Inventory.Entries[i]; e.Kind == "directory" {
			if err = syncDirectory(filepath.Join(options.Directory, e.Path)); err != nil {
				return err
			}
		}
	}
	if err = plain.Close(); err != nil {
		return err
	}
	if err = os.Remove(plainPath); err != nil {
		return err
	}
	if err = syncDirectory(options.Directory); err != nil {
		return err
	}
	if !complete {
		return nil // verification staging remains private; no completion receipt
	}
	if err = evidence.Write(filepath.Join(options.Directory, "base-manifest.json"), baseRaw); err != nil {
		return err
	}
	proof, err := json.MarshalIndent(map[string]any{"schema_version": 1, "kind": "noc.physical-extraction-source", "archive_id": source.ID, "archive_manifest_sha256": archiveManifestHash, "archive_sha256": source.ArchiveSHA256, "archive_bytes": source.ArchiveBytes, "wal_range": source.WAL.Range, "ciphertext_sha256": source.CiphertextSHA256, "base_manifest_sha256": verified.SHA256, "inventory_sha256": source.InventorySHA256, "checked_at": time.Now().UTC().Format(time.RFC3339Nano), "release_supported": false}, "", "  ")
	if err != nil {
		return err
	}
	return writePhysicalCompletion(filepath.Join(options.Directory, "extraction-source.json"), proof)
}

func CheckPhysicalArchiveSource(ctx context.Context, directory string, source PhysicalArchiveSource, base VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions) error {
	return inspectPhysicalArchive(ctx, directory, source, base, key, options, false, "", runGPG)
}

func CheckPhysicalArchive(ctx context.Context, directory string, verified VerifiedPhysicalArchive, base VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions) error {
	s, err := verified.Authenticated()
	if err != nil {
		return err
	}
	return inspectPhysicalArchive(ctx, directory, s, base, key, options, false, "", runGPG)
}

func ExtractPhysicalArchive(ctx context.Context, directory string, verified VerifiedPhysicalArchive, base VerifiedPhysicalBase, key StorageKey, options PhysicalArchiveOptions) error {
	s, err := verified.Authenticated()
	if err != nil {
		return err
	}
	return inspectPhysicalArchive(ctx, directory, s, base, key, options, true, verified.SHA256, runGPG)
}
