package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/sentinel"
)

// This requires an actual native executable, Docker/private tmpfs, real
// PostgreSQL17 and a dedicated actual VM process. API/domain code is embedded
// behind a real mTLS listener; standalone API/proxy/fleet qualification is absent.
func TestSentinelStoragePressureInstalled(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_PRESSURE") != "disposable-lab" {
		t.Skip("explicit enrolled pressure runner/disposable PostgreSQL17/private Docker tmpfs/native and VM binaries required")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("non-root test owner and absolute frozen native binary required")
	}
	for _, mode := range []string{"bytes", "inodes"} {
		t.Run(mode, func(t *testing.T) { sentinelEnrolledPressure(t, mode) })
	}
}

type pressureSampleTrace struct {
	mu             sync.Mutex
	attempts       map[string]int
	requests       map[string]sentinel.SampleRequest
	dropID         string
	dropReply      sentinel.SampleReceipt
	conflict       bool
	allMTLS        bool
	firstAt        time.Time
	successAt      time.Time
	outageAttempts int
	outageBytes    int64
}

func sentinelEnrolledPressure(t *testing.T, mode string) {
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
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	var allowed atomic.Bool
	var dropped atomic.Bool
	trace := &pressureSampleTrace{attempts: map[string]int{}, requests: map[string]sentinel.SampleRequest{}, allMTLS: true}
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
		trace.mu.Lock()
		if trace.firstAt.IsZero() {
			trace.firstAt = time.Now()
		}
		trace.attempts[request.EventID]++
		if old, exists := trace.requests[request.EventID]; exists {
			previous, _ := sentinel.CanonicalSampleBytes(old)
			if !bytes.Equal(previous, raw) {
				trace.conflict = true
			}
		}
		trace.requests[request.EventID] = request
		if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || len(r.TLS.PeerCertificates) != 1 || sentinel.PayloadSHA256(r.TLS.PeerCertificates[0].Raw) != request.Sample.CertificateSHA256 {
			trace.allMTLS = false
		}
		trace.mu.Unlock()
		if !allowed.Load() {
			trace.mu.Lock()
			trace.outageAttempts++
			trace.outageBytes += int64(len(raw))
			trace.mu.Unlock()
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		for k, values := range out.Header() {
			w.Header()[k] = values
		}
		w.WriteHeader(out.Code)
		if out.Code == 200 && dropped.CompareAndSwap(false, true) {
			var receipt sentinel.SampleReceipt
			if json.Unmarshal(out.Body.Bytes(), &receipt) == nil {
				trace.mu.Lock()
				trace.dropID, trace.dropReply, trace.successAt = request.EventID, receipt, time.Now()
				trace.mu.Unlock()
			}
			_, _ = w.Write([]byte("{")) // committed receipt, deliberately unconfirmed reply
			return
		}
		_, _ = w.Write(out.Body.Bytes())
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, method, path, body, 0, key, status)
	}
	site := "Explicit enrolled pressure " + mode
	source := call(requester, "POST", base+"/connectors", Object{"name": site, "kind": "telegraf", "site": site}, "", 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": site, "source_id": "lab:pressure:" + mode, "connector_id": source["id"], "site": site, "type": "server"}, "", 201)
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 1s, timeout: 1s, filesystems: []}\n"
	proposal := call(requester, "POST", base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "pressure-" + mode, "configuration_yaml": managed}, "pressure-enroll-"+mode, 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	dir := t.TempDir()
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory, cp.ServerCAFile = filepath.Join(dir, "identity"), filepath.Join(dir, "ca.pem")
	ca, err := os.ReadFile(trust.capath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cp.ServerCAFile, ca, 0600); err != nil {
		t.Fatal(err)
	}
	tokenPath := filepath.Join(dir, "enroll.token")
	if err = os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, tokenPath, "pressure-"+mode)
	if err != nil {
		t.Fatal(err)
	}
	identitySHA := fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json"))
	if err = os.Remove(tokenPath); err != nil {
		t.Fatal(err)
	} // only the test-owned consumed token
	local, _, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	containerCP := cp
	containerCP.IdentityDirectory, containerCP.ServerCAFile = "/lab/identity", "/lab/ca.pem"
	containerCP.MaxBytesPerSecond = 1 << 20
	local.ControlPlane = &containerCP
	maxEvents := 100
	local.Queue = &sentinel.QueueConfig{Directory: "/pressure/samples", MaxBytes: 8 << 20, MaxEvents: maxEvents, ReserveBytes: 1 << 20}
	rawConfig, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "agent.yaml"), rawConfig, 0600); err != nil {
		t.Fatal(err)
	}
	container := "atlas-enrolled-pressure-" + os.Getenv("ATLAS_PRESSURE_RUN") + "-" + mode
	if len(container) > 180 || os.Getenv("ATLAS_PRESSURE_RUN") == "" {
		t.Fatal("explicit runner identity required")
	}
	binary := os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
	docker := func(args ...string) []byte {
		t.Helper()
		child, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		out, e := exec.CommandContext(child, "docker", args...).CombinedOutput()
		if e != nil {
			t.Fatalf("owned pressure Docker operation failed (%v): %s", e, out)
		}
		return out
	}
	mount := fmt.Sprintf("/pressure:rw,noexec,nosuid,nodev,size=32m,nr_inodes=512,mode=0700,uid=%d,gid=%d", os.Geteuid(), os.Getegid())
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if out, e := exec.CommandContext(cleanup, "docker", "rm", "-f", container).CombinedOutput(); e != nil {
			t.Errorf("owned pressure container cleanup failed: %v %s", e, out)
		}
	})
	docker("run", "-d", "--name", container, "--network=host", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid()), "--pids-limit=64", "--memory=128m", "--memory-swap=128m", "--tmpfs", mount, "--mount", "type=bind,src="+binary+",dst=/aether-sentinel,readonly", "--mount", "type=bind,src="+dir+",dst=/lab", "--entrypoint=python3", "python:3.11-slim", "-c", "import signal; signal.pause()")
	start := func() (*exec.Cmd, <-chan error, string) {
		t.Helper()
		log, e := os.CreateTemp(dir, "daemon-*.log")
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
				t.Error("pressure Docker exec not reaped")
			}
		})
		return cmd, done, log.Name()
	}
	command, done, logPath := start()
	view := func() pressureQueueView {
		t.Helper()
		raw := docker("exec", container, "python3", "-c", pressureQueueViewScript)
		var result pressureQueueView
		if json.Unmarshal(raw, &result) != nil {
			t.Fatal("invalid private queue digest evidence")
		}
		return result
	}
	minimum := 3
	sentinelExpiryWait(t, ctx, 12*time.Second, "actual native backlog did not reach declared bound", func() bool {
		current := view()
		return current.Samples >= minimum && len(current.Staging) == 0 && current.NextSequence == uint64(current.Samples+1)
	})
	before := view()
	if before.Samples >= maxEvents {
		t.Fatal("pressure case reached event capacity before kernel failure")
	}
	// Freeze only this test-owned writer at the settled checkpoint barrier, so
	// pressure is reached before its next admission preflight, not mid-write.
	docker("exec", container, "python3", "-c", pressureSignalScript, "19")
	before = view()
	if len(before.Staging) != 0 || before.NextSequence != uint64(before.Samples+1) {
		t.Fatal("writer freeze did not reach a settled publication boundary")
	}
	resourceRaw := docker("exec", container, "python3", "-c", pressureFillScript, mode)
	var pressure pressureQueueView
	if json.Unmarshal(resourceRaw, &pressure) != nil || mode == "bytes" && (pressure.FreeBlocks != 0 || pressure.FreeInodes == 0) || mode == "inodes" && (pressure.FreeInodes != 0 || pressure.FreeBlocks == 0) {
		t.Fatal("did not reach declared real kernel pressure", string(resourceRaw))
	}
	docker("exec", container, "python3", "-c", pressureSignalScript, "18")
	if mode == "bytes" {
		sentinelExpiryWait(t, ctx, 35*time.Second, "capacity was not reported through authenticated heartbeat", func() bool {
			var capacity bool
			e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				agent, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
				if e != nil {
					return e
				}
				raw := Marshal(agent["reported_queue"])
				var stats sentinel.QueueStats
				_ = json.Unmarshal(raw, &stats)
				capacity = stats.State == "capacity" && stats.Events == before.Samples && stats.Events < stats.MaxEvents
				capacity = capacity && stats.CapacityAccounting != nil && stats.CapacityAccounting.Validate() == nil && stats.CapacityAccounting.RejectedSamplesLowerBound != "0"
				return nil
			})
			return e == nil && capacity
		})
		if after := view(); !reflect.DeepEqual(before.Files, after.Files) {
			t.Fatal("byte capacity modified admitted ciphertext/checkpoint")
		}
		docker("exec", container, "python3", "-c", pressureSignalScript, "9")
		select {
		case e := <-done:
			if e == nil || command.ProcessState.ExitCode() != 137 {
				t.Fatal("byte-pressure native process was not SIGKILLed/reaped", e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("killed native pressure writer not reaped")
		}
	} else {
		select {
		case e := <-done:
			if e == nil || command.ProcessState.ExitCode() != 1 {
				t.Fatal("kernel inode write failure did not stop native process with exit1", e)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("kernel inode failure did not stop actual native writer")
		}
		log, _ := os.ReadFile(logPath)
		if !bytes.Contains(log, []byte("sentinel_queue_integrity")) {
			t.Fatal("inode failure was not explicit native integrity failure")
		}
	}
	stopped := view()
	if len(stopped.Staging) != 0 {
		t.Fatal("stopped writer retained unknown staging; no salvage is permitted", stopped.Staging)
	}
	if stopped.Samples < minimum || mode == "bytes" && !reflect.DeepEqual(before.Files, stopped.Files) {
		t.Fatal("pressure lost admitted native backlog")
	}
	if identitySHA != fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json")) {
		t.Fatal("pressure changed enrolled identity")
	}
	// Export a test-only copy for inspection. Locally matching synthetic ACKs walk
	// only the copy; live originals remain untouched until actual server receipts.
	copyDir := filepath.Join(dir, "inspection-queue")
	docker("exec", container, "python3", "-c", pressureCopyScript)
	qcfg := *local.Queue
	qcfg.Directory = copyDir
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	q, err := sentinel.OpenOutboxWithHistory(qcfg, issued.AgentID, identity.CertificateSHA256, identity.History())
	identity.Close()
	if err != nil {
		t.Fatal("copied original queue failed integrity checks", err)
	}
	producer := q.ProducerID()
	backlog := []*sentinel.PendingSample{}
	for {
		p, e := q.Next()
		if e != nil {
			t.Fatal(e)
		}
		if p == nil {
			break
		}
		backlog = append(backlog, p)
		if e = q.Acknowledge(p, sentinel.SampleReceipt{EventID: p.Request.EventID, SHA256: p.SHA256, State: "accepted", ReceiptID: ID(), ReceivedAt: time.Now().UTC()}); e != nil {
			t.Fatal(e)
		}
	}
	q.Close()
	if len(backlog) != stopped.Samples {
		t.Fatal("copied exact original count differs")
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var n int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1`, issued.AgentID).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return errors.New("503 outage falsely committed sample receipts")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	docker("exec", container, "python3", "-c", pressureReleaseScript)
	if after := view(); !reflect.DeepEqual(stopped.Files, after.Files) {
		t.Fatal("restoring headroom altered original queue")
	}
	allowed.Store(true)
	command, done, _ = start()
	sentinelExpiryWait(t, ctx, 25*time.Second, "actual restarted daemon did not replay all original receipts", func() bool {
		return store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			for _, p := range backlog {
				row, e := tx.sentinelGet(ctx, "sentinel_samples", p.Request.EventID)
				if e != nil {
					return e
				}
				if Str(row, "sha256") != p.SHA256 || Str(row, "producer_id") != producer || Str(row, "sequence") != p.Request.Sample.Sequence || Str(row, "observed_at") != Stamp(p.Request.Sample.ObservedAt) {
					return errors.New("replayed receipt changed original provenance")
				}
			}
			return nil
		}) == nil
	})
	sentinelExpiryWait(t, ctx, 8*time.Second, "confirmed backlog did not ACK or fresh collection stalled", func() bool {
		current := view()
		for name := range stopped.Files {
			if strings.HasSuffix(name, ".sample") {
				if _, exists := current.Files[name]; exists {
					return false
				}
			}
		}
		var fresh int
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1 AND (data->>'sequence')::numeric>$2::numeric`, issued.AgentID, strconv.Itoa(len(backlog))).Scan(&fresh)
		})
		return e == nil && fresh > 0
	})
	var reportedAccounting *sentinel.CapacityAccounting
	sentinelExpiryWait(t, ctx, 12*time.Second, "restart did not report durable refusal lower bounds and uncertainty", func() bool {
		var stats sentinel.QueueStats
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			agent, err := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
			if err != nil {
				return err
			}
			return json.Unmarshal(Marshal(agent["reported_queue"]), &stats)
		})
		if err != nil || stats.CapacityAccounting == nil || stats.CapacityAccounting.Validate() != nil || !stats.CapacityAccounting.Uncertain || stats.CapacityAccounting.UncleanRestarts != "1" || mode == "bytes" && stats.CapacityAccounting.RejectedSamplesLowerBound == "0" || mode == "inodes" && stats.CapacityAccounting.RejectedSamplesLowerBound != "0" {
			return false
		}
		reportedAccounting = stats.CapacityAccounting
		return true
	})
	docker("exec", container, "python3", "-c", pressureSignalScript, "15")
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("restarted pressure daemon did not stop gracefully", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("restarted pressure writer not reaped")
	}
	var recoveredAccounting *sentinel.CapacityAccounting
	if mode == "bytes" {
		// The closed, test-owned tmpfs spool is the only fault target. Recover
		// one invalid slot through another real native process and SQL contact.
		beforeRecovery := view()
		docker("exec", container, "python3", "-c", `
import os,struct
assert any(' /pressure ' in x and ' - tmpfs tmpfs ' in x and 'size=32768k' in x and 'nr_inodes=512' in x for x in open('/proc/self/mountinfo'))
fd=os.open('/pressure/samples/instance.lock',os.O_RDWR|os.O_NOFOLLOW)
raw=os.pread(fd,4096,0)
assert len(raw)==4096 and raw[:8]==b'ASLOSS01' and raw[2048:2056]==b'ASLOSS01'
at=2048 if struct.unpack('>Q',raw[2056:2064])[0]>struct.unpack('>Q',raw[8:16])[0] else 0
assert os.pwrite(fd,bytes([raw[at]^1]),at)==1
os.fsync(fd)
os.close(fd)
`)
		if !reflect.DeepEqual(beforeRecovery.Files, view().Files) {
			t.Fatal("slot corruption changed queue originals/checkpoint")
		}
		var receiptsBefore int
		if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1`, issued.AgentID).Scan(&receiptsBefore)
		}); err != nil {
			t.Fatal(err)
		}
		command, done, _ = start()
		sentinelExpiryWait(t, ctx, 12*time.Second, "native slot recovery could not resume authenticated SQL contact", func() bool {
			var stats sentinel.QueueStats
			err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				agent, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
				if e != nil {
					return e
				}
				return json.Unmarshal(Marshal(agent["reported_queue"]), &stats)
			})
			a := stats.CapacityAccounting
			if err != nil || a == nil || a.Validate() != nil || a.Since.Equal(reportedAccounting.Since) || !a.Uncertain || a.RejectedSamplesLowerBound != reportedAccounting.RejectedSamplesLowerBound || a.RejectedValuesLowerBound != reportedAccounting.RejectedValuesLowerBound || a.LastRejectionAt == nil {
				return false
			}
			recoveredAccounting = a
			return true
		})
		sentinelExpiryWait(t, ctx, 8*time.Second, "slot recovery resumed contact but not sample delivery", func() bool {
			var n int
			return store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1`, issued.AgentID).Scan(&n)
			}) == nil && n > receiptsBefore
		})
		docker("exec", container, "python3", "-c", pressureSignalScript, "15")
		select {
		case e := <-done:
			if e != nil {
				t.Fatal("slot-recovered daemon did not stop gracefully", e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("slot-recovered daemon not reaped")
		}
	}
	if identitySHA != fileSHA256ForSentinel(t, filepath.Join(cp.IdentityDirectory, "identity.json")) {
		t.Fatal("restart changed enrolled identity")
	}
	trace.mu.Lock()
	if trace.conflict || !trace.allMTLS || trace.dropID == "" || trace.attempts[trace.dropID] < 2 {
		trace.mu.Unlock()
		t.Fatal("exact retry/mTLS/lost committed reply not verified")
	}
	dropID, dropReceipt, attempts := trace.dropID, trace.dropReply, trace.attempts[trace.dropID]
	outageAttempts, outageBytes := trace.outageAttempts, trace.outageBytes
	outageDuration := trace.successAt.Sub(trace.firstAt)
	trace.mu.Unlock()
	if outageAttempts < 2 || outageAttempts > 8 {
		t.Fatal("small offline backlog ignored the bounded retry budget", outageAttempts)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_samples", dropID)
		if e != nil {
			return e
		}
		if Str(row, "receipt_id") != dropReceipt.ReceiptID || Str(row, "received_at") != Stamp(dropReceipt.ReceivedAt) {
			return errors.New("lost-reply retry advanced durable receipt identity/time")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range backlog {
		original, e := server.Sentinel.Journal.Get(ctx, CoreWorkspace, issued.AgentID, p.Request.EventID, p.SHA256)
		if e != nil || !bytes.Equal(original, p.Canonical) {
			t.Fatal("central exact original differs after native pressure replay", e)
		}
	}
	vm := sentinelRenewalVictoriaMetrics(t, ctx)
	server.Telemetry = vm
	for i := 0; i < len(backlog)+4; i++ {
		n, e := server.ProcessSentinelSamples(ctx, CoreWorkspace, 16)
		if e != nil {
			t.Fatal("real native metric projection failed", e)
		}
		if n == 0 {
			break
		}
	}
	measurement := sentinel.Measurement{}
	for _, m := range backlog[0].Request.Sample.Measurements {
		if m.Name == "memory.total" {
			measurement = m
			break
		}
	}
	if measurement.Name == "" {
		t.Fatal("actual system memory metric missing")
	}
	pressureActualVMQuery(t, ctx, vm, issued.AgentID, producer, backlog[0].Request.Sample.ObservedAt, measurement)
	identities := map[string]string{}
	for _, p := range backlog {
		identities[p.Request.EventID] = p.SHA256
	}
	t.Log("SENTINEL_PRESSURE_EVIDENCE " + string(Marshal(Object{"mode": mode, "schema_version": dbschema.Current, "actual_native_process": true, "actual_kernel_enospc": true, "queue_samples_preserved": len(backlog), "original_sha256": identities, "queue_file_sha256": stopped.Files, "outage_request_count": outageAttempts, "outage_wire_bytes": outageBytes, "outage_duration_ms": outageDuration.Milliseconds(), "producer_id": producer, "identity_sha256": identitySHA, "kernel_free_blocks": pressure.FreeBlocks, "kernel_free_inodes": pressure.FreeInodes, "native_failure_exit": map[string]int{"bytes": 137, "inodes": 1}[mode], "writer_reaped": true, "restart_graceful_exit": 0, "capacity_heartbeat_verified": mode == "bytes", "lost_reply_event_id": dropID, "lost_reply_attempts": attempts, "exact_server_receipts_and_originals": true, "actual_vm_query_visible": true, "fresh_collection_continued": true, "durable_rejection_ledger": true, "capacity_accounting": reportedAccounting, "slot_recovery_contact_and_delivery_verified": recoveredAccounting != nil, "slot_recovery_accounting": recoveredAccounting, "exact_loss_count": false, "production_ready": false})))
}

type pressureQueueView struct {
	Staging      []string          `json:"staging"`
	NextSequence uint64            `json:"next_sequence"`
	Files        map[string]string `json:"files"`
	Samples      int               `json:"samples"`
	FreeBlocks   uint64            `json:"free_blocks"`
	FreeInodes   uint64            `json:"free_inodes"`
}

const pressurePythonGuard = `import os,json,hashlib,sys,errno,signal
p='/pressure'
s=os.statvfs(p)
assert os.geteuid()!=0 and s.f_blocks*s.f_frsize==32*1024*1024 and s.f_files==512
assert any(' /pressure ' in x and ' - tmpfs tmpfs ' in x and 'size=32768k' in x and 'nr_inodes=512' in x for x in open('/proc/self/mountinfo'))
`
const pressureQueueViewScript = pressurePythonGuard + `
d=p+'/samples'; files={}; staging=[]; next_sequence=0
if os.path.isdir(d):
 for n in sorted(os.listdir(d)):
  if n=='instance.lock': continue
  if n.startswith('.state-'): staging.append(n); continue
  assert not os.path.islink(d+'/'+n)
  with open(d+'/'+n,'rb') as f: files[n]=hashlib.sha256(f.read()).hexdigest()
 if 'state.json' in files:
  with open(d+'/state.json') as f: next_sequence=json.load(f)['next_sequence']
print(json.dumps(dict(files=files,staging=staging,next_sequence=next_sequence,samples=sum(n.endswith('.sample') for n in files),free_blocks=s.f_bavail,free_inodes=s.f_favail)))
`
const pressureFillScript = pressurePythonGuard + `
mode=sys.argv[1]
assert mode in ('bytes','inodes')
try:
 if mode=='bytes':
  with open(p+'/lab-pressure-bytes','xb',buffering=0) as f:
   while True: f.write(bytes(4096))
 else:
  for i in range(1024):
   with open(p+'/lab-pressure-inode-%04d'%i,'xb'): pass
  raise AssertionError('inode exhaustion not reached')
except OSError as e: assert e.errno==errno.ENOSPC
s=os.statvfs(p)
print(json.dumps(dict(free_blocks=s.f_bavail,free_inodes=s.f_favail)))
`
const pressureReleaseScript = pressurePythonGuard + `
for n in os.listdir(p):
 if n=='lab-pressure-bytes' or n.startswith('lab-pressure-inode-'): os.unlink(p+'/'+n)
`
const pressureCopyScript = pressurePythonGuard + `
import shutil
# Docker's archive API omits tmpfs mounts. Copy only this stopped lab queue
# through its test-owned bind directory; never expose raw key/ciphertext output.
shutil.copytree(p+'/samples','/lab/inspection-queue')
`
const pressureSignalScript = pressurePythonGuard + `
targets=[]
for n in os.listdir('/proc'):
 if not n.isdigit(): continue
 try:
  with open('/proc/'+n+'/cmdline','rb') as f: cmd=f.read().split(b'\0')
  if cmd[:2]==[b'/aether-sentinel',b'run']: targets.append(int(n))
 except (FileNotFoundError,ProcessLookupError,PermissionError): pass
assert len(targets)==1
assert sys.argv[1] in ('9','15','18','19')
os.kill(targets[0],int(sys.argv[1]))
`

func pressureActualVMQuery(t *testing.T, ctx context.Context, vm *VictoriaMetrics, agent, producer string, at time.Time, m sentinel.Measurement) {
	t.Helper()
	at = at.Add(time.Second)
	query := fmt.Sprintf(`last_over_time(sentinel_memory_total{tenant=%q,agent_id=%q,producer_id=%q,sentinel_unit=%q,sentinel_kind=%q}[1m])`, CoreWorkspace, agent, producer, m.Unit, m.Kind)
	u := vm.URL + "/api/v1/query?" + url.Values{"query": {query}, "time": {fmt.Sprintf("%d.%03d", at.Unix(), at.Nanosecond()/int(time.Millisecond))}, "nocache": {"1"}}.Encode()
	expected, err := strconv.ParseFloat(m.Value, 64)
	if err != nil {
		t.Fatal(err)
	}
	sentinelExpiryWait(t, ctx, 45*time.Second, "actual historical pressure metric query was not visible", func() bool {
		r, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		r.SetBasicAuth("noc", vm.Password)
		response, e := vm.Client.Do(r)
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
		raw, e := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if e != nil || response.StatusCode != 200 || json.Unmarshal(raw, &result) != nil || result.Status != "success" || len(result.Data.Result) != 1 || len(result.Data.Result[0].Value) != 2 {
			return false
		}
		row := result.Data.Result[0]
		var value string
		if json.Unmarshal(row.Value[1], &value) != nil {
			return false
		}
		actual, e := strconv.ParseFloat(value, 64)
		return e == nil && !math.IsNaN(actual) && actual == expected && row.Metric["tenant"] == CoreWorkspace && row.Metric["agent_id"] == agent && row.Metric["producer_id"] == producer && row.Metric["sentinel_unit"] == m.Unit && row.Metric["sentinel_kind"] == m.Kind
	})
}
