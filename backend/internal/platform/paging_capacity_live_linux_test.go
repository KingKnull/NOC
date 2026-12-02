//go:build linux

package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"noc.local/platform/internal/dbschema"
)

// This explicit disposable-lab probe measures an idle dispatcher with retained
// terminal history. It is synthetic SQL-component evidence, not estate load,
// production capacity, source capture or a gateway delivery certification.
func TestPagingRetainedHistoryCapacityLive(t *testing.T) {
	if os.Getenv("NOC_TEST_PAGING_CAPACITY") != "disposable-lab" {
		t.Skip("NOC_TEST_PAGING_CAPACITY=disposable-lab and dedicated PostgreSQL administrator required")
	}
	lab := newPooledWorkspaceLab(t, 1)
	ctx, ws := lab.ctx, lab.scope[0]
	trace := &pagingCapacityTrace{}
	config := lab.store.Pool.Config()
	config.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	now := time.Now().UTC()
	store := &Store{Pool: pool, Clock: func() time.Time { return now }}
	access := lab.access(ctx, ws)
	alert := NewObject(now, Object{"asset_id": lab.asset, "site": "Fixture", "state": "recovered", "routing": "active", "source_severity": "critical", "severity": "critical", "classification_status": "source", "acknowledged": true, "summary": "Labelled retained-history capacity fixture"})
	if err = store.With(access, ws, func(tx *Tx) error { return tx.Put(ctx, "alerts", alert, 0) }); err != nil {
		t.Fatal(err)
	}
	total := 0
	type sample struct {
		Milliseconds float64 `json:"milliseconds"`
		AllocBytes   uint64  `json:"allocated_bytes"`
		CPUSeconds   float64 `json:"process_cpu_seconds"`
		QueryCount   int64   `json:"notification_selects"`
		Returned     int64   `json:"notification_select_returned_rows"`
		MaxRows      int64   `json:"max_notification_select_rows"`
	}
	for _, target := range []int{100, 1000, 10000} {
		t.Run(fmt.Sprint(target), func(t *testing.T) {
			values := make([][]any, 0, target-total)
			for n := total; n < target; n++ {
				id := ID()
				row := notificationIntent(now, alert)
				row["id"], row["root_id"], row["workspace_id"], row["version"] = id, id, ws, 1
				row["state"], row["ack_state"], row["fixture_padding"] = "cancelled", "acknowledged", strings.Repeat("x", 1024)
				values = append(values, []any{ws, id, Marshal(row), int64(1)})
			}
			if _, err = lab.owner.CopyFrom(ctx, pgx.Identifier{"notifications"}, []string{"workspace_id", "id", "data", "version"}, pgx.CopyFromRows(values)); err != nil {
				t.Fatal(err)
			}
			total = target
			if _, err = lab.owner.Exec(ctx, "ANALYZE notifications"); err != nil {
				t.Fatal(err)
			}
			pager := &testPager{}
			if err = store.DispatchOne(access, ws, "capacity-fixture", pager); !errors.Is(err, ErrNotFound) {
				t.Fatal("expected no dispatch from terminal fixture", err)
			}
			samples := []sample{}
			for i := 0; i < 21; i++ {
				runtime.GC()
				trace.reset()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				var cpuBefore, cpuAfter syscall.Rusage
				_ = syscall.Getrusage(syscall.RUSAGE_SELF, &cpuBefore)
				started := time.Now()
				err = store.DispatchOne(access, ws, "capacity-fixture", pager)
				elapsed := time.Since(started)
				_ = syscall.Getrusage(syscall.RUSAGE_SELF, &cpuAfter)
				runtime.ReadMemStats(&after)
				if !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
				queries, returned, maxRows := trace.values()
				cpu := float64(cpuAfter.Utime.Sec-cpuBefore.Utime.Sec+cpuAfter.Stime.Sec-cpuBefore.Stime.Sec) + float64(cpuAfter.Utime.Usec-cpuBefore.Utime.Usec+cpuAfter.Stime.Usec-cpuBefore.Stime.Usec)/1e6
				samples = append(samples, sample{float64(elapsed.Nanoseconds()) / 1e6, after.TotalAlloc - before.TotalAlloc, cpu, queries, returned, maxRows})
			}
			times := make([]float64, len(samples))
			var allocation uint64
			for i, s := range samples {
				times[i] = s.Milliseconds
				allocation += s.AllocBytes
			}
			sort.Float64s(times)
			percentile := func(p float64) float64 { return times[int(math.Ceil(p*float64(len(times))))-1] }
			result := Object{"workload": "labelled idle dispatcher with terminal acknowledged history; one recovered alert; 1024-byte repetitive fixture padding per notice", "schema": dbschema.Current, "history_rows": target, "samples": samples, "sample_count": len(samples), "p50_ms": percentile(.5), "p95_ms": percentile(.95), "p99_ms": percentile(.99), "mean_allocated_bytes": allocation / uint64(len(samples)), "qualification": "controlled synthetic component measurement only; coarse percentiles; not enterprise capacity"}
			raw, _ := json.Marshal(result)
			t.Logf("PAGING_CAPACITY_RESULT %s", raw)
			if len(pager.sent) != 0 {
				t.Fatal("terminal history caused a gateway send")
			}
		})
	}
}

func TestPagingRetainedHistoryPlansLive(t *testing.T) {
	if os.Getenv("NOC_TEST_PAGING_CAPACITY") != "disposable-lab" {
		t.Skip("dedicated labelled paging plan fixture required")
	}
	lab := newPooledWorkspaceLab(t, 1)
	ctx, ws := lab.ctx, lab.scope[0]
	alertID, absentID := ID(), ID()
	now := time.Now().UTC()
	values := make([][]any, 0, 10000)
	for i := 0; i < 10000; i++ {
		id := ID()
		row := Object{"id": id, "workspace_id": ws, "version": 1, "alert_id": alertID, "root_id": id, "stage": 0, "state": "cancelled", "ack_state": "acknowledged", "created_at": Stamp(now), "fixture_padding": strings.Repeat("x", 1024)}
		values = append(values, []any{ws, id, Marshal(row), int64(1)})
	}
	if _, err := lab.owner.CopyFrom(ctx, pgx.Identifier{"notifications"}, []string{"workspace_id", "id", "data", "version"}, pgx.CopyFromRows(values)); err != nil {
		t.Fatal(err)
	}
	if _, err := lab.owner.Exec(ctx, "ANALYZE notifications"); err != nil {
		t.Fatal(err)
	}
	trace := &pagingCapacityTrace{}
	cfg := lab.store.Pool.Config()
	cfg.ConnConfig.Tracer = trace
	tracedPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tracedPool.Close)
	tracedStore := &Store{Pool: tracedPool}
	err = tracedStore.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		queries := []struct {
			name, sql string
			args      []any
		}{
			{"old_all_history", "SELECT data FROM notifications WHERE workspace_id=$1 ORDER BY id", []any{ws}},
			{"missing_alert_history_exists", "SELECT EXISTS(SELECT 1 FROM notifications WHERE workspace_id=$1 AND data->>'alert_id'=$2)", []any{ws, absentID}},
			{"missing_alert_mutable_cohort", "SELECT data FROM notifications WHERE workspace_id=$1 AND data->>'alert_id'=$2 AND data->>'state' IN ('pending','retry','suppressed') ORDER BY id LIMIT 64", []any{ws, absentID}},
		}
		queries = append(queries, struct {
			name, sql string
			args      []any
		}{"actual_missing_alert_exists", "SELECT EXISTS(SELECT 1 FROM notifications r WHERE r.workspace_id=$1 " + pagingAlertReference("r", absentID) + ")", []any{ws, absentID}})
		for _, q := range queries {
			var raw []byte
			if err := tx.sql.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.sql, q.args...).Scan(&raw); err != nil {
				return err
			}
			var plan any
			if err := json.Unmarshal(raw, &plan); err != nil {
				return err
			}
			result, _ := json.Marshal(Object{"name": q.name, "history_rows": 10000, "schema": dbschema.Current, "plan": plan})
			t.Logf("PAGING_QUERY_PLAN %s", result)
		}
		if err := tx.pagingRoots(ctx, func(Object) (bool, error) { return true, nil }); err != nil {
			return err
		}
		if err := tx.pagingAlertNotices(ctx, alertID, func(Object) (bool, error) { return true, nil }); err != nil {
			return err
		}
		trace.mu.Lock()
		rootQuery, mutableQuery := trace.rootSQL, trace.mutableSQL
		trace.mu.Unlock()
		for _, item := range []struct {
			name, query string
			args        []any
		}{
			{"terminal_root_scan", rootQuery, []any{ws, pagingInstant(tx.now)}},
			{"terminal_mutable_alert_cohort", mutableQuery, []any{ws, alertID}},
		} {
			if item.query == "" {
				return errors.New("production terminal-cohort SQL not captured")
			}
			var raw []byte
			if err := tx.sql.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+item.query, item.args...).Scan(&raw); err != nil {
				return err
			}
			var plan any
			if err := json.Unmarshal(raw, &plan); err != nil {
				return err
			}
			out, _ := json.Marshal(Object{"name": item.name, "rows": 10000, "schema": dbschema.Current, "plan": plan})
			t.Logf("PAGING_QUERY_PLAN %s", out)
		}
		// A distinct labelled active-queue fixture measures the actual new
		// priority SELECT before any expression/order index is introduced.
		if _, err := tx.sql.Exec(ctx, `UPDATE notifications SET data=data||jsonb_build_object('ack_state','awaiting','state','pending','next_attempt_at','','ack_deadline_at','2026-12-02T00:'||lpad((get_byte(uuid_send(id),0)%60)::text,2,'0')||':00.123456789Z') WHERE workspace_id=$1`, ws); err != nil {
			return err
		}
		if err := tx.pagingDispatchCandidates(ctx, func(Object) (bool, error) { return true, nil }); err != nil {
			return err
		}
		trace.mu.Lock()
		query := trace.dispatchSQL
		trace.mu.Unlock()
		if query == "" {
			return errors.New("production dispatch SQL not captured")
		}
		var raw []byte
		if err := tx.sql.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+query, ws, pagingInstant(tx.now)).Scan(&raw); err != nil {
			return err
		}
		var plan any
		if err := json.Unmarshal(raw, &plan); err != nil {
			return err
		}
		out, _ := json.Marshal(Object{"name": "active_dispatch_order", "rows": 10000, "schema": dbschema.Current, "plan": plan})
		t.Logf("PAGING_QUERY_PLAN %s", out)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
