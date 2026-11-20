// TEL-023 M2: differential, removal and host-state projection.
//
// A host reports snapshots. A snapshot says what the host saw at one moment; it
// never says what changed, and it never says what disappeared, because a row
// that is missing from a later snapshot may have been removed, may have been
// hidden by a drifted query, or may simply never have been observed. This file
// keeps those three cases apart:
//
//	added    - the key appears in the later snapshot only, and both snapshots
//	           were comparable (answered, declared key, no drift, no truncation)
//	removed  - the key appears in the earlier snapshot only, under the same
//	           comparability rules
//	changed  - the key appears in both but a declared column value differs
//	unknown  - the pair cannot be compared at all (a snapshot is missing,
//	           errored, drifted, truncated or keyless); we name why instead of
//	           inventing adds and removals
//
// Projection folds the newest comparable observation per query into a host
// state whose every fact carries the observation clock it came from. Nothing
// here claims a fact is currently true, and nothing escalates to availability.
package osquery

import (
	"sort"
	"strings"
	"time"
)

// Reason names why a differential cannot be trusted. An empty reason means the
// pair was comparable.
const (
	// ReasonNoEarlier / ReasonNoLater: the host has only one usable snapshot.
	ReasonNoEarlier = "no_comparable_earlier_snapshot"
	ReasonNoLater   = "no_comparable_later_snapshot"
	// ReasonState: one side is missing or errored, so the other side's rows
	// cannot be read as additions or removals.
	ReasonState = "incomparable_state"
	// ReasonKey: a snapshot has no declared key, so row identity is unknown.
	ReasonKey = "no_declared_key"
	// ReasonDrift: the observed schema differed, so absence of a row may be an
	// artifact of the drift rather than a real removal.
	ReasonDrift = "column_drift"
	// ReasonTruncated: a snapshot hit the row retention limit, so a key can be
	// absent simply because it was cut off.
	ReasonTruncated = "truncated_snapshot"
	// ReasonDuplicateKey: the key is not unique inside a snapshot.
	ReasonDuplicateKey = "duplicate_key"
	// ReasonNotNewest: the projection saw a newer observation than the one
	// supplied, so this answer is not current.
	ReasonNotNewest = "superseded_by_newer_observation"
)

// RowChange is one column-level difference between two comparable snapshots.
type RowChange struct {
	Key    string `json:"key"`
	Column string `json:"column"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Differential is the exact difference between two observations of one query
// on one host. Removed keys are stated with the clock of the snapshot that no
// longer carried them, never with the time they actually disappeared, which is
// unknown.
type Differential struct {
	QueryID     string      `json:"query_id"`
	Key         string      `json:"key"`
	Comparable  bool        `json:"comparable"`
	Reason      string      `json:"reason"`
	EarlierAt   string      `json:"earlier_observed_at"`
	LaterAt     string      `json:"later_observed_at"`
	EarlierRows int         `json:"earlier_rows"`
	LaterRows   int         `json:"later_rows"`
	Added       []string    `json:"added"`
	Removed     []string    `json:"removed"`
	Changed     []RowChange `json:"changed"`
	Unchanged   int         `json:"unchanged"`
	Limitations string      `json:"limitations"`
}

// comparable decides whether one observation may take part in a differential
// and returns the reason it may not.
func comparable(observation Observation) string {
	switch {
	case observation.State != "value":
		return ReasonState
	case len(observation.Drift) > 0:
		return ReasonDrift
	case observation.Limit:
		return ReasonTruncated
	case observation.Key == "" || !observation.KeyReady:
		return ReasonKey
	}
	return ""
}

// indexRows maps each row to its key column value. Duplicate keys are a
// comparability failure, never a silent last-wins.
func indexRows(observation Observation) (map[string]map[string]string, string) {
	columnIndex := -1
	for i, column := range observation.Columns {
		if strings.EqualFold(column, observation.Key) {
			columnIndex = i
		}
	}
	if columnIndex < 0 {
		return nil, ReasonKey
	}
	rows := make(map[string]map[string]string, len(observation.Rows))
	for _, row := range observation.Rows {
		if columnIndex >= len(row) {
			return nil, ReasonDrift
		}
		key := row[columnIndex]
		if key == "" {
			// An empty key cannot identify a row across snapshots.
			return nil, ReasonKey
		}
		if _, exists := rows[key]; exists {
			return nil, ReasonDuplicateKey
		}
		values := make(map[string]string, len(observation.Columns))
		for i, column := range observation.Columns {
			if i < len(row) {
				values[strings.ToLower(column)] = row[i]
			}
		}
		rows[key] = values
	}
	return rows, ""
}

// Compare computes the differential of one query between two observations.
// It is deliberately conservative: anything that could make a disappearance an
// artifact (drift, truncation, an errored or missing side, an absent key, a
// duplicate key) turns the whole comparison into an explicit unknown.
func Compare(query Query, earlier, later Observation) Differential {
	result := Differential{
		QueryID: query.ID, Key: query.Key,
		EarlierAt: earlier.ObservedAt, LaterAt: later.ObservedAt,
		EarlierRows: earlier.RowCount, LaterRows: later.RowCount,
		Added: []string{}, Removed: []string{}, Changed: []RowChange{},
		Limitations: "Additions and removals are differences between two host snapshots, not events. A removed key stopped appearing between the two clocks; when it actually disappeared is unknown, and a later snapshot may still be missing it for reasons the host did not report.",
	}
	if earlier.Key != query.Key || later.Key != query.Key {
		result.Reason = ReasonKey
		return result
	}
	if reason := comparable(earlier); reason != "" {
		result.Reason = reason
		return result
	}
	if reason := comparable(later); reason != "" {
		result.Reason = reason
		return result
	}
	earlyRows, reason := indexRows(earlier)
	if reason != "" {
		result.Reason = reason
		return result
	}
	lateRows, reason := indexRows(later)
	if reason != "" {
		result.Reason = reason
		return result
	}
	result.Comparable = true
	for key, late := range lateRows {
		early, exists := earlyRows[key]
		if !exists {
			result.Added = append(result.Added, key)
			continue
		}
		changed := false
		for _, column := range query.Columns {
			name := strings.ToLower(column)
			if early[name] != late[name] {
				result.Changed = append(result.Changed, RowChange{Key: key, Column: column, Before: early[name], After: late[name]})
				changed = true
			}
		}
		if !changed {
			result.Unchanged++
		}
	}
	for key := range earlyRows {
		if _, exists := lateRows[key]; !exists {
			result.Removed = append(result.Removed, key)
		}
	}
	sort.Strings(result.Added)
	sort.Strings(result.Removed)
	sort.Slice(result.Changed, func(i, j int) bool {
		if result.Changed[i].Key != result.Changed[j].Key {
			return result.Changed[i].Key < result.Changed[j].Key
		}
		return result.Changed[i].Column < result.Changed[j].Column
	})
	return result
}

// HostQueryState is one query's contribution to the host state: the newest
// comparable observation, its exact clock and, when an earlier snapshot exists,
// the differential against it.
type HostQueryState struct {
	QueryID      string        `json:"query_id"`
	State        string        `json:"state"`
	Answered     bool          `json:"answered"`
	Key          string        `json:"key"`
	KeyReady     bool          `json:"key_ready"`
	ObservedAt   string        `json:"observed_at"`
	ExpiresAt    string        `json:"expires_at"`
	Fresh        bool          `json:"fresh"`
	Stale        bool          `json:"stale"`
	RowCount     int           `json:"row_count"`
	Drift        []string      `json:"drift"`
	Differential *Differential `json:"differential"`
}

// HostState is the projected state of one host at one pack revision. Every
// entry keeps its own clock; the projection never merges queries into a single
// verdict and never converts missing evidence into a clean result.
type HostState struct {
	HostKey      string           `json:"host_key"`
	Hostname     string           `json:"hostname"`
	Platform     string           `json:"platform"`
	PackID       string           `json:"pack_id"`
	PackRevision int64            `json:"pack_revision"`
	PackHash     string           `json:"pack_hash"`
	AsOf         string           `json:"as_of"`
	Stale        bool             `json:"stale"`
	Queries      []HostQueryState `json:"queries"`
	Absent       []string         `json:"absent_queries"`
	Limitations  string           `json:"limitations"`
}

// observationWithRun pairs an observation with the run it came from so the
// newest comparable pair can be chosen without losing the run identity.
type observationWithRun struct {
	run         RunProposal
	observation Observation
}

// ProjectHost folds a host's runs for one pack revision into a state. History
// is ordered by the source finish clock, not by arrival, so a late-delivered
// older snapshot can never overwrite a newer one. When the newest observation
// of a query is not comparable (errored, drifted, truncated), the projection
// says so instead of falling back to an older snapshot: an older answer is not
// the current state, and presenting it as current would be a lie of omission.
func ProjectHost(pack Queries, runs []RunProposal, now time.Time, freshness time.Duration) (HostState, error) {
	if len(pack.List) == 0 {
		return HostState{}, ErrInput
	}
	state := HostState{Queries: []HostQueryState{}, Absent: []string{},
		Limitations: "Each query keeps its own observation clock. A stale, missing, errored or absent query is unknown posture, not a clean host, and a removal is a difference between two snapshots rather than an event."}
	if len(runs) == 0 {
		// A host with no run has not reported anything: every declared question
		// is absent, and that is a statement, not an empty answer.
		for _, query := range pack.List {
			state.Queries = append(state.Queries, HostQueryState{QueryID: query.ID, Key: query.Key,
				State: "absent", Drift: []string{}})
			state.Absent = append(state.Absent, query.ID)
		}
		return state, nil
	}
	// Newest first by source clock, then by id for a stable tie-break.
	ordered := make([]RunProposal, len(runs))
	copy(ordered, runs)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].FinishedAt != ordered[j].FinishedAt {
			return ordered[i].FinishedAt > ordered[j].FinishedAt
		}
		return ordered[i].PackID > ordered[j].PackID
	})
	state.HostKey, state.Hostname, state.Platform = ordered[0].HostKey, ordered[0].Hostname, ordered[0].Platform
	state.AsOf = ordered[0].FinishedAt
	// Group observations per query, newest first, keeping only comparable
	// snapshots for the differential while remembering the newest overall.
	byQuery := map[string][]observationWithRun{}
	for _, run := range ordered {
		observations, _, err := Observe(pack, run, now)
		if err != nil {
			// A run that does not reconcile against the pack revision is
			// ignored for projection rather than partially trusted.
			continue
		}
		for _, observation := range observations {
			byQuery[observation.QueryID] = append(byQuery[observation.QueryID], observationWithRun{run: run, observation: observation})
		}
	}
	for _, query := range pack.List {
		history := byQuery[query.ID]
		entry := HostQueryState{QueryID: query.ID, Key: query.Key, Drift: []string{}}
		if len(history) == 0 {
			state.Absent = append(state.Absent, query.ID)
			entry.State = "absent"
			state.Queries = append(state.Queries, entry)
			continue
		}
		newest := history[0].observation
		entry.State, entry.Answered = newest.State, newest.Answered
		entry.KeyReady = newest.KeyReady
		entry.ObservedAt, entry.ExpiresAt = newest.ObservedAt, newest.ExpiresAt
		entry.Fresh, entry.Stale = newest.Fresh, newest.Stale
		entry.RowCount = newest.RowCount
		entry.Drift = newest.Drift
		if entry.Drift == nil {
			entry.Drift = []string{}
		}
		// Find the newest earlier snapshot that is itself comparable, so a
		// differential is computed between two trustworthy observations.
		var earlier *Observation
		for _, candidate := range history[1:] {
			if comparable(candidate.observation) == "" {
				value := candidate.observation
				earlier = &value
				break
			}
		}
		if earlier == nil {
			result := Differential{QueryID: query.ID, Key: query.Key, Added: []string{}, Removed: []string{}, Changed: []RowChange{},
				Limitations: "No earlier comparable snapshot exists, so nothing can be said about additions or removals."}
			if len(history) == 1 {
				result.Reason = ReasonNoEarlier
			} else {
				result.Reason = comparable(newest)
				if result.Reason == "" {
					result.Reason = ReasonNoEarlier
				}
			}
			entry.Differential = &result
			state.Queries = append(state.Queries, entry)
			continue
		}
		result := Compare(query, *earlier, newest)
		entry.Differential = &result
		state.Queries = append(state.Queries, entry)
	}
	if state.AsOf != "" {
		if asOf, err := time.Parse(time.RFC3339, state.AsOf); err != nil || now.Sub(asOf) > freshness {
			state.Stale = true
		}
	}
	return state, nil
}

// duplicateKeys reports whether the declared key column repeats a value inside
// one result. A repeated key cannot identify a row, so such a result is never
// key-ready.
func duplicateKeys(result Result, key string) bool {
	columnIndex := -1
	for i, column := range result.Columns {
		if strings.EqualFold(column, key) {
			columnIndex = i
		}
	}
	if columnIndex < 0 {
		return true
	}
	seen := map[string]bool{}
	for _, row := range result.Rows {
		if columnIndex >= len(row) {
			return true
		}
		if row[columnIndex] == "" || seen[row[columnIndex]] {
			return true
		}
		seen[row[columnIndex]] = true
	}
	return false
}
