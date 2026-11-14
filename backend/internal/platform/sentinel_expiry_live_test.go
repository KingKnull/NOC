package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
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
	"noc.local/platform/internal/sentinel"
)

type sentinelExpiryLab struct {
	server        *Server
	store         *Store
	cfg           sentinel.Config
	configPath    string
	binary        string
	old           sentinel.Identity
	request       sentinel.SampleRequest
	canonical     []byte
	ciphertexts   map[string]string
	operator      *http.Client
	requester     monitoringLoopActor
	origin        string
	blockActivate atomic.Bool
	lostIssuance  bool
	issueDrops    atomic.Int32
	sampleAllowed atomic.Bool
	handlerCalls  atomic.Int64
}

// Initial issuance is backdated using the existing test clock, solely to get
// a genuinely near-expiry signed leaf without a production lifetime override.
// SQL, TLS, scheduling and all subsequent requests use real wall time.
func sentinelExpiryFixture(t *testing.T, ctx context.Context, lostIssuance bool) *sentinelExpiryLab {
	t.Helper()
	if os.Getenv("NOC_TEST_SENTINEL_EXPIRY") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL/native binary/VictoriaMetrics expiry lab required")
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
	now := time.Now().UTC()
	trust := sentinelTrustValidity(t, now.Add(-31*24*time.Hour), now.Add(365*24*time.Hour))
	server.Sentinel = trust.runtime
	x := &sentinelExpiryLab{server: server, store: store, binary: os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY"), lostIssuance: lostIssuance}
	if !filepath.IsAbs(x.binary) {
		t.Fatal("explicit native child binary required")
	}
	x.blockActivate.Store(true)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x.handlerCalls.Add(1)
		if strings.HasSuffix(r.URL.Path, "/certificates/activate") && x.blockActivate.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/samples") && !x.sampleAllowed.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if lostIssuance && strings.HasSuffix(r.URL.Path, "/certificates/renew") {
			out := httptest.NewRecorder()
			server.ServeHTTP(out, r)
			if out.Code == http.StatusOK {
				x.issueDrops.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("{"))
				return
			}
			for k, v := range out.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(out.Code)
			_, _ = w.Write(out.Body.Bytes())
			return
		}
		server.ServeHTTP(w, r)
	})
	host := httptest.NewUnstartedServer(handler)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(100), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, leaf, trust.cert, pub, trust.key)
	if err != nil {
		t.Fatal(err)
	}
	host.TLS = trust.runtime.TLSConfig()
	host.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
	host.EnableHTTP2 = true
	host.StartTLS()
	t.Cleanup(host.Close)
	server.Config.PublicURL, x.origin = host.URL, host.URL
	x.operator = host.Client()
	x.operator.Timeout = 5 * time.Second
	x.requester = monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, key string, status int) Object {
		return monitoringLoopCall(t, ctx, x.operator, host.URL, actor, method, path, body, 0, key, status)
	}
	source := call(x.requester, "POST", base+"/connectors", Object{"name": "Explicit expiry lab", "kind": "telegraf", "site": "Expiry lab"}, "", 201)
	asset := call(x.requester, "POST", base+"/assets", Object{"name": "Expiry host", "source_id": "lab:expiry:host", "connector_id": source["id"], "site": "Expiry lab", "type": "server"}, "", 201)
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 60s}\n"
	proposal := call(x.requester, "POST", base+"/sentinel/enrollments", Object{"site": asset["site"], "asset_id": asset["id"], "hostname": "expiry-lab-host", "configuration_yaml": managed}, "expiry-enrollment", 201)
	approved := call(reviewer, "POST", base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "enroll.token")
	if err = os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	var issuanceOffset atomic.Int64
	store.Clock = func() time.Time { return time.Now().Add(time.Duration(issuanceOffset.Load())) }
	issuanceOffset.Store(int64(-30*24*time.Hour + time.Minute + 15*time.Second))
	_, err = sentinel.Enroll(ctx, cp, tokenPath, "expiry-lab-host")
	issuanceOffset.Store(0)
	if err != nil {
		t.Fatal("controlled near-expiry enrollment failed", err)
	}
	i, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	x.old = *i
	i.Close()
	remaining := time.Until(x.old.Certificate.Leaf.NotAfter)
	if remaining < 10*time.Second || remaining > 16*time.Second || !x.old.RenewalDue(time.Now().UTC()) {
		t.Fatal("fixture leaf does not genuinely expire soon or is not renewal-due", remaining)
	}
	x.cfg, _, err = sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	x.cfg.ControlPlane = &cp
	x.cfg.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "metrics"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	q, err := sentinel.OpenOutbox(*x.cfg.Queue, x.old.Enrollment.AgentID, x.old.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	sample := sentinelLocalSample()
	sample.ObservedAt = time.Now().UTC().Add(-50 * time.Second)
	_, sample.ConfigSHA256, err = sentinel.ParseManagedConfig([]byte(managed))
	if err == nil {
		x.request, err = q.Enqueue(ctx, sample)
	}
	q.Close()
	if err != nil {
		t.Fatal(err)
	}
	x.canonical, err = sentinel.CanonicalSampleBytes(x.request)
	if err != nil {
		t.Fatal(err)
	}
	x.ciphertexts = sentinelQueueFiles(t, x.cfg.Queue.Directory, "*.sample")
	raw, err := yaml.Marshal(x.cfg)
	if err != nil {
		t.Fatal(err)
	}
	x.configPath = filepath.Join(dir, "agent.yaml")
	if err = os.WriteFile(x.configPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return x
}

func sentinelExpiryWait(t *testing.T, ctx context.Context, timeout time.Duration, message string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal(message)
		}
		select {
		case <-ctx.Done():
			t.Fatal(message, ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (x *sentinelExpiryLab) start(t *testing.T, ctx context.Context) (*exec.Cmd, <-chan error, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "daemon.log")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, x.binary, "run", "--config", x.configPath)
	command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
	command.Stdout, command.Stderr = out, out
	if err = command.Start(); err != nil {
		out.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait(); out.Close(); close(done) }()
	t.Cleanup(func() {
		_ = command.Process.Kill()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("expiry native process was not reaped")
		}
	})
	return command, done, path
}

func sentinelExpiryStop(t *testing.T, command *exec.Cmd, done <-chan error) {
	t.Helper()
	if err := command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("expiry daemon graceful shutdown failed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expiry daemon shutdown deadline")
	}
}

func (x *sentinelExpiryLab) rawClient(t *testing.T, identity *sentinel.Identity) *http.Client {
	t.Helper()
	raw, err := os.ReadFile(x.cfg.ControlPlane.ServerCAFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(raw) {
		t.Fatal("expiry root trust absent")
	}
	transport := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{identity.Certificate}}, IdleConnTimeout: time.Minute}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, Timeout: 3 * time.Second}
}

func (x *sentinelExpiryLab) rawConfiguration(ctx context.Context, client *http.Client) (int, string, httptrace.GotConnInfo, error) {
	return x.rawRequest(ctx, client, "GET", "/configuration", nil)
}

func (x *sentinelExpiryLab) rawRequest(ctx context.Context, client *http.Client, method, suffix string, body []byte) (int, string, httptrace.GotConnInfo, error) {
	var connection httptrace.GotConnInfo
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { connection = info }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, x.origin+"/api/v1/sentinel/"+CoreWorkspace+"/agents/"+x.old.Enrollment.AgentID+suffix, bytes.NewReader(body))
	if err != nil {
		return 0, "", connection, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return 0, "", connection, err
	}
	_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	response.Body.Close()
	return response.StatusCode, response.Proto, connection, readErr
}

func TestSentinelExpiryPostgresAutomaticPendingRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	x := sentinelExpiryFixture(t, ctx, false)
	warm := x.rawClient(t, &x.old)
	status, proto, first, err := x.rawConfiguration(ctx, warm)
	if err != nil || status != 200 || proto != "HTTP/2.0" {
		t.Fatal("near-expiry certificate never authenticated over HTTP2", status, proto, err)
	}
	command, done, logPath := x.start(t, ctx)
	pendingPath := filepath.Join(x.cfg.ControlPlane.IdentityDirectory, "renewal.json")
	sentinelExpiryWait(t, ctx, 5*time.Second, "automatic pending issuance/outage not reached", func() bool {
		raw, _ := os.ReadFile(pendingPath)
		var pending struct {
			Issuance *sentinel.RenewalResponse `json:"issuance"`
		}
		_ = json.Unmarshal(raw, &pending)
		log, _ := os.ReadFile(logPath)
		return pending.Issuance != nil && bytes.Contains(log, []byte(`"state":"renewal_pending"`))
	})
	sentinelExpiryWait(t, ctx, 20*time.Second, "real certificate did not expire", func() bool { return time.Now().After(x.old.Certificate.Leaf.NotAfter.Add(100 * time.Millisecond)) })
	if err = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(ctx, "sentinel_agents", x.old.Enrollment.AgentID)
		if err == nil && Str(agent, "certificate_generation") != "1" {
			return errors.New("old certificate was retired before expiry assertion")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	status, proto, expired, err := x.rawConfiguration(ctx, warm)
	if err != nil || status != 401 || proto != "HTTP/2.0" || !expired.Reused || expired.Conn != first.Conn {
		t.Fatal("expired certificate not denied on its original HTTP2 connection", status, proto, expired.Reused, err)
	}
	x.sampleAllowed.Store(true)
	status, proto, expired, err = x.rawRequest(ctx, warm, "POST", "/samples", x.canonical)
	if err != nil || status != 401 || proto != "HTTP/2.0" || !expired.Reused || expired.Conn != first.Conn {
		t.Fatal("expired certificate ingested telemetry on its retained HTTP2 connection", status, proto, err)
	}
	before := x.handlerCalls.Load()
	status, _, _, err = x.rawConfiguration(ctx, x.rawClient(t, &x.old))
	if err == nil || status != 0 || x.handlerCalls.Load() != before {
		t.Fatal("fresh expired-key handshake reached application authority", status, err)
	}
	for path, hash := range x.ciphertexts {
		if fileSHA256ForSentinel(t, path) != hash {
			t.Fatal("activation outage altered historical ciphertext")
		}
	}
	releaseAt := time.Now().UTC()
	x.blockActivate.Store(false)
	sentinelExpiryWait(t, ctx, 40*time.Second, "automatic pending activation/replay did not recover after expiry", func() bool {
		ok := false
		_ = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, err := tx.sentinelGet(ctx, "sentinel_samples", x.request.EventID)
			if err == nil {
				ok = Str(row, "state") == "accepted"
			}
			return nil
		})
		log, _ := os.ReadFile(logPath)
		return ok && bytes.Contains(log, []byte(`"state":"connected"`))
	})
	sentinelExpiryStop(t, command, done)
	if err = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		history, err := tx.sentinelCertificates(ctx, Object{"id": x.old.Enrollment.AgentID})
		if err != nil || len(history) != 2 {
			return errors.New("automatic activation history missing")
		}
		activatedAt, err := time.Parse(time.RFC3339Nano, Str(history[1], "activated_at"))
		if err != nil || !activatedAt.After(x.old.Certificate.Leaf.NotAfter) {
			return errors.New("activation was not committed after genuine prior expiry")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	i, err := sentinel.LoadIdentity(*x.cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	newFingerprint := i.CertificateSHA256
	current := x.rawClient(t, i)
	i.Close()
	evidence := Object{"actual_native_process": true, "real_prior_expiry": x.old.Certificate.Leaf.NotAfter.UTC(), "activation_outage_released_at": releaseAt, "expired_http2_connection_denied": true, "expired_http2_telemetry_denied": true, "fresh_expired_handshake_denied": true, "automatic_pending_activation_after_expiry": true, "sql_activation_after_prior_expiry": true, "graceful_daemon_exit": 0, "production_ready": false, "schema_version": dbschema.Current}
	finishSentinelRenewalLive(t, ctx, x.server, x.store, x.cfg, x.request, x.canonical, newFingerprint, evidence)
	status, proto, authorized, err := x.rawConfiguration(ctx, current)
	if err != nil || status != 200 || proto != "HTTP/2.0" {
		t.Fatal("new current HTTP2 authority unavailable", status, proto, err)
	}
	monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+x.old.Enrollment.AgentID+"/revoke", Object{"reason": "Explicit expiry pilot revocation"}, 0, "", 200)
	status, proto, revoked, err := x.rawConfiguration(ctx, current)
	if err != nil || status != 401 || proto != "HTTP/2.0" || !revoked.Reused || revoked.Conn != authorized.Conn {
		t.Fatal("revoked current certificate retained HTTP2 authority", status, proto, err)
	}
	status, proto, revoked, err = x.rawRequest(ctx, current, "POST", "/samples", x.canonical)
	if err != nil || status != 401 || proto != "HTTP/2.0" || !revoked.Reused || revoked.Conn != authorized.Conn {
		t.Fatal("revoked current certificate replayed telemetry on retained HTTP2", status, proto, err)
	}
	evidence["revoked_current_http2_connection_denied"] = true
	evidence["revoked_current_http2_telemetry_denied"] = true
	t.Log("SENTINEL_EXPIRY_EVIDENCE " + string(Marshal(evidence)))
}

func TestSentinelExpiryPostgresLostIssuanceRetainsBacklog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	x := sentinelExpiryFixture(t, ctx, true)
	command, done, logPath := x.start(t, ctx)
	pendingPath := filepath.Join(x.cfg.ControlPlane.IdentityDirectory, "renewal.json")
	sentinelExpiryWait(t, ctx, 5*time.Second, "lost automatic issuance was not retained as unconfirmed", func() bool {
		log, _ := os.ReadFile(logPath)
		return x.issueDrops.Load() == 1 && bytes.Contains(log, []byte(`"state":"renewal_pending"`))
	})
	sentinelExpiryWait(t, ctx, 20*time.Second, "lost-issuance prior leaf did not expire", func() bool { return !x.old.Current() })
	sentinelExpiryStop(t, command, done)
	pendingBefore, err := os.ReadFile(pendingPath)
	if err != nil {
		t.Fatal(err)
	}
	var pending struct {
		Issuance *sentinel.RenewalResponse `json:"issuance"`
	}
	if json.Unmarshal(pendingBefore, &pending) != nil || pending.Issuance != nil {
		t.Fatal("lost issuance was falsely recorded as locally confirmed")
	}
	before := x.handlerCalls.Load()
	restart := exec.CommandContext(ctx, x.binary, "run", "--config", x.configPath)
	restart.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
	raw, err := restart.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !bytes.Contains(raw, []byte("sentinel_enrolled_runtime_failed")) || x.handlerCalls.Load() != before {
		t.Fatal("expired unreceived issuance restarted or attempted network authority", err)
	}
	pendingAfter, err := os.ReadFile(pendingPath)
	if err != nil || !bytes.Equal(pendingBefore, pendingAfter) {
		t.Fatal("failed expiry restart altered pending intent", err)
	}
	for path, hash := range x.ciphertexts {
		if fileSHA256ForSentinel(t, path) != hash {
			t.Fatal("failed expiry restart erased or changed backlog")
		}
	}
	if err = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		history, err := tx.sentinelCertificates(ctx, Object{"id": x.old.Enrollment.AgentID})
		if err == nil && (len(history) != 2 || Str(history[0], "state") != "active" || Str(history[1], "state") != "pending") {
			return errors.New("unreceived issuance changed server generation")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Log("SENTINEL_EXPIRY_EVIDENCE " + string(Marshal(Object{"actual_native_process": true, "real_prior_expiry": x.old.Certificate.Leaf.NotAfter.UTC(), "lost_issuance_replies": 1, "no_confirmed_pending_issuance": true, "restart_exit_code": 1, "restart_network_requests": 0, "pending_intent_preserved": true, "metric_ciphertexts_preserved": len(x.ciphertexts), "approved_recovery_required": true, "schema_version": dbschema.Current, "production_ready": false})))
}
