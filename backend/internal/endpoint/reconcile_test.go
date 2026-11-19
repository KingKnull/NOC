package endpoint

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func obs(source, row string, ifIndex int64, ifName, network, physical string, at time.Time) Observation {
	return Observation{
		TableSource: source, SourceRowID: row, Agent: "192.0.2.10:161", IfIndex: ifIndex,
		IfName: ifName, Network: network, Physical: physical,
		ObservedAt: at, RunID: "run-1", PlanID: "plan-1", ConnectorID: "connector-1",
	}
}

func TestJoinScopesBindingsPerAgentAndKeepsCrossAgentAmbiguity(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	mac := "00:11:22:33:44:5a"
	a := obs("arp", "snmp-arp-1", 10, "Gi0/1", "192.0.2.1", mac, ref.Add(-time.Minute))
	b := obs("fdb", "snmp-fdb-1", 10, "Gi0/1", "", mac, ref.Add(-2*time.Minute))
	b.Agent = "192.0.2.11:161"
	candidates, err := Join([]Observation{a, b}, ref, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// Same MAC and ifIndex on two agents must NOT join: ifIndex namespaces
	// are per device. Two candidates, one shared ambiguity group.
	if len(candidates) != 2 {
		t.Fatalf("cross-agent rows must never bind, got %d candidates", len(candidates))
	}
	if candidates[0].AmbiguityGroup != mac || candidates[1].AmbiguityGroup != mac {
		t.Fatal("cross-agent bindings share the physical-address ambiguity group")
	}
	if candidates[0].Agent == candidates[1].Agent {
		t.Fatal("each candidate keeps its reporting agent")
	}
	// Same (agent, source row) pair is a duplicate across bindings too.
	dup := a
	dup.IfIndex = 11
	if _, err := Join([]Observation{a, dup}, ref, time.Hour); !errors.Is(err, ErrInvalidObservation) {
		t.Fatal("duplicate (agent, source row) pairs must fail closed")
	}
	// Empty or over-long agent namespaces fail closed.
	bad := a
	bad.Agent = ""
	if _, err := Join([]Observation{bad}, ref, time.Hour); !errors.Is(err, ErrInvalidObservation) {
		t.Fatal("an unattributed observation must fail closed")
	}
}

func TestJoinPreservesMultiInterfaceAmbiguityExactly(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	window := 24 * time.Hour
	mac := "00:11:22:33:44:55"
	candidates, err := Join([]Observation{
		obs("arp", "snmp-arp-1", 10, "Gi0/1", "192.0.2.1", mac, ref.Add(-time.Hour)),
		obs("arp", "snmp-arp-2", 11, "Gi0/2", "192.0.2.1", mac, ref.Add(-time.Hour)),
	}, ref, window)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 {
		t.Fatalf("expected 2 candidates for one MAC on two interfaces, got %d", len(candidates))
	}
	if candidates[0].SourceID == candidates[1].SourceID {
		t.Fatal("distinct bindings must keep distinct candidate identifiers")
	}
	for _, candidate := range candidates {
		if candidate.AmbiguityGroup != mac {
			t.Fatalf("both bindings must share the ambiguity group %q, got %q", mac, candidate.AmbiguityGroup)
		}
		if candidate.Presence != PresenceRecent {
			t.Fatalf("fresh evidence must classify recent, got %q", candidate.Presence)
		}
	}
}

func TestJoinAgesEvidenceAndStaleCannotClaimRecentPresence(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	window := time.Hour
	mac := "00:11:22:33:44:56"
	candidates, err := Join([]Observation{
		obs("arp", "snmp-arp-3", 5, "Gi0/3", "192.0.2.2", mac, ref.Add(-30*time.Minute)),
		obs("fdb", "snmp-fdb-3", 5, "Gi0/3", "", mac, ref.Add(-48*time.Hour)),
	}, ref, window)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("arp and fdb on one binding join into one candidate, got %d", len(candidates))
	}
	candidate := candidates[0]
	if candidate.ObservedAt != ref.Add(-30*time.Minute) {
		t.Fatal("the binding's freshest clock must be the freshest joined evidence")
	}
	if candidate.OldestEvidenceAt != ref.Add(-48*time.Hour) {
		t.Fatal("the oldest joined clock must stay visible")
	}
	if candidate.Presence != PresenceRecent {
		t.Fatal("freshest evidence inside the window classifies recent")
	}
	if len(candidate.Evidence) != 2 {
		t.Fatalf("both rows must stay visible as evidence, got %d", len(candidate.Evidence))
	}
	// Both rows stale: the binding cannot establish live presence.
	candidates, err = Join([]Observation{
		obs("arp", "snmp-arp-4", 5, "Gi0/3", "192.0.2.2", mac, ref.Add(-48*time.Hour)),
		obs("fdb", "snmp-fdb-4", 5, "Gi0/3", "", mac, ref.Add(-49*time.Hour)),
	}, ref, window)
	if err != nil {
		t.Fatal(err)
	}
	if candidates[0].Presence != PresenceStale {
		t.Fatal("stale evidence must never classify recent presence")
	}
}

func TestJoinIdentityPairAndProvenanceSurvive(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	mac := "00:11:22:33:44:57"
	candidates, err := Join([]Observation{
		obs("arp", "snmp-arp-5", 7, "", "192.0.2.3", mac, ref.Add(-time.Minute)),
		obs("arp", "snmp-arp-6", 7, "", "192.0.2.4", mac, ref.Add(-2*time.Minute)),
		obs("fdb", "snmp-fdb-5", 7, "", "", mac, ref.Add(-3*time.Minute)),
	}, ref, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("identical bindings aggregate, got %d candidates", len(candidates))
	}
	candidate := candidates[0]
	if len(candidate.NetworkAddresses) != 2 || candidate.NetworkAddresses[0] != "192.0.2.3" || candidate.NetworkAddresses[1] != "192.0.2.4" {
		t.Fatalf("both joined ARP addresses must stay visible in order, got %v", candidate.NetworkAddresses)
	}
	if len(candidate.TableSources) != 2 || candidate.TableSources[0] != "arp" || candidate.TableSources[1] != "fdb" {
		t.Fatalf("both table sources must be joined, got %v", candidate.TableSources)
	}
	if candidate.IfName != "" {
		t.Fatal("an unresolved ifName must never be invented")
	}
	for _, evidence := range candidate.Evidence {
		if evidence.RunID != "run-1" || evidence.PlanID != "plan-1" || evidence.ConnectorID != "connector-1" {
			t.Fatalf("provenance must survive the join, got %+v", evidence)
		}
		if evidence.ObservedAt.IsZero() {
			t.Fatal("each evidence row keeps its own verbatim clock")
		}
	}
}

func TestJoinFailsClosedOnInvalidOrDuplicateEvidence(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	mac := "00:11:22:33:44:58"
	cases := [][]Observation{
		{obs("route", "r1", 1, "a", "192.0.2.1", mac, ref)},
		{obs("arp", "", 1, "a", "192.0.2.1", mac, ref)},
		{obs("arp", "r2", 0, "a", "192.0.2.1", mac, ref)},
		{obs("arp", "r3", 1, "a", "", mac, ref)},
		{obs("fdb", "r4", 1, "a", "192.0.2.1", mac, ref)},
		{obs("arp", "r5", 1, "a", "192.0.2.1", "00:11:22:33:44", ref)},
		{obs("arp", "r6", 1, "a", "192.0.2.1", "00:11:22:33:44:55", time.Time{})},
		{obs("arp", "r7", 1, "a", "192.0.2.1", mac, ref), obs("arp", "r7", 2, "b", "192.0.2.2", mac, ref)},
	}
	for i, observations := range cases {
		if _, err := Join(observations, ref, time.Hour); !errors.Is(err, ErrInvalidObservation) {
			t.Fatalf("case %d: expected ErrInvalidObservation, got %v", i, err)
		}
	}
	if _, err := Join([]Observation{obs("arp", "r8", 1, "a", "192.0.2.1", mac, ref)}, ref, 0); !errors.Is(err, ErrInvalidObservation) {
		t.Fatal("a non-positive freshness window must be refused")
	}
}

func TestJoinIsDeterministicAcrossInputOrder(t *testing.T) {
	ref := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	mac := "00:11:22:33:44:59"
	forward := []Observation{
		obs("arp", "snmp-arp-8", 1, "a", "192.0.2.5", mac, ref),
		obs("arp", "snmp-arp-9", 2, "b", "192.0.2.6", mac, ref),
		obs("fdb", "snmp-fdb-6", 1, "a", "", mac, ref),
	}
	reversed := []Observation{forward[2], forward[1], forward[0]}
	a, err := Join(forward, ref, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Join(reversed, ref, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatal("join must not depend on input order")
	}
	for i := range a {
		if a[i].SourceID != b[i].SourceID || a[i].Presence != b[i].Presence {
			t.Fatal("join must be deterministic across input order")
		}
	}
}

func TestGroupByAggregatesBindingsAcrossInterfacesAndAgents(t *testing.T) {
	ref := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	window := 24 * time.Hour
	mac := "00:11:22:33:44:5a"
	other := "00:11:22:33:44:5b"
	a1 := obs("arp", "snmp-arp-1", 10, "Gi0/1", "192.0.2.1", mac, ref.Add(-time.Hour))
	a2 := obs("arp", "snmp-arp-2", 11, "Gi0/2", "192.0.2.2", mac, ref.Add(-2*time.Hour))
	a3 := obs("fdb", "snmp-fdb-3", 10, "Gi0/1", "", mac, ref.Add(-30*time.Minute))
	b1 := obs("arp", "snmp-arp-4", 5, "Eth0", "192.0.2.9", mac, ref.Add(-3*time.Hour))
	b1.Agent = "192.0.2.11:161"
	stale := obs("arp", "snmp-arp-5", 7, "Gi0/7", "192.0.2.99", other, ref.Add(-48*time.Hour))
	candidates, err := Join([]Observation{stale, a3, b1, a2, a1}, ref, window)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := GroupBy(candidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("one group per physical identity, got %d", len(groups))
	}
	// Deterministic ordering by group id; the fresh group holds three
	// bindings across two agents with unioned evidence.
	var fresh, aged *Group
	for i := range groups {
		if groups[i].Physical == mac {
			fresh = &groups[i]
		}
		if groups[i].Physical == other {
			aged = &groups[i]
		}
	}
	if fresh == nil || aged == nil {
		t.Fatal("grouping must keep identities apart", groups)
	}
	if fresh.BindingCount != 3 || fresh.AgentCount != 2 || fresh.Presence != PresenceRecent {
		t.Fatal("multi-interface identity must group conservatively", fresh)
	}
	if aged.BindingCount != 1 || aged.Presence != PresenceStale {
		t.Fatal("a group of only stale bindings must stay stale", aged)
	}
	if !fresh.ObservedAt.Equal(ref.Add(-30*time.Minute)) || !fresh.OldestEvidenceAt.Equal(ref.Add(-3*time.Hour)) {
		t.Fatal("group clocks must ride along verbatim", fresh.ObservedAt, fresh.OldestEvidenceAt)
	}
	if strings.Join(fresh.NetworkAddresses, ",") != "192.0.2.1,192.0.2.2,192.0.2.9" {
		t.Fatal("network union must be sorted and complete", fresh.NetworkAddresses)
	}
	if strings.Join(fresh.TableSources, ",") != "arp,fdb" {
		t.Fatal("table-source union must be sorted and complete", fresh.TableSources)
	}
	for i := 1; i < len(fresh.Bindings); i++ {
		prev, cur := fresh.Bindings[i-1], fresh.Bindings[i]
		if prev.Agent > cur.Agent || (prev.Agent == cur.Agent && prev.IfIndex > cur.IfIndex) {
			t.Fatal("bindings must sort by agent then if_index", fresh.Bindings)
		}
	}
	if fresh.GroupID == aged.GroupID || !strings.HasPrefix(fresh.GroupID, "snmp-epg-") {
		t.Fatal("group identities must be stable and distinct", fresh.GroupID, aged.GroupID)
	}
	// Shuffled input yields byte-identical grouping.
	groups2, err := GroupBy([]Candidate{candidates[1], candidates[0], candidates[3], candidates[2]})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(groups, groups2) {
		t.Fatal("grouping must be deterministic across input order")
	}
	// Fail closed on wrong-shaped candidates.
	bad := candidates[0]
	bad.Presence = "live"
	if _, err := GroupBy([]Candidate{bad}); !errors.Is(err, ErrInvalidObservation) {
		t.Fatal("invented presence must fail closed")
	}
	bad = candidates[0]
	bad.SourceID = ""
	if _, err := GroupBy([]Candidate{bad}); !errors.Is(err, ErrInvalidObservation) {
		t.Fatal("unidentified candidates must fail closed")
	}
}
