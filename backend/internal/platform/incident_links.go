package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

var linkFields = map[string][]string{
	"link":        {"link_kind", "target_id", "system_ref", "record_ref", "relation", "reason", "audience"},
	"retire-link": {"link_id", "reason"},
}

// Related records never participate in the generic snapshot: every edge needs
// current access to both endpoints and its original site/audience.
func (t *Tx) retainedRows(ctx context.Context, kind, parentKind, parentID string) ([]Object, error) {
	out := []Object{}
	var query string
	switch kind {
	case "incident_links":
		if parentKind == "problems" {
			query = "SELECT data FROM incident_links WHERE workspace_id=$1 AND problem_id=$2 ORDER BY id LIMIT 501"
		} else {
			query = "SELECT data FROM incident_links WHERE workspace_id=$1 AND (incident_id=$2 OR related_incident_id=$2) ORDER BY id LIMIT 501"
		}
	case "problem_tasks":
		query = "SELECT data FROM problem_tasks WHERE workspace_id=$1 AND problem_id=$2 ORDER BY id LIMIT 201"
	default:
		return nil, ErrNotFound
	}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, query, t.WS, parentID)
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
		source := t.mem.IncidentLinks[t.WS]
		if kind == "problem_tasks" {
			source = t.mem.ProblemTasks[t.WS]
		}
		for _, row := range source {
			matches := Str(row, "problem_id") == parentID
			if kind == "incident_links" {
				if parentKind == "problems" {
					matches = Str(row, "link_kind") == "problem" && Str(row, "target_id") == parentID
				} else {
					matches = Str(row, "incident_id") == parentID || (Str(row, "link_kind") == "incident" && Str(row, "target_id") == parentID)
				}
			}
			if matches {
				out = append(out, Clone(row))
			}
		}
		sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	}
	cap := 500
	if kind == "problem_tasks" {
		cap = 200
	}
	if len(out) > cap {
		return nil, fmt.Errorf("invalid retained related-record budget")
	}
	return out, nil
}
func (t *Tx) putRetained(ctx context.Context, kind string, o Object, expected int64) error {
	if kind != "incident_links" && kind != "problem_tasks" {
		return ErrNotFound
	}
	o["version"], o["updated_at"] = expected+1, Stamp(t.now)
	if t.sql != nil {
		if expected == 0 {
			query := "INSERT INTO incident_links(workspace_id,id,data,version) VALUES($1,$2,$3,1)"
			args := []any{t.WS, Str(o, "id"), Marshal(o)}
			if kind == "problem_tasks" {
				query = "INSERT INTO problem_tasks(workspace_id,id,data,version,problem_id) VALUES($1,$2,$3,1,$4)"
				args = append(args, Str(o, "problem_id"))
			}
			_, err := t.sql.Exec(ctx, query, args...)
			return err
		}
		tag, err := t.sql.Exec(ctx, "UPDATE "+kind+" SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(o, "id"), Marshal(o), expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	}
	if kind == "incident_links" && t.mem.IncidentLinks == nil {
		t.mem.IncidentLinks = map[string]map[string]Object{}
	}
	if kind == "problem_tasks" && t.mem.ProblemTasks == nil {
		t.mem.ProblemTasks = map[string]map[string]Object{}
	}
	dest := t.mem.IncidentLinks
	if kind == "problem_tasks" {
		dest = t.mem.ProblemTasks
	}
	if dest[t.WS] == nil {
		dest[t.WS] = map[string]Object{}
	}
	old := dest[t.WS][Str(o, "id")]
	if (expected == 0 && old != nil) || (expected > 0 && (old == nil || Num(old, "version") != expected)) {
		return ErrConflict
	}
	dest[t.WS][Str(o, "id")] = Clone(o)
	return nil
}
func linkKey(o Object) string {
	kind, source, target := Str(o, "link_kind"), Str(o, "incident_id"), Str(o, "target_id")
	if kind == "incident" {
		if source > target {
			source, target = target, source
		}
		return kind + ":" + source + ":" + target
	}
	if kind == "change" || kind == "carrier" {
		return kind + ":" + source + ":" + Str(o, "system_ref") + ":" + Str(o, "record_ref")
	}
	return kind + ":" + source + ":" + target
}
func linkTargetTable(kind string) string {
	return map[string]string{"alert": "alerts", "incident": "incidents", "problem": "problems"}[kind]
}
func (t *Tx) linkReadAuthority(ctx context.Context, m Membership, link Object) (Object, Object, error) {
	if !visible(m, link) || (Str(link, "audience") == "restricted" && !allowed(m, "configure")) {
		return nil, nil, ErrNotFound
	}
	source, err := t.Get(ctx, "incidents", Str(link, "incident_id"))
	if err != nil || !visible(m, source) {
		return nil, nil, ErrNotFound
	}
	target := Object{}
	if table := linkTargetTable(Str(link, "link_kind")); table != "" {
		target, err = t.Get(ctx, table, Str(link, "target_id"))
		if err != nil || !visible(m, target) {
			return nil, nil, ErrNotFound
		}
		if table == "problems" && Str(target, "site") != "" && Str(target, "site") != Str(source, "site") {
			return nil, nil, ErrNotFound
		}
	}
	return source, target, nil
}
func validateLink(body Object) error {
	if err := required(body, "link_kind", "relation", "reason", "audience"); err != nil {
		return err
	}
	relations := map[string][]string{"alert": {"grouped-signal"}, "incident": {"related", "recurrence"}, "problem": {"investigation"}, "change": {"change-reference"}, "carrier": {"carrier-case"}}
	valid := false
	for _, relation := range relations[Str(body, "link_kind")] {
		if relation == Str(body, "relation") {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("invalid link kind or relation")
	}
	if linkTargetTable(Str(body, "link_kind")) != "" {
		if !validID.MatchString(Str(body, "target_id")) {
			return fmt.Errorf("invalid linked target identity")
		}
		if _, ok := body["system_ref"]; ok {
			return fmt.Errorf("invalid internal reference shape")
		}
		if _, ok := body["record_ref"]; ok {
			return fmt.Errorf("invalid internal reference shape")
		}
	} else {
		if _, ok := body["target_id"]; ok {
			return fmt.Errorf("invalid external reference shape")
		}
		for _, field := range []string{"system_ref", "record_ref"} {
			v := Str(body, field)
			if !localRouteRef.MatchString(v) || len(v) > 256 || strings.Contains(v, "://") {
				return fmt.Errorf("invalid local record reference")
			}
		}
	}
	return nil
}
func (t *Tx) incidentLinkAuthority(ctx context.Context, incident Object, p Principal, m Membership, action string, body Object) error {
	if !visible(m, incident) {
		return ErrNotFound
	}
	if action == "transition" {
		_, _, err := t.groupReview(ctx, incident, m)
		return err
	}
	if action == "link" {
		if err := validateLink(body); err != nil {
			return err
		}
		if err := validCoordinationAudience(body, m); err != nil {
			return err
		}
		link := Clone(body)
		link["incident_id"], link["site"] = Str(incident, "id"), Str(incident, "site")
		_, _, err := t.linkReadAuthority(ctx, m, link)
		return err
	}
	links, err := t.retainedRows(ctx, "incident_links", "incidents", Str(incident, "id"))
	if err != nil {
		return err
	}
	for _, link := range links {
		if Str(link, "id") == Str(body, "link_id") && Str(link, "incident_id") == Str(incident, "id") {
			_, _, err = t.linkReadAuthority(ctx, m, link)
			return err
		}
	}
	return ErrNotFound
}
func (t *Tx) applyIncidentLink(ctx context.Context, incident Object, p Principal, m Membership, action string, body Object) error {
	if err := t.incidentLinkAuthority(ctx, incident, p, m, action, body); err != nil {
		return err
	}
	if err := required(body, "reason"); err != nil {
		return err
	}
	links, err := t.retainedRows(ctx, "incident_links", "incidents", Str(incident, "id"))
	if err != nil {
		return err
	}
	var link Object
	if action == "link" {
		active := 0
		for _, row := range links {
			if Str(row, "state") == "active" {
				active++
			}
		}
		if len(links) >= 500 || active >= 100 {
			return fmt.Errorf("invalid link budget; maximum 100 active and 500 retained per incident")
		}
		link = NewObject(t.now, body)
		link["incident_id"], link["site"], link["state"], link["linked_by"], link["linked_by_id"] = Str(incident, "id"), Str(incident, "site"), "active", p.Name, p.ID
		_, target, err := t.linkReadAuthority(ctx, m, link)
		if err != nil {
			return err
		}
		if Str(link, "link_kind") == "incident" && Str(target, "id") == Str(incident, "id") {
			return ErrConflict
		}
		if Str(link, "link_kind") == "alert" {
			if Str(link, "target_id") == Str(incident, "alert_id") {
				return ErrConflict
			}
			if Str(target, "state") == "firing" && (Str(incident, "state") == "resolved" || Str(incident, "state") == "closed") {
				return ErrConflict
			}
		}
		if Str(link, "link_kind") == "problem" {
			if Str(target, "site") != "" && Str(target, "site") != Str(incident, "site") {
				return ErrNotFound
			}
			if Str(target, "state") == "closed" && Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
				return ErrConflict
			}
		}
		for _, row := range links {
			if Str(row, "state") == "active" && linkKey(row) == linkKey(link) {
				return ErrConflict
			}
		}
		parentKind := linkTargetTable(Str(link, "link_kind"))
		if parentKind == "incidents" || parentKind == "problems" {
			related, err := t.retainedRows(ctx, "incident_links", parentKind, Str(target, "id"))
			if err != nil {
				return err
			}
			count := 0
			for _, row := range related {
				if Str(row, "state") == "active" {
					count++
				}
				if Str(row, "state") == "active" && linkKey(row) == linkKey(link) {
					return ErrConflict
				}
			}
			if len(related) >= 500 || count >= 100 {
				return fmt.Errorf("invalid related-record budget; maximum 100 active and 500 retained")
			}
		}
		if err = t.putRetained(ctx, "incident_links", link, 0); err != nil {
			return err
		}
	} else {
		for _, row := range links {
			if Str(row, "id") == Str(body, "link_id") && Str(row, "incident_id") == Str(incident, "id") {
				link = row
			}
		}
		if link == nil || Str(link, "state") != "active" {
			return ErrConflict
		}
		link["state"], link["retired_at"], link["retired_by"], link["retirement_reason"] = "retired", Stamp(t.now), p.Name, Str(body, "reason")
		if err = t.putRetained(ctx, "incident_links", link, Num(link, "version")); err != nil {
			return err
		}
	}
	// Opaque identity only; foreign narratives and target IDs stay on scoped reads.
	timeline, _ := incident["timeline"].([]any)
	incident["timeline"] = append(timeline, Object{"action": action, "link_id": Str(link, "id"), "link_kind": Str(link, "link_kind"), "author": p.Name, "at": Stamp(t.now), "audience": Str(link, "audience")})
	return nil
}
func (t *Tx) groupReview(ctx context.Context, incident Object, m Membership) (string, bool, error) {
	links, err := t.retainedRows(ctx, "incident_links", "incidents", Str(incident, "id"))
	if err != nil {
		return "", false, err
	}
	cohort := []Object{}
	for _, link := range links {
		if Str(link, "state") != "active" || Str(link, "link_kind") != "alert" || Str(link, "incident_id") != Str(incident, "id") {
			continue
		}
		_, target, err := t.linkReadAuthority(ctx, m, link)
		if err != nil {
			return "", false, err
		}
		cohort = append(cohort, Object{"link_id": Str(link, "id"), "link_version": Num(link, "version"), "target_id": Str(target, "id"), "target_version": Num(target, "version")})
	}
	grouped := len(cohort) > 0
	if grouped && Str(incident, "alert_id") != "" {
		primary, err := t.Get(ctx, "alerts", Str(incident, "alert_id"))
		if err != nil || !visible(m, primary) {
			return "", false, ErrNotFound
		}
		cohort = append(cohort, Object{"primary_id": Str(primary, "id"), "primary_version": Num(primary, "version")})
	}
	return HashToken(string(Marshal(Object{"incident_id": Str(incident, "id"), "cohort": cohort}))), grouped, nil
}
func (t *Tx) groupEvidenceAudience(ctx context.Context, incident Object) (string, error) {
	links, err := t.retainedRows(ctx, "incident_links", "incidents", Str(incident, "id"))
	if err != nil {
		return "", err
	}
	for _, link := range links {
		if Str(link, "state") == "active" && Str(link, "link_kind") == "alert" && Str(link, "incident_id") == Str(incident, "id") && Str(link, "audience") == "restricted" {
			return "restricted", nil
		}
	}
	return "operational", nil
}
func (s *Server) incidentLinkReview(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		incident, err := t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil || !visible(m, incident) {
			return ErrNotFound
		}
		hash, grouped, err := t.groupReview(r.Context(), incident, m)
		if err != nil {
			return err
		}
		out = Object{"incident_id": Str(incident, "id"), "incident_version": Num(incident, "version"), "group_review_hash": hash, "grouped": grouped, "as_of": Stamp(t.now)}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
func (s *Server) relatedIncidentLinks(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	kind := "incidents"
	if strings.Contains(r.URL.Path, "/problems/") {
		kind = "problems"
	}
	cursor := r.URL.Query().Get("cursor")
	limit := 25
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "Invalid link page limit.")
			return
		}
		limit = n
	}
	if cursor != "" && !validID.MatchString(cursor) {
		problem(w, 400, "invalid_request", "Invalid link cursor.")
		return
	}
	page := Page{Items: []Object{}}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		parent, err := t.Get(r.Context(), kind, r.PathValue("id"))
		if err != nil || !visible(m, parent) {
			return ErrNotFound
		}
		links, err := t.retainedRows(r.Context(), "incident_links", kind, Str(parent, "id"))
		if err != nil {
			return err
		}
		authorized := []Object{}
		for _, link := range links {
			source, target, err := t.linkReadAuthority(r.Context(), m, link)
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			row := Clone(link)
			row["source"] = Object{"id": Str(source, "id"), "summary": Str(source, "summary"), "state": Str(source, "state"), "version": Num(source, "version")}
			if len(target) > 0 {
				row["target"] = Object{"id": Str(target, "id"), "summary": Str(target, "summary"), "state": Str(target, "state"), "version": Num(target, "version")}
			}
			authorized = append(authorized, row)
		}
		if cursor != "" {
			found := false
			for _, row := range authorized {
				if Str(row, "id") == cursor {
					found = true
				}
			}
			if !found {
				return ErrNotFound
			}
		}
		for _, row := range authorized {
			if Str(row, "id") <= cursor {
				continue
			}
			if len(page.Items) == limit {
				page.NextCursor = Str(page.Items[len(page.Items)-1], "id")
				break
			}
			page.Items = append(page.Items, row)
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, page)
}
