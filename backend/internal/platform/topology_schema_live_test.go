package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/topology"
)

type topologySchemaFixture struct {
	lab                                               *pooledWorkspaceLab
	connector, observer, profile, requester, approver string
	hash                                              string
	at                                                time.Time
}

func newTopologySchemaFixture(t *testing.T) *topologySchemaFixture {
	t.Helper()
	l := newPooledWorkspaceLab(t, 4)
	f := &topologySchemaFixture{lab: l, connector: ID(), observer: ID(), profile: ID(), requester: ID(), approver: ID(), hash: fmt.Sprintf("%064x", 1), at: time.Now().UTC().Truncate(time.Second)}
	f.hash = topologyHash(topology.Definition{SchemaVersion: 1, ConnectorID: f.connector, ObserverAssetID: f.observer, Site: "Core", LocalChassis: []topology.Identity{{Kind: "local", Value: "chassis-a"}}, Protocols: []string{"lldp"}, FreshnessSeconds: 300, MaxObservationAgeSeconds: 86400})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := l.owner.Exec(l.ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("SELECT set_config('app.workspace_id',$1,false)", l.scope[0])
	for i, user := range []string{f.requester, f.approver} {
		exec("INSERT INTO users(id,issuer,subject,username,name) VALUES($1,'topology-schema',$2,$2,'Disposable reviewer')", user, fmt.Sprint(i)+user)
		role := "lead"
		if i == 0 {
			role = "engineer"
		}
		exec("INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,$3,'[\"Core\"]')", user, l.scope[0], role)
	}
	exec("INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,$3,1)", l.scope[0], f.connector, Marshal(Object{"id": f.connector, "state": "connected", "site": "Core"}))
	exec("INSERT INTO connector_credentials(workspace_id,connector_id,token_hash) VALUES($1,$2,'disposable-schema-token')", l.scope[0], f.connector)
	exec("INSERT INTO assets(workspace_id,id,data,version) VALUES($1,$2,$3,1)", l.scope[0], f.observer, Marshal(Object{"id": f.observer, "connector_id": f.connector, "source_id": "observer", "site": "Core", "state": "critical"}))
	p := Object{"id": f.profile, "schema_version": 1, "connector_id": f.connector, "observer_asset_id": f.observer, "site": "Core", "name": "Fixture observer", "reason": "Disposable SQL acceptance", "local_chassis": []Object{{"kind": "local", "value": "chassis-a"}}, "protocols": []string{"lldp"}, "freshness_seconds": 300, "max_observation_age_seconds": 86400, "profile_hash": f.hash, "state": "proposed", "version": 1, "requested_by": f.requester, "created_at": Stamp(f.at), "history": []Object{{"action": "proposed", "actor_id": f.requester, "at": Stamp(f.at), "reason": "Disposable SQL acceptance"}}}
	exec("UPDATE connectors SET data=data||jsonb_build_object('topology_profiles',$3::jsonb),version=version+1 WHERE workspace_id=$1 AND id=$2", l.scope[0], f.connector, Marshal([]Object{p}))
	p["approved_by"], p["approved_at"], p["state"], p["version"] = f.approver, Stamp(f.at), "approved", 2
	p["history"] = append(p["history"].([]Object), Object{"action": "approved", "actor_id": f.approver, "at": Stamp(f.at), "reason": "Independent fixture approval"})
	exec("UPDATE connectors SET data=data||jsonb_build_object('topology_profiles',$3::jsonb),version=version+1 WHERE workspace_id=$1 AND id=$2", l.scope[0], f.connector, Marshal([]Object{p}))
	return f
}

func (f *topologySchemaFixture) original(id string) Object {
	return Object{"schema_version": 1, "batch_id": id, "profile_hash": f.hash, "observed_at": Stamp(f.at), "complete": false, "observations": []Object{
		{"source_row_id": "row-a", "protocol": "lldp", "local_chassis": Object{"kind": "local", "value": "chassis-a"}, "local_port": Object{"kind": "interface_name", "value": "eth0"}, "remote_chassis": Object{"kind": "local", "value": "unknown-peer"}, "remote_port": Object{"kind": "interface_name", "value": "eth1"}, "ttl_seconds": 604800, "age_seconds": 0},
		{"source_row_id": "row-b", "protocol": "lldp", "local_chassis": Object{"kind": "local", "value": "chassis-a"}, "local_port": Object{"kind": "interface_name", "value": "eth2"}, "remote_chassis": Object{"kind": "local", "value": "unknown-peer-2"}, "remote_port": Object{"kind": "interface_name", "value": "eth3"}},
	}}
}

func (f *topologySchemaFixture) insert(ctx context.Context, tx *Tx, id string, original Object, projections int, mutate func(int, Object) Object) error {
	raw := string(Marshal(original))
	digest := sha256.Sum256([]byte(raw))
	hash := hex.EncodeToString(digest[:])
	observations := original["observations"].([]Object)
	receipt := Object{"batch_id": id, "received_at": Stamp(f.at), "accepted_count": len(observations), "profile_hash": f.hash, "payload_hash": hash}
	_, err := tx.sql.Exec(ctx, `INSERT INTO topology_neighbor_batches(workspace_id,id,connector_id,observer_asset_id,site,profile_id,profile_version,profile_hash,payload_hash,observed_at,received_at,complete,item_count,original,raw_payload,receipt)
 VALUES($1,$2,$3,$4,'Core',$5,2,$6,$7,$8,$8,$9,$10,$11,$12,$13)`, tx.WS, id, f.connector, f.observer, f.profile, f.hash, hash, f.at, original["complete"], len(observations), Marshal(original), raw, Marshal(receipt))
	if err != nil {
		return err
	}
	for ordinal := 0; ordinal < projections; ordinal++ {
		linkID := ID()
		data := Object{}
		if ordinal < len(observations) {
			for key, value := range observations[ordinal] {
				data[key] = value
			}
		}
		for key, value := range (Object{"id": linkID, "connector_id": f.connector, "observer_asset_id": f.observer, "profile_id": f.profile, "profile_hash": f.hash, "batch_id": id, "item_ordinal": ordinal, "site": "Core", "observed_at": Stamp(f.at), "received_at": Stamp(f.at), "complete": original["complete"]}) {
			data[key] = value
		}
		if mutate != nil {
			data = mutate(ordinal, data)
		}
		_, err = tx.sql.Exec(ctx, `INSERT INTO topology_neighbor_links(workspace_id,id,connector_id,observer_asset_id,site,batch_id,item_ordinal,profile_id,profile_hash,observed_at,received_at,data)
   VALUES($1,$2,$3,$4,'Core',$5,$6,$7,$8,$9,$9,$10)`, tx.WS, linkID, f.connector, f.observer, id, ordinal, f.profile, f.hash, f.at, Marshal(data))
		if err != nil {
			return err
		}
	}
	return nil
}

func topologySchemaCode(t *testing.T, err error, want string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != want {
		t.Fatalf("expected PostgreSQL%s, got %v", want, err)
	}
}

// These are actual concurrent non-owner pgx transactions against a disposable
// PostgreSQL17 database. Native LLDP/CDP acquisition and production are excluded.
func TestTopologySchemaLive(t *testing.T) {
	f := newTopologySchemaFixture(t)
	l := f.lab
	ws := l.scope[0]
	with := func(fn func(*Tx) error) error { return l.store.With(l.access(l.ctx, ws), ws, fn) }
	t.Run("original_receipt_projection_persist_and_scope", func(t *testing.T) {
		id := ID()
		original := f.original(id)
		if err := with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, original, 2, nil) }); err != nil {
			t.Fatal(err)
		}
		err := with(func(tx *Tx) error {
			var raw string
			var count int
			var absent bool
			if err := tx.sql.QueryRow(l.ctx, "SELECT raw_payload FROM topology_neighbor_batches WHERE id=$1", id).Scan(&raw); err != nil {
				return err
			}
			if raw != string(Marshal(original)) {
				return errors.New("retained original bytes changed")
			}
			if err := tx.sql.QueryRow(l.ctx, "SELECT count(*),bool_or(item_ordinal=1 AND NOT data ? 'ttl_seconds' AND NOT data ? 'age_seconds') FROM topology_neighbor_links WHERE batch_id=$1", id).Scan(&count, &absent); err != nil {
				return err
			}
			if count != 2 || !absent {
				return errors.New("ordinal projection or absent freshness changed")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := l.store.With(l.access(l.ctx, l.scope[1]), l.scope[1], func(tx *Tx) error {
			var n int
			err := tx.sql.QueryRow(l.ctx, "SELECT count(*) FROM topology_neighbor_batches WHERE id=$1", id).Scan(&n)
			if n != 0 {
				return errors.New("cross-workspace original leaked")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	})
	for name, mutation := range map[string]func(int, Object) Object{
		"wrong_source_row": func(_ int, o Object) Object { o["source_row_id"] = "fabricated"; return o },
		"wrong_typed_port": func(_ int, o Object) Object {
			o["remote_port"] = Object{"kind": "local", "value": "fabricated"}
			return o
		},
		"stripped_completeness": func(_ int, o Object) Object { delete(o, "complete"); return o },
		"forged_freshness":      func(_ int, o Object) Object { o["age_seconds"] = 7; return o },
		"extra_projection_key":  func(_ int, o Object) Object { o["certified_cable"] = true; return o },
	} {
		t.Run(name, func(t *testing.T) {
			id := ID()
			err := with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), 2, mutation) })
			topologySchemaCode(t, err, "23514")
			var n int
			if err = l.owner.QueryRow(l.ctx, "SELECT count(*) FROM topology_neighbor_batches WHERE id=$1", id).Scan(&n); err != nil || n != 0 {
				t.Fatal("failed projection committed original", n, err)
			}
		})
	}
	t.Run("missing_and_outside_original_ordinal", func(t *testing.T) {
		for _, n := range []int{1, 3} {
			id := ID()
			err := with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), n, nil) })
			topologySchemaCode(t, err, "23514")
		}
	})
	t.Run("foreign_remote_asset_composite_fk", func(t *testing.T) {
		foreign := ID()
		if _, err := l.owner.Exec(l.ctx, "INSERT INTO assets(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", l.scope[1], foreign); err != nil {
			t.Fatal(err)
		}
		id := ID()
		err := with(func(tx *Tx) error {
			if err := f.insert(l.ctx, tx, id, f.original(id), 0, nil); err != nil {
				return err
			}
			link := ID()
			_, err := tx.sql.Exec(l.ctx, `INSERT INTO topology_neighbor_links(workspace_id,id,connector_id,observer_asset_id,remote_asset_id,site,batch_id,item_ordinal,profile_id,profile_hash,observed_at,received_at,data)
 SELECT workspace_id,$1::uuid,connector_id,observer_asset_id,$2::uuid,site,$3::uuid,item_ordinal,profile_id,profile_hash,observed_at,received_at,data||jsonb_build_object('id',$1::uuid,'batch_id',$3::uuid) FROM topology_neighbor_links WHERE item_ordinal=0 LIMIT 1`, link, foreign, id)
			return err
		})
		topologySchemaCode(t, err, "23503")
	})
	t.Run("raw_hash_binding", func(t *testing.T) {
		id := ID()
		err := with(func(tx *Tx) error {
			_, err := tx.sql.Exec(l.ctx, `INSERT INTO topology_neighbor_batches SELECT workspace_id,$1::uuid,connector_id,observer_asset_id,site,profile_id,profile_version,profile_hash,payload_hash,observed_at,received_at,complete,item_count,jsonb_set(original,'{batch_id}',to_jsonb($1::uuid::text)),raw_payload,receipt FROM topology_neighbor_batches LIMIT 1`, id)
			return err
		})
		topologySchemaCode(t, err, "23514")
	})
	t.Run("append_only_grants_and_forced_rls", func(t *testing.T) {
		err := with(func(tx *Tx) error {
			for _, table := range []string{"topology_neighbor_batches", "topology_neighbor_links", "topology_graph_generations"} {
				var read, insert, update, del, rls, forced bool
				if err := tx.sql.QueryRow(l.ctx, "SELECT has_table_privilege(current_user,$1,'SELECT'),has_table_privilege(current_user,$1,'INSERT'),has_table_privilege(current_user,$1,'UPDATE'),has_table_privilege(current_user,$1,'DELETE'),relrowsecurity,relforcerowsecurity FROM pg_class WHERE oid=$1::regclass", table).Scan(&read, &insert, &update, &del, &rls, &forced); err != nil {
					return err
				}
				if !read || !insert || update || del || !rls || !forced {
					return fmt.Errorf("least privilege/forced RLS differs on %s", table)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		topologySchemaCode(t, with(func(tx *Tx) error { _, err := tx.sql.Exec(l.ctx, "DELETE FROM topology_neighbor_links"); return err }), "42501")
	})
	t.Run("concurrent_duplicate_rollback", func(t *testing.T) {
		id := ID()
		var group sync.WaitGroup
		out := make(chan error, 2)
		for i := 0; i < 2; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				out <- with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), 2, nil) })
			}()
		}
		group.Wait()
		close(out)
		accepted, denied := 0, 0
		for err := range out {
			if err == nil {
				accepted++
			} else {
				topologySchemaCode(t, err, "23505")
				denied++
			}
		}
		if accepted != 1 || denied != 1 {
			t.Fatal("concurrent duplicate outcome differs", accepted, denied)
		}
	})
	t.Run("generic_profile_edits_cannot_rewrite_history", func(t *testing.T) {
		for _, sql := range []string{"UPDATE connectors SET data=data-'topology_profiles' WHERE id=$1", "UPDATE connectors SET data=jsonb_set(data,'{topology_profiles,0,reason}', '\"rewritten\"') WHERE id=$1", "UPDATE connectors SET data=jsonb_set(data,'{topology_profiles,0,state}', '\"proposed\"') WHERE id=$1"} {
			topologySchemaCode(t, with(func(tx *Tx) error { _, err := tx.sql.Exec(l.ctx, sql, f.connector); return err }), "23514")
		}
	})
	t.Run("mutation_generation_exact_latest_cohort", func(t *testing.T) {
		publish := func(data Object, revision int64) error {
			return with(func(tx *Tx) error {
				_, err := tx.sql.Exec(l.ctx, "INSERT INTO topology_graph_generations(workspace_id,id,revision,as_of,data) VALUES($1,$2,$3,$4,$5)", ws, ID(), revision, f.at, Marshal(data))
				return err
			})
		}
		var revision int64
		if err := with(func(tx *Tx) error {
			if err := tx.Change(l.ctx, "topology", ID(), "Core"); err != nil {
				return err
			}
			return tx.sql.QueryRow(l.ctx, "SELECT max(cursor) FROM ui_changes WHERE kind='topology'").Scan(&revision)
		}); err != nil {
			t.Fatal(err)
		}
		for _, data := range []Object{{"link_ids": []string{}}, {"link_ids": []string{ID()}}, {"link_ids": []string{ID(), ID()}, "fabricated": true}} {
			topologySchemaCode(t, publish(data, revision), "23514")
		}
		var ids []string
		if err := l.owner.QueryRow(l.ctx, `SELECT array_agg(id::text ORDER BY id) FROM (SELECT DISTINCT ON(profile_id,data->>'source_row_id') id FROM topology_neighbor_links WHERE workspace_id=$1 ORDER BY profile_id,data->>'source_row_id',observed_at DESC,received_at DESC,id DESC) latest`, ws).Scan(&ids); err != nil {
			t.Fatal(err)
		}
		topologySchemaCode(t, publish(Object{"link_ids": append(append([]string{}, ids...), ids[0])}, revision), "23514")
		topologySchemaCode(t, publish(Object{"link_ids": ids}, revision+1), "23514")
		if err := publish(Object{"link_ids": ids}, revision); err != nil {
			t.Fatal(err)
		}
		// Ordinary operational changes do not consume or retire topology cohorts.
		if err := with(func(tx *Tx) error { return tx.Change(l.ctx, "alerts", ID(), "Core") }); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := l.owner.QueryRow(l.ctx, "SELECT count(*) FROM topology_graph_generations WHERE workspace_id=$1 AND revision=$2", ws, revision).Scan(&count); err != nil || count != 1 {
			t.Fatal("unrelated change altered topology history", count, err)
		}
	})
	t.Run("revoked_current_reviewer_fences_new_batches", func(t *testing.T) {
		if _, err := l.owner.Exec(l.ctx, "UPDATE memberships SET active=false WHERE workspace_id=$1 AND user_id=$2", ws, f.approver); err != nil {
			t.Fatal(err)
		}
		id := ID()
		topologySchemaCode(t, with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), 2, nil) }), "42501")
		if _, err := l.owner.Exec(l.ctx, "UPDATE memberships SET active=true WHERE workspace_id=$1 AND user_id=$2", ws, f.approver); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("current_requester_revocation_role_and_site_fences", func(t *testing.T) {
		for _, change := range []string{"active=false", "role='viewer'", "sites='[\"Other\"]'"} {
			if _, err := l.owner.Exec(l.ctx, "UPDATE memberships SET "+change+" WHERE workspace_id=$1 AND user_id=$2", ws, f.requester); err != nil {
				t.Fatal(err)
			}
			id := ID()
			topologySchemaCode(t, with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), 2, nil) }), "42501")
			if _, err := l.owner.Exec(l.ctx, "UPDATE memberships SET active=true,role='engineer',sites='[\"Core\"]' WHERE workspace_id=$1 AND user_id=$2", ws, f.requester); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("bounded_batch_quota_preserves_existing_originals", func(t *testing.T) {
		var count int
		if err := l.owner.QueryRow(l.ctx, "SELECT count(*) FROM topology_neighbor_batches WHERE workspace_id=$1 AND connector_id=$2", ws, f.connector).Scan(&count); err != nil {
			t.Fatal(err)
		}
		for ; count < 500; count++ {
			id := ID()
			original := f.original(id)
			original["observations"] = []Object{}
			if err := with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, original, 0, nil) }); err != nil {
				t.Fatal(err)
			}
		}
		id := ID()
		original := f.original(id)
		original["observations"] = []Object{}
		topologySchemaCode(t, with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, original, 0, nil) }), "54000")
		if err := l.owner.QueryRow(l.ctx, "SELECT count(*) FROM topology_neighbor_batches WHERE workspace_id=$1 AND connector_id=$2", ws, f.connector).Scan(&count); err != nil || count != 500 {
			t.Fatal("quota denial changed retained originals", count, err)
		}
	})
	t.Run("quarantine_fences_topology_history", func(t *testing.T) {
		var before, after []byte
		const rows = `SELECT jsonb_build_object('batches',(SELECT jsonb_agg(to_jsonb(b) ORDER BY id) FROM topology_neighbor_batches b),'links',(SELECT jsonb_agg(to_jsonb(l) ORDER BY id) FROM topology_neighbor_links l),'generations',(SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM topology_graph_generations g))`
		if err := l.owner.QueryRow(l.ctx, rows).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if _, err := l.owner.Exec(l.ctx, "SELECT quarantine_installation((SELECT id FROM installation_identity WHERE singleton),$1,$2,'Disposable topology quarantine fixture')", ws, f.hash); err != nil {
			t.Fatal(err)
		}
		id := ID()
		err := with(func(tx *Tx) error { return f.insert(l.ctx, tx, id, f.original(id), 2, nil) })
		if err == nil {
			t.Fatal("quarantined installation admitted topology")
		}
		if err = l.owner.QueryRow(l.ctx, rows).Scan(&after); err != nil || string(before) != string(after) {
			t.Fatal("actual quarantine changed retained topology originals", err)
		}
	})
	t.Log("actual PostgreSQL17/current-schema non-owner pgx: exact retained original and projections, optional freshness, forced RLS, corruption/missing ordinal rollback, append-only grants, concurrent duplicate, current reviewer and quarantine fences; device acquisition/production unqualified")
}
