package platform

import (
	"context"
	"testing"
	"time"
)

func TestMaintenanceImpactSimulationDetectsServicesBudgetAndOverlaps(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	f.store.Clock = func() time.Time { return now }
	simPath := "/api/v1/workspaces/" + CoreWorkspace + "/maintenance/simulate-impact"

	// Validate bad inputs cleanly.
	bad := f.do("POST", simPath, Object{
		"asset_id":  f.asset,
		"starts_at": Stamp(now.Add(2 * time.Hour)),
		"ends_at":   Stamp(now.Add(1 * time.Hour)),
	}, 0, true)
	if bad.Code != 400 {
		t.Fatalf("expected 400 on inverted interval, got %d", bad.Code)
	}

	lead := f.coverage(t)
	_, _ = f.approvedMonitoring(t, `[{"key":"icmp","max_age_seconds":300}]`)

	// Create critical direct service without exclude_maintenance so a 2h window risks error budget.
	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	link := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
		"asset_id": f.asset, "service_id": Str(svc, "id"), "reason": "Direct dependency",
	}, 0, true))
	restore := f.asUser(t, lead)
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
	restore()

	// Create a second asset + second service connected via active link_claim.
	ctx := context.Background()
	var secondAssetID, secondSvcID string
	r2 := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{
		"name": "Dist-Switch-02", "source_id": "lab:dist:2", "connector_id": f.connector, "type": "switch", "owner": "NetOps", "site": "Tripoli DC",
	}, 0, true)
	if r2.Code != 201 {
		t.Fatalf("asset create failed: %d %s", r2.Code, r2.Body.String())
	}
	secondAssetID = Str(decodeObject(t, r2), "id")
	svc2 := f.createService(t, "Tripoli DC")
	secondSvcID = Str(svc2, "id")
	link2 := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
		"asset_id": secondAssetID, "service_id": secondSvcID, "reason": "Neighbor service",
	}, 0, true))
	restore = f.asUser(t, lead)
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link2, "id")+"/approve", Object{}, Num(link2, "version"), true)
	restore()

	// Record an active link claim between f.asset and secondAssetID.
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.discoveryPut(ctx, "link_claims", NewObject(now, Object{
			"kind":        "cable",
			"name":        "Uplink-01",
			"site":        "Tripoli DC",
			"state":       "active",
			"source":      "operator",
			"source_ref":  "patch-panel-1",
			"observed_at": Stamp(now),
			"endpoint_a":  Object{"device": f.asset, "if_name": "xe-0/0/1"},
			"endpoint_b":  Object{"device": secondAssetID, "if_name": "xe-0/0/2"},
		}), 0)
	}); err != nil {
		t.Fatal(err)
	}

	// Propose & approve strict 99.9% 7d SLO with exclude_maintenance=false (budget = 604.8s).
	svcPath := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id")
	pr := decodeObject(t, f.do("POST", svcPath+"/slo-propose", Object{
		"policy_json": `{"name":"Strict Non-Excluded","target_availability_pct":99.9,"window_days":7,"exclude_maintenance":false,"unknown_handling":"exclude","fast_burn_threshold":5,"slow_burn_threshold":2,"qualification_evidence":"Synthetic verification"}`,
		"reason":      "Propose test policy",
	}, Num(svc, "version"), true))
	h := Str(monitoringProfile(pr, "slo_candidate"), "definition_hash")
	restore = f.asUser(t, lead)
	_ = f.do("POST", svcPath+"/slo-approve", Object{"definition_hash": h, "reason": "Approve test"}, Num(pr, "version"), true)
	restore()

	// Create overlapping maintenance window on secondAssetID.
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance", Object{
		"name": "Overlap check", "asset_id": secondAssetID,
		"starts_at": Stamp(now.Add(90 * time.Minute)), "ends_at": Stamp(now.Add(150 * time.Minute)),
		"reason": "Scheduled fiber check",
	}, 0, true)

	// Simulate 2-hour window [now+60m, now+180m] -> budget 604.8s < 7200s -> critical risk, overlaps=1, adjacent=1.
	sim := f.do("POST", simPath, Object{
		"asset_id":  f.asset,
		"starts_at": Stamp(now.Add(60 * time.Minute)),
		"ends_at":   Stamp(now.Add(180 * time.Minute)),
	}, 0, true)
	if sim.Code != 200 {
		t.Fatalf("simulate-impact failed: %d %s", sim.Code, sim.Body.String())
	}
	res := decodeObject(t, sim)
	if Num(res, "direct_service_count") != 1 || Num(res, "adjacent_service_count") != 1 ||
		Str(res, "risk_level") != "critical" || Str(res, "side_effects") != "none_read_only_simulation" ||
		len(res["overlapping_windows"].([]any)) != 1 || len(res["adjacent_assets"].([]any)) != 1 {
		t.Fatalf("unexpected impact simulation result: %+v", res)
	}
}
