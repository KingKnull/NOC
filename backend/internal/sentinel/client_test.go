package sentinel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type tlsFixture struct {
	t                *testing.T
	server           *httptest.Server
	ca               *x509.Certificate
	key              ed25519.PrivateKey
	caPEM            string
	config           ControlPlaneConfig
	tokenFile, token string
	mu               sync.Mutex
	mode             string
	csr              string
	issued           EnrollmentResponse
	samples          [][]byte
	managed          string
	managedHash      string
}

func testCA(t *testing.T) (*x509.Certificate, ed25519.PrivateKey, string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Explicit localhost TLS test CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(48 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return ca, key, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
func newTLSFixture(t *testing.T) *tlsFixture {
	return newTLSFixtureWithHandler(t, nil)
}

func newTLSFixtureWithHandler(t *testing.T, handler func(*tlsFixture) http.Handler) *tlsFixture {
	t.Helper()
	ca, key, caPEM := testCA(t)
	f := &tlsFixture{t: t, ca: ca, key: key, caPEM: caPEM, token: strings.Repeat("enrollment-test-", 4), managed: minimalConfig}
	_, f.managedHash, _ = ParseConfig([]byte(f.managed))
	pub, serverKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	var h http.Handler = http.HandlerFunc(f.handle)
	if handler != nil {
		h = handler(f)
	}
	server := httptest.NewUnstartedServer(h)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: serverKey}}, ClientCAs: pool, ClientAuth: tls.VerifyClientCertIfGiven}
	server.StartTLS()
	f.server = server
	t.Cleanup(server.Close)
	dir := t.TempDir()
	caPath := filepath.Join(dir, "server-ca.pem")
	if err = os.WriteFile(caPath, []byte(caPEM), 0600); err != nil {
		t.Fatal(err)
	}
	f.tokenFile = filepath.Join(dir, "token")
	if err = os.WriteFile(f.tokenFile, []byte(f.token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f.config = ControlPlaneConfig{Origin: server.URL, AllowedHosts: []string{"127.0.0.1"}, WorkspaceID: testWorkspace, ServerCAFile: caPath, IdentityDirectory: filepath.Join(dir, "identity"), RequestTimeout: Duration(3 * time.Second), MaxBytesPerSecond: 64 << 20}
	return f
}
func (f *tlsFixture) setMode(mode string) { f.mu.Lock(); defer f.mu.Unlock(); f.mode = mode }
func (f *tlsFixture) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if strings.HasSuffix(r.URL.Path, "/enroll") {
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			http.Error(w, "test token mismatch", 401)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		if err != nil {
			http.Error(w, "test read", 400)
			return
		}
		var request EnrollmentRequest
		if DecodeStrictJSON(raw, &request, 16<<10) != nil {
			http.Error(w, "test request", 400)
			return
		}
		if f.csr != "" && f.csr != request.CSRPEM {
			f.t.Error("ambiguous enrollment changed CSR")
			http.Error(w, "CSR conflict", 409)
			return
		}
		if f.csr == "" {
			f.csr = request.CSRPEM
			block, _ := pem.Decode([]byte(request.CSRPEM))
			if block == nil {
				http.Error(w, "test CSR PEM", 400)
				return
			}
			csr, err := x509.ParseCertificateRequest(block.Bytes)
			if err != nil || csr.CheckSignature() != nil {
				http.Error(w, "test CSR", 400)
				return
			}
			a, _ := url.Parse(AgentURI(testAgent))
			ws, _ := url.Parse(WorkspaceURI(testWorkspace))
			now := time.Now().UTC().Truncate(time.Second)
			template := &x509.Certificate{SerialNumber: big.NewInt(3), Subject: csr.Subject, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), URIs: []*url.URL{a, ws}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
			der, err := x509.CreateCertificate(rand.Reader, template, f.ca, csr.PublicKey, f.key)
			if err != nil {
				f.t.Error(err)
				http.Error(w, "test signing", 500)
				return
			}
			f.issued = EnrollmentResponse{AgentID: testAgent, WorkspaceID: testWorkspace, SiteID: "fixture-site", AssetID: testAsset, SourceID: testSource, CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), IssuingCAPEM: f.caPEM, ExpiresAt: template.NotAfter, ConfigRevision: "1", ConfigSHA256: f.managedHash}
		}
		if f.mode == "enrollment-ambiguous" {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(f.issued)
		return
	}
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "client TLS required", 401)
		return
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("X-Client-Cert") != "" || r.Header.Get("X-Agent-ID") != "" {
		f.t.Error("untrusted header identity used")
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/samples"):
		raw, _ := io.ReadAll(io.LimitReader(r.Body, MaxSampleBytes+1))
		f.samples = append(f.samples, append([]byte(nil), raw...))
		var request SampleRequest
		if DecodeStrictJSON(raw, &request, MaxSampleBytes) != nil || ValidateSampleRequest(request) != nil {
			http.Error(w, "test sample", 400)
			return
		}
		receipt := SampleReceipt{EventID: request.EventID, SHA256: PayloadSHA256(raw), State: "accepted", ReceiptID: testAsset, ReceivedAt: time.Now().UTC()}
		switch f.mode {
		case "empty":
			return
		case "partial":
			io.WriteString(w, `{"state":"accepted"`)
			return
		case "duplicate":
			io.WriteString(w, `{"state":"accepted","state":"accepted"}`)
			return
		case "wrong-hash":
			receipt.SHA256 = strings.Repeat("0", 64)
		case "queued":
			receipt.State = "queued"
		case "server-error":
			w.WriteHeader(500)
			return
		case "redirect":
			w.Header().Set("Location", "https://127.0.0.1:1/unapproved")
			w.WriteHeader(307)
			return
		}
		json.NewEncoder(w).Encode(receipt)
	case strings.HasSuffix(r.URL.Path, "/heartbeat"):
		json.NewEncoder(w).Encode(HeartbeatResponse{AgentID: testAgent, State: "active", ReceivedAt: time.Now().UTC(), DesiredConfigRevision: "1", DesiredConfigSHA256: f.managedHash})
	case strings.HasSuffix(r.URL.Path, "/configuration/ack"):
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		var ack ConfigurationAck
		if DecodeStrictJSON(raw, &ack, 16<<10) != nil {
			http.Error(w, "bad ack", 400)
			return
		}
		json.NewEncoder(w).Encode(ack)
	case strings.HasSuffix(r.URL.Path, "/configuration"):
		response := ConfigurationResponse{AgentID: testAgent, Revision: "1", SHA256: f.managedHash, ConfigurationYAML: f.managed}
		if r.URL.Query().Get("format") == "approved-v1" && f.mode != "unsigned-configuration" {
			var err error
			response, err = SignApprovedConfiguration(response, f.issued, f.ca, f.key, time.Now())
			if err != nil {
				http.Error(w, "fixture refuses invalid managed configuration", 422)
				return
			}
		}
		json.NewEncoder(w).Encode(response)
	default:
		http.NotFound(w, r)
	}
}
func (f *tlsFixture) enrolledClient(t *testing.T) (*Client, *Identity) {
	t.Helper()
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
		t.Fatal(err)
	}
	i, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i.Close() })
	c, err := NewClient(f.config, i)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, i
}

func TestEnrollmentMTLSAmbiguousRetryAndReceipt(t *testing.T) {
	f := newTLSFixture(t)
	f.setMode("enrollment-ambiguous")
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
		t.Fatal("ambiguous issuance claimed enrolled")
	}
	pending := filepath.Join(f.config.IdentityDirectory, "pending.json")
	info, err := os.Stat(pending)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("pending key not private/preserved %v", err)
	}
	f.setMode("")
	c, i := f.enrolledClient(t)
	if i.CertificateSHA256 != PayloadSHA256(i.Certificate.Certificate[0]) {
		t.Fatal("fingerprint mismatch")
	}
	if _, err = os.Stat(pending); !os.IsNotExist(err) {
		t.Fatal("pending enrollment not finalized")
	}
	if _, err = LoadIdentity(f.config); err != ErrInstanceActive {
		t.Fatalf("identity instance lock %v", err)
	}
	q, err := OpenOutbox(queueTestConfig(t), i.Enrollment.AgentID, i.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err = q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	p, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"empty", "partial", "duplicate", "wrong-hash", "queued", "server-error", "redirect"} {
		f.setMode(mode)
		if _, err = c.Send(context.Background(), p); err == nil {
			t.Fatalf("%s receipt trusted", mode)
		}
		if q.Stats().Events != 1 {
			t.Fatal("original lost")
		}
	}
	f.setMode("")
	receipt, err := c.Send(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Acknowledge(p, receipt); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, raw := range f.samples {
		if string(raw) != string(p.Canonical) {
			t.Fatal("retry payload changed")
		}
	}
}
func TestClientPinnedCAAndDestinationAndManagedSecurity(t *testing.T) {
	f := newTLSFixture(t)
	c, i := f.enrolledClient(t)
	response, cfg, err := c.Configuration(context.Background())
	if err != nil || !cfg.System.Enabled {
		t.Fatalf("configuration %+v %v", response, err)
	}
	if err = c.AcknowledgeConfiguration(context.Background(), ConfigurationAck{Revision: response.Revision, SHA256: response.SHA256, State: "applied"}); err != nil {
		t.Fatal(err)
	}
	bad := f.config
	bad.AllowedHosts = []string{"elsewhere.invalid"}
	if _, err = NewClient(bad, i); err == nil {
		t.Fatal("unapproved destination accepted")
	}
	_, _, otherCA := testCA(t)
	if err = os.WriteFile(f.config.ServerCAFile, []byte(otherCA), 0600); err != nil {
		t.Fatal(err)
	}
	wrong, err := NewClient(f.config, i)
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	if _, _, err = wrong.Configuration(context.Background()); err == nil {
		t.Fatal("untrusted server chain accepted")
	}
	f.mu.Lock()
	f.managed = minimalConfig + fmt.Sprintf("control_plane:\n  origin: %s\n  allowed_hosts: [127.0.0.1]\n  workspace_id: %s\n  server_ca_file: %s\n  identity_directory: %s\n  request_timeout: 3s\n  max_bytes_per_second: 1048576\nqueue:\n  directory: /tmp/fixture-security-test\n  max_bytes: 8388608\n  max_events: 100\n  reserve_bytes: 1048576\n", f.config.Origin, testWorkspace, f.config.ServerCAFile, f.config.IdentityDirectory)
	f.mu.Unlock()
	if _, _, err = c.Configuration(context.Background()); err == nil {
		t.Fatal("managed local trust alteration accepted")
	}
}
func TestEnrolledDaemonFixtureFlowAndDisconnectedRestart(t *testing.T) {
	f := newTLSFixture(t)
	_, proc, sys := fixtureCollector(t)
	f.mu.Lock()
	f.managed = fmt.Sprintf("schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n  interval: 1s\n  timeout: 500ms\n  proc_root: %s\n  sys_root: %s\n  filesystems: []\nprocesses: {enabled: true, pids: [%d], interval: 1s, timeout: 500ms}\nservices: {enabled: true, units: [systemd-journald.service], interval: 1s, timeout: 500ms}\n", proc, sys, os.Getpid())
	_, f.managedHash, _ = ParseConfig([]byte(f.managed))
	f.mu.Unlock()
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
		t.Fatal(err)
	}
	local, _, err := ParseConfig([]byte(minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &f.config
	q := queueTestConfig(t)
	q.MaxBytes = 8 << 20
	q.ReserveBytes = 1 << 20
	local.Queue = &q
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunEnrolled(ctx, local, nil) }()
	deadline := time.Now().Add(3 * time.Second)
	observed := false
	for time.Now().Before(deadline) {
		f.mu.Lock()
		collectors := map[string]bool{}
		for _, raw := range f.samples {
			var sample SampleRequest
			if DecodeStrictJSON(raw, &sample, MaxSampleBytes) == nil {
				collectors[sample.Sample.Collector] = true
			}
		}
		observed = collectors["system"] && collectors["processes"] && collectors["services"]
		f.mu.Unlock()
		if observed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if !observed {
		t.Fatal("native fixture to durable queue to real TLS receipt did not flow")
	}
	if _, err = os.Stat(filepath.Join(f.config.IdentityDirectory, "applied.yaml")); err != nil {
		t.Fatal("applied config not persisted")
	}
	// Existing verified config lets collection resume while server unavailable.
	f.server.Close()
	ctx, cancel = context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	if err = RunEnrolled(ctx, local, nil); err != nil {
		t.Fatal(err)
	}
	i, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	outbox, err := OpenOutbox(q, testAgent, i.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer outbox.Close()
	if outbox.Stats().Events < 1 {
		t.Fatal("disconnected observation not retained")
	}
}

func TestLocalTrustExcludedFromManagedHash(t *testing.T) {
	_, bareHash, err := ParseConfig([]byte(minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	raw := minimalConfig + fmt.Sprintf("control_plane:\n  origin: https://atlas.example:9443\n  allowed_hosts: [atlas.example]\n  workspace_id: %s\n  server_ca_file: /etc/aether/ca.pem\n  identity_directory: /var/lib/aether/identity\n  request_timeout: 10s\n  max_bytes_per_second: 1048576\nqueue:\n  directory: /var/lib/aether/queue\n  max_bytes: 8388608\n  max_events: 100\n  reserve_bytes: 1048576\n", testWorkspace)
	cfg, hash, err := ParseConfig([]byte(raw))
	if err != nil || hash != bareHash {
		t.Fatalf("local trust changed managed hash %s %s %v", hash, bareHash, err)
	}
	managed, err := ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, hash, err = ParseManagedConfig(managed); err != nil || hash != bareHash {
		t.Fatal("managed export altered collector/hash")
	}
	if _, _, err = ParseManagedConfig([]byte(raw)); err == nil {
		t.Fatal("local settings allowed in managed configuration")
	}
	for _, suffix := range []string{"?", "/", "?x=y", "#fragment", "/path"} {
		bad := *cfg.ControlPlane
		bad.Origin += suffix
		if bad.Validate() == nil {
			t.Fatalf("non-origin accepted %s", bad.Origin)
		}
	}
}

func TestPacedPayloadAndIdentityExpiry(t *testing.T) {
	client := &Client{config: ControlPlaneConfig{MaxBytesPerSecond: 1024}}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	body := &pacedBody{client: client, ctx: ctx, reader: bytes.NewReader([]byte(strings.Repeat("x", 1024)))}
	start := time.Now()
	raw, err := io.ReadAll(body)
	if err == nil || len(raw) > 306 || len(raw) < 102 || time.Since(start) < 100*time.Millisecond {
		t.Fatalf("rate/deadline not honored %d %v %s", len(raw), err, time.Since(start))
	}
	identity := &Identity{Certificate: tls.Certificate{Leaf: &x509.Certificate{NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(-time.Minute)}}}
	if identity.Current() {
		t.Fatal("expired identity current")
	}
}

func TestProcessesAndServicesRealQueueMTLSPublication(t *testing.T) {
	f := newTLSFixture(t)
	client, identity := f.enrolledClient(t)
	cfg, _, err := ParseConfig([]byte(minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	cfg.System.Enabled = false
	processes := DefaultProcessConfig()
	processes.Enabled = true
	processes.PIDs = []uint32{uint32(os.Getpid())}
	cfg.Processes = &processes
	services := DefaultServiceConfig()
	services.Enabled = true
	services.Units = []string{"fixture-database.service"}
	cfg.Services = &services
	schedules, closeCollectors, err := BuildSchedules(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer closeCollectors()
	if len(schedules) != 2 {
		t.Fatal("optional collectors not scheduled")
	}
	for _, s := range schedules {
		if c, ok := s.Collector.(*ServiceCollector); ok {
			c.helperError = nil
			c.detect = func(context.Context) error { return nil }
			c.monotonic = func() (uint64, error) { return 10000000, nil }
			c.show = func(context.Context, string) ([]byte, error) {
				return []byte(serviceFixture("fixture-database.service", "active", "success", 3, 1)), nil
			}
		}
	}
	managed, err := ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := ParseManagedConfig(managed)
	if err != nil {
		t.Fatal(err)
	}
	q, err := OpenOutbox(queueTestConfig(t), identity.Enrollment.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	runner := Runner{Schedules: schedules, MaxConcurrent: 1, ConfigRevision: cfg.Revision, ConfigSHA256: hash, Sink: q}
	if err = runner.CollectOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if q.Stats().Events != 2 {
		t.Fatal("collector publications missing")
	}
	seen := map[string]bool{}
	for {
		pending, err := q.Next()
		if err != nil {
			t.Fatal(err)
		}
		if pending == nil {
			break
		}
		seen[pending.Request.Sample.Collector] = true
		if len(pending.Request.Sample.Measurements) == 0 {
			t.Fatal("configured fixture/real collector empty")
		}
		receipt, err := client.Send(context.Background(), pending)
		if err != nil {
			t.Fatal(err)
		}
		if err = q.Acknowledge(pending, receipt); err != nil {
			t.Fatal(err)
		}
	}
	if !seen["processes"] || !seen["services"] {
		t.Fatal("collectors did not traverse queue/client receipt")
	}
}
