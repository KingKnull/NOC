// Package collectorauth binds separately signed collector repair snapshots to
// a host challenge. Verification alone never establishes current API authority.
package collectorauth

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const MaxBytes = 65536
const SourceKind = "noc.collector-repair-authority-source-v1"
const SignedKind = "noc.collector-repair-authority-v1"
const Lifetime = 5 * time.Minute
const ClaimLifetime = 30 * time.Second

type Plan struct {
	Format                string `json:"format"`
	ArchiveSHA256         string `json:"archive_sha256"`
	ManifestSHA256        string `json:"manifest_sha256"`
	ConfigurationSHA256   string `json:"configuration_sha256"`
	LocalFenceSHA256      string `json:"local_fence_sha256"`
	SelectionSHA256       string `json:"selection_sha256"`
	NativeRecordCount     int    `json:"native_record_count"`
	QuarantineRecordCount int    `json:"quarantine_record_count"`
	ReplayRecordCount     int    `json:"replay_record_count"`
	Disposition           string `json:"disposition"`
	CustodyReference      string `json:"custody_reference"`
}
type Locks struct {
	Coordination [2]uint64 `json:"coordination.lock"`
	Lease        [2]uint64 `json:"lease.lock"`
}
type Challenge struct {
	Format                 string `json:"format"`
	ID                     string `json:"id"`
	Operation              string `json:"operation"`
	CollectorID            string `json:"collector_id"`
	Revision               string `json:"config_revision"`
	ConfigurationSHA256    string `json:"configuration_sha256"`
	BinarySHA256           string `json:"collector_binary_sha256"`
	RepairID               string `json:"repair_id"`
	FenceNonce             string `json:"fence_nonce"`
	FenceSHA256            string `json:"fence_sha256"`
	FenceObservationSHA256 string `json:"fence_observation_sha256"`
	BootID                 string `json:"boot_id"`
	Locks                  Locks  `json:"locks"`
	CreatedAt              string `json:"created_at"`
	ExpiresAt              string `json:"expires_at"`
}
type Binding struct {
	WorkspaceID           string `json:"workspace_id"`
	CollectorID           string `json:"collector_id"`
	Site                  string `json:"site"`
	AssetID               string `json:"asset_id"`
	SourceAssetID         string `json:"source_asset_id"`
	DefinitionSHA256      string `json:"collector_definition_hash"`
	CredentialGeneration  int64  `json:"credential_generation"`
	CredentialFingerprint string `json:"credential_fingerprint"`
	ProfileSHA256         string `json:"monitoring_profile_sha256"`
}
type Source struct {
	Kind              string              `json:"kind"`
	ID                string              `json:"id"`
	InstallationID    string              `json:"installation_id"`
	DatabaseSchema    int                 `json:"database_schema"`
	Operation         string              `json:"operation"`
	RepairID          string              `json:"repair_id"`
	SourceVersion     int64               `json:"source_version"`
	RepairGeneration  int64               `json:"repair_generation"`
	Binding           Binding             `json:"binding"`
	BindingSHA256     string              `json:"binding_sha256"`
	PlanJSON          string              `json:"plan_json"`
	PlanSHA256        string              `json:"plan_sha256"`
	ChallengeJSON     string              `json:"challenge_json"`
	ChallengeSHA256   string              `json:"challenge_sha256"`
	RequestedBy       string              `json:"requested_by"`
	ProposerID        string              `json:"proposer_id"`
	ApproverID        string              `json:"approver_id"`
	ApprovedAt        string              `json:"approved_at"`
	ApprovalExpiresAt string              `json:"approval_expires_at"`
	ExecutionSHA256   string              `json:"execution_sha256"`
	ExecutorID        string              `json:"executor_id"`
	ReleasedBy        string              `json:"released_by"`
	ReleasedAt        string              `json:"released_at"`
	CapturedAt        string              `json:"captured_at"`
	ExpiresAt         string              `json:"expires_at"`
	BackoutRetry      *BackoutRetryReview `json:"backout_retry,omitempty"`
}
type envelope struct {
	Kind          string `json:"kind"`
	KeyID         string `json:"key_id"`
	SignedAt      string `json:"signed_at"`
	PayloadSHA256 string `json:"payload_sha256"`
	PayloadBase64 string `json:"payload_base64"`
	Signature     string `json:"signature"`
}
type Verified struct {
	Source                        Source `json:"source"`
	EnvelopeSHA256                string `json:"envelope_sha256"`
	KeyID                         string `json:"key_id"`
	SignedAt                      string `json:"signed_at"`
	CurrentAuthorityClaimRequired bool   `json:"current_authority_claim_required"`
}

func Digest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func text(value string, max int) bool {
	return value != "" && len(value) <= max && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r\n")
}

// Comparing complete typed and untyped shapes rejects missing/null/unknown or
// case-aliased fields at every level, including excess fixed-array members.
func Exact(raw []byte, out any) error {
	if len(raw) > MaxBytes || !utf8.Valid(raw) {
		return fmt.Errorf("invalid bounded authority JSON")
	}
	if err := evidence.Strict(raw, out); err != nil {
		return err
	}
	supplied, err := evidence.Canonical(json.RawMessage(raw))
	if err != nil {
		return err
	}
	typed, err := evidence.Canonical(out)
	if err != nil || !bytes.Equal(supplied, typed) {
		return fmt.Errorf("invalid incomplete or ambiguous authority shape")
	}
	return nil
}
func ParsePlan(raw string) (Plan, error) {
	var p Plan
	if len(raw) > 16000 || Exact([]byte(raw), &p) != nil {
		return p, fmt.Errorf("invalid quarantine plan JSON")
	}
	for _, v := range []string{p.ArchiveSHA256, p.ManifestSHA256, p.ConfigurationSHA256, p.LocalFenceSHA256, p.SelectionSHA256} {
		if !Digest(v) {
			return p, fmt.Errorf("invalid quarantine evidence SHA256")
		}
	}
	if p.Format != "collector-quarantine-plan-v1" || p.NativeRecordCount < 0 || p.NativeRecordCount > 100000 || p.QuarantineRecordCount < 0 || p.ReplayRecordCount < 0 || p.QuarantineRecordCount+p.ReplayRecordCount != p.NativeRecordCount || !text(p.CustodyReference, 512) || strings.TrimSpace(p.CustodyReference) == "" {
		return p, fmt.Errorf("invalid quarantine plan counts or custody")
	}
	if p.Disposition == "quarantine_all" && p.ReplayRecordCount == 0 {
		return p, nil
	}
	if p.Disposition == "quarantine_selected" && p.QuarantineRecordCount > 0 && p.ReplayRecordCount > 0 {
		return p, nil
	}
	return p, fmt.Errorf("invalid quarantine disposition")
}
func clock(raw string) (time.Time, error) { return time.Parse(time.RFC3339Nano, raw) }
func ParseChallenge(raw string, now time.Time) (Challenge, error) {
	var c Challenge
	if len(raw) > 8192 || Exact([]byte(raw), &c) != nil {
		return c, fmt.Errorf("invalid host challenge JSON")
	}
	for _, v := range []string{c.ID, c.CollectorID, c.RepairID, c.FenceNonce, c.BootID} {
		if !evidence.UUID.MatchString(v) {
			return c, fmt.Errorf("invalid host challenge UUID")
		}
	}
	for _, v := range []string{c.Revision, c.ConfigurationSHA256, c.BinarySHA256, c.FenceSHA256, c.FenceObservationSHA256} {
		if !Digest(v) {
			return c, fmt.Errorf("invalid host challenge digest")
		}
	}
	start, e1 := clock(c.CreatedAt)
	end, e2 := clock(c.ExpiresAt)
	if c.Format != "collector-host-challenge-v1" || (c.Operation != "quarantine" && c.Operation != "release" && c.Operation != "backout") || c.Locks.Coordination == c.Locks.Lease || c.Locks.Coordination[1] == 0 || c.Locks.Lease[1] == 0 || e1 != nil || e2 != nil || start.After(now) || !now.Before(end) || !end.After(start) || end.Sub(start) > Lifetime {
		return c, fmt.Errorf("invalid expired host challenge")
	}
	return c, nil
}
func ParseSource(raw []byte, now time.Time) (Source, error) {
	var s Source
	if Exact(raw, &s) != nil {
		return s, fmt.Errorf("invalid collector authority source JSON")
	}
	for _, v := range []string{s.ID, s.InstallationID, s.RepairID, s.RequestedBy, s.ProposerID, s.ApproverID, s.Binding.WorkspaceID, s.Binding.CollectorID, s.Binding.AssetID} {
		if !evidence.UUID.MatchString(v) {
			return s, fmt.Errorf("invalid authority UUID")
		}
	}
	for _, v := range []string{s.BindingSHA256, s.PlanSHA256, s.ChallengeSHA256, s.Binding.DefinitionSHA256, s.Binding.ProfileSHA256, s.Binding.CredentialFingerprint} {
		if !Digest(v) {
			return s, fmt.Errorf("invalid authority digest")
		}
	}
	var plan Plan
	var backout BackoutPlan
	var err error
	if s.Operation == "backout" {
		backout, err = ParseBackoutPlan(s.PlanJSON)
	} else {
		plan, err = ParsePlan(s.PlanJSON)
	}
	if err != nil {
		return s, err
	}
	configurationDigest := plan.ConfigurationSHA256
	if s.Operation == "backout" {
		configurationDigest = backout.ConfigurationSHA256
	}
	challenge, err := ParseChallenge(s.ChallengeJSON, now)
	if err != nil {
		return s, err
	}
	binding, _ := json.Marshal(s.Binding)
	// Quarantine binds the plan's original fence observation. Release must use
	// a fresh observation without rewriting the already executed plan; the
	// exact original plan and reported execution remain separately bound below.
	if s.Kind != SourceKind || s.DatabaseSchema != dbschema.Current || s.SourceVersion < 1 || s.SourceVersion > 1000000000 || s.RepairGeneration < 1 || s.RepairGeneration > 1000000000 || s.Binding.CredentialGeneration < 0 || s.Binding.CredentialGeneration > 1000000000 || !text(s.Binding.Site, 256) || !text(s.Binding.SourceAssetID, 512) || s.ProposerID == s.ApproverID || evidence.Hash(binding) != s.BindingSHA256 || evidence.Hash([]byte(s.PlanJSON)) != s.PlanSHA256 || evidence.Hash([]byte(s.ChallengeJSON)) != s.ChallengeSHA256 || challenge.Operation != s.Operation || challenge.CollectorID != s.Binding.CollectorID || challenge.RepairID != s.RepairID || challenge.Revision != s.Binding.DefinitionSHA256 || challenge.ConfigurationSHA256 != configurationDigest || s.Operation == "quarantine" && challenge.FenceObservationSHA256 != plan.LocalFenceSHA256 {
		return s, fmt.Errorf("invalid mismatched authority binding")
	}
	captured, e1 := clock(s.CapturedAt)
	expires, e2 := clock(s.ExpiresAt)
	approved, e3 := clock(s.ApprovedAt)
	approvalEnd, e4 := clock(s.ApprovalExpiresAt)
	hostStart, _ := clock(challenge.CreatedAt)
	hostEnd, _ := clock(challenge.ExpiresAt)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || captured.After(now) || captured.Before(hostStart) || !now.Before(expires) || !expires.After(captured) || expires.Sub(captured) > Lifetime || expires.After(hostEnd) || expires.After(approvalEnd) || approved.After(captured) || !approvalEnd.After(approved) || approvalEnd.Sub(approved) > time.Hour {
		return s, fmt.Errorf("invalid expired authority clock")
	}
	if s.Operation == "quarantine" {
		if s.ExecutionSHA256 != "" || s.ExecutorID != "" || s.ReleasedBy != "" || s.ReleasedAt != "" {
			return s, fmt.Errorf("invalid execution already reported")
		}
	} else if s.Operation == "release" {
		released, err := clock(s.ReleasedAt)
		if !Digest(s.ExecutionSHA256) || !evidence.UUID.MatchString(s.ExecutorID) || !evidence.UUID.MatchString(s.ReleasedBy) || err != nil || released.After(captured) || s.ReleasedBy == s.ProposerID || s.ReleasedBy == s.ExecutorID || s.RequestedBy != s.ReleasedBy {
			return s, fmt.Errorf("invalid independent release authority")
		}
	} else if s.Operation == "backout" {
		if s.RequestedBy != s.ProposerID || !evidence.UUID.MatchString(s.ExecutorID) || s.ExecutionSHA256 != backout.QuarantineReportSHA256 || s.ReleasedBy != "" || s.ReleasedAt != "" || backout.RepairID != s.RepairID || backout.FenceNonce != challenge.FenceNonce || backout.FenceSHA256 != challenge.FenceSHA256 {
			return s, fmt.Errorf("invalid independent backout authority")
		}
	} else {
		return s, fmt.Errorf("invalid authority operation")
	}
	if s.BackoutRetry != nil {
		if err := ValidateBackoutRetry(*s.BackoutRetry, s, now); err != nil {
			return s, err
		}
	}
	return s, nil
}
func message(e envelope) []byte {
	return []byte(SignedKind + "\x00" + e.KeyID + "\x00" + e.SignedAt + "\x00" + e.PayloadSHA256)
}
func Seal(raw []byte, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	source, err := ParseSource(raw, now)
	if err != nil {
		return nil, err
	}
	if len(key) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 signing key")
	}
	captured, _ := clock(source.CapturedAt)
	if now.Before(captured) {
		return nil, fmt.Errorf("invalid signing clock")
	}
	e := envelope{Kind: SignedKind, KeyID: evidence.Hash(key.Public().(ed25519.PublicKey)), SignedAt: now.UTC().Format(time.RFC3339Nano), PayloadSHA256: evidence.Hash(raw), PayloadBase64: base64.StdEncoding.EncodeToString(raw)}
	e.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(e)))
	sealed, err := json.Marshal(e)
	if len(sealed) > MaxBytes {
		return nil, fmt.Errorf("authority envelope exceeds bound")
	}
	return sealed, err
}
func Verify(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (Verified, error) {
	var v Verified
	var e envelope
	if len(key) != ed25519.PublicKeySize || !Digest(expected) || evidence.Hash(raw) != expected || Exact(raw, &e) != nil || e.Kind != SignedKind || e.KeyID != evidence.Hash(key) {
		return v, fmt.Errorf("invalid authority envelope identity")
	}
	payload, err := base64.StdEncoding.Strict().DecodeString(e.PayloadBase64)
	if err != nil || evidence.Hash(payload) != e.PayloadSHA256 {
		return v, fmt.Errorf("invalid authority payload")
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(e.Signature)
	if err != nil || !ed25519.Verify(key, message(e), sig) {
		return v, fmt.Errorf("invalid authority signature")
	}
	s, err := ParseSource(payload, now)
	if err != nil {
		return v, err
	}
	signed, err := clock(e.SignedAt)
	captured, _ := clock(s.CapturedAt)
	if err != nil || signed.After(now) || signed.Before(captured) {
		return v, fmt.Errorf("invalid authority signing clock")
	}
	return Verified{Source: s, EnvelopeSHA256: expected, KeyID: e.KeyID, SignedAt: e.SignedAt, CurrentAuthorityClaimRequired: true}, nil
}
