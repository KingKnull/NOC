package platform

import (
	"context"
	"encoding/json"
	"time"
)

// Disabled policies retain their compact explicit representation, preventing
// canonical approval from expanding a valid submitted definition past its cap.
type MetricGapAlarmPolicy CoverageAlarmPolicy

func (p MetricGapAlarmPolicy) MarshalJSON() ([]byte, error) {
	if !p.Enabled {
		return json.Marshal(Object{"enabled": false})
	}
	return json.Marshal(CoverageAlarmPolicy(p))
}

func metricOrigin(alert Object) bool {
	return Str(alert, "origin") == "metric_condition" || Str(alert, "origin") == "metric_coverage"
}

func metricGapRules(source Object) ([]MetricConditionRule, error) {
	policy := monitoringProfile(source, "condition_policy")
	if Str(source, "kind") != "telegraf" || Str(policy, "state") != "active" || Str(source, "state") == "disabled" {
		return nil, nil
	}
	rules, err := parseMetricConditions(string(Marshal(policy["rules"])), Str(monitoringProfile(source, "collector_config"), "template"))
	if err != nil {
		return nil, err
	}
	enabled := []MetricConditionRule{}
	for _, rule := range rules {
		if rule.GapAlarm != nil && rule.GapAlarm.Enabled {
			enabled = append(enabled, rule)
		}
	}
	return enabled, nil
}

// Share the durable asset due queue with stream coverage. Never postpone its
// existing deadline when numeric policy or ordinary profiles are approved.
func (t *Tx) scheduleMetricCoverage(ctx context.Context, source, asset Object) error {
	rules, err := metricGapRules(source)
	if err != nil {
		return err
	}
	if len(rules) == 0 || Str(monitoringProfile(source, "condition_policy"), "asset_id") != Str(asset, "id") {
		return nil
	}
	return t.setCoverageDue(ctx, Str(asset, "id"), t.now, true)
}

func metricEvidenceStatus(state Object, rule MetricConditionRule, now time.Time) string {
	trust := Str(state, "trust_state")
	if trust == "" {
		return "unobserved"
	}
	if trust != "current" {
		return trust
	}
	at, err := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
	if err != nil {
		return "invalid_clock"
	}
	if at.After(now) {
		return "future_clock"
	}
	if now.Sub(at) > time.Duration(rule.MaxAgeSeconds)*time.Second {
		return "stale"
	}
	return "current"
}

func (t *Tx) fireMetricCoverage(ctx context.Context, source, asset, policy Object, rule MetricConditionRule, state, gap Object) error {
	alert := NewObject(t.now, Object{"asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": Str(asset, "site"), "service": Str(asset, "service"), "connector_id": Str(source, "id"), "condition_key": "noc:metric-gap:" + rule.Key, "occurrence_id": "noc:metric-gap:" + ID(), "origin": "metric_coverage", "state": "firing", "state_version": 1, "severity": rule.GapAlarm.Severity, "source_severity": rule.GapAlarm.Severity, "acknowledged": false, "owner": "", "observed_at": Stamp(t.now), "received_at": Stamp(t.now), "summary": "Numeric evidence unavailable: " + rule.Name + " / " + Str(asset, "name"), "condition_policy_hash": Str(policy, "definition_hash"), "condition_policy_revision": Num(policy, "revision"), "condition_evaluation_state": "active", "routing": "active", "timeline": []any{}, "evidence": Object{"meaning": "Fresh trustworthy evidence for this approved numeric series is unavailable; this does not prove a device outage or numeric threshold breach.", "rule": rule, "gap_since": gap["gap_since"], "eligible_at": gap["eligible_at"], "coverage_state": gap["status"], "last_trusted_sample_at": Str(state, "last_sample_at"), "last_trusted_sample_hash": Str(state, "last_sample_hash"), "policy_hash": Str(policy, "definition_hash"), "collector_definition_hash": Str(policy, "collector_definition_hash")}})
	policies, err := t.All(ctx, "policies")
	if err != nil {
		return err
	}
	classifyAlert(alert, policies, t.now)
	windows, err := t.All(ctx, "maintenance")
	if err != nil {
		return err
	}
	for _, window := range windows {
		if Str(window, "asset_id") == Str(asset, "id") && maintenanceActive(window, t.now) {
			alert["routing"], alert["maintenance_id"] = "maintenance_suppressed", Str(window, "id")
			break
		}
	}
	if err := t.Put(ctx, "alerts", alert, 0); err != nil {
		return err
	}
	gap["alert_id"], gap["sample_at_fire"], gap["sample_hash_at_fire"] = Str(alert, "id"), Str(state, "last_sample_at"), Str(state, "last_sample_hash")
	after, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
	field := "rejected_sample_at"
	if Str(gap, "status") == "stale" || Str(gap, "status") == "unobserved" {
		field = "gap_since"
	}
	raw := Str(state, field)
	if field == "gap_since" {
		raw = Str(gap, field)
	}
	if at, e := time.Parse(time.RFC3339Nano, raw); e == nil && at.After(after) {
		after = at
	}
	gap["recovery_sample_after"] = Stamp(after)

	if Str(alert, "routing") == "active" {
		notice := notificationIntent(t.now, alert)
		if err := t.configureNotice(ctx, notice); err != nil {
			return err
		}
		if err := t.Put(ctx, "notifications", notice, 0); err != nil {
			return err
		}
		if err := t.Change(ctx, "notifications", Str(notice, "id"), Str(asset, "site")); err != nil {
			return err
		}
	}
	if err := t.Audit(ctx, "metric-coverage-worker", "metric.coverage_firing", Str(alert, "id"), metricState(alert["evidence"])); err != nil {
		return err
	}
	return t.Change(ctx, "alerts", Str(alert, "id"), Str(asset, "site"))
}

// Only the ingestion path calls recovery, after accepting a genuinely new,
// fresh ordered point. Clock rollback or an old stored/replayed value cannot
// let the scheduler manufacture restored evidence.
func (t *Tx) recoverMetricCoverage(ctx context.Context, source, asset, policy Object, rule MetricConditionRule, state Object, point conditionPoint) error {
	gap := monitoringProfile(state, "coverage")
	id := Str(gap, "alert_id")
	if id == "" {
		return nil
	}
	watermark, _ := time.Parse(time.RFC3339Nano, Str(gap, "recovery_sample_after"))
	if !point.at.After(watermark) || point.identity == Str(gap, "sample_hash_at_fire") {
		return nil
	}
	alert, err := t.Get(ctx, "alerts", id)
	if err != nil {
		return err
	}
	if Str(alert, "origin") != "metric_coverage" || Str(alert, "condition_key") != "noc:metric-gap:"+rule.Key || Str(alert, "connector_id") != Str(source, "id") || Str(alert, "asset_id") != Str(asset, "id") || Str(alert, "site") != Str(asset, "site") || Str(alert, "condition_policy_hash") != Str(policy, "definition_hash") || Str(alert, "condition_evaluation_state") != "active" || Str(alert, "state") != "firing" {
		return ErrConflict
	}
	alert["state"], alert["state_version"], alert["observed_at"], alert["recovered_at"] = "recovered", Num(alert, "state_version")+1, Stamp(point.at), Stamp(t.now)
	alert["recovery_reason"], alert["recovery_evidence"] = "fresh_numeric_evidence", Object{"meaning": "New fresh trustworthy evidence arrived for this numeric series; its threshold condition and device/service availability remain independent.", "rule": rule, "sampled_at": Stamp(point.at), "sample_hash": point.identity, "value": point.value, "policy_hash": Str(policy, "definition_hash")}
	timeline, _ := alert["timeline"].([]any)
	alert["timeline"] = append(timeline, Object{"action": "New fresh numeric evidence accepted", "author": "metric-detector", "at": Stamp(t.now), "audience": "operational", "sampled_at": Stamp(point.at)})
	if err := t.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
		return err
	}
	if err := t.Audit(ctx, "metric-detector", "metric.coverage_recovered", id, metricState(alert["recovery_evidence"])); err != nil {
		return err
	}
	if err := t.Change(ctx, "alerts", id, Str(asset, "site")); err != nil {
		return err
	}
	gap["last_alert_id"] = id
	delete(gap, "alert_id")
	delete(gap, "gap_since")
	delete(gap, "eligible_at")
	gap["status"], gap["phase"] = "current", "current"
	state["coverage"] = gap
	return nil
}

func (t *Tx) evaluateMetricCoverage(ctx context.Context, source, asset Object) (time.Time, bool, bool, error) {
	rules, err := metricGapRules(source)
	if err != nil {
		return time.Time{}, false, false, err
	}
	if len(rules) == 0 || Str(monitoringProfile(source, "condition_policy"), "asset_id") != Str(asset, "id") {
		return time.Time{}, false, false, nil
	}
	definition, bound, err := t.conditionBinding(ctx, source, nil)
	if err != nil {
		return time.Time{}, false, false, err
	}
	policy := monitoringProfile(source, "condition_policy")
	if Str(policy, "definition_hash") != metricConditionHash(policy) || Str(policy, "collector_definition_hash") != Str(definition, "definition_hash") || Str(bound, "id") != Str(asset, "id") || Str(policy, "source_asset_id") != Str(asset, "source_id") || Str(policy, "site") != Str(asset, "site") {
		return time.Time{}, false, false, ErrConflict
	}
	approved, err := time.Parse(time.RFC3339Nano, Str(policy, "approved_at"))
	if err != nil || approved.After(t.now) {
		return time.Time{}, false, false, ErrConflict
	}
	workspace, err := t.Workspace(ctx)
	if err != nil {
		return time.Time{}, false, false, err
	}
	resumed, _ := time.Parse(time.RFC3339Nano, Str(workspace, "updated_at"))
	states := monitoringProfile(source, "condition_states")
	if states == nil {
		states = Object{}
	}
	next := t.now.Add(time.Minute)
	changed := false
	for _, rule := range rules {
		state := metricState(states[rule.Key])
		gap := monitoringProfile(state, "coverage")
		if gap == nil {
			gap = Object{}
		}
		previous := Clone(gap)
		status := metricEvidenceStatus(state, rule, t.now)
		lastEval, _ := time.Parse(time.RFC3339Nano, Str(gap, "last_evaluated_at"))
		if status == "current" {
			// A firing gap requires new ingestion, even if a changed wall clock makes
			// an older value look fresh. Leave its original lost-evidence cycle intact.
			if Str(gap, "alert_id") == "" {
				delete(gap, "gap_since")
				delete(gap, "eligible_at")
				gap["phase"] = "current"
			} else {
				gap["phase"] = "awaiting_new_evidence"
			}
			at, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
			next = minTime(next, at.Add(time.Duration(rule.MaxAgeSeconds)*time.Second).Add(time.Nanosecond))
		} else {
			since, e := time.Parse(time.RFC3339Nano, Str(gap, "gap_since"))
			if e != nil {
				since = approved
				if status == "stale" {
					at, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
					since = at.Add(time.Duration(rule.MaxAgeSeconds) * time.Second).Add(time.Nanosecond)
				} else if status != "unobserved" {
					since = t.now
					if at, e := time.Parse(time.RFC3339Nano, Str(state, "rejected_at")); e == nil && !at.After(t.now) {
						since = at
					}
				}
			}
			if lastEval.Before(resumed) && Str(gap, "alert_id") == "" && resumed.After(since) {
				since = resumed
			}
			if since.Before(approved) {
				since = approved
			}
			gap["gap_since"] = Stamp(since)
			eligible := since.Add(time.Duration(rule.GapAlarm.DelaySeconds) * time.Second)
			grace := approved.Add(time.Duration(rule.GapAlarm.InitialGraceSeconds) * time.Second)
			if grace.After(eligible) {
				eligible = grace
			}
			gap["eligible_at"] = Stamp(eligible)
			gap["phase"] = "pending_gap"
			gap["status"] = status
			if Str(gap, "alert_id") != "" {
				gap["phase"] = "firing"
			} else if !t.now.Before(eligible) {
				if err := t.fireMetricCoverage(ctx, source, asset, policy, rule, state, gap); err != nil {
					return time.Time{}, false, false, err
				}
				gap["phase"] = "firing"
			} else {
				next = minTime(next, eligible)
			}
		}
		gap["status"], gap["last_evaluated_at"] = status, Stamp(t.now)
		if string(Marshal(previous)) != string(Marshal(gap)) {
			changed = true
		}
		if Str(previous, "status") != status || Str(previous, "phase") != Str(gap, "phase") || Str(previous, "gap_since") != Str(gap, "gap_since") || Str(previous, "eligible_at") != Str(gap, "eligible_at") {
			if err := t.Audit(ctx, "metric-coverage-worker", "metric.coverage_evaluated", Str(source, "id"), Object{"rule_key": rule.Key, "policy_hash": Str(policy, "definition_hash"), "status": status, "phase": Str(gap, "phase"), "gap_since": Str(gap, "gap_since"), "eligible_at": Str(gap, "eligible_at")}); err != nil {
				return time.Time{}, false, false, err
			}
		}
		state["coverage"] = gap
		states[rule.Key] = state
	}
	source["condition_states"] = states
	if !next.After(t.now) {
		next = t.now.Add(time.Millisecond)
	}
	return next, true, changed, nil
}

func (t *Tx) evaluateMetricCoverageForAsset(ctx context.Context, asset Object) (time.Time, bool, error) {
	id := Str(asset, "connector_id")
	if id == "" {
		return time.Time{}, false, nil
	}
	source, err := t.Get(ctx, "connectors", id)
	if err != nil {
		return time.Time{}, false, err
	}
	next, enabled, changed, err := t.evaluateMetricCoverage(ctx, source, asset)
	if err != nil {
		return time.Time{}, false, err
	}
	if changed {
		if err := t.Put(ctx, "connectors", source, Num(source, "version")); err != nil {
			return time.Time{}, false, err
		}
		if err := t.Change(ctx, "connectors", id, Str(source, "site")); err != nil {
			return time.Time{}, false, err
		}
	}
	return next, enabled, nil
}

// Keep decoding explicit on the worker path; no unreviewed default gap alarm.
func metricGapJSON(raw json.RawMessage) (*MetricGapAlarmPolicy, error) {
	if string(raw) == "null" {
		return nil, ErrConflict
	}
	policy, err := parseCoverageAlarm(string(raw))
	if err != nil {
		return nil, err
	}
	normalized := MetricGapAlarmPolicy(policy)
	return &normalized, nil
}
