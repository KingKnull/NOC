package sentinel

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"time"
)

// RenewalRecoveryRequest contains public intent identifiers, never keys or CSR
// contents. An operator approves these exact values against retained issuance.
type RenewalRecoveryRequest struct {
	AgentID        string `json:"agent_id"`
	WorkspaceID    string `json:"workspace_id"`
	RequestID      string `json:"request_id"`
	PreviousSHA256 string `json:"previous_sha256"`
	CSRSHA256      string `json:"csr_sha256"`
}

// loadRecoveryIntent is explicit historical inspection, not ordinary identity
// loading. It grants no authority to the expired certificate.
func loadRecoveryIntent(c ControlPlaneConfig) (*Identity, pendingRenewal, error) {
	var p pendingRenewal
	if err := c.Validate(); err != nil {
		return nil, p, err
	}
	dir, lock, err := lockedDirectory(c.IdentityDirectory, "instance.lock")
	if err != nil {
		return nil, p, err
	}
	fail := func(err error) (*Identity, pendingRenewal, error) {
		lock.Close()
		dir.Close()
		return nil, p, err
	}
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return fail(err)
	}
	if hasIdentityCandidate(entries) {
		return fail(ErrQueueIntegrity)
	}
	raw, err := readPrivateAt(dir, "identity.json", 64<<10)
	var bundle identityBundle
	if err != nil {
		return fail(err)
	}
	if DecodeStrictJSON(raw, &bundle, 64<<10) != nil || bundle.Origin != c.Origin {
		return fail(errors.New("sentinel_recovery_manifest_invalid"))
	}
	certs, err := parseCertificates(bundle.Enrollment.CertificatePEM)
	if err != nil || time.Now().Before(certs[0].NotAfter) {
		return fail(errors.New("sentinel_recovery_expired_prior_required"))
	}
	i, err := validateIdentityAt(bundle, c.WorkspaceID, certs[0].NotBefore)
	if err != nil {
		return fail(err)
	}
	p, err = readRenewal(dir)
	if err != nil {
		return fail(err)
	}
	if err = p.validate(c, i); err != nil || p.Request.PreviousSHA256 != i.CertificateSHA256 {
		return fail(errors.New("sentinel_recovery_retained_intent_invalid"))
	}
	i.directory, i.lock = dir, lock
	return i, p, nil
}

func InspectRenewalRecovery(c ControlPlaneConfig) (RenewalRecoveryRequest, error) {
	var out RenewalRecoveryRequest
	i, p, err := loadRecoveryIntent(c)
	if err != nil {
		return out, err
	}
	defer i.Close()
	block, _ := pem.Decode([]byte(p.Request.CSRPEM)) // validated above
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return out, err
	}
	return RenewalRecoveryRequest{AgentID: p.AgentID, WorkspaceID: p.WorkspaceID, RequestID: p.Request.RequestID, PreviousSHA256: p.Request.PreviousSHA256, CSRSHA256: PayloadSHA256(csr.Raw)}, nil
}

// RecoverRenewal never issues a credential. Import the exact already-issued
// candidate, publish it durably, then use ordinary new-key mTLS activation.
// Network or manifest failures retain pending state for normal reconciliation.
func RecoverRenewal(ctx context.Context, c ControlPlaneConfig, issuanceFile string) (RenewalActivationResponse, error) {
	var ack RenewalActivationResponse
	raw, err := readSafeFile(issuanceFile, 128<<10, true)
	if err != nil {
		return ack, err
	}
	var response RenewalResponse
	if err = DecodeStrictJSON(raw, &response, 128<<10); err != nil {
		return ack, err
	}
	i, p, err := loadRecoveryIntent(c)
	if err != nil {
		return ack, err
	}
	defer i.Close()
	if p.Issuance != nil {
		old, _ := json.Marshal(p.Issuance)
		next, _ := json.Marshal(response)
		if !bytes.Equal(old, next) {
			return ack, errors.New("sentinel_recovery_existing_issuance_conflict")
		}
	}
	p.Issuance = &response
	if _, _, err = p.candidate(c, i); err != nil {
		return ack, err
	}
	if err = ctx.Err(); err != nil {
		return ack, err
	}
	if err = saveRenewal(i.directory, c, i, p, true); err != nil {
		return ack, err
	}
	client, err := NewClient(c, i)
	if err != nil {
		return ack, err
	}
	defer client.Close()
	if _, err = client.Renew(ctx, false); err != nil {
		return ack, err
	}
	return RenewalActivationResponse{RequestID: response.RequestID, AgentID: i.Enrollment.AgentID, Generation: i.Generation(), CertificateSHA256: i.CertificateSHA256, State: "active"}, nil
}
