package sentinel

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

const ApprovedConfigurationFormat = "aether/sentinel-approved-configuration/v1"
const MaxApprovedConfigurationBytes = 512 << 10
const configurationApprovalDomain = "aether/sentinel-configuration-approval/v1\x00"

// Approval signs a retained, approved artifact. It is not runtime attestation,
// permanent proof of current desired state, or endpoint collector health.
type ConfigurationApproval struct {
	Format       string    `json:"format"`
	Algorithm    string    `json:"algorithm"`
	IssuerSHA256 string    `json:"issuer_sha256"`
	WorkspaceID  string    `json:"workspace_id"`
	AgentID      string    `json:"agent_id"`
	AssetID      string    `json:"asset_id"`
	SourceID     string    `json:"source_id"`
	SiteID       string    `json:"site_id"`
	Revision     string    `json:"revision"`
	SHA256       string    `json:"sha256"`
	YAMLSHA256   string    `json:"yaml_sha256"`
	SignedAt     time.Time `json:"signed_at"`
	Signature    string    `json:"signature"`
}

func approvalMessage(a ConfigurationApproval) ([]byte, error) {
	if a.Format != ApprovedConfigurationFormat || !IsSHA256(a.IssuerSHA256) || !IsUUID(a.WorkspaceID) || !IsUUID(a.AgentID) || !IsUUID(a.AssetID) || !IsUUID(a.SourceID) || a.SiteID == "" || len(a.SiteID) > 128 || !positiveInteger(a.Revision) || !IsSHA256(a.SHA256) || !IsSHA256(a.YAMLSHA256) || !utcTime(a.SignedAt) {
		return nil, errors.New("sentinel_configuration_approval_metadata_invalid")
	}
	a.Signature = ""
	raw, err := json.Marshal(a)
	return append([]byte(configurationApprovalDomain), raw...), err
}
func approvalAlgorithm(key any) string {
	switch k := key.(type) {
	case ed25519.PublicKey:
		if len(k) == ed25519.PublicKeySize {
			return "ed25519"
		}
	case *rsa.PublicKey:
		if k.N != nil && k.N.BitLen() >= 2048 && k.N.BitLen() <= 4096 && k.E >= 65537 {
			return "rsa-pss-sha256"
		}
	case *ecdsa.PublicKey:
		if k.Curve != nil && (k.Curve.Params().Name == "P-256" || k.Curve.Params().Name == "P-384") {
			return "ecdsa-sha256"
		}
	}
	return ""
}
func configurationBody(r ConfigurationResponse) (Config, error) {
	cfg, hash, err := ParseManagedConfig([]byte(r.ConfigurationYAML))
	if err != nil {
		return cfg, err
	}
	if !IsUUID(r.AgentID) || hash != r.SHA256 || strconv.FormatUint(cfg.Revision, 10) != r.Revision {
		return cfg, errors.New("sentinel_configuration_hash_conflict")
	}
	return cfg, nil
}

// SignApprovedConfiguration is used by the provisioned control authority only
// after its caller has fetched the authorized approved row. It never signs arbitrary bytes.
func SignApprovedConfiguration(r ConfigurationResponse, scope EnrollmentResponse, issuer *x509.Certificate, signer crypto.Signer, now time.Time) (ConfigurationResponse, error) {
	if _, err := configurationBody(r); err != nil {
		return r, err
	}
	if issuer == nil || signer == nil || !issuer.IsCA || issuer.KeyUsage&x509.KeyUsageCertSign == 0 || now.Before(issuer.NotBefore) || !now.Before(issuer.NotAfter) || r.AgentID != scope.AgentID {
		return r, errors.New("sentinel_configuration_signing_authority_invalid")
	}
	algorithm := approvalAlgorithm(issuer.PublicKey)
	pub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil || PayloadSHA256(pub) != PayloadSHA256(issuer.RawSubjectPublicKeyInfo) || algorithm == "" {
		return r, errors.New("sentinel_configuration_signing_key_invalid")
	}
	a := ConfigurationApproval{Format: ApprovedConfigurationFormat, Algorithm: algorithm, IssuerSHA256: PayloadSHA256(issuer.Raw), WorkspaceID: scope.WorkspaceID, AgentID: r.AgentID, AssetID: scope.AssetID, SourceID: scope.SourceID, SiteID: scope.SiteID, Revision: r.Revision, SHA256: r.SHA256, YAMLSHA256: PayloadSHA256([]byte(r.ConfigurationYAML)), SignedAt: now.UTC()}
	msg, err := approvalMessage(a)
	if err != nil {
		return r, err
	}
	var opts crypto.SignerOpts = crypto.Hash(0)
	if algorithm != "ed25519" {
		h := sha256.Sum256(msg)
		msg = h[:]
		opts = crypto.SHA256
	}
	if algorithm == "rsa-pss-sha256" {
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	}
	sig, err := signer.Sign(rand.Reader, msg, opts)
	if err != nil {
		return r, errors.New("sentinel_configuration_signing_failed")
	}
	a.Signature = base64.StdEncoding.EncodeToString(sig)
	r.Approval = &a
	return r, nil
}
func VerifyApprovedConfiguration(r ConfigurationResponse, i *Identity, now time.Time) (Config, error) {
	return verifyApprovedConfiguration(r, i, now, false)
}

// Only the cache owner may admit a retained approval below renewed enrollment
// metadata: renewal reports desired configuration independently of application.
// Fresh selection retains the advertised floor; publication still checks exact
// prior bytes and increasing revisions before accepting any replacement.
func verifyApprovedConfiguration(r ConfigurationResponse, i *Identity, now time.Time, retained bool) (Config, error) {
	cfg, err := configurationBody(r)
	if err != nil {
		return cfg, err
	}
	a := r.Approval
	if i == nil || a == nil {
		return cfg, errors.New("sentinel_configuration_signed_approval_required")
	}
	s := i.Enrollment
	minimum, _ := strconv.ParseUint(s.ConfigRevision, 10, 64)
	belowFloor := cfg.Revision < minimum && (!retained || len(i.History()) < 2)
	if a.AgentID != r.AgentID || a.AgentID != s.AgentID || a.WorkspaceID != s.WorkspaceID || a.AssetID != s.AssetID || a.SourceID != s.SourceID || a.SiteID != s.SiteID || a.Revision != r.Revision || a.SHA256 != r.SHA256 || a.YAMLSHA256 != PayloadSHA256([]byte(r.ConfigurationYAML)) || belowFloor || a.SignedAt.After(now.Add(2*time.Minute)) {
		return cfg, errors.New("sentinel_configuration_approval_scope_invalid")
	}
	issuers, err := parseCertificates(s.IssuingCAPEM)
	if err != nil {
		return cfg, err
	}
	var issuer *x509.Certificate
	for _, c := range issuers {
		if PayloadSHA256(c.Raw) == a.IssuerSHA256 {
			issuer = c
		}
	}
	if issuer == nil || i.Certificate.Leaf == nil || i.Certificate.Leaf.CheckSignatureFrom(issuer) != nil || a.SignedAt.Before(issuer.NotBefore) || !a.SignedAt.Before(issuer.NotAfter) || now.Before(issuer.NotBefore) || !now.Before(issuer.NotAfter) || a.Algorithm == "" || a.Algorithm != approvalAlgorithm(issuer.PublicKey) {
		return cfg, errors.New("sentinel_configuration_approval_issuer_invalid")
	}
	msg, err := approvalMessage(*a)
	if err != nil {
		return cfg, err
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(a.Signature)
	if err != nil || len(sig) == 0 || len(sig) > 512 || base64.StdEncoding.EncodeToString(sig) != a.Signature {
		return cfg, errors.New("sentinel_configuration_approval_signature_invalid")
	}
	h := sha256.Sum256(msg)
	valid := false
	switch k := issuer.PublicKey.(type) {
	case ed25519.PublicKey:
		valid = ed25519.Verify(k, msg, sig)
	case *rsa.PublicKey:
		valid = rsa.VerifyPSS(k, crypto.SHA256, h[:], sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}) == nil
	case *ecdsa.PublicKey:
		valid = ecdsa.VerifyASN1(k, h[:], sig)
	}
	if !valid {
		return cfg, errors.New("sentinel_configuration_approval_signature_invalid")
	}
	return cfg, nil
}
func approvedConfigurationBytes(r ConfigurationResponse) ([]byte, error) {
	raw, err := json.Marshal(r)
	if err == nil && len(raw) > MaxApprovedConfigurationBytes {
		err = errors.New("sentinel_configuration_envelope_byte_limit")
	}
	return raw, err
}
