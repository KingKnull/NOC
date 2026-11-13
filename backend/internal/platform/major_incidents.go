package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"
)

var majorFields = map[string][]string{
	"declare-major":         {"criteria", "impact", "restoration_priorities", "commander_id", "communications_lead_id", "war_room", "update_interval_seconds"},
	"command":               {"commander_id", "communications_lead_id", "war_room", "reason"},
	"stakeholder-update":    {"body", "audience", "channel", "recipient_group", "evidence"},
	"decision":              {"body", "audience", "reason"},
	"create-workstream":     {"name", "lead_id", "kind", "objective", "due_at"},
	"workstream-transition": {"workstream_id", "state", "evidence"},
	"stand-down":            {"evidence", "review_owner_id", "review_due_at"},
	"record-review":         {"body", "audience", "cause_confidence", "validation_evidence", "review_task_id"},
	"resume-major":          {"reason"},
	"workstream-owner":      {"workstream_id", "lead_id", "reason"},
	"review-owner":          {"review_owner_id", "reason"},
}

func majorState(incident Object) Object {
	switch major := incident["major"].(type) {
	case Object:
		return major
	case map[string]any:
		return Object(major)
	default:
		return Object{}
	}
}
func (t *Tx) majorAuthority(ctx context.Context, incident Object, p Principal, action string, body Object) error {
	actor, err := t.PagingMember(ctx, p.ID, Str(incident, "site"))
	if err != nil {
		return err
	}
	if allowed(Membership{Role: Str(actor, "role")}, "configure") {
		return nil
	}
	major := majorState(incident)
	switch action {
	case "stakeholder-update":
		if p.ID == Str(major, "communications_lead_id") || p.ID == Str(major, "commander_id") {
			return nil
		}
	case "decision":
		if p.ID == Str(major, "commander_id") {
			return nil
		}
	case "record-review":
		target := Str(body, "review_task_id")
		if target == "" {
			target = Str(major, "review_task_id")
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if Str(task, "id") == target && Str(task, "kind") == "review" && Str(task, "lead_id") == p.ID {
				return nil
			}
		}
	case "workstream-transition":
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if Str(task, "id") == Str(body, "workstream_id") && Str(task, "lead_id") == p.ID {
				return nil
			}
		}
	}
	return ErrNotFound
}
func (t *Tx) commandMembers(ctx context.Context, incident, body Object) (Object, Object, error) {
	commander, err := t.PagingMember(ctx, Str(body, "commander_id"), Str(incident, "site"))
	if err != nil {
		return nil, nil, err
	}
	comms, err := t.PagingMember(ctx, Str(body, "communications_lead_id"), Str(incident, "site"))
	if err != nil {
		return nil, nil, err
	}
	if !allowed(Membership{Role: Str(commander, "role")}, "configure") || Str(commander, "id") == Str(comms, "id") {
		return nil, nil, fmt.Errorf("invalid command roles; select a lead/admin commander and a distinct communications owner")
	}
	if !localRouteRef.MatchString(Str(body, "war_room")) {
		return nil, nil, fmt.Errorf("invalid local war-room reference")
	}
	return commander, comms, nil
}
func (t *Tx) incidentTasks(ctx context.Context, incidentID string) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT data FROM incident_workstreams WHERE workspace_id=$1 AND incident_id=$2 ORDER BY id LIMIT 201", t.WS, incidentID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.IncidentTasks[t.WS] {
			if Str(row, "incident_id") == incidentID {
				out = append(out, Clone(row))
			}
		}
		sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	}
	if len(out) > 200 {
		return nil, fmt.Errorf("invalid incident workstream count; maximum 200")
	}
	return out, nil
}
func (t *Tx) putIncidentTask(ctx context.Context, task Object, expected int64) error {
	task["version"], task["updated_at"] = expected+1, Stamp(t.now)
	if t.sql != nil {
		if expected == 0 {
			_, err := t.sql.Exec(ctx, "INSERT INTO incident_workstreams(workspace_id,id,incident_id,data,version) VALUES($1,$2,$3,$4,1)", t.WS, Str(task, "id"), Str(task, "incident_id"), Marshal(task))
			return err
		}
		tag, err := t.sql.Exec(ctx, "UPDATE incident_workstreams SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(task, "id"), Marshal(task), expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	}
	if t.mem.IncidentTasks == nil {
		t.mem.IncidentTasks = map[string]map[string]Object{}
	}
	if t.mem.IncidentTasks[t.WS] == nil {
		t.mem.IncidentTasks[t.WS] = map[string]Object{}
	}
	old := t.mem.IncidentTasks[t.WS][Str(task, "id")]
	if (expected == 0 && old != nil) || (expected > 0 && (old == nil || Num(old, "version") != expected)) {
		return ErrConflict
	}
	t.mem.IncidentTasks[t.WS][Str(task, "id")] = Clone(task)
	return nil
}
func (t *Tx) appendCoordination(ctx context.Context, incident Object, p Principal, action string, data Object) error {
	entry := Clone(data)
	entry["id"], entry["incident_id"], entry["incident_version"], entry["action"], entry["author"], entry["actor_id"], entry["at"] = ID(), Str(incident, "id"), Num(incident, "version")+1, action, p.Name, p.ID, Stamp(t.now)
	if Str(entry, "audience") == "" {
		entry["audience"] = "operational"
	}
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "INSERT INTO incident_coordination_entries(workspace_id,id,incident_id,incident_version,actor_id,data) VALUES($1,$2,$3,$4,$5,$6)", t.WS, Str(entry, "id"), Str(incident, "id"), Num(entry, "incident_version"), p.ID, Marshal(entry))
		return err
	}
	if t.mem.CoordinationEntries == nil {
		t.mem.CoordinationEntries = map[string][]Object{}
	}
	key := t.WS + ":" + Str(incident, "id")
	t.mem.CoordinationEntries[key] = append(t.mem.CoordinationEntries[key], entry)
	return nil
}
func validCoordinationAudience(body Object, m Membership) error {
	audience := Str(body, "audience")
	if audience != "operational" && audience != "restricted" {
		return fmt.Errorf("invalid coordination audience")
	}
	if audience == "restricted" && !allowed(m, "configure") {
		return ErrNotFound
	}
	return nil
}
func futureCommitment(value string, now time.Time) (time.Time, error) {
	due, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || !due.After(now) || due.Sub(now) > 365*24*time.Hour {
		return due, fmt.Errorf("invalid commitment deadline; supply a future timezone timestamp within 365 days")
	}
	return due, nil
}
func (t *Tx) applyMajorAction(ctx context.Context, incident Object, p Principal, m Membership, action string, body Object) error {
	if err := t.majorAuthority(ctx, incident, p, action, body); err != nil {
		return err
	}
	actor, err := t.PagingMember(ctx, p.ID, Str(incident, "site"))
	if err != nil {
		return err
	}
	m.Role = Str(actor, "role")
	major := majorState(incident)
	if action != "declare-major" && len(major) == 0 {
		return ErrConflict
	}
	active := major["active"] == true
	if action != "declare-major" && action != "resume-major" && action != "command" && action != "review-owner" && action != "workstream-owner" && action != "record-review" && action != "create-workstream" && action != "workstream-transition" && !active {
		return ErrConflict
	}
	entry := Clone(body)
	switch action {
	case "declare-major":
		if len(major) > 0 || Str(incident, "state") == "closed" || Str(incident, "state") == "resolved" {
			return ErrConflict
		}
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		commander, comms, err := t.commandMembers(ctx, incident, body)
		if err != nil {
			return err
		}
		interval, err := strconv.Atoi(Str(body, "update_interval_seconds"))
		if err != nil || interval < 300 || interval > 7200 {
			return fmt.Errorf("invalid update interval; choose 300–7200 seconds under the local communications policy")
		}
		major = Clone(body)
		major["active"], major["declared_at"], major["declared_by"], major["commander_name"], major["communications_lead_name"] = true, Stamp(t.now), p.Name, Str(commander, "name"), Str(comms, "name")
		major["update_interval_seconds"], major["next_update_at"], major["review_state"] = interval, Stamp(t.now.Add(time.Duration(interval)*time.Second)), "not_scheduled"
		major["cycle"] = 1
	case "resume-major":
		if err := required(body, "reason"); err != nil {
			return err
		}
		if active || (Str(incident, "state") != "investigating" && Str(incident, "state") != "open" && Str(incident, "state") != "monitoring") {
			return ErrConflict
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		if len(tasks) >= 200 {
			return fmt.Errorf("invalid workstream budget; a new command cycle needs one reserved review slot")
		}
		if _, _, err := t.commandMembers(ctx, incident, major); err != nil {
			return err
		}
		major["active"], major["resumed_at"], major["resumed_by"], major["cycle"], major["review_state"] = true, Stamp(t.now), p.Name, Num(major, "cycle")+1, "not_scheduled"
		major["next_update_at"] = Stamp(t.now.Add(time.Duration(Num(major, "update_interval_seconds")) * time.Second))
	case "command":
		if !active && (Str(incident, "state") == "resolved" || Str(incident, "state") == "closed") {
			return ErrConflict
		}
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		commander, comms, err := t.commandMembers(ctx, incident, body)
		if err != nil {
			return err
		}
		entry["previous_commander_id"], entry["previous_communications_lead_id"] = major["commander_id"], major["communications_lead_id"]
		major["commander_id"], major["commander_name"], major["communications_lead_id"], major["communications_lead_name"], major["war_room"] = Str(commander, "id"), Str(commander, "name"), Str(comms, "id"), Str(comms, "name"), Str(body, "war_room")
	case "stakeholder-update":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		if err := validCoordinationAudience(body, m); err != nil {
			return err
		}
		if !localRouteRef.MatchString(Str(body, "channel")) || !localRouteRef.MatchString(Str(body, "recipient_group")) {
			return fmt.Errorf("invalid approved local channel or recipient-group reference")
		}
		deadline, err := time.Parse(time.RFC3339Nano, Str(major, "next_update_at"))
		if err != nil {
			return ErrConflict
		}
		entry["due_before"], entry["late"], entry["evidence_status"] = Stamp(deadline), t.now.After(deadline), "operator_recorded_issued"
		major["last_update_at"], major["last_update_late"], major["next_update_at"] = Stamp(t.now), t.now.After(deadline), Stamp(t.now.Add(time.Duration(Num(major, "update_interval_seconds"))*time.Second))
	case "decision":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		if err := validCoordinationAudience(body, m); err != nil {
			return err
		}
	case "create-workstream":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		kind := Str(body, "kind")
		if kind != "technical" && kind != "corrective" {
			return fmt.Errorf("invalid workstream kind")
		}
		if kind == "technical" && (!active || Str(incident, "state") == "closed") {
			return ErrConflict
		}
		lead, err := t.PagingMember(ctx, Str(body, "lead_id"), Str(incident, "site"))
		if err != nil {
			return err
		}
		due, err := futureCommitment(Str(body, "due_at"), t.now)
		if err != nil {
			return err
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		if len(tasks) >= 200 || (active && len(tasks) >= 199) {
			return fmt.Errorf("invalid workstream count; maximum 200 with one review slot reserved during active command")
		}
		task := NewObject(t.now, body)
		task["incident_id"], task["site"], task["state"], task["lead_name"], task["due_at"] = Str(incident, "id"), Str(incident, "site"), "active", Str(lead, "name"), Stamp(due)
		if err = t.putIncidentTask(ctx, task, 0); err != nil {
			return err
		}
		entry["workstream_id"] = Str(task, "id")
	case "workstream-owner":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		var task Object
		for _, row := range tasks {
			if Str(row, "id") == Str(body, "workstream_id") {
				task = row
				break
			}
		}
		if task == nil {
			return ErrNotFound
		}
		if Str(task, "state") != "active" {
			return ErrConflict
		}
		lead, err := t.PagingMember(ctx, Str(body, "lead_id"), Str(incident, "site"))
		if err != nil {
			return err
		}
		entry["previous_lead_id"] = task["lead_id"]
		task["lead_id"], task["lead_name"] = Str(lead, "id"), Str(lead, "name")
		if Str(task, "kind") == "review" && Str(task, "id") == Str(major, "review_task_id") {
			major["review_owner_id"], major["review_owner_name"] = Str(lead, "id"), Str(lead, "name")
		}
		if err = t.putIncidentTask(ctx, task, Num(task, "version")); err != nil {
			return err
		}
	case "review-owner":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		if active || Str(major, "review_state") != "scheduled" {
			return ErrConflict
		}
		reviewer, err := t.PagingMember(ctx, Str(body, "review_owner_id"), Str(incident, "site"))
		if err != nil {
			return err
		}
		entry["previous_review_owner_id"] = major["review_owner_id"]
		major["review_owner_id"], major["review_owner_name"] = Str(reviewer, "id"), Str(reviewer, "name")
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if Str(task, "id") == Str(major, "review_task_id") {
				task["lead_id"], task["lead_name"] = Str(reviewer, "id"), Str(reviewer, "name")
				if err = t.putIncidentTask(ctx, task, Num(task, "version")); err != nil {
					return err
				}
			}
		}
	case "workstream-transition":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		var task Object
		for _, row := range tasks {
			if Str(row, "id") == Str(body, "workstream_id") {
				task = row
				break
			}
		}
		if task == nil {
			return ErrNotFound
		}
		state := Str(body, "state")
		current := Str(task, "state")
		if Str(task, "kind") == "review" {
			return fmt.Errorf("invalid review transition; record a formal review instead")
		}
		if !((current == "active" && (state == "done" || state == "cancelled")) || ((current == "done" || current == "cancelled") && state == "active")) {
			return ErrConflict
		}
		if Str(task, "kind") == "technical" && !active && state == "active" {
			return ErrConflict
		}
		task["state"], task["validation_evidence"], task["validated_by"], task["validated_at"] = state, Str(body, "evidence"), p.Name, Stamp(t.now)
		if err = t.putIncidentTask(ctx, task, Num(task, "version")); err != nil {
			return err
		}
		entry["previous_state"] = current
	case "stand-down":
		if err := required(body, majorFields[action]...); err != nil {
			return err
		}
		if Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
			return ErrConflict
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if Str(task, "kind") == "technical" && Str(task, "state") == "active" {
				return ErrConflict
			}
		}
		reviewer, err := t.PagingMember(ctx, Str(body, "review_owner_id"), Str(incident, "site"))
		if err != nil {
			return err
		}
		due, err := futureCommitment(Str(body, "review_due_at"), t.now)
		if err != nil {
			return err
		}
		if len(tasks) >= 200 {
			return fmt.Errorf("invalid workstream count; reserve one review slot before standing down")
		}
		reviewTask := NewObject(t.now, Object{"incident_id": Str(incident, "id"), "site": Str(incident, "site"), "name": fmt.Sprintf("Post-incident review cycle %d", Num(major, "cycle")), "kind": "review", "state": "active", "lead_id": Str(reviewer, "id"), "lead_name": Str(reviewer, "name"), "objective": "Record formal recovery review, cause confidence and corrective action ownership", "due_at": Stamp(due), "cycle": Num(major, "cycle")})
		if err = t.putIncidentTask(ctx, reviewTask, 0); err != nil {
			return err
		}
		major["review_task_id"], entry["review_task_id"] = Str(reviewTask, "id"), Str(reviewTask, "id")
		major["active"], major["stood_down_at"], major["stood_down_by"], major["review_owner_id"], major["review_owner_name"], major["review_due_at"], major["review_state"] = false, Stamp(t.now), p.Name, Str(reviewer, "id"), Str(reviewer, "name"), Stamp(due), "scheduled"
	case "record-review":
		if err := required(body, "body", "audience", "cause_confidence", "validation_evidence"); err != nil {
			return err
		}
		target := Str(body, "review_task_id")
		if target == "" {
			target = Str(major, "review_task_id")
		}
		tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
		if err != nil {
			return err
		}
		var reviewTask Object
		for _, task := range tasks {
			if Str(task, "id") == target && Str(task, "kind") == "review" {
				reviewTask = task
				break
			}
		}
		if reviewTask == nil {
			return ErrNotFound
		}
		if Str(reviewTask, "state") != "active" || (active && Num(reviewTask, "cycle") == Num(major, "cycle")) {
			return ErrConflict
		}
		if err := validCoordinationAudience(body, m); err != nil {
			return err
		}
		confidence := Str(body, "cause_confidence")
		if confidence != "unknown" && confidence != "probable" && confidence != "confirmed" {
			return fmt.Errorf("invalid cause confidence")
		}
		reviewTask["state"], reviewTask["validation_evidence"], reviewTask["validated_by"], reviewTask["validated_at"] = "done", Str(body, "validation_evidence"), p.Name, Stamp(t.now)
		reviewTask["validation_audience"] = Str(body, "audience")
		if err = t.putIncidentTask(ctx, reviewTask, Num(reviewTask, "version")); err != nil {
			return err
		}
		entry["review_task_id"], entry["review_cycle"] = target, Num(reviewTask, "cycle")
		if target == Str(major, "review_task_id") {
			major["review_state"], major["reviewed_at"], major["reviewed_by"], major["cause_confidence"] = "recorded", Stamp(t.now), p.Name, confidence
		}
	default:
		return ErrNotFound
	}
	incident["major"] = major
	return t.appendCoordination(ctx, incident, p, action, entry)
}

func (t *Tx) coordinationHistory(ctx context.Context, incidentID string, m Membership, before int64) (Page, error) {
	out := Page{Items: []Object{}}
	rows := []Object{}
	if t.sql != nil {
		result, err := t.sql.Query(ctx, `SELECT data FROM incident_coordination_entries WHERE workspace_id=$1 AND incident_id=$2
 AND ($3=0 OR incident_version<$3) AND ($4 OR data->>'audience'='operational') ORDER BY incident_version DESC LIMIT 201`, t.WS, incidentID, before, allowed(m, "configure"))
		if err != nil {
			return out, err
		}
		defer result.Close()
		for result.Next() {
			var raw []byte
			if err = result.Scan(&raw); err != nil {
				return out, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return out, err
			}
			rows = append(rows, row)
		}
		if err = result.Err(); err != nil {
			return out, err
		}
	} else {
		for _, row := range t.mem.CoordinationEntries[t.WS+":"+incidentID] {
			if (before == 0 || Num(row, "incident_version") < before) && (Str(row, "audience") != "restricted" || allowed(m, "configure")) {
				rows = append(rows, Clone(row))
			}
		}
		sort.Slice(rows, func(i, j int) bool { return Num(rows[i], "incident_version") > Num(rows[j], "incident_version") })
	}
	if len(rows) > 200 {
		rows = rows[:200]
		out.NextCursor = strconv.FormatInt(Num(rows[199], "incident_version"), 10)
	}
	out.Items = rows
	return out, nil
}
func majorPresentation(incident Object, now time.Time) Object {
	major := Clone(majorState(incident))
	if len(major) == 0 {
		return major
	}
	due, err := time.Parse(time.RFC3339Nano, Str(major, "next_update_at"))
	major["update_overdue"] = major["active"] == true && err == nil && now.After(due)
	major["update_deadline_valid"] = err == nil
	reviewDue, err := time.Parse(time.RFC3339Nano, Str(major, "review_due_at"))
	major["review_overdue"] = Str(major, "review_state") == "scheduled" && err == nil && now.After(reviewDue)
	return major
}
func (s *Server) incidentCoordination(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	before := int64(0)
	if cursor := r.URL.Query().Get("before_version"); cursor != "" {
		var err error
		before, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || before < 1 {
			problem(w, 400, "invalid_cursor", "Supply a positive incident-version cursor.")
			return
		}
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		incident, err := t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, incident) {
			return ErrNotFound
		}
		tasks, err := t.incidentTasks(r.Context(), Str(incident, "id"))
		if err != nil {
			return err
		}
		history, err := t.coordinationHistory(r.Context(), Str(incident, "id"), m, before)
		if err != nil {
			return err
		}
		for i, task := range tasks {
			due, err := time.Parse(time.RFC3339Nano, Str(task, "due_at"))
			task["overdue"] = Str(task, "state") == "active" && err == nil && t.now.After(due)
			tasks[i] = filterAudience(task, m)
		}
		result = Object{"incident_id": Str(incident, "id"), "incident_version": Num(incident, "version"), "major": majorPresentation(incident, t.now), "workstreams": tasks, "items": history.Items, "next_cursor": history.NextCursor, "as_of": Stamp(t.now)}
		major := result["major"].(Object)
		if len(major) > 0 {
			workspace, err := t.Workspace(r.Context())
			if err != nil {
				return err
			}
			major["membership_status"] = "retained_evidence"
			if Str(workspace, "state") == "active" {
				major["membership_status"] = "valid"
				for _, key := range []string{"commander_id", "communications_lead_id"} {
					member, err := t.PagingMember(r.Context(), Str(major, key), Str(incident, "site"))
					if err == ErrNotFound {
						major["membership_status"] = "requires_reassignment"
						continue
					}
					if err != nil {
						return err
					}
					if key == "commander_id" && !allowed(Membership{Role: Str(member, "role")}, "configure") {
						major["membership_status"] = "requires_reassignment"
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
