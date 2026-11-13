package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

// Real pg_dump/pg_restore test, not a signed archive or transport fixture. The
// dedicated server and binaries are required; all writes use disposable DBs.
func TestPreservationLivePGXCurrentHoldsSharedSnapshotRawRestoreAndTamper(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; real current-content archive/restore remains unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("test server connection failed")
	}
	defer admin.Close(ctx)
	names := []string{"noc_preserve_source_" + Token()[:12], "noc_preserve_target_" + Token()[:12], "noc_preserve_reference_" + Token()[:12]}
	conns := map[string]*pgx.Conn{}
	dsns := map[string]string{}
	for _, name := range names {
		quoted := pgx.Identifier{name}.Sanitize()
		if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			clean, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if c := conns[name]; c != nil {
				c.Close(clean)
			}
			if _, err := admin.Exec(clean, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
				t.Error("disposable preservation DB cleanup failed")
			}
		}()
		copyURL := *u
		copyURL.Path = "/" + name
		copyURL.RawPath = ""
		q := copyURL.Query()
		q.Del("dbname")
		q.Del("database")
		copyURL.RawQuery = q.Encode()
		cfg, err := pgx.ParseConfig(copyURL.String())
		if err != nil || cfg.Database != name {
			t.Fatal("disposable database override; no writes attempted")
		}
		conn, err := pgx.Connect(ctx, copyURL.String())
		if err != nil {
			t.Fatal("disposable database connection failed")
		}
		conns[name] = conn
		dsns[name] = copyURL.String()
		var actual string
		if err = conn.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != name {
			t.Fatal("resolved disposable DB differs; no writes attempted")
		}
	}
	source, target := conns[names[0]], conns[names[1]]
	if err = Migrate(ctx, dsns[names[0]], "", ""); err != nil {
		t.Fatal(err)
	}
	execSource := func(sql string, args ...any) {
		t.Helper()
		if _, err := source.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var iid string
	if err = source.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&iid); err != nil {
		t.Fatal(err)
	}
	owner, incident, note := ID(), ID(), ID()
	execSource("INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'content-owner','Content owner','local','content-owner')", owner)
	checkpointDirectory := t.TempDir()
	index := recovery.CheckpointIndex{SchemaVersion: 1, Workspaces: []recovery.IndexEntry{}}
	checkpointPublic, checkpointPrivate, _ := ed25519.GenerateKey(rand.Reader)
	var firstWorkspace string
	for n := 1; n <= 2; n++ {
		ws := fmt.Sprintf("81000000-0000-4000-8000-%012d", n)
		if n == 1 {
			firstWorkspace = ws
		}
		name := fmt.Sprintf("Held domain %d", n)
		execSource("INSERT INTO workspaces(id,name) VALUES($1,$2)", ws, name)
		execSource("INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'admin')", owner, ws)
		execSource("INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,'fixture','preservation.original','original','{\"original_evidence\":\"retained raw content\"}')", ws, ID())
		at := Stamp(time.Now())
		hold := evidence.Record{"id": ID(), "version": 1, "state": "active", "target_kind": "workspace", "target_id": ws, "case_ref": "LOCAL-PRESERVE-20", "reason": "Preserve complete evidence", "placed_by": owner, "placed_at": at, "created_at": at, "updated_at": at}
		if n == 1 {
			hold["target_kind"] = "incident"
			hold["target_id"] = incident
			execSource("INSERT INTO incidents(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, incident, Marshal(Object{"summary": "Raw held incident content", "status": "in_progress", "nested": Object{"local_case": "LOCAL-RAW-20"}}))
			execSource("INSERT INTO incident_updates(workspace_id,id,incident_id,author,audience,body) VALUES($1,$2,$3,'Content owner','restricted','Original held private note')", ws, note, incident)
		}
		execSource("INSERT INTO retention_holds(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, evidence.Text(hold, "id"), Marshal(hold))
		p := evidence.Payload{SchemaVersion: 1, DatabaseSchema: 20, InstallationID: iid, CaptureID: ID(), CapturedAt: at, CapturedBy: owner, Reason: "Full current preservation checkpoint", SourceCursor: 0, Workspace: evidence.Workspace{ID: ws, Name: name, State: "active", Version: 1}, Members: []evidence.Member{{UserID: owner, IdentityHash: evidence.IdentityHash("local", "content-owner"), Active: true, Role: "admin", Sites: []string{}}}, Credentials: []evidence.Credential{}, Policies: []evidence.Record{}, Holds: []evidence.Record{hold}, Runs: []evidence.Record{}, History: []evidence.Record{}, Ledger: []evidence.Record{}}
		captured, err := evidence.NewSource(p)
		if err != nil {
			t.Fatal(err)
		}
		timeAt, _ := time.Parse(time.RFC3339Nano, at)
		execSource("INSERT INTO evidence_checkpoints(workspace_id,id,payload_hash,source_cursor,captured_at,data) VALUES($1,$2,$3,0,$4,$5)", ws, p.CaptureID, captured.PayloadSHA256, timeAt, Marshal(captured))
		raw, err := evidence.Seal(captured, checkpointPrivate, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err = evidence.Write(filepath.Join(checkpointDirectory, ws+".json"), raw); err != nil {
			t.Fatal(err)
		}
		index.Workspaces = append(index.Workspaces, recovery.IndexEntry{WorkspaceID: ws, CheckpointSHA256: evidence.Hash(raw)})
	}
	iSource, err := CaptureInstallation(ctx, dsns[names[0]], checkpointDirectory, index, checkpointPublic, "Current preservation installation")
	if err != nil {
		t.Fatal(err)
	}
	iPub, iPriv, _ := ed25519.GenerateKey(rand.Reader)
	iRaw, err := recovery.SealInstallation(iSource, iPriv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	i, err := recovery.VerifyInstallation(iRaw, iPub, evidence.Hash(iRaw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	current, checkpoints, err := preservationCheckpoints(i, checkpointDirectory, checkpointPublic)
	if err != nil {
		t.Fatal(err)
	}
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	directory := filepath.Join(t.TempDir(), "archive")
	inspect := func(ctx context.Context, tx pgx.Tx, b recovery.BackupSource) (recovery.PreservationContext, error) {
		witness, err := capturePreservationSnapshot(ctx, tx, b, current, checkpoints, i.SHA256, "Real shared-snapshot preservation test")
		if err != nil {
			return witness, err
		}
		// Later commits must not enter the archive whose source was just checked.
		if _, err = source.Exec(ctx, "UPDATE incident_updates SET body='Later source commit outside preserved snapshot' WHERE workspace_id=$1 AND id=$2", firstWorkspace, note); err != nil {
			return witness, err
		}
		return witness, nil
	}
	captured, err := recovery.CapturePreservationBackup(ctx, dsns[names[0]], recovery.BackupOptions{Directory: directory, PGBin: bin}, inspect)
	if err != nil {
		t.Fatal(err)
	}
	bPub, bPriv, _ := ed25519.GenerateKey(rand.Reader)
	bRaw, err := recovery.SealBackup(captured.Backup, bPriv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err := recovery.VerifyBackup(bRaw, bPub, evidence.Hash(bRaw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pPub, pPriv, _ := ed25519.GenerateKey(rand.Reader)
	pRaw, err := recovery.SealPreservation(captured, b, i, pPriv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p, err := recovery.VerifyPreservation(pRaw, pPub, evidence.Hash(pRaw), b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidatePreservationOrigins(captured, b, i, checkpointDirectory, checkpointPublic); err != nil {
		t.Fatal(err)
	}
	// A stale current access manifest must fail before archive publication.
	execSource("UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2", firstWorkspace, owner)
	denied := filepath.Join(t.TempDir(), "stale-current")
	if _, err = CapturePreservation(ctx, dsns[names[0]], recovery.BackupOptions{Directory: denied, PGBin: bin}, i, checkpointDirectory, checkpointPublic, "Deny stale current access"); err == nil {
		t.Fatal("stale current access captured")
	}
	if _, err = os.Stat(denied); !os.IsNotExist(err) {
		t.Fatal("failed current source left complete/partial archive")
	}
	execSource("UPDATE memberships SET role='admin' WHERE workspace_id=$1 AND user_id=$2", firstWorkspace, owner)
	config, err := pgx.ParseConfig(dsns[names[1]])
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string {
		return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'") + "'"
	}
	service := "[noc_preservation_restore]\nhost=" + quote(config.Host) + "\nport=" + fmt.Sprint(config.Port) + "\nuser=" + quote(config.User) + "\npassword=" + quote(config.Password) + "\ndbname=" + quote(names[1]) + "\n"
	for _, field := range []string{"sslmode", "sslrootcert", "sslcert", "sslkey"} {
		if value := u.Query().Get(field); value != "" {
			service += field + "=" + quote(value) + "\n"
		}
	}
	service += "[noc_preservation_reference]\n" + strings.ReplaceAll(strings.SplitN(service, "\n", 2)[1], quote(names[1]), quote(names[2]))
	servicePath := filepath.Join(t.TempDir(), "pg_service.conf")
	if err = os.WriteFile(servicePath, []byte(service), 0600); err != nil {
		t.Fatal(err)
	}
	for _, serviceName := range []string{"noc_preservation_restore", "noc_preservation_reference"} {
		restore := exec.CommandContext(ctx, filepath.Join(bin, "pg_restore"), "--dbname=service="+serviceName, "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", filepath.Join(directory, "database.dump"))
		for _, value := range os.Environ() {
			if !strings.HasPrefix(value, "PG") {
				restore.Env = append(restore.Env, value)
			}
		}
		restore.Env = append(restore.Env, "PGSERVICEFILE="+servicePath)
		restore.Stdout = io.Discard
		restore.Stderr = io.Discard
		if err = restore.Run(); err != nil {
			t.Fatal("disposable full preservation pg_restore failed")
		}
	}
	check, err := recovery.InspectPreservedRestore(ctx, dsns[names[1]], p, b, i)
	if err != nil || !check.CurrentSnapshotVerified || check.ReleaseSupported {
		t.Fatal("full restored current content not verified", err)
	}
	var body, audience string
	if err = target.QueryRow(ctx, "SELECT body,audience FROM incident_updates WHERE workspace_id=$1 AND id=$2", firstWorkspace, note).Scan(&body, &audience); err != nil || body != "Original held private note" || audience != "restricted" {
		t.Fatal("raw held note/audience not restored", err)
	}
	inspectPub, inspectPriv, _ := ed25519.GenerateKey(rand.Reader)
	checkRaw, err := recovery.SealPreservationInspection(check, p, b, i, inspectPriv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verifiedInspection, err := recovery.VerifyPreservationInspection(checkRaw, inspectPub, evidence.Hash(checkRaw), p, b, i, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = target.Exec(ctx, "UPDATE incident_updates SET body='Altered after restore' WHERE workspace_id=$1 AND id=$2", firstWorkspace, note); err != nil {
		t.Fatal(err)
	}
	if _, err = recovery.InspectPreservedRestore(ctx, dsns[names[1]], p, b, i); err == nil {
		t.Fatal("held record existence hid altered full body")
	}
	t.Run("actual raw reference quarantine review and old prefix tamper", func(t *testing.T) {
		if _, err = target.Exec(ctx, "UPDATE incident_updates SET body='Original held private note' WHERE workspace_id=$1 AND id=$2", firstWorkspace, note); err != nil {
			t.Fatal(err)
		}
		if _, err = recovery.InspectPreservedRestore(ctx, dsns[names[1]], p, b, i); err != nil {
			t.Fatal(err)
		}
		restorePub, restorePriv, _ := ed25519.GenerateKey(rand.Reader)
		raw, err := recovery.SealRestore(check.Inspection, b, restorePriv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		restored, err := recovery.VerifyRestore(raw, restorePub, evidence.Hash(raw), b, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		// The actual raw backup/restores are exercised. Storage identity is a
		// separately labeled signed fixture: no encryption/custody is executed.
		storagePub, storagePriv, _ := ed25519.GenerateKey(rand.Reader)
		storageSource := recovery.StorageSource{SchemaVersion: 1, Kind: "noc.encrypted-backup-source", ID: ID(), InstallationID: captured.Backup.InstallationID, DatabaseSchema: 20, BackupID: captured.Backup.ID, BackupManifestSHA256: b.SHA256, ArchiveSHA256: captured.Backup.ArchiveSHA256, ArchiveSize: captured.Backup.ArchiveSize, CiphertextSHA256: evidence.Hash([]byte("metadata fixture; no encryption")), CiphertextSize: 100, Encryption: recovery.StorageEncryption, StorageKeyID: evidence.Hash([]byte("metadata fixture key identity")), ProtectedAt: Stamp(time.Now()), ProtectedBy: "live_raw_reference_fixture", Reason: "Storage assertion fixture only"}
		storageRaw, err := recovery.SealStorage(storageSource, storagePriv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		storage, err := recovery.VerifyStorage(storageRaw, storagePub, evidence.Hash(storageRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = QuarantineRecovery(ctx, dsns[names[1]], checkpoints[firstWorkspace], "Actual raw reference review test"); err != nil {
			t.Fatal(err)
		}
		for _, w := range i.Payload.Workspaces {
			v := checkpoints[w.ID]
			if _, err = ReconcileRecoveryAccess(ctx, dsns[names[1]], v, "Current exact access"); err != nil {
				t.Fatal(err)
			}
			if _, err = ReconcileRecoveryEvidence(ctx, dsns[names[1]], v, "Current exact evidence"); err != nil {
				t.Fatal(err)
			}
		}
		inputs := ReviewInputs{Backup: b, Installation: i, Restore: restored, Storage: storage, Preservation: p, PreservationRestore: verifiedInspection, ReferenceDSN: dsns[names[2]]}
		reviewSource, err := CaptureRecoveryReview(ctx, dsns[names[1]], inputs, checkpointDirectory, checkpointPublic, "Complete original raw rows and prefixes")
		if err != nil || !reviewSource.OriginalRows.ContentVerified || len(reviewSource.OriginalRows.Prefixes) != 4 {
			t.Fatal("actual original row review failed", err)
		}
		if err = ValidateReviewOrigins(reviewSource, inputs, checkpointDirectory, checkpointPublic); err != nil {
			t.Fatal(err)
		}
		reviewPub, reviewPriv, _ := ed25519.GenerateKey(rand.Reader)
		reviewRaw, err := recovery.SealReview(reviewSource, reviewPriv, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		review, err := recovery.VerifyReview(reviewRaw, reviewPub, evidence.Hash(reviewRaw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = CheckRecoveryReview(ctx, dsns[names[1]], review, inputs, checkpointDirectory, checkpointPublic); err != nil {
			t.Fatal(err)
		}
		if _, err = target.Exec(ctx, "UPDATE audit_records SET data=data||jsonb_build_object('original_evidence','Altered original content') WHERE action='preservation.original'"); err != nil {
			t.Fatal(err)
		}
		if _, err = CaptureRecoveryReview(ctx, dsns[names[1]], inputs, checkpointDirectory, checkpointPublic, "Reject old prefix rewrite"); err == nil {
			t.Fatal("original audit content replaced with unchanged row count")
		}
		if _, err = conns[names[2]].Exec(ctx, "UPDATE incident_updates SET body='Reference tamper' WHERE workspace_id=$1 AND id=$2", firstWorkspace, note); err != nil {
			t.Fatal(err)
		}
		if _, err = CaptureRecoveryReview(ctx, dsns[names[1]], inputs, checkpointDirectory, checkpointPublic, "Reject changed reference"); err == nil {
			t.Fatal("changed raw reference accepted")
		}
	})

}
