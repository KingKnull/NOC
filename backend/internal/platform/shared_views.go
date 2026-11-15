package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/evidence"
)

const sharedViewLimit = 100
const sharedViewVersionLimit = 200

var errSharedViewInput = errors.New("invalid shared view definition")
var errSharedViewName = errors.New("shared view name already exists")
var errSharedViewBudget = errors.New("shared view budget exceeded")
var errSharedViewOwner = errors.New("owner cannot manage sharing scope")

type SharedViewDefinition struct {
	SchemaVersion int              `json:"schema_version"`
	View          string           `json:"view"`
	Search        string           `json:"search"`
	Filter        string           `json:"filter"`
	Sort          string           `json:"sort"`
	PanelWidth    int              `json:"panel_width"`
	Density       string           `json:"density"`
	Dashboard     *DashboardLayout `json:"dashboard,omitempty"`
}

func (d SharedViewDefinition) validate() error {
	if d.SchemaVersion == 2 {
		if d.View != "dashboards" || d.Search != "" || d.Filter != "all" || d.Sort != "priority" || d.PanelWidth != 420 || d.Density != "comfortable" || d.Dashboard == nil {
			return errSharedViewInput
		}
		return d.Dashboard.validate()
	}
	known := tableOK(d.View) || d.View == "overview"
	for _, view := range []string{"audit", "platform", "quarantine", "lifecycle", "retention", "reports", "metrics"} {
		known = known || d.View == view
	}
	if d.SchemaVersion != 1 || d.Dashboard != nil || !known || len(d.Search) > 256 || !utf8.ValidString(d.Search) || strings.ContainsRune(d.Search, 0) ||
		d.PanelWidth < 300 || d.PanelWidth > 760 || d.PanelWidth%20 != 0 || (d.Density != "compact" && d.Density != "comfortable") {
		return errSharedViewInput
	}
	filters := []string{"all"}
	if d.View == "alerts" || d.View == "overview" {
		filters = append(filters, "unacknowledged", "critical", "recovered")
	}
	if d.View == "problems" {
		filters = append(filters, "investigating", "verification", "known-error", "closed")
	}
	filterOK := false
	for _, filter := range filters {
		filterOK = filterOK || d.Filter == filter
	}
	sortOK := false
	for _, order := range []string{"priority", "age", "owner", "updated", "id"} {
		sortOK = sortOK || d.Sort == order
	}
	if d.Sort == "deadline" && (d.View == "alerts" || d.View == "overview") {
		sortOK = true
	}
	if !(filterOK || validOperatorFilter(d.View, d.Filter)) || !sortOK {
		return errSharedViewInput
	}
	return nil
}

func sharedViewVisible(m Membership, row Object) bool {
	return Str(row, "site") == "" || visible(m, row)
}
func sharedViewEditable(m Membership, p Principal, row Object) bool {
	return m.State == "active" && allowed(m, "write") && sharedViewVisible(m, row) &&
		(Str(row, "site") != "" || len(m.Sites) == 0) && (Str(row, "owner_id") == p.ID || allowed(m, "configure"))
}
func sharedViewOwnerEligible(m Membership, site string) bool {
	return m.State == "active" && allowed(m, "write") &&
		((site == "" && len(m.Sites) == 0) || (site != "" && visible(m, Object{"site": site})))
}
func sharedViewDestination(m Membership, d SharedViewDefinition) bool {
	switch d.View {
	case "retention":
		return len(m.Sites) == 0 && (m.Role == "admin" || m.Role == "auditor")
	case "audit":
		return allowed(m, "audit")
	case "quarantine":
		return allowed(m, "configure")
	case "platform":
		return m.Role == "admin" && len(m.Sites) == 0
	default:
		return true
	}
}
func parseSharedViewDefinition(raw []byte) (SharedViewDefinition, error) {
	var d SharedViewDefinition
	var fields Object
	if evidence.Strict(raw, &d) != nil || evidence.Strict(raw, &fields) != nil || (len(fields) != 7 && len(fields) != 8) || d.validate() != nil || (d.SchemaVersion == 1 && len(fields) != 7) || (d.SchemaVersion == 2 && len(fields) != 8) {
		return d, errSharedViewInput
	}
	if _, ok := fields["search"].(string); !ok {
		return d, errSharedViewInput
	}
	return d, nil
}
func sharedViewDefinition(row Object) (SharedViewDefinition, error) {
	return parseSharedViewDefinition(Marshal(row["definition"]))
}
func (t *Tx) sharedViewMembership(ctx context.Context, p Principal, retained bool) (Membership, error) {
	m := Membership{ID: t.WS}
	if t.sql != nil {
		var raw []byte
		if err := t.sql.QueryRow(ctx, "SELECT lock_shared_view_member($1,$2,$3)", t.WS, p.ID, retained).Scan(&raw); err != nil {
			return m, err
		}
		var row Object
		if json.Unmarshal(raw, &row) != nil || Str(row, "id") != p.ID {
			return m, ErrNotFound
		}
		m.Role, m.State = Str(row, "role"), Str(row, "state")
		if err := json.Unmarshal(Marshal(row["sites"]), &m.Sites); err != nil {
			return m, err
		}
	} else {
		if t.identity == nil {
			return m, ErrNotFound
		}
		t.identity.mu.Lock()
		active := t.identity.Users[p.ID].Active
		for _, member := range t.identity.Memberships[p.ID] {
			if member.ID == t.WS {
				m = member
				break
			}
		}
		t.identity.mu.Unlock()
		if !active || m.Role == "" {
			return m, ErrNotFound
		}
		workspace, err := t.Workspace(ctx)
		if err != nil {
			return m, err
		}
		m.State = Str(workspace, "state")
	}
	if m.State != "active" && (!retained || !allowed(m, "audit")) {
		return m, ErrNotFound
	}
	return m, nil
}
func (t *Tx) sharedViewRows(ctx context.Context) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT data FROM shared_views WHERE workspace_id=$1 ORDER BY id LIMIT $2", t.WS, sharedViewLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.SharedViews[t.WS] {
			out = append(out, Clone(row))
		}
		sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	}
	if len(out) > sharedViewLimit {
		return nil, errSharedViewBudget
	}
	return out, nil
}
func (t *Tx) sharedViewGet(ctx context.Context, id string) (Object, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		if err := t.sql.QueryRow(ctx, "SELECT data FROM shared_views WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return nil, ErrNotFound
			}
			return nil, err
		}
		var row Object
		err := json.Unmarshal(raw, &row)
		return row, err
	}
	row := t.mem.SharedViews[t.WS][id]
	if row == nil {
		return nil, ErrNotFound
	}
	return Clone(row), nil
}
func (t *Tx) sharedViewPut(ctx context.Context, row Object, expected int64) error {
	row["version"], row["updated_at"] = expected+1, Stamp(t.now)
	if t.sql != nil {
		if expected == 0 {
			if _, err := t.sql.Exec(ctx, "INSERT INTO shared_views(workspace_id,id,data,version) VALUES($1,$2,$3,1)", t.WS, Str(row, "id"), Marshal(row)); err != nil {
				return err
			}
		} else {
			tag, err := t.sql.Exec(ctx, "UPDATE shared_views SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(row, "id"), Marshal(row), expected)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrConflict
			}
		}
		_, err := t.sql.Exec(ctx, "INSERT INTO shared_view_versions(workspace_id,view_id,version,data,recorded_at) VALUES($1,$2,$3,$4,$5)", t.WS, Str(row, "id"), expected+1, Marshal(row), t.now)
		return err
	}
	if t.mem.SharedViews == nil {
		t.mem.SharedViews = map[string]map[string]Object{}
	}
	if t.mem.SharedViews[t.WS] == nil {
		t.mem.SharedViews[t.WS] = map[string]Object{}
	}
	if t.mem.SharedViewVersions == nil {
		t.mem.SharedViewVersions = map[string]map[string][]Object{}
	}
	if t.mem.SharedViewVersions[t.WS] == nil {
		t.mem.SharedViewVersions[t.WS] = map[string][]Object{}
	}
	prior := t.mem.SharedViews[t.WS][Str(row, "id")]
	if (expected == 0 && prior != nil) || (expected > 0 && (prior == nil || Num(prior, "version") != expected)) {
		return ErrConflict
	}
	t.mem.SharedViews[t.WS][Str(row, "id")] = Clone(row)
	t.mem.SharedViewVersions[t.WS][Str(row, "id")] = append(t.mem.SharedViewVersions[t.WS][Str(row, "id")], Clone(row))
	return nil
}
func sharedViewProjection(row Object, m Membership, p Principal) Object {
	out := Clone(row)
	d, err := sharedViewDefinition(row)
	out["can_edit"] = sharedViewEditable(m, p, row)
	out["can_transfer_owner"] = out["can_edit"] == true && allowed(m, "configure")
	out["can_apply"] = m.State == "active" && Str(row, "state") == "active" && err == nil && sharedViewDestination(m, d)
	return out
}
func sharedViewProblem(w http.ResponseWriter, err error) {
	var sqlError *pgconn.PgError
	if errors.Is(err, errSharedViewOwner) {
		problem(w, 400, "view_owner_scope", "The current owner cannot manage the new sharing scope. Transfer ownership first.")
		return
	}
	if errors.Is(err, errSharedViewInput) {
		problem(w, 400, "invalid_shared_view", "Supply a version-1 view with supported exact query/layout fields and bounded text.")
		return
	}
	if errors.Is(err, errSharedViewName) || (errors.As(err, &sqlError) && sqlError.ConstraintName == "shared_views_name") {
		problem(w, 409, "view_name_conflict", "That name is already used in this sharing scope. Rename the view or update the existing revision.")
		return
	}
	if errors.Is(err, errSharedViewBudget) {
		problem(w, 413, "view_limit", "The workspace supports 100 retained views and 200 revisions per view. Review the current view inventory.")
		return
	}
	failure(w, err)
}

func (s *Server) sharedViews(w http.ResponseWriter, r *http.Request) {
	permission := "read"
	if r.Method != "GET" && r.PathValue("action") != "apply" {
		permission = "write"
	}
	p, _, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	id, action := r.PathValue("id"), r.PathValue("action")
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "active"
	}
	if r.Method == "GET" && id == "" {
		if len(r.URL.Query()) > 1 || len(r.URL.Query()["state"]) > 1 || (len(r.URL.Query()) == 1 && !r.URL.Query().Has("state")) || (state != "active" && state != "retired" && state != "all") {
			problem(w, 400, "invalid_request", "Choose one state: active, retired or all.")
			return
		}
	} else if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "This view action accepts no query parameters.")
		return
	}
	var body Object
	var expected int64
	if r.Method != "GET" {
		keys := []string{"name", "site", "definition_json", "reason"}
		if action == "retire" || action == "restore" {
			keys = []string{"reason"}
		} else if action == "transfer-owner" {
			keys = []string{"owner_id", "reason"}
		} else if action == "apply" {
			keys = []string{}
		}
		var err error
		body, err = readCollectorRepair(r, keys)
		if err != nil || len(body) != len(keys) {
			sharedViewProblem(w, errSharedViewInput)
			return
		}
		if action != "apply" && required(body, "reason") != nil {
			sharedViewProblem(w, errSharedViewInput)
			return
		}
		if len(Str(body, "reason")) > 2000 {
			sharedViewProblem(w, errSharedViewInput)
			return
		}
		if id != "" {
			expected, err = strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
			if err != nil || expected < 1 {
				problem(w, 428, "version_required", "Supply the current shared view version.")
				return
			}
		}
	}
	// Reading a mutation body may outlive the original session. Reload session
	// authority before the transaction locks current user and membership rows.
	if r.Method != "GET" {
		current, _, permitted := s.scope(w, r, permission)
		if !permitted {
			return
		}
		if current.ID != p.ID {
			problem(w, 401, "unauthenticated", "The view session changed. Sign in again.")
			return
		}
		p = current
	}
	var result Object
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		m, err := t.sharedViewMembership(r.Context(), p, r.Method == "GET")
		if err != nil {
			return err
		}
		if !allowed(m, permission) {
			return ErrNotFound
		}
		if r.Method == "GET" && id == "" {
			rows, err := t.sharedViewRows(r.Context())
			if err != nil {
				return err
			}
			items := []Object{}
			for _, row := range rows {
				if sharedViewMatchesRoute(r, row) && sharedViewVisible(m, row) && (state == "all" || Str(row, "state") == state) {
					items = append(items, sharedViewProjection(row, m, p))
				}
			}
			result = Object{"items": items, "limit": sharedViewLimit, "complete": true, "as_of": Stamp(t.now)}
			return nil
		}
		var row Object
		if id != "" {
			row, err = t.sharedViewGet(r.Context(), id)
			if err != nil {
				return err
			}
			if !sharedViewMatchesRoute(r, row) || !sharedViewVisible(m, row) {
				return ErrNotFound
			}
			if r.Method == "GET" {
				result = sharedViewProjection(row, m, p)
				return nil
			}
			if Num(row, "version") != expected {
				return ErrConflict
			}
		}
		if action == "apply" {
			d, err := sharedViewDefinition(row)
			if err != nil {
				return err
			}
			if Str(row, "state") != "active" || !sharedViewDestination(m, d) {
				return ErrNotFound
			}
			result = Object{"id": id, "version": Num(row, "version"), "workspace_id": t.WS, "definition": d, "as_of": Stamp(t.now)}
			return t.Audit(r.Context(), p.Name, "shared_view.applied", id, Object{"version": row["version"], "site": row["site"], "definition": d})
		}
		if row != nil && !sharedViewEditable(m, p, row) {
			return ErrNotFound
		}
		if expected >= sharedViewVersionLimit {
			return errSharedViewBudget
		}
		switch action {
		case "retire", "restore":
			if (action == "retire" && Str(row, "state") != "active") || (action == "restore" && Str(row, "state") != "retired") {
				return ErrConflict
			}
			row["state"] = map[string]string{"retire": "retired", "restore": "active"}[action]
		case "transfer-owner":
			if !allowed(m, "configure") {
				return ErrNotFound
			}
			targetMembership, memberErr := t.sharedViewMembership(r.Context(), Principal{ID: Str(body, "owner_id")}, false)
			if memberErr != nil {
				return memberErr
			}
			if !sharedViewOwnerEligible(targetMembership, Str(row, "site")) {
				return ErrNotFound
			}
			owner, err := t.PagingMember(r.Context(), Str(body, "owner_id"), Str(row, "site"))
			if err != nil {
				return err
			}
			row["owner_id"], row["owner_name"] = owner["id"], owner["name"]
		case "":
			if r.Method != "POST" && r.Method != "PATCH" {
				return ErrNotFound
			}
			name, site := strings.TrimSpace(Str(body, "name")), Str(body, "site")
			if name == "" || utf8.RuneCountInString(name) > 80 || len(site) > 256 || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.IndexFunc(site, unicode.IsControl) >= 0 {
				return errSharedViewInput
			}
			if site == "" && len(m.Sites) > 0 {
				return ErrNotFound
			}
			if site != "" && !visible(m, Object{"site": site}) {
				return ErrNotFound
			}
			if row != nil && site != Str(row, "site") {
				ownerMembership, ownerErr := t.sharedViewMembership(r.Context(), Principal{ID: Str(row, "owner_id")}, false)
				if ownerErr != nil {
					return ownerErr
				}
				if !sharedViewOwnerEligible(ownerMembership, site) {
					return errSharedViewOwner
				}
			}
			d, definitionErr := parseSharedViewDefinition([]byte(Str(body, "definition_json")))
			if definitionErr != nil {
				return definitionErr
			}
			if (d.SchemaVersion == 2) != (r.PathValue("dashboard_definition") == "true") {
				return errSharedViewInput
			}
			if !sharedViewDestination(m, d) {
				return ErrNotFound
			}
			rows, err := t.sharedViewRows(r.Context())
			if err != nil {
				return err
			}
			if id == "" && len(rows) >= sharedViewLimit {
				return errSharedViewBudget
			}
			for _, other := range rows {
				if Str(other, "id") != id && Str(other, "site") == site && strings.EqualFold(Str(other, "name"), name) {
					return errSharedViewName
				}
			}
			if row == nil {
				row = NewObject(t.now, Object{"schema_version": 1, "workspace_id": t.WS, "state": "active", "owner_id": p.ID, "owner_name": p.Name})
			}
			if Str(row, "state") != "active" {
				return ErrConflict
			}
			row["name"], row["site"], row["definition"] = name, site, d
		default:
			return ErrNotFound
		}
		row["changed_by"], row["changed_by_name"], row["change_reason"] = p.ID, p.Name, Str(body, "reason")
		if err := t.sharedViewPut(r.Context(), row, expected); err != nil {
			return err
		}
		event := action
		if event == "" {
			event = "updated"
			if expected == 0 {
				event = "created"
			}
		}
		if err := t.Audit(r.Context(), p.Name, "shared_view."+event, Str(row, "id"), Clone(row)); err != nil {
			return err
		}
		if err := t.Change(r.Context(), "shared_views", Str(row, "id"), Str(row, "site")); err != nil {
			return err
		}
		result = sharedViewProjection(row, m, p)
		return nil
	})
	if err != nil {
		sharedViewProblem(w, err)
		return
	}
	respond(w, 200, result)
}

// History is scoped against both the current view and every original revision.
func (s *Server) sharedViewHistory(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	before := int64(sharedViewVersionLimit + 1)
	if raw := r.URL.Query().Get("before_version"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 || before > sharedViewVersionLimit+1 {
			sharedViewProblem(w, errSharedViewInput)
			return
		}
	}
	if len(r.URL.Query()) > 1 || len(r.URL.Query()["before_version"]) > 1 || (len(r.URL.Query()) == 1 && !r.URL.Query().Has("before_version")) {
		sharedViewProblem(w, errSharedViewInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		m, err := t.sharedViewMembership(r.Context(), p, true)
		if err != nil {
			return err
		}
		current, err := t.sharedViewGet(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		if !sharedViewMatchesRoute(r, current) || !sharedViewVisible(m, current) {
			return ErrNotFound
		}
		items := []Object{}
		if t.sql != nil {
			sites := m.Sites
			if sites == nil {
				sites = []string{}
			}
			rows, err := t.sql.Query(r.Context(), `SELECT data FROM shared_view_versions WHERE workspace_id=$1 AND view_id=$2 AND version<$3 AND (data->>'site'='' OR cardinality($4::text[])=0 OR data->>'site'=ANY($4::text[])) ORDER BY version DESC LIMIT 21`, t.WS, r.PathValue("id"), before, sites)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var raw []byte
				var row Object
				if err := rows.Scan(&raw); err != nil {
					return err
				}
				if err := json.Unmarshal(raw, &row); err != nil {
					return err
				}
				items = append(items, row)
			}
			if err := rows.Err(); err != nil {
				return err
			}
		} else {
			history := t.mem.SharedViewVersions[t.WS][r.PathValue("id")]
			for i := len(history) - 1; i >= 0 && len(items) < 21; i-- {
				if Num(history[i], "version") < before && sharedViewVisible(m, history[i]) {
					items = append(items, Clone(history[i]))
				}
			}
		}
		more := len(items) > 20
		if more {
			items = items[:20]
		}
		next := int64(0)
		if more {
			next = Num(items[len(items)-1], "version")
		}
		result = Object{"items": items, "current_version": Num(current, "version"), "next_before_version": next, "as_of": Stamp(t.now)}
		return nil
	})
	if err != nil {
		sharedViewProblem(w, err)
		return
	}
	respond(w, 200, result)
}
