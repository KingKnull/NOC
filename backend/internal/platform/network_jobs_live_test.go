package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Actual restricted PostgreSQL/current schema + HTTPS + a real built standalone
// worker process + scripted UDP. No vendor/estate/production qualification.
func TestNetworkJobsLiveCrashReclaimCancelAndMigrationReplay(t *testing.T) {
	if os.Getenv("NOC_TEST_NETWORK_JOBS") != "disposable-lab" {
		t.Skip("NOC_TEST_NETWORK_JOBS=disposable-lab, owned loopback PostgreSQL17 and NOC_TEST_NETWORK_WORKER_BIN required")
	}
	binary := os.Getenv("NOC_TEST_NETWORK_WORKER_BIN")
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute matched worker binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	if err := Migrate(ctx, ownerURL.String(), "", ""); err != nil {
		t.Fatal("current migration replay", err)
	}
	if err := store.SchemaReady(ctx); err != nil {
		t.Fatal("readiness after replay", err)
	}
	var mode atomic.Int32
	var packets atomic.Int32
	var held atomic.Bool
	crashedPacket := make(chan struct{}, 1)
	releaseCrash := make(chan struct{})
	cancelPacket := make(chan struct{}, 1)
	releaseCancel := make(chan struct{})
	defer func() {
		select {
		case <-releaseCrash:
		default:
			close(releaseCrash)
		}
		select {
		case <-releaseCancel:
		default:
			close(releaseCancel)
		}
	}()
	agent := startMiniAgentWithHook(t, "community-secret-99", func() {
		packets.Add(1)
		switch mode.Load() {
		case 1:
			if held.CompareAndSwap(false, true) {
				crashedPacket <- struct{}{}
				<-releaseCrash
			}
		case 2:
			if held.CompareAndSwap(false, true) {
				cancelPacket <- struct{}{}
				<-releaseCancel
			}
		}
	})
	provision := strings.ReplaceAll(snmpTestSecrets, "192.0.2.10:161", agent.addr())
	dir := snmpPrivateFixtureDir(t)
	secretFile := filepath.Join(dir, "snmp.json")
	if err := os.WriteFile(secretFile, []byte(provision), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_SNMP_CREDENTIALS", "")
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", secretFile)
	auth := NewAuth(store)
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewTLSServer(server)
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 20 * time.Second
	defer client.CloseIdleConnections()
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	call := func(actor monitoringLoopActor, method, path string, body any, v int64, status int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, v, "", status)
	}
	keyed := func(path string, body Object, v int64, key string, status int) Object {
		req, err := http.NewRequestWithContext(ctx, "POST", api.URL+path, bytes.NewReader(Marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(requester.cookie)
		req.Header.Set("Origin", api.URL)
		req.Header.Set("X-CSRF-Token", requester.csrf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", fmt.Sprint(v))
		req.Header.Set("Idempotency-Key", key)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("controlled HTTPS request failed")
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 131073))
		if err != nil || len(raw) > 131072 {
			t.Fatal("response unavailable/bounded")
		}
		snmpNoSecrets(t, "durable HTTPS", string(raw))
		var out Object
		if json.Unmarshal(raw, &out) != nil || res.StatusCode != status {
			t.Fatalf("%s: expected%d got%d (%s)", path, status, res.StatusCode, Str(out, "code"))
		}
		return out
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Durable worker fixture", "kind": "telegraf", "site": "Tripoli DC"}, 0, 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Durable observer fixture", "type": "Switch", "connector_id": connector["id"], "site": "Tripoli DC", "source_id": "durable:observer"}, 0, 201)
	profile := call(requester, "POST", base+"/topology/profiles", topologyProposal(Str(connector, "id"), Str(asset, "id"), "observer-a"), 0, 201)
	profile = call(reviewer, "POST", base+"/topology/profiles/"+Str(profile, "id")+"/approve", Object{"reason": "Independent scripted observer approval"}, Num(profile, "version"), 200)
	proposal := snmpPlanBody(profile, []string{agent.addr()}, "test-v2c", 100)
	config := proposal["config"].(Object)
	config["budget_seconds"], config["timeout_ms"], config["retries"] = 3, 1000, 0
	plan := call(requester, "POST", base+"/snmp/plans", proposal, 0, 201)
	plan = call(reviewer, "POST", base+"/snmp/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent bounded background approval"}, Num(plan, "version"), 200)
	runPath := base + "/snmp/plans/" + Str(plan, "id") + "/runs"
	body := Object{"reason": "Controlled durable process lifecycle", "execution_mode": "background"}
	queued := keyed(runPath, body, Num(plan, "version"), "durable-process-run", 202)
	if Str(queued, "state") != "queued" || packets.Load() != 0 {
		t.Fatal("admission polled or pretended completion")
	}
	var visible, eligible int
	if err := store.Pool.QueryRow(ctx, "SELECT count(*) FROM snmp_runs").Scan(&visible); err != nil || visible != 0 {
		t.Fatal("unset workspace RLS leaked runs", err, visible)
	}
	if err := store.Pool.QueryRow(ctx, "SELECT count(*) FROM network_ready_workspaces_048(64)").Scan(&eligible); err != nil || eligible != 1 {
		t.Fatal("bounded workspace dispatcher unavailable", err, eligible)
	}
	if _, err := owner.Exec(ctx, `CREATE FUNCTION network_audit_fault() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='snmp.credential.accessed' THEN RAISE EXCEPTION 'controlled audit failure'; END IF; RETURN NEW; END$$;CREATE TRIGGER network_audit_fault BEFORE INSERT ON audit_records FOR EACH ROW EXECUTE FUNCTION network_audit_fault();`); err != nil {
		t.Fatal(err)
	}
	if _, err := server.claimNetworkRun(ctx, CoreWorkspace, ID()); err == nil {
		t.Fatal("audit outage allowed claim")
	}
	var attempt int
	if err := owner.QueryRow(ctx, "SELECT (data->'job'->>'attempt')::integer FROM snmp_runs WHERE id=$1", queued["id"]).Scan(&attempt); err != nil || attempt != 0 || packets.Load() != 0 {
		t.Fatal("failed claim persisted/polled", err, attempt)
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER network_audit_fault ON audit_records;DROP FUNCTION network_audit_fault();`); err != nil {
		t.Fatal(err)
	}
	type child struct {
		cmd      *exec.Cmd
		done     chan error
		log      *os.File
		finished atomic.Bool
	}
	start := func() *child {
		log, err := os.CreateTemp(dir, "worker-*.log")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary)
		env := []string{}
		for _, value := range os.Environ() {
			if !strings.HasPrefix(value, "NOC_") {
				env = append(env, value)
			}
		}
		cmd.Env = append(env, "NOC_DATABASE_URL="+store.Pool.Config().ConnString(), "NOC_SNMP_CREDENTIALS_FILE="+secretFile, "NOC_DISCOVERY_WORKERS=1")
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			t.Fatal("matched worker process did not start")
		}
		c := &child{cmd: cmd, done: make(chan error, 1), log: log}
		go func() { err := cmd.Wait(); c.finished.Store(true); c.done <- err }()
		t.Cleanup(func() {
			if !c.finished.Load() {
				_ = c.cmd.Process.Kill()
				<-c.done
			}
			_ = log.Close()
			if target := os.Getenv("NOC_TEST_NETWORK_ARTIFACT_DIR"); target != "" {
				if !filepath.IsAbs(target) {
					t.Error("artifact path must be absolute")
					return
				}
				if err := os.MkdirAll(target, 0700); err != nil {
					t.Error(err)
					return
				}
				f, err := os.Open(log.Name())
				if err != nil {
					t.Error(err)
					return
				}
				raw, err := io.ReadAll(io.LimitReader(f, 65537))
				_ = f.Close()
				if err != nil || len(raw) > 65536 {
					t.Error("worker diagnostics exceed bound")
					return
				}
				snmpNoSecrets(t, "standalone diagnostics", string(raw))
				if err := os.WriteFile(filepath.Join(target, filepath.Base(log.Name())), raw, 0600); err != nil {
					t.Error(err)
				}
			}
		})
		return c
	}
	stop := func(c *child, signal os.Signal) {
		if err := c.cmd.Process.Signal(signal); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-c.done:
			if signal != syscall.SIGKILL && err != nil {
				t.Fatal("graceful worker exit", err)
			}
		case <-time.After(10 * time.Second):
			_ = c.cmd.Process.Kill()
			t.Fatal("owned worker did not stop")
		}
	}
	awaitState := func(id, state string) Object {
		deadline := time.Now().Add(35 * time.Second)
		for time.Now().Before(deadline) {
			var raw []byte
			if err := owner.QueryRow(ctx, "SELECT data FROM snmp_runs WHERE id=$1", id).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var row Object
			if json.Unmarshal(raw, &row) != nil {
				t.Fatal("stored run malformed")
			}
			if Str(row, "state") == state {
				return row
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("durable run state not reached: " + state)
		return nil
	}
	mode.Store(1)
	first := start()
	select {
	case <-crashedPacket:
	case <-time.After(10 * time.Second):
		t.Fatal("standalone worker did not reach controlled first datagram")
	}
	var original Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		original, err = tx.discoveryGet(ctx, "snmp_runs", Str(queued, "id"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	oldClaim := networkClaim{Kind: "snmp", Workspace: CoreWorkspace, Run: original, Plan: plan}
	stop(first, syscall.SIGKILL)
	close(releaseCrash)
	mode.Store(0)
	second := start()
	completed := awaitState(Str(queued, "id"), "completed")
	stop(second, syscall.SIGTERM)
	if Num(networkObject(completed, "job"), "generation") != 2 {
		t.Fatal("restart did not reclaim with a new generation", completed)
	}
	if err := server.networkProgress(ctx, oldClaim, 1, 1); err == nil {
		t.Fatal("stale owner overwrote a successor")
	}
	var batches, accesses int
	if err := owner.QueryRow(ctx, "SELECT (SELECT count(*) FROM topology_neighbor_batches),(SELECT count(*) FROM audit_records WHERE action='snmp.credential.accessed' AND resource_id=$1)", queued["id"]).Scan(&batches, &accesses); err != nil || batches != 1 || accesses != 2 {
		t.Fatal("reclaim publication/audit duplicated or missing", err, batches, accesses)
	}
	sent := packets.Load()
	retry := keyed(runPath, body, 1, "durable-process-run", 200)
	if Str(retry, "id") != Str(queued, "id") || packets.Load() != sent {
		t.Fatal("lost reply replay polled again")
	}
	detail := call(requester, "GET", base+"/snmp/plans/"+Str(plan, "id"), nil, 0, 200)
	plan = monitoringProfile(detail, "plan")
	canceled := keyed(runPath, body, Num(plan, "version"), "queued-cancel-run", 202)
	cancelPath := base + "/snmp/runs/" + Str(canceled, "id") + "/cancel"
	cancelBody := Object{"reason": "Controlled queued cancellation"}
	canceled = keyed(cancelPath, cancelBody, Num(canceled, "version"), "queued-cancel", 200)
	if Str(canceled, "state") != "cancelled" || packets.Load() != sent {
		t.Fatal("queued cancellation acquired/polled")
	}
	keyed(cancelPath, cancelBody, 1, "queued-cancel", 200)
	detail = call(requester, "GET", base+"/snmp/plans/"+Str(plan, "id"), nil, 0, 200)
	plan = monitoringProfile(detail, "plan")
	runningCancel := keyed(runPath, body, Num(plan, "version"), "running-cancel-run", 202)
	mode.Store(2)
	held.Store(false)
	third := start()
	select {
	case <-cancelPacket:
	case <-time.After(10 * time.Second):
		t.Fatal("running cancellation did not reach actual UDP read")
	}
	active := awaitState(Str(runningCancel, "id"), "running")
	keyed(base+"/snmp/runs/"+Str(active, "id")+"/cancel", Object{"reason": "Controlled active UDP cancellation"}, Num(active, "version"), "active-cancel", 200)
	awaitState(Str(active, "id"), "cancelled")
	stop(third, syscall.SIGTERM)
	close(releaseCancel)
	mode.Store(0)
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM topology_neighbor_batches").Scan(&batches); err != nil || batches != 1 {
		t.Fatal("canceled network work admitted observations", err, batches)
	}
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, err := tx.discoveryGet(ctx, "snmp_runs", Str(queued, "id"))
		if err != nil {
			return err
		}
		row["state"] = "queued"
		return tx.discoveryPut(ctx, "snmp_runs", row, Num(row, "version"))
	}); err == nil {
		t.Fatal("SQL revived immutable completed run")
	}
	// A revoked queued plan must finish without changing its immutable plan
	// record or acquiring a credential. This exercises the actual SQL fences.
	detail = call(requester, "GET", base+"/snmp/plans/"+Str(plan, "id"), nil, 0, 200)
	plan = monitoringProfile(detail, "plan")
	revokedRun := keyed(runPath, body, Num(plan, "version"), "revoked-queue-run", 202)
	detail = call(requester, "GET", base+"/snmp/plans/"+Str(plan, "id"), nil, 0, 200)
	plan = monitoringProfile(detail, "plan")
	call(reviewer, "POST", base+"/snmp/plans/"+Str(plan, "id")+"/revoke", Object{"reason": "Controlled queued plan revocation"}, Num(plan, "version"), 200)
	beforeRevoked := packets.Load()
	if _, err := server.claimNetworkRun(ctx, CoreWorkspace, ID()); !errors.Is(err, ErrNotFound) {
		t.Fatal("revoked plan claimed", err)
	}
	awaitState(Str(revokedRun, "id"), "authorization_changed")
	if packets.Load() != beforeRevoked {
		t.Fatal("revoked plan sent packets")
	}
	// The same built worker runs the address family through existing reviewed
	// candidate publication; a TCP observation never adopts a managed asset.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	addressPlan := call(requester, "POST", base+"/discovery/plans", discoveryBody(uint16(listener.Addr().(*net.TCPAddr).Port)), 0, 201)
	addressPlan = call(reviewer, "POST", base+"/discovery/plans/"+Str(addressPlan, "id")+"/approve", Object{"reason": "Independent disposable address approval"}, Num(addressPlan, "version"), 200)
	addressRun := keyed(base+"/discovery/plans/"+Str(addressPlan, "id")+"/runs", body, Num(addressPlan, "version"), "address-background", 202)
	fourth := start()
	deadline := time.Now().Add(10 * time.Second)
	var inventoryState string
	for time.Now().Before(deadline) {
		var state string
		if err := owner.QueryRow(ctx, "SELECT data->>'state',data->>'inventory_state' FROM discovery_runs WHERE id=$1", addressRun["id"]).Scan(&state, &inventoryState); err != nil && !strings.Contains(err.Error(), "cannot scan NULL") {
			t.Fatal(err)
		}
		if state == "completed" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	stop(fourth, syscall.SIGTERM)
	if inventoryState != "review_required" {
		t.Fatal("built address worker did not preserve reviewed adoption", inventoryState)
	}
	if err := Migrate(ctx, ownerURL.String(), "", ""); err != nil {
		t.Fatal("replay with retained queued/cancelled/completed evidence", err)
	}
	if err := store.SchemaReady(ctx); err != nil {
		t.Fatal("populated replay readiness", err)
	}
	t.Log("actual schema48/replay/readiness, non-owner RLS/dispatcher, HTTPS durable admission, audit rollback/no packets, built worker SIGKILL/reap/restart/generation2, stale owner denial, one accepted original batch, replay, queued and active UDP cancellation, bounded SIGTERM exit passed; actual vendor/estate/production remain unqualified")
}
