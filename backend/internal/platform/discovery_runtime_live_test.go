package platform

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// These are the schema035–042 domains previously inaccessible to the admitted
// runtime. Fixtures below are labelled SQL-component inputs, not measurements,
// signed producer evidence, authenticated HTTP or production qualification.
var discoveryRuntimeRegressionTables = []string{
	"link_claims", "interface_entities", "vlan_entities",
	"osquery_packs", "osquery_hosts", "osquery_runs",
	"osquery_agent_keys", "osquery_agent_receipts",
	"zeek_sensors", "zeek_runs", "zeek_observations",
	"zeek_sensor_keys", "zeek_sensor_receipts",
}

func discoveryRuntimeImmutable(table string) bool {
	switch table {
	case "osquery_runs", "osquery_agent_receipts", "zeek_runs", "zeek_observations", "zeek_sensor_receipts":
		return true
	}
	return false
}

func discoveryRuntimeFixture(table, id string, at time.Time) Object {
	stamp, before := Stamp(at), Stamp(at.Add(-time.Hour))
	hash := strings.Repeat("a", 64)
	row := Object{"id": id, "schema_version": 1, "reason": "Labelled database runtime component fixture",
		"name": "Runtime fixture", "observed_at": stamp, "received_at": stamp,
		"host_key": "fixture-host", "hostname": "fixture-host", "platform": "linux",
		"sensor_key": "fixture-sensor", "run_key": "fixture-run", "key_id": "fixture-key",
		"state": "active", "source": "manual", "source_ref": "", "device": "fixture-device",
		"if_index": 1, "if_name": "eth0", "deployment": "fixture", "engine_version": "9.0.1",
		"window_from": before, "window_to": stamp, "script_hash": hash,
	}
	switch table {
	case "link_claims":
		row["record_type"], row["kind"], row["provider"] = "link_claim", "cable", ""
		row["endpoint_a"] = Object{"device": "fixture-a", "if_index": 1, "if_name": "eth0"}
		row["endpoint_b"] = Object{"device": "fixture-b", "if_index": 1, "if_name": "eth0"}
	case "interface_entities":
		row["record_type"] = "interface_entity"
	case "vlan_entities":
		row["record_type"], row["vlan_id"] = "vlan_entity", 10
	case "osquery_packs":
		row["record_type"], row["description"], row["definition_hash"] = "osquery_pack", "Labelled SQL fixture", hash
		row["queries"], row["revision"], row["supersedes"] = []Object{{"id": "fixture", "sql": "SELECT name FROM os_version"}}, 1, ""
	case "osquery_hosts":
		row["record_type"], row["state"] = "osquery_host", "enrolled"
	case "osquery_runs":
		row["record_type"], row["state"], row["pack_id"] = "osquery_run", "complete", ID()
		row["pack_revision"], row["pack_hash"] = 1, hash
		row["started_at"], row["finished_at"], row["queries"] = before, stamp, []Object{{"id": "fixture", "state": "complete"}}
	case "osquery_agent_keys", "zeek_sensor_keys":
		row["record_type"], row["state"] = "osquery_agent_key", "enrolled"
		if table == "zeek_sensor_keys" {
			row["record_type"] = "zeek_sensor_key"
		}
		row["algorithm"], row["public_key"], row["fingerprint"] = "ed25519", strings.Repeat("A", 43)+"=", hash
	case "osquery_agent_receipts", "zeek_sensor_receipts":
		row["record_type"] = "osquery_agent_receipt"
		if table == "zeek_sensor_receipts" {
			row["record_type"] = "zeek_sensor_receipt"
		}
		row["sequence"], row["nonce"], row["envelope_sha256"] = 1, strings.Repeat("b", 32), hash
		row["pack_id"], row["pack_revision"], row["pack_hash"], row["run_id"] = ID(), 1, hash, ID()
		row["issued_at"], row["accepted_at"] = stamp, stamp
	case "zeek_sensors":
		row["record_type"], row["state"], row["site"], row["mode"] = "zeek_sensor", "enrolled", "Fixture", "offline"
		row["scripts"], row["paths"] = []Object{{"name": "fixture", "sha256": hash}}, []string{"fixture:eth0"}
	case "zeek_runs":
		row["record_type"], row["state"], row["packets"], row["paths"] = "zeek_run", "complete", Object{"state": "unknown"}, []string{"fixture:eth0"}
	case "zeek_observations":
		row["record_type"], row["state"], row["epoch"], row["sessions"], row["truncated"] = "zeek_observation", "live", 1, []Object{}, false
	default:
		panic("unlisted runtime regression table")
	}
	return row
}

func requireRuntimeSQLState(t *testing.T, err error, expected string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != expected {
		t.Fatalf("expected SQLSTATE %s; got %v", expected, err)
	}
}

func TestDiscoveryDomainRuntimeIsolationLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx := lab.ctx
	for _, table := range discoveryRuntimeRegressionTables {
		t.Run(table, func(t *testing.T) {
			id := ID()
			for _, ws := range lab.scope[:2] {
				err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
					return tx.discoveryPut(ctx, table, discoveryRuntimeFixture(table, id, tx.now), 0)
				})
				if err != nil {
					t.Fatal("admitted runtime domain insert failed", err)
				}
			}
			for _, ws := range lab.scope[:2] {
				err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
					var count int
					if err := tx.sql.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
						return err
					}
					if count != 1 {
						return fmt.Errorf("raw RLS scope count=%d, want1", count)
					}
					row, err := tx.discoveryGet(ctx, table, id)
					if err != nil {
						return err
					}
					if Str(row, "workspace_id") != ws {
						return errors.New("overlapping ID crossed workspace")
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			// One physical pooled connection, without a WHERE clause or workspace GUC.
			var count int
			if err := lab.store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
				t.Fatal("transaction-local workspace leaked on reuse", count, err)
			}
			for _, scope := range []string{"", "not-a-uuid", lab.scope[2]} {
				tx, err := lab.store.Pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				_, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", scope)
				if err == nil {
					err = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count)
				}
				_ = tx.Rollback(ctx)
				if scope == "not-a-uuid" {
					requireRuntimeSQLState(t, err, "22P02")
				} else if err != nil || count != 0 {
					t.Fatal("unscoped/foreign read", count, err)
				}
			}
			// Reuse the same physical connection with absent, malformed or
			// foreign context; WITH CHECK must deny valid own-scope inserts.
			for _, scope := range []string{"", "not-a-uuid", lab.scope[2]} {
				row := discoveryRuntimeFixture(table, ID(), time.Now())
				row["workspace_id"], row["version"] = lab.scope[0], 1
				row["sequence"], row["nonce"], row["epoch"] = 3, strings.Repeat("d", 32), 3
				tx, err := lab.store.Pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				_, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", scope)
				if err == nil {
					_, err = tx.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", lab.scope[0], Str(row, "id"), Marshal(row))
				}
				_ = tx.Rollback(ctx)
				want := "42501"
				if scope == "not-a-uuid" {
					want = "22P02"
				}
				requireRuntimeSQLState(t, err, want)
			}
			// A valid new record explicitly targets the other workspace while context
			// remains A; a policy WITH CHECK must reject it independently of helpers.
			foreign := discoveryRuntimeFixture(table, ID(), time.Now())
			foreign["workspace_id"], foreign["version"] = lab.scope[1], 1
			foreign["sequence"], foreign["nonce"], foreign["epoch"] = 2, strings.Repeat("c", 32), 2
			err := lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				_, err := tx.sql.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", lab.scope[1], Str(foreign, "id"), Marshal(foreign))
				return err
			})
			requireRuntimeSQLState(t, err, "42501")
			err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				tag, err := tx.sql.Exec(ctx, "UPDATE "+table+" SET version=version+1,data=jsonb_set(data,'{version}',to_jsonb(version+1)) WHERE workspace_id=$1", lab.scope[1])
				if err == nil && tag.RowsAffected() != 0 {
					return errors.New("foreign update was visible")
				}
				return err
			})
			if discoveryRuntimeImmutable(table) {
				requireRuntimeSQLState(t, err, "42501")
			} else if err != nil {
				t.Fatal(err)
			}
			err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				_, err := tx.sql.Exec(ctx, "UPDATE "+table+" SET workspace_id=$1::uuid,data=jsonb_set(data,'{workspace_id}',to_jsonb($1::text)) WHERE workspace_id=$2 AND id=$3", lab.scope[1], lab.scope[0], id)
				return err
			})
			requireRuntimeSQLState(t, err, "42501")
			if table == "osquery_agent_keys" || table == "zeek_sensor_keys" {
				err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
					row, err := tx.discoveryGet(ctx, table, id)
					if err != nil {
						return err
					}
					row["public_key"] = strings.Repeat("B", 43) + "="
					return tx.discoveryPut(ctx, table, row, Num(row, "version"))
				})
				requireRuntimeSQLState(t, err, "42501")
			}
			// Same-scope immutable evidence cannot be edited. Mutable controls can
			// make their actual terminal transition, but terminal revival stays denied.
			err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				row, err := tx.discoveryGet(ctx, table, id)
				if err != nil {
					return err
				}
				switch table {
				case "link_claims", "interface_entities", "vlan_entities":
					row["state"] = "retracted"
				case "osquery_packs":
					row["state"] = "superseded"
				case "osquery_hosts":
					row["state"] = "revoked"
				case "osquery_agent_keys", "zeek_sensors", "zeek_sensor_keys":
					row["state"] = "retired"
				}
				return tx.discoveryPut(ctx, table, row, Num(row, "version"))
			})
			if discoveryRuntimeImmutable(table) {
				requireRuntimeSQLState(t, err, "42501")
			} else if err != nil {
				t.Fatal("valid control transition", err)
			}
			if !discoveryRuntimeImmutable(table) {
				err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
					row, err := tx.discoveryGet(ctx, table, id)
					if err != nil {
						return err
					}
					row["state"] = discoveryRuntimeFixture(table, id, tx.now)["state"]
					return tx.discoveryPut(ctx, table, row, Num(row, "version"))
				})
				if err == nil {
					t.Fatal("terminal state was revived")
				}
			}
			err = lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				_, err := tx.sql.Exec(ctx, "DELETE FROM "+table+" WHERE id=$1", id)
				return err
			})
			requireRuntimeSQLState(t, err, "42501")
		})
	}
	lab.assertAllConnectionsClean(t)
}

func TestDiscoveryDomainRuntimeReadinessLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx := lab.ctx
	role := `"` + lab.store.Pool.Config().ConnConfig.User + `"`
	boundary := "workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid"
	for _, table := range discoveryRuntimeRegressionTables {
		t.Run(table, func(t *testing.T) {
			type drift struct{ name, breakSQL, repairSQL string }
			cases := []drift{
				{"force", "ALTER TABLE " + table + " NO FORCE ROW LEVEL SECURITY", "ALTER TABLE " + table + " FORCE ROW LEVEL SECURITY"},
				{"enabled", "ALTER TABLE " + table + " DISABLE ROW LEVEL SECURITY", "ALTER TABLE " + table + " ENABLE ROW LEVEL SECURITY"},
				{"select", "REVOKE SELECT ON " + table + " FROM " + role, "GRANT SELECT ON " + table + " TO " + role},
				{"insert", "REVOKE INSERT ON " + table + " FROM " + role, "GRANT INSERT ON " + table + " TO " + role},
				{"delete", "GRANT DELETE ON " + table + " TO " + role, "REVOKE DELETE ON " + table + " FROM " + role},
				{"policy", "DROP POLICY workspace_boundary ON " + table, "CREATE POLICY workspace_boundary ON " + table + " USING(" + boundary + ") WITH CHECK(" + boundary + ")"},
				{"broad_policy", "ALTER POLICY workspace_boundary ON " + table + " USING(true) WITH CHECK(true)", "ALTER POLICY workspace_boundary ON " + table + " USING(" + boundary + ") WITH CHECK(" + boundary + ")"},
				{"extra_policy", "CREATE POLICY unexpected_policy ON " + table + " USING(true) WITH CHECK(true)", "DROP POLICY unexpected_policy ON " + table},
			}
			if discoveryRuntimeImmutable(table) {
				cases = append(cases, drift{"immutable_column_update", "GRANT UPDATE(data) ON " + table + " TO " + role, "REVOKE UPDATE(data) ON " + table + " FROM " + role})
			} else {
				cases = append(cases, drift{"mutable_update", "REVOKE UPDATE ON " + table + " FROM " + role, "GRANT UPDATE ON " + table + " TO " + role})
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					if _, err := lab.owner.Exec(ctx, c.breakSQL); err != nil {
						t.Fatal(err)
					}
					err := lab.store.SchemaReady(ctx)
					_, repairErr := lab.owner.Exec(ctx, c.repairSQL)
					if repairErr != nil {
						t.Fatal("owned readiness fixture repair failed", repairErr)
					}
					if err == nil {
						t.Fatal("readiness accepted domain grant/policy drift")
					}
					if err = lab.store.SchemaReady(ctx); err != nil {
						t.Fatal("readiness did not recover after repair", err)
					}
				})
			}
		})
	}
}
