package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func preservationFixture(t *testing.T) (PreservationCapture, VerifiedBackup, VerifiedInstallation) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := backupFixture()
	raw, err := SealBackup(b, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	backup, err := VerifyBackup(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	i := installationFixture()
	raw, err = SealInstallation(i, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	installation, err := VerifyInstallation(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	capture := PreservationCapture{SchemaVersion: 1, Kind: "noc.current-content-backup-source", Scope: PreservationScope, Backup: b, Current: PreservationContext{InstallationManifestSHA256: installation.SHA256, Workspaces: i.Workspaces, Reason: "Complete current raw snapshot fixture"}, ReleaseSupported: false}
	return capture, backup, installation
}

func TestPreservationSnapshotInspectorCannotRewriteFingerprintOrCensus(t *testing.T) {
	s, _, _ := preservationFixture(t)
	observer := &preservationObserver{inspect: func(_ context.Context, _ pgx.Tx, b BackupSource) (PreservationContext, error) {
		b.Data.Tables[0].SHA256 = evidence.Hash([]byte("rewritten snapshot evidence"))
		b.Workspaces[0].Name = "Rewritten snapshot domain"
		return s.Current, nil
	}}
	if _, err := inspectPreservationSnapshot(context.Background(), nil, s.Backup, observer); err != nil {
		t.Fatal(err)
	}
	if s.Backup.Workspaces[0].Name == "Rewritten snapshot domain" || s.Backup.Data.Tables[0].SHA256 == evidence.Hash([]byte("rewritten snapshot evidence")) {
		t.Fatal("collector rewrote original full snapshot metadata")
	}
	observer.inspect = func(_ context.Context, _ pgx.Tx, _ BackupSource) (PreservationContext, error) {
		return PreservationContext{}, nil
	}
	if _, err := inspectPreservationSnapshot(context.Background(), nil, s.Backup, observer); err == nil {
		t.Fatal("empty current witness accepted before archive dump")
	}
}
func signedPreservationFixture(t *testing.T) (VerifiedPreservation, VerifiedBackup, VerifiedInstallation) {
	t.Helper()
	s, b, i := preservationFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealPreservation(s, b, i, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p, err := VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return p, b, i
}

func TestPreservationLongDumpCannotHideFutureCheckpointOrInstallationCapture(t *testing.T) {
	s, b, i := preservationFixture(t)
	// A slow dump cannot authorize checkpoint/installation assertions captured
	// after its exported snapshot. The dump completion clock is not the RPO.
	s.Backup.CompletedAt = time.Now().UTC().Format(time.RFC3339Nano)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealBackup(s.Backup, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err = VerifyBackup(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	changed := i.Payload
	changed.CapturedAt = s.Backup.CompletedAt
	raw, err = SealInstallation(changed, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	i, err = VerifyInstallation(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.Current.InstallationManifestSHA256 = i.SHA256
	if err = s.Matches(b, i); err == nil {
		t.Fatal("installation captured after snapshot accepted because dump finished later")
	}
	s.Current.Workspaces = append([]CurrentWorkspace{}, s.Current.Workspaces...)
	s.Current.Workspaces[0].CapturedAt = s.Backup.CompletedAt
	if err = s.Validate(); err == nil {
		t.Fatal("checkpoint captured after snapshot accepted because dump finished later")
	}
}
func TestPreservationIndependentSignatureParentsAndOpaqueProvenance(t *testing.T) {
	s, b, i := preservationFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealPreservation(s, b, i, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(b, i); err != nil {
		t.Fatal(err)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err = VerifyPreservation(raw, other, evidence.Hash(raw), b, i, time.Now()); err == nil {
		t.Fatal("wrong preservation signing trust")
	}
	if _, err = VerifyPreservation(raw, pub, evidence.Hash([]byte("old")), b, i, time.Now()); err == nil {
		t.Fatal("wrong independent preservation digest")
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("preservation replayed as ordinary backup")
	}
	v.Payload.Current.Workspaces[0].SourceCursor++
	if _, err = v.Authenticated(b, i); err == nil {
		t.Fatal("changed verified current checkpoint accepted")
	}
	if _, err = (VerifiedPreservation{Payload: PreservationSource{PreservationCapture: s, BackupManifestSHA256: b.SHA256}, SHA256: evidence.Hash(raw)}).Authenticated(b, i); err == nil {
		t.Fatal("fabricated preservation provenance")
	}
	i.Payload.Reason = "changed current installation"
	if _, err = VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, time.Now()); err == nil {
		t.Fatal("changed verified installation accepted")
	}
}
func TestPreservationCompleteArchiveAndCurrentCensusBinding(t *testing.T) {
	s, b, i := preservationFixture(t)
	for name, edit := range map[string]func(*PreservationCapture){
		"missing domain": func(s *PreservationCapture) { s.Current.Workspaces = nil },
		"extra domain": func(s *PreservationCapture) {
			s.Current.Workspaces = append(s.Current.Workspaces, s.Current.Workspaces[0])
		},
		"source body fingerprint": func(s *PreservationCapture) { s.Backup.Data.Tables[0].SHA256 = evidence.Hash([]byte("changed body")) },
		"archive bytes":           func(s *PreservationCapture) { s.Backup.ArchiveSHA256 = evidence.Hash([]byte("changed archive")) },
		"current version":         func(s *PreservationCapture) { s.Current.Workspaces[0].Version++ },
		"current checkpoint": func(s *PreservationCapture) {
			s.Current.Workspaces[0].CheckpointSHA256 = evidence.Hash([]byte("changed checkpoint"))
		},
		"manifest origin": func(s *PreservationCapture) {
			s.Current.InstallationManifestSHA256 = evidence.Hash([]byte("changed current installation"))
		},
		"release": func(s *PreservationCapture) { s.ReleaseSupported = true },
		"scope":   func(s *PreservationCapture) { s.Scope = "held_target_ids_only" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(s)
			var changed PreservationCapture
			evidence.Strict(raw, &changed)
			edit(&changed)
			if changed.Matches(b, i) == nil {
				t.Fatal("unbound current content accepted")
			}
		})
	}
	if _, err := (VerifiedBackup{Payload: b.Payload, SHA256: b.SHA256}).Authenticated(); err == nil {
		t.Fatal("fabricated backup")
	}
}
func TestPreservationSigningClockAndAmbiguousPayloadDenial(t *testing.T) {
	s, b, i := preservationFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	raw, err := SealPreservation(s, b, i, priv, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{`{"schema_version":1,`, `{"unknown":true,`} {
		changed := append([]byte(prefix), raw[1:]...)
		if _, err = VerifyPreservation(changed, pub, evidence.Hash(changed), b, i, now); err == nil {
			t.Fatal("ambiguous envelope")
		}
	}
	raw, err = SealPreservation(s, b, i, priv, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, now); err == nil {
		t.Fatal("future signature")
	}
	// A valid signature cannot make a source captured after it consistent.
	raw, err = seal("noc.current-content-backup-manifest", PreservationSource{PreservationCapture: s, BackupManifestSHA256: b.SHA256}, priv, now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyPreservation(raw, pub, evidence.Hash(raw), b, i, now); err == nil {
		t.Fatal("source clock after signature")
	}
}
func preservationInspectionFixture(t *testing.T) (PreservationInspection, VerifiedPreservation, VerifiedBackup, VerifiedInstallation) {
	t.Helper()
	p, b, i := signedPreservationFixture(t)
	r := RestoreCheck{SchemaVersion: 1, Kind: "noc.logical-restore-check", ID: "40000000-0000-4000-8000-000000000070", BackupID: b.Payload.ID, BackupSHA256: b.SHA256, InstallationID: b.Payload.InstallationID, DatabaseSchema: dbschema.Current, TargetDatabase: "isolated-current-content", TargetClusterID: b.Payload.ClusterID, CheckedAt: time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano), CheckedBy: "independent recovery inspector", Tables: len(b.Payload.Data.Tables), DataVerified: true, RestoreExecuted: false, ReleaseSupported: false}
	return PreservationInspection{SchemaVersion: 1, Kind: "noc.current-content-restore-check", Scope: PreservationScope, PreservationSHA256: p.SHA256, InstallationManifestSHA256: i.SHA256, Inspection: r, CurrentSnapshotVerified: true, ReleaseSupported: false}, p, b, i
}
func TestPreservationFullRestoreInspectionSignatureAndFreshParentProvenance(t *testing.T) {
	s, p, b, i := preservationInspectionFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealPreservationInspection(s, p, b, i, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPreservationInspection(raw, pub, evidence.Hash(raw), p, b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(p, b, i); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyRestore(raw, pub, evidence.Hash(raw), b, time.Now()); err == nil {
		t.Fatal("full current inspection replayed as ordinary restore")
	}
	v.Payload.Inspection.TargetDatabase = "mutated"
	if _, err = v.Authenticated(p, b, i); err == nil {
		t.Fatal("changed verified inspection")
	}
	if _, err = (VerifiedPreservationInspection{Payload: s, SHA256: evidence.Hash(raw)}).Authenticated(p, b, i); err == nil {
		t.Fatal("fabricated full inspection")
	}
	for name, edit := range map[string]func(*PreservationInspection){
		"target ids only":         func(s *PreservationInspection) { s.Scope = "held_ids_only" },
		"release":                 func(s *PreservationInspection) { s.ReleaseSupported = true },
		"not current":             func(s *PreservationInspection) { s.CurrentSnapshotVerified = false },
		"wrong preserved archive": func(s *PreservationInspection) { s.PreservationSHA256 = evidence.Hash([]byte("changed")) },
		"wrong current manifest":  func(s *PreservationInspection) { s.InstallationManifestSHA256 = evidence.Hash([]byte("changed")) },
		"incomplete table census": func(s *PreservationInspection) { s.Inspection.Tables++ },
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			edit(&changed)
			if changed.Matches(p, b, i) == nil {
				t.Fatal("invalid full content inspection accepted")
			}
		})
	}
}
func TestPreservationInspectionClockFutureAndCorrectlySignedReleaseDenied(t *testing.T) {
	s, p, b, i := preservationInspectionFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	s.Inspection.CheckedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if _, err := SealPreservationInspection(s, p, b, i, priv, now); err == nil {
		t.Fatal("future inspection sealed")
	}
	raw, err := seal("noc.current-content-restore-manifest", s, priv, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyPreservationInspection(raw, pub, evidence.Hash(raw), p, b, i, now.Add(2*time.Hour)); err == nil {
		t.Fatal("inspection after signer clock")
	}
	s, p, b, i = preservationInspectionFixture(t)
	s.ReleaseSupported = true
	raw, err = seal("noc.current-content-restore-manifest", s, priv, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyPreservationInspection(raw, pub, evidence.Hash(raw), p, b, i, now); err == nil {
		t.Fatal("valid signature authorized release")
	}
}
func TestPreservationPrivateCompletionAndUnvalidatedCaptureDenied(t *testing.T) {
	// Only publication/denial mechanics are tested here, not pg_dump/restore.
	s, _, _ := preservationFixture(t)
	path := filepath.Join(t.TempDir(), "preservation-source.json")
	if err := publishPreservationCapture(path, s); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("non-private completion", err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = publishPreservationCapture(path, s); err == nil {
		t.Fatal("completion overwrite")
	}
	unchanged, _ := os.ReadFile(path)
	if string(original) != string(unchanged) {
		t.Fatal("completion changed")
	}
	s.Backup.Data.Tables = nil
	newPath := filepath.Join(t.TempDir(), "invalid.json")
	if err = publishPreservationCapture(newPath, s); err == nil {
		t.Fatal("partial source published")
	}
	if _, err = os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatal("invalid source left artifact")
	}
	dir := filepath.Join(t.TempDir(), "no-inspector")
	if _, err = CapturePreservationBackup(context.Background(), "invalid DSN", BackupOptions{Directory: dir}, nil); err == nil {
		t.Fatal("capture bypassed current inspector")
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("denied inspector reserved directory")
	}
}
