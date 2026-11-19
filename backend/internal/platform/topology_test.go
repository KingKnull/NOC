package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"noc.local/platform/internal/topology"
	"strings"
	"sync"
	"testing"
	"time"
)

type topologyFixture struct {
	*fixture
	Profile  Object
	Token    string
	Observer string
}

func newTopologyFixture(t *testing.T) *topologyFixture {
	t.Helper()
	f := newFixture(t)
	src := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors", Object{"name": "Neighbor test source", "kind": "telegraf", "site": "Tripoli DC"}, 0, true)
	if src.Code != 201 {
		t.Fatal(src.Code, src.Body.String())
	}
	c := decodeObject(t, src)
	f.connector = Str(c, "id")
	a := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{"name": "Neighbor observer", "type": "Switch", "source_id": "topology:observer", "connector_id": f.connector, "site": "Tripoli DC"}, 0, true)
	if a.Code != 201 {
		t.Fatal(a.Code, a.Body.String())
	}
	asset := Str(decodeObject(t, a), "id")
	body := topologyProposal(f.connector, asset, "observer-a")
	r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/topology/profiles", body, 0, "topology-profile")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	profile := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/topology/profiles/"+Str(profile, "id")+"/approve", Object{"reason": "Independent fixture approval"}, Num(profile, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return &topologyFixture{f, decodeObject(t, r), Str(c, "credential_token"), asset}
}
func topologyProposal(connector, asset, chassis string) Object {
	return Object{"connector_id": connector, "observer_asset_id": asset, "name": "Reported neighbor source", "reason": "Explicit test-only observer identity binding", "local_chassis": []topology.Identity{{Kind: "local", Value: chassis}}, "protocols": []string{"lldp", "cdp"}, "freshness_seconds": 120, "max_observation_age_seconds": 600}
}
func topologyBatch(profile Object, at time.Time, rows int) topology.Batch {
	obs := []topology.Observation{}
	ttl, age := 120, 0
	for i := 0; i < rows; i++ {
		obs = append(obs, topology.Observation{SourceRowID: fmt.Sprint("row:", i), Protocol: "lldp", LocalChassis: topology.Identity{Kind: "local", Value: "observer-a"}, LocalPort: topology.Identity{Kind: "interface_name", Value: fmt.Sprint("Eth", i)}, RemoteChassis: topology.Identity{Kind: "local", Value: fmt.Sprint("unknown-", i)}, RemotePort: topology.Identity{Kind: "interface_name", Value: "Eth1"}, TTLSeconds: &ttl, AgeSeconds: &age})
	}
	return topology.Batch{SchemaVersion: 1, BatchID: ID(), ProfileHash: Str(profile, "profile_hash"), ObservedAt: at.UTC(), Complete: true, Observations: obs}
}
func (f *topologyFixture) ingestRaw(raw []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/neighbors", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+f.Token)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func topologyItems(t *testing.T, o Object, key string) []Object {
	t.Helper()
	var r []Object
	if json.Unmarshal(Marshal(o[key]), &r) != nil {
		t.Fatal(o)
	}
	return r
}
func (f *topologyFixture) graph(t *testing.T, q string) Object {
	t.Helper()
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/topology/graph"+q, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func TestTopologyAPIExactWireReceiptsPersistentProjectionAndReadBudget(t *testing.T) {
	f := newTopologyFixture(t)
	b := topologyBatch(f.Profile, f.store.Clock(), 3)
	raw := Marshal(b)
	r := f.ingestRaw(raw)
	if r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	receipt := r.Body.String()
	if r = f.ingestRaw(raw); r.Code != 202 || r.Body.String() != receipt {
		t.Fatal("exact retry differs", r.Code, r.Body.String())
	}
	if r = f.ingestRaw(append([]byte(" "), raw...)); r.Code != 409 {
		t.Fatal("changed bytes", r.Code, r.Body.String())
	}
	g := f.graph(t, "?limit=2")
	if Num(g, "total") != 3 || len(topologyItems(t, g, "links")) != 2 || Str(g, "next_cursor") == "" {
		t.Fatal(g)
	}
	cursor := Str(g, "next_cursor")
	page := f.graph(t, "?limit=2&cursor="+url.QueryEscape(cursor))
	if len(topologyItems(t, page, "links")) != 1 || Str(page, "as_of") != Str(g, "as_of") {
		t.Fatal(page)
	}
	var before, after int
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, e := tx.topologyRows(context.Background(), "topology_graph_generations")
		before = len(rows)
		return e
	})
	for i := 0; i < 510; i++ {
		f.graph(t, "?limit=2")
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, e := tx.topologyRows(context.Background(), "topology_graph_generations")
		after = len(rows)
		return e
	})
	if before != after {
		t.Fatal("read consumed append-only write quota", before, after)
	}
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/topology/batches/"+b.BatchID, nil, 0, true)
	if r.Code != 200 || strings.Contains(r.Body.String(), "raw_payload") {
		t.Fatal(r.Code, r.Body.String())
	}
	o := decodeObject(t, r)
	if Str(o, "payload_hash") != HashToken(string(raw)) || o["original"] == nil {
		t.Fatal(o)
	}
}
func TestTopologyAPIPagesDetectQueryActorRevisionExpiryAndIgnoreAlertStorms(t *testing.T) {
	f := newTopologyFixture(t)
	b := topologyBatch(f.Profile, f.store.Clock(), 3)
	if r := f.ingestRaw(Marshal(b)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	g := f.graph(t, "?limit=1")
	cursor := Str(g, "next_cursor")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/topology/graph?limit=1&cursor=" + url.QueryEscape(cursor)
	if r := f.do("GET", strings.Replace(path, "limit=1", "limit=2", 1), nil, 0, true); r.Code != 400 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.do("GET", path+"x", nil, 0, true); r.Code != 400 {
		t.Fatal("tamper", r.Code)
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.Change(context.Background(), "alerts", ID(), "Tripoli DC") }); e != nil {
		t.Fatal(e)
	}
	if r := f.do("GET", path, nil, 0, true); r.Code != 200 {
		t.Fatal("unrelated alert invalidated topology", r.Code, r.Body.String())
	}
	user := f.coverage(t)
	restore := f.asUser(t, user)
	r := f.do("GET", path, nil, 0, true)
	restore()
	if r.Code != 404 {
		t.Fatal("actor swapped", r.Code)
	}
	at := f.store.Clock()
	f.store.Clock = func() time.Time { return at.Add(11 * time.Minute) }
	if r = f.do("GET", path, nil, 0, true); r.Code != 410 {
		t.Fatal("expiry", r.Code, r.Body.String())
	}
	f.store.Clock = func() time.Time { return at }
	b = topologyBatch(f.Profile, at, 1)
	if r = f.ingestRaw(Marshal(b)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r = f.do("GET", path, nil, 0, true); r.Code != 409 {
		t.Fatal("revision drift", r.Code, r.Body.String())
	}
}
func TestTopologyAPIProfileGovernanceCurrentScopeAndGenericProjection(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	for _, path := range []string{base + "/connectors/" + f.connector, base + "/snapshot", base + "/connectors"} {
		r := f.do("GET", path, nil, 0, true)
		if r.Code != 200 || strings.Contains(r.Body.String(), "topology_profiles") || strings.Contains(r.Body.String(), "observer-a") {
			t.Fatal("generic projection leak", path, r.Code, r.Body.String())
		}
	}
	p := f.Profile
	path := base + "/topology/profiles/" + Str(p, "id")
	if r := f.do("POST", path+"/approve", Object{"reason": "already approved"}, Num(p, "version"), true); r.Code != 412 {
		t.Fatal(r.Code)
	}
	b := topologyBatch(p, f.store.Clock(), 1)
	if r := f.ingestRaw(Marshal(b)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	g := f.graph(t, "")
	id := Str(topologyItems(t, g, "links")[0], "id")
	detail := base + "/topology/links/" + id + "?generation_id=" + url.QueryEscape(Str(g, "generation_id"))
	if r := f.do("GET", detail, nil, 0, true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.do("POST", path+"/revoke", Object{"reason": "Withdraw fixture source"}, Num(p, "version"), true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.ingestRaw(Marshal(b)); r.Code == 202 {
		t.Fatal("revoked profile retry acknowledged")
	}
	if r := f.do("GET", detail, nil, 0, true); r.Code != 409 {
		t.Fatal("revoked generation", r.Code, r.Body.String())
	}
	if Num(f.graph(t, ""), "total") != 0 {
		t.Fatal("revoked source remains authority")
	}
}
func TestTopologyAPICredentialAndEndpointScopeFenceCurrentPages(t *testing.T) {
	f := newTopologyFixture(t)
	b := topologyBatch(f.Profile, f.store.Clock(), 2)
	if r := f.ingestRaw(Marshal(b)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	g := f.graph(t, "?limit=1")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/topology/graph?limit=1&cursor=" + url.QueryEscape(Str(g, "next_cursor"))
	f.s.mu.Lock()
	delete(f.s.credential, f.connector)
	f.s.mu.Unlock()
	if r := f.do("GET", path, nil, 0, true); r.Code != 409 {
		t.Fatal("credential revoke cursor", r.Code, r.Body.String())
	}
	if r := f.ingestRaw(Marshal(b)); r.Code != 401 {
		t.Fatal("credential revoked ingest", r.Code)
	}
	if Num(f.graph(t, ""), "total") != 0 {
		t.Fatal("revoked credential source remains live")
	}
}

func TestTopologyAPIObserverSiteFilterPreservesAuthorizedReciprocalWitnesses(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	created := f.do("POST", base+"/connectors", Object{"name": "Reciprocal neighbor source", "kind": "telegraf", "site": "Benghazi DC"}, 0, true)
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	connector := decodeObject(t, created)
	created = f.do("POST", base+"/assets", Object{"name": "Remote observer", "type": "Switch", "source_id": "topology:remote", "connector_id": connector["id"], "site": "Benghazi DC"}, 0, true)
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	asset := decodeObject(t, created)
	created = f.keyed(base+"/topology/profiles", topologyProposal(Str(connector, "id"), Str(asset, "id"), "observer-b"), 0, "reciprocal-profile-b")
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	profile := decodeObject(t, created)
	restore := f.asUser(t, f.coverage(t))
	approved := f.do("POST", base+"/topology/profiles/"+Str(profile, "id")+"/approve", Object{"reason": "Independent remote observer approval"}, Num(profile, "version"), true)
	restore()
	if approved.Code != 200 {
		t.Fatal(approved.Code, approved.Body.String())
	}
	profile = decodeObject(t, approved)
	at := f.store.Clock()
	a := topologyBatch(f.Profile, at, 1)
	a.Observations[0].RemoteChassis.Value, a.Observations[0].RemotePort.Value = "observer-b", "Eth9"
	if r := f.ingestRaw(Marshal(a)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	b := topologyBatch(profile, at, 1)
	b.Observations[0].LocalChassis.Value, b.Observations[0].LocalPort.Value = "observer-b", "Eth9"
	b.Observations[0].RemoteChassis.Value, b.Observations[0].RemotePort.Value = "observer-a", "Eth0"
	remoteFixture := *f.fixture
	remoteFixture.connector = Str(connector, "id")
	remote := &topologyFixture{fixture: &remoteFixture, Profile: profile, Token: Str(connector, "credential_token"), Observer: Str(asset, "id")}
	// This isolated test uses the real source-specific bearer HTTP handler.
	r := remote.ingestRaw(Marshal(b))
	if r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	all := f.graph(t, "?relation_state=reciprocal")
	if Num(all, "total") != 2 {
		t.Fatal("unfiltered reciprocity absent", all)
	}
	var original Object
	for _, link := range topologyItems(t, all, "links") {
		if Str(link, "local_node_id") == f.Observer {
			original = link
		}
	}
	filtered := f.graph(t, "?site=Tripoli%20DC&relation_state=reciprocal")
	links := topologyItems(t, filtered, "links")
	if Num(filtered, "total") != 1 || len(links) != 1 || string(Marshal(links[0])) != string(Marshal(original)) {
		t.Fatal("site filter changed authorized relationship/corroboration", original, filtered)
	}
	// A principal's site authority still fences evidence before reconciliation.
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if Num(f.graph(t, "?site=Tripoli%20DC&relation_state=reciprocal"), "total") != 0 {
		t.Fatal("forbidden witness corroborated a restricted graph")
	}
}
func TestTopologyAPIValidationFailuresAndConcurrentDuplicateAdmission(t *testing.T) {
	f := newTopologyFixture(t)
	b := topologyBatch(f.Profile, f.store.Clock(), 2)
	raw := Marshal(b)
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- f.ingestRaw(raw).Code }()
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != 202 {
			t.Fatal("duplicate", c)
		}
	}
	var batches, links int
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		a, e := tx.topologyRows(context.Background(), "topology_neighbor_batches")
		if e != nil {
			return e
		}
		l, e := tx.topologyRows(context.Background(), "topology_neighbor_links")
		batches, links = len(a), len(l)
		return e
	}); e != nil || batches != 1 || links != 2 {
		t.Fatal(batches, links, e)
	}
	invalid := topologyBatch(f.Profile, f.store.Clock(), 1)
	invalid.Observations[0].LocalChassis.Value = "foreign"
	if r := f.ingestRaw(Marshal(invalid)); r.Code != 400 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.ingestRaw([]byte(strings.Replace(string(Marshal(topologyBatch(f.Profile, f.store.Clock(), 1))), `"complete":true`, `"complete":true,"complete":false`, 1))); r.Code != 400 {
		t.Fatal("duplicate JSON", r.Code)
	}
	if r := f.ingestRaw(bytes.Repeat([]byte(" "), 256*1024+1)); r.Code != 413 {
		t.Fatal("size", r.Code)
	}
}

func TestTopologyHistorySnapshotsPageByDescendingPublicationRevision(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/topology/history/snapshots"
	at := f.store.Clock()
	for i := 0; i < 2; i++ {
		if r := f.ingestRaw(Marshal(topologyBatch(f.Profile, at.Add(time.Duration(i)*time.Second), 2))); r.Code != 202 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	first := f.do("GET", base+"?limit=1", nil, 0, true)
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	page1 := decodeObject(t, first)
	items1 := topologyItems(t, page1, "items")
	if len(items1) != 1 || Num(page1, "limit") != 1 {
		t.Fatal("first snapshot page is not the bounded requested page", page1)
	}
	cursor, _ := page1["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("first snapshot page has no authorized continuation")
	}
	second := f.do("GET", base+"?limit=1&cursor="+url.QueryEscape(cursor), nil, 0, true)
	if second.Code != 200 {
		t.Fatal(second.Code, second.Body.String())
	}
	page2 := decodeObject(t, second)
	items2 := topologyItems(t, page2, "items")
	if len(items2) != 1 {
		t.Fatal("continuation page dropped retained snapshots", page2)
	}
	if Num(items2[0], "revision") >= Num(items1[0], "revision") {
		t.Fatal("snapshots are not ordered by descending publication revision", items1[0], items2[0])
	}
	if Str(items1[0], "snapshot_id") == Str(items2[0], "snapshot_id") {
		t.Fatal("keyset paging repeated the same snapshot", items1[0])
	}
	if again := f.do("GET", base+"?limit=1&cursor="+url.QueryEscape(cursor), nil, 0, true); again.Code != 200 || string(again.Body.Bytes()) != string(second.Body.Bytes()) {
		t.Fatal("the same authorized cursor did not reread the same retained page")
	}
	if tampered := f.do("GET", base+"?limit=1&cursor="+url.QueryEscape(cursor+"x"), nil, 0, true); tampered.Code == 200 {
		t.Fatal("tampered history cursor was accepted", tampered.Body.String())
	}
	if rejected := f.do("GET", base+"?limit=0", nil, 0, true); rejected.Code == 200 {
		t.Fatal("unbounded snapshot page was accepted", rejected.Body.String())
	}
}

func TestTopologyHistoryComparePagingKeepsChangedRowsOnContinuation(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/topology/history/"
	at := f.store.Clock()
	before := topologyBatch(f.Profile, at, 3)
	if r := f.ingestRaw(Marshal(before)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	changed := topologyBatch(f.Profile, at.Add(time.Second), 3)
	for i := range changed.Observations {
		changed.Observations[i].RemoteChassis = topology.Identity{Kind: "local", Value: fmt.Sprint("changed-peer-", i)}
	}
	if r := f.ingestRaw(Marshal(changed)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	snap := f.do("GET", base+"snapshots?limit=50", nil, 0, true)
	if snap.Code != 200 {
		t.Fatal(snap.Code, snap.Body.String())
	}
	var from, to string
	for _, item := range topologyItems(t, decodeObject(t, snap), "items") {
		origin, _ := item["origin"].(map[string]any)
		if origin["kind"] != "batch" {
			continue
		}
		if origin["resource_id"] == before.BatchID {
			from = Str(item, "snapshot_id")
		}
		if origin["resource_id"] == changed.BatchID {
			to = Str(item, "snapshot_id")
		}
	}
	if from == "" || to == "" {
		t.Fatal("could not resolve the exact retained batch publications", from, to)
	}
	cmp := f.do("GET", base+"compare?from_snapshot_id="+from+"&to_snapshot_id="+to+"&limit=1", nil, 0, true)
	if cmp.Code != 200 {
		t.Fatal(cmp.Code, cmp.Body.String())
	}
	page1 := decodeObject(t, cmp)
	changes := topologyItems(t, page1, "items")
	if len(changes) != 1 || page1["next_cursor"] == nil {
		t.Fatal("bounded comparison page did not continue over changed rows", page1)
	}
	cursor, _ := page1["next_cursor"].(string)
	cmp2 := f.do("GET", base+"compare?from_snapshot_id="+from+"&to_snapshot_id="+to+"&limit=1&cursor="+url.QueryEscape(cursor), nil, 0, true)
	if cmp2.Code != 200 {
		t.Fatal(cmp2.Code, cmp2.Body.String())
	}
	page2 := decodeObject(t, cmp2)
	changes2 := topologyItems(t, page2, "items")
	if len(changes2) == 0 {
		t.Fatal("comparison continuation returned no changed rows while pages remained")
	}
	if Str(changes2[0], "source_row_id") == Str(changes[0], "source_row_id") {
		t.Fatal("comparison continuation repeated the same changed row", changes2[0])
	}
	if Str(changes2[0], "kind") != "observation_changed" {
		t.Fatal("stable-key material change lost its classification", changes2[0])
	}
	var counts1, counts2 map[string]int
	if json.Unmarshal(Marshal(page1["counts"]), &counts1) != nil || json.Unmarshal(Marshal(page2["counts"]), &counts2) != nil {
		t.Fatal("comparison counts are not strict integers", page1["counts"], page2["counts"])
	}
	if counts1["observation_changed"] != 3 || counts1["added"] != 0 || counts1["unchanged"] != 0 {
		t.Fatal("comparison counts do not reflect the three material changes", counts1)
	}
	if fmt.Sprint(counts1) != fmt.Sprint(counts2) {
		t.Fatal("comparison counts drifted across cursor pages", counts1, counts2)
	}
}

func TestTopologyHistoryFiltersHiddenPublicationOriginsBeforeDisclosure(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/topology/history/"
	visibleBatch := topologyBatch(f.Profile, f.store.Clock(), 1)
	if r := f.ingestRaw(Marshal(visibleBatch)); r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	src := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors", Object{"name": "Hidden-site source", "kind": "telegraf", "site": "Hidden DC"}, 0, true)
	if src.Code != 201 {
		t.Fatal(src.Code, src.Body.String())
	}
	hiddenConnector := decodeObject(t, src)
	asset := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{"name": "Hidden observer", "type": "Switch", "source_id": "topology:hidden-observer", "connector_id": Str(hiddenConnector, "id"), "site": "Hidden DC"}, 0, true)
	if asset.Code != 201 {
		t.Fatal(asset.Code, asset.Body.String())
	}
	proposal := topologyProposal(Str(hiddenConnector, "id"), Str(decodeObject(t, asset), "id"), "hidden-observer")
	created := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/topology/profiles", proposal, 0, "hidden-site-profile")
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	hiddenProfile := decodeObject(t, created)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	approval := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/topology/profiles/"+Str(hiddenProfile, "id")+"/approve", Object{"reason": "Independent hidden-site fixture approval"}, Num(hiddenProfile, "version"), true)
	restore()
	if approval.Code != 200 {
		t.Fatal(approval.Code, approval.Body.String())
	}
	hiddenProfile = decodeObject(t, approval)
	hiddenBatch := topologyBatch(hiddenProfile, f.store.Clock(), 1)
	hiddenBatch.Observations[0].LocalChassis.Value = "hidden-observer"
	hiddenRaw := Marshal(hiddenBatch)
	hiddenIngest := httptest.NewRequest("POST", "/api/v1/ingest/"+Str(hiddenConnector, "id")+"/neighbors", bytes.NewReader(hiddenRaw))
	hiddenIngest.Header.Set("Content-Type", "application/json")
	hiddenIngest.Header.Set("Authorization", "Bearer "+Str(hiddenConnector, "credential_token"))
	hiddenIngestResponse := httptest.NewRecorder()
	f.s.ServeHTTP(hiddenIngestResponse, hiddenIngest)
	if hiddenIngestResponse.Code != 202 {
		t.Fatal(hiddenIngestResponse.Code, hiddenIngestResponse.Body.String())
	}
	allResponse := f.do("GET", base+"snapshots?limit=100", nil, 0, true)
	if allResponse.Code != 200 {
		t.Fatal(allResponse.Code, allResponse.Body.String())
	}
	var visibleGeneration, hiddenGeneration string
	for _, snapshot := range topologyItems(t, decodeObject(t, allResponse), "items") {
		origin, _ := snapshot["origin"].(map[string]any)
		if origin["kind"] == "batch" && origin["resource_id"] == visibleBatch.BatchID {
			visibleGeneration = Str(snapshot, "snapshot_id")
		}
		if origin["kind"] == "batch" && origin["resource_id"] == hiddenBatch.BatchID {
			hiddenGeneration = Str(snapshot, "snapshot_id")
		}
	}
	if visibleGeneration == "" || hiddenGeneration == "" {
		t.Fatal("administrator could not resolve exact fixture publications", visibleGeneration, hiddenGeneration)
	}
	var retainedVisibleLinkInHiddenCohort bool
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var visibleLink string
		for _, row := range tx.mem.Rows[CoreWorkspace]["topology_neighbor_links"] {
			if Str(row, "batch_id") == visibleBatch.BatchID {
				visibleLink = Str(row, "id")
			}
		}
		for _, generation := range tx.mem.Rows[CoreWorkspace]["topology_graph_generations"] {
			if Str(generation, "id") != hiddenGeneration {
				continue
			}
			var data map[string]any
			switch v := generation["data"].(type) {
			case Object:
				data = v
			case map[string]any:
				data = v
			default:
				t.Fatalf("topology publication has malformed data: %T", generation["data"])
			}
			switch ids := data["link_ids"].(type) {
			case []string:
				for _, rawID := range ids {
					if rawID == visibleLink && visibleLink != "" {
						retainedVisibleLinkInHiddenCohort = true
					}
				}
			case []any:
				for _, rawID := range ids {
					if rawID == visibleLink && visibleLink != "" {
						retainedVisibleLinkInHiddenCohort = true
					}
				}
			default:
				t.Fatalf("topology publication has malformed link cohort: %T", data["link_ids"])
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !retainedVisibleLinkInHiddenCohort {
		t.Fatal("fixture did not retain an unchanged visible observation in the hidden-origin cohort")
	}
	hiddenReader := ID()
	f.auth.mu.Lock()
	f.auth.Users[hiddenReader] = User{ID: hiddenReader, Name: "Visible-site reviewer", Username: "visible-history@local", Issuer: "local", Subject: hiddenReader, Active: true}
	f.auth.Memberships[hiddenReader] = []Membership{{ID: CoreWorkspace, Name: "Core network", Role: "lead", State: "active", Sites: []string{"Tripoli DC"}}}
	f.auth.mu.Unlock()
	restore = f.asUser(t, hiddenReader)
	visibleOnlyResponse := f.do("GET", base+"snapshots?limit=100", nil, 0, true)
	if visibleOnlyResponse.Code != 200 {
		restore()
		t.Fatal(visibleOnlyResponse.Code, visibleOnlyResponse.Body.String())
	}
	for _, snapshot := range topologyItems(t, decodeObject(t, visibleOnlyResponse), "items") {
		origin, _ := snapshot["origin"].(map[string]any)
		if origin["site"] != "Tripoli DC" || origin["resource_id"] == hiddenBatch.BatchID || origin["resource_id"] == Str(hiddenProfile, "id") {
			restore()
			t.Fatal("hidden-site publication origin leaked into an authorized history page", snapshot)
		}
	}
	if body := visibleOnlyResponse.Body.String(); strings.Contains(body, hiddenBatch.BatchID) || strings.Contains(body, Str(hiddenProfile, "id")) || strings.Contains(body, hiddenGeneration) {
		restore()
		t.Fatal("hidden publication identifiers leaked into history bytes")
	}
	direct := f.do("GET", base+"compare?from_snapshot_id="+visibleGeneration+"&to_snapshot_id="+hiddenGeneration+"&limit=50", nil, 0, true)
	if direct.Code == 200 {
		restore()
		t.Fatal("direct hidden-snapshot lookup bypassed origin authorization", direct.Body.String())
	}
	if body := direct.Body.String(); strings.Contains(body, hiddenBatch.BatchID) || strings.Contains(body, Str(hiddenProfile, "id")) {
		restore()
		t.Fatal("hidden publication identifiers leaked into a refused lookup")
	}
	restore()
}
