package platform

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"
)

func TestOperatorIncidentTemplateReviewAndApplication(t *testing.T) {
	f := newFixture(t)
	reviewer := f.coverage(t)
	root := "/api/v1/workspaces/" + CoreWorkspace
	response := f.do("POST", root+"/runbooks", Object{"record_type": "incident_template", "name": "Service interruption", "summary": "Investigate interruption", "content": "Confirm impact, preserve logs, verify restoration.", "priority": "P2", "site": "Tripoli DC"}, 0, true)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	preset := decodeObject(t, response)
	path := root + "/runbooks/" + Str(preset, "id") + "/template-approve"
	if r := f.do("POST", path, Object{"reason": "self review"}, Num(preset, "version"), true); r.Code < 400 {
		t.Fatal("self-review accepted")
	}
	body := Object{"template_id": Str(preset, "id"), "template_version": fmt.Sprint(Num(preset, "version"))}
	if r := f.do("POST", root+"/incidents", body, 0, true); r.Code < 400 {
		t.Fatal("draft applied")
	}
	restore := f.asUser(t, reviewer)
	r := f.do("POST", path, Object{"reason": "Reviewed response checklist"}, Num(preset, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	preset = decodeObject(t, r)
	if r := f.do("POST", root+"/incidents", body, 0, true); r.Code != 412 {
		t.Fatal("stale template version", r.Code, r.Body.String())
	}
	body["template_version"] = fmt.Sprint(Num(preset, "version"))
	r = f.keyed(root+"/incidents", body, 0, "template-incident")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	incident := decodeObject(t, r)
	if Str(incident, "state") != "open" || Str(incident, "owner_id") != f.user.ID || Str(incident, "description") != "Confirm impact, preserve logs, verify restoration." || incident["template_provenance"] == nil {
		t.Fatal(incident)
	}
	body["site"] = "Other site"
	if r := f.do("POST", root+"/incidents", body, 0, true); r.Code < 400 {
		t.Fatal("cross-site application")
	}
	delete(body, "site")
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Role = "viewer"
	f.auth.mu.Unlock()
	if r := f.keyed(root+"/incidents", body, 0, "template-incident"); r.Code < 400 {
		t.Fatal("cached application after reviewer revocation")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Role = "lead"
	f.auth.mu.Unlock()
	f.store.Clock = func() time.Time { return time.Now().Add(91 * 24 * time.Hour) }
	if r := f.do("POST", root+"/incidents", body, 0, true); r.Code < 400 {
		t.Fatal("expired review applied")
	}
	f.store.Clock = nil
	r = f.do("POST", root+"/runbooks/"+Str(preset, "id")+"/template-retire", Object{"reason": "Superseded"}, Num(preset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.do("POST", root+"/incidents", body, 0, true); r.Code < 400 {
		t.Fatal("retired template applied")
	}
	r = f.do("GET", root+"/incidents/"+Str(incident, "id"), nil, 0, true)
	if r.Code != 200 || decodeObject(t, r)["template_provenance"] == nil {
		t.Fatal("retirement lost incident provenance", r.Body.String())
	}
}

func TestOperatorQueueRefinementsAcrossPagesAndAuthority(t *testing.T) {
	f, now := queueFixture(t, 0)
	for i := 0; i < 9; i++ {
		queuePut(t, f, "incidents", queueObject(now, Object{"summary": "Scoped incident", "site": "Tripoli DC", "state": "open", "priority": "P2", "owner_id": f.user.ID, "owner": f.user.Name}))
	}
	queuePut(t, f, "incidents", queueObject(now, Object{"summary": "Hidden incident", "site": "Other", "state": "open", "priority": "P2", "owner_id": f.user.ID}))
	queuePut(t, f, "incidents", queueObject(now, Object{"summary": "Other priority", "site": "Tripoli DC", "state": "open", "priority": "P1", "owner_id": f.user.ID}))
	for _, order := range []string{"id", "priority", "owner", "updated"} {
		options := PageOptions{Limit: 4, Sort: order, Status: "open", Priority: "P2", OwnerID: f.user.ID, AllowedSites: []string{"Tripoli DC"}}
		total := 0
		for {
			page := queuePage(t, f, "incidents", options)
			total += len(page.Items)
			if page.NextCursor == "" {
				break
			}
			options.Cursor = page.NextCursor
		}
		if total != 9 {
			t.Fatal(order, total)
		}
	}
	options := PageOptions{Limit: 2, Sort: "priority", OwnerID: f.user.ID}
	page := queuePage(t, f, "incidents", options)
	options.Cursor = page.NextCursor
	options.Priority = "P1"
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { _, e := tx.Page(context.Background(), "incidents", options); return e }); err != ErrPageQuery {
		t.Fatal("cursor accepted changed filters", err)
	}
	root := "/api/v1/workspaces/" + CoreWorkspace
	for _, path := range []string{"/incidents?owner_id=me&priority=P2", "/incidents?owner_id=unassigned", "/alerts?group=logs"} {
		if r := f.do("GET", root+path, nil, 0, true); r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	for _, path := range []string{"/assets?priority=P2", "/incidents?priority=P0", "/alerts?group=unknown", "/alerts?rule_id=" + url.QueryEscape("';DROP")} {
		if r := f.do("GET", root+path, nil, 0, true); r.Code != 400 {
			t.Fatal(path, r.Code)
		}
	}
	for _, filter := range []string{"incident|open|P2|me", "incident||P1|unassigned", "alert||logs"} {
		view := "incidents"
		if filter[0] == 'a' {
			view = "alerts"
		}
		d := SharedViewDefinition{SchemaVersion: 1, View: view, Filter: filter, Sort: "priority", PanelWidth: 420, Density: "compact"}
		if err := d.validate(); err != nil {
			t.Fatal(filter, err)
		}
	}
}

func TestOperatorRuleHealthDistinguishesSilenceAndScope(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i, fields := range []Object{{"state": "enabled", "execution_state": "incomplete"}, {"state": "disabled"}, {"state": "enabled", "execution_state": "complete", "last_window_end": Stamp(now.Add(-time.Hour))}, {"state": "enabled", "execution_state": "complete", "last_window_end": Stamp(now), "coverage": Object{"state": "sufficient"}}} {
			fields["name"] = fmt.Sprintf("Rule %d", i)
			fields["site"] = "Tripoli DC"
			if err := tx.logPut(context.Background(), "rule", NewObject(tx.now, fields), 0); err != nil {
				return err
			}
		}
		return tx.logPut(context.Background(), "rule", NewObject(tx.now, Object{"name": "Hidden", "site": "Other", "state": "enabled"}), 0)
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/rule-health"
	r := f.do("GET", path, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	out := decodeObject(t, r)
	counts := out["counts"].(map[string]any)
	if counts["total"] != float64(4) || counts["enabled"] != float64(3) || counts["errors"] != float64(1) || counts["unknown_or_stale"] != float64(2) {
		t.Fatal(out)
	}
	if r := f.do("GET", path+"?site=Other", nil, 0, true); r.Code != 400 {
		t.Fatal(r.Code)
	}
	if r := f.do("GET", path, nil, 0, false); r.Code != 401 {
		t.Fatal(r.Code)
	}
}
