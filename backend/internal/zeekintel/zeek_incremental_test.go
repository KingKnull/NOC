package zeekintel

import (
	"strings"
	"testing"
)

func live(epoch int64, observed string, sessions ...Session) Observation {
	return Observation{SensorKey: "sensor-edge-1", RunKey: "run-1", Epoch: epoch, State: ObservedLive,
		ObservedAt: observed, WindowFrom: "2026-11-17T10:00:00Z", WindowTo: "2026-11-17T11:00:00Z",
		Sessions: sessions, Reason: "Periodic flush of the open capture window"}
}

func TestFoldCountsCumulativeResightingsOnceAndClosesOnlyOnTerminal(t *testing.T) {
	// The same session is re-reported with growing cumulative counters. Summing
	// the reports would double-count the connection; folding deltas must not.
	steps, err := Fold([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2}),
		live(2, "2026-11-17T10:10:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenCumulative, Bytes: 400, Packets: 6},
			Session{UID: "C2", Origin: "10.0.0.6", Respond: "10.0.0.7", Service: "dns", State: SeenFirst, Bytes: 50, Packets: 1}),
		live(3, "2026-11-17T10:15:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenTerminal, Bytes: 700, Packets: 9, Duration: 900},
			Session{UID: "C2", Origin: "10.0.0.6", Respond: "10.0.0.7", Service: "dns", State: SeenCumulative, Bytes: 60, Packets: 2}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 3 {
		t.Fatalf("one step per observation: %v", steps)
	}
	if steps[0].New != 1 || steps[0].DeltaB != 100 {
		t.Fatalf("first sighting contributes its own bytes: %+v", steps[0])
	}
	if steps[1].New != 1 || steps[1].Continued != 1 || steps[1].DeltaB != 300+50 {
		t.Fatalf("a re-sighting contributes only the growth: %+v", steps[1])
	}
	if steps[2].Closed != 1 || steps[2].DeltaB != 300+10 {
		t.Fatalf("terminal closes the session and contributes growth: %+v", steps[2])
	}
	projection, err := Project([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2}),
		live(2, "2026-11-17T10:10:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenCumulative, Bytes: 400, Packets: 6}),
		live(3, "2026-11-17T10:15:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenTerminal, Bytes: 700, Packets: 9, Duration: 900}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if projection.Sessions != 1 || projection.Closed != 1 || projection.Open != 0 {
		t.Fatalf("one session, closed once: %+v", projection)
	}
	if projection.Bytes != 700 || projection.Packets != 9 {
		t.Fatalf("totals are the last cumulative counters, not the sum of reports: %d/%d", projection.Bytes, projection.Packets)
	}
	if projection.State != "in_progress" {
		t.Fatal("without a final observation the run is in_progress")
	}
	if projection.WindowTo != "" {
		t.Fatal("an unobserved window end must not be reported as observed")
	}
	if !strings.Contains(projection.Limitations, "in_progress") {
		t.Fatal("the projection must say the window end was not observed")
	}
}

func TestFoldRecordsOmissionAsUnreportedNotClosed(t *testing.T) {
	// A key present at epoch 1 and gone at epoch 2 is unreported, never closed.
	steps, err := Fold([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2}),
		live(2, "2026-11-17T10:10:00Z"),
		live(3, "2026-11-17T10:15:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenCumulative, Bytes: 120, Packets: 3}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps[1].Unreported) != 1 || steps[1].Unreported[0] != "C1" {
		t.Fatalf("an omitted open session is unreported: %+v", steps[1])
	}
	if steps[1].Closed != 0 {
		t.Fatal("omission must never be folded as a closure")
	}
	projection, err := Project([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2}),
		live(2, "2026-11-17T10:10:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if projection.Closed != 0 || projection.Open != 1 || projection.Unreported != 1 {
		t.Fatalf("the session stays open and the gap is counted: %+v", projection)
	}
}

func TestFoldRefusesContinuityBreaksInsteadOfSummingAcrossThem(t *testing.T) {
	cases := map[string][]Observation{
		"epoch gap": {
			live(1, "2026-11-17T10:05:00Z"),
			live(3, "2026-11-17T10:15:00Z"),
		},
		"duplicate epoch": {
			live(1, "2026-11-17T10:05:00Z"),
			live(1, "2026-11-17T10:06:00Z"),
		},
		"final before live": {
			func() Observation {
				final := live(1, "2026-11-17T11:00:00Z")
				final.State = ObservedFinal
				return final
			}(),
			live(2, "2026-11-17T11:05:00Z"),
		},
		"two finals": {
			func() Observation {
				final := live(1, "2026-11-17T11:00:00Z")
				final.State = ObservedFinal
				return final
			}(),
			func() Observation {
				final := live(2, "2026-11-17T11:01:00Z")
				final.State = ObservedFinal
				return final
			}(),
		},
		"mixed run keys": {
			live(1, "2026-11-17T10:05:00Z"),
			func() Observation {
				other := live(2, "2026-11-17T10:10:00Z")
				other.RunKey = "run-2"
				return other
			}(),
		},
	}
	for name, observations := range cases {
		if _, err := Fold(observations); err != ErrIncremental {
			t.Fatalf("%s must be refused, not folded: %v", name, err)
		}
	}
	// A decreasing counter and a re-declared first sighting are breaks of one
	// session only: the rest of the observation still counts, and the break is
	// named.
	steps, err := Fold([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 500, Packets: 9},
			Session{UID: "C2", Origin: "10.0.0.6", Respond: "10.0.0.7", Service: "dns", State: SeenFirst, Bytes: 50, Packets: 1}),
		live(2, "2026-11-17T10:10:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenCumulative, Bytes: 100, Packets: 2},
			Session{UID: "C2", Origin: "10.0.0.6", Respond: "10.0.0.7", Service: "dns", State: SeenFirst, Bytes: 60, Packets: 2}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps[1].Breaks) != 2 {
		t.Fatalf("a shrinking counter and a repeated first sighting are both breaks: %+v", steps[1])
	}
	if steps[1].DeltaB != 0 {
		t.Fatalf("a broken continuation contributes nothing: %+v", steps[1])
	}
	// A terminal sighting for a key never seen alive is a break as well: the
	// sensor is presenting a completed connection whose growth was never
	// observed, so its counters cannot be folded.
	closedOnly, err := Fold([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenTerminal, Bytes: 100, Packets: 2, Duration: 30}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(closedOnly[0].Breaks) != 1 || closedOnly[0].New != 0 {
		t.Fatalf("a terminal sighting without a prior sighting is a break: %+v", closedOnly[0])
	}
}

func TestFoldExcludesTruncatedObservationsAndSaysSo(t *testing.T) {
	truncated := live(2, "2026-11-17T10:10:00Z",
		Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenCumulative, Bytes: 400, Packets: 6})
	truncated.Truncated = true
	projection, err := Project([]Observation{
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2}),
		truncated,
	})
	if err != nil {
		t.Fatal(err)
	}
	if projection.Excluded != 1 || projection.Steps[1].Excluded != "truncated_observation" {
		t.Fatalf("a truncated observation is excluded and named: %+v", projection)
	}
	if projection.Bytes != 100 {
		t.Fatalf("bytes from a truncated observation are never summed: %d", projection.Bytes)
	}
}

func TestObservationValidationRejectsUninterpretableWindowsAndSessions(t *testing.T) {
	good := live(1, "2026-11-17T10:05:00Z",
		Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http", State: SeenFirst, Bytes: 100, Packets: 2})
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	final := live(1, "2026-11-17T11:00:00Z")
	final.State = ObservedFinal
	if err := final.Validate(); err != nil {
		t.Fatalf("a final observation at the window end is valid: %v", err)
	}
	early := live(1, "2026-11-17T10:59:00Z")
	early.State = ObservedFinal
	if err := early.Validate(); err != ErrIncremental {
		t.Fatal("a final observation cannot predate the window it closes")
	}
	before := live(1, "2026-11-17T09:00:00Z")
	if err := before.Validate(); err != ErrIncremental {
		t.Fatal("an observation cannot predate its own window")
	}
	bad := []Observation{
		{Epoch: 0, State: ObservedLive, ObservedAt: "2026-11-17T10:05:00Z",
			WindowFrom: "2026-11-17T10:00:00Z", WindowTo: "2026-11-17T11:00:00Z", Reason: "x"},
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", State: SeenFirst, Bytes: 100, Packets: 0}),
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", State: SeenFirst, Bytes: 100, Packets: 2, Duration: 30}),
		live(1, "2026-11-17T10:05:00Z",
			Session{UID: "C1", Origin: "10.0.0.5", Respond: "10.0.0.9", State: SeenFirst, Bytes: 100, Packets: 2},
			Session{UID: "C1", Origin: "10.0.0.6", Respond: "10.0.0.7", State: SeenFirst, Bytes: 10, Packets: 1}),
	}
	for index, observation := range bad {
		if err := observation.Validate(); err != ErrIncremental {
			t.Fatalf("case %d must be refused: %v", index, err)
		}
	}
}
