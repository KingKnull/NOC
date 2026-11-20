// TEL-023 M1: osquery endpoint inventory and posture telemetry (ADR-045).
//
// Three governed surfaces, none of which asserts a fact it did not observe:
//
//	/osquery/packs   reviewed immutable query-pack revisions (engineer create,
//	                 supersede with a reason; definitions are never edited);
//	/osquery/hosts   deliberate host enrollments (engineer), revocable and
//	                 never revived or deleted;
//	/osquery/runs    immutable collected results from enrolled hosts, one row
//	                 per execution of one pack revision.
//
// Every read states freshness explicitly. A run that reports "missing" (the
// query ran, nothing matched) is not the same as a query absent from the pack
// revision, and neither is an error. None of them establishes that the host
// lacks the fact, and no host's absence is evidence that it is gone.
package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/osquery"
)

const (
	osqueryPackLimit = 200
	osqueryHostLimit = 5000
	osqueryRunLimit  = 20000
	osqueryReadLimit = 100
)

func osqueryFailure(w http.ResponseWriter, err error) {
	if err == osquery.ErrInput || err == agentproof.ErrProof || err == errSNMPInput {
		// A refused proof is a client error, and it is deliberately the same
		// message as any other uninterpretable evidence: telling a submitter
		// which part of a forgery was closest to working hands them the oracle.
		problem(w, 400, "invalid_osquery_evidence", "The submitted osquery evidence is not an interpretable bounded shape.")
		return
	}
	snmpFailure(w, err)
}

func (s *Server) registerOsqueryRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/packs", s.osqueryPacks)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/packs", s.osqueryPackCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/packs/{id}", s.osqueryPackGet)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/packs/{id}/supersede", s.osqueryPackSupersede)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/hosts", s.osqueryHosts)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/hosts", s.osqueryHostCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/hosts/{id}", s.osqueryHostGet)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/hosts/{id}/revoke", s.osqueryHostRevoke)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/hosts/{id}/posture", s.osqueryHostPosture)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/hosts/{id}/state", s.osqueryHostState)
	// TEL-023 M3: signed agent transport.
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/agent/keys", s.osqueryAgentKeyCreate)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/agent/keys/{id}/retire", s.osqueryAgentKeyRetire)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/agent/submissions", s.osqueryAgentSubmissionsGet)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/agent/submissions", s.osqueryAgentSubmissionCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/runs", s.osqueryRuns)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/osquery/runs", s.osqueryRunCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/osquery/runs/{id}", s.osqueryRunGet)
}

// osqueryPackPublic annotates a pack revision with whether it is currently the
// active revision and how many hosts have reported against it.
func osqueryPackPublic(pack Object, runs []Object) Object {
	public := Clone(pack)
	reported := 0
	hosts := map[string]bool{}
	for _, run := range runs {
		if Str(run, "pack_id") == Str(pack, "id") {
			reported++
			hosts[Str(run, "host_key")] = true
		}
	}
	public["runs"] = reported
	public["reporting_hosts"] = len(hosts)
	return public
}

func (s *Server) osqueryPacks(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	state := r.URL.Query().Get("state")
	if state != "" && state != "active" && state != "superseded" {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		packs, err := t.discoveryRows(r.Context(), "osquery_packs")
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, pack := range packs {
			if state != "" && Str(pack, "state") != state {
				continue
			}
			filtered = append(filtered, pack)
		}
		sort.Slice(filtered, func(i, j int) bool {
			if Str(filtered[i], "name") != Str(filtered[j], "name") {
				return Str(filtered[i], "name") < Str(filtered[j], "name")
			}
			return Num(filtered[i], "revision") < Num(filtered[j], "revision")
		})
		items := []Object{}
		for _, pack := range filtered {
			if len(items) == osqueryReadLimit {
				break
			}
			items = append(items, osqueryPackPublic(pack, runs))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": osqueryReadLimit,
			"limitations": "Pack revisions are immutable reviewed definitions. Results are host observations; a missing or errored query never establishes that a host lacks a fact."}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryPackGet(w http.ResponseWriter, r *http.Request) {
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
		pack, err := t.discoveryGet(r.Context(), "osquery_packs", id)
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		out = osqueryPackPublic(pack, runs)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryPackCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body osquery.PackProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		osqueryFailure(w, osquery.ErrInput)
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
		packs, err := t.discoveryRows(r.Context(), "osquery_packs")
		if err != nil {
			return err
		}
		if found {
			pack, err := t.discoveryGet(r.Context(), "osquery_packs", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, pack, "engineer"); err != nil {
				return err
			}
			runs, err := t.discoveryRows(r.Context(), "osquery_runs")
			if err != nil {
				return err
			}
			result = osqueryPackPublic(pack, runs)
			return nil
		}
		if len(packs) >= osqueryPackLimit {
			return errSNMPBudget
		}
		// Revisions are monotonic per pack name, and superseding is explicit:
		// the named predecessor must be the current active revision of the same
		// pack name, platform and query id set. Nothing is superseded silently.
		revision := int64(1)
		var predecessor Object
		for _, pack := range packs {
			if Str(pack, "name") != body.Name {
				continue
			}
			if Str(pack, "platform") != body.Platform {
				return osquery.ErrInput
			}
			if Num(pack, "revision") > revision {
				revision = Num(pack, "revision")
			}
			if Str(pack, "state") == "active" {
				if predecessor != nil {
					return osquery.ErrInput
				}
				predecessor = pack
			}
		}
		if body.Supersedes != "" {
			if predecessor == nil || Str(predecessor, "id") != body.Supersedes {
				return osquery.ErrInput
			}
			if !sameQueryIDs(predecessor["queries"], body.Queries) {
				return osquery.ErrInput
			}
			revision = Num(predecessor, "revision") + 1
		} else if predecessor != nil {
			// A new revision of an existing pack name must say what it replaces.
			return osquery.ErrInput
		}
		queries := make([]any, 0, len(body.Queries))
		for _, query := range body.Queries {
			columns := make([]any, 0, len(query.Columns))
			for _, column := range query.Columns {
				columns = append(columns, column)
			}
			queries = append(queries, Object{"id": query.ID, "sql": query.SQL, "columns": columns,
				"key": query.Key, "interval_seconds": query.Interval, "max_age_minutes": query.Fresh})
		}
		pack := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "osquery_pack",
			"name": body.Name, "description": body.Description, "platform": body.Platform,
			"queries": queries, "definition_hash": osquery.DefinitionHash(body.Name, body.Platform, body.Queries),
			"revision": revision, "supersedes": body.Supersedes,
			"state": "active", "reason": body.Reason, "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "osquery_packs", pack, 0); err != nil {
			return err
		}
		if predecessor != nil {
			previous := Clone(predecessor)
			previous["state"], previous["superseded_at"], previous["superseded_by"] = "superseded", Stamp(t.now), p.ID
			if err = t.discoveryPut(r.Context(), "osquery_packs", previous, Num(predecessor, "version")); err != nil {
				return err
			}
			if err = t.Audit(r.Context(), p.Name, "osquery_pack.superseded", Str(predecessor, "id"), Object{"name": body.Name, "revision": Num(predecessor, "revision"), "superseded_by_revision": revision, "reason": body.Reason}); err != nil {
				return err
			}
			if err = t.Change(r.Context(), "osquery_packs", Str(predecessor, "id"), ""); err != nil {
				return err
			}
		}
		if err = t.Audit(r.Context(), p.Name, "osquery_pack.published", Str(pack, "id"), Object{"name": body.Name, "platform": body.Platform, "revision": revision, "definition_hash": Str(pack, "definition_hash"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "osquery_packs", Str(pack, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": pack["id"]}); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		result = osqueryPackPublic(pack, runs)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func sameQueryIDs(raw any, queries []osquery.Query) bool {
	list, ok := raw.([]any)
	if !ok || len(list) != len(queries) {
		return false
	}
	declared := map[string]bool{}
	for _, entry := range list {
		object, ok := entry.(map[string]any)
		if !ok {
			return false
		}
		declared[Str(object, "id")] = true
	}
	for _, query := range queries {
		if !declared[query.ID] {
			return false
		}
	}
	return true
}

func (s *Server) osqueryPackSupersede(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	id := r.PathValue("id")
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		pack, err := t.discoveryGet(r.Context(), "osquery_packs", id)
		if err != nil {
			return err
		}
		// Withdrawal without a replacement is explicit and terminal: the
		// revision stops being current, and its collected runs stay readable.
		if Str(pack, "state") != "active" || body.Reason == "" {
			return osquery.ErrInput
		}
		pack["state"], pack["superseded_at"], pack["superseded_by"] = "superseded", Stamp(t.now), p.ID
		pack["superseded_reason"] = body.Reason
		if err = t.discoveryPut(r.Context(), "osquery_packs", pack, Num(pack, "version")); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "osquery_pack.withdrawn", id, Object{"name": Str(pack, "name"), "revision": Num(pack, "revision"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "osquery_packs", id, ""); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		result = osqueryPackPublic(pack, runs)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

// osqueryHostPublic adds the host's latest reported clock and a conservative
// staleness flag. A host that never reported is "never_reported", never fresh.
func osqueryHostPublic(host Object, runs []Object, now time.Time) Object {
	public := Clone(host)
	latest := ""
	count := 0
	for _, run := range runs {
		if Str(run, "host_key") != Str(host, "host_key") {
			continue
		}
		count++
		if Str(run, "finished_at") > latest {
			latest = Str(run, "finished_at")
		}
	}
	public["runs"] = count
	if latest == "" {
		public["latest_finished_at"] = ""
		public["reporting"] = "never_reported"
		return public
	}
	public["latest_finished_at"] = latest
	finished, err := time.Parse(time.RFC3339, latest)
	if err != nil || finished.After(now.Add(time.Minute)) {
		public["reporting"] = "unknown_clock"
		return public
	}
	public["reporting"] = "reported"
	public["seconds_since_report"] = int64(now.UTC().Sub(finished.UTC()).Seconds())
	return public
}

func (s *Server) osqueryHosts(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	state := r.URL.Query().Get("state")
	if state != "" && state != "enrolled" && state != "revoked" {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		hosts, err := t.discoveryRows(r.Context(), "osquery_hosts")
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, host := range hosts {
			if state != "" && Str(host, "state") != state {
				continue
			}
			filtered = append(filtered, host)
		}
		sort.Slice(filtered, func(i, j int) bool { return Str(filtered[i], "hostname") < Str(filtered[j], "hostname") })
		items := []Object{}
		for _, host := range filtered {
			if len(items) == osqueryReadLimit {
				break
			}
			items = append(items, osqueryHostPublic(host, runs, t.now))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": osqueryReadLimit,
			"limitations": "Enrollment and report clocks are evidence: never_reported and stale hosts are unknown posture, not healthy hosts."}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryHostGet(w http.ResponseWriter, r *http.Request) {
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
		host, err := t.discoveryGet(r.Context(), "osquery_hosts", id)
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		out = osqueryHostPublic(host, runs, t.now)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryHostCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body osquery.HostProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		osqueryFailure(w, osquery.ErrInput)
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
		hosts, err := t.discoveryRows(r.Context(), "osquery_hosts")
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		if found {
			host, err := t.discoveryGet(r.Context(), "osquery_hosts", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, host, "engineer"); err != nil {
				return err
			}
			result = osqueryHostPublic(host, runs, t.now)
			return nil
		}
		if len(hosts) >= osqueryHostLimit {
			return errSNMPBudget
		}
		for _, host := range hosts {
			if Str(host, "host_key") == body.HostKey {
				// One key, one enrollment: a revoked or re-declared key is a
				// duplicate, never a silent second identity.
				return errSNMPInput
			}
		}
		host := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "osquery_host",
			"host_key": body.HostKey, "hostname": body.Hostname, "platform": body.Platform,
			"state": "enrolled", "reason": body.Reason, "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "osquery_hosts", host, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "osquery_host.enrolled", Str(host, "id"), Object{"host_key": body.HostKey, "hostname": body.Hostname, "platform": body.Platform, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "osquery_hosts", Str(host, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": host["id"]}); err != nil {
			return err
		}
		result = osqueryHostPublic(host, runs, t.now)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) osqueryHostRevoke(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	id := r.PathValue("id")
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		host, err := t.discoveryGet(r.Context(), "osquery_hosts", id)
		if err != nil {
			return err
		}
		if Str(host, "state") != "enrolled" {
			return osquery.ErrInput
		}
		host["state"], host["revoked_at"], host["revoked_by"], host["revoked_reason"] = "revoked", Stamp(t.now), p.ID, body.Reason
		if err = t.discoveryPut(r.Context(), "osquery_hosts", host, Num(host, "version")); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "osquery_host.revoked", id, Object{"host_key": Str(host, "host_key"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "osquery_hosts", id, ""); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		result = osqueryHostPublic(host, runs, t.now)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

// osqueryHostPosture serves the reconciled posture of one host: the latest run
// of each pack it reported, interpreted against that run's pack revision. The
// four states stay separate and every answer carries its own freshness and
// expiry, so an operator sees exactly which question is unanswered, stale or
// errored instead of a single implied verdict.
func (s *Server) osqueryHostPosture(w http.ResponseWriter, r *http.Request) {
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
		host, err := t.discoveryGet(r.Context(), "osquery_hosts", id)
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		packs, err := t.discoveryRows(r.Context(), "osquery_packs")
		if err != nil {
			return err
		}
		latest := map[string]Object{}
		for _, run := range runs {
			if Str(run, "host_key") != Str(host, "host_key") {
				continue
			}
			packID := Str(run, "pack_id")
			if current, ok := latest[packID]; !ok || Str(run, "finished_at") > Str(current, "finished_at") {
				latest[packID] = run
			}
		}
		items := []Object{}
		packIDs := make([]string, 0, len(latest))
		for packID := range latest {
			packIDs = append(packIDs, packID)
		}
		sort.Strings(packIDs)
		for _, packID := range packIDs {
			run := latest[packID]
			entry := Object{"pack_id": packID, "pack_revision": Num(run, "pack_revision"),
				"pack_hash": Str(run, "pack_hash"), "run_id": Str(run, "id"),
				"run_state": Str(run, "state"), "observed_at": Str(run, "finished_at"),
				"queries": []Object{}, "absent_queries": []string{}, "pack_available": false}
			for _, pack := range packs {
				if Str(pack, "id") != packID {
					continue
				}
				// A run is only interpretable against the revision it names.
				if Num(pack, "revision") != Num(run, "pack_revision") || Str(pack, "definition_hash") != Str(run, "pack_hash") {
					continue
				}
				entry["pack_available"] = true
				entry["pack_name"] = Str(pack, "name")
				entry["pack_state"] = Str(pack, "state")
				parts := []osquery.Query{}
				{
					rendered := Marshal(pack["queries"])
					var raw []any
					if json.Unmarshal(rendered, &raw) == nil {
						if rebuilt, err := osquery.QueriesFrom(raw); err == nil {
							parts = rebuilt.List
						}
					}
				}
				queryByID := osquery.QuerySet(parts)
				proposal := osquery.RunProposal{PackID: packID, HostKey: Str(run, "host_key"),
					Hostname: Str(run, "hostname"), Platform: Str(run, "platform"),
					StartedAt: Str(run, "started_at"), FinishedAt: Str(run, "finished_at"), Reason: Str(run, "reason")}
				{
					rendered := Marshal(run["queries"])
					var raw []any
					if json.Unmarshal(rendered, &raw) == nil {
						for _, item := range raw {
							object, ok := item.(map[string]any)
							if !ok {
								continue
							}
							result := osquery.Result{QueryID: Str(Object(object), "query_id"), State: Str(Object(object), "state"),
								Reason: Str(Object(object), "reason"), DurationMS: Num(Object(object), "duration_ms")}
							if columns, ok := object["columns"].([]any); ok {
								for _, column := range columns {
									if name, ok := column.(string); ok {
										result.Columns = append(result.Columns, name)
									}
								}
							}
							if rows, ok := object["rows"].([]any); ok {
								for _, row := range rows {
									cells, ok := row.([]any)
									if !ok {
										continue
									}
									line := make([]string, 0, len(cells))
									for _, cell := range cells {
										text, _ := cell.(string)
										line = append(line, text)
									}
									result.Rows = append(result.Rows, line)
								}
							}
							proposal.Results = append(proposal.Results, result)
						}
					}
				}
				observations, absent, err := osquery.Observe(osquery.Queries{List: parts}, proposal, t.now)
				if err != nil {
					return err
				}
				// The differential compares this run with the newest earlier run of
				// the same pack revision, so additions and removals are differences
				// between two trustworthy snapshots rather than guesses.
				earlier := osquery.RunProposal{}
				haveEarlier := false
				for _, candidate := range runs {
					if Str(candidate, "host_key") != Str(host, "host_key") || Str(candidate, "pack_id") != packID {
						continue
					}
					if Str(candidate, "finished_at") >= Str(run, "finished_at") {
						continue
					}
					if haveEarlier && Str(candidate, "finished_at") <= earlier.FinishedAt {
						continue
					}
					rebuilt, err := osqueryRunProposal(candidate)
					if err != nil {
						continue
					}
					earlier, haveEarlier = rebuilt, true
				}
				previous := map[string]osquery.Observation{}
				if haveEarlier {
					earlierObservations, _, err := osquery.Observe(osquery.Queries{List: parts}, earlier, t.now)
					if err == nil {
						for _, observation := range earlierObservations {
							previous[observation.QueryID] = observation
						}
					}
				}
				queries := []Object{}
				for _, observation := range observations {
					var differential any
					if previousObservation, ok := previous[observation.QueryID]; ok {
						query, known := queryByID[observation.QueryID]
						if known {
							difference := osquery.Compare(query, previousObservation, observation)
							differential = Object{"comparable": difference.Comparable, "reason": difference.Reason,
								"earlier_observed_at": difference.EarlierAt, "later_observed_at": difference.LaterAt,
								"added": difference.Added, "removed": difference.Removed,
								"changed": difference.Changed, "unchanged": difference.Unchanged,
								"limitations": difference.Limitations}
						}
					}
					queries = append(queries, Object{"query_id": observation.QueryID, "state": observation.State,
						"reason": observation.Reason, "answered": observation.Answered, "columns": observation.Columns,
						"rows": observation.Rows, "row_count": observation.RowCount, "drift": observation.Drift,
						"fresh": observation.Fresh, "stale": observation.Stale, "observed_at": observation.ObservedAt,
						"expires_at": observation.ExpiresAt, "max_age_minutes": observation.MaxAgeMinutes,
						"truncated": observation.Limit, "key": observation.Key, "key_ready": observation.KeyReady,
						"differential": differential})
				}
				entry["queries"] = queries
				entry["absent_queries"] = absent
				break
			}
			items = append(items, entry)
		}
		out = Object{"workspace_id": t.WS, "host": osqueryHostPublic(host, runs, t.now), "items": items,
			"limitations": "Posture is reported evidence only: value/missing/error/absent are distinct, every answer carries its own freshness, and an absent or errored query never establishes that the host lacks the fact."}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryRuns(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	hostKey := r.URL.Query().Get("host_key")
	if len(hostKey) > 255 || strings.ContainsAny(hostKey, "\x00\r\n") {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	packID := r.URL.Query().Get("pack_id")
	if packID != "" && len(packID) != 36 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, run := range runs {
			if hostKey != "" && Str(run, "host_key") != hostKey {
				continue
			}
			if packID != "" && Str(run, "pack_id") != packID {
				continue
			}
			filtered = append(filtered, run)
		}
		sort.Slice(filtered, func(i, j int) bool {
			if Str(filtered[i], "finished_at") != Str(filtered[j], "finished_at") {
				return Str(filtered[i], "finished_at") > Str(filtered[j], "finished_at")
			}
			return Str(filtered[i], "id") < Str(filtered[j], "id")
		})
		items := []Object{}
		for _, run := range filtered {
			if len(items) == osqueryReadLimit {
				break
			}
			// Results are served verbatim: no reordering, no column promotion.
			items = append(items, Clone(run))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": osqueryReadLimit,
			"limitations": "Runs are immutable evidence newest first. Empty, errored and absent results stay distinct; no result asserts a fact beyond its own observation time."}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) osqueryRunGet(w http.ResponseWriter, r *http.Request) {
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
		run, err := t.discoveryGet(r.Context(), "osquery_runs", id)
		if err != nil {
			return err
		}
		out = Clone(run)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

// osqueryRunCreate retains one immutable host submission. Only an enrolled,
// non-revoked host may report; the run must name a current pack revision of
// the matching platform with a matching definition hash, and its query set must
// be exactly interpretable against that revision. Nothing is inferred about a
// query the host did not report: it is recorded as absent from this run.
func (s *Server) osqueryRunCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body osquery.RunProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		osqueryFailure(w, osquery.ErrInput)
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
		if found {
			run, err := t.discoveryGet(r.Context(), "osquery_runs", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, run, "engineer"); err != nil {
				return err
			}
			result = Clone(run)
			return nil
		}
		pack, err := t.discoveryGet(r.Context(), "osquery_packs", body.PackID)
		if err != nil {
			return err
		}
		if Str(pack, "platform") != body.Platform {
			return osquery.ErrInput
		}
		hosts, err := t.discoveryRows(r.Context(), "osquery_hosts")
		if err != nil {
			return err
		}
		var host Object
		for _, candidate := range hosts {
			if Str(candidate, "host_key") != body.HostKey {
				continue
			}
			if Str(candidate, "state") != "enrolled" {
				return osquery.ErrInput
			}
			host = candidate
			break
		}
		if host == nil {
			return osquery.ErrInput
		}
		if Str(host, "platform") != body.Platform || Str(host, "hostname") != body.Hostname {
			return osquery.ErrInput
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		if len(runs) >= osqueryRunLimit {
			return errSNMPBudget
		}
		// The declared question set comes from the stored revision, never from
		// the submission: a host cannot extend what it was asked.
		var raw []any
		if err := json.Unmarshal([]byte(Marshal(pack["queries"])), &raw); err != nil {
			return osquery.ErrInput
		}
		declared, err := osquery.QueriesFrom(raw)
		if err != nil {
			return err
		}
		declaredByID := map[string]bool{}
		for _, query := range declared.List {
			declaredByID[query.ID] = true
		}
		for _, reported := range body.Results {
			if !declaredByID[reported.QueryID] {
				return osquery.ErrInput
			}
		}
		run, err := t.osqueryStoreRun(r.Context(), pack, host, body, p.ID, nil)
		if err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": run["id"]}); err != nil {
			return err
		}
		result = Clone(run)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

// osqueryRunProposal rebuilds one retained run into the typed proposal used for
// differential and projection work. A run that cannot be rebuilt exactly is an
// error rather than a partial answer.
func osqueryRunProposal(run Object) (osquery.RunProposal, error) {
	proposal := osquery.RunProposal{
		PackID: Str(run, "pack_id"), HostKey: Str(run, "host_key"), Hostname: Str(run, "hostname"),
		Platform: Str(run, "platform"), StartedAt: Str(run, "started_at"),
		FinishedAt: Str(run, "finished_at"), Reason: Str(run, "reason"),
	}
	var raw []any
	if err := json.Unmarshal(Marshal(run["queries"]), &raw); err != nil {
		return proposal, osquery.ErrInput
	}
	for _, item := range raw {
		object, ok := item.(map[string]any)
		if !ok {
			return proposal, osquery.ErrInput
		}
		entry := Object(object)
		result := osquery.Result{QueryID: Str(entry, "query_id"), State: Str(entry, "state"),
			Reason: Str(entry, "reason"), DurationMS: Num(entry, "duration_ms")}
		if columns, ok := entry["columns"].([]any); ok {
			for _, column := range columns {
				if name, ok := column.(string); ok {
					result.Columns = append(result.Columns, name)
				}
			}
		}
		if rows, ok := entry["rows"].([]any); ok {
			for _, row := range rows {
				cells, ok := row.([]any)
				if !ok {
					continue
				}
				line := make([]string, 0, len(cells))
				for _, cell := range cells {
					text, _ := cell.(string)
					line = append(line, text)
				}
				result.Rows = append(result.Rows, line)
			}
		}
		proposal.Results = append(proposal.Results, result)
	}
	return proposal, nil
}

// osqueryHostState projects one host's newest comparable evidence per query for
// a single pack revision, each fact bound to its own observation clock. A late
// older snapshot can never overwrite a newer one, and when the newest
// observation of a query is errored, drifted or truncated the projection
// reports that instead of falling back to a stale answer.
func (s *Server) osqueryHostState(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	freshness := int64(3600)
	if raw := r.URL.Query().Get("fresh_seconds"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 60 || value > 86400 {
			osqueryFailure(w, osquery.ErrInput)
			return
		}
		freshness = value
	}
	packID := r.URL.Query().Get("pack_id")
	if len(packID) != 36 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	id := r.PathValue("id")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		host, err := t.discoveryGet(r.Context(), "osquery_hosts", id)
		if err != nil {
			return err
		}
		pack, err := t.discoveryGet(r.Context(), "osquery_packs", packID)
		if err != nil {
			return err
		}
		var raw []any
		if err := json.Unmarshal(Marshal(pack["queries"]), &raw); err != nil {
			return osquery.ErrInput
		}
		declared, err := osquery.QueriesFrom(raw)
		if err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "osquery_runs")
		if err != nil {
			return err
		}
		// Only runs bound to this exact revision and definition hash are
		// interpretable against it; anything else is not silently reinterpreted.
		history := []osquery.RunProposal{}
		for _, run := range runs {
			if Str(run, "host_key") != Str(host, "host_key") || Str(run, "pack_id") != packID {
				continue
			}
			if Str(run, "pack_hash") != Str(pack, "definition_hash") {
				continue
			}
			proposal, err := osqueryRunProposal(run)
			if err != nil {
				continue
			}
			history = append(history, proposal)
		}
		state, err := osquery.ProjectHost(declared, history, t.now, time.Duration(freshness)*time.Second)
		if err != nil {
			return err
		}
		state.PackID, state.PackRevision, state.PackHash = packID, Num(pack, "revision"), Str(pack, "definition_hash")
		queries := []Object{}
		for _, entry := range state.Queries {
			var differential any
			if entry.Differential != nil {
				differential = Object{"comparable": entry.Differential.Comparable, "reason": entry.Differential.Reason,
					"earlier_observed_at": entry.Differential.EarlierAt, "later_observed_at": entry.Differential.LaterAt,
					"earlier_rows": entry.Differential.EarlierRows, "later_rows": entry.Differential.LaterRows,
					"added": entry.Differential.Added, "removed": entry.Differential.Removed,
					"changed": entry.Differential.Changed, "unchanged": entry.Differential.Unchanged,
					"limitations": entry.Differential.Limitations}
			}
			queries = append(queries, Object{"query_id": entry.QueryID, "state": entry.State,
				"answered": entry.Answered, "key": entry.Key, "key_ready": entry.KeyReady,
				"observed_at": entry.ObservedAt, "expires_at": entry.ExpiresAt,
				"fresh": entry.Fresh, "stale": entry.Stale, "row_count": entry.RowCount,
				"drift": entry.Drift, "differential": differential})
		}
		out = Object{"workspace_id": t.WS, "host": osqueryHostPublic(host, runs, t.now),
			"pack_id": packID, "pack_revision": Num(pack, "revision"), "pack_hash": Str(pack, "definition_hash"),
			"as_of": state.AsOf, "stale": state.Stale, "freshness_seconds": freshness,
			"queries": queries, "absent_queries": state.Absent, "limitations": state.Limitations}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

// osqueryStoreRun writes one run row from a validated proposal against the
// stored pack revision. Both the operator route and the signed agent route use
// it, so the two paths cannot drift in what they retain; extra records the
// transport wants to keep (key id, sequence, envelope digest) go in provenance
// and are stored beside the run rather than inside the declared answer fields.
func (t *Tx) osqueryStoreRun(ctx context.Context, pack, host Object, body osquery.RunProposal,
	actor string, provenance Object) (Object, error) {
	results := make([]any, 0, len(body.Results))
	for _, reported := range body.Results {
		columns := make([]any, 0, len(reported.Columns))
		for _, column := range reported.Columns {
			columns = append(columns, column)
		}
		rows := make([]any, 0, len(reported.Rows))
		for _, line := range reported.Rows {
			cells := make([]any, 0, len(line))
			for _, cell := range line {
				cells = append(cells, cell)
			}
			rows = append(rows, cells)
		}
		entry := Object{"query_id": reported.QueryID, "state": reported.State,
			"columns": columns, "rows": rows, "duration_ms": reported.DurationMS}
		if reported.Reason != "" {
			entry["reason"] = reported.Reason
		}
		results = append(results, entry)
	}
	state := "complete"
	for _, reported := range body.Results {
		if reported.State == "error" {
			state = "partial"
		}
	}
	run := NewObject(t.now, Object{
		"schema_version": 1, "record_type": "osquery_run",
		"pack_id": body.PackID, "pack_revision": Num(pack, "revision"),
		"pack_hash": Str(pack, "definition_hash"),
		"host_key":  body.HostKey, "hostname": body.Hostname, "platform": body.Platform,
		"started_at": body.StartedAt, "finished_at": body.FinishedAt,
		"queries": results, "state": state, "received_at": Stamp(t.now),
		"reason": body.Reason, "submitted_by": actor,
	})
	if provenance != nil {
		run["provenance"] = provenance
	}
	if err := t.discoveryPut(ctx, "osquery_runs", run, 0); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, actor, "osquery_run.retained", Str(run, "id"), Object{
		"pack_id": body.PackID, "pack_revision": Num(pack, "revision"),
		"host_key": body.HostKey, "state": state, "finished_at": body.FinishedAt,
		"reason": body.Reason}); err != nil {
		return nil, err
	}
	if err := t.Change(ctx, "osquery_runs", Str(run, "id"), ""); err != nil {
		return nil, err
	}
	return run, nil
}

// osqueryDeclared rebuilds the declared question set from a stored revision.
func osqueryDeclared(pack Object) (osquery.Queries, error) {
	var raw []any
	if err := json.Unmarshal([]byte(Marshal(pack["queries"])), &raw); err != nil {
		return osquery.Queries{}, osquery.ErrInput
	}
	return osquery.QueriesFrom(raw)
}

// decodeBytes decodes one exact JSON document from bytes, rejecting trailing
// data. The agent payload is already signature-checked, but it still has to be
// exactly one value or the server would be guessing which part was signed.
func decodeBytes(raw []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return osquery.ErrInput
	}
	return nil
}
