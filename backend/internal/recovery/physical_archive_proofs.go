package recovery

import (
	"crypto/ed25519"
	"fmt"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

const PhysicalArchiveFormat = "postgresql17-physical-ustar-gzip-v1"

type PhysicalArchiveSource struct {
	SchemaVersion      int                   `json:"schema_version"`
	Kind               string                `json:"kind"`
	ID                 string                `json:"id"`
	BaseManifestSHA256 string                `json:"base_manifest_sha256"`
	Base               PhysicalBaseSource    `json:"base"`
	WAL                PhysicalWALSource     `json:"wal"`
	Inventory          PhysicalFileInventory `json:"inventory"`
	InventorySHA256    string                `json:"inventory_sha256"`
	Format             string                `json:"format"`
	ArchiveSHA256      string                `json:"archive_sha256"`
	ArchiveBytes       int64                 `json:"archive_bytes"`
	TarBytes           int64                 `json:"tar_bytes"`
	CiphertextSHA256   string                `json:"ciphertext_sha256"`
	CiphertextBytes    int64                 `json:"ciphertext_bytes"`
	Encryption         string                `json:"encryption"`
	StorageKeyID       string                `json:"storage_key_id"`
	ProtectedAt        string                `json:"protected_at"`
	ProtectedBy        string                `json:"protected_by"`
	Reason             string                `json:"reason"`
	RoundTripVerified  bool                  `json:"round_trip_verified"`
	ReleaseSupported   bool                  `json:"release_supported"`
}

func physicalArchiveInventory(base PhysicalBaseSource, wal PhysicalWALSource) PhysicalFileInventory {
	entries := append([]PhysicalFileEntry{}, base.Inventory.Entries...)
	entries = append(entries, wal.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return PhysicalFileInventory{SchemaVersion: 1, Kind: "noc.physical-archive-inventory", Entries: entries, DataBytes: inventoryDataBytes(entries)}
}

func physicalTarBytes(inventory PhysicalFileInventory) (int64, error) {
	var n int64 = 1024 // exactly two terminal USTAR blocks
	for _, e := range inventory.Entries {
		if n > MaxArchiveBytes-512 {
			return 0, fmt.Errorf("physical tar byte bound exceeded")
		}
		blocks := (e.Bytes + 511) / 512
		if blocks > (MaxArchiveBytes-n-512)/512 {
			return 0, fmt.Errorf("physical tar byte bound exceeded")
		}
		n += 512 + blocks*512
	}
	return n, nil
}

func (s PhysicalArchiveSource) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.physical-archive-source" || !evidence.UUID.MatchString(s.ID) || !digest.MatchString(s.BaseManifestSHA256) || s.Format != PhysicalArchiveFormat || !digest.MatchString(s.ArchiveSHA256) || s.ArchiveBytes < 20 || s.ArchiveBytes > MaxArchiveBytes || !digest.MatchString(s.CiphertextSHA256) || s.CiphertextBytes <= s.ArchiveBytes || s.CiphertextBytes > MaxCipherBytes || s.Encryption != StorageEncryption || !digest.MatchString(s.StorageKeyID) || !validClock(s.ProtectedAt) || strings.TrimSpace(s.ProtectedBy) == "" || len(s.ProtectedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 || !s.RoundTripVerified || s.ReleaseSupported {
		return fmt.Errorf("complete encrypted physical archive source required")
	}
	if err := s.Base.Validate(); err != nil {
		return err
	}
	if err := s.WAL.validate(s.Base, s.BaseManifestSHA256); err != nil {
		return err
	}
	if err := s.Inventory.Validate(); err != nil || s.Inventory.Kind != "noc.physical-archive-inventory" || !physicalSameInventory(s.Inventory, physicalArchiveInventory(s.Base, s.WAL)) {
		return fmt.Errorf("exact physical archive/base/WAL inventory required")
	}
	raw, err := evidence.Canonical(s.Inventory)
	if err != nil || evidence.Hash(raw) != s.InventorySHA256 {
		return fmt.Errorf("physical archive inventory digest differs")
	}
	tarBytes, err := physicalTarBytes(s.Inventory)
	if err != nil || tarBytes != s.TarBytes {
		return fmt.Errorf("exact bounded uncompressed physical tar bytes required")
	}
	at, _ := time.Parse(time.RFC3339Nano, s.ProtectedAt)
	baseAt, _ := time.Parse(time.RFC3339Nano, s.Base.CompletedAt)
	walAt, _ := time.Parse(time.RFC3339Nano, s.WAL.CheckedAt)
	if baseAt.After(at) || walAt.Before(baseAt) || walAt.After(at) {
		return fmt.Errorf("physical archive precedes base/WAL verification")
	}
	encoded, err := evidence.Canonical(s)
	if err != nil || len(encoded) > evidence.MaxBytes-4096 {
		return fmt.Errorf("physical archive metadata bound exceeded")
	}
	return nil
}

type VerifiedPhysicalArchive struct {
	Payload PhysicalArchiveSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealPhysicalArchive(s PhysicalArchiveSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.ProtectedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("physical archive clock is ahead of signer")
	}
	return seal("noc.physical-archive-manifest", s, key, now)
}

func VerifyPhysicalArchive(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedPhysicalArchive, error) {
	var s PhysicalArchiveSource
	if err := verify("noc.physical-archive-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPhysicalArchive{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedPhysicalArchive{}, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.ProtectedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return VerifiedPhysicalArchive{}, fmt.Errorf("physical archive completion is ahead of verifier")
	}
	return VerifiedPhysicalArchive{s, expected, append([]byte{}, raw...), append(ed25519.PublicKey{}, key...)}, nil
}

func (v VerifiedPhysicalArchive) Authenticated() (PhysicalArchiveSource, error) {
	checked, err := VerifyPhysicalArchive(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return PhysicalArchiveSource{}, err
	}
	x, e1 := evidence.Canonical(v.Payload)
	y, e2 := evidence.Canonical(checked.Payload)
	if e1 != nil || e2 != nil || string(x) != string(y) {
		return PhysicalArchiveSource{}, fmt.Errorf("verified physical archive metadata changed")
	}
	return checked.Payload, nil
}

func (v VerifiedPhysicalBase) AuthenticatedManifest() ([]byte, error) {
	if _, err := v.Authenticated(); err != nil {
		return nil, err
	}
	return append([]byte{}, v.raw...), nil
}
