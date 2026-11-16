package platform

import (
	"context"
	"testing"
	"time"
)

func TestLogReceiptSchedulerSharesCurrentAndBacklog(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, age := range []time.Duration{24 * time.Hour, time.Minute} {
			for i := 0; i < 100; i++ {
				row := NewObject(now.Add(-age), Object{"state": "accepted", "due_at": Stamp(now.Add(-age))})
				if err := tx.logRuntimePut(ctx, "receipt", row, 0); err != nil {
					return err
				}
			}
		}
		rows, err := tx.logWork(ctx, "receipt", 80)
		if err != nil {
			return err
		}
		old, recent := 0, 0
		ids := map[string]bool{}
		for _, row := range rows {
			if ids[Str(row, "id")] {
				t.Fatal("duplicate scheduling")
			}
			ids[Str(row, "id")] = true
			at, _ := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
			if at.Before(now.Add(-time.Hour)) {
				old++
			} else {
				recent++
			}
		}
		if old != 40 || recent != 40 {
			t.Fatal("live or backlog cohort starved", old, recent)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
