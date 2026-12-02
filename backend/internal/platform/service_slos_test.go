package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func testSLOPolicyJSON(targetPct float64, unknownHandling string, slowBurn, fastBurn float64) string {
	return fmt.Sprintf(
		`{"name":"Core Reachability","target_availability_pct":%g,"window_days":7,"exclude_maintenance":true,"unknown_handling":%q,"fast_burn_threshold":%g,"slow_burn_threshold":%g,"qualification_evidence":"Synthetic service availability unit verification"}`,
		targetPct, unknownHandling, fastBurn, slowBurn,
	)
}

func TestServiceSLOPolicyValidationAndGovernance(t *testing.T) {
	f := newFixture(t)
	lead := f.coverage(t)
	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id")

	// Reject malformed / invalid policy shapes before any mutation.
	badPolicies := []string{
		`{`,
		`{"name":"x","unknown":1,"target_availability_pct":99.9,"window_days":7,"exclude_maintenance":true,"unknown_handling":"exclude","fast_burn_threshold":10,"slow_burn_threshold":2,"qualification_evidence":"ok"}`,
		testSLOPolicyJSON(100, "exclude", 2, 10),
		testSLOPolicyJSON(0, "exclude", 2, 10),
		testSLOPolicyJSON(99.5, "assume_healthy", 2, 10),
		testSLOPolicyJSON(99.5, "exclude", 12, 6),
		`{"name":"Core","target_availability_pct":99.5,"window_days":0,"exclude_maintenance":true,"unknown_handling":"exclude","fast_burn_threshold":10,"slow_burn_threshold":2,"qualification_evidence":"ok"}`,
	}
	for i, raw := range badPolicies {
		r := f.do("POST", base+"/slo-propose", Object{"policy_json": raw, "reason": "Test invalid"}, Num(svc, "version"), true)
		if r.Code != 400 {
			t.Fatalf("case %d: expected 400 for invalid SLO policy, got %d: %s", i, r.Code, r.Body.String())
		}
	}

	// Propose valid SLO policy as bootstrap engineer/admin.
	propose := f.keyed(base+"/slo-propose", Object{
		"policy_json": testSLOPolicyJSON(99.9, "exclude", 2, 10),
		"reason":      "Initial production SLO target",
	}, Num(svc, "version"), "slo-propose-1")
	if propose.Code != 200 {
		t.Fatalf("slo-propose failed: %d %s", propose.Code, propose.Body.String())
	}
	proposed := decodeObject(t, propose)
	cand := monitoringProfile(proposed, "slo_candidate")
	hash := Str(cand, "definition_hash")
	if Str(cand, "state") != "draft" || hash == "" || len(monitoringProfile(proposed, "slo_policy")) != 0 {
		t.Fatalf("unexpected candidate state after propose: %+v", proposed)
	}

	// Proposer cannot self-approve (separation of duty).
	if r := f.do("POST", base+"/slo-approve", Object{"definition_hash": hash, "reason": "Self approve"}, Num(proposed, "version"), true); r.Code != 403 {
		t.Fatalf("expected 403 on self-approval, got %d", r.Code)
	}

	// Lead approval rejects stale If-Match and wrong hash with ErrConflict (412).
	restore := f.asUser(t, lead)
	if r := f.do("POST", base+"/slo-approve", Object{"definition_hash": hash, "reason": "Stale version"}, Num(svc, "version"), true); r.Code != 412 {
		t.Fatalf("expected 412 on stale If-Match, got %d", r.Code)
	}
	if r := f.do("POST", base+"/slo-approve", Object{"definition_hash": strings.Repeat("0", 64), "reason": "Bad hash"}, Num(proposed, "version"), true); r.Code != 412 {
		t.Fatalf("expected 412 on hash mismatch, got %d", r.Code)
	}
	approve := f.keyed(base+"/slo-approve", Object{"definition_hash": hash, "reason": "Verified SLO denominator"}, Num(proposed, "version"), "slo-approve-1")
	if approve.Code != 200 {
		restore()
		t.Fatalf("slo-approve failed: %d %s", approve.Code, approve.Body.String())
	}
	approved := decodeObject(t, approve)
	active := monitoringProfile(approved, "slo_policy")
	if Str(active, "state") != "active" || len(monitoringProfile(approved, "slo_candidate")) != 0 {
		restore()
		t.Fatalf("expected active slo_policy and cleared candidate, got %+v", approved)
	}

	// Lead retires the active SLO cleanly.
	retire := f.keyed(base+"/slo-retire", Object{"definition_hash": hash, "reason": "Superseded SLO"}, Num(approved, "version"), "slo-retire-1")
	restore()
	if retire.Code != 200 {
		t.Fatalf("slo-retire failed: %d %s", retire.Code, retire.Body.String())
	}
	retired := decodeObject(t, retire)
	if Str(monitoringProfile(retired, "slo_policy"), "state") != "retired" {
		t.Fatalf("expected retired slo_policy state, got %+v", retired)
	}
}

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestServiceAvailabilityIntervalsBudgetsAndBurnRates(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	t0 := now
	f.store.Clock = func() time.Time { return now }

	lead := f.coverage(t)
	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	availPath := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id") + "/availability"

	// Invalid query combinations must fail cleanly with 400.
	for _, q := range []string{"?window=99d", "?from=" + Stamp(t0), "?window=1h&from=" + Stamp(t0) + "&to=" + Stamp(t0.Add(time.Hour)), "?extra=1"} {
		if r := f.do("GET", availPath+q, nil, 0, true); r.Code != 400 {
			t.Fatalf("expected 400 for query %q, got %d", q, r.Code)
		}
	}

	// Service with zero approved components must stay explicitly unknown (never 100%).
	emptyRes := f.do("GET", availPath+"?window=1h", nil, 0, true)
	if emptyRes.Code != 200 {
		t.Fatalf("empty service availability returned %d: %s", emptyRes.Code, emptyRes.Body.String())
	}
	emptyObj := decodeObject(t, emptyRes)
	if !approxEqual(numFloat(emptyObj, "unknown_seconds"), 3600, 0.5) || numFloat(emptyObj, "available_seconds") != 0 {
		t.Fatalf("expected 3600s unknown for unlinked service, got %+v", emptyObj)
	}
	emptySLI := monitoringProfile(emptyObj, "sli")
	if emptySLI["measured_availability_pct"] != nil || Str(emptySLI, "burn_alert_state") != "slo_not_configured" {
		t.Fatalf("expected null measured_availability_pct and slo_not_configured, got %+v", emptySLI)
	}

	// Provision monitored asset (activated_at = t0) and approve service link.
	_, _ = f.approvedMonitoring(t, `[{"key":"icmp","max_age_seconds":300}]`)
	linkResp := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
		"asset_id": f.asset, "service_id": Str(svc, "id"), "reason": "Core dependency",
	}, 0, true)
	if linkResp.Code != 201 {
		t.Fatalf("link create failed: %d %s", linkResp.Code, linkResp.Body.String())
	}
	link := decodeObject(t, linkResp)
	restore := f.asUser(t, lead)
	linkApprove := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
	restore()
	if linkApprove.Code != 200 {
		t.Fatalf("link approve failed: %d %s", linkApprove.Code, linkApprove.Body.String())
	}

	// Schedule & approve maintenance window [t0+30m, t0+40m] (600s).
	maintResp := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance", Object{
		"name": "Carrier splice", "asset_id": f.asset,
		"starts_at": Stamp(t0.Add(30 * time.Minute)), "ends_at": Stamp(t0.Add(40 * time.Minute)),
		"reason": "Scheduled maintenance",
	}, 0, true)
	if maintResp.Code != 201 {
		t.Fatalf("maintenance create failed: %d %s", maintResp.Code, maintResp.Body.String())
	}
	maint := decodeObject(t, maintResp)
	restore = f.asUser(t, lead)
	maintApp := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance/"+Str(maint, "id")+"/approve", Object{}, Num(maint, "version"), true)
	restore()
	if maintApp.Code != 200 {
		t.Fatalf("maintenance approve failed: %d %s", maintApp.Code, maintApp.Body.String())
	}

	// Simulate outage [t0+10m, t0+20m] (600s) and last_seen = t0+55m (15m grace -> covered to t0+70m).
	ctx := context.Background()
	now = t0.Add(10 * time.Minute)
	evFire := f.event("slo-outage-1", "firing", 1)
	evFire.OccurredAt = now
	f.apply(t, evFire)
	now = t0.Add(20 * time.Minute)
	evRec := f.event("slo-outage-1", "recovered", 2)
	evRec.OccurredAt = now
	f.apply(t, evRec)

	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(ctx, "assets", f.asset)
		if err != nil {
			return err
		}
		asset["last_seen"] = Stamp(t0.Add(55 * time.Minute))
		return tx.Put(ctx, "assets", asset, Num(asset, "version"))
	}); err != nil {
		t.Fatal(err)
	}

	// Move clock to t0+90m so [t0+70m, t0+90m] (1200s) is stale/unknown.
	now = t0.Add(90 * time.Minute)

	// 1) Check exact [t0, t0+60m] interval: 2400s up, 600s down, 600s maint, 0s unknown.
	hrRes := f.do("GET", availPath+"?from="+Stamp(t0)+"&to="+Stamp(t0.Add(60*time.Minute)), nil, 0, true)
	if hrRes.Code != 200 {
		t.Fatalf("1h interval failed: %d %s", hrRes.Code, hrRes.Body.String())
	}
	hr := decodeObject(t, hrRes)
	if !approxEqual(numFloat(hr, "available_seconds"), 2400, 1) ||
		!approxEqual(numFloat(hr, "unavailable_seconds"), 600, 1) ||
		!approxEqual(numFloat(hr, "excluded_maintenance_seconds"), 600, 1) ||
		!approxEqual(numFloat(hr, "unknown_seconds"), 0, 1) {
		t.Fatalf("unexpected 60m interval breakdown: %+v", hr)
	}

	// Helper to replace active SLO on service.
	applySLO := func(target float64, unknownMode string, slow, fast float64) Object {
		svcPath := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id")
		curr := decodeObject(t, f.do("GET", svcPath, nil, 0, true))
		pr := decodeObject(t, f.do("POST", svcPath+"/slo-propose", Object{
			"policy_json": testSLOPolicyJSON(target, unknownMode, slow, fast),
			"reason":      "Test SLO update",
		}, Num(curr, "version"), true))
		h := Str(monitoringProfile(pr, "slo_candidate"), "definition_hash")
		rest := f.asUser(t, lead)
		ap := f.do("POST", svcPath+"/slo-approve", Object{"definition_hash": h, "reason": "Approve test SLO"}, Num(pr, "version"), true)
		rest()
		if ap.Code != 200 {
			t.Fatalf("applySLO failed: %d %s", ap.Code, ap.Body.String())
		}
		return decodeObject(t, ap)
	}

	// 2) [t0, t0+90m] with exclude unknown_handling + 99% target -> fast_burn.
	// last_seen=t0+55m + 15m grace -> covered up to t0+70m.
	// available=3000 ([t0..10m]+[20..30m]+[40..70m]), unavailable=600, maint=600, unknown=1200 ([t0+70..90m])
	// -> eligible=3600, pct=3000/3600*100=83.33%, wb=(600/3600)/0.01=16.67 >= 10 -> fast_burn.
	svc = applySLO(99.0, "exclude", 2, 10)
	resEx := f.do("GET", availPath+"?from="+Stamp(t0)+"&to="+Stamp(t0.Add(90*time.Minute)), nil, 0, true)
	if resEx.Code != 200 {
		t.Fatal(resEx.Code, resEx.Body.String())
	}
	ex := decodeObject(t, resEx)
	sliEx := monitoringProfile(ex, "sli")
	if !approxEqual(numFloat(ex, "available_seconds"), 3000, 1) ||
		!approxEqual(numFloat(ex, "unknown_seconds"), 1200, 1) ||
		!approxEqual(numFloat(sliEx, "eligible_seconds"), 3600, 1) ||
		!approxEqual(numFloat(sliEx, "measured_availability_pct"), 3000.0/3600.0*100.0, 0.1) ||
		Str(sliEx, "burn_alert_state") != "fast_burn" {
		t.Fatalf("unexpected exclude SLI result: breakdown=%+v sli=%+v", ex, sliEx)
	}

	// 3) count_as_bad counts the 1200s unknown gap as bad -> eligible=4800, bad=1800, pct=(3000/4800)*100=62.5%.
	// Also verify slow_burn when burn is between slow=2 and fast=100 (wb = (1800/4800)/0.05 = 7.5).
	svc = applySLO(95.0, "count_as_bad", 2, 100)
	resBad := f.do("GET", availPath+"?from="+Stamp(t0)+"&to="+Stamp(t0.Add(90*time.Minute)), nil, 0, true)
	if resBad.Code != 200 {
		t.Fatal(resBad.Code, resBad.Body.String())
	}
	sliBad := monitoringProfile(decodeObject(t, resBad), "sli")
	if !approxEqual(numFloat(sliBad, "eligible_seconds"), 4800, 1) ||
		!approxEqual(numFloat(sliBad, "bad_seconds"), 1800, 1) ||
		!approxEqual(numFloat(sliBad, "measured_availability_pct"), 3000.0/4800.0*100.0, 0.1) ||
		Str(sliBad, "burn_alert_state") != "slow_burn" {
		t.Fatalf("unexpected count_as_bad/slow_burn SLI result: %+v", sliBad)
	}

	// Verify exact JSON encoding / absence of NaN.
	raw, err := json.Marshal(decodeObject(t, resBad))
	if err != nil || strings.Contains(string(raw), "NaN") {
		t.Fatalf("invalid JSON response: %v", err)
	}
}

func TestServiceSLOBurnAlertTriggerAndRecovery(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	t0 := now
	f.store.Clock = func() time.Time { return now }

	lead := f.coverage(t)
	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	svcBase := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id")

	// Evaluating burn alert without an active SLO must conflict (412).
	if r := f.keyed(svcBase+"/evaluate-burn-alert", Object{}, Num(svc, "version"), "burn-no-slo"); r.Code != 412 {
		t.Fatalf("expected 412 without active SLO, got %d", r.Code)
	}

	_, _ = f.approvedMonitoring(t, `[{"key":"icmp","max_age_seconds":300}]`)
	link := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
		"asset_id": f.asset, "service_id": Str(svc, "id"), "reason": "SLO dependency",
	}, 0, true))
	restore := f.asUser(t, lead)
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
	restore()

	// Recover any fixture-seeded firing alerts on f.asset before t0 so controlled outage drives burn.
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "alerts")
		if err != nil {
			return err
		}
		for _, al := range rows {
			if Str(al, "asset_id") == f.asset && Str(al, "state") == "firing" {
				al["state"], al["recovered_at"], al["observed_at"] = "recovered", Stamp(t0.Add(-5*time.Minute)), Stamp(t0.Add(-5*time.Minute))
				if err := tx.Put(ctx, "alerts", al, Num(al, "version")); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Fire 30m outage ([t0+10m, t0+40m]) across 90m history so 7d budget (>99.9%) exceeds fast_burn=2.
	now = t0.Add(10 * time.Minute)
	evF := f.event("slo-burn-outage", "firing", 1)
	evF.OccurredAt = now
	f.apply(t, evF)
	now = t0.Add(40 * time.Minute)
	evR := f.event("slo-burn-outage", "recovered", 2)
	evR.OccurredAt = now
	f.apply(t, evR)
	now = t0.Add(60 * time.Minute)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(ctx, "assets", f.asset)
		if err != nil {
			return err
		}
		asset["last_seen"] = Stamp(now)
		return tx.Put(ctx, "assets", asset, Num(asset, "version"))
	}); err != nil {
		t.Fatal(err)
	}

	// Propose & approve strict 99.99% (1d) SLO -> guaranteed fast_burn -> firing critical alert.
	pr := decodeObject(t, f.do("POST", svcBase+"/slo-propose", Object{
		"policy_json": `{"name":"Tight Core SLO","target_availability_pct":99.99,"window_days":1,"exclude_maintenance":true,"unknown_handling":"exclude","fast_burn_threshold":5,"slow_burn_threshold":2,"qualification_evidence":"Synthetic verification"}`,
		"reason":      "Propose strict SLO",
	}, Num(decodeObject(t, f.do("GET", svcBase, nil, 0, true)), "version"), true))
	h := Str(monitoringProfile(pr, "slo_candidate"), "definition_hash")
	restore = f.asUser(t, lead)
	ap := decodeObject(t, f.do("POST", svcBase+"/slo-approve", Object{"definition_hash": h, "reason": "Approve strict SLO"}, Num(pr, "version"), true))
	restore()

	eval1 := f.keyed(svcBase+"/evaluate-burn-alert", Object{}, Num(ap, "version"), "burn-eval-1")
	if eval1.Code != 200 {
		t.Fatalf("burn eval failed: %d %s", eval1.Code, eval1.Body.String())
	}
	res1 := decodeObject(t, eval1)
	if Str(res1, "burn_alert_state") != "fast_burn" || Str(res1, "action_taken") != "alert_fired" || Str(res1, "alert_state") != "firing" {
		t.Fatalf("expected fast_burn alert fired, got %+v", res1)
	}
	alertID := Str(res1, "alert_id")
	var firedAlert Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		firedAlert, err = tx.Get(ctx, "alerts", alertID)
		return err
	})
	if Str(firedAlert, "severity") != "critical" || Str(firedAlert, "origin") != "slo_burn" {
		t.Fatalf("unexpected burn alert record: %+v", firedAlert)
	}

	// Advance clock by 2 days so outage ages out of 1d window, keep asset fresh -> burn normalizes and alert recovers.
	now = now.Add(48 * time.Hour)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(ctx, "assets", f.asset)
		if err != nil {
			return err
		}
		asset["last_seen"] = Stamp(now)
		mp := monitoringProfile(asset, "monitoring_profile")
		mp["activated_at"] = Stamp(now.Add(-24 * time.Hour))
		asset["monitoring_profile"] = mp
		return tx.Put(ctx, "assets", asset, Num(asset, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	eval2 := f.keyed(svcBase+"/evaluate-burn-alert", Object{}, Num(ap, "version"), "burn-eval-2")
	if eval2.Code != 200 {
		t.Fatalf("recovery burn eval failed: %d %s", eval2.Code, eval2.Body.String())
	}
	res2 := decodeObject(t, eval2)
	if Str(res2, "burn_alert_state") != "normal" || Str(res2, "action_taken") != "alert_recovered" || Str(res2, "alert_state") != "recovered" {
		t.Fatalf("expected normal burn alert recovery, got %+v", res2)
	}
}
