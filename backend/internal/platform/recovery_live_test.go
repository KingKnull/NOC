package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"noc.local/platform/internal/dbschema"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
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
	f.retentionCreate(t, "holds", Object{"target_kind": "inventory_snapshot", "target_id": oldBatch.SnapshotID, "case_ref": "ORIGINAL-ROW-LAB", "reason": "Protect retained snapshot identity after historical compaction"})
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Live recovery baseline"}, 0, ID()))
	p := source.Payload
	p.DatabaseSchema = dbschema.Current
	p.Members[0].Role = "operator"
	p.Members[0].Sites = []string{"Tripoli DC"}
	p.CapturedBy = p.Members[1].UserID
	// A newer signed retention floor exercises the separate evidence lifecycle
	// transaction and its relational clock linkage during original-row review.
	p.Workspace.RetentionUntil = time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond).Format(time.RFC3339Nano)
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
	exec("INSERT INTO workspaces(id,name) VALUES($1,$2)", p.Workspace.ID, p.Workspace.Name)
	exec("SELECT set_config('app.workspace_id',$1,false)", p.Workspace.ID)
	exec("INSERT INTO ui_cursors(workspace_id,cursor) VALUES($1,0)", p.Workspace.ID)
	for _, c := range *p.TopologyConnectors {
		// This synthetic restored source has the exact signed comparison binding;
		// no profile/connector is invented by the recovery importer.
		exec("INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,$3,1)", p.Workspace.ID, c.ConnectorID, Marshal(Object{"site": c.Site, "state": c.State}))
	}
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
	exec(`ALTER TABLE memberships ADD COLUMN recovery_lab_unknown jsonb NOT NULL DEFAULT '{"retained":"unknown physical column"}'`)
	// Freeze this actual older baseline before quarantine or current controls.
	// TEMPLATE here is a SQL component fixture, not physical archive provenance.
	refName := "noc_original_" + Token()[:12]
	refQuoted := pgx.Identifier{refName}.Sanitize()
	if err = conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+refQuoted+" TEMPLATE "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+refQuoted+" WITH (FORCE)"); err != nil {
			t.Error("original fixture cleanup failed")
		}
	}()
	u.Path = "/" + refName
	refConn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer refConn.Close(ctx)
	conn, err = pgx.Connect(ctx, targetDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	refTx, err := refConn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	if err = recovery.BackupIdentity(ctx, refTx); err != nil {
		t.Fatal(err)
	}
	originalData, err := recovery.FingerprintDatabase(ctx, refTx)
	if err != nil {
		t.Fatal(err)
	}
	if err = refTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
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
	if !t.Run("unrepresented_original_control_json", func(t *testing.T) {
		for _, section := range []string{"policies", "holds", "runs"} {
			var records []evidence.Record
			var table string
			switch section {
			case "policies":
				records, table = p.Policies, "retention_policies"
			case "holds":
				records, table = p.Holds, "retention_holds"
			case "runs":
				records, table = p.Runs, "retention_runs"
			}
			if len(records) == 0 {
				t.Fatal("signed recovery fixture is missing a required control section", section)
			}
			for _, nullValue := range []bool{false, true} {
				name := "value"
				if nullValue {
					name = "null"
				}
				if !t.Run(section+"/"+name, func(t *testing.T) {
					safelyDenied := false
					// Construct an older retained control with an additional physical
					// JSON key. The signed checkpoint deliberately projects that key
					// away. Run dependencies remain valid, and no triggers are disabled.
					older := func(record evidence.Record, section string) Object {
						old := Clone(Object(record))
						version := evidence.Number(record, "version")
						if version > 1 {
							old["version"] = version - 1
						}
						if section == "policies" {
							old["state"] = "draft"
						} else if section == "runs" {
							old["state"] = "approved"
						}
						return old
					}
					if section == "runs" {
						var policy Object
						for _, record := range p.Policies {
							if evidence.Text(record, "id") == evidence.Text(records[0], "policy_id") {
								policy = older(record, "policies")
								break
							}
						}
						if policy == nil {
							t.Fatal("signed run policy dependency missing")
						}
						exec("INSERT INTO retention_policies(workspace_id,id,data,version) VALUES($1,$2,$3,$4)", p.Workspace.ID, Str(policy, "id"), Marshal(policy), Num(policy, "version"))
						defer func() {
							if safelyDenied {
								exec("DELETE FROM retention_policies WHERE workspace_id=$1 AND id=$2", p.Workspace.ID, Str(policy, "id"))
							}
						}()
					}
					old := older(records[0], section)
					old["recovery_lab_unknown_json"] = Object{"retained": "unrepresented original JSON"}
					if nullValue {
						old["recovery_lab_unknown_json"] = nil
					}
					exec("INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,$4)", p.Workspace.ID, Str(old, "id"), Marshal(old), Num(old, "version"))
					defer func() {
						if safelyDenied {
							exec("DELETE FROM "+table+" WHERE workspace_id=$1 AND id=$2", p.Workspace.ID, Str(old, "id"))
						}
					}()
					fingerprint := func() recovery.DatabaseProof {
						t.Helper()
						snapshot, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
						if err != nil {
							t.Fatal(err)
						}
						defer snapshot.Rollback(ctx)
						proof, err := recovery.FingerprintDatabase(ctx, snapshot)
						if err != nil {
							t.Fatal(err)
						}
						return proof
					}
					before := fingerprint()
					_, err := ReconcileRecoveryEvidence(ctx, targetDSN, v, "Refuse unrepresented original retention JSON")
					if err == nil || !strings.Contains(err.Error(), "unrepresented original retention JSON") {
						var survives bool
						if queryErr := conn.QueryRow(ctx, "SELECT data ? 'recovery_lab_unknown_json' FROM "+table+" WHERE workspace_id=$1 AND id=$2", p.Workspace.ID, Str(old, "id")).Scan(&survives); queryErr != nil {
							t.Fatal(queryErr)
						}
						t.Fatalf("unrepresented original JSON was not refused before mutation: err=%v key_survives=%t", err, survives)
					}
					if !reflect.DeepEqual(before, fingerprint()) {
						t.Fatal("JSON refusal changed complete retained database content, receipts or quarantine")
					}
					safelyDenied = true
				}) {
					return // Failed baselines are retained until owned database cleanup.
				}
			}
		}
	}) {
		return // Preserve the failed reproduction and run owned database cleanup.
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
	// Owned SQL-only binding fixture: prove both physical transaction fences
	// and legacy-consumer checkpoint enforcement, independently of full signed
	// physical publication (qualified by the separate physical/WAL launcher).
	var gateRaw []byte
	if err = conn.QueryRow(ctx, "SELECT receipt FROM installation_recovery WHERE singleton").Scan(&gateRaw); err != nil {
		t.Fatal(err)
	}
	var gate Object
	if err = json.Unmarshal(gateRaw, &gate); err != nil {
		t.Fatal(err)
	}
	gate["physical_admission"] = Object{"schema_version": 1, "kind": "noc.physical-quarantine-binding", "release_supported": false, "publication": Object{"checked_at": gate["started_at"]}, "checkpoints": []Object{{"workspace_id": p.Workspace.ID, "checkpoint_sha256": v.EnvelopeSHA256}}}
	physicalReceipt := json.RawMessage(Marshal(gate))
	exec("UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(physicalReceipt))
	admissionAuditID := ID()
	exec("INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data,created_at) SELECT $1,$2,'database.'||current_user,'recovery.physical_admitted',$3,$4::jsonb,created_at FROM audit_records WHERE workspace_id=$1 AND action='recovery.quarantined' AND resource_id=$3", p.Workspace.ID, admissionAuditID, Str(gate, "recovery_id"), Marshal(gate["physical_admission"]))
	t.Run("physical_original_transformations", func(t *testing.T) {
		inspect := func() error {
			r, err := refConn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			if err != nil {
				return err
			}
			defer r.Rollback(ctx)
			x, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			if err != nil {
				return err
			}
			defer x.Rollback(ctx)
			var started time.Time
			if err = x.QueryRow(ctx, "SELECT started_at FROM installation_recovery WHERE singleton").Scan(&started); err != nil {
				return err
			}
			_, err = physicalOriginalRows(ctx, r, x, originalData, map[string]evidence.Verified{p.Workspace.ID: v}, []any{Str(gate, "recovery_id"), iid, p.Workspace.ID, v.EnvelopeSHA256, "Isolated fixture restore", started, []byte(physicalReceipt)})
			return err
		}
		if err := inspect(); err != nil {
			t.Fatal("exact older-original/current-authority transformation refused", err)
		}
		for _, fault := range []struct {
			name, mutate, restore string
			args                  []any
		}{
			{"original_user_field", "UPDATE users SET name=name||' tampered' WHERE id=$1", "UPDATE users SET name=left(name,length(name)-9) WHERE id=$1", []any{extra}},
			{"original_revoked_role", "UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2", "UPDATE memberships SET role='admin' WHERE workspace_id=$1 AND user_id=$2", []any{p.Workspace.ID, extra}},
			{"unknown_original_column", `UPDATE memberships SET recovery_lab_unknown='{}' WHERE workspace_id=$1 AND user_id=$2`, `UPDATE memberships SET recovery_lab_unknown='{"retained":"unknown physical column"}' WHERE workspace_id=$1 AND user_id=$2`, []any{p.Workspace.ID, extra}},
			{"receipt_import_count", "UPDATE recovery_evidence_receipts SET receipt=jsonb_set(receipt,'{controls_imported}','0') WHERE workspace_id=$1", "UPDATE recovery_evidence_receipts SET receipt=$2 WHERE workspace_id=$1", []any{p.Workspace.ID, Marshal(r)}},
			{"access_audit_clock", "UPDATE audit_records SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND action='recovery.access_reconciled'", "UPDATE audit_records SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND action='recovery.access_reconciled'", []any{p.Workspace.ID}},
			{"evidence_audit_clock", "UPDATE audit_records SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND action='recovery.evidence_reconciled'", "UPDATE audit_records SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND action='recovery.evidence_reconciled'", []any{p.Workspace.ID}},
			{"quarantine_audit_clock", "UPDATE audit_records SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND action='recovery.quarantined'", "UPDATE audit_records SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND action='recovery.quarantined'", []any{p.Workspace.ID}},
			{"admission_audit_clock", "UPDATE audit_records SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND action='recovery.physical_admitted'", "UPDATE audit_records SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND action='recovery.physical_admitted'", []any{p.Workspace.ID}},
			{"quarantine_lifecycle_clock", "UPDATE workspace_lifecycle SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND reason='Recovery quarantine'", "UPDATE workspace_lifecycle SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND reason='Recovery quarantine'", []any{p.Workspace.ID}},
			{"evidence_lifecycle_clock", "UPDATE workspace_lifecycle SET created_at=created_at+interval '1 second' WHERE workspace_id=$1 AND reason='Recovery retained evidence reconciliation'", "UPDATE workspace_lifecycle SET created_at=created_at-interval '1 second' WHERE workspace_id=$1 AND reason='Recovery retained evidence reconciliation'", []any{p.Workspace.ID}},
		} {
			t.Run(fault.name, func(t *testing.T) {
				args := fault.args
				if fault.name == "receipt_import_count" {
					args = args[:1]
				}
				exec(fault.mutate, args...)
				if err := inspect(); err == nil {
					t.Error("changed original/current evidence admitted")
				}
				exec(fault.restore, fault.args...)
				if err := inspect(); err != nil {
					t.Fatal("restored fixture refused", err)
				}
			})
		}
		extraAudit := ID()
		exec("INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,'unrelated','unrelated','unrelated','{}')", p.Workspace.ID, extraAudit)
		if err := inspect(); err == nil {
			t.Error("unrelated recovery append admitted")
		}
		exec("DELETE FROM audit_records WHERE workspace_id=$1 AND id=$2", p.Workspace.ID, extraAudit)
		if _, err := refConn.Exec(ctx, "UPDATE users SET name=name||' tampered' WHERE id=$1", extra); err != nil {
			t.Fatal(err)
		}
		if err := inspect(); err == nil {
			t.Error("changed original reference admitted")
		}
		if _, err := refConn.Exec(ctx, "UPDATE users SET name=left(name,length(name)-9) WHERE id=$1", extra); err != nil {
			t.Fatal(err)
		}
		if err := inspect(); err != nil {
			t.Fatal("original restore refused", err)
		}
	})
	// Retained receipts and memberships must remain byte-equivalent across
	// every refusal, including retries and the legacy entry points. The fixture
	// changes only its own gate/audit rows; it does not disable their constraints.
	durableState := func() string {
		t.Helper()
		var raw []byte
		if err := conn.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text COLLATE "C") FROM memberships t),
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text COLLATE "C") FROM recovery_access_receipts t),
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text COLLATE "C") FROM recovery_evidence_receipts t))`).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	baseline := durableState()
	for _, phase := range []struct {
		name string
		run  func(json.RawMessage) (Object, error)
	}{{"access", func(fence json.RawMessage) (Object, error) {
		return reconcileRecoveryAccess(ctx, targetDSN, v, "Physical gate SQL fixture", fence)
	}},
		{"evidence", func(fence json.RawMessage) (Object, error) {
			return reconcileRecoveryEvidence(ctx, targetDSN, v, "Physical gate SQL fixture", fence)
		}}} {
		t.Run("physical_receipt_"+phase.name, func(t *testing.T) {
			if _, err := phase.run(physicalReceipt); err != nil {
				t.Fatal("unchanged physical receipt rejected", err)
			}
			if _, err := phase.run(json.RawMessage{}); err == nil {
				t.Fatal("empty physical receipt accepted")
			}
			exec("UPDATE installation_recovery SET receipt=receipt||'{\"changed_after_preflight\":true}'::jsonb WHERE singleton")
			if _, err := phase.run(physicalReceipt); err == nil {
				t.Fatal("changed gate receipt accepted by transaction")
			}
			exec("UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(physicalReceipt))
			gate["physical_admission"].(Object)["checkpoints"] = []Object{}
			exec("UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", Marshal(gate))
			if _, err := phase.run(nil); err == nil {
				t.Fatal("legacy consumer bypassed physical checkpoint cohort")
			}
			exec("UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(physicalReceipt))
			exec("UPDATE installation_recovery SET receipt=receipt-'physical_admission' WHERE singleton")
			if _, err := phase.run(nil); err == nil {
				t.Fatal("legacy consumer downgraded a physical gate after its binding was removed")
			}
			exec("UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(physicalReceipt))
			for _, corruption := range []struct {
				name, mutate, restore string
			}{
				{"gate_clock", "UPDATE installation_recovery SET started_at=started_at+interval '1 second' WHERE singleton", "UPDATE installation_recovery SET started_at=(receipt->>'started_at')::timestamptz WHERE singleton"},
				{"gate_checkpoint", "UPDATE installation_recovery SET checkpoint_hash=repeat('a',64) WHERE singleton", "UPDATE installation_recovery SET checkpoint_hash=receipt->>'checkpoint_hash' WHERE singleton"},
				{"gate_reason", "UPDATE installation_recovery SET reason='Changed after physical preflight' WHERE singleton", "UPDATE installation_recovery SET reason='Isolated fixture restore' WHERE singleton"},
				{"admission_audit_content", "UPDATE audit_records SET data='{}'::jsonb WHERE action='recovery.physical_admitted'", "UPDATE audit_records SET data=(SELECT receipt->'physical_admission' FROM installation_recovery WHERE singleton) WHERE action='recovery.physical_admitted'"},
				{"admission_audit_actor", "UPDATE audit_records SET actor='changed_after_preflight' WHERE action='recovery.physical_admitted'", "UPDATE audit_records SET actor='database.'||current_user WHERE action='recovery.physical_admitted'"},
				{"quarantine_audit_reason", "UPDATE audit_records SET data=jsonb_set(data,'{reason}','\"Changed after physical preflight\"'::jsonb) WHERE action='recovery.quarantined'", "UPDATE audit_records SET data=jsonb_set(data,'{reason}','\"Isolated fixture restore\"'::jsonb) WHERE action='recovery.quarantined'"},
			} {
				for _, consumer := range []string{"physical", "legacy"} {
					t.Run(corruption.name+"_"+consumer, func(t *testing.T) {
						exec(corruption.mutate)
						var fence json.RawMessage
						if consumer == "physical" {
							fence = physicalReceipt
							// Gate columns/audit change while the exact receipt
							// stays unchanged. Receipt equality alone is unsafe.
							var unchanged bool
							if err := conn.QueryRow(ctx, "SELECT receipt=$1::jsonb FROM installation_recovery WHERE singleton", []byte(physicalReceipt)).Scan(&unchanged); err != nil || !unchanged {
								t.Fatal("fixture changed the carried receipt", err)
							}
						}
						_, operationErr := phase.run(fence)
						exec(corruption.restore)
						if operationErr == nil {
							t.Fatal("changed gate/audit accepted with an unchanged receipt")
						}
						if durableState() != baseline {
							t.Fatal("refused recovery phase changed retained memberships/receipts")
						}
					})
				}
			}
			if _, err := phase.run(physicalReceipt); err != nil || durableState() != baseline {
				t.Fatal("restored gate/audit did not retain stable retry", err)
			}
		})
	}
	var accesses, evidences int
	if err = conn.QueryRow(ctx, "SELECT (SELECT count(*) FROM recovery_access_receipts),(SELECT count(*) FROM recovery_evidence_receipts)").Scan(&accesses, &evidences); err != nil || accesses != 1 || evidences != 1 {
		t.Fatal("denials/retries changed durable receipt census", err, accesses, evidences)
	}
}
