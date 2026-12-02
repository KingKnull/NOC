package platform

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func rateOfChangeRule(mode string, unitSeconds int64, fire, clear float64) MetricConditionRule {
	rule := numericRule()
	rule.Key = "cpu_rate"
	rule.Name = "CPU idle rate of change"
	rule.Unit = "%/min"
	rule.Direction = "above"
	rule.FireThreshold = fire
	rule.ClearThreshold = clear
	rule.FireSeconds = 0
	rule.RecoverySeconds = 0
	rule.MaxAgeSeconds = 120
	rule.Severity = "major"
	rule.RateOfChange = &MetricRateOfChangePolicy{
		UnitSeconds: unitSeconds,
		Mode:        mode,
	}
	return rule
}

func TestRateOfChangeValidationAndMutualExclusion(t *testing.T) {
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{rateOfChangeRule("signed", 60, 5, 1)})), "host_linux"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{rateOfChangeRule("absolute", 60, -1, -2)})), "host_linux"); err == nil {
		t.Fatal("negative thresholds allowed for absolute rate_of_change")
	}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{rateOfChangeRule("invalid", 60, 5, 1)})), "host_linux"); err == nil {
		t.Fatal("unknown rate_of_change mode accepted")
	}
	both := rateOfChangeRule("signed", 60, 5, 1)
	both.CounterRate = &MetricCounterRatePolicy{ScaleNumerator: 1, ScaleDenominator: 1}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{both})), "host_linux"); err == nil {
		t.Fatal("counter_rate and rate_of_change allowed together")
	}
}

func TestRateOfChangeLiveFiringRecoveryAndGap(t *testing.T) {
	f, source, token, now := conditionFixture(t, rateOfChangeRule("signed", 60, 10, 2))

	// Sample 1 establishes baseline only; never fires or exposes derived value.
	conditionSend(t, f, source, token, now, time.Second, 40)
	ctxResp := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	if ctxResp.Code != 200 {
		t.Fatal(ctxResp.Code, ctxResp.Body.String())
	}
	items := objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "trust_state") != "rate_baseline" || items[0]["value"] != nil {
		t.Fatalf("expected rate_baseline with null value, got %+v", items[0])
	}

	// Sample 2 (+30s, +10 pct => +20 pct/min) breaches threshold 10.
	conditionSend(t, f, source, token, now, 30*time.Second, 50)
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "alert_id") == "" {
		t.Fatalf("expected firing rate-of-change alert, got %+v", items[0])
	}
	if rate, ok := items[0]["value"].(float64); !ok || math.Abs(rate-20.0) > 1e-6 {
		t.Fatalf("expected derived rate 20.0 pct/min, got %v", items[0]["value"])
	}

	// Stale interval (+300s > max_age_seconds 120) produces rate_gap and must NOT clear firing alert.
	conditionSend(t, f, source, token, now, 300*time.Second, 50)
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "trust_state") != "rate_gap" {
		t.Fatalf("expected firing preserved with rate_gap, got %+v", items[0])
	}

	// Fresh sample (+30s, +0.5 pct => +1.0 pct/min <= clear 2) clears alert.
	conditionSend(t, f, source, token, now, 30*time.Second, 50.5)
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "normal" || Str(items[0], "alert_id") != "" {
		t.Fatalf("expected cleared normal state, got %+v", items[0])
	}
}

func TestRateOfChangeAbsoluteAndBacktestParity(t *testing.T) {
	rule := rateOfChangeRule("absolute", 60, 10, 2)
	f, source, _, now := conditionFixture(t, rule)
	definition := monitoringProfile(source, "collector_config")
	t0 := *now
	*now = t0.Add(3 * time.Minute)

	makeBatch := func(at time.Time, val float64) Object {
		return Object{"metrics": []Object{{
			"name":      "cpu",
			"tags":      Object{"host": "approved-host", "cpu": "cpu-total", "noc_config_revision": Str(definition, "definition_hash")},
			"fields":    Object{"usage_idle": val},
			"timestamp": at.UnixNano(),
		}}}
	}
	history := Object{
		"format":        "numeric-policy-history-v1",
		"initial_state": "unobserved",
		"starts_at":     Stamp(t0),
		"ends_at":       Stamp(t0.Add(3 * time.Minute)),
		"frames": []Object{
			{"evaluated_at": Stamp(t0.Add(30 * time.Second)), "batch": makeBatch(t0.Add(30*time.Second), 80)},
			{"evaluated_at": Stamp(t0.Add(60 * time.Second)), "batch": makeBatch(t0.Add(60*time.Second), 65)},
			{"evaluated_at": Stamp(t0.Add(120 * time.Second)), "batch": makeBatch(t0.Add(120*time.Second), 65)},
		},
	}
	// Drop of 15 in 30s => absolute rate 30 %/min (fires >=10), then 0 %/min over 60s (clears <=2).
	res := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/condition-backtest", Object{
		"rules_json":                string(Marshal([]MetricConditionRule{rule})),
		"collector_definition_hash": Str(definition, "definition_hash"),
		"history_json":              string(Marshal(history)),
	}, Num(source, "version"), true)
	if res.Code != 200 {
		t.Fatalf("backtest failed: %d %s", res.Code, res.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	rules := objectRows(payload, "rules")
	if Num(rules[0], "threshold_fires") != 1 || Num(rules[0], "threshold_clears") != 1 {
		t.Fatalf("unexpected absolute rate backtest counts: %+v", rules[0])
	}
	if !strings.Contains(res.Body.String(), `"rate_baseline"`) {
		t.Fatal("expected rate_baseline disposition in backtest response")
	}
}
