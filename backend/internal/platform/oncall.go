package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	calendar "noc.local/platform/internal/oncall"
	"regexp"
	"strconv"
	"time"
)

var localRouteRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./-]{0,255}$`)

func (t *Tx) PagingMember(ctx context.Context, id, site string) (Object, error) {
	if err := t.RequireActive(ctx); err != nil {
		return nil, err
	}
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	var name, role string
	var sites []string
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT u.name,m.role,m.sites FROM users u JOIN memberships m ON m.user_id=u.id JOIN workspaces w ON w.id=m.workspace_id WHERE u.id=$1 AND m.workspace_id=$2 AND u.active AND m.active AND w.state='active'", id, t.WS).Scan(&name, &role, &raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &sites); err != nil {
			return nil, err
		}
	} else {
		if t.identity == nil {
			return nil, ErrNotFound
		}
		t.identity.mu.Lock()
		defer t.identity.mu.Unlock()
		user := t.identity.Users[id]
		if !user.Active {
			return nil, ErrNotFound
		}
		name = user.Name
		for _, m := range t.identity.Memberships[id] {
			if m.ID == t.WS && m.State == "active" {
				role = m.Role
				sites = m.Sites
				break
			}
		}
	}
	if !allowed(Membership{Role: role}, "write") || !visible(Membership{Sites: sites}, Object{"site": site}) {
		return nil, ErrNotFound
	}
	return Object{"id": id, "name": name, "role": role}, nil
}
func (s *Server) oncallMembers(w http.ResponseWriter, r *http.Request) {
	permission := "configure"
	if r.Pattern == "GET /api/v1/workspaces/{ws}/catalog-members" {
		permission = "engineer"
	}
	_, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	site := r.URL.Query().Get("site")
	if !visible(m, Object{"site": site}) {
		problem(w, 403, "scope_denied", "Select a site within your operational scope.")
		return
	}
	items := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		ids := []string{}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT user_id FROM memberships WHERE workspace_id=$1 AND active ORDER BY user_id LIMIT 1000", m.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		} else {
			t.identity.mu.Lock()
			for id := range t.identity.Memberships {
				ids = append(ids, id)
			}
			t.identity.mu.Unlock()
		}
		for _, id := range ids {
			member, err := t.PagingMember(r.Context(), id, site)
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			items = append(items, member)
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Object{"items": items, "limit": 1000})
}
func operationalInterval(o Object) (time.Time, time.Time, error) {
	start, e1 := time.Parse(time.RFC3339, Str(o, "starts_at"))
	end, e2 := time.Parse(time.RFC3339, Str(o, "ends_at"))
	if e1 != nil || e2 != nil || !end.After(start) {
		return start, end, fmt.Errorf("invalid effective interval")
	}
	return start, end, nil
}
func effective(o Object, now time.Time) bool {
	if o["calendar"] != nil || Str(o, "active_from") != "" || Str(o, "active_until") != "" {
		_, ok := dutyOccurrence(o, now)
		return ok
	}
	start, end, err := operationalInterval(o)
	return err == nil && Str(o, "state") == "approved" && !now.Before(start) && now.Before(end)
}
func (s *Server) createCoordination(ctx context.Context, t *Tx, p Principal, m Membership, kind string, body Object) (Object, error) {
	fields := []string{"name", "site", "starts_at", "ends_at", "reason"}
	if kind == "oncall_schedules" {
		fields = append(fields, "primary_id", "secondary_id", "recurrence_json", "calendar_preview_sha256", "replaces_id", "replaces_version", "cutover_at")
	} else {
		fields = append(fields, "primary_route", "fallback_route", "ack_timeout_seconds")
	}
	o, err := cleanFields(body, fields...)
	if err != nil {
		return nil, err
	}
	if err = required(o, "name", "reason"); err != nil {
		return nil, err
	}
	if _, supplied := o["recurrence_json"]; supplied {
		if _, exists := o["starts_at"]; exists {
			return nil, fmt.Errorf("invalid recurrence; omit absolute start/end fields")
		}
		if _, exists := o["ends_at"]; exists {
			return nil, fmt.Errorf("invalid recurrence; omit absolute start/end fields")
		}
		rule, err := calendar.Parse(Str(o, "recurrence_json"))
		if err != nil {
			return nil, err
		}
		compiled, err := calendar.Compile(rule)
		if err != nil {
			return nil, err
		}
		if err = validateCalendarPeriod(compiled, t.now); err != nil {
			return nil, err
		}
		if Str(o, "calendar_preview_sha256") != compiled.SHA256 {
			return nil, fmt.Errorf("invalid calendar preview fingerprint; preview the current rule before submitting")
		}
		delete(o, "recurrence_json")
		delete(o, "calendar_preview_sha256")
		o["calendar"] = compiled
		o["starts_at"] = compiled.Occurrences[0].StartsAt
		o["ends_at"] = compiled.Occurrences[len(compiled.Occurrences)-1].EndsAt
	} else if _, supplied := o["calendar_preview_sha256"]; supplied {
		return nil, fmt.Errorf("invalid preview fingerprint without recurrence")
	}
	if err = required(o, "starts_at", "ends_at"); err != nil {
		return nil, err
	}
	start, end, err := operationalInterval(o)
	if err != nil || !end.After(t.now) || end.After(t.now.Add(366*24*time.Hour)) || end.Sub(start) > 366*24*time.Hour {
		return nil, fmt.Errorf("invalid coordination interval; use a current/future period of at most one year")
	}
	o["starts_at"] = Stamp(start)
	o["ends_at"] = Stamp(end)
	if kind == "oncall_schedules" {
		if Str(o, "primary_id") == Str(o, "secondary_id") {
			return nil, fmt.Errorf("invalid on-call coverage; primary and secondary must differ")
		}
		for _, tier := range []string{"primary", "secondary"} {
			member, err := t.PagingMember(ctx, Str(o, tier+"_id"), Str(o, "site"))
			if err != nil {
				return nil, err
			}
			o[tier+"_name"] = Str(member, "name")
		}
	} else {
		if required(o, "primary_route", "fallback_route", "ack_timeout_seconds") != nil {
			return nil, fmt.Errorf("route destinations and acknowledgement timeout are required")
		}
		seconds, err := strconv.Atoi(Str(o, "ack_timeout_seconds"))
		if err != nil || seconds < 30 || seconds > 3600 {
			return nil, fmt.Errorf("invalid acknowledgement timeout; use 30–3600 seconds")
		}
		o["ack_timeout_seconds"] = seconds
		for _, key := range []string{"primary_route", "fallback_route"} {
			if !localRouteRef.MatchString(Str(o, key)) {
				return nil, fmt.Errorf("invalid local route reference; use a gateway-owned name")
			}
		}
	}
	if !visible(m, o) {
		return nil, ErrNotFound
	}
	o["state"] = "requested"
	o["requester_id"] = p.ID
	o["requester"] = p.Name
	o = NewObject(t.now, o)
	if kind == "oncall_schedules" {
		if err := t.prepareDutyReplacement(ctx, m, o); err != nil {
			return nil, err
		}
	}
	return o, nil
}
func (t *Tx) approveCoordination(ctx context.Context, kind string, o Object) error {
	return t.approveCoordinationExcept(ctx, kind, o, "")
}
func (t *Tx) approveCoordinationExcept(ctx context.Context, kind string, o Object, except string) error {
	start, end, err := operationalInterval(o)
	if err != nil || !end.After(t.now) || end.After(t.now.Add(366*24*time.Hour)) || end.Sub(start) > 366*24*time.Hour {
		return ErrConflict
	}
	windows, err := coordinationWindows(o)
	if err != nil {
		return ErrConflict
	}
	if len(windows) == 0 || !windows[len(windows)-1].end.After(t.now) {
		return ErrConflict
	}
	if o["calendar"] != nil {
		compiled, err := calendar.Read(Marshal(o["calendar"]))
		if err != nil {
			return ErrConflict
		}
		fresh, err := calendar.Compile(compiled.Rule)
		if err != nil || fresh.SHA256 != compiled.SHA256 {
			return ErrConflict
		}
	}
	rows, err := t.All(ctx, kind)
	if err != nil {
		return err
	}
	for _, other := range rows {
		if Str(other, "id") == Str(o, "id") || Str(other, "id") == except || Str(other, "state") != "approved" || Str(other, "site") != Str(o, "site") {
			continue
		}
		a, b, err := operationalInterval(other)
		if err == nil && start.Before(b) && a.Before(end) {
			otherWindows, err := coordinationWindows(other)
			if err != nil || windowsOverlap(windows, otherWindows) {
				return ErrConflict
			}
		}
	}
	if kind == "oncall_schedules" {
		for _, key := range []string{"primary_id", "secondary_id"} {
			if _, err = t.PagingMember(ctx, Str(o, key), Str(o, "site")); err != nil {
				return err
			}
		}
	}
	return nil
}
func (t *Tx) routeAndSchedule(ctx context.Context, site string) (Object, Object, error) {
	selected := []Object{}
	for _, table := range []string{"notification_routes", "oncall_schedules"} {
		var exact, global Object
		exactCount, globalCount := 0, 0
		if err := t.pagingWalk(ctx, table, " AND "+pagingSQLString("r.data", "site")+" IN ('',$2)", []any{site}, func(row Object) (bool, error) {
			if !effective(row, t.now) {
				return false, nil
			}
			if Str(row, "site") == site && site != "" {
				exact = row
				exactCount++
			} else if Str(row, "site") == "" {
				global = row
				globalCount++
			}
			return false, nil
		}); err != nil {
			return nil, nil, err
		}
		if exactCount > 1 || (exactCount == 0 && globalCount > 1) {
			return nil, nil, ErrConflict
		}
		if exactCount == 1 {
			selected = append(selected, exact)
		} else if globalCount == 1 {
			selected = append(selected, global)
		} else {
			return nil, nil, ErrNotFound
		}
	}
	return selected[0], selected[1], nil
}
func (t *Tx) configureNotice(ctx context.Context, notice Object) error {
	if Str(notice, "delivery_id") != "" && !reviewedDeliveryValid(notice) {
		notice["routing_status"] = "reviewed_delivery_invalid"
		notice["last_error"] = "The approved delivery review changed; withdraw and review current coverage."
		return nil
	}
	if Num(notice, "attempts") > 0 || Str(notice, "delivery_id") != "" {
		// Keep the attempted destination stable, while revocation/expiry stops new sends.
		for _, binding := range []struct{ table, id, version string }{
			{"notification_routes", "route_id", "route_version"},
			{"oncall_schedules", "schedule_id", "schedule_version"},
		} {
			policy, err := t.Get(ctx, binding.table, Str(notice, binding.id))
			if err != nil && err != ErrNotFound {
				return err
			}
			versionMatches := err == nil && Num(policy, "version") == Num(notice, binding.version)
			if err == nil && binding.table == "oncall_schedules" {
				versionMatches = dutyIntentBindingMatches(policy, notice)
			}
			if err == ErrNotFound || !effective(policy, t.now) || !versionMatches {
				notice["routing_status"] = "attempted_policy_unavailable"
				notice["last_error"] = "Attempted route/shift expired, changed or was cancelled; the original destination is not silently replaced."
				return nil
			}
			if binding.table == "oncall_schedules" {
				occurrence, ok := dutyOccurrence(policy, t.now)
				start, end := Str(notice, "schedule_occurrence_start"), Str(notice, "schedule_occurrence_end")
				// Legacy absolute-shift intents keep their existing binding. A
				// recurring intent must always identify the exact occurrence.
				if !ok || ((start != "" || end != "" || policy["calendar"] != nil) && (start != occurrence.StartsAt || end != occurrence.EndsAt)) {
					notice["routing_status"] = "attempted_policy_unavailable"
					notice["last_error"] = "The attempted duty occurrence ended; review the original delivery before creating a replacement intent."
					return nil
				}
			}
		}
		notice["routing_status"] = "configured"
		return nil
	}
	route, schedule, err := t.routeAndSchedule(ctx, Str(notice, "site"))
	if err == ErrNotFound || err == ErrConflict {
		notice["routing_status"] = "coverage_gap"
		notice["last_error"] = "Approved route and unambiguous on-call coverage are required."
		return nil
	}
	if err != nil {
		return err
	}
	tier := "primary"
	if !dutyBindingValid(schedule) {
		notice["routing_status"] = "coverage_gap"
		notice["last_error"] = "The approved duty definition has invalid routing evidence; review the schedule."
		return nil
	}
	if Num(notice, "stage") > 0 {
		tier = "secondary"
	}
	member, err := t.PagingMember(ctx, Str(schedule, tier+"_id"), Str(notice, "site"))
	if err == ErrNotFound {
		notice["routing_status"] = "recipient_unavailable"
		notice["last_error"] = "On-call recipient is inactive or outside the current site scope."
		return nil
	}
	if err != nil {
		return err
	}
	notice["routing_status"] = "configured"
	notice["route_id"] = Str(route, "id")
	notice["route_version"] = Num(route, "version")
	notice["schedule_id"] = Str(schedule, "id")
	notice["schedule_version"] = Num(schedule, "version")
	notice["schedule_binding_version"] = dutyBindingVersion(schedule)
	notice["schedule_definition_sha256"] = dutyDefinitionHash(schedule)
	occurrence, ok := dutyOccurrence(schedule, t.now)
	if !ok {
		return ErrConflict
	}
	notice["schedule_occurrence_start"] = occurrence.StartsAt
	notice["schedule_occurrence_end"] = occurrence.EndsAt
	notice["schedule_local_date"] = occurrence.LocalDate
	notice["recipient_id"] = Str(member, "id")
	notice["recipient_name"] = Str(member, "name")
	notice["primary_route"] = Str(route, "primary_route")
	notice["fallback_route"] = Str(route, "fallback_route")
	notice["last_error"] = ""
	if Num(notice, "stage") == 0 {
		created, _ := time.Parse(time.RFC3339Nano, Str(notice, "created_at"))
		deadline := created.Add(time.Duration(Num(route, "ack_timeout_seconds")) * time.Second)
		original, err := time.Parse(time.RFC3339Nano, Str(notice, "ack_deadline_at"))
		if err != nil || deadline.Before(original) {
			notice["ack_deadline_at"] = Stamp(deadline)
		}
		fixed, _ := time.Parse(time.RFC3339Nano, Str(notice, "ack_deadline_at"))
		fallback := fixed.Add(time.Duration(Num(route, "ack_timeout_seconds")) * time.Second)
		previous, err := time.Parse(time.RFC3339Nano, Str(notice, "fallback_due_at"))
		if err != nil || fallback.Before(previous) {
			notice["fallback_due_at"] = Stamp(fallback)
		}
	}
	return nil
}
