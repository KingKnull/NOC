package platform

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func (f *fixture) monitoringTimeline(t *testing.T, query string) Object {
	t.Helper()
	r := f.do("GET", operationalBase+"/assets/"+f.asset+"/monitoring-timeline"+query, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func TestMonitoringTimelineProfilesPendingFiringRecoveryAndRetirement(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	if len(historyItems(t, f.monitoringTimeline(t, ""))) != 2 {
		t.Fatal("profile changes not retained")
	}
	f.evaluateAlarms(t)
	items := historyItems(t, f.monitoringTimeline(t, ""))
	if len(items) != 3 || Str(problemPart(items[0], "after"), "detector_state") != "pending" {
		t.Fatal(items)
	}
	now = at.Add(60 * time.Second)
	f.evaluateAlarms(t)
	items = historyItems(t, f.monitoringTimeline(t, ""))
	if len(items) != 4 || Str(problemPart(items[0], "after"), "detector_state") != "firing" {
		t.Fatal(items)
	}
	alarmID := Str(items[0], "alert_id")
	now = now.Add(time.Second)
	sample := observation(asset, "source:item:1", now, "observed")
	receipt, e := f.store.Observe(context.Background(), CoreWorkspace, f.connector, sample)
	if e != nil {
		t.Fatal(e)
	}
	items = historyItems(t, f.monitoringTimeline(t, ""))
	entry := items[0]
	if len(items) != 5 || Str(problemPart(entry, "after"), "detector_state") != "clear" || Str(entry, "receipt_id") != Str(receipt, "receipt_id") || Str(entry, "alert_id") != alarmID || Str(entry, "sampled_at") != Stamp(now) {
		t.Fatal("recovery provenance missing", entry)
	}
	now = now.Add(time.Second)
	if _, e = f.store.Observe(context.Background(), CoreWorkspace, f.connector, sample); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Observe(context.Background(), CoreWorkspace, f.connector, observation(asset, "source:item:1", now, "observed")); e != nil {
		t.Fatal(e)
	}
	f.evaluateAlarms(t)
	if len(historyItems(t, f.monitoringTimeline(t, ""))) != 5 {
		t.Fatal("unchanged scans or fresh receipts amplified transition history")
	}
	f.approvedMonitoring(t, `[{"key":"source:item:2","max_age_seconds":600}]`)
	items = historyItems(t, f.monitoringTimeline(t, ""))
	if len(items) != 8 || Str(items[0], "entry_kind") != "profile_activated" || Str(items[1], "entry_kind") != "detector_retired" || Num(problemPart(items[1], "profile"), "revision") != 1 || Num(problemPart(items[0], "profile"), "revision") != 2 {
		t.Fatal("replacement erased old detector/profile", items)
	}
	for i, entry := range items {
		if Num(entry, "sequence") != int64(len(items)-i) {
			t.Fatal("nonmonotonic sequence", entry)
		}
	}
	if strings.Contains(string(Marshal(items)), "coverage-private-reason-8181") {
		t.Fatal("profile narrative leaked")
	}
}
func TestMonitoringTimelineTiedClockPagingTypeAndOriginalSiteAuthority(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	first := f.monitoringTimeline(t, "?limit=1")
	item := historyItems(t, first)[0]
	cursor := Str(first, "next_cursor")
	second := historyItems(t, f.monitoringTimeline(t, "?limit=1&cursor="+cursor))[0]
	if Num(item, "sequence") != 2 || Num(second, "sequence") != 1 || Str(item, "recorded_at") != Str(second, "recorded_at") {
		t.Fatal("tied-clock causality lost", first, second)
	}
	path := operationalBase + "/assets/" + f.asset + "/monitoring-timeline"
	for _, query := range []string{"?cursor=" + cursor + "&entry_kind=detector", "?cursor=" + cursor + "&check_key=source:item:2", "?entry_kind=made_up", "?limit=101", "?cursor=bad"} {
		if r := f.do("GET", path+query, nil, 0, true); r.Code != 400 {
			t.Fatal("unbound filter/cursor accepted", r.Body.String())
		}
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, e := tx.Get(context.Background(), "assets", f.asset)
		if e != nil {
			return e
		}
		asset["site"] = "New Site"
		return tx.Put(context.Background(), "assets", asset, Num(asset, "version"))
	}); e != nil {
		t.Fatal(e)
	}
	if r := f.do("GET", path, nil, 0, true); r.Code != 404 {
		t.Fatal("old scope read currently foreign device", r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"New Site"}
	f.auth.mu.Unlock()
	page := f.monitoringTimeline(t, "")
	if len(historyItems(t, page)) != 0 || Str(page, "next_cursor") != "" {
		t.Fatal("original site was inferred from current device")
	}
	if r := f.do("GET", path+"?cursor="+cursor, nil, 0, true); r.Code != 400 {
		t.Fatal("old site cursor leaked")
	}
}
func TestMonitoringTimelineConcurrentMutationRetriesAndAtomicRollback(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	var asset Object
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(context.Background(), "assets", f.asset); return nil }); e != nil {
		t.Fatal(e)
	}
	body := Object{"profile_name": "Reviewed expected checks", "checks_json": `[{"key":"source:item:1","max_age_seconds":300}]`, "reason": "One profile proposal"}
	path := operationalBase + "/assets/" + f.asset + "/monitoring-profile"
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.keyed(path, body, Num(asset, "version"), "timeline-proposal-once")
			if r.Code != 200 {
				t.Error(r.Body.String())
			}
		}()
	}
	wg.Wait()
	page := f.monitoringTimeline(t, "")
	if len(historyItems(t, page)) != 1 {
		t.Fatal("duplicate mutation emitted history", page)
	}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		if e := tx.appendMonitoring(context.Background(), asset, "profile_proposed", "rollback-proof", Object{}); e != nil {
			return e
		}
		return ErrConflict
	})
	if err != ErrConflict {
		t.Fatal(err)
	}
	if len(historyItems(t, f.monitoringTimeline(t, ""))) != 1 {
		t.Fatal("rolled-back journal escaped transaction")
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		if tx.mem.MonitoringSequences[CoreWorkspace+":"+f.asset] != 1 {
			t.Fatal("rollback consumed a sequence")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestMonitoringTimelineBaselineAndPauseDoNotInventHistory(t *testing.T) {
	f := newFixture(t)
	asset, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	// Simulate an existing pre-journal clear state; its first scan is a baseline.
	if _, e := f.store.Observe(context.Background(), CoreWorkspace, f.connector, observation(asset, "source:item:1", now, "observed")); e != nil {
		t.Fatal(e)
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		return tx.putCoverageState(context.Background(), f.asset, "source:item:1", Object{"profile_revision": 1, "coverage_state": "current", "last_evaluated_at": Stamp(now.Add(-time.Minute))})
	}); e != nil {
		t.Fatal(e)
	}
	f.evaluateAlarms(t)
	items := historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))
	if len(items) != 1 || Str(items[0], "entry_kind") != "detector_baseline" {
		t.Fatal("baseline fabricated old transitions", items)
	}
	now = at.Add(301 * time.Second)
	f.evaluateAlarms(t)
	before := historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))
	if Str(problemPart(before[0], "after"), "detector_state") != "pending" {
		t.Fatal(before)
	}
	now = now.Add(time.Second)
	f.transitionWorkspace(t, "suspended", 1)
	now = now.Add(10 * time.Minute)
	if _, e := f.store.EvaluateCoverage(context.Background(), CoreWorkspace, 25); e != ErrWorkspaceInactive {
		t.Fatal(e)
	}
	if len(historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))) != len(before) {
		t.Fatal("paused worker invented transition time")
	}
	f.transitionWorkspace(t, "active", 2)
	f.evaluateAlarms(t)
	items = historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))
	if Str(items[0], "reason") != "workspace_resumed" || Str(problemPart(items[0], "after"), "detector_state") != "pending" || Str(problemPart(items[0], "after"), "gap_since") != Stamp(now) {
		t.Fatal("resume concealed continuity reset", items)
	}
}
func TestMonitoringTimelineTemplateProvenanceAndPositiveProjection(t *testing.T) {
	f := newFixture(t)
	asset := f.templateAsset(t)
	template, reviewer := f.approvedTemplate(t, "")
	path := operationalBase + "/assets/" + f.asset
	r := f.do("POST", path+"/monitoring-template", templateBinding(template), Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	asset = decodeObject(t, r)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(asset, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	items := historyItems(t, f.monitoringTimeline(t, "?entry_kind=profile"))
	for _, entry := range items {
		profile := problemPart(entry, "profile")
		if Str(profile, "template_id") != Str(template, "id") || Num(profile, "template_revision") != 1 {
			t.Fatal("template mapping history lost", entry)
		}
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		entry := tx.mem.MonitoringEntries[CoreWorkspace+":"+f.asset][0]
		entry["credential"] = "private-timeline-816"
		profile := problemPart(entry, "profile")
		profile["qualification_evidence"] = "private-timeline-816"
		profile["checks"] = []Object{{"key": "source:item:1", "max_age_seconds": 300, "credential": "private-timeline-816"}}
		profile["gap_alarm"] = Object{"enabled": false, "credential": "private-timeline-816"}
		entry["profile"] = profile
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(Marshal(f.monitoringTimeline(t, ""))), "private-timeline-816") {
		t.Fatal("positive nested projection leaked future fields")
	}
}
func TestMonitoringTimelineFiringMaintenanceContextIsRetained(t *testing.T) {
	f := newFixture(t)
	_, at, _ := f.alarmProfile(t, 0)
	now := at
	f.store.Clock = func() time.Time { return now }
	window := NewObject(now, Object{"asset_id": f.asset, "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(at.Add(-time.Second)), "ends_at": Stamp(at.Add(90 * time.Second))})
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.Put(context.Background(), "maintenance", window, 0) }); e != nil {
		t.Fatal(e)
	}
	f.evaluateAlarms(t)
	now = now.Add(time.Minute)
	f.evaluateAlarms(t)
	items := historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))
	firing := items[0]
	if Str(firing, "routing_at_firing") != "maintenance_suppressed" || Str(firing, "maintenance_id_at_firing") != Str(window, "id") {
		t.Fatal("alarm creation lost maintenance context", firing)
	}
	now = at.Add(91 * time.Second)
	if e := f.store.ReevaluateRouting(context.Background(), CoreWorkspace); e != nil {
		t.Fatal(e)
	}
	items = historyItems(t, f.monitoringTimeline(t, "?entry_kind=detector"))
	if Str(items[0], "routing_at_firing") != "maintenance_suppressed" {
		t.Fatal("current route rewrote historical creation context")
	}
}
