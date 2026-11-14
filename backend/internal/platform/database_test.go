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
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error("disposable schema database cleanup failed")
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
	if err = Migrate(ctx, u.String(), "", ""); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := &Store{Pool: pool}
	// Commissioning replays idempotent migration scripts. The recovery bridge
	// must remain effective after that replay rather than duplicate or disappear.
	if err = Migrate(ctx, u.String(), "", ""); err != nil {
		t.Fatal("migration replay failed", err)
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
