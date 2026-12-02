package platform

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"noc.local/platform/internal/evidence"
)

// MetricRateOfChangePolicy computes rate of change per unit_seconds from
// consecutive fresh, ordered numeric samples of a single gauge series.
type MetricRateOfChangePolicy struct {
	UnitSeconds int64  `json:"unit_seconds"`
	Mode        string `json:"mode"` // "signed" or "absolute"
}

type metricRateOfChangeEvidence struct {
	Status              string   `json:"status"`
	UnitSeconds         int64    `json:"unit_seconds"`
	Mode                string   `json:"mode"`
	CurrentValue        *float64 `json:"current_value"`
	PreviousValue       *float64 `json:"previous_value"`
	From                string   `json:"from"`
	To                  string   `json:"to"`
	IntervalNanoseconds string   `json:"interval_nanoseconds"`
	Delta               *float64 `json:"delta"`
	Rate                *float64 `json:"rate"`
}

func parseMetricRateOfChange(raw []byte) (*MetricRateOfChangePolicy, error) {
	var policy MetricRateOfChangePolicy
	if !exactTelemetryKeys(raw, "unit_seconds", "mode") || evidence.Strict(raw, &policy) != nil ||
		policy.UnitSeconds < 1 || policy.UnitSeconds > 86400 || (policy.Mode != "signed" && policy.Mode != "absolute") {
		return nil, fmt.Errorf("rate_of_change requires unit_seconds (1-86400) and mode ('signed' or 'absolute')")
	}
	return &policy, nil
}

func floatPtr(v float64) *float64 {
	copyVal := v
	return &copyVal
}

func deriveMetricRateOfChange(rule MetricConditionRule, state Object, point *conditionPoint, last time.Time) (string, error) {
	proof := point.rateOfChange
	if proof == nil || proof.CurrentValue == nil {
		return "", ErrConflict
	}
	rawPrev, present := state["rate_raw_value"]
	if !present {
		if Str(state, "trust_state") == "current" {
			return "", ErrConflict
		}
		proof.Status = "rate_baseline"
		return proof.Status, nil
	}
	prev, ok := rawPrev.(float64)
	if !ok || math.IsNaN(prev) || math.IsInf(prev, 0) || last.IsZero() || !point.at.After(last) || Str(state, "last_sample_hash") == "" {
		return "", ErrConflict
	}
	proof.PreviousValue, proof.From = floatPtr(prev), Stamp(last)
	interval := point.at.Sub(last)
	proof.IntervalNanoseconds = strconv.FormatInt(interval.Nanoseconds(), 10)
	if interval > time.Duration(rule.MaxAgeSeconds)*time.Second {
		proof.Status = "rate_gap"
		return proof.Status, nil
	}
	delta := *proof.CurrentValue - prev
	dtSeconds := interval.Seconds()
	rate := (delta * float64(rule.RateOfChange.UnitSeconds)) / dtSeconds
	if rule.RateOfChange.Mode == "absolute" {
		rate = math.Abs(rate)
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) || math.IsNaN(rate) || math.IsInf(rate, 0) {
		proof.Status = "rate_invalid"
		return proof.Status, nil
	}
	proof.Delta = floatPtr(delta)
	proof.Rate = floatPtr(rate)
	proof.Status = "derived"
	point.value = rate
	return "", nil
}

func metricRateOfChangeEvidenceView(state Object) any {
	if raw, ok := state["rate_of_change_evidence"]; ok {
		var proof metricRateOfChangeEvidence
		if json.Unmarshal(Marshal(raw), &proof) == nil {
			return proof
		}
	}
	return nil
}
