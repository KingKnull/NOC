package platform

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/discovery"
)

func discoveryFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	// Test the real handlers while root integrates the route-registration call.
	f.s.mux = http.NewServeMux()
	f.s.registerDiscoveryRoutes()
	f.s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/{kind}/{id}/{action}", f.s.action)
	return f
}

func discoveryBody(port uint16) Object {
	return Object{"name": "Disposable localhost discovery", "site": "Tripoli DC", "reason": "Explicit test-only target approval", "validity_minutes": 10, "config": discovery.Config{SchemaVersion: 1, Targets: []string{"127.0.0.1"}, Exclusions: []string{}, Ports: []uint16{port}, TimeoutMS: 100, Concurrency: 1, BudgetSeconds: 2, ProbesPerSecond: 10}}
}

func discoveryCreate(t *testing.T, f *fixture, port uint16) Object {
	t.Helper()
	r := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/discovery/plans", discoveryBody(port), 0, "plan-fixture")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func discoveryApproveFixture(t *testing.T, f *fixture, plan Object) (Object, string) {
	t.Helper()
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/discovery/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Separate authorized test reviewer"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r), reviewer
}

func TestDiscoveryNewServerRoutesRequireAuthenticationAndCurrentSite(t *testing.T) {
	f := newFixture(t) // Uses root's actual NewServer registration and middleware.
	base := "/api/v1/workspaces/" + CoreWorkspace + "/discovery/plans"
	if r := f.do("GET", base, nil, 0, false); r.Code != 401 {
		t.Fatal("route missing or unauthenticated", r.Code, r.Body.String())
	}
	plan := discoveryCreate(t, f, 443)
	r := f.do("GET", base, nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), Str(plan, "id")) {
		t.Fatal("NewServer discovery routes not integrated", r.Code, r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Foreign site"}
	f.auth.mu.Unlock()
	r = f.do("GET", base+"/"+Str(plan, "id"), nil, 0, true)
	if r.Code != 404 {
		t.Fatal("changed site authority exposed plan", r.Code, r.Body.String())
	}
}

func TestDiscoveryApprovalRolesScopeExpiryAndRetryContracts(t *testing.T) {
	f := discoveryFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/discovery/plans"
	if r := f.do("POST", base, discoveryBody(443), 0, false); r.Code != 401 {
		t.Fatal("unauthenticated proposal", r.Code)
	}
	unsafe := discoveryBody(443)
	unsafe["config"] = discovery.Config{SchemaVersion: 1, Targets: []string{"0.0.0.0/0"}, Ports: []uint16{443}, TimeoutMS: 100, Concurrency: 1, BudgetSeconds: 2, ProbesPerSecond: 10}
	if r := f.keyed(base, unsafe, 0, "unsafe-plan"); r.Code != 400 {
		t.Fatal("unbounded discovery accepted", r.Body.String())
	}
	plan := discoveryCreate(t, f, 443)
	path := base + "/" + Str(plan, "id")
	if r := f.keyed(base, discoveryBody(443), 0, "plan-fixture"); r.Code != 201 || Str(decodeObject(t, r), "id") != Str(plan, "id") {
		t.Fatal("plan retry created new identity", r.Body.String())
	}
	changed := discoveryBody(443)
	changed["reason"] = "Changed fixture reason"
	if r := f.keyed(base, changed, 0, "plan-fixture"); r.Code != 409 {
		t.Fatal("changed idempotent proposal accepted", r.Body.String())
	}
	if r := f.do("POST", path+"/approve", Object{"reason": "self"}, Num(plan, "version"), true); r.Code != 403 {
		t.Fatal("self-approved scan", r.Body.String())
	}
	if r := f.keyed(path+"/runs", Object{"reason": "unapproved"}, Num(plan, "version"), "unapproved"); r.Code != 412 {
		t.Fatal("unapproved scan started", r.Body.String())
	}
	plan, reviewer := discoveryApproveFixture(t, f, plan)
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Sites = []string{"Other site"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, reviewer)
	if r := f.do("GET", path, nil, 0, true); r.Code != 404 {
		t.Fatal("foreign-site read", r.Code, r.Body.String())
	}
	restore()
	if r := f.keyed(path+"/runs", Object{"reason": "approver lost authority"}, Num(plan, "version"), "stale-approver"); r.Code != 404 {
		t.Fatal("revoked approver scope allowed new probe", r.Code, r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Sites = nil
	f.auth.mu.Unlock()
	expiry, _ := time.Parse(time.RFC3339Nano, Str(plan, "expires_at"))
	f.store.Clock = func() time.Time { return expiry.Add(time.Second) }
	if r := f.keyed(path+"/runs", Object{"reason": "expired"}, Num(plan, "version"), "expired"); r.Code != 412 {
		t.Fatal("expired approval allowed scan", r.Code, r.Body.String())
	}
}

func TestDiscoveryRealTCPToReviewedInventoryPreservesSilenceAndOriginalEvidence(t *testing.T) {
	f := discoveryFixture(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	plan := discoveryCreate(t, f, port)
	plan, _ = discoveryApproveFixture(t, f, plan)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/discovery/plans/" + Str(plan, "id")
	r := f.keyed(path+"/runs", Object{"reason": "Actual disposable localhost probe"}, Num(plan, "version"), "run-one")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if Str(run, "state") != "completed" || Str(run, "inventory_state") != "review_required" || Num(run, "positive_observations") != 1 {
		t.Fatal("probe not retained/published", run)
	}
	var result discovery.Result
	if json.Unmarshal(Marshal(run["result"]), &result) != nil || len(result.Observations) != 1 || result.Observations[0].Probes[0].State != "connected" {
		t.Fatal("real probe evidence missing", run)
	}
	var candidate Object
	if err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		candidate, err = tx.Find(context.Background(), "inventory_candidates", Object{"connector_id": plan["connector_id"], "source_id": "discovery:ip:127.0.0.1"})
		if err != nil {
			return err
		}
		snapshot, err := tx.inventorySnapshot(context.Background(), Str(run, "snapshot_id"))
		if err != nil || Str(snapshot, "state") != "completed" || Num(snapshot, "expected_count") != 1 {
			t.Fatal("original snapshot missing", snapshot, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if Str(candidate, "state") != "awaiting_review" || Str(candidate, "asset_id") != "" {
		t.Fatal("discovery silently adopted asset", candidate)
	}
	observedAt := Str(candidate, "observed_at")
	if observedAt != result.Observations[0].ObservedAt {
		t.Fatal("candidate clock is publication time rather than actual probe time", observedAt, result)
	}
	importPath := "/api/v1/workspaces/" + CoreWorkspace + "/inventory_candidates/" + Str(candidate, "id") + "/import-inventory"
	r = f.keyed(importPath, Object{"name": "Operator-reviewed local endpoint", "ip": "127.0.0.1", "type": "Server", "owner": "Test operator", "service": "Disposable lab", "reason": "Explicit reviewed adoption"}, Num(candidate, "version"), "adopt-address")
	if r.Code != 200 {
		t.Fatal("existing inventory review failed", r.Code, r.Body.String())
	}
	assetID := Str(decodeObject(t, r), "asset_id")
	if assetID == "" {
		t.Fatal("reviewed asset missing")
	}
	_ = listener.Close()
	response := f.do("GET", path, nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	var planResponse struct {
		Plan Object `json:"plan"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &planResponse)
	r = f.keyed(path+"/runs", Object{"reason": "Observe refusal after fixture shutdown"}, Num(planResponse.Plan, "version"), "run-two")
	if r.Code != 200 || Str(decodeObject(t, r), "state") != "completed" {
		t.Fatal(r.Code, r.Body.String())
	}
	secondRun := decodeObject(t, r)
	if err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Find(context.Background(), "inventory_candidates", Object{"connector_id": plan["connector_id"], "source_id": "discovery:ip:127.0.0.1"})
		if err != nil {
			return err
		}
		asset, err := tx.Get(context.Background(), "assets", assetID)
		if err != nil {
			return err
		}
		if Str(current, "source_status") != "unobserved" || Str(current, "observed_at") != observedAt || Str(current, "asset_id") != assetID || Str(asset, "state") != "unknown" {
			t.Fatal("silence fabricated absence/freshness or modified configured asset", current, asset)
		}
		snapshot, err := tx.inventorySnapshot(context.Background(), Str(secondRun, "snapshot_id"))
		if err != nil || Num(snapshot, "expected_count") != 0 {
			t.Fatal("silent scan fabricated observed snapshot records", snapshot, err)
		}
		foundAudit := false
		for _, audit := range tx.mem.Audit[CoreWorkspace] {
			if Str(audit, "resource_id") == Str(secondRun, "snapshot_id") && Str(audit, "action") == "inventory.published" {
				metadata := monitoringProfile(audit, "data")
				if Num(metadata, "source_records") != 0 || Num(metadata, "positive_observations") != 0 || Num(metadata, "carried_observations") != 1 || metadata["census_complete"] != false {
					t.Fatal("audit conflated carried rows and observed coverage", audit)
				}
				foundAudit = true
			}
		}
		if !foundAudit {
			t.Fatal("positive-only discovery publication audit missing")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r = f.keyed(path+"/runs", Object{"reason": "Actual disposable localhost probe"}, 1, "run-one")
	if r.Code != 200 || Str(decodeObject(t, r), "id") != Str(run, "id") || !strings.Contains(r.Body.String(), "connected") {
		t.Fatal("retry repeated scan or lost original result", r.Code, r.Body.String())
	}
}
