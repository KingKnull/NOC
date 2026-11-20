package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"noc.local/platform/internal/logintel"
)

func (s *Server) logPatterns(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	req, err := logSearchParameters(r, m)
	if err != nil || req.Cursor != "" {
		problem(w, 400, "invalid_query", "Supply a valid query without a page cursor.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req.Limit = 200
	events := make([]logintel.Event, 0, 5000)
	seenIDs, seenCursors := map[string]bool{}, map[string]bool{}
	complete := false
	for pages := 0; pages < 25 && len(events) < 5000; pages++ {
		page, e := s.Logs.Backend.Search(ctx, req)
		if e != nil {
			logBackendFailure(w, e)
			return
		}
		for _, event := range page.Events {
			if !seenIDs[event.EventID] && len(events) < 5000 {
				seenIDs[event.EventID] = true
				events = append(events, event)
			}
		}
		if page.NextCursor == "" {
			complete = page.Complete
			break
		}
		if len(page.Events) == 0 || seenCursors[page.NextCursor] {
			logBackendFailure(w, logintel.ErrBackendUnavailable)
			return
		}
		seenCursors[page.NextCursor] = true
		req.Cursor = page.NextCursor
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	patterns := logintel.GroupPatterns(events, req.From, req.To)
	respond(w, 200, Object{"items": patterns, "examined": len(events), "complete": complete, "as_of": Stamp(req.AsOf), "query": Object{"q": req.Query, "from": Stamp(req.From), "to": Stamp(req.To), "as_of": Stamp(req.AsOf), "case_sensitive": req.CaseSensitive}, "method": "fixed_lexical_fingerprint_v1", "limit": 5000, "rarity_basis": "-log2(pattern count / examined unique events); no baseline anomaly claim"})
}

// Live tail is a bounded index snapshot, not a lossless delivery protocol.
func (s *Server) tailLogs(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	if m.State != "active" {
		problem(w, 409, "workspace_paused", "Live streaming requires an active workspace.")
		return
	}
	q := r.URL.Query()
	for key, values := range q {
		if len(values) != 1 || (key != "q" && key != "hours" && key != "case_sensitive") {
			problem(w, 400, "invalid_query", "Unknown or repeated tail parameter.")
			return
		}
	}
	hours, err := strconv.Atoi(q.Get("hours"))
	if err != nil || hours < 1 || hours > 744 {
		problem(w, 400, "invalid_query", "Tail window must be 1 to 744 hours.")
		return
	}
	if len(q.Get("q")) > 4096 {
		problem(w, 400, "invalid_query", "Query is too long.")
		return
	}
	if _, err = logintel.ParseQuery(q.Get("q")); err != nil {
		problem(w, 400, "invalid_query", err.Error())
		return
	}
	if q.Get("case_sensitive") != "true" && q.Get("case_sensitive") != "false" && q.Get("case_sensitive") != "" {
		problem(w, 400, "invalid_query", "Invalid case sensitivity.")
		return
	}
	if _, ok = w.(http.Flusher); !ok {
		problem(w, 500, "unsupported", "Streaming is unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	controller := http.NewResponseController(w)
	started := false
	streamFailure := func(code, message string, retryable bool) {
		if !started {
			status := http.StatusConflict
			if retryable {
				status = http.StatusServiceUnavailable
			}
			problem(w, status, code, message)
			return
		}
		// Once headers are committed, a public SSE failure is the only way
		// to distinguish revoked authority from normal stream rotation.
		data, _ := json.Marshal(Object{"code": code, "message": message, "retryable": retryable})
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprintf(w, "event: failure\ndata: %s\n\n", data); err == nil {
			_ = controller.Flush()
		}
	}
	for {
		cookie, e := r.Cookie("noc_session")
		if e != nil {
			streamFailure("access_changed", "Log stream authority changed. Reload your authorized workspace.", false)
			return
		}
		current, e := s.Auth.Principal(ctx, cookie.Value)
		if e != nil || current.ID != p.ID {
			streamFailure("access_changed", "Log stream authority changed. Reload your authorized workspace.", false)
			return
		}
		if _, e = s.logCurrent(ctx, r, current, m); e != nil {
			streamFailure("access_changed", "Log stream authority changed. Reload your authorized workspace.", false)
			return
		}
		now := time.Now().UTC()
		req := logintel.SearchRequest{Scope: logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, Query: q.Get("q"), From: now.Add(-time.Duration(hours) * time.Hour), To: now, AsOf: now, Limit: 100, CaseSensitive: q.Get("case_sensitive") == "true"}
		queryCtx, stop := context.WithTimeout(ctx, 10*time.Second)
		result, e := s.Logs.Backend.Search(queryCtx, req)
		stop()
		if e != nil {
			if !started {
				logBackendFailure(w, e)
			} else {
				streamFailure("log_query_unavailable", "The log store could not provide the next snapshot.", true)
			}
			return
		}
		// Recheck after a possibly slow index request, before disclosing its result.
		current, e = s.Auth.Principal(ctx, cookie.Value)
		if e != nil || current.ID != p.ID {
			streamFailure("access_changed", "Log stream authority changed. Reload your authorized workspace.", false)
			return
		}
		if _, e = s.logCurrent(ctx, r, current, m); e != nil {
			streamFailure("access_changed", "Log stream authority changed. Reload your authorized workspace.", false)
			return
		}
		for i := range result.Events {
			result.Events[i].RawMessage = ""
			result.Events[i].RawBase64 = ""
		}
		data, e := json.Marshal(Object{"events": result.Events, "as_of": Stamp(result.AsOf), "complete": result.Complete, "overflow": result.NextCursor != "" || result.CountExact && result.Count > len(result.Events), "limit": 100, "query": Object{"q": req.Query, "hours": hours, "case_sensitive": req.CaseSensitive}})
		if e != nil {
			return
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			started = true
		}
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, e = fmt.Fprintf(w, "retry: 3000\nevent: snapshot\ndata: %s\n\n", data); e != nil {
			return
		}
		if e = controller.Flush(); e != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
