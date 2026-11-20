package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/logintel"
)

// Actual stores and HTTPS, with explicitly synthetic labelled events. This is
// persistence/lifecycle evidence, not operational accuracy or native capture.
func TestAnomalyPostgresVictoriaLogsLifecycle(t *testing.T) {
	if os.Getenv("NOC_TEST_LOG_ANOMALY") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17/VictoriaLogs anomaly lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewer := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_LOGS_URL", "")
	t.Setenv("NOC_TELEMETRY_URL", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(directory, "originals"), Key: bytes.Repeat([]byte{17}, 32), MaxBytes: 8 << 20, MaxEvents: 500})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	binary := os.Getenv("NOC_TEST_VICTORIALOGS_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute reviewed VictoriaLogs executable required")
	}
	password := Token() + Token()
	passwordFile := filepath.Join(directory, "store.password")
	if err = os.WriteFile(passwordFile, []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	log, err := os.OpenFile(filepath.Join(directory, "victorialogs.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	process := exec.CommandContext(ctx, binary, "-httpListenAddr="+address, "-storageDataPath="+filepath.Join(directory, "store"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+passwordFile, "-memory.allowedBytes=67108864", "-search.maxQueryLen=64KiB", "-defaultParallelReaders=2")
	process.Stdout, process.Stderr = log, log
	if err = process.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- process.Wait(); log.Close() }()
	defer func() {
		process.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			process.Process.Kill()
			<-done
		}
	}()
	backend, err := logintel.NewVictoriaLogs("http://"+address, password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Client.CloseIdleConnections()
	deadline := time.Now().Add(10 * time.Second)
	for !backend.Health(ctx).Available {
		if time.Now().After(deadline) {
			t.Fatal("isolated store readiness failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	server.Logs = &LogRuntime{Journal: journal, Backend: backend}
	host := httptest.NewTLSServer(server)
	defer host.Close()
	server.Config.PublicURL = host.URL
	actor := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	client := host.Client()
	client.Timeout = 15 * time.Second
	defer client.CloseIdleConnections()
	base := "/api/v1/workspaces/" + CoreWorkspace + "/logs"
	call := func(method, path string, body any, version int64, status int) Object {
		return monitoringLoopCall(t, ctx, client, host.URL, actor, method, path, body, version, "", status)
	}
	source := call("POST", base+"/sources", Object{"name": "Synthetic anomaly lifecycle fixture", "site": "lab", "source_type": "linux", "timezone": "UTC"}, 0, 201)
	reviewerActor := monitoringLoopSession(t, ctx, auth, reviewer)
	source = monitoringLoopCall(t, ctx, client, host.URL, reviewerActor, "POST", base+"/sources/"+Str(source, "id")+"/enable", Object{"reason": "review synthetic disposable anomaly fixture"}, Num(source, "version"), "", 200)
	now := time.Now().UTC().Truncate(time.Minute)
	store.Clock = func() time.Time { return now }
	cfg := Object{"type": "volume", "name": "Synthetic volume check", "site": "lab", "group_by": []string{"hostname"}, "window_seconds": 60, "threshold": 3.5, "min_samples": 4, "learning_seconds": 3600}
	detector := call("POST", base+"/detectors", cfg, 0, 201)
	cfg["state"], cfg["enabled"] = "enabled", true
	detector = call("PUT", base+"/detectors/"+Str(detector, "id"), cfg, Num(detector, "version"), 200)
	events := make([]logintel.Event, 0, 130)
	add := func(at time.Time, count int) {
		for i := 0; i < count; i++ {
			raw := []byte(fmt.Sprintf("synthetic anomaly fixture heartbeat %d", len(events)))
			event, err := logintel.Normalize(raw, logintel.NormalizeOptions{EventID: ID(), WorkspaceID: CoreWorkspace, Site: "lab", SourceID: Str(source, "id"), ReceivedAt: now.Add(-time.Second)})
			if err != nil {
				t.Fatal(err)
			}
			event.Timestamp, event.Hostname, event.SourceType = at, "synthetic-lab-host", "linux"
			if _, _, err := journal.Put(ctx, event); err != nil {
				t.Fatal(err)
			}
			events = append(events, event)
		}
	}
	for bucket := 6; bucket >= 1; bucket-- {
		add(now.Add(-time.Duration(bucket)*time.Minute), 5)
	}
	writeAndWait := func() {
		if err := backend.Write(ctx, events); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			result, err := backend.Search(ctx, logintel.SearchRequest{Scope: logintel.Scope{WorkspaceID: CoreWorkspace}, From: now.Add(-time.Hour), To: now, AsOf: now, Limit: 200})
			if err == nil && len(result.Events) == len(events) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("actual events not searchable: %v", err)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	writeAndWait()
	start := time.Now()
	stats, err := server.RunAnomalyCycle(ctx, CoreWorkspace)
	if err != nil || stats.Emitted != 0 || stats.Baselines == 0 {
		t.Fatalf("steady training: %+v %v", stats, err)
	}
	t.Logf("synthetic steady cycle: %d events, %0.6fs", stats.Examined, time.Since(start).Seconds())
	add(now.Add(-time.Minute), 100)
	writeAndWait()
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	beforeFailure := anomalyStateSnapshot(t, store)
	if _, err := owner.Exec(ctx, `CREATE FUNCTION anomaly_fixture_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'labelled anomaly commit failure'; END $$; CREATE TRIGGER anomaly_fixture_failure BEFORE INSERT ON alerts FOR EACH ROW EXECUTE FUNCTION anomaly_fixture_failure()`); err != nil {
		t.Fatal(err)
	}
	failed, failureErr := server.RunAnomalyCycle(ctx, CoreWorkspace)
	if failureErr == nil || failed.Emitted != 0 || failed.Baselines != 0 || failed.State != "commit_failed" {
		t.Fatalf("failed SQL commit was reported successful: %+v %v", failed, failureErr)
	}
	if after := anomalyStateSnapshot(t, store); after != beforeFailure {
		t.Fatal("failed SQL alert commit retained partial baseline/anomaly state")
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER anomaly_fixture_failure ON alerts; DROP FUNCTION anomaly_fixture_failure()`); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	stats, err = server.RunAnomalyCycle(ctx, CoreWorkspace)
	if err != nil || stats.Emitted != 1 {
		t.Fatalf("burst detection: %+v %v", stats, err)
	}
	t.Logf("synthetic burst cycle: %d events, %0.6fs", stats.Examined, time.Since(start).Seconds())
	page := call("GET", base+"/anomalies", nil, 0, 200)
	var rows []Object
	if err := json.Unmarshal(Marshal(page["items"]), &rows); err != nil || len(rows) != 1 {
		t.Fatal("actual anomaly queue", err, len(rows))
	}
	anomaly := rows[0]
	if Str(anomaly, "site") != "lab" || Str(anomaly, "alert_id") == "" || Str(anomaly, "explanation") == "" {
		t.Fatal("anomaly missing scope/alert/explanation")
	}
	// Rebuild the API against retained SQL and original/index storage.
	replacement, err := NewServer(ctx, server.Config, store, NewAuth(store))
	if err != nil {
		t.Fatal(err)
	}
	replacement.Logs = &LogRuntime{Journal: journal, Backend: backend}
	restarted := httptest.NewTLSServer(replacement)
	defer restarted.Close()
	replacement.Config.PublicURL = restarted.URL
	client2 := restarted.Client()
	defer client2.CloseIdleConnections()
	retained := monitoringLoopCall(t, ctx, client2, restarted.URL, actor, "GET", base+"/anomalies/"+Str(anomaly, "id"), nil, 0, "", 200)
	if Str(retained, "alert_id") != Str(anomaly, "alert_id") {
		t.Fatal("restart lost anomaly/alert identity")
	}
	if repeated, err := replacement.RunAnomalyCycle(ctx, CoreWorkspace); err != nil || repeated.Emitted != 0 {
		t.Fatalf("replay duplicated anomaly: %+v %v", repeated, err)
	}
	call("POST", base+"/anomalies/"+Str(anomaly, "id")+"/feedback", Object{"feedback": "true_positive"}, 0, 428)
	call("POST", base+"/anomalies/"+Str(anomaly, "id")+"/feedback", Object{"feedback": "true_positive"}, Num(anomaly, "version")-1, 412)
	anomaly = call("POST", base+"/anomalies/"+Str(anomaly, "id")+"/feedback", Object{"feedback": "true_positive"}, Num(anomaly, "version"), 200)
	investigation := call("POST", base+"/anomalies/"+Str(anomaly, "id")+"/investigate", Object{"note": "synthetic reviewed burst"}, Num(anomaly, "version"), 201)
	anomaly = call("GET", base+"/anomalies/"+Str(anomaly, "id"), nil, 0, 200)
	repeated := call("POST", base+"/anomalies/"+Str(anomaly, "id")+"/investigate", Object{}, Num(anomaly, "version"), 201)
	if Str(investigation, "id") != Str(repeated, "id") {
		t.Fatal("duplicate investigation after retry")
	}
	baselines := call("GET", base+"/baselines", nil, 0, 200)
	var baselineRows []Object
	if err := json.Unmarshal(Marshal(baselines["items"]), &baselineRows); err != nil || len(baselineRows) == 0 {
		t.Fatal("missing persisted baseline", err)
	}
	reset := call("POST", base+"/baselines/"+Str(baselineRows[0], "id")+"/retrain", Object{}, Num(baselineRows[0], "version"), 200)
	if Str(reset, "state") != "learning" || Num(reset, "sample_count") != 0 {
		t.Fatal("retraining did not reset statistics")
	}
	monitoringLoopCall(t, ctx, client, host.URL, monitoringLoopActor{}, "GET", base+"/anomalies", nil, 0, "", 401)
	call("GET", "/api/v1/workspaces/"+ID()+"/logs/anomalies", nil, 0, 404)
	// A connection outside an authorized transaction observes no tenant rows.
	var count int
	if err := store.Pool.QueryRow(ctx, "SELECT count(*) FROM log_records").Scan(&count); err != nil || count != 0 {
		t.Fatal("default-deny RLS failed", err, count)
	}
	if _, err = owner.Exec(ctx, "UPDATE memberships SET sites='[\"foreign-site\"]' WHERE user_id=$1", reviewer); err != nil {
		t.Fatal(err)
	}
	denied := monitoringLoopCall(t, ctx, client, host.URL, reviewerActor, "GET", base+"/anomalies", nil, 0, "", 200)
	if Num(denied, "count") != 0 {
		t.Fatal("foreign-site anomaly list leaked")
	}
	monitoringLoopCall(t, ctx, client, host.URL, reviewerActor, "GET", base+"/anomalies/"+Str(anomaly, "id"), nil, 0, "", 404)
	if err := Migrate(ctx, ownerURL.String(), "", ""); err != nil {
		t.Fatal("populated schema restart failed", err)
	}
	if err := store.SchemaReady(ctx); err != nil {
		t.Fatal("recovery/readiness after migration replay", err)
	}
	if !strings.Contains(Str(retained, "explanation"), "not a compromise probability") {
		t.Fatal("statistical limitation missing")
	}
}
