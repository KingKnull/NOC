package platform

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func cleanFields(body Object, keys ...string) (Object, error) {
	out := Object{}
	known := map[string]bool{}
	for _, key := range keys {
		known[key] = true
	}
	for k, v := range body {
		if !known[k] {
			return nil, fmt.Errorf("unsupported field: %s", k)
		}
		text, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("invalid field type: %s must be text", k)
		}
		if len(text) > 16000 {
			return nil, fmt.Errorf("invalid field length")
		}
		out[k] = v
	}
	return out, nil
}
func required(o Object, keys ...string) error {
	for _, key := range keys {
		if strings.TrimSpace(Str(o, key)) == "" {
			return fmt.Errorf("%s is required", key)
		}
	}
	return nil
}

func validIncidentPriority(priority string) bool {
	switch priority {
	case "P1", "P2", "P3", "P4":
		return true
	default:
		return false
	}
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	permission := "write"
	if kind == "assets" || kind == "services" || kind == "runbooks" || kind == "policies" || kind == "monitoring_templates" || kind == "asset_service_links" || kind == "problems" {
		permission = "engineer"
	}
	if kind == "connectors" || kind == "oncall_schedules" || kind == "notification_routes" {
		permission = "configure"
	}
	p, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	if !tableOK(kind) || kind == "alerts" || kind == "notifications" {
		problem(w, 404, "not_found", "Create through an approved operational action.")
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	var result Object
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)))
	var credentialToken string
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if kind == "asset_service_links" {
			if _, _, err := t.serviceLinkAuthority(r.Context(), m, body); err != nil {
				return err
			}
		}
		cached, found, cacheErr := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if cacheErr != nil {
			return cacheErr
		}
		if found {
			if kind == "incidents" && Str(body, "template_id") != "" {
				preset, e := t.Get(r.Context(), "runbooks", Str(body, "template_id"))
				if e != nil {
					return e
				}
				if e = t.incidentTemplateAuthority(r.Context(), m, preset); e != nil {
					return e
				}
				if Num(preset, "version") != Num(cached, "template_version") {
					return ErrConflict
				}
			}
			if kind == "oncall_schedules" {
				current, err := t.Get(r.Context(), kind, Str(cached, "id"))
				if err != nil {
					return err
				}
				if !visible(m, current) {
					return ErrNotFound
				}
				if Str(current, "replaces_id") != "" {
					if _, err = t.replacementSource(r.Context(), m, current, false); err != nil {
						return err
					}
				}
				for _, key := range []string{"primary_id", "secondary_id"} {
					if _, err := t.PagingMember(r.Context(), Str(current, key), Str(current, "site")); err != nil {
						return err
					}
				}
			}
			if kind == "problems" {
				current, err := t.Get(r.Context(), kind, Str(cached, "id"))
				if err != nil {
					return err
				}
				if err = t.problemRecordAuthority(r.Context(), m, current); err != nil {
					return err
				}
				if _, err = t.problemOwner(r.Context(), Str(current, "owner_id"), Str(current, "site")); err != nil {
					return err
				}
			}
			if !visible(m, cached) || (kind == "monitoring_templates" && !templateManageable(m, cached)) || (kind == "services" && !serviceManageable(m, cached)) {
				return ErrNotFound
			}
			result = cached
			return nil
		}
		var err error
		result, err = s.createResource(r.Context(), t, p, m, kind, body)
		if err != nil {
			return err
		}
		if err = t.Put(r.Context(), kind, result, 0); err != nil {
			return err
		}
		if kind == "problems" {
			if err = t.appendProblem(r.Context(), result, p, "created", Object{"summary": Str(result, "summary")}, 1); err != nil {
				return err
			}
		}
		if kind == "connectors" {
			credentialToken = Token()
			if t.sql != nil {
				if _, err = t.sql.Exec(r.Context(), "INSERT INTO connector_credentials(connector_id,workspace_id,token_hash) VALUES($1,$2,$3)", Str(result, "id"), m.ID, HashToken(credentialToken)); err != nil {
					return err
				}
			}
		}
		if err = t.Audit(r.Context(), p.Name, kind+".created", Str(result, "id"), Object{"name": Str(result, "name"), "summary": Str(result, "summary")}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), kind, Str(result, "id"), Str(result, "site")); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "must ") {
			problem(w, 400, "invalid_request", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	if credentialToken != "" {
		if s.Store.Pool == nil {
			s.mu.Lock()
			s.credential[Str(result, "id")] = struct{ WS, Hash string }{m.ID, HashToken(credentialToken)}
			s.mu.Unlock()
		}
		result["credential_token"] = credentialToken
	}
	respond(w, 201, filterAudience(result, m))
}
func (s *Server) createResource(ctx context.Context, t *Tx, p Principal, m Membership, kind string, body Object) (Object, error) {
	var o Object
	var err error
	switch kind {
	case "problems":
		return t.createProblem(ctx, p, m, body)
	case "monitoring_templates":
		return s.createMonitoringTemplate(ctx, t, p, m, body)
	case "asset_service_links":
		return t.createServiceLink(ctx, p, m, body)
	case "oncall_schedules", "notification_routes":
		return s.createCoordination(ctx, t, p, m, kind, body)
	case "assets":
		o, err = cleanFields(body, "name", "source_id", "connector_id", "ip", "type", "site", "owner", "service")
		if err == nil {
			err = required(o, "name", "source_id", "connector_id", "site", "type")
		}
		if err == nil {
			if connection, e := t.Get(ctx, "connectors", Str(o, "connector_id")); e != nil || !visible(m, connection) {
				return nil, ErrNotFound
			}
		}
		if err == nil && Str(o, "ip") != "" && net.ParseIP(Str(o, "ip")) == nil {
			err = fmt.Errorf("invalid IP address")
		}
		if err == nil {
			if _, findErr := t.Find(ctx, "assets", Object{"source_id": Str(o, "source_id"), "connector_id": Str(o, "connector_id")}); findErr == nil {
				return nil, ErrConflict
			} else if findErr != ErrNotFound {
				return nil, findErr
			}
			o["state"] = "unknown"
			o["last_seen"] = ""
		}
	case "services":
		o, err = cleanFields(body, "name", "owner", "criticality", "description", "site")
		if err == nil {
			err = required(o, "name", "owner")
		}
		if err == nil {
			for key, max := range map[string]int{"name": 256, "owner": 256, "description": 4000, "site": 256} {
				if len(Str(o, key)) > max || strings.ContainsRune(Str(o, key), 0) {
					return nil, fmt.Errorf("invalid service field %s", key)
				}
			}
			o["record_type"] = "service"
			if !serviceManageable(m, o) {
				return nil, ErrNotFound
			}
			if Str(o, "criticality") != "" && Str(o, "criticality") != "critical" && Str(o, "criticality") != "high" && Str(o, "criticality") != "medium" && Str(o, "criticality") != "low" {
				return nil, fmt.Errorf("invalid service criticality")
			}
			o["state"] = "unknown"
			o["measurement_note"] = "Service health requires an approved service-level signal."
		}
	case "incidents":
		o, err = cleanFields(body, "summary", "priority", "alert_id", "description", "service", "site", "template_id", "template_version")
		if err == nil {
			delete(o, "template_id")
			delete(o, "template_version")
			err = t.applyIncidentTemplate(ctx, m, o, body)
		}
		if err == nil {
			err = required(o, "summary", "priority")
		}
		if err == nil && !validIncidentPriority(Str(o, "priority")) {
			err = fmt.Errorf("invalid incident priority")
		}
		if err == nil && Str(o, "alert_id") != "" {
			alert, e := t.Get(ctx, "alerts", Str(o, "alert_id"))
			if e != nil || !visible(m, alert) {
				return nil, ErrNotFound
			}
			o["site"] = Str(alert, "site")
			o["service"] = Str(alert, "service")
			if Str(body, "template_id") != "" {
				if err = t.applyIncidentTemplate(ctx, m, o, body); err != nil {
					return nil, err
				}
			}
		}
		if err == nil {
			all, e := t.All(ctx, "incidents")
			if e != nil {
				return nil, e
			}
			o["number"] = fmt.Sprintf("INC-%04d", len(all)+1)
			o["state"] = "open"
			o["owner"] = p.Name
			o["owner_id"] = p.ID
			o["detected_at"] = Stamp(t.now)
			o["response_episode_id"] = ID()
			o["timeline"] = []any{Object{"action": "Incident opened", "author": p.Name, "at": Stamp(t.now)}}
		}
	case "maintenance":
		o, err = cleanFields(body, "name", "asset_id", "starts_at", "ends_at", "reason")
		if err == nil {
			err = required(o, "name", "asset_id", "starts_at", "ends_at", "reason")
		}
		if err == nil {
			asset, e := t.Get(ctx, "assets", Str(o, "asset_id"))
			if e != nil || !visible(m, asset) {
				return nil, ErrNotFound
			}
			o["site"] = Str(asset, "site")
			o["asset_name"] = Str(asset, "name")
			start, e1 := time.Parse(time.RFC3339, Str(o, "starts_at"))
			end, e2 := time.Parse(time.RFC3339, Str(o, "ends_at"))
			if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 7*24*time.Hour || end.Before(t.now) {
				return nil, fmt.Errorf("invalid maintenance window; end must follow start within seven days")
			}
			o["state"] = "requested"
			o["requester_id"] = p.ID
			o["requester"] = p.Name
		}
	case "runbooks":
		if Str(body, "record_type") == "incident_template" {
			o, err = createIncidentTemplate(t, p, m, body)
			break
		}
		o, err = cleanFields(body, "name", "summary", "content", "risk", "site")
		if err == nil {
			err = required(o, "name", "content", "risk")
		}
		if err == nil {
			o["owner"] = p.Name
			o["review_date"] = Stamp(t.now.Add(90 * 24 * time.Hour))
		}
	case "handovers":
		o, err = cleanFields(body, "name", "summary", "incoming", "site")
		if err == nil {
			err = required(o, "name", "summary")
		}
		if err == nil {
			snapshot := Object{}
			for _, table := range []string{"incidents", "alerts", "maintenance", "problems"} {
				rows, e := t.All(ctx, table)
				if e != nil {
					return nil, e
				}
				filtered := []Object{}
				for _, row := range rows {
					if visible(m, row) {
						filtered = append(filtered, filterAudience(row, m))
					}
				}
				snapshot[table] = filtered
			}
			tasks := []Object{}
			for _, incident := range snapshot["incidents"].([]Object) {
				owned, e := t.incidentTasks(ctx, Str(incident, "id"))
				if e != nil {
					return nil, e
				}
				for _, task := range owned {
					if visible(m, task) {
						tasks = append(tasks, filterAudience(task, m))
					}
				}
				if len(tasks) > 2000 {
					return nil, fmt.Errorf("invalid handover workstream budget; narrow the membership/site scope")
				}
			}
			snapshot["incident_workstreams"] = tasks
			problemTasks := []Object{}
			for _, investigation := range snapshot["problems"].([]Object) {
				owned, e := t.retainedRows(ctx, "problem_tasks", "problems", Str(investigation, "id"))
				if e != nil {
					return nil, e
				}
				for _, task := range owned {
					if visible(m, task) && (Str(task, "audience") != "restricted" || allowed(m, "configure")) {
						problemTasks = append(problemTasks, task)
					}
				}
				if len(problemTasks) > 2000 {
					return nil, fmt.Errorf("invalid handover corrective-task budget; narrow the scope")
				}
			}
			snapshot["problem_tasks"] = problemTasks
			o["snapshot"] = snapshot
			o["state"] = "awaiting_acceptance"
			o["outgoing_id"] = p.ID
			o["outgoing"] = p.Name
		}
	case "connectors":
		o, err = cleanFields(body, "name", "kind", "site", "inventory_scope_hash")
		if err == nil {
			err = required(o, "name", "kind")
		}
		if err == nil && Str(o, "kind") != "telegraf" && Str(o, "kind") != "lab" {
			err = fmt.Errorf("invalid connector kind")
		}
		if err == nil && Str(o, "kind") == "lab" && !s.Config.Dev {
			err = fmt.Errorf("invalid connector kind for production")
		}
		if err == nil && Str(o, "kind") == "telegraf" {
			err = required(o, "site")
		}
		if err == nil && Str(o, "inventory_scope_hash") != "" && (!inventoryHash.MatchString(Str(o, "inventory_scope_hash")) || Str(o, "site") == "") {
			err = fmt.Errorf("invalid inventory scope hash; explicit site and SHA256 are required")
		}
		if err == nil {
			o["state"] = "awaiting_events"
			o["last_seen"] = ""
			if Str(o, "kind") == "telegraf" {
				o["state"] = "awaiting_approval"
			}
		}
	case "policies":
		return s.createPolicy(ctx, t, p, m, body)
	default:
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !visible(m, o) {
		return nil, ErrNotFound
	}
	return NewObject(t.now, o), nil
}
func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	permission := "write"
	if r.PathValue("kind") == "runbooks" && action == "template-approve" {
		permission = "approve"
	}
	if r.PathValue("kind") == "runbooks" && action == "template-retire" {
		permission = "configure"
	}
	if r.PathValue("kind") == "problems" && action != "note" && action != "task-transition" {
		permission = "engineer"
	}
	if r.PathValue("kind") == "oncall_schedules" || r.PathValue("kind") == "notification_routes" {
		permission = "configure"
	}
	if r.PathValue("kind") == "policies" {
		permission = "engineer"
		if action == "activate" || action == "retire" {
			permission = "configure"
		}
	}
	if r.PathValue("kind") == "monitoring_templates" {
		permission = "engineer"
		if action == "retire" {
			permission = "configure"
		}
	}
	if r.PathValue("kind") == "asset_service_links" {
		permission = "engineer"
		if action == "retire" {
			permission = "configure"
		}
	}
	if r.PathValue("kind") == "services" && strings.HasPrefix(action, "catalog-") {
		permission = "engineer"
		if action == "catalog-approve" {
			permission = "approve"
		}
		if action == "catalog-retire" {
			permission = "configure"
		}
	}
	if action == "approve" {
		permission = "approve"
	}
	if action == "rotate-credential" || action == "disable" {
		permission = "configure"
	}
	if action == "simulate" {
		permission = "engineer"
	}
	if action == "monitoring-profile" || action == "monitoring-template" {
		permission = "engineer"
	}
	if action == "approve-monitoring-profile" {
		permission = "approve"
	}
	if r.PathValue("kind") == "inventory_candidates" {
		permission = "engineer"
	}
	if action == "inventory-scope" || action == "abandon-inventory" {
		permission = "configure"
	}
	if action == "condition-propose" {
		permission = "engineer"
	}
	if action == "condition-approve" {
		permission = "approve"
	}
	if action == "condition-retire" || action == "condition-reconcile" {
		permission = "configure"
	}
	if action == "collector-propose" {
		permission = "engineer"
	}
	if action == "collector-approve" {
		permission = "approve"
	}
	_, repairAction := collectorRepairFields[action]
	repairAction = repairAction && r.PathValue("kind") == "connectors"
	if repairAction {
		permission = collectorRepairPermission(action)
	}
	if r.PathValue("kind") == "notifications" && (action == "reconcile-propose" || action == "reconcile-withdraw") {
		permission = "engineer"
	}
	if r.PathValue("kind") == "notifications" && action == "reconcile-approve" {
		permission = "approve"
	}
	p, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	kind, id := r.PathValue("kind"), r.PathValue("id")
	var body Object
	var decodeError error
	if repairAction {
		body, decodeError = readCollectorRepair(r, collectorRepairFields[action])
	} else {
		decodeError = decode(r, &body)
	}
	if decodeError != nil {
		problem(w, 400, "invalid_request", decodeError.Error())
		return
	}
	if repairAction {
		current, membership, ok := s.scope(w, r, permission)
		if !ok {
			return
		}
		if current.ID != p.ID {
			problem(w, 401, "unauthenticated", "The repair session changed.")
			return
		}
		p, m = current, membership
	}
	keys := []string{}
	if kind == "problems" {
		keys = problemFields[action]
	}
	if kind == "incidents" {
		if fields, exists := linkFields[action]; exists {
			keys = fields
		}
	}
	if r.PathValue("kind") == "incidents" {
		if fields, exists := majorFields[action]; exists {
			keys = fields
		}
	}
	if repairAction {
		keys = collectorRepairFields[action]
	}
	switch kind + ":" + action {
	case "runbooks:template-approve", "runbooks:template-retire":
		keys = []string{"reason"}
	case "alerts:assign-owner", "incidents:assign-owner":
		keys = []string{"owner_id", "reason"}
	case "notifications:reconcile-propose":
		keys = []string{"reason", "gateway_review", "gateway_contract"}
	case "notifications:reconcile-approve":
		keys = []string{"review_sha256", "duplicate_risk_acceptance"}
	case "notifications:reconcile-withdraw":
		keys = []string{"reason"}
	case "oncall_schedules:approve":
		keys = []string{"replacement_review_sha256", "gap_acceptance"}
	case "incidents:transition":
		keys = []string{"state", "evidence", "group_validation", "group_review_hash"}
	case "incidents:note":
		keys = []string{"body", "audience"}
	case "assets:simulate":
		keys = []string{"state"}
	case "assets:monitoring-profile":
		keys = []string{"profile_name", "checks_json", "gap_alarm_json", "reason"}
	case "assets:monitoring-template":
		keys = []string{"template_id", "template_version", "bindings_json", "reason"}
	case "monitoring_templates:retire":
		keys = []string{"reason"}
	case "services:catalog-propose":
		keys = catalogFields
	case "services:catalog-retire", "asset_service_links:retire":
		keys = []string{"reason"}
	case "incidents:assess-priority":
		keys = []string{"service_id", "catalog_revision", "catalog_definition_hash", "impact", "urgency", "evidence"}
	case "inventory_candidates:import-inventory":
		keys = []string{"name", "ip", "type", "owner", "service", "reason"}
	case "inventory_candidates:ignore-inventory", "inventory_candidates:reopen-inventory":
		keys = []string{"reason"}
	case "connectors:inventory-scope":
		keys = []string{"inventory_scope_hash", "reason"}
	case "connectors:abandon-inventory":
		keys = []string{"snapshot_id", "reason"}
	case "connectors:condition-propose":
		keys = []string{"rules_json", "collector_definition_hash", "reason", "qualification_evidence"}
	case "connectors:condition-approve":
		keys = []string{"definition_hash"}
	case "connectors:condition-retire":
		keys = []string{"definition_hash", "reason"}
	case "alerts:condition-reconcile":
		keys = []string{"evidence"}
	case "connectors:collector-propose":
		keys = []string{"template", "asset_id", "settings_json", "max_age_seconds", "buffer_mode", "buffer_evidence", "reason"}
	case "policies:retire":
		keys = []string{"reason"}
	}
	if _, err := cleanFields(body, keys...); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current resource version in If-Match.")
		return
	}
	if action == "simulate" && kind == "assets" {
		s.simulate(w, r, p, m, id, expected, body)
		return
	}
	var result Object
	var credentialToken string
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if repairAction {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if _, _, err = t.collectorRepairAuthority(r.Context(), current, p, action); err != nil {
				return err
			}
		}
		if kind == "connectors" && strings.HasPrefix(action, "condition-") {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !visible(m, current) {
				return ErrNotFound
			}
			if err := t.conditionReplayAuthority(r.Context(), current, p, m, action, body); err != nil {
				return err
			}
		}
		if kind == "alerts" && action == "condition-reconcile" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !visible(m, current) || !metricOrigin(current) || (Str(current, "condition_evaluation_state") != "retired" && Str(current, "condition_evaluation_state") != "operator_validated") {
				return ErrNotFound
			}
		}
		if action == "assign-owner" && (kind == "alerts" || kind == "incidents") {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if _, err = t.assignmentInputs(r.Context(), kind, current, m, body); err != nil {
				return err
			}
		}
		if kind == "notifications" && strings.HasPrefix(action, "reconcile-") {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if err = t.reconciliationReplayAuthority(r.Context(), current, p, m, action); err != nil {
				return err
			}
		}
		if kind == "oncall_schedules" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !visible(m, current) {
				return ErrNotFound
			}
			if Str(current, "replaces_id") != "" {
				if _, err = t.replacementSource(r.Context(), m, current, false); err != nil {
					return err
				}
			}
			if action == "approve" {
				if Str(current, "requester_id") == p.ID {
					return ErrSeparation
				}
				for _, key := range []string{"primary_id", "secondary_id"} {
					if _, err := t.PagingMember(r.Context(), Str(current, key), Str(current, "site")); err != nil {
						return err
					}
				}
			}
		}
		if kind == "services" && strings.HasPrefix(action, "catalog-") {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !serviceManageable(m, current) {
				return ErrNotFound
			}
		}
		if kind == "asset_service_links" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !visible(m, current) {
				return ErrNotFound
			}
			if _, _, err = t.serviceLinkReadAuthority(r.Context(), m, current); err != nil {
				return err
			}
		}
		if kind == "incidents" && action == "assess-priority" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !visible(m, current) {
				return ErrNotFound
			}
			if _, err = t.priorityServiceAuthority(r.Context(), current, m, body); err != nil {
				return err
			}
		}
		if kind == "monitoring_templates" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if !templateManageable(m, current) {
				return ErrNotFound
			}
		}
		if kind == "incidents" {
			if _, majorAction := majorFields[action]; majorAction {
				current, err := t.Get(r.Context(), "incidents", id)
				if err != nil {
					return err
				}
				if !visible(m, current) {
					return ErrNotFound
				}
				if err = t.majorAuthority(r.Context(), current, p, action, body); err != nil {
					return err
				}
			}
		}
		if kind == "problems" {
			current, err := t.Get(r.Context(), kind, id)
			if err != nil {
				return err
			}
			if err = t.problemActionAuthority(r.Context(), current, p, m, action, body); err != nil {
				return err
			}
			// Revalidate the current linked cohort before any cached closure/review response.
			if action == "close" || action == "verify" {
				if _, _, _, err = t.problemCohort(r.Context(), current, m); err != nil {
					return err
				}
			}
		}
		if kind == "incidents" {
			_, isLink := linkFields[action]
			if isLink || (action == "transition" && (Str(body, "state") == "resolved" || Str(body, "state") == "closed")) {
				current, err := t.Get(r.Context(), kind, id)
				if err != nil {
					return err
				}
				if err = t.incidentLinkAuthority(r.Context(), current, p, m, action, body); err != nil {
					return err
				}
			}
		}
		cached, found, cacheErr := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if cacheErr != nil {
			return cacheErr
		}
		if found {
			if kind == "runbooks" && (action == "template-approve" || action == "template-retire") {
				current, e := t.Get(r.Context(), kind, id)
				if e != nil {
					return e
				}
				if !visible(m, current) || Num(current, "version") != Num(cached, "version") {
					return ErrConflict
				}
			}
			if repairAction {
				current, err := t.Get(r.Context(), kind, id)
				if err != nil {
					return err
				}
				if Num(current, "version") != Num(cached, "version") || Str(monitoringProfile(current, "collector_repair"), "id") != Str(monitoringProfile(cached, "collector_repair"), "id") {
					return ErrConflict
				}
				if err := t.collectorRepairCachedAuthority(r.Context(), current, p, action); err != nil {
					return err
				}
			}
			if !visible(m, cached) {
				return ErrNotFound
			}
			if action == "assign-owner" && (kind == "alerts" || kind == "incidents") {
				current, err := t.Get(r.Context(), kind, id)
				if err != nil {
					return err
				}
				// An owner's successful handoff can be retried even though the
				// handoff itself removed their ownership. Target eligibility was
				// rechecked above; subsequent different ownership needs authority.
				if responseOwnerID(current) != Str(body, "owner_id") {
					if _, err = t.assignmentAuthority(r.Context(), kind, current, p, m, body); err != nil {
						return err
					}
				}
			}
			result = cached
			return nil
		}
		object, e := t.Get(r.Context(), kind, id)
		if e != nil {
			return e
		}
		if !visible(m, object) {
			return ErrNotFound
		}
		if Num(object, "version") != expected {
			return ErrConflict
		}
		result = object
		switch kind + ":" + action {
		case "runbooks:template-approve", "runbooks:template-retire":
			if e = t.reviewIncidentTemplate(r.Context(), p, m, object, body, action); e != nil {
				return e
			}
		case "connectors:collector-repair-fence", "connectors:collector-repair-refresh", "connectors:collector-repair-propose", "connectors:collector-repair-approve", "connectors:collector-repair-execution", "connectors:collector-repair-release", "connectors:collector-repair-cancel":
			if e = t.applyCollectorRepair(r.Context(), object, p, action, body); e != nil {
				return e
			}
		case "alerts:assign-owner", "incidents:assign-owner":
			if e = t.assignResponseOwner(r.Context(), kind, object, p, m, body); e != nil {
				return e
			}
		case "notifications:reconcile-propose", "notifications:reconcile-approve", "notifications:reconcile-withdraw":
			if e = t.applyPagingReconciliation(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "incidents:link", "incidents:retire-link":
			if e = t.applyIncidentLink(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "services:catalog-propose", "services:catalog-approve", "services:catalog-retire":
			if e = t.applyCatalogAction(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "asset_service_links:approve", "asset_service_links:retire":
			if e = t.applyServiceLink(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "incidents:assess-priority":
			if e = t.assessIncidentPriority(r.Context(), object, p, m, body); e != nil {
				return e
			}
		case "monitoring_templates:approve", "monitoring_templates:retire":
			if e = t.applyTemplateAction(r.Context(), object, p, action, body); e != nil {
				return e
			}
		case "assets:monitoring-template":
			if e = t.proposeTemplateProfile(r.Context(), object, p, m, body); e != nil {
				return e
			}
		case "inventory_candidates:import-inventory", "inventory_candidates:ignore-inventory", "inventory_candidates:reopen-inventory":
			if e = t.reviewInventory(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "connectors:inventory-scope":
			if required(body, "inventory_scope_hash", "reason") != nil || !inventoryHash.MatchString(Str(body, "inventory_scope_hash")) || Str(object, "site") == "" || Str(object, "state") == "disabled" {
				return fmt.Errorf("invalid inventory scope hash; explicit site, reason and SHA256 are required")
			}
			object["inventory_scope_hash"] = Str(body, "inventory_scope_hash")
			if e = t.Audit(r.Context(), p.Name, "connector.inventory_scope", id, body); e != nil {
				return e
			}
		case "connectors:abandon-inventory":
			if e = t.abandonInventory(r.Context(), id, p, body); e != nil {
				return e
			}
		case "assets:monitoring-profile", "assets:approve-monitoring-profile":
			if e = t.configureMonitoring(r.Context(), object, p, action, body); e != nil {
				return e
			}
		case "policies:preview":
			if Str(object, "state") == "retired" {
				return ErrConflict
			}
			preview, err := t.previewPolicy(r.Context(), object, m)
			if err != nil {
				return err
			}
			object["preview"] = preview
			if Str(object, "state") == "approved" {
				object["state"] = "draft"
				for _, key := range []string{"approver", "approver_id", "approved_at", "approved_definition_hash", "approved_preview_id", "approved_sample_hash"} {
					delete(object, key)
				}
			}
			if e = t.Audit(r.Context(), p.Name, "policy.preview_recorded", id, preview); e != nil {
				return e
			}
		case "policies:activate":
			if e = t.activatePolicy(r.Context(), object, m); e != nil {
				return e
			}
			object["state"], object["activated_at"], object["activated_by"] = "active", Stamp(t.now), p.Name
		case "policies:retire":
			if Str(object, "state") == "retired" {
				return ErrConflict
			}
			if required(body, "reason") != nil {
				return fmt.Errorf("retirement reason is required")
			}
			object["state"], object["retired_at"], object["retired_by"], object["retirement_reason"] = "retired", Stamp(t.now), p.Name, Str(body, "reason")
		case "alerts:acknowledge":
			if e = t.acknowledgeResponseAlert(r.Context(), object, p); e != nil {
				return e
			}
		case "incidents:transition":
			state := Str(body, "state")
			current := Str(object, "state")
			valid := map[string][]string{"open": {"investigating"}, "investigating": {"monitoring"}, "monitoring": {"investigating", "resolved"}, "resolved": {"closed", "investigating"}, "closed": {"investigating"}}
			matched := false
			for _, next := range valid[current] {
				if state == next {
					matched = true
				}
			}
			if !matched {
				return ErrConflict
			}
			if state == "closed" && majorState(object)["active"] == true {
				return ErrConflict
			}
			if state == "resolved" || state == "closed" || current == "closed" || current == "resolved" {
				if required(body, "evidence") != nil {
					return fmt.Errorf("restoration, closure or reopening evidence is required")
				}
			}
			evidenceAudience := "operational"
			if state == "resolved" || state == "closed" {
				reviewHash, grouped, err := t.groupReview(r.Context(), object, m)
				if err != nil {
					return err
				}
				if grouped {
					if required(body, "group_validation", "group_review_hash") != nil {
						return fmt.Errorf("grouped restoration validation and current group review hash are required")
					}
					if Str(body, "group_review_hash") != reviewHash {
						return ErrConflict
					}
					evidenceAudience, err = t.groupEvidenceAudience(r.Context(), object)
					if err != nil {
						return err
					}
				}
			}
			object["state"] = state
			if (current == "resolved" || current == "closed") && state == "investigating" {
				object["reopened_at"] = Stamp(t.now)
				object["response_episode_id"] = ID()
			}
			if state == "resolved" {
				object["resolved_at"], object["resolved_by"] = Stamp(t.now), p.ID
				object["restored_at"] = Stamp(t.now)
				object["restoration_evidence"] = Str(body, "evidence")
				object["restoration_audience"] = evidenceAudience
			}
			if state == "closed" {
				object["closed_at"] = Stamp(t.now)
				object["resolution_summary"] = Str(body, "evidence")
				object["resolution_audience"] = evidenceAudience
			}
			timeline, _ := object["timeline"].([]any)
			object["timeline"] = append(timeline, Object{"action": "State changed to " + state, "author": p.Name, "at": Stamp(t.now), "evidence": Str(body, "evidence"), "group_validation": Str(body, "group_validation"), "group_review_hash": Str(body, "group_review_hash"), "audience": evidenceAudience})
		case "incidents:note":
			if required(body, "body", "audience") != nil {
				return fmt.Errorf("note body and audience are required")
			}
			audience := Str(body, "audience")
			if audience != "operational" && audience != "restricted" {
				return fmt.Errorf("invalid audience")
			}
			if audience == "restricted" && !allowed(m, "configure") {
				return ErrNotFound
			}
			note := Object{"body": Str(body, "body"), "audience": audience, "author": p.Name, "at": Stamp(t.now)}
			if t.sql != nil {
				if _, e = t.sql.Exec(r.Context(), "INSERT INTO incident_updates(workspace_id,id,incident_id,author,audience,body) VALUES($1,$2,$3,$4,$5,$6)", m.ID, ID(), id, p.Name, audience, Str(body, "body")); e != nil {
					return e
				}
			}
			timeline, _ := object["timeline"].([]any)
			object["timeline"] = append(timeline, note)
		case "maintenance:approve", "policies:approve", "oncall_schedules:approve", "notification_routes:approve":
			if Str(object, "requester_id") == p.ID {
				return ErrSeparation
			}
			if Str(object, "state") != "requested" && Str(object, "state") != "draft" {
				return ErrConflict
			}
			if kind == "oncall_schedules" || kind == "notification_routes" {
				if kind == "oncall_schedules" && Str(object, "replaces_id") != "" {
					e = t.approveDutyReplacement(r.Context(), p, m, object, body)
				} else {
					if kind == "oncall_schedules" && len(body) != 0 {
						return fmt.Errorf("unsupported replacement review on an ordinary shift")
					}
					e = t.approveCoordination(r.Context(), kind, object)
				}
				if e != nil {
					return e
				}
			}
			if kind == "oncall_schedules" {
				object["routing_binding_version"] = expected + 1
				object["routing_definition_sha256"] = dutyDefinitionHash(object)
			}
			if kind == "policies" {
				if e = t.validatePolicyPreview(r.Context(), object, m); e != nil {
					return e
				}
				object["approved_definition_hash"] = Str(object, "definition_hash")
				preview, _ := object["preview"].(map[string]any)
				object["approved_preview_id"], object["approved_sample_hash"] = Str(preview, "preview_id"), Str(preview, "sample_hash")
				if e = t.Audit(r.Context(), p.Name, "policy.definition_approved", id, Object{"definition_hash": Str(object, "definition_hash"), "preview_id": Str(preview, "preview_id"), "sample_hash": Str(preview, "sample_hash")}); e != nil {
					return e
				}
			}
			object["state"] = "approved"
			object["approver"] = p.Name
			object["approver_id"] = p.ID
			object["approved_at"] = Stamp(t.now)
		case "maintenance:cancel", "oncall_schedules:cancel", "notification_routes:cancel":
			if Str(object, "state") == "cancelled" {
				return ErrConflict
			}
			if kind == "oncall_schedules" {
				if e = t.withdrawDutyReplacement(r.Context(), p, m, object); e != nil {
					return e
				}
			}
			object["state"] = "cancelled"
			object["cancelled_at"] = Stamp(t.now)
		case "handovers:accept":
			if Str(object, "outgoing_id") == p.ID || Str(object, "state") != "awaiting_acceptance" {
				return ErrConflict
			}
			object["state"] = "accepted"
			object["incoming"] = p.Name
			object["accepted_at"] = Stamp(t.now)
		case "notifications:acknowledge":
			if Str(object, "ack_state") == "acknowledged" {
				return ErrConflict
			}
			if e = t.acknowledgeAlertPages(r.Context(), Str(object, "alert_id"), p.ID, p.Name, "console"); e != nil {
				return e
			}
			result, e = t.Get(r.Context(), "notifications", id)
			if e != nil {
				return e
			}
			return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
		case "connectors:rotate-credential":
			if Str(object, "kind") == "native_sentinel" {
				return ErrConflict
			}
			credentialToken = Token()
			object["credential_generation"] = Num(object, "credential_generation") + 1
			if t.sql != nil {
				_, e = t.sql.Exec(r.Context(), "INSERT INTO connector_credentials(connector_id,workspace_id,token_hash,active) VALUES($1,$2,$3,true) ON CONFLICT(connector_id) DO UPDATE SET token_hash=EXCLUDED.token_hash,active=true", id, m.ID, HashToken(credentialToken))
				if e != nil {
					return e
				}
			}
			object["state"] = "awaiting_events"
			object["credential_rotated_at"] = Stamp(t.now)
			if Str(object, "kind") == "telegraf" && len(monitoringProfile(object, "collector_config")) == 0 {
				object["state"] = "awaiting_approval"
			}
		case "connectors:condition-propose", "connectors:condition-approve", "connectors:condition-retire":
			if e = t.configureMetricConditions(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "alerts:condition-reconcile":
			if e = t.reconcileRetiredCondition(r.Context(), object, p, m, body); e != nil {
				return e
			}
		case "connectors:collector-propose", "connectors:collector-approve":
			if e = t.configureCollector(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		case "connectors:disable":
			if e = t.retireMetricConditions(r.Context(), object, p.Name, "collector_disabled", &m); e != nil {
				return e
			}
			delete(object, "condition_candidate")
			if t.sql != nil {
				if _, e = t.sql.Exec(r.Context(), "UPDATE connector_credentials SET active=false WHERE connector_id=$1 AND workspace_id=$2", id, m.ID); e != nil {
					return e
				}
			}
			object["state"] = "disabled"
		default:
			if kind == "problems" {
				if e = t.applyProblemAction(r.Context(), object, p, m, action, body); e != nil {
					return e
				}
				break
			}
			if kind != "incidents" {
				return ErrNotFound
			}
			if _, majorAction := majorFields[action]; !majorAction {
				return ErrNotFound
			}
			if e = t.applyMajorAction(r.Context(), object, p, m, action, body); e != nil {
				return e
			}
		}
		if e = t.Put(r.Context(), kind, object, expected); e != nil {
			return e
		}
		if e = t.Audit(r.Context(), p.Name, kind+"."+action, id, Object{"version": expected + 1, "state": Str(object, "state")}); e != nil {
			return e
		}
		if e = t.Change(r.Context(), kind, id, Str(object, "site")); e != nil {
			return e
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") {
			problem(w, 400, "invalid_request", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	if kind == "connectors" && s.Store.Pool == nil {
		s.mu.Lock()
		if action == "disable" {
			delete(s.credential, id)
		}
		if credentialToken != "" {
			s.credential[id] = struct{ WS, Hash string }{m.ID, HashToken(credentialToken)}
		}
		s.mu.Unlock()
	}
	if credentialToken != "" {
		result["credential_token"] = credentialToken
	}
	respond(w, 200, filterAudience(result, m))
}
func (s *Server) simulate(w http.ResponseWriter, r *http.Request, p Principal, m Membership, id string, expected int64, body Object) {
	if !s.Config.Dev || !s.Config.Seed {
		problem(w, 404, "not_found", "Training events are disabled.")
		return
	}
	state := Str(body, "state")
	if state != "firing" && state != "recovered" {
		problem(w, 400, "invalid_request", "state must be firing or recovered")
		return
	}
	var event Event
	var connector string
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		asset, e := t.Get(r.Context(), "assets", id)
		if e != nil || !visible(m, asset) {
			return ErrNotFound
		}
		if Num(asset, "version") != expected {
			return ErrConflict
		}
		connections, e := t.All(r.Context(), "connectors")
		if e != nil || len(connections) == 0 {
			return ErrNotFound
		}
		connector = Str(asset, "connector_id")
		occurrence := ID()
		version := int64(1)
		alerts, e := t.All(r.Context(), "alerts")
		if e != nil {
			return e
		}
		for _, alert := range alerts {
			if Str(alert, "asset_id") == id && Str(alert, "condition_key") == "lab:availability" && Str(alert, "state") == "firing" {
				occurrence = Str(alert, "occurrence_id")
				version = Num(alert, "state_version") + 1
				break
			}
		}
		if state == "recovered" && version == 1 {
			return ErrConflict
		}
		event = Event{SchemaVersion: 1, SourceEventID: "lab:" + ID(), SourceAssetID: Str(asset, "source_id"), ConditionKey: "lab:availability", OccurrenceID: occurrence, State: state, StateVersion: &version, OccurredAt: t.now, Severity: "major", Summary: Str(asset, "name") + map[string]string{"firing": " is unreachable", "recovered": " recovered"}[state], Evidence: Object{"check": "lab availability"}}
		return t.Audit(r.Context(), p.Name, "training.event_requested", id, Object{"state": state})
	})
	if err != nil {
		failure(w, err)
		return
	}
	receipt, err := s.Store.Accept(r.Context(), m.ID, connector, event)
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 202, Object{"receipt_id": receipt.ID, "disposition": receipt.Status})
}
func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	connector := r.PathValue("connector")
	header := r.Header.Get("Authorization")
	auth := strings.TrimPrefix(header, "Bearer ")
	if !strings.HasPrefix(header, "Bearer ") || auth == "" || len(auth) > 128 || !validID.MatchString(connector) {
		problem(w, 401, "invalid_connector", "Connector authentication failed.")
		return
	}
	var ws, storedHash string
	var active bool
	if s.Store.Pool != nil {
		err := s.Store.Pool.QueryRow(r.Context(), "SELECT workspace_id,token_hash,active FROM connector_credentials WHERE connector_id=$1", connector).Scan(&ws, &storedHash, &active)
		if err != nil {
			problem(w, 401, "invalid_connector", "Connector authentication failed.")
			return
		}
	} else {
		s.mu.Lock()
		credential, ok := s.credential[connector]
		s.mu.Unlock()
		ws, storedHash, active = credential.WS, credential.Hash, ok
	}
	if !active || subtle.ConstantTimeCompare([]byte(storedHash), []byte(HashToken(auth))) != 1 {
		problem(w, 401, "invalid_connector", "Connector authentication failed.")
		return
	}
	var source Object
	if err := s.Store.With(r.Context(), ws, func(t *Tx) error {
		var err error
		source, err = t.Get(r.Context(), "connectors", connector)
		return err
	}); err != nil {
		failure(w, err)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/neighbors") {
		s.ingestNeighbors(w, r, ws, connector, storedHash)
		return
	}
	if Str(source, "kind") == "telegraf" {
		if strings.HasSuffix(r.URL.Path, "/flows") {
			s.ingestFlows(w, r, ws, source, storedHash)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/telegraf") {
			problem(w, 403, "invalid_source_protocol", "Telegraf credentials accept only the approved metric protocol.")
			return
		}
		s.ingestTelegraf(w, r, ws, source, storedHash)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/telegraf") {
		problem(w, 403, "invalid_source_protocol", "Enroll a Telegraf integration first.")
		return
	}
	if Str(source, "kind") != "lab" || !s.Config.Dev {
		problem(w, 403, "unsupported_source", "This integration type is no longer supported. Enroll an approved Telegraf collector.")
		return
	}
	if strings.HasSuffix(r.URL.Path, "/observations") {
		s.ingestObservations(w, r, ws, connector)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/inventory") {
		s.ingestInventory(w, r, ws, connector)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/heartbeat") {
		var body Object
		if err := decode(r, &body); err != nil {
			problem(w, 400, "invalid_request", err.Error())
			return
		}
		if _, err := cleanFields(body, "source_time", "version"); err != nil {
			problem(w, 400, "invalid_request", err.Error())
			return
		}
		at, err := time.Parse(time.RFC3339, Str(body, "source_time"))
		if err != nil {
			problem(w, 400, "invalid_request", "A valid source_time is required.")
			return
		}
		err = s.Store.With(r.Context(), ws, func(t *Tx) error {
			if err := t.RequireActive(r.Context()); err != nil {
				return err
			}
			connection, e := t.Get(r.Context(), "connectors", connector)
			if e != nil {
				return e
			}
			if Str(connection, "state") == "disabled" {
				return ErrNotFound
			}
			connection["last_seen"] = Stamp(t.now)
			connection["source_time"] = Stamp(at)
			connection["adapter_version"] = Str(body, "version")
			connection["state"] = "connected"
			if at.After(t.now.Add(2*time.Minute)) || at.Before(t.now.Add(-2*time.Minute)) {
				connection["state"] = "clock_skew"
			}
			if e = t.Put(r.Context(), "connectors", connection, Num(connection, "version")); e != nil {
				return e
			}
			return t.Change(r.Context(), "connectors", connector, Str(connection, "site"))
		})
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, Object{"status": "recorded"})
		return
	}
	var body struct {
		Events []Event `json:"events"`
	}
	if err := decode(r, &body); err != nil || len(body.Events) == 0 || len(body.Events) > 100 {
		problem(w, 400, "invalid_request", "Supply 1–100 valid events in a bounded JSON envelope.")
		return
	}
	seen := map[string]bool{}
	for _, e := range body.Events {
		if seen[e.SourceEventID] {
			problem(w, 400, "invalid_request", "Duplicate source IDs within a batch are not allowed.")
			return
		}
		seen[e.SourceEventID] = true
	}
	items := []Object{}
	for _, event := range body.Events {
		if err := ValidateEvent(event, time.Now()); err != nil {
			items = append(items, Object{"source_event_id": event.SourceEventID, "disposition": "rejected", "code": "invalid_event"})
			continue
		}
		receipt, err := s.Store.Accept(r.Context(), ws, connector, event)
		if err != nil {
			if errorsIsConflict(err) {
				items = append(items, Object{"source_event_id": event.SourceEventID, "disposition": "rejected", "code": "event_conflict"})
			} else {
				code := "dependency_unavailable"
				if err == ErrWorkspaceInactive {
					code = "workspace_paused"
				}
				items = append(items, Object{"source_event_id": event.SourceEventID, "disposition": "retry", "code": code})
			}
		} else {
			items = append(items, Object{"source_event_id": event.SourceEventID, "receipt_id": receipt.ID, "disposition": receipt.Status})
		}
	}
	s.instrumentation.observeIngress(items)
	respond(w, 202, Object{"items": items})
}
func errorsIsConflict(err error) bool { return err == ErrConflict }

// Marshal is intentionally exported for connector and CLI fixtures.
func Marshal(v any) []byte { raw, _ := json.Marshal(v); return raw }
