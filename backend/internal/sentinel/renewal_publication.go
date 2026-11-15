package sentinel

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"slices"
	"strings"

	"noc.local/platform/internal/spoolpublish"
)

func hasIdentityCandidate(entries map[string]bool) bool {
	for name := range entries {
		if strings.HasPrefix(name, spoolpublish.Prefix) {
			return true
		}
	}
	return false
}

// The retained next key authorizes only this local transition. Neither this
// derivation nor a local activation receipt attests a compromised endpoint.
func (p pendingRenewal) publicationAuthority(c ControlPlaneConfig, i *Identity) ([]byte, string, error) {
	if err := p.validate(c, i); err != nil {
		return nil, "", err
	}
	block, _ := pem.Decode([]byte(p.PrivateKeyPEM))
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)
	if err != nil || !ok || len(key) != ed25519.PrivateKeySize {
		return nil, "", ErrQueueIntegrity
	}
	digest := sha256.Sum256(append([]byte("aether/sentinel-renewal-publication-key/v1\x00"), key.Seed()...))
	binding := "sentinel-renewal/v1/" + PayloadSHA256([]byte(c.Origin)) + "/" + c.WorkspaceID + "/" + p.AgentID + "/" + p.Request.RequestID + "/" + p.Request.PreviousSHA256 + "/" + PayloadSHA256([]byte(p.Request.CSRPEM))
	return digest[:], binding, nil
}

func historicalIdentity(bundle identityBundle, c ControlPlaneConfig) (*Identity, error) {
	if bundle.Origin != c.Origin {
		return nil, ErrQueueIntegrity
	}
	certs, err := parseCertificates(bundle.Enrollment.CertificatePEM)
	if err != nil {
		return nil, err
	}
	return validateIdentityAt(bundle, c.WorkspaceID, certs[0].NotBefore)
}

func (p pendingRenewal) validateActivation(next *Identity) error {
	a := p.Activation
	if a == nil || a.RequestID != p.Request.RequestID || a.AgentID != p.AgentID || a.Generation != next.Generation() || a.CertificateSHA256 != next.CertificateSHA256 || a.State != "active" {
		return errors.New("sentinel_renewal_activation_record_invalid")
	}
	return nil
}

func sameIssuance(a, b *RenewalResponse) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func validateRenewalUpdate(prior, next pendingRenewal, c ControlPlaneConfig, i *Identity) error {
	if err := prior.validate(c, i); err != nil {
		return err
	}
	if err := next.validate(c, i); err != nil {
		return err
	}
	if prior.Format != next.Format || prior.Origin != next.Origin || prior.AgentID != next.AgentID || prior.WorkspaceID != next.WorkspaceID || prior.PrivateKeyPEM != next.PrivateKeyPEM || prior.Request != next.Request {
		return ErrQueueIntegrity
	}
	if next.Issuance == nil || prior.Issuance != nil && !sameIssuance(prior.Issuance, next.Issuance) || prior.Activation != nil && (next.Activation == nil || *prior.Activation != *next.Activation) {
		return ErrQueueIntegrity
	}
	issued, _, err := next.candidate(c, i)
	if err != nil {
		return err
	}
	if next.Activation != nil {
		if prior.Issuance == nil {
			return ErrQueueIntegrity
		}
		if err = next.validateActivation(issued); err != nil {
			return err
		}
	}
	return nil
}

func validateActivatedProposal(raw []byte, c ControlPlaneConfig, current *Identity, p pendingRenewal) (identityBundle, error) {
	var bundle identityBundle
	if err := DecodeStrictJSON(raw, &bundle, 64<<10); err != nil {
		return bundle, err
	}
	next, _, err := p.candidate(c, current)
	if err != nil {
		return bundle, err
	}
	if err = p.validateActivation(next); err != nil {
		return bundle, err
	}
	if bundle.Format != 2 || bundle.Origin != c.Origin || bundle.PrivateKeyPEM != p.PrivateKeyPEM || bundle.Enrollment != next.Enrollment || !slices.Equal(bundle.CaptureCertificates, next.History()) || !utcTime(bundle.RenewedAt) || bundle.RenewedAt.Before(next.Certificate.Leaf.NotBefore) || !current.RenewedAt.IsZero() && bundle.RenewedAt.Before(current.RenewedAt) {
		return bundle, ErrQueueIntegrity
	}
	if _, err = validateIdentity(bundle, c.WorkspaceID); err != nil {
		return bundle, err
	}
	return bundle, nil
}

// Writers require their cached authority to match the durable manifest. After
// ambiguous manifest publication, restart reconciles before transport/capture.
func renewalWriterBasis(dir, lock *os.File, c ControlPlaneConfig, i *Identity) ([]byte, error) {
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return nil, err
	}
	if entries["pending.json"] || hasIdentityCandidate(entries) {
		return nil, ErrQueueIntegrity
	}
	raw, err := spoolpublish.ReadPrivate(dir, "identity.json", 64<<10)
	if err != nil {
		return nil, err
	}
	var bundle identityBundle
	if err = DecodeStrictJSON(raw, &bundle, 64<<10); err != nil {
		return nil, err
	}
	onDisk, err := historicalIdentity(bundle, c)
	if err != nil {
		return nil, err
	}
	if i == nil || onDisk.CertificateSHA256 != i.CertificateSHA256 || onDisk.Enrollment != i.Enrollment || !slices.Equal(onDisk.History(), i.History()) || !onDisk.RenewedAt.Equal(i.RenewedAt) {
		return nil, ErrQueueIntegrity
	}
	key, ok := i.Certificate.PrivateKey.(ed25519.PrivateKey)
	if !ok || !bytes.Equal(key, onDisk.Certificate.PrivateKey.(ed25519.PrivateKey)) {
		return nil, ErrQueueIntegrity
	}
	return raw, nil
}

func saveRenewal(dir *os.File, c ControlPlaneConfig, i *Identity, p pendingRenewal, replace bool) error {
	identityRaw, err := renewalWriterBasis(dir, i.lock, c, i)
	if err != nil {
		return err
	}
	if err = p.validate(c, i); err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if !replace {
		if !i.Current() || p.Issuance != nil || p.Activation != nil || p.Request.PreviousSHA256 != i.CertificateSHA256 {
			return ErrQueueIntegrity
		}
		return anonymousPrivateWrite(dir, "renewal.json", raw)
	}
	priorRaw, err := spoolpublish.ReadPrivate(dir, "renewal.json", 128<<10)
	if err != nil {
		return err
	}
	var prior pendingRenewal
	if err = DecodeStrictJSON(priorRaw, &prior, 128<<10); err != nil {
		return err
	}
	if err = validateRenewalUpdate(prior, p, c, i); err != nil {
		return err
	}
	if bytes.Equal(priorRaw, raw) {
		return nil
	}
	key, binding, err := p.publicationAuthority(c, i)
	if err != nil {
		return err
	}
	candidate, err := spoolpublish.Prepare(dir, "renewal.json", priorRaw, raw, key, binding, 128<<10)
	if err != nil {
		return err
	}
	if err = recheckRenewalBasis(dir, i.lock, identityRaw, priorRaw); err != nil {
		return err
	}
	return candidate.Commit()
}

func saveActivatedIdentity(dir *os.File, c ControlPlaneConfig, i *Identity, p pendingRenewal, bundle identityBundle) error {
	identityRaw, err := renewalWriterBasis(dir, i.lock, c, i)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	if _, err = validateActivatedProposal(raw, c, i, p); err != nil {
		return err
	}
	pendingRaw, err := spoolpublish.ReadPrivate(dir, "renewal.json", 128<<10)
	if err != nil {
		return err
	}
	var durable pendingRenewal
	if err = DecodeStrictJSON(pendingRaw, &durable, 128<<10); err != nil {
		return err
	}
	exact, _ := json.Marshal(p)
	actual, _ := json.Marshal(durable)
	if !bytes.Equal(exact, actual) {
		return ErrQueueIntegrity
	}
	key, binding, err := p.publicationAuthority(c, i)
	if err != nil {
		return err
	}
	candidate, err := spoolpublish.Prepare(dir, "identity.json", identityRaw, raw, key, binding, 64<<10)
	if err != nil {
		return err
	}
	if err = recheckRenewalBasis(dir, i.lock, identityRaw, pendingRaw); err != nil {
		return err
	}
	return candidate.Commit()
}

func recheckRenewalBasis(dir, lock *os.File, identityRaw, pendingRaw []byte) error {
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return err
	}
	if entries["pending.json"] || !entries["identity.json"] || !entries["renewal.json"] {
		return ErrQueueIntegrity
	}
	for _, f := range []struct {
		name  string
		raw   []byte
		limit int
	}{{"identity.json", identityRaw, 64 << 10}, {"renewal.json", pendingRaw, 128 << 10}} {
		raw, e := spoolpublish.ReadPrivate(dir, f.name, f.limit)
		if e != nil || !bytes.Equal(raw, f.raw) {
			return errors.Join(ErrQueueIntegrity, e)
		}
	}
	return nil
}

// Read-only validation of every candidate precedes mutation. The caller rereads
// the manifest after recovery and applies ordinary validity/renewal authority.
func recoverRenewalPublication(dir, lock *os.File, c ControlPlaneConfig, bundle identityBundle, identityRaw []byte) error {
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return err
	}
	if !hasIdentityCandidate(entries) {
		return nil
	}
	if entries["pending.json"] || !entries["identity.json"] || !entries["renewal.json"] {
		return ErrQueueIntegrity
	}
	current, err := historicalIdentity(bundle, c)
	if err != nil {
		return err
	}
	pendingRaw, err := spoolpublish.ReadPrivate(dir, "renewal.json", 128<<10)
	if err != nil {
		return err
	}
	var p pendingRenewal
	if err = DecodeStrictJSON(pendingRaw, &p, 128<<10); err != nil {
		return err
	}
	key, binding, err := p.publicationAuthority(c, current)
	if err != nil {
		return err
	}
	target := ""
	for name := range entries {
		if strings.HasPrefix(name, spoolpublish.Prefix) {
			parts := strings.Split(name, "~")
			if len(parts) != 5 {
				return ErrQueueIntegrity
			}
			target = parts[1]
		}
	}
	var candidate *spoolpublish.Candidate
	switch target {
	case "renewal.json":
		candidate, err = spoolpublish.Inspect(dir, target, pendingRaw, key, binding, 128<<10)
		if err != nil || candidate == nil {
			return errors.Join(ErrQueueIntegrity, err)
		}
		var proposed pendingRenewal
		if err = DecodeStrictJSON(candidate.Bytes(), &proposed, 128<<10); err != nil {
			return err
		}
		if err = validateRenewalUpdate(p, proposed, c, current); err != nil {
			return err
		}
	case "identity.json":
		candidate, err = spoolpublish.Inspect(dir, target, identityRaw, key, binding, 64<<10)
		if err != nil || candidate == nil {
			return errors.Join(ErrQueueIntegrity, err)
		}
		if _, err = validateActivatedProposal(candidate.Bytes(), c, current, p); err != nil {
			return err
		}
	default:
		return ErrQueueIntegrity
	}
	if err = recheckRenewalBasis(dir, lock, identityRaw, pendingRaw); err != nil {
		return err
	}
	return candidate.Commit()
}
