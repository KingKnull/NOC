package platform

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDashboardsInstalled(t *testing.T) {
	if os.Getenv("NOC_DASHBOARD_TEST") != "disposable-lab" {
		t.Skip("explicit isolated dashboard PostgreSQL/browser runner required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 210*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, secondary := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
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
	actor := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reader := monitoringLoopSession(t, ctx, auth, secondary)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(a monitoringLoopActor, method, path string, body any, version int64, status int) Object {
		return monitoringLoopCall(t, ctx, api.Client(), api.URL, a, method, path, body, version, "", status)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 231; i++ {
			site := "Tripoli DC"
			if i == 230 {
				site = "Benghazi"
			}
			for _, table := range []string{"assets", "alerts"} {
				row := NewObject(tx.now, Object{"name": "Lab asset", "summary": "Lab: source requires investigation", "site": site, "state": "firing", "severity": "critical", "evidence": Object{"secret": "never-export-private-evidence"}})
				if e := tx.Put(ctx, table, row, 0); e != nil {
					return e
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("owned lab administrator unavailable")
	}
	defer owner.Close(context.Background())
	var installedSchema int
	var installedPostgres string
	if err = owner.QueryRow(ctx, "SELECT max(version) FROM schema_migrations").Scan(&installedSchema); err != nil {
		t.Fatal(err)
	}
	if err = owner.QueryRow(ctx, "SHOW server_version").Scan(&installedPostgres); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `UPDATE memberships SET role='operator',sites='["Tripoli DC"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, secondary, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	dashboard := call(actor, "POST", base+"/dashboards", dashboardBody("Lab scoped dashboard", "Tripoli DC", testDashboardDefinition()), 0, 200)
	id := Str(dashboard, "id")
	call(reader, "POST", base+"/dashboards/"+id+"/apply", Object{}, 1, 200)
	data := call(actor, "GET", base+"/dashboards/"+id+"/data", nil, 1, 200)
	widgets := data["widgets"].([]any)
	if Num(widgets[0].(map[string]any), "total") != 230 || Num(widgets[1].(map[string]any), "total") != 230 || len(widgets[1].(map[string]any)["items"].([]any)) != 8 || strings.Contains(string(Marshal(data)), "never-export-private-evidence") {
		t.Fatal("incorrect scoped projection")
	}
	call(reader, "PATCH", base+"/dashboards/"+id, dashboardBody("Unauthorized", "Tripoli DC", testDashboardDefinition()), 1, 404)
	call(reader, "POST", base+"/dashboards", dashboardBody("Unauthorized workspace", "", testDashboardDefinition()), 0, 404)
	reopened, err := Open(ctx, Config{DatabaseURL: store.Pool.Config().ConnString()})
	if err != nil {
		t.Fatal(err)
	}
	if err = reopened.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sharedViewGet(ctx, id)
		if e != nil {
			return e
		}
		if Num(row, "version") != 1 || Str(row, "name") != "Lab scoped dashboard" {
			return fmt.Errorf("persisted dashboard differs")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reopened.Pool.Close()
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ID()); err != nil {
		t.Fatal(err)
	}
	var foreignCount int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM shared_views WHERE id=$1", id).Scan(&foreignCount); err != nil || foreignCount != 0 {
		t.Fatal("RLS leaked dashboard")
	}
	tx.Rollback(ctx)
	tx, err = store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", CoreWorkspace)
	if _, err = tx.Exec(ctx, "UPDATE shared_view_versions SET data=data WHERE view_id=$1", id); err == nil {
		t.Fatal("runtime rewrote history")
	}
	tx.Rollback(ctx)
	artifact := os.Getenv("NOC_DASHBOARD_ARTIFACT_DIR")
	sessionPath := filepath.Join(t.TempDir(), "browser-session.json")
	if err = os.WriteFile(sessionPath, Marshal(Object{"origin": api.URL, "cookie": actor.cookie.Value, "workspace": CoreWorkspace, "dashboard": id, "artifact": artifact}), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, os.Getenv("NOC_NODE"), filepath.Join(root, "frontend/scripts/installed-dashboards.mjs"))
	command.Dir = root
	command.Env = append(os.Environ(), "NOC_DASHBOARD_BROWSER_SESSION_FILE="+sessionPath)
	output, err := command.CombinedOutput()
	if writeErr := os.WriteFile(filepath.Join(artifact, "browser.log"), output, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatalf("compiled dashboard browser failed: %v", err)
	}
	current := call(actor, "GET", base+"/dashboards/"+id, nil, 0, 200)
	if Num(current, "version") < 2 {
		t.Fatal("browser edit did not persist")
	}
	call(actor, "GET", base+"/dashboards/"+id+"/data", nil, 1, 412)
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='["Benghazi"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, secondary, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "/data", "/history"} {
		call(reader, "GET", base+"/dashboards/"+id+suffix, nil, Num(current, "version"), 404)
	}
	if _, err = owner.Exec(ctx, "UPDATE users SET active=false WHERE id=$1", secondary); err != nil {
		t.Fatal(err)
	}
	call(reader, "GET", base+"/dashboard-widgets", nil, 0, 401)
	retired := call(actor, "POST", base+"/dashboards/"+id+"/retire", Object{"reason": "Retained lab retirement"}, Num(current, "version"), 200)
	call(actor, "GET", base+"/dashboards/"+id+"/data", nil, Num(retired, "version"), 404)
	restored := call(actor, "POST", base+"/dashboards/"+id+"/restore", Object{"reason": "Reviewed lab restore"}, Num(retired, "version"), 200)
	history := call(actor, "GET", base+"/dashboards/"+id+"/history", nil, 0, 200)
	if len(history["items"].([]any)) != int(Num(restored, "version")) {
		t.Fatal("retained revision history incomplete")
	}
	var audits int
	if err = owner.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND resource_id=$2", CoreWorkspace, id).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits < 4 {
		t.Fatal("definition/open audit missing")
	}
	fmt.Println("DASHBOARD_INSTALLED " + string(Marshal(Object{"status": "PASSED", "non_owner_postgresql": true, "schema": installedSchema, "postgres_version": installedPostgres, "records_per_site": 230, "max_items": 8, "persistence": true, "rls": true, "history_immutable": true, "revision_conflict": true, "site_revocation": true, "disabled_user": true, "retire_restore": true, "audited_opens_mutations": true, "browser_api_mocks": false, "production_qualified": false})))
}
