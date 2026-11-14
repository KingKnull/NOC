package recovery

import (
	"crypto/ed25519"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

const MaxCipherBytes int64 = MaxArchiveBytes + (MaxArchiveBytes >> 8) + (1 << 20)
const StorageEncryption = "openpgp-symmetric-aes256-mdc"

// StorageSource binds standard-tool encryption to an already signed logical
// snapshot. Signing is independent of storage-key provisioning and custody.
type StorageSource struct {
	SchemaVersion        int    `json:"schema_version"`
	Kind                 string `json:"kind"`
	ID                   string `json:"id"`
	InstallationID       string `json:"installation_id"`
	DatabaseSchema       int    `json:"database_schema"`
	BackupID             string `json:"backup_id"`
	BackupManifestSHA256 string `json:"backup_manifest_sha256"`
	ArchiveSHA256        string `json:"archive_sha256"`
	ArchiveSize          int64  `json:"archive_size"`
	CiphertextSHA256     string `json:"ciphertext_sha256"`
	CiphertextSize       int64  `json:"ciphertext_size"`
	Encryption           string `json:"encryption"`
	StorageKeyID         string `json:"storage_key_id"`
	ProtectedAt          string `json:"protected_at"`
	ProtectedBy          string `json:"protected_by"`
	Reason               string `json:"reason"`
}

func (s StorageSource) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.encrypted-backup-source" || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.InstallationID) || s.DatabaseSchema != dbschema.Current || !evidence.UUID.MatchString(s.BackupID) || !digest.MatchString(s.BackupManifestSHA256) || !digest.MatchString(s.ArchiveSHA256) || s.ArchiveSize < 5 || s.ArchiveSize > MaxArchiveBytes || !digest.MatchString(s.CiphertextSHA256) || s.CiphertextSize <= s.ArchiveSize || s.CiphertextSize > MaxCipherBytes || s.Encryption != StorageEncryption || !digest.MatchString(s.StorageKeyID) || !validClock(s.ProtectedAt) || strings.TrimSpace(s.ProtectedBy) == "" || len(s.ProtectedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 {
		return fmt.Errorf("invalid encrypted backup storage source")
	}
	return nil
}

type VerifiedStorage struct {
	Payload StorageSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealStorage(s StorageSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.ProtectedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("storage source clock is ahead of signer")
	}
	return seal("noc.encrypted-backup-manifest", s, key, now)
}

func VerifyStorage(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedStorage, error) {
	var source StorageSource
	if err := verify("noc.encrypted-backup-manifest", raw, key, expected, now, &source); err != nil {
		return VerifiedStorage{}, err
	}
	if err := source.Validate(); err != nil {
		return VerifiedStorage{}, err
	}
	at, _ := time.Parse(time.RFC3339Nano, source.ProtectedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return VerifiedStorage{}, fmt.Errorf("invalid storage source clock")
	}
	return VerifiedStorage{Payload: source, SHA256: expected, raw: append([]byte{}, raw...), key: append(ed25519.PublicKey{}, key...)}, nil
}

func (v VerifiedStorage) Authenticated() (StorageSource, error) {
	bound, err := VerifyStorage(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return StorageSource{}, err
	}
	a, e1 := evidence.Canonical(v.Payload)
	b, e2 := evidence.Canonical(bound.Payload)
	if e1 != nil || e2 != nil || string(a) != string(b) {
		return StorageSource{}, fmt.Errorf("verified storage metadata changed")
	}
	return bound.Payload, nil
}

// AuthenticatedManifest exports a private copy of the original signed bytes.
func (v VerifiedBackup) AuthenticatedManifest() ([]byte, error) {
	if _, err := v.Authenticated(); err != nil {
		return nil, err
	}
	return append([]byte{}, v.raw...), nil
}
