//go:build linux

package platform

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

type commitAPIConfig struct {
	DatabaseURL   string `json:"database_url"`
	StoreURL      string `json:"store_url"`
	StorePassword string `json:"store_password"`
	Address       string `json:"address"`
	Certificate   string `json:"certificate"`
	Key           string `json:"key"`
	Ready         string `json:"ready"`
	Trace         string `json:"trace"`
	Barrier       string `json:"barrier"`
	Pause         bool   `json:"pause_after_store"`
}

// This helper runs only as a separately launched, explicitly opted-in test
// process. Failure injection is absent from production API code.
func TestCollectorCommitAPIProcess(t *testing.T) {
	path := os.Getenv("NOC_TEST_COMMIT_API_CONFIG")
	if path == "" || os.Getenv("NOC_TEST_MONITORING_LOOP") != "disposable-lab" {
		t.Skip("private subprocess profile absent; not a live qualification")
	}
	raw, err := os.ReadFile(path)
	var cfg commitAPIConfig
	if err != nil || evidence.Strict(raw, &cfg) != nil || len(raw) > 16384 {
		t.Fatal("private subprocess configuration unavailable")
	}
	u, err := url.Parse(cfg.DatabaseURL)
	if err != nil || u.Hostname() != "127.0.0.1" || !strings.HasPrefix(u.Path, "/noc_loop_") {
		t.Fatal("disposable runtime database required")
	}
	vmOrigin, err := monitoringLoopOrigin(cfg.StoreURL)
	if err != nil || !strings.HasPrefix(cfg.Address, "127.0.0.1:") {
		t.Fatal("private loopback component origins required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	store, err := Open(ctx, Config{DatabaseURL: cfg.DatabaseURL})
	if err != nil {
		t.Fatal("subprocess PostgreSQL runtime unavailable")
	}
	defer store.Pool.Close()
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://" + cfg.Address}, store, NewAuth(store))
	if err != nil {
		t.Fatal("subprocess actual API initialization failed")
	}
	vm, err := NewVictoriaMetrics(cfg.StoreURL, cfg.StorePassword, []string{vmOrigin.Hostname()}, true)
	if err != nil || vm == nil {
		t.Fatal("subprocess actual store initialization failed")
	}
	defer vm.Client.CloseIdleConnections()
	server.Telemetry = commitBarrierStore{TelemetryStore: vm, cfg: cfg}
	trace, err := os.OpenFile(cfg.Trace, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("private subprocess trace unavailable")
	}
	defer trace.Close()
	var mu sync.Mutex
	sequence := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/telegraf") {
			server.ServeHTTP(w, r)
			return
		}
		// Serializes only this controlled scenario's two-metric batches. This
		// harness does not claim concurrent fleet throughput qualification.
		mu.Lock()
		defer mu.Unlock()
		body, err := io.ReadAll(io.LimitReader(r.Body, 262145))
		r.Body.Close()
		if err != nil || len(body) > 262144 {
			w.WriteHeader(413)
			return
		}
		sequence++
		frame := Object{"frame": sequence, "batch_json": string(body), "batch_sha256": HashToken(string(body)), "received_at": Stamp(time.Now().UTC()), "http_status": 0}
		// Sync the attempt before dispatch so the SIGKILL case retains the
		// original request without retaining Authorization headers or secrets.
		_ = json.NewEncoder(trace).Encode(frame)
		_ = trace.Sync()
		r.Body = io.NopCloser(bytes.NewReader(body))
		writer := &monitoringLoopWriter{ResponseWriter: w}
		server.ServeHTTP(writer, r)
		frame["http_status"] = writer.code
		_ = json.NewEncoder(trace).Encode(frame)
		_ = trace.Sync()
	})
	certificate, err := tls.LoadX509KeyPair(cfg.Certificate, cfg.Key)
	if err != nil {
		t.Fatal("subprocess TLS identity unavailable")
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		t.Fatal("subprocess loopback listener unavailable")
	}
	api := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 10 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}}
	go func() {
		<-ctx.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = api.Shutdown(shutdown)
	}()
	if err := os.WriteFile(cfg.Ready, []byte("ready\n"), 0600); err != nil {
		t.Fatal("subprocess ready signal failed")
	}
	if err := api.Serve(tls.NewListener(listener, api.TLSConfig)); err != nil && err != http.ErrServerClosed {
		t.Fatal("subprocess TLS server failed")
	}
}

type commitBarrierStore struct {
	TelemetryStore
	cfg commitAPIConfig
}

func (s commitBarrierStore) Write(ctx context.Context, samples []TelemetrySample) error {
	if err := s.TelemetryStore.Write(ctx, samples); err != nil {
		return err
	}
	if !s.cfg.Pause {
		return nil
	}
	// The real VictoriaMetrics response has returned. The actual domain
	// transaction cannot start until Write returns. The parent SIGKILLs us here.
	if err := os.WriteFile(s.cfg.Barrier, Marshal(Object{"samples_sha256": HashToken(string(Marshal(samples))), "samples": len(samples), "accepted_at": Stamp(time.Now().UTC())}), 0600); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestCollectorCommitCrashLiveInstalledComponents(t *testing.T) {
	if os.Getenv("NOC_TEST_MONITORING_LOOP") != "disposable-lab" {
		t.Skip("explicit disposable-lab opt-in absent; commit/crash recovery unqualified")
	}
	if !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_RUN_ID")) || !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_SOURCE_SHA256")) {
		t.Fatal("current qualification runner identity required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	adminOrigin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal("explicit disposable PostgreSQL required")
	}
	vmOrigin, err := monitoringLoopOrigin(os.Getenv("NOC_TEST_MONITORING_TELEMETRY_URL"))
	if err != nil {
		t.Fatal("explicit disposable VictoriaMetrics required")
	}
	vm, err := NewVictoriaMetrics(vmOrigin.String(), os.Getenv("NOC_TEST_MONITORING_TELEMETRY_PASSWORD"), []string{vmOrigin.Hostname()}, true)
	if err != nil || vm == nil {
		t.Fatal("authenticated real store required")
	}
	defer vm.Client.CloseIdleConnections()
	executable := os.Getenv("NOC_TEST_TELEGRAF")
	if executable == "" {
		executable = "/usr/bin/telegraf"
	}
	version, err := exec.CommandContext(ctx, executable, "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "Telegraf 1.40.3 ") {
		t.Fatal("installed reviewed Telegraf required")
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal("collector executable unavailable")
	}
	monitoringLoopEvidence(t, "prerequisites", Object{"telegraf": strings.TrimSpace(string(version)), "telegraf_sha256": HashToken(string(binary)), "api_topology": "separate test executable process with actual API/domain code", "inputs": "synthetic two-metric file; installed Telegraf disk WAL and HTTPS output"})
	store, reviewerID := monitoringLoopDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), adminOrigin)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	dir := t.TempDir()
	api, apiURL, certPath, client := startReplayLabAPI(t, ctx, dir, store, vm)
	defer api.stop(false)
	operator, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, status int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, apiURL, actor, method, path, body, version, "", status)
	}
	connector := call(operator, "POST", base+"/connectors", Object{"name": "Commit recovery lab", "kind": "telegraf", "site": "Commit lab"}, 0, 201)
	token := Str(connector, "credential_token")
	connectorPath := base + "/connectors/" + Str(connector, "id")
	asset := call(operator, "POST", base+"/assets", Object{"name": "Controlled commit source", "source_id": "lab:commit:source", "connector_id": Str(connector, "id"), "site": "Commit lab", "type": "server"}, 0, 201)
	connector = call(operator, "POST", connectorPath+"/collector-propose", Object{"template": "host_linux", "asset_id": Str(asset, "id"), "settings_json": "{}", "max_age_seconds": "3600", "buffer_mode": "disk", "buffer_evidence": "Synthetic file input; real WAL, deferred PostgreSQL COMMIT rejection and API SIGKILL; no filesystem or fleet qualification", "reason": "Verify actual separated API crash and unchanged retry"}, Num(connector, "version"), 200)
	connector = call(reviewer, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 200)
	definition := monitoringProfile(connector, "collector_config")
	export := Str(call(operator, "GET", connectorPath+"/collector-config", nil, 0, 200), "config")
	spool, input, configPath := filepath.Join(dir, "wal"), filepath.Join(dir, "input.lp"), filepath.Join(dir, "telegraf.conf")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal("private WAL directory failed")
	}
	output := export[strings.Index(export, "[[outputs.http]]"):]
	output = strings.Replace(output, "  data_format = \"json\"", "  tls_ca = "+strconv.Quote(certPath)+"\n  insecure_skip_verify = false\n  data_format = \"json\"", 1)
	config := fmt.Sprintf("[global_tags]\n  noc_config_revision = %s\n[agent]\n  interval = \"1s\"\n  precision = \"1ns\"\n  flush_interval = \"1s\"\n  metric_batch_size = 2\n  metric_buffer_limit = 1000\n  buffer_strategy = \"disk\"\n  buffer_directory = %s\n  buffer_disk_sync = true\n[[inputs.file]]\n  files = [%s]\n  data_format = \"influx\"\n", strconv.Quote(Str(definition, "definition_hash")), strconv.Quote(spool), strconv.Quote(input)) + output
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal("private input/output profile write failed")
	}
	agent := &commitLabAgent{t: t, ctx: ctx, executable: executable, config: configPath, token: token}
	defer agent.stop(false)
	writeInput := func() int64 {
		t.Helper()
		now := time.Now().UTC().UnixNano()
		body := fmt.Sprintf("cpu,host=commit-lab,cpu=cpu-total usage_idle=42.5 %d\ninternal_agent,host=commit-lab metrics_gathered=2i %d\n", now, now)
		if err := os.WriteFile(input, []byte(body), 0600); err != nil {
			t.Fatal("private source fixture write failed")
		}
		return now
	}
	writeInput()
	agent.start()
	monitoringLoopAwait(t, ctx, "separate API baseline delivery", func() bool { return commitLabFrame(api.frames(), 204) != nil })
	agent.stop(false)
	ownerURL := *adminOrigin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("private failure-injection owner unavailable")
	}
	defer owner.Close(context.Background())
	snapshot, tables := commitLabSnapshot(t, ctx, owner)
	freshness := func() Object {
		t.Helper()
		var row Object
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; row, e = tx.Get(ctx, "connectors", Str(connector, "id")); return e }); err != nil {
			t.Fatal("current source clocks unavailable")
		}
		return Object{"last_seen": Str(row, "last_seen"), "last_sample_at": Str(row, "last_sample_at")}
	}
	monitoringLoopEvidence(t, "enrollment", Object{"connector_id": Str(connector, "id"), "asset_id": Str(asset, "id"), "collector": definition, "tls_verification_enabled": true, "exported_configuration_sha256": HashToken(export), "applied_configuration_sha256": HashToken(config), "input_scope": "synthetic file replaces host inputs; output/identity/approval contract retained", "baseline": freshness()})
	cycles := []Object{}
	for _, mode := range []string{"deferred_commit_failure", "api_sigkill_after_store"} {
		api.stop(false)
		api.start(mode == "api_sigkill_after_store")
		client.CloseIdleConnections()
		before, beforeClock := snapshot(), freshness()
		beforeQuota, err := monitoringLoopQuota(ctx, store, Str(connector, "id"))
		if err != nil {
			t.Fatal("current admission reservation unavailable")
		}
		sourceClock := writeInput()
		if mode == "deferred_commit_failure" {
			// A deferred constraint trigger fires inside COMMIT, after every
			// statement and domain projection has completed, then rolls it all back.
			_, err = owner.Exec(ctx, `CREATE FUNCTION noc_commit_reject() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'controlled post-store commit failure' USING ERRCODE='23514'; END $$; CREATE CONSTRAINT TRIGGER noc_commit_reject AFTER UPDATE ON connectors DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION noc_commit_reject()`)
			if err != nil {
				t.Fatal("private deferred commit fault installation failed")
			}
		}
		agent.start()
		var original Object
		if mode == "deferred_commit_failure" {
			monitoringLoopAwait(t, ctx, "actual PostgreSQL COMMIT rejection", func() bool { original = commitLabFrame(api.frames(), 500); return original != nil })
			agent.stop(true)
			api.stop(false)
			log, _ := os.ReadFile(api.logPath)
			if !bytes.Contains(log, []byte("controlled post-store commit failure")) || !bytes.Contains(log, []byte("23514")) {
				t.Fatal("actual deferred PostgreSQL error not observed")
			}
		} else {
			monitoringLoopAwait(t, ctx, "actual store acceptance before API crash", func() bool { _, err := os.Stat(api.cfg.Barrier); return err == nil })
			original = commitLabFrame(api.frames(), 0)
			if original == nil {
				t.Fatal("durable original API attempt unavailable")
			}
			api.stop(true)
			agent.stop(true)
		}
		after := snapshot()
		afterFailureClock := freshness()
		if !bytes.Equal(before, after) || !bytes.Equal(Marshal(beforeClock), Marshal(afterFailureClock)) {
			t.Fatal("failed commit or API crash published operational evidence")
		}
		wal := linuxCollectorWAL(t, spool)
		raw := []byte(Str(original, "batch_json"))
		batch, err := parseTelegrafBatch(raw, 262144)
		if err != nil || len(batch.Metrics) != 2 {
			t.Fatal("original two-metric failed attempt unavailable")
		}
		for _, metric := range batch.Metrics {
			if metric.Timestamp != sourceClock {
				t.Fatal("collector changed original fixture timestamp")
			}
		}
		expected, heartbeat, latest, err := normalizeTelegraf(batch, CoreWorkspace, connector, definition, time.Now().UTC())
		if err != nil || len(expected) != 2 || heartbeat.IsZero() || latest.IsZero() {
			t.Fatal("original normalized metric clocks unavailable")
		}
		afterQuota, err := monitoringLoopQuota(ctx, store, Str(connector, "id"))
		policy := defaultTelemetryCapacity()
		if err != nil || !monitoringLoopQuotaDebit(beforeQuota, afterQuota, policy, len(expected), len(raw)) {
			t.Fatal("failed delivery did not retain attempted-write admission costs")
		}
		exportBefore := commitLabExport(t, ctx, vm, Str(connector, "id"), expected)
		if mode == "deferred_commit_failure" {
			if _, err := owner.Exec(ctx, `DROP TRIGGER noc_commit_reject ON connectors; DROP FUNCTION noc_commit_reject()`); err != nil {
				t.Fatal("private commit fault removal failed")
			}
		}
		api.start(false)
		client.CloseIdleConnections()
		agent.start()
		var replay Object
		monitoringLoopAwait(t, ctx, "automatic collector WAL retry after fault removal", func() bool {
			for _, frame := range api.frames() {
				if Num(frame, "http_status") == 204 && linuxCollectorContains(raw, []Object{Object{"http_status": 204, "batch_json": frame["batch_json"]}}) {
					replay = frame
					return true
				}
			}
			return false
		})
		agent.stop(false)
		afterReplay := freshness()
		if Str(afterReplay, "last_seen") != Stamp(heartbeat) || Str(afterReplay, "last_sample_at") != Stamp(latest) {
			t.Fatal("recovery clocks differ from original source clocks")
		}
		recovered := snapshot()
		for range 3 {
			monitoringLoopCall(t, ctx, client, apiURL, monitoringLoopActor{}, "POST", "/api/v1/ingest/"+Str(connector, "id")+"/telegraf", json.RawMessage(raw), 0, token, 204)
		}
		afterDuplicates := snapshot()
		if !bytes.Equal(recovered, afterDuplicates) {
			t.Fatal("duplicate replay changed operational records or freshness")
		}
		exportAfter := commitLabExport(t, ctx, vm, Str(connector, "id"), expected)
		cycle := Object{"mode": mode, "failure_http_status": original["http_status"], "batch_json": string(raw), "batch_sha256": HashToken(string(raw)), "source_timestamp_ns": sourceClock, "before": beforeClock, "after_failure": afterFailureClock, "after_replay": afterReplay, "workspace_tables": tables, "before_domain_sha256": HashToken(string(before)), "failed_domain_sha256": HashToken(string(after)), "recovered_domain_sha256": HashToken(string(recovered)), "duplicate_domain_sha256": HashToken(string(afterDuplicates)), "wal": wal, "original_store_samples_present": true, "store_before_retry_export": string(exportBefore), "store_after_retry_export": string(exportAfter), "store_before_retry_sha256": HashToken(string(exportBefore)), "store_after_retry_sha256": HashToken(string(exportAfter)), "replay_batch_sha256": replay["batch_sha256"], "duplicate_statuses": []int{204, 204, 204}, "sample_count": len(expected)}
		cycle["failed_admission"] = Object{"policy": policy, "policy_sha256": policy.hash(), "before": beforeQuota, "after": afterQuota, "sample_cost": len(expected), "byte_cost": len(raw)}
		if mode == "api_sigkill_after_store" {
			cycle["api_exit_signal"] = "SIGKILL"
			cycle["barrier"] = api.lastBarrier
		} else {
			cycle["postgresql_sqlstate"] = "23514"
			cycle["trigger_deferrable"] = true
		}
		cycles = append(cycles, cycle)
	}
	agent.stop(false)
	api.stop(false)
	monitoringLoopEvidence(t, "replay", Object{"cycles": cycles, "value_relative_tolerance": 1e-12, "value_absolute_tolerance": 1e-12})
	monitoringLoopEvidence(t, "complete", Object{"production_ready": false, "full_g1_accepted": false, "api_processes_started": api.runs, "api_processes_reaped": api.reaped, "collector_processes_started": agent.runs, "collector_processes_reaped": agent.reaped, "scope": "separate API processes; actual PostgreSQL COMMIT rejection/API SIGKILL, VictoriaMetrics and Telegraf; synthetic numeric input"})
}

func startReplayLabAPI(t *testing.T, ctx context.Context, dir string, store *Store, vm *VictoriaMetrics) (*commitLabAPI, string, string, *http.Client) {
	t.Helper()
	certPath, keyPath := filepath.Join(dir, "api.pem"), filepath.Join(dir, "api.key")
	commitLabCertificate(t, certPath, keyPath)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("private port allocation failed")
	}
	address := listener.Addr().String()
	listener.Close()
	apiURL := "https://" + address
	cfg := commitAPIConfig{DatabaseURL: store.Pool.Config().ConnString(), StoreURL: vm.URL, StorePassword: vm.Password, Address: address, Certificate: certPath, Key: keyPath}
	api := &commitLabAPI{t: t, ctx: ctx, dir: dir, cfg: cfg}
	t.Cleanup(func() { api.stop(false) })
	api.start(false)
	trust, _ := os.ReadFile(certPath)
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(trust) {
		t.Fatal("private TLS trust unavailable")
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}, Timeout: 15 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	return api, apiURL, certPath, client
}

type commitLabAPI struct {
	t            *testing.T
	ctx          context.Context
	dir          string
	cfg          commitAPIConfig
	cmd          *exec.Cmd
	runs, reaped int
	logPath      string
	log          *os.File
	lastBarrier  Object
}

func (a *commitLabAPI) start(pause bool) {
	a.t.Helper()
	if a.cmd != nil {
		a.t.Fatal("private API already running")
	}
	a.runs++
	a.cfg.Pause = pause
	a.cfg.Ready = filepath.Join(a.dir, fmt.Sprintf("api-%d.ready", a.runs))
	a.cfg.Trace = filepath.Join(a.dir, fmt.Sprintf("api-%d.trace", a.runs))
	a.cfg.Barrier = filepath.Join(a.dir, fmt.Sprintf("api-%d.barrier", a.runs))
	path := filepath.Join(a.dir, fmt.Sprintf("api-%d.json", a.runs))
	if err := os.WriteFile(path, Marshal(a.cfg), 0600); err != nil {
		a.t.Fatal("private subprocess profile write failed")
	}
	a.logPath = filepath.Join(a.dir, fmt.Sprintf("api-%d.private.log", a.runs))
	var err error
	a.log, err = os.OpenFile(a.logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		a.t.Fatal("private subprocess log creation failed")
	}
	a.cmd = exec.CommandContext(a.ctx, os.Args[0], "-test.run=^TestCollectorCommitAPIProcess$", "-test.timeout=4m")
	a.cmd.Env = []string{"PATH=/usr/bin:/bin", "NOC_TEST_MONITORING_LOOP=disposable-lab", "NOC_TEST_COMMIT_API_CONFIG=" + path}
	a.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	a.cmd.Stdout, a.cmd.Stderr = a.log, a.log
	if err := a.cmd.Start(); err != nil {
		a.cmd = nil
		a.log.Close()
		a.t.Fatal("separate actual API process could not start")
	}
	monitoringLoopAwait(a.t, a.ctx, "separate HTTPS API readiness", func() bool { _, err := os.Stat(a.cfg.Ready); return err == nil })
}

func (a *commitLabAPI) stop(crash bool) {
	a.t.Helper()
	if a.cmd == nil {
		return
	}
	if crash {
		raw, err := os.ReadFile(a.cfg.Barrier)
		if err != nil || json.Unmarshal(raw, &a.lastBarrier) != nil {
			a.t.Fatal("post-store barrier missing before API SIGKILL")
		}
	}
	cmd := a.cmd
	a.cmd = nil
	commitLabReap(a.t, cmd, crash)
	a.reaped++
	a.log.Close()
}

func (a *commitLabAPI) frames() []Object {
	raw, err := os.ReadFile(a.cfg.Trace)
	if err != nil {
		return nil
	}
	if len(raw) > 4<<20 {
		a.t.Fatal("private request trace over budget")
	}
	byID := map[int64]Object{}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var row Object
		if json.Unmarshal(line, &row) == nil {
			byID[Num(row, "frame")] = row
		}
	}
	out := []Object{}
	for id := int64(1); id <= int64(len(byID)); id++ {
		if byID[id] == nil {
			return nil
		}
		out = append(out, byID[id])
	}
	return out
}

func commitLabFrame(frames []Object, status int64) Object {
	for _, frame := range frames {
		if Num(frame, "http_status") == status {
			return frame
		}
	}
	return nil
}

type commitLabAgent struct {
	t                         *testing.T
	ctx                       context.Context
	executable, config, token string
	cmd                       *exec.Cmd
	runs, reaped              int
}

func (a *commitLabAgent) start() {
	a.t.Helper()
	if a.cmd != nil {
		a.t.Fatal("private collector already running")
	}
	a.cmd = exec.CommandContext(a.ctx, a.executable, "--config", a.config)
	a.cmd.Env = []string{"PATH=/usr/bin:/bin", "NOC_INGRESS_TOKEN=" + a.token}
	a.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	a.cmd.Stdout, a.cmd.Stderr = io.Discard, io.Discard
	if err := a.cmd.Start(); err != nil {
		a.cmd = nil
		a.t.Fatal("actual private collector could not start")
	}
	a.runs++
}

func (a *commitLabAgent) stop(crash bool) {
	if a.cmd == nil {
		return
	}
	cmd := a.cmd
	a.cmd = nil
	commitLabReap(a.t, cmd, crash)
	a.reaped++
}

func commitLabReap(t *testing.T, cmd *exec.Cmd, crash bool) {
	t.Helper()
	var signalErr error
	if crash {
		signalErr = cmd.Process.Kill()
	} else {
		signalErr = cmd.Process.Signal(os.Interrupt)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if signalErr != nil {
			t.Error("controlled process signal failed")
		}
		if crash {
			status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
			if err == nil || !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
				t.Error("controlled process did not exit with SIGKILL")
			}
		} else if err != nil {
			t.Error("controlled process did not exit cleanly")
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Error("controlled process cleanup required forced termination")
	}
}

func commitLabCertificate(t *testing.T, certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal("ephemeral TLS key generation failed")
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "Disposable commit API"}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal("ephemeral TLS certificate generation failed")
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal("ephemeral TLS key serialization failed")
	}
	for path, data := range map[string][]byte{certPath: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), keyPath: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal("private TLS file write failed")
		}
	}
}

func commitLabSnapshot(t *testing.T, ctx context.Context, owner *pgx.Conn) (func() []byte, []string) {
	t.Helper()
	rows, err := owner.Query(ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema='public' AND column_name='workspace_id' AND table_name NOT IN ('telemetry_admission_buckets','telemetry_series_registry') ORDER BY table_name`)
	if err != nil {
		t.Fatal("workspace snapshot catalogue unavailable")
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) == 0 {
		t.Fatal("complete workspace snapshot catalogue unavailable")
	}
	return func() []byte {
		t.Helper()
		out := Object{}
		for _, table := range tables {
			var raw []byte
			query := "SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb) FROM " + pgx.Identifier{table}.Sanitize() + " t WHERE workspace_id=$1"
			if err := owner.QueryRow(ctx, query, CoreWorkspace).Scan(&raw); err != nil {
				t.Fatal("workspace domain snapshot unavailable")
			}
			out[table] = json.RawMessage(raw)
		}
		return Marshal(out)
	}, tables
}

func commitLabExport(t *testing.T, ctx context.Context, vm *VictoriaMetrics, connector string, expected []TelemetrySample) []byte {
	t.Helper()
	var raw []byte
	monitoringLoopAwait(t, ctx, "original samples in actual authenticated store export", func() bool {
		selector := "{workspace_id=" + strconv.Quote(CoreWorkspace) + ",connector_id=" + strconv.Quote(connector) + "}"
		req, _ := http.NewRequestWithContext(ctx, "GET", vm.URL+"/api/v1/export?"+url.Values{"match[]": {selector}}.Encode(), nil)
		req.SetBasicAuth("noc", vm.Password)
		res, err := vm.Client.Do(req)
		if err != nil {
			return false
		}
		raw, err = io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || len(raw) > 4<<20 {
			return false
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		stored := []TelemetrySample{}
		for decoder.More() {
			var sample TelemetrySample
			if decoder.Decode(&sample) != nil || sample.Metric["workspace_id"] != CoreWorkspace || sample.Metric["connector_id"] != connector {
				return false
			}
			stored = append(stored, sample)
		}
		return linuxCollectorStored(expected, stored)
	})
	return raw
}
