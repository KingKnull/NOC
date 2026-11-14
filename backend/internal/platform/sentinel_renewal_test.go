package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelRenewalLostRepliesRestartAndHistoricalReplay(t *testing.T) {
	var mu sync.Mutex
	loss := "renew"
	x := newEnrolledLogsFixtureWithHandler(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/certificates/") {
				next.ServeHTTP(w, r)
				return
			}
			out := httptest.NewRecorder()
			next.ServeHTTP(out, r)
			mu.Lock()
			drop := out.Code == 200 && strings.HasSuffix(r.URL.Path, "/"+loss)
			if drop {
				loss = ""
			}
			mu.Unlock()
			if drop {
				c, _, err := w.(http.Hijacker).Hijack()
				if err == nil {
					c.Close()
				}
				return
			}
			for k, v := range out.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(out.Code)
			w.Write(out.Body.Bytes())
		})
	})
	ctx := context.Background()
	x.f.s.Telemetry = &testTelemetryStore{}
	old := *x.identity
	oldClient, err := sentinel.NewClient(*x.local.ControlPlane, &old)
	if err != nil {
		t.Fatal(err)
	}
	defer oldClient.Close()
	logs, events, _ := fixtureLogEvents(t, x)
	logOriginals := map[string][]byte{}
	for _, event := range events {
		raw, _ := os.ReadFile(filepath.Join(x.options.Directory, event.EventID+".event"))
		logOriginals[event.EventID] = raw
	}
	logKey, _ := os.ReadFile(filepath.Join(x.options.Directory, "buffer.key"))
	logs.Close()
	q, err := sentinel.OpenOutbox(*x.local.Queue, old.Enrollment.AgentID, old.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	sample := sentinelLocalSample()
	_, sampleHash, _ := sentinel.ParseManagedConfig([]byte(sentinelTestManaged))
	sample.ConfigRevision, sample.ConfigSHA256 = "1", sampleHash
	request, err := q.Enqueue(ctx, sample)
	if err != nil {
		t.Fatal(err)
	}
	p, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	producer := q.ProducerID()
	q.Close()
	if changed, err := x.client.Renew(ctx, true); err == nil || changed {
		t.Fatal("lost issuance treated as committed", changed, err)
	}
	var pending Object
	raw, err := os.ReadFile(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json"))
	if err != nil || json.Unmarshal(raw, &pending) != nil {
		t.Fatal("missing durable intent", err)
	}
	requestID := Str(pending["request"].(map[string]any), "request_id")
	if pending["issuance"] != nil {
		t.Fatal("lost issuance falsely persisted")
	}
	if err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, e := tx.sentinelCertificates(ctx, Object{"id": old.Enrollment.AgentID})
		if e != nil {
			return e
		}
		if len(rows) != 2 || Str(rows[1], "id") != requestID || Str(rows[1], "state") != "pending" {
			t.Fatal("issuance not committed once")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	loss = "activate"
	mu.Unlock()
	if changed, err := x.client.Renew(ctx, false); err == nil || changed {
		t.Fatal("lost activation treated as local commit", changed, err)
	}
	if _, _, err = oldClient.Configuration(ctx); err == nil {
		t.Fatal("retired keepalive transport still authorized")
	}
	raw, _ = os.ReadFile(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json"))
	json.Unmarshal(raw, &pending)
	if pending["issuance"] == nil || x.identity.CertificateSHA256 != old.CertificateSHA256 {
		t.Fatal("pending issuance/local authority missing")
	}
	// A publication failure after central activation must preserve the old
	// manifest plus pending key; retry must reconcile, never issue again.
	pendingCopy := append([]byte(nil), raw...)
	if err = os.Chmod(x.local.ControlPlane.IdentityDirectory, 0500); err != nil {
		t.Fatal(err)
	}
	changed, commitErr := x.client.Renew(ctx, false)
	if err = os.Chmod(x.local.ControlPlane.IdentityDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	if commitErr == nil || changed || x.identity.CertificateSHA256 != old.CertificateSHA256 {
		t.Fatal("failed manifest publication changed identity", changed, commitErr)
	}
	x.client.Close()
	x.identity.Close()
	identity, err := sentinel.LoadIdentity(*x.local.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err := sentinel.NewClient(*x.local.ControlPlane, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if changed, err := client.Renew(ctx, false); err != nil || !changed || identity.Generation() != "2" {
		t.Fatal("restart failed activation reconciliation", changed, err)
	}
	if _, err = os.Stat(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("committed intent cleanup failed", err)
	}
	if identity.CertificateSHA256 == old.CertificateSHA256 || !identity.AcceptsCapture(old.CertificateSHA256) {
		t.Fatal("history/current identity wrong")
	}
	q, err = sentinel.OpenOutboxWithHistory(*x.local.Queue, identity.Enrollment.AgentID, identity.CertificateSHA256, identity.History())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	replay, err := q.Next()
	if err != nil || !bytes.Equal(p.Canonical, replay.Canonical) || p.SHA256 != replay.SHA256 || q.ProducerID() != producer {
		t.Fatal("sample provenance changed", err)
	}
	receipt, err := client.Send(ctx, replay)
	if err != nil {
		t.Fatal("old-capture new-transport rejected", err)
	}
	if err = q.Acknowledge(replay, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err = x.f.s.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil {
		t.Fatal("old capture projection blocked", err)
	}
	var indexed Object
	if err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var e error
		indexed, e = tx.sentinelGet(ctx, "sentinel_samples", request.EventID)
		return e
	}); err != nil || Str(indexed, "state") != "indexed" {
		t.Fatal("historical projection not indexed", err, indexed)
	}
	opts := x.options
	provenance := *opts.Sentinel
	provenance.CertificateSHA256 = identity.CertificateSHA256
	opts.Sentinel = &provenance
	opts.CaptureCertificates = identity.History()
	logs, err = logcollector.Open(opts)
	if err != nil {
		t.Fatal("log history reopen failed", err)
	}
	defer logs.Close()
	key, _ := os.ReadFile(filepath.Join(opts.Directory, "buffer.key"))
	if !bytes.Equal(key, logKey) {
		t.Fatal("log encryption key changed")
	}
	for id, before := range logOriginals {
		after, _ := os.ReadFile(filepath.Join(opts.Directory, id+".event"))
		if !bytes.Equal(before, after) {
			t.Fatal("encrypted log rewritten")
		}
	}
	if n, err := client.DeliverLogs(ctx, logs); err != nil || n != 2 || logs.Stats().QueuedEvents != 0 {
		t.Fatal("historical log receipts failed", n, err)
	}
	if changed, err := client.Renew(ctx, false); err != nil || changed {
		t.Fatal("cleanup replay created new identity", changed, err)
	}
	if err = os.WriteFile(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json"), pendingCopy, 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := client.Renew(ctx, false); err != nil || changed {
		t.Fatal("post-manifest pending cleanup reconciliation failed", changed, err)
	}
	if _, err = client.Renew(ctx, true); err == nil {
		t.Fatal("renewal rate limit not enforced")
	}
	newSample, err := q.Enqueue(ctx, sample)
	if err != nil || newSample.Sample.Sequence != "2" || newSample.Sample.CertificateSHA256 != identity.CertificateSHA256 {
		t.Fatal("new capture not new generation", err)
	}
	newPending, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	result := x.f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+identity.Enrollment.AgentID, nil, 0, true)
	if result.Code != 200 || bytes.Contains(result.Body.Bytes(), []byte("_certificate_pem")) || bytes.Contains(result.Body.Bytes(), []byte("_issuance")) || !bytes.Contains(result.Body.Bytes(), []byte("\"retired\"")) {
		t.Fatal("operator history missing/leaks", result.Code)
	}
	result = x.f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+identity.Enrollment.AgentID+"/revoke", Object{"reason": "Explicit renewal test revoke"}, 0, true)
	if result.Code != 200 {
		t.Fatal(result.Code, result.Body.String())
	}
	if _, err = client.Send(ctx, newPending); err == nil {
		t.Fatal("revoked current certificate accepted")
	}
	if _, err = client.Renew(ctx, false); err == nil {
		t.Fatal("revoked pending renewal resumed")
	}
	if q.Stats().Events != 1 {
		t.Fatal("revocation erased backlog")
	}
}

// Direct protocol negatives use actual TLS, not forwarded identity headers.
func renewalHTTP(t *testing.T, cp sentinel.ControlPlaneConfig, i *sentinel.Identity, path string, body any) int {
	t.Helper()
	pool, err := os.ReadFile(cp.ServerCAFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pool) {
		t.Fatal("invalid test trust")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{i.Certificate}}}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequest("POST", cp.Origin+path, bytes.NewReader(Marshal(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Transport: transport, Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	return response.StatusCode
}

func TestSentinelRenewalPendingScopeCSRGenerationAndRevocation(t *testing.T) {
	var block atomic.Bool
	block.Store(true)
	x := newEnrolledLogsFixtureWithHandler(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/certificates/activate") && block.Load() {
				w.WriteHeader(503)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	ctx := context.Background()
	old := *x.identity
	if changed, err := x.client.Renew(ctx, true); err == nil || changed {
		t.Fatal("unactivated issuance committed", changed, err)
	}
	raw, err := os.ReadFile(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pending struct {
		Request       sentinel.RenewalRequest  `json:"request"`
		PrivateKeyPEM string                   `json:"private_key_pem"`
		Issuance      sentinel.RenewalResponse `json:"issuance"`
	}
	if json.Unmarshal(raw, &pending) != nil {
		t.Fatal("bad test pending state")
	}
	cp := *x.local.ControlPlane
	cp.IdentityDirectory = filepath.Join(t.TempDir(), "pending-identity")
	if err = os.Mkdir(cp.IdentityDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	bundle, _ := json.Marshal(map[string]any{"format": 2, "origin": cp.Origin, "private_key_pem": pending.PrivateKeyPEM, "enrollment": pending.Issuance.Identity, "capture_certificates": pending.Issuance.CaptureCertificates, "renewed_at": time.Now().UTC()})
	if err = os.WriteFile(filepath.Join(cp.IdentityDirectory, "identity.json"), bundle, 0600); err != nil {
		t.Fatal(err)
	}
	candidate, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer candidate.Close()
	base := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + old.Enrollment.AgentID
	for _, test := range []struct {
		identity *sentinel.Identity
		path     string
		body     any
		status   int
	}{
		{candidate, base + "/heartbeat", sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: ID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: old.Enrollment.ConfigSHA256, Queue: sentinel.QueueStats{MaxEvents: 100, MaxBytes: 8 << 20, State: "ready"}}, 401},
		{&old, base + "/certificates/renew", pending.Request, 200},
		{candidate, strings.Replace(base, CoreWorkspace, LabWorkspace, 1) + "/certificates/renew", pending.Request, 401},
		{candidate, strings.Replace(base, old.Enrollment.AgentID, ID(), 1) + "/certificates/renew", pending.Request, 401},
	} {
		if status := renewalHTTP(t, cp, test.identity, test.path, test.body); status != test.status {
			t.Fatal("unexpected native negative status", test.path, status, test.status)
		}
	}
	changed := pending.Request
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	changed.CSRPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))
	if status := renewalHTTP(t, cp, &old, base+"/certificates/renew", changed); status != 409 {
		t.Fatal("changed CSR retry accepted", status)
	}
	changed = pending.Request
	changed.RequestID = ID()
	if status := renewalHTTP(t, cp, &old, base+"/certificates/renew", changed); status != 412 {
		t.Fatal("parallel next generation accepted", status)
	}
	changed = pending.Request
	changed.PreviousSHA256 = strings.Repeat("0", 64)
	if status := renewalHTTP(t, cp, &old, base+"/certificates/renew", changed); status != 401 {
		t.Fatal("wrong previous fingerprint accepted", status)
	}
	block.Store(false)
	activation := sentinel.RenewalActivation{ProtocolVersion: 1, RequestID: pending.Request.RequestID, PreviousSHA256: pending.Request.PreviousSHA256}
	if status := renewalHTTP(t, cp, &old, base+"/certificates/activate", activation); status != 401 {
		t.Fatal("old key activated new identity", status)
	}
	// SQL-backed coverage separately uses real expiry. This fixture makes only
	// the previous persisted expiry unavailable; a valid pending key still has
	// scoped activation authority, and cannot enroll/telemetry-authenticate.
	if err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, e := tx.sentinelGet(ctx, "sentinel_agents", old.Enrollment.AgentID)
		if e != nil {
			return e
		}
		version := Num(agent, "version")
		agent["certificate_expires_at"] = Stamp(tx.now.Add(-time.Second))
		return tx.sentinelPut(ctx, "sentinel_agents", agent, version)
	}); err != nil {
		t.Fatal(err)
	}
	if changed, err := x.client.Renew(ctx, false); err != nil || !changed {
		t.Fatal("valid pending activation after prior expiry failed", changed, err)
	}
	result := x.f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+old.Enrollment.AgentID+"/revoke", Object{"reason": "Explicit pending/current revoke negative"}, 0, true)
	if result.Code != 200 {
		t.Fatal(result.Code)
	}
	if status := renewalHTTP(t, cp, candidate, base+"/certificates/activate", activation); status != 401 {
		t.Fatal("revoked activation reconciled authority", status)
	}
}
