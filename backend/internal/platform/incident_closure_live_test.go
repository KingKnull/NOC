package platform

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestIncidentClosureLivePGXTransitionsScopeAndCommit(t *testing.T) {
	if os.Getenv("NOC_CLOSURE_TEST") != "disposable-lab" {
		t.Skip("explicit incident closure disposable-lab runner required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	start := time.Now().UTC().Truncate(time.Second)
	now := start
	store.Clock = func() time.Time { return now }
	auth := NewAuth(store)
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1", FrontendDir: filepath.Join(root, "frontend/dist")}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewTLSServer(s)
	defer api.Close()
	s.Config.PublicURL = api.URL
	actor, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, expected int) Object {
		return monitoringLoopCall(t, ctx, api.Client(), api.URL, actor, method, path, body, version, "", expected)
	}
	incident := call(actor, "POST", base+"/incidents", Object{"summary": "Closure pilot fixture", "priority": "P2", "site": "Closure pilot", "description": "private-closure-narrative"}, 0, 201)
	transition := func(state string) {
		now = now.Add(time.Second)
		incident = call(actor, "POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": state, "evidence": "private-closure-evidence"}, Num(incident, "version"), 200)
	}
	path := base + "/reports/incidents?site=Closure%20pilot&from=" + Stamp(start) + "&to=" + Stamp(start.Add(time.Second))
	report := func(samples, notClosed int64) Object {
		r := call(actor, "GET", path, nil, 0, 200)
		c := r["summary"].(map[string]any)["closure"].(map[string]any)
		if Num(Object(c), "samples") != samples || Num(Object(c), "not_currently_closed") != notClosed || strings.Contains(string(Marshal(r)), "private-closure") {
			t.Fatal("incorrect current closure or narrative export", r)
		}
		return r
	}
	transition("investigating")
	transition("monitoring")
	transition("resolved")
	report(0, 1)
	transition("closed")
	report(1, 0)
	transition("investigating")
	report(0, 1)
	transition("monitoring")
	transition("resolved")
	transition("closed")
	r := report(1, 0)
	if Str(Object(r["summary"].(map[string]any)["closure"].(map[string]any)), "total_nanoseconds") != "8000000000" {
		t.Fatal("closure did not use original opening", r)
	}
	// Read through an independent pool to prove clocks were committed, not UI-local.
	reopened, err := Open(ctx, Config{DatabaseURL: store.Pool.Config().ConnString()})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Pool.Close()
	if err = reopened.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.reportRows(ctx, "incidents", Membership{ID: CoreWorkspace, Role: "admin"}, "Closure pilot")
		if err != nil {
			return err
		}
		stats, _ := incidentReport(rows, start, start.Add(time.Second), now)
		if len(rows) != 1 || Str(rows[0], "reopened_at") == "" || Str(stats["closure"].(Object), "total_nanoseconds") != "8000000000" {
			return fmt.Errorf("committed closure/reopening projection absent")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The built React console reads this actual PG-backed HTTPS report. Session
	// material stays in an exclusive private temporary file, never in artifacts.
	artifact := os.Getenv("NOC_CLOSURE_ARTIFACT_DIR")
	sessionPath := filepath.Join(t.TempDir(), "browser-session.json")
	if err = os.WriteFile(sessionPath, Marshal(Object{"origin": api.URL, "cookie": actor.cookie.Value, "workspace": CoreWorkspace, "from": Stamp(start.Truncate(time.Minute)), "to": Stamp(start.Truncate(time.Minute).Add(time.Minute)), "artifact": artifact}), 0600); err != nil {
		t.Fatal(err)
	}
	node := os.Getenv("NOC_NODE")
	if node == "" {
		node = "node"
	}
	command := exec.CommandContext(ctx, node, filepath.Join(root, "frontend/scripts/live-incident-closure.mjs"))
	command.Dir = root
	command.Env = append(os.Environ(), "NOC_CLOSURE_BROWSER_SESSION_FILE="+sessionPath)
	output, err := command.CombinedOutput()
	if writeErr := os.WriteFile(filepath.Join(artifact, "browser.txt"), output, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatalf("built console closure browser failed: %v", err)
	}
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='["Foreign"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, second, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	call(reviewer, "GET", path, nil, 0, 404)
	empty := call(reviewer, "GET", base+"/reports/incidents?from="+Stamp(start)+"&to="+Stamp(start.Add(time.Second)), nil, 0, 200)
	if Num(Object(empty["summary"].(map[string]any)), "cohort_incidents") != 0 {
		t.Fatal("foreign site disclosed closure", empty)
	}
	call(monitoringLoopActor{}, "GET", path, nil, 0, 401)
	var audits int
	if err = owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action='report.json' AND workspace_id=$1`, CoreWorkspace).Scan(&audits); err != nil || audits != 6 {
		t.Fatal("report audit not committed", err, audits)
	}
	if _, err = owner.Exec(ctx, `CREATE FUNCTION closure_commit_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'explicit closure report commit fault' USING ERRCODE='23514'; END $$; CREATE CONSTRAINT TRIGGER closure_commit_fault AFTER INSERT ON audit_records DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.action='report.json') EXECUTE FUNCTION closure_commit_fault()`); err != nil {
		t.Fatal(err)
	}
	failed := call(actor, "GET", path, nil, 0, 500)
	if failed["summary"] != nil || failed["items"] != nil {
		t.Fatal("report delivered before failed audit commit", failed)
	}
	var after int
	if err = owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action='report.json' AND workspace_id=$1`, CoreWorkspace).Scan(&after); err != nil || after != audits {
		t.Fatal("failed audit committed", err)
	}
	t.Log("CLOSURE_PILOT: actual HTTPS creation/resolve/close/reopen/reclose, original-opening duration8s, independent non-owner PG reload, site revocation, unauthenticated denial and deferred audit-COMMIT failure passed; labeled development clocks/identities, no production qualification")
}
