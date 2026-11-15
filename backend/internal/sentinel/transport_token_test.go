package sentinel

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransportTokenPrivateImmutableFileAndStrictReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens", "token")
	digest, err := GenerateTransportToken(path)
	if err != nil {
		t.Fatal(err)
	}
	token, err := readTransportToken(path)
	if err != nil || !IsSHA256(token) || digest != PayloadSHA256([]byte(token)) {
		t.Fatal("token fingerprint", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("token permissions", err)
	}
	if _, err = GenerateTransportToken(path); err == nil {
		t.Fatal("token overwritten")
	}
	if current, err := readTransportToken(path); err != nil || current != token {
		t.Fatal("existing token changed", err)
	}
	link := filepath.Join(t.TempDir(), "symlink")
	os.Symlink(path, link)
	if _, err = readTransportToken(link); err == nil {
		t.Fatal("token symlink accepted")
	}
	os.Chmod(path, 0644)
	if _, err = readTransportToken(path); err == nil {
		t.Fatal("public token accepted")
	}
	os.Chmod(path, 0600)
	for _, bad := range []string{token + "\r\n", token + " ", token + "\n\n", strings.ToUpper(token), ""} {
		os.WriteFile(path, []byte(bad), 0600)
		if _, err = readTransportToken(path); err == nil {
			t.Fatal("malformed token accepted")
		}
	}
}

func TestTokenActivationProofBindsNewKeyAndEveryScopeField(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	agent, _ := newUUID()
	ws, _ := newUUID()
	requestID, _ := newUUID()
	i := &Identity{Enrollment: EnrollmentResponse{AgentID: agent, WorkspaceID: ws}, CertificateSHA256: strings.Repeat("a", 64), Certificate: tls.Certificate{PrivateKey: key}}
	r := RenewalActivation{ProtocolVersion: 1, RequestID: requestID, PreviousSHA256: strings.Repeat("b", 64)}
	signed, err := SignTokenActivation(r, i)
	if err != nil {
		t.Fatal(err)
	}
	if err = VerifyTokenActivation(signed, ws, agent, i.CertificateSHA256, pub); err != nil {
		t.Fatal(err)
	}
	other, _ := newUUID()
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	for _, check := range []struct {
		ws, agent, fp string
		r             RenewalActivation
		key           any
	}{
		{other, agent, i.CertificateSHA256, signed, pub}, {ws, other, i.CertificateSHA256, signed, pub}, {ws, agent, strings.Repeat("c", 64), signed, pub},
		{ws, agent, i.CertificateSHA256, r, pub}, {ws, agent, i.CertificateSHA256, signed, otherPub},
	} {
		if VerifyTokenActivation(check.r, check.ws, check.agent, check.fp, check.key) == nil {
			t.Fatal("foreign/missing proof accepted")
		}
	}
	for _, change := range []func(*RenewalActivation){func(r *RenewalActivation) { r.RequestID = other }, func(r *RenewalActivation) { r.PreviousSHA256 = strings.Repeat("d", 64) }, func(r *RenewalActivation) { r.ProtocolVersion = 2 }, func(r *RenewalActivation) { r.KeyProof = strings.Repeat("A", 88) }} {
		bad := signed
		change(&bad)
		if VerifyTokenActivation(bad, ws, agent, i.CertificateSHA256, pub) == nil {
			t.Fatal("changed proof accepted")
		}
	}
}

func TestTokenAuthenticationConfigRemainsEndpointOwned(t *testing.T) {
	c := ControlPlaneConfig{Origin: "https://localhost:9443", AllowedHosts: []string{"localhost"}, WorkspaceID: "10000000-0000-4000-8000-000000000001", ServerCAFile: "/private/ca.pem", IdentityDirectory: "/private/identity", RequestTimeout: Duration(1e9), MaxBytesPerSecond: 1024}
	if c.Validate() != nil || c.AuthenticationMode() != "mtls" {
		t.Fatal("default changed")
	}
	c.Authentication = "token"
	c.TokenFile = "/private/token"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*ControlPlaneConfig){func(c *ControlPlaneConfig) { c.Origin = "http://localhost:9443" }, func(c *ControlPlaneConfig) { c.Authentication = "optional" }, func(c *ControlPlaneConfig) { c.TokenFile = "relative" }, func(c *ControlPlaneConfig) { c.TokenFile = "/private/identity/token" }, func(c *ControlPlaneConfig) { c.Authentication = "mtls" }} {
		bad := c
		change(&bad)
		if bad.Validate() == nil {
			t.Fatal("unsafe local config accepted")
		}
	}
	raw := []byte("schema_version: 1\nrevision: 1\nsystem: {enabled: true}\ncontrol_plane:\n  authentication: token\n  token_file: /private/token\n  origin: https://localhost:9443\n  allowed_hosts: [localhost]\n  workspace_id: " + c.WorkspaceID + "\n  server_ca_file: /private/ca.pem\n  identity_directory: /private/identity\n  request_timeout: 1s\n  max_bytes_per_second: 1024\nqueue: {directory: /private/queue, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n")
	_, hash, err := ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	_, managedHash, err := ParseManagedConfig([]byte("schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n"))
	if err != nil || hash != managedHash {
		t.Fatal("local authentication changed managed hash", err)
	}
	if _, _, err = ParseManagedConfig(raw); err == nil {
		t.Fatal("managed token override allowed")
	}
}
