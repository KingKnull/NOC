package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

// Six actual native/queue/receipt-store cases. The pressure target is always
// the existing runner-owned bounded tmpfs; no host filesystem is filled.
func TestSentinelFamiliesKernelPressureInstalled(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_FAMILIES_PRESSURE") != "disposable-lab" {
		t.Skip("explicit native/private Docker tmpfs/PostgreSQL/VictoriaLogs runner required")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("non-root owner and frozen native executable required")
	}
	for _, family := range []string{"logs", "software", "file_integrity"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(family+"_"+mode, func(t *testing.T) { sentinelFamilyKernelPressure(t, family, mode) })
		}
	}
}

type familyPressureView struct {
	Files        map[string]string `json:"files"`
	Staging      []string          `json:"staging"`
	Events       int               `json:"events"`
	NextSequence uint64            `json:"next_sequence"`
	Offsets      map[string]int64  `json:"offsets"`
	LockBytes    int               `json:"lock_bytes"`
}

const familyPressureViewScript = pressurePythonGuard + `
d=p+'/'+sys.argv[1]; files={}; staging=[]; next_sequence=0; offsets={}; lock_bytes=0
assert sys.argv[1] in ('logs','records')
if os.path.isdir(d):
 for n in sorted(os.listdir(d)):
  assert not os.path.islink(d+'/'+n)
  if n in ('instance.lock','.collector.lock'):
   lock_bytes=os.stat(d+'/'+n).st_size; continue
  if n.startswith(('.state-','.publish-')): staging.append(n); continue
  with open(d+'/'+n,'rb') as f: files[n]=hashlib.sha256(f.read()).hexdigest()
 if 'state.json' in files:
  with open(d+'/state.json') as f: state=json.load(f)
  next_sequence=state.get('next_sequence',0)
  offsets={k:v['offset'] for k,v in state.get('positions',{}).items()}
print(json.dumps(dict(files=files,staging=staging,next_sequence=next_sequence,offsets=offsets,events=sum(n.endswith(('.record','.event')) for n in files),lock_bytes=lock_bytes)))
`
const familyPressureCopyScript = pressurePythonGuard + `
import shutil
assert sys.argv[1] in ('logs','records')
shutil.copytree(p+'/'+sys.argv[1],'/lab/inspection-queue')
`

type familyPressureTrace struct {
	mu                  sync.Mutex
	wires               map[string][]byte
	attempts            map[string]int
	conflict, allMTLS   bool
	outages             int
	dropID, dropReceipt string
}

func familyPressureVictoriaLogs(t *testing.T, ctx context.Context, server *Server, dir string) *logintel.VictoriaLogs {
	t.Helper()
	binary := os.Getenv("NOC_TEST_VICTORIALOGS_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute actual VictoriaLogs executable required")
	}
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(dir, "originals"), Key: bytes.Repeat([]byte{7}, 32), MaxBytes: 16 << 20, MaxEvents: 100})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	listener.Close()
	password := strings.Repeat("disposable-family-pressure-", 2)
	passwordPath := filepath.Join(dir, "vl.password")
	if err = os.WriteFile(passwordPath, []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	log, err := os.OpenFile(filepath.Join(dir, "vl.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, binary, "-httpListenAddr="+strings.TrimPrefix(origin, "http://"), "-storageDataPath="+filepath.Join(dir, "vl-data"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+passwordPath, "-memory.allowedBytes=67108864")
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); log.Close(); close(done) }()
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
			<-done
		}
	})
	backend, err := logintel.NewVictoriaLogs(origin, password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(backend.Client.CloseIdleConnections)
	sentinelExpiryWait(t, ctx, 10*time.Second, "actual VictoriaLogs readiness", func() bool { return backend.Health(ctx).Available })
	server.Logs = &LogRuntime{Journal: journal, Backend: backend}
	return backend
}

func sentinelFamilyKernelPressure(t *testing.T, family, mode string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 160*time.Second)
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
	dir := t.TempDir()
	var vl *logintel.VictoriaLogs
	if family == "logs" {
		vl = familyPressureVictoriaLogs(t, ctx, server, dir)
	}
	var allowed, dropped atomic.Bool
	trace := familyPressureTrace{wires: map[string][]byte{}, attempts: map[string]int{}, allMTLS: true}
	route := "/records"
	queueName := "records"
	if family == "logs" {
		route = "/logs"
		queueName = "logs"
	}
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, route) {
			server.ServeHTTP(w, r)
			return
		}
		raw, e := io.ReadAll(io.LimitReader(r.Body, sentinelrecords.MaxBytes+1))
		r.Body.Close()
		items := map[string][]byte{}
		fingerprint := ""
		if family == "logs" {
			var batch logBatch
			if e != nil || json.Unmarshal(raw, &batch) != nil || len(batch.Events) == 0 {
				w.WriteHeader(400)
				return
			}
			for _, event := range batch.Events {
				if event.CollectorMetadata == nil || event.CollectorMetadata.Sentinel == nil {
					w.WriteHeader(400)
					return
				}
				items[event.EventID] = Marshal(event)
				fingerprint = event.CollectorMetadata.Sentinel.CertificateSHA256
			}
		} else {
			var request sentinelrecords.Request
			if e != nil || sentinel.DecodeStrictJSON(raw, &request, sentinelrecords.MaxBytes) != nil {
				w.WriteHeader(400)
				return
			}
			canonical, err := sentinelrecords.Canonical(request)
			if err != nil || !bytes.Equal(canonical, raw) {
				w.WriteHeader(400)
				return
			}
			items[request.EventID] = canonical
			fingerprint = request.CertificateSHA256
		}
		trace.mu.Lock()
		for id, wire := range items {
			if old, ok := trace.wires[id]; ok && !bytes.Equal(old, wire) {
				trace.conflict = true
			}
			trace.wires[id] = wire
			trace.attempts[id]++
		}
		if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || len(r.TLS.PeerCertificates) != 1 || sentinel.PayloadSHA256(r.TLS.PeerCertificates[0].Raw) != fingerprint {
			trace.allMTLS = false
		}
		if !allowed.Load() {
			trace.outages++
			trace.mu.Unlock()
			w.WriteHeader(503)
			return
		}
		trace.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(raw))
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		for key, value := range out.Header() {
			w.Header()[key] = value
		}
		w.WriteHeader(out.Code)
		if (out.Code == 200 || out.Code == 202) && dropped.CompareAndSwap(false, true) {
			var id, receipt string
			if family == "logs" {
				var reply struct {
					Items []struct {
						Index     int    `json:"index"`
						EventID   string `json:"event_id"`
						ReceiptID string `json:"receipt_id"`
					} `json:"items"`
				}
				if json.Unmarshal(out.Body.Bytes(), &reply) == nil && len(reply.Items) > 0 {
					var batch logBatch
					if json.Unmarshal(raw, &batch) == nil && reply.Items[0].Index >= 0 && reply.Items[0].Index < len(batch.Events) {
						id, receipt = batch.Events[reply.Items[0].Index].EventID, reply.Items[0].ReceiptID
					}
				}
			} else {
				var reply sentinelrecords.Receipt
				if json.Unmarshal(out.Body.Bytes(), &reply) == nil {
					id, receipt = reply.EventID, reply.ReceiptID
				}
			}
			trace.mu.Lock()
			trace.dropID, trace.dropReceipt = id, receipt
			trace.mu.Unlock()
			w.Write([]byte("{"))
			return
		}
		w.Write(out.Body.Bytes())
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, key, status)
	}
	site := "Family kernel pressure " + family + " " + mode
	source := call(requester, "POST", base+"/connectors", Object{"name": site, "kind": "telegraf", "site": site}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": site, "source_id": "lab:family-pressure:" + family + ":" + mode, "connector_id": source["id"], "site": site, "type": "server"}, "", 201)
	line := append([]byte("Failed password for lab user "), 0xff, '\r', '\n')
	if err = os.WriteFile(filepath.Join(dir, "source.log"), bytes.Repeat(line, 2), 0600); err != nil {
		t.Fatal(err)
	}
	fileBytes := []byte("explicit disposable file-integrity source")
	if err = os.WriteFile(filepath.Join(dir, "config.conf"), fileBytes, 0600); err != nil {
		t.Fatal(err)
	}
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\n"
	switch family {
	case "logs":
		managed += "logs:\n  enabled: true\n  poll_milliseconds: 100\n  files:\n    - {id: auth, path: /lab/source.log, max_lines: 1, assembly_timeout_seconds: 1, mode: live_recovery}\n"
	case "software":
		managed += "software_inventory: {enabled: true, interval: 1s, timeout: 1s}\n"
	case "file_integrity":
		managed += "file_integrity:\n  enabled: true\n  interval: 1s\n  timeout: 1s\n  max_file_bytes: 1024\n  max_total_bytes: 1024\n  files:\n    - {id: explicit, path: /lab/config.conf}\n"
	default:
		t.Fatal("unrecognized family")
	}
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "family-pressure-host", "configuration_yaml": managed}, "family-pressure-enroll", 201)
	approval := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory, cp.ServerCAFile = filepath.Join(dir, "identity"), filepath.Join(dir, "ca.pem")
	ca, err := os.ReadFile(trust.capath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cp.ServerCAFile, ca, 0600); err != nil {
		t.Fatal(err)
	}
	token := filepath.Join(dir, "enroll.token")
	if err = os.WriteFile(token, []byte(Str(approval, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, token, "family-pressure-host")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(token); err != nil {
		t.Fatal(err)
	}
	identityDigest := fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json"))
	local, hash, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	containerCP := cp
	containerCP.IdentityDirectory, containerCP.ServerCAFile = "/lab/identity", "/lab/ca.pem"
	local.ControlPlane = &containerCP
	local.Queue = &sentinel.QueueConfig{Directory: "/lab/samples", MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	queueCfg := sentinel.QueueConfig{Directory: "/pressure/" + queueName, MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	if family == "logs" {
		local.LogQueue = &queueCfg
	} else {
		local.RecordsQueue = &queueCfg
	}
	if family == "file_integrity" {
		local.FileIntegrityPaths = []string{"/lab/config.conf"}
	}
	if err = local.Validate(); err != nil {
		t.Fatal(err)
	}
	rawConfig, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "agent.yaml"), rawConfig, 0600); err != nil {
		t.Fatal(err)
	}
	run := os.Getenv("ATLAS_PRESSURE_RUN")
	image := os.Getenv("NOC_TEST_SENTINEL_PRESSURE_IMAGE")
	if run == "" || len(run) > 64 || len(image) != 71 || !strings.HasPrefix(image, "sha256:") {
		t.Fatal("explicit runner and immutable Docker image required")
	}
	container := "atlas-family-pressure-" + run + "-" + family + "-" + mode
	docker := func(args ...string) []byte {
		t.Helper()
		child, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		raw, e := exec.CommandContext(child, "docker", args...).CombinedOutput()
		if e != nil {
			t.Fatalf("owned family Docker operation failed: %v %s", e, raw)
		}
		return raw
	}
	var cleanupComplete bool
	containerAbsent := func(checkCtx context.Context) bool {
		raw, e := exec.CommandContext(checkCtx, "docker", "ps", "-a", "--filter", "name=^/"+container+"$", "--format", "{{.Names}}").CombinedOutput()
		return e == nil && len(bytes.TrimSpace(raw)) == 0
	}
	t.Cleanup(func() {
		if cleanupComplete {
			return
		}
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		out, e := exec.CommandContext(cleanup, "docker", "rm", "-f", container).CombinedOutput()
		if e != nil {
			t.Errorf("owned container cleanup failed: %v %s", e, out)
			return
		}
		cleanupComplete = containerAbsent(cleanup)
		if !cleanupComplete {
			t.Error("owned container absence not verified")
		}
	})
	mount := fmt.Sprintf("/pressure:rw,noexec,nosuid,nodev,size=32m,nr_inodes=512,mode=0700,uid=%d,gid=%d", os.Geteuid(), os.Getegid())
	docker("run", "-d", "--name", container, "--network=host", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid()), "--pids-limit=64", "--memory=128m", "--memory-swap=128m", "--tmpfs", mount, "--mount", "type=bind,src="+os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")+",dst=/aether-sentinel,readonly", "--mount", "type=bind,src="+dir+",dst=/lab", "--entrypoint=python3", image, "-c", "import signal; signal.pause()")
	start := func() (*exec.Cmd, <-chan error, string) {
		t.Helper()
		log, e := os.CreateTemp(dir, "native-*.log")
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.CommandContext(ctx, "docker", "exec", container, "/aether-sentinel", "run", "--config", "/lab/agent.yaml")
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
				t.Error("native Docker exec not reaped")
			}
		})
		return cmd, done, log.Name()
	}
	view := func() familyPressureView {
		t.Helper()
		raw := docker("exec", container, "python3", "-c", familyPressureViewScript, queueName)
		var result familyPressureView
		if json.Unmarshal(raw, &result) != nil {
			t.Fatal("invalid private queue view")
		}
		return result
	}
	cmd, done, logPath := start()
	minimum := 2
	if family != "logs" {
		minimum = 3
	}
	sentinelExpiryWait(t, ctx, 12*time.Second, "actual collector backlog missing", func() bool {
		v := view()
		return v.Events >= minimum && v.Events < 100 && len(v.Staging) == 0 && v.LockBytes == 4096 && (family == "logs" || v.NextSequence == uint64(v.Events+1))
	})
	docker("exec", container, "python3", "-c", pressureSignalScript, "19")
	before := view()
	if len(before.Staging) != 0 || family != "logs" && before.NextSequence != uint64(before.Events+1) {
		t.Fatal("writer not frozen at a settled boundary")
	}
	if family == "logs" {
		f, e := os.OpenFile(filepath.Join(dir, "source.log"), os.O_APPEND|os.O_WRONLY, 0)
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.Write(line)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	var pressure pressureQueueView
	if json.Unmarshal(docker("exec", container, "python3", "-c", pressureFillScript, mode), &pressure) != nil || mode == "bytes" && (pressure.FreeBlocks != 0 || pressure.FreeInodes == 0) || mode == "inodes" && (pressure.FreeInodes != 0 || pressure.FreeBlocks == 0) {
		t.Fatal("real kernel pressure not reached")
	}
	docker("exec", container, "python3", "-c", pressureSignalScript, "18")
	readAgent := func() Object {
		t.Helper()
		var agent Object
		if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			agent, e = tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			return e
		}); e != nil {
			t.Fatal(e)
		}
		return agent
	}
	readAccounting := func() (*logcollector.Accounting, *sentinel.TypedCapacityAccounting) {
		a := readAgent()
		if family == "logs" {
			var h sentinel.LogHealth
			json.Unmarshal(Marshal(a["reported_logs"]), &h)
			return h.Accounting, nil
		}
		var q sentinel.QueueStats
		json.Unmarshal(Marshal(a["reported_records_queue"]), &q)
		return nil, q.TypedCapacityAccounting
	}
	if mode == "bytes" {
		sentinelExpiryWait(t, ctx, 40*time.Second, "kernel byte backpressure not durably reported", func() bool {
			log, typed := readAccounting()
			if family == "logs" {
				return log != nil && log.Validate() == nil && log.AdmissionBlocksLowerBound != "0" && log.LastBlock.StartOffset == strconv.Itoa(2*len(line))
			}
			return typed != nil && typed.Validate() == nil && (family == "software" && typed.RejectedSoftwareSnapshotsLowerBound != "0" || family == "file_integrity" && typed.RejectedFileIntegritySnapshotsLowerBound != "0")
		})
		if !reflect.DeepEqual(before.Files, view().Files) {
			t.Fatal("byte refusal changed admitted original/checkpoint")
		}
		docker("exec", container, "python3", "-c", pressureSignalScript, "9")
		select {
		case e := <-done:
			if e == nil || cmd.ProcessState.ExitCode() != 137 {
				t.Fatal("SIGKILL not observed/reaped", e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("killed writer not reaped")
		}
	} else {
		select {
		case e := <-done:
			if e == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Fatal("inode failure did not stop native process", e)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("inode failure did not stop writer")
		}
		log, _ := os.ReadFile(logPath)
		expected := []byte("sentinel_queue_integrity")
		if family == "logs" {
			expected = []byte("collector_buffer_integrity")
		}
		if !bytes.Contains(log, expected) {
			t.Fatalf("native inode failure was not explicit: %s", log)
		}
	}
	stopped := view()
	if len(stopped.Staging) != 0 || !reflect.DeepEqual(before.Files, stopped.Files) {
		t.Fatal("kernel failure changed admitted state or left unknown staging")
	}
	if fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json")) != identityDigest {
		t.Fatal("pressure changed identity")
	}
	docker("exec", container, "python3", "-c", familyPressureCopyScript, queueName)
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	var metricState struct {
		ProducerID string `json:"producer_id"`
	}
	metricRaw, err := os.ReadFile(filepath.Join(dir, "samples/state.json"))
	if err != nil || json.Unmarshal(metricRaw, &metricState) != nil || !sentinel.IsUUID(metricState.ProducerID) {
		t.Fatal("native producer missing", err)
	}
	producer := metricState.ProducerID
	inspection := queueCfg
	inspection.Directory = filepath.Join(dir, "inspection-queue")
	var logEvents []logcollector.Event
	var records []*sentinel.PendingRecord
	var expectedLog *logcollector.Accounting
	var expectedTyped *sentinel.TypedCapacityAccounting
	if family == "logs" {
		q, e := logcollector.Open(logcollector.Options{Directory: inspection.Directory, SourceID: issued.SourceID, MaxBytes: inspection.MaxBytes, MaxEvents: inspection.MaxEvents, ReserveBytes: uint64(inspection.ReserveBytes), Sentinel: &logcollector.SentinelProvenance{AgentID: issued.AgentID, CertificateSHA256: identity.CertificateSHA256, ConfigRevision: "1", ConfigSHA256: hash}, CaptureCertificates: identity.History()})
		if e != nil {
			t.Fatal("copied log integrity", e)
		}
		logEvents, e = q.Pending(100)
		expectedLog = q.Stats().Accounting
		if closeErr := q.Close(); closeErr != nil {
			t.Fatal("copied log accounting close", closeErr)
		}
		if e != nil || len(logEvents) != stopped.Events {
			t.Fatal("copied log originals missing", e)
		}
		for _, event := range logEvents {
			raw, e := base64.StdEncoding.DecodeString(event.RawBase64)
			if e != nil || !bytes.Equal(raw, line) {
				t.Fatal("native source bytes changed")
			}
		}
	} else {
		q, e := sentinel.OpenRecordOutbox(inspection, issued.AgentID, producer, identity.CertificateSHA256, identity.History())
		if e != nil {
			t.Fatal("copied typed integrity", e)
		}
		expectedTyped = q.Stats().TypedCapacityAccounting
		for {
			pending, e := q.Peek()
			if e != nil {
				t.Fatal(e)
			}
			if pending == nil {
				break
			}
			records = append(records, pending)
			r := pending.Request
			if family == "software" && (r.Software.State != "complete" || len(r.Software.Packages) == 0) {
				t.Fatal("actual image package coverage incomplete")
			}
			if family == "file_integrity" && (r.FileIntegrity.State != "complete" || len(r.FileIntegrity.Files) != 1 || r.FileIntegrity.Files[0].SHA256 != sentinel.PayloadSHA256(fileBytes)) {
				t.Fatal("actual file evidence mismatch")
			}
			receipt := sentinelrecords.Receipt{ProtocolVersion: 1, Format: r.Format, Category: r.Category, Stream: r.Stream, EventID: r.EventID, AgentID: r.AgentID, ProducerID: r.ProducerID, Sequence: r.Sequence, SHA256: pending.SHA256, ReceiptID: ID(), State: "accepted"}
			if e = q.Ack(receipt); e != nil {
				t.Fatal("test-copy fixture ACK", e)
			}
		}
		if closeErr := q.Close(); closeErr != nil {
			t.Fatal("copied typed accounting close", closeErr)
		}
		if len(records) != stopped.Events {
			t.Fatal("typed original count differs")
		}
	}
	// Release the inspection identity lock before starting the real daemon.
	if err = identity.Close(); err != nil {
		t.Fatal("inspection identity close", err)
	}
	countReceipts := func() int {
		t.Helper()
		var n int
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			if family == "logs" {
				return tx.sql.QueryRow(ctx, `SELECT count(*) FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND data->>'source_id'=$2`, CoreWorkspace, issued.SourceID).Scan(&n)
			}
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_records WHERE workspace_id=$1 AND agent_id=$2`, CoreWorkspace, issued.AgentID).Scan(&n)
		})
		if e != nil {
			t.Fatal(e)
		}
		return n
	}
	if countReceipts() != 0 {
		t.Fatal("503 outage falsely committed receipts")
	}
	docker("exec", container, "python3", "-c", pressureReleaseScript)
	if !reflect.DeepEqual(stopped.Files, view().Files) {
		t.Fatal("headroom recovery changed originals")
	}
	allowed.Store(true)
	cmd, done, logPath = start()
	sentinelExpiryWait(t, ctx, 30*time.Second, "native restart did not replay original receipts", func() bool { return countReceipts() >= stopped.Events+1 })
	sentinelExpiryWait(t, ctx, 15*time.Second, "receipts did not advance local ACK/new collection", func() bool {
		v := view()
		for n := range stopped.Files {
			if strings.HasSuffix(n, ".event") || strings.HasSuffix(n, ".record") {
				if _, ok := v.Files[n]; ok {
					return false
				}
			}
		}
		return true
	})
	var reportedLog *logcollector.Accounting
	var reportedTyped *sentinel.TypedCapacityAccounting
	sentinelExpiryWait(t, ctx, 40*time.Second, "restart lost durable accounting/contact", func() bool {
		reportedLog, reportedTyped = readAccounting()
		if family == "logs" {
			return reportedLog != nil && reportedLog.Validate() == nil && reportedLog.Follows(*expectedLog) && reportedLog.Uncertain && reportedLog.UncleanRestarts == "1"
		}
		return reportedTyped != nil && reportedTyped.Validate() == nil && reportedTyped.Follows(*expectedTyped) && reportedTyped.Uncertain && reportedTyped.UncleanRestarts == "1"
	})
	docker("exec", container, "python3", "-c", pressureSignalScript, "15")
	select {
	case e := <-done:
		if e != nil {
			log, _ := os.ReadFile(logPath)
			t.Fatalf("restarted writer did not exit0: %v %s", e, log)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("restarted writer not reaped")
	}
	if fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json")) != identityDigest {
		t.Fatal("restart changed identity")
	}
	identities := map[string]string{}
	if family == "logs" {
		receipts := []Object{}
		for _, event := range logEvents {
			id := logcollector.ReceiptID(CoreWorkspace, issued.SourceID, event.EventID)
			var receipt Object
			if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; receipt, e = tx.logGet(ctx, "receipt", id); return e }); e != nil {
				t.Fatal(e)
			}
			original, e := server.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
			raw, de := base64.StdEncoding.DecodeString(original.RawBase64)
			if e != nil || de != nil || !bytes.Equal(raw, line) {
				t.Fatal("central protected log original changed", e, de)
			}
			canonicalMetadata, ok := original.IngestionMetadata["collector_metadata"].(string)
			if !ok || !bytes.Equal([]byte(canonicalMetadata), Marshal(logInputFromEvent(event).CollectorMetadata)) {
				t.Fatal("original log checkpoint/provenance changed")
			}
			identities[event.EventID] = event.RawSHA256
			receipts = append(receipts, receipt)
		}
		if e := server.indexLogReceipts(ctx, CoreWorkspace, receipts); e != nil {
			t.Fatal("actual VictoriaLogs projection", e)
		}
		for _, receipt := range receipts {
			id := Str(receipt, "id")
			row, e := vl.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{site}}, id)
			if e != nil || row.EventID != id {
				t.Fatal("actual index missing", e)
			}
			if _, e = vl.Get(ctx, logintel.Scope{WorkspaceID: LabWorkspace}, id); e == nil {
				t.Fatal("foreign tenant read index")
			}
		}
	} else {
		for _, p := range records {
			var row Object
			if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				var e error
				row, e = tx.sentinelGet(ctx, "sentinel_records", p.Request.EventID)
				return e
			}); e != nil {
				t.Fatal(e)
			}
			if Str(row, "sha256") != p.SHA256 || Str(row, "producer_id") != producer || Str(row, "sequence") != p.Request.Sequence || Str(row, "observed_at") != Stamp(p.Request.ObservedAt) {
				t.Fatal("typed receipt provenance changed")
			}
			raw, e := server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, p.Request.EventID, p.SHA256)
			if e != nil || !bytes.Equal(raw, p.Canonical) {
				t.Fatal("central typed protected original changed", e)
			}
			identities[p.Request.EventID] = p.SHA256
		}
	}
	trace.mu.Lock()
	dropID, dropReceipt, retries, outages, conflict, allMTLS := trace.dropID, trace.dropReceipt, trace.attempts[trace.dropID], trace.outages, trace.conflict, trace.allMTLS
	trace.mu.Unlock()
	if dropID == "" || dropReceipt == "" || retries < 2 || conflict || !allMTLS || outages < 1 || outages > 8 {
		t.Fatal("bounded exact retry/mTLS/lost committed reply missing", retries, outages, conflict, allMTLS)
	}
	if e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		if family == "logs" {
			row, e := tx.logGet(ctx, "receipt", logcollector.ReceiptID(CoreWorkspace, issued.SourceID, dropID))
			if e != nil {
				return e
			}
			if Str(row, "id") != dropReceipt {
				return errors.New("log retry changed receipt identity")
			}
			return nil
		}
		row, e := tx.sentinelGet(ctx, "sentinel_records", dropID)
		if e != nil {
			return e
		}
		if Str(row, "receipt_id") != dropReceipt {
			return errors.New("typed retry changed receipt identity")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	var super, bypass, owner bool
	if e := store.Pool.QueryRow(ctx, "SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&super, &bypass); e != nil || super || bypass {
		t.Fatal("runtime role bypass", e)
	}
	if e := store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_class WHERE relname='sentinel_agents' AND relowner=(SELECT oid FROM pg_roles WHERE rolname=current_user))").Scan(&owner); e != nil || owner {
		t.Fatal("runtime role owns schema", e)
	}
	// Cleanup must precede the evidence marker so successful observations cannot
	// mask an owned container that remained live. Deferred cleanup stays a fallback.
	docker("rm", "-f", container)
	check, stop := context.WithTimeout(ctx, 5*time.Second)
	cleanupComplete = containerAbsent(check)
	stop()
	if !cleanupComplete {
		t.Fatal("owned container absence not verified")
	}
	t.Log("SENTINEL_FAMILIES_PRESSURE_EVIDENCE " + string(Marshal(Object{"family": family, "mode": mode, "schema_version": dbschema.Current, "actual_native_process": true, "actual_mtls": allMTLS, "actual_nonowner_postgresql": true, "actual_kernel_enospc": true, "kernel_free_blocks": pressure.FreeBlocks, "kernel_free_inodes": pressure.FreeInodes, "admitted_originals": stopped.Events, "original_sha256": identities, "queue_file_sha256": stopped.Files, "identity_sha256": identityDigest, "producer_id": producer, "original_checkpoint_preserved": true, "exact_central_originals_and_receipts": true, "fresh_collection_and_ack_progress": true, "actual_victorialogs_visible": family == "logs", "outage_requests": outages, "lost_reply_event_id": dropID, "lost_reply_attempts": retries, "native_failure_exit": map[string]int{"bytes": 137, "inodes": 1}[mode], "writer_reaped": true, "restart_exit": 0, "log_accounting": reportedLog, "typed_accounting": reportedTyped, "container_cleanup_complete": cleanupComplete, "image_id": image, "production_ready": false})))
}
