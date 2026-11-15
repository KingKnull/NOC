package platform

import (
	"context"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const dashboardWidgetLimit = 12

var dashboardWidgetID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
var dashboardCountSources = []string{"assets", "services", "connectors", "alerts", "incidents", "handovers", "runbooks", "problems"}

type DashboardWidget struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"`
	CapabilityVersion int    `json:"capability_version"`
	Source            string `json:"source"`
	Title             string `json:"title"`
	Width             int    `json:"width"`
}
type DashboardLayout struct {
	RefreshSeconds int               `json:"refresh_seconds"`
	Widgets        []DashboardWidget `json:"widgets"`
}

func dashboardSourceOK(kind, source string) bool {
	if kind == "record_count" {
		for _, name := range dashboardCountSources {
			if name == source {
				return true
			}
		}
	}
	if kind == "attention_list" {
		for _, query := range commandSources() {
			if query.key == source {
				return true
			}
		}
	}
	return false
}
func (d DashboardLayout) validate() error {
	if (d.RefreshSeconds != 30 && d.RefreshSeconds != 60 && d.RefreshSeconds != 120) || len(d.Widgets) < 1 || len(d.Widgets) > dashboardWidgetLimit {
		return errSharedViewInput
	}
	seen := map[string]bool{}
	for _, w := range d.Widgets {
		if !dashboardWidgetID.MatchString(w.ID) || seen[w.ID] || w.CapabilityVersion != 1 || !dashboardSourceOK(w.Kind, w.Source) || (w.Width != 1 && w.Width != 2) || strings.TrimSpace(w.Title) != w.Title || w.Title == "" || utf8.RuneCountInString(w.Title) > 80 || !utf8.ValidString(w.Title) || strings.IndexFunc(w.Title, unicode.IsControl) >= 0 {
			return errSharedViewInput
		}
		seen[w.ID] = true
	}
	return nil
}
func sharedViewMatchesRoute(r *http.Request, row Object) bool {
	d, err := sharedViewDefinition(row)
	return err == nil && (d.SchemaVersion == 2) == (r.PathValue("dashboard_definition") == "true")
}
func (s *Server) dashboards(w http.ResponseWriter, r *http.Request) {
	r.SetPathValue("dashboard_definition", "true")
	if r.PathValue("action") == "history" {
		s.sharedViewHistory(w, r)
		return
	}
	s.sharedViews(w, r)
}
func dashboardCapabilities() Object {
	attention := []string{}
	for _, source := range commandSources() {
		if len(attention) == 0 || attention[len(attention)-1] != source.key {
			attention = append(attention, source.key)
		}
	}
	return Object{"schema_version": 1, "definition_version": 2, "max_widgets": dashboardWidgetLimit, "max_items": commandItemLimit, "refresh_seconds": []int{30, 60, 120}, "capabilities": []Object{
		{"kind": "record_count", "version": 1, "label": "Record count", "sources": dashboardCountSources, "note": "Full permitted inventory count; registration does not prove monitoring coverage or health."},
		{"kind": "attention_list", "version": 1, "label": "Attention list", "sources": attention, "note": "Server-ranked current records, at most eight metadata entries. No service availability or delivery inference."},
	}}
}
func (s *Server) dashboardWidgetCapabilities(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		sharedViewProblem(w, errSharedViewInput)
		return
	}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error { _, err := t.sharedViewMembership(r.Context(), p, true); return err })
	if err != nil {
		sharedViewProblem(w, err)
		return
	}
	respond(w, 200, dashboardCapabilities())
}

func (t *Tx) dashboardWidgetData(ctx context.Context, w DashboardWidget, m Membership) (Object, error) {
	result := Object{"id": w.ID, "kind": w.Kind, "capability_version": 1, "source": w.Source, "as_of": Stamp(t.now), "status": "available"}
	if w.Kind == "record_count" {
		total, err := t.Count(ctx, w.Source, m.Sites)
		if err != nil {
			return nil, err
		}
		result["total"], result["note"] = total, "All permitted records; registration does not establish coverage or health."
		return result, nil
	}
	items := []Object{}
	total := 0
	for _, source := range commandSources() {
		if source.key != w.Source {
			continue
		}
		rows, count, err := t.commandSource(ctx, source, m)
		if err != nil {
			return nil, err
		}
		items = append(items, rows...)
		total += count
	}
	sort.Slice(items, func(i, j int) bool { return commandBefore(items[i], items[j], w.Source) })
	if len(items) > commandItemLimit {
		items = items[:commandItemLimit]
	}
	result["total"], result["items"], result["limit"], result["more_available"] = total, items, commandItemLimit, total > len(items)
	result["note"] = "Current permitted records; recorded context is not verified service impact, delivery or recovery. Recent changes cover the last 15 minutes."
	return result, nil
}

func (s *Server) dashboardData(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		sharedViewProblem(w, errSharedViewInput)
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the dashboard revision to read.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(ctx, p, false)
		if err != nil {
			return err
		}
		row, err := t.sharedViewGet(ctx, r.PathValue("id"))
		if err != nil {
			return err
		}
		d, err := sharedViewDefinition(row)
		if err != nil || d.SchemaVersion != 2 || Str(row, "state") != "active" || !sharedViewVisible(current, row) {
			return ErrNotFound
		}
		if Num(row, "version") != expected {
			return ErrConflict
		}
		// Site sharing restricts queries even for a whole-workspace reader.
		if site := Str(row, "site"); site != "" {
			current.Sites = []string{site}
		}
		widgets := []Object{}
		for _, widget := range d.Dashboard.Widgets {
			data, err := t.dashboardWidgetData(ctx, widget, current)
			if err != nil {
				return err
			}
			widgets = append(widgets, data)
		}
		out = Object{"id": Str(row, "id"), "version": Num(row, "version"), "workspace_id": t.WS, "site_scope": current.Sites, "as_of": Stamp(t.now), "widgets": widgets}
		return nil
	})
	if err != nil {
		sharedViewProblem(w, err)
		return
	}
	respond(w, 200, out)
}
