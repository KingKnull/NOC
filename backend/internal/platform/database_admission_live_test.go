package platform

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func awaitDatabaseCondition(t *testing.T, ctx context.Context, check func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		if check() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatal("controlled database condition did not arrive")
}

func TestDatabaseAdmissionBudgetsLive(t *testing.T) {
	for _, scenario := range []struct {
		name           string
		workspace      bool
		callerDeadline bool
	}{{"pool_internal", false, false}, {"workspace_internal", true, false}, {"pool_caller", false, true}, {"workspace_caller", true, true}} {
		t.Run(scenario.name, func(t *testing.T) {
			connections := 1
			if scenario.workspace {
				connections = 2
			}
			lab := newPooledWorkspaceLab(t, connections)
			store, ws := lab.store, lab.scope[0]
			store.limits = databaseLimits{100 * time.Millisecond, 100 * time.Millisecond}
			var release func()
			holderDone := make(chan error, 1)
			if scenario.workspace {
				held, unlock := make(chan struct{}), make(chan struct{})
				var closed atomic.Bool
				release = func() {
					if closed.CompareAndSwap(false, true) {
						close(unlock)
					}
				}
				go func() {
					holderDone <- store.With(lab.access(lab.ctx, ws), ws, func(*Tx) error { close(held); <-unlock; return nil })
				}()
				select {
				case <-held:
				case err := <-holderDone:
					t.Fatal("holder did not enter", err)
				case <-lab.ctx.Done():
					t.Fatal(lab.ctx.Err())
				}
			} else {
				conn, err := store.Pool.Acquire(lab.ctx)
				if err != nil {
					t.Fatal(err)
				}
				release = conn.Release
				holderDone <- nil
			}
			defer release()
			budget := 2 * time.Second
			if scenario.callerDeadline {
				budget = 30 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(lab.access(lab.ctx, ws), budget)
			defer cancel()
			called := false
			before := store.database.snapshot()
			err := store.With(ctx, ws, func(*Tx) error { called = true; return nil })
			if called || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrDatabaseBusy) == scenario.callerDeadline {
				t.Fatal("admission/caller deadline identity or no-callback boundary differs", called, err)
			}
			after := store.database.snapshot()
			phase := dbWithAcquireFailed
			if scenario.workspace {
				phase = dbWithAdmissionFailed
			}
			if after.outcomes[phase]-before.outcomes[phase] != 1 {
				t.Fatal("failed admission not observed in its actual phase")
			}
			release()
			if err := <-holderDone; err != nil {
				t.Fatal("setup deadline canceled the existing callback", err)
			}
			if err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error { _, err := tx.Get(lab.ctx, "assets", lab.asset); return err }); err != nil {
				t.Fatal("admission failure poisoned reuse", err)
			}
			lab.assertAllConnectionsClean(t)
		})
	}
}

func TestDatabaseClockBeginsAfterAdmissionLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	store, ws := lab.store, lab.scope[0]
	held, err := store.Pool.Acquire(lab.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	initial := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	advanced := initial.Add(time.Minute)
	var clock atomic.Int64
	clock.Store(initial.UnixNano())
	store.Clock = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	done := make(chan error, 1)
	go func() {
		done <- store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
			if !tx.now.Equal(advanced) {
				return errors.New("queued transaction spent its operation/lease clock before admission")
			}
			return nil
		})
	}()
	awaitDatabaseCondition(t, lab.ctx, func() bool { return store.database.snapshot().inflight[dbAcquire] > 0 })
	clock.Store(advanced.UnixNano())
	held.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseCleanupPanicCancellationAndLongCallbackLive(t *testing.T) {
	t.Run("panic", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 1)
		store, ws := lab.store, lab.scope[0]
		before := store.database.snapshot()
		func() {
			defer func() {
				if recover() != "private-panic-fixture" {
					t.Fatal("panic was swallowed/replaced")
				}
			}()
			_ = store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
				row, err := tx.Get(lab.ctx, "assets", lab.asset)
				if err != nil {
					return err
				}
				row["value"] = 1
				if err := tx.Put(lab.ctx, "assets", row, Num(row, "version")); err != nil {
					return err
				}
				if err := tx.Audit(lab.ctx, "fixture", "panic.fixture", lab.asset, nil); err != nil {
					return err
				}
				if err := tx.Change(lab.ctx, "assets", lab.asset, ""); err != nil {
					return err
				}
				panic("private-panic-fixture")
			})
		}()
		after := store.database.snapshot()
		if after.outcomes[dbWithPanic]-before.outcomes[dbWithPanic] != 1 || after.withErrors[17]-before.withErrors[17] != 1 || after.cleanup[0]-before.cleanup[0] != 1 || after.withInflight != 0 {
			t.Fatal("panic/confirmed cleanup recorded incorrectly")
		}
		lab.assertCounts(t, ws, 0)
		lab.assertAllConnectionsClean(t)
	})
	t.Run("caller_cancel_cleanup_reuses_connection", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 1)
		store, ws := lab.store, lab.scope[0]
		ctx, cancel := context.WithCancel(lab.access(lab.ctx, ws))
		defer cancel()
		var originalPID, nextPID uint32
		before := store.database.snapshot()
		err := store.With(ctx, ws, func(tx *Tx) error { originalPID = tx.sql.Conn().PgConn().PID(); cancel(); return ctx.Err() })
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrDatabaseBusy) {
			t.Fatal("callback cancellation was reclassified", err)
		}
		if err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error { nextPID = tx.sql.Conn().PgConn().PID(); return nil }); err != nil {
			t.Fatal(err)
		}
		if originalPID != nextPID || store.database.snapshot().cleanup[0]-before.cleanup[0] != 1 {
			t.Fatal("independent rollback failed to preserve a healthy reusable connection")
		}
		lab.assertAllConnectionsClean(t)
	})
	t.Run("callback_outlives_setup_budget", func(t *testing.T) {
		lab := newPooledWorkspaceLab(t, 1)
		store, ws := lab.store, lab.scope[0]
		store.limits = databaseLimits{100 * time.Millisecond, 100 * time.Millisecond}
		err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
			time.Sleep(180 * time.Millisecond)
			_, err := tx.Get(lab.ctx, "assets", lab.asset)
			return err
		})
		if err != nil {
			t.Fatal("admission budget leaked into callback/commit", err)
		}
	})
}

func TestDatabaseCommitAmbiguityIsNotReportedAsRollbackLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	store, ws := lab.store, lab.scope[0]
	if _, err := lab.owner.Exec(lab.ctx, `CREATE FUNCTION fixture_commit_delay() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.5); RETURN NEW; END $$;
 CREATE CONSTRAINT TRIGGER fixture_commit_delay AFTER UPDATE ON assets DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fixture_commit_delay()`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(lab.access(lab.ctx, ws))
	defer cancel()
	pid := make(chan uint32, 1)
	done := make(chan error, 1)
	var calls atomic.Int64
	before := store.database.snapshot()
	go func() {
		done <- store.With(ctx, ws, func(tx *Tx) error {
			calls.Add(1)
			row, err := tx.Get(ctx, "assets", lab.asset)
			if err != nil {
				return err
			}
			row["value"] = 1
			if err := tx.Put(ctx, "assets", row, Num(row, "version")); err != nil {
				return err
			}
			pid <- tx.sql.Conn().PgConn().PID()
			return nil
		})
	}()
	var backend uint32
	select {
	case backend = <-pid:
	case err := <-done:
		t.Fatal("callback did not reach commit", err)
	}
	awaitDatabaseCondition(t, lab.ctx, func() bool {
		var event string
		err := lab.owner.QueryRow(lab.ctx, "SELECT coalesce(wait_event,'') FROM pg_stat_activity WHERE pid=$1", backend).Scan(&event)
		return err == nil && event == "PgSleep"
	})
	cancel()
	if err := <-done; err == nil || errors.Is(err, ErrDatabaseBusy) {
		t.Fatal("in-progress commit was accepted or called admission failure", err)
	}
	after := store.database.snapshot()
	if calls.Load() != 1 || after.outcomes[dbWithCommitFailed]-before.outcomes[dbWithCommitFailed] != 1 || after.cleanup != before.cleanup {
		t.Fatal("ambiguous commit retried or claimed rollback")
	}
	awaitDatabaseCondition(t, lab.ctx, func() bool {
		var count int
		return lab.owner.QueryRow(lab.ctx, "SELECT count(*) FROM pg_stat_activity WHERE pid=$1", backend).Scan(&count) == nil && count == 0
	})
	var version int
	if err := lab.owner.QueryRow(lab.ctx, "SELECT version FROM assets WHERE workspace_id=$1 AND id=$2", ws, lab.asset).Scan(&version); err != nil || version < 1 || version > 2 {
		t.Fatal("unexpected fixture state after lost commit result", version, err)
	}
	t.Logf("DATABASE_COMMIT_RESULT %s", Marshal(Object{"callback_invocations": calls.Load(), "client_commit_error": true, "rollback_confirmation_reported": false, "observed_later_version": version, "fixture_only": true}))
}

func TestDatabaseTracerActualFailuresAndProtectedWorkerLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 2)
	store, ws := lab.store, lab.scope[0]
	before := store.database.snapshot()
	if _, err := store.Pool.Exec(lab.ctx, "DELETE FROM audit_records"); logWorkSQLState(err) != "42501" {
		t.Fatal("fixture immutable privilege fence not enforced", err)
	}
	err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
		if _, err := tx.sql.Exec(lab.ctx, "SET LOCAL statement_timeout='100ms'"); err != nil {
			return err
		}
		_, err := tx.sql.Exec(lab.ctx, "SELECT pg_sleep(1)")
		return err
	})
	if logWorkSQLState(err) != "57014" || errors.Is(err, ErrDatabaseBusy) {
		t.Fatal("actual server statement cancellation was called admission failure", err)
	}
	after := store.database.snapshot()
	if after.operationErrors[dbQuery][7]-before.operationErrors[dbQuery][7] != 1 || after.operationErrors[dbQuery][11]-before.operationErrors[dbQuery][11] != 1 {
		t.Fatal("actual SQL permission/statement failure counters differ")
	}
	marker := "private-SQL-bind-marker"
	var echoed string
	if err := store.Pool.QueryRow(lab.ctx, "SELECT $1::text", marker).Scan(&echoed); err != nil || echoed != marker {
		t.Fatal(err)
	}
	token := "private-real-postgres-worker-metrics-identity"
	t.Setenv("NOC_WORKER_METRICS_ADDR", "127.0.0.1:0")
	t.Setenv("NOC_METRICS_TOKEN", token)
	server, err := WorkerMetricsServer(store)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	defer func() { _ = server.Close(); <-finished }()
	request, _ := http.NewRequest("GET", "http://"+listener.Addr().String()+"/metrics", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	response.Body.Close()
	text := string(body)
	if err != nil || response.StatusCode != 200 || !strings.Contains(text, "noc_database_pool_configured 1") || !strings.Contains(text, "noc_database_tracing_configured 1") || !strings.Contains(text, "noc_database_workspace_phase_seconds") {
		t.Fatal("actual protected PostgreSQL worker metrics unavailable", response.StatusCode, err)
	}
	for _, private := range []string{token, marker, ws, "SELECT $1::text"} {
		if strings.Contains(text, private) {
			t.Fatal("SQL/identity/scope leaked in metrics")
		}
	}
	if len(text) > 100000 || len(strings.Split(text, "\n")) > 800 {
		t.Fatal("fixed database metrics unexpectedly exceeded bounded cardinality")
	}
	t.Logf("DATABASE_METRICS_RESULT %s", Marshal(Object{"actual_worker_http": true, "postgresql_pool": true, "bytes": len(text), "raw_labels_redacted": true, "sql_failures_observed": true, "fixture_only": true}))
}

func TestDatabaseTracerActualDeadlockLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 2)
	store, ws := lab.store, lab.scope[0]
	other := ID()
	if err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
		return tx.Put(lab.ctx, "assets", Object{"id": other, "workspace_id": ws, "name": "deadlock fixture"}, 0)
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(lab.ctx, 8*time.Second)
	defer cancel()
	var transactions [2]pgx.Tx
	defer func() {
		for _, tx := range transactions {
			if tx != nil {
				_ = tx.Rollback(lab.ctx)
			}
		}
	}()
	keys := [2]string{lab.asset, other}
	for i := range transactions {
		tx, err := store.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		transactions[i] = tx
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SELECT id FROM assets WHERE workspace_id=$1 AND id=$2 FOR UPDATE", ws, keys[i]); err != nil {
			t.Fatal(err)
		}
	}
	before := store.database.snapshot()
	type result struct {
		index int
		err   error
	}
	settled := make(chan result, 2)
	for i, tx := range transactions {
		go func(i int, tx pgx.Tx) {
			_, err := tx.Exec(ctx, "SELECT id FROM assets WHERE workspace_id=$1 AND id=$2 FOR UPDATE", ws, keys[1-i])
			settled <- result{i, err}
		}(i, tx)
	}
	first := <-settled
	if logWorkSQLState(first.err) != "40P01" {
		t.Fatal("actual lock cycle did not produce a PostgreSQL deadlock", first.err)
	}
	if err := transactions[first.index].Rollback(lab.ctx); err != nil {
		t.Fatal(err)
	}
	second := <-settled
	if second.index == first.index || second.err != nil {
		t.Fatal("deadlock survivor failed after victim rollback", second.err)
	}
	if err := transactions[second.index].Rollback(lab.ctx); err != nil {
		t.Fatal(err)
	}
	after := store.database.snapshot()
	if after.operationErrors[dbQuery][4]-before.operationErrors[dbQuery][4] != 1 || after.inflight[dbQuery] != 0 {
		t.Fatal("actual deadlock was not observed exactly once or left a traced query running")
	}
	lab.assertAllConnectionsClean(t)
	t.Logf("DATABASE_DEADLOCK_RESULT %s", Marshal(Object{"actual_postgresql_deadlock": true, "victim_rolled_back": true, "survivor_settled": true, "traced_deadlock_delta": 1, "fixture_only": true}))
}
