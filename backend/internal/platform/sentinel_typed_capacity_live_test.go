package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/sentinel"
)

// Actual dpkg reads and one explicitly configured disposable file; only the
// typed ingestion route is refused. Control communication remains available.
func TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_TYPED_CAPACITY") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17 and frozen native binary required")
	}
	binary := os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
	if !filepath.IsAbs(binary) || os.Geteuid() == 0 {
		t.Fatal("absolute frozen binary and non-root endpoint required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_LOGS_URL", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	trust := sentinelTrust(t)
	server.Sentinel = trust.runtime
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	var blocked atomic.Bool
	blocked.Store(true)
	var attempts atomic.Uint64
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/records") && blocked.Load() {
			attempts.Add(1)
			w.WriteHeader(503)
			return
		}
		server.ServeHTTP(w, r)
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	call := func(actor monitoringLoopActor, method, path string, body any, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, "", status)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	source := call(requester, "POST", base+"/connectors", Object{"name": "Typed capacity lab", "kind": "telegraf", "site": "Typed capacity lab"}, 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Typed capacity host", "source_id": "lab:typed-capacity:host", "connector_id": source["id"], "site": "Typed capacity lab", "type": "server"}, 201)
	dir := t.TempDir()
	watched := filepath.Join(dir, "explicit-config")
	if err = os.WriteFile(watched, []byte("disposable file for snapshot capacity"), 0600); err != nil {
		t.Fatal(err)
	}
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nsoftware_inventory: {enabled: true, interval: 1s, timeout: 1s}\nfile_integrity:\n  enabled: true\n  interval: 1s\n  timeout: 1s\n  max_file_bytes: 1024\n  max_total_bytes: 1024\n  files:\n    - {id: explicit, path: " + watched + "}\n"
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": asset["site"], "asset_id": asset["id"], "hostname": "typed-capacity-host", "configuration_yaml": managed}, 201)
	approval := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, 200)
	cp := sentinelEndpointConfig(t, host, trust)
	token := filepath.Join(dir, "enrollment-token")
	if err = os.WriteFile(token, []byte(Str(approval, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, token, "typed-capacity-host")
	if err != nil {
		t.Fatal(err)
	}
	local, _, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 16 << 20, MaxEvents: 32, ReserveBytes: 1 << 20}
	local.RecordsQueue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "records"), MaxBytes: 16 << 20, MaxEvents: 1, ReserveBytes: 1 << 20}
	local.FileIntegrityPaths = []string{watched}
	if err = local.Validate(); err != nil {
		t.Fatal("invalid installed fixture", err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	raw, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	start := func() (*exec.Cmd, <-chan error) {
		t.Helper()
		out, e := os.CreateTemp(dir, "daemon-*.log")
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.CommandContext(ctx, binary, "run", "--config", configPath)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		cmd.Stdout, cmd.Stderr = out, out
		if e = cmd.Start(); e != nil {
			out.Close()
			t.Fatal(e)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait(); out.Close(); close(done) }()
		t.Cleanup(func() {
			cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("owned endpoint not reaped")
			}
		})
		return cmd, done
	}
	read := func() sentinel.QueueStats {
		t.Helper()
		var stats sentinel.QueueStats
		if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			a, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			if e != nil {
				return e
			}
			return json.Unmarshal(Marshal(a["reported_records_queue"]), &stats)
		}); e != nil {
			t.Fatal(e)
		}
		return stats
	}
	cmd, done := start()
	var before sentinel.QueueStats
	sentinelExpiryWait(t, ctx, 70*time.Second, "positive software/FIM refusals were not reported", func() bool {
		select {
		case e := <-done:
			t.Fatal("endpoint exited before capacity contact", e)
		default:
		}
		before = read()
		a := before.TypedCapacityAccounting
		return a != nil && a.Validate() == nil && a.RejectedSoftwareSnapshotsLowerBound != "0" && a.RejectedFileIntegritySnapshotsLowerBound != "0" && attempts.Load() > 0
	})
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		var exit *exec.ExitError
		if !errors.As(e, &exit) || exit.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatal("endpoint was not SIGKILL/reaped", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("endpoint not reaped")
	}
	ciphertexts := sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record")
	i, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	q, err := sentinel.OpenOutboxWithHistory(*local.Queue, issued.AgentID, i.CertificateSHA256, i.History())
	if err != nil {
		t.Fatal(err)
	}
	producer := q.ProducerID()
	q.Close()
	records, err := sentinel.OpenRecordOutbox(*local.RecordsQueue, issued.AgentID, producer, i.CertificateSHA256, i.History())
	if err != nil {
		t.Fatal(err)
	}
	pending, err := records.Peek()
	if err != nil || pending == nil {
		t.Fatal("admitted original missing", err)
	}
	recovered := records.Stats().TypedCapacityAccounting
	if recovered == nil || recovered.Validate() != nil || !recovered.Uncertain || recovered.UncleanRestarts != "1" || !recovered.Follows(*before.TypedCapacityAccounting) {
		t.Fatal("refusals/restart gap lost", recovered)
	}
	if err = records.Close(); err != nil {
		t.Fatal(err)
	}
	i.Close()
	if !bytes.Equal(Marshal(ciphertexts), Marshal(sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record"))) {
		t.Fatal("inspection rewrote original")
	}
	// First replay under unchanged current authority. Disabling a collector
	// fences new durable acceptance, including historical first submissions.
	blocked.Store(false)
	cmd, done = start()
	sentinelExpiryWait(t, ctx, 15*time.Second, "historical receipt or recovered accounting missing", func() bool {
		var accepted bool
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			a, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			if e != nil {
				return e
			}
			var s sentinel.QueueStats
			if e = json.Unmarshal(Marshal(a["reported_records_queue"]), &s); e != nil {
				return e
			}
			row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
			if e != nil {
				return nil
			}
			accepted = s.TypedCapacityAccounting != nil && s.TypedCapacityAccounting.Follows(*recovered) && Str(row, "sha256") == pending.SHA256
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		return accepted
	})
	if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("replay endpoint exit", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("replay endpoint not reaped")
	}
	remaining := sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record")
	// Separately approve config2 and prove shared accounting remains reported
	// when both collectors stop. Retain any newly captured unacknowledged files.
	next := "schema_version: 1\nrevision: 2\nsystem: {enabled: false}\nsoftware_inventory: {enabled: false}\nfile_integrity: {enabled: false}\n"
	proposal = call(requester, "POST", base+"/sentinel/agents/"+issued.AgentID+"/configurations", Object{"configuration_yaml": next}, 201)
	call(reviewer, "POST", base+"/sentinel/agents/"+issued.AgentID+"/configurations/"+Str(proposal, "revision")+"/approve", Object{}, 200)
	cmd, done = start()
	sentinelExpiryWait(t, ctx, 15*time.Second, "disabled collectors concealed shared accounting", func() bool {
		var accepted bool
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			a, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			if e != nil {
				return e
			}
			var s sentinel.QueueStats
			if e = json.Unmarshal(Marshal(a["reported_records_queue"]), &s); e != nil {
				return e
			}
			row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
			if e != nil {
				return nil
			}
			accepted = Str(a, "applied_config_revision") == "2" && s.TypedCapacityAccounting != nil && s.TypedCapacityAccounting.Follows(*recovered) && Str(row, "sha256") == pending.SHA256
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		return accepted
	})
	if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("graceful endpoint exit", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("restart not reaped")
	}
	original, err := server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, pending.Request.EventID, pending.SHA256)
	if err != nil || !bytes.Equal(original, pending.Canonical) {
		t.Fatal("exact retained original missing", err)
	}
	i, err = sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	records, err = sentinel.OpenRecordOutbox(*local.RecordsQueue, issued.AgentID, producer, i.CertificateSHA256, i.History())
	if err != nil {
		t.Fatal(err)
	}
	defer records.Close()
	if !records.Stats().TypedCapacityAccounting.Follows(*recovered) {
		t.Fatal("local recovered accounting failed")
	}
	for name, hash := range remaining {
		if sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record")[name] != hash {
			t.Fatal("disabled collector discarded unacknowledged original")
		}
	}
	t.Log("SENTINEL_TYPED_CAPACITY_EVIDENCE " + string(Marshal(Object{"schema_version": dbschema.Current, "actual_native_process": true, "actual_mtls": true, "actual_nonowner_postgresql": true, "software_source": "actual-dpkg-read-only", "file_source": "explicit-disposable-file", "capacity_before": before.TypedCapacityAccounting, "capacity_recovered": recovered, "records_route_503_attempts": attempts.Load(), "killed_and_reaped": true, "approved_disabled_collectors_revision": "2", "shared_accounting_preserved_when_disabled": true, "original_sha256": pending.SHA256, "exact_original_and_sql_receipt": true, "remaining_unacknowledged_records": records.Stats().Events, "complete_queue_drain": records.Stats().Events == 0, "restart_exit": 0, "full_network_outage": false, "exact_source_loss": false, "production_ready": false})))
}
