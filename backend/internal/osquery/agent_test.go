package osquery

import (
	"testing"
	"time"
)

func agentPack() Queries {
	return Queries{List: []Query{
		{ID: "packages", SQL: "SELECT name FROM deb_packages", Columns: []string{"name"}, Key: "name",
			Interval: 3600, Fresh: 1440},
		{ID: "listening", SQL: "SELECT port FROM listening_ports", Columns: []string{"port"}, Key: "port",
			Interval: 300, Fresh: 60},
	}}
}

func agentCapture(t *testing.T, executions []Execution) RunProposal {
	t.Helper()
	started := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	proposal, err := Capture(agentPack(), "20000000-0000-4000-8000-000000000001", "host-1",
		"host-1", "linux", started, started.Add(2*time.Second), executions)
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}

func TestCaptureReportsEveryDeclaredQuery(t *testing.T) {
	proposal := agentCapture(t, []Execution{{QueryID: "packages",
		Result: Result{State: "value", Columns: []string{"name"}, Rows: [][]string{{"bash"}}}}})
	// The unexecuted query is present as an error, never dropped: a dropped
	// entry would be reported by the server as "absent", which claims the host
	// did not report rather than that the query failed.
	if len(proposal.Results) != 2 {
		t.Fatalf("every declared query must appear: %v", proposal.Results)
	}
	states := map[string]string{}
	for _, result := range proposal.Results {
		states[result.QueryID] = result.State
	}
	if states["packages"] != "value" || states["listening"] != "error" {
		t.Fatalf("states: %v", states)
	}
	for _, result := range proposal.Results {
		if result.State == "error" && result.Reason == "" {
			t.Fatal("an error must carry a reason")
		}
	}
	if proposal.PackID == "" || proposal.HostKey != "host-1" || proposal.Platform != "linux" {
		t.Fatalf("the capture must name its revision and host: %+v", proposal)
	}
}

func TestCaptureRefusesWhatAnAgentMayNotClaim(t *testing.T) {
	cases := map[string][]Execution{
		// An agent cannot report a query it was not asked to run.
		"undeclared": {{QueryID: "not-declared", Result: Result{State: "missing"}}},
		"duplicate": {{QueryID: "packages", Result: Result{State: "missing"}},
			{QueryID: "packages", Result: Result{State: "missing"}}},
		// "absent" is a server-side derivation over what a revision asked and a
		// host reported; an agent claiming it would be asserting a fact it does
		// not have.
		"absent":      {{QueryID: "packages", Result: Result{State: "absent"}}},
		"empty state": {{QueryID: "packages", Result: Result{State: ""}}},
		// An error with no reason cannot be interpreted.
		"reasonless error": {{QueryID: "packages", Result: Result{State: "error"}}},
	}
	for name, executions := range cases {
		started := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
		_, err := Capture(agentPack(), "20000000-0000-4000-8000-000000000001", "host-1", "host-1",
			"linux", started, started.Add(time.Second), executions)
		if err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
}

func TestCaptureRefusesBadIdentityAndClocks(t *testing.T) {
	started := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	ok := []Execution{{QueryID: "packages", Result: Result{State: "missing"}}}
	packID := "20000000-0000-4000-8000-000000000001"
	if _, err := Capture(agentPack(), packID, "", "host-1", "linux", started, started.Add(time.Second), ok); err == nil {
		t.Fatal("an empty host key must be refused")
	}
	if _, err := Capture(agentPack(), packID, "host 1", "host-1", "linux", started, started.Add(time.Second), ok); err == nil {
		t.Fatal("a host key with whitespace must be refused")
	}
	if _, err := Capture(agentPack(), packID, "host-1", "", "linux", started, started.Add(time.Second), ok); err == nil {
		t.Fatal("an empty hostname must be refused")
	}
	// Only the three platforms the platform governs; a fabricated one is refused.
	if _, err := Capture(agentPack(), packID, "host-1", "host-1", "plan9", started, started.Add(time.Second), ok); err == nil {
		t.Fatal("an ungoverned platform must be refused")
	}
	// Time cannot go backwards: a capture that finishes before it starts has no
	// interpretable duration or freshness.
	if _, err := Capture(agentPack(), packID, "host-1", "host-1", "linux", started, started, ok); err == nil {
		t.Fatal("a zero-length capture must be refused")
	}
	if _, err := Capture(agentPack(), packID, "host-1", "host-1", "linux", started, started.Add(-time.Second), ok); err == nil {
		t.Fatal("a backwards capture must be refused")
	}
}

func TestDueNeverRunsAQueryEarly(t *testing.T) {
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	queries := agentPack().List
	// Both ran moments ago: nothing is due. Running early would re-report an
	// unchanged snapshot as a fresh observation.
	recent := map[string]time.Time{"packages": now.Add(-10 * time.Second), "listening": now.Add(-10 * time.Second)}
	if due := Due(queries, recent, now); len(due) != 0 {
		t.Fatalf("nothing may run before its interval: %v", due)
	}
	// Exactly at the interval it is due; one tick earlier it is not.
	boundary := map[string]time.Time{"packages": now.Add(-time.Hour), "listening": now.Add(-time.Hour)}
	if due := Due(queries, boundary, now); len(due) != 2 {
		t.Fatalf("a query at its interval is due: %v", due)
	}
	// One second short of its hour, packages is not due while listening (five
	// minutes) is.
	justBefore := map[string]time.Time{"packages": now.Add(-time.Hour + time.Second),
		"listening": now.Add(-5 * time.Minute)}
	due := Due(queries, justBefore, now)
	if len(due) != 1 || due[0].ID != "listening" {
		t.Fatalf("only the elapsed query: %v", due)
	}
	// A zero or missing interval is not a licence to run constantly.
	broken := []Query{{ID: "a", Interval: 0}, {ID: "b", Interval: -5}}
	if due := Due(broken, nil, now); len(due) != 0 {
		t.Fatalf("an uninterpretable interval must not schedule: %v", due)
	}
}

func TestDueIsStableAndNeverReportsAbsence(t *testing.T) {
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	first := Due(agentPack().List, nil, now)
	second := Due(agentPack().List, nil, now)
	if len(first) != 2 || first[0].ID != "listening" || first[1].ID != "packages" {
		t.Fatalf("order must be stable by id: %v", first)
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatal("scheduling order must not vary between calls")
		}
	}
	// PacketShape describes shape only: it never implies a fact about the host.
	shapes := map[string]string{
		PacketShape(Result{State: "value", Rows: [][]string{{"x"}}}): "value",
		PacketShape(Result{State: "value"}):                          "value_empty",
		PacketShape(Result{State: "missing"}):                        "missing",
		PacketShape(Result{State: "error", Reason: "x"}):             "error",
		PacketShape(Result{State: "absent"}):                         "uninterpretable",
	}
	for got, want := range shapes {
		if got != want {
			t.Fatalf("shape %q != %q", got, want)
		}
	}
}
