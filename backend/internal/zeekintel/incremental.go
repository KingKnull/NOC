package zeekintel

// TEL-024 M2: periodic incremental in-progress session observations (ADR-045).
//
// A long-running capture cannot wait for its window to close before an
// operator sees anything, so a sensor may publish periodic observations while
// the window is still open. That creates exactly two ways to be dishonest, and
// this file refuses both:
//
//  1. Re-publishing the cumulative counters of a session that is still open as
//     if they were a new period. A session observed twice with more bytes is
//     not a second session; summing it would double-count the connection. An
//     observation is therefore either the first sighting of a key, a strictly
//     growing re-sighting of the same open session (cumulative), or a terminal
//     sighting. Anything else - epoch decrement, close-then-grow, re-open - is
//     a continuity break and is reported as one instead of being folded in.
//  2. Treating "not reported yet" as "not present" or "closed". A key absent
//     from a later observation is only `unreported`; only a terminal sighting
//     says a session ENDED, and only inside the observed window. A key missing
//     from a middle observation is a collection gap, never a closure.
//
// Nothing here infers that unobserved traffic did not happen, and the
// projection never claims coverage: it names the observed window, the distinct
// session count, and every exclusion it had to make.

import (
	"errors"
	"sort"
	"time"
)

// ErrIncremental is returned when a sequence of observations cannot be ordered
// or folded without inventing or double-counting sessions.
var ErrIncremental = errors.New("invalid zeek in-progress observation")

const (
	// MaxObservations bounds the observations one session key may carry inside
	// a single run. A sensor that keeps re-reporting the same open session is
	// bounded, and the truncation is stated rather than hidden.
	MaxObservations = 256
	// MaxSessions bounds the sessions one observation may declare.
	MaxSessions = 2000
)

// Observation states. An observation is a statement made at one moment about
// the sessions a sensor had seen so far inside one run.
const (
	// ObservedLive means the capture window was still open at this moment.
	// Nothing in a live observation can be read as final.
	ObservedLive = "live"
	// ObservedFinal means this is the last observation the sensor will make
	// for the run. Only a final observation can close the window.
	ObservedFinal = "final"
)

// Session states inside one observation.
const (
	// SeenFirst is the first sighting of this session key in this run.
	SeenFirst = "first"
	// SeenCumulative is a re-sighting of a session already open in this run:
	// the counters are cumulative for that session, not a new period.
	SeenCumulative = "cumulative"
	// SeenTerminal is the re-sighting that reports the session ended. The end
	// is inside the observed window and is stated as observed, never derived.
	SeenTerminal = "terminal"
)

// Session is one session as a sensor saw it at one moment. Bytes, Packets and
// Duration are cumulative for the session since it was first seen; a terminal
// sighting must restate at least the counters it closes with.
type Session struct {
	UID      string `json:"uid"`
	Origin   string `json:"origin"`
	Respond  string `json:"respond"`
	Service  string `json:"service"`
	State    string `json:"state"`
	Bytes    int64  `json:"bytes"`
	Packets  int64  `json:"packets"`
	Duration int64  `json:"duration_ms"`
}

// Observation is one periodic in-progress statement for one run.
type Observation struct {
	SensorKey string `json:"sensor_key"`
	RunKey    string `json:"run_key"`
	// Epoch is a strictly increasing, sensor-assigned ordinal for this run.
	// It is what orders observations; a wall clock is not trusted for this
	// because replays and buffered flushes reorder it.
	Epoch      int64     `json:"epoch"`
	State      string    `json:"state"`
	ObservedAt string    `json:"observed_at"`
	WindowFrom string    `json:"window_from"`
	WindowTo   string    `json:"window_to"`
	Sessions   []Session `json:"sessions"`
	// Truncated states that the sensor withheld sessions it could not fit.
	Truncated bool   `json:"truncated"`
	Reason    string `json:"reason"`
}

// Validate rejects an observation that cannot be read without guessing.
func (o Observation) Validate() error {
	if !identity(o.SensorKey) || !identity(o.RunKey) {
		return ErrIncremental
	}
	if o.Epoch < 1 {
		return ErrIncremental
	}
	if o.State != ObservedLive && o.State != ObservedFinal {
		return ErrIncremental
	}
	from, err := time.Parse(time.RFC3339, o.WindowFrom)
	if err != nil {
		return ErrIncremental
	}
	to, err := time.Parse(time.RFC3339, o.WindowTo)
	if err != nil {
		return ErrIncremental
	}
	if !to.After(from) || to.Sub(from) > MaxWindow {
		return ErrIncremental
	}
	observed, err := time.Parse(time.RFC3339, o.ObservedAt)
	if err != nil {
		return ErrIncremental
	}
	// An observation cannot be made before its own window opens, and a final
	// observation cannot predate the window it closes.
	if observed.Before(from) {
		return ErrIncremental
	}
	if o.State == ObservedFinal && observed.Before(to) {
		return ErrIncremental
	}
	if len(o.Sessions) > MaxSessions {
		return ErrIncremental
	}
	seen := map[string]bool{}
	for _, session := range o.Sessions {
		if err := session.validate(); err != nil {
			return err
		}
		if seen[session.UID] {
			return ErrIncremental
		}
		seen[session.UID] = true
	}
	if !cleanText(o.Reason, 2000) {
		return ErrIncremental
	}
	return nil
}

func (s Session) validate() error {
	if !cleanText(s.UID, 200) || !cleanText(s.Origin, 200) || !cleanText(s.Respond, 200) {
		return ErrIncremental
	}
	if s.Bytes < 0 || s.Packets < 0 || s.Duration < 0 {
		return ErrIncremental
	}
	if s.Bytes > 0 && s.Packets == 0 {
		// Bytes without packets is not an interpretable counter pair.
		return ErrIncremental
	}
	switch s.State {
	case SeenFirst:
		// A first sighting is by definition not a closure.
		if s.Duration != 0 {
			return ErrIncremental
		}
	case SeenCumulative, SeenTerminal:
	default:
		return ErrIncremental
	}
	return nil
}

// Delta is what one observation newly contributed, per session.
type Delta struct {
	UID      string `json:"uid"`
	State    string `json:"state"`
	Bytes    int64  `json:"bytes_delta"`
	Packets  int64  `json:"packets_delta"`
	Duration int64  `json:"duration_ms"`
}

// Step is the folded contribution of one observation.
type Step struct {
	Epoch      int64   `json:"epoch"`
	State      string  `json:"state"`
	ObservedAt string  `json:"observed_at"`
	New        int     `json:"new_sessions"`
	Continued  int     `json:"continued_sessions"`
	Closed     int     `json:"closed_sessions"`
	DeltaB     int64   `json:"bytes_delta"`
	DeltaP     int64   `json:"packets_delta"`
	Deltas     []Delta `json:"deltas"`
	// Unreported lists sessions open before this observation that it did not
	// mention. It is a collection gap, never a closure.
	Unreported []string `json:"unreported"`
	// Breaks lists session keys whose counters or state cannot continue the
	// previous sighting. They are excluded from the fold, never summed across.
	Breaks []string `json:"continuity_breaks"`
	// Excluded states that the observation itself was not folded at all.
	Excluded string `json:"excluded"`
}

// Fold folds one run's ordered observations into per-observation deltas.
//
// The rules, all of which refuse rather than guess:
//   - observations are ordered by epoch, and a repeated epoch is a
//     continuity error for the whole run;
//   - epochs must start at 1 and increase by exactly 1: a missing epoch means
//     observations were lost, and the run is not folded at all;
//   - only one final observation may exist, and it must be the last epoch;
//   - a session's counters must never decrease, a closed session must never
//     reappear, and a first sighting must not repeat a key already seen;
//   - a truncated observation is excluded and named, because it cannot prove
//     which sessions it omitted;
//   - the last live observation before a final one is the only evidence of
//     sessions that the final observation omits. Omission is recorded as
//     unreported and never as closed.
func Fold(observations []Observation) ([]Step, error) {
	if len(observations) == 0 {
		return nil, ErrIncremental
	}
	if len(observations) > MaxObservations {
		return nil, ErrIncremental
	}
	ordered := make([]Observation, len(observations))
	copy(ordered, observations)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Epoch < ordered[j].Epoch })

	sensorKey, runKey := ordered[0].SensorKey, ordered[0].RunKey
	finalSeen := -1
	for index, observation := range ordered {
		if observation.SensorKey != sensorKey || observation.RunKey != runKey {
			return nil, ErrIncremental
		}
		if observation.Epoch != int64(index+1) {
			// A repeated or skipped epoch: observations were duplicated or
			// lost, so any fold would invent or double-count sessions.
			return nil, ErrIncremental
		}
		if observation.State == ObservedFinal {
			if finalSeen >= 0 {
				return nil, ErrIncremental
			}
			finalSeen = index
		}
		if finalSeen >= 0 && index > finalSeen {
			return nil, ErrIncremental
		}
	}

	// Known sessions: cumulative counters and whether they are closed.
	type known struct {
		bytes, packets, duration int64
		closed                   bool
	}
	seen := map[string]known{}
	open := map[string]bool{}
	steps := make([]Step, 0, len(ordered))
	for _, observation := range ordered {
		step := Step{Epoch: observation.Epoch, State: observation.State, ObservedAt: observation.ObservedAt,
			Deltas: []Delta{}, Unreported: []string{}, Breaks: []string{}}
		if observation.Truncated {
			// A truncated observation cannot say which sessions it omitted, so
			// nothing in it may be summed as if the run were complete.
			step.Excluded = "truncated_observation"
			steps = append(steps, step)
			continue
		}
		present := map[string]bool{}
		for _, session := range observation.Sessions {
			present[session.UID] = true
			previous, existed := seen[session.UID]
			if existed {
				if previous.closed {
					step.Breaks = append(step.Breaks, session.UID)
					continue
				}
				// A key we already track cannot be re-declared as a first
				// sighting: that would reset its counters and count it twice.
				if session.State == SeenFirst {
					step.Breaks = append(step.Breaks, session.UID)
					continue
				}
				if session.Bytes < previous.bytes || session.Packets < previous.packets || session.Duration < previous.duration {
					// Counters are cumulative for a session; a decrement is a
					// new epoch, not a shrinking session.
					step.Breaks = append(step.Breaks, session.UID)
					continue
				}
				delta := Delta{UID: session.UID, State: session.State,
					Bytes: session.Bytes - previous.bytes, Packets: session.Packets - previous.packets,
					Duration: session.Duration}
				step.Continued++
				step.DeltaB += delta.Bytes
				step.DeltaP += delta.Packets
				step.Deltas = append(step.Deltas, delta)
				seen[session.UID] = known{bytes: session.Bytes, packets: session.Packets,
					duration: session.Duration, closed: session.State == SeenTerminal}
				if session.State == SeenTerminal {
					step.Closed++
				}
				continue
			}
			// A first sighting must not arrive already closed: a session the
			// sensor never showed us living cannot be presented as a completed
			// connection with a duration we never observed.
			if session.State != SeenFirst {
				step.Breaks = append(step.Breaks, session.UID)
				continue
			}
			seen[session.UID] = known{bytes: session.Bytes, packets: session.Packets}
			open[session.UID] = true
			step.New++
			step.DeltaB += session.Bytes
			step.DeltaP += session.Packets
			step.Deltas = append(step.Deltas, Delta{UID: session.UID, State: SeenFirst,
				Bytes: session.Bytes, Packets: session.Packets})
		}
		// Sessions that were open before this observation and are not in it.
		missing := make([]string, 0, len(open))
		for uid := range open {
			if !present[uid] {
				missing = append(missing, uid)
			}
		}
		sort.Strings(missing)
		step.Unreported = missing
		steps = append(steps, step)
	}
	return steps, nil
}

// Projection is the honest summary of one run's in-progress observations.
type Projection struct {
	SensorKey string `json:"sensor_key"`
	RunKey    string `json:"run_key"`
	Epochs    int    `json:"epochs"`
	// State is "in_progress" until a final observation exists; only then may
	// it be "closed". Neither is a statement about traffic outside the window.
	State          string `json:"state"`
	WindowFrom     string `json:"window_from"`
	WindowTo       string `json:"window_to"`
	LatestObserved string `json:"latest_observed_at"`
	Sessions       int    `json:"distinct_sessions"`
	Closed         int    `json:"closed_sessions"`
	Open           int    `json:"open_sessions"`
	// Unreported counts distinct sessions that were omitted from at least one
	// observation. UnreportedSightings counts the omissions themselves, because
	// one open session can be missing from several observations and neither
	// number may be read as a closure.
	Unreported          int     `json:"unreported_sessions"`
	UnreportedSightings int     `json:"unreported_sightings"`
	Breaks              int     `json:"continuity_breaks"`
	Excluded            int     `json:"excluded_observations"`
	Bytes               int64   `json:"bytes_delta_total"`
	Packets             int64   `json:"packets_delta_total"`
	Steps               []Step  `json:"steps"`
	Limitations         string  `json:"limitations"`
	Truncated           bool    `json:"truncated"`
	Gaps                []int64 `json:"missing_epochs"`
}

// Project folds observations and states exactly what it could not account for.
// It never reports a zero for something it did not observe.
func Project(observations []Observation) (Projection, error) {
	steps, err := Fold(observations)
	if err != nil {
		return Projection{}, err
	}
	projection := Projection{
		SensorKey: observations[0].SensorKey, RunKey: observations[0].RunKey,
		Epochs: len(steps), State: "in_progress",
		WindowFrom: observations[0].WindowFrom, WindowTo: observations[0].WindowTo,
		Steps: steps, Gaps: []int64{},
		Limitations: "Periodic observations are what a sensor had seen at one moment, not a ledger of traffic. " +
			"A session missing from an observation is unreported, never closed: only a terminal sighting ends a session, " +
			"and only inside the observed window. Counters are cumulative per session, so re-sightings contribute deltas " +
			"and a session is counted once. Nothing here states that unobserved traffic did not happen, and no epoch " +
			"proves a capture gap was free of traffic.",
	}
	distinct := map[string]bool{}
	open := map[string]bool{}
	omitted := map[string]bool{}
	for _, step := range steps {
		if step.ObservedAt > projection.LatestObserved {
			projection.LatestObserved = step.ObservedAt
		}
		projection.Bytes += step.DeltaB
		projection.Packets += step.DeltaP
		projection.Breaks += len(step.Breaks)
		projection.UnreportedSightings += len(step.Unreported)
		for _, uid := range step.Unreported {
			omitted[uid] = true
		}
		if step.Excluded != "" {
			projection.Excluded++
		}
		for _, delta := range step.Deltas {
			distinct[delta.UID] = true
			if delta.State == SeenTerminal {
				delete(open, delta.UID)
				continue
			}
			open[delta.UID] = true
		}
		if step.State == ObservedFinal {
			projection.State = "closed"
		}
	}
	projection.Sessions = len(distinct)
	projection.Unreported = len(omitted)
	projection.Open = 0
	for uid := range open {
		if !distinct[uid] {
			continue
		}
		projection.Open++
	}
	projection.Closed = projection.Sessions - projection.Open
	if projection.State != "closed" {
		// An unfinished run has no observed end yet. The declared window end is
		// a plan, not evidence, so it is not reported as if it had been seen.
		projection.WindowTo = ""
		projection.Limitations += " This run has no final observation, so it is in_progress: the declared window end has not been observed and no session count here is final."
	}
	return projection, nil
}
