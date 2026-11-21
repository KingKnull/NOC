package platform

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"noc.local/platform/internal/logintel"
	"strconv"
	"strings"
	"time"
)

func (s *Server) registerLogRoutes() {
	s.registerAnomalyRoutes()
	register := func(pattern string, handler http.HandlerFunc) { s.mux.HandleFunc(pattern, s.logHandler(handler)) }
	register("POST /api/v1/logs/ingest", s.ingestLogs)
	register("POST /api/v1/logs/ingest/batch", s.ingestLogs)
	register("GET /api/v1/logs/receipts/{id}", s.collectorLogReceipt)
	register("GET /api/v1/workspaces/{ws}/logs/search", s.searchLogs)
	register("GET /api/v1/workspaces/{ws}/logs/tail", s.tailLogs)
	register("GET /api/v1/workspaces/{ws}/logs/patterns", s.logPatterns)
	register("GET /api/v1/workspaces/{ws}/logs/export", s.searchLogs)
	register("GET /api/v1/workspaces/{ws}/logs/events/{id}", s.logEventDetail)
	register("GET /api/v1/workspaces/{ws}/logs/events/{id}/relations", s.logEventRelations)
	register("GET /api/v1/workspaces/{ws}/logs/events/{id}/original", s.logOriginal)
	register("GET /api/v1/workspaces/{ws}/logs/health", s.logHealth)
	register("GET /api/v1/workspaces/{ws}/logs/analytics/{section}", s.logAnalytics)
	register("GET /api/v1/workspaces/{ws}/logs/catalogue", s.logCatalogue)
	register("GET /api/v1/workspaces/{ws}/logs/{section}", s.logList)
	register("GET /api/v1/workspaces/{ws}/logs/{section}/{id}", s.logRecordDetail)
	register("GET /api/v1/workspaces/{ws}/logs/{section}/{id}/history", s.logHistory)
	register("POST /api/v1/workspaces/{ws}/logs/{section}", s.logConfigure)
	register("PUT /api/v1/workspaces/{ws}/logs/{section}/{id}", s.logConfigure)
	register("DELETE /api/v1/workspaces/{ws}/logs/{section}/{id}", s.logConfigure)
	register("POST /api/v1/workspaces/{ws}/logs/{section}/{id}/{action}", s.logAction)
	register("POST /api/v1/workspaces/{ws}/logs/evidence", s.preserveLogEvidence)
	register("GET /api/v1/workspaces/{ws}/logs/evidence/{id}/download", s.downloadLogEvidence)
	register("GET /api/v1/workspaces/{ws}/logs/investigations/{id}", s.logInvestigation)
	register("POST /api/v1/workspaces/{ws}/logs/investigations/{id}/link", s.linkLogIncident)
}
func logKind(section string) string {
	switch section {
	case "sources":
		return "source"
	case "rules":
		return "rule"
	case "saved-searches":
		return "saved_search"
	case "receipts":
		return "receipt"
	case "detections":
		return "detection"
	case "evidence":
		return "evidence"
	case "search-history":
		return "search_history"
	case "retention":
		return "retention"
	case "exports":
		return "export"
	}
	return ""
}
func (s *Server) logScope(w http.ResponseWriter, r *http.Request, action string) (Principal, Membership, bool) {
	p, m, ok := s.scope(w, r, action)
	if !ok {
		return p, m, false
	}
	if s.Logs == nil {
		problem(w, 503, "logs_unconfigured", "Configure the local log store and protected spool first.")
		return p, m, false
	}
	return p, m, true
}

// Slow store reads must retain the originating session, even when the same user
// has another valid session. Membership alone does not preserve authentication.
func (s *Server) logSessionCurrent(ctx context.Context, r *http.Request, p Principal) error {
	cookie, err := r.Cookie("noc_session")
	if err != nil {
		return ErrNotFound
	}
	current, err := s.Auth.Principal(ctx, cookie.Value)
	if err != nil {
		return err
	}
	if current.ID != p.ID {
		return ErrNotFound
	}
	return nil
}
func (s *Server) logCurrent(ctx context.Context, r *http.Request, p Principal, old Membership) (Membership, error) {
	if err := s.logSessionCurrent(ctx, r, p); err != nil {
		return Membership{}, err
	}
	var current Membership
	err := s.Store.With(ctx, old.ID, func(t *Tx) error { var err error; current, err = t.sharedViewMembership(ctx, p, true); return err })
	if err != nil {
		return current, err
	}
	if current.ID != old.ID || current.Role != old.Role || current.State != old.State || HashToken(string(Marshal(current.Sites))) != HashToken(string(Marshal(old.Sites))) {
		return current, ErrConflict
	}
	return current, nil
}
func logBackendFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, logintel.ErrInvalidQuery):
		problem(w, 400, "invalid_query", err.Error())
	case errors.Is(err, logintel.ErrEventNotFound):
		problem(w, 404, "event_unavailable", "The event is unavailable or outside your current scope.")
	default:
		problem(w, 503, "log_query_unavailable", "The log store could not provide complete results within the query budget.")
	}
}
func logSearchParameters(r *http.Request, m Membership) (logintel.SearchRequest, error) {
	q := r.URL.Query()
	allowed := map[string]bool{"q": true, "from": true, "to": true, "as_of": true, "limit": true, "cursor": true, "case_sensitive": true, "ascending": true, "format": true, "saved_search_id": true}
	for key, values := range q {
		if !allowed[key] || len(values) != 1 {
			return logintel.SearchRequest{}, fmt.Errorf("unknown or repeated search parameter")
		}
	}
	if len(q.Get("q")) > 4096 || len(q.Get("cursor")) > 4096 {
		return logintel.SearchRequest{}, fmt.Errorf("query or cursor too long")
	}
	if _, err := logintel.ParseQuery(q.Get("q")); err != nil {
		return logintel.SearchRequest{}, err
	}
	to := time.Now().UTC()
	from := to.Add(-time.Hour)
	var err error
	if q.Get("from") != "" {
		from, err = time.Parse(time.RFC3339Nano, q.Get("from"))
		if err != nil {
			return logintel.SearchRequest{}, fmt.Errorf("invalid from timestamp")
		}
	}
	if q.Get("to") != "" {
		to, err = time.Parse(time.RFC3339Nano, q.Get("to"))
		if err != nil {
			return logintel.SearchRequest{}, fmt.Errorf("invalid to timestamp")
		}
	}
	if !to.After(from) || to.Sub(from) > 31*24*time.Hour || to.After(time.Now().Add(2*time.Minute)) {
		return logintel.SearchRequest{}, fmt.Errorf("search window must be positive and at most 31 days")
	}
	limit := 100
	if q.Get("limit") != "" {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 200 {
			return logintel.SearchRequest{}, fmt.Errorf("limit must be 1 to 200")
		}
	}
	asof := time.Now().UTC()
	if q.Get("as_of") != "" {
		asof, err = time.Parse(time.RFC3339Nano, q.Get("as_of"))
		if err != nil || asof.After(time.Now().Add(time.Second)) {
			return logintel.SearchRequest{}, fmt.Errorf("invalid as_of")
		}
	}
	for _, field := range []string{"ascending", "case_sensitive"} {
		if q.Get(field) != "" && q.Get(field) != "true" && q.Get(field) != "false" {
			return logintel.SearchRequest{}, fmt.Errorf("invalid boolean option")
		}
	}
	return logintel.SearchRequest{Scope: logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, Query: q.Get("q"), From: from, To: to, AsOf: asof, Limit: limit, Cursor: q.Get("cursor"), CaseSensitive: q.Get("case_sensitive") == "true", Ascending: q.Get("ascending") == "true"}, nil
}
func (s *Server) searchLogs(w http.ResponseWriter, r *http.Request) {
	export := strings.HasSuffix(r.URL.Path, "/export")
	action := "read"
	if export {
		action = "engineer"
	}
	p, m, ok := s.logScope(w, r, action)
	if !ok {
		return
	}
	req, err := logSearchParameters(r, m)
	if err != nil {
		problem(w, 400, "invalid_query", err.Error())
		return
	}
	savedID := r.URL.Query().Get("saved_search_id")
	if savedID != "" {
		err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
			saved, err := t.logGet(r.Context(), "saved_search", savedID)
			if err != nil || !logRecordVisible(p, m, "saved_search", saved) || Str(saved, "state") != "active" {
				return ErrNotFound
			}
			if req.Query != Str(saved, "query") {
				return ErrConflict
			}
			return nil
		})
		if err != nil {
			failure(w, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := s.Logs.Backend.Search(ctx, req)
	if err != nil {
		s.Logs.SearchFailed.Add(1)
		logBackendFailure(w, err)
		return
	}
	for i := range result.Events {
		result.Events[i].RawBase64 = ""
		result.Events[i].RawMessage = ""
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		if err = t.Audit(ctx, p.ID, "logs.search", "", Object{"query_sha256": HashToken(req.Query), "from": Stamp(req.From), "to": Stamp(req.To), "returned": len(result.Events), "export": export}); err != nil {
			return err
		}
		if !export {
			if m.State != "active" {
				return nil
			}
			site := ""
			if len(m.Sites) == 1 {
				site = m.Sites[0]
			}
			history := NewObject(t.now, Object{"site": site, "owner_id": p.ID, "sharing": "private", "query": req.Query, "query_sha256": HashToken(req.Query), "from": Stamp(req.From), "to": Stamp(req.To), "scope_sites": m.Sites, "state": "active", "result_count": result.Count, "count_exact": result.CountExact, "duration_ms": result.DurationMS})
			if err = t.logPut(ctx, "search_history", history, 0); err != nil {
				return err
			}
			if savedID != "" {
				saved, err := t.logGet(ctx, "saved_search", savedID)
				if err != nil || !logRecordVisible(p, m, "saved_search", saved) {
					return ErrNotFound
				}
				saved["last_execution_at"] = Stamp(t.now)
				if err = t.logRuntimePut(ctx, "saved_search", saved, Num(saved, "version")); err != nil {
					return err
				}
			}
			return nil
		}
		return t.Audit(ctx, p.ID, "logs.export", "", Object{"returned": len(result.Events), "format": r.URL.Query().Get("format"), "complete": result.Complete})
	})
	if err != nil {
		failure(w, err)
		return
	}
	if !export {
		if _, err = s.logCurrent(ctx, r, p, m); err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, result)
		return
	}
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "json" {
		problem(w, 400, "invalid_export", "Select csv or json.")
		return
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="aether-logs.`+format+`"`)
	if format == "json" {
		respond(w, 200, result)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer := csv.NewWriter(w)
	writer.Write([]string{"event_id", "timestamp", "hostname", "source_id", "severity", "message"})
	for _, e := range result.Events {
		writer.Write([]string{e.EventID, Stamp(e.Timestamp), csvCell(e.Hostname), e.SourceID, e.Severity, csvCell(e.Message)})
	}
	writer.Flush()
}
func (s *Server) logEventDetail(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	e, err := s.Logs.Backend.Get(ctx, logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, r.PathValue("id"))
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	e.RawBase64 = ""
	e.RawMessage = ""
	respond(w, 200, e)
}
func (s *Server) logOriginal(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "audit")
	if !ok {
		return
	}
	e, err := s.Logs.Journal.Get(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, r.PathValue("id"))
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	if _, err = s.logCurrent(r.Context(), r, p, m); err != nil {
		failure(w, err)
		return
	}
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		return t.Audit(r.Context(), p.ID, "logs.original.read", e.EventID, Object{"raw_sha256": e.RawSHA256})
	})
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if _, err = s.logCurrent(r.Context(), r, p, m); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Object{"event_id": e.EventID, "raw_base64": e.RawBase64, "raw_sha256": e.RawSHA256, "encoding": "base64; exact original bytes", "sensitive": true})
}
func logRecordVisible(p Principal, m Membership, kind string, o Object) bool {
	// Network findings/receipts require current sensor/profile/asset authority
	// and per-link audience filtering supplied by the network evidence endpoint.
	if Str(o, "origin") == "network_point" || o["network_record"] != nil {
		return false
	}
	if !visible(m, o) {
		return false
	}
	if kind == "search_history" || kind == "saved_search" {
		return Str(o, "owner_id") == p.ID || Str(o, "sharing") == "workspace"
	}
	return true
}
func (s *Server) logList(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	kind := logKind(r.PathValue("section"))
	if kind == "" {
		failure(w, ErrNotFound)
		return
	}
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" && !validID.MatchString(cursor) {
		problem(w, 400, "invalid_cursor", "Invalid metadata cursor.")
		return
	}
	items := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		rows, err := t.logPage(r.Context(), kind, "", cursor, m, 101)
		if err != nil {
			return err
		}
		for _, o := range rows {
			if logRecordVisible(p, m, kind, o) {
				items = append(items, o)
			}
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	next := ""
	if len(items) > 100 {
		next = Str(items[99], "id")
		items = items[:100]
	}
	respond(w, 200, Object{"items": items, "next_cursor": next})
}
func (s *Server) logRecordDetail(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	kind := logKind(r.PathValue("section"))
	var row Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		row, err = t.logGet(r.Context(), kind, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !logRecordVisible(p, m, kind, row) {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, row)
}
func (s *Server) logHistory(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	items := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.logGet(r.Context(), logKind(r.PathValue("section")), r.PathValue("id"))
		if err != nil || !logRecordVisible(p, m, logKind(r.PathValue("section")), row) {
			return ErrNotFound
		}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT data FROM log_record_history WHERE workspace_id=$1 AND record_id=$2 ORDER BY version DESC LIMIT 100", m.ID, r.PathValue("id"))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var raw []byte
				if err = rows.Scan(&raw); err != nil {
					return err
				}
				var o Object
				if err = json.Unmarshal(raw, &o); err != nil {
					return err
				}
				items = append(items, o)
			}
			return rows.Err()
		}
		for _, o := range t.mem.Rows[m.ID]["log:"+logKind(r.PathValue("section"))+":history"] {
			if Str(o, "record_id") == r.PathValue("id") {
				items = append(items, o)
			}
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Object{"items": items})
}
func (s *Server) logHealth(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	health := s.Logs.Backend.Health(ctx)
	out := Object{"storage": health, "ingestion": "durable_journal", "search_indexing": "asynchronous"}
	if m.Role == "admin" && len(m.Sites) == 0 {
		usage, err := s.Logs.Journal.Usage(ctx)
		if err != nil {
			out["journal_error"] = true
		} else {
			out["journal"] = usage
		}
		out["process_indexed"] = s.Logs.Indexed.Load()
		out["process_failures"] = s.Logs.Failed.Load()
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
func (s *Server) logCatalogue(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	respond(w, 200, Object{"items": logintel.CatalogueWithAttackMappings(), "activation": "catalogue rules are drafts; review data requirements and independently enable before scheduling"})
}
