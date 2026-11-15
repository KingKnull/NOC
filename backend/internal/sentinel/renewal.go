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
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"
)

const MaxCertificateHistory = 64

type pendingRenewal struct {
	Format        int                        `json:"format"`
	Origin        string                     `json:"origin"`
	AgentID       string                     `json:"agent_id"`
	WorkspaceID   string                     `json:"workspace_id"`
	PrivateKeyPEM string                     `json:"private_key_pem"`
	Request       RenewalRequest             `json:"request"`
	Issuance      *RenewalResponse           `json:"issuance,omitempty"`
	Activation    *RenewalActivationResponse `json:"activation,omitempty"`
}

func validCertificateHistory(history []string, current string) bool {
	if len(history) < 1 || len(history) > MaxCertificateHistory || history[len(history)-1] != current {
		return false
	}
	seen := map[string]bool{}
	for _, hash := range history {
		if !IsSHA256(hash) || seen[hash] {
			return false
		}
		seen[hash] = true
	}
	return true
}
func historyExtends(prior, next []string) bool {
	return len(prior) <= len(next) && slices.Equal(prior, next[:len(prior)])
}
func (i *Identity) History() []string {
	if len(i.CaptureCertificates) == 0 {
		return []string{i.CertificateSHA256}
	}
	return append([]string(nil), i.CaptureCertificates...)
}
func (i *Identity) AcceptsCapture(hash string) bool { return slices.Contains(i.History(), hash) }
func (i *Identity) Generation() string              { return strconv.Itoa(len(i.History())) }
func (i *Identity) RenewalDue(now time.Time) bool {
	if i.Certificate.Leaf == nil || !i.Current() || len(i.History()) >= MaxCertificateHistory || !i.RenewedAt.IsZero() && now.Before(i.RenewedAt.Add(time.Hour)) {
		return false
	}
	leaf := i.Certificate.Leaf
	// A CA nearing expiry cannot extend endpoint validity. Report expiry rather
	// than churn a bounded lifetime history with equivalent certificates.
	issuers, err := parseCertificates(i.Enrollment.IssuingCAPEM)
	if err != nil {
		return false
	}
	extendable := false
	for _, issuer := range issuers {
		if issuer.NotAfter.After(leaf.NotAfter) {
			extendable = true
		}
	}
	if !extendable {
		return false
	}
	window := min(7*24*time.Hour, leaf.NotAfter.Sub(leaf.NotBefore)/3)
	return !now.Before(leaf.NotAfter.Add(-window))
}

type RenewalHealth struct {
	State                string    `json:"state"`
	Generation           string    `json:"generation"`
	CertificateExpiresAt time.Time `json:"certificate_expires_at"`
}

func (h RenewalHealth) Validate() error {
	n, err := strconv.Atoi(h.Generation)
	if err != nil || n < 1 || n > MaxCertificateHistory || strconv.Itoa(n) != h.Generation || !utcTime(h.CertificateExpiresAt) {
		return errors.New("sentinel_renewal_health_invalid")
	}
	switch h.State {
	case "current", "due", "pending", "failed", "expired", "ca_expiry", "capacity":
		return nil
	}
	return errors.New("sentinel_renewal_health_invalid")
}
func readRenewal(dir *os.File) (pendingRenewal, error) {
	var p pendingRenewal
	raw, err := readPrivateAt(dir, "renewal.json", 128<<10)
	if err == nil {
		err = DecodeStrictJSON(raw, &p, 128<<10)
	}
	return p, err
}
func (p pendingRenewal) validate(c ControlPlaneConfig, i *Identity) error {
	if p.Format != 1 || p.Origin != c.Origin || p.WorkspaceID != c.WorkspaceID || p.AgentID != i.Enrollment.AgentID || p.Request.ProtocolVersion != ProtocolVersion || !IsUUID(p.Request.RequestID) || !IsSHA256(p.Request.PreviousSHA256) {
		return errors.New("sentinel_renewal_intent_invalid")
	}
	block, rest := pem.Decode([]byte(p.Request.CSRPEM))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("sentinel_renewal_csr_invalid")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil {
		return errors.New("sentinel_renewal_csr_invalid")
	}
	block, rest = pem.Decode([]byte(p.PrivateKeyPEM))
	if block == nil || block.Type != "PRIVATE KEY" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("sentinel_renewal_key_invalid")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := key.(ed25519.PrivateKey)
	if err != nil || !ok || len(private) != ed25519.PrivateKeySize {
		return errors.New("sentinel_renewal_key_invalid")
	}
	pub, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil || !bytes.Equal(pub, csr.RawSubjectPublicKeyInfo) {
		return errors.New("sentinel_renewal_key_csr_conflict")
	}
	if p.Request.PreviousSHA256 == i.CertificateSHA256 && bytes.Equal(csr.RawSubjectPublicKeyInfo, i.Certificate.Leaf.RawSubjectPublicKeyInfo) || p.Activation != nil && p.Issuance == nil {
		return errors.New("sentinel_renewal_transition_invalid")
	}
	return nil
}
func (p pendingRenewal) candidate(c ControlPlaneConfig, i *Identity) (*Identity, identityBundle, error) {
	var empty identityBundle
	if err := p.validate(c, i); err != nil {
		return nil, empty, err
	}
	r := p.Issuance
	if r == nil || r.RequestID != p.Request.RequestID || r.PreviousSHA256 != p.Request.PreviousSHA256 || r.State != "pending" || r.Generation != strconv.Itoa(len(r.CaptureCertificates)) || len(r.CaptureCertificates) < 2 || r.Identity.AgentID != i.Enrollment.AgentID || r.Identity.AssetID != i.Enrollment.AssetID || r.Identity.SourceID != i.Enrollment.SourceID || r.Identity.SiteID != i.Enrollment.SiteID || r.Identity.IssuingCAPEM != i.Enrollment.IssuingCAPEM {
		return nil, empty, errors.New("sentinel_renewal_issuance_invalid")
	}
	bundle := identityBundle{Format: 2, Origin: c.Origin, PrivateKeyPEM: p.PrivateKeyPEM, Enrollment: r.Identity, CaptureCertificates: r.CaptureCertificates, RenewedAt: time.Now().UTC()}
	next, err := validateIdentity(bundle, c.WorkspaceID)
	if err != nil {
		return nil, empty, err
	}
	if next.CertificateSHA256 == p.Request.PreviousSHA256 || r.CaptureCertificates[len(r.CaptureCertificates)-2] != p.Request.PreviousSHA256 {
		return nil, empty, errors.New("sentinel_renewal_previous_identity_conflict")
	}
	if i.CertificateSHA256 == p.Request.PreviousSHA256 {
		if len(r.CaptureCertificates) != len(i.History())+1 || !historyExtends(i.History(), r.CaptureCertificates) {
			return nil, empty, errors.New("sentinel_renewal_history_conflict")
		}
	} else if i.CertificateSHA256 != next.CertificateSHA256 || !slices.Equal(i.History(), next.History()) {
		return nil, empty, errors.New("sentinel_renewal_manifest_conflict")
	}
	if p.Activation != nil {
		if err = p.validateActivation(next); err != nil {
			return nil, empty, err
		}
	}
	return next, bundle, nil
}
func loadPendingRenewalIdentity(dir *os.File, bundle identityBundle, c ControlPlaneConfig) (*Identity, error) {
	certs, err := parseCertificates(bundle.Enrollment.CertificatePEM)
	if err != nil {
		return nil, err
	}
	i, err := validateIdentityAt(bundle, c.WorkspaceID, certs[0].NotBefore)
	if err != nil {
		return nil, err
	}
	p, err := readRenewal(dir)
	if err != nil || p.Request.PreviousSHA256 != i.CertificateSHA256 {
		return nil, errors.New("sentinel_expired_identity_requires_recovery")
	}
	if _, _, err = p.candidate(c, i); err != nil {
		return nil, err
	}
	return i, nil
}

// Renew must run with collection and delivery quiesced. The durable manifest is
// the sole credential commit; queues reconcile metadata from its history later.
// Without force, only an already-persisted transition is reconciled.
func (c *Client) Renew(ctx context.Context, force bool) (bool, error) {
	i := c.identity
	if i == nil || i.directory == nil {
		return false, errors.New("sentinel_locked_identity_required")
	}
	entries, err := inspectIdentityDirectory(i.directory, i.lock)
	if err != nil {
		return false, err
	}
	if hasConfigurationCandidate(entries) {
		if force || entries["renewal.json"] {
			return false, ErrQueueIntegrity
		}
		_, err := inspectConfigurationCache(c.config, i)
		return false, err
	}
	if _, err := renewalWriterBasis(i.directory, i.lock, c.config, i); err != nil {
		return false, err
	}
	p, err := readRenewal(i.directory)
	if errors.Is(err, syscall.ENOENT) {
		if !force {
			return false, nil
		}
		if !i.Current() || len(i.History()) >= MaxCertificateHistory {
			return false, errors.New("sentinel_renewal_identity_unavailable")
		}
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return false, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return false, err
		}
		csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
		if err != nil {
			return false, err
		}
		requestID, err := newUUID()
		if err != nil {
			return false, err
		}
		p = pendingRenewal{Format: 1, Origin: c.config.Origin, AgentID: i.Enrollment.AgentID, WorkspaceID: c.config.WorkspaceID, PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), Request: RenewalRequest{ProtocolVersion: ProtocolVersion, RequestID: requestID, PreviousSHA256: i.CertificateSHA256, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))}}
		if err = saveRenewal(i.directory, c.config, i, p, false); err != nil {
			return false, err
		}
	} else if err != nil {
		return false, err
	}
	if err = p.validate(c.config, i); err != nil {
		return false, err
	}
	if p.Issuance == nil {
		if p.Request.PreviousSHA256 != i.CertificateSHA256 {
			return false, errors.New("sentinel_renewal_intent_conflict")
		}
		raw, err := json.Marshal(p.Request)
		if err != nil {
			return false, err
		}
		var response RenewalResponse
		if err = c.request(ctx, "POST", c.agentPath()+"/certificates/renew", "", raw, &response, 128<<10); err != nil {
			return false, err
		}
		p.Issuance = &response
		if _, _, err = p.candidate(c.config, i); err != nil {
			return false, err
		}
		if err = saveRenewal(i.directory, c.config, i, p, true); err != nil {
			return false, err
		}
	}
	next, bundle, err := p.candidate(c.config, i)
	if err != nil {
		return false, err
	}
	activation, err := newClient(c.config, next)
	if err != nil {
		return false, err
	}
	defer activation.Close()
	activationRequest := RenewalActivation{ProtocolVersion: ProtocolVersion, RequestID: p.Request.RequestID, PreviousSHA256: p.Request.PreviousSHA256}
	if c.config.AuthenticationMode() == "token" {
		activationRequest, err = SignTokenActivation(activationRequest, next)
		if err != nil {
			return false, err
		}
	}
	raw, err := json.Marshal(activationRequest)
	if err != nil {
		return false, err
	}
	var ack RenewalActivationResponse
	if err = activation.request(ctx, "POST", activation.agentPath()+"/certificates/activate", "", raw, &ack, 16<<10); err != nil {
		return false, err
	}
	if ack.RequestID != p.Request.RequestID || ack.AgentID != i.Enrollment.AgentID || ack.Generation != next.Generation() || ack.CertificateSHA256 != next.CertificateSHA256 || ack.State != "active" {
		return false, errors.New("sentinel_renewal_activation_unconfirmed")
	}
	if p.Activation == nil {
		p.Activation = &ack
		if err = saveRenewal(i.directory, c.config, i, p, true); err != nil {
			return false, err
		}
	} else if *p.Activation != ack {
		return false, errors.New("sentinel_renewal_activation_record_conflict")
	}
	changed := i.CertificateSHA256 != next.CertificateSHA256
	if changed {
		if err = saveActivatedIdentity(i.directory, c.config, i, p, bundle); err != nil {
			return false, err
		}
		i.Enrollment, i.Certificate, i.CertificateSHA256, i.CaptureCertificates, i.RenewedAt = next.Enrollment, next.Certificate, next.CertificateSHA256, next.History(), bundle.RenewedAt
		transport, err := newClient(c.config, i)
		if err != nil {
			return true, err
		}
		c.Close()
		c.transport, c.http = transport.transport, transport.http
	}
	if err = syscall.Unlinkat(int(i.directory.Fd()), "renewal.json"); err != nil {
		return changed, err
	}
	return changed, i.directory.Sync()
}
