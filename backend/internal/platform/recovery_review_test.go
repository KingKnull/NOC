package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"noc.local/platform/internal/dbschema"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

// Signed metadata assertions only. This helper executes no snapshot capture,
// pg_dump, pg_restore or encryption; separate keys test independent provenance.
func reviewPreservationFixture(t *testing.T, b recovery.VerifiedBackup, i recovery.VerifiedInstallation, check recovery.RestoreCheck) (recovery.VerifiedPreservation, recovery.VerifiedPreservationInspection) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	capture := recovery.PreservationCapture{SchemaVersion: 1, Kind: "noc.current-content-backup-source", Scope: recovery.PreservationScope, Backup: b.Payload, Current: recovery.PreservationContext{InstallationManifestSHA256: i.SHA256, Workspaces: i.Payload.Workspaces, Reason: "Metadata fixture only; no current archive captured"}}
	raw, err := recovery.SealPreservation(capture, b, i, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p, err := recovery.VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	inspectPub, inspectPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	inspection := recovery.PreservationInspection{SchemaVersion: 1, Kind: "noc.current-content-restore-check", Scope: recovery.PreservationScope, PreservationSHA256: p.SHA256, InstallationManifestSHA256: i.SHA256, Inspection: check, CurrentSnapshotVerified: true}
	sealed, err := recovery.SealPreservationInspection(inspection, p, b, i, inspectPriv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := recovery.VerifyPreservationInspection(sealed, inspectPub, evidence.Hash(sealed), p, b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return p, v
}

func reviewOriginFixture(t *testing.T) (recovery.ReviewSource, ReviewInputs, string, ed25519.PublicKey) {
	t.Helper()
	f := newFixture(t)
	f.evidenceBaseline(t)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Independent review fixture"}, 0, ID()))
	p := source.Payload
	p.DatabaseSchema = dbschema.Current
	source, err := evidence.NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := evidence.Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err = evidence.Write(filepath.Join(directory, p.Workspace.ID+".json"), raw); err != nil {
		t.Fatal(err)
	}
	w := recovery.WorkspaceProof{ID: p.Workspace.ID, Name: p.Workspace.Name, State: p.Workspace.State, Version: p.Workspace.Version, ArchivedAt: p.Workspace.ArchivedAt, RetentionUntil: p.Workspace.RetentionUntil}
	backupSource := recovery.BackupSource{SchemaVersion: 1, Kind: "noc.logical-backup-source", ID: ID(), InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, Database: "original", ClusterID: "12345", PostgreSQLVersion: 170000, WALAtSnapshot: "0/A", StartedAt: Stamp(time.Now().Add(-3 * time.Minute)), CompletedAt: Stamp(time.Now().Add(-3 * time.Minute)), CapturedBy: "fixture", ArchiveSHA256: evidence.Hash([]byte("synthetic archive")), ArchiveSize: 100, Workspaces: []recovery.WorkspaceProof{w}, Data: recovery.DatabaseProof{SchemaSHA256: evidence.Hash([]byte("schema fixture")), Tables: []recovery.TableProof{{Name: "workspaces", Rows: 1, SHA256: evidence.Hash([]byte("rows"))}}}}
	backupRaw, err := recovery.SealBackup(backupSource, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	backup, err := recovery.VerifyBackup(backupRaw, pub, evidence.Hash(backupRaw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	current := recovery.CurrentWorkspace{WorkspaceProof: w, CheckpointSHA256: evidence.Hash(raw), PayloadSHA256: source.PayloadSHA256, CaptureID: p.CaptureID, CapturedAt: p.CapturedAt, CheckpointKeyID: evidence.Hash(pub), SourceCursor: p.SourceCursor}
	installationSource := recovery.InstallationSource{SchemaVersion: 1, Kind: "noc.installation-recovery-source", ID: ID(), InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, CapturedAt: Stamp(time.Now()), CapturedBy: "fixture", Reason: "Complete current metadata", Workspaces: []recovery.CurrentWorkspace{current}}
	iRaw, err := recovery.SealInstallation(installationSource, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	installation, err := recovery.VerifyInstallation(iRaw, pub, evidence.Hash(iRaw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rSource := recovery.RestoreCheck{SchemaVersion: 1, Kind: "noc.logical-restore-check", ID: ID(), BackupID: backupSource.ID, BackupSHA256: backup.SHA256, InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, TargetDatabase: "isolated", TargetClusterID: "12345", CheckedAt: Stamp(time.Now().Add(-2 * time.Minute)), CheckedBy: "fixture", Tables: 1, DataVerified: true}
	rRaw, err := recovery.SealRestore(rSource, backup, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	restored, err := recovery.VerifyRestore(rRaw, pub, evidence.Hash(rRaw), backup, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sSource := recovery.StorageSource{SchemaVersion: 1, Kind: "noc.encrypted-backup-source", ID: ID(), InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, BackupID: backupSource.ID, BackupManifestSHA256: backup.SHA256, ArchiveSHA256: backupSource.ArchiveSHA256, ArchiveSize: 100, CiphertextSHA256: evidence.Hash([]byte("synthetic ciphertext")), CiphertextSize: 120, Encryption: recovery.StorageEncryption, StorageKeyID: evidence.Hash([]byte("synthetic storage key")), ProtectedAt: Stamp(time.Now()), ProtectedBy: "fixture", Reason: "Signed metadata only, no encryption"}
	sRaw, err := recovery.SealStorage(sSource, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	storage, err := recovery.VerifyStorage(sRaw, pub, evidence.Hash(sRaw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	preservation, preservationRestore := reviewPreservationFixture(t, backup, installation, rSource)
	inputs := ReviewInputs{Backup: backup, Installation: installation, Restore: restored, Storage: storage, Preservation: preservation, PreservationRestore: preservationRestore}
	reference := rSource
	reference.ID, reference.TargetDatabase = ID(), "isolated_original_reference"
	originalRows := recovery.OriginalRowsCheck{Scope: recovery.OriginalRowsScope, Reference: reference, Tables: 1, OriginalRows: 1, Prefixes: []recovery.RetainedPrefix{}, ContentVerified: true}
	targetState, targetVersion := w.State, w.Version
	if targetState == "active" {
		targetState = "suspended"
		targetVersion++
	}
	review := recovery.ReviewSource{SchemaVersion: 3, Kind: "noc.recovery-review-source", ID: ID(), Scope: recovery.ReviewScope, InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, RecoveryID: ID(), RecoveryStartedAt: Stamp(time.Now().Add(-time.Minute)), GateReceiptSHA256: evidence.Hash([]byte("gate")), BackupID: backupSource.ID, BackupSHA256: backup.SHA256, InstallationManifestSHA256: installation.SHA256, RestoreID: rSource.ID, RestoreManifestSHA256: restored.SHA256, PreservationManifestSHA256: preservation.SHA256, PreservationRestoreSHA256: preservationRestore.SHA256, CurrentSnapshotVerified: true, StorageID: sSource.ID, StorageManifestSHA256: storage.SHA256, StorageKeyID: sSource.StorageKeyID, TargetDatabase: rSource.TargetDatabase, TargetClusterID: rSource.TargetClusterID, CapturedAt: Stamp(time.Now()), CapturedBy: "fixture", Reason: "Review fixture", Workspaces: []recovery.ReviewedWorkspace{{CurrentWorkspace: current, TargetState: targetState, TargetVersion: targetVersion, TargetCursor: p.SourceCursor, AccessReceiptID: ID(), AccessReceiptSHA256: evidence.Hash([]byte("access")), EvidenceReceiptID: ID(), EvidenceReceiptSHA256: evidence.Hash([]byte("evidence"))}}, Data: backupSource.Data, OriginalRows: originalRows}
	return review, inputs, directory, pub
}
func TestReviewOriginTrustCompleteCensusAndBaselineBinding(t *testing.T) {
	s, inputs, dir, key := reviewOriginFixture(t)
	if err := ValidateReviewOrigins(s, inputs, dir, key); err != nil {
		t.Fatal(err)
	}
	t.Run("correctly signed inconsistent protection clock", func(t *testing.T) {
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		storage := inputs.Storage.Payload
		storage.ProtectedAt = Stamp(time.Now().Add(-2 * time.Hour))
		raw, err := recovery.SealStorage(storage, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		verified, err := recovery.VerifyStorage(raw, pub, evidence.Hash(raw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		changed := inputs
		changed.Storage = verified
		if _, err = authenticateReviewInputs(changed, dir, key); err == nil {
			t.Fatal("storage dated before original backup accepted")
		}
	})
	for name, edit := range map[string]func(*recovery.ReviewSource){
		"backup":                func(s *recovery.ReviewSource) { s.BackupSHA256 = evidence.Hash([]byte("different")) },
		"installation":          func(s *recovery.ReviewSource) { s.InstallationManifestSHA256 = evidence.Hash([]byte("different")) },
		"restore":               func(s *recovery.ReviewSource) { s.RestoreManifestSHA256 = evidence.Hash([]byte("different")) },
		"key custody":           func(s *recovery.ReviewSource) { s.StorageKeyID = evidence.Hash([]byte("different")) },
		"target":                func(s *recovery.ReviewSource) { s.TargetDatabase = "changed" },
		"checkpoint":            func(s *recovery.ReviewSource) { s.Workspaces[0].CheckpointSHA256 = evidence.Hash([]byte("different")) },
		"version":               func(s *recovery.ReviewSource) { s.Workspaces[0].TargetVersion++ },
		"schema":                func(s *recovery.ReviewSource) { s.Data.SchemaSHA256 = evidence.Hash([]byte("different")) },
		"quarantine chronology": func(s *recovery.ReviewSource) { s.RecoveryStartedAt = Stamp(time.Now().Add(-time.Hour)) },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(s)
			var changed recovery.ReviewSource
			evidence.Strict(raw, &changed)
			edit(&changed)
			if ValidateReviewOrigins(changed, inputs, dir, key) == nil {
				t.Fatal("unbound source accepted")
			}
		})
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if ValidateReviewOrigins(s, inputs, dir, other) == nil {
		t.Fatal("untrusted workspace checkpoint key")
	}
	if ValidateReviewOrigins(s, inputs, t.TempDir(), key) == nil {
		t.Fatal("missing complete checkpoint census")
	}
	inputs.Installation.Payload.Workspaces = append(inputs.Installation.Payload.Workspaces, inputs.Installation.Payload.Workspaces[0])
	if ValidateReviewOrigins(s, inputs, dir, key) == nil {
		t.Fatal("changed indexed census")
	}
}
func TestReviewRejectsFabricatedOriginsBeforeDatabaseConnection(t *testing.T) {
	_, inputs, dir, key := reviewOriginFixture(t)
	inputs.Backup = recovery.VerifiedBackup{Payload: inputs.Backup.Payload, SHA256: inputs.Backup.SHA256}
	_, err := CaptureRecoveryReview(context.Background(), "invalid PostgreSQL DSN", inputs, dir, key, "Check")
	if err == nil || strings.Contains(err.Error(), "connection") {
		t.Fatal("did not reject unsigned provenance first", err)
	}
}

func TestReviewRequiresAuthenticatedCompleteContentOriginsBeforeConnection(t *testing.T) {
	s, inputs, dir, key := reviewOriginFixture(t)
	for name, edit := range map[string]func(*ReviewInputs){
		"missing capture":    func(i *ReviewInputs) { i.Preservation = recovery.VerifiedPreservation{} },
		"missing inspection": func(i *ReviewInputs) { i.PreservationRestore = recovery.VerifiedPreservationInspection{} },
		"fabricated capture": func(i *ReviewInputs) {
			i.Preservation = recovery.VerifiedPreservation{Payload: inputs.Preservation.Payload, SHA256: inputs.Preservation.SHA256}
		},
		"fabricated inspection": func(i *ReviewInputs) {
			i.PreservationRestore = recovery.VerifiedPreservationInspection{Payload: inputs.PreservationRestore.Payload, SHA256: inputs.PreservationRestore.SHA256}
		},
		"changed trusted capture":    func(i *ReviewInputs) { i.Preservation.Payload.Current.Reason = "Changed after verification" },
		"changed trusted inspection": func(i *ReviewInputs) { i.PreservationRestore.Payload.Inspection.TargetDatabase = "another-target" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := inputs
			edit(&changed)
			if ValidateReviewOrigins(s, changed, dir, key) == nil {
				t.Fatal("untrusted content origin accepted for offline sealing")
			}
			_, err := CaptureRecoveryReview(context.Background(), "invalid PostgreSQL DSN", changed, dir, key, "Deny missing content proof")
			if err == nil || strings.Contains(err.Error(), "connection") {
				t.Fatal("content proof not rejected before connection", err)
			}
		})
	}
}

func TestReviewBindsExactPreservationInspectionAndRejectsLegacyMetadata(t *testing.T) {
	s, inputs, dir, key := reviewOriginFixture(t)
	for name, edit := range map[string]func(*recovery.ReviewSource){
		"legacy format": func(s *recovery.ReviewSource) { s.SchemaVersion = 1 },
		"legacy scope": func(s *recovery.ReviewSource) {
			s.Scope = "complete_workspace_reconciliation_metadata_and_target_snapshot"
		},
		"unverified current snapshot": func(s *recovery.ReviewSource) { s.CurrentSnapshotVerified = false },
		"missing preservation":        func(s *recovery.ReviewSource) { s.PreservationManifestSHA256 = "" },
		"wrong preservation": func(s *recovery.ReviewSource) {
			s.PreservationManifestSHA256 = evidence.Hash([]byte("another archive origin"))
		},
		"wrong inspection": func(s *recovery.ReviewSource) {
			s.PreservationRestoreSHA256 = evidence.Hash([]byte("another inspection origin"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			edit(&changed)
			if ValidateReviewOrigins(changed, inputs, dir, key) == nil {
				t.Fatal("incomplete/unbound content review accepted")
			}
		})
	}
	check := inputs.Restore.Payload
	check.ID = ID()
	p, v := reviewPreservationFixture(t, inputs.Backup, inputs.Installation, check)
	changed := inputs
	changed.Preservation, changed.PreservationRestore = p, v
	if _, err := authenticateReviewInputs(changed, dir, key); err == nil || !strings.Contains(err.Error(), "inspections differ") {
		t.Fatal("different independently signed actual inspection accepted", err)
	}
}

func TestReviewRequiresCompleteOriginalRowsAndSeparateReferenceOrigins(t *testing.T) {
	s, inputs, dir, key := reviewOriginFixture(t)
	for name, edit := range map[string]func(*recovery.ReviewSource){
		"format two":                func(s *recovery.ReviewSource) { s.SchemaVersion = 2 },
		"unverified original rows":  func(s *recovery.ReviewSource) { s.OriginalRows.ContentVerified = false },
		"wrong original row census": func(s *recovery.ReviewSource) { s.OriginalRows.OriginalRows++ },
		"reference equals reviewed target": func(s *recovery.ReviewSource) {
			s.OriginalRows.Reference.TargetDatabase = s.TargetDatabase
			s.OriginalRows.Reference.TargetClusterID = s.TargetClusterID
		},
		"reference inspection alias": func(s *recovery.ReviewSource) { s.OriginalRows.Reference.ID = s.RestoreID },
		"reference backup": func(s *recovery.ReviewSource) {
			s.OriginalRows.Reference.BackupSHA256 = evidence.Hash([]byte("another backup"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			edit(&changed)
			if ValidateReviewOrigins(changed, inputs, dir, key) == nil {
				t.Fatal("unqualified original-row assertion accepted")
			}
		})
	}
	_, err := CaptureRecoveryReview(context.Background(), "invalid target DSN", inputs, dir, key, "Missing isolated reference")
	if err == nil || !strings.Contains(err.Error(), "separate isolated original reference") {
		t.Fatal("missing reference did not fail before target connection", err)
	}
}
func TestReviewWorkspaceOriginalQuarantineArchiveAndFloorVersions(t *testing.T) {
	base := recovery.WorkspaceProof{ID: CoreWorkspace, Name: "Core", State: "active", Version: 1}
	current := evidence.Workspace{ID: base.ID, Name: base.Name, State: "active", Version: 1}
	target := base
	target.State = "suspended"
	target.Version = 2
	if v, changed, err := reviewWorkspaceBaseline(target, base, current); err != nil || changed || v != 2 {
		t.Fatal(v, changed, err)
	}
	current.State = "archived"
	current.Version = 3
	current.ArchivedAt = Stamp(time.Now().Add(-time.Hour))
	current.RetentionUntil = Stamp(time.Now().Add(730 * 24 * time.Hour))
	target.State = "archived"
	target.Version = 3
	target.ArchivedAt = current.ArchivedAt
	target.RetentionUntil = current.RetentionUntil
	if v, changed, err := reviewWorkspaceBaseline(target, base, current); err != nil || !changed || v != 3 {
		t.Fatal(v, changed, err)
	}
	base = target
	base.Version = 2
	base.RetentionUntil = Stamp(time.Now().Add(1095 * 24 * time.Hour))
	target = base
	if _, changed, err := reviewWorkspaceBaseline(target, base, current); err != nil || changed {
		t.Fatal("greater old floor lost", err)
	}
	target.RetentionUntil = current.RetentionUntil
	if _, _, err := reviewWorkspaceBaseline(target, base, current); err == nil {
		t.Fatal("old floor reduced")
	}
	target = base
	target.Version++
	if _, _, err := reviewWorkspaceBaseline(target, base, current); err == nil {
		t.Fatal("unrecorded version advanced")
	}
}
func TestReviewUnchangedTablesExactCountsAndRetainedRows(t *testing.T) {
	h := evidence.Hash([]byte("rows"))
	original := recovery.DatabaseProof{SchemaSHA256: h, Tables: []recovery.TableProof{{Name: "audit_records", Rows: 2, SHA256: h}, {Name: "sessions", Rows: 1, SHA256: h}, {Name: "users", Rows: 2, SHA256: h}, {Name: "workspaces", Rows: 1, SHA256: h}}}
	current := original
	current.Tables = append([]recovery.TableProof{}, original.Tables...)
	current.Tables[0].Rows++
	current.Tables[0].SHA256 = evidence.Hash([]byte("appended"))
	current.Tables[1].Rows = 0
	current.Tables[1].SHA256 = evidence.Hash([]byte("empty"))
	current.Tables[3].SHA256 = evidence.Hash([]byte("quarantine"))
	if err := reviewStableTables(original, current); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*recovery.DatabaseProof){
		"lost retained audit":        func(p *recovery.DatabaseProof) { p.Tables[0].Rows = 1 },
		"new session":                func(p *recovery.DatabaseProof) { p.Tables[1].Rows = 1 },
		"changed unaffected content": func(p *recovery.DatabaseProof) { p.Tables[2].SHA256 = evidence.Hash([]byte("modified identity")) },
		"removed workspace":          func(p *recovery.DatabaseProof) { p.Tables[3].Rows = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			p := current
			p.Tables = append([]recovery.TableProof{}, current.Tables...)
			edit(&p)
			if reviewStableTables(original, p) == nil {
				t.Fatal("unpermitted table drift")
			}
		})
	}
}
func TestReviewReceiptCountsCannotInventApplyScopeOrDeleteCensus(t *testing.T) {
	a := Object{"evidence_reconciled": false, "memberships_revoked": 1, "memberships_restricted": 1}
	e := Object{"controls_imported": 0, "history_entries_imported": 0, "ledger_entries_imported": 0, "batches_replayed": 0, "batches_absent": 0, "batches_already_compacted": 0, "items_compacted": 0, "topology_connectors_updated": 0, "topology_profiles_imported": 0, "topology_history_entries_imported": 0}
	f := newFixture(t)
	f.evidenceBaseline(t)
	p := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Receipt counts"}, 0, ID())).Payload
	plan := evidence.Plan{Actions: []evidence.Action{{Kind: "revoke_membership"}, {Kind: "restrict_membership"}}}
	if err := reviewReceiptCounts(a, e, plan, p); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"topology_connectors_updated", "topology_profiles_imported", "topology_history_entries_imported"} {
		changed := Clone(e)
		delete(changed, field)
		if reviewReceiptCounts(a, changed, plan, p) == nil {
			t.Fatal("omitted signed topology receipt census", field)
		}
		changed = Clone(e)
		changed[field] = 1
		if reviewReceiptCounts(a, changed, plan, p) == nil {
			t.Fatal("invented topology import census", field)
		}
	}
	for _, bad := range []any{nil, "0", -1, 0.5, 1e30} {
		changed := Clone(e)
		changed["items_compacted"] = bad
		if reviewReceiptCounts(a, changed, plan, p) == nil {
			t.Fatal("invalid count", bad)
		}
	}
	changed := Clone(a)
	changed["memberships_revoked"] = 0
	if reviewReceiptCounts(changed, e, plan, p) == nil {
		t.Fatal("receipt/action count diverged")
	}
	changed = Clone(e)
	changed["batches_absent"] = 1
	if reviewReceiptCounts(a, changed, plan, p) == nil {
		t.Fatal("invented compaction census")
	}
	if _, err := reviewReceiptHash(Object{"invalid": make(chan int)}); err == nil {
		t.Fatal("canonical error ignored")
	}
}
