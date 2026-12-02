package platform

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"noc.local/platform/internal/topology"
)

func queueNetworkFixture(t *testing.T, f *fixture, plan Object, kind, key string) Object {
	t.Helper()
	prefix := "snmp"
	if kind == "address" {
		prefix = "discovery"
	}
	r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/"+prefix+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "Controlled durable network execution", "execution_mode": "background"}, Num(plan, "version"), key)
	if r.Code != 202 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if Str(run, "state") != "queued" {
		t.Fatal("admission is not completion", run)
	}
	return run
}
func readNetworkFixture(t *testing.T, f *fixture, kind, id string) Object {
	t.Helper()
	_, table := networkTables(kind)
	var run Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		run, err = tx.discoveryGet(context.Background(), table, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return run
}
func TestNetworkDurableAdmissionClaimPublicationAndReplay(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	plan := snmpExecutionApprovedPlan(t, f, []string{"192.0.2.10:161"}, "durable")
	calls := 0
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		calls++
		if snmpCredentialAccesses(t, f) != 1 {
			t.Fatal("acquisition preceded committed audit")
		}
		if err := rc.Authorize(ctx); err != nil {
			t.Fatal(err)
		}
		if err := rc.Progress(ctx, 1, 1); err != nil {
			t.Fatal(err)
		}
		return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis, Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Observed: []topology.Observation{snmpFakeRow("Gi0/1")}}}}
	}
	run := queueNetworkFixture(t, f.fixture, plan, "snmp", "durable-run")
	if calls != 0 || snmpCredentialAccesses(t, f) != 0 {
		t.Fatal("queueing acquired a secret or polled")
	}
	claim, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID())
	if err != nil {
		t.Fatal(err)
	}
	if Num(networkObject(claim.Run, "job"), "generation") != 1 {
		t.Fatal("first claim generation")
	}
	if _, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID()); !errors.Is(err, ErrNotFound) {
		t.Fatal("unexpired claim acquired twice", err)
	}
	if err := f.s.executeNetworkClaim(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	current := readNetworkFixture(t, f.fixture, "snmp", Str(run, "id"))
	if Str(current, "state") != "completed" || calls != 1 {
		t.Fatal("worker publication", current, calls)
	}
	if batches, links := snmpCounts(t, f); batches != 1 || links != 1 {
		t.Fatal("ordinary topology admission not reused", batches, links)
	}
	progress := networkObject(networkObject(current, "job"), "progress")
	if Num(progress, "processed_targets") != 1 || Num(progress, "rows_acquired") != 1 {
		t.Fatal("checkpoint unavailable", progress)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/snmp/plans/" + Str(plan, "id") + "/runs"
	retry := f.keyed(path, Object{"reason": "Controlled durable network execution", "execution_mode": "background"}, 1, "durable-run")
	if retry.Code != 200 || Str(decodeObject(t, retry), "id") != Str(run, "id") || calls != 1 || snmpCredentialAccesses(t, f) != 1 {
		t.Fatal("replay acquired again", retry.Code, retry.Body.String())
	}
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snmp/runs?state=completed&limit=1", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "durable run", r.Body.String())
}
func TestNetworkQueuedCancellationAndWorkspaceEpoch(t *testing.T) {
	for _, scenario := range []string{"queued-cancel", "workspace-version", "credential-revoked", "plan-revoked"} {
		t.Run(scenario, func(t *testing.T) {
			snmpEnv(t)
			f := newTopologyFixture(t)
			plan := snmpExecutionApprovedPlan(t, f, []string{"192.0.2.10:161"}, scenario)
			run := queueNetworkFixture(t, f.fixture, plan, "snmp", scenario+"-run")
			switch scenario {
			case "queued-cancel":
				r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/snmp/runs/"+Str(run, "id")+"/cancel", Object{"reason": "Controlled queued cancellation"}, Num(run, "version"), "cancel")
				if r.Code != 200 || Str(decodeObject(t, r), "state") != "cancelled" {
					t.Fatal(r.Code, r.Body.String())
				}
			case "workspace-version":
				if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					tx.mem.Workspaces[CoreWorkspace]["version"] = Num(tx.mem.Workspaces[CoreWorkspace], "version") + 1
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			case "credential-revoked":
				delete(f.s.snmpSecrets, "test-v2c")
			case "plan-revoked":
				r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snmp/plans/"+Str(plan, "id"), nil, 0, true)
				detail := decodeObject(t, r)
				current := snmpObject(t, detail["plan"])
				r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/snmp/plans/"+Str(plan, "id")+"/revoke", Object{"reason": "Controlled queued revocation"}, Num(current, "version"), true)
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
			}
			if _, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID()); !errors.Is(err, ErrNotFound) {
				t.Fatal("invalid work claimed", err)
			}
			current := readNetworkFixture(t, f.fixture, "snmp", Str(run, "id"))
			want := "authorization_changed"
			if scenario == "queued-cancel" {
				want = "cancelled"
			}
			if Str(current, "state") != want || snmpCredentialAccesses(t, f) != 0 {
				t.Fatal("authority changed before acquisition", current)
			}
		})
	}
}
func TestNetworkReclaimFencesStaleOwnerAndCapsAttempts(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	plan := snmpExecutionApprovedPlan(t, f, []string{"192.0.2.10:161"}, "reclaim")
	run := queueNetworkFixture(t, f.fixture, plan, "snmp", "reclaim-run")
	first, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 2; i <= 3; i++ {
		now = now.Add(90 * time.Second)
		instant := now
		f.store.Clock = func() time.Time { return instant }
		next, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID())
		if err != nil {
			t.Fatal(err)
		}
		if Num(networkObject(next.Run, "job"), "generation") != int64(i) {
			t.Fatal("generation not increasing")
		}
		if err := f.s.networkProgress(context.Background(), first, 1, 1); !errors.Is(err, ErrConflict) {
			t.Fatal("old owner changed successor progress", err)
		}
	}
	now = now.Add(90 * time.Second)
	f.store.Clock = func() time.Time { return now }
	if _, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	current := readNetworkFixture(t, f.fixture, "snmp", Str(run, "id"))
	if Str(current, "state") != "interrupted" || Num(networkObject(current, "job"), "attempt") != 3 {
		t.Fatal("attempt cap ignored", current)
	}
}
func TestNetworkRunningCancellationAndGracefulWorkerShutdown(t *testing.T) {
	for _, cancelMode := range []string{"api", "shutdown"} {
		t.Run(cancelMode, func(t *testing.T) {
			snmpEnv(t)
			f := newTopologyFixture(t)
			plan := snmpExecutionApprovedPlan(t, f, []string{"192.0.2.10:161"}, cancelMode)
			run := queueNetworkFixture(t, f.fixture, plan, "snmp", cancelMode+"-run")
			entered := make(chan struct{})
			f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
				close(entered)
				<-ctx.Done()
				return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis, Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "failed", Error: "controlled cancellation"}}}
			}
			wait, err := f.s.StartNetworkWorker(context.Background(), func(error) {})
			if err != nil {
				t.Fatal(err)
			}
			defer wait()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("worker did not claim queued work")
			}
			if cancelMode == "api" {
				current := readNetworkFixture(t, f.fixture, "snmp", Str(run, "id"))
				r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/snmp/runs/"+Str(run, "id")+"/cancel", Object{"reason": "Controlled running cancellation"}, Num(current, "version"), "running-cancel")
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
			}
			if cancelMode == "shutdown" {
				done := make(chan struct{})
				go func() { wait(); close(done) }()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("shutdown did not join owned acquisition")
				}
			} else {
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if Str(readNetworkFixture(t, f.fixture, "snmp", Str(run, "id")), "state") == "cancelled" {
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			current := readNetworkFixture(t, f.fixture, "snmp", Str(run, "id"))
			want := "cancelled"
			if cancelMode == "shutdown" {
				want = "queued"
			}
			if Str(current, "state") != want {
				t.Fatal("incorrect interruption state", current)
			}
			if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
				t.Fatal("canceled/interrupted acquisition published", batches, links)
			}
		})
	}
}
func TestNetworkAddressBackgroundUsesReviewedInventory(t *testing.T) {
	f := discoveryFixture(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	plan := discoveryCreate(t, f, uint16(listener.Addr().(*net.TCPAddr).Port))
	plan, _ = discoveryApproveFixture(t, f, plan)
	run := queueNetworkFixture(t, f, plan, "address", "address-job")
	claim, err := f.s.claimNetworkRun(context.Background(), CoreWorkspace, ID())
	if err != nil {
		t.Fatal(err)
	}
	if claim.Kind != "address" {
		t.Fatal("wrong source family")
	}
	if err := f.s.executeNetworkClaim(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	current := readNetworkFixture(t, f, "address", Str(run, "id"))
	if Str(current, "state") != "completed" || Str(current, "inventory_state") != "review_required" {
		t.Fatal("worker bypassed/omitted inventory review", current)
	}
}
