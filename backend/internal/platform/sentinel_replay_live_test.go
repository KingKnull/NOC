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
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelExtendedReplayInstalled(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_REPLAY") != "disposable-lab" {
		t.Skip("explicit disposable native/PostgreSQL17/VM replay runner required")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("non-root owner and frozen native binary required")
	}
	for _, mode := range []string{"recovered", "blocked"} {
		t.Run(mode, func(t *testing.T) { sentinelExtendedReplay(t, mode) })
	}
}

func sentinelExtendedReplay(t *testing.T, mode string) {
	t.Helper()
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
	var released, blocked, lostReply atomic.Bool
	var frontier atomic.Uint64
	blocked.Store(mode == "blocked")
	var mu sync.Mutex
	var offlineAttempts, successfulHistory, successfulCurrent int
	var firstCurrent time.Time
	var freshBeforeComplete bool
	var historicalAtFirstCurrent int
	allMTLS := true
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/samples") {
			server.ServeHTTP(w, r)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, sentinel.MaxSampleBytes+1))
		r.Body.Close()
		var request sentinel.SampleRequest
		if err != nil || sentinel.DecodeStrictJSON(raw, &request, sentinel.MaxSampleBytes) != nil {
			w.WriteHeader(400)
			return
		}
		sequence, err := strconv.ParseUint(request.Sample.Sequence, 10, 64)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		allMTLS = allMTLS && r.TLS != nil && r.TLS.Version == tls.VersionTLS13 && len(r.TLS.PeerCertificates) == 1
		mu.Unlock()
		if !released.Load() || blocked.Load() && sequence < frontier.Load() {
			mu.Lock()
			if !released.Load() {
				offlineAttempts++
			}
			mu.Unlock()
			w.WriteHeader(503)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		if out.Code == 200 {
			mu.Lock()
			if sequence >= frontier.Load() {
				successfulCurrent++
				if firstCurrent.IsZero() {
					firstCurrent = time.Now()
					historicalAtFirstCurrent = successfulHistory
					freshBeforeComplete = successfulHistory < int(frontier.Load()-1)
				}
			} else {
				successfulHistory++
			}
			mu.Unlock()
		}
		for k, v := range out.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(out.Code)
		if out.Code == 200 && lostReply.CompareAndSwap(false, true) {
			_, _ = w.Write([]byte("{")) // deliberate lost committed reply
			return
		}
		_, _ = w.Write(out.Body.Bytes())
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	site := "Replay pilot"
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 1s, timeout: 1s, filesystems: []}\n"
	call := func(actor monitoringLoopActor, path string, body Object, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, "POST", path, body, 0, "", status)
	}
	source := call(requester, base+"/connectors", Object{"name": "Explicit replay fixture " + mode, "kind": "telegraf", "site": site}, 201)
	asset := call(requester, base+"/assets", Object{"name": "Explicit native host replay fixture", "source_id": "lab:replay:" + mode, "connector_id": source["id"], "site": site, "type": "server"}, 201)
	proposal := call(requester, base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "replay-" + mode, "configuration_yaml": managed}, 201)
	approved := call(reviewer, base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, 200)
	dir := t.TempDir()
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory, cp.ServerCAFile, cp.MaxBytesPerSecond = filepath.Join(dir, "identity"), filepath.Join(dir, "ca.pem"), 8<<20
	ca, err := os.ReadFile(trust.capath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cp.ServerCAFile, ca, 0600); err != nil {
		t.Fatal(err)
	}
	tokenPath := filepath.Join(dir, "token")
	if err = os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, tokenPath, "replay-"+mode)
	if err != nil {
		t.Fatal(err)
	}
	local, _, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 32 << 20, MaxEvents: 256, ReserveBytes: 1 << 20}
	raw, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	if err = os.WriteFile(configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var rssPeak atomic.Int64
	type replayChild struct {
		cmd    *exec.Cmd
		done   chan error
		native *os.Process
		usage  string
	}
	start := func(name string) replayChild {
		log, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		pidPath, usagePath := filepath.Join(dir, name+".pid"), filepath.Join(dir, name+".usage.json")
		cmd := exec.CommandContext(ctx, "python3", "-c", replayMonitorScript, os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY"), configPath, pidPath, usagePath)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC", "GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
		cmd.Stdout, cmd.Stderr = log, log
		if err = cmd.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait(); log.Close(); close(done) }()
		var pid int
		sentinelExpiryWait(t, ctx, 5*time.Second, "owned replay monitor did not start native child", func() bool {
			raw, err := os.ReadFile(pidPath)
			if err != nil {
				return false
			}
			pid, err = strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil || pid <= 1 || pid == cmd.Process.Pid {
				return false
			}
			exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
			return err == nil && exe == os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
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
				t.Error("owned replay writer was not reaped")
			}
		})
		return replayChild{cmd: cmd, done: done, native: native, usage: usagePath}
	}
	measureRSS := func(child replayChild) {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", child.native.Pid))
		if err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "VmHWM:") {
					fields := strings.Fields(line)
					if len(fields) == 3 {
						kb, _ := strconv.ParseInt(fields[1], 10, 64)
						rssPeak.Store(max(rssPeak.Load(), kb*1024))
					}
				}
			}
		}
	}
	measureExitRSS := func(child replayChild) {
		raw, err := os.ReadFile(child.usage)
		var usage struct {
			PID          int   `json:"pid"`
			MaxRSSBytes  int64 `json:"max_rss_bytes"`
			MonitorBytes int64 `json:"monitor_rss_bytes"`
		}
		if err != nil || json.Unmarshal(raw, &usage) != nil || usage.PID != child.native.Pid || usage.MaxRSSBytes <= 0 || usage.MonitorBytes <= 0 || usage.MonitorBytes > 16<<20 {
			t.Fatal("native child resource identity/baseline unavailable", err)
		}
		rssPeak.Store(max(rssPeak.Load(), usage.MaxRSSBytes))
	}
	first := start("offline")
	started := time.Now()
	sentinelExpiryWait(t, ctx, 45*time.Second, "actual offline queue did not admit32 samples", func() bool {
		measureRSS(first)
		files, _ := filepath.Glob(filepath.Join(local.Queue.Directory, "*.sample"))
		return len(files) >= 32
	})
	// Quiesce only this test-owned child at a settled publication/checkpoint.
	var state struct {
		NextSequence uint64 `json:"next_sequence"`
		ProducerID   string `json:"producer_id"`
	}
	settled := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = first.native.Signal(syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		raw, e := os.ReadFile(filepath.Join(local.Queue.Directory, "state.json"))
		files, _ := filepath.Glob(filepath.Join(local.Queue.Directory, "*.sample"))
		entries, _ := os.ReadDir(local.Queue.Directory)
		settled = e == nil && json.Unmarshal(raw, &state) == nil && state.NextSequence == uint64(len(files)+1)
		for _, entry := range entries {
			settled = settled && (entry.Name() == "state.json" || entry.Name() == "instance.lock" || strings.HasSuffix(entry.Name(), ".sample"))
		}
		if settled {
			break
		}
		first.native.Signal(syscall.SIGCONT)
		time.Sleep(25 * time.Millisecond)
	}
	if !settled {
		t.Fatal("native publication did not settle before crash barrier")
	}
	if err = first.native.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-first.done:
		if err == nil {
			t.Fatal("SIGKILL did not terminate offline writer")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("offline writer was not reaped")
	}
	measureExitRSS(first)
	frontier.Store(state.NextSequence)
	offlineDuration := time.Since(started)
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := identity.CertificateSHA256
	identity.Close()
	// Iterate only a disposable copy with local receipt fixtures; live spool
	// deletion below is performed solely by real server receipts.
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
			t.Fatal("private inspection copy failed", err)
		}
	}
	copyConfig := *local.Queue
	copyConfig.Directory = inspection
	q, err := sentinel.OpenOutbox(copyConfig, issued.AgentID, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	var backlog []*sentinel.PendingSample
	for {
		p, err := q.Next()
		if err != nil {
			t.Fatal(err)
		}
		if p == nil {
			break
		}
		backlog = append(backlog, p)
		if err = q.Acknowledge(p, sentinel.SampleReceipt{EventID: p.Request.EventID, SHA256: p.SHA256, State: "accepted", ReceiptID: ID(), ReceivedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	if err = q.Close(); err != nil || len(backlog) < 32 {
		t.Fatal("inspection lost admitted backlog", err, len(backlog))
	}
	released.Store(true)
	restartAt := time.Now()
	second := start("replay")
	sentinelExpiryWait(t, ctx, 12*time.Second, "current-run sample did not precede historical completion", func() bool {
		measureRSS(second)
		var fresh int
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1 AND (data->>'sequence')::numeric >= $2::numeric`, issued.AgentID, strconv.FormatUint(frontier.Load(), 10)).Scan(&fresh)
		})
		return err == nil && fresh > 0
	})
	mu.Lock()
	firstLatency := firstCurrent.Sub(restartAt)
	earlyHistory, fair, mtls, retries := historicalAtFirstCurrent, freshBeforeComplete, allMTLS, offlineAttempts
	mu.Unlock()
	if !fair || !mtls || firstLatency < 0 || mode == "blocked" && earlyHistory != 0 || retries < 1 || retries > 8 {
		t.Fatal("replay fairness/mTLS/offline retry bounds failed", fair, mtls, earlyHistory, retries)
	}
	blocked.Store(false)
	sentinelExpiryWait(t, ctx, 20*time.Second, "historical queue did not drain after source recovery", func() bool {
		measureRSS(second)
		var accepted int
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1 AND (data->>'sequence')::numeric < $2::numeric`, issued.AgentID, strconv.FormatUint(frontier.Load(), 10)).Scan(&accepted)
		})
		if err != nil || accepted != len(backlog) {
			return false
		}
		for _, p := range backlog {
			sequence, _ := strconv.ParseUint(p.Request.Sample.Sequence, 10, 64)
			if _, err := os.Stat(filepath.Join(local.Queue.Directory, fmt.Sprintf("%020d.sample", sequence))); !os.IsNotExist(err) {
				return false
			}
		}
		return true
	})
	drainDuration := time.Since(restartAt)
	if err = second.native.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-second.done:
		if err != nil {
			t.Fatal("replay writer did not close cleanly", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("replay writer was not reaped")
	}
	measureExitRSS(second)
	if rssPeak.Load() <= 0 || rssPeak.Load() > 128<<20 {
		t.Fatal("declared native RSS budget failed", rssPeak.Load())
	}
	identities := Object{}
	for _, p := range backlog {
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, err := tx.sentinelGet(ctx, "sentinel_samples", p.Request.EventID)
			if err != nil {
				return err
			}
			if Str(row, "sha256") != p.SHA256 || Str(row, "producer_id") != state.ProducerID || Str(row, "observed_at") != Stamp(p.Request.Sample.ObservedAt) {
				t.Fatal("receipt metadata changed original identity")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		raw, err := trust.runtime.Journal.Get(ctx, CoreWorkspace, issued.AgentID, p.Request.EventID, p.SHA256)
		if err != nil || !bytes.Equal(raw, p.Canonical) {
			t.Fatal("historical protected original changed", err)
		}
		identities[p.Request.EventID] = p.SHA256
	}
	vm := sentinelRenewalVictoriaMetrics(t, ctx)
	server.Telemetry = vm
	for i := 0; i < len(backlog)+16; i++ {
		worked, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 16)
		if err != nil {
			t.Fatal(err)
		}
		if worked == 0 {
			break
		}
	}
	var measurement sentinel.Measurement
	for _, m := range backlog[0].Request.Sample.Measurements {
		if m.Name == "memory.total" {
			measurement = m
		}
	}
	if measurement.Name == "" {
		t.Fatal("actual host did not report its memory total")
	}
	pressureActualVMQuery(t, ctx, vm, issued.AgentID, state.ProducerID, backlog[0].Request.Sample.ObservedAt, measurement)
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var newestID string
		var newestAt string
		if err := tx.sql.QueryRow(ctx, `SELECT id,data->>'observed_at' FROM sentinel_samples WHERE agent_id=$1 ORDER BY (data->>'observed_at')::timestamptz DESC LIMIT 1`, issued.AgentID).Scan(&newestID, &newestAt); err != nil {
			return err
		}
		agent, err := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
		// This installed stream has one-second collection spacing. Compare
		// original metadata strings, preserving their nanosecond precision.
		if err == nil && (Str(agent, "last_sample_at") != newestAt || Str(agent, "last_sample_id") != newestID) {
			t.Fatal("actual SQL newest-source pair regressed after replay/projection")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Log("SENTINEL_REPLAY_EVIDENCE " + string(Marshal(Object{"mode": mode, "backlog_samples": len(backlog), "offline_duration_ms": offlineDuration.Milliseconds(), "offline_attempts": retries, "drain_duration_ms": drainDuration.Milliseconds(), "actual_native_process": true, "actual_pg_receipts": true, "actual_vm_query_visible": true, "fresh_before_history_complete": fair, "historical_receipts_before_first_current": earlyHistory, "first_current_receipt_latency_ms": firstLatency.Milliseconds(), "exact_originals_preserved": true, "original_sha256": identities, "writer_reaped": true, "rss_peak_bytes": rssPeak.Load(), "gomemlimit_bytes": 64 << 20, "gomaxprocs": 2, "production_ready": false})))
}

// Start the monitor by exec before it forks the native process. Linux wait4
// otherwise includes the large race-test parent's pre-exec inherited RSS.
// Parent death kills only this monitor's child; normal signals/reap are explicit.
const replayMonitorScript = `
import ctypes,json,os,signal,sys
binary,config,pid_path,usage_path=sys.argv[1:]
baseline=0
for line in open('/proc/self/status'):
 if line.startswith('VmHWM:'): baseline=int(line.split()[1])*1024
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
os.write(fd,json.dumps(dict(pid=pid,max_rss_bytes=usage.ru_maxrss*1024,monitor_rss_bytes=baseline)).encode());os.close(fd)
sys.exit(code if code>=0 else 128-code)
`
