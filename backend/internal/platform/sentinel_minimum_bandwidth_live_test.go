package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinel"
)

type minimumPrefixBody struct {
	io.Reader
	io.Closer
}

// Explicitly bounded installed workload. The seed uses actual kernel collector
// data; subsequent observations come from separate native processes. No fixture
// ACK ever modifies the live spool, and no source clock or payload is rewritten.
func TestSentinelMinimumBandwidthInstalled(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_MINIMUM_BANDWIDTH") != "disposable-lab" {
		t.Skip("explicit disposable native/PostgreSQL17/VM minimum-bandwidth runner required")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("non-root owner and frozen native binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Minute)
	defer cancel()
	wait := func(limit time.Duration, label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for ctx.Err() == nil && time.Now().Before(deadline) {
			if ready() {
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
		}
		t.Fatal(label, ctx.Err())
	}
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
	var mu sync.Mutex
	historical := map[string]bool{}
	receipts := map[string]sentinel.SampleReceipt{}
	var released bool
	var rejected, heartbeats, configurations, capturedDuringUpload int
	var uploadStarted, uploadCompleted, firstFresh, activeUpload time.Time
	var allTLS = true
	host := sentinelLogsTLSHost(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/api/v1/sentinel/") || strings.HasSuffix(r.URL.Path, "/enroll") {
			server.ServeHTTP(w, r)
			return
		}
		mu.Lock()
		allTLS = allTLS && r.TLS != nil && r.TLS.Version == tls.VersionTLS13 && len(r.TLS.VerifiedChains) > 0 && len(r.TLS.PeerCertificates) == 1
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/samples") {
			prefix := make([]byte, 64)
			if _, err := io.ReadFull(r.Body, prefix); err != nil {
				w.WriteHeader(400)
				return
			}
			mu.Lock()
			denied := false
			for id := range historical {
				denied = denied || !released && bytes.Contains(prefix, []byte(`"event_id":"`+id+`"`))
			}
			if denied {
				rejected++
			}
			if !denied && uploadStarted.IsZero() {
				uploadStarted = time.Now()
			}
			if !denied {
				activeUpload = time.Now()
			}
			mu.Unlock()
			if denied {
				// Fault injection rejects a known historical UUID after64 bytes.
				// Close this HTTP/1 connection instead of draining its long body.
				w.Header().Set("Connection", "close")
				w.WriteHeader(503)
				return
			}
			original := r.Body
			r.Body = minimumPrefixBody{io.MultiReader(bytes.NewReader(prefix), original), original}
			defer func() { mu.Lock(); activeUpload = time.Time{}; mu.Unlock() }()
		}
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		if out.Code == 200 {
			mu.Lock()
			switch {
			case strings.HasSuffix(r.URL.Path, "/heartbeat"):
				heartbeats++
			case strings.HasSuffix(r.URL.Path, "/configuration"):
				configurations++
			case strings.HasSuffix(r.URL.Path, "/samples"):
				var receipt sentinel.SampleReceipt
				if json.Unmarshal(out.Body.Bytes(), &receipt) != nil || receipt.State != "accepted" {
					t.Error("actual receipt response malformed")
				} else {
					receipts[receipt.EventID] = receipt
					if !historical[receipt.EventID] && firstFresh.IsZero() {
						firstFresh, uploadCompleted = time.Now(), time.Now()
					}
				}
			}
			mu.Unlock()
		}
		for key, values := range out.Header() {
			w.Header()[key] = values
		}
		w.WriteHeader(out.Code)
		_, _ = w.Write(out.Body.Bytes())
	}), trust)
	server.Config.PublicURL = host.URL
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, path string, body Object, expected int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, "POST", path, body, 0, "", expected)
	}
	site := "Explicit minimum-bandwidth native pilot"
	source := call(requester, base+"/connectors", Object{"name": site, "kind": "telegraf", "site": site}, 201)
	asset := call(requester, base+"/assets", Object{"name": site, "source_id": "lab:minimum-bandwidth", "connector_id": source["id"], "site": site, "type": "server"}, 201)
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 300s, timeout: 5s, filesystems: ['/']}\n"
	proposal := call(requester, base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "minimum-bandwidth", "configuration_yaml": managed}, 201)
	approved := call(reviewer, base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, 200)
	dir := t.TempDir()
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory, cp.ServerCAFile = filepath.Join(dir, "identity"), filepath.Join(dir, "ca.pem")
	cp.MaxBytesPerSecond, cp.RequestTimeout = 1024, sentinel.Duration(time.Second)
	ca, err := os.ReadFile(trust.capath)
	if err != nil || os.WriteFile(cp.ServerCAFile, ca, 0600) != nil {
		t.Fatal("private configured CA unavailable", err)
	}
	tokenFile := filepath.Join(dir, "token")
	if err = os.WriteFile(tokenFile, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, tokenFile, "minimum-bandwidth")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := identity.CertificateSHA256
	identity.Close()
	local, managedHash, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 16 << 20, MaxEvents: 128, ReserveBytes: 1 << 20}
	collector, err := sentinel.NewSystemCollector(local.System)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := collector.Collect(ctx)
	collector.Close()
	if err != nil || len(collection.Measurements) < 128 {
		t.Fatal("full actual host collection unavailable", err, len(collection.Measurements))
	}
	for _, capability := range collection.Capabilities {
		if capability.State != "available" {
			t.Fatal("declared full host profile has a source gap", capability)
		}
	}
	queue, err := sentinel.OpenOutbox(*local.Queue, issued.AgentID, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := queue.Enqueue(ctx, sentinel.Sample{Format: sentinel.SampleFormat, Collector: "system", IdentityState: "unenrolled", ConfigRevision: "1", ConfigSHA256: managedHash, Collection: collection})
	if err != nil {
		t.Fatal(err)
	}
	seedCanonical, err := sentinel.CanonicalSampleBytes(seed)
	if err != nil || len(seedCanonical) < 64<<10 || len(seedCanonical) > 512<<10 {
		t.Fatal("declared actual profile payload outside bounded lab", err, len(seedCanonical))
	}
	mu.Lock()
	historical[seed.EventID] = true
	mu.Unlock()
	producer := queue.ProducerID()
	if err = queue.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	if err = os.WriteFile(configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	type child struct {
		cmd    *exec.Cmd
		done   chan error
		native *os.Process
		usage  string
	}
	start := func(name string) child {
		log, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		pidPath, usagePath := filepath.Join(dir, name+".pid"), filepath.Join(dir, name+".usage.json")
		cmd := exec.CommandContext(ctx, "python3", "-c", minimumBandwidthMonitor, os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY"), configPath, pidPath, usagePath)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC", "GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
		cmd.Stdout, cmd.Stderr = log, log
		if err = cmd.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait(); log.Close(); close(done) }()
		var pid int
		wait(5*time.Second, "monitor did not start actual frozen native daemon", func() bool {
			raw, err := os.ReadFile(pidPath)
			if err != nil {
				return false
			}
			pid, err = strconv.Atoi(strings.TrimSpace(string(raw)))
			exe, e := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
			return err == nil && e == nil && pid > 1 && pid != cmd.Process.Pid && exe == os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
		})
		native, err := os.FindProcess(pid)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			native.Kill()
			cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("native monitor/child was not reaped")
			}
		})
		return child{cmd, done, native, usagePath}
	}
	first := start("offline")
	files := func() []string {
		paths, _ := filepath.Glob(filepath.Join(local.Queue.Directory, "*.sample"))
		return paths
	}
	wait(45*time.Second, "offline actual daemon did not admit a full observation", func() bool { return len(files()) >= 2 })
	var priorState struct {
		NextSequence uint64 `json:"next_sequence"`
		ProducerID   string `json:"producer_id"`
		Key          []byte `json:"key"`
	}
	wait(5*time.Second, "offline publication/checkpoint did not settle", func() bool {
		first.native.Signal(syscall.SIGSTOP)
		raw, err := os.ReadFile(filepath.Join(local.Queue.Directory, "state.json"))
		settled := err == nil && json.Unmarshal(raw, &priorState) == nil && priorState.NextSequence == uint64(len(files())+1)
		entries, _ := os.ReadDir(local.Queue.Directory)
		for _, entry := range entries {
			settled = settled && (entry.Name() == "state.json" || entry.Name() == "instance.lock" || strings.HasSuffix(entry.Name(), ".sample"))
		}
		if !settled {
			first.native.Signal(syscall.SIGCONT)
		}
		return settled
	})
	first.native.Kill()
	if err := <-first.done; err == nil {
		t.Fatal("offline SIGKILL did not terminate/reap actual writer")
	}
	wait(5*time.Second, "terminated writer left an active upload", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return activeUpload.IsZero()
	})
	queue, err = sentinel.OpenOutbox(*local.Queue, issued.AgentID, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if queue.ProducerID() != producer {
		t.Fatal("restart changed producer")
	}
	// Inspect originals on a private copy; synthetic receipt removes only copies.
	inspection := filepath.Join(dir, "inspection")
	if err = os.Mkdir(inspection, 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(local.Queue.Directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(local.Queue.Directory, entry.Name()))
		if err != nil || os.WriteFile(filepath.Join(inspection, entry.Name()), raw, 0600) != nil {
			t.Fatal("original inspection copy failed", err)
		}
	}
	queue.Close()
	copyConfig := *local.Queue
	copyConfig.Directory = inspection
	copyQueue, err := sentinel.OpenOutbox(copyConfig, issued.AgentID, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	var originals []*sentinel.PendingSample
	for {
		pending, err := copyQueue.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pending == nil {
			break
		}
		originals = append(originals, pending)
		mu.Lock()
		historical[pending.Request.EventID] = true
		mu.Unlock()
		if err = copyQueue.Acknowledge(pending, sentinel.SampleReceipt{EventID: pending.Request.EventID, SHA256: pending.SHA256, State: "accepted", ReceiptID: ID(), ReceivedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	copyQueue.Close()
	if len(originals) < 2 || !bytes.Equal(originals[0].Canonical, seedCanonical) {
		t.Fatal("restart lost seeded/actual daemon originals")
	}
	mu.Lock()
	uploadStarted, uploadCompleted = time.Time{}, time.Time{}
	mu.Unlock()
	second := start("replay")
	started := time.Now()
	var peakRSS, peakQueueBytes int64
	var peakThreads, peakQueueFiles int
	observe := func() {
		raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", second.native.Pid))
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			n, _ := strconv.Atoi(fields[1])
			if fields[0] == "VmHWM:" {
				peakRSS = max(peakRSS, int64(n)*1024)
			}
			if fields[0] == "Threads:" {
				peakThreads = max(peakThreads, n)
			}
		}
		paths := files()
		peakQueueFiles = max(peakQueueFiles, len(paths))
		var size int64
		for _, path := range paths {
			info, err := os.Stat(path)
			if err == nil {
				size += info.Size()
			}
		}
		peakQueueBytes = max(peakQueueBytes, size)
		mu.Lock()
		inFlight := activeUpload
		mu.Unlock()
		if !inFlight.IsZero() {
			for _, path := range paths {
				n, _ := strconv.ParseUint(strings.TrimSuffix(filepath.Base(path), ".sample"), 10, 64)
				info, err := os.Stat(path)
				if n >= priorState.NextSequence && err == nil && info.ModTime().After(inFlight) {
					capturedDuringUpload++
					break
				}
			}
		}
	}
	wait(time.Minute, "native full-payload upload did not start", func() bool {
		observe()
		mu.Lock()
		defer mu.Unlock()
		return !activeUpload.IsZero()
	})
	// Exercise actual approved management while the daemon transmits a large
	// sample. Restart may reuse applied.yaml and need no redundant GET.
	managed2 := strings.Replace(managed, "revision: 1", "revision: 2", 1)
	configuration := call(requester, base+"/sentinel/agents/"+issued.AgentID+"/configurations", Object{"configuration_yaml": managed2}, 201)
	call(reviewer, base+"/sentinel/agents/"+issued.AgentID+"/configurations/"+Str(configuration, "revision")+"/approve", Object{}, 200)
	wait(75*time.Second, "approved configuration did not apply during the long upload", func() bool {
		observe()
		applied := false
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			agent, err := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			applied = err == nil && Str(agent, "applied_config_revision") == "2" && Str(agent, "applied_config_sha256") == Str(configuration, "sha256")
			return err
		})
		return err == nil && applied
	})
	wait(9*time.Minute, "full current-run observation did not receive actual durable receipt during retained history", func() bool {
		observe()
		mu.Lock()
		defer mu.Unlock()
		return !firstFresh.IsZero()
	})
	mu.Lock()
	if len(receipts) != 1 || rejected < 1 || heartbeats < 3 || configurations < 2 || !allTLS || uploadCompleted.Sub(uploadStarted) < time.Minute {
		details := fmt.Sprint(len(receipts), " ", rejected, " ", heartbeats, " ", configurations, " ", allTLS)
		mu.Unlock()
		t.Fatal("minimum-bandwidth full-profile/control/fairness evidence incomplete", details)
	}
	firstLatency := firstFresh.Sub(started)
	released = true
	mu.Unlock()
	wait(12*time.Minute, "retained original history failed to drain at the minimum configured rate", func() bool {
		observe()
		mu.Lock()
		defer mu.Unlock()
		for _, original := range originals {
			receipt, ok := receipts[original.Request.EventID]
			if !ok || receipt.SHA256 != original.SHA256 {
				return false
			}
			n, _ := strconv.ParseUint(original.Request.Sample.Sequence, 10, 64)
			if _, err := os.Stat(filepath.Join(local.Queue.Directory, fmt.Sprintf("%020d.sample", n))); !os.IsNotExist(err) {
				return false
			}
		}
		return true
	})
	drainDuration := time.Since(started)
	second.native.Signal(syscall.SIGTERM)
	select {
	case err := <-second.done:
		if err != nil {
			t.Fatal("replay daemon did not shut down cleanly", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("replay daemon was not reaped")
	}
	var usage struct {
		PID    int     `json:"pid"`
		MaxRSS int64   `json:"max_rss_bytes"`
		User   float64 `json:"user_seconds"`
		System float64 `json:"system_seconds"`
	}
	raw, err = os.ReadFile(second.usage)
	if err != nil || json.Unmarshal(raw, &usage) != nil || usage.PID != second.native.Pid {
		t.Fatal("native process resource identity missing", err)
	}
	peakRSS = max(peakRSS, usage.MaxRSS)
	averageCPU := 100 * (usage.User + usage.System) / drainDuration.Seconds()
	if peakRSS <= 0 || peakRSS > 100000000 || peakThreads <= 0 || peakThreads > 32 || averageCPU > 1 || peakQueueFiles > local.Queue.MaxEvents || peakQueueBytes >= local.Queue.MaxBytes || capturedDuringUpload == 0 {
		t.Fatal("declared full-profile resource/collection bounds failed", peakRSS, peakThreads, averageCPU, peakQueueFiles, peakQueueBytes, capturedDuringUpload)
	}
	queue, err = sentinel.OpenOutbox(*local.Queue, issued.AgentID, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	stats := queue.Stats()
	queue.Close()
	var afterState struct {
		ProducerID string `json:"producer_id"`
		Key        []byte `json:"key"`
	}
	raw, err = os.ReadFile(filepath.Join(local.Queue.Directory, "state.json"))
	if err != nil || json.Unmarshal(raw, &afterState) != nil || afterState.ProducerID != producer || !bytes.Equal(afterState.Key, priorState.Key) || stats.State == "integrity_failure" {
		t.Fatal("replay changed queue key/producer or lost integrity", err)
	}
	for _, original := range originals {
		raw, err := trust.runtime.Journal.Get(ctx, CoreWorkspace, issued.AgentID, original.Request.EventID, original.SHA256)
		if err != nil || !bytes.Equal(raw, original.Canonical) {
			t.Fatal("actual protected historical original changed", err)
		}
		if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, err := tx.sentinelGet(ctx, "sentinel_samples", original.Request.EventID)
			if err == nil && (Str(row, "sha256") != original.SHA256 || Str(row, "producer_id") != producer || Str(row, "observed_at") != Stamp(original.Request.Sample.ObservedAt)) {
				t.Fatal("actual receipt lost original metadata")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	vm := sentinelRenewalVictoriaMetrics(t, ctx)
	server.Telemetry = vm
	for {
		worked, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 16)
		if err != nil {
			t.Fatal(err)
		}
		if worked == 0 {
			break
		}
	}
	var memory sentinel.Measurement
	for _, measurement := range originals[0].Request.Sample.Measurements {
		if measurement.Name == "memory.total" {
			memory = measurement
		}
	}
	if memory.Name == "" {
		t.Fatal("actual full source did not report memory total")
	}
	pressureActualVMQuery(t, ctx, vm, issued.AgentID, producer, originals[0].Request.Sample.ObservedAt, memory)
	mu.Lock()
	contactCount, configCount, receiptCount, denialCount := heartbeats, configurations, len(receipts), rejected
	mu.Unlock()
	originalHashes := Object{}
	for _, original := range originals {
		originalHashes[original.Request.EventID] = original.SHA256
	}
	t.Log("SENTINEL_MINIMUM_BANDWIDTH_EVIDENCE " + string(Marshal(Object{"actual_native_process": true, "actual_pg_receipts": true, "actual_vm_query_visible": true, "actual_full_kernel_profile": true, "source_measurements": len(collection.Measurements), "seed_payload_bytes": len(seedCanonical), "backlog_samples": len(originals), "maximum_bytes_per_second": cp.MaxBytesPerSecond, "network_budget_ms": 1000, "collection_interval_seconds": 300, "first_current_receipt_latency_ms": firstLatency.Milliseconds(), "historical_drain_duration_ms": drainDuration.Milliseconds(), "heartbeat_receipts": contactCount, "configuration_receipts": configCount, "approved_configuration_during_upload": true, "accepted_receipts": receiptCount, "early_historical_503": denialCount, "early_fault_prefix_bytes": 64, "rss_peak_bytes": peakRSS, "threads_peak": peakThreads, "average_native_cpu_percent": averageCPU, "queue_files_peak": peakQueueFiles, "queue_bytes_peak": peakQueueBytes, "remaining_current_samples": stats.Events, "collection_during_upload": true, "exact_originals_preserved": true, "original_sha256": originalHashes, "producer_key_preserved": true, "writer_reaped": true, "production_ready": false})))
}

const minimumBandwidthMonitor = `
import ctypes,json,os,signal,sys
binary,config,pid_path,usage_path=sys.argv[1:]
parent=os.getpid()
pid=os.fork()
if pid==0:
 assert ctypes.CDLL(None).prctl(1,signal.SIGKILL,0,0,0)==0
 assert os.getppid()==parent
 os.execve(binary,[binary,'run','--config',config],os.environ)
def forward(sig,frame):
 try: os.kill(pid,sig)
 except ProcessLookupError: pass
signal.signal(signal.SIGTERM,forward)
signal.signal(signal.SIGINT,forward)
fd=os.open(pid_path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
os.write(fd,str(pid).encode());os.close(fd)
_,status,usage=os.wait4(pid,0)
code=os.waitstatus_to_exitcode(status)
fd=os.open(usage_path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
os.write(fd,json.dumps(dict(pid=pid,max_rss_bytes=usage.ru_maxrss*1024,user_seconds=usage.ru_utime,system_seconds=usage.ru_stime)).encode());os.close(fd)
sys.exit(code if code>=0 else 128-code)
`
