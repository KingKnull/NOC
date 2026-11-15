package platform

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestIncidentClosureCohortAndClockExclusions(t *testing.T) {
	from := time.Date(2026, 11, 15, 8, 0, 0, 0, time.UTC)
	to, asOf := from.Add(time.Hour), from.Add(4*time.Hour)
	makeRow := func(state, close, reopen string) Object {
		return Object{"id": ID(), "state": state, "created_at": Stamp(from), "closed_at": close, "reopened_at": reopen}
	}
	rows := []Object{
		makeRow("closed", Stamp(asOf), ""), // closure after to, exactly as_of
		makeRow("closed", Stamp(from), ""), // zero is a real sample
		makeRow("investigating", Stamp(from.Add(time.Hour)), Stamp(from.Add(2*time.Hour))),
		makeRow("resolved", Stamp(from.Add(time.Hour)), ""),
		makeRow("closed", "", ""), makeRow("closed", "bad", ""),
		makeRow("closed", Stamp(from.Add(-time.Second)), ""),
		makeRow("closed", Stamp(asOf.Add(time.Second)), ""),
		makeRow("closed", Stamp(from.Add(time.Hour)), Stamp(from.Add(2*time.Hour))),
		makeRow("closed", Stamp(asOf), "bad"),
		makeRow("closed", Stamp(asOf), Stamp(asOf.Add(time.Second))),
		makeRow("closed", Stamp(asOf), Stamp(from.Add(-time.Second))),
		makeRow("closed", Stamp(asOf), Stamp(from.Add(2*time.Hour))), // reclosed, original opening
	}
	for _, opening := range []string{Stamp(to), "bad", Stamp(asOf.Add(time.Second))} {
		row := makeRow("closed", Stamp(asOf), "")
		row["created_at"] = opening
		rows = append(rows, row)
	}
	stats, items := incidentReport(rows, from, to, asOf)
	c := stats["closure"].(Object)
	for key, expected := range map[string]int64{"samples": 3, "not_currently_closed": 2, "missing_closure": 1, "invalid_closure": 4, "invalid_reopening": 3} {
		if Num(c, key) != expected {
			t.Fatalf("%s: %v", key, c)
		}
	}
	if Num(stats, "cohort_incidents") != 13 || len(items) != 13 || Num(stats, "outside_interval") != 1 || Num(stats, "missing_or_invalid_opening") != 2 || Str(c, "total_nanoseconds") != "28800000000000" {
		t.Fatal(stats)
	}
	if mean := c["mean_recorded_seconds"].(Object); Str(mean, "numerator") != "9600" || Str(mean, "denominator") != "1" {
		t.Fatal(mean)
	}
	for _, item := range items {
		if Str(item, "closure_measurement_status") != "sample" && (item["recorded_closure_seconds"] != nil || item["recorded_closure_nanoseconds"] != nil) {
			t.Fatal("ineligible sample measured", item)
		}
	}
	for _, rows := range [][]Object{nil, {makeRow("open", Stamp(asOf), "")}} {
		stats, _ := incidentReport(rows, from, to, asOf)
		if stats["closure"].(Object)["mean_recorded_seconds"] != nil {
			t.Fatal("unknown became zero", stats)
		}
	}
}

func TestIncidentClosureExactPrecisionLongHistoryAndCSV(t *testing.T) {
	from, _ := time.Parse(time.RFC3339Nano, "1600-01-01T00:00:00.000000001Z")
	end, _ := time.Parse(time.RFC3339Nano, "2026-11-15T08:00:00.000000002Z")
	rows := []Object{{"id": "long", "state": "closed", "created_at": from.Format(time.RFC3339Nano), "closed_at": end.Format(time.RFC3339Nano)},
		{"id": "nano", "state": "closed", "created_at": "1600-01-01T01:00:00+01:00", "closed_at": "1600-01-01T00:00:00.000000001Z"},
		{"id": "third", "state": "closed", "created_at": "1600-01-01T00:00:00Z", "closed_at": "1600-01-01T00:00:00.000000001Z"}}
	stats, items := incidentReport(rows, from.Add(-time.Nanosecond), from.Add(time.Hour), end)
	if Str(items[0], "recorded_closure_nanoseconds") != "13470825600000000001" || Str(items[1], "recorded_closure_seconds") != "0.000000001" {
		t.Fatal(items)
	}
	mean := stats["closure"].(Object)["mean_recorded_seconds"].(Object)
	if Str(mean, "numerator") != "4490275200000000001" || Str(mean, "denominator") != "1000000000" {
		t.Fatal(mean)
	}
	data, err := reportCSV(Object{"kind": "incidents"}, items)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if cells[0][len(cells[0])-1] != "recorded_closure_nanoseconds" || cells[1][len(cells[0])-1] != "13470825600000000001" {
		t.Fatal(cells)
	}
}

func TestIncidentClosureAPIReadBudgetRefusesPartialSummary(t *testing.T) {
	f := newFixture(t)
	now := f.store.Clock()
	f.store.mu.Lock()
	if f.store.mem.Rows[CoreWorkspace]["incidents"] == nil {
		f.store.mem.Rows[CoreWorkspace]["incidents"] = map[string]Object{}
	}
	for i := 0; i <= reportRowLimit; i++ {
		row := NewObject(now, Object{"site": "Closure budget fixture", "state": "closed", "closed_at": Stamp(now)})
		f.store.mem.Rows[CoreWorkspace]["incidents"][Str(row, "id")] = row
	}
	f.store.mu.Unlock()
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/reports/incidents?site=Closure%20budget%20fixture&from="+Stamp(now.Add(-time.Hour))+"&to="+Stamp(now.Add(time.Hour)), nil, 0, true)
	if response.Code != 413 || !strings.Contains(response.Body.String(), "report_limit") || strings.Contains(response.Body.String(), "total_nanoseconds") {
		t.Fatal("oversized closure report delivered partial totals", response.Code, response.Body.String())
	}
}
