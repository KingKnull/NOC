package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func backtestPath(f *fixture) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/condition-backtest"
}
func historyFrame(at time.Time, batch TelegrafBatch) Object {
	return Object{"evaluated_at": Stamp(at), "batch": batch}
}
func backtestBody(source Object, rule MetricConditionRule, start, end time.Time, frames []Object) Object {
	return Object{"rules_json": string(Marshal([]MetricConditionRule{rule})), "collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "history_json": string(Marshal(Object{"format": "numeric-policy-history-v1", "initial_state": "unobserved", "starts_at": Stamp(start), "ends_at": Stamp(end), "frames": frames}))}
}
func backtestResult(t *testing.T, f *fixture, source Object, body Object) Object {
	t.Helper()
	response := f.do("POST", backtestPath(f), body, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func backtestRule(t *testing.T, result Object) Object {
	t.Helper()
	rows, ok := result["rules"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatal(result)
	}
	return metricState(rows[0])
}

func TestMetricBacktestMatchesLiveSampledWindowsAndPreservesAllOperationalRecords(t *testing.T) {
	rule := numericRule()
	f, source, token, now := conditionFixture(t, rule)
	start := *now
	end := start.Add(10 * time.Minute)
	// Retain explicit delivery clocks, an exact replay, hysteresis interruption
	// and fresh qualifying samples. The replay's wall time cannot fire a fault.
	first := conditionBatch(source, start.Add(time.Second), 10)
	frames := []Object{historyFrame(start.Add(time.Second), first), historyFrame(start.Add(121*time.Second), first)}
	for _, sample := range []struct {
		seconds int
		value   float64
	}{{121, 10}, {181, 15}, {241, 20}, {301, 19}, {361, 20}, {481, 20}} {
		at := start.Add(time.Duration(sample.seconds) * time.Second)
		frames = append(frames, historyFrame(at, conditionBatch(source, at, sample.value)))
	}
	body := backtestBody(source, rule, start, end, frames)
	*now = end
	before := collectorDomainSnapshot(t, f)
	result := backtestResult(t, f, source, body)
	repeat := backtestResult(t, f, source, body)
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) || !bytes.Equal(Marshal(result), Marshal(repeat)) {
		t.Fatal("backtest wrote operational records or was nondeterministic")
	}
	r := backtestRule(t, result)
	dispositions := monitoringProfile(r, "dispositions")
	if Num(r, "threshold_fires") != 1 || Num(r, "threshold_clears") != 1 || Num(dispositions, "exact_replay") != 1 || result["operational_changes"] != false || Str(result, "source_evidence_status") != "operator_supplied_unverified" || Str(result, "history_json_sha256") != HashToken(Str(body, "history_json")) {
		t.Fatal(result)
	}
	for _, frame := range frames {
		*now, _ = time.Parse(time.RFC3339Nano, Str(frame, "evaluated_at"))
		batch := frame["batch"].(TelegrafBatch)
		response := f.sendTelegraf(token, batch)
		if response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "recovered" {
		t.Fatal(alerts)
	}
	live := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
	final := monitoringProfile(r, "final_state")
	for _, key := range []string{"phase", "breach_since", "recovery_since"} {
		if Str(final, key) != Str(live, key) {
			t.Fatal(key, final, live)
		}
	}
	if Str(final, "sampled_at") != Str(live, "last_sample_at") || final["value"] != live["last_value"] {
		t.Fatal(final, live)
	}
	if path := os.Getenv("NOC_NUMERIC_BACKTEST_FIXTURE"); path != "" {
		definition := monitoringProfile(source, "collector_config")
		fixture := Object{"scope": "Actual httptest endpoint and MemoryStore; live domain comparison uses fixture telemetry transport", "request": body, "response": result, "connector": Object{"id": source["id"], "version": source["version"], "site": source["site"], "collector_config": Object{"definition_hash": definition["definition_hash"], "asset_id": definition["asset_id"], "source_asset_id": definition["source_asset_id"], "template": definition["template"]}}}
		if err := os.WriteFile(path, Marshal(fixture), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMetricBacktestQuietGapRecoveryMatchesLiveEngineAndTrailingSilence(t *testing.T) {
	rule := numericRule()
	rule.GapAlarm = &MetricGapAlarmPolicy{Enabled: true, DelaySeconds: 60, InitialGraceSeconds: 0, Severity: "major"}
	f, source, token, now := conditionFixture(t, rule)
	start := *now
	at := start.Add(time.Second)
	arrival := start.Add(301 * time.Second)
	end := start.Add(8 * time.Minute)
	frames := []Object{historyFrame(at, conditionBatch(source, at, 25)), historyFrame(arrival, conditionBatch(source, arrival, 25))}
	*now = end
	r := backtestRule(t, backtestResult(t, f, source, backtestBody(source, rule, start, end, frames)))
	if Num(r, "gap_fires") != 1 || Num(r, "gap_clears") != 1 || Num(r, "threshold_fires") != 0 || Str(monitoringProfile(r, "final_state"), "evidence_status") != "current" {
		t.Fatal(r)
	}
	*now = at
	if response := f.sendTelegraf(token, frames[0]["batch"].(TelegrafBatch)); response.Code != 204 {
		t.Fatal(response.Code)
	}
	*now = at.Add(240 * time.Second).Add(time.Nanosecond)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		_, asset, err := tx.conditionBinding(context.Background(), row, nil)
		if err != nil {
			return err
		}
		_, _, _, err = tx.evaluateMetricCoverage(context.Background(), row, asset)
		if err != nil {
			return err
		}
		return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	*now = arrival
	if response := f.sendTelegraf(token, frames[1]["batch"].(TelegrafBatch)); response.Code != 204 {
		t.Fatal(response.Code)
	}
	live := metricState(monitoringProfile(conditionSource(t, f), "condition_states")[rule.Key])
	gap := monitoringProfile(live, "coverage")
	if Str(gap, "alert_id") != "" || Str(gap, "last_alert_id") == "" {
		t.Fatal(live)
	}
	// No trailing batch is required for stale evidence to fire independently.
	f, source, _, now = conditionFixture(t, rule)
	start = *now
	at = start.Add(time.Second)
	*now = start.Add(10 * time.Minute)
	r = backtestRule(t, backtestResult(t, f, source, backtestBody(source, rule, start, *now, []Object{historyFrame(at, conditionBatch(source, at, 25))})))
	if Num(r, "gap_fires") != 1 || Num(r, "gap_clears") != 0 || monitoringProfile(r, "final_state")["gap_firing"] != true {
		t.Fatal(r)
	}
	for _, raw := range r["events"].([]any) {
		event := metricState(raw)
		if Str(event, "kind") == "gap_firing" && Str(event, "evaluated_at") != Stamp(at.Add(240*time.Second).Add(time.Nanosecond)) {
			t.Fatal(event)
		}
	}
}

func TestMetricBacktestDisclosesRejectedIngressUnmatchedSeriesUncertaintyAndNanoseconds(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	rule.RecoverySeconds = 0
	f, source, _, now := conditionFixture(t, rule)
	start := now.Truncate(time.Second)
	*now = start.Add(10 * time.Minute)
	firstAt := start.Add(time.Second).Add(123 * time.Nanosecond)
	first := conditionBatch(source, firstAt, 10)
	unknown := conditionBatch(source, start.Add(2*time.Second), 10)
	unknown.Metrics[0].Tags["host"] = "other-host"
	uncertain := conditionBatch(source, start.Add(3*time.Second), 10)
	uncertain.Metrics[0].Tags["unreviewed_tag"] = "unexpected"
	rejected := conditionBatch(source, start.Add(4*time.Second), 10)
	rejected.Metrics[0].Tags["noc_config_revision"] = strings.Repeat("a", 64)
	future := conditionBatch(source, start.Add(7*time.Second), 20)
	frames := []Object{historyFrame(firstAt, first), historyFrame(start.Add(2*time.Second), unknown), historyFrame(start.Add(3*time.Second), uncertain), historyFrame(start.Add(4*time.Second), rejected), historyFrame(start.Add(5*time.Second), first), historyFrame(start.Add(6*time.Second), future), historyFrame(start.Add(7*time.Second), conditionBatch(source, start.Add(7*time.Second), 20))}
	before := collectorDomainSnapshot(t, f)
	result := backtestResult(t, f, source, backtestBody(source, rule, start, *now, frames))
	r := backtestRule(t, result)
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("simulation altered operational records")
	}
	d := monitoringProfile(r, "dispositions")
	if Num(d, "unsupported_identity_tags") != 1 || Num(d, "exact_replay") != 1 || Num(d, "future_clock") != 1 || Num(r, "threshold_fires") != 1 || Num(r, "threshold_clears") != 1 {
		t.Fatal(result)
	}
	if Num(r, "matching_points") != 5 || Str(metricState(r["points"].([]any)[0]), "sampled_at") != Stamp(firstAt) {
		t.Fatal(r)
	}
	review := metricState(result["frames"].([]any)[3])
	if Str(review, "status") != "rejected_ingress" || Str(review, "validation_code") != "configuration_mismatch" || review["numeric_sample_count"] != nil {
		t.Fatal(review)
	}
}

func TestMetricBacktestRejectsAmbiguousHistoryShapesClocksAndBounds(t *testing.T) {
	f, source, _, now := conditionFixture(t, numericRule())
	start := now.Add(-time.Hour)
	end := now.Add(-time.Minute)
	body := backtestBody(source, numericRule(), start, end, []Object{historyFrame(start, conditionBatch(source, start, 10))})
	raw := Str(body, "history_json")
	for name, text := range map[string]string{
		"duplicate":        strings.Replace(raw, `"initial_state":"unobserved"`, `"initial_state":"unobserved","initial_state":"unobserved"`, 1),
		"alias":            strings.Replace(raw, `"evaluated_at":`, `"Evaluated_At":`, 1),
		"extra frame":      strings.Replace(raw, `"evaluated_at":`, `"unexpected":true,"evaluated_at":`, 1),
		"fractional nanos": strings.Replace(raw, `"timestamp":`, `"timestamp":1.5,"ignored":`, 1),
		"state":            strings.Replace(raw, `"unobserved"`, `"firing"`, 1),
		"future end":       strings.Replace(raw, Stamp(end), Stamp(now.Add(time.Hour)), 1),
		"reversed":         strings.Replace(raw, Stamp(end), Stamp(start), 1),
		"overlong":         strings.Repeat(" ", maxMetricHistoryBytes+1),
		"subnanosecond":    strings.Replace(raw, Stamp(start), start.Format("2006-01-02T15:04:05")+".1234567891Z", 1),
	} {
		t.Run(name, func(t *testing.T) {
			before := collectorDomainSnapshot(t, f)
			changed := Clone(body)
			changed["history_json"] = text
			response := f.do("POST", backtestPath(f), changed, Num(source, "version"), true)
			if response.Code != 400 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
	history, _ := parseMetricHistory(raw, *now)
	for i := 0; i < 201; i++ {
		history.Frames = append(history.Frames, history.Frames[0])
	}
	if _, err := parseMetricHistory(string(Marshal(history)), *now); err == nil {
		t.Fatal("unbounded frames")
	}
}

func TestMetricBacktestCompleteTotalsSurviveProjectionTruncation(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	rule.RecoverySeconds = 0
	f, source, _, now := conditionFixture(t, rule)
	start := now.Truncate(time.Second)
	frames := []Object{}
	for i := 0; i < 200; i++ {
		at := start.Add(time.Duration(i*3+1) * time.Second)
		batch := conditionBatch(source, at, 10)
		other := conditionBatch(source, at.Add(time.Second), 20)
		batch.Metrics = append(batch.Metrics, other.Metrics[0])
		frames = append(frames, historyFrame(at.Add(time.Second), batch))
	}
	*now = start.Add(11 * time.Minute)
	r := backtestRule(t, backtestResult(t, f, source, backtestBody(source, rule, start, *now, frames)))
	if Num(r, "matching_points") != 400 || Num(r, "threshold_fires") != 200 || Num(r, "threshold_clears") != 200 || len(r["events"].([]any)) != 100 || Num(r, "events_total") != 800 || r["events_truncated"] != true || len(r["points"].([]any)) != 200 || r["points_truncated"] != true {
		t.Fatal(r)
	}
}

func TestMetricBacktestRechecksPostBodyAuthorityAndNeverWrites(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "version", "disabled", "paused"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _, now := conditionFixture(t, numericRule())
			start := now.Add(-time.Hour)
			body := backtestBody(source, numericRule(), start, now.Add(-time.Second), []Object{historyFrame(start, conditionBatch(source, start, 10))})
			var after []byte
			reader := &collectorReviewBody{Reader: bytes.NewReader(Marshal(body)), hook: func() {
				switch scenario {
				case "logout":
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				case "role":
					f.auth.Memberships[f.user.ID][0].Role = "viewer"
				case "site":
					f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
				default:
					_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
						if scenario == "paused" {
							tx.mem.Workspaces[CoreWorkspace]["state"] = "suspended"
							return nil
						}
						row, _ := tx.Get(context.Background(), "connectors", f.connector)
						if scenario == "disabled" {
							row["state"] = "disabled"
						}
						return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
					})
				}
				after = collectorDomainSnapshot(t, f)
			}}
			request := httptest.NewRequest("POST", backtestPath(f), reader)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("If-Match", string(Marshal(Num(source, "version"))))
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
			request.AddCookie(f.cookie)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			expected := map[string]int{"logout": 401, "role": 403, "site": 404, "version": 412, "disabled": 412, "paused": 404}[scenario]
			if !reader.called || response.Code != expected || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
}

func TestMetricBacktestRequiresCSRFExactVersionAndCurrentRules(t *testing.T) {
	f, source, _, now := conditionFixture(t, numericRule())
	start := now.Add(-time.Minute)
	body := backtestBody(source, numericRule(), start, now.Add(-time.Second), []Object{historyFrame(start, conditionBatch(source, start, 10))})
	for _, scenario := range []string{"csrf", "no version", "version", "rules", "query", "extra"} {
		t.Run(scenario, func(t *testing.T) {
			changed := Clone(body)
			path := backtestPath(f)
			version := Num(source, "version")
			switch scenario {
			case "version":
				version--
			case "rules":
				changed["rules_json"] = strings.Replace(Str(body, "rules_json"), `"fire_threshold":10`, `"fire_threshold":10,"Fire_Threshold":100`, 1)
			case "query":
				path += "?unexpected=1"
			case "extra":
				changed["extra"] = true
			}
			request := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(changed)))
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(f.cookie)
			if scenario != "no version" {
				request.Header.Set("If-Match", string(Marshal(version)))
			}
			if scenario != "csrf" {
				request.Header.Set("X-CSRF-Token", f.user.CSRF)
			}
			before := collectorDomainSnapshot(t, f)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			expected := map[string]int{"csrf": 403, "no version": 428, "version": 412, "rules": 400, "query": 400, "extra": 400}[scenario]
			if response.Code != expected || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
}

// Keep integer tokens in the source history, even above JavaScript's safe
// integer range; only the display projects them as RFC3339Nano strings.
func TestMetricBacktestHistoryPreservesIntegerNanosecondsAndRejectsFloatTokens(t *testing.T) {
	_, source, _, now := conditionFixture(t, numericRule())
	start := now.Truncate(time.Second)
	at := start.Add(time.Second).Add(1 * time.Nanosecond)
	*now = start.Add(time.Minute)
	body := backtestBody(source, numericRule(), start, *now, []Object{historyFrame(at, conditionBatch(source, at, 10))})
	history, err := parseMetricHistory(Str(body, "history_json"), *now)
	if err != nil || history.Frames[0].parsed.Metrics[0].Timestamp != at.UnixNano() {
		t.Fatal(err)
	}
	bad := strings.Replace(Str(body, "history_json"), string(Marshal(at.UnixNano())), string(Marshal(at.UnixNano()))+".0", 1)
	if _, err := parseMetricHistory(bad, *now); err == nil {
		t.Fatal("floating timestamp accepted")
	}
}

type metricBacktestInterruptContext struct {
	context.Context
	hook   func()
	called bool
}

func (c *metricBacktestInterruptContext) Err() error {
	if !c.called {
		c.called = true
		c.hook()
	}
	return c.Context.Err()
}

func TestMetricBacktestRechecksAuthorityAtFinalExportAfterPrivateSimulation(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "version", "asset", "paused"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _, now := conditionFixture(t, numericRule())
			start := now.Add(-time.Minute)
			body := backtestBody(source, numericRule(), start, now.Add(-time.Second), []Object{historyFrame(start, conditionBatch(source, start, 10))})
			var after []byte
			ctx := &metricBacktestInterruptContext{Context: context.Background(), hook: func() {
				switch scenario {
				case "logout":
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				case "role":
					f.auth.Memberships[f.user.ID][0].Role = "viewer"
				case "site":
					f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
				default:
					_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
						if scenario == "paused" {
							tx.mem.Workspaces[CoreWorkspace]["state"] = "suspended"
							return nil
						}
						row, _ := tx.Get(context.Background(), "connectors", f.connector)
						if scenario == "asset" {
							asset, _ := tx.Get(context.Background(), "assets", Str(monitoringProfile(row, "collector_config"), "asset_id"))
							asset["source_id"] = "changed-source"
							return tx.Put(context.Background(), "assets", asset, Num(asset, "version"))
						}
						return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
					})
				}
				after = collectorDomainSnapshot(t, f)
			}}
			request := httptest.NewRequest("POST", backtestPath(f), bytes.NewReader(Marshal(body))).WithContext(ctx)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("If-Match", string(Marshal(Num(source, "version"))))
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
			request.AddCookie(f.cookie)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			expected := map[string]int{"logout": 401, "role": 403, "site": 404, "version": 412, "asset": 404, "paused": 404}[scenario]
			if !ctx.called || response.Code != expected || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal("stale simulation exported or state changed", response.Code, response.Body.String())
			}
		})
	}
}

func TestMetricBacktestInputBudgetsAndCancellation(t *testing.T) {
	_, source, _, now := conditionFixture(t, numericRule())
	start := now.Add(-time.Hour)
	frames := []Object{}
	for i := 0; i < 101; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		batch := conditionBatch(source, at, 10)
		for j := 0; j < 20; j++ {
			batch.Metrics[0].Fields["field_"+string(rune('a'+j))] = json.RawMessage("1")
		}
		frames = append(frames, historyFrame(at, batch))
	}
	body := backtestBody(source, numericRule(), start, now.Add(-time.Second), frames)
	if _, err := parseMetricHistory(Str(body, "history_json"), *now); err == nil {
		t.Fatal("numeric field budget not enforced")
	}
	body = backtestBody(source, numericRule(), start, now.Add(-time.Second), frames[:1])
	history, err := parseMetricHistory(Str(body, "history_json"), *now)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runMetricBacktest(ctx, history, []MetricConditionRule{numericRule()}, CoreWorkspace, source, monitoringProfile(source, "collector_config")); err != context.Canceled {
		t.Fatal("cancelled simulation continued", err)
	}
	long := backtestBody(source, numericRule(), start.Add(-32*24*time.Hour), *now, frames[:1])
	if _, err := parseMetricHistory(Str(long, "history_json"), *now); err == nil {
		t.Fatal("window budget not enforced")
	}
}

func TestMetricBacktestOuterEscapingBudgetIsConfinedToDedicatedRoute(t *testing.T) {
	f, source, _, now := conditionFixture(t, numericRule())
	start := now.Add(-time.Minute)
	body := backtestBody(source, numericRule(), start, now.Add(-time.Second), []Object{historyFrame(start, conditionBatch(source, start, 10))})
	body["history_json"] = Str(body, "history_json") + strings.Repeat("\t", 200000)
	if len(Marshal(body)) <= 262144 || len(Str(body, "history_json")) > maxMetricHistoryBytes {
		t.Fatal("fixture did not exercise the escaped outer limit")
	}
	before := collectorDomainSnapshot(t, f)
	backtestResult(t, f, source, body)
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("large escaped history changed state")
	}
	// Probe the actual middleware limit without another parser's independent
	// body limit masking an accidentally enlarged default.
	f.s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/body-limit-probe", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(413)
		} else {
			w.WriteHeader(204)
		}
	})
	request := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/body-limit-probe", bytes.NewReader(Marshal(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", string(Marshal(Num(source, "version"))))
	request.Header.Set("X-CSRF-Token", f.user.CSRF)
	request.AddCookie(f.cookie)
	response := httptest.NewRecorder()
	f.s.ServeHTTP(response, request)
	if response.Code != 413 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("unrelated request limit widened", response.Code)
	}
}
