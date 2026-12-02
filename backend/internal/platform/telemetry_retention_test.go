package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestVictoriaMetricsDeleteWorkspaceSeriesValidationAndRequest(t *testing.T) {
	var called atomic.Int32
	var gotMatch, gotMethod, gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Add(1)
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = r.ParseForm()
		gotMatch = r.Form.Get("match[]")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	vm, err := NewVictoriaMetrics(ts.URL, strings.Repeat("p", 24), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.DeleteWorkspaceSeries(context.Background(), `core"} or {workspace_id!="`); err == nil {
		t.Fatal("non-UUID workspace ID accepted by DeleteWorkspaceSeries")
	}
	if called.Load() != 0 {
		t.Fatal("invalid workspace ID hit remote VictoriaMetrics endpoint")
	}
	if err := vm.DeleteWorkspaceSeries(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if called.Load() != 1 || gotMethod != "POST" || gotPath != "/api/v1/admin/tsdb/delete_series" || gotMatch != `{workspace_id="`+CoreWorkspace+`"}` || !strings.HasPrefix(gotAuth, "Basic ") {
		t.Fatalf("unexpected VM delete request: method=%s path=%s match=%s", gotMethod, gotPath, gotMatch)
	}
}

func TestRetentionTelemetryPurgeEnforcesArchiveFloorHoldsAndStoreFailure(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	f.retentionPolicy(t, owner, now)

	var deleteCalls atomic.Int32
	var failDelete atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deleteCalls.Add(1)
		if failDelete.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()
	vm, err := NewVictoriaMetrics(ts.URL, strings.Repeat("s", 24), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	f.s.Telemetry = vm

	status := f.readRetention(t, "status")
	if Str(status, "telemetry_retention") != "hold_enforced_workspace_purge" {
		t.Fatalf("unexpected telemetry_retention status: %+v", status)
	}

	purgePath := "/api/v1/workspaces/" + CoreWorkspace + "/retention/telemetry-purge"
	body := Object{"confirm_workspace_id": CoreWorkspace, "reason": "Retention window expired"}

	// Active workspace must be refused before deleting telemetry.
	if r := f.do("POST", purgePath, body, 1, true); r.Code != 412 {
		t.Fatalf("active workspace telemetry purge returned %d: %s", r.Code, r.Body.String())
	}

	// Acknowledge all alerts while workspace is active, then suspend and archive with 1-day retention floor.
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		alerts, err := tx.All(context.Background(), "alerts")
		if err != nil {
			return err
		}
		for _, alert := range alerts {
			alert["acknowledged"] = true
			if err = tx.Put(context.Background(), "alerts", alert, Num(alert, "version")); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": "suspended", "reason": "Decommission"}, 1, ID())
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/lifecycle", Object{"state": "archived", "reason": "Archive for purge", "retention_days": "1"}, 2, ID())
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}

	// Unexpired retention_until floor must block purge.
	if r := f.do("POST", purgePath, body, 3, true); r.Code != 412 {
		t.Fatalf("unexpired floor allowed purge: %d", r.Code)
	}

	// Advance clock past retention floor, then place an active legal hold.
	now = now.Add(48 * time.Hour)
	hold := f.retentionCreate(t, "holds", Object{"target_kind": "workspace", "target_id": CoreWorkspace, "case_ref": "HOLD-1", "reason": "Preserve telemetry"})
	if r := f.do("POST", purgePath, body, 3, true); r.Code != 412 {
		t.Fatalf("active hold allowed telemetry purge: %d", r.Code)
	}
	if deleteCalls.Load() != 0 {
		t.Fatal("VictoriaMetrics delete called despite hold")
	}

	// Release hold via independent admin.
	hold = f.retentionAct(t, "holds", hold, "request-release")
	restore := f.asUser(t, owner)
	f.retentionAct(t, "holds", hold, "release")
	restore()

	// Store failure must fail closed and not write retention ledger/entry.
	failDelete.Store(true)
	if r := f.do("POST", purgePath, body, 3, true); r.Code != 503 {
		t.Fatalf("expected 503 on VM failure, got %d", r.Code)
	}
	failDelete.Store(false)

	// Authorized purge succeeds and records idempotent audit/entry.
	key := ID()
	res := f.keyed(purgePath, body, 3, key)
	if res.Code != 200 {
		t.Fatalf("expected 200 on telemetry purge, got %d: %s", res.Code, res.Body.String())
	}
	if deleteCalls.Load() != 2 {
		t.Fatalf("expected 2 VM calls (1 failed + 1 succeeded), got %d", deleteCalls.Load())
	}
	replay := f.keyed(purgePath, body, 3, key)
	if replay.Code != 200 || deleteCalls.Load() != 2 {
		t.Fatalf("idempotent replay re-executed VM deletion: code=%d calls=%d", replay.Code, deleteCalls.Load())
	}
	history := objectRows(f.readRetention(t, "history"), "items")
	foundPurge := false
	for _, entry := range history {
		if Str(entry, "action") == "telemetry.purged" {
			foundPurge = true
		}
	}
	if !foundPurge {
		t.Fatal("missing telemetry.purged retention entry")
	}
}
