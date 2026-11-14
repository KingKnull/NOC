package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"noc.local/platform/internal/dbschema"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func originalRowsFixture(t *testing.T) (OriginalRowsCheck, VerifiedBackup) {
	t.Helper()
	b := backupFixture()
	h := evidence.Hash([]byte("raw rows fixture"))
	b.Data.Tables = []TableProof{{Name: "audit_records", Rows: 2, SHA256: h}, {Name: "jobs", Rows: 2, SHA256: h}, {Name: "recovery_access_receipts", Rows: 0, SHA256: h}, {Name: "recovery_evidence_receipts", Rows: 0, SHA256: h}, {Name: "workspace_lifecycle", Rows: 1, SHA256: h}, {Name: "workspaces", Rows: 1, SHA256: h}}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealBackup(b, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyBackup(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r := RestoreCheck{SchemaVersion: 1, Kind: "noc.logical-restore-check", ID: "40000000-0000-4000-8000-000000000091", BackupID: b.ID, BackupSHA256: v.SHA256, InstallationID: b.InstallationID, DatabaseSchema: dbschema.Current, TargetDatabase: "isolated_original_reference", TargetClusterID: b.ClusterID, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), CheckedBy: "fixture", Tables: 6, DataVerified: true}
	p := []RetainedPrefix{{Name: "audit_records", Rows: 2, Through: b.CompletedAt}, {Name: "recovery_access_receipts", Rows: 0}, {Name: "recovery_evidence_receipts", Rows: 0}, {Name: "workspace_lifecycle", Rows: 1, Through: b.CompletedAt}}
	return OriginalRowsCheck{Scope: OriginalRowsScope, Reference: r, Tables: 6, OriginalRows: 6, Prefixes: p, ContentVerified: true}, v
}
func TestOriginalRowsProofCompletePrefixCensusAndBackupBinding(t *testing.T) {
	s, b := originalRowsFixture(t)
	if err := s.MatchesBackup(b); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*OriginalRowsCheck){
		"missing prefix":         func(s *OriginalRowsCheck) { s.Prefixes = s.Prefixes[:3] },
		"duplicate prefix":       func(s *OriginalRowsCheck) { s.Prefixes = append(s.Prefixes, s.Prefixes[0]) },
		"wrong prefix count":     func(s *OriginalRowsCheck) { s.Prefixes[0].Rows++ },
		"wrong prefix table":     func(s *OriginalRowsCheck) { s.Prefixes[0].Name = "jobs" },
		"invented empty cutoff":  func(s *OriginalRowsCheck) { s.Prefixes[1].Through = s.Reference.CheckedAt },
		"missing cutoff":         func(s *OriginalRowsCheck) { s.Prefixes[0].Through = "" },
		"reference source alias": func(s *OriginalRowsCheck) { s.Reference.TargetDatabase = b.Payload.Database },
		"wrong backup":           func(s *OriginalRowsCheck) { s.Reference.BackupSHA256 = evidence.Hash([]byte("another backup")) },
		"wrong original rows":    func(s *OriginalRowsCheck) { s.OriginalRows++ },
		"unverified contents":    func(s *OriginalRowsCheck) { s.ContentVerified = false },
		"release":                func(s *OriginalRowsCheck) { s.ReleaseSupported = true },
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			changed.Prefixes = append([]RetainedPrefix{}, s.Prefixes...)
			edit(&changed)
			if changed.MatchesBackup(b) == nil {
				t.Fatal("invalid complete original-row assertion accepted")
			}
		})
	}
}
func TestOriginalRowsRejectsFabricatedBackupBeforeTransactions(t *testing.T) {
	_, b := originalRowsFixture(t)
	fabricated := VerifiedBackup{Payload: b.Payload, SHA256: b.SHA256}
	if _, _, err := InspectOriginalRows(context.Background(), nil, nil, fabricated, nil); err == nil {
		t.Fatal("fabricated original reference/backup accepted")
	}
}
