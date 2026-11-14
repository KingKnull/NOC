package platform

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"noc.local/platform/internal/dbschema"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/collectorauth"
)

type collectorHostClaim struct {
	Format                  string `json:"format"`
	AuthorityID             string `json:"authority_id"`
	RepairID                string `json:"repair_id"`
	Operation               string `json:"operation"`
	ChallengeSHA256         string `json:"challenge_sha256"`
	SignedSHA256            string `json:"signed_sha256"`
	ClaimNonce              string `json:"claim_nonce"`
	ClaimedBy               string `json:"claimed_by"`
	ClaimedAt               string `json:"claimed_at"`
	ValidUntil              string `json:"valid_until"`
	SourceVersion           int64  `json:"source_version"`
	ConnectorVersion        int64  `json:"connector_version"`
	HostExecutionStatus     string `json:"host_execution_status"`
	LocalFenceReleaseStatus string `json:"local_fence_release_status"`
}

type collectorHostClaimReview struct {
	RepairID                 string `json:"repair_id"`
	PlanSHA256               string `json:"plan_sha256"`
	ExecutionSHA256          string `json:"execution_sha256"`
	AuthorityID              string `json:"authority_id"`
	ClaimNonce               string `json:"claim_nonce"`
	ReviewSHA256             string `json:"review_sha256"`
	ReviewEvidence           string `json:"review_evidence"`
	LocalFenceReleaseStatus  string `json:"local_fence_release_status"`
	Format                   string `json:"format"`
	ReviewedBy               string `json:"reviewed_by"`
	ReviewedAt               string `json:"reviewed_at"`
	ReviewedConnectorVersion int64  `json:"reviewed_connector_version"`
	PriorClaimSHA256         string `json:"prior_claim_sha256"`
	VerificationStatus       string `json:"verification_status"`
	DecisionAuthority        string `json:"decision_authority"`
}

func retainedCollectorHostClaim(value Object, source collectorauth.Source) (collectorHostClaim, error) {
	var c collectorHostClaim
	if collectorauth.Exact(Marshal(value), &c) != nil {
		return c, ErrConflict
	}
	start, e1 := time.Parse(time.RFC3339Nano, c.ClaimedAt)
	end, e2 := time.Parse(time.RFC3339Nano, c.ValidUntil)
	captured, e3 := time.Parse(time.RFC3339Nano, source.CapturedAt)
	expires, e4 := time.Parse(time.RFC3339Nano, source.ExpiresAt)
	if c.Format != "collector-host-claim-v1" || c.AuthorityID != source.ID || c.RepairID != source.RepairID || c.Operation != source.Operation || c.ChallengeSHA256 != source.ChallengeSHA256 || !collectorauth.Digest(c.SignedSHA256) || !validID.MatchString(c.ClaimNonce) || c.ClaimedBy != source.RequestedBy || c.SourceVersion != source.SourceVersion || c.ConnectorVersion != source.SourceVersion+1 || c.HostExecutionStatus != "not_observed" || c.LocalFenceReleaseStatus != "not_performed" || e1 != nil || e2 != nil || e3 != nil || e4 != nil || start.Before(captured) || !end.After(start) || end.Sub(start) > collectorauth.ClaimLifetime || end.After(expires) {
		return c, ErrConflict
	}
	return c, nil
}

// A report allows a NEW review/capture, never resumes an old consumed claim.
// Host blocking is asserted by the operator; the API has no host proof here.
func (s *Server) reviewCollectorHostClaim(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (Object, error) {
	if _, _, err := t.collectorRepairAuthority(ctx, row, p, "collector-repair-release"); err != nil {
		return nil, err
	}
	repair := monitoringProfile(row, "collector_repair")
	var source collectorauth.Source
	old := monitoringProfile(repair, "host_authorization")
	captured, err := time.Parse(time.RFC3339Nano, Str(old, "captured_at"))
	if err != nil {
		return nil, ErrConflict
	}
	source, err = collectorauth.ParseSource(Marshal(old), captured)
	if err != nil || source.Operation != "release" || source.RepairID != Str(repair, "id") {
		return nil, ErrConflict
	}
	claimObject := monitoringProfile(repair, "host_claim")
	claim, err := retainedCollectorHostClaim(claimObject, source)
	if err != nil {
		return nil, err
	}
	until, _ := time.Parse(time.RFC3339Nano, claim.ValidUntil)
	if t.now.Before(until) || p.ID == claim.ClaimedBy || p.ID == source.ProposerID || p.ID == source.ExecutorID || Num(row, "version") != expected || Str(body, "repair_id") != source.RepairID || Str(body, "plan_sha256") != source.PlanSHA256 || Str(body, "execution_sha256") != source.ExecutionSHA256 || Str(body, "authority_id") != source.ID || Str(body, "claim_nonce") != claim.ClaimNonce || Str(body, "local_fence_release_status") != "not_committed_block_verified" || !collectorauth.Digest(Str(body, "review_sha256")) || HashToken(Str(body, "review_evidence")) != Str(body, "review_sha256") || strings.TrimSpace(Str(body, "review_evidence")) == "" || utf8.RuneCountInString(Str(body, "review_evidence")) > 4000 {
		return nil, ErrConflict
	}
	binding, err := s.collectorHostBinding(ctx, t, row, Principal{ID: source.RequestedBy}, "release")
	if err != nil || !bytesEqualObject(binding, source.Binding) {
		return nil, ErrConflict
	}
	if err := s.currentRetainedReleaseSource(ctx, t, row, source, binding); err != nil {
		return nil, err
	}
	if _, exists := repair["host_claim_review"]; exists {
		return nil, ErrConflict
	}
	review := Clone(body)
	review["format"] = "collector-host-claim-review-v1"
	review["reviewed_by"] = p.ID
	review["reviewed_at"] = Stamp(t.now)
	review["reviewed_connector_version"] = expected + 1
	review["prior_claim_sha256"] = HashToken(string(Marshal(claimObject)))
	review["verification_status"] = "operator_report_only"
	review["decision_authority"] = "fresh_release_capture_only"
	repair["host_claim_review"] = review
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, expected); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.host_claim_reviewed", Str(row, "id"), review); err != nil {
		return nil, err
	}
	return review, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func bytesEqualObject(a, b any) bool {
	var left, right Object
	if json.Unmarshal(Marshal(a), &left) != nil || json.Unmarshal(Marshal(b), &right) != nil {
		return false
	}
	return string(Marshal(left)) == string(Marshal(right))
}

func (s *Server) currentRetainedReleaseSource(ctx context.Context, t *Tx, row Object, source collectorauth.Source, binding collectorauth.Binding) error {
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(repair, "proposal")
	approval := monitoringProfile(repair, "approval")
	execution := monitoringProfile(repair, "execution")
	if source.Operation != "release" || source.RepairID != Str(repair, "id") || source.RepairGeneration != Num(row, "collector_repair_generation") || !bytesEqualObject(binding, source.Binding) || source.PlanJSON != Str(proposal, "plan_json") || source.PlanSHA256 != Str(proposal, "plan_sha256") || source.ProposerID != Str(proposal, "requested_by") || source.ApproverID != Str(approval, "approved_by") || source.ApprovedAt != Str(approval, "approved_at") || source.ApprovalExpiresAt != Str(approval, "expires_at") || source.ExecutionSHA256 != Str(execution, "execution_sha256") || source.ExecutorID != Str(execution, "reported_by") || source.ReleasedBy != Str(repair, "released_by") || source.ReleasedAt != Str(repair, "released_at") {
		return ErrConflict
	}
	var installation string
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&installation); err != nil {
			return err
		}
	} else {
		installation = t.mem.InstallationID
	}
	if installation != source.InstallationID {
		return ErrConflict
	}
	return nil
}

func (t *Tx) currentCollectorClaimReview(ctx context.Context, row Object, review, claim Object, version int64) error {
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(repair, "proposal")
	execution := monitoringProfile(repair, "execution")
	var r collectorHostClaimReview
	if collectorauth.Exact(Marshal(review), &r) != nil {
		return ErrConflict
	}
	reviewed, e1 := time.Parse(time.RFC3339Nano, r.ReviewedAt)
	until, e2 := time.Parse(time.RFC3339Nano, Str(claim, "valid_until"))
	if r.Format != "collector-host-claim-review-v1" || r.ReviewedConnectorVersion != version || r.RepairID != Str(repair, "id") || r.PlanSHA256 != Str(proposal, "plan_sha256") || r.ExecutionSHA256 != Str(execution, "execution_sha256") || r.VerificationStatus != "operator_report_only" || r.DecisionAuthority != "fresh_release_capture_only" || r.AuthorityID != Str(claim, "authority_id") || r.ClaimNonce != Str(claim, "claim_nonce") || r.PriorClaimSHA256 != HashToken(string(Marshal(claim))) || r.LocalFenceReleaseStatus != "not_committed_block_verified" || HashToken(r.ReviewEvidence) != r.ReviewSHA256 || strings.TrimSpace(r.ReviewEvidence) == "" || utf8.RuneCountInString(r.ReviewEvidence) > 4000 || !validID.MatchString(r.ReviewedBy) || r.ReviewedBy == Str(claim, "claimed_by") || r.ReviewedBy == Str(proposal, "requested_by") || r.ReviewedBy == Str(execution, "reported_by") || e1 != nil || e2 != nil || reviewed.Before(until) || reviewed.After(t.now) {
		return ErrConflict
	}
	return t.collectorRepairMembers(ctx, row, map[string]string{r.ReviewedBy: "approve"})
}

func (s *Server) collectorHostBinding(ctx context.Context, t *Tx, row Object, p Principal, operation string) (collectorauth.Binding, error) {
	var out collectorauth.Binding
	action := "collector-repair-execution"
	if operation == "release" {
		action = "collector-repair-release"
	}
	_, binding, err := t.collectorRepairAuthority(ctx, row, p, action)
	if err != nil {
		return out, err
	}
	repair := monitoringProfile(row, "collector_repair")
	if Str(repair, "binding_sha256") != HashToken(string(Marshal(binding))) {
		return out, ErrConflict
	}
	proposal := monitoringProfile(repair, "proposal")
	approval := monitoringProfile(repair, "approval")
	execution := monitoringProfile(repair, "execution")
	if Str(proposal, "plan_sha256") == "" || Str(proposal, "plan_sha256") != HashToken(Str(proposal, "plan_json")) || Str(approval, "plan_sha256") != Str(proposal, "plan_sha256") || Str(approval, "approved_by") == Str(proposal, "requested_by") {
		return out, ErrConflict
	}
	expiry, err := time.Parse(time.RFC3339Nano, Str(approval, "expires_at"))
	if err != nil || !t.now.Before(expiry) {
		return out, ErrConflict
	}
	roles := map[string]string{Str(proposal, "requested_by"): "engineer", Str(approval, "approved_by"): "approve"}
	if operation == "quarantine" {
		if !collectorRepairFenced(row) || Str(repair, "state") != "approved" || len(execution) != 0 {
			return out, ErrConflict
		}
	} else if operation == "release" {
		if collectorRepairFenced(row) || Str(repair, "released_by") != p.ID || len(execution) == 0 || repair["cancelled_without_reported_changes"] != false {
			return out, ErrConflict
		}
		for _, id := range []string{Str(execution, "reported_by"), Str(repair, "released_by")} {
			if roles[id] != "approve" {
				roles[id] = "engineer"
			}
		}
		roles[Str(repair, "released_by")] = "approve"
		previous := monitoringProfile(repair, "previous_host_claim")
		if Str(previous, "operation") == "release" {
			if err := t.currentCollectorClaimReview(ctx, row, monitoringProfile(repair, "previous_host_claim_review"), previous, Num(monitoringProfile(repair, "host_authorization"), "source_version")-1); err != nil {
				return out, err
			}
		}
	} else {
		return out, fmt.Errorf("invalid host operation")
	}
	if err := t.collectorRepairMembers(ctx, row, roles); err != nil {
		return out, err
	}
	return s.collectorCredentialBinding(ctx, t, row, binding)
}

func (s *Server) collectorCredentialBinding(ctx context.Context, t *Tx, row, binding Object) (collectorauth.Binding, error) {
	var out collectorauth.Binding
	var hash string
	var active bool
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT token_hash,active FROM connector_credentials WHERE workspace_id=$1 AND connector_id=$2 FOR SHARE", t.WS, Str(row, "id")).Scan(&hash, &active); err != nil {
			return out, err
		}
	} else {
		s.mu.Lock()
		credential, exists := s.credential[Str(row, "id")]
		s.mu.Unlock()
		hash, active = credential.Hash, exists && credential.WS == t.WS
	}
	if !active || hash == "" {
		return out, ErrConflict
	}
	out = collectorauth.Binding{WorkspaceID: t.WS, CollectorID: Str(row, "id"), Site: Str(binding, "site"), AssetID: Str(binding, "asset_id"), SourceAssetID: Str(binding, "source_asset_id"), DefinitionSHA256: Str(binding, "collector_definition_hash"), CredentialGeneration: Num(binding, "credential_generation"), CredentialFingerprint: HashToken(hash), ProfileSHA256: Str(binding, "monitoring_profile_sha256")}
	return out, nil
}

func (s *Server) captureCollectorHostAuthority(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (collectorauth.Source, error) {
	var out collectorauth.Source
	operation := Str(body, "operation")
	binding, err := s.collectorHostBinding(ctx, t, row, p, operation)
	if err != nil {
		return out, err
	}
	challenge, err := collectorauth.ParseChallenge(Str(body, "challenge_json"), t.now)
	if err != nil {
		return out, err
	}
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(repair, "proposal")
	approval := monitoringProfile(repair, "approval")
	execution := monitoringProfile(repair, "execution")
	if Str(body, "repair_id") != Str(repair, "id") || Str(body, "plan_sha256") != Str(proposal, "plan_sha256") || challenge.RepairID != Str(repair, "id") || challenge.CollectorID != Str(row, "id") || challenge.Operation != operation {
		return out, ErrConflict
	}
	old := monitoringProfile(repair, "host_authorization")
	if _, exists := repair["host_authorization"]; exists && len(old) == 0 {
		return out, ErrConflict
	}
	if len(old) != 0 {
		var prior collectorauth.Source
		if collectorauth.Exact(Marshal(old), &prior) != nil {
			return out, ErrConflict
		}
	}
	if len(old) != 0 && Str(old, "challenge_sha256") == HashToken(Str(body, "challenge_json")) {
		raw := Marshal(old)
		previous, err := collectorauth.ParseSource(raw, t.now)
		if err == nil && previous.RequestedBy == p.ID && previous.Operation == operation && previous.SourceVersion == Num(row, "version") && (expected == previous.SourceVersion || expected+1 == previous.SourceVersion) && len(monitoringProfile(repair, "host_claim")) == 0 {
			return previous, nil
		}
		return out, ErrConflict
	}
	if Num(row, "version") != expected {
		return out, ErrConflict
	}
	// An uncertain prior operation cannot be silently authorized again. Report
	// its outcome first; release is a distinct operation after that report.
	claim := monitoringProfile(repair, "host_claim")
	// A reviewed retry permits one replacement source. Its same-challenge
	// response can be fetched again, but a second capture must not silently
	// consume/renew the review or publish an unclaimable authority snapshot.
	if len(claim) == 0 && Str(monitoringProfile(repair, "previous_host_claim"), "operation") == "release" {
		return out, ErrConflict
	}
	if _, exists := repair["host_claim"]; exists && (len(claim) == 0 || Str(claim, "format") != "collector-host-claim-v1" || !validID.MatchString(Str(claim, "authority_id"))) {
		return out, ErrConflict
	}
	if len(claim) != 0 {
		var prior collectorauth.Source
		captured, err := time.Parse(time.RFC3339Nano, Str(old, "captured_at"))
		if err != nil {
			return out, ErrConflict
		}
		prior, err = collectorauth.ParseSource(Marshal(old), captured)
		if err != nil {
			return out, ErrConflict
		}
		if _, err = retainedCollectorHostClaim(claim, prior); err != nil {
			return out, err
		}
		if operation != "release" || len(execution) == 0 {
			return out, ErrConflict
		}
		if Str(claim, "operation") == "release" {
			if err := s.currentRetainedReleaseSource(ctx, t, row, prior, binding); err != nil {
				return out, err
			}
			if err := t.currentCollectorClaimReview(ctx, row, monitoringProfile(repair, "host_claim_review"), claim, expected); err != nil {
				return out, err
			}
		} else if Str(claim, "operation") != "quarantine" {
			return out, ErrConflict
		}
	}
	var installation string
	schema := dbschema.Current
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT id,(SELECT max(version) FROM schema_migrations) FROM installation_identity WHERE singleton").Scan(&installation, &schema); err != nil {
			return out, err
		}
	} else {
		if t.mem.InstallationID == "" {
			t.mem.InstallationID = ID()
		}
		installation = t.mem.InstallationID
	}
	expires := t.now.Add(collectorauth.Lifetime)
	for _, raw := range []string{challenge.ExpiresAt, Str(approval, "expires_at")} {
		end, _ := time.Parse(time.RFC3339Nano, raw)
		if end.Before(expires) {
			expires = end
		}
	}
	out = collectorauth.Source{Kind: collectorauth.SourceKind, ID: ID(), InstallationID: installation, DatabaseSchema: schema, Operation: operation, RepairID: Str(repair, "id"), SourceVersion: expected + 1, RepairGeneration: Num(row, "collector_repair_generation"), Binding: binding, BindingSHA256: HashToken(string(Marshal(binding))), PlanJSON: Str(proposal, "plan_json"), PlanSHA256: Str(proposal, "plan_sha256"), ChallengeJSON: Str(body, "challenge_json"), ChallengeSHA256: HashToken(Str(body, "challenge_json")), RequestedBy: p.ID, ProposerID: Str(proposal, "requested_by"), ApproverID: Str(approval, "approved_by"), ApprovedAt: Str(approval, "approved_at"), ApprovalExpiresAt: Str(approval, "expires_at"), ExecutionSHA256: Str(execution, "execution_sha256"), ExecutorID: Str(execution, "reported_by"), ReleasedBy: Str(repair, "released_by"), ReleasedAt: Str(repair, "released_at"), CapturedAt: Stamp(t.now), ExpiresAt: Stamp(expires)}
	if _, err := collectorauth.ParseSource(Marshal(out), t.now); err != nil {
		return out, err
	}
	repair["host_authorization"] = out
	if len(claim) != 0 {
		history := monitoringProfile(repair, "host_claim_history")
		if _, exists := repair["host_claim_history"]; exists && len(history) == 0 {
			return out, ErrConflict
		}
		if history == nil {
			history = Object{}
		}
		if _, exists := history[Str(claim, "authority_id")]; exists {
			return out, ErrConflict
		}
		if len(history) >= 100 {
			return out, ErrConflict
		}
		history[Str(claim, "authority_id")] = Clone(claim)
		repair["host_claim_history"] = history
		repair["previous_host_claim"] = Clone(claim)
		delete(repair, "host_claim")
		if Str(claim, "operation") == "release" {
			review := monitoringProfile(repair, "host_claim_review")
			reviews := monitoringProfile(repair, "host_claim_review_history")
			if _, exists := repair["host_claim_review_history"]; exists && len(reviews) == 0 {
				return out, ErrConflict
			}
			if _, exists := reviews[Str(claim, "authority_id")]; exists {
				return out, ErrConflict
			}
			if reviews == nil {
				reviews = Object{}
			}
			reviews[Str(claim, "authority_id")] = Clone(review)
			repair["host_claim_review_history"] = reviews
			repair["previous_host_claim_review"] = Clone(review)
			delete(repair, "host_claim_review")
		}
	}
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, expected); err != nil {
		return out, err
	}
	if err := t.Audit(ctx, p.Name, "collector.host_authority_captured", Str(row, "id"), Object{"actor_id": p.ID, "authority": out, "host_execution_status": "not_executed"}); err != nil {
		return out, err
	}
	return out, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (s *Server) claimCollectorHostAuthority(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (Object, error) {
	verified, err := collectorauth.Verify([]byte(Str(body, "signed_json")), s.CollectorRepairPublicKey, Str(body, "signed_sha256"), t.now)
	if err != nil {
		return nil, err
	}
	source := verified.Source
	if !validID.MatchString(Str(body, "claim_nonce")) || source.RequestedBy != p.ID || source.Binding.WorkspaceID != t.WS || source.Binding.CollectorID != Str(row, "id") || source.SourceVersion != expected {
		return nil, ErrConflict
	}
	binding, err := s.collectorHostBinding(ctx, t, row, p, source.Operation)
	if err != nil {
		return nil, err
	}
	repair := monitoringProfile(row, "collector_repair")
	if string(Marshal(binding)) != string(Marshal(source.Binding)) || Str(repair, "id") != source.RepairID || Num(row, "collector_repair_generation") != source.RepairGeneration {
		return nil, ErrConflict
	}
	current, err := collectorauth.ParseSource(Marshal(monitoringProfile(repair, "host_authorization")), t.now)
	if err != nil || string(Marshal(current)) != string(Marshal(source)) {
		return nil, ErrConflict
	}
	if source.InstallationID == "" {
		return nil, ErrConflict
	}
	var iid string
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&iid); err != nil {
			return nil, err
		}
	} else {
		iid = t.mem.InstallationID
	}
	if iid != source.InstallationID {
		return nil, ErrConflict
	}
	previous := monitoringProfile(repair, "host_claim")
	if len(previous) != 0 {
		if _, err := retainedCollectorHostClaim(previous, source); err != nil {
			return nil, err
		}
		until, err := time.Parse(time.RFC3339Nano, Str(previous, "valid_until"))
		if err != nil || !t.now.Before(until) || Num(row, "version") != source.SourceVersion+1 || Str(previous, "claim_nonce") != Str(body, "claim_nonce") || Str(previous, "signed_sha256") != verified.EnvelopeSHA256 || Str(previous, "authority_id") != source.ID {
			return nil, ErrConflict
		}
		return Clone(previous), nil
	}
	if Num(row, "version") != source.SourceVersion {
		return nil, ErrConflict
	}
	until := t.now.Add(collectorauth.ClaimLifetime)
	sourceEnd, _ := time.Parse(time.RFC3339Nano, source.ExpiresAt)
	if sourceEnd.Before(until) {
		until = sourceEnd
	}
	claim := Object{"format": "collector-host-claim-v1", "authority_id": source.ID, "repair_id": source.RepairID, "operation": source.Operation, "challenge_sha256": source.ChallengeSHA256, "signed_sha256": verified.EnvelopeSHA256, "claim_nonce": Str(body, "claim_nonce"), "claimed_by": p.ID, "claimed_at": Stamp(t.now), "valid_until": Stamp(until), "source_version": source.SourceVersion, "connector_version": source.SourceVersion + 1, "host_execution_status": "not_observed", "local_fence_release_status": "not_performed"}
	repair["host_claim"] = claim
	repair["changes_possible"] = true
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, source.SourceVersion); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.host_authority_claimed", Str(row, "id"), claim); err != nil {
		return nil, err
	}
	return claim, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (s *Server) collectorHostAuthority(w http.ResponseWriter, r *http.Request) {
	if len(s.CollectorRepairPublicKey) != ed25519.PublicKeySize {
		problem(w, 503, "signing_trust_unavailable", "Provision independently trusted collector repair signing public key.")
		return
	}
	review := strings.HasSuffix(r.URL.Path, "-claim-review")
	permission := "engineer"
	if review {
		permission = "approve"
	}
	p, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	capture := strings.HasSuffix(r.URL.Path, "-authority")
	fields := []string{"signed_json", "signed_sha256", "claim_nonce"}
	if capture {
		fields = []string{"operation", "repair_id", "plan_sha256", "challenge_json"}
	} else if review {
		fields = []string{"repair_id", "plan_sha256", "execution_sha256", "authority_id", "claim_nonce", "review_sha256", "review_evidence", "local_fence_release_status"}
	}
	body, err := readCollectorRepair(r, fields)
	if err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if len(body) != len(fields) {
		problem(w, 400, "invalid_request", "Complete exact host authority fields required.")
		return
	}
	for _, value := range body {
		if _, ok := value.(string); !ok {
			problem(w, 400, "invalid_request", "Authority fields must be strings.")
			return
		}
	}
	current, membership, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	if current.ID != p.ID {
		problem(w, 401, "unauthenticated", "Authority session changed.")
		return
	}
	p, m = current, membership
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current source version in If-Match.")
		return
	}
	var result any
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, row) {
			return ErrNotFound
		}
		if review {
			result, err = s.reviewCollectorHostClaim(r.Context(), t, row, p, body, expected)
		} else if capture {
			result, err = s.captureCollectorHostAuthority(r.Context(), t, row, p, body, expected)
		} else {
			result, err = s.claimCollectorHostAuthority(r.Context(), t, row, p, body, expected)
		}
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_request", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	// New routes return a source/claim rather than the whole connector; both are
	// retained in the current connector repair metadata and audit atomically.
	raw, _ := json.Marshal(result)
	var object Object
	_ = json.Unmarshal(raw, &object)
	respond(w, 200, object)
}
