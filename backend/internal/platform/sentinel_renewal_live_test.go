package platform

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/sentinel"
)

func sentinelRenewalLiveTransition(t *testing.T, ctx context.Context, server *Server, store *Store, cfg sentinel.Config, configPath, binary, oldFingerprint string, loss *atomic.Int32) (sentinel.SampleRequest, []byte, string, Object) {
	t.Helper()
	identity, err := sentinel.LoadIdentity(*cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	agentID := identity.Enrollment.AgentID
	identity.Close()
	q, err := sentinel.OpenOutbox(*cfg.Queue, agentID, oldFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	sample := sentinelLocalSample()
	// A controlled historical point exercises backlog projection with the
	// store's normal30s visibility boundary. The timestamp remains an explicit
	// fixture assertion within this certificate's backdated validity interval.
	sample.ObservedAt = time.Now().UTC().Add(-50 * time.Second)
	_, hash, err := sentinel.ParseManagedConfig(mustManagedYAML(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	sample.ConfigRevision, sample.ConfigSHA256 = "1", hash
	request, err := q.Enqueue(ctx, sample)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := sentinel.CanonicalSampleBytes(request)
	if err != nil {
		t.Fatal(err)
	}
	producer := q.ProducerID()
	q.Close()
	before := sentinelQueueFiles(t, cfg.Queue.Directory, "*.sample")
	logsBefore := sentinelQueueFiles(t, cfg.LogQueue.Directory, "*.event")
	logKey, err := os.ReadFile(filepath.Join(cfg.LogQueue.Directory, "buffer.key"))
	if err != nil {
		t.Fatal(err)
	}
	loss.Store(1)
	for attempt := 0; attempt < 2; attempt++ {
		command := exec.CommandContext(ctx, binary, "renew", "--config", configPath)
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		raw, err := command.CombinedOutput()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 || !bytes.Contains(raw, []byte("sentinel_renewal_unconfirmed_pending_state_retained")) {
			t.Fatal("lost-reply native command did not fail and reap deterministically")
		}
	}
	oldClientIdentity, err := sentinel.LoadIdentity(*cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	oldClient, err := sentinel.NewClient(*cfg.ControlPlane, oldClientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = oldClient.Configuration(ctx); err == nil {
		t.Fatal("retired SQL identity still authenticates")
	}
	oldClient.Close()
	oldClientIdentity.Close()
	// Persisted pending activation is reconciled by the actual daemon on its
	// next start; the metric/log metadata still uses the old certificate here.
	raw, err := os.ReadFile(filepath.Join(cfg.ControlPlane.IdentityDirectory, "renewal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pending struct {
		Issuance sentinel.RenewalResponse `json:"issuance"`
	}
	if json.Unmarshal(raw, &pending) != nil || pending.Issuance.Generation != "2" {
		t.Fatal("pending issuance not durable")
	}
	leaves, err := sentinelcontrolCertificatesForTest(pending.Issuance.Identity.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	newFingerprint := sentinel.PayloadSHA256(leaves[0].Raw)
	for file, hash := range before {
		if fileSHA256ForSentinel(t, file) != hash {
			t.Fatal("renewal rewrote metric ciphertext")
		}
	}
	for file, hash := range logsBefore {
		if fileSHA256ForSentinel(t, file) != hash {
			t.Fatal("renewal rewrote log ciphertext")
		}
	}
	key, err := os.ReadFile(filepath.Join(cfg.LogQueue.Directory, "buffer.key"))
	if err != nil || !bytes.Equal(key, logKey) {
		t.Fatal("renewal changed log key")
	}
	return request, canonical, newFingerprint, Object{"certificate_generation": "2", "old_fingerprint": oldFingerprint, "new_fingerprint": newFingerprint, "sample_event_id": request.EventID, "sample_sha256": sentinel.PayloadSHA256(canonical), "producer_id": producer, "native_renew_commands_failed_cleanly": 2, "old_transport_denied": true, "metric_ciphertexts_preserved": len(before), "log_ciphertexts_preserved": len(logsBefore), "log_key_preserved": true}
}
func mustManagedYAML(t *testing.T, cfg sentinel.Config) []byte {
	t.Helper()
	raw, err := sentinel.ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func sentinelcontrolCertificatesForTest(raw string) ([]*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, fmt.Errorf("test certificate absent")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	return []*x509.Certificate{cert}, err
}
func sentinelQueueFiles(t *testing.T, dir, pattern string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range files {
		out[file] = fileSHA256ForSentinel(t, file)
	}
	return out
}

func finishSentinelRenewalLive(t *testing.T, ctx context.Context, server *Server, store *Store, cfg sentinel.Config, request sentinel.SampleRequest, canonical []byte, fingerprint string, evidence Object) {
	t.Helper()
	identity, err := sentinel.LoadIdentity(*cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	if identity.CertificateSHA256 != fingerprint || identity.Generation() != "2" || identity.Enrollment.AgentID != request.Sample.AgentID {
		t.Fatal("daemon pending reconciliation changed agent")
	}
	q, err := sentinel.OpenOutboxWithHistory(*cfg.Queue, identity.Enrollment.AgentID, fingerprint, identity.History())
	if err != nil {
		t.Fatal(err)
	}
	if q.ProducerID() != request.Sample.ProducerID {
		t.Fatal("daemon restart changed producer")
	}
	q.Close()
	var receipt Object
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var e error
		receipt, e = tx.sentinelGet(ctx, "sentinel_samples", request.EventID)
		if e != nil {
			return e
		}
		agent, e := tx.sentinelGet(ctx, "sentinel_agents", identity.Enrollment.AgentID)
		if e != nil {
			return e
		}
		if Str(agent, "certificate_sha256") != fingerprint || Str(agent, "certificate_generation") != "2" || agent["reported_renewal"] == nil {
			t.Fatal("SQL current identity/renewal heartbeat missing")
		}
		history, e := tx.sentinelCertificates(ctx, agent)
		if e != nil || len(history) != 2 || Str(history[0], "state") != "retired" || Str(history[1], "state") != "active" {
			t.Fatal("SQL certificate history incomplete", e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if Str(receipt, "certificate_sha256") != request.Sample.CertificateSHA256 || Str(receipt, "sha256") != sentinel.PayloadSHA256(canonical) {
		t.Fatal("SQL historical provenance rewritten")
	}
	original, err := server.Sentinel.Journal.Get(ctx, CoreWorkspace, identity.Enrollment.AgentID, request.EventID, Str(receipt, "sha256"))
	if err != nil || !bytes.Equal(original, canonical) {
		t.Fatal("historical metric original changed", err)
	}
	vm := sentinelRenewalVictoriaMetrics(t, ctx)
	server.Telemetry = vm
	if _, err = server.ProcessSentinelSamples(ctx, CoreWorkspace, 16); err != nil {
		t.Fatal("historical metrics projection failed", err)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_samples", request.EventID)
		if e == nil && Str(row, "state") != "indexed" {
			return fmt.Errorf("historical projection not indexed: %s", Str(row, "projection_error"))
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
	query := fmt.Sprintf(`last_over_time(sentinel_system_interrupts{tenant=%q,agent_id=%q,sentinel_unit=%q,sentinel_kind=%q}[1m])`, CoreWorkspace, identity.Enrollment.AgentID, request.Sample.Measurements[0].Unit, request.Sample.Measurements[0].Kind)
	// Query a declared one-minute historical window using normal store defaults.
	queryAt := request.Sample.ObservedAt.Add(time.Second)
	queryURL := vm.URL + "/api/v1/query?" + url.Values{"query": {query}, "time": {fmt.Sprintf("%d.%03d", queryAt.Unix(), queryAt.Nanosecond()/int(time.Millisecond))}, "nocache": {"1"}}.Encode()
	visible := false
	// A cold store can expose the raw export before its new-series query index.
	// The isolated default-settings reproducer was still empty at10s and visible
	// at20s. Bound eventual visibility independently from source-clock age; do
	// not change store defaults or treat a successful import/export as a query.
	queryStarted := time.Now()
	queryDeadline := queryStarted.Add(45 * time.Second)
	queryAttempts := 0
	for time.Now().Before(queryDeadline) {
		queryAttempts++
		req, _ := http.NewRequestWithContext(ctx, "GET", queryURL, nil)
		req.SetBasicAuth("noc", vm.Password)
		response, e := vm.Client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		var result struct {
			Status string `json:"status"`
			Data   struct {
				Result []struct {
					Metric map[string]string `json:"metric"`
					Value  []json.RawMessage `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		content, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		e = json.Unmarshal(content, &result)
		response.Body.Close()
		if response.StatusCode != 200 || e != nil || readErr != nil || result.Status != "success" {
			t.Fatalf("disposable query rejected: status=%d decode=%v read=%v response=%s", response.StatusCode, e, readErr, content)
		}
		if len(result.Data.Result) > 0 {
			if len(result.Data.Result) != 1 || len(result.Data.Result[0].Value) != 2 {
				t.Fatalf("historical query result shape differs: %s", content)
			}
			labels := result.Data.Result[0].Metric
			if labels["tenant"] != CoreWorkspace || labels["agent_id"] != identity.Enrollment.AgentID || labels["sentinel_unit"] != request.Sample.Measurements[0].Unit || labels["sentinel_kind"] != request.Sample.Measurements[0].Kind {
				t.Fatal("historical projected scope or units differ")
			}
			var number string
			if err := json.Unmarshal(result.Data.Result[0].Value[1], &number); err != nil {
				t.Fatal("historical projected value malformed", err)
			}
			actual, e := strconv.ParseFloat(number, 64)
			expected, e2 := strconv.ParseFloat(request.Sample.Measurements[0].Value, 64)
			if e != nil || e2 != nil || actual != expected {
				t.Fatal("historical projected value differs")
			}
			visible = true
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("historical query cancelled", ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !visible {
		exportURL := vm.URL + "/api/v1/export?" + url.Values{"match[]": {"{agent_id=" + strconv.Quote(identity.Enrollment.AgentID) + "}"}, "start": {request.Sample.ObservedAt.Add(-time.Minute).Format(time.RFC3339Nano)}, "end": {request.Sample.ObservedAt.Add(time.Minute).Format(time.RFC3339Nano)}}.Encode()
		req, _ := http.NewRequestWithContext(ctx, "GET", exportURL, nil)
		req.SetBasicAuth("noc", vm.Password)
		response, e := vm.Client.Do(req)
		if e == nil {
			content, _ := io.ReadAll(io.LimitReader(response.Body, 16<<10))
			response.Body.Close()
			t.Logf("disposable export status=%d data=%s", response.StatusCode, content)
		}
		batch, _, _ := sentinelProjectionBatch(request, receipt, 0)
		t.Logf("expected fixture projection=%s", Marshal(batch))
		t.Fatal("actual historical VictoriaMetrics query invisible")
	}
	sentinelRenewalSQLFences(t, ctx, store, identity.Enrollment.AgentID)
	evidence["actual_metric_store_visible"], evidence["exact_metric_original_preserved"], evidence["restart_generation_and_producer_preserved"], evidence["nonowner_sql_fences"] = true, true, true, true
	evidence["current_schema_replay"] = dbschema.Current
	evidence["metric_query_latency_offset"] = "store_default_30s"
	evidence["controlled_historical_metric_timestamp"] = request.Sample.ObservedAt.Format(time.RFC3339Nano)
	evidence["metric_query_at"] = queryAt.UTC().Format(time.RFC3339Nano)
	evidence["metric_query_attempts"] = queryAttempts
	evidence["metric_query_visibility_elapsed_ms"] = time.Since(queryStarted).Milliseconds()
	evidence["metric_query_visibility_budget_seconds"] = 45
}

func sentinelRenewalVictoriaMetrics(t *testing.T, ctx context.Context) *VictoriaMetrics {
	t.Helper()
	binary := os.Getenv("NOC_TEST_SENTINEL_VM_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("explicit disposable VictoriaMetrics binary required")
	}
	dir := t.TempDir()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	listener.Close()
	secret := strings.Repeat("disposable-lab-", 3)
	secretFile := filepath.Join(dir, "vm.secret")
	if err = os.WriteFile(secretFile, []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	log, err := os.OpenFile(filepath.Join(dir, "vm.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, binary, "-httpListenAddr="+strings.TrimPrefix(origin, "http://"), "-storageDataPath="+filepath.Join(dir, "vm-data"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+secretFile, "-memory.allowedBytes=67108864")
	command.Stdout, command.Stderr = log, log
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait(); log.Close() }()
	t.Cleanup(func() {
		command.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			command.Process.Kill()
			<-done
		}
	})
	t.Cleanup(func() {
		if t.Failed() {
			f, err := os.Open(filepath.Join(dir, "vm.log"))
			if err == nil {
				defer f.Close()
				raw, _ := io.ReadAll(io.LimitReader(f, 64<<10))
				t.Logf("disposable VictoriaMetrics diagnostics: %s", raw)
			}
		}
	})
	vm, err := NewVictoriaMetrics(origin, secret, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(ctx, "GET", origin+"/health", nil)
		req.SetBasicAuth("noc", vm.Password)
		response, e := vm.Client.Do(req)
		if e == nil {
			response.Body.Close()
			if response.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("disposable VictoriaMetrics readiness failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return vm
}

func sentinelRenewalSQLFences(t *testing.T, ctx context.Context, store *Store, agentID string) {
	t.Helper()
	deny := func(sql string) {
		t.Helper()
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, e := tx.sql.Exec(ctx, sql, agentID); return e })
		var pg *pgconn.PgError
		if err == nil || !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatal("nonowner certificate mutation not rejected", err)
		}
	}
	deny(`UPDATE sentinel_certificates SET data=jsonb_set(jsonb_set(data,'{certificate_sha256}','"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"'),'{version}',to_jsonb(version+1)),version=version+1 WHERE agent_id=$1`)
	deny(`DELETE FROM sentinel_certificates WHERE agent_id=$1`)
	deny(`UPDATE sentinel_agents SET data=jsonb_set(jsonb_set(data,'{certificate_generation}','"1"'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`)
	// This disposable database has no foreign operational workspace. Use the
	// same non-owner role with a transaction-local foreign scope directly:
	// Store.With would first create its UI cursor and fail the workspace FK,
	// never reaching the actual RLS query being qualified here.
	foreign, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Rollback(context.Background())
	if _, err = foreign.Exec(ctx, `SELECT set_config('app.workspace_id',$1,true)`, LabWorkspace); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = foreign.QueryRow(ctx, `SELECT count(*) FROM sentinel_certificates WHERE agent_id=$1`, agentID).Scan(&n); err != nil || n != 0 {
		t.Fatal("history crossed forced RLS", err)
	}
	if err = foreign.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	copy := *origin
	copy.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, copy.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	var actual string
	if err = owner.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != store.Pool.Config().ConnConfig.Database {
		t.Fatal("schema replay database binding differs")
	}
	// Replay the complete current set atomically. Replaying028 alone after a
	// later additive migration would attempt to downgrade its recovery guard.
	if err = Migrate(ctx, copy.String(), "", ""); err != nil {
		t.Fatal("current schema replay failed", err)
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal("current schema readiness after replay failed", err)
	}
}
