package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Opt-in synthetic retained-size observations, never an estate capacity claim.
// The runner supplies an owned private PostgreSQL cluster. Runtime queries use
// the same non-owner RLS role, authorization and cursor fence as the API.
func TestAssessmentRetainedSizeLive(t *testing.T) {
	if os.Getenv("NOC_TEST_ASSESSMENT_RETAINED") != "disposable-lab" {
		t.Skip("explicit disposable retained-assessment lab required")
	}
	lab := newPooledWorkspaceLab(t, 3)
	ws := lab.scope[0]
	bounded := os.Getenv("NOC_TEST_ASSESSMENT_BOUNDED") == "1"
	for _, size := range []int{100, 1000, 10000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			// Replace only this generated database's labelled fixture cohort.
			if _, err := lab.owner.Exec(lab.ctx, "DELETE FROM alerts WHERE workspace_id=$1", ws); err != nil {
				t.Fatal(err)
			}
			_, err := lab.owner.Exec(lab.ctx, `INSERT INTO alerts(workspace_id,id,data,version)
SELECT $1::uuid,md5('assessment-fixture-'||n)::uuid,
jsonb_build_object('id',md5('assessment-fixture-'||n)::uuid,'workspace_id',($1::uuid)::text,
'asset_id',$2::text,'state','recovered','summary','synthetic retained assessment fixture',
'fixture_padding',repeat('x',1024)),1 FROM generate_series(1,$3::int) n`, ws, lab.asset, size)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = lab.owner.Exec(lab.ctx, "ANALYZE alerts"); err != nil {
				t.Fatal(err)
			}
			for sample := 0; sample < 7; sample++ {
				runtime.GC()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				metrics := lab.store.database.snapshot()
				start := time.Now()
				ctx := lab.access(lab.ctx, ws)
				cancel := func() {}
				if bounded {
					ctx, cancel = boundedAssessmentContext(ctx)
				}
				returned := 0
				err = lab.store.With(ctx, ws, func(tx *Tx) error {
					rows, err := tx.All(ctx, "alerts")
					returned = len(rows)
					if err == nil && len(rows) != size {
						return fmt.Errorf("incomplete retained result: %d != %d", len(rows), size)
					}
					return err
				})
				cancel()
				elapsed := time.Since(start)
				runtime.ReadMemStats(&after)
				current := lab.store.database.snapshot()
				if bounded && size > assessmentTableRows {
					if !errors.Is(err, errAssessmentCapacity) || returned != 0 {
						t.Fatalf("overflow must produce no assessment: rows=%d err=%v", returned, err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				entry := map[string]any{"size": size, "sample": sample, "total_ms": elapsed.Seconds() * 1000,
					"hold_ms":         (current.phases[dbPhaseHold].seconds - metrics.phases[dbPhaseHold].seconds) * 1000,
					"callback_ms":     (current.phases[dbPhaseCallback].seconds - metrics.phases[dbPhaseCallback].seconds) * 1000,
					"allocated_bytes": after.TotalAlloc - before.TotalAlloc, "returned_rows": returned, "bounded": bounded, "capacity_error": errors.Is(err, errAssessmentCapacity)}
				raw, _ := json.Marshal(entry)
				t.Log("ASSESSMENT_SAMPLE", string(raw))
			}
		})
	}
	lab.assertAllConnectionsClean(t)
}

func TestAssessmentRetainedBoundsAndRollbackLive(t *testing.T) {
	if os.Getenv("NOC_TEST_ASSESSMENT_RETAINED") != "disposable-lab" {
		t.Skip("explicit disposable retained-assessment lab required")
	}
	lab := newPooledWorkspaceLab(t, 3)
	ws := lab.scope[0]
	seed := func(n, padding int) {
		t.Helper()
		if _, err := lab.owner.Exec(lab.ctx, "DELETE FROM alerts WHERE workspace_id=$1", ws); err != nil {
			t.Fatal(err)
		}
		_, err := lab.owner.Exec(lab.ctx, `INSERT INTO alerts(workspace_id,id,data,version) SELECT $1::uuid,md5('assessment-boundary-'||n)::uuid,jsonb_build_object('id',md5('assessment-boundary-'||n)::uuid,'workspace_id',($1::uuid)::text,'asset_id',$2::text,'fixture_padding',repeat('x',$4::int)),1 FROM generate_series(1,$3::int)n`, ws, lab.asset, n, padding)
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(ctx context.Context, tx *Tx) error { _, err := tx.All(ctx, "alerts"); return err }
	for _, c := range []struct {
		name       string
		n, padding int
		overflow   bool
	}{
		{"exact_rows", assessmentTableRows, 1, false}, {"extra_row", assessmentTableRows + 1, 1, true},
		{"oversized_row", 1, assessmentRowBytes, true}, {"aggregate_bytes", 100, 200 << 10, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			seed(c.n, c.padding)
			before := lab.snapshot(t, ws)
			ctx, cancel := boundedAssessmentContext(lab.access(lab.ctx, ws))
			defer cancel()
			err := lab.store.With(ctx, ws, func(tx *Tx) error {
				if c.overflow {
					row, e := tx.Get(ctx, "assets", lab.asset)
					if e != nil {
						return e
					}
					row["value"] = 99
					if e = tx.Put(ctx, "assets", row, Num(row, "version")); e != nil {
						return e
					}
					if e = tx.Audit(ctx, "fixture", "assessment.overflow", lab.asset, nil); e != nil {
						return e
					}
					if e = tx.Change(ctx, "assets", lab.asset, ""); e != nil {
						return e
					}
				}
				return read(ctx, tx)
			})
			if c.overflow {
				if !errors.Is(err, errAssessmentCapacity) {
					t.Fatal("overflow identity lost", err)
				}
				if string(before) != string(lab.snapshot(t, ws)) {
					t.Fatal("assessment overflow committed state/audit/watermark")
				}
			} else if err != nil {
				t.Fatal("exact accepted boundary failed", err)
			}
			// A new bounded reader of an empty independent workspace is not charged for this workspace's data.
			other, stop := boundedAssessmentContext(lab.access(lab.ctx, lab.scope[1]))
			defer stop()
			if err := lab.store.With(other, lab.scope[1], func(tx *Tx) error { return read(other, tx) }); err != nil {
				t.Fatal("retained evidence crossed RLS scope", err)
			}
		})
	}
	lab.assertAllConnectionsClean(t)
}

func TestAssessmentRetainedConcurrentFenceLive(t *testing.T) {
	if os.Getenv("NOC_TEST_ASSESSMENT_RETAINED") != "disposable-lab" {
		t.Skip("explicit disposable retained-assessment lab required")
	}
	lab := newPooledWorkspaceLab(t, 3)
	ws := lab.scope[0]
	_, err := lab.owner.Exec(lab.ctx, `INSERT INTO alerts(workspace_id,id,data,version) SELECT $1::uuid,md5('assessment-contention-'||n)::uuid,jsonb_build_object('id',md5('assessment-contention-'||n)::uuid,'fixture_padding',repeat('x',1024)),1 FROM generate_series(1,5001)n`, ws)
	if err != nil {
		t.Fatal(err)
	}
	before := lab.snapshot(t, ws)
	held := make(chan uint32, 1)
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	done := make(chan error, 1)
	ctx, cancel := boundedAssessmentContext(lab.access(lab.ctx, ws))
	defer cancel()
	go func() {
		done <- lab.store.With(ctx, ws, func(tx *Tx) error {
			var pid uint32
			if err := tx.sql.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			row, err := tx.Get(ctx, "assets", lab.asset)
			if err != nil {
				return err
			}
			row["value"] = 17
			if err = tx.Put(ctx, "assets", row, Num(row, "version")); err != nil {
				return err
			}
			if err = tx.Audit(ctx, "fixture", "assessment.concurrent", lab.asset, nil); err != nil {
				return err
			}
			if err = tx.Change(ctx, "assets", lab.asset, ""); err != nil {
				return err
			}
			held <- pid
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			at := time.Now()
			rows, err := tx.All(ctx, "alerts")
			if rows != nil {
				return errors.New("overflow returned partial evidence")
			}
			t.Logf("actual overflow read/decoding %.3fms", time.Since(at).Seconds()*1000)
			return err
		})
	}()
	var holder uint32
	select {
	case holder = <-held:
	case err := <-done:
		t.Fatal("holder failed", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	waiter := make(chan error, 1)
	at := time.Now()
	go func() {
		waiter <- lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error { _, err := tx.Get(lab.ctx, "assets", lab.asset); return err })
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var blocked bool
		err = lab.owner.QueryRow(lab.ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND $1::int=ANY(pg_blocking_pids(pid)))", int(holder)).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("same-workspace waiter never reached actual PostgreSQL lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Independence is proved while the first workspace is still held, with a
	// third runtime connection; this is not inferred from two sequential calls.
	if err = lab.store.With(lab.access(lab.ctx, lab.scope[1]), lab.scope[1], func(tx *Tx) error { _, err := tx.Get(lab.ctx, "assets", lab.asset); return err }); err != nil {
		t.Fatal("independent workspace blocked/failed", err)
	}
	once.Do(func() { close(release) })
	if err = <-done; !errors.Is(err, errAssessmentCapacity) {
		t.Fatal("overflow rollback identity", err)
	}
	if err = <-waiter; err != nil {
		t.Fatal("same-workspace waiter did not recover", err)
	}
	t.Logf("controlled same-workspace waiter %.3fms including explicit test barrier; independent workspace progressed", time.Since(at).Seconds()*1000)
	if string(before) != string(lab.snapshot(t, ws)) {
		t.Fatal("failed assessment changed asset/audit/watermark")
	}
	lab.assertAllConnectionsClean(t)
}
