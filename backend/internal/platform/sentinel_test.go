package platform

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
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"noc.local/platform/internal/recovery"
	"noc.local/platform/internal/sentinel"
)

const sentinelTestManaged = "schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n"

type sentinelTestTrust struct {
	runtime *SentinelRuntime
	cfg     SentinelRuntimeConfig
	cert    *x509.Certificate
	key     ed25519.PrivateKey
	capath  string
}

func sentinelTrust(t *testing.T) sentinelTestTrust {
	now := time.Now().UTC()
	return sentinelTrustValidity(t, now.Add(-time.Hour), now.Add(48*time.Hour))
}

func sentinelTrustValidity(t *testing.T, notBefore, notAfter time.Time) sentinelTestTrust {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Explicit disposable native test CA"}, NotBefore: notBefore, NotAfter: notAfter, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath, keyPath, storagePath := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "ca-key.pem"), filepath.Join(dir, "storage-key")
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for path, raw := range map[string][]byte{certPath: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), keyPath: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})} {
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = recovery.GenerateStorageKey(storagePath); err != nil {
		t.Fatal(err)
	}
	cfg := SentinelRuntimeConfig{CACertFile: certPath, CAKeyFile: keyPath, JournalDirectory: filepath.Join(dir, "originals"), StorageKeyFile: storagePath, JournalMaxBytes: 16 << 20, JournalMaxRecords: 100}
	runtime, err := NewSentinelRuntime(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return sentinelTestTrust{runtime, cfg, ca, key, certPath}
}
func sentinelTLSHost(t *testing.T, s *Server, trust sentinelTestTrust) *httptest.Server {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, trust.cert, pub, trust.key)
	if err != nil {
		t.Fatal(err)
	}
	host := httptest.NewUnstartedServer(s)
	host.TLS = trust.runtime.TLSConfig()
	host.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
	host.StartTLS()
	t.Cleanup(host.Close)
	return host
}
func sentinelEndpointConfig(t *testing.T, host *httptest.Server, trust sentinelTestTrust) sentinel.ControlPlaneConfig {
	return sentinel.ControlPlaneConfig{Origin: host.URL, AllowedHosts: []string{"127.0.0.1"}, WorkspaceID: CoreWorkspace, ServerCAFile: trust.capath, IdentityDirectory: filepath.Join(t.TempDir(), "identity"), RequestTimeout: sentinel.Duration(3 * time.Second), MaxBytesPerSecond: 64 << 20}
}
func sentinelEnrollmentFixture(t *testing.T, f *fixture) (Object, string) {
	t.Helper()
	var asset Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		asset, err = tx.Get(context.Background(), "assets", f.asset)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/enrollments"
	body := Object{"site": asset["site"], "asset_id": f.asset, "hostname": "native-lab-host", "configuration_yaml": sentinelTestManaged}
	r := f.keyed(base, body, 0, "sentinel-enroll-fixture")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	enrollment := decodeObject(t, r)
	retry := f.keyed(base, body, 0, "sentinel-enroll-fixture")
	if retry.Code != 201 || Str(decodeObject(t, retry), "id") != Str(enrollment, "id") {
		t.Fatal("proposal idempotency failed")
	}
	if r = f.do("POST", base+"/"+Str(enrollment, "id")+"/approve", Object{}, 0, true); r.Code != 403 {
		t.Fatal("self approval allowed", r.Code, r.Body.String())
	}
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/"+Str(enrollment, "id")+"/approve", Object{}, 0, true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	approved := decodeObject(t, r)
	return enrollment, Str(approved, "enrollment_token")
}
func sentinelLocalSample() sentinel.Sample {
	return sentinel.Sample{Format: sentinel.SampleFormat, Collector: "system", IdentityState: "unenrolled", ConfigRevision: "1", ConfigSHA256: HashToken("unused"), Sequence: "1", Collection: sentinel.Collection{BootID: ID(), ObservedAt: time.Now().UTC(), Measurements: []sentinel.Measurement{{Name: "system.interrupts", Kind: "counter", Unit: "interrupts", Value: "9007199254740993", Source: "cpu_process", CounterState: "baseline"}}, Capabilities: []sentinel.Capability{{Source: "cpu_process", State: "available"}}}}
}
func sentinelNativeCall(t *testing.T, client *http.Client, origin, method, path string, body any, expected int) Object {
	t.Helper()
	request, err := http.NewRequest(method, origin+path, bytes.NewReader(Marshal(body)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 256<<10))
	if err != nil || response.StatusCode != expected {
		t.Fatal("native status", response.StatusCode, "expected", expected, string(raw), err)
	}
	var result Object
	if json.Unmarshal(raw, &result) != nil {
		t.Fatal("native response malformed")
	}
	return result
}

func TestSentinelActualClientTLSLifecycleDurableExactSampleAndRevocation(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	_, token := sentinelEnrollmentFixture(t, f)
	cfg := sentinelEndpointConfig(t, host, trust)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	enrollment, err := sentinel.Enroll(context.Background(), cfg, tokenFile, "native-lab-host")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err := sentinel.NewClient(cfg, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	configuration, _, err := client.Configuration(context.Background())
	if err != nil || configuration.Revision != "1" {
		t.Fatal(configuration, err)
	}
	queueCfg := sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "queue"), MaxBytes: 16 << 20, MaxEvents: 10, ReserveBytes: 1 << 20}
	queue, err := sentinel.OpenOutbox(queueCfg, enrollment.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer queue.Close()
	heartbeat, err := client.Heartbeat(context.Background(), sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: queue.ProducerID(), BootID: ID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: configuration.SHA256, Queue: queue.Stats()})
	if err != nil || heartbeat.State != "active" {
		t.Fatal(heartbeat, err)
	}
	if err = client.AcknowledgeConfiguration(context.Background(), sentinel.ConfigurationAck{Revision: "1", SHA256: configuration.SHA256, State: "applied"}); err != nil {
		t.Fatal(err)
	}
	sample := sentinelLocalSample()
	sample.ConfigSHA256 = configuration.SHA256
	request, err := queue.Enqueue(context.Background(), sample)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := queue.Next()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := client.Send(context.Background(), pending)
	if err != nil || receipt.State != "accepted" {
		t.Fatal(receipt, err)
	}
	retry, err := client.Send(context.Background(), pending)
	if err != nil || retry != receipt {
		t.Fatal("exact acknowledgment retry changed", retry, err)
	}
	raw, err := trust.runtime.Journal.Get(context.Background(), CoreWorkspace, enrollment.AgentID, request.EventID, receipt.SHA256)
	canonical, _ := sentinel.CanonicalSampleBytes(request)
	if err != nil || !bytes.Equal(raw, canonical) || !bytes.Contains(raw, []byte("9007199254740993")) {
		t.Fatal("exact original missing", err)
	}
	restored, err := NewSentinelRuntime(trust.cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = restored.Journal.Get(context.Background(), CoreWorkspace, enrollment.AgentID, request.EventID, receipt.SHA256)
	if err != nil || !bytes.Equal(raw, canonical) {
		t.Fatal("journal restart failed", err)
	}
	f.s.Sentinel = restored
	transport := http.DefaultTransport.(*http.Transport).Clone()
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{identity.Certificate}}
	native := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	defer transport.CloseIdleConnections()
	base := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + enrollment.AgentID
	changed := request
	changed.Sample.Sequence = "2"
	changed.Sample.Measurements[0].Value = "9007199254740994"
	sentinelNativeCall(t, native, host.URL, "POST", base+"/samples", changed, 409)
	clone := request
	clone.EventID = ID()
	clone.Sample.ProducerID = ID()
	sentinelNativeCall(t, native, host.URL, "POST", base+"/samples", clone, 401)
	sentinelNativeCall(t, native, host.URL, "GET", "/api/v1/sentinel/"+LabWorkspace+"/agents/"+enrollment.AgentID+"/configuration", nil, 401)
	if err = queue.Acknowledge(pending, receipt); err != nil {
		t.Fatal(err)
	}
	if queue.Stats().Events != 0 {
		t.Fatal("valid receipt did not dequeue")
	}
	result := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+enrollment.AgentID+"/revoke", Object{"reason": "Explicit local lifecycle test"}, 0, true)
	if result.Code != 200 {
		t.Fatal(result.Code, result.Body.String())
	}
	if _, _, err = client.Configuration(context.Background()); err == nil {
		t.Fatal("revoked certificate retained control-plane authority")
	}
	t.Log("actual native client TLS1.3 enrollment, heartbeat, config/ACK, exact9007199254740993 encrypted original, restart, retry, producer-clone/site/tenant rejection and revoke passed; local fixture scope only")
}

func TestSentinelEnrollmentExactConcurrentCSRRetryAndTokenRedaction(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	enrollment, token := sentinelEnrollmentFixture(t, f)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	_ = pub
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	body := sentinel.EnrollmentRequest{ProtocolVersion: 1, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), Hostname: "native-lab-host"}
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	send := func(body sentinel.EnrollmentRequest) (sentinel.EnrollmentResponse, int, error) {
		var out sentinel.EnrollmentResponse
		r, err := http.NewRequest("POST", host.URL+"/api/v1/sentinel/"+CoreWorkspace+"/enroll", bytes.NewReader(Marshal(body)))
		if err != nil {
			return out, 0, err
		}
		r.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(r)
		if err != nil {
			return out, 0, err
		}
		defer resp.Body.Close()
		err = json.NewDecoder(resp.Body).Decode(&out)
		return out, resp.StatusCode, err
	}
	results := make(chan sentinel.EnrollmentResponse, 8)
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, status, err := send(body)
			if err != nil {
				errs <- err
				return
			}
			if status != 200 {
				errs <- errors.New("concurrent enrollment not accepted")
				return
			}
			results <- out
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var first sentinel.EnrollmentResponse
	for result := range results {
		if first.AgentID == "" {
			first = result
		}
		if result != first {
			t.Fatal("token retry issued different agent/certificate")
		}
	}
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	otherDER, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, otherKey)
	body.CSRPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: otherDER}))
	_, status, _ := send(body)
	if status != 401 {
		t.Fatal("changed CSR reused token", status)
	}
	list := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel", nil, 0, true)
	if list.Code != 200 || strings.Contains(list.Body.String(), token) || strings.Contains(list.Body.String(), HashToken(token)) || strings.Contains(list.Body.String(), "_issuance") {
		t.Fatal("token/private issuance exposed", list.Code)
	}
	plain := f.do("POST", "/api/v1/sentinel/"+CoreWorkspace+"/enroll", body, 0, false)
	if plain.Code != 401 {
		t.Fatal("plaintext enrollment accepted", plain.Code)
	}
	row, err := func() (Object, error) {
		var row Object
		err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			var e error
			row, e = tx.sentinelGet(context.Background(), "sentinel_enrollments", Str(enrollment, "id"))
			return e
		})
		return row, err
	}()
	if err != nil || Str(row, "agent_id") != first.AgentID {
		t.Fatal("immutable token binding missing", err)
	}
}
