package evidence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"noc.local/platform/internal/topology"
)

// TopologyConnector is the complete signed governance vector, not a connector
// replacement or permission to restore source credentials.
type TopologyConnector struct {
	ConnectorID string   `json:"connector_id"`
	Site        string   `json:"site"`
	State       string   `json:"state"`
	Profiles    []Record `json:"profiles"`
}

type TopologyObserver struct {
	AssetID     string `json:"asset_id"`
	ConnectorID string `json:"connector_id"`
	Site        string `json:"site"`
}

var topologyDefinitionFields = []string{"schema_version", "connector_id", "observer_asset_id", "site", "local_chassis", "protocols", "freshness_seconds", "max_observation_age_seconds"}
var topologyProfileFields = []string{"id", "schema_version", "connector_id", "observer_asset_id", "site", "name", "reason", "local_chassis", "protocols", "freshness_seconds", "max_observation_age_seconds", "profile_hash", "state", "version", "requested_by", "created_at", "history", "approved_by", "approved_at", "revoked_by", "revoked_at"}

// Preserve field presence before typed decoding: null must not erase an
// unsupported schema1 field or stand in for the complete schema2 census.
func (p *Payload) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := Strict(raw, &fields); err != nil {
		return err
	}
	var version int
	if err := json.Unmarshal(fields["schema_version"], &version); err != nil {
		return fmt.Errorf("checkpoint payload schema required")
	}
	census, exists := fields["topology_connectors"]
	if version == 1 && exists {
		return fmt.Errorf("legacy checkpoint cannot contain topology governance field")
	}
	if version == 2 && (!exists || bytes.Equal(bytes.TrimSpace(census), []byte("null"))) {
		return fmt.Errorf("schema2 requires explicit topology connector census")
	}
	type plain Payload
	var decoded plain
	if err := Strict(raw, &decoded); err != nil {
		return err
	}
	*p = Payload(decoded)
	return nil
}

// TopologyRecordCount includes every connector, profile and retained transition.
func TopologyRecordCount(cs *[]TopologyConnector) int {
	if cs == nil {
		return 0
	}
	n := len(*cs)
	for _, c := range *cs {
		n += len(c.Profiles)
		for _, p := range c.Profiles {
			n += len(array(p, "history"))
		}
	}
	return n
}

func topologyText(s string, max int, empty bool) bool {
	return (empty || strings.TrimSpace(s) != "") && len(s) <= max && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validateTopologyPayload(p Payload) error {
	if p.SchemaVersion == 1 {
		if p.TopologyConnectors != nil {
			return fmt.Errorf("legacy checkpoint cannot carry topology governance")
		}
		return nil
	}
	if p.DatabaseSchema < 31 || p.TopologyConnectors == nil || *p.TopologyConnectors == nil {
		return fmt.Errorf("schema2 requires complete explicit topology connector census")
	}
	members := map[string]string{}
	for _, m := range p.Members {
		members[m.UserID] = m.IdentityHash
	}
	return validateTopologyConnectors(*p.TopologyConnectors, members, p.CapturedAt)
}

func validateTopologyConnectors(cs []TopologyConnector, members map[string]string, capturedAt string) error {
	if len(cs) > MaxRecords {
		return fmt.Errorf("topology connector census exceeds complete record bound")
	}
	previous, count := "", 0
	ids := map[string]bool{}
	for _, c := range cs {
		if !UUID.MatchString(c.ConnectorID) || c.ConnectorID <= previous || !topologyText(c.Site, 256, true) || !topologyText(c.State, 128, true) || c.Profiles == nil || len(c.Profiles) > 50 {
			return fmt.Errorf("invalid, duplicate, unsorted or incomplete topology connector census")
		}
		previous = c.ConnectorID
		last := ""
		for _, p := range c.Profiles {
			id := Text(p, "id")
			if !UUID.MatchString(id) || id <= last || ids[id] || Text(p, "connector_id") != c.ConnectorID || Text(p, "site") != c.Site {
				return fmt.Errorf("invalid, duplicate, unsorted or rebound topology profile")
			}
			last, ids[id] = id, true
			if err := validateTopologyProfile(p, members, capturedAt); err != nil {
				return err
			}
			count++
		}
	}
	if count > 1000 {
		return fmt.Errorf("topology workspace profile capacity exceeded")
	}
	return nil
}

func validateTopologyProfile(p Record, members map[string]string, capturedAt string) error {
	if err := checkKeys(p, topologyProfileFields); err != nil {
		return err
	}
	d := Record{}
	for _, key := range topologyDefinitionFields {
		d[key] = p[key]
	}
	raw, err := json.Marshal(d)
	var definition topology.Definition
	if err != nil || Strict(raw, &definition) != nil || definition.Validate() != nil {
		return fmt.Errorf("invalid topology profile immutable definition")
	}
	raw, err = Canonical(definition)
	if err != nil || Hash(raw) != Text(p, "profile_hash") || !integer(p, "version", 1, 3) || !topologyText(Text(p, "name"), 128, false) || !topologyText(Text(p, "reason"), 4000, false) || !clock(Text(p, "created_at")) {
		return fmt.Errorf("topology profile fingerprint, metadata or version differs")
	}
	history := array(p, "history")
	version := Number(p, "version")
	if len(history) != int(version) {
		return fmt.Errorf("topology profile requires complete governance history")
	}
	captured, err := time.Parse(time.RFC3339Nano, capturedAt)
	if err != nil {
		return fmt.Errorf("topology capture clock required")
	}
	var previousClock time.Time
	for i, h := range history {
		if err := checkKeys(h, []string{"action", "actor_id", "at", "reason"}); err != nil {
			return err
		}
		actor := Text(h, "actor_id")
		if !UUID.MatchString(actor) || !digestPattern.MatchString(members[actor]) || !clock(Text(h, "at")) || !topologyText(Text(h, "reason"), 4000, false) {
			return fmt.Errorf("topology historical actor/time/reason evidence missing")
		}
		at, err := time.Parse(time.RFC3339Nano, Text(h, "at"))
		if err != nil || at.After(captured) || i > 0 && at.Before(previousClock) {
			return fmt.Errorf("topology governance chronology exceeds capture or regresses")
		}
		previousClock = at
		if i == 0 {
			if Text(h, "action") != "proposed" || actor != Text(p, "requested_by") || Text(h, "at") != Text(p, "created_at") || Text(h, "reason") != Text(p, "reason") {
				return fmt.Errorf("topology proposal history differs")
			}
			continue
		}
		action := Text(h, "action")
		if action == "approved" && i == 1 && actor != Text(p, "requested_by") && actor == Text(p, "approved_by") && Text(h, "at") == Text(p, "approved_at") {
			continue
		}
		if action == "revoked" && i == len(history)-1 && actor == Text(p, "revoked_by") && Text(h, "at") == Text(p, "revoked_at") {
			continue
		}
		return fmt.Errorf("topology governance transition or independent approval differs")
	}
	state := Text(p, "state")
	if state != Text(history[len(history)-1], "action") || state == "proposed" && version != 1 || version == 3 && Text(history[1], "action") != "approved" {
		return fmt.Errorf("topology current state contradicts retained history")
	}
	approved := version >= 2 && Text(history[1], "action") == "approved"
	for _, field := range []string{"approved_by", "approved_at"} {
		_, exists := p[field]
		if exists != approved {
			return fmt.Errorf("topology approval metadata differs from history")
		}
	}
	for _, field := range []string{"revoked_by", "revoked_at"} {
		_, exists := p[field]
		if exists != (state == "revoked") {
			return fmt.Errorf("topology revocation metadata differs from history")
		}
	}
	return nil
}

func canonicalEqual(a, b any) bool {
	x, e1 := Canonical(a)
	y, e2 := Canonical(b)
	return e1 == nil && e2 == nil && string(x) == string(y)
}

// TopologyProfilesEqual compares already ID-sorted complete profile vectors.
func TopologyProfilesEqual(a, b []Record) bool { return canonicalEqual(a, b) }

// TopologyGovernanceEqual includes the complete connector/site/state census.
func TopologyGovernanceEqual(a, b []TopologyConnector) bool { return canonicalEqual(a, b) }

func topologyExtends(signed, old Record) bool {
	mutable := map[string]bool{"state": true, "version": true, "history": true, "approved_by": true, "approved_at": true, "revoked_by": true, "revoked_at": true}
	a, b := Record{}, Record{}
	for k, v := range signed {
		if !mutable[k] {
			a[k] = v
		}
	}
	for k, v := range old {
		if !mutable[k] {
			b[k] = v
		}
	}
	if !canonicalEqual(a, b) || Number(old, "version") >= Number(signed, "version") {
		return false
	}
	sh, oh := array(signed, "history"), array(old, "history")
	if len(oh) > len(sh) || !canonicalEqual(sh[:len(oh)], oh) {
		return false
	}
	for _, key := range []string{"approved_by", "approved_at", "revoked_by", "revoked_at"} {
		if oldValue, exists := old[key]; exists && !canonicalEqual(oldValue, signed[key]) {
			return false
		}
	}
	return Text(old, "state") != "revoked"
}

func planTopology(p Payload, t Target, out *Plan) error {
	if p.SchemaVersion == 1 {
		for _, c := range t.TopologyConnectors {
			if len(c.Profiles) != 0 {
				out.Blockers = append(out.Blockers, "legacy_checkpoint_lacks_topology_governance")
				break
			}
		}
		return nil
	}
	if t.TopologyConnectors == nil {
		return fmt.Errorf("complete actual topology connector census required")
	}
	members := map[string]string{}
	for _, m := range p.Members {
		members[m.UserID] = m.IdentityHash
	}
	if err := validateTopologyConnectors(t.TopologyConnectors, members, p.CapturedAt); err != nil {
		return err
	}
	sources, targets := map[string]TopologyConnector{}, map[string]TopologyConnector{}
	for _, c := range *p.TopologyConnectors {
		sources[c.ConnectorID] = c
	}
	for _, c := range t.TopologyConnectors {
		targets[c.ConnectorID] = c
		if _, exists := sources[c.ConnectorID]; !exists {
			out.Blockers = append(out.Blockers, "uncaptured_topology_connector:"+c.ConnectorID)
		}
	}
	actors := map[string]string{}
	for _, m := range t.Members {
		actors[m.UserID] = m.IdentityHash
	}
	observers := map[string]TopologyObserver{}
	for _, o := range t.TopologyObservers {
		if !UUID.MatchString(o.AssetID) || !UUID.MatchString(o.ConnectorID) {
			return fmt.Errorf("invalid actual topology observer binding")
		}
		if _, exists := observers[o.AssetID]; exists {
			return fmt.Errorf("duplicate actual topology observer binding")
		}
		observers[o.AssetID] = o
	}
	for _, s := range *p.TopologyConnectors {
		c, exists := targets[s.ConnectorID]
		if !exists {
			out.Blockers = append(out.Blockers, "signed_topology_connector_missing:"+s.ConnectorID)
			continue
		}
		if c.Site != s.Site || c.State != s.State {
			out.Blockers = append(out.Blockers, "topology_connector_binding_differs:"+s.ConnectorID)
		}
		profiles := map[string]Record{}
		for _, profile := range s.Profiles {
			profiles[Text(profile, "id")] = profile
		}
		old := map[string]Record{}
		for _, profile := range c.Profiles {
			id := Text(profile, "id")
			old[id] = profile
			if profiles[id] == nil {
				out.Blockers = append(out.Blockers, "uncaptured_topology_profile:"+id)
			}
		}
		for _, profile := range s.Profiles {
			id := Text(profile, "id")
			o, exists := observers[Text(profile, "observer_asset_id")]
			if !exists || o.ConnectorID != s.ConnectorID || o.Site != Text(profile, "site") {
				out.Blockers = append(out.Blockers, "topology_observer_binding_differs:"+id)
			}
			for _, h := range array(profile, "history") {
				actor := Text(h, "actor_id")
				if actors[actor] != members[actor] {
					out.Blockers = append(out.Blockers, "topology_historical_actor_identity_differs:"+actor)
				}
			}
			previous := old[id]
			if previous == nil {
				out.Actions = append(out.Actions, Action{Kind: "import_topology_profile", ID: id, ConnectorID: s.ConnectorID})
			} else if Number(previous, "version") > Number(profile, "version") {
				out.Blockers = append(out.Blockers, "topology_profile_target_is_newer:"+id)
			} else if Number(previous, "version") == Number(profile, "version") {
				if !canonicalEqual(previous, profile) {
					out.Blockers = append(out.Blockers, "topology_profile_same_version_differs:"+id)
				}
			} else if !topologyExtends(profile, previous) {
				out.Blockers = append(out.Blockers, "topology_profile_immutable_or_history_differs:"+id)
			} else {
				out.Actions = append(out.Actions, Action{Kind: "import_topology_profile", ID: id, ConnectorID: s.ConnectorID})
			}
		}
	}
	return nil
}

func reconciledTopology(p Payload, t Target) error {
	plan := Plan{Actions: []Action{}, Blockers: []string{}}
	if err := planTopology(p, t, &plan); err != nil {
		return err
	}
	if len(plan.Blockers) != 0 || len(plan.Actions) != 0 || p.SchemaVersion == 2 && !TopologyGovernanceEqual(*p.TopologyConnectors, t.TopologyConnectors) {
		return fmt.Errorf("current topology governance/dependencies are not exactly reconciled")
	}
	return nil
}
