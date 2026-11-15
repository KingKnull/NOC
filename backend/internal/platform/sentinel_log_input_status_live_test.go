package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// This finite, completely retained three-input workload qualifies only its
// declared lab. It does not sample or certify the running endpoint's backlog.
func TestSentinelLogInputHealthPostgresVictoriaLogsDrain(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_LOG_HEALTH") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17/native/VictoriaLogs health lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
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
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(dir, "originals"), Key: bytes.Repeat([]byte{5}, 32), MaxBytes: 16 << 20, MaxEvents: 512})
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
	vlLog, err := os.OpenFile(filepath.Join(dir, "vl.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	vl := exec.CommandContext(ctx, vlBinary, "-httpListenAddr="+strings.TrimPrefix(vlOrigin, "http://"), "-storageDataPath="+filepath.Join(dir, "vl-data"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+passwordPath, "-memory.allowedBytes=67108864")
	vl.Stdout, vl.Stderr = vlLog, vlLog
	if err = vl.Start(); err != nil {
		t.Fatal(err)
	}
	vlDone := make(chan error, 1)
	go func() { vlDone <- vl.Wait(); vlLog.Close() }()
	defer func() {
		vl.Process.Signal(syscall.SIGTERM)
		select {
		case <-vlDone:
		case <-time.After(5 * time.Second):
			vl.Process.Kill()
			<-vlDone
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
	var outages, lostReplies atomic.Int64
	host := sentinelLogsTLSHost(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/logs") {
			if mode.Load() == 0 {
				outages.Add(1)
				w.WriteHeader(503)
				return
			}
			if mode.Load() == 1 {
				recorder := httptest.NewRecorder()
				server.ServeHTTP(recorder, r)
				if recorder.Code == 202 {
					lostReplies.Add(1)
					w.WriteHeader(202)
					_, _ = w.Write([]byte("{"))
					return
				}
				w.WriteHeader(recorder.Code)
				_, _ = w.Write(recorder.Body.Bytes())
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
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Health lab", "kind": "telegraf", "site": "Health lab"}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Health lab", "source_id": "lab:health", "connector_id": connector["id"], "site": "Health lab", "type": "server"}, "", 201)
	ids := []string{"primary", "secondary", "recovering"}
	expected := map[string]string{}
	paths := map[string]string{}
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nlogs:\n  enabled: true\n  poll_milliseconds: 100\n  files:\n"
	for _, id := range ids {
		path := filepath.Join(dir, id+".log")
		paths[id] = path
		var data []byte
		for i := 0; i < 128; i++ {
			line := append([]byte(fmt.Sprintf("%s labelled development event %03d ", id, i)), 0xff, '\r', '\n')
			expected[string(line)] = id
			data = append(data, line...)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		managed += fmt.Sprintf("    - id: %s\n      path: %s\n      max_lines: 1\n      assembly_timeout_seconds: 1\n      mode: live_recovery\n", id, path)
	}
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": asset["site"], "asset_id": asset["id"], "hostname": "health-lab", "configuration_yaml": managed}, "health-lab", 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	tokenPath := filepath.Join(dir, "enroll.token")
	if err := os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	enrolled, err := sentinel.Enroll(ctx, cp, tokenPath, "health-lab")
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
	cfg.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "metrics"), MaxBytes: 8 << 20, MaxEvents: 128, ReserveBytes: 1 << 20}
	cfg.LogQueue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "logs"), MaxBytes: 8 << 20, MaxEvents: 128, ReserveBytes: 1 << 20}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	if err := os.WriteFile(configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	start := func(name string) (*exec.Cmd, <-chan error) {
		out, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, binary, "run", "--config", configPath)
		command.Stdout, command.Stderr = out, out
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait(); out.Close(); close(done) }()
		t.Cleanup(func() {
			_ = command.Process.Kill()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("owned native not reaped")
			}
		})
		return command, done
	}
	readAgent := func() Object {
		var row Object
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			row, e = tx.sentinelGet(ctx, "sentinel_agents", enrolled.AgentID)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}
	readHealth := func() sentinel.LogHealth {
		row := readAgent()
		var health sentinel.LogHealth
		if row["reported_logs"] != nil && json.Unmarshal(Marshal(row["reported_logs"]), &health) != nil {
			t.Fatal("persisted health invalid")
		}
		return health
	}
	queueCount := func() int {
		files, err := filepath.Glob(filepath.Join(cfg.LogQueue.Directory, "*.event"))
		if err != nil {
			t.Fatal(err)
		}
		return len(files)
	}
	samples := []Object{}
	sample := func(command *exec.Cmd) {
		status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", command.Process.Pid))
		if err != nil {
			return
		}
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", command.Process.Pid))
		if err != nil {
			return
		}
		fields := strings.Fields(string(stat[strings.LastIndex(string(stat), ") ")+2:]))
		if len(fields) < 13 {
			return
		}
		user, e1 := strconv.ParseUint(fields[11], 10, 64)
		system, e2 := strconv.ParseUint(fields[12], 10, 64)
		if e1 != nil || e2 != nil {
			return
		}
		rss := ""
		for _, line := range strings.Split(string(status), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				rss = strings.TrimSpace(strings.TrimPrefix(line, "VmRSS:"))
			}
		}
		samples = append(samples, Object{"at": Stamp(time.Now()), "pid": command.Process.Pid, "rss": rss, "user_ticks": user, "system_ticks": system, "queue_events": queueCount()})
	}
	waitFor := func(label string, command *exec.Cmd, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(85 * time.Second)
		for !condition() {
			sample(command)
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatalf("%s; latest health %s", label, Marshal(readHealth()))
			}
			time.Sleep(300 * time.Millisecond)
		}
		sample(command)
	}
	first, done := start("pressure")
	waitFor("offline full queue", first, func() bool { return queueCount() == 128 && outages.Load() > 0 })
	waitFor("negotiated pressure report", first, func() bool {
		h := readHealth()
		if h.InputStatus == nil || h.Accounting == nil || h.Accounting.AdmissionBlocksLowerBound == "0" {
			return false
		}
		if h.Accounting.SourceGapObservationsLowerBound != "0" {
			t.Fatal("admission invented access gap", h.Accounting)
		}
		for _, o := range h.InputStatus.Inputs {
			for _, code := range o.Issues {
				if code == "admission_backpressure" {
					return true
				}
			}
		}
		return false
	})
	pressure := readHealth()
	// Temporarily remove only the test-owned name. Retain every byte/inode.
	held := paths["recovering"] + ".retained"
	if err := os.Rename(paths["recovering"], held); err != nil {
		t.Fatal(err)
	}
	waitFor("source absence distinguished", first, func() bool {
		h := readHealth()
		if h.InputStatus == nil || h.Accounting == nil {
			return false
		}
		o := h.InputStatus.Inputs["recovering"]
		return o.State == "attention" && strings.Contains(strings.Join(o.Issues, ","), "file_checkpoint_or_source_unavailable") && h.Accounting.SourceGapObservationsLowerBound != "0"
	})
	absence := readHealth()
	if err := os.Rename(held, paths["recovering"]); err != nil {
		t.Fatal(err)
	}
	mode.Store(1)
	waitFor("committed receipt lost reply", first, func() bool { return lostReplies.Load() > 0 })
	if queueCount() != 128 {
		t.Fatal("unconfirmed reply removed originals")
	}
	first.Process.Kill()
	if err := <-done; err == nil {
		t.Fatal("SIGKILL not observed")
	}
	opts := logcollector.Options{Directory: cfg.LogQueue.Directory, MaxBytes: 8 << 20, MaxEvents: 128, ReserveBytes: 1 << 20, SourceID: enrolled.SourceID, Sentinel: &logcollector.SentinelProvenance{AgentID: enrolled.AgentID, CertificateSHA256: fingerprint, ConfigRevision: "1", ConfigSHA256: hash}}
	q, err := logcollector.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := q.Pending(128)
	if err != nil || len(retained) != 128 {
		t.Fatal("retained backlog", len(retained), err)
	}
	reopened := q.Stats().Accounting
	if reopened == nil || !reopened.Follows(*absence.Accounting) || reopened.UncleanRestarts != "1" {
		t.Fatal("crash lost durable evidence", reopened)
	}
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	received := func() int64 {
		count := int64(0)
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, e := tx.logGet(ctx, "source", enrolled.SourceID)
			if e == nil {
				count = Num(row, "received_events")
			}
			return e
		}); err != nil {
			t.Fatal(err)
		}
		return count
	}
	initialReceived := received()
	mode.Store(2)
	drainStart := time.Now()
	second, done := start("drain")
	waitFor("all three complete inputs captured and drained", second, func() bool { return queueCount() == 0 && received() == int64(len(expected)) })
	drainSeconds := time.Since(drainStart).Seconds()
	waitFor("source recovery and completed polls reported", second, func() bool {
		h := readHealth()
		if h.InputStatus == nil || len(h.InputStatus.Inputs) != 3 || h.Accounting == nil {
			return false
		}
		for _, o := range h.InputStatus.Inputs {
			if o.State != "available" || o.ObservedAt == nil {
				return false
			}
		}
		return h.Accounting.Follows(*absence.Accounting) && h.Accounting.SourceGapObservationsLowerBound != "0"
	})
	recovered := readHealth()
	_ = second.Process.Signal(syscall.SIGTERM)
	if err := <-done; err != nil {
		t.Fatal("graceful native stop", err)
	}
	// Exercise receiver denials against the real non-owner SQL transaction.
	before := readAgent()
	identity, err = sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	transport := host.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.Certificates = []tls.Certificate{identity.Certificate}
	defer transport.CloseIdleConnections()
	nativeHTTP := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	var metricQueue sentinel.QueueStats
	if json.Unmarshal(Marshal(before["reported_queue"]), &metricQueue) != nil {
		t.Fatal("metric queue report")
	}
	request := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: Str(before, "producer_id"), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: hash, Queue: metricQueue, Logs: &recovered}
	denials := map[string]int{}
	for name, change := range map[string]func(*sentinel.HeartbeatRequest){
		"stale detailed report": func(r *sentinel.HeartbeatRequest) {
			r.Logs.ObservedAt = r.Logs.ObservedAt.Add(-time.Minute)
			for id, o := range r.Logs.InputStatus.Inputs {
				at := o.ObservedAt.Add(-time.Minute)
				o.ObservedAt = &at
				r.Logs.InputStatus.Inputs[id] = o
			}
		},
		"same clock pending erasure": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStates["primary"] = "input_unavailable"
			r.Logs.InputStatus.Inputs["primary"] = logcollector.InputObservation{State: "pending"}
		},
		"missing approved input": func(r *sentinel.HeartbeatRequest) {
			delete(r.Logs.InputStates, "primary")
			delete(r.Logs.InputStatus.Inputs, "primary")
		},
		"foreign input": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStates["foreign"] = "input_unavailable"
			r.Logs.InputStatus.Inputs["foreign"] = logcollector.InputObservation{State: "pending"}
		},
		"unknown diagnostic": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStates["primary"] = "input_unavailable"
			r.Logs.InputStatus.Inputs["primary"] = logcollector.InputObservation{State: "attention", ObservedAt: &r.Logs.ObservedAt, Issues: []string{"/private/path"}}
		},
		"wrong producer":      func(r *sentinel.HeartbeatRequest) { r.ProducerID = ID() },
		"wrong applied scope": func(r *sentinel.HeartbeatRequest) { r.AppliedConfigSHA256 = strings.Repeat("f", 64) },
	} {
		var bad sentinel.HeartbeatRequest
		if json.Unmarshal(Marshal(request), &bad) != nil {
			t.Fatal("heartbeat copy")
		}
		change(&bad)
		req, err := http.NewRequestWithContext(ctx, "POST", host.URL+"/api/v1/sentinel/"+CoreWorkspace+"/agents/"+enrolled.AgentID+"/heartbeat?log_input_status=1", bytes.NewReader(Marshal(bad)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		response, err := nativeHTTP.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 65537))
		response.Body.Close()
		if err != nil || response.StatusCode < 400 || !bytes.Equal(Marshal(before), Marshal(readAgent())) {
			t.Fatal("denied SQL report mutated contact or authority", name, response.StatusCode, err)
		}
		denials[name] = response.StatusCode
	}
	receipts := []Object{}
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var e error
		receipts, e = tx.logPage(ctx, "receipt", "", "", Membership{}, 513)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if len(receipts) != len(expected) {
		t.Fatal("receipt census", len(receipts))
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	receiptIDs := map[string]bool{}
	for _, receipt := range receipts {
		id := Str(receipt, "id")
		receiptIDs[id] = true
		original, err := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := base64.StdEncoding.DecodeString(original.RawBase64)
		input, exists := expected[string(decoded)]
		if err != nil || !exists || seen[string(decoded)] {
			t.Fatal("original mutated, foreign, duplicate or missing", id)
		}
		var metadata LogCollectorMetadata
		if json.Unmarshal([]byte(fmt.Sprint(original.IngestionMetadata["collector_metadata"])), &metadata) != nil || metadata.InputID != input || metadata.Sentinel == nil || metadata.Sentinel.Validate() != nil {
			t.Fatal("original input provenance changed", id)
		}
		seen[string(decoded)] = true
		counts[input]++
	}
	for _, event := range retained {
		if !receiptIDs[logcollector.ReceiptID(CoreWorkspace, enrolled.SourceID, event.EventID)] {
			t.Fatal("retained identity lost", event.EventID)
		}
	}
	for _, id := range ids {
		if counts[id] != 128 {
			t.Fatal("finite-source fairness", counts)
		}
	}
	for offset := 0; offset < len(receipts); offset += logReceiptBatchSize {
		if err := server.indexLogReceipts(ctx, CoreWorkspace, receipts[offset:min(offset+logReceiptBatchSize, len(receipts))]); err != nil {
			t.Fatal("actual VictoriaLogs indexing", err)
		}
	}
	for _, receipt := range receipts {
		id := Str(receipt, "id")
		got, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{Str(asset, "site")}}, id)
		if err != nil || got.EventID != id || got.RawBase64 != "" {
			t.Fatal("index visibility/protection", err)
		}
	}
	id := Str(receipts[0], "id")
	if _, err := backend.Get(ctx, logintel.Scope{WorkspaceID: LabWorkspace}, id); err == nil {
		t.Fatal("foreign workspace index access")
	}
	if _, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{"foreign"}}, id); err == nil {
		t.Fatal("foreign site index access")
	}
	var super, bypass, owner bool
	if err := store.Pool.QueryRow(ctx, "SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&super, &bypass); err != nil || super || bypass {
		t.Fatal("runtime role isolation", err)
	}
	if err := store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_class WHERE relname='sentinel_agents' AND relowner=(SELECT oid FROM pg_roles WHERE rolname=current_user))").Scan(&owner); err != nil || owner {
		t.Fatal("runtime schema ownership", err)
	}
	evidence := Object{"schema_version": dbschema.Current, "native_binary_sha256": fileSHA256ForSentinel(t, binary), "victorialogs_binary_sha256": fileSHA256ForSentinel(t, vlBinary), "workload": "all 384 unique labelled non-UTF8 originals in three finite128-record files; queue128; poll100ms; no continuous arrivals", "exact_originals": len(seen), "per_input_receipts": counts, "retained_backlog": len(retained), "lost_receipt_replies": lostReplies.Load(), "outage_requests": outages.Load(), "sigkill_restarts": 1, "drain_seconds": drainSeconds, "receipts_before_drain": initialReceived, "new_receipts_per_second": float64(int64(len(expected))-initialReceived) / drainSeconds, "pressure": pressure, "absence": absence, "recovery": recovered, "resource_samples": samples, "runtime_role_nonowner": true, "production_ready": false, "limitations": []string{"single-host finite workload, not continuous-source or sustained/fleet fairness", "no running local endpoint changes or full10000-event/local workload drain qualification", "process CPU ticks/RSS, no host media/power-loss or capacity acceptance"}}
	evidence["sql_report_denials"] = denials
	t.Log("SENTINEL_LOG_HEALTH_EVIDENCE " + string(Marshal(evidence)))
}
