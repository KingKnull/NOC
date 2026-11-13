package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrWorkspaceInactive = errors.New("workspace operations are paused")

type workspaceAccessKey struct{}
type workspaceAccess struct {
	Membership Membership
	ReadOnly   bool
}

func (t *Tx) CheckWorkspaceAccess(ctx context.Context) error {
	access, scoped := ctx.Value(workspaceAccessKey{}).(workspaceAccess)
	if !scoped {
		return nil
	}
	if access.Membership.ID != t.WS {
		return ErrNotFound
	}
	workspace, err := t.Workspace(ctx)
	if err != nil {
		return err
	}
	if Str(workspace, "state") == "active" {
		return nil
	}
	if access.ReadOnly && (access.Membership.Role == "admin" || access.Membership.Role == "lead" || access.Membership.Role == "auditor") {
		return nil
	}
	return ErrWorkspaceInactive
}
func (t *Tx) Workspace(ctx context.Context) (Object, error) {
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'name',name,'state',state,'version',version,'created_at',created_at,'updated_at',updated_at,'state_reason',state_reason,'archived_at',archived_at,'retention_until',retention_until) FROM workspaces WHERE id=$1`, t.WS).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var out Object
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	if t.mem.Workspaces[t.WS] == nil {
		return nil, ErrNotFound
	}
	return Clone(t.mem.Workspaces[t.WS]), nil
}
func (t *Tx) RequireActive(ctx context.Context) error {
	workspace, err := t.Workspace(ctx)
	if err != nil {
		return err
	}
	if Str(workspace, "state") != "active" {
		return ErrWorkspaceInactive
	}
	return nil
}
func (t *Tx) ArchiveReadiness(ctx context.Context) (Object, error) {
	out := Object{"pending_jobs": 0, "open_incidents": 0, "unacknowledged_faults": 0}
	if t.sql != nil {
		var pending, incidents, alerts int
		err := t.sql.QueryRow(ctx, `SELECT
   (SELECT count(*) FROM jobs WHERE workspace_id=$1 AND state<>'done'),
   (SELECT count(*) FROM incidents WHERE workspace_id=$1 AND coalesce(data->>'state','open') NOT IN ('resolved','closed')),
   (SELECT count(*) FROM alerts WHERE workspace_id=$1 AND data->>'state'='firing' AND coalesce(data->>'acknowledged','false')<>'true')`, t.WS).Scan(&pending, &incidents, &alerts)
		if err != nil {
			return nil, err
		}
		out["pending_jobs"], out["open_incidents"], out["unacknowledged_faults"] = pending, incidents, alerts
	} else {
		for _, job := range t.mem.Jobs {
			if job.Workspace == t.WS && job.State != "done" {
				out["pending_jobs"] = Num(out, "pending_jobs") + 1
			}
		}
		rows, err := t.All(ctx, "incidents")
		if err != nil {
			return nil, err
		}
		for _, incident := range rows {
			if Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
				out["open_incidents"] = Num(out, "open_incidents") + 1
			}
		}
		rows, err = t.All(ctx, "alerts")
		if err != nil {
			return nil, err
		}
		for _, alert := range rows {
			if Str(alert, "state") == "firing" && alert["acknowledged"] != true {
				out["unacknowledged_faults"] = Num(out, "unacknowledged_faults") + 1
			}
		}
	}
	var activeMajor, reviews, tasks int64
	if t.sql != nil {
		err := t.sql.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM incidents WHERE workspace_id=$1 AND data->'major'->>'active'='true'),
 (SELECT count(*) FROM incidents WHERE workspace_id=$1 AND data->'major'->>'review_state'='scheduled' AND data->'major'->>'review_task_id' IS NULL)
 + (SELECT count(*) FROM incident_workstreams WHERE workspace_id=$1 AND data->>'kind'='review' AND data->>'state'='active'),
 (SELECT count(*) FROM incident_workstreams WHERE workspace_id=$1 AND data->>'state'='active')`, t.WS).Scan(&activeMajor, &reviews, &tasks)
		if err != nil {
			return nil, err
		}
	} else {
		for _, incident := range t.mem.Rows[t.WS]["incidents"] {
			major := majorState(incident)
			if major["active"] == true {
				activeMajor++
			}
			if Str(major, "review_state") == "scheduled" && Str(major, "review_task_id") == "" {
				reviews++
			}
		}
		for _, task := range t.mem.IncidentTasks[t.WS] {
			if Str(task, "state") == "active" {
				tasks++
				if Str(task, "kind") == "review" {
					reviews++
				}
			}
		}
	}
	var openProblems, openProblemTasks int64
	if t.sql != nil {
		err := t.sql.QueryRow(ctx, `SELECT (SELECT count(*) FROM problems WHERE workspace_id=$1 AND data->>'state'<>'closed'),(SELECT count(*) FROM problem_tasks WHERE workspace_id=$1 AND data->>'state'='active')`, t.WS).Scan(&openProblems, &openProblemTasks)
		if err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.Rows[t.WS]["problems"] {
			if Str(row, "state") != "closed" {
				openProblems++
			}
		}
		for _, row := range t.mem.ProblemTasks[t.WS] {
			if Str(row, "state") == "active" {
				openProblemTasks++
			}
		}
	}
	out["open_problems"], out["open_problem_tasks"] = openProblems, openProblemTasks
	out["active_major_incidents"], out["pending_reviews"], out["open_workstreams"] = activeMajor, reviews, tasks
	out["eligible"] = Num(out, "pending_jobs") == 0 && Num(out, "open_incidents") == 0 && Num(out, "unacknowledged_faults") == 0 && activeMajor == 0 && reviews == 0 && tasks == 0 && openProblems == 0 && openProblemTasks == 0
	return out, nil
}
func lifecycleError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "40001", "23514":
			return ErrConflict
		case "42501", "P0002":
			return ErrNotFound
		case "22023":
			return fmt.Errorf("invalid lifecycle request")
		}
	}
	return err
}
func (t *Tx) requireWorkspaceAdministrator(ctx context.Context, actor string) error {
	if t.sql != nil {
		var authorized bool
		err := t.sql.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN memberships m ON u.id=m.user_id
 WHERE u.id=$1 AND u.active AND m.active AND m.workspace_id=$2 AND m.role='admin' AND m.sites='[]'::jsonb)`, actor, t.WS).Scan(&authorized)
		if err != nil {
			return err
		}
		if !authorized {
			return ErrNotFound
		}
		return nil
	}
	if t.identity == nil {
		return ErrNotFound
	}
	t.identity.mu.Lock()
	defer t.identity.mu.Unlock()
	if !t.identity.Users[actor].Active {
		return ErrNotFound
	}
	for _, m := range t.identity.Memberships[actor] {
		if m.ID == t.WS && m.Role == "admin" && len(m.Sites) == 0 {
			return nil
		}
	}
	return ErrNotFound
}
func (t *Tx) TransitionWorkspace(ctx context.Context, p Principal, state, reason string, expected int64, retentionDays int) (Object, error) {
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 || expected < 1 || retentionDays < 1 || retentionDays > 3650 {
		return nil, fmt.Errorf("invalid lifecycle reason/version/retention")
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT transition_workspace($1,$2,$3,$4,$5,$6)", t.WS, p.ID, state, expected, reason, retentionDays).Scan(&raw)
		if err != nil {
			return nil, lifecycleError(err)
		}
		var result Object
		err = json.Unmarshal(raw, &result)
		return result, err
	}
	if err := t.requireWorkspaceAdministrator(ctx, p.ID); err != nil {
		return nil, err
	}
	workspace, err := t.Workspace(ctx)
	if err != nil {
		return nil, err
	}
	old := Str(workspace, "state")
	if Num(workspace, "version") != expected || !((old == "active" && state == "suspended") || (old == "suspended" && (state == "active" || state == "archived"))) {
		return nil, ErrConflict
	}
	if state == "archived" {
		readiness, err := t.ArchiveReadiness(ctx)
		if err != nil {
			return nil, err
		}
		if readiness["eligible"] != true {
			return nil, ErrConflict
		}
		for _, job := range t.mem.Jobs {
			if job.Workspace == t.WS && job.State != "done" {
				return nil, ErrConflict
			}
		}
		rows, err := t.All(ctx, "incidents")
		if err != nil {
			return nil, err
		}
		for _, incident := range rows {
			if Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
				return nil, ErrConflict
			}
		}
		rows, err = t.All(ctx, "alerts")
		if err != nil {
			return nil, err
		}
		for _, alert := range rows {
			if Str(alert, "state") == "firing" && alert["acknowledged"] != true {
				return nil, ErrConflict
			}
		}
	}
	if state != "active" {
		for id, job := range t.mem.Jobs {
			if job.Workspace == t.WS && job.State == "leased" {
				job.State = "pending"
				job.Owner = ""
				job.LeaseUntil = time.Time{}
				job.Generation++
				t.mem.Jobs[id] = job
			}
		}
		rows, err := t.All(ctx, "notifications")
		if err != nil {
			return nil, err
		}
		for _, notice := range rows {
			if !strings.Contains(" pending retry dispatching suppressed ", " "+Str(notice, "state")+" ") {
				continue
			}
			notice["state"] = "suppressed"
			if state == "archived" {
				notice["state"] = "cancelled"
			}
			notice["workspace_pause"], notice["owner"], notice["lease_until"], notice["generation"] = true, "", "", Num(notice, "generation")+1
			if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
				return nil, err
			}
		}
	}
	workspace["state"], workspace["version"], workspace["updated_at"], workspace["state_reason"] = state, expected+1, Stamp(t.now), reason
	if state == "archived" {
		workspace["archived_at"], workspace["retention_until"] = Stamp(t.now), Stamp(t.now.Add(time.Duration(retentionDays)*24*time.Hour))
	}
	t.mem.Workspaces[t.WS] = Clone(workspace)
	if err = t.Audit(ctx, p.Name, "workspace."+state, t.WS, Object{"previous_state": old, "version": expected + 1, "reason": reason, "retention_days": retentionDays}); err != nil {
		return nil, err
	}
	if err = t.Change(ctx, "workspace", t.WS, ""); err != nil {
		return nil, err
	}
	return workspace, nil
}

func administrativeMembership(p Principal, ws string) (Membership, bool) {
	for _, m := range p.Memberships {
		if m.ID == ws {
			return m, true
		}
	}
	return Membership{}, false
}
func readMembership(p Principal, ws string) (Membership, bool) {
	m, ok := administrativeMembership(p, ws)
	if !ok {
		return m, false
	}
	if m.State == "active" || ((m.State == "suspended" || m.State == "archived") && (m.Role == "admin" || m.Role == "lead" || m.Role == "auditor")) {
		return m, true
	}
	return m, false
}
func (s *Server) workspaceLifecycle(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	m, ok := readMembership(p, r.PathValue("ws"))
	if !ok {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return
	}
	*r = *r.WithContext(context.WithValue(r.Context(), workspaceAccessKey{}, workspaceAccess{Membership: m, ReadOnly: true}))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		result, err = t.Workspace(r.Context())
		if err == nil && m.Role == "admin" && len(m.Sites) == 0 {
			result["archive_readiness"], err = t.ArchiveReadiness(r.Context())
		}
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

// CLI access is an explicitly provisioned database-owner commissioning identity.
func InspectWorkspace(ctx context.Context, dsn, id string) (Object, error) {
	if !validID.MatchString(id) {
		return nil, fmt.Errorf("invalid workspace UUID")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", id); err != nil {
		return nil, err
	}
	scoped := &Tx{sql: tx, WS: id, now: time.Now()}
	result, err := scoped.Workspace(ctx)
	if err != nil {
		return nil, err
	}
	result["archive_readiness"], err = scoped.ArchiveReadiness(ctx)
	return result, err
}
func CommissionWorkspaceTransition(ctx context.Context, dsn, id, state, reason string, expected int64, retention int) (Object, error) {
	if !validID.MatchString(id) || strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return nil, fmt.Errorf("invalid workspace UUID/reason")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	var raw []byte
	err = conn.QueryRow(ctx, "SELECT transition_workspace($1,NULL,$2,$3,$4,$5)", id, state, expected, reason, retention).Scan(&raw)
	if err != nil {
		return nil, lifecycleError(err)
	}
	var result Object
	err = json.Unmarshal(raw, &result)
	return result, err
}
func (s *Server) workspaceTransition(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	m, ok := administrativeMembership(p, r.PathValue("ws"))
	if !ok {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return
	}
	if m.Role != "admin" || len(m.Sites) > 0 {
		problem(w, 403, "forbidden", "Whole-workspace administration is required.")
		return
	}
	if !s.csrf(w, r, p) {
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if _, err := cleanFields(body, "state", "reason", "retention_days"); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current workspace version.")
		return
	}
	retention := 730
	if Str(body, "retention_days") != "" {
		retention, err = strconv.Atoi(Str(body, "retention_days"))
		if err != nil {
			problem(w, 400, "invalid_request", "Invalid retention days.")
			return
		}
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		// Check current enrollment before replaying a cached administrative response.
		if err := t.requireWorkspaceAdministrator(r.Context(), p.ID); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		result, err = t.TransitionWorkspace(r.Context(), p, Str(body, "state"), Str(body, "reason"), expected, retention)
		if err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_request", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	if Str(result, "state") == "archived" && s.Store.Pool == nil {
		s.mu.Lock()
		for id, credential := range s.credential {
			if credential.WS == m.ID {
				delete(s.credential, id)
			}
		}
		s.mu.Unlock()
	}
	respond(w, 200, result)
}
