package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func numericRule() MetricConditionRule {
	return MetricConditionRule{
		Key:             "cpu_idle",
		Name:            "CPU saturation",
		Measurement:     "cpu",
		Field:           "usage_idle",
		IdentityTags:    map[string]string{"host": "approved-host", "cpu": "cpu-total"},
		Unit:            "%",
		Direction:       "below",
		FireThreshold:   10,
		ClearThreshold:  20,
		FireSeconds:     120,
		RecoverySeconds: 120,
		MaxAgeSeconds:   180,
		Severity:        "critical",
	}
}
func conditionSource(t *testing.T, f *fixture) Object {
	t.Helper()
	var source Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.Get(context.Background(), "connectors", f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return source
}
func conditionAction(t *testing.T, f *fixture, source Object, action string, body Object) Object {
	t.Helper()
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/"+action, body, Num(source, "version"), true)
	if r.Code != 200 {
		t.Fatal(action, r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func conditionProposal(source Object, rule MetricConditionRule) Object {
	return Object{"rules_json": string(Marshal([]MetricConditionRule{rule})), "collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "reason": "Explicit CPU warning for approved host", "qualification_evidence": "Exact host/cpu tags and sampled breach/clear window reviewed"}
}
func conditionFixture(t *testing.T, rule MetricConditionRule) (*fixture, Object, string, *time.Time) {
	t.Helper()
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source = conditionAction(t, f, source, "condition-propose", conditionProposal(source, rule))
	other := f.coverage(t)
	restore := f.asUser(t, other)
	source = conditionAction(t, f, source, "condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")})
	restore()
	f.s.Telemetry = &testTelemetryStore{}
	return f, source, token, &now
}
func conditionBatch(source Object, at time.Time, value float64) TelegrafBatch {
	batch := telegrafPayload(monitoringProfile(source, "collector_config"), at, true)
	batch.Metrics[0].Fields["usage_idle"] = json.RawMessage(fmt.Sprint(value))
	return batch
}
func conditionSend(t *testing.T, f *fixture, source Object, token string, now *time.Time, delta time.Duration, value float64) {
	t.Helper()
	*now = now.Add(delta)
	r := f.sendTelegraf(token, conditionBatch(source, *now, value))
	if r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
}
func conditionAlerts(t *testing.T, f *fixture) []Object {
	t.Helper()
	out := []Object{}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(context.Background(), "alerts")
		for _, row := range rows {
			if Str(row, "origin") == "metric_condition" {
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
func TestMetricConditionSampledWindowsHysteresisAndReplay(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	conditionSend(t, f, source, token, now, time.Second, 10)
	batch := conditionBatch(source, *now, 10)
	*now = now.Add(120 * time.Second)
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code)
	}
	if len(conditionAlerts(t, f)) != 0 {
		t.Fatal("wall clock/replay manufactured a sustained breach")
	}
	conditionSend(t, f, source, token, now, 0, 10)
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") != "firing" {
		t.Fatal(alerts)
	}
	id := Str(alerts[0], "id")
	conditionSend(t, f, source, token, now, 60*time.Second, 15)
	if Str(conditionAlerts(t, f)[0], "state") != "firing" {
		t.Fatal("hysteresis band cleared")
	}
	conditionSend(t, f, source, token, now, 60*time.Second, 20)
	conditionSend(t, f, source, token, now, 60*time.Second, 19)
	conditionSend(t, f, source, token, now, 60*time.Second, 20)
	conditionSend(t, f, source, token, now, 120*time.Second, 20)
	alert := conditionAlerts(t, f)[0]
	if Str(alert, "state") != "recovered" || Str(alert, "recovery_reason") != "approved_numeric_clear" {
		t.Fatal(alert)
	}
	conditionSend(t, f, source, token, now, 60*time.Second, 10)
	conditionSend(t, f, source, token, now, 120*time.Second, 10)
	if alerts = conditionAlerts(t, f); len(alerts) != 2 || Str(alerts[1], "id") == id && Str(alerts[0], "id") == id {
		t.Fatal("new cycle missing", alerts)
	}
}
func TestMetricConditionFreshnessGapAndUncertainty(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	conditionSend(t, f, source, token, now, time.Second, 5)
	conditionSend(t, f, source, token, now, 181*time.Second, 5)
	if len(conditionAlerts(t, f)) != 0 {
		t.Fatal("gap bridged sustained breach")
	}
	uncertain := conditionBatch(source, *now, 5)
	uncertain.Metrics[0].Tags["unexpected_resource"] = "other"
	if r := f.sendTelegraf(token, uncertain); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	state := metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"])
	if Str(state, "trust_state") != "unsupported_identity_tags" {
		t.Fatal(state)
	}
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 5)); r.Code != 204 {
		t.Fatal(r.Code)
	}
	if Str(metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"]), "trust_state") != "unsupported_identity_tags" {
		t.Fatal("replay removed uncertainty")
	}
	conditionSend(t, f, source, token, now, 60*time.Second, 5)
	conditionSend(t, f, source, token, now, 60*time.Second, 5)
	if len(conditionAlerts(t, f)) != 0 {
		t.Fatal("rejected evidence survived timer reset")
	}
	conditionSend(t, f, source, token, now, 60*time.Second, 5)
	if len(conditionAlerts(t, f)) != 1 {
		t.Fatal("fresh evidence never fired")
	}
	future := conditionBatch(source, now.Add(30*time.Second), 25)
	if r := f.sendTelegraf(token, future); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"]), "trust_state") != "future_clock" {
		t.Fatal("future evidence trusted")
	}
	stale := conditionBatch(source, now.Add(-200*time.Second), 25)
	if r := f.sendTelegraf(token, stale); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(conditionAlerts(t, f)[0], "state") != "firing" {
		t.Fatal("stale evidence recovered")
	}
}
func TestMetricConditionAmbiguousAndConflictingSeries(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	*now = now.Add(time.Second)
	batch := conditionBatch(source, *now, 5)
	batch.Metrics[0].Tags["result"] = "success"
	second := batch.Metrics[0]
	second.Tags = map[string]string{"host": "approved-host", "cpu": "cpu-total", "result": "failed", "noc_config_revision": Str(monitoringProfile(source, "collector_config"), "definition_hash")}
	batch.Metrics = append(batch.Metrics, second)
	if r := f.sendTelegraf(token, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"]), "trust_state") != "ambiguous_series" {
		t.Fatal("merged resources trusted")
	}
	conditionSend(t, f, source, token, now, time.Second, 5)
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 25)); r.Code != 204 {
		t.Fatal(r.Code)
	}
	if Str(metricState(monitoringProfile(conditionSource(t, f), "condition_states")["cpu_idle"]), "trust_state") != "conflicting_sample" {
		t.Fatal("conflicting timestamp trusted")
	}
	conditionSend(t, f, source, token, now, 120*time.Second, 5)
	if len(conditionAlerts(t, f)) != 0 {
		t.Fatal("conflict failed to reset timer")
	}
}
func TestMetricConditionStoreFailureAndAtomicRollback(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	*now = now.Add(time.Second)
	f.s.Telemetry = &testTelemetryStore{Fail: true}
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 5)); r.Code != 503 {
		t.Fatal(r.Code)
	}
	if len(conditionAlerts(t, f)) != 0 || len(monitoringProfile(conditionSource(t, f), "condition_states")) != 0 {
		t.Fatal("store failure committed alert")
	}
	// A failed final transaction rolls back detector state, audit and intents together.
	abort := errors.New("abort condition transaction")
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, _ := tx.Get(context.Background(), "connectors", f.connector)
		if _, err := tx.evaluateMetricConditions(context.Background(), current, conditionBatch(source, *now, 5)); err != nil {
			return err
		}
		if err := tx.Put(context.Background(), "connectors", current, Num(current, "version")); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) || len(conditionAlerts(t, f)) != 0 {
		t.Fatal(err, "rollback failed")
	}
	f.s.Telemetry = &testTelemetryStore{}
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 5)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if len(conditionAlerts(t, f)) != 1 {
		t.Fatal("retry lost/duplicated occurrence")
	}
}
func TestMetricConditionRetirementValidationAndConfigurationReplacement(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	conditionSend(t, f, source, token, now, time.Second, 5)
	alert := conditionAlerts(t, f)[0]
	observed := Str(alert, "observed_at")
	source = conditionSource(t, f)
	source = conditionAction(t, f, source, "condition-retire", Object{"definition_hash": Str(monitoringProfile(source, "condition_policy"), "definition_hash"), "reason": "CPU detector removed following target replacement"})
	alert = conditionAlerts(t, f)[0]
	if Str(alert, "state") != "firing" || Str(alert, "routing") != "condition_retired" {
		t.Fatal("retirement manufactured recovery", alert)
	}
	conditionSend(t, f, source, token, now, 120*time.Second, 25)
	if Str(conditionAlerts(t, f)[0], "state") != "firing" {
		t.Fatal("retired engine recovered")
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id") + "/condition-reconcile"
	response := f.do("POST", path, Object{"evidence": "CPU target decommissioned; owner verified approved replacement and service checks"}, Num(alert, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	alert = decodeObject(t, response)
	if Str(alert, "observed_at") != observed || Str(alert, "condition_evaluation_state") != "operator_validated" || Str(alert, "state") != "recovered" {
		t.Fatal("operator assessment invented source clear", alert)
	}
	// Replacement approval retires the active policy, not the draft proposal.
	source = conditionSource(t, f)
	source = conditionAction(t, f, source, "condition-propose", conditionProposal(source, rule))
	restore := f.asUser(t, f.coverage(t))
	source = conditionAction(t, f, source, "condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")})
	restore()
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	if Str(monitoringProfile(source, "condition_policy"), "state") != "retired" {
		t.Fatal("config replacement left active detector")
	}
}
func TestMetricConditionApprovalRolesSiteAndCacheFencing(t *testing.T) {
	f, source, _ := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	body := conditionProposal(source, numericRule())
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	source = conditionAction(t, f, source, "condition-propose", body)
	approval := Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")}
	if r := f.do("POST", path+"/condition-approve", approval, Num(source, "version"), true); r.Code != 403 {
		t.Fatal("self approval", r.Code)
	}
	other := f.coverage(t)
	restore := f.asUser(t, other)
	r := f.keyed(path+"/condition-approve", approval, Num(source, "version"), "condition-approval")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	approved := decodeObject(t, r)
	if r = f.keyed(path+"/condition-approve", approval, Num(source, "version"), "condition-approval"); r.Code != 200 {
		t.Fatal("lost-response replay", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[other] = []Membership{{ID: CoreWorkspace, Role: "lead", State: "active", Sites: []string{"foreign-site"}}}
	f.auth.mu.Unlock()
	if r = f.keyed(path+"/condition-approve", approval, Num(source, "version"), "condition-approval"); r.Code != 404 {
		t.Fatal("cache leaked cross-site", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[other] = []Membership{{ID: CoreWorkspace, Role: "operator", State: "active"}}
	f.auth.mu.Unlock()
	if r = f.do("POST", path+"/condition-retire", Object{"definition_hash": Str(monitoringProfile(approved, "condition_policy"), "definition_hash"), "reason": "retire"}, Num(approved, "version"), true); r.Code != 403 {
		t.Fatal("operator retired", r.Code)
	}
	restore()
	if r = f.do("GET", path+"/conditions?extra=1", nil, 0, true); r.Code != 400 {
		t.Fatal("unknown query", r.Code)
	}
}
func TestMetricConditionRuleValidationAndExactIdentity(t *testing.T) {
	for _, change := range []func(*MetricConditionRule){func(r *MetricConditionRule) { r.ClearThreshold = 10 }, func(r *MetricConditionRule) { r.MaxAgeSeconds = 1 }, func(r *MetricConditionRule) { r.IdentityTags["result"] = "success" }, func(r *MetricConditionRule) { r.Measurement = "internal_agent" }, func(r *MetricConditionRule) { r.FireSeconds = -1 }} {
		rule := numericRule()
		change(&rule)
		if _, err := parseMetricConditions(string(Marshal([]MetricConditionRule{rule})), "host_linux"); err == nil {
			t.Fatal("invalid policy accepted", rule)
		}
	}
	rule := numericRule()
	var entries []Object
	_ = json.Unmarshal(Marshal([]MetricConditionRule{rule}), &entries)
	delete(entries[0], "fire_seconds")
	if _, err := parseMetricConditions(string(Marshal(entries)), "host_linux"); err == nil {
		t.Fatal("missing delay defaulted to zero")
	}
	batch := conditionBatch(Object{"collector_config": Object{"definition_hash": "test"}}, time.Now(), 5)
	batch.Metrics[0].Tags["path"] = "/other"
	points, err := conditionPoints(batch, rule)
	if err != nil || len(points) != 0 {
		t.Fatal("partial identity matched", points, err)
	}
	above := numericRule()
	above.Direction = "above"
	above.FireThreshold = 90
	above.ClearThreshold = 80
	above.FireSeconds = 0
	above.RecoverySeconds = 0
	f, source, token, now := conditionFixture(t, above)
	conditionSend(t, f, source, token, now, time.Second, 90)
	conditionSend(t, f, source, token, now, time.Second, 80)
	if alerts := conditionAlerts(t, f); len(alerts) != 1 || Str(alerts[0], "state") != "recovered" {
		t.Fatal("inclusive above/clear boundaries", alerts)
	}
}
func TestMetricConditionConcurrentRetryDeduplicates(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, _, now := conditionFixture(t, rule)
	*now = now.Add(time.Second)
	batch := conditionBatch(source, *now, 5)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				current, err := tx.Get(context.Background(), "connectors", f.connector)
				if err != nil {
					return err
				}
				changed, err := tx.evaluateMetricConditions(context.Background(), current, batch)
				if err != nil {
					return err
				}
				if changed {
					return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
				}
				return nil
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(conditionAlerts(t, f)) != 1 {
		t.Fatal("concurrent replay produced duplicate occurrence")
	}
}

func TestMetricConditionMaintenanceRetirementFenceAndUnknownContext(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	ctx := context.Background()
	window := NewObject(*now, Object{"asset_id": f.asset, "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(now.Add(-time.Second)), "ends_at": Stamp(now.Add(90 * time.Second))})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "maintenance", window, 0) }); err != nil {
		t.Fatal(err)
	}
	conditionSend(t, f, source, token, now, time.Second, 5)
	alert := conditionAlerts(t, f)[0]
	if Str(alert, "routing") != "maintenance_suppressed" {
		t.Fatal(alert)
	}
	pages := func() []Object {
		out := []Object{}
		if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			rows, err := tx.All(ctx, "notifications")
			for _, row := range rows {
				if Str(row, "alert_id") == Str(alert, "id") {
					out = append(out, row)
				}
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if len(pages()) != 0 {
		t.Fatal("maintenance fired page")
	}
	*now = now.Add(90 * time.Second)
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if len(pages()) != 1 {
		t.Fatal("expiry failed to create intent")
	}
	source = conditionSource(t, f)
	conditionAction(t, f, source, "condition-retire", Object{"definition_hash": Str(monitoringProfile(source, "condition_policy"), "definition_hash"), "reason": "Retired policy remains fenced during routing sweeps"})
	for range 2 {
		if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
	}
	if Str(conditionAlerts(t, f)[0], "routing") != "condition_retired" || Str(pages()[0], "state") != "cancelled" {
		t.Fatal("sweep restored retired paging", pages())
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/conditions"
	r := f.do("GET", path, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(decodeObject(t, r), "evaluation_status") != "retired" {
		t.Fatal(r.Body.String())
	}
	// Missing selected CPU values must not be promoted to healthy by other samples.
	f2, source2, token2, now2 := conditionFixture(t, rule)
	batch := conditionBatch(source2, now2.Add(time.Second), 5)
	batch.Metrics = batch.Metrics[1:]
	if r = f2.sendTelegraf(token2, batch); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = f2.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f2.connector+"/conditions", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code)
	}
	items := decodeObject(t, r)["items"].([]any)
	item := metricState(items[0])
	if Str(item, "trust_state") != "unobserved" || item["value"] != nil {
		t.Fatal("missing metric shown healthy", item)
	}
}

func TestMetricConditionRetirementReplayCannotRetireReplacementAndDisablePreservesFault(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	conditionSend(t, f, source, token, now, time.Second, 5)
	source = conditionSource(t, f)
	oldVersion := Num(source, "version")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	retirement := Object{"definition_hash": Str(monitoringProfile(source, "condition_policy"), "definition_hash"), "reason": "Retire reviewed CPU policy"}
	r := f.keyed(path+"/condition-retire", retirement, oldVersion, "retire-cpu")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	source = decodeObject(t, r)
	if r = f.keyed(path+"/condition-retire", retirement, oldVersion, "retire-cpu"); r.Code != 200 {
		t.Fatal("legitimate retirement replay", r.Code)
	}
	source = conditionAction(t, f, source, "condition-propose", conditionProposal(source, rule))
	restore := f.asUser(t, f.coverage(t))
	source = conditionAction(t, f, source, "condition-approve", Object{"definition_hash": Str(monitoringProfile(source, "condition_candidate"), "definition_hash")})
	restore()
	if r = f.keyed(path+"/condition-retire", retirement, oldVersion, "retire-cpu"); r.Code != 412 {
		t.Fatal("old retirement replay authorized replacement", r.Code)
	}
	conditionSend(t, f, source, token, now, time.Second, 5)
	source = conditionSource(t, f)
	source = conditionAction(t, f, source, "disable", Object{})
	alerts := conditionAlerts(t, f)
	if len(alerts) != 2 {
		t.Fatal(alerts)
	}
	for _, alert := range alerts {
		if Str(alert, "state") != "firing" || Str(alert, "condition_evaluation_state") != "retired" {
			t.Fatal("disable recovered detector fault", alert)
		}
	}
	if Str(source, "state") != "disabled" {
		t.Fatal(source)
	}
}
func TestMetricConditionDoesNotInferDeviceHealthAndNativeIdentityIsReserved(t *testing.T) {
	rule := numericRule()
	rule.FireSeconds = 0
	f, source, token, now := conditionFixture(t, rule)
	ctx := context.Background()
	var before Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { before, _ = tx.Get(ctx, "assets", f.asset); return nil })
	conditionSend(t, f, source, token, now, time.Second, 5)
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, _ := tx.Get(ctx, "assets", f.asset)
		if Str(asset, "state") != Str(before, "state") {
			t.Fatal("numeric alert changed asset health")
		}
		return nil
	})
	// Remove seeded source faults from this controlled availability scenario;
	// keep the firing numeric condition present as the independent variable.
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "alerts")
		if err != nil {
			return err
		}
		for _, alert := range rows {
			if Str(alert, "asset_id") == f.asset && Str(alert, "origin") != "metric_condition" {
				alert["state"] = "recovered"
				if err := tx.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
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
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, _ := tx.Get(ctx, "assets", f.asset)
		if Str(asset, "state") != "healthy" {
			t.Fatal("numeric alert polluted source availability", asset)
		}
		return nil
	})
	alert := conditionAlerts(t, f)[0]
	event.ConditionKey = Str(alert, "condition_key")
	event.OccurrenceID = Str(alert, "occurrence_id")
	if ValidateEvent(event, *now) == nil {
		t.Fatal("upstream event may impersonate native detector")
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		disposition, _, err := tx.apply(ctx, Receipt{Connector: f.connector, Event: event})
		if err != nil {
			return err
		}
		if disposition != "quarantined" {
			t.Fatal("historically queued native impersonation was processed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

}
