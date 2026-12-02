package platform

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestIncidentRootCauseDeterministicRankingAndSuppressions(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	f.store.Clock = func() time.Time { return now }
	lead := f.coverage(t)
	f.monitoringAsset(t)
	ctx := context.Background()

	// Create second upstream asset and service link + link_claim to f.asset.
	upstreamRes := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{
		"name": "Core-Router-Upstream", "source_id": "lab:core:up", "connector_id": f.connector, "type": "router", "owner": "NetOps", "site": "Tripoli DC",
	}, 0, true)
	if upstreamRes.Code != 201 {
		t.Fatal(upstreamRes.Code, upstreamRes.Body.String())
	}
	upstreamID := Str(decodeObject(t, upstreamRes), "id")

	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	for _, aid := range []string{f.asset, upstreamID} {
		lr := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
			"asset_id": aid, "service_id": Str(svc, "id"), "reason": "Shared core service",
		}, 0, true)
		if lr.Code != 201 {
			t.Fatal("link create:", lr.Code, lr.Body.String())
		}
		link := decodeObject(t, lr)
		restore := f.asUser(t, lead)
		ar := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
		restore()
		if ar.Code != 200 {
			t.Fatal("link approve:", ar.Code, ar.Body.String())
		}
	}

	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.discoveryPut(ctx, "link_claims", NewObject(now, Object{
			"kind":        "cable",
			"name":        "Core-Trunk",
			"site":        "Tripoli DC",
			"state":       "active",
			"source":      "operator",
			"source_ref":  "trunk-0",
			"observed_at": Stamp(now),
			"endpoint_a":  Object{"device": upstreamID, "if_name": "et-0/0/0"},
			"endpoint_b":  Object{"device": f.asset, "if_name": "et-0/0/1"},
		}), 0)
	}); err != nil {
		t.Fatal(err)
	}

	// Upstream fault precedes symptom by 5m.
	now = now.Add(-10 * time.Minute)
	evUp := f.event("up-fault-1", "firing", 1)
	evUp.SourceAssetID = "lab:core:up"
	evUp.OccurredAt = now
	evUp.Summary = "Upstream BGP down"
	f.apply(t, evUp)

	// Downstream symptom fault opens 5m later, plus create incident linked to symptom alert.
	now = now.Add(5 * time.Minute)
	evDown := f.event("down-symptom-1", "firing", 1)
	evDown.OccurredAt = now
	evDown.Summary = "Leaf packet loss"
	f.apply(t, evDown)

	var downAlert Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		downAlert, _ = tx.Find(ctx, "alerts", Object{"occurrence_id": "down-symptom-1"})
		return nil
	})
	incRes := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/incidents", Object{
		"summary": "Core reachability incident", "priority": "P1", "alert_id": Str(downAlert, "id"),
	}, 0, true)
	if incRes.Code != 201 {
		t.Fatal(incRes.Code, incRes.Body.String())
	}
	inc := decodeObject(t, incRes)

	rcRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/incidents/"+Str(inc, "id")+"/root-cause", nil, 0, true)
	if rcRes.Code != 200 {
		t.Fatalf("root-cause failed: %d %s", rcRes.Code, rcRes.Body.String())
	}
	rc := decodeObject(t, rcRes)
	if Str(rc, "scoring_model") != "deterministic-rule-graph-v1" || !strings.Contains(Str(rc, "limitations"), "ADR-011") {
		t.Fatalf("missing deterministic/AI-free model note: %+v", rc)
	}
	rawItems, _ := rc["items"].([]any)
	if len(rawItems) < 2 {
		t.Fatalf("expected at least 2 ranked hypotheses, got %+v", rc)
	}
	topMap, _ := rawItems[0].(map[string]any)
	top := Object(topMap)
	if Str(top, "asset_id") != upstreamID || Num(top, "score") < 100 {
		t.Fatalf("expected upstream topology neighbor first with >=100 score, got %+v", top)
	}

	// Verify explainable suppressions endpoint captures maintenance-suppressed alert.
	maint := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance", Object{
		"name": "Maint Suppr Window", "asset_id": upstreamID,
		"starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(30 * time.Minute)),
		"reason": "Hardware optics swap",
	}, 0, true))
	restore := f.asUser(t, lead)
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance/"+Str(maint, "id")+"/approve", Object{}, Num(maint, "version"), true)
	restore()

	evMaint := f.event("suppr-fault-1", "firing", 1)
	evMaint.SourceAssetID = "lab:core:up"
	evMaint.OccurredAt = now
	evMaint.Summary = "Suppressed interface flap during swap"
	f.apply(t, evMaint)

	supRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/suppressions?limit=50", nil, 0, true)
	if supRes.Code != 200 {
		t.Fatalf("suppressions failed: %d %s", supRes.Code, supRes.Body.String())
	}
	supObj := decodeObject(t, supRes)
	supItems, _ := supObj["items"].([]any)
	foundMaint := false
	for _, it := range supItems {
		mMap, _ := it.(map[string]any)
		mItem := Object(mMap)
		if Str(mItem, "suppression_reason") == "maintenance_window" && Str(mItem, "maintenance_name") == "Maint Suppr Window" {
			foundMaint = true
		}
	}
	if !foundMaint || Num(supObj, "suppressed_count") < 1 {
		t.Fatalf("expected maintenance_window suppression item, got %+v", supObj)
	}
}
