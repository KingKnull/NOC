package platform

import (
	"bytes"
	"context"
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
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/recovery"
	"noc.local/platform/internal/sentinel"
)

// Complete synthetic 23-input profile, continuous arrivals and queue10000.
// The container ELF helper is journal-shaped output, NOT actual journald.
func TestSentinelFairLogContinuousDrain(t *testing.T) {
	runSentinelFairLogContinuousDrain(t, false)
}

func TestSentinelStandaloneLogContinuousDrain(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_STANDALONE") != "disposable-lab" {
		t.Skip("explicit standalone API/native/PostgreSQL17/VictoriaLogs lab required")
	}
	runSentinelFairLogContinuousDrain(t, true)
}

func runSentinelFairLogContinuousDrain(t *testing.T, standalone bool) {
	if os.Getenv("NOC_TEST_SENTINEL_FAIR_DRAIN") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17/native/VictoriaLogs health lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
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
	dir := os.Getenv("NOC_TEST_SENTINEL_DRAIN_DATA")
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		t.Fatal("explicit private retained lab directory required")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	journalKey := bytes.Repeat([]byte{5}, 32)
	if standalone {
		path := filepath.Join(dir, "logs-storage-key")
		if _, err := recovery.GenerateStorageKey(path); err != nil {
			t.Fatal(err)
		}
		key, err := recovery.ReadStorageKey(path)
		if err != nil {
			t.Fatal(err)
		}
		journalKey, err = key.DeriveKey("noc/log-journal/v1")
		if err != nil {
			t.Fatal(err)
		}
	}
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(dir, "originals"), Key: journalKey, MaxBytes: 128 << 20, MaxEvents: 30000})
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
	dispatch := http.Handler(server)

	var attemptMu sync.Mutex
	attempts := map[string]int{}
	acceptedByInput := map[string]int{}
	rejectedByInput := map[string]int{}
	requestTimings := []Object{}
	var mode atomic.Int32
	var outages, lostReplies atomic.Int64
	host := sentinelLogsTLSHost(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/logs") {
			raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err != nil {
				w.WriteHeader(400)
				return
			}
			r.Body.Close()
			var body struct {
				SourceID string   `json:"source_id"`
				Events   []Object `json:"events"`
			}
			if json.Unmarshal(raw, &body) != nil {
				w.WriteHeader(400)
				return
			}
			inputIDs := []string{}
			for _, e := range body.Events {
				meta, _ := e["collector_metadata"].(map[string]any)
				id, _ := meta["input_id"].(string)
				inputIDs = append(inputIDs, id)
				attemptMu.Lock()
				attempts[id]++
				attemptMu.Unlock()
				if mode.Load() == 3 && id == "aether-api-log-v1" {
					e["raw_base64"] = "$invalid-lab-base64"
				}
			}
			if mode.Load() == 0 {
				outages.Add(1)
				w.WriteHeader(503)
				return
			}
			if mode.Load() == 3 {
				raw = Marshal(body)
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
			r.ContentLength = int64(len(raw))
			recorder := httptest.NewRecorder()
			requestStart := time.Now()
			dispatch.ServeHTTP(recorder, r)
			attemptMu.Lock()
			if len(requestTimings) < 5000 {
				requestTimings = append(requestTimings, Object{"at": Stamp(requestStart), "seconds": time.Since(requestStart).Seconds(), "request_bytes": len(raw), "items": len(body.Events), "mode": mode.Load(), "status": recorder.Code})
			}
			attemptMu.Unlock()
			var reply struct {
				Items []struct {
					Index int    `json:"index"`
					State string `json:"state"`
				} `json:"items"`
			}
			if json.Unmarshal(recorder.Body.Bytes(), &reply) == nil {
				attemptMu.Lock()
				for _, item := range reply.Items {
					if item.Index >= 0 && item.Index < len(inputIDs) {
						id := inputIDs[item.Index]
						if item.State == "accepted" || item.State == "indexed" {
							acceptedByInput[id]++
						} else if item.State == "rejected" {
							rejectedByInput[id]++
						}
					}
				}
				attemptMu.Unlock()
			}
			if mode.Load() == 1 && recorder.Code == 202 {
				lostReplies.Add(1)
				w.WriteHeader(202)
				_, _ = w.Write([]byte("{"))
				return
			}
			w.WriteHeader(recorder.Code)
			_, _ = w.Write(recorder.Body.Bytes())
			return
		}
		dispatch.ServeHTTP(w, r)
	}), trust)
	server.Config.PublicURL = host.URL
	var standaloneAPI *sentinelStandaloneProcess
	var directDenials []Object
	if standalone {
		standaloneAPI = startSentinelStandaloneAPI(t, ctx, store, trust, dir, host, vlOrigin, password)
		dispatch = standaloneAPI
	}
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, key, status)
	}
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Fair drain lab", "kind": "telegraf", "site": "Fair drain lab"}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Fair drain lab", "source_id": "lab:health", "connector_id": connector["id"], "site": "Fair drain lab", "type": "server"}, "", 201)
	var profile struct {
		Files    []logcollector.FileInput    `json:"files"`
		Journals []logcollector.JournalInput `json:"journals"`
	}
	profileRaw, err := os.ReadFile(os.Getenv("NOC_TEST_SENTINEL_DRAIN_PROFILE"))
	if err != nil || json.Unmarshal(profileRaw, &profile) != nil || len(profile.Files) != 22 || len(profile.Journals) != 1 {
		t.Fatal("complete selected profile required", err)
	}
	ids := []string{}
	expected := map[string]string{}
	expectedCounts := map[string]int{}
	paths := map[string]string{}
	journalData := []byte{}
	appendEvent := func(id string, n int) {
		var line []byte
		if id == profile.Journals[0].ID {
			line = append(Marshal(Object{"__CURSOR": fmt.Sprintf("lab-cursor-%06d", n), "_BOOT_ID": strings.Repeat("a", 32), "__REALTIME_TIMESTAMP": "1794780000000000", "MESSAGE": fmt.Sprintf("labelled development %s event %06d", id, n), "_HOSTNAME": "fair-drain-lab"}), '\n')
			journalData = append(journalData, line...)
			candidate := paths[id] + ".candidate"
			if err := os.WriteFile(candidate, journalData, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(candidate, paths[id]); err != nil {
				t.Fatal(err)
			}
		} else {
			prefix := ""
			for _, f := range profile.Files {
				if f.ID == id && f.StartPattern != "" {
					prefix = "Start-Date: "
				}
			}
			line = append([]byte(fmt.Sprintf("%s%s labelled development event %06d ", prefix, id, n)), 0xff, '\r', '\n')
			if prefix != "" {
				line = append(line, []byte(" continuation of labelled multiline event\n")...)
			}
			f, err := os.OpenFile(paths[id], os.O_WRONLY|os.O_APPEND, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.Write(line)
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatal(err, closeErr)
			}
		}
		expected[string(line)] = id
		expectedCounts[id]++
	}
	managedConfig := sentinel.Config{SchemaVersion: 1, Revision: 1, System: sentinel.DefaultConfig().System, Logs: &sentinel.LogsConfig{Enabled: true, PollMilliseconds: 1000}}
	managedConfig.System.Enabled = false
	for _, f := range profile.Files {
		ids = append(ids, f.ID)
		f.Path = filepath.Join(dir, f.ID+".log")
		paths[f.ID] = f.Path
		initial := []byte{}
		if f.InitialOffset > 0 {
			initial = []byte(strings.Repeat("labelled archived prefix", 4))
			f.InitialOffset = int64(len(initial))
			f.InitialSHA256 = logcollector.Hash(initial)
		}
		if err := os.WriteFile(f.Path, initial, 0600); err != nil {
			t.Fatal(err)
		}
		managedConfig.Logs.Files = append(managedConfig.Logs.Files, f)
	}
	for _, j := range profile.Journals {
		ids = append(ids, j.ID)
		paths[j.ID] = filepath.Join(dir, "journal.jsonl")
		managedConfig.Logs.Journals = append(managedConfig.Logs.Journals, j)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for n := 0; n < 500; n++ {
			appendEvent(id, n)
		}
	}
	managedBytes, err := yaml.Marshal(managedConfig)
	if err != nil {
		t.Fatal(err)
	}
	managed := string(managedBytes)
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": asset["site"], "asset_id": asset["id"], "hostname": "fair-drain-lab", "configuration_yaml": managed}, "fair-drain-lab", 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory = filepath.Join(dir, "identity")
	caBytes, err := os.ReadFile(cp.ServerCAFile)
	if err != nil {
		t.Fatal(err)
	}
	cp.ServerCAFile = filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(cp.ServerCAFile, caBytes, 0600); err != nil {
		t.Fatal(err)
	}
	cp.MaxBytesPerSecond = 64 << 10
	tokenPath := filepath.Join(dir, "enroll.token")
	if err := os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	enrolled, err := sentinel.Enroll(ctx, cp, tokenPath, "fair-drain-lab")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := identity.CertificateSHA256
	if standaloneAPI != nil {
		standaloneAPI.setIdentity(identity)
		directDenials = standaloneAPI.verifyNativeDenials(identity)
	}
	identity.Close()
	cfg, hash, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ControlPlane = &cp
	cfg.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "metrics"), MaxBytes: 8 << 20, MaxEvents: 128, ReserveBytes: 1 << 20}
	cfg.LogQueue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "logs"), MaxBytes: 64 << 20, MaxEvents: 10000, ReserveBytes: 1 << 20}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "agent.yaml")
	if err := os.WriteFile(configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	containerName := "atlas-fair-drain-" + strings.ReplaceAll(ID(), "-", "")
	docker := func(args ...string) []byte {
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("owned Docker action %v: %v %s", args, err, out)
		}
		return out
	}
	image := os.Getenv("NOC_TEST_SENTINEL_DRAIN_IMAGE")
	if !strings.HasPrefix(image, "sha256:") {
		t.Fatal("pinned disposable image required")
	}
	docker("run", "-d", "--name", containerName, "--network=host", "--log-driver=none", "--mount", "type=bind,src="+dir+",dst="+dir, "--mount", "type=bind,src="+dir+",dst=/lab", "--mount", "type=bind,src="+binary+",dst=/aether-sentinel,readonly", image, "sleep", "infinity")
	t.Cleanup(func() {
		out, err := exec.Command("docker", "rm", "-f", containerName).CombinedOutput()
		if err != nil {
			t.Errorf("owned container cleanup %v %s", err, out)
		}
	})
	docker("cp", os.Getenv("NOC_TEST_SENTINEL_JOURNAL_HELPER"), containerName+":/usr/bin/journalctl")
	docker("exec", containerName, "chown", "0:0", "/usr/bin/journalctl")
	docker("exec", containerName, "chmod", "0555", "/usr/bin/journalctl")
	var nativePID int
	start := func(name string) (*exec.Cmd, <-chan error) {
		out, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, "docker", "exec", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), containerName, "/aether-sentinel", "run", "--config", configPath)
		command.Stdout, command.Stderr = out, out
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait(); out.Close(); close(done) }()
		deadline := time.Now().Add(10 * time.Second)
		nativePID = 0
		for nativePID == 0 && time.Now().Before(deadline) {
			dirs, _ := os.ReadDir("/proc")
			for _, d := range dirs {
				pid, err := strconv.Atoi(d.Name())
				if err != nil {
					continue
				}
				cmdline, err := os.ReadFile(filepath.Join("/proc", d.Name(), "cmdline"))
				if err == nil && bytes.HasPrefix(cmdline, []byte("/aether-sentinel\x00run\x00")) && bytes.Contains(cmdline, []byte(configPath)) {
					nativePID = pid
					break
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		if nativePID == 0 {
			t.Fatal("actual native PID unavailable")
		}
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
		status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", nativePID))
		if err != nil {
			return
		}
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", nativePID))
		if err != nil {
			return
		}
		fields := strings.Fields(string(stat[strings.LastIndex(string(stat), ") ")+2:]))
		if len(fields) < 20 {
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
		samples = append(samples, Object{"at": Stamp(time.Now()), "pid": nativePID, "start_ticks": fields[19], "rss": rss, "user_ticks": user, "system_ticks": system, "queue_events": queueCount()})
		if len(samples)%30 == 0 {
			if standaloneAPI != nil {
				standaloneAPI.snapshot("native-progress")
			}
			attemptMu.Lock()
			partial := Marshal(Object{"resource_samples": samples, "receiver_request_timings": requestTimings, "attempts_by_input": attempts, "accepted_attempts_by_input": acceptedByInput, "rejected_attempts_by_input": rejectedByInput})
			attemptMu.Unlock()
			if err := os.WriteFile(filepath.Join(dir, "runtime-progress.json"), partial, 0600); err != nil {
				t.Fatal(err)
			}
		}

	}
	waitFor := func(label string, command *exec.Cmd, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Minute)
		for !condition() {
			sample(command)
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatalf("%s; latest health %s", label, Marshal(readHealth()))
			}
			time.Sleep(time.Second)
		}
		sample(command)
	}
	first, done := start("pressure")
	waitFor("offline full queue", first, func() bool { return queueCount() == 10000 && outages.Load() > 0 })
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
	absence := pressure
	mode.Store(1)
	waitFor("committed receipt lost reply", first, func() bool { return lostReplies.Load() > 0 })
	if queueCount() != 10000 {
		t.Fatal("unconfirmed reply removed originals")
	}
	syscall.Kill(nativePID, syscall.SIGKILL)
	if err := <-done; err == nil {
		t.Fatal("SIGKILL not observed")
	}
	opts := logcollector.Options{Directory: cfg.LogQueue.Directory, MaxBytes: 64 << 20, MaxEvents: 10000, ReserveBytes: 1 << 20, SourceID: enrolled.SourceID, Sentinel: &logcollector.SentinelProvenance{AgentID: enrolled.AgentID, CertificateSHA256: fingerprint, ConfigRevision: "1", ConfigSHA256: hash}}
	retainedFiles, _ := filepath.Glob(filepath.Join(cfg.LogQueue.Directory, "*.event"))
	retainedIDs := []string{}
	retainedHashes := map[string]string{}
	for _, path := range retainedFiles {
		id := strings.TrimSuffix(filepath.Base(path), ".event")
		retainedIDs = append(retainedIDs, id)
		retainedHashes[id] = fileSHA256ForSentinel(t, path)
	}
	q, err := logcollector.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := q.Pending(256)
	if err != nil || len(retained) != 256 || q.Stats().QueuedEvents != 10000 {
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
	for _, path := range retainedFiles {
		if fileSHA256ForSentinel(t, path) != retainedHashes[strings.TrimSuffix(filepath.Base(path), ".event")] {
			t.Fatal("reopen rewrote retained encrypted original")
		}
	}
	initialReceived := received()
	mode.Store(3)
	drainStart := time.Now()
	second, done := start("drain")
	// Continuous phase: one new event per input per second for180 actual ticks.
	continuousStart := time.Now()
	t.Log("full10000 queue retained; continuous180s phase started")
	phaseEvidence := []Object{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for n := 500; n < 680; n++ {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
		for _, id := range ids {
			appendEvent(id, n)
		}
		sample(second)
		if n%30 == 0 {
			t.Logf("continuous tick %d: generated %d received %d queue %d", n-499, len(expected), received(), queueCount())
		}
		if n%10 == 0 {
			attemptMu.Lock()
			counts := map[string]int{}
			for k, v := range acceptedByInput {
				counts[k] = v
			}
			attemptMu.Unlock()
			phaseEvidence = append(phaseEvidence, Object{"at": Stamp(time.Now()), "generated": len(expected), "received": received(), "queue": queueCount(), "accepted_attempts_by_input": counts, "health": readHealth()})
			if err := os.WriteFile(filepath.Join(dir, "phase-progress.json"), Marshal(phaseEvidence), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if n == 529 {
			for _, e := range retained {
				if e.InputID == "aether-api-log-v1" {
					path := filepath.Join(cfg.LogQueue.Directory, e.EventID+".event")
					if fileSHA256ForSentinel(t, path) != retainedHashes[e.EventID] {
						t.Fatal("receiver rejection removed or rewrote pending original", e.EventID)
					}
				}
			}
			attemptMu.Lock()
			for _, id := range ids {
				if id != "aether-api-log-v1" && acceptedByInput[id] == 0 {
					t.Fatalf("other input starved during real receiver rejection: %s", id)
				}
			}
			if rejectedByInput["aether-api-log-v1"] == 0 {
				t.Fatal("real receiver poison refusal not exercised")
			}
			attemptMu.Unlock()
			mode.Store(2)
		}
	}
	reference := map[string]string{}
	for raw, id := range expected {
		reference[base64.StdEncoding.EncodeToString([]byte(raw))] = id
	}
	if err := os.WriteFile(filepath.Join(dir, "expected-originals-base64.json"), Marshal(reference), 0600); err != nil {
		t.Fatal(err)
	}
	continuousSeconds := time.Since(continuousStart).Seconds()
	waitFor("all complete synthetic inputs captured and drained", second, func() bool { return queueCount() == 0 && received() == int64(len(expected)) })
	drainSeconds := time.Since(drainStart).Seconds()
	waitFor("source recovery and completed polls reported", second, func() bool {
		h := readHealth()
		if h.InputStatus == nil || len(h.InputStatus.Inputs) != 23 || h.Accounting == nil {
			return false
		}
		for _, o := range h.InputStatus.Inputs {
			if o.State != "available" || o.ObservedAt == nil {
				return false
			}
		}
		return h.Accounting.Follows(*absence.Accounting) && h.Accounting.SourceGapObservationsLowerBound == "0"
	})
	recovered := readHealth()
	t.Logf("complete capture/drain of %d originals in %.3fs; starting exact census/index validation", len(expected), drainSeconds)
	_ = syscall.Kill(nativePID, syscall.SIGTERM)
	if err := <-done; err != nil {
		t.Fatal("graceful native stop", err)
	}
	receipts := []Object{}
	cursor := ""
	for {
		var page []Object
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			page, e = tx.logPage(ctx, "receipt", "", cursor, Membership{}, 1000)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		receipts = append(receipts, page...)
		if len(page) < 1000 {
			break
		}
		cursor = Str(page[len(page)-1], "id")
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
		if json.Unmarshal([]byte(fmt.Sprint(original.IngestionMetadata["collector_metadata"])), &metadata) != nil || metadata.InputID != input || metadata.Sentinel == nil || metadata.Sentinel.Validate() != nil || metadata.Sentinel.AgentID != enrolled.AgentID || metadata.Sentinel.CertificateSHA256 != fingerprint || metadata.Sentinel.ConfigSHA256 != hash || metadata.Sentinel.ConfigRevision != "1" {
			t.Fatal("original input provenance changed", id)
		}
		if standalone {
			if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				source, err := tx.logGet(ctx, "source", Str(receipt, "source_id"))
				if err != nil {
					return err
				}
				return tx.sentinelLogOriginalAuthority(ctx, source, original)
			}); err != nil {
				t.Fatal("current native original authority", err)
			}
		}
		seen[string(decoded)] = true
		counts[input]++
	}
	for _, eventID := range retainedIDs {
		if !receiptIDs[logcollector.ReceiptID(CoreWorkspace, enrolled.SourceID, eventID)] {
			t.Fatal("retained identity lost", eventID)
		}
	}
	for _, id := range ids {
		if counts[id] != expectedCounts[id] {
			t.Fatal("complete per-input originals", counts)
		}
	}
	indexWaitSeconds := float64(0)
	var allIndexedAt string
	if standaloneAPI != nil {
		standaloneAPI.snapshot("complete-original-census")
		indexWaitStart := time.Now()
		waitFor("actual standalone log worker indexed all receipts", second, func() bool {
			var n int
			if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				return tx.sql.QueryRow(ctx, "SELECT count(*) FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND data->>'state'='indexed'", CoreWorkspace).Scan(&n)
			}); err != nil {
				t.Fatal(err)
			}
			return n == len(receipts)
		})
		indexWaitSeconds = time.Since(indexWaitStart).Seconds()
		allIndexedAt = Stamp(time.Now())
		standaloneAPI.snapshot("all-indexed-before-visibility")
	}
	for offset := 0; !standalone && offset < len(receipts); offset += logReceiptBatchSize {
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
	evidence := Object{"schema_version": dbschema.Current, "native_binary_sha256": fileSHA256ForSentinel(t, binary), "victorialogs_binary_sha256": fileSHA256ForSentinel(t, vlBinary), "workload": "22 selected file identities including apt multiline/synthetic archive fence plus isolated synthetic journal-shaped ELF; 500 initial +180 continuous arrivals per input; 23/s nominal; queue10000; poll1s; mTLS64KiB/s", "exact_originals": len(seen), "per_input_receipts": counts, "retained_backlog": len(retainedIDs), "validated_pending_sample": len(retained), "lost_receipt_replies": lostReplies.Load(), "outage_requests": outages.Load(), "sigkill_restarts": 1, "drain_seconds": drainSeconds, "continuous_seconds": continuousSeconds, "receipts_before_drain": initialReceived, "new_receipts_per_second": float64(int64(len(expected))-initialReceived) / drainSeconds, "pressure": pressure, "recovery": recovered, "resource_samples": samples, "phase_samples": phaseEvidence, "runtime_role_nonowner": true, "container_image": image, "synthetic_journal_helper_sha256": fileSHA256ForSentinel(t, os.Getenv("NOC_TEST_SENTINEL_JOURNAL_HELPER")), "retained_data_directory": dir, "production_ready": false, "limitations": []string{"single-host synthetic profile shape, not operating source bytes or real journald", "180-second arrival phase; not long-duration/fleet/admission-fairness qualification", "no operating endpoint mutation, power/media/key/host-loss qualification"}}
	attemptMu.Lock()
	evidence["attempts_by_input"] = attempts
	evidence["accepted_attempts_by_input"] = acceptedByInput
	evidence["rejected_attempts_by_input"] = rejectedByInput
	evidence["receiver_request_timings"] = requestTimings
	attemptMu.Unlock()
	if standaloneAPI != nil {
		standaloneAPI.snapshot("complete-index-visibility")
		evidence["standalone_api"] = standaloneAPI.evidence()
		evidence["direct_native_denials"] = directDenials
		evidence["index_wait_after_original_census_seconds"] = indexWaitSeconds
		evidence["all_indexed_observed_at"] = allIndexedAt
	}
	if err := os.WriteFile(filepath.Join(dir, "expected-originals-base64.json"), Marshal(reference), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "retained-ciphertext-sha256.json"), Marshal(retainedHashes), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("SENTINEL_FAIR_DRAIN_EVIDENCE " + string(Marshal(evidence)))
}
