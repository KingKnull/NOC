package zeekintel

// TEL-024 M5: the sensor side of a capture (ADR-045).
//
// A sensor reads the connection records its own Zeek deployment already wrote and
// turns them into one observation. It does not run Zeek, decode packets, or decide
// anything: the reviewed script set produced the records, and the sensor only
// reports what it found in them.
//
// Three rules are enforced here rather than trusted to the sensor's discretion:
//
//  1. A record outside the declared capture window is not evidence about that
//     window. It is counted as excluded and never folded in, because a session
//     from a different hour would silently widen what the sensor claims to have
//     seen.
//  2. A record whose UID repeats inside one window is the same session. Summing
//     both would double-count the connection, so the counters are taken as
//     cumulative and the later record wins. Only Zeek writing a second record for
//     the same UID is treated this way; it is never used to invent a second flow.
//  3. Anything unreadable is excluded with a reason and stated in the result. A
//     silently dropped line would make the observation look complete.

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Record is one connection record as a sensor read it from its own logs.
type Record struct {
	UID          string          `json:"uid"`
	Origin       string          `json:"id_orig_h"`
	Respond      string          `json:"id_resp_h"`
	Service      string          `json:"service"`
	Bytes        json.RawMessage `json:"orig_bytes"`
	RespondBytes json.RawMessage `json:"resp_bytes"`
	Packets      json.RawMessage `json:"orig_pkts"`
	Duration     json.RawMessage `json:"duration"`
	// TS is the record's own timestamp: the moment the connection was observed,
	// not the moment the file was read.
	TS json.RawMessage `json:"ts"`
	// Closed reports that Zeek wrote this record when the connection ended.
	Closed bool `json:"-"`
}

// CaptureInput is everything a sensor knows when it builds one observation.
type CaptureInput struct {
	SensorKey  string
	RunKey     string
	WindowFrom time.Time
	WindowTo   time.Time
	ObservedAt time.Time
	// Paths is the declared visibility the sensor actually read. It must be a
	// subset of what the sensor was enrolled to see.
	Paths []string
	// Final states whether the capture window has closed. Only a closed window can
	// be final, because a final observation claims the sensor will say no more.
	Final  bool
	Epoch  int64
	Reason string
}

// Capture is the outcome: one observation plus the accounting of what was
// excluded. The caller turns it into a signed submission.
type Capture struct {
	Observation Observation `json:"observation"`
	// Excluded counts records that could not be used, by reason. It is reported so
	// an empty session list is never mistaken for an idle network.
	Excluded map[string]int `json:"excluded"`
	// Records is how many input records were seen, including excluded ones.
	Records int `json:"records"`
}

// BuildCapture turns records into one observation.
//
// A record is only usable when it names a complete five-tuple inside the window.
// Everything else is excluded by category, and every category is reported.
func BuildCapture(input CaptureInput, records []Record) Capture {
	result := Capture{Excluded: map[string]int{}, Records: len(records)}
	exclude := func(reason string) { result.Excluded[reason]++ }
	if input.Epoch < 1 || !input.WindowTo.After(input.WindowFrom) {
		exclude("uninterpretable capture window")
		return result
	}
	byUID := map[string]Session{}
	order := []string{}
	for _, record := range records {
		if !cleanText(record.UID, 200) {
			exclude("missing uid")
			continue
		}
		if strings.TrimSpace(record.Origin) == "" || strings.TrimSpace(record.Respond) == "" {
			// A record without both endpoints cannot be placed in a flow, and
			// guessing one would corrupt the very correlation the sensor feeds.
			exclude("incomplete five-tuple")
			continue
		}
		at, ok := seconds(record.TS)
		if !ok {
			exclude("uninterpretable timestamp")
			continue
		}
		if at.Before(input.WindowFrom) || at.After(input.WindowTo) {
			// Evidence about another moment is not evidence about this window.
			exclude("outside the capture window")
			continue
		}
		session := Session{UID: record.UID, Origin: record.Origin, Respond: record.Respond,
			Service: strings.TrimSpace(record.Service), State: SeenFirst}
		bytes, ok := counter(record.Bytes)
		if !ok {
			exclude("uninterpretable byte counter")
			continue
		}
		respondBytes, ok := counter(record.RespondBytes)
		if !ok {
			exclude("uninterpretable byte counter")
			continue
		}
		packets, ok := counter(record.Packets)
		if !ok {
			exclude("uninterpretable packet counter")
			continue
		}
		// A record with bytes but no packets has no interpretable counter pair, and
		// the fold refuses it downstream; refuse it here with a reason instead of
		// letting a valid-looking submission fail later.
		if bytes+respondBytes > 0 && packets == 0 {
			exclude("bytes without packets")
			continue
		}
		session.Bytes, session.Packets = bytes+respondBytes, packets
		if previous, seen := byUID[record.UID]; seen {
			// The same UID twice inside one window is one session reported twice:
			// take the later, cumulative counters rather than adding them.
			if bytes+respondBytes < previous.Bytes {
				// A counter that goes backwards is a continuity break, and the fold
				// would refuse it. Excluding it keeps the rest of the capture usable.
				exclude("counter went backwards")
				continue
			}
			session.State = SeenCumulative
		} else {
			order = append(order, record.UID)
		}
		if record.Closed {
			duration, ok := counter(record.Duration)
			if !ok {
				exclude("uninterpretable duration")
				continue
			}
			// Only a closure carries a duration; a first sighting with a duration is
			// refused by the fold, so it is refused here too.
			session.State, session.Duration = SeenTerminal, duration
		}
		byUID[record.UID] = session
	}

	sort.Strings(order)
	result.Observation = Observation{
		SensorKey: input.SensorKey, RunKey: input.RunKey, Epoch: input.Epoch,
		State:      ObservedLive,
		ObservedAt: input.ObservedAt.UTC().Format(time.RFC3339),
		WindowFrom: input.WindowFrom.UTC().Format(time.RFC3339),
		WindowTo:   input.WindowTo.UTC().Format(time.RFC3339),
		Reason:     input.Reason,
	}
	if input.Final {
		result.Observation.State = ObservedFinal
	}
	for _, uid := range order {
		result.Observation.Sessions = append(result.Observation.Sessions, byUID[uid])
	}
	// A capture that had to drop sessions is truncated, and says so. The platform
	// then excludes it from correlation rather than treating it as complete.
	result.Observation.Truncated = len(result.Excluded) > 0
	return result
}

// seconds reads a Zeek timestamp, which is fractional epoch seconds. A value that
// is not a number is uninterpretable rather than zero: a zero timestamp would put
// every such record outside the window and look like an empty capture.
func seconds(raw json.RawMessage) (time.Time, bool) {
	if len(raw) == 0 {
		return time.Time{}, false
	}
	text := strings.TrimSpace(string(raw))
	if text == "null" || text == "" {
		return time.Time{}, false
	}
	value, err := strconv.ParseFloat(strings.Trim(text, `"`), 64)
	if err != nil {
		return time.Time{}, false
	}
	whole := int64(value)
	return time.Unix(whole, int64((value-float64(whole))*1e9)).UTC(), true
}

// counter reads a Zeek counter, which may be a number, a quoted number, the
// literal "-" that Zeek writes for an unavailable value, or null. An unavailable
// counter is not zero: zero would understate the flow, so it is a refusal.
func counter(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" || text == "-" {
		return 0, false
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		// Fractional counters are rounded down: Zeek sometimes reports them as
		// floats, and a fraction of a byte is not a thing to keep.
		float, floatErr := strconv.ParseFloat(text, 64)
		if floatErr != nil || float < 0 {
			return 0, false
		}
		return int64(float), true
	}
	if value < 0 {
		return 0, false
	}
	return value, true
}
