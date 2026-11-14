package logintel

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"time"
	"unicode/utf8"

	platformEvidence "noc.local/platform/internal/evidence"
)

func signedMessage(envelope SignedEvidence) ([]byte, error) {
	envelope.Signature = ""
	envelope.Bundle = EvidenceBundle{}
	return canonicalLogJSON(envelope)
}
func SealEvidence(bundle EvidenceBundle, key ed25519.PrivateKey, now time.Time) (SignedEvidence, error) {
	var envelope SignedEvidence
	if len(key) != ed25519.PrivateKeySize {
		return envelope, fmt.Errorf("Ed25519 private key required")
	}
	if _, err := VerifyEvidence(bundle, bundle.ManifestSHA256); err != nil {
		return envelope, err
	}
	captured, _ := time.Parse(orderedTimestampLayout, bundle.Manifest.CapturedAt)
	if captured.After(now.Add(5 * time.Minute)) {
		return envelope, fmt.Errorf("acquisition clock exceeds signer")
	}
	public := key.Public().(ed25519.PublicKey)
	envelope = SignedEvidence{Context: "noc/log-evidence-signature/v1", Format: evidenceFormat, InstallationID: bundle.Manifest.InstallationID, WorkspaceID: bundle.Manifest.WorkspaceID, AcquisitionID: bundle.Manifest.AcquisitionID, ManifestSHA256: bundle.ManifestSHA256, InventorySHA256: bundle.Manifest.InventorySHA256, SignedAt: evidenceStamp(now), KeyID: platformEvidence.Hash(public), Bundle: bundle}
	message, err := signedMessage(envelope)
	if err != nil {
		return envelope, err
	}
	envelope.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, message))
	return envelope, nil
}
func ParseSignedEvidence(raw []byte) (SignedEvidence, error) {
	var envelope SignedEvidence
	if len(raw) < 1 || len(raw) > MaxEvidenceBytes || !utf8.Valid(raw) {
		return envelope, ErrSearchBudget
	}
	if err := protectedJSON(raw, &envelope); err != nil {
		return envelope, err
	}
	return envelope, nil
}
func SignedEvidenceBytes(envelope SignedEvidence) ([]byte, error) { return canonicalLogJSON(envelope) }
func VerifySignedEvidence(envelope SignedEvidence, key ed25519.PublicKey, expectedEnvelopeSHA256 string, now time.Time) (EvidenceVerification, error) {
	var result EvidenceVerification
	if len(key) != ed25519.PublicKeySize || !validDigest(expectedEnvelopeSHA256) {
		return result, fmt.Errorf("independent signing key and artifact digest required")
	}
	raw, err := SignedEvidenceBytes(envelope)
	if err != nil || evidenceHash(raw) != expectedEnvelopeSHA256 {
		return result, fmt.Errorf("signed artifact digest mismatch")
	}
	if envelope.Context != "noc/log-evidence-signature/v1" || envelope.Format != evidenceFormat || envelope.KeyID != platformEvidence.Hash(key) || envelope.InstallationID != envelope.Bundle.Manifest.InstallationID || envelope.WorkspaceID != envelope.Bundle.Manifest.WorkspaceID || envelope.AcquisitionID != envelope.Bundle.Manifest.AcquisitionID || envelope.ManifestSHA256 != envelope.Bundle.ManifestSHA256 || envelope.InventorySHA256 != envelope.Bundle.Manifest.InventorySHA256 {
		return result, fmt.Errorf("signed evidence context/scope mismatch")
	}
	at, err := time.Parse(orderedTimestampLayout, envelope.SignedAt)
	if err != nil || at.After(now.Add(5*time.Minute)) {
		return result, fmt.Errorf("invalid evidence signing timestamp")
	}
	captured, _ := time.Parse(orderedTimestampLayout, envelope.Bundle.Manifest.CapturedAt)
	if captured.After(at.Add(5 * time.Minute)) {
		return result, fmt.Errorf("signing predates acquisition")
	}
	message, err := signedMessage(envelope)
	if err != nil {
		return result, err
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || !ed25519.Verify(key, message, signature) {
		return result, fmt.Errorf("evidence signature verification failed")
	}
	result, err = VerifyEvidence(envelope.Bundle, envelope.ManifestSHA256)
	if err != nil {
		return result, err
	}
	result.SignatureVerified = true
	result.State = "signature_and_content_verified"
	return result, nil
}
