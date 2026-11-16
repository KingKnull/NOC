package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"noc.local/platform/internal/logintel"
	"sort"
	"time"
)

func (t *Tx) logWork(ctx context.Context, kind string, limit int) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		query := `SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND data->>'state'=ANY($3::text[]) AND (data->>'due_at')::timestamptz<=$5 AND (data->>'state'<>'staged' OR (data->>'created_at')::timestamptz<=$5-interval '30 seconds') ORDER BY (data->>'due_at')::timestamptz,id LIMIT $4`
		if kind == "receipt" && limit > 1 {
			// Immutable admission clocks give current arrivals half the batch;
			// oldest eligible work retains the other half. Mutable retry deadlines
			// cannot make a large historical backlog starve live visibility.
			query = `WITH oldest AS (
 SELECT id,data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND data->>'state'=ANY($3::text[]) AND (data->>'due_at')::timestamptz<=$5 AND (data->>'state'<>'staged' OR (data->>'created_at')::timestamptz<=$5-interval '30 seconds') ORDER BY (data->>'due_at')::timestamptz,id LIMIT $4/2
), recent AS (
 SELECT id,data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND data->>'state'=ANY($3::text[]) AND (data->>'due_at')::timestamptz<=$5 AND (data->>'state'<>'staged' OR (data->>'created_at')::timestamptz<=$5-interval '30 seconds') AND id NOT IN (SELECT id FROM oldest) ORDER BY (data->>'created_at')::timestamptz DESC,id LIMIT $4-(SELECT count(*) FROM oldest)
) SELECT data FROM oldest UNION ALL SELECT data FROM recent`
		}
		rows, err := t.sql.Query(ctx, query, t.WS, kind, map[string][]string{"receipt": {"staged", "accepted", "indexing"}, "rule": {"enabled"}}[kind], limit, t.now)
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
		if state == "staged" {
			created, err := time.Parse(time.RFC3339Nano, Str(o, "created_at"))
			if err != nil || created.Add(logClaimDuration).After(t.now) {
				continue
			}
		}
		due, err := time.Parse(time.RFC3339Nano, Str(o, "due_at"))
		if err != nil || due.After(t.now) {
			continue
		}
		out = append(out, Clone(o))
	}
	sort.Slice(out, func(i, j int) bool {
		if Str(out[i], "due_at") == Str(out[j], "due_at") {
			return Str(out[i], "id") < Str(out[j], "id")
		}
		return Str(out[i], "due_at") < Str(out[j], "due_at")
	})
	if kind == "receipt" && limit > 1 && len(out) > limit {
		older := append([]Object(nil), out[:limit/2]...)
		recent := append([]Object(nil), out[limit/2:]...)
		sort.Slice(recent, func(i, j int) bool {
			if Str(recent[i], "created_at") == Str(recent[j], "created_at") {
				return Str(recent[i], "id") < Str(recent[j], "id")
			}
			return Str(recent[i], "created_at") > Str(recent[j], "created_at")
		})
		out = append(older, recent[:limit-len(older)]...)
	} else if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (s *Server) logCycle(ctx context.Context, ws string) error {
	var receipts, rules []Object
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		var err error
		receipts, err = t.logWork(ctx, "receipt", logReceiptBatchSize)
		if err != nil {
			return err
		}
		rules, err = t.logWork(ctx, "rule", 1)
		return err
	})
	if err != nil {
		return err
	}
	// Independent deadlines prevent either queue from consuming the entire cycle.
	var failures []error
	indexCtx, cancelIndex := context.WithTimeout(ctx, 7*time.Second)
	for batch := 0; batch < logIndexCycleBatches && len(receipts) > 0; batch++ {
		err = s.indexLogReceipts(indexCtx, ws, receipts)
		if err != nil {
			s.Logs.Failed.Add(1)
			failures = append(failures, err)
			break
		}
		if len(receipts) < logReceiptBatchSize || batch+1 == logIndexCycleBatches {
			break
		}
		// Each follow-up reselects eligible work; claims/retry deadlines and
		// current authority remain independently fenced in the existing writer.
		err = s.Store.With(indexCtx, ws, func(t *Tx) error {
			if err := t.RequireActive(indexCtx); err != nil {
				return err
			}
			var err error
			receipts, err = t.logWork(indexCtx, "receipt", logReceiptBatchSize)
			return err
		})
		if err != nil {
			s.Logs.Failed.Add(1)
			failures = append(failures, err)
			break
		}
	}
	cancelIndex()
	for _, rule := range rules {
		ruleCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
		err = s.executeLogRule(ruleCtx, ws, rule)
		cancel()
		if err != nil {
			s.Logs.Failed.Add(1)
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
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
		if err = t.RequireActive(r.Context()); err != nil {
			return err
		}
		if err = json.Unmarshal(Marshal(record["definition"]), &rule); err != nil {
			return err
		}
		if !logRuleDefinitionValid(record, rule) {
			return ErrConflict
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
	evaluation, err := evaluateLogHistory(ctx, rule, events, body.From, body.To, capabilities)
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
		if err = t.RequireActive(ctx); err != nil {
			return err
		}
		if HashToken(string(Marshal(current["definition"]))) != HashToken(string(Marshal(record["definition"]))) {
			return ErrConflict
		}
		current["last_test_sha256"], current["last_test_state"], current["last_test_at"], current["last_test_matches"], current["last_test_coverage"] = Str(current, "definition_sha256"), "complete", Stamp(t.now), len(evaluation.Detections), evaluation.Coverage
		current["last_test_windows"], current["last_test_unique_events"], current["last_test_cooldown_suppressed"] = evaluation.Windows, evaluation.UniqueEvents, evaluation.CooldownSuppressed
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
	var membership Membership
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		var err error
		claim, err = t.logGet(ctx, "rule", Str(snapshot, "id"))
		if err != nil {
			return err
		}
		due, dueErr := time.Parse(time.RFC3339Nano, Str(claim, "due_at"))
		if Num(claim, "version") != Num(snapshot, "version") || Str(claim, "state") != "enabled" || dueErr != nil || due.After(t.now) {
			return ErrConflict
		}
		actor, membership, err = t.logApprovedAuthority(ctx, claim)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(Marshal(claim["definition"]), &rule); err != nil {
			return err
		}
		if !logRuleDefinitionValid(claim, rule) {
			return ErrConflict
		}
		capabilities, err = s.logCapabilities(ctx, t, rule.Site)
		if err != nil {
			return err
		}
		claim["claim_definition_sha256"] = HashToken(string(Marshal(claim["definition"])))
		setLogClaim(claim, ID(), t.now)
		return t.logRuntimePut(ctx, "rule", claim, Num(claim, "version"))
	})
	if err == ErrConflict || err == ErrNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if rule.Site != "" {
		membership.Sites = []string{rule.Site}
	}
	claimedAt, err := time.Parse(time.RFC3339Nano, Str(claim, "updated_at"))
	if err != nil {
		return err
	}
	interval := time.Duration(rule.IntervalSeconds) * time.Second
	latest := claimedAt.UTC().Add(-time.Duration(rule.AllowedLatenessSeconds) * time.Second).Truncate(interval)
	end := latest
	if pending := Str(claim, "pending_window_end"); pending != "" && Str(claim, "pending_definition_sha256") == Str(claim, "definition_sha256") {
		end, err = time.Parse(time.RFC3339Nano, pending)
		if err != nil {
			return err
		}
	} else if previous := Str(claim, "last_window_end"); previous != "" && Str(claim, "checkpoint_definition_sha256") == Str(claim, "definition_sha256") {
		checkpoint, err := time.Parse(time.RFC3339Nano, previous)
		if err != nil {
			return err
		}
		end = checkpoint.Add(interval)
	}
	if end.After(latest) {
		return s.Store.With(ctx, ws, func(t *Tx) error {
			current, err := t.logGet(ctx, "rule", Str(claim, "id"))
			if err != nil {
				return err
			}
			if !logClaimCurrent(current, claim, t.now) {
				return ErrConflict
			}
			clearLogClaim(current)
			current["due_at"] = Stamp(t.now.Add(interval))
			return t.logRuntimePut(ctx, "rule", current, Num(current, "version"))
		})
	}
	for i := 0; i < logRuleCatchupWindows && !end.After(latest); i++ {
		// Persist the pending boundary before querying so a failed first run also
		// resumes this exact window instead of skipping forward on the next tick.
		err = s.Store.With(ctx, ws, func(t *Tx) error {
			current, err := t.logGet(ctx, "rule", Str(claim, "id"))
			if err != nil {
				return err
			}
			if !logClaimCurrent(current, claim, t.now) || Str(current, "state") != "enabled" || HashToken(string(Marshal(current["definition"]))) != Str(claim, "claim_definition_sha256") {
				return ErrConflict
			}
			if _, _, err = t.logApprovedAuthority(ctx, current); err != nil {
				return err
			}
			current["pending_window_end"], current["pending_definition_sha256"] = Stamp(end), Str(current, "definition_sha256")
			if err = t.logRuntimePut(ctx, "rule", current, Num(current, "version")); err == nil {
				claim = current
			}
			return err
		})
		if err != nil {
			return err
		}
		start := end.Add(-time.Duration(rule.WindowSeconds) * time.Second)
		events, evalErr := s.logWindowAt(ctx, membership, start, end, claimedAt)
		var evaluation logintel.Evaluation
		if evalErr == nil {
			evaluation, evalErr = logintel.EvaluateWithCoverage(rule, liveCollectorLogs(events), start, end, capabilities)
		}
		more := end.Add(interval).Before(latest) || end.Add(interval).Equal(latest)
		continuing := more && i+1 < logRuleCatchupWindows
		err = s.Store.With(ctx, ws, func(t *Tx) error {
			current, err := t.logGet(ctx, "rule", Str(claim, "id"))
			if err != nil {
				return err
			}
			if !logClaimCurrent(current, claim, t.now) || Str(current, "state") != "enabled" || HashToken(string(Marshal(current["definition"]))) != Str(claim, "claim_definition_sha256") {
				return ErrConflict
			}
			currentActor, currentM, err := t.logApprovedAuthority(ctx, current)
			if err != nil || currentActor.ID != actor.ID {
				return ErrNotFound
			}
			current["last_execution_at"] = Stamp(t.now)
			if evalErr != nil {
				current["execution_state"], current["execution_error"], current["failed_executions"] = "incomplete", "query_or_evaluation_unavailable", Num(current, "failed_executions")+1
				current["due_at"] = Stamp(t.now.Add(interval))
				clearLogClaim(current)
				if err = t.logRuntimePut(ctx, "rule", current, Num(current, "version")); err != nil {
					return err
				}
				return t.Audit(ctx, "log-worker", "logs.rule.incomplete", Str(current, "id"), Object{"window_end": Stamp(end)})
			}
			for _, detection := range evaluation.Detections {
				if err = s.commitLogDetection(ctx, t, currentActor, currentM, rule, detection); err != nil {
					return err
				}
			}
			current["execution_state"], current["last_window_end"], current["coverage"], current["last_match_count"] = "complete", Stamp(end), evaluation.Coverage, len(evaluation.Detections)
			delete(current, "execution_error")
			delete(current, "pending_window_end")
			delete(current, "pending_definition_sha256")
			current["checkpoint_definition_sha256"] = Str(current, "definition_sha256")
			if !continuing {
				clearLogClaim(current)
				current["due_at"] = Stamp(t.now.Add(interval))
				if more {
					current["due_at"] = Stamp(t.now)
				}
			}
			if err = t.logRuntimePut(ctx, "rule", current, Num(current, "version")); err != nil {
				return err
			}
			claim = current
			return t.Audit(ctx, "log-worker", "logs.rule.executed", Str(current, "id"), Object{"window_end": Stamp(end), "matches": len(evaluation.Detections), "coverage": evaluation.Coverage.State})
		})
		if err != nil {
			return err
		}
		if evalErr != nil {
			s.Logs.Failed.Add(1)
			return nil
		}
		end = end.Add(interval)
	}
	return nil
}
