package zeekintel

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func captureInput() CaptureInput {
	return CaptureInput{SensorKey: "sensor-1", RunKey: "run-1",
		WindowFrom: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
		WindowTo:   time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC),
		ObservedAt: time.Date(2026, 11, 17, 10, 0, 30, 0, time.UTC),
		Paths:      []string{"core-a:eth1"}, Final: true, Epoch: 1, Reason: "Hourly analysis run"}
}

func raw(value string) json.RawMessage { return json.RawMessage(value) }

// stamp renders a Zeek timestamp (fractional epoch seconds) relative to the test
// window, so the fixtures cannot drift out of the window they claim to be inside.
func stamp(offset time.Duration) string {
	base := captureInput().WindowFrom.Add(offset)
	return fmt.Sprintf("%d.%06d", base.Unix(), base.Nanosecond()/1000)
}

func conn(uid, origin, respond, service, ts string, closed bool) Record {
	return Record{UID: uid, Origin: origin, Respond: respond, Service: service,
		Bytes: raw("100"), RespondBytes: raw("200"), Packets: raw("5"), Duration: raw("1500"),
		TS: raw(ts), Closed: closed}
}

func TestBuildCaptureKeepsOnlyInWindowRecords(t *testing.T) {
	inWindow := conn("C1", "192.0.2.10", "192.0.2.20", "http", stamp(30*time.Minute), true)
	// Before the window and after it: neither is evidence about this hour.
	before := conn("C2", "192.0.2.11", "192.0.2.21", "http", stamp(-time.Second), false)
	after := conn("C3", "192.0.2.12", "192.0.2.22", "http", stamp(time.Hour+time.Second), false)
	result := BuildCapture(captureInput(), []Record{inWindow, before, after})
	if len(result.Observation.Sessions) != 1 || result.Observation.Sessions[0].UID != "C1" {
		t.Fatalf("only the in-window record is evidence: %+v", result.Observation.Sessions)
	}
	if result.Excluded["outside the capture window"] != 2 {
		t.Fatalf("exclusions must be counted by reason: %v", result.Excluded)
	}
	// Bytes are the sum of both directions, and a closure carries the duration.
	session := result.Observation.Sessions[0]
	if session.Bytes != 300 || session.Packets != 5 || session.Duration != 1500 ||
		session.State != SeenTerminal {
		t.Fatalf("closed session accounting: %+v", session)
	}
	// A capture that dropped records says so, so correlation will not treat it as
	// a complete account of this hour.
	if !result.Observation.Truncated {
		t.Fatal("a capture with exclusions is truncated")
	}
	if err := result.Observation.Validate(); err != nil {
		t.Fatalf("the capture must still be valid evidence: %v", err)
	}
}

func TestBuildCaptureTreatsARepeatedUIDAsOneSession(t *testing.T) {
	first := conn("C1", "192.0.2.10", "192.0.2.20", "http", stamp(time.Minute), false)
	// The same session, reported again with larger cumulative counters.
	later := conn("C1", "192.0.2.10", "192.0.2.20", "http", stamp(6*time.Minute), false)
	later.Bytes, later.RespondBytes, later.Packets = raw("500"), raw("900"), raw("20")
	result := BuildCapture(captureInput(), []Record{first, later})
	sessions := result.Observation.Sessions
	if len(sessions) != 1 {
		t.Fatalf("a repeated uid is one session, never two: %+v", sessions)
	}
	if sessions[0].Bytes != 1400 || sessions[0].Packets != 20 {
		t.Fatalf("the later cumulative counters win: %+v", sessions[0])
	}
	if sessions[0].State != SeenCumulative {
		t.Fatalf("a re-sighting is cumulative: %+v", sessions[0])
	}
	if err := result.Observation.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestBuildCaptureExcludesUnreadableRecordsWithReasons(t *testing.T) {
	cases := map[string]Record{
		"missing uid":                    {Origin: "192.0.2.10", Respond: "192.0.2.20", TS: raw(stamp(time.Minute))},
		"incomplete five-tuple":          {UID: "A", Origin: "192.0.2.10", TS: raw(stamp(time.Minute))},
		"uninterpretable timestamp":      {UID: "B", Origin: "1.1.1.1", Respond: "2.2.2.2", TS: raw("\"later\"")},
		"uninterpretable byte counter":   {UID: "C", Origin: "1.1.1.1", Respond: "2.2.2.2", TS: raw(stamp(time.Minute)), Bytes: raw("\"-\""), RespondBytes: raw("1"), Packets: raw("1")},
		"uninterpretable packet counter": {UID: "D", Origin: "1.1.1.1", Respond: "2.2.2.2", TS: raw(stamp(time.Minute)), Bytes: raw("1"), RespondBytes: raw("1"), Packets: raw("null")},
	}
	for want, record := range cases {
		result := BuildCapture(captureInput(), []Record{record})
		if result.Excluded[want] != 1 {
			t.Fatalf("%s must be excluded under its own reason: %v", want, result.Excluded)
		}
		if len(result.Observation.Sessions) != 0 {
			t.Fatalf("%s must not produce a session", want)
		}
	}
	// An unavailable Zeek counter is a refusal, never zero: zero would understate
	// the flow as if it had carried nothing.
	result := BuildCapture(captureInput(), []Record{{UID: "E", Origin: "1.1.1.1", Respond: "2.2.2.2",
		TS: raw(stamp(time.Minute)), Bytes: raw("-"), RespondBytes: raw("1"), Packets: raw("1")}})
	if len(result.Observation.Sessions) != 0 {
		t.Fatal("an unavailable counter must not be read as zero")
	}
}

func TestBuildCaptureRefusesBackwardsCountersAndBadWindows(t *testing.T) {
	first := conn("C1", "192.0.2.10", "192.0.2.20", "http", stamp(time.Minute), false)
	smaller := conn("C1", "192.0.2.10", "192.0.2.20", "http", stamp(6*time.Minute), false)
	smaller.Bytes, smaller.RespondBytes = raw("1"), raw("1")
	result := BuildCapture(captureInput(), []Record{first, smaller})
	if result.Excluded["counter went backwards"] != 1 {
		t.Fatalf("a decreasing counter is a continuity break: %v", result.Excluded)
	}
	if len(result.Observation.Sessions) != 1 {
		t.Fatalf("the usable sighting survives: %+v", result.Observation.Sessions)
	}
	// An inverted window cannot be interpreted at all.
	bad := captureInput()
	bad.WindowTo = bad.WindowFrom
	if empty := BuildCapture(bad, []Record{first}); empty.Excluded["uninterpretable capture window"] != 1 {
		t.Fatalf("an inverted window must be refused: %v", empty.Excluded)
	}
	// A live capture is never final, and a final one closes the window.
	live := captureInput()
	live.Final, live.Epoch = false, 2
	out := BuildCapture(live, []Record{first})
	if out.Observation.State != ObservedLive {
		t.Fatalf("an open window is live: %q", out.Observation.State)
	}
	if err := out.Observation.Validate(); err != nil {
		t.Fatal(err)
	}
}
