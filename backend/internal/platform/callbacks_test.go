package platform

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (f *fixture) callback(body pagingCallback, token, gateway string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/callbacks/"+gateway, bytes.NewReader(Marshal(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func TestPagingCallbacksAuthenticateDeduplicateAndPreserveHumanDeadline(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	p := &testPager{}
	token := strings.Repeat("c", 32)
	t.Setenv("NOC_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "callback-worker", p); err != nil {
		t.Fatal(err)
	}
	id := p.sent[0]
	body := pagingCallback{CallbackID: "gateway-event-1", Workspace: CoreWorkspace, Notification: id, State: "delivered", StateVersion: 2, OccurredAt: now}
	if response := f.callback(body, "incorrect-token", "primary"); response.Code != 401 {
		t.Fatal("invalid gateway authenticated")
	}
	first := f.callback(body, token, "primary")
	second := f.callback(body, token, "primary")
	if first.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal(first.Body.String(), second.Body.String())
	}
	changed := body
	changed.State = "failed"
	if response := f.callback(changed, token, "primary"); response.Code != 409 {
		t.Fatal("changed callback replay accepted", response.Body.String())
	}
	stale := body
	stale.CallbackID = "gateway-event-stale"
	stale.State = "failed"
	stale.StateVersion = 1
	if response := f.callback(stale, token, "primary"); response.Code != 200 || Str(decodeObject(t, response), "disposition") != "stale" {
		t.Fatal("older delivery status regressed", response.Body.String())
	}
	foreign := body
	foreign.CallbackID = "foreign"
	foreign.Workspace = LabWorkspace
	if response := f.callback(foreign, token, "primary"); response.Code != 403 {
		t.Fatal("gateway workspace binding failed")
	}
	var originalDeadline string
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(ctx, "notifications", id)
		if err != nil {
			return err
		}
		originalDeadline = Str(notice, "ack_deadline_at")
		if Str(notice, "ack_state") != "awaiting" {
			t.Fatal("delivery fabricated human acknowledgement")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Minute)
	// The gateway's earlier source timestamp cannot fabricate an on-time acknowledgement.
	ack := body
	ack.CallbackID = "gateway-human-ack"
	ack.State = "acknowledged"
	ack.StateVersion = 3
	ack.Recipient = BootstrapUser
	if response := f.callback(ack, token, "primary"); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(ctx, "notifications", id)
		if err != nil {
			return err
		}
		if Str(notice, "ack_state") != "acknowledged" || notice["ack_on_time"] != false || Str(notice, "ack_deadline_at") != originalDeadline {
			t.Fatal("late acknowledgement altered deadline")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestOverdueEscalationIsUniqueAndAlertAcknowledgementStopsFallback(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	p := &testPager{}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "escalation-primary", p); err != nil {
		t.Fatal(err)
	}
	rootID := p.sent[0]
	now = now.Add(6 * time.Minute)
	for i := 0; i < 3; i++ {
		if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
	}
	var alert Object
	var deadline string
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		root, err := tx.Get(ctx, "notifications", rootID)
		if err != nil {
			return err
		}
		deadline = Str(root, "ack_deadline_at")
		rows, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		count := 0
		for _, row := range rows {
			if Str(row, "root_id") == rootID && Num(row, "stage") == 1 {
				count++
				if Str(row, "ack_deadline_at") != deadline {
					t.Fatal("secondary reset deadline")
				}
			}
		}
		if count != 1 {
			t.Fatal("duplicate secondary intent", count)
		}
		alert, err = tx.Get(ctx, "alerts", Str(root, "alert_id"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/alerts/"+Str(alert, "id")+"/acknowledge", Object{}, Num(alert, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	now = now.Add(6 * time.Minute)
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if Str(row, "root_id") == rootID && Num(row, "stage") == 2 {
				t.Fatal("acknowledged fault escalated to fallback")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestCallbackRecipientMustMatchAttemptAndCurrentMembership(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	ctx := context.Background()
	p := &testPager{}
	token := strings.Repeat("d", 32)
	t.Setenv("NOC_PAGING_CALLBACK_TOKEN", token)
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "recipient-worker", p); err != nil {
		t.Fatal(err)
	}
	body := pagingCallback{CallbackID: "different-recipient", Workspace: CoreWorkspace, Notification: p.sent[0], Recipient: secondary, State: "acknowledged", StateVersion: 1, OccurredAt: time.Now()}
	if response := f.callback(body, token, "primary"); response.Code != 404 {
		t.Fatal("different recipient acknowledged page")
	}
	f.auth.mu.Lock()
	user := f.auth.Users[BootstrapUser]
	user.Active = false
	f.auth.Users[BootstrapUser] = user
	f.auth.mu.Unlock()
	body.Recipient = BootstrapUser
	body.CallbackID = "revoked-recipient"
	if response := f.callback(body, token, "primary"); response.Code != 404 {
		t.Fatal("revoked recipient acknowledged page")
	}
}
