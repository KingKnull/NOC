// noc-log-evidence-verify verifies preserved log artifacts without network access.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/logintel"
)

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type trustPolicy struct {
	Format         string `json:"format"`
	Reference      string `json:"reference"`
	KeySHA256      string `json:"key_sha256"`
	InstallationID string `json:"installation_id"`
	WorkspaceID    string `json:"workspace_id"`
	NotBefore      string `json:"not_before"`
	NotAfter       string `json:"not_after"`
	BaselineAsOf   string `json:"baseline_as_of"`
	BaselineUntil  string `json:"baseline_until"`
	RevokedAt      string `json:"revoked_at,omitempty"`
}

type census struct {
	Format         string   `json:"format"`
	Reference      string   `json:"reference"`
	InstallationID string   `json:"installation_id"`
	WorkspaceID    string   `json:"workspace_id"`
	AcquisitionID  string   `json:"acquisition_id"`
	ManifestSHA256 string   `json:"manifest_sha256"`
	EventIDs       []string `json:"event_ids"`
}

type verificationOutput struct {
	Format              string                        `json:"format"`
	Mode                string                        `json:"mode"`
	State               string                        `json:"state"`
	FailureCode         string                        `json:"failure_code,omitempty"`
	InputSHA256         string                        `json:"input_sha256,omitempty"`
	TrustReference      string                        `json:"trust_reference,omitempty"`
	CensusReference     string                        `json:"census_reference,omitempty"`
	VerifiedAt          string                        `json:"verified_at"`
	CompleteFrozenInput bool                          `json:"complete_frozen_input"`
	SourceTruthVerified bool                          `json:"source_truth_verified"`
	Verification        logintel.EvidenceVerification `json:"verification"`
}

// Open each component relative to a directory descriptor. Symlinks and FIFOs
// cannot turn an offline verification input into another target or a blocked read.
func readInput(path string, maximum int64) ([]byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil || path == "" {
		return nil, errors.New("invalid_input_path")
	}
	parts := strings.Split(strings.TrimPrefix(absolute, "/"), "/")
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts[:len(parts)-1] {
		next, openErr := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if openErr != nil {
			return nil, openErr
		}
		fd = next
	}
	inputFD, err := syscall.Openat(fd, parts[len(parts)-1], syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	syscall.Close(fd)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(inputFD), absolute)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maximum {
		return nil, errors.New("invalid_input_file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || len(raw) < 1 || int64(len(raw)) > maximum {
		return nil, errors.New("input_budget_or_read_failure")
	}
	return raw, nil
}

func strictJSON(raw []byte, value any) error {
	if !utf8.Valid(raw) {
		return errors.New("invalid_utf8")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	nodes := 0
	var visit func(int) error
	visit = func(depth int) error {
		nodes++
		if depth > 24 || nodes > 300000 {
			return errors.New("json_structure_budget")
		}
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, container := token.(json.Delim)
		if !container {
			return nil
		}
		switch delimiter {
		case '{':
			keys := map[string]bool{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				key, ok := keyToken.(string)
				if err != nil || !ok || keys[key] {
					return errors.New("duplicate_or_invalid_json_key")
				}
				keys[key] = true
				if err := visit(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := visit(depth + 1); err != nil {
					return err
				}
			}
		default:
			return errors.New("unexpected_json_delimiter")
		}
		_, err = decoder.Token()
		return err
	}
	if err := visit(0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing_json_value")
	}
	decoder = json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func readPublicKey(path string) (ed25519.PublicKey, error) {
	raw, err := readInput(path, 4096)
	if err != nil {
		return nil, err
	}
	if block, rest := pem.Decode(raw); block != nil {
		if block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
			return nil, errors.New("invalid_public_key_pem")
		}
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		key, ok := parsed.(ed25519.PublicKey)
		if err != nil || !ok || len(key) != ed25519.PublicKeySize {
			return nil, errors.New("ed25519_public_key_required")
		}
		return key, nil
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("invalid_base64_public_key")
	}
	return ed25519.PublicKey(key), nil
}

func hash(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func verifyTrust(policy trustPolicy, envelope logintel.SignedEvidence, key ed25519.PublicKey, now time.Time) error {
	if policy.Format != "noc/log-evidence-trust/v1" || strings.TrimSpace(policy.Reference) == "" || len(policy.Reference) > 512 || policy.KeySHA256 != hash(key) || policy.InstallationID != envelope.InstallationID || policy.WorkspaceID != envelope.WorkspaceID {
		return errors.New("trust_identity_or_scope_mismatch")
	}
	// Do not accept a claimed historic signature time to defeat revocation.
	if policy.RevokedAt != "" {
		return errors.New("signing_key_revoked")
	}
	before, errBefore := time.Parse(time.RFC3339Nano, policy.NotBefore)
	after, errAfter := time.Parse(time.RFC3339Nano, policy.NotAfter)
	signed, errSigned := time.Parse(time.RFC3339Nano, envelope.SignedAt)
	baseline, errBaseline := time.Parse(time.RFC3339Nano, policy.BaselineAsOf)
	until, errUntil := time.Parse(time.RFC3339Nano, policy.BaselineUntil)
	if errBefore != nil || errAfter != nil || errSigned != nil || errBaseline != nil || errUntil != nil || !before.Before(after) || signed.Before(before) || !signed.Before(after) || !baseline.Before(until) || baseline.After(now) || !now.Before(until) {
		return errors.New("trust_time_or_baseline_invalid")
	}
	return nil
}

func verifyCensus(expected census, bundle logintel.EvidenceBundle) error {
	m := bundle.Manifest
	if expected.Format != "noc/log-evidence-census/v1" || strings.TrimSpace(expected.Reference) == "" || len(expected.Reference) > 512 || expected.InstallationID != m.InstallationID || expected.WorkspaceID != m.WorkspaceID || expected.AcquisitionID != m.AcquisitionID || expected.ManifestSHA256 != bundle.ManifestSHA256 || !digestPattern.MatchString(expected.ManifestSHA256) || len(expected.EventIDs) < 1 || len(expected.EventIDs) > logintel.MaxEvidenceEvents {
		return errors.New("independent_census_identity_mismatch")
	}
	seen := map[string]bool{}
	for _, id := range expected.EventIDs {
		if !idPattern.MatchString(id) || seen[id] {
			return errors.New("independent_census_invalid_ids")
		}
		seen[id] = true
	}
	return nil
}

func run(args []string, output, diagnostic io.Writer, now time.Time) int {
	flags := flag.NewFlagSet("noc-log-evidence-verify", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	input := flags.String("input", "", "Canonical signed artifact, or unsigned bundle with --integrity-only")
	expectedDigest := flags.String("expected-sha256", "", "Independent signed artifact digest, or unsigned manifest digest")
	publicKey := flags.String("public-key", "", "Independent Ed25519 public key: PKIX PEM or standard base64")
	policyPath := flags.String("trust-policy", "", "Independent scoped signing trust and current revocation baseline JSON")
	censusPath := flags.String("census", "", "Independent frozen acquisition census JSON")
	integrityOnly := flags.Bool("integrity-only", false, "Explicit unsigned selected-input consistency mode; does not verify a signature")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	result := verificationOutput{Format: "noc/log-evidence-verification/v1", Mode: "signed_frozen_census", State: "verification_failed", VerifiedAt: now.UTC().Format(time.RFC3339Nano)}
	if *integrityOnly {
		result.Mode = "unsigned_selected_integrity"
	}
	finish := func(code string, exit int) int {
		result.FailureCode = code
		if err := json.NewEncoder(output).Encode(result); err != nil {
			fmt.Fprintln(diagnostic, "verification_output_unavailable")
			return 1
		}
		return exit
	}
	if flags.NArg() != 0 || *input == "" || !digestPattern.MatchString(*expectedDigest) || !*integrityOnly && (*publicKey == "" || *policyPath == "" || *censusPath == "") || *integrityOnly && (*publicKey != "" || *policyPath != "") {
		return finish("invalid_or_missing_arguments", 2)
	}
	raw, err := readInput(*input, logintel.MaxEvidenceBytes)
	if err != nil {
		return finish("artifact_input_unavailable_or_unsafe", 1)
	}
	result.InputSHA256 = hash(raw)
	var bundle logintel.EvidenceBundle
	var verified logintel.EvidenceVerification
	if *integrityOnly {
		if err = strictJSON(raw, &bundle); err != nil {
			return finish("invalid_artifact_json", 1)
		}
		bundle, err = logintel.ParseEvidence(raw)
		if err == nil {
			verified, err = logintel.VerifyEvidence(bundle, *expectedDigest)
		}
		if err != nil {
			return finish("artifact_integrity_failed", 1)
		}
	} else {
		var envelope logintel.SignedEvidence
		if err = strictJSON(raw, &envelope); err != nil {
			return finish("invalid_artifact_json", 1)
		}
		envelope, err = logintel.ParseSignedEvidence(raw)
		canonical, canonicalErr := logintel.SignedEvidenceBytes(envelope)
		if err != nil || canonicalErr != nil || !bytes.Equal(raw, canonical) || hash(raw) != *expectedDigest {
			return finish("artifact_canonical_bytes_or_digest_failed", 1)
		}
		key, err := readPublicKey(*publicKey)
		if err != nil {
			return finish("independent_public_key_unavailable", 1)
		}
		policyRaw, err := readInput(*policyPath, 16384)
		var policy trustPolicy
		if err != nil || strictJSON(policyRaw, &policy) != nil {
			return finish("independent_trust_policy_invalid", 1)
		}
		if err = verifyTrust(policy, envelope, key, now); err != nil {
			return finish("signing_trust_or_current_baseline_failed", 1)
		}
		result.TrustReference = policy.Reference
		verified, err = logintel.VerifySignedEvidence(envelope, key, *expectedDigest, now)
		if err != nil {
			return finish("trusted_signature_or_content_failed", 1)
		}
		bundle = envelope.Bundle
	}
	if *censusPath != "" {
		censusRaw, err := readInput(*censusPath, 16384)
		var expected census
		if err != nil || strictJSON(censusRaw, &expected) != nil || verifyCensus(expected, bundle) != nil {
			return finish("independent_census_invalid", 1)
		}
		withCensus, err := logintel.VerifyEvidenceWithCensus(bundle, bundle.ManifestSHA256, expected.EventIDs)
		if err != nil || !withCensus.InputCensusVerified {
			return finish("independent_census_incomplete_or_changed", 1)
		}
		withCensus.SignatureVerified = verified.SignatureVerified
		verified = withCensus
		result.CensusReference = expected.Reference
	}
	if !*integrityOnly && (bundle.Manifest.Completeness != "complete_frozen_census" || !verified.SignatureVerified || !verified.InputCensusVerified) {
		return finish("signed_complete_frozen_input_required", 1)
	}
	result.Verification = verified
	result.CompleteFrozenInput = !*integrityOnly && verified.SignatureVerified && verified.InputCensusVerified && verified.ContentIntegrity && verified.OrderComplete && verified.OriginalsComplete
	if result.CompleteFrozenInput {
		result.State = "signed_frozen_input_verified"
	} else {
		result.State = "unsigned_selected_integrity_verified"
	}
	return finish("", 0)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now().UTC()))
}
