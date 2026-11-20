package osquery

import (
	"strings"
	"testing"
	"time"
)

func pack() PackProposal {
	return PackProposal{
		Name: "inventory", Description: "Reviewed host inventory", Platform: "linux",
		Reason: "Initial reviewed pack",
		Queries: []Query{
			{ID: "packages", SQL: "SELECT name, version FROM deb_packages", Columns: []string{"name", "version"}, Key: "name", Interval: 3600, Fresh: 1440},
			{ID: "listening", SQL: "SELECT port, address FROM listening_ports", Columns: []string{"port", "address"}, Key: "port", Interval: 300, Fresh: 60},
		},
	}
}

func TestPackValidationFailsClosed(t *testing.T) {
	if err := pack().Validate(); err != nil {
		t.Fatalf("the reference pack must validate: %v", err)
	}
	cases := []func(*PackProposal){
		func(p *PackProposal) { p.Name = "" },
		func(p *PackProposal) { p.Platform = "solaris" },
		func(p *PackProposal) { p.Reason = "" },
		func(p *PackProposal) { p.Queries = nil },
		func(p *PackProposal) { p.Queries[0].SQL = "DELETE FROM deb_packages" },
		func(p *PackProposal) { p.Queries[0].SQL = "SELECT 1; DROP TABLE x" },
		func(p *PackProposal) { p.Queries[0].SQL = "SELECT 1 -- trailing" },
		func(p *PackProposal) { p.Queries[0].SQL = "ATTACH DATABASE 'x' AS y" },
		func(p *PackProposal) { p.Queries[0].Columns = nil },
		func(p *PackProposal) { p.Queries[0].Columns = []string{"name", "NAME"} },
		func(p *PackProposal) { p.Queries[0].Key = "" },
		func(p *PackProposal) { p.Queries[0].Key = "not-a-column" },
		func(p *PackProposal) { p.Queries[0].Interval = 5 },
		func(p *PackProposal) { p.Queries[0].Fresh = 0 },
		func(p *PackProposal) { p.Queries[1].ID = "packages" },
		func(p *PackProposal) { p.Supersedes = "not-a-uuid" },
	}
	for i, edit := range cases {
		proposal := pack()
		edit(&proposal)
		if proposal.Validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	if len(pack().Queries) != 2 {
		t.Fatal("validation must not mutate the proposal")
	}
}

func TestHostValidationRequiresExactIdentity(t *testing.T) {
	good := HostProposal{HostKey: "host-1", Hostname: "web-01", Platform: "linux", Reason: "Enrolled host"}
	if good.Validate() != nil {
		t.Fatal("the reference host must validate")
	}
	cases := []func(*HostProposal){
		func(h *HostProposal) { h.HostKey = "" },
		func(h *HostProposal) { h.HostKey = "host 1" },
		func(h *HostProposal) { h.HostKey = "host\n1" },
		func(h *HostProposal) { h.Hostname = "" },
		func(h *HostProposal) { h.Platform = "freebsd" },
		func(h *HostProposal) { h.Reason = "" },
	}
	for i, edit := range cases {
		host := good
		edit(&host)
		if host.Validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
}

func run(now time.Time) RunProposal {
	finished := now.Add(-30 * time.Minute)
	return RunProposal{
		PackID: "11111111-1111-4111-8111-111111111111", HostKey: "host-1", Hostname: "web-01",
		Platform: "linux", StartedAt: finished.Add(-20 * time.Second).Format(time.RFC3339),
		FinishedAt: finished.Format(time.RFC3339), Reason: "Scheduled collection",
		Results: []Result{
			{QueryID: "packages", State: "value", Columns: []string{"name", "version"},
				Rows: [][]string{{"bash", "5.2"}, {"curl", "8.5"}}, DurationMS: 120},
			{QueryID: "listening", State: "missing", Reason: "no rows", DurationMS: 8},
		},
	}
}

func TestRunValidationRejectsUninterpretableEvidence(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	if err := run(now).Validate(); err != nil {
		t.Fatalf("the reference run must validate: %v", err)
	}
	cases := []func(*RunProposal){
		func(r *RunProposal) { r.PackID = "pack-1" },
		func(r *RunProposal) { r.HostKey = "" },
		func(r *RunProposal) { r.StartedAt = "yesterday" },
		func(r *RunProposal) { r.FinishedAt = now.Add(-48 * time.Hour).Format(time.RFC3339) },
		func(r *RunProposal) { r.Results = nil },
		func(r *RunProposal) { r.Results[0].State = "unknown" },
		func(r *RunProposal) { r.Results[0].Rows = nil },
		func(r *RunProposal) { r.Results[0].Rows = [][]string{{"only-name"}} },
		func(r *RunProposal) { r.Results[0].Columns = []string{"name", "name"} },
		func(r *RunProposal) { r.Results[0].Reason = "asked for an error" },
		func(r *RunProposal) { r.Results[1].Rows = [][]string{{"22", "0.0.0.0"}} },
		func(r *RunProposal) { r.Results[1].Reason = "" },
		func(r *RunProposal) { r.Results[1].State = "value" },
		func(r *RunProposal) {
			r.Results = append(r.Results, Result{QueryID: "packages", State: "missing", Reason: "dup"})
		},
		func(r *RunProposal) { r.Results[0].DurationMS = -1 },
	}
	for i, edit := range cases {
		proposal := run(now)
		edit(&proposal)
		if proposal.Validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	// A finish clock slightly before the start is tolerated; a wide gap is not.
	skewed := run(now)
	skewed.StartedAt = now.Add(-30*time.Minute + 30*time.Second).Format(time.RFC3339)
	if skewed.Validate() != nil {
		t.Fatal("small clock skew must be tolerated")
	}
}

func TestObserveKeepsFourStatesDistinct(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	proposal := run(now)
	// The pack declares three questions; the host reports two, one with a
	// drifted schema. Nothing may be invented for the third.
	queries := Queries{List: []Query{
		{ID: "packages", Columns: []string{"name", "version"}, Key: "name", Fresh: 1440},
		{ID: "listening", Columns: []string{"port", "address"}, Key: "port", Fresh: 60},
		{ID: "kernel", Columns: []string{"version"}, Key: "version", Fresh: 1440},
	}}
	proposal.Results[0].Columns = []string{"name", "release"}
	observations, absent, err := Observe(queries, proposal, now)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(absent) != 1 || absent[0] != "kernel" {
		t.Fatalf("the unreported query must be absent, not missing: %v", absent)
	}
	if len(observations) != 2 {
		t.Fatalf("only reported questions produce observations: %v", observations)
	}
	value, missing := observations[0], observations[1]
	if value.QueryID != "listening" || missing.QueryID != "packages" {
		t.Fatalf("observations must be ordered by query id: %v", observations)
	}
	// listening ran and reported nothing: missing, stale-free, never a hit.
	if value.State != "missing" || value.Answered || len(value.Rows) != 0 || value.Stale {
		t.Fatalf("a missing result is not an answer: %v", value)
	}
	// packages returned rows but its columns drifted: never a hit, drift named.
	if missing.State != "value" || missing.Answered || len(missing.Drift) == 0 {
		t.Fatalf("drifted results must never count as hits: %v", missing)
	}
	joined := strings.Join(missing.Drift, ",")
	if !strings.Contains(joined, "missing:version") || !strings.Contains(joined, "undeclared:release") {
		t.Fatalf("drift must name both sides: %v", missing.Drift)
	}
	// Freshness is computed from the verbatim finish clock and declared window.
	if !missing.Fresh || missing.Stale || missing.MaxAgeMinutes != 1440 {
		t.Fatalf("a recent value result must be fresh: %v", missing)
	}
	if missing.ExpiresAt != now.Add(-30*time.Minute).Add(1440*time.Minute).UTC().Format(time.RFC3339) {
		t.Fatalf("expiry must be the declared window from the source clock: %v", missing.ExpiresAt)
	}
	// A future clock is not trusted as fresh.
	futuristic := proposal
	futuristic.FinishedAt = now.Add(2 * time.Hour).Format(time.RFC3339)
	futuristic.StartedAt = now.Add(2*time.Hour - 10*time.Second).Format(time.RFC3339)
	later, _, err := Observe(queries, futuristic, now)
	if err != nil {
		t.Fatal(err)
	}
	if later[1].Fresh || !later[1].Stale {
		t.Fatalf("a future source clock must never be reported fresh: %v", later[1])
	}
	// A result naming a question the revision never asked is rejected whole.
	unknown := proposal
	unknown.Results = append(unknown.Results, Result{QueryID: "shadow", State: "missing", Reason: "x"})
	if _, _, err := Observe(queries, unknown, now); err == nil {
		t.Fatal("a run must be interpretable against the revision it names")
	}
	// Errors are errors: retained, never a clean result and never absent.
	errored := proposal
	errored.Results = []Result{{QueryID: "packages", State: "error", Reason: "osqueryi failed", DurationMS: 3}}
	states, absent, err := Observe(queries, errored, now)
	if err != nil {
		t.Fatal(err)
	}
	if states[0].State != "error" || states[0].Answered || states[0].Fresh || states[0].Stale {
		t.Fatalf("an error is not a fresh result: %v", states[0])
	}
	if len(absent) != 2 {
		t.Fatalf("unreported questions stay absent beside an error: %v", absent)
	}
}

func TestQueriesFromRebuildsGovernedRevision(t *testing.T) {
	raw := []any{
		map[string]any{"id": "listening", "sql": "SELECT port, address FROM listening_ports",
			"columns": []any{"port", "address"}, "key": "port", "interval_seconds": float64(300), "max_age_minutes": float64(60)},
		map[string]any{"id": "packages", "sql": "SELECT name, version FROM deb_packages",
			"columns": []any{"name", "version"}, "key": "name", "interval_seconds": float64(3600), "max_age_minutes": float64(1440)},
	}
	rebuilt, err := QueriesFrom(raw)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if len(rebuilt.List) != 2 || rebuilt.List[0].ID != "listening" || rebuilt.List[0].Interval != 300 {
		t.Fatalf("the revision must round-trip exactly: %v", rebuilt)
	}
	if hash := DefinitionHash("inventory", "linux", rebuilt.List); len(hash) != 64 {
		t.Fatalf("definition hashes are sha256 hex: %q", hash)
	}
	if DefinitionHash("inventory", "linux", rebuilt.List) == DefinitionHash("inventory", "linux", []Query{rebuilt.List[0]}) {
		t.Fatal("a different definition must hash differently")
	}
	for _, broken := range [][]any{nil, {"packages"}, {map[string]any{"id": "x"}}} {
		if _, err := QueriesFrom(broken); err == nil {
			t.Fatalf("an unreadable revision must fail closed: %v", broken)
		}
	}
}

func TestColumnDriftIsCaseInsensitiveButVerbatim(t *testing.T) {
	drift := ColumnDrift([]string{"Name", "Version"}, []string{"name", "Release"})
	if len(drift) != 2 || drift[0] != "missing:Version" || drift[1] != "undeclared:Release" {
		t.Fatalf("drift must name each side verbatim and sorted: %v", drift)
	}
	if len(ColumnDrift([]string{"name"}, []string{"NAME"})) != 0 {
		t.Fatal("case alone is not drift")
	}
	if len(ColumnDrift(nil, nil)) != 0 {
		t.Fatal("no declared and no observed columns is not drift")
	}
}
