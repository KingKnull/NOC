package platform

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

const topologyLimitations = "Reported LLDP/CDP neighbors only. Poll freshness, relationship agreement and observation completeness are independent. These observations do not certify physical cables, interface inventory or device health. Native receive-only LLDP/CDP capture is supported. This graph does not include ARP/FDB discovery."

func topologyExactQuery(r *http.Request, allowed ...string) bool {
	for k, v := range r.URL.Query() {
		if len(v) != 1 {
			return false
		}
		known := false
		for _, a := range allowed {
			known = known || k == a
		}
		if !known {
			return false
		}
	}
	return true
}
func topologyDecode(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return topology.ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 32769))
	if e != nil || len(raw) > 32768 || !utf8.Valid(raw) {
		return topology.ErrInvalid
	}
	if evidence.Strict(raw, v) != nil {
		return topology.ErrInvalid
	}
	return nil
}

type topologyQuery struct {
	Site          string `json:"site"`
	RelationState string `json:"relation_state"`
	Freshness     string `json:"freshness"`
	Limit         int    `json:"limit"`
}

func (q topologyQuery) valid() bool {
	return len(q.Site) <= 128 && !strings.ContainsAny(q.Site, "\x00\r\n") && (q.RelationState == "" || q.RelationState == "one_sided" || q.RelationState == "reciprocal" || q.RelationState == "conflict" || q.RelationState == "unresolved") && (q.Freshness == "" || q.Freshness == "fresh" || q.Freshness == "stale" || q.Freshness == "unknown") && q.Limit >= 1 && q.Limit <= 100
}

type topologyCursor struct {
	Version       int           `json:"version"`
	Cohort        string        `json:"cohort"`
	Actor         string        `json:"actor"`
	Workspace     string        `json:"workspace"`
	AuthorityHash string        `json:"authority_hash"`
	Query         topologyQuery `json:"query"`
	Revision      int64         `json:"revision"`
	AsOf          time.Time     `json:"as_of"`
	ExpiresAt     time.Time     `json:"expires_at"`
	Offset        int           `json:"offset"`
}

func (s *Server) signTopologyCursor(c topologyCursor) string {
	raw := Marshal(c)
	h := hmac.New(sha256.New, s.topologyCursorKey)
	h.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func (s *Server) readTopologyCursor(raw string) (topologyCursor, error) {
	var c topologyCursor
	if len(raw) > 4096 {
		return c, ErrPageQuery
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return c, ErrPageQuery
	}
	b, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil {
		return c, ErrPageQuery
	}
	sig, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return c, ErrPageQuery
	}
	h := hmac.New(sha256.New, s.topologyCursorKey)
	h.Write(b)
	if !hmac.Equal(sig, h.Sum(nil)) || evidence.Strict(b, &c) != nil || c.Version != 1 || !validID.MatchString(c.Cohort) || !validID.MatchString(c.Actor) || !validID.MatchString(c.Workspace) || !inventoryHash.MatchString(c.AuthorityHash) || !c.Query.valid() || c.Offset < 0 || c.Offset > 1000 || c.Revision < 1 || c.AsOf.IsZero() || !c.ExpiresAt.Equal(c.AsOf.Add(10*time.Minute)) {
		return c, ErrPageQuery
	}
	return c, nil
}
func (s *Server) topologyCredentialState(ctx context.Context, t *Tx, id string) (Object, error) {
	if t.sql != nil {
		var hash string
		var active bool
		e := t.sql.QueryRow(ctx, "SELECT token_hash,active FROM connector_credentials WHERE workspace_id=$1 AND connector_id=$2 FOR SHARE", t.WS, id).Scan(&hash, &active)
		if errors.Is(e, pgx.ErrNoRows) {
			return Object{"active": false}, nil
		}
		if e != nil {
			return nil, e
		}
		return Object{"active": active, "hash": hash}, nil
	}
	s.mu.Lock()
	c, ok := s.credential[id]
	s.mu.Unlock()
	return Object{"active": ok && c.WS == t.WS, "hash": c.Hash}, nil
}

type topologyBinding struct {
	Profile, Asset Object
	Definition     topology.Definition
}

func (s *Server) topologyBindings(ctx context.Context, t *Tx, m Membership) (map[string]topologyBinding, string, error) {
	cs, e := t.topologyConnectorRows(ctx)
	if e != nil {
		return nil, "", e
	}
	bindings := map[string]topologyBinding{}
	authority := []Object{}
	for _, c := range cs {
		ps, e := topologyProfiles(c)
		if e != nil {
			return nil, "", e
		}
		if len(ps) == 0 {
			continue
		}
		credential, e := s.topologyCredentialState(ctx, t, Str(c, "id"))
		if e != nil {
			return nil, "", e
		}
		if credential["active"] != true {
			continue
		}
		for _, p := range ps {
			if Str(p, "state") != "approved" {
				continue
			}
			a, e := t.topologyProfileBinding(ctx, c, p, true)
			if errors.Is(e, ErrNotFound) {
				continue
			}
			if e != nil {
				return nil, "", e
			}
			d, e := topologyDefinition(p)
			if e != nil {
				return nil, "", e
			}
			bindings[Str(p, "id")] = topologyBinding{p, a, d}
			authority = append(authority, Object{"profile": p, "asset": Object{"id": a["id"], "name": a["name"], "site": a["site"], "connector_id": a["connector_id"]}, "credential": credential, "connector_state": c["state"]})
		}
	}
	if len(bindings) > 1000 {
		return nil, "", errTopologyCapacity
	}
	sort.Slice(authority, func(i, j int) bool {
		pi := authority[i]["profile"].(Object)
		pj := authority[j]["profile"].(Object)
		return Str(pi, "id") < Str(pj, "id")
	})
	sites := append([]string{}, m.Sites...)
	sort.Strings(sites)
	return bindings, HashToken(string(Marshal(Object{"workspace_id": t.WS, "role": m.Role, "state": m.State, "sites": sites, "sources": authority}))), nil
}
func (s *Server) topologyGenerationCurrent(ctx context.Context, t *Tx, p Principal, c topologyCursor) (Object, Membership, map[string]topologyBinding, error) {
	cm, e := t.topologyAuthority(ctx, p, nil, "read")
	if e != nil {
		return nil, cm, nil, e
	}
	if c.Actor != p.ID || c.Workspace != t.WS {
		return nil, cm, nil, ErrNotFound
	}
	if !c.ExpiresAt.After(t.now) {
		return nil, cm, nil, errTopologyExpired
	}
	if c.AsOf.After(t.now.Add(30 * time.Second)) {
		return nil, cm, nil, ErrPageQuery
	}
	rev, e := t.topologyRevision(ctx)
	if e != nil {
		return nil, cm, nil, e
	}
	if rev != c.Revision {
		return nil, cm, nil, errTopologyChanged
	}
	bindings, hash, e := s.topologyBindings(ctx, t, cm)
	if e != nil {
		return nil, cm, nil, e
	}
	if hash != c.AuthorityHash {
		return nil, cm, nil, errTopologyChanged
	}
	gen, e := t.topologyGet(ctx, "topology_graph_generations", c.Cohort)
	if e != nil {
		return nil, cm, nil, e
	}
	if Num(gen, "revision") != c.Revision {
		return nil, cm, nil, errTopologyChanged
	}
	return gen, cm, bindings, nil
}
func (t *Tx) topologyRender(ctx context.Context, gen Object, m Membership, bindings map[string]topologyBinding, q topologyQuery, at time.Time) ([]Object, []topology.Link, error) {
	var ids struct {
		LinkIDs []string `json:"link_ids"`
	}
	if json.Unmarshal(Marshal(gen["data"]), &ids) != nil || len(ids.LinkIDs) > 1000 {
		return nil, nil, topology.ErrInvalid
	}
	links, e := t.topologySelectedLinks(ctx, ids.LinkIDs)
	if e != nil {
		return nil, nil, e
	}
	byID := map[string]Object{}
	for _, o := range links {
		byID[Str(o, "id")] = o
	}
	// Resolve against all current typed bindings before applying the actor's sites.
	// Forbidden resolved and unknown neighbors produce identical opaque stubs.
	claims := map[string]map[string]Object{}
	for _, b := range bindings {
		for _, a := range b.Definition.LocalChassis {
			if claims[a.Key()] == nil {
				claims[a.Key()] = map[string]Object{}
			}
			claims[a.Key()][Str(b.Asset, "id")] = b.Asset
		}
	}
	reports := []topology.Report{}
	nodes := map[string]Object{}
	for _, id := range ids.LinkIDs {
		row := byID[id]
		if row == nil {
			return nil, nil, topology.ErrInvalid
		}
		b, ok := bindings[Str(row, "profile_id")]
		if !ok || Str(row, "profile_hash") != Str(b.Profile, "profile_hash") || !visible(m, b.Profile) || !visible(m, b.Asset) {
			continue
		}
		var o topology.Observation
		if json.Unmarshal(Marshal(row), &o) != nil {
			return nil, nil, topology.ErrInvalid
		}
		observed, e := topologyClock(row, "observed_at")
		if e != nil {
			return nil, nil, e
		}
		received, e := topologyClock(row, "received_at")
		if e != nil {
			return nil, nil, e
		}
		r := topology.Report{ID: id, ObserverAssetID: Str(b.Asset, "id"), Resolution: "unresolved", Observation: o, Evidence: topology.Evidence{BatchID: Str(row, "batch_id"), ItemOrdinal: int(Num(row, "item_ordinal"))}, ObservedAt: observed, ReceivedAt: received, Complete: row["complete"] == true, FreshnessSeconds: b.Definition.FreshnessSeconds}
		candidates := claims[o.RemoteChassis.Key()]
		var remote Object
		if len(candidates) == 1 {
			for _, a := range candidates {
				remote = a
			}
			if visible(m, remote) {
				r.RemoteAssetID, r.Resolution = Str(remote, "id"), "resolved"
			}
		} else if len(candidates) > 1 {
			allVisible := true
			for _, a := range candidates {
				allVisible = allVisible && visible(m, a)
			}
			if allVisible {
				r.Resolution = "ambiguous"
			}
		}
		if r.RemoteAssetID == "" {
			r.RemoteAssetID = "neighbor:" + HashToken(id+"/"+o.RemoteChassis.Key())
			nodes[r.RemoteAssetID] = Object{"id": r.RemoteAssetID, "kind": "unresolved", "label": o.RemoteChassis.Value}
		} else {
			nodes[r.RemoteAssetID] = Object{"id": r.RemoteAssetID, "kind": "asset", "asset_id": r.RemoteAssetID, "site": remote["site"], "label": remote["name"]}
		}
		nodes[r.ObserverAssetID] = Object{"id": r.ObserverAssetID, "kind": "asset", "asset_id": r.ObserverAssetID, "site": b.Asset["site"], "label": b.Asset["name"]}
		reports = append(reports, r)
	}
	reconciled := topology.Reconcile(reports, at)
	filtered := []topology.Link{}
	used := map[string]bool{}
	for _, l := range reconciled {
		// Site selection controls which observers are displayed, not which
		// already-authorized witnesses may establish their relationship. Current
		// principal/source visibility was enforced before reconciliation above.
		if (q.Site == "" || q.Site == Str(nodes[l.LocalNodeID], "site")) && (q.RelationState == "" || l.RelationState == q.RelationState) && (q.Freshness == "" || l.Freshness == q.Freshness) {
			filtered = append(filtered, l)
			used[l.LocalNodeID], used[l.RemoteNodeID] = true, true
		}
	}
	result := []Object{}
	for id := range used {
		result = append(result, nodes[id])
	}
	sort.Slice(result, func(i, j int) bool { return Str(result[i], "id") < Str(result[j], "id") })
	return result, filtered, nil
}
func topologyPageNodes(nodes []Object, links []topology.Link) []Object {
	used := map[string]bool{}
	for _, l := range links {
		used[l.LocalNodeID], used[l.RemoteNodeID] = true, true
	}
	out := []Object{}
	for _, n := range nodes {
		if used[Str(n, "id")] {
			out = append(out, n)
		}
	}
	return out
}
func (s *Server) topologyGraph(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	q := topologyQuery{Site: r.URL.Query().Get("site"), RelationState: r.URL.Query().Get("relation_state"), Freshness: r.URL.Query().Get("freshness"), Limit: 50}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil {
			topologyFailure(w, topology.ErrInvalid)
			return
		}
		q.Limit = n
	}
	for k := range r.URL.Query() {
		if k != "site" && k != "relation_state" && k != "freshness" && k != "limit" && k != "cursor" {
			topologyFailure(w, topology.ErrInvalid)
			return
		}
	}
	if !topologyExactQuery(r, "site", "relation_state", "freshness", "limit", "cursor") || !q.valid() {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	var c topologyCursor
	var e error
	raw := r.URL.Query().Get("cursor")
	if raw != "" {
		c, e = s.readTopologyCursor(raw)
		if e != nil || c.Query != q {
			topologyFailure(w, ErrPageQuery)
			return
		}
	}
	var out Object
	e = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var gen Object
		var cm Membership
		var bindings map[string]topologyBinding
		if raw == "" {
			cm, e = t.topologyAuthority(r.Context(), p, nil, "read")
			if e != nil {
				return e
			}
			var hash string
			bindings, hash, e = s.topologyBindings(r.Context(), t, cm)
			if e != nil {
				return e
			}
			rev, e := t.topologyRevision(r.Context())
			if e != nil {
				return e
			}
			gen, e = t.topologyCurrentGeneration(r.Context(), rev)
			if e != nil && !errors.Is(e, ErrNotFound) {
				return e
			}
			if gen == nil {
				if rev != 0 {
					return errTopologyChanged
				}
				out = Object{"generation_id": "", "revision": 0, "as_of": Stamp(t.now), "expires_at": Stamp(t.now.Add(10 * time.Minute)), "nodes": []Object{}, "links": []topology.Link{}, "next_cursor": nil, "total": 0, "limitations": topologyLimitations}
				return nil
			}
			c = topologyCursor{Version: 1, Cohort: Str(gen, "id"), Actor: p.ID, Workspace: m.ID, AuthorityHash: hash, Query: q, Revision: rev, AsOf: t.now.UTC(), ExpiresAt: t.now.UTC().Add(10 * time.Minute)}
		} else {
			gen, cm, bindings, e = s.topologyGenerationCurrent(r.Context(), t, p, c)
			if e != nil {
				return e
			}
		}
		nodes, links, e := t.topologyRender(r.Context(), gen, cm, bindings, q, c.AsOf)
		if e != nil {
			return e
		}
		if c.Offset > len(links) {
			return ErrPageQuery
		}
		end := c.Offset + q.Limit
		if end > len(links) {
			end = len(links)
		}
		page := links[c.Offset:end]
		base := c
		base.Offset = 0
		var next any
		if end < len(links) {
			more := c
			more.Offset = end
			next = s.signTopologyCursor(more)
		}
		out = Object{"generation_id": s.signTopologyCursor(base), "revision": c.Revision, "as_of": Stamp(c.AsOf), "expires_at": Stamp(c.ExpiresAt), "nodes": topologyPageNodes(nodes, page), "links": page, "next_cursor": next, "total": len(links), "limitations": topologyLimitations}
		return nil
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	if _, e = s.operationalStreamMembership(r.Context(), r, p, m.ID); e != nil {
		topologyFailure(w, ErrNotFound)
		return
	}
	respond(w, 200, out)
}
func (s *Server) topologyLinkDetail(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 1 || !topologyExactQuery(r, "generation_id") || r.URL.Query().Get("generation_id") == "" || !validID.MatchString(r.PathValue("id")) {
		topologyFailure(w, ErrPageQuery)
		return
	}
	c, e := s.readTopologyCursor(r.URL.Query().Get("generation_id"))
	if e != nil || c.Offset != 0 {
		topologyFailure(w, ErrPageQuery)
		return
	}
	var out Object
	e = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		gen, cm, b, e := s.topologyGenerationCurrent(r.Context(), t, p, c)
		if e != nil {
			return e
		}
		nodes, links, e := t.topologyRender(r.Context(), gen, cm, b, c.Query, c.AsOf)
		if e != nil {
			return e
		}
		for _, l := range links {
			if l.ID == r.PathValue("id") {
				out = Object{"generation_id": r.URL.Query().Get("generation_id"), "as_of": Stamp(c.AsOf), "link": l, "nodes": topologyPageNodes(nodes, []topology.Link{l})}
				return nil
			}
		}
		return ErrNotFound
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	if _, e = s.operationalStreamMembership(r.Context(), r, p, m.ID); e != nil {
		topologyFailure(w, ErrNotFound)
		return
	}
	respond(w, 200, out)
}
