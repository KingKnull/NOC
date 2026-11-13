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

var problemFields = map[string][]string{
	"assign": {"owner_id", "reason"}, "reschedule": {"due_at", "reason"},
	"transition": {"state", "evidence"}, "note": {"body", "audience"},
	"analysis":      {"method", "hypothesis", "confidence", "evidence", "audience"},
	"confirm-cause": {"hypothesis_hash", "evidence", "audience"}, "withdraw-cause": {"reason", "audience"},
	"workaround":         {"body", "evidence", "review_due_at", "audience"},
	"approve-workaround": {"workaround_hash", "evidence", "audience"}, "retire-workaround": {"reason", "audience"},
	"create-task":     {"name", "kind", "owner_id", "objective", "validation_criteria", "due_at", "audience"},
	"task-transition": {"task_id", "state", "evidence"}, "task-owner": {"task_id", "owner_id", "reason"},
	"verify":        {"window_hours", "cohort_hash", "evidence", "audience"},
	"request-close": {"mode", "risk_acceptance", "evidence", "audience"},
	"close":         {"request_hash", "cohort_hash", "evidence", "audience"},
	"reopen":        {"reason", "due_at"},
}

func problemPart(o Object, key string) Object {
	p := monitoringProfile(o, key)
	if p == nil {
		return Object{}
	}
	return p
}
func (t *Tx) problemOwner(ctx context.Context, id, site string) (Object, error) {
	owner, err := t.PagingMember(ctx, id, site)
	if err != nil {
		return nil, err
	}
	if !allowed(Membership{Role: Str(owner, "role")}, "engineer") {
		return nil, ErrNotFound
	}
	return owner, nil
}
func (t *Tx) problemRecordAuthority(ctx context.Context, m Membership, o Object) error {
	if !visible(m, o) {
		return ErrNotFound
	}
	if id := Str(o, "service_id"); id != "" {
		service, err := t.Get(ctx, "services", id)
		if err != nil || !visible(m, service) {
			return ErrNotFound
		}
		if Str(service, "site") != "" && Str(service, "site") != Str(o, "site") {
			return ErrNotFound
		}
	}
	return nil
}
func (t *Tx) createProblem(ctx context.Context, p Principal, m Membership, body Object) (Object, error) {
	o, err := cleanFields(body, "summary", "owner_id", "impact", "risk", "action_plan", "due_at", "service_id", "site")
	if err != nil {
		return nil, err
	}
	if err = required(o, "summary", "owner_id", "impact", "risk", "action_plan", "due_at"); err != nil {
		return nil, err
	}
	if err = t.problemRecordAuthority(ctx, m, o); err != nil {
		return nil, err
	}
	owner, err := t.problemOwner(ctx, Str(o, "owner_id"), Str(o, "site"))
	if err != nil {
		return nil, err
	}
	if _, err = futureCommitment(Str(o, "due_at"), t.now); err != nil {
		return nil, err
	}
	o["owner"], o["state"], o["record_type"], o["known_error"], o["opened_by"], o["cause_confidence"] = Str(owner, "name"), "open", "problem", false, p.ID, "unknown"
	return NewObject(t.now, o), nil
}
func (t *Tx) problemActionAuthority(ctx context.Context, o Object, p Principal, m Membership, action string, body Object) error {
	if err := t.problemRecordAuthority(ctx, m, o); err != nil {
		return err
	}
	actor, err := t.PagingMember(ctx, p.ID, Str(o, "site"))
	if err != nil {
		return err
	}
	role := Membership{Role: Str(actor, "role")}
	if _, has := body["audience"]; has {
		if err := validCoordinationAudience(body, role); err != nil {
			return err
		}
	}
	if action == "note" {
		return nil
	}
	if action == "task-transition" || action == "task-owner" {
		tasks, err := t.retainedRows(ctx, "problem_tasks", "problems", Str(o, "id"))
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if Str(task, "id") == Str(body, "task_id") && visible(m, task) && (Str(task, "audience") != "restricted" || allowed(role, "configure")) {
				if allowed(role, "configure") || (allowed(role, "engineer") && ((action == "task-transition" && Str(task, "owner_id") == p.ID) || (action == "task-owner" && Str(o, "owner_id") == p.ID))) {
					return nil
				}
			}
		}
		return ErrNotFound
	}
	if action == "confirm-cause" || action == "approve-workaround" || action == "close" {
		if !allowed(role, "configure") {
			return ErrNotFound
		}
	}
	if allowed(role, "configure") {
		return nil
	}
	if Str(o, "owner_id") == p.ID && allowed(role, "engineer") {
		return nil
	}
	return ErrNotFound
}
func (t *Tx) appendProblem(ctx context.Context, o Object, p Principal, action string, entry Object, version int64) error {
	row := Clone(entry)
	row["id"], row["problem_id"], row["problem_version"], row["action"], row["author"], row["actor_id"], row["at"] = ID(), Str(o, "id"), version, action, p.Name, p.ID, Stamp(t.now)
	if Str(row, "audience") == "" {
		row["audience"] = "operational"
	}
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "INSERT INTO problem_entries(workspace_id,id,problem_id,problem_version,data) VALUES($1,$2,$3,$4,$5)", t.WS, Str(row, "id"), Str(o, "id"), version, Marshal(row))
		return err
	}
	if t.mem.ProblemEntries == nil {
		t.mem.ProblemEntries = map[string][]Object{}
	}
	key := t.WS + ":" + Str(o, "id")
	t.mem.ProblemEntries[key] = append(t.mem.ProblemEntries[key], row)
	return nil
}
func problemKnownError(o Object, now time.Time) bool {
	confirmed, workaround := problemPart(o, "confirmed_cause"), problemPart(o, "approved_workaround")
	due, err := time.Parse(time.RFC3339Nano, Str(workaround, "review_due_at"))
	return o["known_error"] == true && len(confirmed) > 0 && len(workaround) > 0 && err == nil && now.Before(due)
}

// A manually linked cohort, not estate-wide recurrence detection. Any linked
// incident or retained task change invalidates the verification review.
func (t *Tx) problemCohort(ctx context.Context, o Object, m Membership) (string, []Object, []Object, error) {
	links, err := t.retainedRows(ctx, "incident_links", "problems", Str(o, "id"))
	if err != nil {
		return "", nil, nil, err
	}
	cohort := []Object{}
	incidents := []Object{}
	for _, link := range links {
		if Str(link, "state") != "active" {
			continue
		}
		incident, _, err := t.linkReadAuthority(ctx, m, link)
		if err != nil {
			return "", nil, nil, err
		}
		cohort = append(cohort, Object{"link_id": Str(link, "id"), "link_version": Num(link, "version"), "incident_id": Str(incident, "id"), "incident_version": Num(incident, "version")})
		incidents = append(incidents, incident)
	}
	tasks, err := t.retainedRows(ctx, "problem_tasks", "problems", Str(o, "id"))
	if err != nil {
		return "", nil, nil, err
	}
	for _, task := range tasks {
		if !visible(m, task) || (Str(task, "audience") == "restricted" && !allowed(m, "configure")) {
			return "", nil, nil, ErrNotFound
		}
		cohort = append(cohort, Object{"task_id": Str(task, "id"), "task_version": Num(task, "version")})
	}
	return HashToken(string(Marshal(Object{"problem_id": Str(o, "id"), "cohort": cohort}))), incidents, tasks, nil
}
func (t *Tx) applyProblemAction(ctx context.Context, o Object, p Principal, m Membership, action string, body Object) error {
	if err := t.problemActionAuthority(ctx, o, p, m, action, body); err != nil {
		return err
	}
	if Str(o, "state") == "closed" && action != "reopen" && action != "note" {
		return ErrConflict
	}
	entry := Clone(body)
	if _, has := body["audience"]; has {
		if err := validCoordinationAudience(body, m); err != nil {
			return err
		}
	}
	invalidate := false
	switch action {
	case "assign":
		if err := required(body, "owner_id", "reason"); err != nil {
			return err
		}
		owner, err := t.problemOwner(ctx, Str(body, "owner_id"), Str(o, "site"))
		if err != nil {
			return err
		}
		o["owner_id"], o["owner"] = Str(owner, "id"), Str(owner, "name")
		invalidate = true
	case "reschedule":
		if err := required(body, "due_at", "reason"); err != nil {
			return err
		}
		if _, err := futureCommitment(Str(body, "due_at"), t.now); err != nil {
			return err
		}
		o["due_at"] = Str(body, "due_at")
		invalidate = true
	case "transition":
		if err := required(body, "state", "evidence"); err != nil {
			return err
		}
		next := Str(body, "state")
		if next != "investigating" && next != "mitigating" {
			return fmt.Errorf("invalid problem state; verification and closure require their review actions")
		}
		if next == Str(o, "state") {
			return ErrConflict
		}
		o["state"] = next
		invalidate = true
	case "note":
		if err := required(body, "body", "audience"); err != nil {
			return err
		}
	case "analysis":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		methods := map[string]bool{"five-whys": true, "fishbone": true, "fault-tree": true, "timeline": true, "other": true}
		if !methods[Str(body, "method")] || (Str(body, "confidence") != "suspected" && Str(body, "confidence") != "probable") {
			return fmt.Errorf("invalid analysis method or cause confidence")
		}
		analysis := Clone(body)
		analysis["revision"], analysis["proposed_by"], analysis["proposed_at"] = Num(problemPart(o, "hypothesis"), "revision")+1, p.ID, Stamp(t.now)
		analysis["hash"] = HashToken(string(Marshal(analysis)))
		o["hypothesis"] = analysis
		if len(problemPart(o, "confirmed_cause")) == 0 {
			o["cause_confidence"] = Str(body, "confidence")
		}
		o["state"] = "investigating"
		entry = Clone(analysis)
		invalidate = true
	case "confirm-cause":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		h := problemPart(o, "hypothesis")
		if len(h) == 0 || Str(h, "hash") != Str(body, "hypothesis_hash") {
			return ErrConflict
		}
		if Str(h, "proposed_by") == p.ID {
			return ErrSeparation
		}
		if Str(h, "audience") != Str(body, "audience") {
			return fmt.Errorf("invalid cause review audience")
		}
		cause := Clone(h)
		cause["confirmed_by"], cause["confirmed_at"], cause["validation_evidence"] = p.ID, Stamp(t.now), Str(body, "evidence")
		o["confirmed_cause"], o["cause_confidence"] = cause, "confirmed"
		entry = Clone(cause)
		invalidate = true
	case "withdraw-cause":
		if err := required(body, "reason", "audience"); err != nil {
			return err
		}
		cause := problemPart(o, "confirmed_cause")
		if len(cause) == 0 {
			return ErrConflict
		}
		if Str(cause, "audience") != Str(body, "audience") {
			return fmt.Errorf("invalid cause withdrawal audience")
		}
		entry["withdrawn_hash"] = Str(cause, "hash")
		delete(o, "confirmed_cause")
		o["cause_confidence"], o["known_error"] = "unknown", false
		invalidate = true
	case "workaround":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		if _, err := futureCommitment(Str(body, "review_due_at"), t.now); err != nil {
			return err
		}
		workaround := Clone(body)
		workaround["proposed_by"], workaround["proposed_at"], workaround["revision"] = p.ID, Stamp(t.now), Num(problemPart(o, "workaround"), "revision")+1
		workaround["hash"] = HashToken(string(Marshal(workaround)))
		o["workaround"] = workaround
		entry = Clone(workaround)
		invalidate = true
	case "approve-workaround":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		workaround := problemPart(o, "workaround")
		if Str(workaround, "hash") == "" || Str(workaround, "hash") != Str(body, "workaround_hash") {
			return ErrConflict
		}
		if Str(workaround, "proposed_by") == p.ID {
			return ErrSeparation
		}
		if Str(workaround, "audience") != Str(body, "audience") {
			return fmt.Errorf("invalid workaround review audience")
		}
		due, err := time.Parse(time.RFC3339Nano, Str(workaround, "review_due_at"))
		if err != nil || !due.After(t.now) {
			return ErrConflict
		}
		reviewed := Clone(workaround)
		reviewed["approved_by"], reviewed["approved_at"], reviewed["validation_evidence"] = p.ID, Stamp(t.now), Str(body, "evidence")
		o["approved_workaround"] = reviewed
		entry = Clone(reviewed)
		invalidate = true
	case "retire-workaround":
		if err := required(body, "reason", "audience"); err != nil {
			return err
		}
		workaround := problemPart(o, "approved_workaround")
		if len(workaround) == 0 {
			return ErrConflict
		}
		if Str(workaround, "audience") != Str(body, "audience") {
			return fmt.Errorf("invalid workaround retirement audience")
		}
		entry["retired_hash"] = Str(workaround, "hash")
		delete(o, "approved_workaround")
		o["known_error"] = false
		invalidate = true
	case "create-task":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		kind := Str(body, "kind")
		if kind != "corrective" && kind != "preventive" {
			return fmt.Errorf("invalid problem task kind")
		}
		owner, err := t.problemOwner(ctx, Str(body, "owner_id"), Str(o, "site"))
		if err != nil {
			return err
		}
		if Str(body, "audience") == "restricted" && !allowed(Membership{Role: Str(owner, "role")}, "configure") {
			return ErrNotFound
		}
		if _, err = futureCommitment(Str(body, "due_at"), t.now); err != nil {
			return err
		}
		tasks, err := t.retainedRows(ctx, "problem_tasks", "problems", Str(o, "id"))
		if err != nil {
			return err
		}
		if len(tasks) >= 200 {
			return fmt.Errorf("invalid problem task budget; maximum 200 retained")
		}
		task := NewObject(t.now, body)
		task["problem_id"], task["site"], task["state"], task["owner"], task["created_by"] = Str(o, "id"), Str(o, "site"), "active", Str(owner, "name"), p.ID
		if err = t.putRetained(ctx, "problem_tasks", task, 0); err != nil {
			return err
		}
		entry = Clone(task)
		invalidate = true
	case "task-transition", "task-owner":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		tasks, err := t.retainedRows(ctx, "problem_tasks", "problems", Str(o, "id"))
		if err != nil {
			return err
		}
		var task Object
		for _, row := range tasks {
			if Str(row, "id") == Str(body, "task_id") {
				task = row
			}
		}
		if task == nil || !visible(m, task) || (Str(task, "audience") == "restricted" && !allowed(m, "configure")) {
			return ErrNotFound
		}
		if Str(task, "state") != "active" {
			return ErrConflict
		}
		version := Num(task, "version")
		entry["audience"] = Str(task, "audience")
		if action == "task-transition" {
			state := Str(body, "state")
			if state != "done" && state != "cancelled" {
				return fmt.Errorf("invalid task state")
			}
			task["state"], task["evidence"], task["completed_at"], task["completed_by"] = state, Str(body, "evidence"), Stamp(t.now), p.ID
		} else {
			owner, err := t.problemOwner(ctx, Str(body, "owner_id"), Str(o, "site"))
			if err != nil {
				return err
			}
			if Str(task, "audience") == "restricted" && !allowed(Membership{Role: Str(owner, "role")}, "configure") {
				return ErrNotFound
			}
			task["owner_id"], task["owner"] = Str(owner, "id"), Str(owner, "name")
		}
		if err = t.putRetained(ctx, "problem_tasks", task, version); err != nil {
			return err
		}
		invalidate = true
	case "verify":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		hours, err := strconv.Atoi(Str(body, "window_hours"))
		if err != nil || hours < 24 || hours > 2160 {
			return fmt.Errorf("invalid verification window; choose 24–2160 hours")
		}
		hash, incidents, tasks, err := t.problemCohort(ctx, o, m)
		if err != nil {
			return err
		}
		if hash != Str(body, "cohort_hash") {
			return ErrConflict
		}
		if len(problemPart(o, "confirmed_cause")) == 0 {
			return ErrConflict
		}
		corrective := 0
		for _, task := range tasks {
			if Str(task, "state") == "active" {
				return ErrConflict
			}
			if Str(task, "kind") == "corrective" && Str(task, "state") == "done" {
				corrective++
			}
		}
		if corrective == 0 || len(incidents) == 0 {
			return ErrConflict
		}
		for _, incident := range incidents {
			if Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
				return ErrConflict
			}
		}
		verification := Clone(body)
		verification["started_at"], verification["ends_at"], verification["started_by"] = Stamp(t.now), Stamp(t.now.Add(time.Duration(hours)*time.Hour)), p.ID
		o["verification"], o["state"] = verification, "verification"
		delete(o, "closure_request")
		entry = Clone(verification)
	case "request-close":
		if err := required(body, "mode", "evidence", "audience"); err != nil {
			return err
		}
		mode := Str(body, "mode")
		if mode != "corrected" && mode != "accepted-risk" {
			return fmt.Errorf("invalid closure mode")
		}
		if mode == "accepted-risk" {
			if err := required(body, "risk_acceptance"); err != nil {
				return err
			}
		}
		request := Clone(body)
		request["requested_by"], request["requested_at"] = p.ID, Stamp(t.now)
		request["hash"] = HashToken(string(Marshal(request)))
		o["closure_request"] = request
		entry = Clone(request)
	case "close":
		if err := required(body, problemFields[action]...); err != nil {
			return err
		}
		request := problemPart(o, "closure_request")
		if Str(request, "hash") == "" || Str(request, "hash") != Str(body, "request_hash") {
			return ErrConflict
		}
		if Str(request, "requested_by") == p.ID || Str(o, "owner_id") == p.ID {
			return ErrSeparation
		}
		if Str(request, "audience") != Str(body, "audience") {
			return fmt.Errorf("invalid closure audience")
		}
		hash, incidents, tasks, err := t.problemCohort(ctx, o, m)
		if err != nil {
			return err
		}
		if hash != Str(body, "cohort_hash") {
			return ErrConflict
		}
		for _, task := range tasks {
			if Str(task, "state") == "active" {
				return ErrConflict
			}
		}
		for _, incident := range incidents {
			if Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
				return ErrConflict
			}
		}
		if Str(request, "mode") == "corrected" {
			verification := problemPart(o, "verification")
			end, err := time.Parse(time.RFC3339Nano, Str(verification, "ends_at"))
			if err != nil || t.now.Before(end) || Str(verification, "cohort_hash") != hash || Str(o, "state") != "verification" || len(problemPart(o, "confirmed_cause")) == 0 {
				return ErrConflict
			}
			if Str(verification, "started_by") == p.ID {
				return ErrSeparation
			}
			if len(incidents) == 0 {
				return ErrConflict
			}
			corrective := 0
			for _, task := range tasks {
				if Str(task, "kind") == "corrective" && Str(task, "state") == "done" {
					corrective++
				}
			}
			if corrective == 0 {
				return ErrConflict
			}
		}
		closure := Clone(body)
		closure["mode"], closure["request"], closure["closed_at"], closure["closed_by"] = Str(request, "mode"), Clone(request), Stamp(t.now), p.ID
		o["closure"], o["state"], o["closed_at"] = closure, "closed", Stamp(t.now)
		entry = Clone(closure)
	case "reopen":
		if err := required(body, "reason", "due_at"); err != nil {
			return err
		}
		if Str(o, "state") != "closed" {
			return ErrConflict
		}
		if _, err := futureCommitment(Str(body, "due_at"), t.now); err != nil {
			return err
		}
		o["state"], o["due_at"], o["reopened_at"], o["reopened_by"] = "investigating", Str(body, "due_at"), Stamp(t.now), p.ID
		delete(o, "closed_at")
		invalidate = true
	default:
		return ErrNotFound
	}
	if invalidate {
		delete(o, "verification")
		delete(o, "closure_request")
		if Str(o, "state") == "verification" {
			o["state"] = "investigating"
		}
	}
	o["known_error"] = len(problemPart(o, "confirmed_cause")) > 0 && len(problemPart(o, "approved_workaround")) > 0
	return t.appendProblem(ctx, o, p, action, entry, Num(o, "version")+1)
}
func (s *Server) problemInvestigation(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	limit := 25
	before := int64(0)
	if v := r.URL.Query().Get("before_version"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			problem(w, 400, "invalid_request", "Invalid history cursor.")
			return
		}
		before = n
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "Invalid history limit.")
			return
		}
		limit = n
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		o, err := t.Get(r.Context(), "problems", r.PathValue("id"))
		if err != nil {
			return err
		}
		if err = t.problemRecordAuthority(r.Context(), m, o); err != nil {
			return err
		}
		entries := []Object{}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT data FROM problem_entries WHERE workspace_id=$1 AND problem_id=$2 AND ($3::bigint=0 OR problem_version<$3) AND ($4 OR data->>'audience'='operational') ORDER BY problem_version DESC LIMIT $5", t.WS, Str(o, "id"), before, allowed(m, "configure"), limit+1)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var raw []byte
				if err = rows.Scan(&raw); err != nil {
					return err
				}
				var row Object
				if err = json.Unmarshal(raw, &row); err != nil {
					return err
				}
				entries = append(entries, row)
			}
			if err = rows.Err(); err != nil {
				return err
			}
		} else {
			for _, row := range t.mem.ProblemEntries[t.WS+":"+Str(o, "id")] {
				if (before == 0 || Num(row, "problem_version") < before) && (Str(row, "audience") != "restricted" || allowed(m, "configure")) {
					entries = append(entries, Clone(row))
				}
			}
			sort.Slice(entries, func(i, j int) bool { return Num(entries[i], "problem_version") > Num(entries[j], "problem_version") })
		}
		next := ""
		if len(entries) > limit {
			entries = entries[:limit]
			next = strconv.FormatInt(Num(entries[len(entries)-1], "problem_version"), 10)
		}
		tasks, err := t.retainedRows(r.Context(), "problem_tasks", "problems", Str(o, "id"))
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, task := range tasks {
			if visible(m, task) && (Str(task, "audience") != "restricted" || allowed(m, "configure")) {
				filtered = append(filtered, task)
			}
		}
		out = Object{"problem_id": Str(o, "id"), "problem_version": Num(o, "version"), "tasks": filtered, "items": entries, "as_of": Stamp(t.now), "review_available": false}
		if next != "" {
			out["next_cursor"] = next
		}
		if allowed(m, "engineer") {
			hash, _, _, err := t.problemCohort(r.Context(), o, m)
			if err == nil {
				out["cohort_hash"], out["review_available"] = hash, true
			} else if err != ErrNotFound {
				return err
			}
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
