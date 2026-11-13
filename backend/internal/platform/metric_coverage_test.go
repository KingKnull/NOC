package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func numericGapRule(grace int) MetricConditionRule {
	rule := numericRule()
	rule.GapAlarm = &MetricGapAlarmPolicy{true, 60, grace, "warning"}
	return rule
}
func metricGaps(t *testing.T, f *fixture) []Object {
	t.Helper()
	out := []Object{}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(context.Background(), "alerts")
		for _, row := range rows {
			if Str(row, "origin") == "metric_coverage" {
				out = append(out, row)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func otherNumericBatch(source Object, at time.Time) TelegrafBatch {
	batch := conditionBatch(source, at, 40)
	batch.Metrics[0].Name = "mem"
	batch.Metrics[0].Fields = map[string]json.RawMessage{"used_percent": json.RawMessage("40")}
	return batch
}
func gapState(t *testing.T, f *fixture) Object {
	return monitoringProfile(metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"]), "coverage")
}
func forceGapSweep(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.setCoverageDue(context.Background(), f.asset, tx.now, false) }); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
}

func TestMetricCoverageHeartbeatsDoNotSubstituteForSelectedValues(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericGapRule(300))
	start := *now
	for i := 1; i <= 4; i++ {
		*now = start.Add(time.Duration(i) * 60 * time.Second)
		r := f.sendTelegraf(token, otherNumericBatch(source, *now))
		if r.Code != 204 {
			t.Fatal(r.Code, r.Body.String())
		}
		f.evaluateAlarms(t)
		if len(metricGaps(t, f)) != 0 {
			t.Fatal("commissioning grace ignored")
		}
	}
	*now = start.Add(300 * time.Second)
	r := f.sendTelegraf(token, otherNumericBatch(source, *now))
	if r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.evaluateAlarms(t)
	gaps := metricGaps(t, f)
	if len(gaps) != 1 || Str(gaps[0], "state") != "firing" || Str(gaps[0], "severity") != "warning" {
		t.Fatal(gaps)
	}
	if len(conditionAlerts(t, f)) != 0 {
		t.Fatal("missing sample manufactured threshold breach")
	}
	body := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/telemetry", nil, 0, true))
	if Str(body, "heartbeat_status") != "current" {
		t.Fatal("heartbeat did not remain independently current", body)
	}
	contextView := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/conditions", nil, 0, true))
	item := metricState(contextView["items"].([]any)[0])
	coverage := monitoringProfile(item, "coverage")
	if Str(coverage, "status") != "unobserved" || Str(coverage, "alert_id") != Str(gaps[0], "id") {
		t.Fatal(item)
	}
}
func TestMetricCoverageQuietCollectorBoundaryReplayAndIndependentRecovery(t *testing.T) {
	rule := numericGapRule(0)
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	conditionSend(t, f, source, token, now, time.Second, 5)
	sample := *now
	batch := conditionBatch(source, sample, 5)
	*now = sample.Add(180 * time.Second)
	forceGapSweep(t, f)
	if len(metricGaps(t, f)) != 0 {
		t.Fatal("freshness boundary is inclusive")
	}
	*now = now.Add(time.Nanosecond)
	forceGapSweep(t, f)
	if Str(gapState(t, f), "phase") != "pending_gap" {
		t.Fatal(gapState(t, f))
	}
	*now = now.Add(60 * time.Second)
	f.evaluateAlarms(t)
	gaps := metricGaps(t, f)
	if len(gaps) != 1 {
		t.Fatal("quiet collector not evaluated", gaps)
	}
	observed := Str(gaps[0], "observed_at")
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(metricGaps(t, f)[0], "state") != "firing" || Str(metricGaps(t, f)[0], "observed_at") != observed {
		t.Fatal("old replay recovered gap")
	}
	conditionSend(t, f, source, token, now, time.Second, 5)
	gap := metricGaps(t, f)[0]
	fault := conditionAlerts(t, f)[0]
	if Str(gap, "state") != "recovered" || Str(gap, "recovery_reason") != "fresh_numeric_evidence" || Str(fault, "state") != "firing" {
		t.Fatal("availability/threshold conflated", gap, fault)
	}
}
func TestMetricCoverageUncertaintyStoreFailureAndFreshSourceWatermark(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericGapRule(0))
	conditionSend(t, f, source, token, now, time.Second, 30)
	*now = now.Add(30 * time.Second)
	uncertain := conditionBatch(source, *now, 30)
	uncertain.Metrics[0].Tags["unexpected_identity"] = "different-resource"
	if r := f.sendTelegraf(token, uncertain); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	*now = now.Add(60 * time.Second)
	forceGapSweep(t, f)
	if gaps := metricGaps(t, f); len(gaps) != 1 || Str(monitoringProfile(gaps[0], "evidence"), "coverage_state") != "unsupported_identity_tags" {
		t.Fatal(gaps)
	}
	f.s.Telemetry = &testTelemetryStore{Fail: true}
	*now = now.Add(time.Second)
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 30)); r.Code != 503 {
		t.Fatal(r.Code)
	}
	if Str(metricGaps(t, f)[0], "state") != "firing" {
		t.Fatal("store rejection recovered numeric gap")
	}
	f.s.Telemetry = &testTelemetryStore{}
	conditionSend(t, f, source, token, now, time.Second, 30)
	if Str(metricGaps(t, f)[0], "state") != "recovered" {
		t.Fatal("fresh qualified evidence did not recover")
	}
}
func TestMetricCoverageClockRollbackCannotReuseOldEvidence(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericGapRule(0))
	conditionSend(t, f, source, token, now, time.Second, 30)
	sample := *now
	*now = now.Add(241 * time.Second)
	forceGapSweep(t, f)
	if len(metricGaps(t, f)) != 1 {
		t.Fatal("gap missing")
	}
	*now = sample
	forceGapSweep(t, f)
	if Str(metricGaps(t, f)[0], "state") != "firing" || Str(gapState(t, f), "phase") != "awaiting_new_evidence" {
		t.Fatal("clock rollback restored old evidence")
	}
	conditionSend(t, f, source, token, now, time.Second, 30)
	if Str(metricGaps(t, f)[0], "state") != "firing" {
		t.Fatal("pre-expiry sample recovered gap after wall-clock rollback")
	}
	*now = sample.Add(250 * time.Second)
	conditionSend(t, f, source, token, now, 0, 30)
	if Str(metricGaps(t, f)[0], "state") != "recovered" {
		t.Fatal("new post-expiry evidence did not restore gap")
	}
}
func TestMetricCoverageTransactionRollbackAndConcurrentSweep(t *testing.T) {
	f, _, _, now := conditionFixture(t, numericGapRule(0))
	*now = now.Add(60 * time.Second)
	ctx := context.Background()
	abort := errors.New("abort gap transaction")
	err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		source, _ := tx.Get(ctx, "connectors", f.connector)
		asset, _ := tx.Get(ctx, "assets", f.asset)
		if _, _, _, err := tx.evaluateMetricCoverage(ctx, source, asset); err != nil {
			return err
		}
		if err := tx.Put(ctx, "connectors", source, Num(source, "version")); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) || len(metricGaps(t, f)) != 0 || len(gapState(t, f)) != 0 {
		t.Fatal("partial missing-evidence transition committed", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := f.store.EvaluateCoverage(ctx, CoreWorkspace, 25); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(metricGaps(t, f)) != 1 {
		t.Fatal("duplicate missing-evidence occurrences")
	}
}
func TestMetricCoverageMaintenanceRetirementAndOperatorValidation(t *testing.T) {
	f, source, _, now := conditionFixture(t, numericGapRule(0))
	ctx := context.Background()
	window := NewObject(*now, Object{"asset_id": f.asset, "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(now.Add(-time.Second)), "ends_at": Stamp(now.Add(90 * time.Second))})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "maintenance", window, 0) }); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(60 * time.Second)
	forceGapSweep(t, f)
	gap := metricGaps(t, f)[0]
	if Str(gap, "routing") != "maintenance_suppressed" {
		t.Fatal(gap)
	}
	*now = now.Add(30 * time.Second)
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	source = conditionSource(t, f)
	conditionAction(t, f, source, "condition-retire", Object{"definition_hash": Str(monitoringProfile(source, "condition_policy"), "definition_hash"), "reason": "Retire selected-value detector following target change"})
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	gap = metricGaps(t, f)[0]
	if Str(gap, "state") != "firing" || Str(gap, "routing") != "condition_retired" {
		t.Fatal("retirement forged evidence recovery", gap)
	}
	observed := Str(gap, "observed_at")
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/alerts/"+Str(gap, "id")+"/condition-reconcile", Object{"evidence": "Target replaced; operator verified alternate monitoring and service checks"}, Num(gap, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	gap = decodeObject(t, r)
	if Str(gap, "observed_at") != observed || Str(gap, "condition_evaluation_state") != "operator_validated" {
		t.Fatal("validation invented numeric source evidence")
	}
}
func TestMetricCoverageSurvivesStreamAlarmDisableAndWorkspacePause(t *testing.T) {
	f, _, _, now := conditionFixture(t, numericGapRule(0))
	ctx := context.Background()
	// Keep the collector's expected heartbeat/sample checks, but independently
	// disable their whole-stream gap policy through the real approval workflow.
	var asset Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(ctx, "assets", f.asset); return nil })
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset
	r := f.do("POST", path+"/monitoring-profile", Object{"profile_name": "Stream evidence only", "checks_json": `[{"key":"telegraf:heartbeat","max_age_seconds":180},{"key":"telegraf:samples","max_age_seconds":180}]`, "gap_alarm_json": `{"enabled":false}`, "reason": "Selected-value coverage is independently approved"}, Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	asset = decodeObject(t, r)
	restore := f.asUser(t, f.coverage(t))
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(asset, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.evaluateAlarms(t)
	*now = now.Add(30 * time.Second)
	f.transitionWorkspace(t, "suspended", 1)
	*now = now.Add(time.Hour)
	if _, err := f.store.EvaluateCoverage(ctx, CoreWorkspace, 25); !errors.Is(err, ErrWorkspaceInactive) {
		t.Fatal("suspended evaluation", err)
	}
	f.transitionWorkspace(t, "active", 2)
	f.evaluateAlarms(t)
	if len(metricGaps(t, f)) != 0 {
		t.Fatal("paused time immediately fired pending gap")
	}
	*now = now.Add(60 * time.Second)
	f.evaluateAlarms(t)
	if len(metricGaps(t, f)) != 1 {
		t.Fatal("numeric gap lost its durable due queue when stream alarms disabled")
	}
}
func TestMetricCoveragePolicyValidationLegacyAndIdentityReservation(t *testing.T) {
	rule := numericRule()
	var entries []Object
	_ = json.Unmarshal(Marshal([]MetricConditionRule{rule}), &entries)
	if _, ok := entries[0]["gap_alarm"]; ok {
		t.Fatal("legacy rule acquired an unreviewed default")
	}
	for _, raw := range []string{`null`, `{}`, `{"enabled":true}`, `{"enabled":true,"delay_seconds":59,"initial_grace_seconds":0,"severity":"warning"}`, `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":-1,"severity":"warning"}`, `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":0,"severity":"info"}`, `{"enabled":false,"unknown":true}`} {
		var gap any
		_ = json.Unmarshal([]byte(raw), &gap)
		entries[0]["gap_alarm"] = gap
		if _, err := parseMetricConditions(string(Marshal(entries)), "host_linux"); err == nil {
			t.Fatal("invalid gap policy accepted", raw)
		}
	}
	entries[0]["gap_alarm"] = Object{"enabled": false}
	if rules, err := parseMetricConditions(string(Marshal(entries)), "host_linux"); err != nil || rules[0].GapAlarm == nil || rules[0].GapAlarm.Enabled {
		t.Fatal(rules, err)
	}
	// Explicitly disabled policies must remain approvable at the maximum rule
	// count rather than expanding into unreviewed default timing fields.
	bulk := []MetricConditionRule{}
	for i := range 30 {
		item := numericRule()
		item.Key = fmt.Sprintf("cpu_%d", i)
		item.GapAlarm = &MetricGapAlarmPolicy{}
		bulk = append(bulk, item)
	}
	compact := string(Marshal(bulk))
	if strings.Contains(compact, "delay_seconds") {
		t.Fatal("disabled policy expanded into default timing fields")
	}
	if _, err := parseMetricConditions(compact, "host_linux"); err != nil {
		t.Fatal("compact maximum-count definition cannot be approved", err)
	}
	for i := range bulk {
		bulk[i].Name = strings.Repeat("<", 128)
	}
	// Accepted text must also fit once canonical escaping is applied, otherwise
	// a proposal could be accepted and become impossible to activate/re-read.
	escaped := string(Marshal(bulk))
	submitted := strings.ReplaceAll(escaped, `\u003c`, "<")
	if len(submitted) > 16000 || len(escaped) <= 16000 {
		t.Fatal("invalid canonical-size test fixture", len(submitted), len(escaped))
	}
	if _, err := parseMetricConditions(submitted, "host_linux"); err == nil {
		t.Fatal("canonical definition over size cap was accepted")
	}
	f := newFixture(t)
	event := f.event(ID(), "recovered", 1)
	event.ConditionKey = "noc:metric-gap:cpu_idle"
	if ValidateEvent(event, time.Now()) == nil {
		t.Fatal("upstream may impersonate evidence detector")
	}
}

func TestMetricCoveragePauseBeforeFirstSweepAndFiringPause(t *testing.T) {
	f, _, _, now := conditionFixture(t, numericGapRule(0))
	ctx := context.Background()
	*now = now.Add(30 * time.Second)
	f.transitionWorkspace(t, "suspended", 1)
	*now = now.Add(time.Hour)
	f.transitionWorkspace(t, "active", 2)
	f.evaluateAlarms(t)
	if len(metricGaps(t, f)) != 0 {
		t.Fatal("paused time fired an unevaluated gap")
	}
	*now = now.Add(60 * time.Second)
	f.evaluateAlarms(t)
	gap := metricGaps(t, f)[0]
	*now = now.Add(time.Second)
	f.transitionWorkspace(t, "suspended", 3)
	*now = now.Add(time.Hour)
	f.transitionWorkspace(t, "active", 4)
	forceGapSweep(t, f)
	retained := metricGaps(t, f)
	if len(retained) != 1 || Str(retained[0], "id") != Str(gap, "id") || Str(retained[0], "state") != "firing" || Str(retained[0], "observed_at") != Str(gap, "observed_at") {
		t.Fatal("resume lost or duplicated an existing fault", retained)
	}
	if _, err := f.store.EvaluateCoverage(ctx, CoreWorkspace, 25); err != nil {
		t.Fatal(err)
	}
}

func TestMetricCoverageConflictsAndFutureValuesNeedNewTrustedEvidence(t *testing.T) {
	for _, reason := range []string{"conflicting_sample", "future_clock"} {
		t.Run(reason, func(t *testing.T) {
			f, source, token, now := conditionFixture(t, numericGapRule(0))
			conditionSend(t, f, source, token, now, time.Second, 30)
			original := conditionBatch(source, *now, 30)
			bad := conditionBatch(source, *now, 31)
			if reason == "future_clock" {
				bad.Metrics[0].Timestamp = now.Add(30 * time.Second).UnixNano()
			}
			if r := f.sendTelegraf(token, bad); r.Code != 204 {
				t.Fatal(r.Code, r.Body.String())
			}
			*now = now.Add(60 * time.Second)
			forceGapSweep(t, f)
			gaps := metricGaps(t, f)
			if len(gaps) != 1 || Str(monitoringProfile(gaps[0], "evidence"), "coverage_state") != reason {
				t.Fatal("uncertainty did not raise independent evidence gap", gaps)
			}
			if r := f.sendTelegraf(token, original); r.Code != 204 {
				t.Fatal(r.Code)
			}
			if Str(metricGaps(t, f)[0], "state") != "firing" {
				t.Fatal("old accepted value erased uncertainty")
			}
			conditionSend(t, f, source, token, now, time.Second, 30)
			if Str(metricGaps(t, f)[0], "state") != "recovered" {
				t.Fatal("new trusted value did not restore evidence")
			}
		})
	}
}

func TestMetricCoverageDoesNotInferHealthAndContextRechecksScope(t *testing.T) {
	f, _, _, now := conditionFixture(t, numericGapRule(0))
	ctx := context.Background()
	*now = now.Add(60 * time.Second)
	forceGapSweep(t, f)
	gap := metricGaps(t, f)[0]
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "alerts")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if Str(row, "asset_id") == f.asset && Str(row, "origin") != "metric_coverage" {
				row["state"] = "recovered"
				if err := tx.Put(ctx, "alerts", row, Num(row, "version")); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	event := f.event(ID(), "recovered", 1)
	event.OccurredAt = *now
	f.apply(t, event)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(ctx, "assets", f.asset)
		if err == nil && Str(asset, "state") != "healthy" {
			t.Fatal("missing numeric evidence polluted source-derived health", asset)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	other := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[other] = []Membership{{ID: CoreWorkspace, Role: "operator", State: "active", Sites: []string{"Tripoli DC"}}}
	f.auth.mu.Unlock()
	restore := f.asUser(t, other)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/conditions"
	if r := f.do("GET", path, nil, 0, true); r.Code != 200 {
		t.Fatal("authorized operator could not see evidence", r.Code, r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[other] = []Membership{{ID: CoreWorkspace, Role: "operator", State: "active", Sites: []string{"foreign-site"}}}
	f.auth.mu.Unlock()
	if r := f.do("GET", path, nil, 0, true); r.Code != 404 || strings.Contains(r.Body.String(), Str(gap, "id")) {
		t.Fatal("revoked site scope leaked numeric evidence", r.Code)
	}
	restore()
	// The context must reject even an in-scope fault if its asset identity no
	// longer matches this approved rule's binding.
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		gap["asset_id"] = ID()
		return tx.Put(ctx, "alerts", gap, Num(gap, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if r := f.do("GET", path, nil, 0, true); r.Code != 412 {
		t.Fatal("mismatched gap alert exposed as current evidence", r.Code)
	}
}
