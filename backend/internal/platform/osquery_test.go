package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"noc.local/platform/internal/osquery"
)

func osqueryPackBody() osquery.PackProposal {
	return osquery.PackProposal{
		Name: "inventory", Description: "Reviewed host inventory", Platform: "linux",
		Reason: "Initial reviewed pack",
		Queries: []osquery.Query{
			{ID: "packages", SQL: "SELECT name, version FROM deb_packages", Columns: []string{"name", "version"}, Interval: 3600, Fresh: 1440},
			{ID: "listening", SQL: "SELECT port, address FROM listening_ports", Columns: []string{"port", "address"}, Interval: 300, Fresh: 60},
		},
	}
}

func osqueryHostBody(hostKey string) osquery.HostProposal {
	return osquery.HostProposal{HostKey: hostKey, Hostname: "web-01", Platform: "linux", Reason: "Enrolled host"}
}

// osqueryRunBody reports against a pack revision, with the given query results.
func osqueryRunBody(packID, startedAt, finishedAt string, results []osquery.Result) osquery.RunProposal {
	return osquery.RunProposal{
		PackID: packID, HostKey: "host-1", Hostname: "web-01", Platform: "linux",
		StartedAt: startedAt, FinishedAt: finishedAt, Reason: "Scheduled collection",
		Results: results,
	}
}

func TestOsqueryWorkflowKeepsEvidenceStatesAndFreshnessDistinct(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/osquery"
	post := func(path, key string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://noc.test")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	clock := f.store.Clock()
	started := Stamp(clock.Add(-20 * 1000 * 1000 * 1000))
	finished := Stamp(clock.Add(-10 * 1000 * 1000 * 1000))

	// --- pack revision: immutable, reviewed, idempotent -------------------
	r := post(base+"/packs", "osq-pack-1", osqueryPackBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	pack := decodeObject(t, r)
	if Str(pack, "record_type") != "osquery_pack" || Num(pack, "revision") != 1 || Str(pack, "state") != "active" {
		t.Fatal("published pack shape", pack)
	}
	if len(Str(pack, "definition_hash")) != 64 || Num(pack, "runs") != 0 {
		t.Fatal("packs carry a definition hash and no invented runs", pack)
	}
	replay := post(base+"/packs", "osq-pack-1", osqueryPackBody())
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(pack, "id") {
		t.Fatal("idempotent replay must retain one revision", replay.Code, replay.Body.String())
	}
	// A second active revision of the same name must name its predecessor.
	if r = post(base+"/packs", "osq-pack-2", osqueryPackBody()); r.Code != 400 {
		t.Fatal("silent supersession must fail closed", r.Code, r.Body.String())
	}
	// A write statement is never a governed question.
	bad := osqueryPackBody()
	bad.Queries[0].SQL = "DELETE FROM deb_packages"
	if r = post(base+"/packs", "osq-pack-3", bad); r.Code != 400 {
		t.Fatal("write statements must fail closed", r.Code, r.Body.String())
	}

	// --- host enrollment: deliberate, exact, never duplicated -------------
	r = post(base+"/hosts", "osq-host-1", osqueryHostBody("host-1"))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	host := decodeObject(t, r)
	if Str(host, "state") != "enrolled" || Str(host, "reporting") != "never_reported" {
		t.Fatal("a fresh enrollment never reports as healthy", host)
	}
	if r = post(base+"/hosts", "osq-host-2", osqueryHostBody("host-1")); r.Code != 400 {
		t.Fatal("one key is one enrollment", r.Code, r.Body.String())
	}
	// A host that was never enrolled cannot report.
	unknown := osqueryRunBody(Str(pack, "id"), started, finished, []osquery.Result{
		{QueryID: "packages", State: "missing", Reason: "n/a"},
	})
	unknown.HostKey = "host-unenrolled"
	if r = post(base+"/runs", "osq-run-0", unknown); r.Code != 400 {
		t.Fatal("runs require an enrolled host", r.Code, r.Body.String())
	}

	// --- run: one value, one missing, one absent, one error ---------------
	results := []osquery.Result{
		{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"curl", "8.5"}}, DurationMS: 120},
		// listening is declared but not reported: absent, never "clean".
	}
	r = post(base+"/runs", "osq-run-1", osqueryRunBody(Str(pack, "id"), started, finished, results))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if Str(run, "record_type") != "osquery_run" || Str(run, "state") != "complete" {
		t.Fatal("retained run shape", run)
	}
	if Num(run, "pack_revision") != 1 || Str(run, "pack_hash") != Str(pack, "definition_hash") {
		t.Fatal("a run is bound to the exact revision it ran", run)
	}
	if replay := post(base+"/runs", "osq-run-1", osqueryRunBody(Str(pack, "id"), started, finished, results)); replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(run, "id") {
		t.Fatal("run replay must return the retained evidence", replay.Code, replay.Body.String())
	}
	// A query the revision never asked is not interpretable.
	if r = post(base+"/runs", "osq-run-2", osqueryRunBody(Str(pack, "id"), started, finished, []osquery.Result{
		{QueryID: "shadow", State: "missing", Reason: "x"},
	})); r.Code != 400 {
		t.Fatal("undeclared queries must fail closed", r.Code, r.Body.String())
	}
	// A stale/mismatched platform cannot report against this pack.
	otherPlatform := osqueryRunBody(Str(pack, "id"), started, finished, results)
	otherPlatform.Platform = "windows"
	if r = post(base+"/runs", "osq-run-3", otherPlatform); r.Code != 400 {
		t.Fatal("platform must match the pack", r.Code, r.Body.String())
	}

	// --- posture: the states stay separate, each with its own clock -------
	r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/posture", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	posture := decodeObject(t, r)
	reported := Object(posture["host"].(map[string]any))
	if Str(reported, "reporting") != "reported" || Num(reported, "runs") != 1 {
		t.Fatal("a reported host must say so", reported)
	}
	items := posture["items"].([]any)
	if len(items) != 1 {
		t.Fatal("one pack must be reconciled", items)
	}
	entry := Object(items[0].(map[string]any))
	if entry["pack_available"] != true || Num(entry, "pack_revision") != 1 {
		t.Fatal("the exact revision must be resolvable", entry)
	}
	if absent := stringSlice(entry["absent_queries"]); len(absent) != 1 || absent[0] != "listening" {
		t.Fatalf("an unreported query is absent, not missing: %v", absent)
	}
	queries := entry["queries"].([]any)
	if len(queries) != 1 {
		t.Fatalf("only reported questions are observations: %v", queries)
	}
	value := Object(queries[0].(map[string]any))
	if Str(value, "query_id") != "packages" || Str(value, "state") != "value" || value["answered"] != true {
		t.Fatal("a schema-clean value result is the only answered observation", value)
	}
	if value["fresh"] != true || value["stale"] != false || Num(value, "row_count") != 2 {
		t.Fatal("freshness is computed from the verbatim clock", value)
	}
	if len(value["rows"].([]any)) != 2 || len(value["drift"].([]any)) != 0 {
		t.Fatal("rows ride along verbatim and a clean schema has no drift", value)
	}

	// --- an errored query is never a clean result -------------------------
	r = post(base+"/runs", "osq-run-4", osqueryRunBody(Str(pack, "id"),
		Stamp(clock.Add(-5*1000*1000*1000)), Stamp(clock.Add(-4*1000*1000*1000)),
		[]osquery.Result{
			{QueryID: "packages", State: "error", Reason: "osqueryi exited 1", DurationMS: 4},
			{QueryID: "listening", State: "value", Columns: []string{"port", "address"},
				Rows: [][]string{{"22", "0.0.0.0"}}, DurationMS: 20},
		}))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(decodeObject(t, r), "state") != "partial" {
		t.Fatal("a run with an errored query is partial evidence", decodeObject(t, r))
	}
	r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/posture", nil, 0, true)
	entry = Object(decodeObject(t, r)["items"].([]any)[0].(map[string]any))
	latest := map[string]Object{}
	for _, raw := range entry["queries"].([]any) {
		row := Object(raw.(map[string]any))
		latest[Str(row, "query_id")] = row
	}
	if latest["packages"]["answered"] != false || Str(latest["packages"], "state") != "error" || latest["packages"]["fresh"] != false {
		t.Fatal("an error is retained as an error, never answered or fresh", latest)
	}
	if latest["listening"]["answered"] != true || Str(latest["listening"], "state") != "value" {
		t.Fatal("the newest run governs each question", latest)
	}

	// --- supersede and revoke stay explicit and terminal ------------------
	r = f.do("POST", base+"/packs/"+Str(pack, "id")+"/supersede", Object{"reason": "Withdrawn after review"}, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(decodeObject(t, r), "state") != "superseded" {
		t.Fatal("withdrawal must mark the revision non-current", decodeObject(t, r))
	}
	if r = f.do("POST", base+"/packs/"+Str(pack, "id")+"/supersede", Object{"reason": "again"}, 0, true); r.Code != 400 {
		t.Fatal("a superseded revision cannot be superseded twice", r.Code, r.Body.String())
	}
	// Retained runs stay readable after the pack stops being current.
	if r = f.do("GET", base+"/runs/"+Str(run, "id"), nil, 0, true); r.Code != 200 {
		t.Fatal("retained runs must survive withdrawal", r.Code, r.Body.String())
	}
	r = f.do("POST", base+"/hosts/"+Str(host, "id")+"/revoke", Object{"reason": "Host decommissioned"}, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(decodeObject(t, r), "state") != "revoked" {
		t.Fatal("revocation must be recorded", decodeObject(t, r))
	}
	// A revoked host cannot report.
	if r = post(base+"/runs", "osq-run-5", osqueryRunBody(Str(pack, "id"), started, finished, results)); r.Code != 400 {
		t.Fatal("revoked hosts cannot report", r.Code, r.Body.String())
	}
	// Validation rejects stay deterministic.
	if r = post(base+"/hosts", "osq-host-3", osquery.HostProposal{HostKey: "bad key", Hostname: "x", Platform: "linux", Reason: "r"}); r.Code != 400 {
		t.Fatal("invalid host keys must fail closed", r.Code, r.Body.String())
	}
	r = f.do("GET", base+"/packs?state=active", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if items := decodeObject(t, r)["items"].([]any); len(items) != 0 {
		t.Fatal("a withdrawn revision is not active", items)
	}
}
