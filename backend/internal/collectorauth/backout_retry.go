package collectorauth

import (
	"fmt"
	"time"

	"noc.local/platform/internal/evidence"
)

// This is an operator-reviewed local observation, never an execution claim.
type BackoutRetryEvidence struct {
	Format                string    `json:"format"`
	AuthorityID           string    `json:"authority_id"`
	RepairID              string    `json:"repair_id"`
	PlanSHA256            string    `json:"plan_sha256"`
	ClaimNonce            string    `json:"claim_nonce"`
	PriorClaimSHA256      string    `json:"prior_claim_sha256"`
	SignedSHA256          string    `json:"signed_sha256"`
	ConfigurationSHA256   string    `json:"configuration_sha256"`
	FenceNonce            string    `json:"fence_nonce"`
	FenceSHA256           string    `json:"fence_sha256"`
	OriginalInode         [2]uint64 `json:"original_inode"`
	CurrentInode          [2]uint64 `json:"current_inode"`
	CurrentTreeSHA256     string    `json:"current_tree_sha256"`
	CurrentSnapshotSHA256 string    `json:"current_snapshot_sha256"`
	Outcome               string    `json:"outcome"`
	ObservedAt            string    `json:"observed_at"`
}

type BackoutRetryReview struct {
	Format                   string `json:"format"`
	AuthorityID              string `json:"authority_id"`
	RepairID                 string `json:"repair_id"`
	PlanSHA256               string `json:"plan_sha256"`
	ClaimNonce               string `json:"claim_nonce"`
	PriorClaimSHA256         string `json:"prior_claim_sha256"`
	SignedSHA256             string `json:"signed_sha256"`
	EvidenceJSON             string `json:"evidence_json"`
	EvidenceSHA256           string `json:"evidence_sha256"`
	ReviewedBy               string `json:"reviewed_by"`
	ReviewedAt               string `json:"reviewed_at"`
	ReviewedConnectorVersion int64  `json:"reviewed_connector_version"`
	VerificationStatus       string `json:"verification_status"`
	DecisionAuthority        string `json:"decision_authority"`
}

func ParseBackoutRetryEvidence(raw string) (BackoutRetryEvidence, error) {
	var e BackoutRetryEvidence
	if len(raw) > 4000 || Exact([]byte(raw), &e) != nil {
		return e, fmt.Errorf("invalid backout retry evidence")
	}
	for _, id := range []string{e.AuthorityID, e.RepairID, e.ClaimNonce, e.FenceNonce} {
		if !evidence.UUID.MatchString(id) {
			return e, fmt.Errorf("invalid backout retry UUID")
		}
	}
	for _, d := range []string{e.PlanSHA256, e.PriorClaimSHA256, e.SignedSHA256, e.ConfigurationSHA256, e.FenceSHA256, e.CurrentTreeSHA256, e.CurrentSnapshotSHA256} {
		if !Digest(d) {
			return e, fmt.Errorf("invalid backout retry digest")
		}
	}
	if _, err := clock(e.ObservedAt); err != nil || e.Format != "collector-backout-retry-evidence-v1" || e.Outcome != "backout_not_observed_keep_fenced" || e.OriginalInode[1] == 0 || e.CurrentInode[1] == 0 || e.OriginalInode == e.CurrentInode || e.OriginalInode[0] != e.CurrentInode[0] {
		return e, fmt.Errorf("invalid backout retry observation")
	}
	return e, nil
}

func ValidateBackoutRetry(r BackoutRetryReview, s Source, now time.Time) error {
	e, err := ParseBackoutRetryEvidence(r.EvidenceJSON)
	plan, pe := ParseBackoutPlan(s.PlanJSON)
	reviewed, re := clock(r.ReviewedAt)
	observed, oe := clock(e.ObservedAt)
	captured, ce := clock(s.CapturedAt)
	if err != nil || pe != nil || re != nil || oe != nil || ce != nil || s.Operation != "backout" || r.Format != "collector-backout-retry-review-v1" || r.VerificationStatus != "operator_report_only" || r.DecisionAuthority != "fresh_backout_capture_only" || !evidence.UUID.MatchString(r.ReviewedBy) || r.ReviewedBy == s.RequestedBy || r.ReviewedBy == s.ExecutorID || r.ReviewedConnectorVersion < 1 || r.ReviewedConnectorVersion != s.SourceVersion-1 || r.AuthorityID == s.ID || r.RepairID != s.RepairID || r.PlanSHA256 != s.PlanSHA256 || r.EvidenceSHA256 != evidence.Hash([]byte(r.EvidenceJSON)) || r.AuthorityID != e.AuthorityID || r.RepairID != e.RepairID || r.PlanSHA256 != e.PlanSHA256 || r.ClaimNonce != e.ClaimNonce || r.PriorClaimSHA256 != e.PriorClaimSHA256 || r.SignedSHA256 != e.SignedSHA256 || e.ConfigurationSHA256 != plan.ConfigurationSHA256 || e.FenceNonce != plan.FenceNonce || e.FenceSHA256 != plan.FenceSHA256 || e.OriginalInode != plan.OriginalInode || e.CurrentInode != plan.CurrentInode || e.CurrentTreeSHA256 != plan.CurrentTreeSHA256 || e.CurrentSnapshotSHA256 != plan.CurrentSnapshotSHA256 || observed.After(reviewed) || reviewed.After(captured) || captured.After(now) || captured.Sub(observed) > time.Hour {
		return fmt.Errorf("invalid backout retry review binding")
	}
	return nil
}
