// NET-005 M3: versioned VLAN membership entities (ADR-044 family).
//
// A VLAN entity governs one logical relationship: VLAN <vlan_id> (1..4094)
// named <name> carried on one interface endpoint, with mandatory provenance
// and optimistic versioning. The registry is a governed representation
// distinct from source claims (link_claims), retained neighbor rows and
// interface entities: the surfaces are never merged. Disagreements between
// active entities bound to the same vlan_id are represented as conflicts
// (surfaced by reads) and resolved only by an explicit rename or
// retraction. Absence of entities never establishes absence of VLANs.
package platform

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const vlanEntityLimit = 5000

// vlanEntityBody is the creation shape of one governed VLAN membership
// entity: VLAN <vlan_id> named <name> carried on one interface endpoint
// (device label plus if_index and/or if_name) with mandatory provenance.
type vlanEntityBody struct {
	VlanID     int64  `json:"vlan_id"`
	Name       string `json:"name"`
	Device     string `json:"device"`
	IfIndex    *int64 `json:"if_index"`
	IfName     string `json:"if_name"`
	Source     string `json:"source"`
	SourceRef  string `json:"source_ref"`
	ObservedAt string `json:"observed_at"`
	Reason     string `json:"reason"`
}

func (b vlanEntityBody) endpoint() linkClaimEndpoint {
	return linkClaimEndpoint{Device: b.Device, IfIndex: b.IfIndex, IfName: b.IfName}
}

func (b vlanEntityBody) validate() error {
	if b.VlanID < 1 || b.VlanID > 4094 {
		return errSNMPInput
	}
	if strings.TrimSpace(b.Name) == "" || len(b.Name) > 128 || strings.ContainsAny(b.Name, "\x00\r\n") {
		return errSNMPInput
	}
	if b.endpoint().validate() != nil {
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

// vlanEntityUpdate is the rename shape: the governed name may change under
// exact If-Match versioning; identity and provenance never change.
type vlanEntityUpdate struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func (b vlanEntityUpdate) validate() error {
	if strings.TrimSpace(b.Name) == "" || len(b.Name) > 128 || strings.ContainsAny(b.Name, "\x00\r\n") {
		return errSNMPInput
	}
	if strings.TrimSpace(b.Reason) == "" || len(b.Reason) > 4000 {
		return errSNMPInput
	}
	return nil
}

// vlanEntityConflicts maps each active entity id to the sorted ids of the
// active entities it conflicts with: the same vlan_id bound to a different
// governed name. Retracted entities never conflict; identical duplicate
// names are not conflicts.
func vlanEntityConflicts(entities []Object) map[string][]string {
	type named struct{ name, id string }
	byVlan := map[int64][]named{}
	for _, entity := range entities {
		if Str(entity, "state") != "active" {
			continue
		}
		byVlan[Num(entity, "vlan_id")] = append(byVlan[Num(entity, "vlan_id")], named{Str(entity, "name"), Str(entity, "id")})
	}
	out := map[string][]string{}
	for _, entries := range byVlan {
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

func vlanEntityPublic(entity Object, conflicts map[string][]string) Object {
	public := Clone(entity)
	ids := conflicts[Str(entity, "id")]
	if ids == nil {
		ids = []string{}
	}
	public["conflict"] = len(ids) > 0
	public["conflicting_ids"] = ids
	return public
}

func validVlanQuery(raw string) (int64, bool) {
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 || v > 4094 {
		return 0, false
	}
	return v, true
}

func (s *Server) registerVlanEntityRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/vlan-entities", s.vlanEntities)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/vlan-entities", s.vlanEntityCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/vlan-entities/{id}", s.vlanEntityGet)
	s.mux.HandleFunc("PUT /api/v1/workspaces/{ws}/vlan-entities/{id}", s.vlanEntityUpdate)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/vlan-entities/{id}/retract", s.vlanEntityRetract)
}

func (s *Server) vlanEntities(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	state := r.URL.Query().Get("state")
	if state != "" && state != "active" && state != "retracted" {
		snmpFailure(w, errSNMPInput)
		return
	}
	vlanID, ok := validVlanQuery(r.URL.Query().Get("vlan_id"))
	if !ok {
		snmpFailure(w, errSNMPInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, row := range rows {
			if state != "" && Str(row, "state") != state {
				continue
			}
			if vlanID != 0 && Num(row, "vlan_id") != vlanID {
				continue
			}
			filtered = append(filtered, row)
		}
		sort.Slice(filtered, func(i, j int) bool { return Str(filtered[i], "id") < Str(filtered[j], "id") })
		conflicts := vlanEntityConflicts(rows)
		items := []Object{}
		for _, row := range filtered {
			if len(items) == 100 {
				break
			}
			items = append(items, vlanEntityPublic(row, conflicts))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": 100,
			"limitations": "VLAN entities are governed records with verbatim clocks: conflicts are surfaced, never silently resolved, and absence of entities cannot establish absence of VLANs."}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) vlanEntityGet(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	id := r.PathValue("id")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		entity, err := t.discoveryGet(r.Context(), "vlan_entities", id)
		if err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		out = vlanEntityPublic(entity, vlanEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) vlanEntityCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body vlanEntityBody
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
		rows, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		conflicts := vlanEntityConflicts(rows)
		if found {
			result, err = t.discoveryGet(r.Context(), "vlan_entities", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err = t.discoveryAuthority(r.Context(), p, result, "engineer"); err != nil {
				return err
			}
			result = vlanEntityPublic(result, conflicts)
			return nil
		}
		if len(rows) >= vlanEntityLimit {
			return errSNMPBudget
		}
		var index any
		if body.IfIndex != nil {
			index = *body.IfIndex
		}
		entity := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "vlan_entity",
			"vlan_id": body.VlanID, "name": body.Name, "device": body.Device,
			"if_index": index, "if_name": body.IfName,
			"source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt,
			"reason": body.Reason, "state": "active", "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "vlan_entities", entity, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "vlan_entity.published", Str(entity, "id"), Object{"vlan_id": body.VlanID, "name": body.Name, "device": body.Device, "source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "vlan_entities", Str(entity, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": entity["id"]}); err != nil {
			return err
		}
		conflicts = vlanEntityConflicts(append(rows, entity))
		result = vlanEntityPublic(entity, conflicts)
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) vlanEntityUpdate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current resource version in If-Match.")
		return
	}
	var body vlanEntityUpdate
	if err := decode(r, &body); err != nil || body.validate() != nil {
		snmpFailure(w, errSNMPInput)
		return
	}
	id := r.PathValue("id")
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		entity, err := t.discoveryGet(r.Context(), "vlan_entities", id)
		if err != nil {
			return err
		}
		if Num(entity, "version") != expected {
			return ErrConflict
		}
		if Str(entity, "state") != "active" {
			return errSNMPInput
		}
		entity["name"], entity["reason"] = body.Name, body.Reason
		if err = t.discoveryPut(r.Context(), "vlan_entities", entity, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "vlan_entity.renamed", id, Object{"vlan_id": entity["vlan_id"], "device": entity["device"], "name": body.Name, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "vlan_entities", id, ""); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		result = vlanEntityPublic(entity, vlanEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) vlanEntityRetract(w http.ResponseWriter, r *http.Request) {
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
		entity, err := t.discoveryGet(r.Context(), "vlan_entities", id)
		if err != nil {
			return err
		}
		if Num(entity, "version") != expected {
			return ErrConflict
		}
		if Str(entity, "state") != "active" {
			return errSNMPInput
		}
		entity["state"], entity["retracted_at"], entity["retracted_by"], entity["retracted_reason"] = "retracted", Stamp(t.now), p.ID, body.Reason
		if err = t.discoveryPut(r.Context(), "vlan_entities", entity, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "vlan_entity.retracted", id, Object{"vlan_id": entity["vlan_id"], "device": entity["device"], "name": entity["name"], "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "vlan_entities", id, ""); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "vlan_entities")
		if err != nil {
			return err
		}
		result = vlanEntityPublic(entity, vlanEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, result)
}
