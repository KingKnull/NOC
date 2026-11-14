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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/discovery"
)

// This is actual PostgreSQL/non-owner/HTTPS component evidence against an
// explicitly disposable localhost endpoint. It does not qualify an IdP,
// production networks, remote execution or the complete NET-001 capability.
func TestDiscoveryInstalledNonOwnerPersistenceScopeAndEvidenceFences(t *testing.T) {
	if os.Getenv("NOC_TEST_DISCOVERY") != "disposable-lab" {
		t.Skip("NOC_TEST_DISCOVERY=disposable-lab and a dedicated literal-loopback noc_acceptance_lab administrator required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewTLSServer(server)
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client() // Trusts only the disposable server's actual CA.
	client.Timeout = 10 * time.Second
	defer client.CloseIdleConnections()
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/discovery"
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	call(monitoringLoopActor{}, "GET", base+"/plans", nil, 0, 401)
	body := discoveryBody(port)
	body["config"] = discovery.Config{SchemaVersion: 1, Targets: []string{"127.0.0.0/30"}, Exclusions: []string{"127.0.0.0", "127.0.0.2/31"}, Ports: []uint16{port}, TimeoutMS: 100, Concurrency: 2, BudgetSeconds: 2, ProbesPerSecond: 10}
	plan := call(requester, "POST", base+"/plans", body, 0, 201)
	if Num(plan, "target_count") != 1 {
		t.Fatal("excluded addresses remained in approved target count")
	}
	path := base + "/plans/" + Str(plan, "id")
	call(requester, "POST", path+"/approve", Object{"reason": "self approval must fail"}, Num(plan, "version"), 403)
	call(requester, "POST", path+"/runs", Object{"reason": "no authority"}, Num(plan, "version"), 412)
	plan = call(reviewer, "POST", path+"/approve", Object{"reason": "Separate approval of explicit disposable localhost scope"}, Num(plan, "version"), 200)

	// Hold an exact idempotency key across the original run and later retry.
	runBody, key := Object{"reason": "Actual approved disposable listener"}, ID()
	keyedRun := func(body Object, version int64, code int) Object {
		req, err := http.NewRequestWithContext(ctx, "POST", api.URL+path+"/runs", bytes.NewReader(Marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(requester.cookie)
		req.Header.Set("X-CSRF-Token", requester.csrf)
		req.Header.Set("Origin", api.URL)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", fmt.Sprint(version))
		req.Header.Set("Idempotency-Key", key)
		response, err := client.Do(req)
		if err != nil {
			t.Fatal("disposable HTTPS run failed")
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(response.Body, 131073))
		if err != nil || len(raw) > 131072 || response.StatusCode != code {
			t.Fatalf("run expected %d received %d", code, response.StatusCode)
		}
		var result Object
		if json.Unmarshal(raw, &result) != nil {
			t.Fatal("run response malformed")
		}
		return result
	}
	run := keyedRun(runBody, Num(plan, "version"), 200)
	if Str(run, "state") != "completed" || Num(run, "positive_observations") != 1 || Str(run, "inventory_state") != "review_required" {
		t.Fatal("actual run did not persist reviewed observation evidence")
	}
	var candidate Object
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		candidate, err = tx.Find(ctx, "inventory_candidates", Object{"connector_id": plan["connector_id"], "source_id": "discovery:ip:127.0.0.1"})
		return err
	}); err != nil || Str(candidate, "state") != "awaiting_review" || Str(candidate, "asset_id") != "" {
		t.Fatal("discovery bypassed reviewed inventory adoption", err)
	}
	originalClock, originalSnapshot := Str(candidate, "observed_at"), Str(candidate, "snapshot_id")
	imported := call(requester, "POST", "/api/v1/workspaces/"+CoreWorkspace+"/inventory_candidates/"+Str(candidate, "id")+"/import-inventory", Object{"name": "Reviewed disposable endpoint", "ip": "127.0.0.1", "type": "Server", "owner": "Lab operator", "service": "Test lab", "reason": "Explicit operator adoption"}, Num(candidate, "version"), 200)
	assetID := Str(imported, "asset_id")
	if assetID == "" {
		t.Fatal("reviewed asset missing")
	}
	_ = listener.Close()
	detail := call(requester, "GET", path, nil, 0, 200)
	currentPlan := monitoringProfile(detail, "plan")
	silent := call(requester, "POST", path+"/runs", Object{"reason": "Actual refusal after disposable listener shutdown"}, Num(currentPlan, "version"), 200)
	if Str(silent, "state") != "completed" || Num(silent, "positive_observations") != 0 {
		t.Fatal("silent run fabricated reachable observation")
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Find(ctx, "inventory_candidates", Object{"connector_id": plan["connector_id"], "source_id": "discovery:ip:127.0.0.1"})
		if err != nil {
			return err
		}
		asset, err := tx.Get(ctx, "assets", assetID)
		if err != nil {
			return err
		}
		if Str(current, "source_status") != "unobserved" || Str(current, "observed_at") != originalClock || Str(current, "snapshot_id") != originalSnapshot || Str(current, "asset_id") != assetID || Str(asset, "state") != "unknown" {
			t.Fatal("refusal changed configured asset or original source evidence")
		}
		var expected, positive, carried int
		var census bool
		if err := tx.sql.QueryRow(ctx, `SELECT expected_count FROM inventory_snapshots WHERE id=$1`, silent["snapshot_id"]).Scan(&expected); err != nil || expected != 0 {
			t.Fatal("silent snapshot fabricated observed records", err)
		}
		if err := tx.sql.QueryRow(ctx, `SELECT (data->>'positive_observations')::integer,(data->>'carried_observations')::integer,(data->>'census_complete')::boolean FROM audit_records WHERE action='inventory.published' AND resource_id=$1`, silent["snapshot_id"]).Scan(&positive, &carried, &census); err != nil || positive != 0 || carried != 1 || census {
			t.Fatal("actual inventory audit conflated carried and observed rows", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	retry := keyedRun(runBody, 1, 200)
	if Str(retry, "id") != Str(run, "id") || !bytes.Equal(Marshal(retry["result"]), Marshal(run["result"])) {
		t.Fatal("idempotent retry rescanned or changed original evidence")
	}
	keyedRun(Object{"reason": "Changed retry payload"}, 1, 409)

	for _, table := range []string{"discovery_plans", "discovery_runs"} {
		var forced bool
		if err := store.Pool.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid=$1::regclass`, table).Scan(&forced); err != nil || !forced {
			t.Fatal("discovery RLS was not forced", table, err)
		}
		for _, ws := range []string{"", ID()} {
			tx, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, `SELECT set_config('app.workspace_id',$1,true)`, ws)
			var count int
			if err == nil {
				err = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count)
			}
			_ = tx.Rollback(ctx)
			if err != nil || count != 0 {
				t.Fatal("unscoped/foreign runtime could read discovery rows", table, err)
			}
		}
	}
	assertDenied := func(query string, id any) {
		t.Helper()
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, err := tx.sql.Exec(ctx, query, id); return err })
		var pgError *pgconn.PgError
		if !errors.As(err, &pgError) || pgError.Code != "42501" {
			t.Fatal("runtime evidence/scope write was not fenced", err)
		}
	}
	assertDenied(`UPDATE discovery_plans SET data=jsonb_set(jsonb_set(data,'{config,ports}','[22]'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`, plan["id"])
	assertDenied(`UPDATE discovery_plans SET data=jsonb_set(jsonb_set(data,'{resolved_targets}','["127.0.0.2"]'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`, plan["id"])
	assertDenied(`UPDATE discovery_runs SET data=jsonb_set(jsonb_set(data,'{result,observed}','0'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`, run["id"])
	assertDenied(`DELETE FROM discovery_runs WHERE id=$1`, run["id"])
	read := call(requester, "GET", base+"/runs/"+Str(run, "id"), nil, 0, 200)
	if !bytes.Equal(Marshal(read["result"]), Marshal(run["result"])) {
		t.Fatal("denied writes damaged retained evidence")
	}
	t.Logf("actual PostgreSQL17/schema%d, non-owner forced RLS, verified ephemeral TLS/session/CSRF, independent approval, exclusions, TCP success/refusal, reviewed adoption, retained retry and immutable evidence passed; estate/IdP/IPv6-ICMP/SNMP remain unqualified", dbschema.Current)
}
