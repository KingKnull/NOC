package platform

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"
)

func TestOperationalReportsMTTDNoiseDedupAndPaging(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	now := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	t0 := now
	f.store.Clock = func() time.Time { return now }

	// Seed scoped event receipts (3 receipts for 2 unique occurrences => 1 coalesced => 33.33% dedup reduction)
	// plus alerts covering valid MTTD lag, missing observation clock, maintenance suppression,
	// retired detector, auto-recovered unactioned, and incident-linked actionable alerts,
	// plus notification lifecycle states separating gateway acceptance, delivery callback, retry, and human ack.
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		tx.mem.Receipts["rc-1"] = Receipt{
			ID: "rc-1", Workspace: CoreWorkspace, Connector: f.connector, EventID: "se-1",
			Status: "processed", Created: t0.Add(5 * time.Minute),
			Event: Event{ConditionKey: "cpu", OccurrenceID: "occ-1", SourceAssetID: "lab:host:1"},
		}
		tx.mem.Receipts["rc-2"] = Receipt{
			ID: "rc-2", Workspace: CoreWorkspace, Connector: f.connector, EventID: "se-2",
			Status: "processed", Created: t0.Add(6 * time.Minute),
			Event: Event{ConditionKey: "cpu", OccurrenceID: "occ-1", SourceAssetID: "lab:host:1"},
		}
		tx.mem.Receipts["rc-3"] = Receipt{
			ID: "rc-3", Workspace: CoreWorkspace, Connector: f.connector, EventID: "se-3",
			Status: "processed", Created: t0.Add(7 * time.Minute),
			Event: Event{ConditionKey: "if", OccurrenceID: "occ-2", SourceAssetID: "lab:host:1"},
		}

		// Alert 1: Actionable (incident-linked), 30s MTTD lag.
		a1 := NewObject(t0.Add(10*time.Minute), Object{
			"asset_id": f.asset, "asset_name": "core-01", "site": "Tripoli DC",
			"state": "firing", "severity": "critical", "origin": "source_event",
			"occurrence_id": "occ-1", "routing": "active",
			"observed_at": Stamp(t0.Add(9*time.Minute + 30*time.Second)),
			"detected_at": Stamp(t0.Add(10 * time.Minute)), "detection_clock": "source_event",
		})
		if err := tx.Put(context.Background(), "alerts", a1, 0); err != nil {
			return err
		}
		inc := NewObject(t0.Add(11*time.Minute), Object{
			"number": "INC-900", "site": "Tripoli DC", "state": "open", "priority": "p1",
			"alert_id": Str(a1, "id"), "summary": "Linked actionable alert",
		})
		if err := tx.Put(context.Background(), "incidents", inc, 0); err != nil {
			return err
		}

		// Alert 2: Maintenance suppressed (non-actioned), 90s MTTD lag -> mean lag = 60s.
		a2 := NewObject(t0.Add(20*time.Minute), Object{
			"asset_id": f.asset, "asset_name": "core-01", "site": "Tripoli DC",
			"state": "firing", "severity": "warning", "origin": "metric_condition",
			"occurrence_id": "occ-2", "routing": "maintenance_suppressed",
			"observed_at": Stamp(t0.Add(18*time.Minute + 30*time.Second)),
			"detected_at": Stamp(t0.Add(20 * time.Minute)), "detection_clock": "source_sample",
		})
		if err := tx.Put(context.Background(), "alerts", a2, 0); err != nil {
			return err
		}

		// Alert 3: Retired detector with missing observed_at.
		a3 := NewObject(t0.Add(25*time.Minute), Object{
			"asset_id": f.asset, "asset_name": "core-01", "site": "Tripoli DC",
			"state": "firing", "severity": "major", "origin": "metric_condition",
			"occurrence_id": "occ-3", "routing": "condition_retired", "condition_evaluation_state": "retired",
			"detected_at": Stamp(t0.Add(25 * time.Minute)), "detection_clock": "local_evaluation",
		})
		if err := tx.Put(context.Background(), "alerts", a3, 0); err != nil {
			return err
		}

		// Notifications: one delivered+acked, one retry.
		n1 := NewObject(t0.Add(10*time.Minute), Object{
			"alert_id": Str(a1, "id"), "site": "Tripoli DC", "stage": 1, "channel": "primary",
			"route": "local_smtp", "state": "gateway_accepted", "delivery_state": "delivered",
			"attempts": 1, "gateway_accepted_at": Stamp(t0.Add(10*time.Minute + 2*time.Second)),
			"ack_state": "acknowledged", "acknowledged_by_id": "op-1", "acknowledged_at": Stamp(t0.Add(12 * time.Minute)), "ack_source": "console",
		})
		if err := tx.Put(context.Background(), "notifications", n1, 0); err != nil {
			return err
		}
		n2 := NewObject(t0.Add(15*time.Minute), Object{
			"alert_id": Str(a1, "id"), "site": "Tripoli DC", "stage": 2, "channel": "fallback",
			"route": "local_webhook", "state": "retry", "delivery_state": "ambiguous",
			"attempts": 2, "ack_state": "awaiting",
		})
		return tx.Put(context.Background(), "notifications", n2, 0)
	})
	if err != nil {
		t.Fatal(err)
	}

	now = t0.Add(40 * time.Minute)
	q := "?site=Tripoli%20DC&from=" + Stamp(t0) + "&to=" + Stamp(now)

	// 1. MTTD Report
	mttdRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/mttd"+q, nil, 0, true)
	if mttdRes.Code != 200 {
		t.Fatalf("mttd failed: %d %s", mttdRes.Code, mttdRes.Body.String())
	}
	mttdSum := monitoringProfile(decodeObject(t, mttdRes), "summary")
	if Num(mttdSum, "detection_samples") != 2 || Num(mttdSum, "missing_observation") != 1 {
		t.Fatalf("unexpected mttd counts: %+v", mttdSum)
	}
	if math.Abs(numFloat(mttdSum, "mean_detection_seconds")-60.0) > 1e-6 || math.Abs(numFloat(mttdSum, "max_detection_seconds")-90.0) > 1e-6 {
		t.Fatalf("unexpected mttd means: %+v", mttdSum)
	}

	// 2. Noise & Dedup Report
	noiseRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/noise"+q, nil, 0, true)
	if noiseRes.Code != 200 {
		t.Fatalf("noise failed: %d %s", noiseRes.Code, noiseRes.Body.String())
	}
	noiseSum := monitoringProfile(decodeObject(t, noiseRes), "summary")
	if Num(noiseSum, "total_receipts") != 3 || Num(noiseSum, "distinct_occurrences") != 2 || Num(noiseSum, "coalesced_events") != 1 {
		t.Fatalf("unexpected dedup metrics: %+v", noiseSum)
	}
	if Num(noiseSum, "actionable_alerts") != 1 || Num(noiseSum, "maintenance_suppressed") != 1 || Num(noiseSum, "retired_alerts") != 1 {
		t.Fatalf("unexpected noise metrics: %+v", noiseSum)
	}
	if math.Abs(numFloat(noiseSum, "dedup_reduction_pct")-(100.0/3.0)) > 1e-4 {
		t.Fatalf("expected 33.3333%% dedup reduction, got %v", noiseSum["dedup_reduction_pct"])
	}

	// 3. Paging Delivery & Engagement Report
	pagingRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/paging"+q, nil, 0, true)
	if pagingRes.Code != 200 {
		t.Fatalf("paging failed: %d %s", pagingRes.Code, pagingRes.Body.String())
	}
	pagingSum := monitoringProfile(decodeObject(t, pagingRes), "summary")
	if Num(pagingSum, "cohort_notifications") != 2 || Num(pagingSum, "delivered_callback_count") != 1 || Num(pagingSum, "human_acknowledged_count") != 1 || Num(pagingSum, "retry_count") != 1 {
		t.Fatalf("unexpected paging metrics: %+v", pagingSum)
	}
	if math.Abs(numFloat(pagingSum, "delivery_confirmed_pct")-50.0) > 1e-6 || math.Abs(numFloat(pagingSum, "responder_engagement_pct")-50.0) > 1e-6 {
		t.Fatalf("unexpected paging pct metrics: %+v", pagingSum)
	}

	// 4. CSV Exports
	for _, kind := range []string{"mttd", "noise", "paging"} {
		csvRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/"+kind+q+"&format=csv", nil, 0, true)
		if csvRes.Code != 200 || !strings.Contains(csvRes.Body.String(), "report_id") {
			t.Fatalf("%s CSV failed: %d %s", kind, csvRes.Code, csvRes.Body.String())
		}
	}
}
