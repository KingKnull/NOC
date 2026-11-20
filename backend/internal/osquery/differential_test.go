package osquery

import (
	"strings"
	"testing"
	"time"
)

func packagesQuery() Query {
	return Query{ID: "packages", SQL: "SELECT name, version FROM deb_packages",
		Columns: []string{"name", "version"}, Key: "name", Interval: 3600, Fresh: 1440}
}

// snapshot builds one observation of a query as a host would report it.
func snapshot(query Query, at string, rows [][]string, state string) Observation {
	observation := Observation{QueryID: query.ID, State: state, ObservedAt: at, Key: query.Key,
		Columns: []string{}, Rows: [][]string{}, Drift: []string{}}
	if state != "value" {
		return observation
	}
	observation.Columns = append([]string{}, query.Columns...)
	observation.Rows = rows
	observation.RowCount = len(rows)
	observation.Answered = true
	seen := map[string]bool{}
	ready := true
	for _, row := range rows {
		key := row[0]
		if key == "" || seen[key] {
			ready = false
		}
		seen[key] = true
	}
	observation.KeyReady = ready
	return observation
}

func TestCompareReportsAdditionsRemovalsAndChanges(t *testing.T) {
	query := packagesQuery()
	earlier := snapshot(query, "2026-11-17T10:00:00Z", [][]string{
		{"bash", "5.2"}, {"curl", "8.5"}, {"zlib", "1.3"},
	}, "value")
	later := snapshot(query, "2026-11-17T11:00:00Z", [][]string{
		{"bash", "5.2"}, {"curl", "8.6"}, {"git", "2.43"},
	}, "value")

	diff := Compare(query, earlier, later)
	if !diff.Comparable || diff.Reason != "" {
		t.Fatalf("two clean snapshots are comparable: %+v", diff)
	}
	if len(diff.Added) != 1 || diff.Added[0] != "git" {
		t.Fatalf("git appeared: %v", diff.Added)
	}
	if len(diff.Removed) != 1 || diff.Removed[0] != "zlib" {
		t.Fatalf("zlib stopped appearing: %v", diff.Removed)
	}
	if len(diff.Changed) != 1 || diff.Changed[0].Key != "curl" || diff.Changed[0].Column != "version" ||
		diff.Changed[0].Before != "8.5" || diff.Changed[0].After != "8.6" {
		t.Fatalf("curl changed version: %v", diff.Changed)
	}
	if diff.Unchanged != 1 {
		t.Fatalf("bash is unchanged: %+v", diff)
	}
	// The removed row is stated at the later clock, which is when it stopped
	// appearing - not when it was uninstalled.
	if !strings.Contains(diff.Limitations, "when it actually disappeared is unknown") {
		t.Fatalf("removal semantics must be stated: %q", diff.Limitations)
	}
	if diff.EarlierAt != "2026-11-17T10:00:00Z" || diff.LaterAt != "2026-11-17T11:00:00Z" {
		t.Fatalf("both clocks ride along verbatim: %+v", diff)
	}
}

func TestCompareRefusesIncomparableSnapshots(t *testing.T) {
	query := packagesQuery()
	clean := snapshot(query, "2026-11-17T11:00:00Z", [][]string{{"bash", "5.2"}}, "value")

	cases := []struct {
		name   string
		before Observation
		after  Observation
		reason string
	}{
		{"errored side", snapshot(query, "2026-11-17T10:00:00Z", nil, "error"), clean, ReasonState},
		{"missing side", snapshot(query, "2026-11-17T10:00:00Z", nil, "missing"), clean, ReasonState},
		{"later errored", clean, snapshot(query, "2026-11-17T12:00:00Z", nil, "error"), ReasonState},
	}
	for _, test := range cases {
		diff := Compare(query, test.before, test.after)
		if diff.Comparable || diff.Reason != test.reason {
			t.Fatalf("%s must not be comparable: %+v", test.name, diff)
		}
		if len(diff.Added) != 0 || len(diff.Removed) != 0 {
			t.Fatalf("%s must invent no adds or removals: %+v", test.name, diff)
		}
	}

	// Column drift makes a disappearance ambiguous: the row may be hidden by the
	// drift rather than removed.
	drifted := clean
	drifted.Drift = []string{"missing:version"}
	if diff := Compare(query, drifted, clean); diff.Comparable || diff.Reason != ReasonDrift {
		t.Fatalf("drift must block a differential: %+v", diff)
	}
	// A truncated snapshot may simply have cut the key off.
	truncated := clean
	truncated.Limit = true
	if diff := Compare(query, clean, truncated); diff.Comparable || diff.Reason != ReasonTruncated {
		t.Fatalf("truncation must block a differential: %+v", diff)
	}
	// No declared key means row identity is unknown.
	keyless := clean
	keyless.Key, keyless.KeyReady = "", false
	if diff := Compare(query, keyless, clean); diff.Comparable || diff.Reason != ReasonKey {
		t.Fatalf("a keyless snapshot cannot be compared: %+v", diff)
	}
	// The query must agree with the observations about the key.
	other := Query{ID: "packages", Columns: []string{"name", "version"}, Key: "name", Fresh: 1440}
	other.ID = "packages"
	if diff := Compare(Query{ID: "packages", Columns: []string{"name", "version"}, Key: "version", Fresh: 1440}, clean, clean); diff.Comparable {
		t.Fatalf("a query whose key differs from the observations is not comparable: %+v", diff)
	}
	_ = other
}

func TestCompareRejectsDuplicateAndEmptyKeys(t *testing.T) {
	query := packagesQuery()
	clean := snapshot(query, "2026-11-17T11:00:00Z", [][]string{{"bash", "5.2"}}, "value")
	// Two rows with the same key cannot identify rows across snapshots.
	duplicate := snapshot(query, "2026-11-17T10:00:00Z", [][]string{{"bash", "5.1"}, {"bash", "5.2"}}, "value")
	if diff := Compare(query, duplicate, clean); diff.Comparable || diff.Reason != ReasonKey {
		t.Fatalf("duplicate keys must block comparison: %+v", diff)
	}
	empty := snapshot(query, "2026-11-17T10:00:00Z", [][]string{{"", "5.1"}}, "value")
	if diff := Compare(query, empty, clean); diff.Comparable || diff.Reason != ReasonKey {
		t.Fatalf("an empty key must block comparison: %+v", diff)
	}
}

func TestObserveMarksKeyReadiness(t *testing.T) {
	query := packagesQuery()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	finished := now.Add(-10 * time.Minute).Format(time.RFC3339)
	run := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: finished, FinishedAt: finished,
		Reason: "Scheduled collection",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"curl", "8.5"}}}}}
	observations, _, err := Observe(Queries{List: []Query{query}}, run, now)
	if err != nil {
		t.Fatal(err)
	}
	if !observations[0].KeyReady || observations[0].Key != "name" {
		t.Fatalf("a clean keyed result is ready for comparison: %+v", observations[0])
	}
	// Duplicate keys are not ready even though the result is otherwise clean.
	run.Results[0].Rows = [][]string{{"bash", "5.2"}, {"bash", "5.3"}}
	observations, _, err = Observe(Queries{List: []Query{query}}, run, now)
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].KeyReady {
		t.Fatal("duplicate keys are never ready")
	}
	if !observations[0].Answered {
		t.Fatal("duplicate keys still answer the query; they only block the differential")
	}
}

func TestProjectHostUsesSourceClockNotArrival(t *testing.T) {
	pack := Queries{List: []Query{packagesQuery()}}
	now := time.Date(2026, 11, 17, 13, 0, 0, 0, time.UTC)
	older := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T10:00:00Z",
		FinishedAt: "2026-11-17T10:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"zlib", "1.3"}}}}}
	newer := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T12:00:00Z",
		FinishedAt: "2026-11-17T12:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}, {"git", "2.43"}}}}}

	// Delivered newest-first by arrival: the older run must still be treated as
	// older, and the newer one must govern the state.
	state, err := ProjectHost(pack, []RunProposal{older, newer}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if state.AsOf != "2026-11-17T12:00:10Z" {
		t.Fatalf("the newest source clock is the state clock: %+v", state)
	}
	if state.Stale {
		t.Fatalf("a 58 minute old state inside a one hour window is fresh: %+v", state)
	}
	entry := state.Queries[0]
	if !entry.Fresh || entry.Stale || entry.State != "value" || entry.RowCount != 2 {
		t.Fatalf("the newest comparable snapshot governs: %+v", entry)
	}
	if entry.Differential == nil || !entry.Differential.Comparable {
		t.Fatalf("two clean snapshots must yield a comparable differential: %+v", entry.Differential)
	}
	if len(entry.Differential.Added) != 1 || entry.Differential.Added[0] != "git" ||
		len(entry.Differential.Removed) != 1 || entry.Differential.Removed[0] != "zlib" {
		t.Fatalf("the differential compares the two real snapshots: %+v", entry.Differential)
	}

	// A single run has nothing to compare against and says so.
	single, err := ProjectHost(pack, []RunProposal{newer}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if single.Queries[0].Differential == nil || single.Queries[0].Differential.Reason != ReasonNoEarlier {
		t.Fatalf("one snapshot cannot produce additions or removals: %+v", single.Queries[0])
	}
	if len(single.Queries[0].Differential.Removed) != 0 {
		t.Fatal("a single snapshot must never fabricate removals")
	}

	// An empty history projects an explicit, empty state rather than an error.
	empty, err := ProjectHost(pack, nil, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Absent) != 1 || empty.Absent[0] != "packages" {
		t.Fatalf("a host with no run has absent queries: %+v", empty)
	}
}

func TestProjectHostNeverFallsBackToStaleAnswers(t *testing.T) {
	pack := Queries{List: []Query{packagesQuery()}}
	now := time.Date(2026, 11, 17, 13, 0, 0, 0, time.UTC)
	good := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T10:00:00Z",
		FinishedAt: "2026-11-17T10:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}}}}}
	// The newest run errored: the state must say error, not silently reuse the
	// older clean answer.
	errored := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T12:00:00Z",
		FinishedAt: "2026-11-17T12:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "error", Reason: "osqueryi exited 1"}}}
	state, err := ProjectHost(pack, []RunProposal{good, errored}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	entry := state.Queries[0]
	if entry.State != "error" || entry.Answered {
		t.Fatalf("the newest state wins even when it is an error: %+v", entry)
	}
	if entry.Differential == nil || entry.Differential.Comparable {
		t.Fatalf("an errored newest snapshot blocks the differential: %+v", entry.Differential)
	}
	// Staleness follows the newest source clock, so an old error is stale rather
	// than hidden by an old success.
	late, err := ProjectHost(pack, []RunProposal{good, errored}, now.Add(3*time.Hour), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !late.Stale {
		t.Fatal("a state outside the freshness budget is stale")
	}
	// A drifted newest snapshot also blocks comparison instead of reporting a
	// false removal of every key.
	drifted := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T12:00:00Z",
		FinishedAt: "2026-11-17T12:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "release"},
			Rows: [][]string{{"bash", "5.2"}}}}}
	state, err = ProjectHost(pack, []RunProposal{good, drifted}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if state.Queries[0].Differential.Comparable || len(state.Queries[0].Differential.Removed) != 0 {
		t.Fatalf("drift must never surface as a removal: %+v", state.Queries[0].Differential)
	}
}

func TestProjectHostKeepsAbsentQueriesSeparate(t *testing.T) {
	pack := Queries{List: []Query{packagesQuery(),
		{ID: "listening", Columns: []string{"port"}, Key: "port", Fresh: 60}}}
	now := time.Date(2026, 11, 17, 11, 30, 0, 0, time.UTC)
	run := RunProposal{PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1",
		Hostname: "web-01", Platform: "linux", StartedAt: "2026-11-17T11:00:00Z",
		FinishedAt: "2026-11-17T11:00:10Z", Reason: "run",
		Results: []Result{{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
			Rows: [][]string{{"bash", "5.2"}}}}}
	state, err := ProjectHost(pack, []RunProposal{run}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Absent) != 1 || state.Absent[0] != "listening" {
		t.Fatalf("an unreported query stays absent, never missing: %v", state.Absent)
	}
	// The absent query is still represented in the per-query list with its own
	// state, so a projection can never drop a question silently.
	found := false
	for _, entry := range state.Queries {
		if entry.QueryID == "listening" {
			found = entry.State == "absent"
		}
	}
	if !found {
		t.Fatal("absent queries must appear in the projected query list")
	}
}
