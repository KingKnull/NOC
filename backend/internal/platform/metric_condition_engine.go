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
	rejected, _ := time.Parse(time.RFC3339Nano, Str(state, "rejected_sample_at"))
	if point.at.Before(approvedAt) {
		return "before_policy_start", false, nil
	}
	// Delayed telemetry is not an error, but it is also not evidence about the
	// current moment: a sample older than the last accepted one cannot refresh
	// sustained breach/recovery and must never revive a cleared condition. It is
	// therefore rejected *and recorded*, because a silently dropped sample is
	// indistinguishable from a sample that never arrived - and those are different
	// facts an operator has to be able to tell apart.
	if point.at.Before(last) {
		return recordLateMetricSample("out_of_order", point, effects)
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
	// An exact replay cannot remove uncertainty or refresh sustained evidence. It
	// is recorded rather than dropped for the same reason as a delayed sample: the
	// operator must be able to see that the collector re-sent this, and a replay
	// must never be able to move `last_sample_at` forward.
	if reason == "" && point.at.Equal(last) && point.identity == Str(state, "last_sample_hash") {
		return recordLateMetricSample("exact_replay", point, effects)
	}
	// A sample at or below a rejected watermark is refused even though it is newer
	// than the last accepted sample: the detector already refused to trust this
	// stretch of time, and accepting a later point inside it would quietly
	// resurrect the evidence the rejection withdrew. Like the other rejections it
	// is recorded once, not dropped - but, like them, it is only recorded: it is
	// not new evidence about being untrustworthy, so it must not reset the
	// accepted-evidence timers a second time.
	if reason == "" && !rejected.IsZero() && !point.at.After(rejected) {
		return recordLateMetricSample("rejected_watermark", point, effects)
	}
	if reason != "" {
		return rejectMetricCondition(rule, state, point, now, reason, rejected, effects)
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
	if rule.RateOfChange != nil {
		baseline, err := deriveMetricRateOfChange(rule, state, point, last)
		if err != nil {
			return "", false, err
		}
		state["rate_raw_value"] = point.rawValue
		state["rate_of_change_evidence"] = *point.rateOfChange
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
	if rule.EnumState != nil {
		breach, clear := evaluateEnumTransition(rule, state, point)
		if _, err := applyConditionHysteresis(rule, state, *point, breach, clear, effects); err != nil {
			return "", false, err
		}
		return "accepted", true, nil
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
	if _, err := applyConditionHysteresis(rule, state, *point, breach, clear, effects); err != nil {
		return "", false, err
	}
	return "accepted", true, nil
}

func applyConditionHysteresis(rule MetricConditionRule, state Object, point conditionPoint, breach, clear bool, effects metricConditionEffects) (bool, error) {
	changed := false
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
				if err := effects.fire(point); err != nil {
					return false, err
				}
				state["phase"] = "firing"
				changed = true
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
			if err := effects.clear(point); err != nil {
				return false, err
			}
			state["phase"] = "normal"
			delete(state, "breach_since")
			delete(state, "recovery_since")
			changed = true
		}
	}
	return changed, nil
}

// recordRejection writes the sampled-state part of a rejection. It never touches
// the accepted watermark, and an exact repeat of the same rejection is
// de-duplicated so a collector retrying a rejected batch cannot grow the audit
// without bound.
func recordRejection(state Object, point *conditionPoint, now time.Time, reason string, rejected time.Time) bool {
	if Str(state, "last_rejection_hash") == point.identity && Str(state, "trust_state") == reason {
		return false
	}
	state["trust_state"], state["last_rejection_hash"], state["rejected_at"] = reason, point.identity, Stamp(now)
	// Only a sample that is not merely wrong about the clock contributes to the
	// rejected watermark: a future-dated sample must not lift the watermark above
	// real evidence.
	if reason != "future_clock" && point.at.After(rejected) {
		state["rejected_sample_at"] = Stamp(point.at)
	}
	return true
}

// recordLateMetricSample records a sample that arrived too late to be evidence:
// delayed, a duplicate replay, or inside a stretch the detector already refused.
//
// It deliberately does not touch sampled state. `trust_state` is a verdict about
// the evidence the detector is currently relying on, not a log of recent traffic,
// so overwriting it with "out_of_order" would replace a real trust verdict with a
// transport observation - and a replay that overwrote it could erase a recorded
// uncertainty, which is the opposite of what a replay is allowed to do. Refreshing
// nothing is also the whole point: a late sample must not advance `last_sample_at`,
// must not refresh `breach_since` or `recovery_since`, and must not reset a counter
// baseline. The counter-rate tests assert sampled state stays byte-identical across
// a replay for exactly that reason.
//
// What changes is the durable evidence: an audit record naming the sample and the
// reason. Before this the live path answered 204 and left nothing behind, so a
// delayed sample that was thrown away looked exactly like a sample that never
// arrived - and for an operator those are different facts. Ingress already keeps a
// receipt per attempt; this keeps the detector's own refusal next to it.
func recordLateMetricSample(reason string, point *conditionPoint, effects metricConditionEffects) (string, bool, error) {
	if err := effects.reject(*point, reason); err != nil {
		return "", false, err
	}
	return reason, false, nil
}

// rejectMetricCondition records one untrusted sample - one whose own content
// contradicts the detector, such as uncertainty, a future clock or a conflicting
// value for an instant already accepted.
//
// Two rules matter here:
//
//  1. A rejection never advances `last_sample_at`. If it did, a rejected sample
//     could push the accepted watermark forward and make the next genuine sample
//     look out of order.
//  2. A rejection withdraws `breach_since` and `recovery_since`. Both are claims
//     about a continuous run of evidence, and the run just proved it contained
//     something that cannot be trusted, so the run has to start again.
func rejectMetricCondition(rule MetricConditionRule, state Object, point *conditionPoint,
	now time.Time, reason string, rejected time.Time, effects metricConditionEffects) (string, bool, error) {
	if !recordRejection(state, point, now, reason, rejected) {
		return "duplicate_rejection", false, nil
	}
	delete(state, "breach_since")
	delete(state, "recovery_since")
	if rule.CounterRate != nil {
		if point.counterRate == nil {
			return "", false, ErrConflict
		}
		// A rejected sample leaves no counter baseline: the next accepted sample
		// starts a fresh rate window instead of being differenced against a sample
		// the detector refused.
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
