package platform

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/osquery"
)

func osqueryPackBody() osquery.PackProposal {
	return osquery.PackProposal{
		Name: "inventory", Description: "Reviewed host inventory", Platform: "linux",
		Reason: "Initial reviewed pack",
		Queries: []osquery.Query{
			{ID: "packages", SQL: "SELECT name, version FROM deb_packages", Columns: []string{"name", "version"}, Key: "name", Interval: 3600, Fresh: 1440},
			{ID: "listening", SQL: "SELECT port, address FROM listening_ports", Columns: []string{"port", "address"}, Key: "port", Interval: 300, Fresh: 60},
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

// TestOsqueryHostStateProjectsDifferentialsAndNeverFallsBack exercises TEL-023
// M2 end to end: two real runs of one pack revision, a differential between
// them, and a projection that refuses to present an errored newest snapshot as
// the older clean answer.
func TestOsqueryHostStateProjectsDifferentialsAndNeverFallsBack(t *testing.T) {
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
	r := post(base+"/packs", "state-pack-1", osqueryPackBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	pack := decodeObject(t, r)
	if r = post(base+"/hosts", "state-host-1", osqueryHostBody("host-state")); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	host := decodeObject(t, r)

	run := func(key, from, to string, results []osquery.Result) Object {
		body := osqueryRunBody(Str(pack, "id"), from, to, results)
		body.HostKey = "host-state"
		recorder := post(base+"/runs", key, body)
		if recorder.Code != 201 {
			t.Fatal(recorder.Code, recorder.Body.String())
		}
		return decodeObject(t, recorder)
	}
	// First snapshot: bash and zlib.
	run("state-run-1", "2026-11-17T09:59:50Z", "2026-11-17T10:00:00Z", []osquery.Result{
		{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"zlib", "1.3"}}},
		{QueryID: "listening", State: "missing", Reason: "no rows"},
	})
	// Second snapshot: bash changed nothing, zlib is gone, git appeared.
	run("state-run-2", "2026-11-17T10:59:50Z", "2026-11-17T11:00:00Z", []osquery.Result{
		{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"git", "2.43"}}},
		{QueryID: "listening", State: "missing", Reason: "no rows"},
	})

	r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/state?pack_id="+Str(pack, "id")+"&fresh_seconds=86400", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	state := decodeObject(t, r)
	if Str(state, "as_of") != "2026-11-17T11:00:00Z" || Num(state, "pack_revision") != 1 {
		t.Fatal("the projection must name its newest clock and exact revision", state)
	}
	queries := state["queries"].([]any)
	if len(queries) != 2 {
		t.Fatalf("every declared question is represented: %v", queries)
	}
	byID := map[string]Object{}
	for _, raw := range queries {
		row := Object(raw.(map[string]any))
		byID[Str(row, "query_id")] = row
	}
	packages := byID["packages"]
	if Str(packages, "state") != "value" || packages["answered"] != true || Num(packages, "row_count") != 2 {
		t.Fatal("the newest comparable snapshot governs", packages)
	}
	differential := Object(packages["differential"].(map[string]any))
	if differential["comparable"] != true {
		t.Fatalf("two clean snapshots are comparable: %v", differential)
	}
	if added := stringSlice(differential["added"]); len(added) != 1 || added[0] != "git" {
		t.Fatalf("git appeared between the snapshots: %v", added)
	}
	if removed := stringSlice(differential["removed"]); len(removed) != 1 || removed[0] != "zlib" {
		t.Fatalf("zlib stopped appearing: %v", removed)
	}
	if stringSlice(differential["changed"]) != nil && len(stringSlice(differential["changed"])) != 0 {
		t.Fatalf("bash is unchanged: %v", differential["changed"])
	}
	// listening ran and matched nothing: missing, not absent, and never a removal.
	listening := byID["listening"]
	if Str(listening, "state") != "missing" || listening["answered"] != false {
		t.Fatal("a missing result is not an answer", listening)
	}

	// A third run errors: the newest state is the error, never the older answer.
	run("state-run-3", "2026-11-17T11:59:50Z", "2026-11-17T12:00:00Z", []osquery.Result{
		{QueryID: "packages", State: "error", Reason: "osqueryi exited 1"},
		{QueryID: "listening", State: "missing", Reason: "no rows"},
	})
	r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/state?pack_id="+Str(pack, "id")+"&fresh_seconds=86400", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	state = decodeObject(t, r)
	byID = map[string]Object{}
	for _, raw := range state["queries"].([]any) {
		row := Object(raw.(map[string]any))
		byID[Str(row, "query_id")] = row
	}
	if Str(byID["packages"], "state") != "error" || byID["packages"]["answered"] != false {
		t.Fatalf("an errored newest snapshot must not fall back to the clean one: %v", byID["packages"])
	}
	blocked := Object(byID["packages"]["differential"].(map[string]any))
	if blocked["comparable"] != false || len(stringSlice(blocked["removed"])) != 0 {
		t.Fatalf("an error must block the differential and invent no removals: %v", blocked)
	}

	// A host that never reported has every declared question absent.
	r = post(base+"/hosts", "state-host-2", osquery.HostProposal{HostKey: "host-quiet", Hostname: "web-02", Platform: "linux", Reason: "Enrolled host"})
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	quiet := decodeObject(t, r)
	r = f.do("GET", base+"/hosts/"+Str(quiet, "id")+"/state?pack_id="+Str(pack, "id"), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	quietState := decodeObject(t, r)
	if absent := stringSlice(quietState["absent_queries"]); len(absent) != 2 {
		t.Fatalf("a host with no run reports every question absent: %v", absent)
	}
	if Str(quietState, "as_of") != "" {
		t.Fatal("a host that never reported has no observation clock")
	}
	// Validation stays deterministic.
	if r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/state", nil, 0, true); r.Code != 400 {
		t.Fatal("a state read requires an exact pack revision", r.Code, r.Body.String())
	}
	if r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/state?pack_id="+Str(pack, "id")+"&fresh_seconds=1", nil, 0, true); r.Code != 400 {
		t.Fatal("an unbounded freshness budget must fail closed", r.Code, r.Body.String())
	}
}

// TestOsquerySignedAgentSubmissionsGovernReplayAndRetirement exercises TEL-023
// M3 end to end: a real Ed25519 key per host, a signed submission accepted once,
// and every attack the transport is supposed to stop.
func TestOsquerySignedAgentSubmissionsGovernReplayAndRetirement(t *testing.T) {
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

	// One governed pack and one deliberately enrolled host.
	r := post(base+"/packs", "agent-pack-1", osqueryPackBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	pack := decodeObject(t, r)
	r = post(base+"/hosts", "agent-host-1", osqueryHostBody("host-agent"))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	host := decodeObject(t, r)

	// The private key never reaches the server; only the public half is enrolled.
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r = post(base+"/agent/keys", "agent-key-1", Object{
		"host_key": "host-agent", "key_id": "key-1",
		"public_key": base64.StdEncoding.EncodeToString(public),
		"reason":     "Enrolled host signing key"})
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	keyRow := decodeObject(t, r)
	if Str(keyRow, "record_type") != "osquery_agent_key" || Str(keyRow, "host_key") != "host-agent" {
		t.Fatal("published key shape", keyRow)
	}
	// Re-enrolling the same key is idempotent, not a second enrollment.
	replay := post(base+"/agent/keys", "agent-key-1b", Object{
		"host_key": "host-agent", "key_id": "key-1",
		"public_key": base64.StdEncoding.EncodeToString(public),
		"reason":     "Same key again"})
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(keyRow, "id") {
		t.Fatal("the same public key must not enroll twice", replay.Code, replay.Body.String())
	}
	// The same key enrolled for a different host is refused: it would let one
	// host submit as another.
	otherHost := osqueryHostBody("host-other")
	otherHost.Hostname = "web-02"
	if r = post(base+"/hosts", "agent-host-2", otherHost); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r = post(base+"/agent/keys", "agent-key-2", Object{
		"host_key": "host-other", "key_id": "key-2",
		"public_key": base64.StdEncoding.EncodeToString(public),
		"reason":     "Reuse elsewhere"}); r.Code != 400 {
		t.Fatal("one key must authorize exactly one host", r.Code, r.Body.String())
	}
	// A key for an unenrolled host is refused: a key cannot create a host.
	if r = post(base+"/agent/keys", "agent-key-3", Object{
		"host_key": "host-ghost", "key_id": "key-9",
		"public_key": base64.StdEncoding.EncodeToString(public),
		"reason":     "Ghost"}); r.Code != 400 {
		t.Fatal("a key needs an enrolled host", r.Code, r.Body.String())
	}

	// A signed submission.
	now := time.Now().UTC()
	payload := osqueryRunBody(Str(pack, "id"), "2026-11-17T09:59:50Z", "2026-11-17T10:00:00Z", []osquery.Result{
		{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}}},
		{QueryID: "listening", State: "missing", Reason: "no rows"},
	})
	payload.HostKey = "host-agent"
	payload.Hostname = Str(host, "hostname")
	envelope := func(sequence int64, nonceByte byte, mutate func(*osquery.RunProposal)) []byte {
		body := payload
		if mutate != nil {
			mutate(&body)
		}
		nonce := strings.Repeat(string("0123456789abcdef"[nonceByte%16]), 32)
		sealed, err := agentproof.Seal(agentproof.DomainOsquery, "host-agent", "key-1", Str(pack, "id"), 1,
			Str(pack, "definition_hash"), sequence, nonce, now, 60*time.Second, Marshal(body), private)
		if err != nil {
			t.Fatal(err)
		}
		return Marshal(sealed)
	}
	// An agent has no session and no cookie: its authority is the signature over
	// TLS 1.3. Sending a session cookie would be wrong, so the test does not.
	submit := func(key string, raw []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", base+"/agent/submissions", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}

	r = submit("agent-sub-1", envelope(1, 1, nil))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if Str(run, "record_type") != "osquery_run" || Str(run, "host_key") != "host-agent" {
		t.Fatal("accepted run shape", run)
	}
	provenance := Object(run["provenance"].(map[string]any))
	if Num(provenance, "agent_sequence") != 1 || Str(provenance, "agent_key_id") != "key-1" || Str(provenance, "envelope_sha256") == "" {
		t.Fatalf("an accepted run must carry the receipt it came from: %v", provenance)
	}

	// The exact same bytes again: same nonce, same sequence. Refused.
	if r = submit("agent-sub-2", envelope(1, 1, nil)); r.Code != 400 {
		t.Fatal("a replayed envelope must be refused", r.Code, r.Body.String())
	}
	// A fresh nonce and sequence, but signed by a key that was never enrolled.
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	strangerEnvelope, err := agentproof.Seal(agentproof.DomainOsquery, "host-agent", "key-1", Str(pack, "id"), 1,
		Str(pack, "definition_hash"), 2, strings.Repeat("f", 32), now, 60*time.Second, Marshal(payload), stranger)
	if err != nil {
		t.Fatal(err)
	}
	if r = submit("agent-sub-3", Marshal(strangerEnvelope)); r.Code != 400 {
		t.Fatal("a signature from a non-enrolled key must be refused", r.Code, r.Body.String())
	}
	// An envelope that claims a different pack revision than the signed one.
	wrongRevision, err := agentproof.Seal(agentproof.DomainOsquery, "host-agent", "key-1", Str(pack, "id"), 2,
		Str(pack, "definition_hash"), 2, strings.Repeat("e", 32), now, 60*time.Second, Marshal(payload), private)
	if err != nil {
		t.Fatal(err)
	}
	if r = submit("agent-sub-4", Marshal(wrongRevision)); r.Code != 400 {
		t.Fatal("a revision the pack never had must be refused", r.Code, r.Body.String())
	}
	// A payload that names a different host than the signed envelope.
	if r = submit("agent-sub-5", envelope(2, 2, func(body *osquery.RunProposal) {
		body.HostKey = "host-other"
		body.Hostname = "web-02"
	})); r.Code != 400 {
		t.Fatal("the payload cannot claim a different host than the envelope", r.Code, r.Body.String())
	}
	// A payload naming a query the revision never declared.
	if r = submit("agent-sub-6", envelope(2, 3, func(body *osquery.RunProposal) {
		body.Results = append(body.Results, osquery.Result{QueryID: "not-declared", State: "value",
			Columns: []string{"x"}, Rows: [][]string{{"y"}}})
	})); r.Code != 400 {
		t.Fatal("a host cannot extend what it was asked", r.Code, r.Body.String())
	}
	// A gap: sequence 3 when 2 was never accepted.
	if r = submit("agent-sub-7", envelope(3, 4, nil)); r.Code != 400 {
		t.Fatal("a gap must be refused, not inferred away", r.Code, r.Body.String())
	}
	// Sequence 2 now that it is the genuine next one.
	if r = submit("agent-sub-8", envelope(2, 5, nil)); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}

	// The receipt stream is readable and reports no gaps.
	r = f.do("GET", base+"/agent/submissions?host_key=host-agent", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	stream := decodeObject(t, r)
	items := stream["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("two accepted submissions: %v", items)
	}
	streams := stream["streams"].([]any)
	first := Object(streams[0].(map[string]any))
	if Num(first, "highest_sequence") != 2 || len(first["missing_sequences"].([]any)) != 0 {
		t.Fatalf("a contiguous stream has no gaps: %v", first)
	}

	// Retirement is terminal: the key can no longer submit, even in order.
	if r = post(base+"/agent/keys/"+Str(keyRow, "id")+"/retire", "agent-retire",
		Object{"reason": "Host rebuilt; key rotated"}); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r = submit("agent-sub-9", envelope(3, 6, nil)); r.Code != 400 {
		t.Fatal("a retired key cannot submit", r.Code, r.Body.String())
	}
	// Rotation: a new key id works, and its sequence starts at 1 again.
	rotatedPublic, rotatedPrivate, _ := ed25519.GenerateKey(rand.Reader)
	if r = post(base+"/agent/keys", "agent-key-rotated", Object{
		"host_key": "host-agent", "key_id": "key-2",
		"public_key": base64.StdEncoding.EncodeToString(rotatedPublic),
		"reason":     "Rotation after rebuild"}); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	rotated, err := agentproof.Seal(agentproof.DomainOsquery, "host-agent", "key-2", Str(pack, "id"), 1,
		Str(pack, "definition_hash"), 1, strings.Repeat("d", 32), now, 60*time.Second, Marshal(payload), rotatedPrivate)
	if err != nil {
		t.Fatal(err)
	}
	if r = submit("agent-sub-10", Marshal(rotated)); r.Code != 201 {
		t.Fatal("a rotated key starts its own sequence", r.Code, r.Body.String())
	}
	// Revoking the host stops the key that outlived it.
	if r = post(base+"/hosts/"+Str(host, "id")+"/revoke", "agent-host-revoke",
		Object{"reason": "Host decommissioned"}); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	afterRevoke, err := agentproof.Seal(agentproof.DomainOsquery, "host-agent", "key-2", Str(pack, "id"), 1,
		Str(pack, "definition_hash"), 2, strings.Repeat("c", 32), now, 60*time.Second, Marshal(payload), rotatedPrivate)
	if err != nil {
		t.Fatal(err)
	}
	if r = submit("agent-sub-11", Marshal(afterRevoke)); r.Code != 400 {
		t.Fatal("a revoked host cannot submit through a live key", r.Code, r.Body.String())
	}
}
