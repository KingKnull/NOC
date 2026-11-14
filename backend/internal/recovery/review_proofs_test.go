package recovery

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"noc.local/platform/internal/dbschema"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func restoreFixture(t *testing.T) (RestoreCheck, VerifiedBackup) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := backupFixture()
	raw, err := SealBackup(b, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyBackup(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return RestoreCheck{SchemaVersion: 1, Kind: "noc.logical-restore-check", ID: "40000000-0000-4000-8000-000000000001", BackupID: b.ID, BackupSHA256: v.SHA256, InstallationID: b.InstallationID, DatabaseSchema: dbschema.Current, TargetDatabase: "isolated", TargetClusterID: "12345678", CheckedAt: time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339Nano), CheckedBy: "recovery_owner", Tables: len(b.Data.Tables), DataVerified: true}, v
}
func reviewFixture() ReviewSource {
	i := installationFixture()
	at := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339Nano)
	h := evidence.Hash([]byte("independently held origin"))
	reference := RestoreCheck{SchemaVersion: 1, Kind: "noc.logical-restore-check", ID: "40000000-0000-4000-8000-000000000090", BackupID: backupFixture().ID, BackupSHA256: h, InstallationID: i.InstallationID, DatabaseSchema: dbschema.Current, TargetDatabase: "original_reference", TargetClusterID: "12345678", CheckedAt: at, CheckedBy: "reference_inspector", Tables: 1, DataVerified: true}
	return ReviewSource{SchemaVersion: 3, Kind: "noc.recovery-review-source", ID: "40000000-0000-4000-8000-000000000010", Scope: ReviewScope, InstallationID: i.InstallationID, DatabaseSchema: dbschema.Current, RecoveryID: "40000000-0000-4000-8000-000000000011", RecoveryStartedAt: at, GateReceiptSHA256: h, BackupID: backupFixture().ID, BackupSHA256: h, InstallationManifestSHA256: h, RestoreID: "40000000-0000-4000-8000-000000000012", RestoreManifestSHA256: h, PreservationManifestSHA256: h, PreservationRestoreSHA256: h, CurrentSnapshotVerified: true, StorageID: "40000000-0000-4000-8000-000000000013", StorageManifestSHA256: h, StorageKeyID: h, TargetDatabase: "isolated", TargetClusterID: "12345678", CapturedAt: at, CapturedBy: "review_owner", Reason: "Independent metadata review", Workspaces: []ReviewedWorkspace{{CurrentWorkspace: i.Workspaces[0], TargetState: "suspended", TargetVersion: 2, TargetCursor: 5, AccessReceiptID: "40000000-0000-4000-8000-000000000014", AccessReceiptSHA256: h, EvidenceReceiptID: "40000000-0000-4000-8000-000000000015", EvidenceReceiptSHA256: h}}, Data: backupFixture().Data, OriginalRows: OriginalRowsCheck{Scope: OriginalRowsScope, Reference: reference, Tables: 1, OriginalRows: 1, Prefixes: []RetainedPrefix{}, ContentVerified: true}}
}

func TestRestoreSignatureIndependentTrustBackupBindingAndProvenance(t *testing.T) {
	s, b := restoreFixture(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealRestore(s, b, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyRestore(raw, pub, evidence.Hash(raw), b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(b); err != nil {
		t.Fatal(err)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err = VerifyRestore(raw, other, evidence.Hash(raw), b, time.Now()); err == nil {
		t.Fatal("untrusted inspection key")
	}
	if _, err = VerifyRestore(raw, pub, evidence.Hash([]byte("old")), b, time.Now()); err == nil {
		t.Fatal("stale independent digest")
	}
	if _, err = VerifyReview(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("inspection replayed as review")
	}
	v.Payload.TargetDatabase = "changed"
	if _, err = v.Authenticated(b); err == nil {
		t.Fatal("mutated verified inspection")
	}
	if _, err = (VerifiedRestore{Payload: s, SHA256: evidence.Hash(raw)}).Authenticated(b); err == nil {
		t.Fatal("fabricated provenance")
	}
	b.Payload.ID = s.ID
	if _, err = VerifyRestore(raw, pub, evidence.Hash(raw), b, time.Now()); err == nil {
		t.Fatal("changed verified backup")
	}
}
func TestRestoreRejectsUnisolatedIncompleteAndChronologicallyInvalidSources(t *testing.T) {
	s, b := restoreFixture(t)
	for name, edit := range map[string]func(*RestoreCheck){
		"legacy no id":      func(s *RestoreCheck) { s.ID = "" },
		"same target":       func(s *RestoreCheck) { s.TargetDatabase = b.Payload.Database },
		"backup digest":     func(s *RestoreCheck) { s.BackupSHA256 = strings.Repeat("f", 64) },
		"table census":      func(s *RestoreCheck) { s.Tables++ },
		"unverified":        func(s *RestoreCheck) { s.DataVerified = false },
		"released":          func(s *RestoreCheck) { s.ReleaseSupported = true },
		"claimed execution": func(s *RestoreCheck) { s.RestoreExecuted = true },
		"pre backup":        func(s *RestoreCheck) { s.CheckedAt = time.Now().Add(-2 * time.Hour).Format(time.RFC3339Nano) },
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			edit(&changed)
			if err := changed.MatchesBackup(b); err == nil {
				t.Fatal("invalid original inspection accepted")
			}
		})
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	s.CheckedAt = time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	if _, err := SealRestore(s, b, priv, time.Now()); err == nil {
		t.Fatal("future inspection sealed")
	}
	raw, err := seal("noc.logical-restore-manifest", s, priv, time.Now().Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyRestore(raw, pub, evidence.Hash(raw), b, time.Now().Add(2*time.Hour)); err == nil {
		t.Fatal("inspection after signing")
	}
}
func TestReviewSignatureTrustDomainAndPrivateProvenance(t *testing.T) {
	s := reviewFixture()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealReview(s, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyReview(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err = VerifyReview(raw, other, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("wrong trust key")
	}
	if _, err = VerifyReview(raw, pub, evidence.Hash([]byte("old")), time.Now()); err == nil {
		t.Fatal("wrong independent digest")
	}
	if _, err = VerifyInstallation(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("review replayed as installation")
	}
	v.Payload.Workspaces[0].TargetCursor++
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("mutable wrapper accepted")
	}
	if _, err = (VerifiedReview{Payload: s, SHA256: evidence.Hash(raw)}).Authenticated(); err == nil {
		t.Fatal("fabricated review")
	}
	var e envelope
	if err = json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	e.Kind = "noc.logical-backup-manifest"
	e.Signature = encodeSignature(priv, e)
	changed, _ := json.Marshal(e)
	if _, err = VerifyReview(changed, pub, evidence.Hash(changed), time.Now()); err == nil {
		t.Fatal("correctly signed wrong domain")
	}
}
func TestReviewRejectsIncompleteCensusAuthorityReleaseAndAmbiguousPayloads(t *testing.T) {
	for name, edit := range map[string]func(*ReviewSource){
		"scope":               func(s *ReviewSource) { s.Scope = "full_content_recovery" },
		"release":             func(s *ReviewSource) { s.ReleaseSupported = true },
		"empty census":        func(s *ReviewSource) { s.Workspaces = nil },
		"duplicate workspace": func(s *ReviewSource) { s.Workspaces = append(s.Workspaces, s.Workspaces[0]) },
		"duplicate receipt":   func(s *ReviewSource) { s.Workspaces[0].EvidenceReceiptID = s.Workspaces[0].AccessReceiptID },
		"advanced cursor":     func(s *ReviewSource) { s.Workspaces[0].TargetCursor = s.Workspaces[0].SourceCursor + 1 },
		"active workspace":    func(s *ReviewSource) { s.Workspaces[0].TargetState = "active" },
		"active credential":   func(s *ReviewSource) { s.Fence.ActiveCredentials = 1 },
		"negative fence":      func(s *ReviewSource) { s.Fence.UnfencedJobs = -1 },
		"future gate":         func(s *ReviewSource) { s.RecoveryStartedAt = time.Now().Add(time.Hour).Format(time.RFC3339Nano) },
		"missing fingerprint": func(s *ReviewSource) { s.Data.Tables = nil },
	} {
		t.Run(name, func(t *testing.T) {
			s := reviewFixture()
			edit(&s)
			if s.Validate() == nil {
				t.Fatal("invalid review accepted")
			}
		})
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealReview(reviewFixture(), priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{`{"schema_version":1,`, `{"unknown":true,`} {
		changed := append([]byte(prefix), raw[1:]...)
		if _, err = VerifyReview(changed, pub, evidence.Hash(changed), time.Now()); err == nil {
			t.Fatal("ambiguous review")
		}
	}
	var e envelope
	json.Unmarshal(raw, &e)
	e.Payload = append([]byte(`{"scope":"duplicate",`), e.Payload[1:]...)
	e.PayloadSHA256 = evidence.Hash(e.Payload)
	e.Signature = encodeSignature(priv, e)
	changed, _ := json.Marshal(e)
	if _, err = VerifyReview(changed, pub, evidence.Hash(changed), time.Now()); err == nil {
		t.Fatal("nested duplicate accepted")
	}
}
func TestReviewBindsCaptureToSigningClock(t *testing.T) {
	s := reviewFixture()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	s.CapturedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if _, err := SealReview(s, priv, now); err == nil {
		t.Fatal("future capture sealed")
	}
	raw, err := seal("noc.recovery-review-manifest", s, priv, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyReview(raw, pub, evidence.Hash(raw), now.Add(2*time.Hour)); err == nil {
		t.Fatal("capture after signing accepted")
	}
}
