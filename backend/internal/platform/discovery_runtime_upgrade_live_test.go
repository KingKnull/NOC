package platform

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"noc.local/platform/db"
	"noc.local/platform/internal/dbschema"
)

// Historical fixture copied byte-for-byte from the frozen schema043 baseline.
// It intentionally excludes the new domain grants; production grants continue
// to come only from backend/db/runtime_grants.sql.
//
//go:embed testdata/schema043_runtime_grants.sql
var schema043RuntimeGrants string

//go:embed testdata/schema044_runtime_grants.sql
var schema044RuntimeGrants string

//go:embed testdata/schema045_runtime_grants.sql
var schema045RuntimeGrants string

//go:embed testdata/schema046_runtime_grants.sql
var schema046RuntimeGrants string

func TestDiscoveryDomainRuntimeUpgradeReplayLive(t *testing.T) {
	for _, version := range []int{43, 44, 45, 46} {
		t.Run(fmt.Sprintf("schema%03d", version), func(t *testing.T) { checkDomainRuntimeUpgrade(t, version) })
	}
}
func checkDomainRuntimeUpgrade(t *testing.T, historicalSchema int) {
	grants, grantHash := schema043RuntimeGrants, "65ee051ff31db94c60aaad0bb22af13ce2736d71ee60fc10c6ed9d0e642ee5df"
	if historicalSchema == 44 {
		grants, grantHash = schema044RuntimeGrants, "d40572453e92e3200ac7af6a67233e21bc12951c5ac86990a9d513f9189a2cbb"
	}

	if historicalSchema == 45 {
		grants, grantHash = schema045RuntimeGrants, "c5f6acbb60d4034f5cd90247f4698bdd50d1253f284a1ea2e69cd2e5cb858723"
	}
	if historicalSchema == 46 {
		grants, grantHash = schema046RuntimeGrants, "c5f6acbb60d4034f5cd90247f4698bdd50d1253f284a1ea2e69cd2e5cb858723"
	}
	lab := newPooledWorkspaceLab(t, 1)
	ctx := lab.ctx
	if fmt.Sprintf("%x", sha256.Sum256([]byte(grants))) != grantHash {
		t.Fatal("historical grant fixture differs from frozen schema043 source")
	}
	suffix := strings.ToLower(Token()[:12])
	database, role := "noc_domain_upgrade_"+suffix, "noc_domain_upgrade_role_"+suffix
	quotedDB, quotedRole := pgx.Identifier{database}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err := lab.owner.Exec(ctx, "CREATE DATABASE "+quotedDB+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := lab.owner.Exec(cleanup, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); err != nil {
			t.Error("owned upgrade database cleanup failed", err)
		}
		if _, err := lab.owner.Exec(cleanup, "DROP ROLE IF EXISTS "+quotedRole); err != nil {
			t.Error("owned upgrade role cleanup failed", err)
		}
	})
	u, err := url.Parse(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal("invalid test URI")
	}
	u.Path, u.RawPath = "/"+database, ""
	q := u.Query()
	for _, key := range []string{"dbname", "database", "options", "role"} {
		q.Del(key)
	}
	u.RawQuery = q.Encode()
	config, err := pgx.ParseConfig(u.String())
	if err != nil || config.Database != database {
		t.Fatal("resolved upgrade database differs; no migration attempted")
	}
	owner, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal("owned upgrade connection unavailable")
	}
	t.Cleanup(func() { owner.Close(context.Background()) })
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(8172821)"); err != nil {
		t.Fatal(err)
	}
	entries, err := db.Migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil {
			t.Fatal(err)
		}
		if version > historicalSchema {
			continue
		}
		script, err := db.Migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, string(script)); err != nil {
			t.Fatal("historical migration", entry.Name(), err)
		}
	}
	if _, err = tx.Exec(ctx, "CREATE ROLE "+quotedRole+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, strings.ReplaceAll(grants, "NOC_RUNTIME_ROLE", quotedRole)); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	scopes := []string{ID(), ID()}
	for _, ws := range scopes {
		if _, err = owner.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Labelled retained schema043 fixture')", ws); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range discoveryRuntimeRegressionTables {
		var oldAccess, oldRLS bool
		if err = owner.QueryRow(ctx, "SELECT has_table_privilege($1,$2,'SELECT'),relrowsecurity FROM pg_class WHERE oid=$2::regclass", role, table).Scan(&oldAccess, &oldRLS); err != nil || oldAccess != (historicalSchema >= 44) || oldRLS != (historicalSchema >= 44) {
			t.Fatal("historical fixture did not reproduce missing access/RLS", table, err)
		}
		id := ID()
		for _, ws := range scopes {
			row := discoveryRuntimeFixture(table, id, time.Now().UTC())
			row["workspace_id"], row["version"] = ws, 1
			if _, err = owner.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, id, Marshal(row)); err != nil {
				t.Fatal("retained historical row", table, err)
			}
		}
	}
	for _, ws := range scopes {
		rootID := ID()
		for stage := 0; stage <= 2; stage += 2 {
			id := rootID
			if stage > 0 {
				id = ID()
			}
			row := Object{"id": id, "workspace_id": ws, "version": 1, "root_id": rootID, "stage": stage, "state": "cancelled", "ack_state": "awaiting", "created_at": "2026-12-02T00:00:00.123456789Z", "ack_deadline_at": "2026-12-02T00:05:00.123456789Z", "fallback_due_at": "2026-12-02T00:10:00.123456789Z", "fixture_unknown": Object{"preserve": "opaque labelled migration fixture"}, "alert_id": ID()}
			if _, err = owner.Exec(ctx, "INSERT INTO notifications(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, id, Marshal(row)); err != nil {
				t.Fatal("retained paging fixture", err)
			}
		}
	}
	recordID := ID()
	stamp := Stamp(time.Now().UTC())
	record := Object{"id": recordID, "workspace_id": scopes[0], "site": "Fixture", "version": 1, "created_at": stamp, "updated_at": stamp, "fixture": "retained anomaly baseline"}
	if _, err = owner.Exec(ctx, "INSERT INTO log_records(workspace_id,id,kind,data,version) VALUES($1,$2,'baseline',$3,1)", scopes[0], recordID, Marshal(record)); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "INSERT INTO log_record_history(workspace_id,record_id,version,data) SELECT workspace_id,id,version,data FROM log_records WHERE id=$1", recordID); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	rows, err := owner.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(names) != 96 {
		t.Fatal("historical complete table census differs", len(names), err)
	}
	snapshot := func() map[string]string {
		t.Helper()
		values := map[string]string{}
		for _, name := range names {
			predicate := ""
			if name == "schema_migrations" {
				predicate = fmt.Sprintf(" WHERE r.version<=%d", historicalSchema)
			}
			snapshotRow := "to_jsonb(r)"
			if name == "notifications" && historicalSchema < 46 {
				snapshotRow = "(to_jsonb(r)-'alert_id')"
			}
			var value string
			if err := owner.QueryRow(ctx, "SELECT coalesce(jsonb_agg("+snapshotRow+" ORDER BY "+snapshotRow+"::text),'[]'::jsonb)::text FROM "+pgx.Identifier{name}.Sanitize()+" r"+predicate).Scan(&value); err != nil {
				t.Fatal("retained table census", name, err)
			}
			values[name] = value
		}
		return values
	}
	retained := snapshot()
	password := Token()
	if historicalSchema == 45 {
		t.Run("refuse_unowned_projection_column", func(t *testing.T) {
			if _, err := owner.Exec(ctx, "ALTER TABLE notifications ADD COLUMN alert_id uuid"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := owner.Exec(ctx, "ALTER TABLE notifications DROP COLUMN alert_id"); err != nil {
					t.Error("owned collision fixture cleanup", err)
				}
			})
			custom := ID()
			if _, err := owner.Exec(ctx, "UPDATE notifications SET alert_id=$1", custom); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(ctx, u.String(), role, password); err == nil || !strings.Contains(err.Error(), "unowned notification alert projection") {
				t.Fatal("migration did not refuse an operator-owned UUID column", err)
			}
			var preserved, latest int
			if err := owner.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE alert_id=$1", custom).Scan(&preserved); err != nil || preserved != 2*len(scopes) {
				t.Fatal("refused migration changed custom values", preserved, err)
			}
			if err := owner.QueryRow(ctx, "SELECT max(version) FROM schema_migrations").Scan(&latest); err != nil || latest != historicalSchema {
				t.Fatal("refused migration changed the migration ledger", latest, err)
			}
			unchanged := snapshot()
			for name, value := range retained {
				if unchanged[name] != value {
					t.Fatal("refused migration changed retained original columns", name)
				}
			}
		})
		for _, expression := range []string{
			"coalesce(data->>'alert_id','operator fallback')",
			"coalesce(CASE WHEN jsonb_typeof(data->'alert_id ')='string' THEN data->>'alert_id' END,'')",
		} {
			t.Run("refuse_unowned_lookup_expression", func(t *testing.T) {
				var original string
				if err := owner.QueryRow(ctx, "SELECT pg_get_indexdef('notification_alert_cohort'::regclass)").Scan(&original); err != nil {
					t.Fatal(err)
				}
				if _, err := owner.Exec(ctx, "DROP INDEX notification_alert_cohort; CREATE INDEX notification_alert_cohort ON notifications(workspace_id,("+expression+"),id)"); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if _, err := owner.Exec(ctx, "DROP INDEX notification_alert_cohort; "+original); err != nil {
						t.Error("owned index fixture cleanup", err)
					}
				})
				var before, after string
				if err := owner.QueryRow(ctx, "SELECT pg_get_indexdef('notification_alert_cohort'::regclass)").Scan(&before); err != nil {
					t.Fatal(err)
				}
				if err := Migrate(ctx, u.String(), role, password); err == nil || !strings.Contains(err.Error(), "unexpected notification lookup expression") {
					t.Fatal("migration did not refuse an operator lookup expression", err)
				}
				if err := owner.QueryRow(ctx, "SELECT pg_get_indexdef('notification_alert_cohort'::regclass)").Scan(&after); err != nil || before != after {
					t.Fatal("refused migration replaced the operator index", err)
				}
				unchanged := snapshot()
				for name, value := range retained {
					if unchanged[name] != value {
						t.Fatal("refused migration changed retained original columns", name)
					}
				}
			})
		}
	}

	if historicalSchema == 46 {
		t.Run("refuse_unowned_log_clock", func(t *testing.T) {
			if _, err := owner.Exec(ctx, "CREATE FUNCTION public.log_work_clock_047(raw text) RETURNS timestamptz LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := owner.Exec(ctx, "DROP FUNCTION public.log_work_clock_047(text)"); err != nil {
					t.Error(err)
				}
			})
			var before, after string
			if err := owner.QueryRow(ctx, "SELECT pg_get_functiondef('public.log_work_clock_047(text)'::regprocedure)").Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(ctx, u.String(), role, password); err == nil || !strings.Contains(err.Error(), "log-work clock function differs or is unowned") {
				t.Fatal("unowned function not refused", err)
			}
			if err := owner.QueryRow(ctx, "SELECT pg_get_functiondef('public.log_work_clock_047(text)'::regprocedure)").Scan(&after); err != nil || before != after {
				t.Fatal("unowned function changed", err)
			}
			unchanged := snapshot()
			for name, value := range retained {
				if unchanged[name] != value {
					t.Fatal("function refusal changed retained table", name)
				}
			}
		})
		t.Run("refuse_unowned_log_work_index", func(t *testing.T) {
			if _, err := owner.Exec(ctx, "CREATE INDEX log_work_due_047 ON log_records(workspace_id,id)"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := owner.Exec(ctx, "DROP INDEX log_work_due_047"); err != nil {
					t.Error(err)
				}
			})
			var before, after string
			if err := owner.QueryRow(ctx, "SELECT pg_get_indexdef('public.log_work_due_047'::regclass)").Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(ctx, u.String(), role, password); err == nil || !strings.Contains(err.Error(), "log-work index differs or is unowned") {
				t.Fatal("unowned index not refused", err)
			}
			if err := owner.QueryRow(ctx, "SELECT pg_get_indexdef('public.log_work_due_047'::regclass)").Scan(&after); err != nil || before != after {
				t.Fatal("unowned index changed", err)
			}
			var noFunctions bool
			if err := owner.QueryRow(ctx, "SELECT to_regprocedure('public.log_work_clock_047(text)') IS NULL AND to_regprocedure('public.log_work_ready_047(jsonb)') IS NULL").Scan(&noFunctions); err != nil || !noFunctions {
				t.Fatal("refused migration leaked function DDL", err)
			}
			unchanged := snapshot()
			for name, value := range retained {
				if unchanged[name] != value {
					t.Fatal("index refusal changed retained table", name)
				}
			}
		})
	}

	for _, phase := range []string{"upgrade", "replay"} {
		if phase == "replay" {
			if _, err := owner.Exec(ctx, "ALTER TABLE notifications DISABLE TRIGGER notification_alert_projection"); err != nil {
				t.Fatal(err)
			}
		}
		if err = Migrate(ctx, u.String(), role, password); err != nil {
			t.Fatal(phase, err)
		}
		after := snapshot()
		for name, value := range retained {
			if after[name] != value {
				t.Fatal(phase+" changed retained table rows", name)
			}
		}
		var inconsistent int
		if err = owner.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE alert_id IS DISTINCT FROM CASE WHEN jsonb_typeof(data->'alert_id')='string' AND data->>'alert_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN (data->>'alert_id')::uuid END").Scan(&inconsistent); err != nil || inconsistent != 0 {
			t.Fatal(phase+" native alert projection mismatch", inconsistent, err)
		}
		for _, function := range []string{"quarantine_installation(uuid,uuid,text,text)", "apply_recovery_evidence(uuid,uuid,text,text)"} {
			var definition string
			if err = owner.QueryRow(ctx, "SELECT pg_get_functiondef($1::regprocedure)", function).Scan(&definition); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(definition, fmt.Sprintf("generate_series(1,%d)", dbschema.Current)) {
				t.Fatal(phase+" retained stale recovery migration guard", function)
			}
		}
	}
	runtimeConfig, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	runtimeConfig.ConnConfig.User, runtimeConfig.ConnConfig.Password = role, password
	runtimeConfig.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, runtimeConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := &Store{Pool: pool}
	if err = store.RuntimeRoleReady(ctx); err != nil {
		t.Fatal("upgraded runtime authority", err)
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal("upgraded runtime schema/capability admission", err)
	}
	for _, ws := range scopes {
		if err = store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
			for _, table := range discoveryRuntimeRegressionTables {
				var count int
				if err := tx.sql.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
					return err
				}
				if count != 1 {
					return fmt.Errorf("upgraded RLS scope differs for %s: %d", table, count)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}
