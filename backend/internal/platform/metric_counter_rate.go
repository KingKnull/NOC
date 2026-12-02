package platform

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

// Omission preserves the existing gauge rule and its canonical fingerprint.
// Wraps and resets are deliberately not inferred as monotonic increments.
type MetricCounterRatePolicy struct {
	ScaleNumerator   int64 `json:"scale_numerator"`
	ScaleDenominator int64 `json:"scale_denominator"`
}

func parseMetricCounterRate(raw []byte) (*MetricCounterRatePolicy, error) {
	var policy MetricCounterRatePolicy
	if !exactTelemetryKeys(raw, "scale_numerator", "scale_denominator") || evidence.Strict(raw, &policy) != nil ||
		policy.ScaleNumerator < 1 || policy.ScaleNumerator > 1000000000 || policy.ScaleDenominator < 1 || policy.ScaleDenominator > 1000000000 {
		return nil, fmt.Errorf("counter rate requires exact positive integer scale numerator/denominator, at most 1000000000")
	}
	return &policy, nil
}

var metricCounterDecimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,19})$`)

func metricCounterToken(raw []byte) (string, bool) {
	token := strings.TrimSpace(string(raw))
	if !metricCounterDecimal.MatchString(token) {
		return "", false
	}
	if _, err := strconv.ParseUint(token, 10, 64); err != nil {
		return "", false
	}
	return token, true
}

type metricCounterRateEvidence struct {
	Status              string `json:"status"`
	Counter             string `json:"counter"`
	PreviousCounter     string `json:"previous_counter"`
	From                string `json:"from"`
	To                  string `json:"to"`
	IntervalNanoseconds string `json:"interval_nanoseconds"`
	Delta               string `json:"delta"`
	RateExact           string `json:"rate_exact"`
}

func metricPointFloat(point conditionPoint) *float64 {
	if point.counterRate != nil && point.counterRate.Status != "derived" {
		return nil
	}
	if point.rateOfChange != nil && point.rateOfChange.Status != "derived" {
		return nil
	}
	if point.enumToken != "" {
		return nil
	}
	if point.compound != nil && Str(point.compound, "outcome") == "unknown" {
		return nil
	}
	value := point.value
	return &value
}

func metricPointEvidence(point conditionPoint) Object {
	result := Object{"value": point.value, "sampled_at": Stamp(point.at)}
	if point.counterRate != nil {
		result["counter_rate"] = *point.counterRate
		result["value"] = metricPointFloat(point)
	}
	if point.rateOfChange != nil {
		result["rate_of_change"] = *point.rateOfChange
		result["value"] = metricPointFloat(point)
	}
	if point.enumToken != "" {
		result["enum_token"] = point.enumToken
		result["enum_state"] = point.enumState
		result["value"] = nil
	}
	if point.compound != nil {
		result["compound"] = point.compound
	}
	return result
}

// The persisted decimal baseline never passes through a JSON floating number.
// Return an exact rate only for a fresh trusted monotonic source-clock interval.
func deriveMetricCounterRate(rule MetricConditionRule, state Object, point *conditionPoint, last time.Time) (*big.Rat, string, error) {
	proof := point.counterRate
	if proof == nil || proof.Counter == "" {
		return nil, "", ErrConflict
	}
	raw, present := state["counter_value"]
	if !present {
		if Str(state, "trust_state") == "current" {
			return nil, "", ErrConflict
		}
		proof.Status = "counter_baseline"
		return nil, proof.Status, nil
	}
	previous, valid := raw.(string)
	if _, good := metricCounterToken([]byte(previous)); !valid || !good || last.IsZero() || !point.at.After(last) || Str(state, "last_sample_hash") == "" {
		return nil, "", ErrConflict
	}
	proof.PreviousCounter, proof.From = previous, Stamp(last)
	interval := point.at.Sub(last).Nanoseconds()
	proof.IntervalNanoseconds = strconv.FormatInt(interval, 10)
	if point.at.Sub(last) > time.Duration(rule.MaxAgeSeconds)*time.Second {
		proof.Status = "counter_gap"
		return nil, proof.Status, nil
	}
	prior, _ := new(big.Int).SetString(previous, 10)
	current, _ := new(big.Int).SetString(proof.Counter, 10)
	if current.Cmp(prior) < 0 {
		proof.Status = "counter_reset"
		return nil, proof.Status, nil
	}
	delta := new(big.Int).Sub(current, prior)
	proof.Delta = delta.String()
	numerator := new(big.Int).Mul(delta, big.NewInt(1000000000))
	numerator.Mul(numerator, big.NewInt(rule.CounterRate.ScaleNumerator))
	denominator := new(big.Int).Mul(big.NewInt(interval), big.NewInt(rule.CounterRate.ScaleDenominator))
	rate := new(big.Rat).SetFrac(numerator, denominator)
	proof.RateExact, proof.Status = rate.RatString(), "derived"
	point.value, _ = rate.Float64() // Display only; threshold decisions stay exact.
	return rate, "", nil
}

func metricRateThreshold(rate *big.Rat, threshold float64) int {
	// Compare to the canonical decimal threshold approved by the existing parser.
	boundary, ok := new(big.Rat).SetString(strconv.FormatFloat(threshold, 'g', -1, 64))
	if !ok {
		panic("validated finite numeric threshold unavailable")
	}
	return rate.Cmp(boundary)
}

// Typed and restored map evidence are projected identically by the live API.
func metricCounterEvidence(state Object) any {
	if raw, ok := state["counter_rate_evidence"]; ok {
		var proof metricCounterRateEvidence
		if json.Unmarshal(Marshal(raw), &proof) == nil {
			return proof
		}
	}
	return nil
}
