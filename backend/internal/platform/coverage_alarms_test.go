package platform

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func (f *fixture) alarmProfile(t *testing.T, grace int) (Object, time.Time, string) {
	t.Helper()
	f.monitoringAsset(t)
	var asset Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(context.Background(), "assets", f.asset); return nil })
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset
	r := f.do("POST", path+"/monitoring-profile", Object{"profile_name": "Coverage alarm proof", "checks_json": `[{"key":"source:item:1","max_age_seconds":300}]`, "gap_alarm_json": string(Marshal(CoverageAlarmPolicy{true, 60, grace, "major"})), "reason": "Review detector timing and local routing"}, Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &asset)
	second := f.coverage(t)
	restore := f.asUser(t, second)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(asset, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &asset)
	at, _ := time.Parse(time.RFC3339Nano, Str(monitoringProfile(asset, "monitoring_profile"), "activated_at"))
	return asset, at, second
}
func (f *fixture) nativeAlarms(t *testing.T) []Object {
	t.Helper()
	out := []Object{}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(context.Background(), "alerts")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if Str(row, "origin") == "coverage" {
				out = append(out, row)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func (f *fixture) evaluateAlarms(t *testing.T) {
	t.Helper()
	if _, err := f.store.EvaluateCoverage(context.Background(), CoreWorkspace, 25); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageAlarmGraceDeadlineAndNoDeviceHealthInference(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 120)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(119 * time.Second)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 0 {
		t.Fatal("alarm fired before approved grace")
	}
	now = at.Add(120 * time.Second)
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 1 || Str(alarms[0], "severity") != "major" || Str(alarms[0], "coverage_state") != "never_observed" {
		t.Fatal(alarms)
	}
	alarm := alarms[0]
	var before Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { before, _ = tx.Get(context.Background(), "assets", f.asset); return nil })
	if Str(before, "last_seen") != Str(asset, "last_seen") {
		t.Fatal("coverage alarm refreshed device evidence")
	}
	// Retain only recovered source alerts for this asset, then process a real
	// source recovery while the independent gap alarm remains active.
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, _ := tx.All(context.Background(), "alerts")
		for _, row := range rows {
			if Str(row, "asset_id") == f.asset && Str(row, "origin") != "coverage" {
				row["state"] = "recovered"
				if err := tx.Put(context.Background(), "alerts", row, Num(row, "version")); err != nil {
					return err
				}
			}
		}
		return nil
	})
	event := f.event(ID(), "recovered", 2)
	f.apply(t, event)
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		after, _ := tx.Get(context.Background(), "assets", f.asset)
		active, _ := tx.Get(context.Background(), "alerts", Str(alarm, "id"))
		if Str(after, "state") != "healthy" || Str(active, "state") != "firing" {
			t.Fatal("gap alarm became device down evidence", after, active)
		}
		return nil
	})
	reserved := f.event(ID(), "firing", 1)
	reserved.ConditionKey = Str(alarm, "condition_key")
	reserved.OccurrenceID = Str(alarm, "occurrence_id")
	if ValidateEvent(reserved, now) == nil {
		t.Fatal("source can impersonate native detector")
	}
}

func TestCoverageFreshObservationResetsPendingTimerAndNewCycle(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(40 * time.Second)
	good := observation(asset, "source:item:1", now, "observed")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, good); err != nil {
		t.Fatal(err)
	}
	// Good -> bad between worker sweeps must reset the pending timer.
	now = at.Add(50 * time.Second)
	bad := observation(asset, "source:item:1", now, "error")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, bad); err != nil {
		t.Fatal(err)
	}
	now = at.Add(60 * time.Second)
	f.evaluateAlarms(t)
	now = at.Add(119 * time.Second)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 0 {
		t.Fatal("fresh evidence did not reset timer")
	}
	now = at.Add(120 * time.Second)
	f.evaluateAlarms(t)
	first := f.nativeAlarms(t)
	if len(first) != 1 {
		t.Fatal(first)
	}
	now = at.Add(121 * time.Second)
	good = observation(asset, "source:item:1", now, "observed")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, good); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	if Str(f.nativeAlarms(t)[0], "state") != "recovered" {
		t.Fatal("current evidence did not recover alarm")
	}
	now = at.Add(122 * time.Second)
	bad = observation(asset, "source:item:1", now, "missing")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, bad); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	now = at.Add(182 * time.Second)
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 2 {
		t.Fatal("new gap reused occurrence", alarms)
	}
	firing := 0
	for _, alarm := range alarms {
		if Str(alarm, "state") == "firing" {
			firing++
		}
	}
	if firing != 1 {
		t.Fatal("old occurrence refired", alarms)
	}
}

func TestCoverageOldSamplesAndRetriesCannotEraseGapEvidence(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(50 * time.Second)
	old := observation(asset, "source:item:1", now, "observed")
	sample := at.Add(-time.Second)
	old.SampledAt = &sample
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, old); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	now = at.Add(60 * time.Second)
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, old); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 1 {
		t.Fatal("old sample reset pending gap", alarms)
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		states, _ := tx.coverageStates(context.Background(), f.asset)
		if Str(states["source:item:1"], "gap_since") != Stamp(at) {
			t.Fatal("original gap time shifted", states)
		}
		return nil
	})
}

func TestCoverageRecoveryBetweenSweepsPreservesOccurrenceAndPaging(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(time.Minute)
	f.evaluateAlarms(t)
	first := f.nativeAlarms(t)[0]
	now = at.Add(61 * time.Second)
	good := observation(asset, "source:item:1", now, "observed")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, good); err != nil {
		t.Fatal(err)
	}
	if Str(f.nativeAlarms(t)[0], "state") != "recovered" {
		t.Fatal("fresh receipt lost recovery before the worker scanned")
	}
	if err := f.store.ReevaluateRouting(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		notices, err := tx.All(context.Background(), "notifications")
		if err != nil {
			return err
		}
		for _, notice := range notices {
			if Str(notice, "alert_id") == Str(first, "id") && Str(notice, "state") != "cancelled" {
				t.Fatal("recovered coverage still eligible for paging", notice)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = at.Add(62 * time.Second)
	bad := observation(asset, "source:item:1", now, "missing")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, bad); err != nil {
		t.Fatal(err)
	}
	// Retrying a former good receipt must not recover the new bad projection.
	if result, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, good); err != nil || Str(result, "disposition") != "duplicate" {
		t.Fatal(result, err)
	}
	f.evaluateAlarms(t)
	now = at.Add(121 * time.Second)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 1 {
		t.Fatal("new gap bypassed its delay")
	}
	now = at.Add(122 * time.Second)
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 2 {
		t.Fatal("interleaved recovery collapsed distinct gaps", alarms)
	}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, alarm := range alarms {
			if Str(alarm, "id") != Str(first, "id") && Str(alarm, "occurrence_id") == Str(first, "occurrence_id") {
				t.Fatal("gap reused recovered occurrence")
			}
		}
		recoveries := 0
		for _, entry := range tx.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") == "coverage.recovered" && Str(entry, "resource_id") == Str(first, "id") {
				recoveries++
			}
		}
		if recoveries != 1 {
			t.Fatal("recovery audit duplicated or missing", recoveries)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoverageScheduledSampleExpiryWithoutFurtherIngress(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	good := observation(asset, "source:item:1", now, "observed")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, good); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	now = at.Add(301 * time.Second)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 0 {
		t.Fatal("freshness budget boundary fired early")
	}
	now = now.Add(time.Millisecond)
	f.evaluateAlarms(t)
	now = now.Add(time.Minute)
	f.evaluateAlarms(t)
	alarms := f.nativeAlarms(t)
	if len(alarms) != 1 || Str(alarms[0], "coverage_state") != "stale_reconciliation" {
		t.Fatal("silent source loss did not become a delayed gap", alarms)
	}
}

func TestCoverageProfileReplacementRetiresAlarmAndRequiresApproval(t *testing.T) {
	f := newFixture(t)
	asset, at, second := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(time.Minute)
	f.evaluateAlarms(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset
	r := f.do("POST", path+"/monitoring-profile", Object{"profile_name": "Coverage without paging", "checks_json": `[{"key":"source:item:2","max_age_seconds":300}]`, "gap_alarm_json": `{"enabled":false}`, "reason": "Reviewed detector retirement"}, Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	var candidate Object
	_ = json.Unmarshal(r.Body.Bytes(), &candidate)
	if Str(f.nativeAlarms(t)[0], "state") != "firing" {
		t.Fatal("unapproved candidate retired active alarm")
	}
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(candidate, "version"), true)
	if r.Code != 403 {
		t.Fatal("self approval allowed", r.Body.String())
	}
	restore := f.asUser(t, second)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(candidate, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	alarm := f.nativeAlarms(t)[0]
	if Str(alarm, "state") != "recovered" || Str(alarm, "recovery_reason") != "profile_retired" {
		t.Fatal("retirement became source recovery", alarm)
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		states, _ := tx.coverageStates(context.Background(), f.asset)
		if len(states) != 0 {
			t.Fatal("old detector state retained as live")
		}
		return nil
	})
	health, _ := f.store.WorkerHealth(context.Background())
	if Num(health, "coverage_due_assets") != 0 {
		t.Fatal("disabled policy still scheduled", health)
	}
}

func TestCoverageMaintenanceOutboxAndConcurrentSweepAreDeduplicated(t *testing.T) {
	f := newFixture(t)
	_, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	ctx := context.Background()
	window := NewObject(now, Object{"asset_id": f.asset, "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(at.Add(-time.Second)), "ends_at": Stamp(at.Add(90 * time.Second))})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "maintenance", window, 0) }); err != nil {
		t.Fatal(err)
	}
	f.evaluateAlarms(t)
	now = at.Add(60 * time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.store.EvaluateCoverage(ctx, CoreWorkspace, 25); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	alarms := f.nativeAlarms(t)
	if len(alarms) != 1 || Str(alarms[0], "routing") != "maintenance_suppressed" {
		t.Fatal(alarms)
	}
	id := Str(alarms[0], "id")
	notices := func() []Object {
		out := []Object{}
		_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			rows, _ := tx.All(ctx, "notifications")
			for _, row := range rows {
				if Str(row, "alert_id") == id {
					out = append(out, row)
				}
			}
			return nil
		})
		return out
	}
	if len(notices()) != 0 {
		t.Fatal("maintenance emitted page")
	}
	now = at.Add(90 * time.Second)
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	pages := notices()
	if len(pages) != 1 {
		t.Fatal("unsuppressed gap lacks page", pages)
	}
	deadline := Str(pages[0], "ack_deadline_at")
	now = at.Add(120 * time.Second)
	f.evaluateAlarms(t)
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	pages = notices()
	if len(pages) != 1 || Str(pages[0], "ack_deadline_at") != deadline {
		t.Fatal("sweep duplicated page or shifted deadline", pages)
	}
}

func TestCoveragePauseResetsUnprovenTimerAndExposesScheduleLag(t *testing.T) {
	f := newFixture(t)
	_, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	f.evaluateAlarms(t)
	now = at.Add(30 * time.Second)
	f.transitionWorkspace(t, "suspended", 1)
	now = at.Add(600 * time.Second)
	ready, err := f.store.ReadyCoverageWorkspaces(context.Background())
	if err != nil || len(ready) != 0 {
		t.Fatal("paused scheduler selected", ready, err)
	}
	health, _ := f.store.WorkerHealth(context.Background())
	if Num(health, "coverage_paused_assets") != 1 || Num(health, "coverage_due_assets") != 0 {
		t.Fatal(health)
	}
	if _, err = f.store.EvaluateCoverage(context.Background(), CoreWorkspace, 25); err != ErrWorkspaceInactive {
		t.Fatal("paused detector ran", err)
	}
	f.transitionWorkspace(t, "active", 2)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 0 {
		t.Fatal("unobserved pause counted as persistent gap")
	}
	now = now.Add(time.Minute)
	health, _ = f.store.WorkerHealth(context.Background())
	if Num(health, "coverage_due_assets") != 1 {
		t.Fatal("due coverage hidden", health)
	}
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 1 {
		t.Fatal("resumed detector did not fire")
	}
}

func TestCoverageAlarmSettingsRejectAmbiguousOrInvalidPolicy(t *testing.T) {
	for _, text := range []string{`{}`, `{"enabled":true}`, `{"enabled":true,"delay_seconds":59,"initial_grace_seconds":0,"severity":"warning"}`, `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":-1,"severity":"critical"}`, `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":0,"severity":"info"}`, `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":0,"severity":"major","url":"http://outside"}`, `{"enabled":false} {}`} {
		if _, err := parseCoverageAlarm(text); err == nil {
			t.Fatal("invalid policy accepted", text)
		}
	}
	f := newFixture(t)
	f.monitoringAsset(t)
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+f.asset+"/coverage", nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"enabled":false`) {
		t.Fatal("legacy profile implicitly enabled alarms", r.Body.String())
	}
}
