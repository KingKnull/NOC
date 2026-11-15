package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func testDashboardDefinition() SharedViewDefinition {
	return SharedViewDefinition{SchemaVersion: 2, View: "dashboards", Search: "", Filter: "all", Sort: "priority", PanelWidth: 420, Density: "comfortable", Dashboard: &DashboardLayout{RefreshSeconds: 30, Widgets: []DashboardWidget{
		{ID: "inventory", Kind: "record_count", CapabilityVersion: 1, Source: "assets", Title: "Registered assets", Width: 1},
		{ID: "faults", Kind: "attention_list", CapabilityVersion: 1, Source: "priority_alerts", Title: "Active faults", Width: 2},
	}}}
}
func dashboardBody(name, site string, d SharedViewDefinition) Object {
	return Object{"name": name, "site": site, "definition_json": string(Marshal(d)), "reason": "Disposable dashboard acceptance"}
}
func TestDashboardDefinitionRejectsUnsupportedOrUnboundedInput(t *testing.T) {
	valid := string(Marshal(testDashboardDefinition()))
	if _, err := parseSharedViewDefinition([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		strings.Replace(valid, `"refresh_seconds":30`, `"refresh_seconds":1`, 1),
		strings.Replace(valid, `"width":1`, `"width":3`, 1),
		strings.Replace(valid, `"source":"assets"`, `"source":"users;drop table assets"`, 1),
		strings.Replace(valid, `"capability_version":1`, `"capability_version":2`, 1),
		strings.Replace(valid, `"kind":"record_count"`, `"kind":"remote_embed"`, 1),
		strings.Replace(valid, `"id":"faults"`, `"id":"inventory"`, 1),
		strings.Replace(valid, `"title":"Active faults"`, `"title":""`, 1),
		strings.Replace(valid, `"refresh_seconds":30`, `"refresh_seconds":30,"refresh_seconds":60`, 1),
		strings.Replace(valid, `"dashboard":{`, `"dashboard":{"sql":"select * from users",`, 1),
		strings.Replace(valid, `"schema_version":2`, `"schema_version":1`, 1),
	}
	for i, raw := range cases {
		if _, err := parseSharedViewDefinition([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid definition %d", i)
		}
	}
	d := testDashboardDefinition()
	d.Dashboard.Widgets = []DashboardWidget{}
	if d.validate() == nil {
		t.Fatal("accepted empty widgets")
	}
	for i := 0; i < 13; i++ {
		d.Dashboard.Widgets = append(d.Dashboard.Widgets, DashboardWidget{ID: fmt.Sprintf("widget-%d", i), Kind: "record_count", CapabilityVersion: 1, Source: "assets", Title: "Inventory", Width: 1})
	}
	if d.validate() == nil {
		t.Fatal("accepted widget budget overflow")
	}
	d = testDashboardDefinition()
	d.Dashboard.Widgets[0].Title = strings.Repeat("م", 81)
	if d.validate() == nil {
		t.Fatal("accepted oversized Unicode title")
	}
}
func TestDashboardsScopeBoundsRevisionAndQueueCompatibility(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	base := "/api/v1/workspaces/" + CoreWorkspace
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, table := range []string{"assets", "alerts"} {
			tx.mem.Rows[CoreWorkspace][table] = map[string]Object{}
		}
		for i := 0; i < 230; i++ {
			site := "Tripoli DC"
			if i == 229 {
				site = "Benghazi"
			}
			for _, table := range []string{"assets", "alerts"} {
				row := NewObject(time.Now(), Object{"name": "Asset", "summary": "Fault", "site": site, "state": "firing", "severity": "critical", "evidence": Object{"secret": "must-not-leak"}})
				if err := tx.Put(ctx, table, row, 0); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	response := f.do("POST", base+"/dashboards", dashboardBody("Tripoli response", "Tripoli DC", testDashboardDefinition()), 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	row := decodeObject(t, response)
	id := Str(row, "id")
	data := f.do("GET", base+"/dashboards/"+id+"/data", nil, 1, true)
	if data.Code != 200 {
		t.Fatal(data.Code, data.Body.String())
	}
	projection := decodeObject(t, data)
	widgets := projection["widgets"].([]any)
	if Num(widgets[0].(map[string]any), "total") != 229 || Num(widgets[1].(map[string]any), "total") != 229 || len(widgets[1].(map[string]any)["items"].([]any)) != 8 || strings.Contains(data.Body.String(), "must-not-leak") {
		t.Fatal("unbounded or incorrectly scoped widgets", data.Body.String())
	}
	if queue := f.do("GET", base+"/shared-views?state=all", nil, 0, true); strings.Contains(queue.Body.String(), id) {
		t.Fatal("dashboard escaped to legacy queue route")
	}
	for _, path := range []string{base + "/shared-views/" + id, base + "/shared-views/" + id + "/history"} {
		if w := f.do("GET", path, nil, 0, true); w.Code != 404 {
			t.Fatal("cross-kind read", w.Code)
		}
	}
	if w := f.do("POST", base+"/shared-views", dashboardBody("Bad queue", "", testDashboardDefinition()), 0, true); w.Code != 400 {
		t.Fatal("accepted dashboard on queue route", w.Code)
	}
	if w := f.do("GET", base+"/dashboards/"+id+"/data?site=Benghazi", nil, 1, true); w.Code != 400 {
		t.Fatal("accepted arbitrary query")
	}
	if w := f.do("GET", base+"/dashboards/"+id+"/data", nil, 0, true); w.Code != 428 {
		t.Fatal("missing version accepted")
	}
	if w := f.do("GET", base+"/dashboards/"+id+"/data", nil, 2, true); w.Code != 412 {
		t.Fatal("wrong revision accepted", w.Code)
	}
	if w := f.do("GET", base+"/dashboard-widgets", nil, 0, false); w.Code != 401 {
		t.Fatal("unauthenticated registry")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	for _, path := range []string{base + "/dashboards/" + id, base + "/dashboards/" + id + "/data", base + "/dashboards/" + id + "/history"} {
		if w := f.do("GET", path, nil, 1, true); w.Code != 404 {
			t.Fatal("revoked site read", w.Code, path)
		}
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.Memberships[f.user.ID][0].Role = "auditor"
	f.auth.mu.Unlock()
	if w := f.do("PATCH", base+"/dashboards/"+id, dashboardBody("Unauthorized edit", "Tripoli DC", testDashboardDefinition()), 1, true); w.Code != 403 {
		t.Fatal("auditor mutation", w.Code)
	}
	if w := f.do("GET", base+"/dashboards/"+id+"/data", nil, 1, true); w.Code != 200 {
		t.Fatal("auditor cannot read", w.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "admin"
	f.auth.Memberships[f.user.ID][0].Sites = nil
	f.auth.mu.Unlock()
	retired := f.do("POST", base+"/dashboards/"+id+"/retire", Object{"reason": "Retained retirement"}, 1, true)
	if retired.Code != 200 {
		t.Fatal(retired.Code, retired.Body.String())
	}
	if w := f.do("GET", base+"/dashboards/"+id+"/data", nil, 2, true); w.Code != 404 {
		t.Fatal("retired operational read")
	}
	restored := f.do("POST", base+"/dashboards/"+id+"/restore", Object{"reason": "Reviewed restore"}, 2, true)
	if restored.Code != 200 {
		t.Fatal(restored.Code, restored.Body.String())
	}
	history := f.do("GET", base+"/dashboards/"+id+"/history", nil, 0, true)
	if len(decodeObject(t, history)["items"].([]any)) != 3 {
		t.Fatal("missing retained revisions")
	}
	f.auth.mu.Lock()
	u := f.auth.Users[f.user.ID]
	u.Active = false
	f.auth.Users[f.user.ID] = u
	f.auth.mu.Unlock()
	if w := f.do("GET", base+"/dashboards/"+id+"/data", nil, 3, true); w.Code != 401 {
		t.Fatal("disabled user read", w.Code)
	}
}
func TestDashboardConcurrentEditsCommitOneRevision(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/dashboards"
	row := decodeObject(t, f.do("POST", base, dashboardBody("Response", "", testDashboardDefinition()), 0, true))
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			codes <- f.do("PATCH", base+"/"+Str(row, "id"), dashboardBody("Response", "", testDashboardDefinition()), 1, true).Code
		})
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for c := range codes {
		counts[c]++
	}
	if counts[200] != 1 || counts[412] != 1 {
		t.Fatal(counts)
	}
	w := f.do("GET", base+"/"+Str(row, "id")+"/history", nil, 0, true)
	if len(decodeObject(t, w)["items"].([]any)) != 2 {
		t.Fatal("concurrent history mismatch")
	}
}
func TestDashboardReadRejectsAuthorityChangeDuringTransaction(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/dashboards"
	row := decodeObject(t, f.do("POST", base, dashboardBody("Response", "", testDashboardDefinition()), 0, true))
	// Session scope and transaction membership are separate authority reads.
	p := f.user
	req := httptest.NewRequest("GET", base+"/"+Str(row, "id"), nil)
	req.SetPathValue("dashboard_definition", "true")
	if !sharedViewMatchesRoute(req, row) {
		t.Fatal("definition type mismatch")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[p.ID] = nil
	f.auth.mu.Unlock()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { _, err := tx.sharedViewMembership(context.Background(), p, false); return err }); err == nil {
		t.Fatal("transaction trusted stale membership")
	}
	if _, err := json.Marshal(row); err != nil {
		t.Fatal(err)
	}
}
