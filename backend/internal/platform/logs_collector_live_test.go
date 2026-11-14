package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
)

func TestSentinelLogPostgresDurableReceipts(t *testing.T) {
	if os.Getenv("NOC_LOG_COLLECTOR_LIVE") != "disposable-lab" {
		t.Skip("explicit isolated PostgreSQL/collector lab required; native log receipts unqualified")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	binary := os.Getenv("NOC_TEST_LOG_COLLECTOR_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("explicit built collector executable required")
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_LOGS_URL", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(directory, "central-journal"), Key: bytes.Repeat([]byte{7}, 32), MaxBytes: 8 << 20, MaxEvents: 100})
	if err != nil {
		t.Fatal(err)
	}
	server.Logs = &LogRuntime{Journal: journal, Backend: &logTestBackend{events: map[string]logintel.Event{}}}
	var outage atomic.Bool
	var rejected atomic.Int64
	outage.Store(true)
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/logs/ingest/batch" && outage.Load() {
			rejected.Add(1)
			w.WriteHeader(503)
			return
		}
		server.ServeHTTP(w, r)
	}))
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 10 * time.Second
	defer client.CloseIdleConnections()
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, status int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", status)
	}
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Isolated Sentinel log host", "kind": "telegraf", "site": "Sentinel log lab"}, 0, 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Native log fixture", "source_id": "lab:sentinel-log:1", "connector_id": Str(connector, "id"), "site": "Sentinel log lab", "type": "server"}, 0, 201)
	sourcePath := base + "/logs/sources"
	source := call(requester, "POST", sourcePath, Object{"name": "Native Linux log daemon", "site": "Sentinel log lab", "asset_id": Str(asset, "id"), "source_type": "linux", "timezone": "UTC"}, 0, 201)
	sourceID, token := Str(source, "id"), Str(source, "credential_token")
	call(requester, "POST", sourcePath+"/"+sourceID+"/enable", Object{"reason": "self approval must fail"}, Num(source, "version"), 403)
	source = call(reviewer, "POST", sourcePath+"/"+sourceID+"/enable", Object{"reason": "independent fixture review"}, Num(source, "version"), 200)
	ca, credential, path, configPath := filepath.Join(directory, "ca.pem"), filepath.Join(directory, "source.token"), filepath.Join(directory, "auth.log"), filepath.Join(directory, "collector.json")
	line := append([]byte("Failed password for root "), 0xff, '\r', '\n')
	for name, data := range map[string][]byte{ca: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), credential: []byte(token), path: append(append([]byte{}, line...), line...)} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	u, _ := url.Parse(api.URL)
	cfg := logcollector.Config{Format: "noc/linux-log-collector/v1", SourceID: sourceID, Directory: filepath.Join(directory, "outbox"), MaxBytes: 8 << 20, MaxEvents: 100, PollMilliseconds: 100, Destination: logcollector.Destination{Origin: api.URL, AllowedHosts: []string{u.Hostname()}, CredentialFile: credential, CAFile: ca}, Files: []logcollector.FileInput{{ID: "auth-file", Path: path, MaxLines: 10, AssemblyTimeoutSeconds: 5, Mode: "live_recovery"}}}
	if err := os.WriteFile(configPath, Marshal(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	start := func(attempt string) (*exec.Cmd, chan error) {
		output, err := os.OpenFile(filepath.Join(directory, attempt+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, binary, "--config", configPath)
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		command.Stdout, command.Stderr = output, output
		if err = command.Start(); err != nil {
			output.Close()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { err := command.Wait(); output.Close(); done <- err; close(done) }()
		t.Cleanup(func() {
			if command.Process != nil {
				command.Process.Kill()
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("collector cleanup did not reap child")
			}
		})
		return command, done
	}
	stop := func(command *exec.Cmd, done chan error, signal syscall.Signal) {
		if err := command.Process.Signal(signal); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if signal == syscall.SIGTERM && err != nil {
				t.Fatal("collector graceful shutdown failed", err)
			}
			if signal == syscall.SIGKILL {
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
					t.Fatal("crash signal not observed", err)
				}
			}
		case <-time.After(5 * time.Second):
			command.Process.Kill()
			<-done
			t.Fatal("collector stop deadline exceeded")
		}
	}
	await := func(description string, predicate func() bool) {
		deadline := time.Now().Add(15 * time.Second)
		for !predicate() {
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatal(description + " deadline exceeded")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	command, done := start("offline")
	await("durable offline capture", func() bool {
		raw, err := os.ReadFile(filepath.Join(cfg.Directory, "state.json"))
		if err != nil {
			return false
		}
		var state struct {
			Positions map[string]logcollector.Position `json:"positions"`
		}
		if json.Unmarshal(raw, &state) != nil {
			return false
		}
		for _, position := range state.Positions {
			if position.Offset == int64(2*len(line)) && rejected.Load() > 0 {
				return true
			}
		}
		return false
	})
	stop(command, done, syscall.SIGKILL)
	buffer, err := logcollector.Open(logcollector.Options{Directory: cfg.Directory, SourceID: sourceID, MaxBytes: cfg.MaxBytes, MaxEvents: cfg.MaxEvents})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := buffer.Pending(8)
	buffer.Close()
	if err != nil || len(pending) != 2 || pending[0].EventID == pending[1].EventID {
		t.Fatal("crash lost durable occurrences", pending, err)
	}
	if err = os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	} // Prevent regathering original fixture bytes.
	outage.Store(false)
	command, done = start("reconnected")
	receipts := func() int {
		count := 0
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, "SELECT count(*) FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND data->>'source_id'=$2 AND data->>'state'='accepted'", CoreWorkspace, sourceID).Scan(&count)
		})
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	await("committed PostgreSQL receipts", func() bool { return receipts() == 2 })
	await("known fixture outbox drain", func() bool {
		entries, err := os.ReadDir(cfg.Directory)
		if err != nil {
			return false
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".event") {
				return false
			}
		}
		return true
	})
	stop(command, done, syscall.SIGTERM)
	for _, item := range pending {
		original, err := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, logEventID(CoreWorkspace, sourceID, item.EventID))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil || !bytes.Equal(raw, line) || original.ObservedTimestamp.Format(time.RFC3339Nano) != item.ObservedAt || logCollectorProvenance(original) == "" {
			t.Fatal("replayed bytes/time/provenance changed", original, err)
		}
	}
	source = call(requester, "GET", sourcePath+"/"+sourceID, nil, 0, 200)
	if Num(source, "received_events") != 2 {
		t.Fatal("replay recounted events", source)
	}
	sender, err := logcollector.NewSender(cfg.Destination, sourceID)
	if err != nil {
		t.Fatal(err)
	}
	budgets := func() [2]telemetryBucket {
		var values [2]telemetryBucket
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			for i, key := range []string{"logs:workspace", "logs:source:" + sourceID} {
				bucket, err := tx.telemetryBucket(ctx, key)
				if err != nil || bucket == nil || bucket.Samples < 0 || bucket.Bytes < 0 {
					t.Fatal("separate durable log admission bucket missing", key, bucket, err)
				}
				values[i] = *bucket
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return values
	}
	before := budgets()
	if accepted, err := sender.Send(ctx, pending); err != nil || len(accepted) != 2 || receipts() != 2 || budgets() != before {
		t.Fatal("confirmed replay changed receipt identity or admission budget", accepted, err)
	}
	call(requester, "POST", sourcePath+"/"+sourceID+"/disable", Object{"reason": "test credential revocation"}, Num(source, "version"), 200)
	if accepted, err := sender.Send(ctx, pending); len(accepted) != 0 || receipts() != 2 || budgets() != before {
		t.Fatal("disabled source accepted retry", accepted, err)
	}
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		_, err := tx.sql.Exec(ctx, "INSERT INTO telemetry_admission_buckets VALUES($1,'logs:workspace',$2,1000000,2000000,clock_timestamp())", "10000000-0000-4000-8000-000000000099", HashToken("isolated quota"))
		return err
	})
	var postgresError *pgconn.PgError
	if !errors.As(err, &postgresError) || postgresError.Code != "42501" {
		t.Fatal("live non-owner cross-workspace quota write did not fail RLS", err)
	}
	var syncCommit, fsync, fullPages string
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.sql.QueryRow(ctx, "SELECT current_setting('synchronous_commit'),current_setting('fsync'),current_setting('full_page_writes')").Scan(&syncCommit, &fsync, &fullPages)
	}); err != nil || syncCommit != "on" || fsync != "on" || fullPages != "on" {
		t.Fatal("lab durability settings not declared", syncCommit, fsync, fullPages, err)
	}
	evidence := Object{"source_id": sourceID, "accepted_occurrences": 2, "identical_occurrences_distinct": true, "original_bytes_and_observation_time_preserved": true, "api_outage_rejections": rejected.Load(), "sigkill_restart_replay": true, "fixture_outbox_drained": true, "sigterm_exit_zero": true, "disabled_source_rejected": true, "postgres_non_owner": true, "database_schema": dbschema.Current, "separate_log_admission_budgets": true, "confirmed_retry_preserved_quota": true, "cross_workspace_quota_write_rejected": true, "synchronous_commit": syncCommit, "fsync": fsync, "full_page_writes": fullPages, "index_backend": "test double; VictoriaLogs visibility unqualified", "enrollment_mtls_qualified": false, "production_ready": false}
	t.Log("SENTINEL_LOG_RECEIPT_EVIDENCE " + string(Marshal(evidence)))
}
