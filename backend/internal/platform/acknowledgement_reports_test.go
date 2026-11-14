package platform

import (
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestAcknowledgementReportEarliestHumanEvidenceAndExplicitCohorts(t *testing.T) {
	from := time.Date(2026, 11, 14, 8, 0, 0, 0, time.UTC)
	to, asOf := from.Add(time.Hour), from.Add(3*time.Hour)
	actor := ID()
	row := func(state string) Object {
		return Object{"id": ID(), "site": "Tripoli", "state": state, "detected_at": Stamp(from), "detection_clock": "source_event"}
	}
	console, gateway, open, recovered, invalid, end, legacy, skew := row("recovered"), row("firing"), row("firing"), row("recovered"), row("firing"), row("firing"), row("recovered"), row("firing")
	console["acknowledged"], console["acknowledged_by"], console["acknowledged_at"] = true, actor, Stamp(from.Add(2*time.Hour))
	invalid["acknowledged"], invalid["acknowledged_by"], invalid["acknowledged_at"] = true, actor, Stamp(from.Add(-time.Nanosecond))
	end["detected_at"], legacy["detected_at"], skew["detected_at"] = Stamp(to), "", Stamp(asOf.Add(time.Nanosecond))
	notice := func(alert Object, ackAt time.Time, source string) Object {
		return Object{"id": ID(), "alert_id": Str(alert, "id"), "site": "Tripoli", "ack_state": "acknowledged", "acknowledged_at": Stamp(ackAt), "acknowledged_by_id": actor, "ack_source": source, "stage": 2}
	}
	earliest := notice(console, from.Add(time.Hour+time.Nanosecond), "gateway.primary")
	foreign := notice(open, from.Add(time.Second), "gateway.primary")
	foreign["site"] = "Benghazi"
	delivery := notice(open, from.Add(time.Second), "gateway.primary")
	delivery["ack_state"], delivery["delivery_state"] = "pending", "delivered"
	future := notice(gateway, asOf.Add(time.Nanosecond), "gateway.primary")
	wrongSource := notice(open, from.Add(time.Second), "gateway.accepted")
	missingActor := notice(invalid, from.Add(time.Second), "console")
	missingActor["acknowledged_by_id"] = "Display name only"
	stats, items := acknowledgementReport([]Object{console, gateway, open, recovered, invalid, end, legacy, skew}, []Object{
		notice(console, from.Add(90*time.Minute), "gateway.fallback"), earliest,
		notice(gateway, from.Add(time.Minute), "gateway.fallback"), foreign, delivery, future, wrongSource, missingActor,
	}, from, to, asOf)
	if Num(stats, "cohort_alerts") != 5 || Num(stats, "acknowledgement_samples") != 2 || Num(stats, "outside_interval") != 1 || len(items) != 7 ||
		Num(stats, "missing_detection") != 1 || Num(stats, "invalid_detection") != 1 || Num(stats, "recovered_without_acknowledgement") != 1 ||
		Num(stats, "invalid_acknowledgement") != 2 || Num(stats, "invalid_human_ack_evidence_records") != 4 {
		t.Fatal("cohorts or human evidence denominator changed", stats)
	}
	if Str(items[0], "first_human_ack_notification_id") != Str(earliest, "id") || Num(items[0], "first_human_ack_escalation_stage") != 2 ||
		Str(items[0], "recorded_acknowledgement_seconds") != "3600.000000001" || Str(items[0], "recorded_acknowledgement_nanoseconds") != "3600000000001" {
		t.Fatal("earliest original human acknowledgement lost", items[0])
	}
	mean := stats["mean_recorded_acknowledgement_seconds"].(Object)
	if Str(mean, "numerator") != "3660000000001" || Str(mean, "denominator") != "2000000000" {
		t.Fatal("mean lost precision", mean)
	}
	if items[5]["in_detection_cohort"] != false || items[5]["recorded_acknowledgement_seconds"] != nil {
		t.Fatal("legacy unknown baseline fabricated", items[5])
	}
	empty, _ := acknowledgementReport(nil, nil, from, to, asOf)
	if empty["mean_recorded_acknowledgement_seconds"] != nil {
		t.Fatal("empty cohort became zero")
	}
}

func TestAcknowledgementExactHistoricalDurationAndUnacknowledgedCohort(t *testing.T) {
	from := time.Date(1600, 1, 1, 0, 0, 0, 1, time.UTC)
	end := time.Date(2026, 11, 14, 0, 0, 0, 2, time.UTC)
	actor := ID()
	alert := Object{"id": ID(), "detected_at": Stamp(from), "detection_clock": "source_sample", "state": "firing", "acknowledged": true, "acknowledged_by": actor, "acknowledged_at": Stamp(end)}
	stats, items := acknowledgementReport([]Object{alert, {"id": ID(), "detected_at": Stamp(from), "detection_clock": "local_evaluation", "state": "firing"}}, nil, from, from.Add(time.Hour), end)
	if Num(stats, "acknowledgement_samples") != 1 || Num(stats, "unacknowledged_firing") != 1 ||
		Str(items[0], "recorded_acknowledgement_seconds") != "13470710400.000000001" {
		t.Fatal("historical duration overflowed or open evidence lost", stats, items)
	}
}

func TestAcknowledgementDetectionSurvivesRecoveryAndLegacyIsNotBackfilled(t *testing.T) {
	f := newFixture(t)
	now := f.store.Clock()
	event := f.event("report-firing", "firing", 1)
	event.OccurredAt = now.Add(-time.Hour)
	f.apply(t, event)
	f.apply(t, f.event("report-firing", "recovered", 2))
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Find(context.Background(), "alerts", Object{"occurrence_id": "report-firing"})
		if err != nil {
			return err
		}
		if Str(row, "detected_at") != Stamp(event.OccurredAt) || Str(row, "detection_clock") != "source_event" || Str(row, "observed_at") == Str(row, "detected_at") {
			t.Fatal("recovery overwrote first detection evidence", row)
		}
		delete(row, "detected_at")
		delete(row, "detection_recording_version")
		return tx.Put(context.Background(), "alerts", row, Num(row, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	f.apply(t, f.event("report-firing", "firing", 3))
	f.apply(t, f.event("recovery-only", "recovered", 1))
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, occurrence := range []string{"report-firing", "recovery-only"} {
			row, err := tx.Find(context.Background(), "alerts", Object{"occurrence_id": occurrence})
			if err != nil {
				return err
			}
			if Str(row, "detected_at") != "" {
				t.Fatal("unknown original detection fabricated", row)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAcknowledgementReportScopedAPIExportAndBudget(t *testing.T) {
	f := newFixture(t)
	now := f.store.Clock()
	alert := NewObject(now, Object{"site": "Tripoli DC", "asset_name": " \t=HYPERLINK(\"secret\")", "state": "firing", "detected_at": Stamp(now.Add(-time.Hour)), "detection_clock": "source_event", "evidence": "private-report-body", "timeline": []any{Object{"body": "private-report-body"}}})
	notice := NewObject(now, Object{"site": "Tripoli DC", "alert_id": Str(alert, "id"), "ack_state": "acknowledged", "acknowledged_at": Stamp(now), "ack_source": "gateway.primary", "acknowledged_by_id": f.user.ID, "stage": 1, "history": []any{Object{"body": "private-report-body"}}, "last_error": "private-report-body"})
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		if err := tx.Put(context.Background(), "alerts", alert, 0); err != nil {
			return err
		}
		return tx.Put(context.Background(), "notifications", notice, 0)
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/reports/acknowledgements"
	path := base + "?from=" + Stamp(now.Add(-2*time.Hour)) + "&to=" + Stamp(now)
	response := f.do("GET", path, nil, 0, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "detection-to-first-human-ack-v1") || strings.Contains(response.Body.String(), "private-report-body") {
		t.Fatal("report exposed bodies or failed", response.Code, response.Body.String())
	}
	response = f.do("GET", path+"&format=csv", nil, 0, true)
	rows, err := csv.NewReader(strings.NewReader(response.Body.String())).ReadAll()
	if err != nil || response.Code != 200 || strings.Contains(response.Body.String(), "private-report-body") {
		t.Fatal("CSV failed", response.Code, err, response.Body.String())
	}
	found := false
	for _, row := range rows[1:] {
		if row[5] == Str(alert, "id") {
			found = strings.HasPrefix(row[6], "'")
		}
	}
	if !found {
		t.Fatal("formula not neutralized", rows)
	}
	for _, query := range []string{"", "?from=bad&to=bad", "?from=2026-01-01T00:00:00Z&to=2026-01-01T00:00:00Z", "?from=2020-01-01T00:00:00Z&to=2026-01-01T00:00:00Z"} {
		if response := f.do("GET", base+query, nil, 0, true); response.Code != 400 {
			t.Fatal("invalid interval accepted", response.Code, query)
		}
	}
	secondary := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[secondary][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, secondary)
	response = f.do("GET", path, nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), Str(alert, "id")) || strings.Contains(response.Body.String(), Str(notice, "id")) {
		t.Fatal("foreign site leaked", response.Code, response.Body.String())
	}
	if response = f.do("GET", path+"&site=Tripoli%20DC&format=csv", nil, 0, true); response.Code != 404 {
		t.Fatal("explicit foreign site exported", response.Code)
	}
	restore()
	f.store.mu.Lock()
	for i := 0; i < reportRowLimit+1; i++ {
		row := NewObject(now, Object{"site": "Tripoli DC", "alert_id": Str(alert, "id")})
		f.store.mem.Rows[CoreWorkspace]["notifications"][Str(row, "id")] = row
	}
	f.store.mu.Unlock()
	if response = f.do("GET", path+"&format=csv", nil, 0, true); response.Code != 413 || !strings.Contains(response.Body.String(), "report_limit") {
		t.Fatal("partial acknowledgement report delivered", response.Code, response.Body.String())
	}
}
