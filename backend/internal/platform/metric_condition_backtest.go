package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const metricBacktestRoute = "POST /api/v1/workspaces/{ws}/connectors/{id}/condition-backtest"
const maxMetricHistoryBytes = 256 << 10
const maxMetricBacktestBody = 2 << 20 // JSON string escaping also consumes the outer budget.
const maxMetricHistoryFrames = 200
const maxMetricHistorySamples = 2000
const maxMetricBacktestEvents = 100
const maxMetricBacktestPoints = 200

type metricHistoryFrame struct {
	EvaluatedAt string          `json:"evaluated_at"`
	Batch       json.RawMessage `json:"batch"`
	at          time.Time
	parsed      TelegrafBatch
}
type metricHistory struct {
	Format       string               `json:"format"`
	InitialState string               `json:"initial_state"`
	StartsAt     string               `json:"starts_at"`
	EndsAt       string               `json:"ends_at"`
	Frames       []metricHistoryFrame `json:"frames"`
	start, end   time.Time
	samples      int
}

func metricHistoryClock(raw string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || raw != Stamp(at) || at.UnixNano() <= 0 {
		return time.Time{}, fmt.Errorf("history clocks must be canonical UTC RFC3339Nano within positive Unix nanosecond range")
	}
	// UnixNano is undefined outside its int64 range; round trip excludes it.
	if !time.Unix(0, at.UnixNano()).Equal(at) {
		return time.Time{}, fmt.Errorf("history clock outside nanosecond range")
	}
	return at, nil
}

func parseMetricHistory(raw string, now time.Time) (metricHistory, error) {
	var history metricHistory
	if len(raw) > maxMetricHistoryBytes || !utf8.ValidString(raw) || !telemetryQueryKeys([]byte(raw), "format", "initial_state", "starts_at", "ends_at", "frames") || evidence.Strict([]byte(raw), &history) != nil || history.Format != "numeric-policy-history-v1" || history.InitialState != "unobserved" || len(history.Frames) < 1 || len(history.Frames) > maxMetricHistoryFrames {
		return history, fmt.Errorf("supply exact numeric-policy-history-v1 JSON, unobserved initial state and 1–200 frames, at most 256 KiB")
	}
	var err error
	history.start, err = metricHistoryClock(history.StartsAt)
	if err != nil {
		return history, err
	}
	history.end, err = metricHistoryClock(history.EndsAt)
	if err != nil {
		return history, err
	}
	if !history.end.After(history.start) || history.end.Sub(history.start) > 31*24*time.Hour || history.end.After(now) {
		return history, fmt.Errorf("history must have a positive window of at most 31 days ending no later than the current snapshot")
	}
	var exact map[string]json.RawMessage
	_ = json.Unmarshal([]byte(raw), &exact)
	var exactFrames []json.RawMessage
	_ = json.Unmarshal(exact["frames"], &exactFrames)
	last := history.start
	for i := range history.Frames {
		frame := &history.Frames[i]
		if !telemetryQueryKeys(exactFrames[i], "evaluated_at", "batch") {
			return history, fmt.Errorf("invalid history frame %d", i+1)
		}
		frame.at, err = metricHistoryClock(frame.EvaluatedAt)
		if err != nil || frame.at.Before(last) || frame.at.After(history.end) {
			return history, fmt.Errorf("frame %d has an invalid or unordered evaluation clock", i+1)
		}
		last = frame.at
		frame.parsed, err = parseTelegrafBatch(frame.Batch, maxMetricHistoryBytes)
		if err != nil {
			return history, fmt.Errorf("frame %d: %w", i+1, err)
		}
		var batchFields map[string]json.RawMessage
		_ = json.Unmarshal(frame.Batch, &batchFields)
		var metrics []json.RawMessage
		if json.Unmarshal(batchFields["metrics"], &metrics) != nil || metrics == nil {
			return history, fmt.Errorf("frame %d requires an exact metrics array", i+1)
		}
		for _, rawMetric := range metrics {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(rawMetric, &fields)
			for _, key := range []string{"name", "tags", "fields", "timestamp"} {
				if raw, present := fields[key]; !present || strings.TrimSpace(string(raw)) == "null" {
					return history, fmt.Errorf("frame %d requires explicit metric %s", i+1, key)
				}
			}
		}
		// Bound all supplied numeric fields, including rejected ingress frames.
		for _, metric := range frame.parsed.Metrics {
			for _, raw := range metric.Fields {
				_, numeric, err := numericTelegrafValue(raw)
				if err != nil {
					return history, fmt.Errorf("frame %d: %w", i+1, err)
				}
				if numeric {
					history.samples++
				}
			}
		}
		if history.samples > maxMetricHistorySamples {
			return history, fmt.Errorf("history exceeds 2000 numeric fields")
		}
	}
	return history, nil
}

type metricBacktestEvent struct {
	Frame        int                         `json:"frame"`
	Kind         string                      `json:"kind"`
	EvaluatedAt  string                      `json:"evaluated_at"`
	SampledAt    string                      `json:"sampled_at"`
	Value        *float64                    `json:"value"`
	Reason       string                      `json:"reason"`
	EnumToken    string                      `json:"enum_token,omitempty"`
	EnumState    string                      `json:"enum_state,omitempty"`
	Compound     Object                      `json:"compound,omitempty"`
	CounterRate  *metricCounterRateEvidence  `json:"counter_rate,omitempty"`
	RateOfChange *metricRateOfChangeEvidence `json:"rate_of_change,omitempty"`
}
type metricBacktestPoint struct {
	Frame        int                         `json:"frame"`
	SampledAt    string                      `json:"sampled_at"`
	EvaluatedAt  string                      `json:"evaluated_at"`
	Value        *float64                    `json:"value"`
	Disposition  string                      `json:"disposition"`
	EnumToken    string                      `json:"enum_token,omitempty"`
	EnumState    string                      `json:"enum_state,omitempty"`
	Compound     Object                      `json:"compound,omitempty"`
	CounterRate  *metricCounterRateEvidence  `json:"counter_rate,omitempty"`
	RateOfChange *metricRateOfChangeEvidence `json:"rate_of_change,omitempty"`
}
type metricBacktestRule struct {
	Rule            MetricConditionRule   `json:"rule"`
	MatchingPoints  int                   `json:"matching_points"`
	Dispositions    map[string]int        `json:"dispositions"`
	ThresholdFires  int                   `json:"threshold_fires"`
	ThresholdClears int                   `json:"threshold_clears"`
	GapFires        int                   `json:"gap_fires"`
	GapClears       int                   `json:"gap_clears"`
	Events          []metricBacktestEvent `json:"events"`
	EventsTotal     int                   `json:"events_total"`
	EventsTruncated bool                  `json:"events_truncated"`
	Points          []metricBacktestPoint `json:"points"`
	PointsTruncated bool                  `json:"points_truncated"`
	FinalState      Object                `json:"final_state"`
	state           Object
}

func (r *metricBacktestRule) event(frame int, kind string, at time.Time, point *conditionPoint, reason string) {
	event := metricBacktestEvent{Frame: frame, Kind: kind, EvaluatedAt: Stamp(at), Reason: reason}
	if point != nil {
		event.SampledAt, event.Value = Stamp(point.at), metricPointFloat(*point)
		event.EnumToken, event.EnumState, event.Compound = point.enumToken, point.enumState, point.compound
		event.CounterRate = point.counterRate
		event.RateOfChange = point.rateOfChange
	}
	r.EventsTotal++
	if len(r.Events) < maxMetricBacktestEvents {
		r.Events = append(r.Events, event)
	}
	r.EventsTruncated = r.EventsTotal > len(r.Events)
}

// Earliest meaningful ideal scheduler boundary. Periodic idle scans do not
// affect a continuously active, private simulation with no workspace resumes.
func metricBacktestGapDue(r *metricBacktestRule, now time.Time) time.Time {
	if r.Rule.GapAlarm == nil || !r.Rule.GapAlarm.Enabled {
		return time.Time{}
	}
	gap := monitoringProfile(r.state, "coverage")
	if Str(gap, "alert_id") != "" {
		return time.Time{}
	}
	if metricEvidenceStatus(r.state, r.Rule, now) == "current" {
		at, _ := time.Parse(time.RFC3339Nano, Str(r.state, "last_sample_at"))
		return at.Add(time.Duration(r.Rule.MaxAgeSeconds) * time.Second).Add(time.Nanosecond)
	}
	at, _ := time.Parse(time.RFC3339Nano, Str(gap, "eligible_at"))
	if at.After(now) {
		return at
	}
	return time.Time{}
}

func runMetricBacktest(ctx context.Context, history metricHistory, rules []MetricConditionRule, ws string, source, definition Object) (Object, error) {
	results := make([]metricBacktestRule, len(rules))
	for i, rule := range rules {
		results[i] = metricBacktestRule{Rule: rule, Dispositions: map[string]int{}, Events: []metricBacktestEvent{}, Points: []metricBacktestPoint{}, state: Object{}}
	}
	frames := []Object{}
	last := history.start
	evaluateGaps := func(at time.Time, frame int) error {
		for i := range results {
			r := &results[i]
			if r.Rule.GapAlarm == nil || !r.Rule.GapAlarm.Enabled {
				continue
			}
			gap := monitoringProfile(r.state, "coverage")
			if gap == nil {
				gap = Object{}
			}
			_, err := advanceMetricGap(r.Rule, r.state, gap, history.start, history.start, at, func() error {
				r.GapFires++
				metricGapFiredState(r.state, gap, fmt.Sprintf("simulated-gap-%d", r.GapFires))
				r.event(frame, "gap_firing", at, nil, Str(gap, "status"))
				return nil
			})
			if err != nil {
				return err
			}
			r.state["coverage"] = gap
		}
		return nil
	}
	if err := evaluateGaps(last, 0); err != nil {
		return nil, err
	}
	advanceQuiet := func(until time.Time, inclusive bool) error {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			var due time.Time
			for i := range results {
				next := metricBacktestGapDue(&results[i], last)
				if !next.IsZero() && (due.IsZero() || next.Before(due)) {
					due = next
				}
			}
			if due.IsZero() || due.After(until) || (!inclusive && due.Equal(until)) {
				break
			}
			if !due.After(last) {
				return fmt.Errorf("simulation scheduler did not advance")
			}
			if err := evaluateGaps(due, 0); err != nil {
				return err
			}
			last = due
		}
		return nil
	}
	for index, frame := range history.Frames {
		if err := advanceQuiet(frame.at, false); err != nil {
			return nil, err
		}
		samples, _, _, err := normalizeTelegraf(frame.parsed, ws, source, definition, frame.at)
		status, code := "passes_ingress_validation", "none"
		if err != nil {
			status, code = "rejected_ingress", "invalid_batch"
			var validation *telegrafValidationError
			if errors.As(err, &validation) {
				code = validation.code
			}
		} else {
			byKey := make(map[string]MetricConditionRule, len(results))
			for i := range results {
				r := &results[i]
				byKey[r.Rule.Key] = r.Rule
				if r.Rule.Compound != nil {
					continue
				}
				points, err := conditionPoints(frame.parsed, r.Rule)
				if err != nil {
					return nil, err
				}
				for _, point := range points {
					disposition, _, err := advanceMetricCondition(r.Rule, r.state, &point, history.start, frame.at, metricConditionEffects{
						accept: func(point conditionPoint) error {
							if metricGapCanRecover(r.state, point) {
								r.GapClears++
								metricGapRecoveredState(r.state)
								r.event(index+1, "gap_cleared", frame.at, &point, "fresh_numeric_evidence")
							}
							return nil
						},
						reject: func(point conditionPoint, reason string) error { return nil },
						fire: func(point conditionPoint) error {
							r.ThresholdFires++
							r.state["alert_id"] = fmt.Sprintf("simulated-threshold-%d", r.ThresholdFires)
							r.event(index+1, "threshold_firing", frame.at, &point, "sampled_breach")
							return nil
						},
						clear: func(point conditionPoint) error {
							r.ThresholdClears++
							r.state["last_alert_id"] = r.state["alert_id"]
							delete(r.state, "alert_id")
							r.event(index+1, "threshold_cleared", frame.at, &point, "sampled_clear")
							return nil
						},
					})
					if err != nil {
						return nil, err
					}
					r.MatchingPoints++
					r.Dispositions[disposition]++
					r.event(index+1, "sample", frame.at, &point, disposition)
					if len(r.Points) < maxMetricBacktestPoints {
						r.Points = append(r.Points, metricBacktestPoint{Frame: index + 1, SampledAt: Stamp(point.at), EvaluatedAt: Stamp(frame.at), Value: metricPointFloat(point), Disposition: disposition, EnumToken: point.enumToken, EnumState: point.enumState, CounterRate: point.counterRate, RateOfChange: point.rateOfChange})
					}
					r.PointsTruncated = r.MatchingPoints > len(r.Points)
				}
			}
			states := make(Object, len(results))
			for i := range results {
				states[results[i].Rule.Key] = results[i].state
			}
			for i := range results {
				r := &results[i]
				if r.Rule.Compound == nil {
					continue
				}
				disposition, _, err := advanceCompoundMetricCondition(r.Rule, byKey, states, history.start, frame.at, metricConditionEffects{
					accept: func(point conditionPoint) error { return nil },
					reject: func(point conditionPoint, reason string) error { return nil },
					fire: func(point conditionPoint) error {
						r.ThresholdFires++
						metricState(states[r.Rule.Key])["alert_id"] = fmt.Sprintf("simulated-threshold-%d", r.ThresholdFires)
						r.event(index+1, "threshold_firing", frame.at, &point, "sampled_breach")
						return nil
					},
					clear: func(point conditionPoint) error {
						r.ThresholdClears++
						st := metricState(states[r.Rule.Key])
						st["last_alert_id"] = st["alert_id"]
						delete(st, "alert_id")
						r.event(index+1, "threshold_cleared", frame.at, &point, "sampled_clear")
						return nil
					},
				})
				if err != nil {
					return nil, err
				}
				r.state = metricState(states[r.Rule.Key])
				evPoint := conditionPoint{at: frame.at, value: numFloat(r.state, "last_value"), compound: metricState(r.state["compound_evidence"])}
				r.MatchingPoints++
				r.Dispositions[disposition]++
				r.event(index+1, "sample", frame.at, &evPoint, disposition)
				if len(r.Points) < maxMetricBacktestPoints {
					r.Points = append(r.Points, metricBacktestPoint{Frame: index + 1, SampledAt: Stamp(evPoint.at), EvaluatedAt: Stamp(frame.at), Value: metricPointFloat(evPoint), Disposition: disposition, Compound: evPoint.compound})
				}
				r.PointsTruncated = r.MatchingPoints > len(r.Points)
			}
		}
		var count any
		if err == nil {
			count = len(samples)
		}
		frames = append(frames, Object{"frame": index + 1, "evaluated_at": Stamp(frame.at), "status": status, "validation_code": code, "numeric_sample_count": count, "batch_sha256": HashToken(string(frame.Batch))})
		if err := evaluateGaps(frame.at, index+1); err != nil {
			return nil, err
		}
		last = frame.at
	}
	if err := advanceQuiet(history.end, true); err != nil {
		return nil, err
	}
	if err := evaluateGaps(history.end, 0); err != nil {
		return nil, err
	}
	for i := range results {
		r := &results[i]
		state := r.state
		gap := monitoringProfile(state, "coverage")
		var value any
		if _, ok := state["last_value"]; ok {
			value = state["last_value"]
		}
		r.FinalState = Object{"phase": Str(state, "phase"), "evidence_status": metricEvidenceStatus(state, r.Rule, history.end), "sampled_at": Str(state, "last_sample_at"), "value": value, "breach_since": Str(state, "breach_since"), "recovery_since": Str(state, "recovery_since"), "threshold_firing": Str(state, "alert_id") != "", "gap_phase": Str(gap, "phase"), "gap_status": Str(gap, "status"), "gap_since": Str(gap, "gap_since"), "gap_eligible_at": Str(gap, "eligible_at"), "gap_firing": Str(gap, "alert_id") != ""}
		if r.Rule.CounterRate != nil {
			r.FinalState["counter_rate"] = metricCounterEvidence(state)
		}
		if r.Rule.RateOfChange != nil {
			r.FinalState["rate_of_change"] = metricRateOfChangeEvidenceView(state)
		}
		if r.Rule.EnumState != nil {
			r.FinalState["enum_state"] = Object{"token": Str(state, "last_enum_token"), "state": Str(state, "last_enum_state")}
		}
		if r.Rule.Compound != nil {
			r.FinalState["compound"] = state["compound_evidence"]
		}
	}
	return Object{"starts_at": history.StartsAt, "ends_at": history.EndsAt, "initial_state": "unobserved", "scheduler_model": "ideal_boundary_ingest_first_on_equal_clock", "frame_count": len(frames), "supplied_numeric_fields": history.samples, "frames": frames, "rules": results, "event_limit_per_rule": maxMetricBacktestEvents, "point_limit_per_rule": maxMetricBacktestPoints}, nil
}

func (s *Server) backtestMetricConditions(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if r.URL.RawQuery != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		problem(w, 400, "invalid_request", "Supply exact JSON backtest inputs without query parameters.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxMetricBacktestBody+1))
	var body struct {
		RulesJSON      string `json:"rules_json"`
		DefinitionHash string `json:"collector_definition_hash"`
		HistoryJSON    string `json:"history_json"`
	}
	if err != nil || len(raw) > maxMetricBacktestBody || !utf8.Valid(raw) || !telemetryQueryKeys(raw, "rules_json", "collector_definition_hash", "history_json") || evidence.Strict(raw, &body) != nil || !inventoryHash.MatchString(body.DefinitionHash) || body.RulesJSON == "" || body.HistoryJSON == "" {
		problem(w, 400, "invalid_request", "Supply exact rules_json, collector_definition_hash and history_json; outer JSON is bounded to 2 MiB.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current collector version.")
		return
	}
	var source, definition, asset Object
	var rules []MetricConditionRule
	var history metricHistory
	var snapshot time.Time
	var invalid error
	// Snapshot and final export both recheck current session and transactional
	// membership/binding. Bounded replay runs outside the database transaction.
	check := func(capture bool) bool {
		current, m, ok := s.scope(w, r, "engineer")
		if !ok {
			return false
		}
		if current.ID != p.ID {
			problem(w, 401, "unauthenticated", "Backtest session changed.")
			return false
		}
		err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
			member, err := t.triageMembership(r.Context(), current)
			if err != nil {
				return err
			}
			if !allowed(member, "engineer") {
				return ErrNotFound
			}
			row, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
			if err != nil {
				return err
			}
			def, bound, err := t.conditionBinding(r.Context(), row, &member)
			if err != nil {
				return err
			}
			if Num(row, "version") != expected || Str(def, "definition_hash") != body.DefinitionHash {
				return ErrConflict
			}
			if capture {
				rules, err = parseMetricConditions(body.RulesJSON, Str(def, "template"))
				if err != nil {
					invalid = err
					return err
				}
				history, err = parseMetricHistory(body.HistoryJSON, t.now)
				if err != nil {
					invalid = err
					return err
				}
				source, definition, asset, snapshot = Clone(row), Clone(def), Clone(bound), t.now
			} else if !time.Unix(0, history.end.UnixNano()).Equal(history.end) || history.end.After(t.now) || string(Marshal(def)) != string(Marshal(definition)) || Str(bound, "source_id") != Str(asset, "source_id") || Str(bound, "site") != Str(asset, "site") {
				return ErrConflict
			}
			return nil
		})
		if err != nil {
			if invalid != nil {
				problem(w, 400, "invalid_backtest", invalid.Error())
			} else {
				failure(w, err)
			}
			return false
		}
		return true
	}
	if !check(true) {
		return
	}
	result, err := runMetricBacktest(r.Context(), history, rules, r.PathValue("ws"), source, definition)
	if err != nil {
		failure(w, err)
		return
	}
	if !check(false) {
		return
	}
	canonical := string(Marshal(rules))
	for key, value := range (Object{"backtest_kind": "numeric-policy-backtest-v1", "workspace_id": r.PathValue("ws"), "connector_id": Str(source, "id"), "connector_version": expected, "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "site": Str(asset, "site"), "collector_definition_hash": body.DefinitionHash, "template": Str(definition, "template"), "as_of": Stamp(snapshot), "rules_json_sha256": HashToken(body.RulesJSON), "rules_json_bytes": len(body.RulesJSON), "canonical_rules_json": canonical, "canonical_rules_sha256": HashToken(canonical), "history_json_sha256": HashToken(body.HistoryJSON), "history_json_bytes": len(body.HistoryJSON), "policy_status": "not_proposed", "evaluation_status": "simulation_only", "source_evidence_status": "operator_supplied_unverified", "operational_changes": false, "measurement_note": "Private replay uses the live numeric and evidence-gap state machines with operator-supplied receipt clocks, unobserved initial state and an ideal continuously active scheduler; ingestion precedes scheduling on equal clocks. Semantically invalid ingress frames are disclosed and do not advance numeric state. Durable rate/cardinality admission is not attempted or simulated; a normalization pass does not establish that the batch would be admitted. This does not reproduce actual transport, queue scheduling, workspace pauses, maintenance, classification, page delivery or existing alert state. Source authenticity, units, counter meaning, device/service health and commissioning remain unverified. No policy, detector, coverage, alert, audit, job, store, idempotency cache or paging records changed."}) {
		result[key] = value
	}
	respond(w, 200, result)
}
