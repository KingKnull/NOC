package platform

import (
	"math/big"
	"time"
)

// The engine owns sampled state only. Callbacks own live or simulated effects
// and alert identities; live recovery retains its original domain checks.
type metricConditionEffects struct {
	accept func(conditionPoint) error
	reject func(conditionPoint, string) error
	fire   func(conditionPoint) error
	clear  func(conditionPoint) error
}

func advanceMetricCondition(rule MetricConditionRule, state Object, point *conditionPoint, approvedAt, now time.Time, effects metricConditionEffects) (string, bool, error) {
	last, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
	if point.at.Before(approvedAt) {
		return "before_policy_start", false, nil
	}
	if point.at.Before(last) {
		return "out_of_order", false, nil
	}
	reason := point.uncertain
	if point.at.Equal(last) && point.identity != Str(state, "last_sample_hash") {
		reason = "conflicting_sample"
	}
	if point.at.After(now) {
		reason = "future_clock"
	}
	if now.Sub(point.at) > time.Duration(rule.MaxAgeSeconds)*time.Second {
		return "stale", false, nil
	}
	// An exact replay cannot remove uncertainty or refresh sustained evidence.
	if reason == "" && point.at.Equal(last) && point.identity == Str(state, "last_sample_hash") {
		return "exact_replay", false, nil
	}
	rejected, _ := time.Parse(time.RFC3339Nano, Str(state, "rejected_sample_at"))
	if reason == "" && !rejected.IsZero() && !point.at.After(rejected) {
		return "rejected_watermark", false, nil
	}
	if reason != "" {
		if Str(state, "last_rejection_hash") == point.identity && Str(state, "trust_state") == reason {
			return "duplicate_rejection", false, nil
		}
		state["trust_state"], state["last_rejection_hash"], state["rejected_at"] = reason, point.identity, Stamp(now)
		if reason != "future_clock" && point.at.After(rejected) {
			state["rejected_sample_at"] = Stamp(point.at)
		}
		delete(state, "breach_since")
		delete(state, "recovery_since")
		if rule.CounterRate != nil {
			if point.counterRate == nil {
				return "", false, ErrConflict
			}
			delete(state, "counter_value")
			delete(state, "last_value")
			point.counterRate.Status = "rejected"
			state["counter_rate_evidence"] = *point.counterRate
		}
		if err := effects.reject(*point, reason); err != nil {
			return "", false, err
		}
		return reason, true, nil
	}
	var rate *big.Rat
	if rule.CounterRate != nil {
		var baseline string
		var err error
		rate, baseline, err = deriveMetricCounterRate(rule, state, point, last)
		if err != nil {
			return "", false, err
		}
		state["counter_value"] = point.counterRate.Counter
		state["counter_rate_evidence"] = *point.counterRate
		if baseline != "" {
			state["last_sample_at"], state["last_sample_hash"], state["trust_state"] = Stamp(point.at), point.identity, baseline
			delete(state, "last_value")
			state["rejected_at"] = Stamp(now)
			delete(state, "last_rejection_hash")
			delete(state, "breach_since")
			delete(state, "recovery_since")
			if Str(state, "alert_id") == "" {
				state["phase"] = "unobserved"
			} else {
				state["phase"] = "firing"
			}
			return baseline, true, nil
		}
	}
	if !last.IsZero() && point.at.Sub(last) > time.Duration(rule.MaxAgeSeconds)*time.Second {
		delete(state, "breach_since")
		delete(state, "recovery_since")
	}
	state["last_sample_at"], state["last_sample_hash"], state["last_value"], state["trust_state"] = Stamp(point.at), point.identity, point.value, "current"
	delete(state, "last_rejection_hash")
	if err := effects.accept(*point); err != nil {
		return "", false, err
	}
	breach, clear := point.value >= rule.FireThreshold, point.value <= rule.ClearThreshold
	if rule.Direction == "below" {
		breach, clear = point.value <= rule.FireThreshold, point.value >= rule.ClearThreshold
	}
	if rate != nil {
		breach, clear = metricRateThreshold(rate, rule.FireThreshold) >= 0, metricRateThreshold(rate, rule.ClearThreshold) <= 0
		if rule.Direction == "below" {
			breach, clear = metricRateThreshold(rate, rule.FireThreshold) <= 0, metricRateThreshold(rate, rule.ClearThreshold) >= 0
		}
	}
	if Str(state, "alert_id") == "" {
		delete(state, "recovery_since")
		if !breach {
			state["phase"] = "normal"
			delete(state, "breach_since")
		} else {
			since, err := time.Parse(time.RFC3339Nano, Str(state, "breach_since"))
			if err != nil {
				since = point.at
				state["breach_since"] = Stamp(since)
			}
			state["phase"] = "pending_breach"
			if point.at.Sub(since) >= time.Duration(rule.FireSeconds)*time.Second {
				if err := effects.fire(*point); err != nil {
					return "", false, err
				}
				state["phase"] = "firing"
			}
		}
	} else if !clear {
		state["phase"] = "firing"
		delete(state, "recovery_since")
	} else {
		since, err := time.Parse(time.RFC3339Nano, Str(state, "recovery_since"))
		if err != nil {
			since = point.at
			state["recovery_since"] = Stamp(since)
		}
		state["phase"] = "pending_recovery"
		if point.at.Sub(since) >= time.Duration(rule.RecoverySeconds)*time.Second {
			if err := effects.clear(*point); err != nil {
				return "", false, err
			}
			state["phase"] = "normal"
			delete(state, "breach_since")
			delete(state, "recovery_since")
		}
	}
	return "accepted", true, nil
}
