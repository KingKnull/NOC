// NET-005 M2b: versioned interface inventory entities (ADR-044 family).
//
// An interface entity governs the name of one interface endpoint on one
// device, with mandatory provenance and optimistic versioning. The registry
// is a governed representation distinct from source claims (link_claims) and
// retained neighbor rows: the three surfaces are never merged. Disagreements
// between active entities are represented as conflicts (surfaced by reads)
// and resolved only by an explicit rename or retraction. Absence of entities
// never establishes absence of interfaces.
package platform

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const interfaceEntityLimit = 5000

// interfaceEntityBody is the creation shape of one governed interface
// entity: the governed name of a single interface endpoint (device label
// plus if_index and/or if_name) with mandatory provenance.
type interfaceEntityBody struct {
	Name       string `json:"name"`
	Device     string `json:"device"`
	IfIndex    *int64 `json:"if_index"`
	IfName     string `json:"if_name"`
	Source     string `json:"source"`
	SourceRef  string `json:"source_ref"`
	ObservedAt string `json:"observed_at"`
	Reason     string `json:"reason"`
}

func (b interfaceEntityBody) endpoint() linkClaimEndpoint {
	return linkClaimEndpoint{Device: b.Device, IfIndex: b.IfIndex, IfName: b.IfName}
}

func (b interfaceEntityBody) validate() error {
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

// interfaceEntityUpdate is the rename shape: the governed name may change
// under exact If-Match versioning; identity and provenance never change.
type interfaceEntityUpdate struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func (b interfaceEntityUpdate) validate() error {
	if strings.TrimSpace(b.Name) == "" || len(b.Name) > 128 || strings.ContainsAny(b.Name, "\x00\r\n") {
		return errSNMPInput
	}
	if strings.TrimSpace(b.Reason) == "" || len(b.Reason) > 4000 {
		return errSNMPInput
	}
	return nil
}

// interfaceEntityConflicts maps each active entity id to the sorted ids of
// the active entities it conflicts with: the same interface identity bound
// to a different governed name. Retracted entities never conflict; identical
// duplicate names are not conflicts.
func interfaceEntityConflicts(entities []Object) map[string][]string {
	type named struct{ name, id string }
	byIdentity := map[string][]named{}
	for _, entity := range entities {
		if Str(entity, "state") != "active" {
			continue
		}
		key := interfaceEntityIdentity(entity)
		byIdentity[key] = append(byIdentity[key], named{Str(entity, "name"), Str(entity, "id")})
	}
	out := map[string][]string{}
	for _, entries := range byIdentity {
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

func interfaceEntityIdentity(entity Object) string {
	endpoint := linkClaimEndpoint{Device: Str(entity, "device"), IfName: Str(entity, "if_name")}
	if entity["if_index"] != nil {
		value := Num(entity, "if_index")
		endpoint.IfIndex = &value
	}
	return endpoint.identity()
}

func interfaceEntityPublic(entity Object, conflicts map[string][]string) Object {
	public := Clone(entity)
	ids := conflicts[Str(entity, "id")]
	if ids == nil {
		ids = []string{}
	}
	public["conflict"] = len(ids) > 0
	public["conflicting_ids"] = ids
	return public
}

func (s *Server) registerInterfaceEntityRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/interface-entities", s.interfaceEntities)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/interface-entities", s.interfaceEntityCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/interface-entities/{id}", s.interfaceEntityGet)
	s.mux.HandleFunc("PUT /api/v1/workspaces/{ws}/interface-entities/{id}", s.interfaceEntityUpdate)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/interface-entities/{id}/retract", s.interfaceEntityRetract)
}

func (s *Server) interfaceEntities(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	state := r.URL.Query().Get("state")
	if state != "" && state != "active" && state != "retracted" {
		snmpFailure(w, errSNMPInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "interface_entities")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, row := range rows {
			if state != "" && Str(row, "state") != state {
				continue
			}
			filtered = append(filtered, row)
		}
		sort.Slice(filtered, func(i, j int) bool { return Str(filtered[i], "id") < Str(filtered[j], "id") })
		conflicts := interfaceEntityConflicts(rows)
		items := []Object{}
		for _, row := range filtered {
			if len(items) == 100 {
				break
			}
			items = append(items, interfaceEntityPublic(row, conflicts))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": 100,
			"limitations": "Interface entities are governed records with verbatim clocks: conflicts are surfaced, never silently resolved, and absence of entities cannot establish absence of interfaces."}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) interfaceEntityGet(w http.ResponseWriter, r *http.Request) {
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
		entity, err := t.discoveryGet(r.Context(), "interface_entities", id)
		if err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "interface_entities")
		if err != nil {
			return err
		}
		out = interfaceEntityPublic(entity, interfaceEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) interfaceEntityCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body interfaceEntityBody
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
		rows, err := t.discoveryRows(r.Context(), "interface_entities")
		if err != nil {
			return err
		}
		conflicts := interfaceEntityConflicts(rows)
		if found {
			result, err = t.discoveryGet(r.Context(), "interface_entities", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err = t.discoveryAuthority(r.Context(), p, result, "engineer"); err != nil {
				return err
			}
			result = interfaceEntityPublic(result, conflicts)
			return nil
		}
		if len(rows) >= interfaceEntityLimit {
			return errSNMPBudget
		}
		var index any
		if body.IfIndex != nil {
			index = *body.IfIndex
		}
		entity := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "interface_entity",
			"name": body.Name, "device": body.Device,
			"if_index": index, "if_name": body.IfName,
			"source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt,
			"reason": body.Reason, "state": "active", "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "interface_entities", entity, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "interface_entity.published", Str(entity, "id"), Object{"name": body.Name, "device": body.Device, "source": body.Source, "source_ref": body.SourceRef, "observed_at": body.ObservedAt, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "interface_entities", Str(entity, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": entity["id"]}); err != nil {
			return err
		}
		conflicts = interfaceEntityConflicts(append(rows, entity))
		result = interfaceEntityPublic(entity, conflicts)
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) interfaceEntityUpdate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current resource version in If-Match.")
		return
	}
	var body interfaceEntityUpdate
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
		entity, err := t.discoveryGet(r.Context(), "interface_entities", id)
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
		if err = t.discoveryPut(r.Context(), "interface_entities", entity, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "interface_entity.renamed", id, Object{"device": entity["device"], "name": body.Name, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "interface_entities", id, ""); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "interface_entities")
		if err != nil {
			return err
		}
		result = interfaceEntityPublic(entity, interfaceEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) interfaceEntityRetract(w http.ResponseWriter, r *http.Request) {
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
		entity, err := t.discoveryGet(r.Context(), "interface_entities", id)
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
		if err = t.discoveryPut(r.Context(), "interface_entities", entity, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "interface_entity.retracted", id, Object{"device": entity["device"], "name": entity["name"], "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "interface_entities", id, ""); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "interface_entities")
		if err != nil {
			return err
		}
		result = interfaceEntityPublic(entity, interfaceEntityConflicts(rows))
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, result)
}
