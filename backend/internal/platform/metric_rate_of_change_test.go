package platform

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func rateOfChangeRule(mode string, unitSeconds int64, fire, clear float64) Object {
	return Object{
		"key":              "mem_rate",
		"name":             "Memory consumption rate of change",
		"measurement":      "mem",
		"field":            "used_percent",
		"identity_tags":    Object{"host": "host-1"},
		"unit":             "pct/min",
		"direction":        "above",
		"fire_threshold":   fire,
		"clear_threshold":  clear,
		"fire_seconds":     0,
		"recovery_seconds": 0,
		"max_age_seconds":  120,
		"severity":         "major",
		"rate_of_change": Object{
			"unit_seconds": unitSeconds,
			"mode":         mode,
		},
	}
}

func TestRateOfChangeValidationAndMutualExclusion(t *testing.T) {
	if _, err := parseMetricConditions(string(Marshal([]Object{rateOfChangeRule("signed", 60, 5, 1)})), "host_linux"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMetricConditions(string(Marshal([]Object{rateOfChangeRule("absolute", 60, -1, -2)})), "host_linux"); err == nil {
		t.Fatal("negative thresholds allowed for absolute rate_of_change")
	}
	if _, err := parseMetricConditions(string(Marshal([]Object{rateOfChangeRule("invalid", 60, 5, 1)})), "host_linux"); err == nil {
		t.Fatal("unknown rate_of_change mode accepted")
	}
	both := rateOfChangeRule("signed", 60, 5, 1)
	both["counter_rate"] = Object{"scale_numerator": 1, "scale_denominator": 1}
	if _, err := parseMetricConditions(string(Marshal([]Object{both})), "host_linux"); err == nil {
		t.Fatal("counter_rate and rate_of_change allowed together")
	}
}

func TestRateOfChangeLiveFiringRecoveryAndGap(t *testing.T) {
	f := newFixture(t)
	f.s.Telemetry = &testTelemetryStore{}
	connector, definition, _ := f.metricConditionSetup(t, "host_linux", []Object{rateOfChangeRule("signed", 60, 10, 2)})

	sendSample := func(at time.Time, value float64) int {
		t.Helper()
		f.store.Clock = func() time.Time { return at }
		batch := Object{
			"metrics": []Object{
				{
					"name":      "mem",
					"tags":      Object{"host": "host-1", "noc_config_revision": Str(definition, "definition_hash")},
					"fields":    Object{"used_percent": value},
					"timestamp": at.UnixNano(),
				},
			},
		}
		return f.sendTelegraf(t, connector, batch).Code
	}

	t0 := f.now
	// Sample 1 establishes baseline only; never fires or exposes derived value.
	if code := sendSample(t0, 40); code != 204 {
		t.Fatalf("baseline ingest failed: %d", code)
	}
	ctxResp := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(connector, "id")+"/conditions", nil, 0, true)
	if ctxResp.Code != 200 {
		t.Fatal(ctxResp.Code, ctxResp.Body.String())
	}
	items := objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "trust_state") != "rate_baseline" || items[0]["value"] != nil {
		t.Fatalf("expected rate_baseline with null value, got %+v", items[0])
	}

	// Sample 2 (+30s, +10 pct => +20 pct/min) breaches threshold 10.
	if code := sendSample(t0.Add(30*time.Second), 50); code != 204 {
		t.Fatalf("breach ingest failed: %d", code)
	}
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(connector, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "alert_id") == "" {
		t.Fatalf("expected firing rate-of-change alert, got %+v", items[0])
	}
	if rate, ok := items[0]["value"].(float64); !ok || math.Abs(rate-20.0) > 1e-6 {
		t.Fatalf("expected derived rate 20.0 pct/min, got %v", items[0]["value"])
	}

	// Stale interval (+300s > max_age_seconds 120) produces rate_gap and must NOT clear firing alert.
	if code := sendSample(t0.Add(330*time.Second), 50); code != 204 {
		t.Fatalf("gap ingest failed: %d", code)
	}
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(connector, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "trust_state") != "rate_gap" {
		t.Fatalf("expected firing preserved with rate_gap, got %+v", items[0])
	}

	// Fresh sample (+360s, +0.5 pct over 30s => +1.0 pct/min <= clear 2) clears alert.
	if code := sendSample(t0.Add(360*time.Second), 50.5); code != 204 {
		t.Fatalf("clear ingest failed: %d", code)
	}
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(connector, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "normal" || Str(items[0], "alert_id") != "" {
		t.Fatalf("expected cleared normal state, got %+v", items[0])
	}
}

func TestRateOfChangeAbsoluteAndBacktestParity(t *testing.T) {
	f := newFixture(t)
	f.s.Telemetry = &testTelemetryStore{}
	connector, definition, _ := f.metricConditionSetup(t, "host_linux", []Object{rateOfChangeRule("absolute", 60, 10, 2)})
	t0 := f.now
	f.store.Clock = func() time.Time { return t0.Add(3 * time.Minute) }

	history := Object{
		"format":        "numeric-policy-history-v1",
		"initial_state": "unobserved",
		"starts_at":     Stamp(t0),
		"ends_at":       Stamp(t0.Add(3 * time.Minute)),
		"frames": []Object{
			{
				"evaluated_at": Stamp(t0.Add(30 * time.Second)),
				"batch": Object{"metrics": []Object{{
					"name": "mem", "tags": Object{"host": "host-1", "noc_config_revision": Str(definition, "definition_hash")},
					"fields": Object{"used_percent": 80}, "timestamp": t0.Add(30 * time.Second).UnixNano(),
				}}},
			},
			{
				"evaluated_at": Stamp(t0.Add(60 * time.Second)),
				"batch": Object{"metrics": []Object{{
					"name": "mem", "tags": Object{"host": "host-1", "noc_config_revision": Str(definition, "definition_hash")},
					"fields": Object{"used_percent": 65}, "timestamp": t0.Add(60 * time.Second).UnixNano(),
				}}},
			},
			{
				"evaluated_at": Stamp(t0.Add(120 * time.Second)),
				"batch": Object{"metrics": []Object{{
					"name": "mem", "tags": Object{"host": "host-1", "noc_config_revision": Str(definition, "definition_hash")},
					"fields": Object{"used_percent": 65}, "timestamp": t0.Add(120 * time.Second).UnixNano(),
				}}},
			},
		},
	}
	// Drop of 15 in 30s => absolute rate 30 pct/min (fires >=10), then 0 pct/min over 60s (clears <=2).
	res := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(connector, "id")+"/condition-backtest", Object{
		"rules_json":                string(Marshal([]Object{rateOfChangeRule("absolute", 60, 10, 2)})),
		"collector_definition_hash": Str(definition, "definition_hash"),
		"history_json":              string(Marshal(history)),
	}, Num(connector, "version"), true)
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
