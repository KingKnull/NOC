package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func counterRule() MetricConditionRule {
	rule := numericRule()
	rule.Name, rule.Unit, rule.Direction = "Synthetic counter throughput", "bits/s", "above"
	rule.FireThreshold, rule.ClearThreshold = 500, 100
	rule.FireSeconds, rule.RecoverySeconds = 0, 0
	rule.CounterRate = &MetricCounterRatePolicy{ScaleNumerator: 8, ScaleDenominator: 1}
	return rule
}

func counterBatch(source Object, at time.Time, token string) TelegrafBatch {
	batch := conditionBatch(source, at, 0)
	batch.Metrics[0].Fields["usage_idle"] = json.RawMessage(token)
	return batch
}

func TestMetricCounterRateExactPolicyAndUnsignedTokens(t *testing.T) {
	for _, token := range []string{"0", "9007199254740993", "18446744073709551615"} {
		if value, ok := metricCounterToken([]byte(token)); !ok || value != token {
			t.Fatal(token, value, ok)
		}
	}
	for _, token := range []string{"-1", "+1", "01", "1.0", "1e3", `"1"`, "true", "null", "18446744073709551616"} {
		if _, ok := metricCounterToken([]byte(token)); ok {
			t.Fatal("invalid counter accepted", token)
		}
	}
	raw := string(Marshal([]MetricConditionRule{counterRule()}))
	if _, err := parseMetricConditions(raw, "host_linux"); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []string{`null`, `{}`, `{"scale_numerator":1}`, `{"scale_numerator":0,"scale_denominator":1}`, `{"scale_numerator":1,"scale_denominator":1000000001}`, `{"scale_numerator":1.0,"scale_denominator":1}`, `{"scale_numerator":1,"scale_denominator":1,"extra":1}`, `{"scale_numerator":1,"Scale_denominator":1}`, `{"scale_numerator":1,"scale_numerator":2,"scale_denominator":1}`} {
		bad := strings.Replace(raw, `{"scale_numerator":8,"scale_denominator":1}`, policy, 1)
		if _, err := parseMetricConditions(bad, "host_linux"); err == nil {
			t.Fatal("invalid explicit rate policy accepted", policy)
		}
	}
	negative := counterRule()
	negative.ClearThreshold = -1
	if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{negative})), "host_linux"); err == nil {
		t.Fatal("negative rate threshold accepted")
	}
	if strings.Contains(string(Marshal(numericRule())), "counter_rate") {
		t.Fatal("gauge fingerprint changed by omitted rate policy")
	}
}

func TestMetricCounterRateLiveEvidenceAndBacktestAgreeWithoutOperationalWrites(t *testing.T) {
	rule := counterRule()
	f, source, token, now := conditionFixture(t, rule)
	start, end := *now, now.Add(31*time.Second)
	frames := []Object{}
	for _, sample := range []struct {
		seconds int
		counter string
	}{{1, "9007199254740992"}, {11, "9007199254741792"}, {21, "9007199254741892"}, {31, "9007199254741892"}} {
		at := start.Add(time.Duration(sample.seconds) * time.Second)
		frames = append(frames, historyFrame(at, counterBatch(source, at, sample.counter)))
	}
	body := backtestBody(source, rule, start, end, frames)
	*now = end
	before := collectorDomainSnapshot(t, f)
	result := backtestResult(t, f, source, body)
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("counter simulation wrote operational state")
	}
	row := backtestRule(t, result)
	if Num(row, "threshold_fires") != 1 || Num(row, "threshold_clears") != 1 || Num(monitoringProfile(row, "dispositions"), "counter_baseline") != 1 {
		t.Fatal(row)
	}
	points := row["points"].([]any)
	if metricState(points[0])["value"] != nil || Num(metricState(points[1]), "value") != 640 || Str(monitoringProfile(metricState(points[1]), "counter_rate"), "delta") != "800" {
		t.Fatal("simulation invented baseline rate or rounded exact counter", points)
	}
	for _, frame := range frames {
		*now, _ = time.Parse(time.RFC3339Nano, Str(frame, "evaluated_at"))
		response := f.sendTelegraf(token, frame["batch"].(TelegrafBatch))
		if response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "recovered" {
		t.Fatal(alerts)
	}
	proof := monitoringProfile(monitoringProfile(alerts[0], "evidence"), "counter_rate")
	if Str(proof, "counter") != "9007199254741792" || Str(proof, "previous_counter") != "9007199254740992" || Str(proof, "rate_exact") != "640" || Str(proof, "interval_nanoseconds") != "10000000000" {
		t.Fatal(proof)
	}
	clearProof := monitoringProfile(monitoringProfile(alerts[0], "recovery_evidence"), "counter_rate")
	if Str(clearProof, "delta") != "100" || Str(clearProof, "rate_exact") != "80" {
		t.Fatal(clearProof)
	}
	current := conditionSource(t, f)
	live := metricState(monitoringProfile(current, "condition_states")[rule.Key])
	final := monitoringProfile(row, "final_state")
	var finalProof metricCounterRateEvidence
	if err := json.Unmarshal(Marshal(final["counter_rate"]), &finalProof); err != nil {
		t.Fatal(err)
	}
	if Str(live, "phase") != Str(final, "phase") || !bytes.Equal(Marshal(metricCounterEvidence(live)), Marshal(finalProof)) {
		t.Fatal(live, final)
	}
	contextResponse := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/conditions", nil, 0, true)
	if contextResponse.Code != 200 {
		t.Fatal(contextResponse.Code, contextResponse.Body.String())
	}
	items := decodeObject(t, contextResponse)["items"].([]any)
	if Str(monitoringProfile(metricState(items[0]), "counter_rate"), "rate_exact") != "0" {
		t.Fatal(items)
	}
	if path := os.Getenv("NOC_COUNTER_RATE_FIXTURE"); path != "" {
		definition := monitoringProfile(source, "collector_config")
		fixture := Object{"scope": "Actual httptest API and MemoryStore with synthetic counter values; no installed collector/store", "request": body, "response": result, "connector": Object{"id": source["id"], "version": source["version"], "site": source["site"], "collector_config": Object{"definition_hash": definition["definition_hash"], "asset_id": definition["asset_id"], "source_asset_id": definition["source_asset_id"], "template": definition["template"]}}}
		if err := os.WriteFile(path, Marshal(fixture), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMetricCounterRateResetGapUntrustedEvidenceAndReplayCannotClear(t *testing.T) {
	rule := counterRule()
	f, source, token, now := conditionFixture(t, rule)
	start := *now
	for _, sample := range []struct {
		seconds        int
		counter, trust string
		firing         bool
	}{
		{1, "1000", "counter_baseline", false}, {11, "2000", "current", true},
		{21, "10", "counter_reset", true}, {211, "20", "counter_gap", true},
		{221, "20.0", "invalid_counter_value", true}, {231, "20", "counter_baseline", true},
		{241, "20", "current", false},
	} {
		*now = start.Add(time.Duration(sample.seconds) * time.Second)
		batch := counterBatch(source, *now, sample.counter)
		response := f.sendTelegraf(token, batch)
		if response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
		state := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
		if Str(state, "trust_state") != sample.trust || (Str(state, "alert_id") != "") != sample.firing {
			t.Fatal(sample, state)
		}
		if sample.trust != "current" && state["last_value"] != nil {
			t.Fatal("noncomparable evidence published a rate", state)
		}
		before := collectorDomainSnapshot(t, f)
		response = f.sendTelegraf(token, batch)
		if response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
		// Ingress may retain replay receipts; sampled detector state must not change.
		afterState := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
		if !bytes.Equal(Marshal(state), Marshal(afterState)) {
			t.Fatal("exact replay advanced a counter", string(before), afterState)
		}
	}
}

func TestMetricCounterRateThresholdDecisionDoesNotUseRoundedDisplay(t *testing.T) {
	rule := counterRule()
	rule.CounterRate.ScaleNumerator = 1
	rule.FireThreshold, rule.ClearThreshold = 9007199254740994, 9007199254740992
	f, source, token, now := conditionFixture(t, rule)
	for _, counter := range []string{"0", "9007199254740994", "18014398509481987"} {
		*now = now.Add(time.Second)
		response := f.sendTelegraf(token, counterBatch(source, *now, counter))
		if response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	state := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
	var proof Object
	if err := json.Unmarshal(Marshal(metricCounterEvidence(state)), &proof); err != nil {
		t.Fatal(err)
	}
	if Num(state, "last_value") != 9007199254740992 || Str(proof, "rate_exact") != "9007199254740993" || Str(state, "phase") != "firing" {
		t.Fatal("rounded display caused a false recovery", state, proof)
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "firing" {
		t.Fatal(alerts)
	}
}

func TestMetricCounterRateCorruptBaselineRejectsOperationalTransaction(t *testing.T) {
	f, source, token, now := conditionFixture(t, counterRule())
	*now = now.Add(time.Second)
	if response := f.sendTelegraf(token, counterBatch(source, *now, "100")); response.Code != 204 {
		t.Fatal(response.Code)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		state := metricState(monitoringProfile(current, "condition_states")[counterRule().Key])
		state["counter_value"] = float64(100)
		return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	before := collectorDomainSnapshot(t, f)
	*now = now.Add(time.Second)
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		_, err = tx.evaluateMetricConditions(context.Background(), current, counterBatch(source, *now, "200"))
		return err
	})
	if err != ErrConflict || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("corrupt baseline admitted or partially changed operational evidence", err)
	}
}

func TestMetricCounterRateSampledWindowsRestartAfterReset(t *testing.T) {
	rule := counterRule()
	rule.FireSeconds, rule.RecoverySeconds = 20, 20
	f, source, token, now := conditionFixture(t, rule)
	start := *now
	for _, sample := range []struct {
		seconds        int
		counter, phase string
	}{
		{1, "0", "unobserved"}, {11, "1000", "pending_breach"},
		{21, "2000", "pending_breach"}, {31, "3000", "firing"},
		{41, "3000", "pending_recovery"}, {51, "0", "firing"},
		{61, "0", "pending_recovery"}, {71, "0", "pending_recovery"},
		{81, "0", "normal"},
	} {
		*now = start.Add(time.Duration(sample.seconds) * time.Second)
		if response := f.sendTelegraf(token, counterBatch(source, *now, sample.counter)); response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
		state := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
		if Str(state, "phase") != sample.phase {
			t.Fatal(sample, state)
		}
		// Exercise the same JSON boundary used to persist and restore detector state.
		var restored Object
		if err := json.Unmarshal(Marshal(state), &restored); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(Marshal(metricCounterEvidence(state)), Marshal(metricCounterEvidence(restored))) {
			t.Fatal("restored exact counter evidence changed", state, restored)
		}
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "recovered" {
		t.Fatal(alerts)
	}
	if got := Str(monitoringProfile(alerts[0], "recovery_evidence"), "recovery_since"); got != Stamp(start.Add(61*time.Second)) {
		t.Fatal("reset reused a pre-reset recovery window", got)
	}
}

func TestMetricCounterRateGapRequiresComparableIntervalAndKeepsThresholdFault(t *testing.T) {
	rule := counterRule()
	rule.GapAlarm = &MetricGapAlarmPolicy{Enabled: true, DelaySeconds: 60, InitialGraceSeconds: 0, Severity: "warning"}
	f, source, token, now := conditionFixture(t, rule)
	start := *now
	send := func(seconds int, counter string) {
		t.Helper()
		*now = start.Add(time.Duration(seconds) * time.Second)
		if response := f.sendTelegraf(token, counterBatch(source, *now, counter)); response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	send(1, "0")
	forceGapSweep(t, f)
	*now = start.Add(61 * time.Second)
	forceGapSweep(t, f)
	if gaps := metricGaps(t, f); len(gaps) != 1 || Str(gaps[0], "state") != "firing" {
		t.Fatal("a baseline was mistaken for a comparable rate", gaps)
	}
	send(62, "10000")
	if Str(metricGaps(t, f)[0], "state") != "recovered" || Str(conditionAlerts(t, f)[0], "state") != "firing" {
		t.Fatal("rate evidence recovery was conflated with threshold recovery")
	}
	send(63, "1") // A reset cannot clear the already firing threshold.
	forceGapSweep(t, f)
	*now = start.Add(123 * time.Second)
	forceGapSweep(t, f)
	send(124, "1.0") // Invalid counter evidence also invalidates its baseline.
	send(125, "1")
	for _, gap := range metricGaps(t, f) {
		if Str(gap, "state") == "firing" {
			if Str(gap, "recovery_reason") != "" {
				t.Fatal("baseline recovered rate evidence", gap)
			}
		}
	}
	if Str(gapState(t, f), "alert_id") == "" {
		t.Fatal("reset/invalid counter did not retain its independent evidence gap")
	}
	send(126, "101")
	if Str(gapState(t, f), "alert_id") != "" || Str(conditionAlerts(t, f)[0], "state") != "firing" {
		t.Fatal("new rate did not independently restore evidence", gapState(t, f), conditionAlerts(t, f))
	}
}
