package platform

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func TestSentinelApprovedConfigurationSignatureAndAppliedHighWater(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	_, token := sentinelEnrollmentFixture(t, f)
	cp := sentinelEndpointConfig(t, host, trust)
	tokenPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenPath, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	enrolled, err := sentinel.Enroll(ctx, cp, tokenPath, "native-lab-host")
	if err != nil {
		t.Fatal(err)
	}
	i, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	c, err := sentinel.NewClient(cp, i)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	first, _, err := c.Configuration(ctx)
	if err != nil || first.Approval == nil {
		t.Fatal("actual authority did not sign", err)
	}
	base := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + enrolled.AgentID
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{i.Certificate}}
	native := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	defer transport.CloseIdleConnections()
	legacy := sentinelNativeCall(t, native, host.URL, "GET", base+"/configuration", nil, 200)
	if legacy["approval"] != nil {
		t.Fatal("unsigned upgrade response contract changed")
	}
	for _, query := range []string{"?format=bad", "?format=approved-v1&revision=1", "?format=approved-v1&revision=&sha256=", "?format=approved-v1&format=approved-v1", "?format=approved-v1&other=1"} {
		sentinelNativeCall(t, native, host.URL, "GET", base+"/configuration"+query, nil, 400)
	}
	producer := ID()
	beat := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: producer, ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: first.SHA256, Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 100, State: "ready"}}
	if _, err = c.Heartbeat(ctx, beat); err != nil {
		t.Fatal(err)
	}
	operator := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + enrolled.AgentID
	r := f.keyed(operator+"/configurations", Object{"configuration_yaml": "schema_version: 1\nrevision: 2\nsystem: {enabled: true}\n"}, 0, ID())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", operator+"/configurations/2/approve", Object{}, 0, true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	second, _, err := c.Configuration(ctx)
	if err != nil || second.Revision != "2" || second.Approval == nil {
		t.Fatal(second, err)
	}
	// Exact historical adoption is possible before advancing applied high-water.
	oldQuery := "?format=approved-v1&revision=1&sha256=" + first.SHA256
	historical := sentinelNativeCall(t, native, host.URL, "GET", base+"/configuration"+oldQuery, nil, 200)
	var approved sentinel.ConfigurationResponse
	if err = sentinel.DecodeStrictJSON(Marshal(historical), &approved, sentinel.MaxApprovedConfigurationBytes); err != nil {
		t.Fatal(err)
	}
	if _, err = sentinel.VerifyApprovedConfiguration(approved, i, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err = c.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: "2", SHA256: second.SHA256, State: "applied"}); err != nil {
		t.Fatal(err)
	}
	sentinelNativeCall(t, native, host.URL, "GET", base+"/configuration"+oldQuery, nil, 401)
	if err = c.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: "1", SHA256: first.SHA256, State: "applied"}); err == nil {
		t.Fatal("stale ACK lowered applied revision")
	}
	if _, err = c.Heartbeat(ctx, beat); err == nil {
		t.Fatal("stale heartbeat lowered applied revision")
	}
	if err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_agents", enrolled.AgentID)
		if e != nil {
			return e
		}
		if Str(row, "applied_config_revision") != "2" || Str(row, "applied_config_sha256") != second.SHA256 {
			t.Fatal("high-water changed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Historical telemetry remains governed by its approved capture configuration.
	q, err := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "queue"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}, enrolled.AgentID, i.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	// This test has already bound the producer; use the exact stable producer in
	// the wire request to exercise historical ingestion without changing it.
	sample := sentinelLocalSample()
	sample.IdentityState = "enrolled"
	sample.AgentID = enrolled.AgentID
	sample.ProducerID = producer
	sample.CertificateSHA256 = i.CertificateSHA256
	sample.ConfigSHA256 = first.SHA256
	request := sentinel.SampleRequest{EventID: ID(), Sample: sample}
	sentinelNativeCall(t, native, host.URL, "POST", base+"/samples", request, 200)
	beat.AppliedConfigRevision, beat.AppliedConfigSHA256 = "2", second.SHA256
	if _, err = c.Heartbeat(ctx, beat); err != nil {
		t.Fatal(err)
	}
}
