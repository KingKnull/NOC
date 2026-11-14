package sentinel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOutboxCertificateRenewalMetadataPreservesEncryptedBacklog(t *testing.T) {
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	p, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	producer := q.ProducerID()
	key := append([]byte(nil), q.state.Key...)
	encrypted, err := os.ReadFile(filepath.Join(cfg.Directory, p.name))
	if err != nil {
		t.Fatal(err)
	}
	q.Close()
	nextHash := strings.Repeat("d", 64)
	if changed, err := OpenOutbox(cfg, testAgent, nextHash); !errors.Is(err, ErrQueueIntegrity) {
		if changed != nil {
			changed.Close()
		}
		t.Fatal("unproven certificate replacement accepted", err)
	}
	q, err = OpenOutboxWithHistory(cfg, testAgent, nextHash, []string{testFingerprint, nextHash})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	if q.state.Format != 2 || !bytes.Equal(key, q.state.Key) || q.ProducerID() != producer || !bytes.Equal(p.Canonical, replay.Canonical) || p.SHA256 != replay.SHA256 {
		t.Fatal("renewal rewrote durable stream/provenance")
	}
	after, _ := os.ReadFile(filepath.Join(cfg.Directory, p.name))
	if !bytes.Equal(encrypted, after) {
		t.Fatal("encrypted original rewritten")
	}
	newEvent, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil || newEvent.Sample.CertificateSHA256 != nextHash || newEvent.Sample.Sequence != "2" {
		t.Fatal("new capture identity/sequence wrong", err)
	}
	q.Close()
	for _, history := range [][]string{{nextHash}, {nextHash, testFingerprint}, {testFingerprint, nextHash, nextHash}} {
		bad, err := OpenOutboxWithHistory(cfg, testAgent, history[len(history)-1], history)
		if err == nil {
			bad.Close()
			t.Fatal("divergent/downgraded history accepted")
		}
	}
	q, err = OpenOutboxWithHistory(cfg, testAgent, nextHash, []string{testFingerprint, nextHash})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if q.Stats().Events != 2 {
		t.Fatal("negative history erased queued events")
	}
	if err = q.Acknowledge(replay, acceptedReceipt(replay)); err != nil {
		t.Fatal(err)
	}
	next, err := q.Next()
	if err != nil || next.Request.EventID != newEvent.EventID {
		t.Fatal("old receipt deleted wrong item", err)
	}
}

func TestExpiredIdentityLoadsOnlyForValidDurablePendingRenewal(t *testing.T) {
	f := newTLSFixture(t)
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.config.IdentityDirectory, "identity.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var bundle identityBundle
	if DecodeStrictJSON(raw, &bundle, 64<<10) != nil {
		t.Fatal("fixture identity invalid")
	}
	block, _ := pem.Decode([]byte(bundle.PrivateKeyPEM))
	private, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	agentURI, _ := url.Parse(AgentURI(bundle.Enrollment.AgentID))
	wsURI, _ := url.Parse(WorkspaceURI(testWorkspace))
	issue := func(key ed25519.PrivateKey, serial int64, before, after time.Time) (*x509.Certificate, string) {
		t.Helper()
		template := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: before, NotAfter: after, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, URIs: []*url.URL{agentURI, wsURI}}
		der, err := x509.CreateCertificate(rand.Reader, template, f.ca, key.Public(), f.key)
		if err != nil {
			t.Fatal(err)
		}
		leaf, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return leaf, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	now := time.Now().UTC().Truncate(time.Second)
	oldLeaf, oldPEM := issue(private.(ed25519.PrivateKey), 80, now.Add(-30*time.Minute), now.Add(-time.Second))
	bundle.Enrollment.CertificatePEM, bundle.Enrollment.ExpiresAt = oldPEM, oldLeaf.NotAfter
	raw, _ = json.Marshal(bundle)
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if identity, err := LoadIdentity(f.config); err == nil {
		identity.Close()
		t.Fatal("expired identity loaded without pending issuance")
	}
	_, newKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	newLeaf, newPEM := issue(newKey, 81, now.Add(-time.Minute), now.Add(time.Hour))
	keyDER, _ := x509.MarshalPKCS8PrivateKey(newKey)
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, newKey)
	if err != nil {
		t.Fatal(err)
	}
	renewed := bundle.Enrollment
	renewed.CertificatePEM, renewed.ExpiresAt = newPEM, newLeaf.NotAfter
	oldHash, newHash := PayloadSHA256(oldLeaf.Raw), PayloadSHA256(newLeaf.Raw)
	p := pendingRenewal{Format: 1, Origin: f.config.Origin, AgentID: renewed.AgentID, WorkspaceID: testWorkspace, PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})), Request: RenewalRequest{ProtocolVersion: ProtocolVersion, RequestID: testSource, PreviousSHA256: oldHash, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER}))}, Issuance: &RenewalResponse{RequestID: testSource, PreviousSHA256: oldHash, Generation: "2", State: "pending", CaptureCertificates: []string{oldHash, newHash}, Identity: renewed}}
	write := func(p pendingRenewal) {
		t.Helper()
		raw, _ := json.Marshal(p)
		if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "renewal.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(p)
	identity, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal("durable valid issuance cannot reconcile expired prior identity", err)
	}
	if identity.Current() {
		t.Fatal("historical load granted expired identity authority")
	}
	client, err := NewClient(f.config, identity)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = client.Configuration(context.Background()); err == nil || err.Error() != "sentinel_identity_expired" {
		t.Fatal("expired identity issued ordinary request", err)
	}
	client.Close()
	identity.Close()
	for _, mutate := range []func(*pendingRenewal){func(p *pendingRenewal) { p.AgentID = testAsset }, func(p *pendingRenewal) { p.Request.PreviousSHA256 = strings.Repeat("f", 64) }, func(p *pendingRenewal) { p.Issuance = nil }, func(p *pendingRenewal) { p.PrivateKeyPEM = bundle.PrivateKeyPEM }} {
		bad := p
		mutate(&bad)
		write(bad)
		if identity, err := LoadIdentity(f.config); err == nil {
			identity.Close()
			t.Fatal("invalid pending granted expired recovery")
		}
	}
	p.Issuance = nil
	write(p)
	intent, err := InspectRenewalRecovery(f.config)
	if err != nil || intent.RequestID != p.Request.RequestID || intent.PreviousSHA256 != oldHash || intent.CSRSHA256 != PayloadSHA256(csrDER) {
		t.Fatal("retained public recovery request invalid", err)
	}
	pendingPath := filepath.Join(f.config.IdentityDirectory, "renewal.json")
	before, _ := os.ReadFile(pendingPath)
	file := filepath.Join(t.TempDir(), "issuance.json")
	response := RenewalResponse{RequestID: testSource, PreviousSHA256: oldHash, Generation: "2", State: "pending", CaptureCertificates: []string{oldHash, newHash}, Identity: renewed}
	for _, mutate := range []func(*RenewalResponse){
		func(r *RenewalResponse) { r.RequestID = testAsset },
		func(r *RenewalResponse) { r.PreviousSHA256 = strings.Repeat("f", 64) },
		func(r *RenewalResponse) { r.Generation = "3" },
		func(r *RenewalResponse) { r.Identity.AssetID = testSource },
		func(r *RenewalResponse) { r.Identity.IssuingCAPEM = "untrusted" },
		func(r *RenewalResponse) { r.Identity.CertificatePEM = oldPEM },
	} {
		bad := response
		mutate(&bad)
		raw, _ := json.Marshal(bad)
		if err = os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = RecoverRenewal(context.Background(), f.config, file); err == nil {
			t.Fatal("invalid recovery import accepted")
		}
		after, _ := os.ReadFile(pendingPath)
		if !bytes.Equal(before, after) {
			t.Fatal("invalid import mutated intent")
		}
	}
	raw, _ = json.Marshal(response)
	if err = os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err = os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, file} {
		if path == file {
			if err = os.Chmod(file, 0644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = RecoverRenewal(context.Background(), f.config, path); err == nil {
			t.Fatal("unsafe import file accepted")
		}
	}
	if err = os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	dir, lock, err := lockedDirectory(f.config.IdentityDirectory, "instance.lock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = InspectRenewalRecovery(f.config); !errors.Is(err, ErrInstanceActive) {
		t.Fatal("recovery bypassed active identity lock", err)
	}
	lock.Close()
	dir.Close()
	// This fixture has no activation endpoint: the valid import persists, then
	// normal activation fails without claiming a new local current certificate.
	if _, err = RecoverRenewal(context.Background(), f.config, file); err == nil {
		t.Fatal("unimplemented fixture activation reported recovery")
	}
	identity, err = LoadIdentity(f.config)
	if err != nil {
		t.Fatal("validated import was not durable after failed activation", err)
	}
	identity.Close()
}
