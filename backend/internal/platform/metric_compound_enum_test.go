package platform

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func enumHostRule() MetricConditionRule {
	return MetricConditionRule{
		Key:             "link_oper",
		Name:            "Interface operational enum",
		Measurement:     "cpu",
		Field:           "oper_code",
		IdentityTags:    map[string]string{"host": "approved-host", "cpu": "cpu-total"},
		Unit:            "state",
		Direction:       "enum",
		FireThreshold:   0,
		ClearThreshold:  0,
		FireSeconds:     0,
		RecoverySeconds: 0,
		MaxAgeSeconds:   180,
		Severity:        "critical",
		EnumState: &MetricEnumStatePolicy{
			ValueMap: map[string]string{
				"1":    "up",
				"2":    "down",
				"3":    "testing",
				"5":    "dormant",
				"down": "down",
				"up":   "up",
			},
			FireStates:  []string{"down", "testing"},
			ClearStates: []string{"up"},
		},
	}
}

func multiConditionFixture(t *testing.T, rules []MetricConditionRule) (*fixture, Object, string, *time.Time) {
	t.Helper()
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	body := Object{
		"rules_json":                string(Marshal(rules)),
		"collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"),
		"reason":                    "Approve enum and compound telemetry rules",
		"qualification_evidence":    "Exact series identity tags and Kleene truth transitions verified",
	}
	source = conditionAction(t, f, source, "condition-propose", body)
	other := f.coverage(t)
	restore := f.asUser(t, other)
	source = conditionAction(t, f, source, "condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")})
	restore()
	f.s.Telemetry = &testTelemetryStore{}
	return f, source, token, &now
}

func TestEnumAndCompoundRuleValidation(t *testing.T) {
	validEnum := enumHostRule()
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{validEnum})), "host_linux"); err != nil {
		t.Fatal(err)
	}

	overlap := enumHostRule()
	overlap.EnumState.ClearStates = []string{"up", "down"}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{overlap})), "host_linux"); err == nil {
		t.Fatal("overlapping fire_states and clear_states allowed")
	}

	unmappedFire := enumHostRule()
	unmappedFire.EnumState.FireStates = []string{"unknown_code"}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{unmappedFire})), "host_linux"); err == nil {
		t.Fatal("unmapped fire_state accepted")
	}

	leafA := numericRule()
	leafA.Key = "cpu_low"
	leafA.FireSeconds, leafA.RecoverySeconds = 0, 0
	leafB := enumHostRule()
	leafB.Key = "cpu_state"
	comp := MetricConditionRule{
		Key:          "comp_all",
		Name:         "Compound CPU fault",
		Measurement:  "compound",
		Field:        "compound",
		IdentityTags: map[string]string{},
		Unit:         "clauses",
		Direction:    "compound",
		MaxAgeSeconds: 180,
		Severity:     "critical",
		Compound: &MetricCompoundPolicy{
			Operator: "all",
			Clauses:  []string{"cpu_low", "cpu_state"},
		},
	}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{leafA, leafB, comp})), "host_linux"); err != nil {
		t.Fatal(err)
	}

	dangling := comp
	dangling.Compound = &MetricCompoundPolicy{Operator: "all", Clauses: []string{"cpu_low", "missing_leaf"}}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{leafA, dangling})), "host_linux"); err == nil {
		t.Fatal("dangling compound clause accepted")
	}

	nested := comp
	nested.Key = "comp_nested"
	nested.Compound = &MetricCompoundPolicy{Operator: "any", Clauses: []string{"cpu_low", "comp_all"}}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{leafA, leafB, comp, nested})), "host_linux"); err == nil {
		t.Fatal("nested compound rule accepted")
	}

	atLeastBad := comp
	atLeastBad.Compound = &MetricCompoundPolicy{Operator: "at_least", Clauses: []string{"cpu_low", "cpu_state"}, MinTrue: 5}
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{leafA, leafB, atLeastBad})), "host_linux"); err == nil {
		t.Fatal("out-of-bounds min_true accepted")
	}
}

func TestEnumStateLiveFiringUnmappedPreservesAndRecovery(t *testing.T) {
	f, source, token, now := multiConditionFixture(t, []MetricConditionRule{enumHostRule()})
	cfg := monitoringProfile(source, "collector_config")

	sendEnum := func(delta time.Duration, rawField string) {
		t.Helper()
		*now = now.Add(delta)
		batch := telegrafPayload(cfg, *now, true)
		batch.Metrics[0].Fields["usage_idle"] = json.RawMessage("50")
		batch.Metrics[0].Fields["oper_code"] = json.RawMessage(rawField)
		r := f.sendTelegraf(token, batch)
		if r.Code != 204 {
			t.Fatalf("telegraf ingest failed: %d %s", r.Code, r.Body.String())
		}
	}

	// Code 2 ("down") fires immediately.
	sendEnum(time.Second, "2")
	ctxResp := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items := objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "alert_id") == "" {
		t.Fatalf("expected enum alert firing, got %+v", items[0])
	}

	// Code 5 ("dormant", intermediate neither fire nor clear) preserves active alert.
	sendEnum(10*time.Second, "5")
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "alert_id") == "" {
		t.Fatalf("expected dormant intermediate state to preserve alert, got %+v", items[0])
	}

	// Unmapped code 99 triggers enum_unmapped rejection and NEVER clears active alert.
	sendEnum(10*time.Second, "99")
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "firing" || Str(items[0], "trust_state") != "enum_unmapped" {
		t.Fatalf("expected firing + enum_unmapped on unmapped value, got %+v", items[0])
	}

	// Mapped string clear state "up" clears the active alert.
	sendEnum(10*time.Second, `"up"`)
	ctxResp = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
	items = objectRows(decodeObject(t, ctxResp), "items")
	if Str(items[0], "phase") != "normal" || Str(items[0], "alert_id") != "" {
		t.Fatalf("expected mapped clear state to recover alert, got %+v", items[0])
	}
}

func TestCompoundKleeneLiveAndBacktestParity(t *testing.T) {
	leafNumeric := numericRule()
	leafNumeric.Key = "cpu_low"
	leafNumeric.FireSeconds, leafNumeric.RecoverySeconds = 0, 0
	leafNumeric.MaxAgeSeconds = 120

	leafEnum := enumHostRule()
	leafEnum.Key = "oper_down"
	leafEnum.MaxAgeSeconds = 120

	compAll := MetricConditionRule{
		Key:           "both_degraded",
		Name:          "CPU saturation and interface down",
		Measurement:   "compound",
		Field:         "compound",
		IdentityTags:  map[string]string{},
		Unit:          "clauses",
		Direction:     "compound",
		FireSeconds:   0,
		RecoverySeconds: 0,
		MaxAgeSeconds: 120,
		Severity:      "critical",
		Compound: &MetricCompoundPolicy{
			Operator: "all",
			Clauses:  []string{"cpu_low", "oper_down"},
		},
	}
	compAny := compAll
	compAny.Key = "either_degraded"
	compAny.Name = "CPU or interface degraded"
	compAny.Compound = &MetricCompoundPolicy{
		Operator: "any",
		Clauses:  []string{"cpu_low", "oper_down"},
	}

	rules := []MetricConditionRule{leafNumeric, leafEnum, compAll, compAny}
	f, source, token, now := multiConditionFixture(t, rules)
	cfg := monitoringProfile(source, "collector_config")

	byKey := func() map[string]Object {
		resp := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/conditions", nil, 0, true)
		if resp.Code != 200 {
			t.Fatalf("conditions read failed: %d %s", resp.Code, resp.Body.String())
		}
		m := map[string]Object{}
		for _, item := range objectRows(decodeObject(t, resp), "items") {
			rm, _ := item["rule"].(map[string]any)
			m[Str(Object(rm), "key")] = item
		}
		return m
	}

	send := func(delta time.Duration, cpuVal float64, includeOper bool, operVal string) {
		*now = now.Add(delta)
		batch := telegrafPayload(cfg, *now, true)
		batch.Metrics[0].Fields["usage_idle"] = json.RawMessage(jsonNumber(cpuVal))
		if includeOper {
			batch.Metrics[0].Fields["oper_code"] = json.RawMessage(operVal)
		}
		if r := f.sendTelegraf(token, batch); r.Code != 204 {
			t.Fatalf("ingest failed: %d %s", r.Code, r.Body.String())
		}
	}

	// Step 1: cpu_low firing (5 <= 10), oper_down normal (1=up) -> compAll normal, compAny firing!
	send(time.Second, 5, true, "1")
	items := byKey()
	if Str(items["both_degraded"], "phase") != "normal" || Str(items["either_degraded"], "phase") != "firing" {
		t.Fatalf("step 1 Kleene mismatch: all=%s any=%s", Str(items["both_degraded"], "phase"), Str(items["either_degraded"], "phase"))
	}

	// Step 2: both firing (cpu=5, oper="down") -> compAll fires!
	send(10*time.Second, 5, true, `"down"`)
	items = byKey()
	if Str(items["both_degraded"], "phase") != "firing" || Str(items["both_degraded"], "alert_id") == "" {
		t.Fatalf("step 2 expected both_degraded firing, got %+v", items["both_degraded"])
	}

	// Step 3: cpu stays firing (5) while oper_down goes unmapped (unknown) -> compAll becomes compound_unknown and preserves alert!
	send(10*time.Second, 5, true, "77")
	items = byKey()
	if Str(items["both_degraded"], "phase") != "firing" || Str(items["both_degraded"], "trust_state") != "compound_unknown" {
		t.Fatalf("step 3 expected firing + compound_unknown, got %+v", items["both_degraded"])
	}
	// Kleene OR: true OR unknown == true (either_degraded stays current & firing!).
	if Str(items["either_degraded"], "phase") != "firing" || Str(items["either_degraded"], "trust_state") != "current" {
		t.Fatalf("step 3 expected Kleene any to remain current firing, got %+v", items["either_degraded"])
	}

	// Step 4: cpu normal (50), oper_down still unmapped (unknown) -> Kleene AND: false AND unknown == false (compAll clears)!
	send(10*time.Second, 50, false, "")
	items = byKey()
	if Str(items["both_degraded"], "phase") != "normal" || Str(items["both_degraded"], "alert_id") != "" {
		t.Fatalf("step 4 expected Kleene AND false short-circuit to clear both_degraded, got %+v", items["both_degraded"])
	}

	// Verify backtest parity on the exact same multi-rule payload.
	t0 := *now
	*now = t0.Add(2 * time.Minute)
	makeBatch := func(at time.Time, cpuVal float64, oper string) Object {
		return Object{"metrics": []Object{{
			"name":      "cpu",
			"tags":      Object{"host": "approved-host", "cpu": "cpu-total", "noc_config_revision": Str(cfg, "definition_hash")},
			"fields":    Object{"usage_idle": cpuVal, "oper_code": json.RawMessage(oper)},
			"timestamp": at.UnixNano(),
		}}}
	}
	history := Object{
		"format":        "numeric-policy-history-v1",
		"initial_state": "unobserved",
		"starts_at":     Stamp(t0),
		"ends_at":       Stamp(t0.Add(2 * time.Minute)),
		"frames": []Object{
			{"evaluated_at": Stamp(t0.Add(10 * time.Second)), "batch": makeBatch(t0.Add(10*time.Second), 5, "1")},
			{"evaluated_at": Stamp(t0.Add(20 * time.Second)), "batch": makeBatch(t0.Add(20*time.Second), 5, `"down"`)},
			{"evaluated_at": Stamp(t0.Add(30 * time.Second)), "batch": makeBatch(t0.Add(30*time.Second), 50, `"up"`)},
		},
	}
	source = conditionSource(t, f)
	bt := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+Str(source, "id")+"/condition-backtest", Object{
		"rules_json":                string(Marshal(rules)),
		"collector_definition_hash": Str(cfg, "definition_hash"),
		"history_json":              string(Marshal(history)),
	}, Num(source, "version"), true)
	if bt.Code != 200 {
		t.Fatalf("backtest failed: %d %s", bt.Code, bt.Body.String())
	}
	if !strings.Contains(bt.Body.String(), `"threshold_fires":1`) {
		t.Fatalf("expected backtest threshold firing in %s", bt.Body.String())
	}
}

func jsonNumber(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
