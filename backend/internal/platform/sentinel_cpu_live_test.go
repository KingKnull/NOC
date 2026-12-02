package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/spoolpublish"
)

func TestSentinelCPUUtilizationInstalledNativePostgresVMRestart(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_CPU") != "disposable-lab" {
		t.Skip("explicit native/non-owner PostgreSQL17/actual VM CPU runner required")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("non-root owner/frozen native binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, e := monitoringLoopAdmin(dsn)
	if e != nil {
		t.Fatal(e)
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	t.Setenv("NOC_LOGS_URL", "")
	server, e := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if e != nil {
		t.Fatal(e)
	}
	trust := sentinelTrust(t)
	server.Sentinel = trust.runtime
	vm := sentinelRenewalVictoriaMetrics(t, ctx)
	server.Telemetry = vm
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	var allowed, dropped atomic.Bool
	var mu sync.Mutex
	wires := map[string][]byte{}
	requests := map[string]sentinel.SampleRequest{}
	attempts := map[string]int{}
	allMTLS, conflict := true, false
	dropID, dropReceipt := "", ""
	outages := 0
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/samples") {
			server.ServeHTTP(w, r)
			return
		}
		raw, e := io.ReadAll(io.LimitReader(r.Body, sentinel.MaxSampleBytes+1))
		r.Body.Close()
		var request sentinel.SampleRequest
		if e != nil || sentinel.DecodeStrictJSON(raw, &request, sentinel.MaxSampleBytes) != nil {
			w.WriteHeader(400)
			return
		}
		canonical, e := sentinel.CanonicalSampleBytes(request)
		if e != nil || !bytes.Equal(canonical, raw) {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		if old, ok := wires[request.EventID]; ok && !bytes.Equal(old, raw) {
			conflict = true
		}
		wires[request.EventID] = raw
		requests[request.EventID] = request
		attempts[request.EventID]++
		if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || len(r.TLS.PeerCertificates) != 1 || sentinel.PayloadSHA256(r.TLS.PeerCertificates[0].Raw) != request.Sample.CertificateSHA256 {
			allMTLS = false
		}
		if !allowed.Load() {
			outages++
			mu.Unlock()
			w.WriteHeader(503)
			return
		}
		mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(raw))
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		for k, v := range out.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(out.Code)
		hasCPU := false
		for _, m := range request.Sample.Measurements {
			hasCPU = hasCPU || m.Name == "cpu.utilization"
		}
		if out.Code == 200 && hasCPU && dropped.CompareAndSwap(false, true) {
			var receipt sentinel.SampleReceipt
			if json.Unmarshal(out.Body.Bytes(), &receipt) == nil {
				mu.Lock()
				dropID, dropReceipt = receipt.EventID, receipt.ReceiptID
				mu.Unlock()
			}
			w.Write([]byte("{"))
			return
		}
		w.Write(out.Body.Bytes())
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	site := "CPU utilization disposable native lab"
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, key, status)
	}
	source := call(requester, "POST", base+"/connectors", Object{"name": site, "kind": "telegraf", "site": site}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": site, "source_id": "lab:cpu-utilization", "connector_id": source["id"], "site": site, "type": "server"}, "", 201)
	managed := "schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n  interval: 1s\n  timeout: 1s\n  filesystems: []\n"
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "cpu-native-host", "configuration_yaml": managed}, "cpu-enroll", 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	dir := t.TempDir()
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory = filepath.Join(dir, "identity")
	token := filepath.Join(dir, "token")
	if e = os.WriteFile(token, []byte(Str(approved, "enrollment_token")), 0600); e != nil {
		t.Fatal(e)
	}
	issued, e := sentinel.Enroll(ctx, cp, token, "cpu-native-host")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(token); e != nil {
		t.Fatal(e)
	}
	identityDigest := fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json"))
	local, _, e := sentinel.ParseManagedConfig([]byte(managed))
	if e != nil {
		t.Fatal(e)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 16 << 20, MaxEvents: 32, ReserveBytes: 1 << 20}
	encoded, e := yaml.Marshal(local)
	if e != nil {
		t.Fatal(e)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	if e = os.WriteFile(configPath, encoded, 0600); e != nil {
		t.Fatal(e)
	}
	start := func(label string) (*exec.Cmd, <-chan error, string) {
		t.Helper()
		path := filepath.Join(dir, label+".log")
		log, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.CommandContext(ctx, os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY"), "run", "--config", configPath)
		cmd.Stdout, cmd.Stderr = log, log
		if e = cmd.Start(); e != nil {
			log.Close()
			t.Fatal(e)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait(); log.Close(); close(done) }()
		t.Cleanup(func() {
			cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("native child not reaped")
			}
		})
		return cmd, done, path
	}
	files := func() []os.DirEntry {
		entries, e := os.ReadDir(local.Queue.Directory)
		if e != nil && !os.IsNotExist(e) {
			t.Fatal(e)
		}
		return entries
	}
	countFiles := func() int {
		n := 0
		for _, entry := range files() {
			if strings.HasSuffix(entry.Name(), ".sample") {
				n++
			}
		}
		return n
	}
	first, done, _ := start("offline")
	sentinelExpiryWait(t, ctx, 12*time.Second, "actual native CPU backlog missing", func() bool { return countFiles() >= 3 })
	// This CPU/replay acceptance exercises a crash after durable publication.
	// Arbitrary SIGKILL can leave unknown staging, which must remain fail-closed
	// for inspection. Never delete it or weaken the outbox to qualify this path.
	var frozenState struct {
		NextSequence uint64 `json:"next_sequence"`
		Key          []byte `json:"key"`
	}
	freezeAttempts := 0
	sentinelExpiryWait(t, ctx, 5*time.Second, "CPU publication/checkpoint did not settle before crash", func() bool {
		freezeAttempts++
		if e := first.Process.Signal(syscall.SIGSTOP); e != nil {
			t.Fatal(e)
		}
		sentinelExpiryWait(t, ctx, time.Second, "owned CPU writer did not stop", func() bool {
			raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/status", first.Process.Pid))
			if e != nil {
				t.Fatal(e)
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "State:") {
					return strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(line, "State:")), "T")
				}
			}
			return false
		})
		raw, e := os.ReadFile(filepath.Join(local.Queue.Directory, "state.json"))
		settled := e == nil && json.Unmarshal(raw, &frozenState) == nil
		n := 0
		unknown := []string{}
		bootstrapSeen := false
		for _, entry := range files() {
			if !entry.Type().IsRegular() {
				settled = false
			}
			switch entry.Name() {
			case "state.json", "instance.lock":
			case spoolpublish.BootstrapComplete:
				bootstrapSeen = true
			default:
				name := entry.Name()
				if len(name) == 27 && strings.HasSuffix(name, ".sample") {
					sequence, e := strconv.ParseUint(name[:20], 10, 64)
					settled = settled && e == nil && sequence > 0 && sequence < frozenState.NextSequence && name == fmt.Sprintf("%020d.sample", sequence)
					n++
				} else {
					unknown = append(unknown, name)
					settled = false
				}
			}
		}
		settled = settled && bootstrapSeen && n >= 3 && frozenState.NextSequence == uint64(n+1)
		if settled {
			// The owned writer is stopped. Authenticate the current completion
			// seal with its private key and the production metric binding; merely
			// recognizing a filename must not qualify a damaged bootstrap.
			directory, err := os.Open(local.Queue.Directory)
			if err != nil {
				t.Fatal("stopped CPU bootstrap directory unavailable")
			}
			err = spoolpublish.VerifyBootstrap(directory, "aether/sentinel/metric-bootstrap/v1\x00"+issued.AgentID, frozenState.Key, "instance.lock")
			directory.Close()
			if err != nil {
				t.Fatal("stopped CPU bootstrap completion did not authenticate")
			}
		}
		if !settled {
			// Names/counts only: state.json contains the private queue key.
			t.Logf("CPU freeze retry: samples=%d next_sequence=%d unknown=%v", n, frozenState.NextSequence, unknown)
			if e := first.Process.Signal(syscall.SIGCONT); e != nil {
				t.Fatal(e)
			}
		}
		return settled
	})
	if e = first.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if e == nil || first.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatal("native SIGKILL not reaped", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("killed writer not reaped")
	}
	inspection := filepath.Join(dir, "inspection")
	if e = os.Mkdir(inspection, 0700); e != nil {
		t.Fatal(e)
	}
	originalFiles := map[string]string{}
	for _, entry := range files() {
		if !entry.Type().IsRegular() {
			t.Fatal("unexpected private spool entry")
		}
		raw, e := os.ReadFile(filepath.Join(local.Queue.Directory, entry.Name()))
		if e != nil {
			t.Fatal(e)
		}
		originalFiles[entry.Name()] = sentinel.PayloadSHA256(raw)
		if e = os.WriteFile(filepath.Join(inspection, entry.Name()), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	identity, e := sentinel.LoadIdentity(cp)
	if e != nil {
		t.Fatal(e)
	}
	fingerprint, history := identity.CertificateSHA256, identity.History()
	if e = identity.Close(); e != nil {
		t.Fatal(e)
	}
	copyConfig := *local.Queue
	copyConfig.Directory = inspection
	// Corrupt only the stopped inspection copy. Its seal must be rejected by
	// the actual outbox opener without repairing/deleting any copied bytes.
	sealPath := filepath.Join(inspection, spoolpublish.BootstrapComplete)
	seal, e := os.ReadFile(sealPath)
	if e != nil {
		t.Fatal("inspection bootstrap completion missing")
	}
	if e = os.WriteFile(sealPath, []byte("corrupt fixture bootstrap completion"), 0600); e != nil {
		t.Fatal(e)
	}
	corruptFiles := sentinelQueueFiles(t, inspection, "*")
	corrupt, corruptErr := sentinel.OpenOutboxWithHistory(copyConfig, issued.AgentID, fingerprint, history)
	if corrupt != nil {
		corrupt.Close()
	}
	if !errors.Is(corruptErr, sentinel.ErrQueueIntegrity) {
		t.Fatal("corrupt inspection bootstrap completion was not refused")
	}
	afterRefusal := sentinelQueueFiles(t, inspection, "*")
	if len(corruptFiles) != len(afterRefusal) {
		t.Fatal("corrupt inspection refusal changed retained file set")
	}
	for name, hash := range corruptFiles {
		if afterRefusal[name] != hash {
			t.Fatal("corrupt inspection refusal changed retained bytes")
		}
	}
	if e = os.WriteFile(sealPath, seal, 0600); e != nil {
		t.Fatal(e)
	}
	q, e := sentinel.OpenOutboxWithHistory(copyConfig, issued.AgentID, fingerprint, history)
	if e != nil {
		t.Fatalf("stopped CPU inspection failed: %v; file hashes=%v", e, originalFiles)
	}
	producer := q.ProducerID()
	originals := []*sentinel.PendingSample{}
	for {
		p, e := q.Next()
		if e != nil {
			t.Fatal(e)
		}
		if p == nil {
			break
		}
		originals = append(originals, p)
		if e = q.Acknowledge(p, sentinel.SampleReceipt{EventID: p.Request.EventID, SHA256: p.SHA256, State: "accepted", ReceiptID: ID(), ReceivedAt: time.Now().UTC()}); e != nil {
			t.Fatal(e)
		}
	}
	if e = q.Close(); e != nil {
		t.Fatal(e)
	}
	if len(originals) < 3 || len(sentinelCPUPercentages(t, originals[0].Request.Sample)) != 0 {
		t.Fatal("first native sample fabricated a CPU interval")
	}
	var selected *sentinel.PendingSample
	for _, p := range originals {
		if len(sentinelCPUPercentages(t, p.Request.Sample)) >= 2 {
			selected = p
			break
		}
	}
	if selected == nil {
		t.Fatal("actual native CPU interval original missing")
	}
	countReceipts := func() int {
		var n int
		if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE workspace_id=$1 AND agent_id=$2`, CoreWorkspace, issued.AgentID).Scan(&n)
		}); e != nil {
			t.Fatal(e)
		}
		return n
	}
	if countReceipts() != 0 {
		t.Fatal("offline503 created receipts")
	}
	for name, h := range originalFiles {
		if fileSHA256ForSentinel(t, filepath.Join(local.Queue.Directory, name)) != h {
			t.Fatal("inspection changed live originals")
		}
	}
	allowed.Store(true)
	second, done, logPath := start("replay")
	sentinelExpiryWait(t, ctx, 25*time.Second, "restart did not replay CPU originals/new samples", func() bool { return countReceipts() >= len(originals)+3 })
	if e = second.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if e != nil {
			raw, _ := os.ReadFile(logPath)
			t.Fatalf("native graceful stop failed: %v %s", e, raw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("restarted native writer not reaped")
	}
	if identityDigest != fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json")) {
		t.Fatal("CPU restart changed identity")
	}
	mu.Lock()
	saved := map[string]sentinel.SampleRequest{}
	for id, r := range requests {
		saved[id] = r
	}
	lostID, lostReceipt, retries, faults, mtls, changed := dropID, dropReceipt, attempts[dropID], outages, allMTLS, conflict
	mu.Unlock()
	if lostID == "" || lostReceipt == "" || retries < 2 || faults < 1 || changed || !mtls {
		t.Fatal("exact CPU retry/mTLS/lost committed reply missing")
	}
	nextSequence := strconv.FormatUint(frozenState.NextSequence, 10)
	restartBaseline := false
	for _, r := range saved {
		if r.Sample.Sequence == nextSequence {
			restartBaseline = len(sentinelCPUPercentages(t, r.Sample)) == 0
		}
	}
	if !restartBaseline {
		t.Fatal("restart inherited process-local CPU baseline")
	}
	hashes := map[string]string{}
	for _, p := range originals {
		var row Object
		if e = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			row, e = tx.sentinelGet(ctx, "sentinel_samples", p.Request.EventID)
			return e
		}); e != nil {
			t.Fatal(e)
		}
		raw, e := server.Sentinel.Journal.Get(ctx, CoreWorkspace, issued.AgentID, p.Request.EventID, p.SHA256)
		if e != nil || !bytes.Equal(raw, p.Canonical) || Str(row, "producer_id") != producer || Str(row, "sha256") != p.SHA256 || Str(row, "observed_at") != Stamp(p.Request.Sample.ObservedAt) {
			t.Fatal("retained CPU original/provenance changed", e)
		}
		hashes[p.Request.EventID] = p.SHA256
		if p.Request.EventID == lostID && Str(row, "receipt_id") != lostReceipt {
			t.Fatal("lost receipt retry changed identity")
		}
		sequence, parseErr := strconv.ParseUint(p.Request.Sample.Sequence, 10, 64)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		if _, e = os.Stat(filepath.Join(local.Queue.Directory, fmt.Sprintf("%020d.sample", sequence))); !os.IsNotExist(e) {
			t.Fatal("confirmed historical CPU original not acknowledged")
		}
	}
	if lostID != selected.Request.EventID { // A different historical/current valid CPU sample can win the reply race.
		var row Object
		if e = store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; row, e = tx.sentinelGet(ctx, "sentinel_samples", lostID); return e }); e != nil || Str(row, "receipt_id") != lostReceipt {
			t.Fatal("lost CPU receipt identity changed", e)
		}
	}
	for {
		n, e := server.ProcessSentinelSamples(ctx, CoreWorkspace, 16)
		if e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			break
		}
	}
	expected := sentinelCPUPercentages(t, selected.Request.Sample)
	query := fmt.Sprintf(`last_over_time(sentinel_cpu_utilization{agent_id=%q,producer_id=%q,sentinel_unit="percent",sentinel_kind="gauge"}[5m])`, issued.AgentID, producer)
	at := selected.Request.Sample.ObservedAt
	u := vm.URL + "/api/v1/query?" + url.Values{"query": {query}, "time": {fmt.Sprintf("%d.%03d", at.Unix(), at.Nanosecond()/int(time.Millisecond))}, "nocache": {"1"}}.Encode()
	visible := 0
	sentinelExpiryWait(t, ctx, 12*time.Second, "actual VM CPU percentages do not match raw basis", func() bool {
		request, e := http.NewRequestWithContext(ctx, "GET", u, nil)
		if e != nil {
			return false
		}
		request.SetBasicAuth("noc", vm.Password)
		response, e := vm.Client.Do(request)
		if e != nil {
			return false
		}
		defer response.Body.Close()
		var result struct {
			Status string `json:"status"`
			Data   struct {
				Result []struct {
					Metric map[string]string `json:"metric"`
					Value  []json.RawMessage `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result) != nil || result.Status != "success" || len(result.Data.Result) != len(expected) {
			return false
		}
		seen := map[string]bool{}
		for _, row := range result.Data.Result {
			cpu := row.Metric["cpu"]
			want, ok := expected[cpu]
			if !ok || seen[cpu] || len(row.Value) != 2 {
				return false
			}
			var text string
			if json.Unmarshal(row.Value[1], &text) != nil {
				return false
			}
			got, e := strconv.ParseFloat(text, 64)
			difference := got - want
			if difference < 0 {
				difference = -difference
			}
			if e != nil || difference > 0.0000005 {
				return false
			}
			seen[cpu] = true
		}
		visible = len(seen)
		return visible == len(expected)
	})
	var super, bypass bool
	if e = store.Pool.QueryRow(ctx, "SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&super, &bypass); e != nil || super || bypass {
		t.Fatal("SQL runtime bypass", e)
	}
	t.Log("SENTINEL_CPU_EVIDENCE " + string(Marshal(Object{"actual_native_process": true, "actual_kernel_aggregate_and_cores": true, "actual_mtls": mtls, "actual_nonowner_postgresql": true, "actual_vm_cpu_visible": visible, "cpu_basis_consistent": true, "admitted_originals": len(originals), "exact_originals_and_receipts": true, "original_sha256": hashes, "identity_sha256": identityDigest, "producer_id": producer, "restart_baseline_omitted": restartBaseline, "fresh_receipts": countReceipts() - len(originals), "lost_reply_attempts": retries, "outage_requests": faults, "writer_reaped": true, "restart_exit": 0, "native_failure_signal": "SIGKILL", "crash_boundary": "settled_publication", "freeze_attempts": freezeAttempts, "frozen_next_sequence": frozenState.NextSequence, "bootstrap_completion_authenticated": true, "corrupt_bootstrap_copy_refused_without_mutation": true, "production_ready": false})))
}
