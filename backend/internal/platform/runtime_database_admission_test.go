package platform

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// This is a database component test on a separately created database/roles.
// It never edits an application database or performs privileged host actions.
func TestRuntimeDatabaseAdmissionRoleReachabilityAndPooledIsolation(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; real PostgreSQL runtime-role admission unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated PostgreSQL test URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("dedicated test connection failed")
	}
	defer admin.Close(ctx)
	var owner string
	if err = admin.QueryRow(ctx, "SELECT current_user").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	suffix := strings.ToLower(Token()[:12])
	database, runtime, group, bridge := "noc_role_"+suffix, "noc_runtime_"+suffix, "noc_group_"+suffix, "noc_bridge_"+suffix
	quotedDB, quotedRuntime, quotedGroup, quotedBridge, quotedOwner := pgx.Identifier{database}.Sanitize(), pgx.Identifier{runtime}.Sanitize(), pgx.Identifier{group}.Sanitize(), pgx.Identifier{bridge}.Sanitize(), pgx.Identifier{owner}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quotedDB+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	ownedDeveloperRole := false
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); err != nil {
			t.Error("runtime-role test database cleanup failed")
		}
		roles := []string{quotedRuntime, quotedGroup, quotedBridge}
		if ownedDeveloperRole {
			roles = append(roles, pgx.Identifier{"noc_runtime"}.Sanitize())
		}
		for _, role := range roles {
			if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+role); err != nil {
				t.Error("runtime-role test role cleanup failed")
			}
		}
	}()
	u.Path, u.RawPath = "/"+database, ""
	query := u.Query()
	query.Del("dbname")
	query.Del("database")
	query.Del("options")
	query.Del("role")
	u.RawQuery = query.Encode()
	adminDSN := u.String()
	parsed, err := pgx.ParseConfig(adminDSN)
	if err != nil || parsed.Database != database {
		t.Fatal("disposable database resolution differs; no migration attempted")
	}
	password := Token()
	if err = Migrate(ctx, adminDSN, runtime, password); err != nil {
		t.Fatal(err)
	}
	control, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(ctx)
	exec := func(t *testing.T, statement string, args ...any) {
		t.Helper()
		if _, err := control.Exec(ctx, statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, "CREATE ROLE "+quotedGroup+" NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION")
	exec(t, "CREATE ROLE "+quotedBridge+" NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION")
	u.User = url.UserPassword(runtime, password)
	query = u.Query()
	query.Set("pool_max_conns", "1")
	u.RawQuery = query.Encode()
	runtimeDSN := u.String()
	admission := func(t *testing.T, allowed bool) {
		t.Helper()
		store, err := Open(ctx, Config{DatabaseURL: runtimeDSN})
		if allowed {
			if err != nil {
				t.Fatal("least-privilege runtime refused", err)
			}
			store.Pool.Close()
		} else {
			if err == nil {
				store.Pool.Close()
				t.Fatal("administrative database authority admitted")
			}
			if !strings.Contains(err.Error(), "runtime database role") {
				t.Fatal("admission failed for an unrelated reason", err)
			}
		}
		// pg_stat_activity keeps a backend visible for a few milliseconds
		// after its client socket closes, so a single immediate count is a
		// race: it fails intermittently on whichever subtest happens to be
		// scheduled tightly against the close. Poll to a bounded deadline
		// instead. This still proves no leak - a genuinely leaked
		// connection stays visible indefinitely and fails below - while
		// tolerating the visibility lag that was making this flaky.
		deadline := time.Now().Add(5 * time.Second)
		var connections int
		for {
			if err := control.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname=$1 AND usename=$2", database, runtime).Scan(&connections); err != nil {
				t.Fatal(err)
			}
			if connections == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("admission left %d runtime connection(s) after close/refusal", connections)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	admission(t, true)
	for _, attribute := range []string{"SUPERUSER", "CREATEDB", "CREATEROLE", "REPLICATION", "BYPASSRLS"} {
		t.Run("direct_"+strings.ToLower(attribute), func(t *testing.T) {
			exec(t, "ALTER ROLE "+quotedRuntime+" "+attribute)
			admission(t, false)
			exec(t, "ALTER ROLE "+quotedRuntime+" NO"+attribute)
			admission(t, true)
		})
	}
	// Role attributes are not automatically inherited. SET or ADMIN OPTION
	// makes the same role reachable; ADMIN permits granting oneself SET OPTION.
	exec(t, "ALTER ROLE "+quotedGroup+" CREATEROLE")
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT TRUE, SET FALSE, ADMIN FALSE")
	t.Run("noninherited_role_attribute", func(t *testing.T) { admission(t, true) })
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH SET TRUE")
	t.Run("set_role_attribute", func(t *testing.T) { admission(t, false) })
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH SET FALSE, INHERIT FALSE, ADMIN TRUE")
	t.Run("grantable_role_attribute", func(t *testing.T) { admission(t, false) })
	exec(t, "REVOKE "+quotedGroup+" FROM "+quotedRuntime)
	t.Run("transitive_role_attribute", func(t *testing.T) {
		exec(t, "GRANT "+quotedGroup+" TO "+quotedBridge+" WITH INHERIT FALSE, SET TRUE")
		exec(t, "GRANT "+quotedBridge+" TO "+quotedRuntime+" WITH INHERIT FALSE, SET TRUE")
		admission(t, false)
		exec(t, "GRANT "+quotedGroup+" TO "+quotedBridge+" WITH SET FALSE")
		admission(t, true)
		exec(t, "REVOKE "+quotedBridge+" FROM "+quotedRuntime)
		exec(t, "REVOKE "+quotedGroup+" FROM "+quotedBridge)
	})
	exec(t, "ALTER ROLE "+quotedGroup+" NOCREATEROLE")
	// Ownership of any operational table is administrative; checking assets
	// alone used to miss a notification owner with ALTER TABLE authority.
	exec(t, "ALTER TABLE public.notifications OWNER TO "+quotedGroup)
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT FALSE, SET FALSE, ADMIN FALSE")
	t.Run("inaccessible_owner_membership", func(t *testing.T) { admission(t, true) })
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT TRUE")
	t.Run("inherited_other_table_owner", func(t *testing.T) { admission(t, false) })
	exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT FALSE, SET TRUE")
	t.Run("set_other_table_owner", func(t *testing.T) { admission(t, false) })
	exec(t, "REVOKE "+quotedGroup+" FROM "+quotedRuntime)
	exec(t, "ALTER TABLE public.notifications OWNER TO "+quotedOwner)
	t.Run("database_owner", func(t *testing.T) {
		exec(t, "ALTER DATABASE "+quotedDB+" OWNER TO "+quotedRuntime)
		admission(t, false)
		exec(t, "ALTER DATABASE "+quotedDB+" OWNER TO "+quotedOwner)
		admission(t, true)
	})
	t.Run("schema_owner", func(t *testing.T) {
		exec(t, "ALTER SCHEMA public OWNER TO "+quotedRuntime)
		admission(t, false)
		exec(t, "ALTER SCHEMA public OWNER TO pg_database_owner")
		admission(t, true)
	})
	t.Run("inherited_function_owner", func(t *testing.T) {
		exec(t, "CREATE FUNCTION public.noc_runtime_owner_probe() RETURNS integer LANGUAGE SQL AS 'SELECT 1'")
		exec(t, "ALTER FUNCTION public.noc_runtime_owner_probe() OWNER TO "+quotedGroup)
		exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT TRUE, SET FALSE")
		admission(t, false)
		exec(t, "REVOKE "+quotedGroup+" FROM "+quotedRuntime)
		exec(t, "DROP FUNCTION public.noc_runtime_owner_probe()")
		admission(t, true)
	})
	t.Run("inherited_type_owner", func(t *testing.T) {
		exec(t, "CREATE TYPE public.noc_runtime_owner_probe AS ENUM ('only')")
		exec(t, "ALTER TYPE public.noc_runtime_owner_probe OWNER TO "+quotedGroup)
		exec(t, "GRANT "+quotedGroup+" TO "+quotedRuntime+" WITH INHERIT TRUE, SET FALSE")
		admission(t, false)
		exec(t, "REVOKE "+quotedGroup+" FROM "+quotedRuntime)
		exec(t, "DROP TYPE public.noc_runtime_owner_probe")
		admission(t, true)
	})
	t.Run("schema_create", func(t *testing.T) {
		exec(t, "GRANT CREATE ON SCHEMA public TO "+quotedRuntime)
		admission(t, false)
		exec(t, "REVOKE CREATE ON SCHEMA public FROM "+quotedRuntime)
		admission(t, true)
	})
	for _, role := range []string{"pg_execute_server_program", "pg_read_server_files", "pg_write_server_files", "pg_write_all_data"} {
		t.Run(role, func(t *testing.T) {
			exec(t, "GRANT "+pgx.Identifier{role}.Sanitize()+" TO "+quotedRuntime+" WITH INHERIT TRUE, SET FALSE")
			admission(t, false)
			exec(t, "REVOKE "+pgx.Identifier{role}.Sanitize()+" FROM "+quotedRuntime)
			admission(t, true)
		})
	}
	// Startup SET ROLE cannot conceal an elevated authenticated identity.
	t.Run("startup_role_mask", func(t *testing.T) {
		masked, err := url.Parse(adminDSN)
		if err != nil {
			t.Fatal(err)
		}
		q := masked.Query()
		q.Set("options", "-c role="+runtime)
		// libpq options require an actual escaped space rather than a '+' token.
		masked.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
		store, err := Open(ctx, Config{DatabaseURL: masked.String()})
		if err == nil {
			store.Pool.Close()
			t.Fatal("privileged session_user hidden by startup role")
		}
		if !strings.Contains(err.Error(), "runtime database role") {
			t.Fatal("startup role failed for unrelated reason", err)
		}
	})
	t.Run("developer_runtime_admission", func(t *testing.T) {
		var exists bool
		if err := control.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='noc_runtime')").Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Skip("existing noc_runtime role is not test-owned; developer admission requires a new dedicated cluster")
		}
		ownedDeveloperRole = true
		store, err := Open(ctx, Config{DatabaseURL: adminDSN, Dev: true})
		if err != nil {
			t.Fatal("least-privilege developer runtime refused", err)
		}
		store.Pool.Close()
		exec(t, "ALTER ROLE noc_runtime REPLICATION")
		store, err = Open(ctx, Config{DatabaseURL: adminDSN, Dev: true})
		if err == nil {
			store.Pool.Close()
			t.Fatal("developer startup bypassed runtime admission")
		}
		if !strings.Contains(err.Error(), "runtime database role") {
			t.Fatal("developer startup failed for unrelated reason", err)
		}
		exec(t, "ALTER ROLE noc_runtime NOREPLICATION")
	})
	// Inherited application grants remain valid and pooled transactions retain
	// forced workspace RLS without retaining the preceding transaction's scope.
	t.Run("single_connection_scope_reset", func(t *testing.T) {
		first, second := ID(), ID()
		exec(t, "INSERT INTO workspaces(id,name) VALUES($1,'runtime-role first'),($2,'runtime-role second')", first, second)
		for _, ws := range []string{first, second} {
			exec(t, "INSERT INTO assets(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", ws, ID())
		}
		store, err := Open(ctx, Config{DatabaseURL: runtimeDSN})
		if err != nil {
			t.Fatal(err)
		}
		defer store.Pool.Close()
		var pid uint32
		for _, ws := range []string{first, second, ""} {
			tx, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var actualPID uint32
			if err = tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&actualPID); err != nil {
				t.Fatal(err)
			}
			if pid != 0 && actualPID != pid {
				t.Fatal("scope reset did not reuse the same physical connection")
			}
			pid = actualPID
			if ws != "" {
				if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
					t.Fatal(err)
				}
			}
			var count int
			if err = tx.QueryRow(ctx, "SELECT count(*) FROM assets").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if (ws == "" && count != 0) || (ws != "" && count != 1) {
				t.Fatal("pooled workspace RLS leaked or omitted rows", count)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
	})
}
