package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Disposable PostgreSQL17/current-schema, restricted RLS runtime, actual HTTPS
// and a loopback scripted SNMP agent. This is component-lab evidence, not a
// real vendor, IdP, multi-replica rolling rotation or production qualification.
func TestSNMPCredentialLiveAuditRollbackRotationAndIsolation(t *testing.T) {
	if os.Getenv("NOC_TEST_SNMP_CREDENTIALS") != "disposable-lab" {
		t.Skip("NOC_TEST_SNMP_CREDENTIALS=disposable-lab and owned loopback noc_acceptance_lab PostgreSQL17 administrator required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("disposable owner unavailable")
	}
	defer owner.Close(context.Background())
	var datagrams atomic.Int32
	agent := startMiniAgentWithHook(t, "community-secret-99", func() { datagrams.Add(1) })
	snmpEnv(t)
	provision := strings.ReplaceAll(snmpTestSecrets, "192.0.2.10:161", agent.addr())
	credentialFile := filepath.Join(snmpPrivateFixtureDir(t), "credentials.json")
	if err := os.WriteFile(credentialFile, []byte(provision), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_SNMP_CREDENTIALS", "")
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", credentialFile)
	auth := NewAuth(store)
	startServer := func() (*Server, *httptest.Server, *http.Client) {
		if err := LoadSecretEnv(); err != nil {
			t.Fatal("executable secret bootstrap", err)
		}
		if os.Getenv("NOC_SNMP_CREDENTIALS") != "" {
			t.Fatal("SNMP file copied into environment")
		}
		s, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
		if err != nil {
			t.Fatal(err)
		}
		api := httptest.NewTLSServer(s)
		s.Config.PublicURL = api.URL
		client := api.Client()
		client.Timeout = 20 * time.Second
		t.Cleanup(func() { client.CloseIdleConnections(); api.Close() })
		return s, api, client
	}
	_, api, client := startServer()
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, second)
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	keyed := func(path string, body Object, version int64, key string, code int) Object {
		req, err := http.NewRequestWithContext(ctx, "POST", api.URL+path, bytes.NewReader(Marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(requester.cookie)
		req.Header.Set("Origin", api.URL)
		req.Header.Set("X-CSRF-Token", requester.csrf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", fmt.Sprint(version))
		req.Header.Set("Idempotency-Key", key)
		response, err := client.Do(req)
		if err != nil {
			t.Fatal("controlled HTTPS request failed")
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(response.Body, 131073))
		if err != nil || len(raw) > 131072 {
			t.Fatal("bounded response unavailable")
		}
		snmpNoSecrets(t, "actual HTTPS", string(raw))
		var out Object
		if json.Unmarshal(raw, &out) != nil || response.StatusCode != code {
			t.Fatalf("request expected %d got %d code=%s", code, response.StatusCode, Str(out, "code"))
		}
		return out
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	c := call(requester, "POST", base+"/connectors", Object{"name": "SNMP credential lab", "kind": "telegraf", "site": "Tripoli DC"}, 0, 201)
	a := call(requester, "POST", base+"/assets", Object{"name": "SNMP observer fixture", "type": "Switch", "connector_id": c["id"], "source_id": "snmp:fixture", "site": "Tripoli DC"}, 0, 201)
	profile := call(requester, "POST", base+"/topology/profiles", topologyProposal(Str(c, "id"), Str(a, "id"), "observer-a"), 0, 201)
	profile = call(reviewer, "POST", base+"/topology/profiles/"+Str(profile, "id")+"/approve", Object{"reason": "Independent controlled loopback observer approval"}, Num(profile, "version"), 200)
	plan := call(requester, "POST", base+"/snmp/plans", snmpPlanBody(profile, []string{agent.addr()}, "test-v2c", 100), 0, 201)
	plan = call(reviewer, "POST", base+"/snmp/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent controlled credential grant approval"}, Num(plan, "version"), 200)
	path := base + "/snmp/plans/" + Str(plan, "id") + "/runs"
	body := Object{"reason": "Controlled SQL and loopback credential audit"}
	// Failure of the dedicated audit must undo the run, active-plan pointer and
	// start audit/idempotency state before the first actual UDP datagram.
	_, err = owner.Exec(ctx, `CREATE FUNCTION snmp_test_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='snmp.credential.accessed' THEN RAISE EXCEPTION 'controlled credential audit failure'; END IF; RETURN NEW; END$$; CREATE TRIGGER snmp_test_audit_failure BEFORE INSERT ON audit_records FOR EACH ROW EXECUTE FUNCTION snmp_test_audit_failure();`)
	if err != nil {
		t.Fatal(err)
	}
	keyed(path, body, Num(plan, "version"), "sql-audit-run", 500)
	var runs, accesses, starts int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM snmp_runs),(SELECT count(*) FROM audit_records WHERE action='snmp.credential.accessed'),(SELECT count(*) FROM audit_records WHERE action='snmp.started')`).Scan(&runs, &accesses, &starts); err != nil || runs != 0 || accesses != 0 || starts != 0 || datagrams.Load() != 0 {
		t.Fatal("audit failure allowed network/persistence", err, runs, accesses, starts, datagrams.Load())
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER snmp_test_audit_failure ON audit_records; DROP FUNCTION snmp_test_audit_failure();`); err != nil {
		t.Fatal(err)
	}
	run := keyed(path, body, Num(plan, "version"), "sql-audit-run", 200)
	if Str(run, "state") != "completed" || datagrams.Load() == 0 {
		t.Fatal("audited real collection did not complete")
	}
	sent := datagrams.Load()
	retry := keyed(path, body, Num(plan, "version"), "sql-audit-run", 200)
	if Str(retry, "id") != Str(run, "id") || datagrams.Load() != sent {
		t.Fatal("idempotent replay polled again")
	}
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action='snmp.credential.accessed' AND data->>'credential_revision'='r1' AND data->>'credential_ref'='test-v2c' AND data->>'plan_id'=$1`, Str(plan, "id")).Scan(&accesses); err != nil || accesses != 1 {
		t.Fatal("durable credential audit missing/duplicated", err, accesses)
	}
	// Same reference, new startup revision: retained plan readable, execution
	// denied; a new exact plan and independent approval restores authorized use.
	client.CloseIdleConnections()
	api.Close()
	if err := os.WriteFile(credentialFile, []byte(strings.ReplaceAll(provision, `"r1"`, `"r2"`)), 0600); err != nil {
		t.Fatal(err)
	}
	_, api, client = startServer()
	detail := call(requester, "GET", base+"/snmp/plans/"+Str(plan, "id"), nil, 0, 200)
	current := monitoringProfile(detail, "plan")
	keyed(path, body, Num(current, "version"), "rotated-old-plan", 412)
	if datagrams.Load() != sent {
		t.Fatal("stale credential pin sent datagrams after restart")
	}
	proposal := snmpPlanBody(profile, []string{agent.addr()}, "test-v2c", 100)
	proposal["config"].(Object)["credential_revision"] = "r2"
	next := call(requester, "POST", base+"/snmp/plans", proposal, 0, 201)
	next = call(reviewer, "POST", base+"/snmp/plans/"+Str(next, "id")+"/approve", Object{"reason": "Fresh independently reviewed rotation pin"}, Num(next, "version"), 200)
	fresh := keyed(base+"/snmp/plans/"+Str(next, "id")+"/runs", body, Num(next, "version"), "rotated-new-plan", 200)
	if Str(fresh, "state") != "completed" || datagrams.Load() <= sent {
		t.Fatal("fresh approved revision did not collect")
	}
	if _, err := owner.Exec(ctx, `UPDATE memberships SET sites='["Other site"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, BootstrapUser, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	hidden := call(requester, "GET", base+"/snmp/credentials", nil, 0, 200)
	if len(topologyItems(t, hidden, "credentials")) != 0 {
		t.Fatal("current SQL site restriction exposed credential references")
	}
	call(requester, "GET", "/api/v1/workspaces/"+LabWorkspace+"/snmp/credentials", nil, 0, 404)
	t.Log("actual PostgreSQL17/current schema, non-owner forced RLS, HTTPS/session/CSRF, exact loopback UDP, audit failure rollback/no datagrams, idempotent audit/replay, restart revision/fresh approval and current site/workspace denials passed; vendor/IdP/multi-replica/production remain unqualified")
}
