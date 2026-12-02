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
	var responseAuthority, pagingClock, pagingProjection bool
	if err = s.Pool.QueryRow(ctx, `SELECT has_function_privilege(current_user,to_regprocedure('lock_response_member(uuid,uuid)'),'EXECUTE') IS TRUE, has_function_privilege(current_user,to_regprocedure('paging_clock_ns(text)'),'EXECUTE') IS TRUE,
 EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='public.notifications'::regclass AND attname='alert_id' AND NOT attisdropped AND atttypid='uuid'::regtype)
 AND EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='public.notifications'::regclass AND tgname='notification_alert_projection' AND tgfoid=to_regprocedure('sync_notification_alert_projection()') AND tgenabled IN ('O','A') AND tgtype=23)
 AND EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='public.notifications'::regclass AND conname='notification_alert_projection_matches' AND contype='c' AND convalidated)`).Scan(&responseAuthority, &pagingClock, &pagingProjection); err != nil {
		return err
	}
	if !responseAuthority {
		return fmt.Errorf("response authority functions are missing; reapply matching migrations and runtime grants")
	}
	if !pagingClock {
		return fmt.Errorf("paging clock authority is missing; apply matching migrations and runtime grants")
	}
	if !pagingProjection {
		return fmt.Errorf("notification alert projection is incomplete; apply matching migrations")
	}
	if err = s.logWorkClocksReady(ctx); err != nil {
		return err
	}
	if err = s.discoveryRuntimeReady(ctx); err != nil {
		return err
	}
	if err = s.networkJobsReady(ctx); err != nil {
		return err
	}
	return s.RecoveryReady(ctx)
}

// Migration versions alone do not prove the runtime can use a declared domain.
// Check the same allowlist used by SQL helpers, including the row boundary and
// minimum operation grants. Extra policies or evidence write privileges must
// fail closed rather than silently weakening the declared contract.
func (s *Store) discoveryRuntimeReady(ctx context.Context) error {
	mutable := make([]bool, len(discoveryTables))
	for index, table := range discoveryTables {
		mutable[index] = discoveryMutable(table)
	}
	const boundary = "(workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid)"
	var invalid int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM unnest($1::text[],$2::boolean[]) required(name,mutable)
 LEFT JOIN pg_class c ON c.oid=to_regclass('public.'||required.name)
 WHERE NOT coalesce(c.relrowsecurity AND c.relforcerowsecurity
  AND has_table_privilege(current_user,c.oid,'SELECT')
  AND has_table_privilege(current_user,c.oid,'INSERT')
  AND (CASE WHEN required.mutable THEN has_table_privilege(current_user,c.oid,'UPDATE')
       ELSE NOT has_any_column_privilege(current_user,c.oid,'UPDATE') END)
  AND NOT has_table_privilege(current_user,c.oid,'DELETE')
  AND (SELECT count(*)=1 AND bool_and(p.polname='workspace_boundary' AND p.polcmd='*'
       AND p.polpermissive AND p.polroles=ARRAY[0::oid]
       AND pg_get_expr(p.polqual,p.polrelid)=$3::text
       AND pg_get_expr(p.polwithcheck,p.polrelid)=$3::text)
       FROM pg_policy p WHERE p.polrelid=c.oid),false)`, discoveryTables[:], mutable, boundary).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid != 0 {
		return fmt.Errorf("discovery domain runtime privileges or workspace policies are incompatible; apply matching migrations and runtime grants")
	}
	return nil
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
	limits, err := databaseLimitsFromEnv()
	if err != nil {
		return nil, err
	}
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
		store := &Store{limits: limits, sqlTracing: true}
		connection.ConnConfig.Tracer = &databaseTracer{metrics: &store.database}
		pool, err := pgxpool.NewWithConfig(ctx, connection)
		if err != nil {
			return nil, err
		}
		if err = pool.Ping(ctx); err != nil {
			pool.Close()
			return nil, err
		}
		store.Pool = pool
		if err = store.RuntimeRoleReady(ctx); err != nil {
			pool.Close()
			return nil, err
		}
		if err = store.SchemaReady(ctx); err != nil {
			pool.Close()
			return nil, err
		}
		return store, nil
	}
	connection, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	store := &Store{limits: limits, sqlTracing: true}
	connection.ConnConfig.Tracer = &databaseTracer{metrics: &store.database}
	pool, err := pgxpool.NewWithConfig(ctx, connection)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	store.Pool = pool
	if err = store.RuntimeRoleReady(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err = store.SchemaReady(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}

// PostgreSQL role attributes are not inherited, but SET ROLE and ADMIN OPTION
// can make them available. Both authenticated and effective identities matter:
// a startup role override must not conceal a privileged session_user. Ordinary
// inherited application grants remain supported; inaccessible membership alone
// does not confer owner or role-attribute authority.
const runtimeRoleAuthoritySQL = `WITH RECURSIVE reachable(oid) AS (
 SELECT oid FROM pg_roles WHERE rolname IN (current_user,session_user)
 UNION
 SELECT m.roleid FROM pg_auth_members m JOIN reachable r ON m.member=r.oid
 WHERE m.set_option OR m.admin_option
)
 SELECT
 EXISTS(SELECT 1 FROM reachable r JOIN pg_roles p ON p.oid=r.oid
  WHERE p.rolsuper OR p.rolbypassrls OR p.rolcreaterole OR p.rolcreatedb OR p.rolreplication),
 EXISTS(SELECT 1 FROM reachable r JOIN pg_database d ON d.datname=current_database()
  WHERE pg_has_role(r.oid,d.datdba,'USAGE')),
 EXISTS(SELECT 1 FROM reachable r CROSS JOIN pg_namespace n WHERE n.nspname='public'
  AND (pg_has_role(r.oid,n.nspowner,'USAGE') OR has_schema_privilege(r.oid,n.oid,'CREATE'))),
 EXISTS(SELECT 1 FROM reachable r CROSS JOIN (
  SELECT c.relowner owner FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public'
  UNION SELECT p.proowner FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public'
  UNION SELECT t.typowner FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace WHERE n.nspname='public' AND t.typtype IN ('d','e')
 ) object_owner WHERE pg_has_role(r.oid,object_owner.owner,'USAGE')),
 EXISTS(SELECT 1 FROM reachable r CROSS JOIN pg_roles p WHERE p.rolname IN
  ('pg_execute_server_program','pg_read_server_files','pg_write_server_files','pg_write_all_data')
  AND pg_has_role(r.oid,p.oid,'USAGE'))`

// RuntimeRoleReady is read-only admission, not a grant/role repair operation.
// Trusted administration identities use separate commissioning connections.
func (s *Store) RuntimeRoleReady(ctx context.Context) error {
	if s.Pool == nil {
		return nil
	}
	var administrative, databaseOwner, schemaWriter, objectOwner, unrestricted bool
	if err := s.Pool.QueryRow(ctx, runtimeRoleAuthoritySQL).Scan(&administrative, &databaseOwner, &schemaWriter, &objectOwner, &unrestricted); err != nil {
		return err
	}
	if administrative || databaseOwner || schemaWriter || objectOwner || unrestricted {
		return fmt.Errorf("runtime database role must have no administrative, owner, schema CREATE, server-file/program or unrestricted-write authority")
	}
	return nil
}
