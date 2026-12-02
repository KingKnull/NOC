package platform

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pressureSampleKey struct{}
type pressureAcquireKey struct{}
type pressureQueryKey struct{}
type pressureQuery struct {
	started time.Time
	cursor  bool
}
type storePressureSample struct {
	acquireStarted chan struct{}
	workspacePID   chan uint32
	acquireNanos   atomic.Int64
	cursorNanos    atomic.Int64
	clockLagNanos  atomic.Int64
	callbackRan    atomic.Bool
}
type storePressureTrace struct{}

func (*storePressureTrace) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	if sample, ok := ctx.Value(pressureSampleKey{}).(*storePressureSample); ok {
		select {
		case sample.acquireStarted <- struct{}{}:
		default:
		}
		return context.WithValue(ctx, pressureAcquireKey{}, time.Now())
	}
	return ctx
}
func (*storePressureTrace) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireEndData) {
	if sample, ok := ctx.Value(pressureSampleKey{}).(*storePressureSample); ok {
		if at, ok := ctx.Value(pressureAcquireKey{}).(time.Time); ok {
			sample.acquireNanos.Add(int64(time.Since(at)))
		}
	}
}
func (*storePressureTrace) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if sample, ok := ctx.Value(pressureSampleKey{}).(*storePressureSample); ok {
		cursor := strings.HasPrefix(data.SQL, "INSERT INTO ui_cursors(") || strings.HasPrefix(data.SQL, "SELECT cursor FROM ui_cursors WHERE")
		if cursor {
			select {
			case sample.workspacePID <- conn.PgConn().PID():
			default:
			}
		}
		return context.WithValue(ctx, pressureQueryKey{}, pressureQuery{time.Now(), cursor})
	}
	return ctx
}
func (*storePressureTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if sample, ok := ctx.Value(pressureSampleKey{}).(*storePressureSample); ok {
		if at, ok := ctx.Value(pressureQueryKey{}).(pressureQuery); ok && at.cursor {
			sample.cursorNanos.Add(int64(time.Since(at.started)))
		}
	}
}

func TestStoreContentionAttributionLive(t *testing.T) {
	if os.Getenv("NOC_TEST_STORE_PRESSURE") != "disposable-lab" {
		t.Skip("explicit private PostgreSQL store-pressure lab required")
	}
	for _, scenario := range []struct {
		name          string
		connections   int
		poolHold      bool
		independentWS bool
		cancel        bool
	}{
		{"pool_wait", 1, true, false, false},
		{"workspace_wait", 2, false, false, false},
		{"independent_workspace", 2, false, true, false},
		{"pool_cancel", 1, true, false, true},
		{"workspace_cancel", 2, false, false, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			lab := newPooledWorkspaceLab(t, scenario.connections)
			cfg := lab.store.Pool.Config()
			cfg.ConnConfig.Tracer = &storePressureTrace{}
			pool, err := pgxpool.NewWithConfig(lab.ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			store := &Store{Pool: pool}
			// Warm every connection so construction is not confused with the
			// deliberately blocked acquisitions measured below.
			warm := []*pgxpool.Conn{}
			for i := 0; i < scenario.connections; i++ {
				conn, err := pool.Acquire(lab.ctx)
				if err != nil {
					t.Fatal(err)
				}
				warm = append(warm, conn)
			}
			for _, conn := range warm {
				conn.Release()
			}
			ws := lab.scope[0]
			if scenario.independentWS {
				ws = lab.scope[1]
			}
			var release func()
			holderDone := make(chan error, 1)
			if scenario.poolHold {
				conn, err := pool.Acquire(lab.ctx)
				if err != nil {
					t.Fatal(err)
				}
				release = func() { conn.Release() }
				holderDone <- nil
			} else {
				held, unlock := make(chan struct{}), make(chan struct{})
				var closed atomic.Bool
				release = func() {
					if closed.CompareAndSwap(false, true) {
						close(unlock)
					}
				}
				go func() {
					holderDone <- store.With(lab.access(lab.ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
						close(held)
						select {
						case <-unlock:
							return nil
						case <-lab.ctx.Done():
							return lab.ctx.Err()
						}
					})
				}()
				select {
				case <-held:
				case err := <-holderDone:
					t.Fatal("workspace holder ended before callback", err)
				case <-lab.ctx.Done():
					t.Fatal(lab.ctx.Err())
				}
			}
			defer release()
			before := pool.Stat()
			sample := &storePressureSample{acquireStarted: make(chan struct{}, 1), workspacePID: make(chan uint32, 2)}
			ctx, cancel := context.WithCancel(context.WithValue(lab.access(lab.ctx, ws), pressureSampleKey{}, sample))
			defer cancel()
			done := make(chan error, 1)
			started := time.Now()
			go func() {
				done <- store.With(ctx, ws, func(tx *Tx) error {
					sample.callbackRan.Store(true)
					sample.clockLagNanos.Store(int64(time.Since(tx.now)))
					_, err := tx.Get(ctx, "assets", lab.asset)
					return err
				})
			}()
			select {
			case <-sample.acquireStarted:
			case <-lab.ctx.Done():
				t.Fatal(lab.ctx.Err())
			}
			engineWait := "not_required"
			if !scenario.poolHold && !scenario.independentWS {
				var pid uint32
				select {
				case pid = <-sample.workspacePID:
				case err := <-done:
					t.Fatal("workspace waiter ended before admission", err)
				case <-lab.ctx.Done():
					t.Fatal(lab.ctx.Err())
				}
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					var kind string
					if err := lab.owner.QueryRow(lab.ctx, "SELECT coalesce(wait_event_type,'') FROM pg_stat_activity WHERE pid=$1", pid).Scan(&kind); err != nil {
						t.Fatal(err)
					}
					if kind == "Lock" {
						engineWait = kind
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				if engineWait != "Lock" {
					t.Fatal("actual workspace lock wait was not observed")
				}
			}
			var result error
			if scenario.independentWS {
				select {
				case result = <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("independent workspace did not proceed with a free connection")
				}
			} else {
				select {
				case err := <-done:
					t.Fatal("waiter finished before controlled release", err)
				case <-time.After(120 * time.Millisecond):
				}
				if scenario.cancel {
					cancel()
				} else {
					release()
				}
				select {
				case result = <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("waiter did not settle after release/cancellation")
				}
			}
			elapsed := time.Since(started)
			after := pool.Stat()
			if scenario.cancel {
				if !errors.Is(result, context.Canceled) || sample.callbackRan.Load() {
					t.Fatal("canceled admission reached callback or lost cancellation", result)
				}
			} else if result != nil || !sample.callbackRan.Load() {
				t.Fatal("controlled waiter did not enter its authorized callback", result)
			}
			release()
			if err := <-holderDone; err != nil {
				t.Fatal(err)
			}
			if err := store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error { _, err := tx.Get(lab.ctx, "assets", lab.asset); return err }); err != nil {
				t.Fatal("pool did not recover after controlled wait", err)
			}
			clean, err := pool.Acquire(lab.ctx)
			if err != nil {
				t.Fatal(err)
			}
			var scope string
			var visible int
			err = clean.QueryRow(lab.ctx, "SELECT coalesce(current_setting('app.workspace_id',true),''),(SELECT count(*) FROM assets)").Scan(&scope, &visible)
			clean.Release()
			if err != nil || scope != "" || visible != 0 {
				t.Fatal("connection reuse retained workspace context", err)
			}
			t.Logf("STORE_PRESSURE_RESULT %s", Marshal(Object{
				"case": scenario.name, "connections": scenario.connections, "controlled_hold_ms": 120, "engine_wait": engineWait,
				"elapsed_ms": float64(elapsed.Microseconds()) / 1000, "pool_acquire_ms": float64(sample.acquireNanos.Load()) / float64(time.Millisecond),
				"workspace_admission_ms": float64(sample.cursorNanos.Load()) / float64(time.Millisecond),
				"callback_clock_lag_ms":  float64(sample.clockLagNanos.Load()) / float64(time.Millisecond), "callback_ran": sample.callbackRan.Load(),
				"empty_acquire_delta": after.EmptyAcquireCount() - before.EmptyAcquireCount(), "canceled_acquire_delta": after.CanceledAcquireCount() - before.CanceledAcquireCount(),
				"empty_acquire_wait_ms":         float64((after.EmptyAcquireWaitTime() - before.EmptyAcquireWaitTime()).Microseconds()) / 1000,
				"reused_connection_scope_clean": true, "fixture_only_not_capacity": true,
			}))
		})
	}
}

var _ pgx.QueryTracer = (*storePressureTrace)(nil)
var _ pgxpool.AcquireTracer = (*storePressureTrace)(nil)
