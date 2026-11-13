package platform

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSuspendedIngressReturnsRetryAndResumesWithOriginalIdentity(t *testing.T) {
	f := newFixture(t)
	token := Token()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	event := f.event("suspended-ingress", "firing", 1)
	post := func(path string, body Object) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+path, bytes.NewReader(Marshal(body)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	workspace := f.transitionWorkspace(t, "suspended", 1)
	response := post("/events", Object{"events": []Event{event}})
	if response.Code != 202 || !strings.Contains(response.Body.String(), `"disposition":"retry"`) || !strings.Contains(response.Body.String(), "workspace_paused") {
		t.Fatal("valid paused event was permanently rejected", response.Code, response.Body.String())
	}
	if response = post("/heartbeat", Object{"source_time": Stamp(time.Now())}); response.Code != 503 {
		t.Fatal("paused heartbeat altered operational state", response.Code, response.Body.String())
	}
	if response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/stream", nil, 0, true); response.Code != 409 {
		t.Fatal("suspended workspace opened a live stream", response.Code)
	}
	f.transitionWorkspace(t, "active", Num(workspace, "version"))
	response = post("/events", Object{"events": []Event{event}})
	if response.Code != 202 || !strings.Contains(response.Body.String(), `"disposition":"accepted"`) {
		t.Fatal("retained event identity not accepted on resume", response.Body.String())
	}
	response = post("/events", Object{"events": []Event{event}})
	if response.Code != 202 || !strings.Contains(response.Body.String(), `"disposition":"duplicate"`) {
		t.Fatal("resumed ingress lost idempotency", response.Body.String())
	}
}

func (f *fixture) transitionWorkspace(t *testing.T, state string, version int64) Object {
	t.Helper()
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": state, "reason": "Reviewed operational transition", "retention_days": "730"}, version, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func TestWorkspaceSuspensionStopsIngressClaimsAndFencesOutstandingJobs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	receipt, err := f.store.Accept(ctx, CoreWorkspace, f.connector, f.event("paused-job", "firing", 1))
	if err != nil {
		t.Fatal(err)
	}
	old, err := f.store.Claim(ctx, CoreWorkspace, "pre-suspend", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	workspace := f.transitionWorkspace(t, "suspended", 1)
	if Str(workspace, "state") != "suspended" {
		t.Fatal("state not committed")
	}
	if _, err = f.store.Accept(ctx, CoreWorkspace, f.connector, f.event("after-suspend", "firing", 1)); err != ErrWorkspaceInactive {
		t.Fatal("suspended ingress accepted", err)
	}
	if _, err = f.store.Claim(ctx, CoreWorkspace, "paused", time.Minute); err != ErrWorkspaceInactive {
		t.Fatal("suspended job claimed", err)
	}
	if err = f.store.Process(ctx, old); err != ErrWorkspaceInactive {
		t.Fatal("old worker committed while suspended", err)
	}
	queued, err := f.store.ReadyWorkspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range queued {
		if id == CoreWorkspace {
			t.Fatal("paused backlog remained scheduled")
		}
	}
	workspace = f.transitionWorkspace(t, "active", Num(workspace, "version"))
	if err = f.store.Process(ctx, old); err != ErrConflict {
		t.Fatal("pre-suspension lease revived", err)
	}
	current, err := f.store.Claim(ctx, CoreWorkspace, "resumed", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if current.ReceiptID != receipt.ID {
		t.Fatal("accepted receipt lost across suspension")
	}
	if err = f.store.Process(ctx, current); err != nil {
		t.Fatal(err)
	}
}
func TestWorkspaceLifecyclePermissionsArchiveGatesAndRetainedRecords(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	secondary := f.coverage(t)
	restore := f.asUser(t, secondary)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": "suspended", "reason": "Lead request"}, 1, true)
	restore()
	if response.Code != 403 {
		t.Fatal("lead acquired whole-workspace lifecycle power")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[secondary][0].Role = "operator"
	f.auth.mu.Unlock()
	workspace := f.transitionWorkspace(t, "suspended", 1)
	restore = f.asUser(t, secondary)
	response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snapshot", nil, 0, true)
	restore()
	if response.Code != 404 {
		t.Fatal("ordinary operator read suspended records", response.Body.String())
	}
	if response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snapshot", nil, 0, true); response.Code != 200 {
		t.Fatal("administrator cannot inspect retained evidence", response.Body.String())
	}
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": "archived", "reason": "Pending gates"}, Num(workspace, "version"), true)
	if response.Code != 412 {
		t.Fatal("unacknowledged firing faults archived", response.Body.String())
	}
	workspace = f.transitionWorkspace(t, "active", Num(workspace, "version"))
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		alerts, err := tx.All(ctx, "alerts")
		if err != nil {
			return err
		}
		for _, alert := range alerts {
			alert["acknowledged"] = true
			if err = tx.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	workspace = f.transitionWorkspace(t, "suspended", Num(workspace, "version"))
	workspace = f.transitionWorkspace(t, "archived", Num(workspace, "version"))
	if Str(workspace, "retention_until") == "" {
		t.Fatal("archival has no retention floor")
	}
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/services", Object{"name": "Archived write", "owner": "operator"}, 0, true)
	if response.Code != 404 {
		t.Fatal("archived operational mutation permitted", response.Body.String())
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		if tx.mustCount(ctx, "assets") == 0 || tx.mustCount(ctx, "alerts") == 0 {
			t.Fatal("archival deleted operational evidence")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": "active", "reason": "Unreviewed reactivation"}, Num(workspace, "version"), true)
	if response.Code != 412 {
		t.Fatal("archive reactivated")
	}
}
func TestWorkspaceTransitionIdempotencyAndTransactionGuard(t *testing.T) {
	f := newFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/lifecycle"
	body := Object{"state": "suspended", "reason": "Idempotent pause"}
	first := f.keyed(path, body, 1, "pause-once")
	second := f.keyed(path, body, 1, "pause-once")
	if first.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal("lifecycle retry repeated or changed evidence", first.Body.String(), second.Body.String())
	}
	ctx := context.WithValue(context.Background(), workspaceAccessKey{}, workspaceAccess{Membership: Membership{ID: CoreWorkspace, Role: "operator"}, ReadOnly: true})
	err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { t.Fatal("stale request entered suspended records"); return nil })
	if err != ErrWorkspaceInactive {
		t.Fatal("transaction guard did not recheck actual lifecycle", err)
	}
}

func TestWorkspacePausePreservesPagingEvidenceAndOriginalDeadlines(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	var notice Object
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "notifications")
		if err != nil {
			return err
		}
		notice = rows[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	workspace := f.transitionWorkspace(t, "suspended", 1)
	pager := &testPager{}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "paused-pager", pager); err != ErrWorkspaceInactive || len(pager.sent) != 0 {
		t.Fatal("suspended workspace sent a page", err)
	}
	f.transitionWorkspace(t, "active", Num(workspace, "version"))
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		resumed, err := tx.Get(ctx, "notifications", Str(notice, "id"))
		if err != nil {
			return err
		}
		if Str(resumed, "ack_deadline_at") != Str(notice, "ack_deadline_at") || resumed["workspace_pause"] == true || Str(resumed, "state") != "pending" {
			t.Fatal("resume revived a pause marker or reset the original deadline", resumed)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "resumed-pager", pager); err != nil {
		t.Fatal(err)
	}
	f.transitionWorkspace(t, "suspended", 3)
	token := strings.Repeat("w", 32)
	t.Setenv("NOC_PAGING_CALLBACK_TOKEN", token)
	body := pagingCallback{CallbackID: "late-delivery-paused", Workspace: CoreWorkspace, Notification: pager.sent[0], State: "delivered", StateVersion: 1, OccurredAt: time.Now()}
	if response := f.callback(body, token, "primary"); response.Code != 200 {
		t.Fatal("suspension lost in-flight delivery evidence", response.Body.String())
	}
	body.CallbackID, body.State, body.StateVersion, body.Recipient = "paused-human-ack", "acknowledged", 2, BootstrapUser
	if response := f.callback(body, token, "primary"); response.Code != 503 {
		t.Fatal("paused human callback mutated response state", response.Code, response.Body.String())
	}
}
