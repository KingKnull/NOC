package recovery

import (
	"crypto/ed25519"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

func (s RestoreCheck) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.logical-restore-check" || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.BackupID) || !digest.MatchString(s.BackupSHA256) || !evidence.UUID.MatchString(s.InstallationID) || s.DatabaseSchema != dbschema.Current || strings.TrimSpace(s.TargetDatabase) == "" || len(s.TargetDatabase) > 63 || !clusterID.MatchString(s.TargetClusterID) || !validClock(s.CheckedAt) || strings.TrimSpace(s.CheckedBy) == "" || len(s.CheckedBy) > 256 || s.Tables < 1 || s.Tables > MaxTables || !s.DataVerified || s.RestoreExecuted || s.ReleaseSupported {
		return fmt.Errorf("invalid original logical restore inspection source")
	}
	return nil
}
func (s RestoreCheck) MatchesBackup(v VerifiedBackup) error {
	if err := s.Validate(); err != nil {
		return err
	}
	b, err := v.Authenticated()
	if err != nil {
		return err
	}
	if s.BackupID != b.ID || s.BackupSHA256 != v.SHA256 || s.InstallationID != b.InstallationID || s.DatabaseSchema != b.DatabaseSchema || s.Tables != len(b.Data.Tables) || (s.TargetDatabase == b.Database && s.TargetClusterID == b.ClusterID) {
		return fmt.Errorf("restore inspection does not match the signed backup/isolated target")
	}
	checked, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	completed, _ := time.Parse(time.RFC3339Nano, b.CompletedAt)
	if completed.After(checked.Add(5 * time.Minute)) {
		return fmt.Errorf("restore inspection precedes backup completion")
	}
	return nil
}

type VerifiedRestore struct {
	Payload RestoreCheck
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealRestore(s RestoreCheck, b VerifiedBackup, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.MatchesBackup(b); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("restore inspection clock is ahead of signer")
	}
	return seal("noc.logical-restore-manifest", s, key, now)
}
func VerifyRestore(raw []byte, key ed25519.PublicKey, expected string, b VerifiedBackup, now time.Time) (VerifiedRestore, error) {
	var s RestoreCheck
	if err := verify("noc.logical-restore-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedRestore{}, err
	}
	if err := s.MatchesBackup(b); err != nil {
		return VerifiedRestore{}, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return VerifiedRestore{}, fmt.Errorf("invalid restore inspection clock")
	}
	return VerifiedRestore{Payload: s, SHA256: expected, raw: append([]byte{}, raw...), key: append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedRestore) Authenticated(b VerifiedBackup) (RestoreCheck, error) {
	bound, err := VerifyRestore(v.raw, v.key, v.SHA256, b, time.Now())
	if err != nil {
		return RestoreCheck{}, err
	}
	a, e1 := evidence.Canonical(v.Payload)
	c, e2 := evidence.Canonical(bound.Payload)
	if e1 != nil || e2 != nil || string(a) != string(c) {
		return RestoreCheck{}, fmt.Errorf("verified restore inspection metadata changed")
	}
	return bound.Payload, nil
}

const ReviewScope = "complete_workspace_reconciliation_with_verified_original_rows"

type FenceProof struct {
	Sessions          int64 `json:"sessions"`
	OIDCStates        int64 `json:"oidc_states"`
	ActiveCredentials int64 `json:"active_credentials"`
	ActiveWorkspaces  int64 `json:"active_workspaces"`
	UnfencedJobs      int64 `json:"unfenced_jobs"`
	LivePagingIntents int64 `json:"live_paging_intents"`
}

func (f FenceProof) Validate() error {
	if f.Sessions != 0 || f.OIDCStates != 0 || f.ActiveCredentials != 0 || f.ActiveWorkspaces != 0 || f.UnfencedJobs != 0 || f.LivePagingIntents != 0 {
		return fmt.Errorf("restored sign-in/credential/workspace/job/paging authority is not fully fenced")
	}
	return nil
}

type ReviewedWorkspace struct {
	CurrentWorkspace
	TargetState           string `json:"target_state"`
	TargetVersion         int64  `json:"target_version"`
	TargetCursor          int64  `json:"target_cursor"`
	AccessReceiptID       string `json:"access_receipt_id"`
	AccessReceiptSHA256   string `json:"access_receipt_sha256"`
	EvidenceReceiptID     string `json:"evidence_receipt_id"`
	EvidenceReceiptSHA256 string `json:"evidence_receipt_sha256"`
}
type ReviewSource struct {
	SchemaVersion              int                 `json:"schema_version"`
	Kind                       string              `json:"kind"`
	ID                         string              `json:"id"`
	Scope                      string              `json:"scope"`
	InstallationID             string              `json:"installation_id"`
	DatabaseSchema             int                 `json:"database_schema"`
	RecoveryID                 string              `json:"recovery_id"`
	RecoveryStartedAt          string              `json:"recovery_started_at"`
	GateReceiptSHA256          string              `json:"gate_receipt_sha256"`
	BackupID                   string              `json:"backup_id"`
	BackupSHA256               string              `json:"backup_sha256"`
	InstallationManifestSHA256 string              `json:"installation_manifest_sha256"`
	RestoreID                  string              `json:"restore_id"`
	RestoreManifestSHA256      string              `json:"restore_manifest_sha256"`
	PreservationManifestSHA256 string              `json:"preservation_manifest_sha256"`
	PreservationRestoreSHA256  string              `json:"preservation_restore_manifest_sha256"`
	OriginalRows               OriginalRowsCheck   `json:"original_rows"`
	CurrentSnapshotVerified    bool                `json:"current_snapshot_verified"`
	StorageID                  string              `json:"storage_id"`
	StorageManifestSHA256      string              `json:"storage_manifest_sha256"`
	StorageKeyID               string              `json:"storage_key_id"`
	TargetDatabase             string              `json:"target_database"`
	TargetClusterID            string              `json:"target_cluster_id"`
	CapturedAt                 string              `json:"captured_at"`
	CapturedBy                 string              `json:"captured_by"`
	Reason                     string              `json:"reason"`
	Workspaces                 []ReviewedWorkspace `json:"workspaces"`
	Fence                      FenceProof          `json:"fence"`
	Data                       DatabaseProof       `json:"data"`
	ReleaseSupported           bool                `json:"release_supported"`
}

func (s ReviewSource) Validate() error {
	if s.SchemaVersion != 3 || s.Kind != "noc.recovery-review-source" || s.Scope != ReviewScope || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.InstallationID) || s.DatabaseSchema != dbschema.Current || !evidence.UUID.MatchString(s.RecoveryID) || !validClock(s.RecoveryStartedAt) || !digest.MatchString(s.GateReceiptSHA256) || !evidence.UUID.MatchString(s.BackupID) || !digest.MatchString(s.BackupSHA256) || !digest.MatchString(s.InstallationManifestSHA256) || !evidence.UUID.MatchString(s.RestoreID) || !digest.MatchString(s.RestoreManifestSHA256) || !digest.MatchString(s.PreservationManifestSHA256) || !digest.MatchString(s.PreservationRestoreSHA256) || !s.CurrentSnapshotVerified || !evidence.UUID.MatchString(s.StorageID) || !digest.MatchString(s.StorageManifestSHA256) || !digest.MatchString(s.StorageKeyID) || strings.TrimSpace(s.TargetDatabase) == "" || len(s.TargetDatabase) > 63 || !clusterID.MatchString(s.TargetClusterID) || !validClock(s.CapturedAt) || strings.TrimSpace(s.CapturedBy) == "" || len(s.CapturedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 || len(s.Workspaces) < 1 || len(s.Workspaces) > MaxWorkspaces || s.ReleaseSupported {
		return fmt.Errorf("invalid complete reconciliation review source")
	}
	r := s.OriginalRows
	if r.Scope != OriginalRowsScope || !r.ContentVerified || r.ReleaseSupported || r.Tables != len(s.Data.Tables) || r.OriginalRows < 0 || r.OriginalRows > MaxRows {
		return fmt.Errorf("complete original-row preservation proof required")
	}
	if err := r.Reference.Validate(); err != nil {
		return err
	}
	if r.Reference.BackupID != s.BackupID || r.Reference.BackupSHA256 != s.BackupSHA256 || r.Reference.InstallationID != s.InstallationID || r.Reference.Tables != r.Tables || (r.Reference.TargetDatabase == s.TargetDatabase && r.Reference.TargetClusterID == s.TargetClusterID) || r.Reference.ID == s.RestoreID {
		return fmt.Errorf("separate original reference/backup binding required")
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	refAt, _ := time.Parse(time.RFC3339Nano, r.Reference.CheckedAt)
	if refAt.After(at.Add(5 * time.Minute)) {
		return fmt.Errorf("original reference inspection is from the future")
	}
	previousPrefix := ""
	for _, p := range r.Prefixes {
		if !prefixTable(p.Name) || p.Name <= previousPrefix || p.Rows < 0 || p.Rows > MaxRows || (p.Rows == 0 && p.Through != "") || (p.Rows > 0 && !validClock(p.Through)) {
			return fmt.Errorf("invalid original prefix assertion")
		}
		previousPrefix = p.Name
	}
	prefixIndex := 0
	var prefixRows int64
	for _, table := range s.Data.Tables {
		if !prefixTable(table.Name) {
			continue
		}
		if prefixIndex >= len(r.Prefixes) || r.Prefixes[prefixIndex].Name != table.Name || r.Prefixes[prefixIndex].Rows > table.Rows {
			return fmt.Errorf("complete original retained-prefix census required")
		}
		prefixRows += r.Prefixes[prefixIndex].Rows
		prefixIndex++
	}
	if prefixIndex != len(r.Prefixes) || prefixRows > r.OriginalRows {
		return fmt.Errorf("original retained-prefix/row census differs")
	}
	started, _ := time.Parse(time.RFC3339Nano, s.RecoveryStartedAt)
	if started.After(at.Add(5 * time.Minute)) {
		return fmt.Errorf("review precedes durable quarantine")
	}
	previous := ""
	ids := map[string]bool{}
	for _, w := range s.Workspaces {
		if !validWorkspace(w.WorkspaceProof) || w.ID <= previous || !digest.MatchString(w.CheckpointSHA256) || !digest.MatchString(w.PayloadSHA256) || !evidence.UUID.MatchString(w.CaptureID) || !validClock(w.CapturedAt) || !digest.MatchString(w.CheckpointKeyID) || w.SourceCursor < 0 || w.TargetCursor < 0 || w.TargetCursor > w.SourceCursor || w.TargetVersion < 1 || (w.TargetState != "suspended" && w.TargetState != "archived") || !evidence.UUID.MatchString(w.AccessReceiptID) || !digest.MatchString(w.AccessReceiptSHA256) || !evidence.UUID.MatchString(w.EvidenceReceiptID) || !digest.MatchString(w.EvidenceReceiptSHA256) || ids[w.AccessReceiptID] || ids[w.EvidenceReceiptID] || w.AccessReceiptID == w.EvidenceReceiptID {
			return fmt.Errorf("invalid/duplicate/unsorted reviewed workspace/receipts")
		}
		wsAt, _ := time.Parse(time.RFC3339Nano, w.CapturedAt)
		if wsAt.After(at.Add(5 * time.Minute)) {
			return fmt.Errorf("review workspace checkpoint is from the future")
		}
		ids[w.AccessReceiptID] = true
		ids[w.EvidenceReceiptID] = true
		previous = w.ID
	}
	if err := s.Fence.Validate(); err != nil {
		return err
	}
	return s.Data.Validate()
}

type VerifiedReview struct {
	Payload ReviewSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealReview(s ReviewSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("review capture clock is ahead of signer")
	}
	return seal("noc.recovery-review-manifest", s, key, now)
}
func VerifyReview(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedReview, error) {
	var source ReviewSource
	if err := verify("noc.recovery-review-manifest", raw, key, expected, now, &source); err != nil {
		return VerifiedReview{}, err
	}
	if err := source.Validate(); err != nil {
		return VerifiedReview{}, err
	}
	at, _ := time.Parse(time.RFC3339Nano, source.CapturedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return VerifiedReview{}, fmt.Errorf("invalid review capture clock")
	}
	return VerifiedReview{Payload: source, SHA256: expected, raw: append([]byte{}, raw...), key: append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedReview) Authenticated() (ReviewSource, error) {
	bound, err := VerifyReview(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return ReviewSource{}, err
	}
	a, e1 := evidence.Canonical(v.Payload)
	b, e2 := evidence.Canonical(bound.Payload)
	if e1 != nil || e2 != nil || string(a) != string(b) {
		return ReviewSource{}, fmt.Errorf("verified review metadata changed")
	}
	return bound.Payload, nil
}
