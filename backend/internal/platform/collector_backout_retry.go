package platform

import (
	"context"
	"encoding/json"
	"time"

	"noc.local/platform/internal/collectorauth"
)

func retainedBackoutSource(value Object) (collectorauth.Source, error) {
	when, err := time.Parse(time.RFC3339Nano, Str(value, "captured_at"))
	if err != nil {
		return collectorauth.Source{}, ErrConflict
	}
	source, err := collectorauth.ParseSource(Marshal(value), when)
	if err != nil || source.Operation != "backout" {
		return source, ErrConflict
	}
	return source, nil
}

func (t *Tx) currentBackoutRetryReviewer(ctx context.Context, row Object, source collectorauth.Source) error {
	backout := monitoringProfile(monitoringProfile(row, "collector_repair"), "backout")
	previous := monitoringProfile(backout, "previous_host_claim")
	if _, exists := backout["previous_host_claim"]; !exists {
		if source.BackoutRetry != nil {
			return ErrConflict
		}
		return nil
	}
	if source.BackoutRetry == nil || !bytesEqualObject(source.BackoutRetry, monitoringProfile(backout, "previous_retry_review")) || source.BackoutRetry.AuthorityID != Str(previous, "authority_id") || source.BackoutRetry.ClaimNonce != Str(previous, "claim_nonce") || source.BackoutRetry.PriorClaimSHA256 != HashToken(string(Marshal(previous))) || source.BackoutRetry.SignedSHA256 != Str(previous, "signed_sha256") || collectorauth.ValidateBackoutRetry(*source.BackoutRetry, source, t.now) != nil {
		return ErrConflict
	}
	return t.collectorRepairMembers(ctx, row, map[string]string{source.BackoutRetry.ReviewedBy: "approve"})
}

func (s *Server) reviewCollectorBackoutClaim(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (Object, error) {
	repair := monitoringProfile(row, "collector_repair")
	backout := monitoringProfile(repair, "backout")
	source, err := retainedBackoutSource(monitoringProfile(backout, "host_authorization"))
	if err != nil {
		return nil, err
	}
	_, binding, err := s.currentCollectorBackout(ctx, t, row, Principal{ID: source.RequestedBy})
	if err != nil || !bytesEqualObject(binding, source.Binding) || source.RepairGeneration != Num(row, "collector_repair_generation") || source.RepairID != Str(repair, "id") {
		return nil, ErrConflict
	}
	claimObject := monitoringProfile(backout, "host_claim")
	claim, err := retainedCollectorHostClaim(claimObject, source)
	if err != nil {
		return nil, err
	}
	until, _ := time.Parse(time.RFC3339Nano, claim.ValidUntil)
	e, err := collectorauth.ParseBackoutRetryEvidence(Str(body, "evidence_json"))
	observed, _ := time.Parse(time.RFC3339Nano, e.ObservedAt)
	if err != nil || t.now.Before(until) || observed.Before(until) || observed.After(t.now) || t.now.Sub(observed) > time.Hour || p.ID == source.RequestedBy || p.ID == source.ExecutorID || expected != Num(row, "version") || expected != source.SourceVersion+1 || Str(body, "repair_id") != source.RepairID || Str(body, "plan_sha256") != source.PlanSHA256 || Str(body, "authority_id") != source.ID || Str(body, "claim_nonce") != claim.ClaimNonce || Str(body, "evidence_sha256") != HashToken(Str(body, "evidence_json")) || e.AuthorityID != source.ID || e.ClaimNonce != claim.ClaimNonce || e.PriorClaimSHA256 != HashToken(string(Marshal(claimObject))) || e.SignedSHA256 != claim.SignedSHA256 {
		return nil, ErrConflict
	}
	if _, exists := backout["host_retry_review"]; exists {
		return nil, ErrConflict
	}
	if history := monitoringProfile(backout, "attempt_history"); len(history) >= 100 {
		return nil, ErrConflict
	}
	review := collectorauth.BackoutRetryReview{Format: "collector-backout-retry-review-v1", AuthorityID: source.ID, RepairID: source.RepairID, PlanSHA256: source.PlanSHA256, ClaimNonce: claim.ClaimNonce, PriorClaimSHA256: e.PriorClaimSHA256, SignedSHA256: e.SignedSHA256, EvidenceJSON: Str(body, "evidence_json"), EvidenceSHA256: Str(body, "evidence_sha256"), ReviewedBy: p.ID, ReviewedAt: Stamp(t.now), ReviewedConnectorVersion: expected + 1, VerificationStatus: "operator_report_only", DecisionAuthority: "fresh_backout_capture_only"}
	prospective := source
	prospective.ID = ID()
	prospective.SourceVersion = expected + 2
	prospective.CapturedAt = Stamp(t.now)
	prospective.BackoutRetry = &review
	if collectorauth.ValidateBackoutRetry(review, prospective, t.now) != nil {
		return nil, ErrConflict
	}
	var installation string
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&installation); err != nil {
			return nil, err
		}
	} else {
		installation = t.mem.InstallationID
	}
	if installation != source.InstallationID {
		return nil, ErrConflict
	}
	backout["host_retry_review"] = review
	repair["backout"] = backout
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, expected); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.backout_claim_reviewed", Str(row, "id"), Object{"review": review, "admission_fenced": true}); err != nil {
		return nil, err
	}
	var result Object
	_ = json.Unmarshal(Marshal(review), &result)
	return result, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (t *Tx) retainBackoutRetry(ctx context.Context, row Object, backout Object, out *collectorauth.Source, expected int64) error {
	claimObject := monitoringProfile(backout, "host_claim")
	prior, err := retainedBackoutSource(monitoringProfile(backout, "host_authorization"))
	if err != nil {
		return err
	}
	claim, err := retainedCollectorHostClaim(claimObject, prior)
	if err != nil {
		return err
	}
	until, _ := time.Parse(time.RFC3339Nano, claim.ValidUntil)
	var review collectorauth.BackoutRetryReview
	if collectorauth.Exact(Marshal(monitoringProfile(backout, "host_retry_review")), &review) != nil || review.ReviewedConnectorVersion != expected || review.AuthorityID != prior.ID || review.ClaimNonce != claim.ClaimNonce || review.PriorClaimSHA256 != HashToken(string(Marshal(claimObject))) || review.SignedSHA256 != claim.SignedSHA256 || t.now.Before(until) || !bytesEqualObject(prior.Binding, out.Binding) || prior.PlanJSON != out.PlanJSON || prior.RepairGeneration != out.RepairGeneration || prior.InstallationID != out.InstallationID || prior.RequestedBy != out.RequestedBy || prior.ApproverID != out.ApproverID || prior.ApprovedAt != out.ApprovedAt || prior.ApprovalExpiresAt != out.ApprovalExpiresAt || prior.ExecutionSHA256 != out.ExecutionSHA256 || prior.ExecutorID != out.ExecutorID {
		return ErrConflict
	}
	out.BackoutRetry = &review
	if collectorauth.ValidateBackoutRetry(review, *out, t.now) != nil {
		return ErrConflict
	}
	if err := t.collectorRepairMembers(ctx, row, map[string]string{review.ReviewedBy: "approve"}); err != nil {
		return err
	}
	history := monitoringProfile(backout, "attempt_history")
	if _, exists := backout["attempt_history"]; exists && len(history) == 0 {
		return ErrConflict
	}
	if history == nil {
		history = Object{}
	}
	if _, exists := history[prior.ID]; exists || len(history) >= 100 {
		return ErrConflict
	}
	history[prior.ID] = Object{"source": Clone(monitoringProfile(backout, "host_authorization")), "claim": Clone(claimObject), "review": review}
	backout["attempt_history"] = history
	backout["previous_host_claim"] = Clone(claimObject)
	backout["previous_retry_review"] = review
	delete(backout, "host_claim")
	delete(backout, "host_retry_review")
	return nil
}
