package collectorauth

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"

	"noc.local/platform/internal/evidence"
)

func TestCollectorBackoutAuthorityBindsOriginalAndCurrentPlanWithoutReleasePower(t *testing.T) {
	s, _, key, now := fixtureSource(t)
	hash := strings.Repeat("a", 64)
	var c Challenge
	_ = json.Unmarshal([]byte(s.ChallengeJSON), &c)
	c.Operation = "backout"
	p := BackoutPlan{Format: "collector-backout-plan-v1", QuarantineAuthorityID: s.ID, RepairID: s.RepairID, QuarantinePlanSHA256: hash, QuarantineJournalSHA256: hash, QuarantineReportSHA256: hash, ArchiveSHA256: hash, ManifestSHA256: hash, SelectionSHA256: hash, ConfigurationSHA256: hash, FenceNonce: c.FenceNonce, FenceSHA256: c.FenceSHA256, OriginalInode: [2]uint64{5, 10}, CurrentInode: [2]uint64{5, 11}, OriginalNativeSHA256: hash, CurrentTreeSHA256: hash, CurrentSnapshotSHA256: hash, RestoreAction: "restore_original_keep_fenced", DuplicateDeliveryStatus: "unverified", CustodyReference: "Exact current backout authority fixture"}
	praw, _ := json.Marshal(p)
	craw, _ := json.Marshal(c)
	s.Operation = "backout"
	s.ExecutorID = s.ID
	s.ExecutionSHA256 = hash
	s.PlanJSON = string(praw)
	s.PlanSHA256 = evidence.Hash(praw)
	s.ChallengeJSON = string(craw)
	s.ChallengeSHA256 = evidence.Hash(craw)
	raw, _ := json.Marshal(s)
	sealed, err := Seal(raw, key, now)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Verify(sealed, key.Public().(ed25519.PublicKey), evidence.Hash(sealed), now)
	if err != nil || v.Source.PlanJSON != s.PlanJSON || !v.CurrentAuthorityClaimRequired {
		t.Fatal(err)
	}
	for _, op := range []string{"release", "quarantine"} {
		changed := s
		changed.Operation = op
		raw, _ := json.Marshal(changed)
		if _, err := ParseSource(raw, now); err == nil {
			t.Fatal("backout plan reused for", op)
		}
	}
	for _, field := range []string{"release power", "report", "fence"} {
		changed := s
		switch field {
		case "release power":
			changed.ReleasedBy = s.ApproverID
			changed.ReleasedAt = s.CapturedAt
		case "report":
			changed.ExecutionSHA256 = strings.Repeat("b", 64)
		case "fence":
			p.FenceNonce = s.ApproverID
			praw, _ = json.Marshal(p)
			changed.PlanJSON = string(praw)
			changed.PlanSHA256 = evidence.Hash(praw)
		}
		raw, _ := json.Marshal(changed)
		if _, err := ParseSource(raw, now); err == nil {
			t.Fatal("changed backout binding accepted", field)
		}
	}
}

func TestCollectorBackoutPlanRejectsMalformedAndContradictoryPreservation(t *testing.T) {
	hash := strings.Repeat("a", 64)
	id := "10000000-0000-4000-8000-000000000001"
	p := BackoutPlan{Format: "collector-backout-plan-v1", QuarantineAuthorityID: id, RepairID: id, QuarantinePlanSHA256: hash, QuarantineJournalSHA256: hash, QuarantineReportSHA256: hash, ArchiveSHA256: hash, ManifestSHA256: hash, SelectionSHA256: hash, ConfigurationSHA256: hash, FenceNonce: id, FenceSHA256: hash, OriginalInode: [2]uint64{5, 10}, CurrentInode: [2]uint64{5, 11}, OriginalNativeSHA256: hash, CurrentTreeSHA256: hash, CurrentSnapshotSHA256: hash, RestoreAction: "restore_original_keep_fenced", DuplicateDeliveryStatus: "unverified", CustodyReference: "fixture"}
	raw, _ := json.Marshal(p)
	for _, changed := range []string{strings.Replace(string(raw), "\"current_inode\":[5,11]", "\"current_inode\":[5,10]", 1), strings.Replace(string(raw), "\"current_inode\":[5,11]", "\"current_inode\":[6,11]", 1), strings.Replace(string(raw), "\"current_inode\":[5,11]", "\"current_inode\":[5,true]", 1), strings.Replace(string(raw), "\"current_inode\":[5,11]", "\"current_inode\":null", 1), strings.Replace(string(raw), "\"current_inode\"", "\"Current_Inode\"", 1), strings.Replace(string(raw), "restore_original_keep_fenced", "restore_and_restart", 1), strings.Replace(string(raw), "\"duplicate_delivery_status\":\"unverified\"", "\"duplicate_delivery_status\":\"verified\"", 1), strings.Replace(string(raw), "\"format\":", "\"format\":\"collector-backout-plan-v1\",\"format\":", 1)} {
		if _, err := ParseBackoutPlan(changed); err == nil {
			t.Fatal("invalid backout plan accepted", changed)
		}
	}
}

func TestCollectorBackoutRetrySignatureBindsReviewAndRejectsAmbiguousExtension(t *testing.T) {
	s, _, key, now := fixtureSource(t)
	hash := strings.Repeat("a", 64)
	var c Challenge
	_ = json.Unmarshal([]byte(s.ChallengeJSON), &c)
	c.Operation = "backout"
	p := BackoutPlan{Format: "collector-backout-plan-v1", QuarantineAuthorityID: s.ID, RepairID: s.RepairID, QuarantinePlanSHA256: hash, QuarantineJournalSHA256: hash, QuarantineReportSHA256: hash, ArchiveSHA256: hash, ManifestSHA256: hash, SelectionSHA256: hash, ConfigurationSHA256: hash, FenceNonce: c.FenceNonce, FenceSHA256: c.FenceSHA256, OriginalInode: [2]uint64{5, 10}, CurrentInode: [2]uint64{5, 11}, OriginalNativeSHA256: hash, CurrentTreeSHA256: hash, CurrentSnapshotSHA256: hash, RestoreAction: "restore_original_keep_fenced", DuplicateDeliveryStatus: "unverified", CustodyReference: "retry signature fixture"}
	raw, _ := json.Marshal(p)
	s.PlanJSON = string(raw)
	s.PlanSHA256 = evidence.Hash(raw)
	raw, _ = json.Marshal(c)
	s.ChallengeJSON = string(raw)
	s.ChallengeSHA256 = evidence.Hash(raw)
	s.Operation = "backout"
	s.ExecutionSHA256 = hash
	s.ExecutorID = s.ID
	e := BackoutRetryEvidence{Format: "collector-backout-retry-evidence-v1", AuthorityID: s.ApproverID, RepairID: s.RepairID, PlanSHA256: s.PlanSHA256, ClaimNonce: s.ID, PriorClaimSHA256: hash, SignedSHA256: hash, ConfigurationSHA256: p.ConfigurationSHA256, FenceNonce: p.FenceNonce, FenceSHA256: p.FenceSHA256, OriginalInode: p.OriginalInode, CurrentInode: p.CurrentInode, CurrentTreeSHA256: p.CurrentTreeSHA256, CurrentSnapshotSHA256: p.CurrentSnapshotSHA256, Outcome: "backout_not_observed_keep_fenced", ObservedAt: s.CapturedAt}
	eraw, _ := json.Marshal(e)
	review := BackoutRetryReview{Format: "collector-backout-retry-review-v1", AuthorityID: e.AuthorityID, RepairID: e.RepairID, PlanSHA256: e.PlanSHA256, ClaimNonce: e.ClaimNonce, PriorClaimSHA256: e.PriorClaimSHA256, SignedSHA256: e.SignedSHA256, EvidenceJSON: string(eraw), EvidenceSHA256: evidence.Hash(eraw), ReviewedBy: s.ApproverID, ReviewedAt: s.CapturedAt, ReviewedConnectorVersion: s.SourceVersion - 1, VerificationStatus: "operator_report_only", DecisionAuthority: "fresh_backout_capture_only"}
	s.BackoutRetry = &review
	raw, _ = json.Marshal(s)
	sealed, err := Seal(raw, key, now)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(sealed, key.Public().(ed25519.PublicKey), evidence.Hash(sealed), now)
	if err != nil || verified.Source.BackoutRetry == nil || verified.Source.BackoutRetry.EvidenceJSON != review.EvidenceJSON {
		t.Fatal("review not bound", err)
	}
	for _, scenario := range []string{"self review", "foreign operation", "changed evidence", "wrong version", "null", "unknown", "alias"} {
		changed := s
		r := review
		changed.BackoutRetry = &r
		switch scenario {
		case "self review":
			r.ReviewedBy = s.RequestedBy
		case "foreign operation":
			changed.Operation = "quarantine"
		case "changed evidence":
			r.EvidenceJSON += " "
		case "wrong version":
			r.ReviewedConnectorVersion++
		}
		raw, _ = json.Marshal(changed)
		var value map[string]any
		_ = json.Unmarshal(raw, &value)
		switch scenario {
		case "null":
			value["backout_retry"] = nil
		case "unknown":
			value["backout_retry"].(map[string]any)["extra"] = true
		case "alias":
			value["Backout_Retry"] = value["backout_retry"]
			delete(value, "backout_retry")
		}
		raw, _ = json.Marshal(value)
		if _, err := Seal(raw, key, now); err == nil {
			t.Fatal("unsafe retry signature", scenario)
		}
	}
}
