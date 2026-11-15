// Package sentinelcontrol contains the provisioned native endpoint trust and
// exact encrypted original boundary. It grants no operator or database authority.
package sentinelcontrol

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/url"
	"os"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinel"
)

type Authority struct {
	Certificate *x509.Certificate
	PEM         string
	signer      crypto.Signer
	roots       *x509.CertPool
}

func protectedRead(path string, private bool) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("sentinel_provisioned_file_unavailable")
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > 64<<10 || before.Mode().Perm()&0022 != 0 || private && before.Mode().Perm()&0077 != 0 {
		return nil, errors.New("sentinel_provisioned_file_unsafe")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 64<<10+1))
	after, e := f.Stat()
	if err != nil || e != nil || len(raw) != int(before.Size()) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("sentinel_provisioned_file_changed")
	}
	return raw, nil
}

// LoadAuthority requires an independently provisioned CA and private PKCS8 key.
// The application never manufactures a CA on startup.
func LoadAuthority(certFile, keyFile string) (*Authority, error) {
	raw, err := protectedRead(certFile, false)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("sentinel_ca_pem_invalid")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	now := time.Now()
	if err != nil || !cert.IsCA || !cert.BasicConstraintsValid || cert.KeyUsage&x509.KeyUsageCertSign == 0 || now.Before(cert.NotBefore) || !now.Before(cert.NotAfter) {
		return nil, errors.New("sentinel_ca_invalid_or_expired")
	}
	keyRaw, err := protectedRead(keyFile, true)
	if err != nil {
		return nil, err
	}
	keyBlock, rest := pem.Decode(keyRaw)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("sentinel_ca_key_invalid")
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, errors.New("sentinel_ca_key_invalid")
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, errors.New("sentinel_ca_key_invalid")
	}
	pub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil || !bytes.Equal(pub, cert.RawSubjectPublicKeyInfo) || !strongKey(signer.Public()) {
		return nil, errors.New("sentinel_ca_key_mismatch_or_weak")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return &Authority{cert, string(raw), signer, roots}, nil
}

func strongKey(key any) bool {
	switch k := key.(type) {
	case ed25519.PublicKey:
		return len(k) == ed25519.PublicKeySize
	case *ecdsa.PublicKey:
		return k.Curve != nil && (k.Curve.Params().Name == "P-256" || k.Curve.Params().Name == "P-384")
	case *rsa.PublicKey:
		return k.N.BitLen() >= 2048 && k.N.BitLen() <= 4096 && k.E >= 65537
	}
	return false
}

func ParseCSR(raw string) (*x509.CertificateRequest, error) {
	if len(raw) < 1 || len(raw) > 16<<10 {
		return nil, errors.New("sentinel_csr_limit")
	}
	block, rest := pem.Decode([]byte(raw))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("sentinel_csr_invalid")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil || !strongKey(csr.PublicKey) {
		return nil, errors.New("sentinel_csr_signature_or_key_invalid")
	}
	return csr, nil
}

func (a *Authority) Issue(csr *x509.CertificateRequest, agent, workspace string, now time.Time) (string, *x509.Certificate, error) {
	if !sentinel.IsUUID(agent) || !sentinel.IsUUID(workspace) || csr == nil || csr.CheckSignature() != nil || !strongKey(csr.PublicKey) || now.Before(a.Certificate.NotBefore) || !now.Before(a.Certificate.NotAfter) {
		return "", nil, errors.New("sentinel_issuance_authority_invalid")
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 159))
	if err != nil {
		return "", nil, err
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	notBefore := now.Add(-time.Minute)
	if notBefore.Before(a.Certificate.NotBefore) {
		notBefore = a.Certificate.NotBefore
	}
	// The endpoint bounds the complete validity interval, including backdating.
	expiry := notBefore.Add(30 * 24 * time.Hour)
	if expiry.After(a.Certificate.NotAfter) {
		expiry = a.Certificate.NotAfter
	}
	agentURI, _ := url.Parse(sentinel.AgentURI(agent))
	wsURI, _ := url.Parse(sentinel.WorkspaceURI(workspace))
	template := &x509.Certificate{SerialNumber: serial, NotBefore: notBefore, NotAfter: expiry, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, BasicConstraintsValid: true, URIs: []*url.URL{agentURI, wsURI}}
	der, err := x509.CreateCertificate(rand.Reader, template, a.Certificate, csr.PublicKey, a.signer)
	if err != nil {
		return "", nil, errors.New("sentinel_certificate_issuance_failed")
	}
	cert, err := x509.ParseCertificate(der)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), cert, err
}

func (a *Authority) TLSConfig() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: a.roots}
}

// Verify rechecks the presented certificate against configured native trust,
// even on a listener with broader TLS roots. Forwarded headers are irrelevant.
func (a *Authority) Verify(state *tls.ConnectionState, agent, workspace string, now time.Time) (string, error) {
	if state == nil || len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 || state.Version < tls.VersionTLS13 {
		return "", errors.New("sentinel_verified_native_tls_required")
	}
	leaf := state.PeerCertificates[0]
	intermediates := x509.NewCertPool()
	for _, cert := range state.PeerCertificates[1:] {
		intermediates.AddCert(cert)
	}
	return a.verifyCertificate(leaf, intermediates, agent, workspace, now)
}

// VerifyRetainedCertificate grants no key-possession proof by itself. Token
// activation separately verifies a signature made by this certificate's key.
func (a *Authority) VerifyRetainedCertificate(raw, agent, workspace string, now time.Time) (*x509.Certificate, string, error) {
	if len(raw) > 32<<10 {
		return nil, "", errors.New("sentinel_certificate_byte_limit")
	}
	block, rest := pem.Decode([]byte(raw))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, "", errors.New("sentinel_certificate_pem_invalid")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, "", err
	}
	fingerprint, err := a.verifyCertificate(leaf, x509.NewCertPool(), agent, workspace, now)
	return leaf, fingerprint, err
}

func (a *Authority) verifyCertificate(leaf *x509.Certificate, intermediates *x509.CertPool, agent, workspace string, now time.Time) (string, error) {
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: a.roots, Intermediates: intermediates, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return "", errors.New("sentinel_client_chain_invalid")
	}
	if len(leaf.URIs) != 2 || len(leaf.DNSNames) != 0 || len(leaf.IPAddresses) != 0 || len(leaf.EmailAddresses) != 0 {
		return "", errors.New("sentinel_client_identity_invalid")
	}
	seen := map[string]bool{}
	for _, uri := range leaf.URIs {
		seen[uri.String()] = true
	}
	if !seen[sentinel.AgentURI(agent)] || !seen[sentinel.WorkspaceURI(workspace)] {
		return "", errors.New("sentinel_client_scope_invalid")
	}
	return sentinel.PayloadSHA256(leaf.Raw), nil
}

// ApproveConfiguration signs only the domain-separated native configuration artifact.
// The handler must first authorize current mTLS scope and retrieve an approved row.
func (a *Authority) ApproveConfiguration(r sentinel.ConfigurationResponse, scope sentinel.EnrollmentResponse, now time.Time) (sentinel.ConfigurationResponse, error) {
	return sentinel.SignApprovedConfiguration(r, scope, a.Certificate, a.signer, now)
}
