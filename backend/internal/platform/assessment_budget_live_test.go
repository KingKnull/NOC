package platform

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestAssessmentCancellationReleasesWorkspaceFenceLive(t *testing.T) {
	if os.Getenv("NOC_TEST_ASSESSMENT_BUDGET") != "disposable-lab" {
		t.Skip("explicit disposable assessment-budget lab required")
	}
	lab := newPooledWorkspaceLab(t, 2)
	ws := lab.scope[0]
	parent, end := context.WithTimeout(lab.access(lab.ctx, ws), 200*time.Millisecond)
	defer end()
	ctx, cancel := boundedAssessmentContext(parent)
	defer cancel()
	held, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- lab.store.With(ctx, ws, func(tx *Tx) error {
			row, err := tx.Get(ctx, "assets", lab.asset)
			if err != nil {
				return err
			}
			row["value"] = 1
			if err = tx.Put(ctx, "assets", row, Num(row, "version")); err != nil {
				return err
			}
			if err = tx.Audit(ctx, "fixture", "assessment.fixture", lab.asset, nil); err != nil {
				return err
			}
			if err = tx.Change(ctx, "assets", lab.asset, ""); err != nil {
				return err
			}
			close(held)
			_, err = tx.sql.Exec(ctx, "SELECT pg_sleep(5)")
			return err
		})
	}()
	select {
	case <-held:
	case err := <-done:
		t.Fatal("controlled callback did not acquire its fence", err)
	case <-lab.ctx.Done():
		t.Fatal(lab.ctx.Err())
	}
	started := time.Now()
	err := lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
		row, err := tx.Get(lab.ctx, "assets", lab.asset)
		if err == nil && Num(row, "value") != 0 {
			return errors.New("canceled assessment committed its write")
		}
		return err
	})
	if err != nil {
		t.Fatal("same-workspace waiter did not recover after cancellation", err)
	}
	if err = <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("assessment deadline identity lost", err)
	}
	t.Logf("controlled same-workspace wait %.3fms; canceled write/audit/watermark rolled back", float64(time.Since(started))/float64(time.Millisecond))
	lab.assertCounts(t, ws, 0)
	lab.assertAllConnectionsClean(t)
}
