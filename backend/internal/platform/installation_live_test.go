package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/url"
	"noc.local/platform/internal/dbschema"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func TestInstallationLivePGXCensusStoredCaptureAndCurrentAccess(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; live complete installation census unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("test server connection failed")
	}
	defer admin.Close(ctx)
	name := "noc_installation_" + Token()[:12]
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error("disposable installation cleanup failed")
		}
	}()
	u.Path = "/" + name
	u.RawPath = ""
	q := u.Query()
	q.Del("dbname")
	q.Del("database")
	u.RawQuery = q.Encode()
	targetDSN := u.String()
	cfg, err := pgx.ParseConfig(targetDSN)
	if err != nil || cfg.Database != name {
		t.Fatal("test database override; no migration attempted")
	}
	conn, err := pgx.Connect(ctx, targetDSN)
	if err != nil {
		t.Fatal("disposable database connection failed")
	}
	defer conn.Close(ctx)
	var actual string
	if err = conn.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != name {
		t.Fatal("resolved disposable database differs; no writes attempted")
	}
	if err = Migrate(ctx, targetDSN, "", ""); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	f := newFixture(t)
	f.evidenceBaseline(t)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Current complete live installation"}, 0, ID()))
	p := source.Payload
	p.DatabaseSchema = dbschema.Current
	if err = conn.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&p.InstallationID); err != nil {
		t.Fatal(err)
	}
	source, err = evidence.NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO workspaces(id,name) VALUES($1,$2)", p.Workspace.ID, p.Workspace.Name)
	exec("INSERT INTO ui_cursors(workspace_id,cursor) VALUES($1,$2)", p.Workspace.ID, p.SourceCursor)
	exec("INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", p.Workspace.ID, f.connector)
	exec("INSERT INTO connector_credentials(workspace_id,connector_id,token_hash,active) VALUES($1,$2,'revoked-fixture',false)", p.Workspace.ID, f.connector)
	for _, m := range p.Members {
		f.auth.mu.Lock()
		user := f.auth.Users[m.UserID]
		f.auth.mu.Unlock()
		exec("INSERT INTO users(id,username,name,issuer,subject,active) VALUES($1,$2,$3,$4,$5,$6)", user.ID, user.Username, user.Name, user.Issuer, user.Subject, user.Active)
		exec("INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,$3,$4)", m.UserID, p.Workspace.ID, m.Role, Marshal(m.Sites))
	}
	at, _ := time.Parse(time.RFC3339Nano, p.CapturedAt)
	exec("INSERT INTO evidence_checkpoints(workspace_id,id,payload_hash,source_cursor,captured_at,data) VALUES($1,$2,$3,$4,$5,$6)", p.Workspace.ID, p.CaptureID, source.PayloadSHA256, p.SourceCursor, at, Marshal(source))
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := evidence.Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err = evidence.Write(filepath.Join(directory, p.Workspace.ID+".json"), raw); err != nil {
		t.Fatal(err)
	}
	index := recovery.CheckpointIndex{SchemaVersion: 1, Workspaces: []recovery.IndexEntry{{WorkspaceID: p.Workspace.ID, CheckpointSHA256: evidence.Hash(raw)}}}
	manifest, err := CaptureInstallation(ctx, targetDSN, directory, index, pub, "Current live census")
	if err != nil || len(manifest.Workspaces) != 1 {
		t.Fatal("exact current capture failed", err)
	}
	exec("UPDATE ui_cursors SET cursor=cursor+50 WHERE workspace_id=$1", p.Workspace.ID)
	if _, err = CaptureInstallation(ctx, targetDSN, directory, index, pub, "Unrelated traffic"); err != nil {
		t.Fatal("unrelated cursor invalidated current access/controls", err)
	}
	extra := ID()
	exec("INSERT INTO workspaces(id,name) VALUES($1,'Unindexed current domain')", extra)
	if _, err = CaptureInstallation(ctx, targetDSN, directory, index, pub, "Missing domain"); err == nil || !strings.Contains(err.Error(), "complete current workspace census") {
		t.Fatal("unindexed workspace accepted", err)
	}
	exec("DELETE FROM workspaces WHERE id=$1", extra)
	exec("UPDATE memberships SET active=false WHERE workspace_id=$1 AND user_id=$2", p.Workspace.ID, p.Members[0].UserID)
	if _, err = CaptureInstallation(ctx, targetDSN, directory, index, pub, "Revoked current member"); err == nil || !strings.Contains(err.Error(), "current access/retention/ledger differs") {
		t.Fatal("stale access proof accepted", err)
	}
	t.Run("signed fixture review read-only and fresh drift", func(t *testing.T) {
		// This subtest executes real pgx review plumbing using independently
		// signed METADATA FIXTURES. It performs no pg_dump, encryption or restore
		// and cannot qualify archive provenance, isolated restore or custody.
		exec("UPDATE memberships SET active=true WHERE workspace_id=$1 AND user_id=$2", p.Workspace.ID, p.Members[0].UserID)
		exec("UPDATE ui_cursors SET cursor=$2 WHERE workspace_id=$1", p.Workspace.ID, p.SourceCursor)
		snapshot := func() recovery.DatabaseProof {
			t.Helper()
			tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			data, err := recovery.FingerprintDatabase(ctx, tx)
			if err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			return data
		}
		var cluster string
		if err = conn.QueryRow(ctx, "SELECT system_identifier::text FROM pg_control_system()").Scan(&cluster); err != nil {
			t.Fatal(err)
		}
		w := manifest.Workspaces[0].WorkspaceProof
		bSource := recovery.BackupSource{SchemaVersion: 1, Kind: "noc.logical-backup-source", ID: ID(), InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, Database: "synthetic_origin_no_pg_dump", ClusterID: cluster, PostgreSQLVersion: 170000, WALAtSnapshot: "0/A", StartedAt: Stamp(time.Now().Add(-time.Minute)), CompletedAt: Stamp(time.Now()), CapturedBy: "live_metadata_fixture", ArchiveSHA256: evidence.Hash([]byte("NOT A BACKUP: signed metadata fixture")), ArchiveSize: 100, Workspaces: []recovery.WorkspaceProof{w}, Data: snapshot()}
		bRaw, err := recovery.SealBackup(bSource, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		backup, err := recovery.VerifyBackup(bRaw, pub, evidence.Hash(bRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		check, err := recovery.InspectRestoredBackup(ctx, targetDSN, backup)
		if err != nil {
			t.Fatal(err)
		}
		rRaw, err := recovery.SealRestore(check, backup, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		restored, err := recovery.VerifyRestore(rRaw, pub, evidence.Hash(rRaw), backup, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		iRaw, err := recovery.SealInstallation(manifest, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		installation, err := recovery.VerifyInstallation(iRaw, pub, evidence.Hash(iRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		sSource := recovery.StorageSource{SchemaVersion: 1, Kind: "noc.encrypted-backup-source", ID: ID(), InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, BackupID: bSource.ID, BackupManifestSHA256: backup.SHA256, ArchiveSHA256: bSource.ArchiveSHA256, ArchiveSize: 100, CiphertextSHA256: evidence.Hash([]byte("NO ENCRYPTION: signed metadata fixture")), CiphertextSize: 120, Encryption: recovery.StorageEncryption, StorageKeyID: evidence.Hash([]byte("synthetic key identity")), ProtectedAt: Stamp(time.Now()), ProtectedBy: "live_metadata_fixture", Reason: "Review plumbing only; no storage encryption executed"}
		sRaw, err := recovery.SealStorage(sSource, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		storage, err := recovery.VerifyStorage(sRaw, pub, evidence.Hash(sRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		// Actual original reference is a disposable physical TEMPLATE clone of
		// this fixture database. Backup/storage origins remain explicitly synthetic;
		// this exercises row-reference plumbing, not archive or crypto provenance.
		referenceName := "noc_installation_reference_" + Token()[:12]
		referenceQuoted := pgx.Identifier{referenceName}.Sanitize()
		if err = conn.Close(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err = admin.Exec(ctx, "CREATE DATABASE "+referenceQuoted+" TEMPLATE "+quoted); err != nil {
			t.Fatal(err)
		}
		defer func() {
			clean, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if _, err := admin.Exec(clean, "DROP DATABASE "+referenceQuoted+" WITH (FORCE)"); err != nil {
				t.Error("disposable original reference cleanup failed")
			}
		}()
		referenceURL := *u
		referenceURL.Path, referenceURL.RawPath = "/"+referenceName, ""
		referenceConfig, err := pgx.ParseConfig(referenceURL.String())
		if err != nil || referenceConfig.Database != referenceName {
			t.Fatal("reference database override")
		}
		conn, err = pgx.Connect(ctx, targetDSN)
		if err != nil {
			t.Fatal("disposable current target reopen failed")
		}
		defer conn.Close(ctx)
		v, err := evidence.Verify(raw, pub, evidence.Hash(raw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = QuarantineRecovery(ctx, targetDSN, v, "Disposable signed review fixture"); err != nil {
			t.Fatal(err)
		}
		if _, err = ReconcileRecoveryAccess(ctx, targetDSN, v, "Restrictive current access"); err != nil {
			t.Fatal(err)
		}
		if _, err = ReconcileRecoveryEvidence(ctx, targetDSN, v, "Current retained metadata"); err != nil {
			t.Fatal(err)
		}
		preservation, preservationRestore := reviewPreservationFixture(t, backup, installation, check)
		inputs := ReviewInputs{Backup: backup, Installation: installation, Restore: restored, Storage: storage, Preservation: preservation, PreservationRestore: preservationRestore, ReferenceDSN: referenceURL.String()}
		before := snapshot()
		reviewSource, err := CaptureRecoveryReview(ctx, targetDSN, inputs, directory, pub, "Read-only live metadata fixture review")
		if err != nil {
			t.Fatal(err)
		}
		if err = ValidateReviewOrigins(reviewSource, inputs, directory, pub); err != nil {
			t.Fatal(err)
		}
		after := snapshot()
		a, _ := evidence.Canonical(before)
		b, _ := evidence.Canonical(after)
		if string(a) != string(b) {
			t.Fatal("read-only review changed database")
		}
		reviewRaw, err := recovery.SealReview(reviewSource, priv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		review, err := recovery.VerifyReview(reviewRaw, pub, evidence.Hash(reviewRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = CheckRecoveryReview(ctx, targetDSN, review, inputs, directory, pub); err != nil {
			t.Fatal(err)
		}
		exec("UPDATE recovery_access_receipts SET receipt=receipt||jsonb_build_object('reason','Privileged receipt rewrite') WHERE workspace_id=$1", p.Workspace.ID)
		if _, err = CheckRecoveryReview(ctx, targetDSN, review, inputs, directory, pub); err == nil {
			t.Fatal("fresh check accepted changed target evidence")
		}
	})
}
