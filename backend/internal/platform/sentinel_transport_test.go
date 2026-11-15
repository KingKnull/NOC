package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/sentinel"
)

func proposeTransportFixture(t *testing.T, x enrolledLogsFixture, mode, digest, key string, revision int64) Object {
	t.Helper()
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + x.identity.Enrollment.AgentID + "/transport"
	r := x.f.keyed(base, Object{"authentication": mode, "token_sha256": digest, "expected_revision": revision, "reason": "Explicit disposable transport test"}, 0, key)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	return sentinelTransportObject(decodeObject(t, r)["transport_proposal"])
}
func approveTransportFixture(t *testing.T, x enrolledLogsFixture, proposal Object, reviewer string) Object {
	t.Helper()
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + x.identity.Enrollment.AgentID + "/transport/" + Str(proposal, "id") + "/approve"
	restore := x.f.asUser(t, reviewer)
	r := x.f.do("POST", base, Object{}, 0, true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func tokenClientFixture(t *testing.T, x enrolledLogsFixture, path string) (*sentinel.Client, sentinel.ControlPlaneConfig, string) {
	t.Helper()
	cp := *x.local.ControlPlane
	cp.Authentication, cp.TokenFile = "token", path
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	client, err := sentinel.NewClient(cp, x.identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client, cp, strings.TrimSuffix(string(raw), "\n")
}

func TestSentinelTokenTLSRotationRevertAndProtectedLogReplay(t *testing.T) {
	var certless atomic.Int64
	x := newEnrolledLogsFixtureWithHandler(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/agents/") && r.Header.Get("Authorization") != "" && r.TLS != nil && len(r.TLS.PeerCertificates) == 0 && r.TLS.Version == tls.VersionTLS13 {
				certless.Add(1)
			}
			next.ServeHTTP(w, r)
		})
	})
	ctx := context.Background()
	queue, events, line := fixtureLogEvents(t, x)
	keyBefore, _ := os.ReadFile(filepath.Join(x.options.Directory, "buffer.key"))
	queue.Close()
	path := filepath.Join(t.TempDir(), "private", "transport-token")
	digest, err := sentinel.GenerateTransportToken(path)
	if err != nil {
		t.Fatal(err)
	}
	proposal := proposeTransportFixture(t, x, "token", digest, "token-1", 0)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + x.identity.Enrollment.AgentID + "/transport"
	if r := x.f.do("POST", base+"/"+Str(proposal, "id")+"/approve", Object{}, 0, true); r.Code != 403 {
		t.Fatal("self approval", r.Code)
	}
	reviewer := x.f.coverage(t)
	agent := approveTransportFixture(t, x, proposal, reviewer)
	if Str(agent, "transport_authentication") != "token" || Num(agent, "transport_revision") != 1 {
		t.Fatal("policy not applied")
	}
	client, cp, secret := tokenClientFixture(t, x, path)
	if _, _, err = client.Configuration(ctx); err != nil {
		t.Fatal("certificate-less config", err)
	}
	if _, _, err = x.client.Configuration(ctx); err == nil {
		t.Fatal("mTLS fallback in token mode")
	}
	rootRaw, _ := os.ReadFile(cp.ServerCAFile)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(rootRaw)
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}}
	native := &http.Client{Transport: transport}
	defer transport.CloseIdleConnections()
	nativePath := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + x.identity.Enrollment.AgentID + "/configuration"
	for _, item := range []struct {
		path    string
		headers []string
	}{
		{nativePath, nil}, {nativePath, []string{"Bearer " + strings.Repeat("f", 64)}}, {nativePath, []string{"Bearer " + secret, "Bearer " + secret}},
		{nativePath, []string{"bearer " + secret}}, {nativePath, []string{"Bearer " + secret + ",Bearer " + secret}},
		{strings.Replace(nativePath, CoreWorkspace, LabWorkspace, 1), []string{"Bearer " + secret}},
		{strings.Replace(nativePath, x.identity.Enrollment.AgentID, ID(), 1), []string{"Bearer " + secret}},
	} {
		req, _ := http.NewRequest("GET", cp.Origin+item.path, nil)
		for _, header := range item.headers {
			req.Header.Add("Authorization", header)
		}
		resp, e := native.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatal("invalid token authorized", item.path, resp.StatusCode)
		}
	}
	plain := x.f.do("GET", nativePath, nil, 0, false)
	if plain.Code != 401 {
		t.Fatal("plaintext accepted", plain.Code)
	}
	// Native originals stay byte-exact when the pre-switch encrypted queue reopens.
	reopened, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if n, e := client.DeliverLogs(ctx, reopened); e != nil || n != 2 || reopened.Stats().QueuedEvents != 0 {
		t.Fatal("token replay", n, e)
	}
	keyAfter, _ := os.ReadFile(filepath.Join(x.options.Directory, "buffer.key"))
	if !bytes.Equal(keyBefore, keyAfter) {
		t.Fatal("spool key reset")
	}
	for _, event := range events {
		id := logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, event.EventID)
		original, e := x.f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		raw, de := base64.StdEncoding.DecodeString(original.RawBase64)
		if e != nil || de != nil || !bytes.Equal(raw, line) || !strings.Contains(original.IngestionMetadata["collector_metadata"].(string), x.identity.CertificateSHA256) {
			t.Fatal("capture provenance changed", e, de)
		}
	}
	list := x.f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel", nil, 0, true)
	if strings.Contains(list.Body.String(), secret) || strings.Contains(list.Body.String(), "_transport_token") {
		t.Fatal("transport secret exposed")
	}
	path2 := filepath.Join(t.TempDir(), "private", "rotated-token")
	digest2, e := sentinel.GenerateTransportToken(path2)
	if e != nil {
		t.Fatal(e)
	}
	stale := proposeTransportFixture(t, x, "token", digest2, "stale-intent", 1)
	latest := proposeTransportFixture(t, x, "token", digest2, "latest-intent", 1)
	restore := x.f.asUser(t, reviewer)
	r := x.f.do("POST", base+"/"+Str(stale, "id")+"/approve", Object{}, 0, true)
	restore()
	if r.Code != 412 {
		t.Fatal("stale approval", r.Code, r.Body.String())
	}
	agent = approveTransportFixture(t, x, latest, reviewer)
	if Num(agent, "transport_revision") != 2 {
		t.Fatal("rotation revision")
	}
	if _, _, e = client.Configuration(ctx); e == nil {
		t.Fatal("retired token retained authority")
	}
	rotated, _, _ := tokenClientFixture(t, x, path2)
	if _, _, e = rotated.Configuration(ctx); e != nil {
		t.Fatal(e)
	}
	// Matching approval retry is read-only and cannot revive an older profile.
	before := Num(agent, "version")
	agent = approveTransportFixture(t, x, latest, reviewer)
	if Num(agent, "version") != before {
		t.Fatal("approval retry rewrote profile")
	}
	revert := proposeTransportFixture(t, x, "mtls", "", "revert", 2)
	approveTransportFixture(t, x, revert, reviewer)
	if _, _, e = rotated.Configuration(ctx); e == nil {
		t.Fatal("token fallback after revert")
	}
	if _, _, e = x.client.Configuration(ctx); e != nil {
		t.Fatal("mTLS revert", e)
	}
	r = x.f.keyed(base, Object{"authentication": "token", "token_sha256": digest, "expected_revision": 3, "reason": "try retired token"}, 0, "retired-token")
	if r.Code != 412 {
		t.Fatal("retired fingerprint reused", r.Code)
	}
	if certless.Load() < 5 {
		t.Fatal("certificate-less TLS was not observed")
	}
	t.Log("real disposable TLS1.3 sockets; fixture operators/store; encrypted log replay, rotation, stale approval, redaction, exclusive revert passed")
}

func TestSentinelTokenRenewalRequiresNewKeyProofAndRetainsHistoricalQueue(t *testing.T) {
	var tamper atomic.Bool
	tamper.Store(true)
	x := newEnrolledLogsFixtureWithHandler(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/certificates/activate") && tamper.Swap(false) {
				var body sentinel.RenewalActivation
				json.NewDecoder(r.Body).Decode(&body)
				r.Body.Close()
				body.KeyProof = ""
				r.Body = io.NopCloser(bytes.NewReader(Marshal(body)))
			}
			next.ServeHTTP(w, r)
		})
	})
	queue, _, _ := fixtureLogEvents(t, x)
	queue.Close()
	old := x.identity.CertificateSHA256
	path := filepath.Join(t.TempDir(), "private", "transport-token")
	digest, e := sentinel.GenerateTransportToken(path)
	if e != nil {
		t.Fatal(e)
	}
	proposal := proposeTransportFixture(t, x, "token", digest, "renew-token", 0)
	approveTransportFixture(t, x, proposal, x.f.coverage(t))
	client, cp, _ := tokenClientFixture(t, x, path)
	if changed, e := client.Renew(context.Background(), true); e == nil || changed {
		t.Fatal("activation without key proof succeeded", changed, e)
	}
	if x.identity.CertificateSHA256 != old {
		t.Fatal("failed activation switched identity")
	}
	client.Close()
	x.identity.Close()
	identity, e := sentinel.LoadIdentity(cp)
	if e != nil {
		t.Fatal(e)
	}
	defer identity.Close()
	client, e = sentinel.NewClient(cp, identity)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	if changed, e := client.Renew(context.Background(), true); e != nil || !changed {
		t.Fatal("token pending renewal after restart", changed, e)
	}
	if identity.CertificateSHA256 == old || !identity.AcceptsCapture(old) {
		t.Fatal("renewal lost history")
	}
	if _, _, e = client.Configuration(context.Background()); e != nil {
		t.Fatal("renewed token configuration", e)
	}
	x.options.Sentinel.CertificateSHA256 = identity.CertificateSHA256
	x.options.CaptureCertificates = identity.History()
	reopened, e := logcollector.Open(x.options)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if n, e := client.DeliverLogs(context.Background(), reopened); e != nil || n != 2 {
		t.Fatal("historical token replay", n, e)
	}
}
