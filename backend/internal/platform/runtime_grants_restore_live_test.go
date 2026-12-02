package platform

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/db"
	"noc.local/platform/internal/recovery"
)

// Actual ACL-free pg_dump/pg_restore on newly owned databases. Compare with a
// freshly migrated source, rather than weakening a private-function readiness
// check or treating GRANT-to-runtime as equivalent to REVOKE-from-PUBLIC.
func TestRuntimeGrantsRestorePrivateFunctionPolicyLive(t *testing.T) {
	if os.Getenv("NOC_TEST_RESTORE_GRANTS") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL restore-grants runner required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal("dedicated loopback PostgreSQL administrator required")
	}
	store, _ := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("owned cluster administrator unavailable")
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	sourceURL := *origin
	sourceURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	source, err := pgx.Connect(ctx, sourceURL.String())
	if err != nil {
		t.Fatal("owned migrated source unavailable")
	}
	defer source.Close(context.Background())
	if _, err := source.Exec(ctx, "CREATE FUNCTION public.lab_intentionally_public() RETURNS integer LANGUAGE sql IMMUTABLE AS 'SELECT 1'"); err != nil {
		t.Fatal("public-function preservation control unavailable")
	}
	type policy struct {
		Signature string `json:"signature"`
		Public    bool   `json:"public_execute"`
		Runtime   bool   `json:"runtime_execute"`
	}
	catalog := func(conn *pgx.Conn, role string) []policy {
		t.Helper()
		rows, err := conn.Query(ctx, `SELECT p.oid::regprocedure::text,
 EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE a.grantee=0 AND a.privilege_type='EXECUTE'),
 has_function_privilege($1,p.oid,'EXECUTE')
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public' AND p.prokind='f' ORDER BY 1`, role)
		if err != nil {
			t.Fatal("function-policy catalogue unavailable")
		}
		defer rows.Close()
		result := []policy{}
		for rows.Next() {
			var row policy
			if err := rows.Scan(&row.Signature, &row.Public, &row.Runtime); err != nil {
				t.Fatal("function-policy catalogue row unavailable")
			}
			result = append(result, row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal("function-policy catalogue incomplete")
		}
		return result
	}
	wanted := catalog(source, store.Pool.Config().ConnConfig.User)
	private := 0
	for _, row := range wanted {
		if !row.Public {
			private++
		}
	}
	if private < 10 {
		t.Fatal("fresh migration did not establish a meaningful private-function policy")
	}
	pgBin := os.Getenv("NOC_PG_BIN")
	if !filepath.IsAbs(pgBin) {
		t.Fatal("explicit PostgreSQL tool directory required")
	}
	archive := filepath.Join(t.TempDir(), "database.dump")
	env, err := recovery.PostgresToolEnv(sourceURL.String())
	if err != nil {
		t.Fatal("owned source tool binding unavailable")
	}
	dump := exec.CommandContext(ctx, filepath.Join(pgBin, "pg_dump"), "--dbname="+sourceURL.Path[1:], "--format=custom", "--no-owner", "--no-privileges", "--file="+archive)
	dump.Env = env
	if output, err := dump.CombinedOutput(); err != nil {
		t.Fatalf("owned dump failed: %v %s", err, output)
	}
	name, role, password := "noc_acl_restore_"+Token()[:12], "noc_acl_runtime_"+Token()[:12], Token()
	nameID, roleID := pgx.Identifier{name}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+nameID); err != nil {
		t.Fatal("owned restore target creation failed")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+nameID+" WITH (FORCE)"); err != nil {
			t.Error("owned ACL target cleanup failed")
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+roleID); err != nil {
			t.Error("owned ACL runtime cleanup failed")
		}
	})
	targetURL := *origin
	targetURL.Path = "/" + name
	env, err = recovery.PostgresToolEnv(targetURL.String())
	if err != nil {
		t.Fatal("owned target tool binding unavailable")
	}
	restore := exec.CommandContext(ctx, filepath.Join(pgBin, "pg_restore"), "--dbname="+name, "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", archive)
	restore.Env = env
	if output, err := restore.CombinedOutput(); err != nil {
		t.Fatalf("owned restore failed: %v %s", err, output)
	}
	target, err := pgx.Connect(ctx, targetURL.String())
	if err != nil {
		t.Fatal("owned restored target unavailable")
	}
	defer target.Close(context.Background())
	if _, err := admin.Exec(ctx, "CREATE ROLE "+roleID+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD '"+password+"'"); err != nil {
		t.Fatal("owned restored runtime creation failed")
	}
	shape := func() []byte {
		t.Helper()
		var raw []byte
		if err := target.QueryRow(ctx, `SELECT jsonb_build_object(
 'functions',(SELECT jsonb_agg(jsonb_build_array(p.oid::regprocedure::text,pg_get_functiondef(p.oid)) ORDER BY p.oid::regprocedure::text) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public' AND p.prokind='f'),
 'indexes',(SELECT jsonb_agg(jsonb_build_array(c.relname,pg_get_indexdef(c.oid)) ORDER BY c.relname) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind='i'))`).Scan(&raw); err != nil {
			t.Fatal("restored function/index fingerprint unavailable")
		}
		return raw
	}
	before := shape()
	grants, err := db.Migrations.ReadFile("runtime_grants.sql")
	if err != nil {
		t.Fatal("matching runtime grant contract unavailable")
	}
	if _, err := target.Exec(ctx, strings.ReplaceAll(string(grants), "NOC_RUNTIME_ROLE", roleID)); err != nil {
		t.Fatal("runtime grant contract could not be applied to unchanged restore")
	}
	got := catalog(target, role)
	if !reflect.DeepEqual(wanted, got) {
		differences := []Object{}
		for i := range got {
			if i < len(wanted) && got[i] != wanted[i] {
				differences = append(differences, Object{"signature": got[i].Signature, "wanted_public": wanted[i].Public, "actual_public": got[i].Public, "wanted_runtime": wanted[i].Runtime, "actual_runtime": got[i].Runtime})
			}
		}
		t.Fatalf("restored function policy differs from fresh migrations: %s", Marshal(differences))
	}
	if !reflect.DeepEqual(before, shape()) {
		t.Fatal("grant replay changed immutable function bodies or stored index definitions")
	}
	if _, err := target.Exec(ctx, strings.ReplaceAll(string(grants), "NOC_RUNTIME_ROLE", roleID)); err != nil || !reflect.DeepEqual(got, catalog(target, role)) || !reflect.DeepEqual(before, shape()) {
		t.Fatal("grant replay was not idempotent")
	}
	targetURL.User = url.UserPassword(role, password)
	runtimeStore, err := Open(ctx, Config{DatabaseURL: targetURL.String()})
	if err != nil {
		t.Fatal("matching grants did not restore guarded runtime readiness", err)
	}
	defer runtimeStore.Pool.Close()
	var one int
	if err := runtimeStore.Pool.QueryRow(ctx, "SELECT public.lab_intentionally_public()").Scan(&one); err != nil || one != 1 {
		t.Fatal("intentionally public control was changed")
	}
	encoded, _ := json.Marshal(Object{"schema": 47, "functions_compared": len(wanted), "private_functions": private, "actual_acl_free_dump_restore": true, "fresh_and_restored_policy_equal": true, "function_bodies_and_indexes_unchanged": true, "grant_replay_idempotent": true, "guarded_runtime_ready": true, "intentionally_public_function_preserved": true, "production_ready": false})
	t.Log("RESTORE_GRANTS_EVIDENCE " + string(encoded))
}
