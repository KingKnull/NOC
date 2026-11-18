package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

// These tests deliberately exercise the SQL owner's narrow carried-receipt
// contract, not signing trust. Signature verification is covered separately by
// the Go commissioning/API tests; a database owner can already alter any row.
type topologyRecoverySQLFixture struct {
	f          *topologySchemaFixture
	payload    Object
	checkpoint string
	access     string
}

func newTopologyRecoverySQLFixture(t *testing.T) *topologyRecoverySQLFixture {
	t.Helper()
	f := newTopologySchemaFixture(t)
	var connector Object
	var raw []byte
	if err := f.lab.owner.QueryRow(f.lab.ctx, "SELECT data FROM connectors WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &connector); err != nil {
		t.Fatal(err)
	}
	var installation string
	if err := f.lab.owner.QueryRow(f.lab.ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&installation); err != nil {
		t.Fatal(err)
	}
	members := []Object{}
	for i, user := range []string{f.requester, f.approver} {
		members = append(members, Object{"user_id": user, "identity_hash": evidence.IdentityHash("topology-schema", fmt.Sprint(i)+user)})
	}
	r := &topologyRecoverySQLFixture{f: f, checkpoint: evidence.Hash([]byte("Explicit owner SQL fixture; not signature qualification")), access: ID()}
	r.payload = Object{"schema_version": 2, "database_schema": dbschema.Current, "installation_id": installation, "workspace": Object{"id": f.lab.scope[0], "state": "active", "version": 1, "retention_until": "", "archived_at": ""}, "captured_at": Stamp(time.Now().UTC()), "source_cursor": 1000,
		"members": members, "topology_connectors": []Object{{"connector_id": f.connector, "site": "Core", "state": "connected", "profiles": connector["topology_profiles"]}}, "policies": []Object{}, "holds": []Object{}, "runs": []Object{}, "history": []Object{}, "ledger": []Object{}}
	return r
}

func (r *topologyRecoverySQLFixture) profile() Object {
	return r.payload["topology_connectors"].([]Object)[0]["profiles"].([]any)[0].(map[string]any)
}

func (r *topologyRecoverySQLFixture) revoke() {
	p := r.profile()
	p["state"], p["version"], p["revoked_by"], p["revoked_at"] = "revoked", 3, r.f.approver, Stamp(r.f.at)
	p["history"] = append(p["history"].([]any), Object{"action": "revoked", "actor_id": r.f.approver, "at": Stamp(r.f.at), "reason": "Independently carried revocation"})
}

func (r *topologyRecoverySQLFixture) carry(ctx context.Context, tx pgx.Tx) error {
	var gate []byte
	f := r.f
	if err := tx.QueryRow(ctx, "SELECT quarantine_installation($1,$2,$3,'Disposable topology SQL recovery')", r.payload["installation_id"], f.lab.scope[0], r.checkpoint).Scan(&gate); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO recovery_access_receipts(workspace_id,id,recovery_id,checkpoint_hash,payload_hash,checkpoint,source,plan,receipt)
 SELECT $1,$2,recovery_id,$3,$3,$4,$5::jsonb,'{}'::jsonb,jsonb_build_object('state','access_reconciled','release_supported',false)
 FROM installation_recovery WHERE singleton`, f.lab.scope[0], r.access, r.checkpoint, []byte("Explicit owner SQL fixture; not signature qualification"), Marshal(Object{"payload": r.payload, "envelope_sha256": r.checkpoint, "payload_sha256": r.checkpoint}))
	return err
}

func (r *topologyRecoverySQLFixture) apply(ctx context.Context, tx pgx.Tx) (Object, error) {
	var raw []byte
	err := tx.QueryRow(ctx, "SELECT apply_recovery_evidence($1,$2,$3,'Disposable topology SQL import')", r.f.lab.scope[0], r.access, r.checkpoint).Scan(&raw)
	var out Object
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func TestTopologyRecoverySQLIdentityHashParity(t *testing.T) {
	f := newTopologyRecoverySQLFixture(t)
	for _, pair := range [][2]string{{"https://id.example", "subject"}, {"quotes\"and\\slashes", "\b\f\n\r\t"}, {"<>&", "Arabic العربية Japanese 日本語"}, {"line\u2028separator", "paragraph\u2029separator"}, {"", ""}} {
		var hash string
		if err := f.f.lab.owner.QueryRow(f.f.lab.ctx, "SELECT topology_recovery_identity_hash($1,$2)", pair[0], pair[1]).Scan(&hash); err != nil || hash != evidence.IdentityHash(pair[0], pair[1]) {
			t.Fatalf("SQL/Go identity hash parity differs: %v", err)
		}
	}
}

func TestTopologyRecoverySQLImportPreservesOriginalsAndRetry(t *testing.T) {
	r := newTopologyRecoverySQLFixture(t)
	r.revoke()
	f, ctx := r.f, r.f.lab.ctx
	// Actual originals are retained and foreign/unknown JSON survives the merge.
	if err := f.lab.store.With(f.lab.access(ctx, f.lab.scope[0]), f.lab.scope[0], func(tx *Tx) error {
		return f.insert(ctx, tx, ID(), f.original(ID()), 2, nil)
	}); err == nil {
		t.Fatal("batch identity mismatch unexpectedly accepted")
	}
	batch := ID()
	if err := f.lab.store.With(f.lab.access(ctx, f.lab.scope[0]), f.lab.scope[0], func(tx *Tx) error { return f.insert(ctx, tx, batch, f.original(batch), 2, nil) }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lab.owner.Exec(ctx, "UPDATE connectors SET data=data||jsonb_build_object('unrepresented_original',jsonb_build_object('nested','retained'),'version',version) WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector); err != nil {
		t.Fatal(err)
	}
	var originals, oldConnector []byte
	if err := f.lab.owner.QueryRow(ctx, `SELECT jsonb_build_object('batches',(SELECT jsonb_agg(to_jsonb(b)) FROM topology_neighbor_batches b),'links',(SELECT jsonb_agg(to_jsonb(l)) FROM topology_neighbor_links l),'generations',(SELECT jsonb_agg(to_jsonb(g)) FROM topology_graph_generations g))`).Scan(&originals); err != nil {
		t.Fatal(err)
	}
	if err := f.lab.owner.QueryRow(ctx, "SELECT to_jsonb(c) FROM connectors c WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector).Scan(&oldConnector); err != nil {
		t.Fatal(err)
	}
	tx, err := f.lab.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = r.carry(ctx, tx); err != nil {
		t.Fatal(err)
	}
	// Deactivation of retained authors does not erase independently signed past
	// governance or re-grant their current authority.
	if _, err = tx.Exec(ctx, "UPDATE users SET active=false WHERE id=$1", f.requester); err != nil {
		t.Fatal(err)
	}
	receipt, err := r.apply(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if Num(receipt, "topology_connectors_updated") != 1 || Num(receipt, "topology_profiles_imported") != 1 || Num(receipt, "topology_history_entries_imported") != 1 || receipt["release_supported"] != false {
		t.Fatalf("unexpected bounded import receipt: %v", receipt)
	}
	var exact bool
	if err = tx.QueryRow(ctx, `SELECT to_jsonb(c)=$3::jsonb||jsonb_build_object('version',($3::jsonb->>'version')::bigint+1,'data',($3::jsonb->'data')||jsonb_build_object('topology_profiles',$4::jsonb,'version',($3::jsonb->>'version')::bigint+1,'updated_at',$5::jsonb)) FROM connectors c WHERE workspace_id=$1 AND id=$2`, f.lab.scope[0], f.connector, oldConnector, Marshal(r.payload["topology_connectors"].([]Object)[0]["profiles"]), Marshal(receipt["created_at"])).Scan(&exact); err != nil || !exact {
		t.Fatal("connector update changed unrelated originals or exact clock/version", err)
	}
	var current []byte
	if err = tx.QueryRow(ctx, `SELECT jsonb_build_object('batches',(SELECT jsonb_agg(to_jsonb(b)) FROM topology_neighbor_batches b),'links',(SELECT jsonb_agg(to_jsonb(l)) FROM topology_neighbor_links l),'generations',(SELECT jsonb_agg(to_jsonb(g)) FROM topology_graph_generations g))`).Scan(&current); err != nil || string(current) != string(originals) {
		t.Fatal("topology originals/generations changed", err)
	}
	again, err := r.apply(ctx, tx)
	if err != nil || string(Marshal(again)) != string(Marshal(receipt)) {
		t.Fatal("exact retry did not return original receipt", err)
	}
	var active int
	if err = tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM connector_credentials WHERE active)+(SELECT count(*) FROM workspaces WHERE state='active')+(SELECT count(*) FROM sessions)").Scan(&active); err != nil || active != 0 {
		t.Fatal("profile import escaped quarantine", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestTopologyRecoverySQLNegativeCohortsRollback(t *testing.T) {
	r := newTopologyRecoverySQLFixture(t)
	r.revoke()
	base := Marshal(r.payload)
	for _, test := range []struct {
		name   string
		mutate func(Object)
		query  string
	}{
		{"schema1_profiles", func(p Object) { p["schema_version"] = 1; delete(p, "topology_connectors") }, ""},
		{"null_vector", func(p Object) { p["topology_connectors"] = nil }, ""},
		{"missing_connector", func(p Object) { p["topology_connectors"] = []any{} }, ""},
		{"foreign_connector", func(p Object) { p["topology_connectors"].([]any)[0].(map[string]any)["connector_id"] = ID() }, ""},
		{"site_rebind", func(p Object) { p["topology_connectors"].([]any)[0].(map[string]any)["site"] = "Other" }, ""},
		{"state_rebind", func(p Object) { p["topology_connectors"].([]any)[0].(map[string]any)["state"] = "disabled" }, ""},
		{"missing_profile", func(p Object) { p["topology_connectors"].([]any)[0].(map[string]any)["profiles"] = []any{} }, ""},
		{"missing_observer", func(p Object) { topologyRecoveryTestProfile(p)["observer_asset_id"] = ID() }, ""},
		{"immutable_definition", func(p Object) { topologyRecoveryTestProfile(p)["name"] = "Changed original" }, ""},
		{"immutable_hash", func(p Object) { topologyRecoveryTestProfile(p)["profile_hash"] = fmt.Sprintf("%064x", 2) }, ""},
		{"lost_history", func(p Object) {
			profile := topologyRecoveryTestProfile(p)
			profile["history"] = profile["history"].([]any)[1:]
		}, ""},
		{"divergent_history", func(p Object) {
			topologyRecoveryTestProfile(p)["history"].([]any)[0].(map[string]any)["reason"] = "Rewritten original"
		}, ""},
		{"same_version_difference", func(p Object) { topologyRecoveryTestProfile(p)["version"] = 2 }, ""},
		{"future_version", func(p Object) { topologyRecoveryTestProfile(p)["version"] = 4 }, ""},
		{"self_approval", func(p Object) {
			profile := topologyRecoveryTestProfile(p)
			profile["approved_by"] = profile["requested_by"]
			profile["history"].([]any)[1].(map[string]any)["actor_id"] = profile["requested_by"]
		}, ""},
		{"rebound_actor", func(p Object) { p["members"].([]any)[0].(map[string]any)["identity_hash"] = fmt.Sprintf("%064x", 9) }, ""},
		{"missing_actor", func(p Object) { p["members"] = []any{} }, ""},
		{"unknown_profile_key", func(p Object) { topologyRecoveryTestProfile(p)["unexpected"] = true }, ""},
		{"unknown_history_key", func(p Object) {
			topologyRecoveryTestProfile(p)["history"].([]any)[2].(map[string]any)["unexpected"] = true
		}, ""},
		{"actor_missing_from_target", nil, "UPDATE users SET subject=subject||'rebound' WHERE id=$1"},
		{"observer_source_rebound", nil, "UPDATE assets SET data=data||jsonb_build_object('site','Other') WHERE id=$2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var p Object
			if err := json.Unmarshal(base, &p); err != nil {
				t.Fatal(err)
			}
			if test.mutate != nil {
				test.mutate(p)
			}
			r.payload = p
			tx, err := r.f.lab.owner.Begin(r.f.lab.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(r.f.lab.ctx)
			if err = r.carry(r.f.lab.ctx, tx); err != nil {
				t.Fatal(err)
			}
			if test.query != "" {
				query := test.query
				args := []any{r.f.requester}
				if test.name == "observer_source_rebound" {
					query = "UPDATE assets SET data=data||jsonb_build_object('site','Other') WHERE id=$1"
					args = []any{r.f.observer}
				}
				if _, err = tx.Exec(r.f.lab.ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = r.apply(r.f.lab.ctx, tx); err == nil {
				t.Fatal("unsafe topology cohort accepted")
			}
			if err = tx.Rollback(r.f.lab.ctx); err != nil {
				t.Fatal(err)
			}
			var state string
			if err = r.f.lab.owner.QueryRow(r.f.lab.ctx, "SELECT state FROM installation_recovery WHERE singleton").Scan(&state); err != nil || state != "normal" {
				t.Fatal("failed import leaked quarantine transaction", err)
			}
		})
	}
}

func topologyRecoveryTestProfile(p Object) map[string]any {
	return p["topology_connectors"].([]any)[0].(map[string]any)["profiles"].([]any)[0].(map[string]any)
}

func TestTopologyRecoverySQLForgedRuntimeGUCAndConcurrentRetry(t *testing.T) {
	r := newTopologyRecoverySQLFixture(t)
	r.revoke()
	ctx, f := r.f.lab.ctx, r.f
	err := f.lab.store.With(f.lab.access(ctx, f.lab.scope[0]), f.lab.scope[0], func(tx *Tx) error {
		if _, err := tx.sql.Exec(ctx, "SELECT set_config('app.recovery_access_id',$1,true),set_config('app.recovery_topology_at',clock_timestamp()::text,true)", r.access); err != nil {
			return err
		}
		var allowed bool
		if err := tx.sql.QueryRow(ctx, "SELECT recovery_topology_write_allowed($1,$2,'{}','{}')", f.lab.scope[0], f.connector).Scan(&allowed); err != nil {
			return err
		}
		if allowed {
			return fmt.Errorf("forged runtime GUC gained recovery authority")
		}
		_, err := tx.sql.Exec(ctx, "SELECT apply_recovery_topology($1,$2,clock_timestamp())", f.lab.scope[0], r.access)
		return err
	})
	topologySchemaCode(t, err, "42501")
	tx, err := f.lab.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.carry(ctx, tx); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	out := make(chan string, 2)
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := pgx.ConnectConfig(ctx, f.lab.owner.Config().Copy())
			if err != nil {
				errors <- err
				return
			}
			defer conn.Close(ctx)
			var raw []byte
			err = conn.QueryRow(ctx, "SELECT apply_recovery_evidence($1,$2,$3,'Disposable topology SQL import')", f.lab.scope[0], r.access, r.checkpoint).Scan(&raw)
			if err != nil {
				errors <- err
				return
			}
			out <- string(raw)
		}()
	}
	wg.Wait()
	close(out)
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	var first string
	n := 0
	for raw := range out {
		if first != "" && raw != first {
			t.Error("concurrent retry receipt differs")
		}
		first = raw
		n++
	}
	if n != 2 {
		t.Fatalf("only %d concurrent commits completed", n)
	}
}

func TestTopologyRecoverySQLNewAndOlderGovernance(t *testing.T) {
	for _, state := range []string{"proposed", "approved", "revoked"} {
		for _, existing := range []bool{false, true} {
			if existing && state == "proposed" {
				continue
			}
			t.Run(fmt.Sprintf("%s_existing_%t", state, existing), func(t *testing.T) {
				r := newTopologyRecoverySQLFixture(t)
				f, ctx := r.f, r.f.lab.ctx
				p := Clone(r.profile())
				p["id"], p["state"], p["version"] = ID(), "proposed", 1
				delete(p, "approved_by")
				delete(p, "approved_at")
				p["history"] = []Object{{"action": "proposed", "actor_id": f.requester, "at": Stamp(f.at), "reason": p["reason"]}}
				if existing {
					if _, err := f.lab.owner.Exec(ctx, "UPDATE connectors SET data=data||jsonb_build_object('topology_profiles',$3::jsonb),version=version+1 WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector, Marshal([]Object{Clone(r.profile()), Clone(p)})); err != nil {
						t.Fatal(err)
					}
				}
				if state != "proposed" {
					p["state"], p["version"], p["approved_by"], p["approved_at"] = "approved", 2, f.approver, Stamp(f.at)
					p["history"] = append(p["history"].([]Object), Object{"action": "approved", "actor_id": f.approver, "at": Stamp(f.at), "reason": "Retained independent approval"})
				}
				if state == "revoked" {
					p["state"], p["version"], p["revoked_by"], p["revoked_at"] = "revoked", 3, f.approver, Stamp(f.at)
					p["history"] = append(p["history"].([]Object), Object{"action": "revoked", "actor_id": f.approver, "at": Stamp(f.at), "reason": "Retained revocation"})
				}
				profiles := []Object{Clone(r.profile()), p}
				sort.Slice(profiles, func(i, j int) bool { return Str(profiles[i], "id") < Str(profiles[j], "id") })
				r.payload["topology_connectors"].([]Object)[0]["profiles"] = profiles
				tx, err := f.lab.owner.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback(ctx)
				if err = r.carry(ctx, tx); err != nil {
					t.Fatal(err)
				}
				receipt, err := r.apply(ctx, tx)
				if err != nil {
					t.Fatal(err)
				}
				want := Num(p, "version")
				if existing {
					want--
				}
				if Num(receipt, "topology_connectors_updated") != 1 || Num(receipt, "topology_profiles_imported") != 1 || Num(receipt, "topology_history_entries_imported") != want {
					t.Fatalf("incorrect exact history import counts: %v", receipt)
				}
			})
		}
	}
}

func TestTopologyRecoverySQLPostMergeFailureRollback(t *testing.T) {
	r := newTopologyRecoverySQLFixture(t)
	r.revoke()
	f, ctx := r.f, r.f.lab.ctx
	tx, err := f.lab.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = r.carry(ctx, tx); err != nil {
		t.Fatal(err)
	}
	// A real final receipt failure occurs after profile updates. PostgreSQL must
	// roll the entire importer statement back to its exact original cohort.
	if _, err = tx.Exec(ctx, `CREATE FUNCTION topology_recovery_lab_receipt_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'Explicit final receipt failure';END$$;
 CREATE TRIGGER topology_recovery_lab_receipt_failure BEFORE INSERT ON recovery_evidence_receipts FOR EACH ROW EXECUTE FUNCTION topology_recovery_lab_receipt_failure()`); err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err = tx.QueryRow(ctx, "SELECT to_jsonb(c) FROM connectors c WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "SAVEPOINT before_failed_import"); err != nil {
		t.Fatal(err)
	}
	if _, err = r.apply(ctx, tx); err == nil {
		t.Fatal("injected final receipt failure unexpectedly succeeded")
	}
	if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT before_failed_import"); err != nil {
		t.Fatal(err)
	}
	var after []byte
	var receipts int
	if err = tx.QueryRow(ctx, "SELECT to_jsonb(c),(SELECT count(*) FROM recovery_evidence_receipts) FROM connectors c WHERE workspace_id=$1 AND id=$2", f.lab.scope[0], f.connector).Scan(&after, &receipts); err != nil || string(before) != string(after) || receipts != 0 {
		t.Fatal("post-merge failure lost exact transaction atomicity", err)
	}
	if _, err = tx.Exec(ctx, "DROP TRIGGER topology_recovery_lab_receipt_failure ON recovery_evidence_receipts"); err != nil {
		t.Fatal(err)
	}
	if _, err = r.apply(ctx, tx); err != nil {
		t.Fatal("exact safe retry failed after rolled-back receipt error", err)
	}
}

func TestTopologyRecoverySQLMigrationReplay(t *testing.T) {
	r := newTopologyRecoverySQLFixture(t)
	f, ctx := r.f, r.f.lab.ctx
	var before string
	if err := f.lab.owner.QueryRow(ctx, `SELECT jsonb_build_object('ledger',(SELECT jsonb_agg(to_jsonb(s) ORDER BY version) FROM schema_migrations s),'profile_guard',pg_get_functiondef('protect_connector_topology_profiles()'::regprocedure),'importer',pg_get_functiondef('apply_recovery_evidence(uuid,uuid,text,text)'::regprocedure),'connectors',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM connectors c))::text`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	config := f.lab.store.Pool.Config().ConnConfig
	if err := Migrate(ctx, f.lab.owner.Config().ConnString(), config.User, config.Password); err != nil {
		t.Fatal(err)
	}
	var after string
	if err := f.lab.owner.QueryRow(ctx, `SELECT jsonb_build_object('ledger',(SELECT jsonb_agg(to_jsonb(s) ORDER BY version) FROM schema_migrations s),'profile_guard',pg_get_functiondef('protect_connector_topology_profiles()'::regprocedure),'importer',pg_get_functiondef('apply_recovery_evidence(uuid,uuid,text,text)'::regprocedure),'connectors',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM connectors c))::text`).Scan(&after); err != nil || before != after {
		t.Fatal("migration replay altered immutable rows, ledger or exact guards", err)
	}
}
