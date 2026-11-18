package platform

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

const topologyHistoryDomain = "aether.topology.observation-history.v1\x00"
const topologyHistoryLimitations = "Retained source observations, not a historical rendered graph. Publication revision orders snapshots; recorded timestamps may tie or regress and are not exact commit/network times. Missing selected rows, TTL zero, age and incomplete batches do not prove physical link removal, device failure or neighbor absence. Counts include currently authorized observations only."

type topologyHistoryQuery struct {
	Site           string `json:"site"`
	ConnectorID    string `json:"connector_id"`
	Limit          int    `json:"limit"`
	FromSnapshotID string `json:"from_snapshot_id"`
	ToSnapshotID   string `json:"to_snapshot_id"`
}

func (q topologyHistoryQuery) valid(mode string) bool {
	if len(q.Site) > 128 || !utf8.ValidString(q.Site) || strings.IndexFunc(q.Site, unicode.IsControl) >= 0 || q.ConnectorID != "" && !validID.MatchString(q.ConnectorID) || q.Limit < 1 || q.Limit > 100 {
		return false
	}
	return mode == "snapshots" && q.FromSnapshotID == "" && q.ToSnapshotID == "" || mode == "compare" && validID.MatchString(q.FromSnapshotID) && validID.MatchString(q.ToSnapshotID)
}

type topologyHistoryCursor struct {
	Version        int                  `json:"version"`
	Mode           string               `json:"mode"`
	Actor          string               `json:"actor"`
	Workspace      string               `json:"workspace"`
	AuthorityHash  string               `json:"authority_hash"`
	Query          topologyHistoryQuery `json:"query"`
	UpperRevision  int64                `json:"upper_revision"`
	BeforeRevision int64                `json:"before_revision"`
	Offset         int                  `json:"offset"`
	IssuedAt       time.Time            `json:"issued_at"`
	ExpiresAt      time.Time            `json:"expires_at"`
}

func (s *Server) signTopologyHistoryCursor(c topologyHistoryCursor) string {
	raw := Marshal(c)
	h := hmac.New(sha256.New, s.topologyCursorKey)
	h.Write([]byte(topologyHistoryDomain))
	h.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (s *Server) readTopologyHistoryCursor(raw string) (topologyHistoryCursor, error) {
	var c topologyHistoryCursor
	if len(raw) > 4096 {
		return c, ErrPageQuery
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return c, ErrPageQuery
	}
	body, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil {
		return c, ErrPageQuery
	}
	sig, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return c, ErrPageQuery
	}
	h := hmac.New(sha256.New, s.topologyCursorKey)
	h.Write([]byte(topologyHistoryDomain))
	h.Write(body)
	if !hmac.Equal(sig, h.Sum(nil)) || evidence.Strict(body, &c) != nil || c.Version != 1 || !validID.MatchString(c.Actor) || !validID.MatchString(c.Workspace) || !inventoryHash.MatchString(c.AuthorityHash) || !c.Query.valid(c.Mode) || c.UpperRevision < 1 || c.BeforeRevision < 0 || c.BeforeRevision > c.UpperRevision || c.Offset < 0 || c.Offset > 2000 || c.IssuedAt.IsZero() || !c.ExpiresAt.Equal(c.IssuedAt.Add(10*time.Minute)) || c.Mode == "snapshots" && (c.BeforeRevision < 1 || c.Offset != 0) || c.Mode == "compare" && c.BeforeRevision != 0 {
		return c, ErrPageQuery
	}
	return c, nil
}

func topologyHistoryRequest(r *http.Request, mode string) (topologyHistoryQuery, bool) {
	q := topologyHistoryQuery{Site: r.URL.Query().Get("site"), ConnectorID: r.URL.Query().Get("connector_id"), Limit: 50, FromSnapshotID: r.URL.Query().Get("from_snapshot_id"), ToSnapshotID: r.URL.Query().Get("to_snapshot_id")}
	allowed := []string{"site", "connector_id", "limit", "cursor"}
	if mode == "compare" {
		allowed = append(allowed, "from_snapshot_id", "to_snapshot_id")
	}
	if !topologyExactQuery(r, allowed...) {
		return q, false
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil {
			return q, false
		}
		q.Limit = n
	}
	return q, q.valid(mode)
}

func (s *Server) topologyHistoryAuthority(ctx context.Context, t *Tx, m Membership, bindings map[string]topologyHistoryBinding) (string, error) {
	ids := make([]string, 0, len(bindings))
	for id := range bindings {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rows := []Object{}
	credentials := map[string]Object{}
	for _, id := range ids {
		b := bindings[id]
		connector := Str(b.Connector, "id")
		cred, ok := credentials[connector]
		if !ok {
			var e error
			cred, e = s.topologyCredentialState(ctx, t, connector)
			if e != nil {
				return "", e
			}
			credentials[connector] = cred
		}
		rows = append(rows, Object{"profile": b.Profile, "connector": b.Connector, "asset": b.Asset, "credential": cred})
	}
	sites := append([]string{}, m.Sites...)
	sort.Strings(sites)
	return HashToken(string(Marshal(Object{"workspace_id": t.WS, "role": m.Role, "state": m.State, "sites": sites, "sources": rows}))), nil
}

func sameTopologyHistoryMembership(a, b Membership) bool {
	if a.ID != b.ID || a.Role != b.Role || a.State != b.State || len(a.Sites) != len(b.Sites) {
		return false
	}
	x, y := append([]string{}, a.Sites...), append([]string{}, b.Sites...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func (s *Server) topologyHistoryPostRead(r *http.Request, p Principal, expected Membership, hash string) error {
	current, e := s.operationalStreamMembership(r.Context(), r, p, expected.ID)
	if e != nil {
		return ErrNotFound
	}
	if !sameTopologyHistoryMembership(current, expected) {
		return errTopologyChanged
	}
	e = s.Store.With(r.Context(), expected.ID, func(t *Tx) error {
		m, e := t.topologyAuthority(r.Context(), p, nil, "read")
		if e != nil {
			return e
		}
		if !sameTopologyHistoryMembership(m, expected) {
			return errTopologyChanged
		}
		bindings, e := t.topologyHistoryBindings(r.Context(), m)
		if e != nil {
			return e
		}
		now, e := s.topologyHistoryAuthority(r.Context(), t, m, bindings)
		if e != nil {
			return e
		}
		if now != hash {
			return errTopologyChanged
		}
		return nil
	})
	if e != nil {
		return e
	}
	current, e = s.operationalStreamMembership(r.Context(), r, p, expected.ID)
	if e != nil {
		return ErrNotFound
	}
	if !sameTopologyHistoryMembership(current, expected) {
		return errTopologyChanged
	}
	return nil
}

func topologyHistoryFailure(w http.ResponseWriter, e error) {
	if errors.Is(e, errTopologyExpired) {
		problem(w, 410, "topology_history_expired", "This history page expired. Start a new read of the same retained snapshots.")
		return
	}
	if errors.Is(e, errTopologyChanged) {
		problem(w, 409, "topology_history_changed", "Current history visibility changed. Refresh the retained observation view.")
		return
	}
	topologyFailure(w, e)
}

func (s *Server) topologyHistoryContext(ctx context.Context, t *Tx, p Principal, c *topologyHistoryCursor) (Membership, map[string]topologyHistoryBinding, error) {
	m, e := t.topologyAuthority(ctx, p, nil, "read")
	if e != nil {
		return m, nil, e
	}
	bindings, e := t.topologyHistoryBindings(ctx, m)
	if e != nil {
		return m, nil, e
	}
	hash, e := s.topologyHistoryAuthority(ctx, t, m, bindings)
	if e != nil {
		return m, nil, e
	}
	if c.Actor != "" {
		if c.Actor != p.ID || c.Workspace != t.WS {
			return m, nil, ErrNotFound
		}
		if !c.ExpiresAt.After(t.now) {
			return m, nil, errTopologyExpired
		}
		if c.IssuedAt.After(t.now.Add(30 * time.Second)) {
			return m, nil, ErrPageQuery
		}
		if c.AuthorityHash != hash {
			return m, nil, errTopologyChanged
		}
	} else {
		c.Version = 1
		c.Actor = p.ID
		c.Workspace = t.WS
		c.AuthorityHash = hash
		c.IssuedAt = t.now.UTC()
		c.ExpiresAt = c.IssuedAt.Add(10 * time.Minute)
	}
	return m, bindings, nil
}

func topologyHistorySnapshot(gen Object) (Object, error) {
	if !validID.MatchString(Str(gen, "id")) || Num(gen, "revision") < 1 {
		return nil, topology.ErrInvalid
	}
	at, e := topologyClock(gen, "as_of")
	if e != nil {
		return nil, e
	}
	var origin struct {
		Kind       string `json:"kind"`
		ResourceID string `json:"resource_id"`
		Site       string `json:"site"`
	}
	if evidence.Strict(Marshal(gen["origin"]), &origin) != nil || (origin.Kind != "batch" && origin.Kind != "profile") || !validID.MatchString(origin.ResourceID) || !textBound(origin.Site, 128) {
		return nil, topology.ErrInvalid
	}
	return Object{"snapshot_id": gen["id"], "revision": gen["revision"], "recorded_at": Stamp(at), "origin": gen["origin"]}, nil
}

func (s *Server) topologyHistorySnapshots(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	q, ok := topologyHistoryRequest(r, "snapshots")
	if !ok {
		topologyHistoryFailure(w, topology.ErrInvalid)
		return
	}
	c := topologyHistoryCursor{Mode: "snapshots", Query: q}
	raw := r.URL.Query().Get("cursor")
	if raw != "" {
		var e error
		c, e = s.readTopologyHistoryCursor(raw)
		if e != nil || c.Mode != "snapshots" || c.Query != q {
			topologyHistoryFailure(w, ErrPageQuery)
			return
		}
	}
	var out Object
	var cm Membership
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var bindings map[string]topologyHistoryBinding
		var e error
		cm, bindings, e = s.topologyHistoryContext(r.Context(), t, p, &c)
		if e != nil {
			return e
		}
		rows, e := t.topologyHistoryGenerationPage(r.Context(), cm, bindings, q.Site, q.ConnectorID, c.UpperRevision, c.BeforeRevision, q.Limit+1)
		if e != nil {
			return e
		}
		items := []Object{}
		if raw == "" && len(rows) > 0 {
			c.UpperRevision = Num(rows[0], "revision")
		}
		more := len(rows) > q.Limit
		if more {
			rows = rows[:q.Limit]
		}
		for _, row := range rows {
			snapshot, e := topologyHistorySnapshot(row)
			if e != nil {
				return e
			}
			items = append(items, snapshot)
		}
		var next any
		if more {
			c.BeforeRevision = Num(rows[len(rows)-1], "revision")
			next = s.signTopologyHistoryCursor(c)
		}
		out = Object{"schema_version": 1, "items": items, "limit": q.Limit, "as_of": Stamp(c.IssuedAt), "expires_at": Stamp(c.ExpiresAt), "next_cursor": next, "limitations": topologyHistoryLimitations}
		return nil
	})
	if e == nil {
		e = s.topologyHistoryPostRead(r, p, cm, c.AuthorityHash)
	}
	if e != nil {
		topologyHistoryFailure(w, e)
		return
	}
	respond(w, 200, out)
}

func (t *Tx) topologyHistoryObservations(ctx context.Context, gen Object, m Membership, bindings map[string]topologyHistoryBinding, q topologyHistoryQuery) (map[string]Object, error) {
	var cohort struct {
		LinkIDs []string `json:"link_ids"`
	}
	if evidence.Strict(Marshal(gen["data"]), &cohort) != nil || cohort.LinkIDs == nil || len(cohort.LinkIDs) > 1000 {
		return nil, topology.ErrInvalid
	}
	ids := map[string]bool{}
	for _, id := range cohort.LinkIDs {
		if !validID.MatchString(id) || ids[id] {
			return nil, topology.ErrInvalid
		}
		ids[id] = true
	}
	rows, e := t.topologyHistorySelectedLinks(ctx, cohort.LinkIDs)
	if e != nil {
		return nil, e
	}
	if len(rows) != len(cohort.LinkIDs) {
		return nil, topology.ErrInvalid
	}
	out := map[string]Object{}
	seen := map[string]bool{}
	for _, row := range rows {
		if !ids[Str(row, "id")] || seen[Str(row, "id")] {
			return nil, topology.ErrInvalid
		}
		seen[Str(row, "id")] = true
		b, visibleProfile := bindings[Str(row, "profile_id")]
		if !visibleProfile {
			continue
		}
		if !visible(m, row) || q.Site != "" && q.Site != Str(row, "site") || q.ConnectorID != "" && q.ConnectorID != Str(row, "connector_id") {
			continue
		}
		d, e := topologyDefinition(b.Profile)
		if e != nil || Str(row, "profile_hash") != topologyHash(d) || Str(row, "connector_id") != d.ConnectorID || Str(row, "observer_asset_id") != d.ObserverAssetID || Str(row, "site") != d.Site || Num(row, "profile_version") < 1 || Num(row, "profile_version") > 3 || !inventoryHash.MatchString(Str(row, "payload_hash")) || !validID.MatchString(Str(row, "batch_id")) || Num(row, "item_ordinal") < 0 || Num(row, "item_ordinal") > 99 {
			return nil, topology.ErrInvalid
		}
		observation := Object{}
		for _, key := range []string{"source_row_id", "protocol", "local_chassis", "local_port", "remote_chassis", "remote_port", "ttl_seconds", "age_seconds"} {
			if value, exists := row[key]; exists {
				observation[key] = value
			}
		}
		var parsed topology.Observation
		if evidence.Strict(Marshal(observation), &parsed) != nil || !bytes.Equal(Marshal(observation), Marshal(row["original_observation"])) {
			return nil, topology.ErrInvalid
		}
		observed, e := topologyClock(row, "observed_at")
		if e != nil {
			return nil, e
		}
		received, e := topologyClock(row, "received_at")
		if e != nil {
			return nil, e
		}
		complete, ok := row["complete"].(bool)
		if !ok {
			return nil, topology.ErrInvalid
		}
		batch := topology.Batch{SchemaVersion: 1, BatchID: Str(row, "batch_id"), ProfileHash: Str(row, "profile_hash"), ObservedAt: observed, Complete: complete, Observations: []topology.Observation{parsed}}
		if batch.Validate(d, observed) != nil {
			return nil, topology.ErrInvalid
		}
		key := Str(row, "profile_id") + "/" + parsed.SourceRowID
		if out[key] != nil {
			return nil, topology.ErrInvalid
		}
		out[key] = Object{"link_id": row["id"], "connector_id": row["connector_id"], "observer_asset_id": row["observer_asset_id"], "profile_id": row["profile_id"], "profile_version": row["profile_version"], "profile_hash": row["profile_hash"], "payload_hash": row["payload_hash"], "batch_id": row["batch_id"], "item_ordinal": row["item_ordinal"], "site": row["site"], "observed_at": Stamp(observed), "received_at": Stamp(received), "complete": complete, "observation": observation}
	}
	return out, nil
}

func topologyHistoryDiff(before, after map[string]Object) ([]Object, Object) {
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	ordered := []string{}
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	counts := Object{"added": 0, "no_longer_selected": 0, "observation_changed": 0, "evidence_refreshed": 0, "unchanged": 0}
	items := []Object{}
	for _, key := range ordered {
		a, b := before[key], after[key]
		kind := ""
		fields := []string{}
		if a == nil {
			kind = "added"
		} else if b == nil {
			kind = "no_longer_selected"
		} else {
			var old, new Object
			_ = json.Unmarshal(Marshal(a["observation"]), &old)
			_ = json.Unmarshal(Marshal(b["observation"]), &new)
			for _, f := range []string{"protocol", "local_chassis", "local_port", "remote_chassis", "remote_port", "ttl_seconds", "age_seconds"} {
				if !bytes.Equal(Marshal(old[f]), Marshal(new[f])) {
					fields = append(fields, f)
				}
			}
			if a["complete"] != b["complete"] {
				fields = append(fields, "complete")
			}
			if len(fields) > 0 {
				kind = "observation_changed"
			} else if !bytes.Equal(Marshal(a), Marshal(b)) {
				kind = "evidence_refreshed"
				for _, f := range []string{"link_id", "batch_id", "item_ordinal", "profile_version", "payload_hash", "observed_at", "received_at"} {
					if !bytes.Equal(Marshal(a[f]), Marshal(b[f])) {
						fields = append(fields, f)
					}
				}
			} else {
				kind = "unchanged"
			}
		}
		counts[kind] = int(Num(counts, kind)) + 1
		if kind == "unchanged" {
			continue
		}
		source := a
		if source == nil {
			source = b
		}
		var observation Object
		_ = json.Unmarshal(Marshal(source["observation"]), &observation)
		var av, bv any
		if a != nil {
			av = a
		}
		if b != nil {
			bv = b
		}
		items = append(items, Object{"profile_id": source["profile_id"], "source_row_id": observation["source_row_id"], "kind": kind, "before": av, "after": bv, "changed_fields": fields})
	}
	return items, counts
}

func (s *Server) topologyHistoryCompare(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	q, ok := topologyHistoryRequest(r, "compare")
	if !ok {
		topologyHistoryFailure(w, topology.ErrInvalid)
		return
	}
	c := topologyHistoryCursor{Mode: "compare", Query: q}
	raw := r.URL.Query().Get("cursor")
	if raw != "" {
		var e error
		c, e = s.readTopologyHistoryCursor(raw)
		if e != nil || c.Mode != "compare" || c.Query != q {
			topologyHistoryFailure(w, ErrPageQuery)
			return
		}
	}
	var out Object
	var cm Membership
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var bindings map[string]topologyHistoryBinding
		var e error
		cm, bindings, e = s.topologyHistoryContext(r.Context(), t, p, &c)
		if e != nil {
			return e
		}
		from, e := t.topologyHistoryGenerationLookup(r.Context(), cm, bindings, q.Site, q.ConnectorID, q.FromSnapshotID)
		if e != nil {
			return e
		}
		to, e := t.topologyHistoryGenerationLookup(r.Context(), cm, bindings, q.Site, q.ConnectorID, q.ToSnapshotID)
		if e != nil {
			return e
		}
		if Num(from, "revision") > Num(to, "revision") {
			return topology.ErrInvalid
		}
		if raw != "" && c.UpperRevision != Num(to, "revision") {
			return ErrPageQuery
		}
		c.UpperRevision = Num(to, "revision")
		fromSnapshot, e := topologyHistorySnapshot(from)
		if e != nil {
			return e
		}
		toSnapshot, e := topologyHistorySnapshot(to)
		if e != nil {
			return e
		}
		before, e := t.topologyHistoryObservations(r.Context(), from, cm, bindings, q)
		if e != nil {
			return e
		}
		after, e := t.topologyHistoryObservations(r.Context(), to, cm, bindings, q)
		if e != nil {
			return e
		}
		items, counts := topologyHistoryDiff(before, after)
		if c.Offset > len(items) {
			return ErrPageQuery
		}
		start := c.Offset
		end := start + q.Limit
		if end > len(items) {
			end = len(items)
		}
		var next any
		if end < len(items) {
			c.Offset = end
			next = s.signTopologyHistoryCursor(c)
		}
		out = Object{"schema_version": 1, "from_snapshot": fromSnapshot, "to_snapshot": toSnapshot, "items": items[start:end], "counts": counts, "limit": q.Limit, "as_of": Stamp(c.IssuedAt), "expires_at": Stamp(c.ExpiresAt), "next_cursor": next, "limitations": topologyHistoryLimitations}
		return nil
	})
	if e == nil {
		e = s.topologyHistoryPostRead(r, p, cm, c.AuthorityHash)
	}
	if e != nil {
		topologyHistoryFailure(w, e)
		return
	}
	respond(w, 200, out)
}
