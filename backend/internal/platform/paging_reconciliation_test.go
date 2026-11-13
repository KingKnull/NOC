package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func reconciliationFixture(t *testing.T) (*fixture, string, *time.Time, Object) {
	t.Helper()
	f := newFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	secondary := f.coverage(t)
	var final Object
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		alert := NewObject(now.Add(-20*time.Minute), Object{"asset_id": f.asset, "site": "Tripoli DC", "state": "firing", "routing": "active", "summary": "Reviewed test fault", "severity": "critical", "acknowledged": false})
		if err := tx.Put(ctx, "alerts", alert, 0); err != nil {
			return err
		}
		root := notificationIntent(now.Add(-20*time.Minute), alert)
		root["state"] = "cancelled"
		if err := tx.configureNotice(ctx, root); err != nil {
			return err
		}
		if err := tx.Put(ctx, "notifications", root, 0); err != nil {
			return err
		}
		final = notificationIntent(now.Add(-10*time.Minute), alert)
		final["root_id"], final["stage"], final["channel"] = Str(root, "id"), 2, "fallback"
		final["ack_deadline_at"], final["fallback_due_at"] = Str(root, "ack_deadline_at"), Str(root, "fallback_due_at")
		if err := tx.configureNotice(ctx, final); err != nil {
			return err
		}
		// A deliberately exhausted transport fixture, not live paging evidence.
		final["attempts"], final["state"], final["delivery_state"] = 5, "dead_letter", "ambiguous"
		return tx.Put(ctx, "notifications", final, 0)
	}); err != nil {
		t.Fatal(err)
	}
	return f, secondary, &now, final
}

func readPage(t *testing.T, f *fixture, id string) Object {
	t.Helper()
	var o Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		o, err = tx.Get(context.Background(), "notifications", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return o
}

func pageReconciliationPath(o Object, action string) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/notifications/" + Str(o, "id") + "/" + action
}

func proposeResend(t *testing.T, f *fixture, o Object, key string) Object {
	t.Helper()
	response := f.keyed(pageReconciliationPath(o, "reconcile-propose"), Object{"reason": "Original delivery exhausted; reviewed gateway records", "gateway_review": "Local gateway commissioned for new delivery key and callback echo", "gateway_contract": reviewedGatewayContract}, Num(o, "version"), key)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	return decodeObject(t, response)
}

func resendApproval(o Object) Object {
	return Object{"review_sha256": Str(deliveryPart(o, "reconciliation_candidate"), "sha256"), "duplicate_risk_acceptance": "Reviewed possible prior delivery; intentionally accept a separately identified resend"}
}

func approveResend(t *testing.T, f *fixture, reviewer string, o Object, key string) Object {
	t.Helper()
	restore := f.asUser(t, reviewer)
	defer restore()
	response := f.keyed(pageReconciliationPath(o, "reconcile-approve"), resendApproval(o), Num(o, "version"), key)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	return decodeObject(t, response)
}

func repairedDutyRecipient(t *testing.T, f *fixture, original Object) string {
	t.Helper()
	id := ID()
	f.auth.mu.Lock()
	f.auth.Users[id] = User{ID: id, Name: "Incoming responder", Username: "incoming-" + id, Issuer: "local", Subject: id, Active: true}
	f.auth.Memberships[id] = []Membership{{ID: CoreWorkspace, Name: "Core network", Role: "operator", State: "active"}}
	f.auth.mu.Unlock()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		duty, err := tx.Get(context.Background(), "oncall_schedules", Str(original, "schedule_id"))
		if err != nil {
			return err
		}
		duty["secondary_id"], duty["secondary_name"] = id, "Incoming responder"
		return tx.Put(context.Background(), "oncall_schedules", duty, Num(duty, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPagingReconciliationIndependentReviewPreservesGroupAndDeadlines(t *testing.T) {
	f, reviewer, _, original := reconciliationFixture(t)
	draft := proposeResend(t, f, original, "resend-draft")
	if Str(draft, "state") != "dead_letter" || Num(draft, "attempts") != 5 || deliveryIdentity(draft) != Str(original, "id") {
		t.Fatal("draft changed original delivery", draft)
	}
	response := f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), "resend-self")
	if response.Code != 403 {
		t.Fatal("requester approved resend", response.Body.String())
	}
	restore := f.asUser(t, reviewer)
	for _, body := range []Object{{}, {"review_sha256": Str(deliveryPart(draft, "reconciliation_candidate"), "sha256")}, {"review_sha256": "wrong", "duplicate_risk_acceptance": "Accepted"}} {
		response = f.keyed(pageReconciliationPath(draft, "reconcile-approve"), body, Num(draft, "version"), "resend-invalid")
		if response.Code != 400 || Num(readPage(t, f, Str(original, "id")), "version") != Num(draft, "version") {
			t.Fatal("invalid review changed delivery", response.Code, response.Body.String())
		}
	}
	restore()
	approved := approveResend(t, f, reviewer, draft, "resend-good")
	for _, key := range []string{"id", "root_id", "alert_id", "created_at", "ack_deadline_at", "fallback_due_at"} {
		if Str(approved, key) != Str(original, key) {
			t.Fatal("resend rewrote original group/deadline", key, approved)
		}
	}
	history, err := deliveryHistory(approved)
	if err != nil || len(history) != 1 || deliveryIdentity(approved) == Str(original, "id") || Num(approved, "attempts") != 0 || Num(approved, "delivery_schema_version") != 2 || !reviewedDeliveryValid(approved) {
		t.Fatal("resend failed to retain separate reviewed identity", approved, err)
	}
	if Str(deliveryPart(history[0], "snapshot"), "state") != "dead_letter" || Num(deliveryPart(history[0], "snapshot"), "attempts") != 5 {
		t.Fatal("original attempt evidence lost", history)
	}
}

func TestPagingReconciliationHistoricalCallbacksCannotOverwriteCurrentDelivery(t *testing.T) {
	f, reviewer, now, original := reconciliationFixture(t)
	incoming := repairedDutyRecipient(t, f, original)
	approved := approveResend(t, f, reviewer, proposeResend(t, f, original, "callback-draft"), "callback-approval")
	token := strings.Repeat("f", 32)
	t.Setenv("NOC_FALLBACK_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	body := pagingCallback{CallbackID: "new-before-attempt", Workspace: CoreWorkspace, Notification: Str(original, "id"), Delivery: deliveryIdentity(approved), State: "delivered", StateVersion: 1, OccurredAt: *now}
	if response := f.callback(body, token, "fallback"); response.Code != 404 {
		t.Fatal("unattempted new delivery accepted callback", response.Body.String())
	}
	old := body
	old.CallbackID, old.Delivery, old.StateVersion = "late-original-delivery", "", 99
	if response := f.callback(old, token, "fallback"); response.Code != 200 || Str(decodeObject(t, response), "disposition") != "historical_recorded" {
		t.Fatal(response.Code, response.Body.String())
	}
	current := readPage(t, f, Str(original, "id"))
	if Str(current, "delivery_state") != "" || Num(current, "delivery_callback_version") != 0 || Str(current, "state") != "pending" {
		t.Fatal("old delivery overwrote new state", current)
	}
	history, err := deliveryHistory(current)
	if err != nil || Str(history[0], "delivery_state") != "delivered" || Str(deliveryPart(history[0], "snapshot"), "delivery_state") != "ambiguous" {
		t.Fatal("late callback rewrote retired snapshot", history, err)
	}
	pager, err := NewWebhookPager("https://paging.local/page", strings.Repeat("p", 32), []string{"paging.local"}, false)
	if err != nil {
		t.Fatal(err)
	}
	pager.Client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		var payload Object
		if err := jsonDecodeBody(request, &payload); err != nil {
			t.Fatal(err)
		}
		if request.Header.Get("Idempotency-Key") != deliveryIdentity(approved) || Str(payload, "notification_id") != Str(original, "id") || Str(payload, "delivery_id") != deliveryIdentity(approved) || Num(payload, "schema_version") != 2 || Str(payload, "ack_deadline_at") != Str(original, "ack_deadline_at") {
			t.Fatal("gateway did not receive distinct delivery and original group", payload)
		}
		return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader("accepted"))}, nil
	})
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "reviewed-sender", pager); err != nil {
		t.Fatal(err)
	}
	body.CallbackID = "new-current-delivery"
	if response := f.callback(body, token, "fallback"); response.Code != 200 || Str(decodeObject(t, response), "disposition") != "recorded" {
		t.Fatal("old callback version contaminated new delivery", response.Body.String())
	}
	old.CallbackID, old.State, old.StateVersion = "late-original-stale", "failed", 98
	if response := f.callback(old, token, "fallback"); response.Code != 200 || Str(decodeObject(t, response), "disposition") != "historical_stale" {
		t.Fatal(response.Body.String())
	}
	old.CallbackID, old.State, old.StateVersion = "late-original-ack", "acknowledged", 100
	old.Recipient = incoming
	if response := f.callback(old, token, "fallback"); response.Code != 404 {
		t.Fatal("new recipient acknowledged an old delivery", response.Body.String())
	}
	old.Recipient = reviewer
	if response := f.callback(old, token, "fallback"); response.Code != 200 {
		t.Fatal("valid original responder could not stop page group", response.Body.String())
	}
	current = readPage(t, f, Str(original, "id"))
	if Str(current, "ack_state") != "acknowledged" || current["ack_on_time"] != false || Str(current, "gateway_ack_delivery_id") != Str(original, "id") {
		t.Fatal("historical acknowledgement lost original identity/deadline", current)
	}
}

func jsonDecodeBody(request *http.Request, result *Object) error {
	data, err := io.ReadAll(request.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, result)
}

func TestPagingReconciliationOldDeliveryDuringSendCannotProveNewAcceptance(t *testing.T) {
	f, reviewer, now, original := reconciliationFixture(t)
	approved := approveResend(t, f, reviewer, proposeResend(t, f, original, "during-draft"), "during-approval")
	token := strings.Repeat("g", 32)
	t.Setenv("NOC_FALLBACK_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	var identities []string
	pager := pageFunc(func(_ context.Context, notice Object) error {
		identities = append(identities, deliveryIdentity(notice))
		callback := pagingCallback{CallbackID: fmt.Sprint("old-during-", len(identities)), Workspace: CoreWorkspace, Notification: Str(original, "id"), State: "delivered", StateVersion: int64(100 + len(identities)), OccurredAt: *now}
		if response := f.callback(callback, token, "fallback"); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
		return errors.New("ambiguous transport fixture")
	})
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "during-sender", pager); err != nil {
		t.Fatal(err)
	}
	current := readPage(t, f, Str(original, "id"))
	if Str(current, "state") != "retry" || Str(current, "delivery_state") != "ambiguous" || Num(current, "attempts") != 1 {
		t.Fatal("retired callback falsely proved current send", current)
	}
	*now = now.Add(2 * time.Minute)
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "during-retry", pager); err != nil {
		t.Fatal(err)
	}
	if len(identities) != 2 || identities[0] != deliveryIdentity(approved) || identities[1] != identities[0] {
		t.Fatal("retry did not retain new gateway identity", identities)
	}
}

func TestPagingReconciliationRejectsStaleRawReviewAndCurrentCoverageChanges(t *testing.T) {
	for _, change := range []string{"source", "review", "expiry", "route", "acknowledged", "maintenance"} {
		t.Run(change, func(t *testing.T) {
			f, reviewer, now, original := reconciliationFixture(t)
			draft := proposeResend(t, f, original, "stale-draft")
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				switch change {
				case "source":
					draft["delivery_state"] = "failed"
					return tx.Put(context.Background(), "notifications", draft, Num(draft, "version"))
				case "review":
					deliveryPart(draft, "reconciliation_candidate")["gateway_review"] = "altered after review"
					return tx.Put(context.Background(), "notifications", draft, Num(draft, "version"))
				case "route":
					route, err := tx.Get(context.Background(), "notification_routes", Str(draft, "route_id"))
					if err != nil {
						return err
					}
					route["fallback_route"] = "changed.destination"
					return tx.Put(context.Background(), "notification_routes", route, Num(route, "version"))
				case "acknowledged":
					return tx.acknowledgeAlertPages(context.Background(), Str(draft, "alert_id"), reviewer, "Reviewer", "test")
				case "maintenance":
					alert, err := tx.Get(context.Background(), "alerts", Str(draft, "alert_id"))
					if err != nil {
						return err
					}
					window := NewObject(*now, Object{"asset_id": Str(alert, "asset_id"), "site": Str(alert, "site"), "state": "approved", "starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(time.Hour))})
					return tx.Put(context.Background(), "maintenance", window, 0)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if change == "expiry" {
				*now = now.Add(31 * time.Minute)
			}
			draft = readPage(t, f, Str(draft, "id"))
			restore := f.asUser(t, reviewer)
			defer restore()
			response := f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), "stale-approval")
			if response.Code != 412 || Str(readPage(t, f, Str(draft, "id")), "delivery_id") != "" {
				t.Fatal("stale/invalid source admitted resend", response.Code, response.Body.String())
			}
		})
	}
}

func TestPagingReconciliationApprovalIsAtomicAndConcurrent(t *testing.T) {
	f, reviewer, _, original := reconciliationFixture(t)
	draft := proposeResend(t, f, original, "atomic-draft")
	ctx := context.Background()
	f.store.mu.Lock()
	before := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	abort := errors.New("force rollback after approving delivery")
	err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "notifications", Str(draft, "id"))
		if err != nil {
			return err
		}
		if err = tx.applyPagingReconciliation(ctx, o, Principal{ID: reviewer, Name: "Independent lead"}, Membership{ID: CoreWorkspace, Role: "lead"}, "reconcile-approve", resendApproval(draft)); err != nil {
			return err
		}
		if err = tx.Put(ctx, "notifications", o, Num(o, "version")); err != nil {
			return err
		}
		if err = tx.Change(ctx, "notifications", Str(o, "id"), Str(o, "site")); err != nil {
			return err
		}
		return abort
	})
	if err != abort {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	after := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	if before != after {
		t.Fatal("failed approval retained state/audit/cursor changes")
	}
	restore := f.asUser(t, reviewer)
	defer restore()
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			response := f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), fmt.Sprint("concurrent-", i))
			codes <- response.Code
		}(i)
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[200] != 1 || counts[412] != 1 {
		t.Fatal("competing approvals created two delivery generations", counts)
	}
	current := readPage(t, f, Str(original, "id"))
	if Num(current, "delivery_revision") != 1 {
		t.Fatal(current)
	}
}

func TestPagingReconciliationFreezesFirstAttemptAndRechecksReplayAuthority(t *testing.T) {
	f, reviewer, _, original := reconciliationFixture(t)
	incoming := repairedDutyRecipient(t, f, original)
	draft := proposeResend(t, f, original, "frozen-draft")
	approved := approveResend(t, f, reviewer, draft, "frozen-approval")
	// Further repairs cannot silently replace the independently reviewed target
	// before its first network attempt.
	repairedDutyRecipient(t, f, approved)
	pager := &testPager{}
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "frozen-first", pager); err != nil && err != ErrNotFound {
		t.Fatal(err)
	}
	current := readPage(t, f, Str(original, "id"))
	if Num(current, "attempts") != 0 || Str(current, "routing_status") != "attempted_policy_unavailable" || Str(current, "recipient_id") != incoming {
		t.Fatal("unattempted reviewed delivery silently retargeted", current)
	}
	f.auth.mu.Lock()
	user := f.auth.Users[incoming]
	user.Active = false
	f.auth.Users[incoming] = user
	f.auth.mu.Unlock()
	restore := f.asUser(t, reviewer)
	response := f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), "frozen-approval")
	if response.Code != 404 {
		t.Fatal("cached approval bypassed recipient revocation", response.Code, response.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Role = "operator"
	f.auth.mu.Unlock()
	response = f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), "frozen-approval")
	if response.Code != 403 {
		t.Fatal("cached approval bypassed current role", response.Body.String())
	}
	restore()
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	response = f.keyed(pageReconciliationPath(original, "reconcile-propose"), Object{"reason": "Original delivery exhausted; reviewed gateway records", "gateway_review": "Local gateway commissioned for new delivery key and callback echo", "gateway_contract": reviewedGatewayContract}, Num(original, "version"), "frozen-draft")
	if response.Code != 404 {
		t.Fatal("cached proposal crossed current site", response.Body.String())
	}
}

func TestPagingReconciliationWithdrawalAndHeldEligibility(t *testing.T) {
	fInvalid, _, _, invalidOriginal := reconciliationFixture(t)
	for _, body := range []Object{
		{"reason": "Reviewed", "gateway_review": "Reviewed", "gateway_contract": "legacy-v1"},
		{"reason": "Reviewed\x00", "gateway_review": "Reviewed", "gateway_contract": reviewedGatewayContract},
		{"reason": "Reviewed", "gateway_review": "Reviewed\x00", "gateway_contract": reviewedGatewayContract},
		{"reason": strings.Repeat("r", 4001), "gateway_review": "Reviewed", "gateway_contract": reviewedGatewayContract},
	} {
		response := fInvalid.keyed(pageReconciliationPath(invalidOriginal, "reconcile-propose"), body, Num(invalidOriginal, "version"), "invalid-gateway-evidence")
		if response.Code != 400 || len(deliveryPart(readPage(t, fInvalid, Str(invalidOriginal, "id")), "reconciliation_candidate")) != 0 {
			t.Fatal("unsupported gateway or PostgreSQL-invalid narrative entered review", response.Code, response.Body.String())
		}
	}
	for _, condition := range []string{"live_lease", "dispatching_expired", "not_held", "unattempted", "earlier_stage", "recovered"} {
		t.Run(condition, func(t *testing.T) {
			f, _, now, original := reconciliationFixture(t)
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				switch condition {
				case "live_lease":
					original["owner"], original["lease_until"] = "worker", Stamp(now.Add(time.Minute))
				case "dispatching_expired":
					original["state"], original["owner"], original["lease_until"] = "dispatching", "worker", Stamp(now.Add(-time.Minute))
				case "not_held":
					original["state"] = "retry"
				case "unattempted":
					original["attempts"] = 0
				case "earlier_stage":
					original["stage"], original["channel"] = 1, "primary"
				case "recovered":
					alert, err := tx.Get(context.Background(), "alerts", Str(original, "alert_id"))
					if err != nil {
						return err
					}
					alert["state"] = "recovered"
					if err = tx.Put(context.Background(), "alerts", alert, Num(alert, "version")); err != nil {
						return err
					}
				}
				return tx.Put(context.Background(), "notifications", original, Num(original, "version"))
			}); err != nil {
				t.Fatal(err)
			}
			response := f.keyed(pageReconciliationPath(original, "reconcile-propose"), Object{"reason": "Reviewed", "gateway_review": "Reviewed", "gateway_contract": reviewedGatewayContract}, Num(original, "version"), "ineligible")
			if response.Code != 412 {
				t.Fatal("ineligible delivery admitted review", response.Code, response.Body.String())
			}
		})
	}
	f, _, _, original := reconciliationFixture(t)
	draft := proposeResend(t, f, original, "withdraw-draft")
	response := f.keyed(pageReconciliationPath(draft, "reconcile-withdraw"), Object{"reason": "Gateway qualification needs repair"}, Num(draft, "version"), "withdraw")
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	withdrawn := decodeObject(t, response)
	if len(deliveryPart(withdrawn, "reconciliation_candidate")) != 0 || Str(withdrawn, "state") != "dead_letter" || Num(withdrawn, "attempts") != 5 || deliveryIdentity(withdrawn) != Str(original, "id") {
		t.Fatal("withdrawing draft changed original delivery", withdrawn)
	}
}

func TestPagingReconciliationRetainsBoundedHistoryAndRejectsProofDrift(t *testing.T) {
	f, reviewer, _, original := reconciliationFixture(t)
	current := original
	for i := 0; i < maxDeliveryRevisions; i++ {
		current = approveResend(t, f, reviewer, proposeResend(t, f, current, fmt.Sprint("history-draft-", i)), fmt.Sprint("history-approval-", i))
		if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			current["state"], current["attempts"] = "dead_letter", 5
			return tx.Put(context.Background(), "notifications", current, Num(current, "version"))
		}); err != nil {
			t.Fatal(err)
		}
	}
	history, err := deliveryHistory(current)
	if err != nil || len(history) != maxDeliveryRevisions || Str(history[0], "delivery_id") != Str(original, "id") {
		t.Fatal("retired delivery history was truncated", err)
	}
	response := f.keyed(pageReconciliationPath(current, "reconcile-propose"), Object{"reason": "Reviewed", "gateway_review": "Reviewed", "gateway_contract": reviewedGatewayContract}, Num(current, "version"), "history-overflow")
	if response.Code != 400 {
		t.Fatal("overflow erased history or admitted partial proof", response.Body.String())
	}
	changed := Clone(current)
	deliveryPart(changed, "last_reconciliation")["gateway_review"] = "tampered"
	if reviewedDeliveryValid(changed) {
		t.Fatal("changed approved proof remained usable")
	}
	changed = Clone(current)
	rows, err := deliveryHistory(changed)
	if err != nil {
		t.Fatal(err)
	}
	deliveryPart(rows[0], "snapshot")["recipient_id"] = ID()
	changed["delivery_history"] = rows
	if reviewedDeliveryValid(changed) {
		t.Fatal("corrupted retired snapshot remained dispatchable")
	}
}

func TestPagingReconciliationCanReviewQueuedResendAfterCoverageExpires(t *testing.T) {
	f, reviewer, now, original := reconciliationFixture(t)
	queued := approveResend(t, f, reviewer, proposeResend(t, f, original, "queued-draft"), "queued-approval")
	repairedDutyRecipient(t, f, queued)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(context.Background(), "notifications", Str(queued, "id"))
		if err != nil {
			return err
		}
		if err = tx.configureNotice(context.Background(), o); err != nil {
			return err
		}
		return tx.Put(context.Background(), "notifications", o, Num(o, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	queued = readPage(t, f, Str(queued, "id"))
	if Num(queued, "attempts") != 0 || Str(queued, "routing_status") != "attempted_policy_unavailable" {
		t.Fatal(queued)
	}
	next := approveResend(t, f, reviewer, proposeResend(t, f, queued, "queued-repair-draft"), "queued-repair-approval")
	history, err := deliveryHistory(next)
	if err != nil || len(history) != 2 || Num(deliveryPart(history[1], "snapshot"), "attempts") != 0 || deliveryIdentity(next) == deliveryIdentity(queued) || Str(next, "ack_deadline_at") != Str(original, "ack_deadline_at") {
		t.Fatal("queued repair lost old delivery identity/evidence/deadline", next, err)
	}
	token := strings.Repeat("q", 32)
	t.Setenv("NOC_FALLBACK_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	body := pagingCallback{CallbackID: "never-attempted-retired-delivery", Workspace: CoreWorkspace, Notification: Str(original, "id"), Delivery: deliveryIdentity(queued), State: "delivered", StateVersion: 1, OccurredAt: *now}
	if response := f.callback(body, token, "fallback"); response.Code != 404 {
		t.Fatal("retired unattempted delivery accepted a callback", response.Body.String())
	}
}
