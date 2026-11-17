package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"noc.local/platform/internal/topology"
)

func (s *Server) registerTopologyRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/profiles", s.topologyProfileList)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/topology/profiles", s.topologyProfilePropose)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/topology/profiles/{id}/approve", s.topologyProfileTransition)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/topology/profiles/{id}/revoke", s.topologyProfileTransition)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/graph", s.topologyGraph)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/links/{id}", s.topologyLinkDetail)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/batches", s.topologyBatchList)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/batches/{id}", s.topologyBatchDetail)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/history/snapshots", s.topologyHistorySnapshots)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/topology/history/compare", s.topologyHistoryCompare)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/neighbors", s.ingest)
}
func topologyFailure(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, topology.ErrInvalid):
		problem(w, 400, "invalid_topology", "Supply bounded, exact typed neighbor evidence and a governed observer profile.")
	case errors.Is(e, errTopologyCapacity):
		problem(w, 422, "topology_capacity", "Retained topology capacity is reached. Existing originals and history are preserved.")
	case errors.Is(e, errTopologyChanged):
		problem(w, 409, "topology_changed", "Topology or current authority changed. Refresh to start a new generation.")
	case errors.Is(e, errTopologyExpired):
		problem(w, 410, "topology_expired", "This fixed-time generation expired. Refresh to retrieve current evidence.")
	case errors.Is(e, ErrPageQuery):
		problem(w, 400, "invalid_topology_cursor", "The topology cursor or query is invalid. Start from the first page.")
	default:
		failure(w, e)
	}
}
func (s *Server) topologyProfileList(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	items := []Object{}
	cursor, connector := r.URL.Query().Get("cursor"), r.URL.Query().Get("connector_id")
	if !topologyExactQuery(r, "cursor", "connector_id") || cursor != "" && !validID.MatchString(cursor) || connector != "" && !validID.MatchString(connector) {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		cm, e := t.topologyAuthority(r.Context(), p, nil, "read")
		if e != nil {
			return e
		}
		cs, e := t.topologyConnectorRows(r.Context())
		if e != nil {
			return e
		}
		for _, c := range cs {
			if !visible(cm, c) || connector != "" && Str(c, "id") != connector {
				continue
			}
			ps, e := topologyProfiles(c)
			if e != nil {
				return e
			}
			for _, profile := range ps {
				canRead, e := t.topologyProfileHistory(r.Context(), c, profile, cm)
				if e != nil {
					return e
				}
				if canRead {
					items = append(items, profile)
				}
			}
		}
		return nil
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	sort.Slice(items, func(i, j int) bool { return Str(items[i], "id") < Str(items[j], "id") })
	total := len(items)
	page := []Object{}
	for _, p := range items {
		if cursor == "" || Str(p, "id") > cursor {
			page = append(page, p)
		}
	}
	var next any
	if len(page) > 50 {
		page = page[:50]
		next = Str(page[49], "id")
	}
	respond(w, 200, Object{"items": page, "limit": 50, "next_cursor": next, "total": total})
}
func textBound(v string, n int) bool {
	return strings.TrimSpace(v) != "" && len(v) <= n && utf8.ValidString(v) && strings.IndexFunc(v, unicode.IsControl) < 0
}
func (s *Server) topologyProfilePropose(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		ConnectorID              string              `json:"connector_id"`
		ObserverAssetID          string              `json:"observer_asset_id"`
		Name                     string              `json:"name"`
		Reason                   string              `json:"reason"`
		LocalChassis             []topology.Identity `json:"local_chassis"`
		Protocols                []string            `json:"protocols"`
		FreshnessSeconds         int                 `json:"freshness_seconds"`
		MaxObservationAgeSeconds int                 `json:"max_observation_age_seconds"`
	}
	key := r.Header.Get("Idempotency-Key")
	if len(r.URL.Query()) != 0 || topologyDecode(r, &body) != nil || !textBound(body.Name, 128) || !textBound(body.Reason, 4000) || !textBound(key, 128) {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var out Object
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		c, e := t.Get(r.Context(), "connectors", body.ConnectorID)
		if e != nil {
			return e
		}
		if _, e = t.topologyAuthority(r.Context(), p, c, "engineer"); e != nil {
			return e
		}
		a, e := t.Get(r.Context(), "assets", body.ObserverAssetID)
		if e != nil {
			return e
		}
		if _, e = t.topologyAuthority(r.Context(), p, a, "engineer"); e != nil {
			return e
		}
		d := topology.Definition{SchemaVersion: 1, ConnectorID: body.ConnectorID, ObserverAssetID: body.ObserverAssetID, Site: Str(c, "site"), LocalChassis: body.LocalChassis, Protocols: body.Protocols, FreshnessSeconds: body.FreshnessSeconds, MaxObservationAgeSeconds: body.MaxObservationAgeSeconds}
		if d.Validate() != nil || Str(a, "site") != d.Site || Str(a, "connector_id") != d.ConnectorID || Str(c, "state") == "disabled" {
			return topology.ErrInvalid
		}
		ps, e := topologyProfiles(c)
		if e != nil {
			return e
		}
		cached, found, e := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if e != nil {
			return e
		}
		if found {
			for _, profile := range ps {
				if Str(profile, "id") == Str(cached, "id") {
					if _, e = t.topologyProfileBinding(r.Context(), c, profile, false); e != nil {
						return e
					}
					out = profile
					return nil
				}
			}
			return ErrNotFound
		}
		if len(ps) >= 50 {
			return errTopologyCapacity
		}
		cs, e := t.topologyConnectorRows(r.Context())
		if e != nil {
			return e
		}
		count := 0
		for _, c := range cs {
			existing, e := topologyProfiles(c)
			if e != nil {
				return e
			}
			count += len(existing)
		}
		if count >= 1000 {
			return errTopologyCapacity
		}
		ph := topologyHash(d)
		for _, profile := range ps {
			if Str(profile, "profile_hash") == ph && Str(profile, "state") != "revoked" {
				return ErrConflict
			}
		}
		out = Object(topology.Object(d))
		out["id"], out["name"], out["reason"], out["profile_hash"], out["state"], out["version"], out["requested_by"], out["created_at"] = ID(), body.Name, body.Reason, ph, "proposed", 1, p.ID, Stamp(t.now)
		out["history"] = []Object{{"action": "proposed", "actor_id": p.ID, "at": Stamp(t.now), "reason": body.Reason}}
		ps = append(ps, out)
		c["topology_profiles"] = ps
		if e = t.Put(r.Context(), "connectors", c, Num(c, "version")); e != nil {
			return e
		}
		if e = t.Audit(r.Context(), p.Name, "topology.profile.proposed", Str(out, "id"), Object{"profile_hash": ph}); e != nil {
			return e
		}
		if e = t.Change(r.Context(), "topology", Str(out, "id"), d.Site); e != nil {
			return e
		}
		if e = t.publishTopologyGeneration(r.Context()); e != nil {
			return e
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": out["id"]})
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	respond(w, 201, out)
}
func (s *Server) topologyProfileTransition(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var b struct {
		Reason string `json:"reason"`
	}
	if len(r.URL.Query()) != 0 || topologyDecode(r, &b) != nil || !textBound(b.Reason, 4000) {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	approve := strings.HasSuffix(r.URL.Path, "/approve")
	key := r.Header.Get("Idempotency-Key")
	if key != "" && !textBound(key, 128) {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	hash := HashToken(string(Marshal(Object{"reason": b.Reason, "if_match": r.Header.Get("If-Match")})))
	var out Object
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		c, profile, e := t.topologyProfileLookup(r.Context(), r.PathValue("id"))
		if e != nil {
			return e
		}
		cm, e := t.topologyAuthority(r.Context(), p, profile, "approve")
		if e != nil {
			return e
		}
		a, e := t.topologyProfileBinding(r.Context(), c, profile, false)
		if e != nil {
			return e
		}
		if !visible(cm, c) || !visible(cm, a) {
			return ErrNotFound
		}
		credential, e := s.topologyCredentialState(r.Context(), t, Str(c, "id"))
		if e != nil {
			return e
		}
		sourceHash := HashToken(string(Marshal(Object{"connector_id": c["id"], "site": c["site"], "state": c["state"], "observer_asset_id": a["id"], "observer_site": a["site"], "credential": credential})))
		if key != "" {
			cached, found, e := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
			if e != nil {
				return e
			}
			if found {
				if Str(cached, "id") != Str(profile, "id") || Num(cached, "version") != Num(profile, "version") || Str(cached, "state") != Str(profile, "state") || Str(cached, "source_hash") != sourceHash {
					return ErrConflict
				}
				if approve {
					if _, e = t.topologyProfileBinding(r.Context(), c, profile, true); e != nil {
						return e
					}
				}
				out = profile
				return nil
			}
		}
		if r.Header.Get("If-Match") != fmt.Sprint(Num(profile, "version")) {
			return ErrConflict
		}
		action := "revoked"
		if approve {
			action = "approved"
			if Str(profile, "state") != "proposed" {
				return ErrConflict
			}
			if Str(profile, "requested_by") == p.ID {
				return ErrSeparation
			}
			if _, e = t.topologyAuthority(r.Context(), Principal{ID: Str(profile, "requested_by")}, profile, "engineer"); e != nil {
				return e
			}
			profile["approved_by"], profile["approved_at"] = p.ID, Stamp(t.now)
		} else {
			if Str(profile, "state") == "revoked" {
				return ErrConflict
			}
			profile["revoked_by"], profile["revoked_at"] = p.ID, Stamp(t.now)
		}
		profile["state"], profile["version"] = action, Num(profile, "version")+1
		var history []Object
		if e = json.Unmarshal(Marshal(profile["history"]), &history); e != nil {
			return e
		}
		profile["history"] = append(history, Object{"action": action, "actor_id": p.ID, "at": Stamp(t.now), "reason": b.Reason})
		ps, e := topologyProfiles(c)
		if e != nil {
			return e
		}
		for i := range ps {
			if Str(ps[i], "id") == Str(profile, "id") {
				ps[i] = profile
			}
		}
		c["topology_profiles"] = ps
		if e = t.Put(r.Context(), "connectors", c, Num(c, "version")); e != nil {
			return e
		}
		if e = t.Audit(r.Context(), p.Name, "topology.profile."+action, Str(profile, "id"), Object{"profile_hash": profile["profile_hash"]}); e != nil {
			return e
		}
		if e = t.Change(r.Context(), "topology", Str(profile, "id"), Str(profile, "site")); e != nil {
			return e
		}
		if e = t.publishTopologyGeneration(r.Context()); e != nil {
			return e
		}
		out = profile
		if key != "" {
			return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": profile["id"], "version": profile["version"], "state": profile["state"], "source_hash": sourceHash})
		}
		return nil
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	respond(w, 200, out)
}
