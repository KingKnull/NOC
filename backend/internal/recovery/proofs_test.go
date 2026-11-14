package recovery

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"noc.local/platform/internal/dbschema"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func encodeSignature(key ed25519.PrivateKey, e envelope) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, signingMessage(e)))
}

func backupFixture() BackupSource {
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	return BackupSource{SchemaVersion: 1, Kind: "noc.logical-backup-source", ID: "10000000-0000-4000-8000-000000000001", InstallationID: "20000000-0000-4000-8000-000000000001", DatabaseSchema: dbschema.Current, Database: "source", ClusterID: "12345678", PostgreSQLVersion: 170000, WALAtSnapshot: "0/ABCD", StartedAt: at, CompletedAt: at, CapturedBy: "backup_owner", ArchiveSHA256: evidence.Hash([]byte("archive")), ArchiveSize: 123, Workspaces: []WorkspaceProof{{ID: "30000000-0000-4000-8000-000000000001", Name: "Core", State: "active", Version: 1}}, Data: DatabaseProof{SchemaSHA256: evidence.Hash([]byte("schema")), Tables: []TableProof{{Name: "workspaces", Rows: 1, SHA256: evidence.Hash([]byte("rows"))}}}}
}
func installationFixture() InstallationSource {
	s := backupFixture()
	return InstallationSource{SchemaVersion: 1, Kind: "noc.installation-recovery-source", ID: s.ID, InstallationID: s.InstallationID, DatabaseSchema: dbschema.Current, CapturedAt: s.CompletedAt, CapturedBy: s.CapturedBy, Reason: "Current complete baseline", Workspaces: []CurrentWorkspace{{WorkspaceProof: s.Workspaces[0], CheckpointSHA256: s.ArchiveSHA256, PayloadSHA256: s.Data.SchemaSHA256, CaptureID: s.ID, CapturedAt: s.StartedAt, CheckpointKeyID: s.Data.SchemaSHA256, SourceCursor: 10}}}
}

func TestFullRecoveryArtifactsRequireCurrentDatabaseSchema(t *testing.T) {
	for _, version := range []int{18, 19, 20, 22} {
		backup := backupFixture()
		backup.DatabaseSchema = version
		if err := backup.Validate(); err == nil {
			t.Fatalf("backup schema %d was accepted without a declared full-restore contract", version)
		}
		installation := installationFixture()
		installation.DatabaseSchema = version
		if err := installation.Validate(); err == nil {
			t.Fatalf("installation schema %d was accepted as current", version)
		}
	}
}

func TestBackupSignatureTrustAndPrivateProvenance(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	raw, err := SealBackup(backupFixture(), priv, now)
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyBackup(raw, pub, evidence.Hash(raw), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	v.Payload.Workspaces[0].State = "suspended"
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("mutated verified source accepted")
	}
	fabricated := VerifiedBackup{Payload: backupFixture(), SHA256: evidence.Hash(raw)}
	if _, err = fabricated.Authenticated(); err == nil {
		t.Fatal("fabricated verified wrapper accepted")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err = VerifyBackup(raw, other, evidence.Hash(raw), now); err == nil {
		t.Fatal("untrusted key accepted")
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash([]byte("old")), now); err == nil {
		t.Fatal("wrong independent digest accepted")
	}
	var e envelope
	json.Unmarshal(raw, &e)
	e.PayloadSHA256 = evidence.Hash([]byte("tamper"))
	changed, _ := json.Marshal(e)
	if _, err = VerifyBackup(changed, pub, evidence.Hash(changed), now); err == nil {
		t.Fatal("signature tamper accepted")
	}
}
func TestInstallationSignatureDomainAndProvenance(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	raw, err := SealInstallation(installationFixture(), priv, now)
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyInstallation(raw, pub, evidence.Hash(raw), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), now); err == nil {
		t.Fatal("installation signature replayed as backup")
	}
	v.Payload.Workspaces[0].SourceCursor++
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("changed checkpoint binding accepted")
	}
	if _, err = (VerifiedInstallation{Payload: installationFixture(), SHA256: evidence.Hash(raw)}).Authenticated(); err == nil {
		t.Fatal("fabricated installation proof accepted")
	}
}
func TestRecoveryProofRejectsDuplicateUnknownAndUnboundPayload(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	raw, _ := SealBackup(backupFixture(), priv, now)
	var e envelope
	json.Unmarshal(raw, &e)
	unknown := append([]byte(`{"unknown":true,`), raw[1:]...)
	duplicate := append([]byte(`{"schema_version":1,`), raw[1:]...)
	e.Payload = append([]byte(`{"database_schema":20,`), e.Payload[1:]...)
	nested, _ := json.Marshal(e)
	for _, r := range [][]byte{unknown, duplicate, nested} {
		if _, err := VerifyBackup(r, pub, evidence.Hash(r), now); err == nil {
			t.Fatal("ambiguous proof accepted")
		}
	}
	e.Payload, _ = evidence.Canonical(backupFixture())
	e.PayloadSHA256 = strings.Repeat("0", 64)
	e.Signature = ""
	resign := func() { e.Signature = encodeSignature(priv, e) }
	resign()
	bad, _ := json.Marshal(e)
	if _, err := VerifyBackup(bad, pub, evidence.Hash(bad), now); err == nil {
		t.Fatal("signed unbound payload accepted")
	}
}
func TestRecoveryProofClockBinding(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now().UTC()
	s := backupFixture()
	s.CompletedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if _, err := SealBackup(s, priv, now); err == nil {
		t.Fatal("future source sealed")
	}
	// Bypass the typed sealer to exercise validation of a correctly signed but
	// inconsistent source/signature clock relationship.
	raw, err := seal("noc.logical-backup-manifest", s, priv, now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), now.Add(2*time.Hour)); err == nil {
		t.Fatal("source after signing accepted")
	}
	raw, _ = SealBackup(backupFixture(), priv, now.Add(time.Hour))
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), now); err == nil {
		t.Fatal("future signature accepted")
	}
	ins := installationFixture()
	ins.CapturedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if _, err = SealInstallation(ins, priv, now); err == nil {
		t.Fatal("future installation sealed")
	}
	raw, _ = seal("noc.installation-recovery-manifest", ins, priv, now.Add(-time.Hour))
	if _, err = VerifyInstallation(raw, pub, evidence.Hash(raw), now.Add(2*time.Hour)); err == nil {
		t.Fatal("inconsistent installation clock accepted")
	}
}
func TestBackupCompleteCensusAndFingerprintBounds(t *testing.T) {
	tests := map[string]func(*BackupSource){
		"schema":           func(s *BackupSource) { s.DatabaseSchema = 19 },
		"pg":               func(s *BackupSource) { s.PostgreSQLVersion = 180000 },
		"census empty":     func(s *BackupSource) { s.Workspaces = nil },
		"census duplicate": func(s *BackupSource) { s.Workspaces = append(s.Workspaces, s.Workspaces[0]) },
		"tables missing":   func(s *BackupSource) { s.Data.Tables = nil },
		"tables duplicate": func(s *BackupSource) { s.Data.Tables = append(s.Data.Tables, s.Data.Tables[0]) },
		"aggregate rows": func(s *BackupSource) {
			s.Data.Tables = []TableProof{{Name: "a", Rows: MaxRows, SHA256: s.ArchiveSHA256}, {Name: "b", Rows: 1, SHA256: s.ArchiveSHA256}}
		},
		"archive size":  func(s *BackupSource) { s.ArchiveSize = MaxArchiveBytes + 1 },
		"archive clock": func(s *BackupSource) { s.CompletedAt = "2020-01-01T00:00:00Z" },
		"archive floor": func(s *BackupSource) { s.Workspaces[0].State = "archived" },
		"table name":    func(s *BackupSource) { s.Data.Tables[0].Name = "foo;drop table workspaces" },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			s := backupFixture()
			edit(&s)
			if err := s.Validate(); err == nil {
				t.Fatal("invalid proof accepted")
			}
		})
	}
}
func TestInstallationCompleteCheckpointIndex(t *testing.T) {
	s := installationFixture()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	index := CheckpointIndex{SchemaVersion: 1, Workspaces: []IndexEntry{{WorkspaceID: s.Workspaces[0].ID, CheckpointSHA256: s.Workspaces[0].CheckpointSHA256}}}
	if err := index.Validate(); err != nil {
		t.Fatal(err)
	}
	index.Workspaces = append(index.Workspaces, index.Workspaces[0])
	if err := index.Validate(); err == nil {
		t.Fatal("duplicate workspace index accepted")
	}
	index.Workspaces = nil
	if err := index.Validate(); err == nil {
		t.Fatal("empty index accepted")
	}
	s.Workspaces = append(s.Workspaces, s.Workspaces[0])
	if err := s.Validate(); err == nil {
		t.Fatal("duplicate installation workspace accepted")
	}
	s = installationFixture()
	s.Workspaces[0].CapturedAt = time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	if err := s.Validate(); err == nil {
		t.Fatal("checkpoint newer than capture accepted")
	}
}
