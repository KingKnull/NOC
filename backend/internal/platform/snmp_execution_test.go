package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"noc.local/platform/internal/topology"
)

func TestSNMPCollectionSharesDeadlineAcrossColumns(t *testing.T) {
	var requests atomic.Int32
	agent := startMiniAgentWithHook(t, "bounded-community", func() {
		requests.Add(1)
		time.Sleep(225 * time.Millisecond)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	started := time.Now()
	collection := collectSNMPLive(ctx, snmpRunConfig{
		Targets: []string{agent.addr()}, Tables: []string{"lldp"},
		Secret:    snmpSecret{Kind: "v2c", Community: "bounded-community"},
		TimeoutMS: 750, BudgetSeconds: 1, MaxRows: 100, MaxResponseBytes: 8192,
		LocalChassis: topology.Identity{Kind: "local", Value: "observer-a"},
	})
	elapsed := time.Since(started)
	if elapsed > 1500*time.Millisecond || requests.Load() > 5 {
		t.Fatalf("one-second collection exceeded its shared budget: elapsed=%s requests=%d", elapsed, requests.Load())
	}
	if len(collection.Agents) != 1 || collection.Agents[0].State != "failed" || len(collection.Agents[0].Observed) != 0 {
		t.Fatalf("expired collection must not certify a complete neighbor result: %+v", collection)
	}
}

func TestSNMPRequestsRecheckRevocationBeforeNextDatagram(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	ready := make(chan Object, 1)
	revocation := make(chan error, 1)
	var requests atomic.Int32
	agent := startMiniAgentWithHook(t, "community-secret-99", func() {
		if requests.Add(1) != 1 {
			return
		}
		plan := <-ready // synchronizes all fixture/approval setup with the agent.
		r := f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true)
		var current Object
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &current) != nil {
			revocation <- fmt.Errorf("read current plan: status=%d", r.Code)
			return
		}
		currentPlan, ok := current["plan"].(map[string]any)
		if !ok {
			revocation <- fmt.Errorf("missing current plan")
			return
		}
		r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/revoke", Object{"reason": "Controlled revocation after first datagram"}, Num(currentPlan, "version"), true)
		if r.Code != 200 {
			revocation <- fmt.Errorf("revoke: status=%d body=%s", r.Code, r.Body.String())
			return
		}
		revocation <- nil
	})
	plan := snmpExecutionApprovedPlan(t, f, []string{agent.addr()}, "request-revoke")
	ready <- plan
	r := f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "Controlled loopback revocation"}, Num(plan, "version"), "request-revoke-run")
	select {
	case err := <-revocation:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("the first real request never reached the controlled agent")
	}
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if requests.Load() != 1 || Str(run, "state") != "authorization_changed" {
		t.Fatalf("revocation must stop the next datagram: requests=%d run=%s", requests.Load(), r.Body.String())
	}
	if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
		t.Fatalf("revoked run published evidence: batches=%d links=%d", batches, links)
	}
	snmpNoSecrets(t, "revoked real collection", r.Body.String())
}

func snmpExecutionApprovedPlan(t *testing.T, f *topologyFixture, targets []string, key string) Object {
	t.Helper()
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp/plans"
	snmpPermitFixtureTargets(f, targets)
	r := f.keyed(base, snmpPlanBody(f.Profile, targets, "test-v2c", 100), 0, key+"-proposal")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/"+Str(plan, "id")+"/approve", Object{"reason": "Independent loopback approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func TestSNMPMultiTargetNeighborsRequireSeparateObserverBindings(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp/plans"
	targets := []string{"192.0.2.10:161", "192.0.2.11:161"}
	for _, tables := range [][]string{{"lldp"}, {"lldp", "arp"}, {"arp", "fdb"}} {
		body := snmpPlanBody(f.Profile, targets, "test-v2c", 100)
		body["config"].(Object)["tables"] = tables
		r := f.keyed(base, body, 0, fmt.Sprint(tables))
		want := 400
		if tables[0] == "arp" {
			want = 201
		}
		if r.Code != want {
			t.Errorf("tables=%v want=%d got=%d %s", tables, want, r.Code, r.Body.String())
		}
	}
	// Simulate an immutable approved pre-correction plan. Reads retain it;
	// execution must reject the unsupported observer attribution before work.
	plan := snmpExecutionApprovedPlan(t, f, targets[:1], "historical-multi")
	config, err := snmpConfig(plan)
	if err != nil {
		t.Fatal(err)
	}
	config.Targets = targets
	legacy := Clone(plan)
	legacy["id"], legacy["config"], legacy["config_hash"], legacy["target_count"] = ID(), config, HashToken(string(Marshal(config))), 2
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		return tx.discoveryPut(context.Background(), "snmp_plans", legacy, 0)
	}); err != nil {
		t.Fatal(err)
	}
	called := false
	f.s.collectSNMP = func(context.Context, snmpRunConfig) snmpCollection {
		called = true
		return snmpCollection{}
	}
	r := f.do("GET", base+"/"+Str(legacy, "id"), nil, 0, true)
	if r.Code != 200 {
		t.Fatal("historical scope must stay readable", r.Code, r.Body.String())
	}
	r = f.keyed(base+"/"+Str(legacy, "id")+"/runs", Object{"reason": "Historical scope safety check"}, Num(legacy, "version"), "historical-run")
	if r.Code != 400 || called {
		t.Fatalf("unsupported historical scope executed: called=%v status=%d body=%s", called, r.Code, r.Body.String())
	}
	var runs []Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		runs, err = tx.discoveryRows(context.Background(), "snmp_runs")
		return err
	}); err != nil || len(runs) != 0 {
		t.Fatalf("unsupported scope created run state: runs=%v err=%v", runs, err)
	}
}
