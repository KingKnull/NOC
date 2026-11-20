package zeekintel

import (
	"testing"
	"time"
)

func sensor() SensorProposal {
	return SensorProposal{
		SensorKey: "sensor-1", Name: "Core tap", Site: "Core", Deployment: "prod-core",
		EngineVersion: "9.0.1", Mode: "passive", Reason: "Enrolled passive sensor",
		Scripts: []Script{
			{Name: "local", Version: "1.2.0", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{Name: "policy/atlas", Version: "2.0.1", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		},
		Paths: []string{"core-a:eth1", "core-a:eth2"},
	}
}

func TestSensorValidationFailsClosed(t *testing.T) {
	if err := sensor().Validate(); err != nil {
		t.Fatalf("the reference sensor must validate: %v", err)
	}
	cases := []func(*SensorProposal){
		func(s *SensorProposal) { s.SensorKey = "" },
		func(s *SensorProposal) { s.SensorKey = "bad key" },
		func(s *SensorProposal) { s.Deployment = "with/slash" },
		func(s *SensorProposal) { s.Name = "" },
		func(s *SensorProposal) { s.Site = "" },
		func(s *SensorProposal) { s.EngineVersion = "9.0.1 " },
		func(s *SensorProposal) { s.Mode = "inline" },
		func(s *SensorProposal) { s.Scripts = nil },
		func(s *SensorProposal) { s.Scripts[0].SHA256 = "short" },
		func(s *SensorProposal) { s.Scripts[0].Version = "" },
		func(s *SensorProposal) { s.Scripts[1].Name = "local" },
		func(s *SensorProposal) { s.Paths = nil },
		func(s *SensorProposal) { s.Paths = []string{"a", "a"} },
		func(s *SensorProposal) { s.Reason = "" },
	}
	for i, edit := range cases {
		proposal := sensor()
		edit(&proposal)
		if proposal.Validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
}

func TestScriptHashIsOrderInsensitiveButExact(t *testing.T) {
	scripts := sensor().Scripts
	reversed := []Script{scripts[1], scripts[0]}
	if ScriptHash(scripts) != ScriptHash(reversed) {
		t.Fatal("the reviewed set identity must not depend on declaration order")
	}
	changed := []Script{{Name: scripts[0].Name, Version: "1.2.1", SHA256: scripts[0].SHA256}, scripts[1]}
	if ScriptHash(scripts) == ScriptHash(changed) {
		t.Fatal("a changed script version must change the set identity")
	}
	if len(ScriptHash(scripts)) != 64 {
		t.Fatal("set identity is sha256 hex")
	}
}

func receipt() RunProposal {
	return RunProposal{
		SensorKey: "sensor-1", RunKey: "run-1", Deployment: "prod-core", EngineVersion: "9.0.1",
		ScriptHash: ScriptHash(sensor().Scripts),
		WindowFrom: "2026-11-17T10:00:00Z", WindowTo: "2026-11-17T11:00:00Z",
		ObservedAt: "2026-11-17T11:00:30Z",
		Packets:    Packets{State: "measured", Total: 1000, Dropped: 5, CaptureLagSeconds: 30},
		Paths:      []string{"core-a:eth1"}, Reason: "Hourly analysis run",
	}
}

func TestRunValidationRejectsUnmeasuredNumbers(t *testing.T) {
	if err := receipt().Validate(); err != nil {
		t.Fatalf("the reference receipt must validate: %v", err)
	}
	cases := []func(*RunProposal){
		func(r *RunProposal) { r.SensorKey = "bad key" },
		func(r *RunProposal) { r.RunKey = "" },
		func(r *RunProposal) { r.ScriptHash = "x" },
		func(r *RunProposal) { r.WindowFrom = "2026-11-17T11:00:00Z" }, // empty window
		func(r *RunProposal) { r.WindowTo = "2026-11-18T11:00:01Z" },   // over 24h
		func(r *RunProposal) { r.ObservedAt = "whenever" },
		func(r *RunProposal) { r.Packets.Total = 0 },
		func(r *RunProposal) { r.Packets.Dropped = 1001 },
		func(r *RunProposal) { r.Packets.Dropped = -1 },
		func(r *RunProposal) { r.Packets.CaptureLagSeconds = 7200 },
		func(r *RunProposal) { r.Packets.State = "assumed" },
		func(r *RunProposal) { r.Paths = nil },
		func(r *RunProposal) { r.Paths = []string{"a", "a"} },
		func(r *RunProposal) { r.Reason = "" },
		// An unmeasurable sensor must not report numbers at all.
		func(r *RunProposal) { r.Packets = Packets{State: "unknown", Total: 1000} },
		func(r *RunProposal) { r.Packets = Packets{State: "unknown", Dropped: 3} },
		func(r *RunProposal) { r.Packets = Packets{State: "unknown", CaptureLagSeconds: 5} },
	}
	for i, edit := range cases {
		proposal := receipt()
		edit(&proposal)
		if proposal.Validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	unknown := receipt()
	unknown.Packets = Packets{State: "unknown"}
	if unknown.Validate() != nil {
		t.Fatal("an explicitly unknown accounting must validate")
	}
}

func TestAccountNeverFabricatesLoss(t *testing.T) {
	measured := Account(Packets{State: "measured", Total: 1000, Dropped: 5, CaptureLagSeconds: 30})
	if measured.Permille == nil || *measured.Permille != 5 {
		t.Fatalf("5 of 1000 is 5 per mille: %v", measured)
	}
	if measured.CaptureLagSeconds == nil || *measured.CaptureLagSeconds != 30 {
		t.Fatal("measured lag must be reported")
	}
	// Rounding is exact integer arithmetic, not floating point.
	if value := Account(Packets{State: "measured", Total: 3, Dropped: 1}); value.Permille == nil || *value.Permille != 333 {
		t.Fatalf("1 of 3 rounds to 333 per mille: %v", value)
	}
	zero := Account(Packets{State: "measured", Total: 500, Dropped: 0, CaptureLagSeconds: 0})
	if zero.Permille == nil || *zero.Permille != 0 || *zero.CaptureLagSeconds != 0 {
		t.Fatal("a measured zero loss is a real zero, not unknown")
	}
	unknown := Account(Packets{State: "unknown"})
	if unknown.Permille != nil || unknown.CaptureLagSeconds != nil {
		t.Fatalf("unknown accounting must stay unknown, never zero: %v", unknown)
	}
	if RunState(Packets{State: "unknown"}) != "unknown_loss" || RunState(Packets{State: "measured"}) != "complete" {
		t.Fatal("a run with unmeasured loss is never complete")
	}
}

func TestSessionKeyNamespacesReplay(t *testing.T) {
	first, ok := SessionKey("prod-core", "sensor-1", "run-1", "C1a2b3")
	if !ok || len(first) != 36 || first[:4] != "zsk-" {
		t.Fatalf("session keys are namespaced digests: %q", first)
	}
	again, _ := SessionKey("prod-core", "sensor-1", "run-1", "C1a2b3")
	if first != again {
		t.Fatal("the same session in the same run must name identically")
	}
	// The same capture replayed under a new run is a different session.
	replay, _ := SessionKey("prod-core", "sensor-1", "run-2", "C1a2b3")
	if replay == first {
		t.Fatal("a replay must never collide with the original analysis")
	}
	// Different deployments never share a key even with identical inputs.
	other, _ := SessionKey("lab", "sensor-1", "run-1", "C1a2b3")
	if other == first {
		t.Fatal("deployments must not collide")
	}
	for _, bad := range [][4]string{{"", "s", "r", "u"}, {"d", "", "r", "u"}, {"d", "s", "", "u"}, {"d", "s", "r", ""}} {
		if _, ok := SessionKey(bad[0], bad[1], bad[2], bad[3]); ok {
			t.Fatalf("a partial identity must never name a session: %v", bad)
		}
	}
}

func TestSummariseReportsWhatWasDelivered(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 30, 0, 0, time.UTC)
	measured := receipt()
	unknown := receipt()
	unknown.RunKey = "run-2"
	unknown.WindowFrom, unknown.WindowTo = "2026-11-17T11:00:00Z", "2026-11-17T12:00:00Z"
	unknown.ObservedAt = "2026-11-17T12:00:20Z"
	unknown.Packets = Packets{State: "unknown"}
	unknown.Paths = []string{"core-a:eth2"}
	foreign := receipt()
	foreign.SensorKey = "sensor-2"

	coverage := Summarise("sensor-1", []RunProposal{measured, unknown, foreign}, now, time.Hour)
	if coverage.Runs != 2 || coverage.MeasuredRuns != 1 || coverage.UnknownRuns != 1 {
		t.Fatalf("only this sensor's receipts are folded: %+v", coverage)
	}
	// The other sensor's newer receipt must not affect this one.
	if coverage.LatestWindowTo != "2026-11-17T12:00:00Z" {
		t.Fatalf("the visible window must end at the newest real receipt: %+v", coverage)
	}
	if coverage.VisibleFrom != "2026-11-17T10:00:00Z" {
		t.Fatalf("the visible window must start at the earliest receipt: %+v", coverage)
	}
	if coverage.WorstPermille == nil || *coverage.WorstPermille != 5 || coverage.MaxLagSeconds == nil || *coverage.MaxLagSeconds != 30 {
		t.Fatalf("only measured failures are quantified: %+v", coverage)
	}
	// The newest window ended 30 minutes ago, inside a one hour freshness.
	if coverage.Stale {
		t.Fatalf("a recent window must not be stale: %+v", coverage)
	}
	if coverage.EngineVersions[0] != "9.0.1" || len(coverage.ScriptHashes) != 1 {
		t.Fatalf("exact engine and script identities must be retained: %+v", coverage)
	}
	// Staleness follows the newest window, and an empty sensor is not stale but
	// has no coverage at all.
	later := Summarise("sensor-1", []RunProposal{measured}, now.Add(3*time.Hour), time.Hour)
	if !later.Stale {
		t.Fatal("a window outside the freshness budget is stale")
	}
	empty := Summarise("sensor-9", []RunProposal{measured}, now, time.Hour)
	if empty.Runs != 0 || empty.Stale || empty.WorstPermille != nil {
		t.Fatalf("a sensor without receipts has no coverage and no invented loss: %+v", empty)
	}
}
