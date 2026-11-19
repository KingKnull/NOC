// NET-005 M1: versioned physical and logical link claims (ADR-044).
//
// A claim records that one source observed at one time asserts a cable or
// circuit between exactly two interface endpoints. Claims are never merged,
// never inferred beyond what a source asserted, and disagreements are
// represented as conflicts (surfaced by reads) instead of being silently
// resolved: only an explicit retraction changes what is claimed. Absence of
// claims never establishes absence of links.
package platform

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const linkClaimLimit = 5000

// linkClaimEndpoint is one interface endpoint of a link claim: a device
// label plus an interface identity (if_index and/or if_name).
type linkClaimEndpoint struct {
	Device  string `json:"device"`
	IfIndex *int64 `json:"if_index"`
	IfName  string `json:"if_name"`
}

func (e linkClaimEndpoint) validate() error {
	if strings.TrimSpace(e.Device) == "" || len(e.Device) > 128 || strings.ContainsAny(e.Device, "\x00\r\n") {
		return errSNMPInput
	}
	if e.IfIndex != nil && (*e.IfIndex < 1 || *e.IfIndex > 2147483647) {
		return errSNMPInput
	}
	if len(e.IfName) > 255 || strings.ContainsAny(e.IfName, "\x00\r\n") {
		return errSNMPInput
	}
	if e.IfIndex == nil && e.IfName == "" {
		return errSNMPInput
	}
	return nil
}

func (e linkClaimEndpoint) identity() string {
	index := "-"
	if e.IfIndex != nil {
		index = strconv.FormatInt(*e.IfIndex, 10)
	}
	return e.Device + "\x00" + index + "\x00" + e.IfName
}

type linkClaimBody struct {
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Provider   string            `json:"provider"`
	EndpointA  linkClaimEndpoint `json:"endpoint_a"`
	EndpointB  linkClaimEndpoint `json:"endpoint_b"`
	Source     string            `json:"source"`
	SourceRef  string            `json:"source_ref"`
	ObservedAt string            `json:"observed_at"`
	Reason     string            `json:"reason"`
}

func (b linkClaimBody) validate() error {
	if b.Kind != "cable" && b.Kind != "circuit" {
		return errSNMPInput
	}
	if strings.TrimSpace(b.Name) == "" || len(b.Name) > 128 || strings.ContainsAny(b.Name, "\x00\r\n") {
		return errSNMPInput
	}
	if len(b.Provider) > 128 || strings.ContainsAny(b.Provider, "\x00\r\n") {
		return errSNMPInput
	}
	if b.Kind == "cable" && b.Provider != "" {
		return errSNMPInput
	}
	if b.EndpointA.validate() != nil || b.EndpointB.validate() != nil {
		return errSNMPInput
	}
	if b.EndpointA.identity() == b.EndpointB.identity() {
		return errSNMPInput
	}
	if b.Source != "manual" && b.Source != "snmp_run" && b.Source != "lldp_observer" {
		return errSNMPInput
	}
	if strings.TrimSpace(b.SourceRef) == "" && b.Source != "manual" {
		return errSNMPInput
	}
	if len(b.SourceRef) > 128 || strings.ContainsAny(b.SourceRef, "\x00\r\n") {
		return errSNMPInput
	}
	if _, err := time.Parse(time.RFC3339, b.ObservedAt); err != nil {
		return errSNMPInput
	}
	if strings.TrimSpace(b.Reason) == "" || len(b.Reason) > 4000 {
		return errSNMPInput
	}
	return nil
}

func linkClaimEndpointMap(e linkClaimEndpoint) Object {
	var index any
	if e.IfIndex != nil {
		index = *e.IfIndex
	}
	return Object{"device": e.Device, "if_index": index, "if_name": e.IfName}
}

func linkClaimKey(kind string, endpoint map[string]any) string {
	e := linkClaimEndpoint{Device: Str(endpoint, "device"), IfName: Str(endpoint, "if_name")}
	if index, ok := endpoint["if_index"]; ok && index != nil {
		value := Num(endpoint, "if_index")
		e.IfIndex = &value
	}
	return kind + "\x00" + e.identity()
}

// linkClaimConflicts maps each active claim id to the sorted ids of the
// active claims it conflicts with: same kind binding the same endpoint to a
// different link name. Retracted claims never conflict; identical duplicate
// assertions of one link name are not conflicts.
func linkClaimConflicts(claims []Object) map[string][]string {
	type named struct{ name, id string }
	byEndpoint := map[string][]named{}
	for _, claim := range claims {
		if Str(claim, "state") != "active" {
			continue
		}
		for _, field := range []string{"endpoint_a", "endpoint_b"} {
			var endpoint map[string]any
			switch value := claim[field].(type) {
			case Object:
				endpoint = value
			case map[string]any:
				endpoint = value
			}
			if endpoint == nil {
				continue
			}
			key := linkClaimKey(Str(claim, "kind"), endpoint)
			byEndpoint[key] = append(byEndpoint[key], named{Str(claim, "name"), Str(claim, "id")})
		}
	}
	out := map[string][]string{}
	for _, entries := range byEndpoint {
		names := map[string]bool{}
		for _, entry := range entries {
			names[entry.name] = true
		}
		if len(names) < 2 {
			continue
		}
		for _, entry := range entries {
			for _, other := range entries {
				if other.name != entry.name {
					out[entry.id] = append(out[entry.id], other.id)
				}
			}
		}
	}
	for id := range out {
		sort.Strings(out[id])
		out[id] = slicesCompact(out[id])
	}
	return out
}

func slicesCompact(values []string) []string {
	result := values[:0]
	for i, value := range values {
		if i == 0 || values[i-1] != value {
			result = append(result, value)
		}
	}
	return result
}

func linkClaimPublic(claim Object, conflicts map[string][]string) Object {
	public := Clone(claim)
	ids := conflicts[Str(claim, "id")]
	if ids == nil {
		ids = []string{}
	}
	public["conflict"] = len(ids) > 0
	public["conflicting_ids"] = ids
	return public
}

func (s *Server) registerLinkClaimRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/link-graph", s.linkGraph)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/link-claims", s.linkClaims)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/link-claims", s.linkClaimCreate)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/link-claims/{id}/retract", s.linkClaimRetract)
}

func (s *Server) linkClaims(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	state := r.URL.Query().Get("state")
	if (kind != "" && kind != "cable" && kind != "circuit") || (state != "" && state != "active" && state != "retracted") {
		snmpFailure(w, errSNMPInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "link_claims")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, row := range rows {
			if kind != "" && Str(row, "kind") != kind {
				continue
			}
			if state != "" && Str(row, "state") != state {
				continue
			}
			filtered = append(filtered, row)
		}
		sort.Slice(filtered, func(i, j int) bool { return Str(filtered[i], "id") < Str(filtered[j], "id") })
		conflicts := linkClaimConflicts(rows)
		items := []Object{}
		for _, row := range filtered {
			if len(items) == 100 {
				break
			}
			items = append(items, linkClaimPublic(row, conflicts))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": 100,
			"limitations": "Link claims are source assertions with verbatim clocks: conflicts are surfaced, never silently resolved, and absence of claims cannot establish absence of links."}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) linkClaimCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body linkClaimBody
	if err := decode(r, &body); err != nil || body.validate() != nil {
		snmpFailure(w, errSNMPInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		snmpFailure(w, errSNMPInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "link_claims")
		if err != nil {
			return err
		}
		conflicts := linkClaimConflicts(rows)
		if found {
			result, err = t.discoveryGet(r.Context(), "link_claims", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err = t.discoveryAuthority(r.Context(), p, result, "engineer"); err != nil {
				return err
			}
			result = linkClaimPublic(result, conflicts)
			return nil
		}
		if len(rows) >= linkClaimLimit {
			return errSNMPBudget
		}
		claim := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "link_claim",
			"kind": body.Kind, "name": body.Name, "provider": body.Provider,
			"endpoint_a": linkClaimEndpointMap(body.EndpointA), "endpoint_b": linkClaimEndpointMap(body.EndpointB),
			"source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt,
			"reason": body.Reason, "state": "active", "claimed_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "link_claims", claim, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "link_claim.published", Str(claim, "id"), Object{"kind": body.Kind, "name": body.Name, "source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "link_claims", Str(claim, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": claim["id"]}); err != nil {
			return err
		}
		conflicts = linkClaimConflicts(append(rows, claim))
		result = linkClaimPublic(claim, conflicts)
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) linkClaimRetract(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current resource version in If-Match.")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		snmpFailure(w, errSNMPInput)
		return
	}
	id := r.PathValue("id")
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		claim, err := t.discoveryGet(r.Context(), "link_claims", id)
		if err != nil {
			return err
		}
		if Num(claim, "version") != expected {
			return ErrConflict
		}
		if Str(claim, "state") != "active" {
			return errSNMPInput
		}
		claim["state"], claim["retracted_at"], claim["retracted_by"], claim["retracted_reason"] = "retracted", Stamp(t.now), p.ID, body.Reason
		if err = t.discoveryPut(r.Context(), "link_claims", claim, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "link_claim.retracted", id, Object{"kind": claim["kind"], "name": claim["name"], "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "link_claims", id, ""); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "link_claims")
		if err != nil {
			return err
		}
		result = linkClaimPublic(claim, linkClaimConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, result)
}
