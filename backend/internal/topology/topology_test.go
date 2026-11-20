package topology

import (
	"testing"
	"time"
)

func ptr(v int) *int { return &v }
func report(id, local, remote, lp, rp string) Report {
	return Report{ID: id, ObserverAssetID: local, RemoteAssetID: remote, Resolution: "resolved", FreshnessSeconds: 120, ObservedAt: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), Complete: true, Observation: Observation{Protocol: "lldp", LocalPort: Identity{"interface_name", lp}, RemotePort: Identity{"interface_name", rp}, TTLSeconds: ptr(120), AgeSeconds: ptr(0)}}
}
func TestReconcileTypedReciprocityAndStaleConflicts(t *testing.T) {
	a := report("1", "a", "b", "Eth1", "Eth2")
	b := report("2", "b", "a", "Eth2", "Eth1")
	at := a.ObservedAt.Add(time.Second)
	ls := Reconcile([]Report{b, a}, at)
	if len(ls) != 2 || ls[0].RelationState != "reciprocal" || ls[1].RelationState != "reciprocal" || ls[0].Freshness != "fresh" {
		t.Fatal(ls)
	}
	b.Observation.RemotePort = Identity{"local", "Eth1"}
	ls = Reconcile([]Report{a, b}, at.Add(time.Hour))
	if ls[0].RelationState != "conflict" || ls[0].Freshness != "stale" {
		t.Fatal("stale contradiction flattened", ls)
	}
}
func TestReconcileParallelLinksCyclesAndAmbiguity(t *testing.T) {
	a := report("1", "a", "b", "1", "2")
	b := report("2", "a", "c", "3", "4")
	c := report("3", "c", "a", "4", "3")
	ls := Reconcile([]Report{a, b, c}, a.ObservedAt)
	if ls[0].RelationState != "one_sided" || ls[1].RelationState != "reciprocal" {
		t.Fatal(ls)
	}
	b.Observation.LocalPort = a.Observation.LocalPort
	ls = Reconcile([]Report{a, b, c}, a.ObservedAt)
	if ls[0].RelationState != "conflict" {
		t.Fatal(ls)
	}
	a.Resolution = "ambiguous"
	ls = Reconcile([]Report{a}, a.ObservedAt)
	if ls[0].RelationState != "unresolved" || ls[0].Resolution != "ambiguous" {
		t.Fatal(ls)
	}
}
func TestReconcileParallelLinksBetweenSameAssets(t *testing.T) {
	a := report("1", "a", "b", "1", "2")
	b := report("2", "b", "a", "2", "1")
	c := report("3", "a", "b", "3", "4")
	d := report("4", "b", "a", "4", "3")
	for _, r := range []*Report{&a, &b, &c, &d} {
		r.Evidence = Evidence{BatchID: r.ID}
	}
	links := Reconcile([]Report{a, c, d, b}, a.ObservedAt)
	for i, want := range []Evidence{b.Evidence, a.Evidence, d.Evidence, c.Evidence} {
		if l := links[i]; l.RelationState != "reciprocal" || l.Corroboration == nil || *l.Corroboration != want {
			t.Fatalf("link %s: expected reciprocal evidence %+v, got %+v", l.ID, want, l)
		}
	}
	for _, l := range Reconcile([]Report{a, d}, a.ObservedAt) {
		if l.RelationState != "one_sided" || l.Corroboration != nil {
			t.Fatalf("disjoint reverse report affected link: %+v", l)
		}
	}
}
func TestFreshnessPreservesMissingAndZeroTTL(t *testing.T) {
	r := report("1", "a", "b", "1", "2")
	r.Observation.AgeSeconds = nil
	if Freshness(r, r.ObservedAt) != "unknown" {
		t.Fatal("invented age")
	}
	if Freshness(r, r.ObservedAt.Add(time.Hour)) != "stale" {
		t.Fatal("expired poll")
	}
	r.Observation.AgeSeconds = ptr(0)
	r.Observation.TTLSeconds = ptr(0)
	if Freshness(r, r.ObservedAt) != "stale" {
		t.Fatal("zero TTL")
	}
	if Freshness(r, r.ObservedAt.Add(-time.Second)) != "unknown" {
		t.Fatal("future observation")
	}
}
func TestIdentityNeverGuessesPortIndexOrChassis(t *testing.T) {
	for _, i := range []Identity{{"local", "1"}, {"interface_name", "Ethernet1"}, {"port_component", "1"}} {
		if i.Validate(false) != nil {
			t.Fatal(i)
		}
	}
	if (Identity{"local", "1"}) == (Identity{"port_component", "1"}) {
		t.Fatal("typed ports collapsed")
	}
	for _, i := range []Identity{{"mac", "AA:BB:CC:DD:EE:FF"}, {"local", "bad\nvalue"}, {"interface_name", "Ethernet1"}, {"unknown", "foo"}} {
		if i.Validate(true) == nil {
			t.Fatal("invalid chassis", i)
		}
	}
}
func TestBatchBoundsAliasesDuplicateRowsAndClocks(t *testing.T) {
	d := Definition{1, "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "Lab", []Identity{{"local", "a"}}, []string{"lldp"}, 120, 600}
	at := time.Now().UTC()
	o := Observation{SourceRowID: "row1", Protocol: "lldp", LocalChassis: d.LocalChassis[0], LocalPort: Identity{"local", "1"}, RemoteChassis: Identity{"local", "b"}, RemotePort: Identity{"local", "2"}}
	b := Batch{1, "00000000-0000-4000-8000-000000000003", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", at, true, []Observation{o}}
	if b.Validate(d, at) != nil {
		t.Fatal("valid batch")
	}
	b.Observations = append(b.Observations, o)
	if b.Validate(d, at) == nil {
		t.Fatal("duplicate rows")
	}
	b.Observations = []Observation{o}
	b.Observations[0].LocalChassis = Identity{"local", "foreign"}
	if b.Validate(d, at) == nil {
		t.Fatal("unapproved alias")
	}
	b.Observations = []Observation{}
	b.ObservedAt = at.Add(31 * time.Second)
	if b.Validate(d, at) == nil {
		t.Fatal("future")
	}
	b.ObservedAt = at.Add(-601 * time.Second)
	if b.Validate(d, at) == nil {
		t.Fatal("old")
	}
	b.ObservedAt = at
	b.Observations = nil
	if b.Validate(d, at) == nil {
		t.Fatal("nil rows")
	}
}
