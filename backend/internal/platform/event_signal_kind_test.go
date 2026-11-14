package platform

import (
	"context"
	"strings"
	"testing"
	"time"
)

func signalAsset(t *testing.T, f *fixture) Object {
	t.Helper()
	var asset Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		asset, err = tx.Find(context.Background(), "assets", Object{"source_id": "lab:host:1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return asset
}

func TestEventSignalKindsPreserveAvailability(t *testing.T) {
	for _, kind := range []string{"security", "performance"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			// Clear the fixture's pre-existing synthetic outage through the normal
			// source protocol before testing an independent availability cycle.
			var seeds []Object
			_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				seeds, _ = tx.All(context.Background(), "alerts")
				return nil
			})
			for _, seed := range seeds {
				if Str(seed, "asset_id") == Str(signalAsset(t, f), "id") && Str(seed, "state") == "firing" {
					clear := f.event(Str(seed, "occurrence_id"), "recovered", Num(seed, "state_version")+1)
					clear.ConditionKey = Str(seed, "condition_key")
					f.apply(t, clear)
				}
			}
			before := signalAsset(t, f)
			event := f.event(kind, "firing", 1)
			event.SignalKind = kind
			f.apply(t, event)
			if string(Marshal(before)) != string(Marshal(signalAsset(t, f))) {
				t.Fatal("finding changed component state or last-seen")
			}
			// An omitted kind preserves legacy availability behavior.
			f.apply(t, f.event("availability", "firing", 1))
			down := signalAsset(t, f)
			if Str(down, "state") != "down" {
				t.Fatal("legacy availability did not mark down")
			}
			clear := f.event(kind, "recovered", 2)
			clear.SignalKind = kind
			f.apply(t, clear)
			if string(Marshal(down)) != string(Marshal(signalAsset(t, f))) {
				t.Fatal("finding clear established availability restoration")
			}
			event = f.event(kind, "firing", 3)
			event.SignalKind = kind
			f.apply(t, event)
			clear = f.event("availability", "recovered", 2)
			clear.SignalKind = "availability"
			f.apply(t, clear)
			if Str(signalAsset(t, f), "state") != "healthy" {
				t.Fatal("active finding prevented real availability clear")
			}
		})
	}
}

func TestEventSecurityBypassesAssetMaintenanceAndKindCannotChange(t *testing.T) {
	f := newFixture(t)
	asset := signalAsset(t, f)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		return tx.Put(context.Background(), "maintenance", NewObject(tx.now, Object{"name": "Approved test window", "asset_id": Str(asset, "id"), "state": "approved", "starts_at": Stamp(tx.now.Add(-time.Minute)), "ends_at": Stamp(tx.now.Add(time.Hour))}), 0)
	}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"availability", "performance", "security"} {
		e := f.event(kind, "firing", 1)
		e.SignalKind = kind
		f.apply(t, e)
		if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			alert, err := tx.Find(context.Background(), "alerts", Object{"occurrence_id": kind})
			if err != nil {
				return err
			}
			want := "maintenance_suppressed"
			if kind == "security" {
				want = "active"
			}
			if Str(alert, "routing") != want || Str(alert, "signal_kind") != kind {
				t.Fatal("incorrect finding routing", alert)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.ReevaluateRouting(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		security, err := tx.Find(context.Background(), "alerts", Object{"occurrence_id": "security"})
		if err != nil {
			return err
		}
		if Str(security, "routing") != "active" || Str(security, "maintenance_id") != "" {
			t.Fatal("routing sweep suppressed a security finding", security)
		}
		notices, err := tx.All(context.Background(), "notifications")
		if err != nil {
			return err
		}
		found := false
		for _, notice := range notices {
			if Str(notice, "alert_id") == Str(security, "id") {
				found = true
				if Str(notice, "state") == "suppressed" {
					t.Fatal("routing sweep suppressed security paging", notice)
				}
			}
		}
		if !found {
			t.Fatal("security finding has no paging intent")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	changed := f.event("security", "recovered", 2)
	changed.SignalKind = "availability"
	receipt := f.apply(t, changed)
	retained := f.store.mem.Receipts[receipt.ID]
	if retained.Status != "quarantined" || !strings.Contains(retained.Reason, "signal kind") {
		t.Fatal("changed occurrence semantics accepted", retained)
	}
	invalid := f.event("invalid", "firing", 1)
	invalid.SignalKind = "other"
	if _, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, invalid); err == nil {
		t.Fatal("unknown signal kind accepted")
	}
}
