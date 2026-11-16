package recovery

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

// This fixture exercises archive formats/cryptographic binding only. Its dummy
// PostgreSQL/WAL bytes never establish vendor verification or live qualification.
func physicalArchiveFixture(t *testing.T) (string, PhysicalArchiveSource, VerifiedPhysicalBase, []byte) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	baseDirectory, walDirectory := filepath.Join(dir, "base"), filepath.Join(dir, "wal")
	for _, name := range []string{baseDirectory, filepath.Join(baseDirectory, "global"), filepath.Join(baseDirectory, "empty"), walDirectory} {
		if err := os.Mkdir(name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{"PG_VERSION": []byte("17\n"), "backup_label": []byte("fixture only"), "backup_manifest": []byte("fixture manifest"), "global/pg_control": make([]byte, 8192), "empty-file": {}}
	for name, raw := range files {
		if err := os.WriteFile(filepath.Join(baseDirectory, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	base, wal, _ := physicalWALFixture()
	entries, err := physicalTreeInventory(context.Background(), baseDirectory, "base-backup")
	if err != nil {
		t.Fatal(err)
	}
	base.Inventory = PhysicalFileInventory{1, "noc.physical-base-inventory", entries, inventoryDataBytes(entries)}
	base.ManifestSHA256 = evidence.Hash(files["backup_manifest"])
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rawBase, err := SealPhysicalBase(base, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyPhysicalBase(rawBase, pub, evidence.Hash(rawBase), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		name := physicalWALSegmentName(1, 16+uint64(i), wal.SegmentBytes)
		if err := os.WriteFile(filepath.Join(walDirectory, name), make([]byte, wal.SegmentBytes), 0600); err != nil {
			t.Fatal(err)
		}
	}
	wal.Entries, err = physicalTreeInventory(context.Background(), walDirectory, "wal-complete")
	if err != nil {
		t.Fatal(err)
	}
	wal.BaseManifestSHA256, wal.CheckedAt = verified.SHA256, time.Now().UTC().Format(time.RFC3339Nano)
	inventory := physicalArchiveInventory(base, wal)
	var archive bytes.Buffer
	if err := writePhysicalArchive(context.Background(), baseDirectory, walDirectory, inventory, &archive); err != nil {
		t.Fatal(err)
	}
	inventoryRaw, err := evidence.Canonical(inventory)
	if err != nil {
		t.Fatal(err)
	}
	tarBytes, err := physicalTarBytes(inventory)
	if err != nil {
		t.Fatal(err)
	}
	storageKey, err := ParseStorageKey([]byte(strings.Repeat("a", 64)))
	if err != nil {
		t.Fatal(err)
	}
	s := PhysicalArchiveSource{SchemaVersion: 1, Kind: "noc.physical-archive-source", ID: "40000000-0000-4000-8000-000000000311", BaseManifestSHA256: verified.SHA256, Base: base, WAL: wal, Inventory: inventory, InventorySHA256: evidence.Hash(inventoryRaw), Format: PhysicalArchiveFormat, ArchiveSHA256: evidence.Hash(archive.Bytes()), ArchiveBytes: int64(archive.Len()), TarBytes: tarBytes, CiphertextSHA256: strings.Repeat("f", 64), CiphertextBytes: int64(archive.Len() + 200), Encryption: StorageEncryption, StorageKeyID: storageKey.ID(), ProtectedAt: time.Now().UTC().Format(time.RFC3339Nano), ProtectedBy: "unit format fixture", Reason: "No vendor/lab qualification", RoundTripVerified: true}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	return dir, s, verified, archive.Bytes()
}

func archiveInput(t *testing.T, dir string, raw []byte) *os.File {
	t.Helper()
	f, err := os.CreateTemp(dir, "archive-")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(raw); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestPhysicalArchiveExactCensusEmptyFilesAndDeterministicFormat(t *testing.T) {
	dir, s, _, raw := physicalArchiveFixture(t)
	stage := filepath.Join(dir, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := readPhysicalArchive(context.Background(), archiveInput(t, dir, raw), s, stage); err != nil {
		t.Fatal(err)
	}
	base, err := physicalTreeInventory(context.Background(), filepath.Join(stage, "base-backup"), "base-backup")
	if err != nil {
		t.Fatal(err)
	}
	wal, err := physicalTreeInventory(context.Background(), filepath.Join(stage, "wal-complete"), "wal-complete")
	if err != nil {
		t.Fatal(err)
	}
	entries := append(base, wal...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	if !physicalSameInventory(PhysicalFileInventory{1, "noc.physical-archive-inventory", entries, inventoryDataBytes(entries)}, s.Inventory) {
		t.Fatal("extracted inventory differs")
	}
	var second bytes.Buffer
	if err := writePhysicalArchive(context.Background(), filepath.Join(dir, "base"), filepath.Join(dir, "wal"), s.Inventory, &second); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, second.Bytes()) {
		t.Fatal("physical archive bytes are nondeterministic")
	}
	if err := readPhysicalArchive(context.Background(), archiveInput(t, dir, raw), s, stage); err == nil {
		t.Fatal("existing files overwritten")
	}
}

func maliciousArchive(t *testing.T, s PhysicalArchiveSource, original []byte, kind string) []byte {
	t.Helper()
	gr, err := gzip.NewReader(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gr)
	var output bytes.Buffer
	gz := gzip.NewWriter(&output)
	tw := tar.NewWriter(gz)
	for i, e := range s.Inventory.Entries {
		h, err := tr.Next()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if kind == "missing" && i == len(s.Inventory.Entries)-1 {
			continue
		}
		if i == 0 {
			switch kind {
			case "traversal":
				h.Name = "../escape/"
			case "absolute":
				h.Name = "/escape/"
			case "symlink":
				h.Typeflag = tar.TypeSymlink
				h.Linkname = "/escape"
			case "hardlink":
				h.Typeflag = tar.TypeLink
				h.Linkname = "base-backup/PG_VERSION"
			case "mode":
				h.Mode = 0777
			case "owner":
				h.Uid = 10
			case "timestamp":
				h.ModTime = time.Now()
			case "pax":
				h.Format = tar.FormatPAX
				h.PAXRecords = map[string]string{"comment": "unexpected"}
			}
		}
		if kind == "changed-content" && e.Bytes > 0 {
			body[0] ^= 1
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
		if kind == "duplicate" && i == 0 {
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
		}
	}
	if kind == "extra" {
		if err := tw.WriteHeader(physicalHeader(PhysicalFileEntry{Path: "wal-complete/unlisted", Kind: "file"})); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if kind == "uncompressed-trailing" {
		gz.Write([]byte("extra"))
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if kind == "compressed-trailing" {
		output.WriteString("extra")
	}
	if kind == "gzip-member" {
		next := gzip.NewWriter(&output)
		next.Close()
	}
	raw := output.Bytes()
	if kind == "truncated" {
		raw = raw[:len(raw)-5]
	}
	return raw
}

func TestPhysicalArchiveRejectsUnsafeCorruptAndAmbiguousStreams(t *testing.T) {
	dir, s, _, raw := physicalArchiveFixture(t)
	for _, kind := range []string{"traversal", "absolute", "symlink", "hardlink", "mode", "owner", "timestamp", "pax", "changed-content", "duplicate", "missing", "extra", "uncompressed-trailing", "compressed-trailing", "gzip-member", "truncated"} {
		t.Run(kind, func(t *testing.T) {
			bad := maliciousArchive(t, s, raw, kind)
			source := s
			source.ArchiveBytes = int64(len(bad))
			source.CiphertextBytes = source.ArchiveBytes + 200
			if err := readPhysicalArchive(context.Background(), archiveInput(t, dir, bad), source, ""); err == nil {
				t.Fatal("unsafe/ambiguous archive accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := readPhysicalArchive(ctx, archiveInput(t, dir, raw), s, ""); err == nil {
		t.Fatal("cancelled inspection continued")
	}
}

func TestPhysicalArchiveSignatureDomainsBindingsClocksAndWrapperTrust(t *testing.T) {
	_, s, base, _ := physicalArchiveFixture(t)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealPhysicalArchive(s, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPhysicalArchive(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("physical archive entered logical domain")
	}
	if _, err = VerifyStorage(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("physical archive entered logical encrypted domain")
	}
	if _, err = VerifyPhysicalBase(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("physical archive entered base domain")
	}
	if _, err = SealPhysicalArchive(s, key, time.Now().Add(-time.Hour)); err == nil {
		t.Fatal("future capture accepted")
	}
	forged := VerifiedPhysicalArchive{Payload: s, SHA256: v.SHA256}
	if err = ExtractPhysicalArchive(context.Background(), "invalid-directory", forged, base, StorageKey{}, PhysicalArchiveOptions{}); err == nil || strings.Contains(err.Error(), "directory") {
		t.Fatal("forged wrapper reached files", err)
	}
	v.Payload.Reason = "changed"
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("changed verified metadata accepted")
	}
	for name, mutate := range map[string]func(*PhysicalArchiveSource){
		"release":                func(s *PhysicalArchiveSource) { s.ReleaseSupported = true },
		"missing roundtrip":      func(s *PhysicalArchiveSource) { s.RoundTripVerified = false },
		"wrong tar bound":        func(s *PhysicalArchiveSource) { s.TarBytes-- },
		"unknown encryption":     func(s *PhysicalArchiveSource) { s.Encryption = "unknown" },
		"short cipher":           func(s *PhysicalArchiveSource) { s.CiphertextBytes = s.ArchiveBytes },
		"oversized cipher":       func(s *PhysicalArchiveSource) { s.CiphertextBytes = MaxCipherBytes + 1 },
		"oversized plaintext":    func(s *PhysicalArchiveSource) { s.ArchiveBytes = MaxArchiveBytes + 1 },
		"wrong inventory digest": func(s *PhysicalArchiveSource) { s.InventorySHA256 = strings.Repeat("e", 64) },
		"wrong WAL base":         func(s *PhysicalArchiveSource) { s.WAL.BaseManifestSHA256 = strings.Repeat("e", 64) },
		"preceding capture":      func(s *PhysicalArchiveSource) { s.ProtectedAt = s.Base.StartedAt },
	} {
		t.Run(name, func(t *testing.T) {
			copy := s
			mutate(&copy)
			if err := copy.Validate(); err == nil {
				t.Fatal("invalid archive accepted")
			}
		})
	}
}

func TestPhysicalArchiveLateDecryptFailureRetainsPrivateResidueWithoutReceipt(t *testing.T) {
	dir, s, base, plain := physicalArchiveFixture(t)
	key, err := ParseStorageKey([]byte(strings.Repeat("a", 64)))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(dir, "bundle")
	if err := os.Mkdir(bundle, 0700); err != nil {
		t.Fatal(err)
	}
	rawBase, err := base.AuthenticatedManifest()
	if err != nil {
		t.Fatal(err)
	}
	inv, err := evidence.Canonical(s.Inventory)
	if err != nil {
		t.Fatal(err)
	}
	input := archiveInput(t, dir, plain)
	var cipher bytes.Buffer
	input.Seek(0, 0)
	if err := fakeStorage(context.Background(), "", false, input, &cipher, key); err != nil {
		t.Fatal(err)
	}
	s.CiphertextSHA256, s.CiphertextBytes = evidence.Hash(cipher.Bytes()), int64(cipher.Len())
	for name, raw := range map[string][]byte{"physical.tar.gz.gpg": cipher.Bytes(), "base-manifest.json": rawBase, "archive-inventory.json": inv} {
		if err := evidence.Write(filepath.Join(bundle, name), raw); err != nil {
			t.Fatal(err)
		}
	}
	stage := filepath.Join(dir, "stage")
	late := func(ctx context.Context, bin string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
		if err := fakeStorage(ctx, bin, decrypt, in, out, key); err != nil {
			return err
		}
		return fmt.Errorf("fixture late integrity failure")
	}
	if err := inspectPhysicalArchive(context.Background(), bundle, s, base, key, PhysicalArchiveOptions{Directory: stage}, true, strings.Repeat("b", 64), late); err == nil {
		t.Fatal("late failure reported success")
	}
	if _, err := os.Stat(filepath.Join(stage, ".physical.tar.gz.partial")); err != nil {
		t.Fatal("failure residue discarded", err)
	}
	if _, err := os.Stat(filepath.Join(stage, "extraction-source.json")); !os.IsNotExist(err) {
		t.Fatal("failed extraction published receipt")
	}
	if _, err := os.Stat(filepath.Join(stage, "base-backup")); !os.IsNotExist(err) {
		t.Fatal("late failure extracted files before decryption integrity")
	}
	if err := reservePhysicalArchiveDirectory(stage); err == nil {
		t.Fatal("private failure destination reused")
	}
	if hash := evidence.Hash(cipher.Bytes()); hash != s.CiphertextSHA256 {
		t.Fatal("original cipher changed")
	}
}

func TestPhysicalArchiveCompletionAmbiguityPreservesExistingBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "completion.json")
	original := []byte("existing unknown owner state")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writePhysicalCompletion(path, []byte("replacement")); err == nil || !strings.Contains(err.Error(), "outcome ambiguous") {
		t.Fatal("completion conflict concealed or reported success", err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, actual) {
		t.Fatal("existing completion bytes altered", err)
	}
}
