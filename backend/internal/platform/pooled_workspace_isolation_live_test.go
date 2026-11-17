package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pooledWorkspaceLab struct {
	ctx   context.Context
	store *Store
	owner *pgx.Conn
	scope []string
	asset string
}

// Create generated roles and a separate database; never change a pre-existing
// runtime identity, application database, service or connection configuration.
func newPooledWorkspaceLab(t *testing.T, connections int) *pooledWorkspaceLab {
	t.Helper()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL absent; actual concurrent pgx workspace/pool isolation unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated PostgreSQL test URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("dedicated PostgreSQL admin unavailable")
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	suffix := strings.ToLower(Token()[:12])
	database, role := "noc_pooled_"+suffix, "noc_pooled_role_"+suffix
	quotedDB, quotedRole := pgx.Identifier{database}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quotedDB+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); err != nil {
			t.Error("owned pooled-workspace database cleanup failed")
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+quotedRole); err != nil {
			t.Error("owned pooled-workspace role cleanup failed")
		}
	})
	u.Path, u.RawPath = "/"+database, ""
	query := u.Query()
	for _, key := range []string{"dbname", "database", "options", "role"} {
		query.Del(key)
	}
	u.RawQuery = query.Encode()
	parsed, err := pgx.ParseConfig(u.String())
	if err != nil || parsed.Database != database {
		t.Fatal("disposable database override differs; no migration attempted")
	}
	password := Token()
	if err = Migrate(ctx, u.String(), role, password); err != nil {
		t.Fatal(err)
	}
	owner, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal("owned component database unavailable")
	}
	t.Cleanup(func() { owner.Close(context.Background()) })
	u.User = url.UserPassword(role, password)
	query.Set("pool_max_conns", fmt.Sprint(connections))
	u.RawQuery = query.Encode()
	store, err := Open(ctx, Config{DatabaseURL: u.String()})
	if err != nil {
		t.Fatal("restricted runtime admission failed", err)
	}
	t.Cleanup(func() {
		cancel()
		store.Pool.Close()
	})
	lab := &pooledWorkspaceLab{ctx: ctx, store: store, owner: owner, scope: []string{ID(), ID(), ID()}, asset: ID()}
	for _, ws := range lab.scope {
		if _, err := owner.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Pooled scope component')", ws); err != nil {
			t.Fatal(err)
		}
		if err := store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
			return tx.Put(ctx, "assets", Object{"id": lab.asset, "workspace_id": ws, "name": "same device", "ip": "192.0.2.10", "value": 0}, 0)
		}); err != nil {
			t.Fatal(err)
		}
	}
	return lab
}

func (l *pooledWorkspaceLab) access(ctx context.Context, ws string) context.Context {
	// This component exercises the Store.With workspace guard, not HTTP identity
	// issuance/RBAC. The synthetic membership is explicit test input only.
	return context.WithValue(ctx, workspaceAccessKey{}, workspaceAccess{Membership: Membership{ID: ws, Role: "engineer", State: "active"}})
}

func (l *pooledWorkspaceLab) increment(ctx context.Context, tx *Tx) (uint32, error) {
	var pid uint32
	var scope string
	var count int
	if err := tx.sql.QueryRow(ctx, "SELECT pg_backend_pid(),current_setting('app.workspace_id'),(SELECT count(*) FROM assets)").Scan(&pid, &scope, &count); err != nil {
		return 0, err
	}
	if scope != tx.WS || count != 1 {
		return 0, fmt.Errorf("raw RLS read crossed/omitted scope: count=%d", count)
	}
	row, err := tx.Get(ctx, "assets", l.asset)
	if err != nil {
		return 0, err
	}
	if Str(row, "workspace_id") != tx.WS {
		return 0, errors.New("overlapping object identity crossed workspace")
	}
	row["value"] = Num(row, "value") + 1
	if err = tx.Put(ctx, "assets", row, Num(row, "version")); err != nil {
		return 0, err
	}
	if err = tx.Audit(ctx, "component runtime", "pooled.increment", l.asset, Object{"value": Num(row, "value")}); err != nil {
		return 0, err
	}
	if err = tx.Change(ctx, "assets", l.asset, ""); err != nil {
		return 0, err
	}
	return pid, nil
}

func (l *pooledWorkspaceLab) snapshot(t *testing.T, ws string) []byte {
	t.Helper()
	var raw []byte
	err := l.owner.QueryRow(l.ctx, `SELECT jsonb_build_object(
 'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM assets a WHERE workspace_id=$1),
 'audit',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM audit_records a WHERE workspace_id=$1),
 'changes',(SELECT jsonb_agg(to_jsonb(c) ORDER BY cursor) FROM ui_changes c WHERE workspace_id=$1),
 'cursor',(SELECT cursor FROM ui_cursors WHERE workspace_id=$1))`, ws).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (l *pooledWorkspaceLab) assertCounts(t *testing.T, ws string, expected int) {
	t.Helper()
	err := l.store.With(l.access(l.ctx, ws), ws, func(tx *Tx) error {
		row, err := tx.Get(l.ctx, "assets", l.asset)
		if err != nil {
			return err
		}
		var audit, changes, cursor int
		if err = tx.sql.QueryRow(l.ctx, "SELECT (SELECT count(*) FROM audit_records),(SELECT count(*) FROM ui_changes),(SELECT cursor FROM ui_cursors)").Scan(&audit, &changes, &cursor); err != nil {
			return err
		}
		if Num(row, "value") != int64(expected) || Num(row, "version") != int64(expected+1) || audit != expected || changes != expected || cursor != expected {
			return fmt.Errorf("domain/audit/cursor commit mismatch: value=%d version=%d audit=%d changes=%d cursor=%d", Num(row, "value"), Num(row, "version"), audit, changes, cursor)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (l *pooledWorkspaceLab) assertAllConnectionsClean(t *testing.T) {
	t.Helper()
	var acquired []*pgxpool.Conn
	defer func() {
		for _, conn := range acquired {
			conn.Release()
		}
	}()
	for i := int32(0); i < l.store.Pool.Config().MaxConns; i++ {
		conn, err := l.store.Pool.Acquire(l.ctx)
		if err != nil {
			t.Fatal(err)
		}
		acquired = append(acquired, conn)
		var scope string
		var assets, audit, changes int
		if err := conn.QueryRow(l.ctx, "SELECT coalesce(current_setting('app.workspace_id',true),''),(SELECT count(*) FROM assets),(SELECT count(*) FROM audit_records),(SELECT count(*) FROM ui_changes)").Scan(&scope, &assets, &audit, &changes); err != nil {
			t.Fatal(err)
		}
		if scope != "" || assets != 0 || audit != 0 || changes != 0 {
			t.Fatal("idle pooled connection retained preceding workspace context or rows")
		}
	}
}

func TestPooledWorkspaceIsolationLive(t *testing.T) {
	t.Run("overlap_and_same_workspace_serialization", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 3)
		held := make(chan uint32, 1)
		release := make(chan struct{})
		var once sync.Once
		unlock := func() { once.Do(func() { close(release) }) }
		defer unlock()
		first := make(chan error, 1)
		go func() {
			first <- lab.store.With(lab.access(lab.ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				pid, err := lab.increment(lab.ctx, tx)
				if err != nil {
					return err
				}
				held <- pid
				select {
				case <-release:
					return nil
				case <-lab.ctx.Done():
					return lab.ctx.Err()
				}
			})
		}()
		var holder uint32
		select {
		case holder = <-held:
		case err := <-first:
			t.Fatal("holder failed before barrier", err)
		case <-lab.ctx.Done():
			t.Fatal("holder did not reach actual pgx barrier")
		}
		queued := make(chan error, 1)
		go func() {
			queued <- lab.store.With(lab.access(lab.ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
				_, err := lab.increment(lab.ctx, tx)
				return err
			})
		}()
		deadline := time.Now().Add(5 * time.Second)
		for {
			var blocked bool
			if err := lab.owner.QueryRow(lab.ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid)))", holder).Scan(&blocked); err != nil {
				t.Fatal(err)
			}
			if blocked {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("same-workspace transaction did not block on actual holder")
			}
			time.Sleep(10 * time.Millisecond)
		}
		independent, stop := context.WithTimeout(lab.ctx, 5*time.Second)
		defer stop()
		var other uint32
		if err := lab.store.With(lab.access(independent, lab.scope[1]), lab.scope[1], func(tx *Tx) error {
			var err error
			other, err = lab.increment(independent, tx)
			return err
		}); err != nil {
			t.Fatal("healthy workspace blocked behind unrelated held cursor", err)
		}
		if holder == other {
			t.Fatal("concurrency barrier reused a still-held physical connection")
		}
		select {
		case err := <-queued:
			t.Fatal("same-workspace transaction finished before holder release", err)
		default:
		}
		unlock()
		for _, result := range []<-chan error{first, queued} {
			select {
			case err := <-result:
				if err != nil {
					t.Fatal(err)
				}
			case <-lab.ctx.Done():
				t.Fatal("queued commit failed to finish after release")
			}
		}
		lab.assertCounts(t, lab.scope[0], 2)
		lab.assertCounts(t, lab.scope[1], 1)
		lab.assertCounts(t, lab.scope[2], 0)
		lab.assertAllConnectionsClean(t)
	})

	t.Run("concurrent_reads_writes_and_reuse", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 3)
		start := make(chan struct{})
		results := make(chan error, 6)
		var mu sync.Mutex
		seen := map[uint32]map[string]int{}
		for worker := 0; worker < 6; worker++ {
			ws := lab.scope[worker%len(lab.scope)]
			go func() {
				<-start
				for i := 0; i < 12; i++ {
					err := lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
						pid, err := lab.increment(lab.ctx, tx)
						if err != nil {
							return err
						}
						mu.Lock()
						if seen[pid] == nil {
							seen[pid] = map[string]int{}
						}
						seen[pid][ws]++
						mu.Unlock()
						return nil
					})
					if err != nil {
						results <- err
						return
					}
				}
				results <- nil
			}()
		}
		close(start)
		for i := 0; i < 6; i++ {
			select {
			case err := <-results:
				if err != nil {
					t.Fatal(err)
				}
			case <-lab.ctx.Done():
				t.Fatal("concurrent workload exceeded component deadline")
			}
		}
		for _, ws := range lab.scope {
			lab.assertCounts(t, ws, 24)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(seen) < 2 || len(seen) > 3 {
			t.Fatal("concurrent workload did not exercise bounded physical pool", len(seen))
		}
		var reused int
		for _, scopes := range seen {
			if len(scopes) > 1 {
				reused++
			}
		}
		if reused == 0 {
			t.Fatal("workload did not reuse a physical connection across workspace scopes")
		}
		t.Logf("72 committed Store.With increments; physical connections=%d, cross-workspace reused connections=%d", len(seen), reused)
		lab.assertAllConnectionsClean(t)
	})

	t.Run("callback_sql_conflict_and_canceled_rollback", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 1)
		var originalPID uint32
		if err := lab.store.Pool.QueryRow(lab.ctx, "SELECT pg_backend_pid()").Scan(&originalPID); err != nil {
			t.Fatal(err)
		}
		forced := errors.New("explicit callback rollback")
		for _, mode := range []string{"callback", "sql", "conflict", "canceled"} {
			t.Run(mode, func(t *testing.T) {
				before := lab.snapshot(t, lab.scope[0])
				ctx, cancel := context.WithCancel(lab.ctx)
				defer cancel()
				err := lab.store.With(lab.access(ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
					if _, err := lab.increment(ctx, tx); err != nil {
						return err
					}
					switch mode {
					case "callback":
						return forced
					case "sql":
						_, err := tx.sql.Exec(ctx, "SELECT 1/0")
						return err
					case "conflict":
						return tx.Put(ctx, "assets", Object{"id": lab.asset, "workspace_id": tx.WS}, 1)
					default:
						cancel()
						return ctx.Err()
					}
				})
				var pg *pgconn.PgError
				valid := mode == "callback" && errors.Is(err, forced) || mode == "sql" && errors.As(err, &pg) && pg.Code == "22012" || mode == "conflict" && errors.Is(err, ErrConflict) || mode == "canceled" && errors.Is(err, context.Canceled)
				if !valid {
					t.Fatal("rollback returned unrelated or false success outcome", err)
				}
				if !bytes.Equal(before, lab.snapshot(t, lab.scope[0])) {
					t.Fatal("failed callback persisted partial domain/audit/change/cursor state")
				}
				var currentPID uint32
				if err := lab.store.With(lab.access(lab.ctx, lab.scope[1]), lab.scope[1], func(tx *Tx) error {
					var err error
					currentPID, err = lab.increment(lab.ctx, tx)
					return err
				}); err != nil {
					t.Fatal("next workspace could not use pool after rollback", err)
				}
				if mode != "canceled" && currentPID != originalPID {
					t.Fatal("healthy callback/SQL/conflict rollback did not reuse one physical connection")
				}
				lab.assertAllConnectionsClean(t)
			})
		}
		lab.assertCounts(t, lab.scope[0], 0)
		lab.assertCounts(t, lab.scope[1], 4)
	})

	t.Run("invalid_foreign_no_context_and_relationship_denials", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 1)
		before := lab.snapshot(t, lab.scope[0])
		for _, ws := range []string{"", "not-a-workspace", ID(), lab.scope[1]} {
			called := false
			err := lab.store.With(lab.access(lab.ctx, lab.scope[0]), ws, func(tx *Tx) error {
				called = true
				return nil
			})
			if !errors.Is(err, ErrNotFound) || called {
				t.Fatal("invalid/absent/foreign membership scope invoked domain callback", err)
			}
		}
		if !bytes.Equal(before, lab.snapshot(t, lab.scope[0])) {
			t.Fatal("denied scope modified domain or cursor")
		}
		for _, bind := range []string{"", lab.scope[0]} {
			tx, err := lab.store.Pool.Begin(lab.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			if bind != "" {
				if _, err = tx.Exec(lab.ctx, "SELECT set_config('app.workspace_id',$1,true)", bind); err != nil {
					t.Fatal(err)
				}
			}
			var foreign int
			if err := tx.QueryRow(lab.ctx, "SELECT count(*) FROM assets WHERE workspace_id=$1", lab.scope[1]).Scan(&foreign); err != nil || foreign != 0 {
				t.Fatal("unbound/foreign SQL disclosed rows", err)
			}
			tag, err := tx.Exec(lab.ctx, "UPDATE assets SET version=version+1 WHERE workspace_id=$1", lab.scope[1])
			if err != nil || tag.RowsAffected() != 0 {
				t.Fatal("unbound/foreign SQL modified rows", err)
			}
			_, err = tx.Exec(lab.ctx, "INSERT INTO assets(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", lab.scope[1], ID())
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "42501" {
				t.Fatal("unbound/foreign SQL insert lacked RLS refusal", err)
			}
			if err = tx.Rollback(lab.ctx); err != nil {
				t.Fatal(err)
			}
		}
		connector := ID()
		if err := lab.store.With(lab.access(lab.ctx, lab.scope[1]), lab.scope[1], func(tx *Tx) error {
			return tx.Put(lab.ctx, "connectors", Object{"id": connector, "name": "Foreign-only connector"}, 0)
		}); err != nil {
			t.Fatal(err)
		}
		err := lab.store.With(lab.access(lab.ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
			if _, err := lab.increment(lab.ctx, tx); err != nil {
				return err
			}
			return tx.Put(lab.ctx, "assets", Object{"id": ID(), "connector_id": connector}, 0)
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23503" {
			t.Fatal("cross-workspace relationship did not fail real FK", err)
		}
		if !bytes.Equal(before, lab.snapshot(t, lab.scope[0])) {
			t.Fatal("foreign-relationship failure persisted partial domain/audit/cursor changes")
		}
		lab.assertCounts(t, lab.scope[0], 0)
		lab.assertAllConnectionsClean(t)
	})
}
