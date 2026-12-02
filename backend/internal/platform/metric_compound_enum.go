package platform

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

// MetricEnumStatePolicy declares a discrete token-to-state mapping for categorical
// or coded metric fields (such as interface oper/admin status or health enums).
// Any token absent from ValueMap resolves as enum_unmapped (unknown) and never clears.
type MetricEnumStatePolicy struct {
	ValueMap    map[string]string `json:"value_map"`
	FireStates  []string          `json:"fire_states"`
	ClearStates []string          `json:"clear_states"`
}

// MetricCompoundPolicy combines multiple sibling non-compound condition keys in
// the same policy using deterministic Kleene 3-valued logic (all, any, at_least).
type MetricCompoundPolicy struct {
	Operator string   `json:"operator"`
	Clauses  []string `json:"clauses"`
	MinTrue  int      `json:"min_true,omitempty"`
}

func parseMetricEnumState(raw json.RawMessage) (*MetricEnumStatePolicy, error) {
	if !telemetryQueryKeys(raw, "value_map", "fire_states", "clear_states") {
		return nil, fmt.Errorf("invalid enum_state fields; supply value_map, fire_states, and clear_states")
	}
	var policy MetricEnumStatePolicy
	if evidence.Strict(raw, &policy) != nil {
		return nil, fmt.Errorf("invalid unambiguous enum_state JSON")
	}
	if len(policy.ValueMap) < 1 || len(policy.ValueMap) > 64 {
		return nil, fmt.Errorf("enum_state requires 1–64 discrete value_map entries")
	}
	validStates := map[string]bool{}
	for token, mapped := range policy.ValueMap {
		if token == "" || len(token) > 64 || strings.TrimSpace(token) != token || strings.ContainsAny(token, "\r\n\x00") || !utf8.ValidString(token) {
			return nil, fmt.Errorf("invalid enum_state token %q", token)
		}
		if !telemetryName.MatchString(mapped) {
			return nil, fmt.Errorf("invalid enum_state target state %q", mapped)
		}
		validStates[mapped] = true
	}
	if len(policy.FireStates) < 1 || len(policy.FireStates) > 32 || len(policy.ClearStates) < 1 || len(policy.ClearStates) > 32 {
		return nil, fmt.Errorf("enum_state requires 1–32 fire_states and 1–32 clear_states")
	}
	fireSeen := map[string]bool{}
	for _, s := range policy.FireStates {
		if !validStates[s] || fireSeen[s] {
			return nil, fmt.Errorf("enum_state fire_states must uniquely reference mapped states")
		}
		fireSeen[s] = true
	}
	clearSeen := map[string]bool{}
	for _, s := range policy.ClearStates {
		if !validStates[s] || clearSeen[s] || fireSeen[s] {
			return nil, fmt.Errorf("enum_state clear_states must uniquely reference mapped states disjoint from fire_states")
		}
		clearSeen[s] = true
	}
	return &policy, nil
}

func parseMetricCompound(raw json.RawMessage) (*MetricCompoundPolicy, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil || !telemetryQueryKeys(raw, "operator", "clauses", "min_true") {
		return nil, fmt.Errorf("invalid compound fields; supply operator, clauses, and optional min_true")
	}
	var policy MetricCompoundPolicy
	if evidence.Strict(raw, &policy) != nil {
		return nil, fmt.Errorf("invalid unambiguous compound policy JSON")
	}
	if policy.Operator != "all" && policy.Operator != "any" && policy.Operator != "at_least" {
		return nil, fmt.Errorf("compound operator must be all, any, or at_least")
	}
	if len(policy.Clauses) < 2 || len(policy.Clauses) > 16 {
		return nil, fmt.Errorf("compound policy requires 2–16 clause condition keys")
	}
	seen := map[string]bool{}
	for _, key := range policy.Clauses {
		if !telemetryName.MatchString(key) || seen[key] {
			return nil, fmt.Errorf("compound clauses must reference unique valid condition keys")
		}
		seen[key] = true
	}
	if policy.Operator == "at_least" {
		if _, supplied := fields["min_true"]; !supplied || policy.MinTrue < 1 || policy.MinTrue > len(policy.Clauses) {
			return nil, fmt.Errorf("at_least compound operator requires min_true between 1 and clause count")
		}
	} else if _, supplied := fields["min_true"]; supplied {
		return nil, fmt.Errorf("min_true is valid only with compound operator at_least")
	}
	return &policy, nil
}

func validateCompoundDependencies(rules []MetricConditionRule) error {
	byKey := make(map[string]MetricConditionRule, len(rules))
	for _, r := range rules {
		byKey[r.Key] = r
	}
	for _, r := range rules {
		if r.Compound == nil {
			continue
		}
		for _, ck := range r.Compound.Clauses {
			if ck == r.Key {
				return fmt.Errorf("compound rule %s cannot reference itself", r.Key)
			}
			target, ok := byKey[ck]
			if !ok {
				return fmt.Errorf("compound rule %s references unknown sibling rule %s", r.Key, ck)
			}
			if target.Compound != nil {
				return fmt.Errorf("compound rule %s cannot reference nested compound rule %s", r.Key, ck)
			}
		}
	}
	return nil
}

func metricEnumToken(raw json.RawMessage, numeric bool, value float64) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", false
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if json.Unmarshal([]byte(trimmed), &s) != nil || s == "" || len(s) > 64 || !utf8.ValidString(s) || strings.ContainsAny(s, "\r\n\x00") {
			return "", false
		}
		return s, true
	}
	if trimmed == "true" || trimmed == "false" {
		return trimmed, true
	}
	if !numeric || math.IsNaN(value) || math.IsInf(value, 0) {
		return "", false
	}
	return strconv.FormatFloat(value, 'f', -1, 64), true
}

func evaluateEnumTransition(rule MetricConditionRule, state Object, point *conditionPoint) (breach bool, clear bool) {
	state["last_enum_token"] = point.enumToken
	state["last_enum_state"] = point.enumState
	return slices.Contains(rule.EnumState.FireStates, point.enumState), slices.Contains(rule.EnumState.ClearStates, point.enumState)
}

func leafCompoundTruth(leaf MetricConditionRule, leafState Object, now time.Time) string {
	if len(leafState) == 0 || metricEvidenceStatus(leafState, leaf, now) != "current" {
		return "unknown"
	}
	phase := Str(leafState, "phase")
	if Str(leafState, "alert_id") != "" || phase == "firing" {
		return "true"
	}
	if phase == "normal" {
		return "false"
	}
	return "unknown"
}

func evaluateKleeneCompound(policy MetricCompoundPolicy, clauses map[string]string) (outcome string, trueCount, falseCount, unknownCount int) {
	for _, key := range policy.Clauses {
		switch clauses[key] {
		case "true":
			trueCount++
		case "false":
			falseCount++
		default:
			unknownCount++
		}
	}
	total := len(policy.Clauses)
	switch policy.Operator {
	case "all":
		if falseCount > 0 {
			return "clear", trueCount, falseCount, unknownCount
		}
		if trueCount == total {
			return "fire", trueCount, falseCount, unknownCount
		}
		return "unknown", trueCount, falseCount, unknownCount
	case "any":
		if trueCount > 0 {
			return "fire", trueCount, falseCount, unknownCount
		}
		if falseCount == total {
			return "clear", trueCount, falseCount, unknownCount
		}
		return "unknown", trueCount, falseCount, unknownCount
	case "at_least":
		if trueCount >= policy.MinTrue {
			return "fire", trueCount, falseCount, unknownCount
		}
		if falseCount > total-policy.MinTrue {
			return "clear", trueCount, falseCount, unknownCount
		}
		return "unknown", trueCount, falseCount, unknownCount
	default:
		return "unknown", trueCount, falseCount, unknownCount
	}
}

func advanceCompoundMetricCondition(rule MetricConditionRule, byKey map[string]MetricConditionRule, states Object, approvedAt, now time.Time, effects metricConditionEffects) (string, bool, error) {
	if rule.Compound == nil {
		return "", false, ErrConflict
	}
	state := metricState(states[rule.Key])
	if now.Before(approvedAt) {
		return "before_policy_start", false, nil
	}
	clauseMap := make(map[string]string, len(rule.Compound.Clauses))
	for _, ck := range rule.Compound.Clauses {
		clauseMap[ck] = leafCompoundTruth(byKey[ck], metricState(states[ck]), now)
	}
	outcome, tc, fc, uc := evaluateKleeneCompound(*rule.Compound, clauseMap)
	ev := Object{
		"operator":      rule.Compound.Operator,
		"clauses":       clauseMap,
		"true_count":    tc,
		"false_count":   fc,
		"unknown_count": uc,
		"outcome":       outcome,
	}
	if rule.Compound.Operator == "at_least" {
		ev["min_true"] = rule.Compound.MinTrue
	}
	state["compound_evidence"] = ev
	point := conditionPoint{
		at:       now,
		value:    float64(tc),
		rawValue: float64(tc),
		compound: ev,
		identity: HashToken(string(Marshal(Object{"evaluated_at": Stamp(now), "compound": ev}))),
	}
	if outcome == "unknown" {
		prevTrust := Str(state, "trust_state")
		delete(state, "breach_since")
		delete(state, "recovery_since")
		state["trust_state"] = "compound_unknown"
		state["rejected_at"] = Stamp(now)
		if Str(state, "alert_id") != "" {
			state["phase"] = "firing"
		} else {
			state["phase"] = "unobserved"
		}
		states[rule.Key] = state
		if prevTrust != "compound_unknown" {
			if err := effects.reject(point, "compound_unknown"); err != nil {
				return "", false, err
			}
			return "compound_unknown", true, nil
		}
		return "compound_unknown", false, nil
	}
	state["last_sample_at"], state["last_sample_hash"], state["last_value"], state["trust_state"] = Stamp(now), point.identity, point.value, "current"
	delete(state, "last_rejection_hash")
	if err := effects.accept(point); err != nil {
		return "", false, err
	}
	changed, err := applyConditionHysteresis(rule, state, point, outcome == "fire", outcome == "clear", effects)
	states[rule.Key] = state
	if err != nil {
		return "", false, err
	}
	_ = changed
	return "accepted", true, nil
}
