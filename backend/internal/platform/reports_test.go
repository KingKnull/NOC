package platform

import (
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestIncidentReportCohortRestorationAndMissingEvidence(t *testing.T) {
	asOf := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	from, to := asOf.Add(-4*time.Hour), asOf.Add(-time.Hour)
	row := func(opened, restored time.Time, state string) Object {
		return Object{"id": ID(), "created_at": Stamp(opened), "restored_at": Stamp(restored), "state": state}
	}
	rows := []Object{
		row(from, asOf.Add(-30*time.Minute), "resolved"), // restoration after the opening interval
		row(from.Add(time.Hour), from.Add(2*time.Hour), "closed"),
		row(from.Add(time.Hour), from.Add(2*time.Hour), "investigating"), // reopened
		row(from.Add(time.Hour), from, "resolved"),                       // negative duration
		row(to, asOf, "resolved"),                                        // exclusive end
		{"id": ID(), "created_at": "malformed", "state": "resolved"},
		{"id": ID(), "created_at": Stamp(from), "state": "closed"},
		row(from, asOf.Add(time.Hour), "resolved"),
	}
	stats, items := incidentReport(rows, from, to, asOf)
	if Num(stats, "cohort_incidents") != 6 || len(items) != 6 || Num(stats, "restoration_samples") != 2 ||
		Num(stats, "invalid_restoration") != 2 || Num(stats, "not_currently_restored") != 1 || Num(stats, "missing_restoration") != 1 ||
		Num(stats, "missing_or_invalid_opening") != 1 || stats["mean_recorded_restoration_seconds"] != float64(8100) {
		t.Fatal("incorrect cohort or restoration denominator", stats)
	}
	empty, _ := incidentReport(nil, from, to, asOf)
	if empty["mean_recorded_restoration_seconds"] != nil {
		t.Fatal("missing evidence became a zero-duration measurement")
	}
}

func TestCoverageReportKeepsUnknownFreshnessAndScopedBindingsExplicit(t *testing.T) {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	assets := []Object{
		{"id": ID(), "state": "healthy", "last_seen": Stamp(now), "connector_id": "in-scope", "source_id": "a"},
		{"id": ID(), "state": "healthy", "last_seen": Stamp(now.Add(-6 * time.Minute))},
		{"id": ID(), "state": "unknown"},
		{"id": ID(), "state": "healthy", "last_seen": Stamp(now.Add(2 * time.Minute))},
		{"id": ID(), "last_seen": "bad", "connector_id": "out-of-scope", "source_id": "b"},
	}
	connectors := []Object{{"id": "in-scope", "state": "connected", "last_seen": Stamp(now)}, {"id": ID(), "state": "disabled", "last_seen": Stamp(now)}}
	stats, items := coverageReport(assets, connectors, now)
	if Num(stats, "current_assets") != 1 || Num(stats, "unverified_connector_bindings") != 1 || Num(stats, "current_connector_heartbeats") != 1 {
		t.Fatal(stats)
	}
	counts := stats["asset_freshness"].(Object)
	for _, key := range []string{"current", "stale", "never_observed", "clock_skewed", "invalid_timestamp"} {
		if Num(counts, key) != 1 {
			t.Fatal("missing freshness category", counts)
		}
	}
	if Str(items[3], "state") != "unknown" || Str(items[3], "observed_state") != "healthy" {
		t.Fatal("stale observation presented as current healthy state", items)
	}
}

func TestScopedReportsCSVWhitelistAuditAndAccessRecheck(t *testing.T) {
	f := newFixture(t)
	now := f.store.Clock()
	incident := NewObject(now.Add(-time.Hour), Object{"number": "INC-REPORT", "site": "Tripoli DC", "state": "resolved", "owner": " \t=HYPERLINK(\"secret\")", "restored_at": Stamp(now), "description": "never-export-body-9831", "timeline": []any{Object{"audience": "restricted", "body": "never-export-note-9831"}}})
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.Put(context.Background(), "incidents", incident, 0) }); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/reports/incidents?from=" + Stamp(now.Add(-2*time.Hour)) + "&to=" + Stamp(now)
	response := f.do("GET", path+"&format=csv", nil, 0, true)
	if response.Code != 200 || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/csv") || strings.Contains(response.Body.String(), "never-export") {
		t.Fatal("export exposed narrative or failed", response.Code, response.Body.String())
	}
	rows, err := csv.NewReader(strings.NewReader(response.Body.String())).ReadAll()
	if err != nil || len(rows) != 2 || !strings.HasPrefix(rows[1][10], "'") {
		t.Fatal("CSV formula not neutralized", rows, err)
	}
	for _, attack := range []string{"=cmd", "+cmd", "-cmd", "@cmd", " \n=cmd", "\u2003=cmd", "\rtext"} {
		if !strings.HasPrefix(csvCell(attack), "'") {
			t.Fatal("unsafe spreadsheet cell", attack)
		}
	}
	secondary := f.coverage(t)
	f.auth.mu.Lock()
	membership := f.auth.Memberships[secondary][0]
	membership.Sites = []string{"Benghazi"}
	f.auth.Memberships[secondary][0] = membership
	f.auth.mu.Unlock()
	restore := f.asUser(t, secondary)
	response = f.do("GET", path, nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), "INC-REPORT") {
		t.Fatal("site scope leak", response.Body.String())
	}
	response = f.do("GET", path+"&site=Tripoli%20DC&format=csv", nil, 0, true)
	if response.Code != 404 {
		t.Fatal("foreign site exported")
	}
	restore()
	f.transitionWorkspace(t, "suspended", 1)
	if response = f.do("GET", path+"&format=csv", nil, 0, true); response.Code != 200 {
		t.Fatal("retained admin evidence cannot be exported", response.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[secondary][0].Role = "operator"
	f.auth.mu.Unlock()
	restore = f.asUser(t, secondary)
	response = f.do("GET", path+"&format=csv", nil, 0, true)
	restore()
	if response.Code != 404 {
		t.Fatal("retry bypassed suspended workspace permissions")
	}
	f.store.mu.Lock()
	found := false
	for _, record := range f.store.mem.Audit[CoreWorkspace] {
		if Str(record, "action") == "report.csv" {
			found = true
		}
	}
	f.store.mu.Unlock()
	if !found {
		t.Fatal("export not audited")
	}
}

func TestReportRejectsInvalidIntervalsAndOversizeScope(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/reports/"
	for _, query := range []string{"", "?from=bad&to=bad", "?from=2026-01-01T00:00:00&to=2026-02-01T00:00:00", "?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z", "?from=2020-01-01T00:00:00Z&to=2026-01-01T00:00:00Z"} {
		if response := f.do("GET", base+"incidents"+query, nil, 0, true); response.Code != 400 {
			t.Fatal("invalid interval accepted", query, response.Code)
		}
	}
	for _, query := range []string{"?from=2026-01-01T00:00:00Z", "?format=json&format=csv", "?format=pdf"} {
		if response := f.do("GET", base+"coverage"+query, nil, 0, true); response.Code != 400 {
			t.Fatal("ambiguous or unsupported report parameter accepted", query, response.Code)
		}
	}
	f.store.mu.Lock()
	for i := 0; i < reportRowLimit+1; i++ {
		row := NewObject(f.store.Clock(), Object{"name": "Budget fixture", "site": "Tripoli DC"})
		f.store.mem.Rows[CoreWorkspace]["assets"][Str(row, "id")] = row
	}
	f.store.mu.Unlock()
	if response := f.do("GET", base+"coverage", nil, 0, true); response.Code != 413 || !strings.Contains(response.Body.String(), "report_limit") {
		t.Fatal("partial report returned as complete", response.Code, response.Body.String())
	}
}

func TestReportSLACohortAndCSVExport(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	t0 := now
	f.store.Clock = func() time.Time { return now }

	lead := f.coverage(t)
	svc := f.approveCatalog(t, f.createService(t, "Tripoli DC"), lead)
	_, _ = f.approvedMonitoring(t, `[{"key":"icmp","max_age_seconds":300}]`)
	link := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links", Object{
		"asset_id": f.asset, "service_id": Str(svc, "id"), "reason": "SLA dependency",
	}, 0, true))
	restore := f.asUser(t, lead)
	_ = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
	restore()

	// Fresh asset across [t0, t0+60m] -> 100% measured availability -> compliant with 99.9% SLO.
	ctx := context.Background()
	now = t0.Add(60 * time.Minute)
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, _ := tx.Get(ctx, "assets", f.asset)
		asset["last_seen"] = Stamp(now)
		return tx.Put(ctx, "assets", asset, Num(asset, "version"))
	})

	svcPath := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(svc, "id")
	pr := decodeObject(t, f.do("POST", svcPath+"/slo-propose", Object{
		"policy_json": `{"name":"SLA Core","target_availability_pct":99.9,"window_days":7,"exclude_maintenance":true,"unknown_handling":"exclude","fast_burn_threshold":5,"slow_burn_threshold":2,"qualification_evidence":"Synthetic verification"}`,
		"reason":      "Propose SLA objective",
	}, Num(svc, "version"), true))
	h := Str(monitoringProfile(pr, "slo_candidate"), "definition_hash")
	restore = f.asUser(t, lead)
	_ = f.do("POST", svcPath+"/slo-approve", Object{"definition_hash": h, "reason": "Approve SLA"}, Num(pr, "version"), true)
	restore()

	q := "?site=Tripoli%20DC&from=" + Stamp(t0) + "&to=" + Stamp(now)
	res := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/sla"+q, nil, 0, true)
	if res.Code != 200 {
		t.Fatalf("SLA report failed: %d %s", res.Code, res.Body.String())
	}
	obj := decodeObject(t, res)
	summary := monitoringProfile(obj, "summary")
	if Num(summary, "with_active_slo") < 1 || Num(summary, "compliant_services") < 1 {
		t.Fatalf("expected compliant SLA service in summary, got %+v", summary)
	}
	csvRes := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/sla"+q+"&format=csv", nil, 0, true)
	if csvRes.Code != 200 || !strings.Contains(csvRes.Body.String(), "compliance_status") || !strings.Contains(csvRes.Body.String(), "compliant") {
		t.Fatalf("SLA CSV export failed: %d %s", csvRes.Code, csvRes.Body.String())
	}
}
