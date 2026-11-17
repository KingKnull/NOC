// Package recovery binds local backup and installation evidence to separately
// provisioned signing trust. A valid artifact never authorizes runtime release.
package recovery

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"regexp"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

const MaxWorkspaces = 1000
const MaxTables = 256
const MaxRows int64 = 10000000
const MaxDataBytes int64 = 256 << 30
const MaxArchiveBytes int64 = 1 << 40
const MaxCheckpointBytes = 64 << 20

var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var tableName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var clusterID = regexp.MustCompile(`^[0-9]{1,20}$`)
var lsn = regexp.MustCompile(`^[0-9A-F]+/[0-9A-F]+$`)

type TableProof struct {
	Name   string `json:"name"`
	Rows   int64  `json:"rows"`
	SHA256 string `json:"sha256"`
}
type DatabaseProof struct {
	SchemaSHA256 string       `json:"schema_sha256"`
	Tables       []TableProof `json:"tables"`
}
type WorkspaceProof struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	State          string `json:"state"`
	Version        int64  `json:"version"`
	ArchivedAt     string `json:"archived_at"`
	RetentionUntil string `json:"retention_until"`
}
type BackupSource struct {
	SchemaVersion     int              `json:"schema_version"`
	Kind              string           `json:"kind"`
	ID                string           `json:"id"`
	InstallationID    string           `json:"installation_id"`
	DatabaseSchema    int              `json:"database_schema"`
	Database          string           `json:"database"`
	ClusterID         string           `json:"cluster_id"`
	PostgreSQLVersion int              `json:"postgresql_version"`
	WALAtSnapshot     string           `json:"wal_at_snapshot"`
	StartedAt         string           `json:"started_at"`
	CompletedAt       string           `json:"completed_at"`
	CapturedBy        string           `json:"captured_by"`
	ArchiveSHA256     string           `json:"archive_sha256"`
	ArchiveSize       int64            `json:"archive_size"`
	Workspaces        []WorkspaceProof `json:"workspaces"`
	Data              DatabaseProof    `json:"data"`
}

func validWorkspace(w WorkspaceProof) bool {
	return evidence.UUID.MatchString(w.ID) && strings.TrimSpace(w.Name) != "" && len(w.Name) <= 256 && w.Version > 0 && (w.State == "active" || w.State == "suspended" || w.State == "archived") && (w.ArchivedAt == "" || validClock(w.ArchivedAt)) && (w.RetentionUntil == "" || validClock(w.RetentionUntil)) && (w.State != "archived" || (validClock(w.ArchivedAt) && validClock(w.RetentionUntil)))
}
func validClock(s string) bool { _, err := time.Parse(time.RFC3339Nano, s); return err == nil }
func (p DatabaseProof) Validate() error {
	if !digest.MatchString(p.SchemaSHA256) || len(p.Tables) < 1 || len(p.Tables) > MaxTables {
		return fmt.Errorf("invalid complete database fingerprint")
	}
	var total int64
	previous := ""
	for _, t := range p.Tables {
		if !tableName.MatchString(t.Name) || t.Name <= previous || t.Rows < 0 || t.Rows > MaxRows || !digest.MatchString(t.SHA256) {
			return fmt.Errorf("invalid/duplicate/unsorted table fingerprint")
		}
		previous = t.Name
		total += t.Rows
		if total > MaxRows {
			return fmt.Errorf("complete table fingerprint row budget exceeded")
		}
	}
	return nil
}
func (s BackupSource) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.logical-backup-source" || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.InstallationID) || s.DatabaseSchema != dbschema.Current || strings.TrimSpace(s.Database) == "" || len(s.Database) > 63 || !clusterID.MatchString(s.ClusterID) || s.PostgreSQLVersion < 170000 || s.PostgreSQLVersion >= 180000 || !lsn.MatchString(s.WALAtSnapshot) || !validClock(s.StartedAt) || !validClock(s.CompletedAt) || strings.TrimSpace(s.CapturedBy) == "" || len(s.CapturedBy) > 256 || !digest.MatchString(s.ArchiveSHA256) || s.ArchiveSize < 5 || s.ArchiveSize > MaxArchiveBytes || len(s.Workspaces) < 1 || len(s.Workspaces) > MaxWorkspaces {
		return fmt.Errorf("invalid logical backup source")
	}
	start, _ := time.Parse(time.RFC3339Nano, s.StartedAt)
	end, _ := time.Parse(time.RFC3339Nano, s.CompletedAt)
	if end.Before(start) {
		return fmt.Errorf("backup completion precedes snapshot")
	}
	previous := ""
	for _, w := range s.Workspaces {
		if !validWorkspace(w) || w.ID <= previous {
			return fmt.Errorf("invalid/duplicate/unsorted backup workspace census")
		}
		previous = w.ID
	}
	return s.Data.Validate()
}

type IndexEntry struct {
	WorkspaceID      string `json:"workspace_id"`
	CheckpointSHA256 string `json:"checkpoint_sha256"`
}
type CheckpointIndex struct {
	SchemaVersion int          `json:"schema_version"`
	Workspaces    []IndexEntry `json:"workspaces"`
}

func (i CheckpointIndex) Validate() error {
	if i.SchemaVersion != 1 || len(i.Workspaces) < 1 || len(i.Workspaces) > MaxWorkspaces {
		return fmt.Errorf("complete checkpoint index required")
	}
	seen := map[string]bool{}
	for _, w := range i.Workspaces {
		if !evidence.UUID.MatchString(w.WorkspaceID) || !digest.MatchString(w.CheckpointSHA256) || seen[w.WorkspaceID] {
			return fmt.Errorf("invalid/duplicate checkpoint index entry")
		}
		seen[w.WorkspaceID] = true
	}
	return nil
}

type CurrentWorkspace struct {
	WorkspaceProof
	CheckpointSHA256 string `json:"checkpoint_sha256"`
	PayloadSHA256    string `json:"payload_sha256"`
	CaptureID        string `json:"capture_id"`
	CapturedAt       string `json:"captured_at"`
	CheckpointKeyID  string `json:"checkpoint_key_id"`
	SourceCursor     int64  `json:"source_cursor"`
}
type InstallationSource struct {
	SchemaVersion  int                `json:"schema_version"`
	Kind           string             `json:"kind"`
	ID             string             `json:"id"`
	InstallationID string             `json:"installation_id"`
	DatabaseSchema int                `json:"database_schema"`
	CapturedAt     string             `json:"captured_at"`
	CapturedBy     string             `json:"captured_by"`
	Reason         string             `json:"reason"`
	Workspaces     []CurrentWorkspace `json:"workspaces"`
}

func (s InstallationSource) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.installation-recovery-source" || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.InstallationID) || s.DatabaseSchema != dbschema.Current || !validClock(s.CapturedAt) || strings.TrimSpace(s.CapturedBy) == "" || len(s.CapturedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 || len(s.Workspaces) < 1 || len(s.Workspaces) > MaxWorkspaces {
		return fmt.Errorf("invalid complete installation source")
	}
	previous := ""
	capture, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	for _, w := range s.Workspaces {
		at, err := time.Parse(time.RFC3339Nano, w.CapturedAt)
		if !validWorkspace(w.WorkspaceProof) || w.ID <= previous || !digest.MatchString(w.CheckpointSHA256) || !digest.MatchString(w.PayloadSHA256) || !digest.MatchString(w.CheckpointKeyID) || !evidence.UUID.MatchString(w.CaptureID) || w.SourceCursor < 0 || err != nil || at.After(capture.Add(5*time.Minute)) {
			return fmt.Errorf("invalid/duplicate/unsorted installation workspace proof")
		}
		previous = w.ID
	}
	return nil
}

type envelope struct {
	SchemaVersion int             `json:"schema_version"`
	Kind          string          `json:"kind"`
	KeyID         string          `json:"key_id"`
	SignedAt      string          `json:"signed_at"`
	PayloadSHA256 string          `json:"payload_sha256"`
	Payload       json.RawMessage `json:"payload"`
	Signature     string          `json:"signature"`
}

func signingMessage(e envelope) []byte {
	return []byte("noc/recovery-proof/v1\n" + e.Kind + "\n" + e.KeyID + "\n" + e.SignedAt + "\n" + e.PayloadSHA256)
}
func seal(kind string, p any, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("Ed25519 private key required")
	}
	raw, err := evidence.Canonical(p)
	if err != nil {
		return nil, err
	}
	e := envelope{SchemaVersion: 1, Kind: kind, KeyID: evidence.Hash(key.Public().(ed25519.PublicKey)), SignedAt: now.UTC().Format(time.RFC3339Nano), PayloadSHA256: evidence.Hash(raw), Payload: raw}
	e.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, signingMessage(e)))
	return json.Marshal(e)
}
func verify(kind string, raw []byte, key ed25519.PublicKey, expected string, now time.Time, p any) error {
	if len(key) != ed25519.PublicKeySize || !digest.MatchString(expected) || evidence.Hash(raw) != expected {
		return fmt.Errorf("independently expected recovery artifact digest/key required")
	}
	var e envelope
	if err := evidence.Strict(raw, &e); err != nil {
		return err
	}
	if e.SchemaVersion != 1 || e.Kind != kind || e.KeyID != evidence.Hash(key) {
		return fmt.Errorf("recovery artifact kind/key mismatch")
	}
	sig, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil || !ed25519.Verify(key, signingMessage(e), sig) {
		return fmt.Errorf("recovery artifact signature mismatch")
	}
	if err = evidence.Strict(e.Payload, p); err != nil {
		return err
	}
	canonical, err := evidence.Canonical(p)
	if err != nil || evidence.Hash(canonical) != e.PayloadSHA256 {
		return fmt.Errorf("recovery artifact payload hash differs")
	}
	at, err := time.Parse(time.RFC3339Nano, e.SignedAt)
	if err != nil || at.After(now.Add(5*time.Minute)) {
		return fmt.Errorf("invalid recovery signing clock")
	}
	var captured string
	switch source := p.(type) {
	case *BackupSource:
		captured = source.CompletedAt
	case *InstallationSource:
		captured = source.CapturedAt
	case *StorageSource:
		captured = source.ProtectedAt
	case *RestoreCheck:
		captured = source.CheckedAt
	case *ReviewSource:
		captured = source.CapturedAt
	case *PhysicalReviewSource:
		captured = source.CapturedAt
	case *PreservationSource:
		captured = source.Backup.CompletedAt
	case *PreservationInspection:
		captured = source.Inspection.CheckedAt
	case *PhysicalReferenceSource:
		captured = source.CheckedAt
	case *PhysicalInspectionSource:
		captured = source.CheckedAt
	case *PhysicalBaseSource:
		captured = source.CompletedAt
	case *PhysicalArchiveSource:
		captured = source.ProtectedAt
	default:
		return fmt.Errorf("unsupported recovery source")
	}
	sourceAt, err := time.Parse(time.RFC3339Nano, captured)
	if err != nil || sourceAt.After(at.Add(5*time.Minute)) {
		return fmt.Errorf("recovery source clock is ahead of signature")
	}
	return nil
}

type VerifiedBackup struct {
	Payload BackupSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}
type VerifiedInstallation struct {
	Payload InstallationSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealBackup(s BackupSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	end, _ := time.Parse(time.RFC3339Nano, s.CompletedAt)
	if end.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("backup source clock is ahead of signer")
	}
	return seal("noc.logical-backup-manifest", s, key, now)
}
func VerifyBackup(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedBackup, error) {
	var s BackupSource
	if err := verify("noc.logical-backup-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedBackup{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedBackup{}, err
	}
	end, _ := time.Parse(time.RFC3339Nano, s.CompletedAt)
	if end.After(now.Add(5 * time.Minute)) {
		return VerifiedBackup{}, fmt.Errorf("invalid backup source clock")
	}
	return VerifiedBackup{s, expected, append([]byte{}, raw...), append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedBackup) Authenticated() (BackupSource, error) {
	bound, err := VerifyBackup(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return BackupSource{}, err
	}
	a, _ := evidence.Canonical(v.Payload)
	b, _ := evidence.Canonical(bound.Payload)
	if string(a) != string(b) {
		return BackupSource{}, fmt.Errorf("verified backup metadata changed")
	}
	return bound.Payload, nil
}
func SealInstallation(s InstallationSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("installation source clock is ahead of signer")
	}
	return seal("noc.installation-recovery-manifest", s, key, now)
}
func VerifyInstallation(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedInstallation, error) {
	var s InstallationSource
	if err := verify("noc.installation-recovery-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedInstallation{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedInstallation{}, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return VerifiedInstallation{}, fmt.Errorf("invalid installation source clock")
	}
	return VerifiedInstallation{s, expected, append([]byte{}, raw...), append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedInstallation) Authenticated() (InstallationSource, error) {
	bound, err := VerifyInstallation(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return InstallationSource{}, err
	}
	a, _ := evidence.Canonical(v.Payload)
	b, _ := evidence.Canonical(bound.Payload)
	if string(a) != string(b) {
		return InstallationSource{}, fmt.Errorf("verified installation metadata changed")
	}
	return bound.Payload, nil
}
