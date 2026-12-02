package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/discovery"
	"noc.local/platform/internal/evidence"
)

const discoveryPlanLimit = 50
const discoveryRunLimit = 100

var errDiscoveryInput = errors.New("invalid bounded discovery plan")
var errDiscoveryBudget = errors.New("discovery retained-record budget exceeded")

func (s *Server) registerDiscoveryRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/discovery/plans", s.discoveryPlans)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/discovery/plans", s.discoveryPropose)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/discovery/plans/{id}", s.discoveryPlan)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/discovery/plans/{id}/approve", s.discoveryApprove)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/discovery/plans/{id}/revoke", s.discoveryRevoke)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/discovery/plans/{id}/runs", s.discoveryRun)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/discovery/runs/{id}", s.discoveryRunRead)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/discovery/runs", s.networkRuns("address"))
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/discovery/runs/{id}/cancel", s.networkCancel("address"))
}

// discoveryTable bounds the tables sharing the discovery-style versioned
// records workflow: native discovery, the approved SNMP workflow and link
// claims (ADR-044).
var discoveryTables = [...]string{
	"discovery_plans", "discovery_runs", "snmp_plans", "snmp_runs",
	"link_claims", "interface_entities", "vlan_entities",
	"osquery_packs", "osquery_hosts", "osquery_runs",
	"zeek_sensors", "zeek_runs", "zeek_observations",
	"osquery_agent_keys", "osquery_agent_receipts",
	"zeek_sensor_keys", "zeek_sensor_receipts",
}

func discoveryTable(table string) bool {
	for _, candidate := range discoveryTables {
		if table == candidate {
			return true
		}
	}
	return false
}

func discoveryMutable(table string) bool {
	switch table {
	case "osquery_runs", "zeek_runs", "zeek_observations", "osquery_agent_receipts", "zeek_sensor_receipts":
		return false
	}
	return discoveryTable(table)
}

func (t *Tx) discoveryGet(ctx context.Context, table, id string) (Object, error) {
	if !discoveryTable(table) || !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var row Object
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		return row, nil
	}
	row := t.mem.Rows[t.WS][table][id]
	if row == nil {
		return nil, ErrNotFound
	}
	return Clone(row), nil
}

func (t *Tx) discoveryRows(ctx context.Context, table string) ([]Object, error) {
	if !discoveryTable(table) {
		return nil, ErrNotFound
	}
	result := []Object{}
	if t.sql != nil {
		// Bounded workspace state; limits are enforced on insertion under the
		// same workspace transaction/cursor lock as all discovery writes.
		rows, err := t.sql.Query(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 ORDER BY id LIMIT 5001", t.WS)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			result = append(result, row)
		}
		return result, rows.Err()
	}
	for _, row := range t.mem.Rows[t.WS][table] {
		result = append(result, Clone(row))
	}
	return result, nil
}

func (t *Tx) discoveryPut(ctx context.Context, table string, row Object, expected int64) error {
	if !discoveryTable(table) || !validID.MatchString(Str(row, "id")) {
		return ErrNotFound
	}
	row["workspace_id"], row["updated_at"], row["version"] = t.WS, Stamp(t.now), expected+1
	if t.sql != nil {
		if expected == 0 {
			_, err := t.sql.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", t.WS, Str(row, "id"), Marshal(row))
			return err
		}
		tag, err := t.sql.Exec(ctx, "UPDATE "+table+" SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(row, "id"), Marshal(row), expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	old := t.mem.Rows[t.WS][table][Str(row, "id")]
	if expected == 0 && old != nil || expected > 0 && (old == nil || Num(old, "version") != expected) {
		return ErrConflict
	}
	t.mem.Rows[t.WS][table][Str(row, "id")] = Clone(row)
	return nil
}

func discoveryConfig(row Object) (discovery.Config, error) {
	var config discovery.Config
	if evidence.Strict(Marshal(row["config"]), &config) != nil {
		return config, errDiscoveryInput
	}
	_, err := config.Addresses()
	return config, err
}

func (t *Tx) discoveryAuthority(ctx context.Context, p Principal, row Object, action string) (Membership, error) {
	m, err := t.sharedViewMembership(ctx, p, action == "read")
	if err != nil {
		return m, err
	}
	if !allowed(m, action) || row != nil && !visible(m, row) {
		return m, ErrNotFound
	}
	return m, nil
}

func discoveryFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, errDiscoveryInput) {
		problem(w, 400, "invalid_discovery_plan", "Supply a bounded exact-address discovery plan and review reason.")
	} else if errors.Is(err, errDiscoveryBudget) {
		problem(w, 422, "discovery_capacity", "Retained discovery capacity is reached. Existing plans and observations are preserved.")
	} else {
		failure(w, err)
	}
}

func (s *Server) discoveryPlans(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	result := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, err := t.discoveryAuthority(r.Context(), p, nil, "read")
		if err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "discovery_plans")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if visible(current, row) {
				result = append(result, row)
			}
		}
		sort.Slice(result, func(i, j int) bool { return Str(result[i], "created_at") > Str(result[j], "created_at") })
		return nil
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 200, Object{"workspace_id": m.ID, "items": result, "limit": discoveryPlanLimit, "limitations": "Address reachability evidence only. No automatic asset adoption, absence, topology or service-health inference."})
}

func (s *Server) discoveryPlan(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "discovery_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "read"); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "discovery_runs")
		if err != nil {
			return err
		}
		matching := []Object{}
		for _, run := range runs {
			if Str(run, "plan_id") == Str(row, "id") {
				matching = append(matching, run)
			}
		}
		sort.Slice(matching, func(i, j int) bool { return Str(matching[i], "created_at") > Str(matching[j], "created_at") })
		result = Object{"plan": row, "runs": matching}
		return nil
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) discoveryPropose(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Name            string           `json:"name"`
		Site            string           `json:"site"`
		Reason          string           `json:"reason"`
		ValidityMinutes int              `json:"validity_minutes"`
		Config          discovery.Config `json:"config"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Name) == "" || len(body.Name) > 128 || strings.ContainsAny(body.Name, "\x00\r\n") || strings.TrimSpace(body.Site) == "" || len(body.Site) > 128 || strings.ContainsAny(body.Site, "\x00\r\n") || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || body.ValidityMinutes < 1 || body.ValidityMinutes > 1440 {
		discoveryFailure(w, errDiscoveryInput)
		return
	}
	if body.Config.Exclusions == nil {
		body.Config.Exclusions = []string{}
	}
	if body.Config.Ports == nil {
		body.Config.Ports = []uint16{}
	}
	addresses, err := body.Config.Addresses()
	if err != nil {
		discoveryFailure(w, errDiscoveryInput)
		return
	}
	resolved := make([]string, len(addresses))
	for index, address := range addresses {
		resolved[index] = address.String()
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		discoveryFailure(w, errDiscoveryInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, Object{"site": body.Site}, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result, err = t.discoveryGet(r.Context(), "discovery_plans", Str(cached, "id"))
			if err != nil {
				return err
			}
			_, err = t.discoveryAuthority(r.Context(), p, result, "engineer")
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "discovery_plans")
		if err != nil {
			return err
		}
		if len(rows) >= discoveryPlanLimit {
			return errDiscoveryBudget
		}
		result = NewObject(t.now, Object{"schema_version": 1, "record_type": "discovery_plan", "name": body.Name, "site": body.Site, "reason": body.Reason, "config": body.Config, "validity_minutes": body.ValidityMinutes, "requested_by": p.ID, "state": "proposed", "config_hash": HashToken(string(Marshal(body.Config))), "target_count": len(addresses), "resolved_targets": resolved})
		if err = t.discoveryPut(r.Context(), "discovery_plans", result, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "discovery.proposed", Str(result, "id"), Object{"site": body.Site, "config_hash": result["config_hash"], "targets": body.Config.Targets, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "discovery_plans", Str(result, "id"), body.Site); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": result["id"]})
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) discoveryApprove(w http.ResponseWriter, r *http.Request) {
	s.discoveryTransition(w, r, true)
}
func (s *Server) discoveryRevoke(w http.ResponseWriter, r *http.Request) {
	s.discoveryTransition(w, r, false)
}

func (s *Server) discoveryTransition(w http.ResponseWriter, r *http.Request, approve bool) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if decode(r, &body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		discoveryFailure(w, errDiscoveryInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "discovery_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "approve"); err != nil {
			return err
		}
		version := Num(row, "version")
		if r.Header.Get("If-Match") != fmt.Sprint(version) {
			return ErrConflict
		}
		if approve {
			if Str(row, "state") != "proposed" {
				return ErrConflict
			}
			if Str(row, "requested_by") == p.ID {
				return ErrSeparation
			}
			if _, err = discoveryConfig(row); err != nil {
				return errDiscoveryInput
			}
			requester := Principal{ID: Str(row, "requested_by")}
			if _, err = t.discoveryAuthority(r.Context(), requester, row, "engineer"); err != nil {
				return err
			}
			connector := NewObject(t.now, Object{"name": "Discovery · " + Str(row, "name"), "kind": "native_discovery", "site": row["site"], "state": "active", "inventory_scope_hash": row["config_hash"], "discovery_plan_id": row["id"], "description": "Approved central address observations. Inventory adoption requires separate operator review."})
			if err = t.Put(r.Context(), "connectors", connector, 0); err != nil {
				return err
			}
			row["connector_id"], row["approved_by"], row["approved_at"], row["expires_at"], row["state"] = connector["id"], p.ID, Stamp(t.now), Stamp(t.now.Add(time.Duration(Num(row, "validity_minutes"))*time.Minute)), "approved"
		} else {
			if Str(row, "state") == "revoked" {
				return ErrConflict
			}
			row["state"], row["revoked_by"], row["revoked_at"] = "revoked", p.ID, Stamp(t.now)
		}
		row["review_reason"] = body.Reason
		if err = t.discoveryPut(r.Context(), "discovery_plans", row, version); err != nil {
			return err
		}
		action := "discovery.revoked"
		if approve {
			action = "discovery.approved"
		}
		if err = t.Audit(r.Context(), p.Name, action, Str(row, "id"), Object{"config_hash": row["config_hash"], "reason": body.Reason, "expires_at": row["expires_at"]}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "discovery_plans", Str(row, "id"), Str(row, "site")); err != nil {
			return err
		}
		result = row
		return nil
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (t *Tx) discoveryRunAuthority(ctx context.Context, p Principal, plan, run Object) error {
	if _, err := t.discoveryAuthority(ctx, p, plan, "engineer"); err != nil {
		return err
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(plan, "expires_at"))
	if err != nil || !expires.After(t.now) || Str(plan, "state") != "approved" || Str(plan, "approved_by") == Str(plan, "requested_by") {
		return ErrConflict
	}
	if _, err := t.discoveryAuthority(ctx, Principal{ID: Str(plan, "approved_by")}, plan, "approve"); err != nil {
		return err
	}
	config, err := discoveryConfig(plan)
	if err != nil || HashToken(string(Marshal(config))) != Str(plan, "config_hash") {
		return ErrConflict
	}
	if run != nil {
		lease, err := time.Parse(time.RFC3339Nano, Str(run, "lease_until"))
		if err != nil || !lease.After(t.now) || Str(run, "state") != "running" || Str(plan, "active_run_id") != Str(run, "id") || Str(run, "config_hash") != Str(plan, "config_hash") || Num(run, "plan_version") != Num(plan, "version") {
			return ErrConflict
		}
	}
	connector, err := t.Get(ctx, "connectors", Str(plan, "connector_id"))
	if err != nil || Str(connector, "state") != "active" || Str(connector, "site") != Str(plan, "site") || Str(connector, "inventory_scope_hash") != Str(plan, "config_hash") {
		return ErrConflict
	}
	return nil
}

func (s *Server) discoveryRun(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason        string `json:"reason"`
		ExecutionMode string `json:"execution_mode,omitempty"`
	}
	key := r.Header.Get("Idempotency-Key")
	if decode(r, &body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || key == "" || len(key) > 128 {
		discoveryFailure(w, errDiscoveryInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	if body.ExecutionMode != "" {
		s.queueNetworkRun(w, r, p, m, "address", body.Reason, body.ExecutionMode, hash)
		return
	}
	var run Object
	var config discovery.Config
	replay := false
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		plan, err := t.discoveryGet(r.Context(), "discovery_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, plan, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			run, err = t.discoveryGet(r.Context(), "discovery_runs", Str(cached, "id"))
			replay = true
			return err
		}
		if r.Header.Get("If-Match") != fmt.Sprint(Num(plan, "version")) {
			return ErrConflict
		}
		if err = t.discoveryRunAuthority(r.Context(), p, plan, nil); err != nil {
			return err
		}
		if active, err := t.networkHasBackground(r.Context()); err != nil {
			return err
		} else if active {
			return ErrConflict
		}
		allRuns, err := t.discoveryRows(r.Context(), "discovery_runs")
		if err != nil {
			return err
		}
		count := 0
		for _, candidate := range allRuns {
			if Str(candidate, "plan_id") == Str(plan, "id") {
				count++
			}
			if Str(candidate, "state") == "running" {
				lease, err := time.Parse(time.RFC3339Nano, Str(candidate, "lease_until"))
				if err != nil || lease.After(t.now) {
					return ErrConflict // one active bounded network run per workspace
				}
			}
		}
		if count >= discoveryRunLimit {
			return errDiscoveryBudget
		}
		config, err = discoveryConfig(plan)
		if err != nil {
			return errDiscoveryInput
		}
		run = NewObject(t.now, Object{"schema_version": 1, "plan_id": plan["id"], "site": plan["site"], "config_hash": plan["config_hash"], "config": config, "connector_id": plan["connector_id"], "state": "running", "requested_by": p.ID, "reason": body.Reason, "lease_until": Stamp(t.now.Add(40 * time.Second)), "generation": 1, "snapshot_id": ID()})
		previousVersion := Num(plan, "version")
		plan["active_run_id"] = run["id"]
		if err = t.discoveryPut(r.Context(), "discovery_plans", plan, previousVersion); err != nil {
			return err
		}
		run["plan_version"] = plan["version"]
		if err = t.discoveryPut(r.Context(), "discovery_runs", run, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "discovery.started", Str(run, "id"), Object{"plan_id": plan["id"], "config_hash": plan["config_hash"], "reason": body.Reason}); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": run["id"]})
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	if replay {
		respond(w, 200, run)
		return
	}
	scanner := discovery.Scanner{Authorize: func(ctx context.Context) error {
		return s.Store.With(ctx, m.ID, func(t *Tx) error {
			plan, err := t.discoveryGet(ctx, "discovery_plans", r.PathValue("id"))
			if err != nil {
				return err
			}
			currentRun, err := t.discoveryGet(ctx, "discovery_runs", Str(run, "id"))
			if err != nil {
				return err
			}
			return t.discoveryRunAuthority(ctx, p, plan, currentRun)
		})
	}}
	result, scanErr := scanner.Run(r.Context(), config)
	if scanErr != nil || result.Validate() != nil {
		result.State = "failed"
	}
	// Retain the result even after the browser disconnects. A short independent
	// commit context never extends network authority or resumes the scan.
	commitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = s.Store.With(commitCtx, m.ID, func(t *Tx) error {
		current, err := t.discoveryGet(commitCtx, "discovery_runs", Str(run, "id"))
		if err != nil {
			return err
		}
		plan, err := t.discoveryGet(commitCtx, "discovery_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if err := finishAddress(commitCtx, t, p, plan, current, result, ""); err != nil {
			return err
		}
		run = current
		return nil
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 200, run)
}

// Reachability is an incomplete census. Carry prior candidates forward rather
// than using lack of response to mark a configured or observed asset absent.
// Existing explicit inventory-review/adoption contracts remain unchanged.
func (t *Tx) publishDiscoveryInventory(ctx context.Context, plan, run Object, result discovery.Result) error {
	connector, err := t.Get(ctx, "connectors", Str(plan, "connector_id"))
	if err != nil {
		return err
	}
	previous, err := t.inventoryRows(ctx, "inventory_candidates", Str(connector, "id"))
	if err != nil {
		return err
	}
	items := map[string]InventoryItem{}
	for _, candidate := range previous {
		items[Str(candidate, "source_id")] = InventoryItem{SourceAssetID: Str(candidate, "source_id"), Name: Str(candidate, "source_name"), IP: Str(candidate, "source_ip"), Type: Str(candidate, "source_type"), SourceStatus: "present"}
	}
	for _, observation := range result.Observations {
		if !observation.Reachable {
			continue
		}
		name := observation.Address
		if len(observation.Names) > 0 {
			name = observation.Names[0]
		}
		sourceID := "discovery:ip:" + observation.Address
		items[sourceID] = InventoryItem{SourceAssetID: sourceID, Name: name, IP: observation.Address, Type: "Address observation", SourceStatus: "present"}
	}
	list := make([]InventoryItem, 0, len(items))
	for _, item := range items {
		list = append(list, item)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].SourceAssetID < list[j].SourceAssetID })
	observedItems := []InventoryItem{}
	for _, observation := range result.Observations {
		if observation.Reachable {
			observedItems = append(observedItems, items["discovery:ip:"+observation.Address])
		}
	}
	snapshot := Object{"id": run["snapshot_id"], "workspace_id": t.WS, "connector_id": connector["id"], "scope_hash": plan["config_hash"], "observed_at": result.CompletedAt, "expected_count": len(observedItems), "state": "completed", "created_at": Stamp(t.now), "completed_at": Stamp(t.now), "census_complete": false, "positive_observations": len(observedItems), "carried_observations": len(list) - len(observedItems)}
	batch := InventoryBatch{SchemaVersion: 1, SnapshotID: Str(snapshot, "id"), ScopeHash: Str(snapshot, "scope_hash"), ExpectedCount: len(observedItems), BatchIndex: 0, Items: observedItems}
	batch.ObservedAt, err = time.Parse(time.RFC3339Nano, result.CompletedAt)
	if err != nil || validateInventory(batch) != nil {
		return errDiscoveryInput
	}
	entry := Object{"payload_hash": HashToken(string(Marshal(batch))), "items": observedItems}
	if t.sql != nil {
		if _, err = t.sql.Exec(ctx, "INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count) VALUES($1,$2,$3,$4,$5,$6)", t.WS, snapshot["id"], connector["id"], snapshot["scope_hash"], snapshot["observed_at"], len(observedItems)); err != nil {
			return err
		}
		if _, err = t.sql.Exec(ctx, "INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES($1,$2,$3,0,$4,$5)", t.WS, snapshot["id"], connector["id"], entry["payload_hash"], Marshal(observedItems)); err != nil {
			return err
		}
		if _, err = t.sql.Exec(ctx, "UPDATE inventory_snapshots SET state='completed',completed_at=$3 WHERE workspace_id=$1 AND id=$2", t.WS, snapshot["id"], t.now); err != nil {
			return err
		}
	} else {
		if t.mem.InventorySnapshots == nil {
			t.mem.InventorySnapshots = map[string]Object{}
		}
		if t.mem.InventoryBatches == nil {
			t.mem.InventoryBatches = map[string]map[int]Object{}
		}
		t.mem.InventorySnapshots[t.WS+":"+Str(snapshot, "id")] = Clone(snapshot)
		t.mem.InventoryBatches[t.WS+":"+Str(snapshot, "id")] = map[int]Object{0: Clone(entry)}
	}
	if err = t.publishInventory(ctx, connector, snapshot, list); err != nil {
		return err
	}
	// Correct source freshness independently: retained carry-forward records
	// are not newly observed. Only responses get a fresh observed_at clock.
	for _, observation := range result.Observations {
		if !observation.Reachable {
			continue
		}
		updated, err := t.Find(ctx, "inventory_candidates", Object{"connector_id": connector["id"], "source_id": "discovery:ip:" + observation.Address})
		if err != nil {
			return err
		}
		updated["observed_at"] = observation.ObservedAt
		if err = t.Put(ctx, "inventory_candidates", updated, Num(updated, "version")); err != nil {
			return err
		}
	}
	for _, candidate := range previous {
		found := false
		for _, observation := range result.Observations {
			found = found || observation.Reachable && Str(candidate, "source_ip") == observation.Address
		}
		if found {
			continue
		}
		updated, err := t.Find(ctx, "inventory_candidates", Object{"connector_id": connector["id"], "source_id": candidate["source_id"]})
		if err != nil {
			return err
		}
		updated["observed_at"], updated["snapshot_id"], updated["source_status"] = candidate["observed_at"], candidate["snapshot_id"], "unobserved"
		if err = t.Put(ctx, "inventory_candidates", updated, Num(updated, "version")); err != nil {
			return err
		}
	}
	connector, err = t.Get(ctx, "connectors", Str(connector, "id"))
	if err != nil {
		return err
	}
	connector["inventory_records"], connector["inventory_absent_records"], connector["discovery_census_complete"], connector["discovery_run_id"] = len(observedItems), 0, false, run["id"]
	if err = t.Put(ctx, "connectors", connector, Num(connector, "version")); err != nil {
		return err
	}
	run["positive_observations"] = len(observedItems)
	run["inventory_semantics"] = "positive_address_observations_only; no absence inference"
	return nil
}

func (s *Server) discoveryRunRead(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "discovery_runs", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "read"); err != nil {
			return err
		}
		result = row
		if Str(row, "state") == "running" {
			lease, err := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
			if err != nil || !lease.After(t.now) {
				result["visibility"] = "interrupted_unverified"
			}
		}
		return nil
	})
	if err != nil {
		discoveryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func finishAddress(ctx context.Context, t *Tx, p Principal, plan, current Object, result discovery.Result, forced string) error {
	state := result.State
	if forced != "" || t.discoveryRunAuthority(ctx, p, plan, current) != nil {
		state = "authorization_changed"
		if forced != "" {
			state = forced
		}
	}
	current["state"], current["result"], current["completed_at"], current["inventory_state"] = state, result, Stamp(t.now), "not_published"
	if state == "completed" {
		if err := t.publishDiscoveryInventory(ctx, plan, current, result); err != nil {
			return err
		}
		current["inventory_state"] = "review_required"
	}
	if err := t.discoveryPut(ctx, "discovery_runs", current, Num(current, "version")); err != nil {
		return err
	}
	if Str(plan, "state") != "revoked" && Str(plan, "active_run_id") == Str(current, "id") {
		delete(plan, "active_run_id")
		plan["latest_run_id"] = current["id"]
		if err := t.discoveryPut(ctx, "discovery_plans", plan, Num(plan, "version")); err != nil {
			return err
		}
	}
	if err := t.Audit(ctx, p.Name, "discovery.completed", Str(current, "id"), Object{"state": state, "observed": result.Observed, "expected": result.Expected, "inventory_state": current["inventory_state"]}); err != nil {
		return err
	}
	if err := t.Change(ctx, "discovery_plans", Str(plan, "id"), Str(plan, "site")); err != nil {
		return err
	}
	return nil
}
