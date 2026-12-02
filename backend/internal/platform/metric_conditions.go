package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const maxMetricConditions = 30

type MetricConditionRule struct {
	Key             string                   `json:"key"`
	Name            string                   `json:"name"`
	Measurement     string                   `json:"measurement"`
	Field           string                   `json:"field"`
	IdentityTags    map[string]string        `json:"identity_tags"`
	Unit            string                   `json:"unit"`
	Direction       string                   `json:"direction"`
	FireThreshold   float64                  `json:"fire_threshold"`
	ClearThreshold  float64                  `json:"clear_threshold"`
	FireSeconds     int                      `json:"fire_seconds"`
	RecoverySeconds int                      `json:"recovery_seconds"`
	MaxAgeSeconds   int                      `json:"max_age_seconds"`
	Severity        string                    `json:"severity"`
	GapAlarm        *MetricGapAlarmPolicy     `json:"gap_alarm,omitempty"`
	CounterRate     *MetricCounterRatePolicy  `json:"counter_rate,omitempty"`
	RateOfChange    *MetricRateOfChangePolicy `json:"rate_of_change,omitempty"`
	EnumState       *MetricEnumStatePolicy    `json:"enum_state,omitempty"`
	Compound        *MetricCompoundPolicy     `json:"compound,omitempty"`
}

func conditionIdentityTag(key string) bool {
	return telemetryTagAllow[key] && key != "result" && key != "status_code" && key != "rcode" && key != "verification"
}
func parseMetricConditions(text, template string) ([]MetricConditionRule, error) {
	if len(text) > 16000 {
		return nil, fmt.Errorf("invalid condition definition size; maximum 16000 bytes")
	}
	var exact []json.RawMessage
	if !utf8.ValidString(text) || evidence.Strict([]byte(text), &exact) != nil {
		return nil, fmt.Errorf("invalid unambiguous numeric rule JSON")
	}
	// Presence is significant: omitted zero-valued thresholds/delays must not
	// silently become an approved immediate alarm or recovery policy.
	var entries []json.RawMessage
	d := json.NewDecoder(strings.NewReader(text))
	if d.Decode(&entries) != nil || len(entries) < 1 || len(entries) > maxMetricConditions {
		return nil, fmt.Errorf("invalid conditions; supply 1–30 explicit rule definitions")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid conditions JSON")
	}
	rules := []MetricConditionRule{}
	seen := map[string]bool{}
	for _, entry := range entries {
		var fields map[string]json.RawMessage
		if json.Unmarshal(entry, &fields) != nil || fields == nil {
			return nil, fmt.Errorf("invalid condition rule")
		}
		allowed := map[string]bool{"gap_alarm": true, "counter_rate": true, "rate_of_change": true, "enum_state": true, "compound": true}
		for _, key := range []string{"key", "name", "measurement", "field", "identity_tags", "unit", "direction", "fire_threshold", "clear_threshold", "fire_seconds", "recovery_seconds", "max_age_seconds", "severity"} {
			allowed[key] = true
			if raw, ok := fields[key]; !ok || string(raw) == "null" {
				return nil, fmt.Errorf("required condition field %s is missing", key)
			}
		}
		for key := range fields {
			if !allowed[key] {
				return nil, fmt.Errorf("invalid condition field %s", key)
			}
		}
		hasEnum, hasCompound := fields["enum_state"] != nil, fields["compound"] != nil
		var rule MetricConditionRule
		d := json.NewDecoder(strings.NewReader(string(entry)))
		d.DisallowUnknownFields()
		if d.Decode(&rule) != nil || !telemetryName.MatchString(rule.Key) || seen[rule.Key] || strings.TrimSpace(rule.Name) == "" || utf8.RuneCountInString(rule.Name) > 128 || strings.TrimSpace(rule.Unit) == "" || utf8.RuneCountInString(rule.Unit) > 32 || !telemetryName.MatchString(rule.Measurement) || !telemetryName.MatchString(rule.Field) || strings.HasPrefix(rule.Measurement, "internal_") || (!hasCompound && !metricForTemplate(template, rule.Measurement)) || rule.IdentityTags == nil || len(rule.IdentityTags) > 32 {
			return nil, fmt.Errorf("invalid condition identity, measurement, field, name or unit")
		}
		for key, value := range rule.IdentityTags {
			if !conditionIdentityTag(key) || value == "" || len(value) > 256 || strings.ContainsAny(value, "\r\n\x00") {
				return nil, fmt.Errorf("invalid condition resource tags; use exact retained identity tags, excluding result/status_code")
			}
		}
		if math.IsNaN(rule.FireThreshold) || math.IsInf(rule.FireThreshold, 0) || math.IsNaN(rule.ClearThreshold) || math.IsInf(rule.ClearThreshold, 0) || rule.FireSeconds < 0 || rule.FireSeconds > 86400 || rule.RecoverySeconds < 0 || rule.RecoverySeconds > 86400 || rule.MaxAgeSeconds < 60 || rule.MaxAgeSeconds > 86400 || (rule.Severity != "warning" && rule.Severity != "major" && rule.Severity != "critical") {
			return nil, fmt.Errorf("invalid condition thresholds, hysteresis, delays, freshness or severity")
		}
		switch {
		case hasCompound:
			if hasEnum || rule.Direction != "compound" || rule.Measurement != "compound" || rule.Field != "compound" || len(rule.IdentityTags) != 0 || rule.FireThreshold != 0 || rule.ClearThreshold != 0 {
				return nil, fmt.Errorf("compound rules require direction=compound, measurement=compound, field=compound, empty identity_tags, and zero thresholds")
			}
		case hasEnum:
			if rule.Direction != "enum" || rule.FireThreshold != 0 || rule.ClearThreshold != 0 {
				return nil, fmt.Errorf("enum_state rules require direction=enum and zero numeric thresholds")
			}
		default:
			if (rule.Direction != "above" && rule.Direction != "below") || (rule.Direction == "above" && rule.ClearThreshold >= rule.FireThreshold) || (rule.Direction == "below" && rule.ClearThreshold <= rule.FireThreshold) {
				return nil, fmt.Errorf("invalid condition thresholds, hysteresis, delays, freshness or severity")
			}
		}
		if raw, supplied := fields["gap_alarm"]; supplied {
			policy, err := metricGapJSON(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid numeric gap alarm policy: %w", err)
			}
			if hasCompound && policy.Enabled {
				return nil, fmt.Errorf("compound rules inherit leaf gap alarms and cannot enable gap_alarm directly")
			}
			rule.GapAlarm = policy
		}
		if raw, supplied := fields["counter_rate"]; supplied {
			if hasEnum || hasCompound {
				return nil, fmt.Errorf("counter_rate cannot be combined with enum_state or compound")
			}
			policy, err := parseMetricCounterRate(raw)
			if err != nil || rule.FireThreshold < 0 || rule.ClearThreshold < 0 {
				return nil, fmt.Errorf("invalid explicit monotonic counter rate policy or negative rate thresholds")
			}
			rule.CounterRate = policy
		}
		if raw, supplied := fields["rate_of_change"]; supplied {
			if rule.CounterRate != nil || hasEnum || hasCompound {
				return nil, fmt.Errorf("rate_of_change cannot be combined with counter_rate, enum_state, or compound")
			}
			policy, err := parseMetricRateOfChange(raw)
			if err != nil {
				return nil, err
			}
			if policy.Mode == "absolute" && (rule.FireThreshold < 0 || rule.ClearThreshold < 0) {
				return nil, fmt.Errorf("absolute rate_of_change requires nonnegative thresholds")
			}
			rule.RateOfChange = policy
		}
		if raw, supplied := fields["enum_state"]; supplied {
			policy, err := parseMetricEnumState(raw)
			if err != nil {
				return nil, err
			}
			rule.EnumState = policy
		}
		if raw, supplied := fields["compound"]; supplied {
			policy, err := parseMetricCompound(raw)
			if err != nil {
				return nil, err
			}
			rule.Compound = policy
		}
		seen[rule.Key] = true
		rules = append(rules, rule)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].Key < rules[j].Key })
	if err := validateCompoundDependencies(rules); err != nil {
		return nil, err
	}
	if len(Marshal(rules)) > 16000 {
		return nil, fmt.Errorf("invalid canonical condition definition size; maximum 16000 bytes")
	}
	return rules, nil
}
func metricConditionHash(policy Object) string {
	definition := Object{}
	for _, key := range []string{"rules", "collector_definition_hash", "asset_id", "source_asset_id", "site", "revision", "requested_by", "requested_at", "reason", "qualification_evidence"} {
		definition[key] = policy[key]
	}
	// Canonicalize typed rules and persisted map rules identically.
	var canonical Object
	if json.Unmarshal(Marshal(definition), &canonical) != nil {
		return ""
	}
	return HashToken(string(Marshal(canonical)))
}
func (t *Tx) conditionBinding(ctx context.Context, source Object, m *Membership) (Object, Object, error) {
	if Str(source, "kind") != "telegraf" || Str(source, "state") == "disabled" {
		return nil, nil, ErrConflict
	}
	definition := monitoringProfile(source, "collector_config")
	if len(definition) == 0 || Str(definition, "definition_hash") != collectorDefinitionHash(definition) {
		return nil, nil, ErrConflict
	}
	asset, err := t.Get(ctx, "assets", Str(definition, "asset_id"))
	if err != nil {
		return nil, nil, err
	}
	if Str(asset, "connector_id") != Str(source, "id") || Str(asset, "source_id") != Str(definition, "source_asset_id") || Str(asset, "site") != Str(source, "site") || (m != nil && (!visible(*m, source) || !visible(*m, asset))) {
		return nil, nil, ErrNotFound
	}
	return definition, asset, nil
}
func conditionPolicyVisible(m Membership, policy Object) bool {
	return len(policy) == 0 || visible(m, policy)
}
func (t *Tx) conditionReplayAuthority(ctx context.Context, source Object, p Principal, m Membership, action string, body Object) error {
	definition, asset, err := t.conditionBinding(ctx, source, &m)
	if err != nil {
		return err
	}
	policy, candidate := monitoringProfile(source, "condition_policy"), monitoringProfile(source, "condition_candidate")
	if !conditionPolicyVisible(m, policy) || !conditionPolicyVisible(m, candidate) {
		return ErrNotFound
	}
	if action == "condition-propose" && Str(body, "collector_definition_hash") != Str(definition, "definition_hash") {
		return ErrConflict
	}
	if action == "condition-retire" {
		if Str(body, "definition_hash") != Str(policy, "definition_hash") || Str(policy, "definition_hash") != metricConditionHash(policy) || (Str(policy, "state") != "active" && Str(policy, "state") != "retired") {
			return ErrConflict
		}
	}
	if action == "condition-approve" {
		selected := candidate
		if len(selected) == 0 {
			selected = policy
		}
		if Str(selected, "requested_by") == p.ID {
			return ErrSeparation
		}
		if Str(selected, "definition_hash") != metricConditionHash(selected) || Str(selected, "asset_id") != Str(asset, "id") || Str(selected, "source_asset_id") != Str(asset, "source_id") || Str(selected, "site") != Str(asset, "site") || Str(body, "definition_hash") != Str(selected, "definition_hash") || Str(selected, "collector_definition_hash") != Str(definition, "definition_hash") || Str(selected, "state") == "retired" {
			return ErrConflict
		}
	}
	return nil
}
func (t *Tx) configureMetricConditions(ctx context.Context, source Object, p Principal, m Membership, action string, body Object) error {
	definition, asset, err := t.conditionBinding(ctx, source, &m)
	if err != nil {
		return err
	}
	current := monitoringProfile(source, "condition_policy")
	if action == "condition-propose" {
		if required(body, "rules_json", "collector_definition_hash", "reason", "qualification_evidence") != nil || utf8.RuneCountInString(Str(body, "reason")) > 4000 || utf8.RuneCountInString(Str(body, "qualification_evidence")) > 4000 || Str(body, "collector_definition_hash") != Str(definition, "definition_hash") {
			return fmt.Errorf("invalid condition proposal; current collector hash, reason and series/failure/recovery qualification evidence are required")
		}
		rules, err := parseMetricConditions(Str(body, "rules_json"), Str(definition, "template"))
		if err != nil {
			return err
		}
		candidate := Object{"rules": rules, "collector_definition_hash": Str(definition, "definition_hash"), "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "site": Str(asset, "site"), "revision": Num(current, "revision") + 1, "requested_by": p.ID, "requested_at": Stamp(t.now), "reason": Str(body, "reason"), "qualification_evidence": Str(body, "qualification_evidence"), "state": "draft"}
		candidate["definition_hash"] = metricConditionHash(candidate)
		source["condition_candidate"] = candidate
		return t.Audit(ctx, p.Name, "conditions.proposed", Str(source, "id"), candidate)
	}
	if action == "condition-retire" {
		if required(body, "definition_hash", "reason") != nil || utf8.RuneCountInString(Str(body, "reason")) > 4000 || Str(current, "state") != "active" || Str(body, "definition_hash") != Str(current, "definition_hash") {
			return ErrConflict
		}
		return t.retireMetricConditions(ctx, source, p.Name, Str(body, "reason"), &m)
	}
	candidate := monitoringProfile(source, "condition_candidate")
	if len(candidate) == 0 {
		return ErrConflict
	}
	if Str(candidate, "requested_by") == p.ID {
		return ErrSeparation
	}
	if Str(body, "definition_hash") != Str(candidate, "definition_hash") || Str(candidate, "definition_hash") != metricConditionHash(candidate) || Str(candidate, "collector_definition_hash") != Str(definition, "definition_hash") || Str(candidate, "asset_id") != Str(asset, "id") || Str(candidate, "source_asset_id") != Str(asset, "source_id") || Str(candidate, "site") != Str(asset, "site") {
		return ErrConflict
	}
	if _, err := parseMetricConditions(string(Marshal(candidate["rules"])), Str(definition, "template")); err != nil {
		return err
	}
	if err := t.retireMetricConditions(ctx, source, p.Name, "condition_policy_replaced", &m); err != nil {
		return err
	}
	candidate["state"], candidate["approved_by"], candidate["approved_at"] = "active", p.ID, Stamp(t.now)
	source["condition_policy"], source["condition_states"] = candidate, Object{}
	if err := t.scheduleMetricCoverage(ctx, source, asset); err != nil {
		return err
	}
	delete(source, "condition_candidate")
	return t.Audit(ctx, p.Name, "conditions.approved", Str(source, "id"), candidate)
}

// Retirement fences future unsent paging through routing, while retaining the
// last observed fault. It must not manufacture a healthy numeric observation.
func (t *Tx) retireMetricConditions(ctx context.Context, source Object, actor, reason string, m *Membership) error {
	policy := monitoringProfile(source, "condition_policy")
	if Str(policy, "state") != "active" {
		return nil
	}
	if m != nil && !conditionPolicyVisible(*m, policy) {
		return ErrNotFound
	}
	if Str(policy, "definition_hash") != metricConditionHash(policy) {
		return ErrConflict
	}
	states := monitoringProfile(source, "condition_states")
	keys := make([]string, 0, len(states))
	for key := range states {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		state := metricState(states[key])
		for _, cycle := range []Object{state, monitoringProfile(state, "coverage")} {
			if id := Str(cycle, "alert_id"); id != "" {
				alert, err := t.Get(ctx, "alerts", id)
				if err != nil {
					return err
				}
				if !metricOrigin(alert) || Str(alert, "connector_id") != Str(source, "id") || Str(alert, "condition_policy_hash") != Str(policy, "definition_hash") || (m != nil && !visible(*m, alert)) {
					return ErrNotFound
				}
				if Str(alert, "state") == "firing" {
					alert["condition_evaluation_state"], alert["condition_retirement_reason"], alert["routing"] = "retired", reason, "condition_retired"
					timeline, _ := alert["timeline"].([]any)
					alert["timeline"] = append(timeline, Object{"action": "Numeric detector retired; recovery remains unconfirmed", "author": actor, "at": Stamp(t.now), "reason": reason, "audience": "operational"})
					if err := t.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
						return err
					}
					if err := t.Change(ctx, "alerts", id, Str(alert, "site")); err != nil {
						return err
					}
				}
			}
			if cycle != nil {
				cycle["phase"] = "retired"
			}
		}
		state["trust_state"] = "retired"
		states[key] = state
	}
	policy["state"], policy["retired_at"], policy["retirement_reason"] = "retired", Stamp(t.now), reason
	source["condition_policy"], source["condition_states"] = policy, states
	return t.Audit(ctx, actor, "conditions.retired", Str(source, "id"), Object{"policy": policy, "reason": reason})
}
func metricState(raw any) Object {
	switch value := raw.(type) {
	case Object:
		return value
	case map[string]any:
		return Object(value)
	}
	return Object{}
}

type conditionPoint struct {
	at           time.Time
	value        float64
	rawValue     float64
	identity     string
	uncertain    string
	enumToken    string
	enumState    string
	compound     Object
	counterRate  *metricCounterRateEvidence
	rateOfChange *metricRateOfChangeEvidence
}

func conditionPoints(batch TelegrafBatch, rule MetricConditionRule) ([]conditionPoint, error) {
	if rule.Compound != nil {
		return nil, nil
	}
	points := []conditionPoint{}
	for _, metric := range batch.Metrics {
		if metric.Name != rule.Measurement {
			continue
		}
		raw, present := metric.Fields[rule.Field]
		if !present {
			continue
		}
		value, numeric, err := numericTelegrafValue(raw)
		if err != nil {
			return nil, err
		}
		var enumTok string
		var enumOK bool
		if rule.EnumState != nil {
			enumTok, enumOK = metricEnumToken(raw, numeric, value)
		} else if !numeric && rule.CounterRate == nil {
			continue
		}
		tags := map[string]string{}
		unsupported := false
		for key, value := range metric.Tags {
			if conditionIdentityTag(key) {
				tags[key] = value
			}
			if !telemetryTagAllow[key] && key != "noc_config_revision" {
				unsupported = true
			}
		}
		if string(Marshal(tags)) != string(Marshal(rule.IdentityTags)) {
			continue
		}
		point := conditionPoint{at: time.Unix(0, metric.Timestamp).UTC(), value: value, rawValue: value}
		point.identity = HashToken(string(Marshal(Object{"sampled_at": Stamp(point.at), "value": value, "tags": tags, "measurement": metric.Name, "field": rule.Field})))
		if rule.EnumState != nil {
			point.value = 0
			point.enumToken = enumTok
			point.identity = HashToken(string(Marshal(Object{"sampled_at": Stamp(point.at), "enum_token": enumTok, "tags": tags, "measurement": metric.Name, "field": rule.Field})))
			if !enumOK {
				point.uncertain = "invalid_enum_value"
			} else if mapped, mappedOK := rule.EnumState.ValueMap[enumTok]; mappedOK {
				point.enumState = mapped
			} else {
				point.uncertain = "enum_unmapped"
			}
		}
		if rule.RateOfChange != nil {
			point.value = 0 // No rate exists until a second fresh ordered sample arrives.
			point.rateOfChange = &metricRateOfChangeEvidence{
				Status:       "not_evaluated",
				UnitSeconds:  rule.RateOfChange.UnitSeconds,
				Mode:         rule.RateOfChange.Mode,
				CurrentValue: floatPtr(value),
				To:           Stamp(point.at),
			}
		}
		if rule.CounterRate != nil {
			counter, valid := metricCounterToken(raw)
			point.value = 0 // No rate exists until a trusted interval is derived.
			point.counterRate = &metricCounterRateEvidence{Status: "not_evaluated", Counter: counter, To: Stamp(point.at)}
			point.identity = HashToken(string(Marshal(Object{"sampled_at": Stamp(point.at), "counter_token_sha256": HashToken(string(raw)), "tags": tags, "measurement": metric.Name, "field": rule.Field})))
			if !valid {
				point.uncertain = "invalid_counter_value"
			}
		}
		if unsupported {
			point.uncertain = "unsupported_identity_tags"
		}
		points = append(points, point)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].at.Before(points[j].at) })
	for i := 0; i < len(points); {
		end := i + 1
		for end < len(points) && points[end].at.Equal(points[i].at) {
			end++
		}
		if end-i > 1 {
			for j := i; j < end; j++ {
				points[j].uncertain = "ambiguous_series"
			}
		}
		i = end
	}
	return points, nil
}
func (t *Tx) fireMetricCondition(ctx context.Context, source, asset, policy Object, rule MetricConditionRule, state Object, point conditionPoint) error {
	alert := NewObject(t.now, Object{"asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": Str(asset, "site"), "service": Str(asset, "service"), "connector_id": Str(source, "id"), "condition_key": "noc:metric:" + rule.Key, "occurrence_id": "noc:metric:" + ID(), "origin": "metric_condition", "state": "firing", "state_version": 1, "severity": rule.Severity, "source_severity": rule.Severity, "acknowledged": false, "owner": "", "detected_at": Stamp(point.at), "detection_clock": "source_sample", "observed_at": Stamp(point.at), "received_at": Stamp(t.now), "summary": rule.Name + ": " + Str(asset, "name"), "condition_policy_hash": Str(policy, "definition_hash"), "condition_policy_revision": Num(policy, "revision"), "condition_evaluation_state": "active", "routing": "active", "timeline": []any{}, "evidence": Object{"meaning": "An approved numeric condition was observed; this does not establish device or service availability.", "rule": rule, "value": point.value, "sampled_at": Stamp(point.at), "breach_since": state["breach_since"], "policy_hash": Str(policy, "definition_hash"), "collector_definition_hash": Str(policy, "collector_definition_hash")}})
	if point.counterRate != nil {
		metricState(alert["evidence"])["counter_rate"] = *point.counterRate
	}
	if point.rateOfChange != nil {
		metricState(alert["evidence"])["rate_of_change"] = *point.rateOfChange
	}
	if point.enumToken != "" {
		metricState(alert["evidence"])["enum_token"] = point.enumToken
		metricState(alert["evidence"])["enum_state"] = point.enumState
	}
	if point.compound != nil {
		metricState(alert["evidence"])["compound"] = point.compound
	}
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
	state["alert_id"] = Str(alert, "id")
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
	audit := metricPointEvidence(point)
	audit["policy_hash"], audit["rule"] = Str(policy, "definition_hash"), rule
	if err := t.Audit(ctx, "metric-detector", "condition.firing", Str(alert, "id"), audit); err != nil {
		return err
	}
	return t.Change(ctx, "alerts", Str(alert, "id"), Str(asset, "site"))
}
func (t *Tx) recoverMetricCondition(ctx context.Context, state Object, policy Object, rule MetricConditionRule, point conditionPoint) error {
	alert, err := t.Get(ctx, "alerts", Str(state, "alert_id"))
	if err != nil {
		return err
	}
	if Str(alert, "origin") != "metric_condition" || Str(alert, "condition_policy_hash") != Str(policy, "definition_hash") || Str(alert, "condition_evaluation_state") != "active" {
		return ErrConflict
	}
	alert["state"], alert["state_version"], alert["observed_at"], alert["recovered_at"] = "recovered", Num(alert, "state_version")+1, Stamp(point.at), Stamp(t.now)
	alert["recovery_reason"], alert["recovery_evidence"] = "approved_numeric_clear", Object{"rule": rule, "value": point.value, "sampled_at": Stamp(point.at), "recovery_since": state["recovery_since"], "policy_hash": Str(policy, "definition_hash")}
	if point.counterRate != nil {
		alert["recovery_evidence"].(Object)["counter_rate"] = *point.counterRate
	}
	if point.rateOfChange != nil {
		alert["recovery_evidence"].(Object)["rate_of_change"] = *point.rateOfChange
	}
	if point.enumToken != "" {
		alert["recovery_evidence"].(Object)["enum_token"] = point.enumToken
		alert["recovery_evidence"].(Object)["enum_state"] = point.enumState
	}
	if point.compound != nil {
		alert["recovery_evidence"].(Object)["compound"] = point.compound
	}
	timeline, _ := alert["timeline"].([]any)
	alert["timeline"] = append(timeline, Object{"action": "Numeric clear observed for the approved recovery window", "author": "metric-detector", "at": Stamp(t.now), "audience": "operational", "evidence": fmt.Sprintf("%g %s sampled at %s", point.value, rule.Unit, Stamp(point.at))})
	if err := t.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
		return err
	}
	if err := t.Audit(ctx, "metric-detector", "condition.recovered", Str(alert, "id"), alert["recovery_evidence"].(Object)); err != nil {
		return err
	}
	if err := t.Change(ctx, "alerts", Str(alert, "id"), Str(alert, "site")); err != nil {
		return err
	}
	state["last_alert_id"] = state["alert_id"]
	delete(state, "alert_id")
	return nil
}

func (t *Tx) evaluateMetricConditions(ctx context.Context, source Object, batch TelegrafBatch) (bool, error) {
	policy := monitoringProfile(source, "condition_policy")
	if Str(policy, "state") != "active" {
		return false, nil
	}
	definition, asset, err := t.conditionBinding(ctx, source, nil)
	if err != nil {
		return false, err
	}
	if Str(policy, "definition_hash") != metricConditionHash(policy) || Str(policy, "collector_definition_hash") != Str(definition, "definition_hash") || Str(policy, "asset_id") != Str(asset, "id") || Str(policy, "source_asset_id") != Str(asset, "source_id") || Str(policy, "site") != Str(asset, "site") {
		return false, ErrConflict
	}
	rules, err := parseMetricConditions(string(Marshal(policy["rules"])), Str(definition, "template"))
	if err != nil {
		return false, err
	}
	approvedAt, err := time.Parse(time.RFC3339Nano, Str(policy, "approved_at"))
	if err != nil {
		return false, ErrConflict
	}
	states := monitoringProfile(source, "condition_states")
	if states == nil {
		states = Object{}
	}
	changed := false
	byKey := make(map[string]MetricConditionRule, len(rules))
	for _, rule := range rules {
		byKey[rule.Key] = rule
		if rule.Compound != nil {
			continue
		}
		points, err := conditionPoints(batch, rule)
		if err != nil {
			return false, err
		}
		state := metricState(states[rule.Key])
		for _, point := range points {
			_, pointChanged, err := advanceMetricCondition(rule, state, &point, approvedAt, t.now, metricConditionEffects{
				accept: func(point conditionPoint) error {
					return t.recoverMetricCoverage(ctx, source, asset, policy, rule, state, point)
				},
				reject: func(point conditionPoint, reason string) error {
					return t.Audit(ctx, "metric-detector", "condition.evidence_rejected", Str(source, "id"), Object{"policy_hash": Str(policy, "definition_hash"), "rule_key": rule.Key, "sample_hash": point.identity, "sampled_at": Stamp(point.at), "reason": reason})
				},
				fire: func(point conditionPoint) error {
					return t.fireMetricCondition(ctx, source, asset, policy, rule, state, point)
				},
				clear: func(point conditionPoint) error { return t.recoverMetricCondition(ctx, state, policy, rule, point) },
			})
			if err != nil {
				return false, err
			}
			changed = changed || pointChanged
		}
		if len(state) > 0 {
			states[rule.Key] = state
		}
	}
	for _, rule := range rules {
		if rule.Compound == nil {
			continue
		}
		_, compChanged, err := advanceCompoundMetricCondition(rule, byKey, states, approvedAt, t.now, metricConditionEffects{
			accept: func(point conditionPoint) error { return nil },
			reject: func(point conditionPoint, reason string) error {
				return t.Audit(ctx, "metric-detector", "condition.evidence_rejected", Str(source, "id"), Object{"policy_hash": Str(policy, "definition_hash"), "rule_key": rule.Key, "sample_hash": point.identity, "sampled_at": Stamp(point.at), "reason": reason})
			},
			fire: func(point conditionPoint) error {
				return t.fireMetricCondition(ctx, source, asset, policy, rule, metricState(states[rule.Key]), point)
			},
			clear: func(point conditionPoint) error {
				return t.recoverMetricCondition(ctx, metricState(states[rule.Key]), policy, rule, point)
			},
		})
		if err != nil {
			return false, err
		}
		changed = changed || compChanged
	}
	source["condition_states"] = states
	next, enabled, gapChanged, err := t.evaluateMetricCoverage(ctx, source, asset)
	if err != nil {
		return false, err
	}
	if enabled {
		if err := t.setCoverageDue(ctx, Str(asset, "id"), next, true); err != nil {
			return false, err
		}
	}
	return changed || gapChanged, nil
}

func (t *Tx) reconcileRetiredCondition(ctx context.Context, alert Object, p Principal, m Membership, body Object) error {
	if !visible(m, alert) || !metricOrigin(alert) || Str(alert, "condition_evaluation_state") != "retired" || Str(alert, "state") != "firing" {
		return ErrNotFound
	}
	if required(body, "evidence") != nil || utf8.RuneCountInString(Str(body, "evidence")) > 4000 {
		return fmt.Errorf("invalid retired-condition validation evidence")
	}
	alert["state"], alert["state_version"], alert["condition_evaluation_state"] = "recovered", Num(alert, "state_version")+1, "operator_validated"
	alert["recovered_at"], alert["operator_validated_at"], alert["operator_validated_by"], alert["recovery_reason"] = Stamp(t.now), Stamp(t.now), p.ID, "operator_validation_after_detector_retirement"
	meaning := "Operator assessment after detector retirement; no fresh numeric clear was observed."
	if Str(alert, "origin") == "metric_coverage" {
		meaning = "Operator assessment after evidence-detector retirement; no new fresh numeric evidence was observed."
	}
	alert["recovery_evidence"] = Object{"meaning": meaning, "evidence": Str(body, "evidence"), "actor_id": p.ID, "at": Stamp(t.now)}
	timeline, _ := alert["timeline"].([]any)
	alert["timeline"] = append(timeline, Object{"action": "Retired condition reconciled by operator validation", "author": p.Name, "actor_id": p.ID, "at": Stamp(t.now), "audience": "operational", "evidence": Str(body, "evidence")})
	return t.Audit(ctx, p.Name, "condition.operator_validated", Str(alert, "id"), alert["recovery_evidence"].(Object))
}

func (s *Server) metricConditionContext(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "Condition evidence uses the current collector and scope.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		source, err := t.Get(ctx, "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, source) || Str(source, "kind") != "telegraf" {
			return ErrNotFound
		}
		policy, candidate := monitoringProfile(source, "condition_policy"), monitoringProfile(source, "condition_candidate")
		if !conditionPolicyVisible(m, policy) || !conditionPolicyVisible(m, candidate) {
			return ErrNotFound
		}
		workspace, err := t.Workspace(ctx)
		if err != nil {
			return err
		}
		status := "not_configured"
		if len(policy) > 0 {
			status = Str(policy, "state")
		}
		if Str(workspace, "state") != "active" {
			status = "workspace_inactive"
		}
		definition := monitoringProfile(source, "collector_config")
		if Str(policy, "state") == "active" {
			if _, _, err := t.conditionBinding(ctx, source, &m); err != nil {
				return err
			}
			if Str(policy, "definition_hash") != metricConditionHash(policy) {
				return ErrConflict
			}
			if Str(policy, "collector_definition_hash") != Str(definition, "definition_hash") {
				status = "configuration_changed"
			}
		}
		rules := []MetricConditionRule{}
		if len(policy) > 0 {
			if err := json.Unmarshal(Marshal(policy["rules"]), &rules); err != nil || len(rules) > maxMetricConditions {
				return ErrConflict
			}
		}
		states := monitoringProfile(source, "condition_states")
		items := []Object{}
		for _, rule := range rules {
			state := metricState(states[rule.Key])
			trust := Str(state, "trust_state")
			if trust == "" {
				trust = "unobserved"
			}
			at, err := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
			if trust == "current" && (err != nil || at.After(t.now) || t.now.Sub(at) > time.Duration(rule.MaxAgeSeconds)*time.Second) {
				trust = "stale"
			}
			if status != "active" {
				trust = status
			}
			var value any
			if _, ok := state["last_value"]; ok {
				value = state["last_value"]
			}
			phase := Str(state, "phase")
			if phase == "" {
				phase = "unobserved"
			}
			item := Object{"rule": rule, "phase": phase, "trust_state": trust, "sampled_at": Str(state, "last_sample_at"), "value": value, "breach_since": Str(state, "breach_since"), "recovery_since": Str(state, "recovery_since")}
			if rule.CounterRate != nil {
				item["counter_rate"] = metricCounterEvidence(state)
			}
			if rule.RateOfChange != nil {
				item["rate_of_change"] = metricRateOfChangeEvidenceView(state)
			}
			if rule.EnumState != nil {
				item["enum_state"] = Object{"token": Str(state, "last_enum_token"), "state": Str(state, "last_enum_state")}
			}
			if rule.Compound != nil {
				item["compound"] = state["compound_evidence"]
			}
			if id := Str(state, "alert_id"); id != "" {
				alert, err := t.Get(ctx, "alerts", id)
				if err != nil {
					return err
				}
				if !visible(m, alert) {
					return ErrNotFound
				}
				item["alert_id"] = id
			}
			if rule.GapAlarm != nil {
				gap := monitoringProfile(state, "coverage")
				phase := Str(gap, "phase")
				if phase == "" {
					phase = "awaiting_evaluation"
				}
				status := metricEvidenceStatus(state, rule, t.now)
				if Str(gap, "status") != status && Str(gap, "alert_id") == "" {
					phase = "awaiting_evaluation"
				}
				if !rule.GapAlarm.Enabled {
					phase, status = "disabled", "disabled"
				}
				if Str(policy, "state") != "active" {
					phase, status = Str(policy, "state"), Str(policy, "state")
				}
				if Str(workspace, "state") != "active" {
					phase, status = "workspace_inactive", "workspace_inactive"
				}
				coverage := Object{"enabled": rule.GapAlarm.Enabled, "phase": phase, "status": status, "gap_since": Str(gap, "gap_since"), "eligible_at": Str(gap, "eligible_at"), "last_evaluated_at": Str(gap, "last_evaluated_at")}
				if id := Str(gap, "alert_id"); id != "" {
					alert, err := t.Get(ctx, "alerts", id)
					if err != nil {
						return err
					}
					if !visible(m, alert) {
						return ErrNotFound
					}
					if Str(alert, "origin") != "metric_coverage" || Str(alert, "condition_key") != "noc:metric-gap:"+rule.Key || Str(alert, "condition_policy_hash") != Str(policy, "definition_hash") || Str(alert, "connector_id") != Str(source, "id") || Str(alert, "asset_id") != Str(policy, "asset_id") || Str(alert, "site") != Str(policy, "site") {
						return ErrConflict
					}
					coverage["alert_id"] = id
				}
				item["coverage"] = coverage
			}
			items = append(items, item)
		}
		out = Object{"workspace_id": m.ID, "connector_id": Str(source, "id"), "connector_version": Num(source, "version"), "as_of": Stamp(t.now), "evaluation_status": status, "policy": Object{"definition_hash": Str(policy, "definition_hash"), "revision": Num(policy, "revision"), "collector_definition_hash": Str(policy, "collector_definition_hash"), "approved_at": Str(policy, "approved_at")}, "items": items, "limit": maxMetricConditions, "measurement_note": "Numeric conditions describe sampled evidence, not device/service availability. Exact resource identity, fresh ordered samples and approved hysteresis/delays are required; missing or untrusted selected values remain unknown and can raise a separately approved evidence-gap alarm."}
		if len(candidate) > 0 && allowed(m, "engineer") {
			out["candidate"] = candidate
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
