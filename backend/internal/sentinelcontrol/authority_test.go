package sentinelcontrol

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func TestLongLivedCAIssuanceAcceptedByEndpoint(t *testing.T) {
	const agent = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const workspace = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	now := time.Now().UTC().Truncate(time.Second)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(365 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "ca.key")
	caPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	if err = os.WriteFile(certPath, []byte(caPEM), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := LoadAuthority(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	_, clientKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, clientKey)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := x509.ParseCertificateRequest(csrDER)
	issued, leaf, err := a.Issue(csr, agent, workspace, now)
	if err != nil {
		t.Fatal(err)
	}
	if leaf.NotAfter.Sub(leaf.NotBefore) > 30*24*time.Hour {
		t.Fatalf("issuer exceeded endpoint validity bound: %s", leaf.NotAfter.Sub(leaf.NotBefore))
	}
	privateDER, _ := x509.MarshalPKCS8PrivateKey(clientKey)
	identityDir := filepath.Join(dir, "identity")
	if err = os.Mkdir(identityDir, 0700); err != nil {
		t.Fatal(err)
	}
	response := sentinel.EnrollmentResponse{AgentID: agent, WorkspaceID: workspace, SiteID: "fixture", AssetID: agent, SourceID: workspace, CertificatePEM: issued, IssuingCAPEM: caPEM, ExpiresAt: leaf.NotAfter, ConfigRevision: "1", ConfigSHA256: strings.Repeat("c", 64)}
	bundle, _ := json.Marshal(map[string]any{"format": 1, "origin": "https://localhost:9443", "private_key_pem": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})), "enrollment": response})
	if err = os.WriteFile(filepath.Join(identityDir, "identity.json"), bundle, 0600); err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(sentinel.ControlPlaneConfig{Origin: "https://localhost:9443", AllowedHosts: []string{"localhost"}, WorkspaceID: workspace, ServerCAFile: certPath, IdentityDirectory: identityDir, RequestTimeout: sentinel.Duration(3 * time.Second), MaxBytesPerSecond: 1 << 20})
	if err != nil {
		t.Fatal("issued identity rejected by endpoint", err)
	}
	identity.Close()
}
