package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	calendar "noc.local/platform/internal/oncall"
)

type dutyWindow struct {
	start, end time.Time
	localDate  string
}

var errCalendarLimit = errors.New("on-call calendar exceeds synchronous occurrence budget")
var errCalendarPeriod = errors.New("invalid recurrence horizon; current/future coverage must end within one year")

func validateCalendarPeriod(compiled calendar.Calendar, now time.Time) error {
	start, _ := time.Parse(time.RFC3339, compiled.Occurrences[0].StartsAt)
	end, _ := time.Parse(time.RFC3339, compiled.Occurrences[len(compiled.Occurrences)-1].EndsAt)
	if !end.After(now) || end.After(now.Add(366*24*time.Hour)) || end.Sub(start) > 366*24*time.Hour {
		return errCalendarPeriod
	}
	return nil
}

func baseCoordinationWindows(o Object) ([]dutyWindow, error) {
	start, end, err := operationalInterval(o)
	if err != nil {
		return nil, err
	}
	if o["calendar"] == nil {
		return []dutyWindow{{start: start, end: end}}, nil
	}
	compiled, err := calendar.Read(Marshal(o["calendar"]))
	if err != nil {
		return nil, err
	}
	out := make([]dutyWindow, 0, len(compiled.Occurrences))
	for _, occurrence := range compiled.Occurrences {
		a, _ := time.Parse(time.RFC3339, occurrence.StartsAt)
		b, _ := time.Parse(time.RFC3339, occurrence.EndsAt)
		out = append(out, dutyWindow{a, b, occurrence.LocalDate})
	}
	if !start.Equal(out[0].start) || !end.Equal(out[len(out)-1].end) {
		return nil, fmt.Errorf("invalid calendar envelope")
	}
	return out, nil
}

func dutyActivationBounds(o Object) (time.Time, time.Time, error) {
	var from, until time.Time
	var err error
	if Str(o, "active_from") != "" {
		from, err = time.Parse(time.RFC3339, Str(o, "active_from"))
		if err != nil {
			return from, until, ErrConflict
		}
	}
	if Str(o, "active_until") != "" {
		until, err = time.Parse(time.RFC3339, Str(o, "active_until"))
		if err != nil {
			return from, until, ErrConflict
		}
	}
	if !from.IsZero() && !until.IsZero() && until.Before(from) {
		return from, until, ErrConflict
	}
	return from, until, nil
}

func clipDuty(windows []dutyWindow, from, until time.Time) []dutyWindow {
	out := []dutyWindow{}
	for _, window := range windows {
		if !from.IsZero() && window.start.Before(from) {
			window.start = from
		}
		if !until.IsZero() && window.end.After(until) {
			window.end = until
		}
		if window.end.After(window.start) {
			out = append(out, window)
		}
	}
	return out
}

func coordinationWindows(o Object) ([]dutyWindow, error) {
	windows, err := baseCoordinationWindows(o)
	if err != nil {
		return nil, err
	}
	from, until, err := dutyActivationBounds(o)
	if err != nil {
		return nil, err
	}
	return clipDuty(windows, from, until), nil
}

func windowsOverlap(a, b []dutyWindow) bool {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i].start.Before(b[j].end) && b[j].start.Before(a[i].end) {
			return true
		}
		if !a[i].end.After(b[j].start) {
			i++
		} else {
			j++
		}
	}
	return false
}

func dutyOccurrence(o Object, now time.Time) (calendar.Occurrence, bool) {
	if Str(o, "state") != "approved" {
		return calendar.Occurrence{}, false
	}
	from, until, err := dutyActivationBounds(o)
	if err != nil || (!from.IsZero() && now.Before(from)) || (!until.IsZero() && !now.Before(until)) {
		return calendar.Occurrence{}, false
	}
	// Bind original occurrence instants. A planned cutover gates effective
	// duty separately, so scheduling it does not rewrite in-flight identity.
	windows, err := baseCoordinationWindows(o)
	if err != nil {
		return calendar.Occurrence{}, false
	}
	for _, window := range windows {
		if !now.Before(window.start) && now.Before(window.end) {
			return calendar.Occurrence{LocalDate: window.localDate, StartsAt: Stamp(window.start), EndsAt: Stamp(window.end)}, true
		}
	}
	return calendar.Occurrence{}, false
}

func (s *Server) previewOncallCalendar(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "configure")
	if !ok {
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	body, err := cleanFields(body, "recurrence_json", "site")
	if err == nil {
		err = required(body, "recurrence_json")
	}
	if err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if !visible(m, body) {
		problem(w, 403, "scope_denied", "Select a site within your operational scope.")
		return
	}
	rule, err := calendar.Parse(Str(body, "recurrence_json"))
	if err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	compiled, err := calendar.Compile(rule)
	if err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		return validateCalendarPeriod(compiled, t.now)
	})
	if err != nil {
		if errors.Is(err, errCalendarPeriod) {
			problem(w, 400, "invalid_request", err.Error())
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, compiled)
}

// The calendar query is an atomic projection of approved duty under current
// membership, not historical availability or a prediction of future identity.
func (s *Server) oncallCalendar(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	query := r.URL.Query()
	for key, values := range query {
		if (key != "from" && key != "to" && key != "site") || len(values) != 1 {
			problem(w, 400, "invalid_request", "Use one from, to and optional site parameter.")
			return
		}
	}
	from, e1 := time.Parse(time.RFC3339, query.Get("from"))
	to, e2 := time.Parse(time.RFC3339, query.Get("to"))
	site := query.Get("site")
	if e1 != nil || e2 != nil || !to.After(from) || to.Sub(from) > 32*24*time.Hour || len(site) > 256 {
		problem(w, 400, "invalid_request", "Use timezone timestamps for a coverage window of at most 32 days.")
		return
	}
	if !visible(m, Object{"site": site}) {
		problem(w, 403, "scope_denied", "Select a site within your operational scope.")
		return
	}
	from, to = from.UTC(), to.UTC()
	var result Object
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		rows, err := t.All(ctx, "oncall_schedules")
		if err != nil {
			return err
		}
		result, err = t.projectOncallCalendar(ctx, rows, site, from, to)
		return err
	})
	if errors.Is(err, errCalendarLimit) {
		problem(w, 413, "calendar_budget", "Narrow the calendar window; no partial coverage is returned.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

type calendarEvent struct {
	index    int
	entering bool
}

func (t *Tx) projectOncallCalendar(ctx context.Context, rows []Object, site string, from, to time.Time) (Object, error) {
	from, to = from.UTC(), to.UTC()
	items := []Object{}
	events := map[time.Time][]calendarEvent{from: {}, to: {}}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if Str(row, "state") != "approved" || (Str(row, "site") != "" && Str(row, "site") != site) {
			continue
		}
		windows, err := coordinationWindows(row)
		if err != nil {
			return nil, ErrConflict
		}
		for _, window := range windows {
			if !window.start.Before(to) || !from.Before(window.end) {
				continue
			}
			start, end := window.start, window.end
			if start.Before(from) {
				start = from
			}
			if end.After(to) {
				end = to
			}
			if len(items) >= 2048 {
				return nil, errCalendarLimit
			}
			index := len(items)
			item := Object{"schedule_id": Str(row, "id"), "schedule_version": Num(row, "version"), "name": Str(row, "name"), "site": Str(row, "site"), "primary_id": Str(row, "primary_id"), "secondary_id": Str(row, "secondary_id"), "primary_name": Str(row, "primary_name"), "secondary_name": Str(row, "secondary_name"), "local_date": window.localDate, "occurrence_start": Stamp(window.start), "occurrence_end": Stamp(window.end)}
			items = append(items, item)
			events[start] = append(events[start], calendarEvent{index, true})
			events[end] = append(events[end], calendarEvent{index, false})
		}
	}
	points := make([]time.Time, 0, len(events))
	for instant := range events {
		points = append(points, instant)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Before(points[j]) })
	active := map[int]bool{}
	eligible := map[string]bool{}
	names := map[string]string{}
	checked := map[string]bool{}
	segments := []Object{}
	for i := 0; i < len(points)-1; i++ {
		at := points[i]
		for _, event := range events[at] {
			if event.entering {
				active[event.index] = true
			} else {
				delete(active, event.index)
			}
		}
		exact, global := []int{}, []int{}
		for index := range active {
			if site != "" && Str(items[index], "site") == site {
				exact = append(exact, index)
			} else {
				global = append(global, index)
			}
		}
		selected := global
		if len(exact) > 0 {
			selected = exact
		}
		segment := Object{"starts_at": Stamp(at), "ends_at": Stamp(points[i+1]), "status": "coverage_gap"}
		if len(selected) > 1 {
			segment["status"] = "ambiguous_coverage"
		} else if len(selected) == 1 {
			item := items[selected[0]]
			for key, value := range item {
				segment[key] = value
			}
			segment["status"] = "covered"
			for _, tier := range []string{"primary", "secondary"} {
				id := Str(item, tier+"_id")
				if !checked[id] {
					member, err := t.PagingMember(ctx, id, site)
					if err != nil && err != ErrNotFound {
						return nil, err
					}
					eligible[id] = err == nil
					checked[id] = true
					if err == nil {
						names[id] = Str(member, "name")
					}
				}
				if eligible[id] {
					segment[tier+"_name"] = names[id]
				}
				if !eligible[id] {
					segment["status"] = "recipient_unavailable"
				}
			}
		}
		if len(segments) > 0 {
			last := segments[len(segments)-1]
			if Str(last, "status") == Str(segment, "status") && Str(last, "schedule_id") == Str(segment, "schedule_id") && Str(last, "occurrence_start") == Str(segment, "occurrence_start") {
				last["ends_at"] = segment["ends_at"]
				continue
			}
		}
		segments = append(segments, segment)
	}
	return Object{"workspace_id": t.WS, "site": site, "from": Stamp(from), "to": Stamp(to), "as_of": Stamp(t.now), "segments": segments, "occurrences": len(items), "limit": 2048, "basis": "approved_duty_with_current_responder_authority", "paging_routes_evaluated": false}, nil
}
