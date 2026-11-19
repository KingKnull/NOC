// Package endpoint reconciles approved ARP/FDB endpoint observations into
// identity candidates with aging and multi-interface ambiguity preserved.
//
// The reconciliation is a pure, deterministic join over retained observation
// evidence. It never mutates observation clocks, never merges bindings that
// are not identical, and never lets a stale observation establish live
// presence: a candidate's presence is "recent" only when its freshest joined
// evidence lies inside the caller's freshness window, and stays "stale"
// otherwise. Absence of candidates can never establish absence of endpoints.
package endpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"time"
)

// Observation is one retained ARP or FDB endpoint observation exactly as the
// device reported it, with its evidence clock and provenance. SourceRowID is
// unique within the reporting agent's table; the pair (Agent, SourceRowID)
// identifies one source row.
type Observation struct {
	TableSource string    // "arp" or "fdb"
	SourceRowID string    // unique per source row within the agent, <= 128 chars
	Agent       string    // reporting agent target, 1-64 chars (its table namespace)
	IfIndex     int64     // source-table index: ARP ifIndex or FDB bridge port
	IfName      string    // resolved only; "" = unresolved, never invented
	Network     string    // ARP network address; must be empty for FDB
	Physical    string    // 17-char lowercase colon MAC
	ObservedAt  time.Time // evidence clock, carried verbatim
	RunID       string
	PlanID      string
	ConnectorID string
}

// Evidence is one joined source row behind a candidate, keeping its own clock
// so the join can never freshen stale evidence.
type Evidence struct {
	TableSource string
	SourceRowID string
	Agent       string
	ObservedAt  time.Time
	RunID       string
	PlanID      string
	ConnectorID string
}

// Candidate is one identity binding: a physical address on one interface
// binding, with the identity-pair evidence joined behind it. Candidates with
// the same physical address on different interface bindings stay distinct so
// multi-interface ambiguity is preserved exactly as observed.
type Candidate struct {
	// SourceID is a stable identifier of the binding identity
	// (agent, physical, if_index, if_name), unique per candidate.
	SourceID         string
	Physical         string
	Agent            string   // reporting agent whose table namespace binds IfIndex
	TableSources     []string // sorted distinct sources joined behind the binding
	NetworkAddresses []string // sorted distinct ARP addresses on this binding
	IfIndex          int64
	IfName           string
	ObservedAt       time.Time // freshest joined evidence
	OldestEvidenceAt time.Time // oldest joined evidence
	Presence         string    // "recent" or "stale"; never "live"
	AmbiguityGroup   string    // physical address shared across bindings and agents
	Evidence         []Evidence
}

// ErrInvalidObservation reports a wrong-shaped observation. Reconciliation
// fails closed: invalid evidence is an error, never coerced into a candidate.
var ErrInvalidObservation = errors.New("invalid endpoint observation")

const (
	PresenceRecent = "recent"
	PresenceStale  = "stale"
)

// Validate checks one observation strictly. Empty IfName is allowed (the
// value is resolved-only); every other field must be exactly shaped.
func (o Observation) Validate() error {
	if o.TableSource != "arp" && o.TableSource != "fdb" {
		return ErrInvalidObservation
	}
	if o.SourceRowID == "" || len(o.SourceRowID) > 128 {
		return ErrInvalidObservation
	}
	if o.Agent == "" || len(o.Agent) > 64 {
		return ErrInvalidObservation
	}
	if o.IfIndex < 1 {
		return ErrInvalidObservation
	}
	if len(o.IfName) > 255 {
		return ErrInvalidObservation
	}
	if !validPhysical(o.Physical) {
		return ErrInvalidObservation
	}
	if o.ObservedAt.IsZero() {
		return ErrInvalidObservation
	}
	if o.TableSource == "arp" {
		if o.Network == "" || len(o.Network) > 45 {
			return ErrInvalidObservation
		}
	} else if o.Network != "" {
		return ErrInvalidObservation
	}
	return nil
}

func validPhysical(value string) bool {
	if len(value) != 17 {
		return false
	}
	for i := 0; i < 17; i++ {
		c := value[i]
		if i%3 == 2 {
			if c != ':' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// bindingKey identifies one interface binding within the reporting agent's
// table namespace. Rows that differ in any part of the identity never merge;
// their shared physical address keeps them in one ambiguity group instead,
// across interfaces and across agents.
func bindingKey(o Observation) string {
	return o.Agent + "\x00" + o.Physical + "\x00" + strconv.FormatInt(o.IfIndex, 10) + "\x00" + o.IfName
}

// sourceID derives the stable candidate identifier from the binding identity.
func sourceID(o Observation) string {
	sum := sha256.Sum256([]byte(bindingKey(o)))
	return "snmp-epc-" + hex.EncodeToString(sum[:])[:32]
}

// Join reconciles validated observations into identity candidates at the
// reference clock, classifying presence against freshWindow. Bindings join
// only within one agent's table namespace (ifIndex namespaces are per
// device); the shared physical address keeps agents' bindings in one
// ambiguity group instead of merging them. The result is deterministic:
// candidates are ordered by binding identity and each candidate's evidence
// and address sets are sorted. Duplicate (agent, source row) pairs are an
// error: retained evidence is idempotent per source row, and the join must
// never double-count it.
func Join(observations []Observation, ref time.Time, freshWindow time.Duration) ([]Candidate, error) {
	if freshWindow <= 0 {
		return nil, ErrInvalidObservation
	}
	seenRows := make(map[string]bool, len(observations))
	groups := make(map[string][]Observation)
	for _, o := range observations {
		if err := o.Validate(); err != nil {
			return nil, err
		}
		rowKey := o.Agent + "\x00" + o.SourceRowID
		if seenRows[rowKey] {
			return nil, ErrInvalidObservation
		}
		seenRows[rowKey] = true
		groups[bindingKey(o)] = append(groups[bindingKey(o)], o)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	candidates := make([]Candidate, 0, len(keys))
	for _, key := range keys {
		rows := groups[key]
		sort.Slice(rows, func(i, j int) bool { return rows[i].SourceRowID < rows[j].SourceRowID })
		first := rows[0]
		candidate := Candidate{
			SourceID:       sourceID(first),
			Physical:       first.Physical,
			Agent:          first.Agent,
			IfIndex:        first.IfIndex,
			IfName:         first.IfName,
			AmbiguityGroup: first.Physical,
		}
		sources, addresses := map[string]bool{}, map[string]bool{}
		candidate.ObservedAt, candidate.OldestEvidenceAt = rows[0].ObservedAt, rows[0].ObservedAt
		for _, o := range rows {
			sources[o.TableSource] = true
			if o.TableSource == "arp" {
				addresses[o.Network] = true
			}
			if o.ObservedAt.After(candidate.ObservedAt) {
				candidate.ObservedAt = o.ObservedAt
			}
			if o.ObservedAt.Before(candidate.OldestEvidenceAt) {
				candidate.OldestEvidenceAt = o.ObservedAt
			}
			candidate.Evidence = append(candidate.Evidence, Evidence{
				TableSource: o.TableSource, SourceRowID: o.SourceRowID,
				Agent: o.Agent, ObservedAt: o.ObservedAt, RunID: o.RunID,
				PlanID: o.PlanID, ConnectorID: o.ConnectorID,
			})
		}
		for source := range sources {
			candidate.TableSources = append(candidate.TableSources, source)
		}
		sort.Strings(candidate.TableSources)
		for address := range addresses {
			candidate.NetworkAddresses = append(candidate.NetworkAddresses, address)
		}
		sort.Strings(candidate.NetworkAddresses)
		// Stale evidence cannot establish live presence: only the freshest
		// joined clock inside the window makes the binding "recent", and the
		// classification is bounded by the caller's window, never absolute.
		if ref.Sub(candidate.ObservedAt) <= freshWindow && !candidate.ObservedAt.After(ref) {
			candidate.Presence = PresenceRecent
		} else {
			candidate.Presence = PresenceStale
		}
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

// Binding is one interface-level identity inside a group: a single
// reconciled candidate with its per-binding presence and verbatim clocks.
type Binding struct {
	SourceID         string
	Agent            string
	TableSources     []string
	NetworkAddresses []string
	IfIndex          int64
	IfName           string
	ObservedAt       time.Time
	OldestEvidenceAt time.Time
	Presence         string // "recent" or "stale"; never "live"
}

// Group is one physical endpoint identity aggregated across its interface
// bindings: all candidates sharing an AmbiguityGroup. A group is a view of
// evidence only, never adopted inventory, and its presence is conservative:
// "recent" only when at least one member binding is recent within the same
// window the candidates were classified under; a group of only stale
// bindings is stale and can never establish live presence.
type Group struct {
	GroupID          string // stable identity derived from the physical address
	Physical         string
	NetworkAddresses []string  // sorted union across bindings
	TableSources     []string  // sorted union across bindings
	Bindings         []Binding // sorted by agent, if_index, source_id
	ObservedAt       time.Time // freshest clock across the group
	OldestEvidenceAt time.Time // oldest clock across the group
	Presence         string
	BindingCount     int
	AgentCount       int
}

func groupID(physical string) string {
	sum := sha256.Sum256([]byte(physical))
	return "snmp-epg-" + hex.EncodeToString(sum[:])[:32]
}

// GroupBy aggregates reconciled candidates into identity groups. It fails
// closed on wrong-shaped candidates and never merges across physical
// identities; ordering is deterministic.
func GroupBy(candidates []Candidate) ([]Group, error) {
	order := []string{}
	byPhysical := map[string][]Binding{}
	freshest := map[string]time.Time{}
	oldest := map[string]time.Time{}
	for _, c := range candidates {
		if c.SourceID == "" || c.Physical == "" || c.AmbiguityGroup == "" {
			return nil, ErrInvalidObservation
		}
		if c.Presence != PresenceRecent && c.Presence != PresenceStale {
			return nil, ErrInvalidObservation
		}
		if !validPhysical(c.Physical) || !validPhysical(c.AmbiguityGroup) {
			return nil, ErrInvalidObservation
		}
		if _, seen := byPhysical[c.AmbiguityGroup]; !seen {
			order = append(order, c.AmbiguityGroup)
		}
		byPhysical[c.AmbiguityGroup] = append(byPhysical[c.AmbiguityGroup], Binding{
			SourceID: c.SourceID, Agent: c.Agent, TableSources: c.TableSources,
			NetworkAddresses: c.NetworkAddresses, IfIndex: c.IfIndex, IfName: c.IfName,
			ObservedAt: c.ObservedAt, OldestEvidenceAt: c.OldestEvidenceAt, Presence: c.Presence,
		})
		if at, ok := freshest[c.AmbiguityGroup]; !ok || c.ObservedAt.After(at) {
			freshest[c.AmbiguityGroup] = c.ObservedAt
		}
		if at, ok := oldest[c.AmbiguityGroup]; !ok || c.OldestEvidenceAt.Before(at) {
			oldest[c.AmbiguityGroup] = c.OldestEvidenceAt
		}
	}
	groups := make([]Group, 0, len(order))
	for _, physical := range order {
		bindings := byPhysical[physical]
		sort.Slice(bindings, func(i, j int) bool {
			if bindings[i].Agent != bindings[j].Agent {
				return bindings[i].Agent < bindings[j].Agent
			}
			if bindings[i].IfIndex != bindings[j].IfIndex {
				return bindings[i].IfIndex < bindings[j].IfIndex
			}
			return bindings[i].SourceID < bindings[j].SourceID
		})
		addresses, sources, agents := map[string]bool{}, map[string]bool{}, map[string]bool{}
		presence := PresenceStale
		for _, b := range bindings {
			for _, a := range b.NetworkAddresses {
				addresses[a] = true
			}
			for _, s := range b.TableSources {
				sources[s] = true
			}
			agents[b.Agent] = true
			if b.Presence == PresenceRecent {
				presence = PresenceRecent
			}
		}
		groups = append(groups, Group{
			GroupID: groupID(physical), Physical: physical,
			NetworkAddresses: sortedKeys(addresses), TableSources: sortedKeys(sources),
			Bindings: bindings, ObservedAt: freshest[physical], OldestEvidenceAt: oldest[physical],
			Presence: presence, BindingCount: len(bindings), AgentCount: len(agents),
		})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].GroupID < groups[j].GroupID })
	return groups, nil
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
