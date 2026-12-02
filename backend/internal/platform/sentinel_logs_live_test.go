package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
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
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/sentinel"
)

func sentinelLogsTLSHost(t *testing.T, handler http.Handler, trust sentinelTestTrust) *httptest.Server {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(100), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	raw, err := x509.CreateCertificate(rand.Reader, cert, trust.cert, pub, trust.key)
	if err != nil {
		t.Fatal(err)
	}
	host := httptest.NewUnstartedServer(handler)
	host.TLS = trust.runtime.TLSConfig()
	host.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{raw}, PrivateKey: key}}
	host.StartTLS()
	t.Cleanup(host.Close)
	return host
}
func TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay(t *testing.T) {
	runSentinelEnrolledLogsPilot(t, false)
}
func TestSentinelEnrolledLogsPostgresVictoriaLogsProcessOutageRecovery(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_VL_RESTART") != "disposable-lab" {
		t.Skip("explicit owned VictoriaLogs process-restart runner required")
	}
	runSentinelEnrolledLogsPilot(t, false)
}
func TestSentinelLogAccountingPostgresVictoriaLogsCrashReplay(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_LOG_ACCOUNTING") != "disposable-lab" {
		t.Skip("explicit enrolled accounting lab required")
	}
	runSentinelEnrolledLogsPilot(t, false, true)
}
func TestSentinelRenewalPostgresVictoriaStoresCrashReplay(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_RENEWAL") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL/native binary/VictoriaLogs/VictoriaMetrics renewal lab required")
	}
	runSentinelEnrolledLogsPilot(t, true)
}
func runSentinelEnrolledLogsPilot(t *testing.T, renewal bool, logAccounting ...bool) {
	accounting := len(logAccounting) > 0 && logAccounting[0]
	restartVL := os.Getenv("NOC_TEST_SENTINEL_VL_RESTART") == "disposable-lab"
	if restartVL && (renewal || accounting) {
		t.Fatal("select the dedicated log-store process-outage mode alone")
	}
	if os.Getenv("NOC_TEST_SENTINEL_LOGS") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17/native binary/VictoriaLogs lab required")
	}
	duration := 110 * time.Second
	if accounting {
		duration = 165 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	binary, vlBinary := os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY"), os.Getenv("NOC_TEST_VICTORIALOGS_BINARY")
	if !filepath.IsAbs(binary) || !filepath.IsAbs(vlBinary) {
		t.Fatal("explicit isolated executables required")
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
	dir := t.TempDir()
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(dir, "originals"), Key: bytes.Repeat([]byte{5}, 32), MaxBytes: 16 << 20, MaxEvents: 100})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	vlOrigin := "http://" + listener.Addr().String()
	listener.Close()
	password := strings.Repeat("disposable-log-secret-", 2)
	passwordPath := filepath.Join(dir, "vl.password")
	os.WriteFile(passwordPath, []byte(password), 0600)
	var vl *exec.Cmd
	var vlDone chan error
	vlRunning := false
	vlPIDs := []int{}
	startVL := func(label string) {
		t.Helper()
		output, err := os.OpenFile(filepath.Join(dir, label), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		vl = exec.CommandContext(ctx, vlBinary, "-httpListenAddr="+strings.TrimPrefix(vlOrigin, "http://"), "-storageDataPath="+filepath.Join(dir, "vl-data"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+passwordPath, "-memory.allowedBytes=67108864")
		vl.Stdout, vl.Stderr = output, output
		if err := vl.Start(); err != nil {
			output.Close()
			t.Fatal(err)
		}
		vlDone = make(chan error, 1)
		vlRunning = true
		vlPIDs = append(vlPIDs, vl.Process.Pid)
		go func(command *exec.Cmd, done chan error, output *os.File) {
			err := command.Wait()
			output.Close()
			done <- err
		}(vl, vlDone, output)
	}
	stopVL := func() error {
		if !vlRunning {
			return nil
		}
		vl.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-vlDone:
			vlRunning = false
			return err
		case <-time.After(5 * time.Second):
			vl.Process.Kill()
			<-vlDone
			vlRunning = false
			return fmt.Errorf("owned VictoriaLogs required forced stop")
		}
	}
	startVL("vl.log")
	defer func() {
		if err := stopVL(); err != nil && restartVL {
			t.Error("owned VictoriaLogs cleanup failed")
		}
	}()
	backend, err := logintel.NewVictoriaLogs(vlOrigin, password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Client.CloseIdleConnections()
	deadline := time.Now().Add(10 * time.Second)
	for !backend.Health(ctx).Available {
		if time.Now().After(deadline) {
			t.Fatal("actual VictoriaLogs readiness failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	server.Logs = &LogRuntime{Journal: journal, Backend: backend}
	var mode atomic.Int32
	var outages, dropped atomic.Int64
	var renewalLoss atomic.Int32
	var renewalLostReplies atomic.Int64
	host := sentinelLogsTLSHost(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if renewal && strings.Contains(r.URL.Path, "/certificates/") {
			recorder := httptest.NewRecorder()
			server.ServeHTTP(recorder, r)
			step := renewalLoss.Load()
			if recorder.Code == 200 && (step == 1 && strings.HasSuffix(r.URL.Path, "/renew") || step == 2 && strings.HasSuffix(r.URL.Path, "/activate")) {
				renewalLostReplies.Add(1)
				renewalLoss.Store(step + 1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(200)
				w.Write([]byte("{"))
				return
			}
			for k, v := range recorder.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(recorder.Code)
			w.Write(recorder.Body.Bytes())
			return
		}
		if renewal && strings.HasSuffix(r.URL.Path, "/samples") && mode.Load() < 2 {
			w.WriteHeader(503)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/logs") {
			switch mode.Load() {
			case 0:
				outages.Add(1)
				w.WriteHeader(503)
				return
			case 1:
				recorder := httptest.NewRecorder()
				server.ServeHTTP(recorder, r)
				if recorder.Code == 202 {
					dropped.Add(1)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(202)
					w.Write([]byte("{"))
					return
				}
				for k, v := range recorder.Header() {
					w.Header()[k] = v
				}
				w.WriteHeader(recorder.Code)
				w.Write(recorder.Body.Bytes())
				return
			}
		}
		server.ServeHTTP(w, r)
	}), trust)
	server.Config.PublicURL = host.URL
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, key, status)
	}
	source := call(requester, "POST", base+"/connectors", Object{"name": "Enrolled log lab", "kind": "telegraf", "site": "Enrolled log lab"}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Native logs", "source_id": "lab:enrolled:logs", "connector_id": source["id"], "site": "Enrolled log lab", "type": "server"}, "", 201)
	path := filepath.Join(dir, "auth.log")
	line := append([]byte("Failed password for root "), 0xff, '\r', '\n')
	os.WriteFile(path, append(append([]byte{}, line...), line...), 0600)
	if accounting {
		if err := os.WriteFile(path, bytes.Repeat(line, 3), 0600); err != nil {
			t.Fatal(err)
		}
	}
	managed := fmt.Sprintf("schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nlogs:\n  enabled: true\n  poll_milliseconds: 100\n  files:\n    - id: auth\n      path: %s\n      max_lines: 1\n      assembly_timeout_seconds: 1\n      mode: live_recovery\n", path)
	if renewal {
		managed = strings.Replace(managed, "system: {enabled: false}", "system: {enabled: true, interval: 60s}", 1)
	}
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": asset["site"], "asset_id": asset["id"], "hostname": "native-log-lab", "configuration_yaml": managed}, "enrolled-log-lab", 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	tokenFile := filepath.Join(dir, "enroll.token")
	os.WriteFile(tokenFile, []byte(Str(approved, "enrollment_token")), 0600)
	enrolled, err := sentinel.Enroll(ctx, cp, tokenFile, "native-log-lab")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := identity.CertificateSHA256
	identity.Close()
	cfg, hash, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ControlPlane = &cp
	cfg.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "metrics"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	cfg.LogQueue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "logs"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	if accounting {
		cfg.LogQueue.MaxEvents = 2
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	os.WriteFile(configPath, raw, 0600)
	start := func(name string) (*exec.Cmd, chan error) {
		out, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, binary, "run", "--config", configPath)
		command.Stdout, command.Stderr = out, out
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		if err = command.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait(); out.Close(); close(done) }()
		t.Cleanup(func() {
			command.Process.Kill()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("native child not reaped")
			}
		})
		return command, done
	}
	queueCount := func() int {
		files, _ := filepath.Glob(filepath.Join(cfg.LogQueue.Directory, "*.event"))
		return len(files)
	}
	waitFor := func(message string, condition func() bool, limits ...time.Duration) {
		t.Helper()
		limit := 10 * time.Second
		if accounting {
			limit = 40 * time.Second
		}
		if len(limits) > 0 {
			limit = limits[0]
		}
		deadline := time.Now().Add(limit)
		for !condition() {
			if time.Now().After(deadline) {
				t.Fatal(message)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	first, done := start("outage")
	waitFor("offline queue missing", func() bool { return queueCount() == 2 && outages.Load() > 0 })
	readHealth := func() sentinel.LogHealth {
		t.Helper()
		var row Object
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			row, e = tx.sentinelGet(ctx, "sentinel_agents", enrolled.AgentID)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		var h sentinel.LogHealth
		if row["reported_logs"] != nil && json.Unmarshal(Marshal(row["reported_logs"]), &h) != nil {
			t.Fatal("invalid persisted log health")
		}
		return h
	}
	var pressureReport *logcollector.Accounting
	if accounting {
		waitFor("durable admission blocks missing from contact", func() bool {
			h := readHealth()
			return h.Accounting != nil && h.Accounting.AdmissionBlocksLowerBound != "0" && h.Accounting.LastBlock != nil && h.Accounting.LastBlock.StartOffset == fmt.Sprint(2*len(line))
		})
		// Rewrite an unread source interval. This proves an observed gap, not
		// how many source events the truncating writer actually removed.
		if err := os.WriteFile(path, line, 0600); err != nil {
			t.Fatal(err)
		}
		waitFor("rewrite gap was cleared by later polls", func() bool {
			h := readHealth()
			return h.Accounting != nil && h.Accounting.LastGap != nil && h.Accounting.LastGap.Code == "copytruncate_or_rewrite" && h.Accounting.SourceGapObservationsLowerBound != "0" && h.Accounting.Uncertain
		})
		pressureReport = readHealth().Accounting
	}
	first.Process.Kill()
	if err = <-done; err == nil {
		t.Fatal("SIGKILL not observed")
	}
	options := logcollector.Options{Directory: cfg.LogQueue.Directory, MaxBytes: 8 << 20, MaxEvents: cfg.LogQueue.MaxEvents, ReserveBytes: 1 << 20, SourceID: enrolled.SourceID, Sentinel: &logcollector.SentinelProvenance{AgentID: enrolled.AgentID, CertificateSHA256: fingerprint, ConfigRevision: "1", ConfigSHA256: hash}}
	q, err := logcollector.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	events, err := q.Pending(8)
	if accounting {
		a := q.Stats().Accounting
		if a == nil || !a.Follows(*pressureReport) || a.UncleanRestarts != "1" || !a.Uncertain {
			t.Fatal("first crash erased accounting", a)
		}
	}
	q.Close()
	if err != nil || len(events) != 2 {
		t.Fatal(err)
	}
	mode.Store(1)
	second, done := start("lost-replies")
	waitFor("durable commit/lost reply not observed", func() bool { return dropped.Load() > 0 })
	waitFor("unacknowledged data removed", func() bool { return queueCount() == 2 })
	second.Process.Kill()
	if err = <-done; err == nil {
		t.Fatal("second SIGKILL not observed")
	}
	var before Object
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; before, e = tx.logGet(ctx, "source", enrolled.SourceID); return e }); err != nil || Num(before, "received_events") != 2 {
		t.Fatal("partial receipt batch not committed", err)
	}
	var renewalEvidence Object
	var historicalSample sentinel.SampleRequest
	var historicalCanonical []byte
	var newFingerprint string
	if renewal {
		historicalSample, historicalCanonical, newFingerprint, renewalEvidence = sentinelRenewalLiveTransition(t, ctx, server, store, cfg, configPath, binary, fingerprint, &renewalLoss)
	}
	mode.Store(2)
	third, done := start("replay")
	waitFor("replay did not drain", func() bool { return queueCount() == 0 })
	if accounting {
		waitFor("third source record not accepted", func() bool {
			var source Object
			err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; source, e = tx.logGet(ctx, "source", enrolled.SourceID); return e })
			return err == nil && Num(source, "received_events") == 3
		})
		// Retain durable history while independently reviewed configuration
		// disables collection during the same running daemon lifecycle.
		disabled := "schema_version: 1\nrevision: 2\nsystem: {enabled: false}\nlogs: {enabled: false}\n"
		configBase := base + "/sentinel/agents/" + enrolled.AgentID + "/configurations"
		call(requester, "POST", configBase, Object{"configuration_yaml": disabled}, "disable-accounting-logs", 201)
		call(reviewer, "POST", configBase+"/2/approve", Object{}, "", 200)
		// One heartbeat fetches/applies the revision, the following heartbeat
		// publishes disabled health. Keep both existing30s+jitter intervals.
		waitFor("disabled log accounting disappeared", func() bool {
			h := readHealth()
			return h.State == "disabled" && h.Accounting != nil && h.Accounting.Follows(*pressureReport) && h.Accounting.UncleanRestarts == "2"
		}, 75*time.Second)
	}
	if renewal {
		waitFor("historical metric queue did not drain", func() bool {
			files, _ := filepath.Glob(filepath.Join(cfg.Queue.Directory, "*.sample"))
			return len(files) == 0
		})
	}
	third.Process.Signal(syscall.SIGTERM)
	if err = <-done; err != nil {
		if accounting {
			diagnostics, _ := os.ReadFile(filepath.Join(dir, "replay.log"))
			t.Log("native status/diagnostics: " + string(diagnostics))
		}
		t.Fatal("native graceful shutdown failed", err)
	}
	var after Object
	receipts := []Object{}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var e error
		after, e = tx.logGet(ctx, "source", enrolled.SourceID)
		if e != nil {
			return e
		}
		for _, event := range events {
			receipt, e := tx.logGet(ctx, "receipt", logcollector.ReceiptID(CoreWorkspace, enrolled.SourceID, event.EventID))
			if e != nil {
				return e
			}
			receipts = append(receipts, receipt)
		}
		if accounting {
			all, e := tx.logPage(ctx, "receipt", "", "", Membership{}, 100)
			if e != nil {
				return e
			}
			receipts = nil
			for _, row := range all {
				if Str(row, "source_id") == enrolled.SourceID {
					receipts = append(receipts, row)
				}
			}
			if len(receipts) != 3 {
				return fmt.Errorf("expected three actual receipts, got%d", len(receipts))
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !accounting && (Num(after, "received_events") != 2 || Str(after, "last_received_at") != Str(before, "last_received_at")) {
		t.Fatal("replay advanced freshness")
	}
	for _, receipt := range receipts {
		original, e := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, Str(receipt, "id"))
		if e != nil {
			t.Fatal(e)
		}
		decoded, e := base64.StdEncoding.DecodeString(original.RawBase64)
		if e != nil || !bytes.Equal(decoded, line) {
			t.Fatal("non-UTF8 original changed")
		}
	}
	var storeOutageEvidence Object
	if restartVL {
		if err := stopVL(); err != nil {
			t.Fatal("initial owned VictoriaLogs stop did not complete cleanly")
		}
		backend.Client.CloseIdleConnections()
		connection, err := net.DialTimeout("tcp", strings.TrimPrefix(vlOrigin, "http://"), time.Second)
		if err == nil {
			connection.Close()
			t.Fatal("owned VictoriaLogs listener remained available after stop")
		}
		if backend.Health(ctx).Available {
			t.Fatal("stopped actual VictoriaLogs falsely reported available")
		}
		failedBefore := server.Logs.Failed.Load()
		if err := server.indexLogReceipts(ctx, CoreWorkspace, receipts); err != nil {
			t.Fatal("actual log-store failure could not persist retry state", err)
		}
		pending := []Object{}
		latestDue := time.Time{}
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			for _, receipt := range receipts {
				row, err := tx.logGet(ctx, "receipt", Str(receipt, "id"))
				if err != nil {
					return err
				}
				due, err := time.Parse(time.RFC3339Nano, Str(row, "due_at"))
				if err != nil || !due.After(time.Now()) || Str(row, "state") != "accepted" || Str(row, "last_error") != "storage_write_unconfirmed" || Str(row, "indexed_at") != "" || Str(row, "claim_owner") != "" || Str(row, "claim_expires_at") != "" || Num(row, "attempts") != 1 {
					return fmt.Errorf("stopped log-store receipt lost accepted/backoff/claim state")
				}
				if due.After(latestDue) {
					latestDue = due
				}
				pending = append(pending, row)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if server.Logs.Indexed.Load() != 0 || server.Logs.Failed.Load() != failedBefore+int64(len(receipts)) {
			t.Fatal("actual stopped log-store failure falsely published indexed progress")
		}
		for _, receipt := range pending {
			original, err := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, Str(receipt, "id"))
			if err != nil || original.RawBase64 != base64.StdEncoding.EncodeToString(line) {
				t.Fatal("actual log-store outage changed retained original")
			}
		}
		if err := server.indexLogReceipts(ctx, CoreWorkspace, pending); err != nil || server.Logs.Failed.Load() != failedBefore+int64(len(receipts)) {
			t.Fatal("log worker ignored actual stored retry deadline")
		}
		startVL("vl-restarted.log")
		sentinelExpiryWait(t, ctx, 10*time.Second, "restarted owned VictoriaLogs unavailable", func() bool { return backend.Health(ctx).Available })
		request, _ := http.NewRequestWithContext(ctx, "GET", vlOrigin+"/metrics", nil)
		response, err := backend.Client.Do(request)
		if err != nil {
			t.Fatal("restarted owned VictoriaLogs auth check unavailable")
		}
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized || len(vlPIDs) != 2 || vlPIDs[0] == vlPIDs[1] {
			t.Fatal("VictoriaLogs restart lost authentication or process identity")
		}
		timer := time.NewTimer(time.Until(latestDue) + 25*time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			t.Fatal("owned VictoriaLogs retry deadline cancelled")
		case <-timer.C:
		}
		receipts = pending
		storeOutageEvidence = Object{"actual_vl_process_outage": true, "vl_pids": vlPIDs, "listener_closed_after_stop": true, "initial_vl_stop_exit": 0, "state_during_outage": "accepted", "last_error_during_outage": "storage_write_unconfirmed", "released_claims": len(receipts), "indexed_during_outage": 0, "exact_originals_retained": len(receipts), "stored_retry_deadline_honored": true, "restart_authentication_enforced": true, "clock_policy_or_checkpoint_changed": false, "synthetic_file_events": true, "production_ready": false}
	}
	if err = server.indexLogReceipts(ctx, CoreWorkspace, receipts); err != nil {
		t.Fatal("real index write failed", err)
	}
	for _, receipt := range receipts {
		id := Str(receipt, "id")
		got, e := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{Str(asset, "site")}}, id)
		if e != nil || got.EventID != id {
			t.Fatal("actual index invisible", e)
		}
		if _, e = backend.Get(ctx, logintel.Scope{WorkspaceID: LabWorkspace}, id); e == nil {
			t.Fatal("foreign tenant saw actual index")
		}
		if _, e = backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{"other"}}, id); e == nil {
			t.Fatal("foreign site saw actual index")
		}
		if got.RawBase64 != "" || got.IngestionMetadata["collector_metadata"] != nil {
			t.Fatal("original provenance leaked into index")
		}
	}
	// Current native health is reported and credential-free in real PostgreSQL.
	var health Object
	store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var e error
		health, e = tx.sentinelGet(ctx, "sentinel_agents", enrolled.AgentID)
		return e
	})
	if health["reported_logs"] == nil {
		t.Fatal("log heartbeat missing")
	}
	var owner, super, bypass bool
	var user string
	if err = store.Pool.QueryRow(ctx, "SELECT current_user,rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&user, &super, &bypass); err != nil || super || bypass {
		t.Fatal("runtime role not isolated", err)
	}
	if err = store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_class WHERE relname='sentinel_agents' AND relowner=(SELECT oid FROM pg_roles WHERE rolname=current_user))").Scan(&owner); err != nil || owner {
		t.Fatal("runtime role owns native schema", err)
	}
	if renewal {
		finishSentinelRenewalLive(t, ctx, server, store, cfg, historicalSample, historicalCanonical, newFingerprint, renewalEvidence)
		renewalEvidence["lost_renewal_replies"] = renewalLostReplies.Load()
	}
	evidence := Object{"schema_version": dbschema.Current, "native_binary_sha256": fileSHA256ForSentinel(t, binary), "victorialogs_binary_sha256": fileSHA256ForSentinel(t, vlBinary), "actual_native_process": true, "sigkill_restarts": 2, "offline_events": 2, "lost_receipt_replies": dropped.Load(), "exact_originals": 2, "actual_index_visible": 2, "workspace_site_isolation": true, "runtime_role_nonowner": true, "raw_base64_and_provenance_excluded_from_index": true, "production_ready": false}
	if restartVL {
		if err := stopVL(); err != nil {
			t.Fatal("restarted owned VictoriaLogs stop did not complete cleanly")
		}
		storeOutageEvidence["restarted_vl_stop_exit"], storeOutageEvidence["actual_index_visible_after_restart"] = 0, len(receipts)
		evidence["store_process_outage"] = storeOutageEvidence
		t.Log("SENTINEL_VL_OUTAGE_EVIDENCE " + string(Marshal(evidence)))
		return
	}
	raw, _ = json.Marshal(evidence)
	if renewal {
		evidence["renewal"] = renewalEvidence
		raw, _ = json.Marshal(evidence)
		t.Log("SENTINEL_RENEWAL_EVIDENCE " + string(raw))
	} else if accounting {
		h := readHealth()
		evidence["log_accounting"] = h.Accounting
		evidence["pressure_checkpoint_retained"] = true
		evidence["gap_preserved_after_success_and_disable"] = true
		evidence["actual_index_visible"] = len(receipts)
		evidence["exact_originals"] = len(receipts)
		raw, _ = json.Marshal(evidence)
		t.Log("SENTINEL_LOG_ACCOUNTING_EVIDENCE " + string(raw))
	} else {
		t.Log("SENTINEL_ENROLLED_LOG_EVIDENCE " + string(raw))
	}
}
func fileSHA256ForSentinel(t *testing.T, path string) string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return sentinel.PayloadSHA256(raw)
}
