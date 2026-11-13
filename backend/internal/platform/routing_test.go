package platform

import (
	"context"
	"testing"
	"time"
)

func TestMaintenanceExpiryReroutesOnceAndRecoveryCancelsPending(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	var asset Object
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		asset, err = tx.Find(ctx, "assets", Object{"source_id": "lab:host:1", "connector_id": f.connector})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	window := NewObject(now, Object{"name": "test window", "asset_id": Str(asset, "id"), "site": Str(asset, "site"), "state": "approved", "starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(time.Minute))})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "maintenance", window, 0) }); err != nil {
		t.Fatal(err)
	}
	occurrence := ID()
	f.apply(t, f.event(occurrence, "firing", 1))
	now = now.Add(2 * time.Minute)
	for i := 0; i < 3; i++ {
		if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
	}
	var noticeID string
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		alert, err := tx.Find(ctx, "alerts", Object{"occurrence_id": occurrence})
		if err != nil {
			return err
		}
		if Str(alert, "routing") != "active" {
			t.Fatal("expired maintenance still suppresses")
		}
		notices, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		count := 0
		for _, n := range notices {
			if Str(n, "alert_id") == Str(alert, "id") {
				count++
				noticeID = Str(n, "id")
			}
		}
		if count != 1 {
			t.Fatal("expiry created duplicate intents", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.apply(t, f.event(occurrence, "recovered", 2))
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		n, err := tx.Get(ctx, "notifications", noticeID)
		if err == nil && Str(n, "state") != "cancelled" {
			t.Fatal("recovery left pending dispatch")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
