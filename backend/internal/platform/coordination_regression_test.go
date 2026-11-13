package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type pageFunc func(context.Context, Object) error

func (f pageFunc) Send(ctx context.Context, notice Object) error { return f(ctx, notice) }

func TestCallbackDuringSendPreservesDeliveryEvidenceAndLeaseFencing(t *testing.T) {
	for _, state := range []string{"delivered", "failed", "acknowledged"} {
		t.Run(state, func(t *testing.T) {
			f := newFixture(t)
			f.coverage(t)
			ctx := context.Background()
			token := strings.Repeat("g", 32)
			t.Setenv("NOC_PAGING_CALLBACK_TOKEN", token)
			var id string
			pager := pageFunc(func(_ context.Context, notice Object) error {
				id = Str(notice, "id")
				callback := pagingCallback{CallbackID: "during-send", Workspace: CoreWorkspace, Notification: id, Recipient: Str(notice, "recipient_id"), State: state, StateVersion: 1, OccurredAt: time.Now()}
				response := f.callback(callback, token, "primary")
				if response.Code != 200 {
					t.Fatal(response.Body.String())
				}
				// A lost response must not overwrite an authenticated callback or acknowledgement.
				return errors.New("response lost")
			})
			if err := f.store.DispatchOne(ctx, CoreWorkspace, "in-flight-owner", pager); err != nil {
				t.Fatal(err)
			}
			if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				notice, err := tx.Get(ctx, "notifications", id)
				if err != nil {
					return err
				}
				if Str(notice, "lease_until") != "" || Str(notice, "owner") != "" || Num(notice, "generation") != 1 {
					t.Fatal("lease fencing changed by callback")
				}
				switch state {
				case "delivered":
					if Str(notice, "delivery_state") != "delivered" || Str(notice, "state") != "gateway_accepted" || Str(notice, "ack_state") != "awaiting" {
						t.Fatal("delivery callback overwritten", notice)
					}
				case "failed":
					if Str(notice, "delivery_state") != "failed" || Str(notice, "ack_state") != "awaiting" {
						t.Fatal("failure evidence overwritten")
					}
				case "acknowledged":
					if Str(notice, "ack_state") != "acknowledged" || Str(notice, "state") != "cancelled" {
						t.Fatal("acknowledged intent queued for retry")
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFallbackRetriesPreserveIdentityDeadlineAndChannel(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	var root, fallback, deadline string
	pager := pageFunc(func(_ context.Context, notice Object) error {
		if Str(notice, "channel") == "primary" {
			root = Str(notice, "id")
			deadline = Str(notice, "ack_deadline_at")
		} else if Str(notice, "root_id") == root {
			if fallback != "" && fallback != Str(notice, "id") {
				t.Fatal("retry changed notification identity")
			}
			fallback = Str(notice, "id")
			if Str(notice, "ack_deadline_at") != deadline {
				t.Fatal("retry reset original deadline")
			}
		}
		return errors.New("ambiguous local gateway response")
	})
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "first", pager); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "fallback", pager); err != nil {
		t.Fatal(err)
	}
	if fallback == "" {
		t.Fatal("fallback channel not used")
	}
	now = now.Add(2 * time.Minute)
	// Discard unrelated fixture intents so only this escalation group is eligible.
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		for _, notice := range rows {
			if Str(notice, "root_id") == root {
				continue
			}
			notice["state"] = "cancelled"
			if err = tx.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "retry", pager); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(ctx, "notifications", fallback)
		if err != nil {
			return err
		}
		if Num(notice, "attempts") != 2 || Str(notice, "channel") != "fallback" {
			t.Fatal("fallback retry did not retain durable intent")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageGapCommitsWithoutVersionChurnAndRespectsShiftBoundary(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	pager := &testPager{}
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "gap", pager); err != ErrNotFound {
		t.Fatal(err)
	}
	versions := map[string]int64{}
	deadlines := map[string]string{}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if Str(row, "routing_status") != "coverage_gap" {
				t.Fatal("coverage gap rolled back")
			}
			versions[Str(row, "id")] = Num(row, "version")
			deadlines[Str(row, "id")] = Str(row, "ack_deadline_at")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "gap-repeat", pager); err != ErrNotFound {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for id, version := range versions {
			notice, err := tx.Get(ctx, "notifications", id)
			if err != nil {
				return err
			}
			if Num(notice, "version") != version {
				t.Fatal("unchanged coverage gap changed versions")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.coverage(t)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "oncall_schedules")
		if err != nil {
			return err
		}
		for _, row := range rows {
			row["ends_at"] = Stamp(now.Add(time.Minute))
			if err = tx.Put(ctx, "oncall_schedules", row, Num(row, "version")); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute) // [start,end) excludes the exact end instant.
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "expired-shift", pager); err != ErrNotFound {
		t.Fatal(err)
	}
	if len(pager.sent) > 0 {
		t.Fatal("expired shift dispatched")
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for id, deadline := range deadlines {
			notice, err := tx.Get(ctx, "notifications", id)
			if err != nil {
				return err
			}
			if Str(notice, "ack_deadline_at") != deadline {
				t.Fatal("shift expiry extended deadline")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAttemptedRouteCancellationStopsRetryWithoutReplacingDestination(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	pager := &testPager{fail: true}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "primary", pager); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "fallback", pager); err != nil {
		t.Fatal(err)
	}
	fallbackID := pager.sent[1]
	var recipient, deadline string
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(ctx, "notifications", fallbackID)
		if err != nil {
			return err
		}
		recipient, deadline = Str(notice, "recipient_id"), Str(notice, "ack_deadline_at")
		route, err := tx.Get(ctx, "notification_routes", Str(notice, "route_id"))
		if err != nil {
			return err
		}
		route["state"] = "cancelled"
		return tx.Put(ctx, "notification_routes", route, Num(route, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "retry-after-revocation", pager); err != ErrNotFound {
		t.Fatal(err)
	}
	if len(pager.sent) != 2 {
		t.Fatal("cancelled route dispatched")
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(ctx, "notifications", fallbackID)
		if err != nil {
			return err
		}
		if Str(notice, "routing_status") != "attempted_policy_unavailable" || Str(notice, "recipient_id") != recipient || Str(notice, "ack_deadline_at") != deadline {
			t.Fatal("revocation replaced destination or reset deadline")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
