// Package topology models reported neighbor evidence. It does not infer cables,
// interface indexes, device availability or identity from names/addresses.
package topology

import (
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid bounded neighbor evidence")
var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Identity struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func (i Identity) Key() string { return i.Kind + ":" + i.Value }
func (i Identity) Validate(chassis bool) error {
	if strings.TrimSpace(i.Value) == "" || len(i.Value) > 256 || !utf8.ValidString(i.Value) || strings.IndexFunc(i.Value, unicode.IsControl) >= 0 {
		return ErrInvalid
	}
	switch i.Kind {
	case "mac":
		m, e := net.ParseMAC(i.Value)
		if e != nil || len(m) != 6 || m.String() != i.Value {
			return ErrInvalid
		}
	case "network_address":
		if net.ParseIP(i.Value) == nil {
			return ErrInvalid
		}
	case "local", "chassis_component":
	case "interface_name", "interface_alias", "port_component":
		if chassis {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

type Definition struct {
	SchemaVersion            int        `json:"schema_version"`
	ConnectorID              string     `json:"connector_id"`
	ObserverAssetID          string     `json:"observer_asset_id"`
	Site                     string     `json:"site"`
	LocalChassis             []Identity `json:"local_chassis"`
	Protocols                []string   `json:"protocols"`
	FreshnessSeconds         int        `json:"freshness_seconds"`
	MaxObservationAgeSeconds int        `json:"max_observation_age_seconds"`
}

func (d Definition) Validate() error {
	if d.SchemaVersion != 1 || !uuid.MatchString(d.ConnectorID) || !uuid.MatchString(d.ObserverAssetID) || strings.TrimSpace(d.Site) == "" || len(d.Site) > 128 || strings.IndexFunc(d.Site, unicode.IsControl) >= 0 || len(d.LocalChassis) < 1 || len(d.LocalChassis) > 8 || len(d.Protocols) < 1 || len(d.Protocols) > 2 || d.FreshnessSeconds < 1 || d.FreshnessSeconds > 86400 || d.MaxObservationAgeSeconds < 1 || d.MaxObservationAgeSeconds > 86400 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, i := range d.LocalChassis {
		if i.Validate(true) != nil || seen[i.Key()] {
			return ErrInvalid
		}
		seen[i.Key()] = true
	}
	seen = map[string]bool{}
	for _, p := range d.Protocols {
		if (p != "lldp" && p != "cdp") || seen[p] {
			return ErrInvalid
		}
		seen[p] = true
	}
	return nil
}

type Observation struct {
	SourceRowID   string   `json:"source_row_id"`
	Protocol      string   `json:"protocol"`
	LocalChassis  Identity `json:"local_chassis"`
	LocalPort     Identity `json:"local_port"`
	RemoteChassis Identity `json:"remote_chassis"`
	RemotePort    Identity `json:"remote_port"`
	TTLSeconds    *int     `json:"ttl_seconds,omitempty"`
	AgeSeconds    *int     `json:"age_seconds,omitempty"`
}
type Batch struct {
	SchemaVersion int           `json:"schema_version"`
	BatchID       string        `json:"batch_id"`
	ProfileHash   string        `json:"profile_hash"`
	ObservedAt    time.Time     `json:"observed_at"`
	Complete      bool          `json:"complete"`
	Observations  []Observation `json:"observations"`
}

func (b Batch) Validate(d Definition, now time.Time) error {
	if d.Validate() != nil || b.SchemaVersion != 1 || !uuid.MatchString(b.BatchID) || !digest.MatchString(b.ProfileHash) || b.ObservedAt.IsZero() || b.ObservedAt.After(now.Add(30*time.Second)) || b.ObservedAt.Before(now.Add(-time.Duration(d.MaxObservationAgeSeconds)*time.Second)) || b.Observations == nil || len(b.Observations) > 100 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	aliases := map[string]bool{}
	for _, i := range d.LocalChassis {
		aliases[i.Key()] = true
	}
	protocols := map[string]bool{}
	for _, p := range d.Protocols {
		protocols[p] = true
	}
	for _, o := range b.Observations {
		if strings.TrimSpace(o.SourceRowID) == "" || len(o.SourceRowID) > 128 || strings.IndexFunc(o.SourceRowID, unicode.IsControl) >= 0 || !utf8.ValidString(o.SourceRowID) || seen[o.SourceRowID] || !protocols[o.Protocol] || !aliases[o.LocalChassis.Key()] || o.LocalChassis.Validate(true) != nil || o.RemoteChassis.Validate(true) != nil || o.LocalPort.Validate(false) != nil || o.RemotePort.Validate(false) != nil {
			return ErrInvalid
		}
		seen[o.SourceRowID] = true
		for _, n := range []*int{o.TTLSeconds, o.AgeSeconds} {
			if n != nil && (*n < 0 || *n > 604800) {
				return ErrInvalid
			}
		}
	}
	return nil
}

type Evidence struct {
	BatchID     string `json:"batch_id"`
	ItemOrdinal int    `json:"item_ordinal"`
}
type Report struct {
	ID, ObserverAssetID, RemoteAssetID, Resolution string
	Observation                                    Observation
	Evidence                                       Evidence
	ObservedAt, ReceivedAt                         time.Time
	Complete                                       bool
	FreshnessSeconds                               int
}
type Link struct {
	ID            string    `json:"id"`
	LocalNodeID   string    `json:"local_node_id"`
	RemoteNodeID  string    `json:"remote_node_id"`
	Protocol      string    `json:"protocol"`
	LocalPort     Identity  `json:"local_port"`
	RemotePort    Identity  `json:"remote_port"`
	RemoteChassis Identity  `json:"remote_chassis"`
	RelationState string    `json:"relation_state"`
	Freshness     string    `json:"freshness"`
	Complete      bool      `json:"complete"`
	ObservedAt    time.Time `json:"observed_at"`
	ReceivedAt    time.Time `json:"received_at"`
	TTLSeconds    *int      `json:"ttl_seconds,omitempty"`
	AgeSeconds    *int      `json:"age_seconds,omitempty"`
	Evidence      Evidence  `json:"evidence"`
	Corroboration *Evidence `json:"corroboration,omitempty"`
	Resolution    string    `json:"resolution"`
}

func Freshness(r Report, at time.Time) string {
	elapsed := at.Sub(r.ObservedAt)
	if elapsed < 0 {
		return "unknown"
	}
	if elapsed > time.Duration(r.FreshnessSeconds)*time.Second {
		return "stale"
	}
	if r.Observation.TTLSeconds == nil || r.Observation.AgeSeconds == nil {
		return "unknown"
	}
	if elapsed+time.Duration(*r.Observation.AgeSeconds)*time.Second >= time.Duration(*r.Observation.TTLSeconds)*time.Second {
		return "stale"
	}
	return "fresh"
}

// Reconcile uses typed endpoint and port identities only. All input reports must
// already be scoped to current source and both endpoint authority by the caller.
func Reconcile(reports []Report, at time.Time) []Link {
	sort.Slice(reports, func(i, j int) bool { return reports[i].ID < reports[j].ID })
	out := make([]Link, 0, len(reports))
	for _, r := range reports {
		o := r.Observation
		l := Link{ID: r.ID, LocalNodeID: r.ObserverAssetID, RemoteNodeID: r.RemoteAssetID, Protocol: o.Protocol, LocalPort: o.LocalPort, RemotePort: o.RemotePort, RemoteChassis: o.RemoteChassis, RelationState: "one_sided", Freshness: Freshness(r, at), Complete: r.Complete, ObservedAt: r.ObservedAt, ReceivedAt: r.ReceivedAt, TTLSeconds: o.TTLSeconds, AgeSeconds: o.AgeSeconds, Evidence: r.Evidence, Resolution: r.Resolution}
		if r.Resolution != "resolved" {
			l.RelationState = "unresolved"
			out = append(out, l)
			continue
		}
		for _, s := range reports {
			if s.ID == r.ID || s.Resolution != "resolved" {
				continue
			}
			q := s.Observation
			if r.ObserverAssetID == s.ObserverAssetID && o.LocalPort == q.LocalPort && (r.RemoteAssetID != s.RemoteAssetID || o.RemotePort != q.RemotePort) {
				l.RelationState = "conflict"
				e := s.Evidence
				l.Corroboration = &e
				break
			}
			if r.ObserverAssetID == s.RemoteAssetID && r.RemoteAssetID == s.ObserverAssetID && o.Protocol == q.Protocol {
				localMatch := o.LocalPort == q.RemotePort
				remoteMatch := o.RemotePort == q.LocalPort
				if !localMatch && !remoteMatch {
					continue // Disjoint port pairs can connect the same two assets.
				}
				e := s.Evidence
				l.Corroboration = &e
				if !localMatch || !remoteMatch {
					l.RelationState = "conflict"
					break
				}
				l.RelationState = "reciprocal"
			}
		}
		out = append(out, l)
	}
	return out
}
func Object(v any) map[string]any {
	b, _ := json.Marshal(v)
	var o map[string]any
	_ = json.Unmarshal(b, &o)
	return o
}
