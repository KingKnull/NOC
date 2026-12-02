package platform

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"noc.local/platform/internal/dbschema"
)

func TestRuntimeRequiresCompleteDeclaredEmbeddedSchema(t *testing.T) {
	version, err := requiredSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if version != dbschema.Current {
		t.Fatal("runtime readiness and recovery contract differ")
	}
}

func TestRuntimeSchemaReadinessRejectsLedgerGapAtSameCountMaximum(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; actual PostgreSQL migration-ledger readiness unverified")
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
	name := "noc_schema_" + strings.ToLower(Token()[:12])
	quoted := pgx.Identifier{name}.Sanitize()
	runtimeRole, runtimePassword := name+"_runtime", Token()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error("disposable schema database cleanup failed")
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+pgx.Identifier{runtimeRole}.Sanitize()); err != nil {
			t.Error("disposable schema runtime role cleanup failed")
		}
	}()
	u.Path, u.RawPath = "/"+name, ""
	query := u.Query()
	query.Del("dbname")
	query.Del("database")
	u.RawQuery = query.Encode()
	config, err := pgx.ParseConfig(u.String())
	if err != nil || config.Database != name {
		t.Fatal("resolved disposable database differs; no migration attempted")
	}
	if err = Migrate(ctx, u.String(), runtimeRole, runtimePassword); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Ledger mutation and replay use the owned administration connection, while
	// actual application readiness runs as an admitted non-owner runtime role.
	runtimeConfig, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	runtimeConfig.ConnConfig.User, runtimeConfig.ConnConfig.Password = runtimeRole, runtimePassword
	runtimePool, err := pgxpool.NewWithConfig(ctx, runtimeConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer runtimePool.Close()
	store := &Store{Pool: runtimePool}
	if err = store.RuntimeRoleReady(ctx); err != nil {
		t.Fatal("schema readiness fixture runtime was not admitted", err)
	}
	// A first worker cycle persists disabled detector drafts. Restarting dev
	// must not let migration 023 narrow the kind constraint below schema 043.
	replayWorkspace := ID()
	if _, err = pool.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Populated log migration replay fixture')", replayWorkspace); err != nil {
		t.Fatal(err)
	}
	kinds := []string{"source", "rule", "saved_search", "receipt", "detection", "evidence", "search_history", "retention", "export", "baseline", "anomaly", "detector_config", "investigation", "template"}
	if _, err = pool.Exec(ctx, `WITH fixture AS (
 SELECT gen_random_uuid() id,kind FROM unnest($2::text[]) kind
)
 INSERT INTO log_records(workspace_id,id,kind,data,version)
 SELECT $1::uuid,id,kind,jsonb_build_object('id',id::text,'workspace_id',$1::uuid::text,
 'site','','version',1,'created_at','2026-11-20T00:00:00Z',
 'updated_at','2026-11-20T00:00:00Z','fixture','migration replay'),1 FROM fixture`, replayWorkspace, kinds); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO log_record_history(workspace_id,record_id,version,data) SELECT workspace_id,id,version,data FROM log_records WHERE workspace_id=$1", replayWorkspace); err != nil {
		t.Fatal(err)
	}
	const replaySnapshot = `SELECT jsonb_build_object(
 'records',(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM log_records r),
 'history',(SELECT jsonb_agg(to_jsonb(h) ORDER BY record_id,version) FROM log_record_history h),
 'ledger',(SELECT jsonb_agg(to_jsonb(s) ORDER BY version) FROM schema_migrations s),
 'constraint',(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='log_records'::regclass AND conname='log_records_kind_check'),
 'rls',(SELECT jsonb_agg(jsonb_build_object('table',relname,'enabled',relrowsecurity,'forced',relforcerowsecurity) ORDER BY relname) FROM pg_class WHERE oid IN ('log_records'::regclass,'log_record_history'::regclass))
 )::text`
	var original string
	if err = pool.QueryRow(ctx, replaySnapshot).Scan(&original); err != nil {
		t.Fatal(err)
	}
	// Commissioning replays idempotent migration scripts. The recovery bridge
	// must remain effective after that replay rather than duplicate or disappear.
	if err = Migrate(ctx, u.String(), "", ""); err != nil {
		t.Fatal("migration replay failed", err)
	}
	var restored string
	if err = pool.QueryRow(ctx, replaySnapshot).Scan(&restored); err != nil || original != restored {
		t.Fatal("migration replay changed log records, history, ledger, kind constraint or RLS", err)
	}
	// Keeping the expanded constraint must not admit arbitrary record kinds.
	_, err = pool.Exec(ctx, `WITH fixture AS (SELECT gen_random_uuid() id)
 INSERT INTO log_records(workspace_id,id,kind,data,version)
 SELECT $1::uuid,id,'unknown_kind',jsonb_build_object('id',id::text,'workspace_id',$1::uuid::text,
 'site','','version',1,'created_at','2026-11-20T00:00:00Z',
 'updated_at','2026-11-20T00:00:00Z'),1 FROM fixture`, replayWorkspace)
	var kindError *pgconn.PgError
	if !errors.As(err, &kindError) || kindError.Code != "23514" || kindError.ConstraintName != "log_records_kind_check" {
		t.Fatal("migration replay no longer rejects unknown log record kinds", err)
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal("complete migration set did not pass readiness", err)
	}
	// Preserve the exact original ledger row to restore this disposable test
	// after proving that the previous count/maximum criterion would pass.
	var appliedAt time.Time
	if err = pool.QueryRow(ctx, "DELETE FROM schema_migrations WHERE version=1 RETURNING applied_at").Scan(&appliedAt); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO schema_migrations(version,applied_at) VALUES(0,$1)", appliedAt); err != nil {
		t.Fatal(err)
	}
	var maximum, count int
	if err = pool.QueryRow(ctx, "SELECT max(version),count(*) FROM schema_migrations").Scan(&maximum, &count); err != nil || maximum != dbschema.Current || count != dbschema.Current {
		t.Fatal("test no longer preserves misleading migration aggregates", err)
	}
	if err = store.SchemaReady(ctx); err == nil || !strings.Contains(err.Error(), "migration set") {
		t.Fatal("readiness accepted a missing required migration", err)
	}
	workspace := ID()
	if _, err = pool.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Disposable schema admission fixture')", workspace); err != nil {
		t.Fatal(err)
	}
	for name, statement := range map[string]string{
		"quarantine": "SELECT quarantine_installation((SELECT id FROM installation_identity WHERE singleton),$1,repeat('a',64),'Disposable incomplete-schema fixture')",
		"evidence":   "SELECT apply_recovery_evidence($1,gen_random_uuid(),repeat('a',64),'Disposable incomplete-schema fixture')",
	} {
		_, err = pool.Exec(ctx, statement, workspace)
		var pgError *pgconn.PgError
		if !errors.As(err, &pgError) || pgError.Code != "23514" || !strings.Contains(pgError.Message, "migration ledger") {
			t.Fatalf("%s SQL recovery admission did not reject the incomplete ledger: %v", name, err)
		}
	}
	if _, err = pool.Exec(ctx, "UPDATE schema_migrations SET version=1 WHERE version=0"); err != nil {
		t.Fatal(err)
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal("restored complete migration ledger did not pass readiness", err)
	}
}
