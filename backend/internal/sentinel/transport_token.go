package sentinel

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"

	"noc.local/platform/internal/spoolpublish"
)

func (c ControlPlaneConfig) AuthenticationMode() string {
	if c.Authentication == "" {
		return "mtls"
	}
	return c.Authentication
}

func readTransportToken(path string) (string, error) {
	raw, err := readSafeFile(path, 65, true)
	if err != nil {
		return "", errors.New("sentinel_transport_token_file_unsafe")
	}
	defer clear(raw)
	token := strings.TrimSuffix(string(raw), "\n")
	if !IsSHA256(token) {
		return "", errors.New("sentinel_transport_token_invalid")
	}
	return token, nil
}

// GenerateTransportToken publishes an immutable private file and returns only
// the fingerprint for independent approval. It never overwrites a token.
func GenerateTransportToken(path string) (string, error) {
	if !safeAbsolute(path) {
		return "", ErrQueueIntegrity
	}
	dir, err := privateDirectory(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	defer dir.Close()
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return "", err
	}
	raw := []byte(hex.EncodeToString(secret[:]))
	defer clear(secret[:])
	defer clear(raw)
	// O_TMPFILE publication avoids exposing partial secrets on interruption.
	file, err := spoolpublish.OpenAnonymous(dir)
	if err != nil {
		return "", errors.New("sentinel_transport_token_publication_unavailable")
	}
	defer file.Close()
	if n, e := file.Write(append(raw, '\n')); e != nil || n != 65 {
		return "", errors.New("sentinel_transport_token_write_failed")
	}
	if err = file.Sync(); err != nil {
		return "", err
	}
	if err = spoolpublish.LinkAnonymous(file, dir, filepath.Base(path)); err != nil {
		return "", errors.New("sentinel_transport_token_exists_or_publication_unconfirmed")
	}
	if err = dir.Sync(); err != nil {
		return "", errors.New("sentinel_transport_token_publication_unconfirmed")
	}
	return PayloadSHA256(raw), nil
}

// Token activation proves new-key possession independently of TLS client auth.
// Fixed UUID/digest fields make this bounded message unambiguous. The request ID
// and retained pending row make exact retries safe without a new nonce store.
func activationProofMessage(workspace, agent, fingerprint string, r RenewalActivation) ([]byte, error) {
	if r.ProtocolVersion != ProtocolVersion || !IsUUID(workspace) || !IsUUID(agent) || !IsUUID(r.RequestID) || !IsSHA256(r.PreviousSHA256) || !IsSHA256(fingerprint) {
		return nil, errors.New("sentinel_activation_proof_binding_invalid")
	}
	return []byte("aether/sentinel-token-activation/v1\n" + workspace + "\n" + agent + "\n" + r.RequestID + "\n" + r.PreviousSHA256 + "\n" + fingerprint + "\n"), nil
}

func SignTokenActivation(r RenewalActivation, identity *Identity) (RenewalActivation, error) {
	if identity == nil {
		return r, errors.New("sentinel_activation_identity_required")
	}
	message, err := activationProofMessage(identity.Enrollment.WorkspaceID, identity.Enrollment.AgentID, identity.CertificateSHA256, r)
	if err != nil {
		return r, err
	}
	key, ok := identity.Certificate.PrivateKey.(ed25519.PrivateKey)
	if !ok || len(key) != ed25519.PrivateKeySize {
		return r, errors.New("sentinel_activation_key_invalid")
	}
	r.KeyProof = base64.StdEncoding.EncodeToString(ed25519.Sign(key, message))
	return r, nil
}

func VerifyTokenActivation(r RenewalActivation, workspace, agent, fingerprint string, key any) error {
	message, err := activationProofMessage(workspace, agent, fingerprint, r)
	pub, ok := key.(ed25519.PublicKey)
	if err != nil || !ok || len(pub) != ed25519.PublicKeySize || len(r.KeyProof) != 88 {
		return errors.New("sentinel_activation_proof_invalid")
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(r.KeyProof)
	if err != nil || len(sig) != ed25519.SignatureSize || base64.StdEncoding.EncodeToString(sig) != r.KeyProof || !ed25519.Verify(pub, message, sig) {
		return errors.New("sentinel_activation_proof_invalid")
	}
	return nil
}
