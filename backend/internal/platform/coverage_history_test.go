package platform

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func historyItems(t *testing.T, page Object) []Object {
	t.Helper()
	var items []Object
	if err := json.Unmarshal(Marshal(page["items"]), &items); err != nil {
		t.Fatal(err)
	}
	return items
}
func (f *fixture) history(t *testing.T, query string) Object {
	t.Helper()
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+f.asset+"/coverage-history"+query, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func TestCoverageHistoryPreservesAdmissionProfileAndDispositions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := activated.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	first := observation(asset, "source:item:1", now, "observed")
	receipt, err := f.store.Observe(ctx, CoreWorkspace, f.connector, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt) != 3 {
		t.Fatal("ingress exposed history internals", receipt)
	}
	admission := now
	now = now.Add(time.Second)
	if retry, err := f.store.Observe(ctx, CoreWorkspace, f.connector, first); err != nil || Str(retry, "disposition") != "duplicate" {
		t.Fatal(retry, err)
	}
	for _, item := range []CheckObservation{observation(asset, "source:item:1", admission.Add(-time.Second), "error"), observation(asset, "unexpected", now, "disabled")} {
		if _, err := f.store.Observe(ctx, CoreWorkspace, f.connector, item); err != nil {
			t.Fatal(err)
		}
	}
	// A new independent profile does not rewrite the admission revision.
	f.approvedMonitoring(t, `[{"key":"source:item:2","max_age_seconds":600}]`)
	page := f.history(t, "")
	items := historyItems(t, page)
	if len(items) != 3 {
		t.Fatal("duplicate became a new historical sample", items)
	}
	seen := map[string]Object{}
	for _, item := range items {
		seen[Str(item, "receipt_id")] = item
	}
	accepted := seen[Str(receipt, "receipt_id")]
	if Str(accepted, "received_at") != Stamp(admission.Truncate(time.Microsecond)) || Str(accepted, "observed_at") != Stamp(admission) || Str(accepted, "sampled_at") != Stamp(admission) || Num(accepted, "profile_revision") != 1 || Num(accepted, "max_age_seconds") != 300 || accepted["expected_check"] != true || Str(accepted, "disposition") != "accepted" {
		t.Fatal("history changed original evidence", accepted)
	}
	states := map[string]bool{}
	for _, item := range items {
		states[Str(item, "disposition")] = true
	}
	if !states["accepted"] || !states["stale"] || !states["rejected"] {
		t.Fatal("dispositions omitted", states)
	}
	if strings.Contains(string(Marshal(page)), "coverage-private-reason-8181") {
		t.Fatal("profile narrative leaked")
	}
}

func TestCoverageHistoryPaginationTiesAndFractionalAdmission(t *testing.T) {
	f := newFixture(t)
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300},{"key":"source:item:2","max_age_seconds":300}]`)
	now := activated.Truncate(time.Second).Add(2 * time.Second)
	f.store.Clock = func() time.Time { return now }
	for i := 0; i < 7; i++ {
		if i == 2 {
			now = now.Add(time.Nanosecond)
		}
		if i == 5 {
			now = now.Add(100 * time.Millisecond)
		}
		key := "source:item:1"
		if i%2 == 1 {
			key = "source:item:2"
		}
		if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, observation(asset, key, now, "observed")); err != nil {
			t.Fatal(err)
		}
	}
	all := historyItems(t, f.history(t, ""))
	seen := map[string]bool{}
	cursor := ""
	position := 0
	for {
		page := f.history(t, "?limit=2&cursor="+cursor)
		items := historyItems(t, page)
		if len(items) > 2 {
			t.Fatal("unbounded page")
		}
		for _, item := range items {
			id := Str(item, "receipt_id")
			if seen[id] || position >= len(all) || id != Str(all[position], "receipt_id") {
				t.Fatal("unstable page ordering", items, all)
			}
			seen[id] = true
			position++
		}
		cursor = Str(page, "next_cursor")
		if cursor == "" {
			break
		}
	}
	if position != 7 {
		t.Fatal("history page skipped entries", position)
	}
	for i := 1; i < len(all); i++ {
		a, _ := time.Parse(time.RFC3339Nano, Str(all[i-1], "received_at"))
		b, _ := time.Parse(time.RFC3339Nano, Str(all[i], "received_at"))
		if b.After(a) {
			t.Fatal("fractional admission sorted lexically")
		}
	}
	filtered := historyItems(t, f.history(t, "?check_key=source:item:1"))
	if len(filtered) != 4 {
		t.Fatal("check filter ignored", filtered)
	}
	for _, item := range filtered {
		if Str(item, "check_key") != "source:item:1" {
			t.Fatal("foreign check leaked")
		}
	}
}

func TestCoverageHistoryCurrentAndRecordedScopeAndSafeProjection(t *testing.T) {
	f := newFixture(t)
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := activated.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, observation(asset, "source:item:1", now, "observed")); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, receipt := range tx.mem.ObservationReceipts {
			receipt["restricted_note"] = "history-secret-772"
			receipt["observation"].(map[string]interface{})["metric_value"] = "history-secret-773"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if body := string(Marshal(f.history(t, ""))); strings.Contains(body, "history-secret") || strings.Contains(body, "payload_hash") || strings.Contains(body, "source_asset_id") {
		t.Fatal("unsafe history projection", body)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Benghazi edge"}
	f.auth.mu.Unlock()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset + "/coverage-history"
	if r := f.do("GET", path, nil, 0, true); r.Code != 404 {
		t.Fatal("current device site scope bypassed", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if len(historyItems(t, f.history(t, ""))) != 1 {
		t.Fatal("valid current scope denied")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, receipt := range tx.mem.ObservationReceipts {
			receipt["site"] = "Benghazi edge"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(historyItems(t, f.history(t, ""))) != 0 {
		t.Fatal("old foreign-site admission leaked through current asset scope")
	}
	if r := f.do("GET", "/api/v1/workspaces/"+LabWorkspace+"/assets/"+f.asset+"/coverage-history", nil, 0, true); r.Code != 404 && r.Code != 403 {
		t.Fatal("workspace history scope bypassed", r.Code)
	}
}

func TestCoverageHistoryExcludesUnattributedAndRejectsForeignCursors(t *testing.T) {
	f := newFixture(t)
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := activated.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	accepted, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, observation(asset, "source:item:1", now, "observed"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for identity, receipt := range tx.mem.ObservationReceipts {
			legacy := Clone(receipt)
			delete(legacy, "asset_id")
			legacy["receipt_id"] = ID()
			tx.mem.ObservationReceipts[identity+":legacy"] = legacy
			break
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(historyItems(t, f.history(t, ""))) != 1 {
		t.Fatal("legacy receipt retroactively attributed")
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset + "/coverage-history"
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=no", "?cursor=bad", "?cursor=" + ID(), "?check_key=bad%20key", "?check_key=source:item:other&cursor=" + Str(accepted, "receipt_id")} {
		if r := f.do("GET", path+query, nil, 0, true); r.Code != 400 {
			t.Fatal("invalid/foreign cursor accepted", query, r.Code, r.Body.String())
		}
	}
	if len(historyItems(t, f.history(t, "?cursor="+Str(accepted, "receipt_id")))) != 0 {
		t.Fatal("final anchor did not end history")
	}
}
