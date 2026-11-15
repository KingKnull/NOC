package sentinel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/spoolpublish"
)

func hasConfigurationCandidate(entries map[string]bool) bool {
	for name := range entries {
		if strings.HasPrefix(name, spoolpublish.Prefix+"applied.yaml~") {
			return true
		}
	}
	return false
}
func configurationPublicationAuthority(c ControlPlaneConfig, i *Identity) ([]byte, string, error) {
	if i == nil || !i.Current() {
		return nil, "", ErrQueueIntegrity
	}
	key, ok := i.Certificate.PrivateKey.(ed25519.PrivateKey)
	if !ok || len(key) != ed25519.PrivateKeySize {
		return nil, "", ErrQueueIntegrity
	}
	digest := sha256.Sum256(append([]byte("aether/sentinel-configuration-publication-key/v1\x00"), key.Seed()...))
	binding := "sentinel-configuration/v1/" + PayloadSHA256([]byte(c.Origin)) + "/" + c.WorkspaceID + "/" + i.Enrollment.AgentID + "/" + i.CertificateSHA256
	return digest[:], binding, nil
}
func configurationWriterBasis(c ControlPlaneConfig, i *Identity) ([]byte, error) {
	entries, err := inspectIdentityDirectory(i.directory, i.lock)
	if err != nil {
		return nil, err
	}
	if entries["pending.json"] || entries["renewal.json"] || hasIdentityCandidate(entries) && !hasConfigurationCandidate(entries) {
		return nil, ErrQueueIntegrity
	}
	raw, err := spoolpublish.ReadPrivate(i.directory, "identity.json", 64<<10)
	if err != nil {
		return nil, err
	}
	var b identityBundle
	if err = DecodeStrictJSON(raw, &b, 64<<10); err != nil {
		return nil, err
	}
	actual, err := historicalIdentity(b, c)
	if err != nil {
		return nil, err
	}
	a, ok := i.Certificate.PrivateKey.(ed25519.PrivateKey)
	if !ok || actual.CertificateSHA256 != i.CertificateSHA256 || actual.Enrollment != i.Enrollment || !slices.Equal(actual.History(), i.History()) || !actual.RenewedAt.Equal(i.RenewedAt) || !bytes.Equal(a, actual.Certificate.PrivateKey.(ed25519.PrivateKey)) {
		return nil, ErrQueueIntegrity
	}
	return raw, nil
}

type configurationCache struct {
	raw       []byte
	prior     Config
	priorHash string
	response  ConfigurationResponse
	candidate *spoolpublish.Candidate
	legacy    bool
}

// Inspection grants no publication or collection authority. The daemon must
// validate local policy and initialize collectors before committing a candidate.
func inspectConfigurationCache(c ControlPlaneConfig, i *Identity) (configurationCache, error) {
	var state configurationCache
	if _, err := configurationWriterBasis(c, i); err != nil {
		return state, err
	}
	raw, err := spoolpublish.ReadPrivate(i.directory, "applied.yaml", MaxApprovedConfigurationBytes)
	if errors.Is(err, syscall.ENOENT) {
		entries, e := inspectIdentityDirectory(i.directory, i.lock)
		if e != nil || hasIdentityCandidate(entries) {
			return state, errors.Join(ErrQueueIntegrity, e)
		}
		return state, nil
	}
	if err != nil {
		return state, err
	}
	state.raw = raw
	if err = DecodeStrictJSON(raw, &state.response, MaxApprovedConfigurationBytes); err == nil {
		state.prior, err = verifyApprovedConfiguration(state.response, i, time.Now(), true)
		state.priorHash = state.response.SHA256
	} else {
		state.prior, state.priorHash, err = ParseManagedConfig(raw)
		state.legacy = true
	}
	if err != nil {
		return state, err
	}
	key, binding, err := configurationPublicationAuthority(c, i)
	if err != nil {
		return state, err
	}
	state.candidate, err = spoolpublish.Inspect(i.directory, "applied.yaml", raw, key, binding, MaxApprovedConfigurationBytes)
	if err != nil {
		return state, err
	}
	if state.candidate != nil {
		var proposed ConfigurationResponse
		if err = DecodeStrictJSON(state.candidate.Bytes(), &proposed, MaxApprovedConfigurationBytes); err != nil {
			return state, err
		}
		next, err := verifyApprovedConfiguration(proposed, i, time.Now(), true)
		if err != nil {
			return state, err
		}
		if !state.candidate.Duplicate() {
			if state.legacy {
				if next.Revision != state.prior.Revision || proposed.SHA256 != state.priorHash {
					return state, ErrQueueIntegrity
				}
			} else if next.Revision <= state.prior.Revision {
				return state, ErrQueueIntegrity
			}
		}
		state.response = proposed
	}
	return state, nil
}
func recheckConfigurationBasis(c ControlPlaneConfig, i *Identity, identityRaw, prior []byte) error {
	raw, err := configurationWriterBasis(c, i)
	if err != nil || !bytes.Equal(raw, identityRaw) {
		return errors.Join(ErrQueueIntegrity, err)
	}
	current, err := spoolpublish.ReadPrivate(i.directory, "applied.yaml", MaxApprovedConfigurationBytes)
	if len(prior) == 0 && errors.Is(err, syscall.ENOENT) {
		return nil
	}
	if err != nil || !bytes.Equal(current, prior) {
		return errors.Join(ErrQueueIntegrity, err)
	}
	return nil
}
func saveApprovedConfiguration(c ControlPlaneConfig, i *Identity, response ConfigurationResponse, expected []byte) error {
	cfg, err := verifyApprovedConfiguration(response, i, time.Now(), len(expected) > 0)
	if err != nil {
		return err
	}
	basis, err := configurationWriterBasis(c, i)
	if err != nil {
		return err
	}
	state, err := inspectConfigurationCache(c, i)
	if err != nil {
		return err
	}
	if !bytes.Equal(state.raw, expected) {
		return ErrQueueIntegrity
	}
	raw, err := approvedConfigurationBytes(response)
	if err != nil {
		return err
	}
	if state.candidate != nil {
		if !bytes.Equal(raw, state.candidate.Bytes()) {
			return ErrQueueIntegrity
		}
		if err = recheckConfigurationBasis(c, i, basis, state.raw); err != nil {
			return err
		}
		return state.candidate.Commit()
	}
	if len(state.raw) == 0 {
		if err = recheckConfigurationBasis(c, i, basis, nil); err != nil {
			return err
		}
		return anonymousPrivateWrite(i.directory, "applied.yaml", raw)
	}
	if state.legacy {
		if cfg.Revision != state.prior.Revision || response.SHA256 != state.priorHash {
			return ErrQueueIntegrity
		}
	} else if cfg.Revision == state.prior.Revision && response.SHA256 == state.priorHash {
		// Retain the earlier exact signed approval, avoiding needless disk writes.
		return nil
	} else if cfg.Revision <= state.prior.Revision {
		return ErrQueueIntegrity
	}
	key, binding, err := configurationPublicationAuthority(c, i)
	if err != nil {
		return err
	}
	candidate, err := spoolpublish.Prepare(i.directory, "applied.yaml", state.raw, raw, key, binding, MaxApprovedConfigurationBytes)
	if err != nil {
		return err
	}
	if err = recheckConfigurationBasis(c, i, basis, state.raw); err != nil {
		return err
	}
	return candidate.Commit()
}

// Legacy adoption always requires online exact approved revision/hash lookup.
func (c *Client) startupConfiguration(ctxContext context.Context) (configurationCache, Config, error) {
	state, err := inspectConfigurationCache(c.config, c.identity)
	if err != nil {
		return state, Config{}, err
	}
	if len(state.raw) == 0 {
		state.response, _, err = c.Configuration(ctxContext)
	} else if state.legacy && state.candidate == nil {
		state.response, _, err = c.configuration(ctxContext, strconv.FormatUint(state.prior.Revision, 10), state.priorHash)
	}
	if err != nil {
		return state, Config{}, err
	}
	cfg, err := verifyApprovedConfiguration(state.response, c.identity, time.Now(), len(state.raw) > 0)
	return state, cfg, err
}
