package platform

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"noc.local/platform/db"
	"noc.local/platform/internal/dbschema"
	"sort"
	"strconv"
	"strings"
)

func requiredSchemaVersion() (int, error) {
	entries, err := db.Migrations.ReadDir("migrations")
	if err != nil {
		return 0, err
	}
	versions := []int{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil {
			return 0, err
		}
		versions = append(versions, version)
	}
	sort.Ints(versions)
	if err := dbschema.ValidateCurrentVersions(versions); err != nil {
		return 0, fmt.Errorf("embedded migrations differ from the application's supported schema: %w", err)
	}
	return dbschema.Current, nil
}
func (s *Store) SchemaReady(ctx context.Context) error {
	if s.Pool == nil {
		return nil
	}
	_, err := requiredSchemaVersion()
	if err != nil {
		return err
	}
	var versions []int
	if err = s.Pool.QueryRow(ctx, dbschema.CurrentVersionsSQL).Scan(&versions); err != nil {
		return err
	}
	if err = dbschema.ValidateCurrentVersions(versions); err != nil {
		return fmt.Errorf("database schema is incompatible with this application; commission the matching migrations: %w", err)
	}
	var responseAuthority bool
	if err = s.Pool.QueryRow(ctx, "SELECT has_function_privilege(current_user,to_regprocedure('lock_response_member(uuid,uuid)'),'EXECUTE') IS TRUE").Scan(&responseAuthority); err != nil {
		return err
	}
	if !responseAuthority {
		return fmt.Errorf("response authority functions are missing; reapply matching migrations and runtime grants")
	}
	return s.RecoveryReady(ctx)
}

func Migrate(ctx context.Context, dsn, runtimeName, password string) error {
	if _, err := requiredSchemaVersion(); err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(8172821)"); err != nil {
		return err
	}
	entries, err := db.Migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		script, readErr := db.Migrations.ReadFile("migrations/" + entry.Name())
		if readErr != nil {
			return readErr
		}
		if _, err = tx.Exec(ctx, string(script)); err != nil {
			return err
		}
	}
	if runtimeName != "" {
		role := pgx.Identifier{runtimeName}.Sanitize()
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)", runtimeName).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err = tx.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE"); err != nil {
				return err
			}
		}
		if password != "" {
			if _, err = tx.Exec(ctx, "ALTER ROLE "+role+" PASSWORD '"+strings.ReplaceAll(password, "'", "''")+"'"); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "ALTER ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE"); err != nil {
			return err
		}
		grants, readErr := db.Migrations.ReadFile("runtime_grants.sql")
		if readErr != nil {
			return readErr
		}
		if _, err = tx.Exec(ctx, strings.ReplaceAll(string(grants), "NOC_RUNTIME_ROLE", role)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func Open(ctx context.Context, cfg Config) (*Store, error) {
	dsn := cfg.DatabaseURL
	if cfg.Dev {
		password := Token()
		if err := Migrate(ctx, dsn, "noc_runtime", password); err != nil {
			return nil, err
		}
		connection, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			return nil, err
		}
		connection.ConnConfig.User = "noc_runtime"
		connection.ConnConfig.Password = password
		dsn = connection.ConnConfig.ConnString()
		// ConnString retains the original string; use the modified configuration directly.
		connection.MaxConns = 12
		pool, err := pgxpool.NewWithConfig(ctx, connection)
		if err != nil {
			return nil, err
		}
		if err = pool.Ping(ctx); err != nil {
			pool.Close()
			return nil, err
		}
		store := &Store{Pool: pool}
		if err = store.SchemaReady(ctx); err != nil {
			pool.Close()
			return nil, err
		}
		return store, nil
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	var elevated, owner bool
	if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE (rolsuper OR rolbypassrls) AND pg_has_role(current_user,oid,'MEMBER'))").Scan(&elevated); err != nil {
		pool.Close()
		return nil, err
	}
	if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relname='assets' AND pg_has_role(current_user,c.relowner,'MEMBER'))").Scan(&owner); err != nil {
		pool.Close()
		return nil, err
	}
	if elevated || owner {
		pool.Close()
		return nil, fmt.Errorf("runtime database role must be non-owner without superuser/BYPASSRLS")
	}
	store := &Store{Pool: pool}
	if err = store.SchemaReady(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}
