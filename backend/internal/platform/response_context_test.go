package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func responseAlert(t *testing.T, f *fixture) Object {
	t.Helper()
	var row Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row = NewObject(tx.now, Object{"summary": "Response-loop fault", "site": "Tripoli DC", "severity": "critical", "state": "firing", "acknowledged": false, "owner": ""})
		return tx.Put(context.Background(), "alerts", row, 0)
	}); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestResponseAssignmentSeparatesOwnershipAcknowledgementAndPaging(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	alert := responseAlert(t, f)
	var page Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		page = notificationIntent(tx.now, alert)
		return tx.Put(context.Background(), "notifications", page, 0)
	}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id")
	body := Object{"owner_id": secondary, "reason": "Shift lead assigns the circuit investigation"}
	r := f.keyed(path+"/assign-owner", body, Num(alert, "version"), "owner-first")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	assigned := decodeObject(t, r)
	if assigned["acknowledged"] == true || Str(assigned, "owner_id") != secondary {
		t.Fatal("assignment fabricated engagement", assigned)
	}
	if stored := readPage(t, f, Str(page, "id")); Str(stored, "ack_state") == "acknowledged" || Str(stored, "ack_deadline_at") != Str(page, "ack_deadline_at") {
		t.Fatal("assignment changed page group", stored)
	}
	if replay := f.keyed(path+"/assign-owner", body, Num(alert, "version"), "owner-first"); replay.Code != 200 || Num(decodeObject(t, replay), "version") != Num(assigned, "version") {
		t.Fatal("assignment retry duplicated change", replay.Code)
	}
	ack := f.do("POST", path+"/acknowledge", Object{}, Num(assigned, "version"), true)
	if ack.Code != 200 {
		t.Fatal(ack.Code, ack.Body.String())
	}
	engaged := decodeObject(t, ack)
	if Str(engaged, "owner_id") != secondary || Str(engaged, "acknowledged_by") != f.user.ID {
		t.Fatal("acknowledger replaced independently assigned eligible owner", engaged)
	}
	if !strings.Contains(string(Marshal(engaged["timeline"])), "Shift lead assigns") {
		t.Fatal("assignment provenance absent")
	}
	if stored := readPage(t, f, Str(page, "id")); Str(stored, "ack_state") != "acknowledged" || Str(stored, "ack_deadline_at") != Str(page, "ack_deadline_at") {
		t.Fatal("acknowledgement broke original deadline", stored)
	}
}

func TestResponseAssignmentCurrentOwnerScopeAndRevokedRetry(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	alert := responseAlert(t, f)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id") + "/assign-owner"
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.mu.Unlock()
	if r := f.do("POST", path, Object{"owner_id": secondary, "reason": "Unauthorized assignment of another responder"}, Num(alert, "version"), true); r.Code != 404 {
		t.Fatal("ordinary operator assigned an unowned record to someone else", r.Code)
	}
	r := f.do("POST", path, Object{"owner_id": f.user.ID, "reason": "Accept the unowned investigation"}, Num(alert, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	claimed := decodeObject(t, r)
	body := Object{"owner_id": secondary, "reason": "Transfer my response to the incoming shift"}
	r = f.keyed(path, body, Num(claimed, "version"), "transfer-owner")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if retry := f.keyed(path, body, Num(claimed, "version"), "transfer-owner"); retry.Code != 200 {
		t.Fatal("successful operator handoff could not be retried", retry.Code, retry.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Users[secondary] = User{ID: secondary, Name: "Secondary Operator", Active: false}
	f.auth.mu.Unlock()
	if r = f.keyed(path, body, Num(claimed, "version"), "transfer-owner"); r.Code != 404 {
		t.Fatal("cached assignment bypassed revoked recipient", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "admin"
	f.auth.Memberships[secondary][0].Sites = []string{"Benghazi"}
	f.auth.Users[secondary] = User{ID: secondary, Name: "Secondary Operator", Active: true}
	f.auth.mu.Unlock()
	current := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/alerts/"+Str(alert, "id"), nil, 0, true))
	if r = f.do("POST", path, body, Num(current, "version"), true); r.Code != 404 {
		t.Fatal("cross-site target accepted", r.Code)
	}
}

func TestResponseContextScopesCountsRelationshipsMetadataAndOwner(t *testing.T) {
	f := newFixture(t)
	alert := responseAlert(t, f)
	ctx := context.Background()
	var incident, restricted Object
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 230; i++ {
			page := NewObject(tx.now.Add(time.Duration(i)*time.Second), Object{"alert_id": Str(alert, "id"), "site": "Tripoli DC", "state": "retry", "stage": 0, "attempts": 3, "ack_state": "awaiting", "last_error": "private-transport-marker", "credential": "private-transport-marker"})
			if err := tx.Put(ctx, "notifications", page, 0); err != nil {
				return err
			}
		}
		hidden := NewObject(tx.now, Object{"alert_id": Str(alert, "id"), "site": "Benghazi", "state": "dead_letter"})
		if err := tx.Put(ctx, "notifications", hidden, 0); err != nil {
			return err
		}
		incident = NewObject(tx.now, Object{"summary": "Linked ongoing response", "site": "Tripoli DC", "state": "investigating", "owner_id": BootstrapUser, "owner": "Local Operator", "timeline": []any{Object{"audience": "restricted", "body": "private-transport-marker"}}})
		restricted = NewObject(tx.now, Object{"summary": "Restricted relationship", "site": "Tripoli DC", "state": "open"})
		for _, row := range []Object{incident, restricted} {
			if err := tx.Put(ctx, "incidents", row, 0); err != nil {
				return err
			}
		}
		for _, input := range []struct {
			row      Object
			audience string
		}{{incident, "operational"}, {restricted, "restricted"}} {
			link := NewObject(tx.now, Object{"incident_id": Str(input.row, "id"), "target_id": Str(alert, "id"), "link_kind": "alert", "state": "active", "audience": input.audience, "site": "Tripoli DC", "reason": "private-transport-marker"})
			if err := tx.putRetained(ctx, "incident_links", link, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id") + "/response"
	r := f.do("GET", path, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	out := decodeObject(t, r)
	groups := out["groups"].(map[string]any)
	paging := groups["paging"].(map[string]any)
	if Num(Object(paging), "total") != 230 || len(paging["items"].([]any)) != 20 || paging["more_available"] != true {
		t.Fatal("snapshot-limited paging context", paging)
	}
	if Num(Object(groups["incidents"].(map[string]any)), "total") != 1 {
		t.Fatal("restricted relationship leaked", groups)
	}
	if strings.Contains(r.Body.String(), "private-transport-marker") {
		t.Fatal("narrative/transport body leaked", r.Body.String())
	}
	if out["can_claim_self"] != true || out["can_assign"] != false || Str(Object(out["owner"].(map[string]any)), "status") != "missing" {
		t.Fatal("unowned authority incorrect", out)
	}
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/incidents/"+Str(incident, "id")+"/response", nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), Str(alert, "id")) {
		t.Fatal("reverse grouped signal absent", r.Code, r.Body.String())
	}
	incidentGroups := deliveryPart(decodeObject(t, r), "groups")
	if Num(deliveryPart(incidentGroups, "paging"), "total") != 230 {
		t.Fatal("incident paging totals stopped at displayed alert/notification limits", r.Body.String())
	}
	for _, query := range []string{"?limit=500", "?q=secret"} {
		if f.do("GET", path+query, nil, 0, true).Code != 400 {
			t.Fatal("arbitrary context query accepted")
		}
	}
}

func TestResponseIncidentAssignmentTerminalVersionAndValidation(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/incidents", Object{"summary": "Incident owner transfer", "priority": "P1", "site": "Tripoli DC"}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	row := decodeObject(t, r)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(row, "id") + "/assign-owner"
	for _, body := range []Object{{"owner_id": secondary}, {"owner_id": secondary, "reason": "", "acknowledged": "true"}, {"owner_id": secondary, "reason": strings.Repeat("a", 4001)}} {
		if f.do("POST", path, body, Num(row, "version"), true).Code != 400 {
			t.Fatal("invalid ownership body accepted")
		}
	}
	body := Object{"owner_id": secondary, "reason": strings.Repeat("ش", 2500)}
	r = f.do("POST", path, body, Num(row, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if f.do("POST", path, body, Num(row, "version"), true).Code != 412 {
		t.Fatal("stale owner transfer accepted")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "incidents", Str(row, "id"))
		if err != nil {
			return err
		}
		current["state"] = "closed"
		return tx.Put(context.Background(), "incidents", current, Num(current, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if f.do("POST", path, body, Num(row, "version")+2, true).Code != 412 {
		t.Fatal("historical owner rewritten")
	}
}

// Execute exact production projections against PostgreSQL's native link columns.
// This verifies SQL binding/types/privacy logic, not live driver/RLS concurrency.
func TestResponseContextProductionSQLStandalone(t *testing.T) {
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	if _, err := os.Stat(filepath.Join(bin, "postgres")); err != nil || os.Geteuid() == 0 {
		t.Skip("PostgreSQL 17 standalone binaries and non-root user required")
	}
	data := filepath.Join(t.TempDir(), "data")
	if output, err := exec.Command(filepath.Join(bin, "initdb"), "-D", data, "--no-locale", "--encoding=UTF8", "--auth=reject").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	alertID, incidentID := "79000000-0000-4000-8000-000000000001", "79000000-0000-4000-8000-000000000002"
	var sql strings.Builder
	for _, table := range []string{"alerts", "incidents", "notifications"} {
		fmt.Fprintf(&sql, "CREATE TABLE %s(workspace_id uuid,id uuid,data jsonb,version bigint);\n", table)
	}
	sql.WriteString("CREATE TABLE incident_links(workspace_id uuid,incident_id uuid,alert_id uuid,data jsonb);\n")
	fmt.Fprintf(&sql, "INSERT INTO notifications VALUES('%s','79000000-0000-4000-8000-000000000003','{\"site\":\"Tripoli DC\",\"alert_id\":\"%s\"}',1);\n", CoreWorkspace, alertID)
	fmt.Fprintf(&sql, "INSERT INTO alerts VALUES('%s','%s','{\"site\":\"Tripoli DC\",\"state\":\"firing\"}',1);\n", CoreWorkspace, alertID)
	fmt.Fprintf(&sql, "INSERT INTO incidents VALUES('%s','%s','{\"site\":\"Tripoli DC\",\"state\":\"open\"}',1);\n", CoreWorkspace, incidentID)
	fmt.Fprintf(&sql, "INSERT INTO incident_links VALUES('%s','%s','%s','{\"site\":\"Tripoli DC\",\"link_kind\":\"alert\",\"state\":\"active\",\"audience\":\"restricted\"}');\n", CoreWorkspace, incidentID, alertID)
	queries := []struct {
		kind, predicate, id string
		restricted          bool
		expected            int
	}{{"notifications", "r.data->>'alert_id'=$4", alertID, false, 1}, {"notifications", incidentPagingPredicate(), incidentID, false, 0}, {"notifications", incidentPagingPredicate(), incidentID, true, 1}, {"incidents", "r.data->>'alert_id'=$4 OR " + responseLinkPredicate("r.id::text", "$4"), alertID, false, 0}, {"incidents", "r.data->>'alert_id'=$4 OR " + responseLinkPredicate("r.id::text", "$4"), alertID, true, 1}, {"alerts", responseLinkPredicate("$4", "r.id::text"), incidentID, true, 1}}
	for _, entry := range queries {
		query := responseQuery(entry.kind, entry.predicate)
		for key, value := range map[string]string{"$1": "'" + CoreWorkspace + "'::uuid", "$2": "ARRAY['Tripoli DC']::text[]", "$3": "20", "$4": "'" + entry.id + "'::text", "$5": fmt.Sprint(entry.restricted)} {
			query = strings.ReplaceAll(query, key, value)
		}
		fmt.Fprintf(&sql, "DO $check$ DECLARE amount integer; BEGIN SELECT count(*) INTO amount FROM (%s) q; IF amount <> %d THEN RAISE EXCEPTION 'response projection mismatch';END IF;END $check$;\n", query, entry.expected)
	}
	command := exec.Command(filepath.Join(bin, "postgres"), "--single", "-j", "-D", data, "postgres")
	command.Stdin = strings.NewReader(sql.String() + "\n\n")
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "ERROR:") || strings.Contains(string(output), "FATAL:") {
		t.Fatal(err, string(output))
	}
}
