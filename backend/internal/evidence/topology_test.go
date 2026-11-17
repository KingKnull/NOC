package evidence

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/topology"
)

func topologyPayload(t *testing.T, version int) Payload {
	t.Helper()
	p := fixturePayload(t)
	p.SchemaVersion, p.DatabaseSchema = 2, dbschema.Current
	d := topology.Definition{SchemaVersion: 1, ConnectorID: eid(6), ObserverAssetID: eid(12), Site: "Site <A>&\u2028", LocalChassis: []topology.Identity{{Kind: "local", Value: "typed<&>\u2029"}}, Protocols: []string{"lldp"}, FreshnessSeconds: 30, MaxObservationAgeSeconds: 60}
	raw, _ := Canonical(d)
	profile := Record(topology.Object(d))
	profile["id"], profile["name"], profile["reason"], profile["profile_hash"] = eid(13), "Observed neighbor source", "Independent reviewed source", Hash(raw)
	profile["requested_by"], profile["created_at"], profile["state"], profile["version"] = eid(1), p.CapturedAt, "proposed", version
	history := []Record{{"action": "proposed", "actor_id": eid(1), "at": p.CapturedAt, "reason": profile["reason"]}}
	if version >= 2 {
		profile["state"], profile["approved_by"], profile["approved_at"] = "approved", eid(2), p.CapturedAt
		history = append(history, Record{"action": "approved", "actor_id": eid(2), "at": p.CapturedAt, "reason": "Independent approval"})
	}
	if version == 3 {
		profile["state"], profile["revoked_by"], profile["revoked_at"] = "revoked", eid(1), p.CapturedAt
		history = append(history, Record{"action": "revoked", "actor_id": eid(1), "at": p.CapturedAt, "reason": "Disable this authority"})
	}
	profile["history"] = history
	cs := []TopologyConnector{{ConnectorID: eid(6), Site: d.Site, State: "healthy", Profiles: []Record{profile}}, {ConnectorID: eid(14), Site: "", State: "", Profiles: []Record{}}}
	p.TopologyConnectors = &cs
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func sealTopology(t *testing.T, p Payload) Verified {
	t.Helper()
	s, err := NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	at, _ := time.Parse(time.RFC3339Nano, p.CapturedAt)
	raw, err := Seal(s, key, at)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Verify(raw, key.Public().(ed25519.PublicKey), Hash(raw), at)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func topologyTarget(t *testing.T, p Payload) Target {
	t.Helper()
	target := targetFixture(sealTopology(t, p))
	target.DatabaseSchema, target.Members = dbschema.Current, append([]Member{}, p.Members...)
	target.TopologyConnectors = *clonedPayload(t, p).TopologyConnectors
	profile := target.TopologyConnectors[0].Profiles[0]
	target.TopologyObservers = []TopologyObserver{{AssetID: Text(profile, "observer_asset_id"), ConnectorID: eid(6), Site: Text(profile, "site")}}
	return target
}

func TestTopologyCheckpointStrictCompleteGovernanceAndLegacyBytes(t *testing.T) {
	// Frozen outside the Go signer, with the historical payload/envelope schema.
	// Byte identity, canonical payload hash and signature must survive schema2.
	frozen, err := os.ReadFile("testdata/legacy_topology_free_checkpoint.json")
	if err != nil {
		t.Fatal(err)
	}
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	frozenHash := "ec21fd5d7d536fe4c83bc07dab68ea67b45e405772fac4ba2c745b75b98d533d"
	verified, err := Verify(frozen, key.Public().(ed25519.PublicKey), frozenHash, time.Now())
	if err != nil || verified.PayloadSHA256 != "f0b5d5cc786b821fbdefd2b1de49170b01590b729ddd572b9dccf38be755ad2c" {
		t.Fatal("historical signature/canonical bytes changed", err)
	}
	retained, err := verified.AuthenticatedCheckpoint()
	if err != nil || string(retained) != string(frozen) {
		t.Fatal("historical bytes were rewritten", err)
	}
	legacy := fixturePayload(t)
	raw, _ := Canonical(legacy)
	if strings.Contains(string(raw), "topology") {
		t.Fatal("historical canonical payload acquired new fields")
	}
	old := sealTopology(t, legacy)
	exact, err := old.AuthenticatedCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = old.AuthenticatedCheckpoint(); err != nil || Hash(exact) != old.EnvelopeSHA256 {
		t.Fatal("legacy signed bytes changed", err)
	}
	for version := 1; version <= 3; version++ {
		p := topologyPayload(t, version)
		v := sealTopology(t, p)
		if !TopologyGovernanceEqual(*p.TopologyConnectors, *v.Payload.TopologyConnectors) {
			t.Fatal("governance changed in signed roundtrip")
		}
	}
	p := topologyPayload(t, 1)
	cs := []TopologyConnector{}
	p.TopologyConnectors = &cs
	if p.Validate() != nil {
		t.Fatal("explicit empty complete census rejected")
	}
	for _, value := range []string{"null", "[]"} {
		legacyRaw, _ := json.Marshal(legacy)
		legacyRaw = []byte(strings.TrimSuffix(string(legacyRaw), "}") + `,"topology_connectors":` + value + `}`)
		var parsed Payload
		if err := Strict(legacyRaw, &parsed); err == nil && parsed.Validate() == nil {
			t.Fatal("schema1 accepted governance field")
		}
	}
}

func TestTopologyCheckpointRejectsOmissionsAmbiguityAndForgedHistory(t *testing.T) {
	cases := map[string]func(*Payload){
		"missing census":      func(p *Payload) { p.TopologyConnectors = nil },
		"null census":         func(p *Payload) { var cs []TopologyConnector; p.TopologyConnectors = &cs },
		"old database schema": func(p *Payload) { p.DatabaseSchema = 30 },
		"duplicate connector": func(p *Payload) { cs := *p.TopologyConnectors; cs[1] = cs[0] },
		"unsorted connector":  func(p *Payload) { cs := *p.TopologyConnectors; cs[0], cs[1] = cs[1], cs[0] },
		"null profiles":       func(p *Payload) { (*p.TopologyConnectors)[1].Profiles = nil },
		"duplicate profile":   func(p *Payload) { c := &(*p.TopologyConnectors)[0]; c.Profiles = append(c.Profiles, c.Profiles[0]) },
		"definition mutation": func(p *Payload) { (*p.TopologyConnectors)[0].Profiles[0]["freshness_seconds"] = 31 },
		"fractional version":  func(p *Payload) { (*p.TopologyConnectors)[0].Profiles[0]["version"] = json.Number("3.5") },
		"unknown secret":      func(p *Payload) { (*p.TopologyConnectors)[0].Profiles[0]["credential_token"] = "secret" },
		"history gap": func(p *Payload) {
			profile := (*p.TopologyConnectors)[0].Profiles[0]
			profile["history"] = array(profile, "history")[:2]
		},
		"missing actor": func(p *Payload) { p.Members = p.Members[:1] },
		"self approval": func(p *Payload) {
			profile := (*p.TopologyConnectors)[0].Profiles[0]
			profile["approved_by"] = eid(1)
			h := array(profile, "history")
			h[1]["actor_id"] = eid(1)
			profile["history"] = h
		},
		"regressed history time": func(p *Payload) {
			profile := (*p.TopologyConnectors)[0].Profiles[0]
			h := array(profile, "history")
			h[1]["at"], profile["approved_at"] = "2026-11-02T12:00:00Z", "2026-11-02T12:00:00Z"
			profile["history"] = h
		},
		"post capture history": func(p *Payload) {
			profile := (*p.TopologyConnectors)[0].Profiles[0]
			h := array(profile, "history")
			h[2]["at"], profile["revoked_at"] = "2026-11-04T12:00:00Z", "2026-11-04T12:00:00Z"
			profile["history"] = h
		},
		"profile source site":    func(p *Payload) { (*p.TopologyConnectors)[0].Site = "Moved" },
		"approval time mismatch": func(p *Payload) { (*p.TopologyConnectors)[0].Profiles[0]["approved_at"] = "2026-11-04T12:00:00Z" },
		"state contradiction":    func(p *Payload) { (*p.TopologyConnectors)[0].Profiles[0]["state"] = "approved" },
		"unknown history field": func(p *Payload) {
			profile := (*p.TopologyConnectors)[0].Profiles[0]
			h := array(profile, "history")
			h[1]["unsigned"] = true
			profile["history"] = h
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			p := topologyPayload(t, 3)
			change(&p)
			if p.Validate() == nil {
				t.Fatal("unsafe checkpoint accepted")
			}
		})
	}
	// Revocation by the requester is permitted; direct proposed→revoked is legal.
	p := topologyPayload(t, 3)
	profile := (*p.TopologyConnectors)[0].Profiles[0]
	h := array(profile, "history")
	profile["history"], profile["version"] = []Record{h[0], h[2]}, 2
	delete(profile, "approved_by")
	delete(profile, "approved_at")
	if err := p.Validate(); err != nil {
		t.Fatal("valid direct revocation rejected", err)
	}
}

func TestTopologyRecoveryCarriesLaterRevocationAndRejectsStaleAuthority(t *testing.T) {
	current := topologyPayload(t, 3)
	v := sealTopology(t, current)
	for version := 1; version <= 3; version++ {
		target := topologyTarget(t, topologyPayload(t, version))
		plan, err := BuildPlan(v, target)
		if err != nil || !plan.Compatible {
			t.Fatal("valid retained prefix refused", version, err, plan)
		}
		imports := 0
		for _, a := range plan.Actions {
			if a.Kind == "import_topology_profile" {
				imports++
			}
		}
		if (version < 3 && imports != 1) || (version == 3 && imports != 0) {
			t.Fatal("profile action census differs", imports)
		}
	}
	stale := sealTopology(t, topologyPayload(t, 2))
	if plan, err := BuildPlan(stale, topologyTarget(t, current)); err == nil && plan.Compatible {
		t.Fatal("stale checkpoint restored revoked observer")
	}
	legacy := fixturePayload(t)
	legacy.DatabaseSchema = dbschema.Current
	if plan, err := BuildPlan(sealTopology(t, legacy), topologyTarget(t, current)); err == nil && plan.Compatible {
		t.Fatal("legacy checkpoint authorized profile-bearing restore")
	}
	missing := topologyTarget(t, current)
	missing.TopologyConnectors[0].Profiles = []Record{}
	if plan, err := BuildPlan(v, missing); err != nil || !plan.Compatible {
		t.Fatal("valid absent profile cannot carry signed governance", err, plan)
	}
}

func TestTopologyRecoveryRejectsBindingIdentityHistoryAndCurrentReviewChanges(t *testing.T) {
	p := topologyPayload(t, 3)
	v := sealTopology(t, p)
	cases := map[string]func(*Target){
		"missing connector": func(t *Target) { t.TopologyConnectors = t.TopologyConnectors[1:] },
		"uncaptured connector": func(t *Target) {
			t.TopologyConnectors = append(t.TopologyConnectors, TopologyConnector{ConnectorID: eid(15), Profiles: []Record{}})
		},
		"source site":                 func(t *Target) { t.TopologyConnectors[0].Site = "Moved" },
		"source state":                func(t *Target) { t.TopologyConnectors[0].State = "disabled" },
		"missing observer":            func(t *Target) { t.TopologyObservers = nil },
		"observer site":               func(t *Target) { t.TopologyObservers[0].Site = "Moved" },
		"observer connector":          func(t *Target) { t.TopologyObservers[0].ConnectorID = eid(14) },
		"actor rebound":               func(t *Target) { t.Members[1].IdentityHash = Hash([]byte("different identity")) },
		"actor missing":               func(t *Target) { t.Members = t.Members[:1] },
		"equal version contradiction": func(t *Target) { t.TopologyConnectors[0].Profiles[0]["name"] = "Changed immutable name" },
		"changed history prefix": func(t *Target) {
			profile := t.TopologyConnectors[0].Profiles[0]
			h := array(profile, "history")
			h[1]["reason"] = "Contradictory signed history"
			profile["history"] = h
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			target := topologyTarget(t, p)
			change(&target)
			plan, err := BuildPlan(v, target)
			if err == nil && plan.Compatible {
				t.Fatal("unsafe target accepted")
			}
			if reconciledTopology(p, target) == nil {
				t.Fatal("current review accepted changed governance")
			}
		})
	}
	target := topologyTarget(t, p)
	if err := reconciledTopology(p, target); err != nil {
		t.Fatal("exact current governance rejected", err)
	}
	// Present permissions are not historical identity; revocation is retained.
	target.Members[1].Active, target.Members[1].Role = false, "viewer"
	if err := reconciledTopology(p, target); err != nil {
		t.Fatal("inactive author lost retained identity provenance", err)
	}
}

func TestTopologyCheckpointBudgetsRequireCompleteBoundedExport(t *testing.T) {
	p := topologyPayload(t, 3)
	base := (*p.TopologyConnectors)[0].Profiles[0]
	profiles := []Record{}
	for i := 0; i < 51; i++ {
		profile := Record{}
		for key, value := range base {
			profile[key] = value
		}
		profile["id"] = eid(100 + i)
		profiles = append(profiles, profile)
	}
	(*p.TopologyConnectors)[0].Profiles = profiles
	if p.Validate() == nil {
		t.Fatal("connector admitted more than fifty retained profiles")
	}
	p = topologyPayload(t, 3)
	connectors := []TopologyConnector{}
	for i := 0; i < 21; i++ {
		c := TopologyConnector{ConnectorID: eid(1000 + i), Site: Text(base, "site"), State: "healthy", Profiles: []Record{}}
		for j := 0; j < 50; j++ {
			profile := Record{}
			for key, value := range base {
				profile[key] = value
			}
			profile["id"], profile["connector_id"] = eid(2000+i*50+j), c.ConnectorID
			d := Record{}
			for _, key := range topologyDefinitionFields {
				d[key] = profile[key]
			}
			raw, _ := Canonical(d)
			profile["profile_hash"] = Hash(raw)
			c.Profiles = append(c.Profiles, profile)
		}
		connectors = append(connectors, c)
	}
	p.TopologyConnectors = &connectors
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "workspace profile capacity") {
		t.Fatal("workspace admitted more than one thousand retained profiles", err)
	}
	connectors = make([]TopologyConnector, MaxRecords)
	p.TopologyConnectors = &connectors
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "20000 records") {
		t.Fatal("complete census escaped whole-checkpoint record bound", err)
	}
}
