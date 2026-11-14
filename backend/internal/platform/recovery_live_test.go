package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"noc.local/platform/internal/dbschema"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// This test always uses its own disposable database on an explicitly configured
// test server. It never changes a user's application/production database.
func TestRecoveryLivePGXQuarantineAccessRollbackAndRetry(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; live pgx recovery remains unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := "noc_recovery_" + Token()[:12]
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error("test database cleanup failed")
		}
	}()
	u.Path = "/" + name
	u.RawPath = ""
	targetDSN := u.String()
	config, err := pgx.ParseConfig(targetDSN)
	if err != nil || config.Database != name {
		t.Fatal("resolved disposable database differs; migration was not attempted")
	}
	if err = Migrate(ctx, targetDSN, "", ""); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, targetDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	oldBatch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	cleanup := f.retentionRun(t, oldBatch.SnapshotID)
	restore := f.asUser(t, owner)
	cleanup = f.retentionAct(t, "runs", cleanup, "approve")
	f.retentionAct(t, "runs", cleanup, "execute")
	restore()
	f.evidenceBaseline(t)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Live recovery baseline"}, 0, ID()))
	p := source.Payload
	p.DatabaseSchema = dbschema.Current
	p.Members[0].Role = "operator"
	p.Members[0].Sites = []string{"Tripoli DC"}
	p.CapturedBy = p.Members[1].UserID
	var iid string
	if err = conn.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&iid); err != nil {
		t.Fatal(err)
	}
	p.InstallationID = iid
	source, err = evidence.NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := evidence.Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := evidence.Verify(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO workspaces(id,name) VALUES($1,'Recovered')", p.Workspace.ID)
	exec("SELECT set_config('app.workspace_id',$1,false)", p.Workspace.ID)
	exec("INSERT INTO ui_cursors(workspace_id,cursor) VALUES($1,0)", p.Workspace.ID)
	exec("INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", p.Workspace.ID, f.connector)
	var snapshots []Object
	if err = json.Unmarshal(Marshal(p.Runs[0]["manifest"].(map[string]any)["snapshots"]), &snapshots); err != nil {
		t.Fatal(err)
	}
	snapshot := snapshots[0]
	exec("INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count,state,completed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", p.Workspace.ID, oldBatch.SnapshotID, f.connector, oldBatch.ScopeHash, Stamp(oldBatch.ObservedAt), oldBatch.ExpectedCount, Str(snapshot, "state"), Str(snapshot, "completed_at"))
	exec("INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES($1,$2,$3,0,$4,$5)", p.Workspace.ID, oldBatch.SnapshotID, f.connector, Str(objectRows(snapshot, "batches")[0], "payload_hash"), Marshal(oldBatch.Items))
	for _, m := range p.Members {
		f.auth.mu.Lock()
		user := f.auth.Users[m.UserID]
		f.auth.mu.Unlock()
		exec("INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,$3,$4,$5)", user.ID, user.Username, user.Name, user.Issuer, user.Subject)
		exec("INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'admin')", user.ID, p.Workspace.ID)
	}
	extra := ID()
	exec("INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'removed','Removed','local','removed')", extra)
	exec("INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'admin')", extra, p.Workspace.ID)
	exec("INSERT INTO oncall_schedules(workspace_id,id,data,version) VALUES($1,$2,$3,1)", p.Workspace.ID, ID(), Marshal(Object{"primary_id": extra, "secondary_id": p.Members[0].UserID}))
	if _, err = ReconcileRecoveryAccess(ctx, targetDSN, v, "No quarantine yet"); err == nil {
		t.Fatal("access applied before durable quarantine")
	}
	r, err := QuarantineRecovery(ctx, targetDSN, v, "Isolated fixture restore")
	if err != nil || Str(r, "state") != "quarantined" {
		t.Fatal(err, r)
	}
	// A later target cursor blocks access without clearing the earlier fence or
	// committing any membership/receipt changes.
	exec("UPDATE ui_cursors SET cursor=$2 WHERE workspace_id=$1", p.Workspace.ID, p.SourceCursor+1)
	if _, err = ReconcileRecoveryAccess(ctx, targetDSN, v, "Newer target must fail"); err == nil {
		t.Fatal("newer target access applied")
	}
	var active bool
	var role string
	if err = conn.QueryRow(ctx, "SELECT active,role FROM memberships WHERE workspace_id=$1 AND user_id=$2", p.Workspace.ID, extra).Scan(&active, &role); err != nil || !active || role != "admin" {
		t.Fatal("failed reconciliation mutated membership", err)
	}
	exec("UPDATE ui_cursors SET cursor=0 WHERE workspace_id=$1", p.Workspace.ID)
	r, err = ReconcileRecoveryAccess(ctx, targetDSN, v, "Current access review")
	if err != nil || Str(r, "state") != "access_reconciled" || Num(r, "memberships_revoked") != 1 || Num(r, "memberships_restricted") != 1 || r["release_supported"] != false {
		t.Fatal(err, r)
	}
	var sites []string
	if err = conn.QueryRow(ctx, "SELECT active,role,sites FROM memberships WHERE workspace_id=$1 AND user_id=$2", p.Workspace.ID, p.Members[0].UserID).Scan(&active, &role, &sites); err != nil || !active || role != "operator" || len(sites) != 1 || sites[0] != "Tripoli DC" {
		t.Fatal("wrong intersection", err, role, sites)
	}
	if err = conn.QueryRow(ctx, "SELECT active FROM memberships WHERE workspace_id=$1 AND user_id=$2", p.Workspace.ID, extra).Scan(&active); err != nil || active {
		t.Fatal("revocation failed or broke historical membership", err)
	}
	again, err := ReconcileRecoveryAccess(ctx, targetDSN, v, "Retry")
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(again)
	if err != nil || string(a) != string(b) {
		t.Fatal("retry changed receipt", err)
	}
	var carried []byte
	if err = conn.QueryRow(ctx, "SELECT checkpoint FROM recovery_access_receipts WHERE workspace_id=$1", p.Workspace.ID).Scan(&carried); err != nil {
		t.Fatal(err)
	}
	if _, err = evidence.Verify(carried, pub, evidence.Hash(raw), time.Now()); err != nil {
		t.Fatal("carried signed artifact unverifiable", err)
	}
	r, err = ReconcileRecoveryEvidence(ctx, targetDSN, v, "Apply original cleanup and controls")
	if err != nil || Str(r, "state") != "evidence_reconciled" || Num(r, "batches_replayed") != 1 || Num(r, "ledger_entries_imported") != 1 {
		t.Fatal("live evidence replay", err, r)
	}
	var count int
	var runID string
	if err = conn.QueryRow(ctx, "SELECT jsonb_array_length(items),cleanup_run_id::text FROM inventory_batches WHERE workspace_id=$1 AND snapshot_id=$2", p.Workspace.ID, oldBatch.SnapshotID).Scan(&count, &runID); err != nil || count != 0 || runID != evidence.Text(p.Runs[0], "id") {
		t.Fatal("original deletion not enforced", err, count, runID)
	}
	again, err = ReconcileRecoveryEvidence(ctx, targetDSN, v, "Replay retry")
	a, _ = json.Marshal(r)
	b, _ = json.Marshal(again)
	if err != nil || string(a) != string(b) {
		t.Fatal("evidence retry changed receipt", err)
	}
	if _, err = conn.Exec(ctx, "UPDATE workspaces SET state='active' WHERE id=$1", p.Workspace.ID); err == nil {
		t.Fatal("partial access reconciliation released operations")
	}
}
