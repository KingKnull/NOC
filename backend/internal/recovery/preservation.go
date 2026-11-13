package recovery

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

const PreservationScope = "complete_current_installation_snapshot_bound_to_workspace_checkpoints"

// The archive, not this metadata, contains the full raw supported database.
// Inspect runs inside the exact snapshot exported to pg_dump and must verify
// complete current checkpoint/source/authority/hold equality in that snapshot.
type PreservationContext struct {
	InstallationManifestSHA256 string             `json:"installation_manifest_sha256"`
	Workspaces                 []CurrentWorkspace `json:"workspaces"`
	Reason                     string             `json:"reason"`
}
type PreservationInspector func(context.Context, pgx.Tx, BackupSource) (PreservationContext, error)

type PreservationCapture struct {
	SchemaVersion    int                 `json:"schema_version"`
	Kind             string              `json:"kind"`
	Scope            string              `json:"scope"`
	Backup           BackupSource        `json:"backup"`
	Current          PreservationContext `json:"current"`
	ReleaseSupported bool                `json:"release_supported"`
}

func (s PreservationCapture) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.current-content-backup-source" || s.Scope != PreservationScope || s.ReleaseSupported || !digest.MatchString(s.Current.InstallationManifestSHA256) || strings.TrimSpace(s.Current.Reason) == "" || len(s.Current.Reason) > 4000 {
		return fmt.Errorf("invalid complete current-content backup capture")
	}
	if err := s.Backup.Validate(); err != nil {
		return err
	}
	// Reuse complete current workspace/capture bounds, then bind every actual
	// archive workspace to its independently indexed current checkpoint witness.
	i := InstallationSource{SchemaVersion: 1, Kind: "noc.installation-recovery-source", ID: s.Backup.ID, InstallationID: s.Backup.InstallationID, DatabaseSchema: s.Backup.DatabaseSchema, CapturedAt: s.Backup.StartedAt, CapturedBy: s.Backup.CapturedBy, Reason: s.Current.Reason, Workspaces: s.Current.Workspaces}
	if err := i.Validate(); err != nil {
		return err
	}
	if len(s.Current.Workspaces) != len(s.Backup.Workspaces) {
		return fmt.Errorf("current-content archive/checkpoint workspace census differs")
	}
	for n, w := range s.Current.Workspaces {
		a, e1 := evidence.Canonical(w.WorkspaceProof)
		b, e2 := evidence.Canonical(s.Backup.Workspaces[n])
		if e1 != nil || e2 != nil || string(a) != string(b) {
			return fmt.Errorf("current-content archive workspace baseline differs")
		}
	}
	return nil
}

type PreservationSource struct {
	PreservationCapture
	BackupManifestSHA256 string `json:"backup_manifest_sha256"`
}

func (s PreservationSource) Validate() error {
	if !digest.MatchString(s.BackupManifestSHA256) {
		return fmt.Errorf("independent current-content backup digest required")
	}
	return s.PreservationCapture.Validate()
}
func (s PreservationCapture) Matches(backup VerifiedBackup, installation VerifiedInstallation) error {
	if err := s.Validate(); err != nil {
		return err
	}
	b, err := backup.Authenticated()
	if err != nil {
		return err
	}
	i, err := installation.Authenticated()
	if err != nil {
		return err
	}
	a, e1 := evidence.Canonical(s.Backup)
	c, e2 := evidence.Canonical(b)
	if e1 != nil || e2 != nil || string(a) != string(c) || s.Current.InstallationManifestSHA256 != installation.SHA256 || i.InstallationID != b.InstallationID || i.DatabaseSchema != b.DatabaseSchema {
		return fmt.Errorf("current-content backup/installation origin differs")
	}
	a, e1 = evidence.Canonical(s.Current.Workspaces)
	c, e2 = evidence.Canonical(i.Workspaces)
	if e1 != nil || e2 != nil || string(a) != string(c) {
		return fmt.Errorf("current-content checkpoint census/bindings differ")
	}
	started, _ := time.Parse(time.RFC3339Nano, b.StartedAt)
	captured, _ := time.Parse(time.RFC3339Nano, i.CapturedAt)
	if captured.After(started.Add(5 * time.Minute)) {
		return fmt.Errorf("current-content snapshot predates current installation assertion")
	}
	return nil
}
func SealPreservation(s PreservationCapture, backup VerifiedBackup, installation VerifiedInstallation, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Matches(backup, installation); err != nil {
		return nil, err
	}
	completed, _ := time.Parse(time.RFC3339Nano, s.Backup.CompletedAt)
	if completed.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("current-content capture is ahead of signer")
	}
	return seal("noc.current-content-backup-manifest", PreservationSource{PreservationCapture: s, BackupManifestSHA256: backup.SHA256}, key, now)
}

type VerifiedPreservation struct {
	Payload PreservationSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func VerifyPreservation(raw []byte, key ed25519.PublicKey, expected string, backup VerifiedBackup, installation VerifiedInstallation, now time.Time) (VerifiedPreservation, error) {
	var s PreservationSource
	if err := verify("noc.current-content-backup-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPreservation{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedPreservation{}, err
	}
	if err := s.PreservationCapture.Matches(backup, installation); err != nil {
		return VerifiedPreservation{}, err
	}
	if s.BackupManifestSHA256 != backup.SHA256 {
		return VerifiedPreservation{}, fmt.Errorf("current-content independently expected backup digest differs")
	}
	return VerifiedPreservation{Payload: s, SHA256: expected, raw: append([]byte{}, raw...), key: append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedPreservation) Authenticated(backup VerifiedBackup, installation VerifiedInstallation) (PreservationSource, error) {
	bound, err := VerifyPreservation(v.raw, v.key, v.SHA256, backup, installation, time.Now())
	if err != nil {
		return PreservationSource{}, err
	}
	a, e1 := evidence.Canonical(v.Payload)
	b, e2 := evidence.Canonical(bound.Payload)
	if e1 != nil || e2 != nil || string(a) != string(b) {
		return PreservationSource{}, fmt.Errorf("verified current-content provenance changed")
	}
	return bound.Payload, nil
}

type preservationObserver struct {
	inspect PreservationInspector
	source  PreservationCapture
}

func inspectPreservationSnapshot(ctx context.Context, tx pgx.Tx, b BackupSource, observer *preservationObserver) (PreservationContext, error) {
	// The collector may inspect metadata, but cannot rewrite the complete table
	// fingerprints/census already obtained from the shared snapshot.
	view := b
	view.Workspaces = append([]WorkspaceProof{}, b.Workspaces...)
	view.Data.Tables = append([]TableProof{}, b.Data.Tables...)
	current, err := observer.inspect(ctx, tx, view)
	if err != nil {
		return current, err
	}
	if !digest.MatchString(current.InstallationManifestSHA256) || strings.TrimSpace(current.Reason) == "" || len(current.Reason) > 4000 {
		return current, fmt.Errorf("invalid current-content snapshot witness")
	}
	i := InstallationSource{SchemaVersion: 1, Kind: "noc.installation-recovery-source", ID: b.ID, InstallationID: b.InstallationID, DatabaseSchema: b.DatabaseSchema, CapturedAt: b.StartedAt, CapturedBy: b.CapturedBy, Reason: current.Reason, Workspaces: current.Workspaces}
	if err = i.Validate(); err != nil {
		return current, err
	}
	if len(b.Workspaces) != len(current.Workspaces) {
		return current, fmt.Errorf("current-content snapshot witness census differs")
	}
	for n, w := range b.Workspaces {
		a, e1 := evidence.Canonical(w)
		c, e2 := evidence.Canonical(current.Workspaces[n].WorkspaceProof)
		if e1 != nil || e2 != nil || string(a) != string(c) {
			return current, fmt.Errorf("current-content snapshot witness baseline differs")
		}
	}
	return current, nil
}

func publishPreservationCapture(path string, s PreservationCapture) error {
	if err := s.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return evidence.Write(path, raw)
}

func CapturePreservationBackup(ctx context.Context, dsn string, o BackupOptions, inspect PreservationInspector) (PreservationCapture, error) {
	if inspect == nil {
		return PreservationCapture{}, fmt.Errorf("current-content snapshot inspector required")
	}
	observer := &preservationObserver{inspect: inspect}
	_, err := captureBackup(ctx, dsn, o, dump, observer)
	if err != nil {
		return PreservationCapture{}, err
	}
	return observer.source, nil
}

// This checks the complete actual restored database before quarantine, not just
// held target IDs or projected record fields. The selected archive must have
// been captured with current checkpoint validation in its own snapshot.
type PreservationInspection struct {
	SchemaVersion              int          `json:"schema_version"`
	Kind                       string       `json:"kind"`
	Scope                      string       `json:"scope"`
	PreservationSHA256         string       `json:"preservation_sha256"`
	InstallationManifestSHA256 string       `json:"installation_manifest_sha256"`
	Inspection                 RestoreCheck `json:"inspection"`
	CurrentSnapshotVerified    bool         `json:"current_snapshot_verified"`
	ReleaseSupported           bool         `json:"release_supported"`
}

func InspectPreservedRestore(ctx context.Context, dsn string, p VerifiedPreservation, backup VerifiedBackup, installation VerifiedInstallation) (PreservationInspection, error) {
	if _, err := p.Authenticated(backup, installation); err != nil {
		return PreservationInspection{}, err
	}
	check, err := InspectRestoredBackup(ctx, dsn, backup)
	if err != nil {
		return PreservationInspection{}, err
	}
	s := PreservationInspection{SchemaVersion: 1, Kind: "noc.current-content-restore-check", Scope: PreservationScope, PreservationSHA256: p.SHA256, InstallationManifestSHA256: installation.SHA256, Inspection: check, CurrentSnapshotVerified: true, ReleaseSupported: false}
	return s, s.Matches(p, backup, installation)
}
func (s PreservationInspection) Matches(p VerifiedPreservation, backup VerifiedBackup, installation VerifiedInstallation) error {
	if s.SchemaVersion != 1 || s.Kind != "noc.current-content-restore-check" || s.Scope != PreservationScope || s.ReleaseSupported || !s.CurrentSnapshotVerified || !digest.MatchString(s.PreservationSHA256) || s.PreservationSHA256 != p.SHA256 || s.InstallationManifestSHA256 != installation.SHA256 {
		return fmt.Errorf("invalid full current-content restore assertion")
	}
	if _, err := p.Authenticated(backup, installation); err != nil {
		return err
	}
	return s.Inspection.MatchesBackup(backup)
}
func SealPreservationInspection(s PreservationInspection, p VerifiedPreservation, backup VerifiedBackup, installation VerifiedInstallation, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Matches(p, backup, installation); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.Inspection.CheckedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("current-content inspection is ahead of signer")
	}
	return seal("noc.current-content-restore-manifest", s, key, now)
}

type VerifiedPreservationInspection struct {
	Payload PreservationInspection
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func VerifyPreservationInspection(raw []byte, key ed25519.PublicKey, expected string, p VerifiedPreservation, backup VerifiedBackup, installation VerifiedInstallation, now time.Time) (VerifiedPreservationInspection, error) {
	var s PreservationInspection
	if err := verify("noc.current-content-restore-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPreservationInspection{}, err
	}
	if err := s.Matches(p, backup, installation); err != nil {
		return VerifiedPreservationInspection{}, err
	}
	return VerifiedPreservationInspection{Payload: s, SHA256: expected, raw: append([]byte{}, raw...), key: append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedPreservationInspection) Authenticated(p VerifiedPreservation, backup VerifiedBackup, installation VerifiedInstallation) (PreservationInspection, error) {
	bound, err := VerifyPreservationInspection(v.raw, v.key, v.SHA256, p, backup, installation, time.Now())
	if err != nil {
		return PreservationInspection{}, err
	}
	a, e1 := evidence.Canonical(v.Payload)
	b, e2 := evidence.Canonical(bound.Payload)
	if e1 != nil || e2 != nil || string(a) != string(b) {
		return PreservationInspection{}, fmt.Errorf("verified current-content inspection provenance changed")
	}
	return bound.Payload, nil
}
