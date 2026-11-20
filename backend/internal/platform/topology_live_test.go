package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

// This test owns a disposable restricted PostgreSQL database and actual TLS API.
// Normalized source observations are synthetic; no native SNMP/device claim.
func TestTopologyLiveRestrictedHTTPProfilesOriginalsGraphAndCurrentAuthority(t *testing.T) {
	if os.Getenv("NOC_TEST_TOPOLOGY") != "disposable-lab" {
		t.Skipf("NOC_TEST_TOPOLOGY=disposable-lab with an owned literal-loopback PostgreSQL17 schema%03d administrator required", dbschema.Current)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	u, e := url.Parse(dsn)
	if e != nil {
		t.Fatal(e)
	}
	if u.Path != "/noc_acceptance_lab" && u.Path != "/noc_topology_schema_admin" {
		t.Fatal("dedicated lab administrator database required")
	}
	validation := *u
	validation.Path = "/noc_acceptance_lab"
	origin, e := monitoringLoopAdmin(validation.String())
	if e != nil {
		t.Fatal(e)
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, e := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1", FrontendDir: os.Getenv("NOC_TEST_TOPOLOGY_FRONTEND_DIR")}, store, auth)
	if e != nil {
		t.Fatal(e)
	}
	api := httptest.NewTLSServer(server)
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 10 * time.Second
	defer client.CloseIdleConnections()
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, v int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, v, "", code)
	}
	ownerURL := *u
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, e := pgx.Connect(ctx, ownerURL.String())
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close(context.Background())
	var runtimeRole string
	var super, bypass bool
	if e = store.Pool.QueryRow(ctx, "SELECT current_user,r.rolsuper,r.rolbypassrls FROM pg_roles r WHERE r.rolname=current_user").Scan(&runtimeRole, &super, &bypass); e != nil || super || bypass {
		t.Fatal("restricted runtime", e)
	}
	capture := func(name string, o Object) {
		if dir := os.Getenv("NOC_TEST_TOPOLOGY_ARTIFACT_DIR"); dir != "" {
			if !filepath.IsAbs(dir) {
				t.Fatal("artifact directory must be absolute")
			}
			if e := os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(dir, name+".json"), append(Marshal(o), '\n'), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	keyed := func(actor monitoringLoopActor, path string, body Object, version int64, key string, code int) Object {
		req, e := http.NewRequestWithContext(ctx, "POST", api.URL+path, strings.NewReader(string(Marshal(body))))
		if e != nil {
			t.Fatal(e)
		}
		req.AddCookie(actor.cookie)
		req.Header.Set("Origin", api.URL)
		req.Header.Set("X-CSRF-Token", actor.csrf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", fmt.Sprint(version))
		req.Header.Set("Idempotency-Key", key)
		res, e := client.Do(req)
		if e != nil {
			t.Fatal("actual keyed HTTPS request failed")
		}
		defer res.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(res.Body, 1024*1024))
		if e != nil {
			t.Fatal(e)
		}
		var out Object
		if json.Unmarshal(raw, &out) != nil {
			t.Fatal("keyed response invalid")
		}
		if res.StatusCode != code {
			t.Fatalf("keyed %s expected%d got%d code%s", path, code, res.StatusCode, Str(out, "code"))
		}
		return out
	}
	makeObserver := func(site, chassis string) (Object, Object, Object, string, string) {
		c := call(requester, "POST", base+"/connectors", Object{"name": "Disposable " + chassis, "kind": "telegraf", "site": site}, 0, 201)
		a := call(requester, "POST", base+"/assets", Object{"name": "Observer " + chassis, "type": "Switch", "source_id": "opaque:" + chassis, "connector_id": c["id"], "site": site}, 0, 201)
		p := call(requester, "POST", base+"/topology/profiles", topologyProposal(Str(c, "id"), Str(a, "id"), chassis), 0, 201)
		call(requester, "POST", base+"/topology/profiles/"+Str(p, "id")+"/approve", Object{"reason": "Self approval refused"}, Num(p, "version"), 403)
		approvalKey := ID()
		path := base + "/topology/profiles/" + Str(p, "id") + "/approve"
		reason := Object{"reason": "Independent scoped fixture approval"}
		prior := Num(p, "version")
		p = keyed(reviewer, path, reason, prior, approvalKey, 200)
		retry := keyed(reviewer, path, reason, prior, approvalKey, 200)
		if string(Marshal(retry)) != string(Marshal(p)) {
			t.Fatal("lost approval reply retry changed receipt")
		}
		keyed(reviewer, path, Object{"reason": "changed approval intent"}, prior, approvalKey, 409)
		return c, a, p, Str(c, "credential_token"), approvalKey
	}
	call(monitoringLoopActor{}, "GET", base+"/topology/graph", nil, 0, 401)
	call(requester, "GET", base+"/topology/batches/invalid-id", nil, 0, 400)
	call(requester, "GET", base+"/topology/graph?limit=1&limit=2", nil, 0, 400)
	aC, aAsset, aP, aToken, aApprovalKey := makeObserver("Tripoli DC", "observer-a")
	bC, bAsset, bP, bToken, _ := makeObserver("Benghazi DC", "observer-b")
	at := time.Now().UTC()
	aBatch := topologyBatch(aP, at, 3)
	aBatch.Observations[0].RemoteChassis = topology.Identity{Kind: "local", Value: "observer-b"}
	aBatch.Observations[0].RemotePort = topology.Identity{Kind: "interface_name", Value: "Eth9"}
	aBatch.Observations[1].RemoteChassis = aBatch.Observations[0].RemoteChassis
	aBatch.Observations[1].RemotePort.Value = "Eth8"
	aRaw := json.RawMessage(Marshal(aBatch))
	ingest := func(connector, token string, raw json.RawMessage, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/ingest/"+connector+"/neighbors", raw, 0, token, code)
	}
	receipt := ingest(Str(aC, "id"), aToken, aRaw, 202)
	duplicate := ingest(Str(aC, "id"), aToken, aRaw, 202)
	if string(Marshal(receipt)) != string(Marshal(duplicate)) {
		t.Fatal("exact durable receipt changed")
	}
	ingest(Str(aC, "id"), aToken, append(json.RawMessage(" "), aRaw...), 409)
	bBatch := topologyBatch(bP, at, 2)
	bBatch.Observations[0].LocalChassis.Value = "observer-b"
	bBatch.Observations[0].LocalPort.Value = "Eth9"
	bBatch.Observations[0].RemoteChassis.Value = "observer-a"
	bBatch.Observations[0].RemotePort.Value = "Eth0"
	bBatch.Observations[1].LocalChassis = bBatch.Observations[0].LocalChassis
	bBatch.Observations[1].LocalPort.Value = "Eth8"
	bBatch.Observations[1].RemoteChassis = bBatch.Observations[0].RemoteChassis
	bBatch.Observations[1].RemotePort.Value = "Eth1"
	// Reverse the row order so the peer evidence ordinal is never the local one.
	bBatch.Observations[0], bBatch.Observations[1] = bBatch.Observations[1], bBatch.Observations[0]
	ingest(Str(bC, "id"), bToken, Marshal(bBatch), 202)
	graph := call(requester, "GET", base+"/topology/graph?limit=1", nil, 0, 200)
	if Num(graph, "total") != 5 || len(topologyItems(t, graph, "links")) != 1 || Str(graph, "next_cursor") == "" {
		t.Fatal("actual persisted graph", graph)
	}
	pagePath := base + "/topology/graph?limit=1&cursor=" + url.QueryEscape(Str(graph, "next_cursor"))
	page := call(requester, "GET", pagePath, nil, 0, 200)
	if Str(page, "as_of") != Str(graph, "as_of") {
		t.Fatal("clock changed during paging")
	}
	call(requester, "GET", strings.Replace(pagePath, "limit=1", "limit=2", 1), nil, 0, 400)
	full := call(requester, "GET", base+"/topology/graph?limit=50", nil, 0, 200)
	relations := topologyItems(t, full, "links")
	reciprocal := 0
	observerLinks := map[string]string{}
	for _, pair := range []struct {
		asset       string
		batch, peer topology.Batch
	}{{Str(aAsset, "id"), aBatch, bBatch}, {Str(bAsset, "id"), bBatch, aBatch}} {
		for ordinal, row := range pair.batch.Observations[:2] {
			matches := 0
			for _, link := range relations {
				if Str(link, "local_node_id") != pair.asset || string(Marshal(link["local_port"])) != string(Marshal(row.LocalPort)) {
					continue
				}
				matches++
				path := base + "/topology/links/" + Str(link, "id") + "?generation_id=" + url.QueryEscape(Str(full, "generation_id"))
				got := call(requester, "GET", path, nil, 0, 200)
				if string(Marshal(got["link"])) != string(Marshal(link)) || Str(link, "relation_state") != "reciprocal" ||
					string(Marshal(link["evidence"])) != string(Marshal(topology.Evidence{BatchID: pair.batch.BatchID, ItemOrdinal: ordinal})) ||
					string(Marshal(link["corroboration"])) != string(Marshal(topology.Evidence{BatchID: pair.peer.BatchID, ItemOrdinal: 1 - ordinal})) {
					t.Fatalf("incorrect parallel-link detail for %s port %v: %v", pair.asset, row.LocalPort, got)
				}
				reciprocal++
				if pair.asset == Str(aAsset, "id") {
					observerLinks[Str(link, "id")] = string(Marshal(link))
				}
			}
			if matches != 1 {
				t.Fatalf("expected one link for %s port %v, got %d", pair.asset, row.LocalPort, matches)
			}
		}
	}
	siteGraph := call(requester, "GET", base+"/topology/graph?site=Tripoli%20DC&relation_state=reciprocal", nil, 0, 200)
	siteLinks := topologyItems(t, siteGraph, "links")
	if Num(siteGraph, "total") != 2 || len(siteLinks) != 2 {
		t.Fatal("site filter lost parallel links", siteGraph)
	}
	for _, link := range siteLinks {
		if observerLinks[Str(link, "id")] != string(Marshal(link)) {
			t.Fatal("site filter changed parallel link", link)
		}
		delete(observerLinks, Str(link, "id"))
	}
	detail := call(requester, "GET", base+"/topology/links/"+Str(relations[0], "id")+"?generation_id="+url.QueryEscape(Str(full, "generation_id")), nil, 0, 200)
	batchDetail := call(requester, "GET", base+"/topology/batches/"+aBatch.BatchID, nil, 0, 200)
	if Str(batchDetail, "payload_hash") != HashToken(string(aRaw)) || batchDetail["original"] == nil || batchDetail["raw_payload"] != nil {
		t.Fatal("original custody response", batchDetail)
	}
	capture("graph", full)
	capture("profiles", call(requester, "GET", base+"/topology/profiles", nil, 0, 200))
	capture("batches", call(requester, "GET", base+"/topology/batches", nil, 0, 200))
	capture("detail", detail)
	capture("batch", batchDetail)
	for _, path := range []string{base + "/connectors/" + Str(aC, "id"), base + "/connectors", base + "/snapshot"} {
		o := call(requester, "GET", path, nil, 0, 200)
		if strings.Contains(string(Marshal(o)), "topology_profiles") || strings.Contains(string(Marshal(o)), "local_chassis") {
			t.Fatal("generic response leaked governed observer identities")
		}
	}
	// Refresh reads are genuinely read-only against the retained topology domains.
	var generationsBefore, generationsAfter int
	if e = owner.QueryRow(ctx, "SELECT count(*) FROM topology_graph_generations WHERE workspace_id=$1", CoreWorkspace).Scan(&generationsBefore); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 12; i++ {
		call(requester, "GET", base+"/topology/graph", nil, 0, 200)
	}
	if e = owner.QueryRow(ctx, "SELECT count(*) FROM topology_graph_generations WHERE workspace_id=$1", CoreWorkspace).Scan(&generationsAfter); e != nil || generationsAfter != generationsBefore {
		t.Fatal("reads consumed history quota", e)
	}
	if script := os.Getenv("NOC_TEST_TOPOLOGY_BROWSER_SCRIPT"); script != "" {
		if !filepath.IsAbs(script) {
			t.Fatal("absolute disposable browser script required")
		}
		cmd := exec.CommandContext(ctx, "node", script)
		cmd.Env = append(os.Environ(), "NOC_TOPOLOGY_API_ORIGIN="+api.URL, "NOC_TOPOLOGY_SESSION="+requester.cookie.Value, "NOC_TOPOLOGY_CSRF="+requester.csrf, "NOC_TOPOLOGY_WORKSPACE="+CoreWorkspace, "NOC_TOPOLOGY_OBSERVER_ASSET="+Str(aAsset, "id"))
		output, e := cmd.CombinedOutput()
		if e != nil {
			t.Log(string(output))
			t.Fatal("actual scoped browser failed", e)
		}
		t.Log("actual browser script completed; artifacts contain scope and result")
	}
	// Scoped reader is separate from the source's authoritative requester/reviewer.
	reader := ID()
	if _, e = owner.Exec(ctx, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,'Scoped topology reader','local',$2)", reader, reader); e != nil {
		t.Fatal(e)
	}
	if _, e = owner.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,'viewer','[\"Tripoli DC\"]')", reader, CoreWorkspace); e != nil {
		t.Fatal(e)
	}
	scoped := monitoringLoopSession(t, ctx, auth, reader)
	hidden := call(scoped, "GET", base+"/topology/graph", nil, 0, 200)
	if Num(hidden, "total") != 3 || strings.Contains(string(Marshal(hidden)), Str(bAsset, "id")) || strings.Contains(string(Marshal(hidden)), "Benghazi DC") {
		t.Fatal("hidden mapped endpoint metadata", hidden)
	}
	for _, l := range topologyItems(t, hidden, "links") {
		if Str(l, "relation_state") != "unresolved" || Str(l, "resolution") != "unresolved" || l["corroboration"] != nil {
			t.Fatal("hidden/unknown endpoint distinction", l)
		}
	}
	if Num(call(scoped, "GET", base+"/topology/graph?site=Tripoli%20DC&relation_state=reciprocal", nil, 0, 200), "total") != 0 {
		t.Fatal("actual site-restricted reader used forbidden reciprocal witness")
	}
	call(scoped, "GET", base+"/topology/batches/"+bBatch.BatchID, nil, 0, 404)
	call(scoped, "GET", "/api/v1/workspaces/"+ID()+"/topology/graph", nil, 0, 404)
	// Source membership and credentials are rechecked on every current page/detail.
	if _, e = owner.Exec(ctx, "UPDATE memberships SET role='operator' WHERE workspace_id=$1 AND user_id=$2", CoreWorkspace, second); e != nil {
		t.Fatal(e)
	}
	keyed(reviewer, base+"/topology/profiles/"+Str(aP, "id")+"/approve", Object{"reason": "Independent scoped fixture approval"}, 1, aApprovalKey, 403)
	call(requester, "GET", pagePath, nil, 0, 409)
	if Num(call(requester, "GET", base+"/topology/graph", nil, 0, 200), "total") != 0 {
		t.Fatal("revoked approver remained current")
	}
	if _, e = owner.Exec(ctx, "UPDATE memberships SET role='lead' WHERE workspace_id=$1 AND user_id=$2", CoreWorkspace, second); e != nil {
		t.Fatal(e)
	}
	// Concurrent exact admission must publish one original and one complete cohort.
	concurrent := topologyBatch(aP, time.Now(), 2)
	raw := json.RawMessage(Marshal(concurrent))
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, e := http.NewRequestWithContext(ctx, "POST", api.URL+"/api/v1/ingest/"+Str(aC, "id")+"/neighbors", strings.NewReader(string(raw)))
			if e != nil {
				errs <- e
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+aToken)
			res, e := client.Do(req)
			if e != nil {
				errs <- e
				return
			}
			res.Body.Close()
			if res.StatusCode != 202 {
				errs <- fmt.Errorf("duplicate status %d", res.StatusCode)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	var actualOriginals, actualLinks int
	if e = owner.QueryRow(ctx, "SELECT count(*) FROM topology_neighbor_batches WHERE workspace_id=$1 AND id=$2", CoreWorkspace, concurrent.BatchID).Scan(&actualOriginals); e != nil {
		t.Fatal(e)
	}
	if e = owner.QueryRow(ctx, "SELECT count(*) FROM topology_neighbor_links WHERE workspace_id=$1 AND batch_id=$2", CoreWorkspace, concurrent.BatchID).Scan(&actualLinks); e != nil || actualOriginals != 1 || actualLinks != 2 {
		t.Fatal("duplicate atomic publication", actualOriginals, actualLinks, e)
	}
	current := call(requester, "GET", base+"/topology/graph?limit=1", nil, 0, 200)
	if _, e = owner.Exec(ctx, "UPDATE connector_credentials SET active=false WHERE connector_id=$1", aC["id"]); e != nil {
		t.Fatal(e)
	}
	call(requester, "GET", base+"/topology/graph?limit=1&cursor="+url.QueryEscape(Str(current, "next_cursor")), nil, 0, 409)
	ingest(Str(aC, "id"), aToken, aRaw, 401)
	keyed(reviewer, base+"/topology/profiles/"+Str(aP, "id")+"/approve", Object{"reason": "Independent scoped fixture approval"}, 1, aApprovalKey, 412)
	if _, e = owner.Exec(ctx, "UPDATE connector_credentials SET active=true WHERE connector_id=$1", aC["id"]); e != nil {
		t.Fatal(e)
	}
	// Revocation preserves original evidence; authority cannot survive it.
	revokeKey := ID()
	revokePath := base + "/topology/profiles/" + Str(aP, "id") + "/revoke"
	revokeVersion := Num(aP, "version")
	revokeReason := Object{"reason": "Withdraw normalized fixture observer authority"}
	aP = keyed(reviewer, revokePath, revokeReason, revokeVersion, revokeKey, 200)
	revokeRetry := keyed(reviewer, revokePath, revokeReason, revokeVersion, revokeKey, 200)
	if string(Marshal(aP)) != string(Marshal(revokeRetry)) {
		t.Fatal("lost revocation reply retry differs")
	}
	ingest(Str(aC, "id"), aToken, aRaw, 412)
	call(requester, "GET", base+"/topology/batches/"+aBatch.BatchID, nil, 0, 200)
	if _, e = owner.Exec(ctx, "UPDATE connectors SET data=jsonb_set(data,'{state}','\"disabled\"'::jsonb) WHERE workspace_id=$1 AND id=$2", CoreWorkspace, aC["id"]); e != nil {
		t.Fatal("generic source disable broken", e)
	}
	keyed(reviewer, revokePath, revokeReason, revokeVersion, revokeKey, 404)
	history := call(requester, "GET", base+"/topology/profiles", nil, 0, 200)
	found := false
	for _, p := range topologyItems(t, history, "items") {
		found = found || Str(p, "id") == Str(aP, "id")
	}
	if !found {
		t.Fatal("disabled source lost retained history")
	}
	call(requester, "GET", base+"/topology/batches/"+aBatch.BatchID, nil, 0, 200)
	// Capture is actual schema2 SQL state. Its authenticated checkpoint drives
	// the supported quarantine operation; subsequent APIs must fail closed.
	var source evidence.Source
	if e = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.captureEvidence(ctx, Principal{ID: BootstrapUser, Name: "Disposable topology owner"}, "Actual schema2 topology quarantine proof")
		return err
	}); e != nil {
		t.Fatal("actual governance capture failed", e)
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	sealed, e := evidence.Seal(source, priv, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	verified, e := evidence.Verify(sealed, pub, evidence.Hash(sealed), time.Now())
	if e != nil {
		t.Fatal(e)
	}
	const originalCohort = `SELECT jsonb_build_object(
 'connectors',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM connectors t WHERE workspace_id=$1),
 'batches',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM topology_neighbor_batches t WHERE workspace_id=$1),
 'links',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM topology_neighbor_links t WHERE workspace_id=$1),
 'generations',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM topology_graph_generations t WHERE workspace_id=$1),
 'topology_audit',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM audit_records t WHERE workspace_id=$1 AND action LIKE 'topology.%'))`
	var beforeFence, afterFence []byte
	if e = owner.QueryRow(ctx, originalCohort, CoreWorkspace).Scan(&beforeFence); e != nil {
		t.Fatal(e)
	}
	quarantine, e := QuarantineRecovery(ctx, ownerURL.String(), verified, "Disposable authenticated topology quarantine")
	if e != nil || Str(quarantine, "state") != "quarantined" {
		t.Fatal("actual topology quarantine failed", e, quarantine)
	}
	for _, path := range []string{base + "/topology/graph", base + "/topology/profiles", base + "/topology/batches/" + aBatch.BatchID, base + "/topology/links/" + Str(relations[0], "id")} {
		o := call(requester, "GET", path, nil, 0, 503)
		if Str(o, "code") != "recovery_quarantined" {
			t.Fatal("quarantine denial did not identify persistent fence", path, o)
		}
	}
	keyed(requester, base+"/topology/profiles", topologyProposal(Str(bC, "id"), Str(bAsset, "id"), "quarantine-refused"), 0, ID(), 503)
	ingest(Str(bC, "id"), bToken, Marshal(topologyBatch(bP, time.Now(), 1)), 503)
	if e = owner.QueryRow(ctx, originalCohort, CoreWorkspace).Scan(&afterFence); e != nil || string(beforeFence) != string(afterFence) {
		t.Fatal("fenced APIs changed original topology/source/history", e)
	}
	rows, e := owner.Query(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if e != nil {
		t.Fatal(e)
	}
	versions := []int{}
	for rows.Next() {
		var version int
		if e = rows.Scan(&version); e != nil {
			rows.Close()
			t.Fatal(e)
		}
		versions = append(versions, version)
	}
	e = rows.Err()
	rows.Close()
	if e != nil || dbschema.ValidateCurrentVersions(versions) != nil {
		t.Fatal("complete applied schema ledger differs", e, versions)
	}
	capture("summary", Object{"scope": fmt.Sprintf("actual restricted PostgreSQL17/schema%d + HTTPS/current sessions/CSRF + normalized fixture evidence", dbschema.Current), "database_schema": dbschema.Current, "applied_schema_versions": versions, "checkpoint_payload_schema": source.Payload.SchemaVersion, "quarantine_api_denials": true, "runtime_role": runtimeRole, "superuser": false, "bypass_rls": false, "exact_receipts": true, "typed_reciprocal_links": reciprocal, "hidden_endpoint_denials": true, "approver_revocation": true, "credential_revocation": true, "concurrent_originals": actualOriginals, "concurrent_links": actualLinks, "refresh_generation_writes": generationsAfter - generationsBefore, "native_collection_qualified": false, "production_qualified": false})
}
