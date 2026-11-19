package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"noc.local/platform/internal/topology"
)

func graphClaim(id, name, state, aDevice string, aIndex int64, bDevice string, bIndex int64) Object {
	ai, bi := aIndex, bIndex
	return Object{
		"id": id, "kind": "cable", "name": name, "state": state,
		"endpoint_a": Object{"device": aDevice, "if_index": ai, "if_name": ""},
		"endpoint_b": Object{"device": bDevice, "if_index": bi, "if_name": ""},
		"source":     "manual", "observed_at": "2026-11-19T10:00:00Z",
	}
}

func graphRow(id, sourceRow, from, fromPort, to, toPort, at string) Object {
	return Object{
		"id": id, "source_row_id": sourceRow, "protocol": "lldp",
		"local_chassis":  Object{"kind": "local", "value": from},
		"local_port":     Object{"kind": "interface_name", "value": fromPort},
		"remote_chassis": Object{"kind": "local", "value": to},
		"remote_port":    Object{"kind": "interface_name", "value": toPort},
		"profile_id":     "profile-1", "batch_id": "batch-1", "observer_asset_id": "observer-1",
		"connector_id": "connector-1", "site": "Core", "observed_at": at,
	}
}

func graphVlan(id string, vlanID int64, name, state, device string, index int64) Object {
	return Object{
		"id": id, "vlan_id": vlanID, "name": name, "state": state,
		"device": device, "if_index": index, "if_name": "",
		"source": "manual", "observed_at": "2026-11-19T10:00:00Z",
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestBuildLinkGraphKeepsClaimAndObservedEdgesDistinct(t *testing.T) {
	claims := []Object{
		graphClaim("claim-1", "Cable-1", "active", "device-a", 10, "device-b", 3),
		graphClaim("claim-2", "Cable-2", "active", "device-b", 4, "device-c", 7),
		graphClaim("claim-3", "Cable-gone", "retracted", "device-c", 8, "device-d", 9),
	}
	observed := []Object{
		graphRow("row-1", "row:1", "observer-a", "Eth0", "device-a", "Gi0/1", "2026-11-19T09:00:00Z"),
		graphRow("row-2", "row:2", "device-a", "Gi0/1", "device-b", "Eth0", "2026-11-19T09:05:00Z"),
	}
	conflicts := map[string][]string{"claim-1": {"claim-x"}}
	vlans := []Object{
		graphVlan("vlan-1", 100, "voice", "active", "device-a", 10),
		graphVlan("vlan-2", 100, "data", "active", "device-c", 7),
		graphVlan("vlan-3", 200, "guest", "retracted", "device-a", 11),
	}
	vlanConflicts := map[string][]string{"vlan-1": {"vlan-2"}, "vlan-2": {"vlan-1"}}
	nodes, edges := buildLinkGraph(claims, observed, vlans, "device-a", 2, conflicts, vlanConflicts)
	// The retracted claim and retracted VLAN entity are history and
	// contribute no edge; the claim, the observation and the membership of
	// the same pair stay separate entries.
	origins := map[string]string{}
	for _, raw := range edges {
		row := raw
		origins[Str(row, "edge_id")] = Str(row, "origin")
		if Str(row, "origin") == "claim" {
			if row["observed_at"] != "2026-11-19T10:00:00Z" {
				t.Fatal("claim clocks must ride along verbatim", row)
			}
			if Str(row, "name") == "Cable-gone" {
				t.Fatal("retracted claims never appear in the graph", row)
			}
			if Str(row, "name") == "Cable-1" && row["conflict"] != true {
				t.Fatal("claim conflict annotation must survive into the graph", row)
			}
			if Str(row, "name") == "Cable-2" && row["conflict"] != false {
				t.Fatal("only disagreeing claims carry the conflict marker", row)
			}
		} else if Str(row, "origin") == "vlan" {
			if Str(row, "kind") != "vlan_membership" || row["observed_at"] != "2026-11-19T10:00:00Z" {
				t.Fatal("vlan edges carry membership kind and verbatim clocks", row)
			}
			if Str(row, "name") == "guest" {
				t.Fatal("retracted vlan entities never appear in the graph", row)
			}
			if row["conflict"] != true {
				t.Fatal("vlan name disagreements must survive into the graph", row)
			}
		} else if Str(row, "origin") != "observed" {
			t.Fatal("every edge must declare its origin", row)
		}
	}
	if len(edges) != 6 {
		t.Fatalf("two claim, two observed and two vlan edges expected, got %d", len(edges))
	}
	// Depth 2 from device-a reaches device-c via claim-2 and vlan:100 via the
	// membership edge; device-d is only reachable through the retracted claim
	// and never appears.
	seen := map[string]bool{}
	for _, raw := range nodes {
		seen[Str(raw, "device")] = true
	}
	if !seen["device-a"] || !seen["device-b"] || !seen["device-c"] || !seen["observer-a"] || !seen["vlan:100"] || seen["device-d"] {
		t.Fatal("bounded traversal reached the wrong set", seen)
	}
	// Nodes record which origins named them; label equality merges the node
	// only. device-a is named by a claim, an observation and a membership.
	for _, raw := range nodes {
		if Str(raw, "device") == "device-a" {
			origins := raw["origins"].([]string)
			if len(origins) != 3 || origins[0] != "claim" || origins[1] != "observed" || origins[2] != "vlan" {
				t.Fatal("nodes must record their naming origins", raw)
			}
		}
	}
	// Depth 1 keeps only the first hop (vlan:100 is one hop from device-a).
	shallowNodes, shallowEdges := buildLinkGraph(claims, observed, vlans, "device-a", 1, nil, nil)
	shallow := map[string]bool{}
	for _, raw := range shallowNodes {
		shallow[Str(raw, "device")] = true
	}
	if !shallow["device-a"] || !shallow["device-b"] || !shallow["vlan:100"] || shallow["device-c"] || len(shallowEdges) != 4 {
		t.Fatal("depth bounding is wrong", shallow, len(shallowEdges))
	}
	// No device focus returns the whole bounded graph including the observer.
	allNodes, allEdges := buildLinkGraph(claims, observed, vlans, "", 2, nil, nil)
	if len(allNodes) != 5 || len(allEdges) != 6 {
		t.Fatal("the unfocused view must carry every live edge", len(allNodes), len(allEdges))
	}
	// An unknown device yields an empty view, never a fabricated one.
	noneNodes, noneEdges := buildLinkGraph(claims, observed, vlans, "device-zzz", 3, nil, nil)
	if len(noneNodes) != 0 || len(noneEdges) != 0 {
		t.Fatal("absence must stay absence", noneNodes, noneEdges)
	}
	// Deterministic across input order.
	reorderedNodes, reorderedEdges := buildLinkGraph([]Object{claims[1], claims[2], claims[0]}, []Object{observed[1], observed[0]}, []Object{vlans[2], vlans[0], vlans[1]}, "device-a", 2, map[string][]string{"claim-1": {"claim-x"}}, vlanConflicts)
	if !equalJSON(nodes, reorderedNodes) || !equalJSON(edges, reorderedEdges) {
		t.Fatal("graph assembly must be deterministic")
	}
}

func equalJSON(a, b []Object) bool {
	return string(Marshal(a)) == string(Marshal(b))
}

func TestLinkGraphWorkflowServesClaimAndObservedAdjacency(t *testing.T) {
	f := newTopologyFixture(t)
	claimsBase := "/api/v1/workspaces/" + CoreWorkspace + "/link-claims"
	body := linkClaimFixtureBody("cable", "Cable-x", "core-sw", 12, "Gi0/12", "edge-sw", 4, "Eth0/4")
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", claimsBase, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("Idempotency-Key", "graph-claim-1")
	r.AddCookie(f.cookie)
	r.Header.Set("X-CSRF-Token", f.user.CSRF)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// A governed VLAN membership joins the graph as its own origin.
	vlanRaw, _ := json.Marshal(vlanEntityBody{
		VlanID: 200, Name: "guest", Device: "core-sw", IfIndex: int64Ptr(12), IfName: "Gi0/12",
		Source: "manual", ObservedAt: "2026-11-19T10:00:00Z", Reason: "VLAN carried on uplink",
	})
	vr := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/vlan-entities", bytes.NewReader(vlanRaw))
	vr.Header.Set("Content-Type", "application/json")
	vr.Header.Set("Origin", "http://noc.test")
	vr.Header.Set("Idempotency-Key", "graph-vlan-1")
	vr.AddCookie(f.cookie)
	vr.Header.Set("X-CSRF-Token", f.user.CSRF)
	vw := httptest.NewRecorder()
	f.s.ServeHTTP(vw, vr)
	if vw.Code != 201 {
		t.Fatal(vw.Code, vw.Body.String())
	}
	batch := topologyBatch(f.Profile, f.store.Clock(), 1)
	// The observer chassis must stay a profile-declared alias; the remote end
	// anchors the observed adjacency at core-sw for the graph query.
	batch.Observations[0].RemoteChassis = topology.Identity{Kind: "local", Value: "core-sw"}
	batch.Observations[0].RemotePort = topology.Identity{Kind: "interface_name", Value: "Gi0/12"}
	resp := f.ingestRaw(Marshal(batch))
	if resp.Code != 202 && resp.Code != 200 {
		t.Fatal(resp.Code, resp.Body.String())
	}
	resp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/link-graph?device=core-sw&depth=3", nil, 0, true)
	if resp.Code != 200 {
		t.Fatal(resp.Code, resp.Body.String())
	}
	graph := decodeObject(t, resp)
	if Str(graph, "device") != "core-sw" || Num(graph, "depth") != 3 || Str(graph, "workspace_id") != CoreWorkspace {
		t.Fatal("graph envelope", graph)
	}
	origins := map[string]bool{}
	devices := map[string]bool{}
	for _, raw := range graph["edges"].([]any) {
		row := Object(raw.(map[string]any))
		origins[Str(row, "origin")] = true
		devices[Str(row, "from_device")] = true
		devices[Str(row, "to_device")] = true
	}
	if !origins["claim"] || !origins["observed"] || !origins["vlan"] {
		t.Fatal("the graph must serve all evidence streams without merging them", graph)
	}
	if !devices["edge-sw"] || !devices["observer-a"] || !devices["vlan:200"] {
		t.Fatal("both neighbors of core-sw and the VLAN node must be reachable", devices)
	}
}
