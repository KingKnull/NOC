// NET-005 M2: scoped link graph queries (ADR-044).
//
// The graph is a bounded adjacency VIEW over three evidence streams that are
// never merged: operator/source link claims (M1), retained observed neighbor
// rows (LLDP/CDP acquisition) and governed VLAN membership entities (M3).
// Every edge keeps its origin and verbatim provenance. Nodes share a label only - label equality is
// representation, not topology inference - and absence of edges can never
// establish absence of links.
package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	linkGraphNodeLimit = 200
	linkGraphEdgeLimit = 500
)

func linkGraphEdgeID(origin, sourceID string) string {
	sum := sha256.Sum256([]byte(origin + "\x00" + sourceID))
	return "lge-" + hex.EncodeToString(sum[:])[:32]
}

func linkGraphPort(endpoint map[string]any) (index any, name string) {
	if value, ok := endpoint["if_index"]; ok && value != nil {
		index = Num(endpoint, "if_index")
	}
	return index, Str(endpoint, "if_name")
}

func linkGraphIdentity(raw any) (kind, value string) {
	identity, _ := raw.(map[string]any)
	if identity == nil {
		if object, ok := raw.(Object); ok {
			identity = object
		}
	}
	return Str(identity, "kind"), Str(identity, "value")
}

// buildLinkGraph assembles the bounded adjacency view. Claim edges, observed
// edges and VLAN membership edges are always separate entries: the same pair
// of devices can legitimately carry a claim edge, one or more observed edges
// and governed VLAN memberships, and none of them ever merge or overwrite
// each other. Retracted claims and retracted VLAN entities are history and do
// not appear. VLAN memberships target the representation node "vlan:<id>" so a
// VLAN has a native place in the graph; label equality is representation, not
// topology inference. Deterministic ordering throughout.
func buildLinkGraph(claims []Object, observed []Object, vlans []Object, device string, depth int, conflicts map[string][]string, vlanConflicts map[string][]string) ([]Object, []Object) {
	type edge struct {
		from, to string
		row      Object
	}
	edges := []edge{}
	add := func(from, to string, row Object) {
		if from == "" || to == "" || from == to {
			return
		}
		edges = append(edges, edge{from: from, to: to, row: row})
	}
	for _, claim := range claims {
		if Str(claim, "state") != "active" {
			continue
		}
		endpointA, _ := claim["endpoint_a"].(map[string]any)
		endpointB, _ := claim["endpoint_b"].(map[string]any)
		if endpointA == nil {
			endpointA, _ = claim["endpoint_a"].(Object)
		}
		if endpointB == nil {
			endpointB, _ = claim["endpoint_b"].(Object)
		}
		if endpointA == nil || endpointB == nil {
			continue
		}
		aIndex, aName := linkGraphPort(endpointA)
		bIndex, bName := linkGraphPort(endpointB)
		ids := conflicts[Str(claim, "id")]
		if ids == nil {
			ids = []string{}
		}
		add(Str(endpointA, "device"), Str(endpointB, "device"), Object{
			"edge_id": linkGraphEdgeID("claim", Str(claim, "id")), "origin": "claim",
			"kind": Str(claim, "kind"), "name": Str(claim, "name"), "provider": Str(claim, "provider"),
			"from_device": Str(endpointA, "device"), "from_if_index": aIndex, "from_if_name": aName,
			"to_device": Str(endpointB, "device"), "to_if_index": bIndex, "to_if_name": bName,
			"source": Str(claim, "source"), "source_ref": Str(claim, "source_ref"),
			"observed_at": Str(claim, "observed_at"),
			"conflict":    len(ids) > 0, "conflicting_ids": ids,
			"source_ids": []string{Str(claim, "id")},
		})
	}
	for _, row := range observed {
		fromKind, fromValue := linkGraphIdentity(row["local_chassis"])
		toKind, toValue := linkGraphIdentity(row["remote_chassis"])
		_, fromPort := linkGraphIdentity(row["local_port"])
		_, toPort := linkGraphIdentity(row["remote_port"])
		if fromValue == "" || toValue == "" {
			continue
		}
		add(fromValue, toValue, Object{
			"edge_id": linkGraphEdgeID("observed", Str(row, "id")), "origin": "observed",
			"kind": "neighbor", "protocol": Str(row, "protocol"),
			"from_device": fromValue, "from_kind": fromKind, "from_if_name": fromPort,
			"to_device": toValue, "to_kind": toKind, "to_if_name": toPort,
			"source_row_id": Str(row, "source_row_id"), "profile_id": Str(row, "profile_id"),
			"batch_id": Str(row, "batch_id"), "observer_asset_id": Str(row, "observer_asset_id"),
			"connector_id": Str(row, "connector_id"), "site": Str(row, "site"),
			"observed_at": Str(row, "observed_at"),
			"source_ids":  []string{Str(row, "id")},
		})
	}
	for _, vlan := range vlans {
		if Str(vlan, "state") != "active" {
			continue
		}
		label := Str(vlan, "device")
		vlanID := Num(vlan, "vlan_id")
		if label == "" || vlanID < 1 || vlanID > 4094 {
			continue
		}
		var index any
		if value, ok := vlan["if_index"]; ok && value != nil {
			index = Num(vlan, "if_index")
		}
		ids := vlanConflicts[Str(vlan, "id")]
		if ids == nil {
			ids = []string{}
		}
		add(label, "vlan:"+strconv.FormatInt(vlanID, 10), Object{
			"edge_id": linkGraphEdgeID("vlan", Str(vlan, "id")), "origin": "vlan",
			"kind": "vlan_membership", "name": Str(vlan, "name"), "vlan_id": vlanID,
			"from_device": label, "from_if_index": index, "from_if_name": Str(vlan, "if_name"),
			"to_device": "vlan:" + strconv.FormatInt(vlanID, 10),
			"source":    Str(vlan, "source"), "source_ref": Str(vlan, "source_ref"),
			"observed_at": Str(vlan, "observed_at"),
			"conflict":    len(ids) > 0, "conflicting_ids": ids,
			"source_ids": []string{Str(vlan, "id")},
		})
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].row["edge_id"] != edges[j].row["edge_id"] {
			return Str(edges[i].row, "edge_id") < Str(edges[j].row, "edge_id")
		}
		return Str(edges[i].row, "origin") < Str(edges[j].row, "origin")
	})
	adjacency := map[string][]string{}
	for _, e := range edges {
		adjacency[e.from] = append(adjacency[e.from], e.to)
		adjacency[e.to] = append(adjacency[e.to], e.from)
	}
	for label := range adjacency {
		sort.Strings(adjacency[label])
	}
	visited := map[string]int{}
	queue := []string{}
	if device != "" {
		visited[device] = 0
		queue = append(queue, device)
	} else {
		for _, e := range edges {
			if _, ok := visited[e.from]; !ok {
				visited[e.from] = 0
				queue = append(queue, e.from)
			}
			if _, ok := visited[e.to]; !ok {
				visited[e.to] = 0
				queue = append(queue, e.to)
			}
		}
		sort.Strings(queue)
	}
	for len(queue) > 0 && len(visited) <= linkGraphNodeLimit {
		label := queue[0]
		queue = queue[1:]
		next := visited[label] + 1
		if device != "" && next > depth {
			continue
		}
		for _, neighbor := range adjacency[label] {
			if _, ok := visited[neighbor]; !ok && len(visited) < linkGraphNodeLimit {
				visited[neighbor] = next
				queue = append(queue, neighbor)
			}
		}
	}
	nodeRows := map[string]Object{}
	for _, e := range edges {
		for _, side := range []struct{ device, kind, port, indexKey string }{
			{e.from, Str(e.row, "from_kind"), Str(e.row, "from_if_name"), "from_if_index"},
			{e.to, Str(e.row, "to_kind"), Str(e.row, "to_if_name"), "to_if_index"},
		} {
			if _, keep := visited[side.device]; !keep {
				continue
			}
			node := nodeRows[side.device]
			if node == nil {
				node = Object{"device": side.device, "origins": []string{}, "ports": []string{}, "kinds": []string{}, "sites": []string{}}
			}
			node["origins"] = appendUnique(node["origins"], Str(e.row, "origin"))
			if side.port != "" {
				node["ports"] = appendUnique(node["ports"], side.port)
			}
			if side.kind != "" {
				node["kinds"] = appendUnique(node["kinds"], side.kind)
			}
			if site := Str(e.row, "site"); site != "" {
				node["sites"] = appendUnique(node["sites"], site)
			}
			if index := e.row[side.indexKey]; index != nil {
				node["ports"] = appendUnique(node["ports"], "if#"+strconv.FormatInt(Num(e.row, side.indexKey), 10))
			}
			nodeRows[side.device] = node
		}
	}
	nodes := []Object{}
	for _, node := range nodeRows {
		sort.Strings(node["origins"].([]string))
		sort.Strings(node["ports"].([]string))
		sort.Strings(node["kinds"].([]string))
		sort.Strings(node["sites"].([]string))
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool { return Str(nodes[i], "device") < Str(nodes[j], "device") })
	if len(nodes) > linkGraphNodeLimit {
		nodes = nodes[:linkGraphNodeLimit]
	}
	rows := []Object{}
	for _, e := range edges {
		if _, from := visited[e.from]; !from {
			continue
		}
		if _, to := visited[e.to]; !to {
			continue
		}
		rows = append(rows, e.row)
	}
	if len(rows) > linkGraphEdgeLimit {
		rows = rows[:linkGraphEdgeLimit]
	}
	return nodes, rows
}

func appendUnique(values any, value string) []string {
	list, _ := values.([]string)
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func (s *Server) linkGraph(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	device := r.URL.Query().Get("device")
	depth := 2
	if raw := r.URL.Query().Get("depth"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 3 {
			snmpFailure(w, errSNMPInput)
			return
		}
		depth = v
	}
	if len(device) > 128 || strings.ContainsAny(device, "\x00\r\n") {
		snmpFailure(w, errSNMPInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		claims, err := t.discoveryRows(r.Context(), "link_claims")
		if err != nil {
			return err
		}
		observed, err := t.topologyLatestLinks(r.Context())
		if err != nil {
			return err
		}
		vlans, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		nodes, edges := buildLinkGraph(claims, observed, vlans, device, depth, linkClaimConflicts(claims), vlanEntityConflicts(vlans))
		var focus any
		if device != "" {
			focus = device
		}
		out = Object{
			"workspace_id": t.WS, "device": focus, "depth": depth,
			"nodes": nodes, "edges": edges,
			"node_limit": linkGraphNodeLimit, "edge_limit": linkGraphEdgeLimit,
			"limitations": "Claims, observed adjacency and VLAN memberships are never merged: every edge keeps its origin and verbatim provenance. Nodes are representation keys ('vlan:<id>' for VLANs); label equality is not topology inference. Bounded view; absence of edges cannot establish absence of links.",
		}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}
