package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"noc.local/platform/internal/logintel"
	"sort"
	"time"
)

func (t *Tx) logWork(ctx context.Context, kind string, limit int) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND data->>'state'=ANY($3::text[]) AND (data->>'due_at')::timestamptz<=now() ORDER BY (data->>'due_at')::timestamptz,id LIMIT $4`, t.WS, kind, map[string][]string{"receipt": {"staged", "accepted", "indexing"}, "rule": {"enabled"}}[kind], limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, o := range t.mem.Rows[t.WS]["log:"+kind] {
		state := Str(o, "state")
		if kind == "receipt" && (state != "staged" && state != "accepted" && state != "indexing") || kind == "rule" && state != "enabled" {
			continue
		}
		due, err := time.Parse(time.RFC3339Nano, Str(o, "due_at"))
		if err != nil || due.After(t.now) {
			continue
		}
		out = append(out, Clone(o))
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "due_at") < Str(out[j], "due_at") })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (s *Server) logCycle(ctx context.Context, ws string) error {
	var receipts, rules []Object
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		var err error
		receipts, err = t.logWork(ctx, "receipt", 20)
		if err != nil {
			return err
		}
		rules, err = t.logWork(ctx, "rule", 1)
		return err
	})
	if err != nil {
		return err
	}
	for _, receipt := range receipts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = s.indexLogReceipt(ctx, ws, receipt); err != nil {
			s.Logs.Failed.Add(1)
			return err
		}
	}
	for _, rule := range rules {
		if err = s.executeLogRule(ctx, ws, rule); err != nil {
			s.Logs.Failed.Add(1)
			return err
		}
	}
	return nil
}
func (s *Server) indexLogReceipt(ctx context.Context, ws string, snapshot Object) error {
	var claim Object
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		var err error
		claim, err = t.logGet(ctx, "receipt", Str(snapshot, "id"))
		if err != nil {
			return err
		}
		if Num(claim, "version") != Num(snapshot, "version") {
			return ErrConflict
		}
		claim["state"], claim["due_at"], claim["attempts"] = "indexing", Stamp(t.now.Add(30*time.Second)), Num(claim, "attempts")+1
		return t.logRuntimePut(ctx, "receipt", claim, Num(claim, "version"))
	})
	if err == ErrConflict {
		return nil
	}
	if err != nil {
		return err
	}
	e, readErr := s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: ws}, Str(claim, "id"))
	if readErr == nil && (e.RawSHA256 != Str(claim, "payload_sha256") || e.SourceID != Str(claim, "source_id")) {
		readErr = logintel.ErrIdentityConflict
	}
	writeErr := readErr
	if writeErr == nil {
		e.RawMessage = ""
		e.RawBase64 = ""
		e.StructuredFields = map[string]any(scrub(Object(e.StructuredFields)))
		e.IngestionMetadata = map[string]any(scrub(Object(e.IngestionMetadata)))
		writeErr = s.Logs.Backend.Write(ctx, []logintel.Event{e})
	}
	err = s.Store.With(ctx, ws, func(t *Tx) error {
		current, err := t.logGet(ctx, "receipt", Str(claim, "id"))
		if err != nil {
			return err
		}
		if Num(current, "version") != Num(claim, "version") {
			return ErrConflict
		}
		if writeErr == nil {
			current["state"], current["indexed_at"] = "indexed", Stamp(t.now)
			delete(current, "last_error")
		} else {
			current["state"], current["last_error"], current["due_at"] = "accepted", "storage_unavailable", Stamp(t.now.Add(time.Duration(min(300, 5*Num(current, "attempts")))*time.Second))
			if errors.Is(readErr, logintel.ErrEventNotFound) {
				current["state"], current["last_error"] = "staged", "protected_original_missing"
			}
		}
		if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Audit(ctx, "log-worker", "logs.index."+Str(current, "state"), Str(current, "id"), Object{"attempt": Num(current, "attempts")})
	})
	if err != nil {
		return err
	}
	if writeErr != nil {
		return nil
	}
	s.Logs.Indexed.Add(1)
	return nil
}
func (s *Server) logWindow(ctx context.Context, m Membership, from, to time.Time) ([]logintel.Event, error) {
	req := logintel.SearchRequest{Scope: logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, From: from, To: to, AsOf: time.Now().UTC(), Limit: 200, Ascending: true}
	out := []logintel.Event{}
	for {
		page, err := s.Logs.Backend.Search(ctx, req)
		if err != nil {
			return nil, err
		}
		if !page.Complete && page.NextCursor == "" {
			return nil, logintel.ErrRuleBudget
		}
		out = append(out, page.Events...)
		if len(out) > logintel.MaxRuleEvents {
			return nil, logintel.ErrRuleBudget
		}
		if page.NextCursor == "" {
			return out, nil
		}
		if page.NextCursor == req.Cursor {
			return nil, fmt.Errorf("nonadvancing log cursor")
		}
		req.Cursor = page.NextCursor
	}
}
func (s *Server) logCapabilities(ctx context.Context, t *Tx, site string) ([]string, error) {
	sources, err := t.logPage(ctx, "source", "enabled", "", Membership{ID: t.WS}, 1001)
	if err != nil {
		return nil, err
	}
	if len(sources) > 1000 {
		return nil, logintel.ErrRuleBudget
	}
	available := map[string]bool{}
	for _, source := range sources {
		if site != "" && Str(source, "site") != site {
			continue
		}
		var values []string
		if raw, ok := source["data_capabilities"]; ok {
			if err = json.Unmarshal(Marshal(raw), &values); err != nil {
				return nil, err
			}
			for _, value := range values {
				available[value] = true
			}
		}
	}
	out := []string{}
	for capability := range available {
		out = append(out, capability)
	}
	sort.Strings(out)
	return out, nil
}
func (s *Server) testLogRule(w http.ResponseWriter, r *http.Request, p Principal, m Membership) {
	body := struct {
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}{}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if err := decode(r, &body); err != nil || body.From.IsZero() || !body.To.After(body.From) || body.To.Sub(body.From) > 24*time.Hour {
		problem(w, 400, "invalid_test_window", "Use an explicit positive historical interval of at most 24 hours.")
		return
	}
	var record Object
	var rule logintel.Rule
	var capabilities []string
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		record, err = t.logGet(r.Context(), "rule", r.PathValue("id"))
		if err != nil || !visible(m, record) {
			return ErrNotFound
		}
		if err = json.Unmarshal(Marshal(record["definition"]), &rule); err != nil {
			return err
		}
		capabilities, err = s.logCapabilities(r.Context(), t, rule.Site)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if rule.Site != "" {
		m.Sites = []string{rule.Site}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	events, err := s.logWindow(ctx, m, body.From, body.To)
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	evaluation, err := logintel.EvaluateWithCoverage(rule, events, body.From, body.To, capabilities)
	if err != nil {
		problem(w, 400, "rule_test_failed", err.Error())
		return
	}
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.logGet(ctx, "rule", Str(record, "id"))
		if err != nil {
			return err
		}
		if Num(current, "version") != Num(record, "version") {
			return ErrConflict
		}
		authority, err := t.sharedViewMembership(ctx, p, false)
		if err != nil || !allowed(authority, "configure") || !visible(authority, current) {
			return ErrNotFound
		}
		current["last_test_sha256"], current["last_test_state"], current["last_test_at"], current["last_test_matches"], current["last_test_coverage"] = Str(current, "definition_sha256"), "complete", Stamp(t.now), len(evaluation.Detections), evaluation.Coverage
		if rule.Status == "draft" || rule.Status == "disabled" {
			rule.Status = "testing"
			current["definition"], current["state"] = rule, "testing"
		}
		if err = t.logPut(ctx, "rule", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.rule.tested", Str(current, "id"), Object{"definition_sha256": Str(current, "definition_sha256"), "matches": len(evaluation.Detections), "coverage": evaluation.Coverage.State})
	})
	if err != nil {
		failure(w, err)
		return
	}
	presentation := Object{}
	if err = json.Unmarshal(Marshal(evaluation), &presentation); err != nil {
		failure(w, err)
		return
	}
	presentation["complete"] = true
	respond(w, 200, presentation)
}
func (s *Server) executeLogRule(ctx context.Context, ws string, snapshot Object) error {
	var claim Object
	var rule logintel.Rule
	var capabilities []string
	var actor Principal
	var m Membership
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		var err error
		claim, err = t.logGet(ctx, "rule", Str(snapshot, "id"))
		if err != nil {
			return err
		}
		if Num(claim, "version") != Num(snapshot, "version") || Str(claim, "state") != "enabled" {
			return ErrConflict
		}
		actor = Principal{ID: Str(claim, "approved_by")}
		m, err = t.sharedViewMembership(ctx, actor, false)
		if err != nil || !allowed(m, "configure") || !visible(m, claim) {
			return ErrNotFound
		}
		if err = json.Unmarshal(Marshal(claim["definition"]), &rule); err != nil {
			return err
		}
		capabilities, err = s.logCapabilities(ctx, t, rule.Site)
		if err != nil {
			return err
		}
		claim["due_at"] = Stamp(t.now.Add(45 * time.Second))
		return t.logRuntimePut(ctx, "rule", claim, Num(claim, "version"))
	})
	if err == ErrConflict || err == ErrNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if rule.Site != "" {
		m.Sites = []string{rule.Site}
	}
	end := time.Now().UTC().Add(-time.Duration(rule.AllowedLatenessSeconds) * time.Second).Truncate(time.Duration(rule.IntervalSeconds) * time.Second)
	start := end.Add(-time.Duration(rule.WindowSeconds) * time.Second)
	events, evalErr := s.logWindow(ctx, m, start, end)
	var evaluation logintel.Evaluation
	if evalErr == nil {
		evaluation, evalErr = logintel.EvaluateWithCoverage(rule, events, start, end, capabilities)
	}
	return s.Store.With(ctx, ws, func(t *Tx) error {
		current, err := t.logGet(ctx, "rule", Str(claim, "id"))
		if err != nil {
			return err
		}
		if Num(current, "version") != Num(claim, "version") || Str(current, "state") != "enabled" {
			return ErrConflict
		}
		currentM, err := t.sharedViewMembership(ctx, actor, false)
		if err != nil || !allowed(currentM, "configure") || !visible(currentM, current) {
			return ErrNotFound
		}
		current["due_at"], current["last_execution_at"] = Stamp(t.now.Add(time.Duration(rule.IntervalSeconds)*time.Second)), Stamp(t.now)
		current["last_execution_at"] = Stamp(t.now)
		if evalErr != nil {
			current["execution_state"] = "incomplete"
			current["execution_error"] = "query_or_evaluation_unavailable"
			current["failed_executions"] = Num(current, "failed_executions") + 1
			return t.logRuntimePut(ctx, "rule", current, Num(current, "version"))
		}
		current["execution_state"], current["last_window_end"], current["coverage"], current["last_match_count"] = "complete", Stamp(end), evaluation.Coverage, len(evaluation.Detections)
		for _, d := range evaluation.Detections {
			if err = s.commitLogDetection(ctx, t, actor, currentM, rule, d); err != nil {
				return err
			}
		}
		if err = t.logRuntimePut(ctx, "rule", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Audit(ctx, "log-worker", "logs.rule.executed", Str(current, "id"), Object{"window_end": Stamp(end), "matches": len(evaluation.Detections), "coverage": evaluation.Coverage.State})
	})
}
