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

	"noc.local/platform/internal/collectorauth"
)

var collectorBackoutFields = map[string][]string{
	"propose":      {"repair_id", "plan_json", "reason"},
	"approve":      {"repair_id", "plan_sha256", "restoration_acceptance"},
	"authority":    {"repair_id", "plan_sha256", "challenge_json"},
	"claim":        {"signed_json", "signed_sha256", "claim_nonce"},
	"report":       {"repair_id", "plan_sha256", "report_sha256", "report_evidence"},
	"claim-review": {"repair_id", "plan_sha256", "authority_id", "claim_nonce", "evidence_json", "evidence_sha256"},
}

func (s *Server) collectorBackoutBinding(ctx context.Context, t *Tx, row Object, p Principal, permission string) (collectorauth.Binding, error) {
	var empty collectorauth.Binding
	action := "collector-repair-execution"
	if permission == "approve" {
		action = "collector-repair-release"
	}
	_, binding, err := t.collectorRepairAuthority(ctx, row, p, action)
	if err != nil {
		return empty, err
	}
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(repair, "proposal")
	execution := monitoringProfile(repair, "execution")
	if !validID.MatchString(Str(repair, "id")) || Str(repair, "binding_sha256") != HashToken(string(Marshal(binding))) || Str(proposal, "plan_sha256") != HashToken(Str(proposal, "plan_json")) || !collectorauth.Digest(Str(execution, "execution_sha256")) || !validID.MatchString(Str(execution, "reported_by")) {
		return empty, ErrConflict
	}
	if _, err := collectorauth.ParsePlan(Str(proposal, "plan_json")); err != nil {
		return empty, ErrConflict
	}
	out, err := s.collectorCredentialBinding(ctx, t, row, binding)
	if err != nil {
		return empty, err
	}
	if _, exists := repair["backout"]; exists {
		backout := monitoringProfile(repair, "backout")
		if !collectorRepairFenced(row) || !validID.MatchString(Str(backout, "id")) || !bytesEqualObject(monitoringProfile(backout, "binding"), out) {
			return empty, ErrConflict
		}
	}
	return out, nil
}

func collectorBackoutOriginal(row Object, plan collectorauth.BackoutPlan) error {
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(repair, "proposal")
	execution := monitoringProfile(repair, "execution")
	if plan.RepairID != Str(repair, "id") || plan.QuarantinePlanSHA256 != Str(proposal, "plan_sha256") || plan.QuarantineReportSHA256 != Str(execution, "execution_sha256") {
		return ErrConflict
	}
	original, err := collectorauth.ParsePlan(Str(proposal, "plan_json"))
	if err != nil || original.ArchiveSHA256 != plan.ArchiveSHA256 || original.ManifestSHA256 != plan.ManifestSHA256 || original.SelectionSHA256 != plan.SelectionSHA256 || original.ConfigurationSHA256 != plan.ConfigurationSHA256 {
		return ErrConflict
	}
	claim := monitoringProfile(repair, "host_claim")
	if Str(claim, "authority_id") != plan.QuarantineAuthorityID {
		claim = monitoringProfile(monitoringProfile(repair, "host_claim_history"), plan.QuarantineAuthorityID)
	}
	var c collectorHostClaim
	if collectorauth.Exact(Marshal(claim), &c) != nil || c.Format != "collector-host-claim-v1" || c.AuthorityID != plan.QuarantineAuthorityID || c.RepairID != plan.RepairID || c.Operation != "quarantine" || !collectorauth.Digest(c.SignedSHA256) || !collectorauth.Digest(c.ChallengeSHA256) || !validID.MatchString(c.ClaimedBy) || !validID.MatchString(c.ClaimNonce) || c.SourceVersion < 1 || c.ConnectorVersion != c.SourceVersion+1 || c.HostExecutionStatus != "not_observed" || c.LocalFenceReleaseStatus != "not_performed" {
		return ErrConflict
	}
	start, e1 := time.Parse(time.RFC3339Nano, c.ClaimedAt)
	end, e2 := time.Parse(time.RFC3339Nano, c.ValidUntil)
	if e1 != nil || e2 != nil || !start.Before(end) || end.Sub(start) > collectorauth.ClaimLifetime {
		return ErrConflict
	}
	return nil
}

func (s *Server) currentCollectorBackout(ctx context.Context, t *Tx, row Object, p Principal) (Object, collectorauth.Binding, error) {
	binding, err := s.collectorBackoutBinding(ctx, t, row, p, "engineer")
	if err != nil {
		return nil, binding, err
	}
	repair := monitoringProfile(row, "collector_repair")
	backout := monitoringProfile(repair, "backout")
	proposal := monitoringProfile(backout, "proposal")
	approval := monitoringProfile(backout, "approval")
	plan, err := collectorauth.ParseBackoutPlan(Str(proposal, "plan_json"))
	if err != nil || collectorBackoutOriginal(row, plan) != nil || Str(proposal, "plan_sha256") != HashToken(Str(proposal, "plan_json")) || Str(approval, "plan_sha256") != Str(proposal, "plan_sha256") || Str(backout, "state") != "approved" || Str(proposal, "requested_by") != p.ID || Str(approval, "approved_by") == p.ID {
		return nil, binding, ErrConflict
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(approval, "expires_at"))
	if err != nil || !t.now.Before(expires) {
		return nil, binding, ErrConflict
	}
	if err := t.collectorRepairMembers(ctx, row, map[string]string{p.ID: "engineer", Str(approval, "approved_by"): "approve"}); err != nil {
		return nil, binding, err
	}
	if _, exists := backout["previous_host_claim"]; exists {
		source, err := retainedBackoutSource(monitoringProfile(backout, "host_authorization"))
		if err != nil || t.currentBackoutRetryReviewer(ctx, row, source) != nil {
			return nil, binding, ErrConflict
		}
	}
	return backout, binding, nil
}

func (s *Server) applyCollectorBackout(ctx context.Context, t *Tx, row Object, p Principal, action string, body Object, expected int64) (Object, error) {
	permission := "engineer"
	if action == "approve" || action == "claim-review" {
		permission = "approve"
	}
	binding, err := s.collectorBackoutBinding(ctx, t, row, p, permission)
	if err != nil {
		return nil, err
	}
	repair := monitoringProfile(row, "collector_repair")
	backout := monitoringProfile(repair, "backout")
	if action != "authority" && action != "claim" && Num(row, "version") != expected {
		return nil, ErrConflict
	}
	var result Object
	switch action {
	case "claim-review":
		return s.reviewCollectorBackoutClaim(ctx, t, row, p, body, expected)
	case "propose":
		if _, exists := repair["backout"]; exists {
			return nil, ErrConflict
		}
		plan, err := collectorauth.ParseBackoutPlan(Str(body, "plan_json"))
		if err != nil {
			return nil, err
		}
		if Str(body, "repair_id") != Str(repair, "id") || collectorBackoutOriginal(row, plan) != nil {
			return nil, ErrConflict
		}
		if err := collectorRepairGeneration(row); err != nil {
			return nil, err
		}
		backout = Object{"id": ID(), "state": "proposed", "binding": binding, "proposal": Object{"plan_json": Str(body, "plan_json"), "plan_sha256": HashToken(Str(body, "plan_json")), "requested_by": p.ID, "requested_at": Stamp(t.now), "reason": Str(body, "reason")}}
		repair["backout"] = backout
		repair["admission_fenced"] = true
		repair["state"] = "backout_proposed"
		row["state"] = "repair_fenced"
		result = Clone(backout)
	case "approve":
		proposal := monitoringProfile(backout, "proposal")
		plan, err := collectorauth.ParseBackoutPlan(Str(proposal, "plan_json"))
		if err != nil || collectorBackoutOriginal(row, plan) != nil || Str(backout, "state") != "proposed" || Str(body, "repair_id") != Str(repair, "id") || Str(body, "plan_sha256") != Str(proposal, "plan_sha256") || HashToken(Str(proposal, "plan_json")) != Str(proposal, "plan_sha256") {
			return nil, ErrConflict
		}
		if p.ID == Str(proposal, "requested_by") {
			return nil, ErrSeparation
		}
		if err := t.collectorRepairMembers(ctx, row, map[string]string{Str(proposal, "requested_by"): "engineer", p.ID: "approve"}); err != nil {
			return nil, err
		}
		backout["approval"] = Object{"plan_sha256": Str(proposal, "plan_sha256"), "approved_by": p.ID, "approved_at": Stamp(t.now), "expires_at": Stamp(t.now.Add(time.Hour)), "restoration_acceptance": Str(body, "restoration_acceptance")}
		backout["state"] = "approved"
		repair["state"] = "backout_approved"
		result = Clone(backout)
	case "authority":
		return s.captureCollectorBackout(ctx, t, row, p, body, expected)
	case "claim":
		return s.claimCollectorBackout(ctx, t, row, p, body, expected)
	case "report":
		proposal := monitoringProfile(backout, "proposal")
		claim := monitoringProfile(backout, "host_claim")
		if Str(backout, "state") != "approved" || Str(body, "repair_id") != Str(repair, "id") || Str(body, "plan_sha256") != Str(proposal, "plan_sha256") || Str(claim, "operation") != "backout" || Str(claim, "claimed_by") != p.ID || !collectorauth.Digest(Str(body, "report_sha256")) {
			return nil, ErrConflict
		}
		backout["report"] = Object{"report_sha256": Str(body, "report_sha256"), "reported_by": p.ID, "reported_at": Stamp(t.now), "report_evidence": Str(body, "report_evidence"), "verification_status": "operator_report_only"}
		backout["state"] = "reported"
		repair["state"] = "backout_reported"
		result = Clone(backout)
	default:
		return nil, ErrNotFound
	}
	repair["backout"] = backout
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, expected); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.backout_"+action, Str(row, "id"), Object{"actor_id": p.ID, "backout": Clone(backout), "local_operation_status": "not_executed_by_api", "admission_fenced": true}); err != nil {
		return nil, err
	}
	return result, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (s *Server) captureCollectorBackout(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (Object, error) {
	backout, binding, err := s.currentCollectorBackout(ctx, t, row, p)
	if err != nil {
		return nil, err
	}
	repair := monitoringProfile(row, "collector_repair")
	proposal := monitoringProfile(backout, "proposal")
	approval := monitoringProfile(backout, "approval")
	execution := monitoringProfile(repair, "execution")
	challenge, err := collectorauth.ParseChallenge(Str(body, "challenge_json"), t.now)
	plan, _ := collectorauth.ParseBackoutPlan(Str(proposal, "plan_json"))
	if err != nil || Str(body, "repair_id") != Str(repair, "id") || Str(body, "plan_sha256") != Str(proposal, "plan_sha256") || challenge.Operation != "backout" || challenge.CollectorID != Str(row, "id") || challenge.RepairID != Str(repair, "id") || challenge.FenceNonce != plan.FenceNonce || challenge.FenceSHA256 != plan.FenceSHA256 || challenge.ConfigurationSHA256 != plan.ConfigurationSHA256 {
		return nil, ErrConflict
	}
	_, retry := backout["host_claim"]
	if retry {
		if _, exists := backout["host_retry_review"]; !exists {
			return nil, ErrConflict
		}
	}
	if _, exists := backout["host_authorization"]; exists && !retry {
		old, err := collectorauth.ParseSource(Marshal(monitoringProfile(backout, "host_authorization")), t.now)
		if err != nil || old.ChallengeSHA256 != HashToken(Str(body, "challenge_json")) || old.RequestedBy != p.ID || old.SourceVersion != Num(row, "version") || (expected != old.SourceVersion && expected+1 != old.SourceVersion) {
			return nil, ErrConflict
		}
		var out Object
		_ = json.Unmarshal(Marshal(old), &out)
		return out, nil
	}
	if Num(row, "version") != expected {
		return nil, ErrConflict
	}
	var installation string
	schema := dbschema.Current
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT id,(SELECT max(version) FROM schema_migrations) FROM installation_identity WHERE singleton").Scan(&installation, &schema); err != nil {
			return nil, err
		}
	} else {
		installation = t.mem.InstallationID
	}
	expires := t.now.Add(collectorauth.Lifetime)
	for _, value := range []string{challenge.ExpiresAt, Str(approval, "expires_at")} {
		end, _ := time.Parse(time.RFC3339Nano, value)
		if end.Before(expires) {
			expires = end
		}
	}
	source := collectorauth.Source{Kind: collectorauth.SourceKind, ID: ID(), InstallationID: installation, DatabaseSchema: schema, Operation: "backout", RepairID: Str(repair, "id"), SourceVersion: expected + 1, RepairGeneration: Num(row, "collector_repair_generation"), Binding: binding, BindingSHA256: HashToken(string(Marshal(binding))), PlanJSON: Str(proposal, "plan_json"), PlanSHA256: Str(proposal, "plan_sha256"), ChallengeJSON: Str(body, "challenge_json"), ChallengeSHA256: HashToken(Str(body, "challenge_json")), RequestedBy: p.ID, ProposerID: Str(proposal, "requested_by"), ApproverID: Str(approval, "approved_by"), ApprovedAt: Str(approval, "approved_at"), ApprovalExpiresAt: Str(approval, "expires_at"), ExecutionSHA256: Str(execution, "execution_sha256"), ExecutorID: Str(execution, "reported_by"), CapturedAt: Stamp(t.now), ExpiresAt: Stamp(expires)}
	if retry {
		if err := t.retainBackoutRetry(ctx, row, backout, &source, expected); err != nil {
			return nil, err
		}
	}
	if _, err := collectorauth.ParseSource(Marshal(source), t.now); err != nil {
		return nil, err
	}
	backout["host_authorization"] = source
	repair["backout"] = backout
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, expected); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.backout_authority_captured", Str(row, "id"), Object{"actor_id": p.ID, "authority": source, "local_operation_status": "not_executed_by_api"}); err != nil {
		return nil, err
	}
	var result Object
	_ = json.Unmarshal(Marshal(source), &result)
	return result, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (s *Server) claimCollectorBackout(ctx context.Context, t *Tx, row Object, p Principal, body Object, expected int64) (Object, error) {
	verified, err := collectorauth.Verify([]byte(Str(body, "signed_json")), s.CollectorRepairPublicKey, Str(body, "signed_sha256"), t.now)
	if err != nil {
		return nil, err
	}
	source := verified.Source
	backout, binding, err := s.currentCollectorBackout(ctx, t, row, p)
	if err != nil {
		return nil, err
	}
	repair := monitoringProfile(row, "collector_repair")
	approval := monitoringProfile(backout, "approval")
	proposal := monitoringProfile(backout, "proposal")
	if source.Operation != "backout" || source.RequestedBy != p.ID || source.RepairID != Str(repair, "id") || source.RepairGeneration != Num(row, "collector_repair_generation") || source.SourceVersion != expected || !validID.MatchString(Str(body, "claim_nonce")) || !bytesEqualObject(binding, source.Binding) || source.PlanJSON != Str(proposal, "plan_json") || source.ApproverID != Str(approval, "approved_by") || source.ApprovedAt != Str(approval, "approved_at") || source.ApprovalExpiresAt != Str(approval, "expires_at") || !bytesEqualObject(source, monitoringProfile(backout, "host_authorization")) {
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
	if source.InstallationID != installation {
		return nil, ErrConflict
	}
	if _, exists := backout["host_claim"]; exists {
		previous := monitoringProfile(backout, "host_claim")
		claim, err := retainedCollectorHostClaim(previous, source)
		until, _ := time.Parse(time.RFC3339Nano, claim.ValidUntil)
		if err != nil || !t.now.Before(until) || claim.ClaimNonce != Str(body, "claim_nonce") || claim.SignedSHA256 != verified.EnvelopeSHA256 || Num(row, "version") != source.SourceVersion+1 {
			return nil, ErrConflict
		}
		return Clone(previous), nil
	}
	if Num(row, "version") != source.SourceVersion {
		return nil, ErrConflict
	}
	expires := t.now.Add(collectorauth.ClaimLifetime)
	end, _ := time.Parse(time.RFC3339Nano, source.ExpiresAt)
	if end.Before(expires) {
		expires = end
	}
	claim := Object{"format": "collector-host-claim-v1", "authority_id": source.ID, "repair_id": source.RepairID, "operation": "backout", "challenge_sha256": source.ChallengeSHA256, "signed_sha256": verified.EnvelopeSHA256, "claim_nonce": Str(body, "claim_nonce"), "claimed_by": p.ID, "claimed_at": Stamp(t.now), "valid_until": Stamp(expires), "source_version": source.SourceVersion, "connector_version": source.SourceVersion + 1, "host_execution_status": "not_observed", "local_fence_release_status": "not_performed"}
	backout["host_claim"] = claim
	repair["backout"] = backout
	row["collector_repair"] = repair
	if err := t.Put(ctx, "connectors", row, source.SourceVersion); err != nil {
		return nil, err
	}
	if err := t.Audit(ctx, p.Name, "collector.backout_authority_claimed", Str(row, "id"), claim); err != nil {
		return nil, err
	}
	return claim, t.Change(ctx, "connectors", Str(row, "id"), Str(row, "site"))
}

func (s *Server) collectorBackout(w http.ResponseWriter, r *http.Request) {
	if len(s.CollectorRepairPublicKey) != ed25519.PublicKeySize {
		problem(w, 503, "signing_trust_unavailable", "Provision independently trusted collector signing public key.")
		return
	}
	action := strings.TrimPrefix(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], "collector-repair-backout-")
	fields, exists := collectorBackoutFields[action]
	if !exists {
		problem(w, 404, "not_found", "Unknown backout operation.")
		return
	}
	permission := "engineer"
	if action == "approve" || action == "claim-review" {
		permission = "approve"
	}
	p, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	body, err := readCollectorRepair(r, fields)
	if err != nil || len(body) != len(fields) {
		problem(w, 400, "invalid_request", "Complete exact bounded backout string fields required.")
		return
	}
	for key, value := range body {
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" || strings.ContainsRune(text, 0) || key != "plan_json" && key != "signed_json" && key != "challenge_json" && len(text) > 4000 {
			problem(w, 400, "invalid_request", "Exact nonempty backout string fields required.")
			return
		}
	}
	current, membership, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	if current.ID != p.ID {
		problem(w, 401, "unauthenticated", "Backout session changed.")
		return
	}
	p, m = current, membership
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current connector version.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, row) {
			return ErrNotFound
		}
		result, err = s.applyCollectorBackout(r.Context(), t, row, p, action, body, expected)
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_request", fmt.Sprint(err))
		} else {
			failure(w, err)
		}
		return
	}
	respond(w, 200, result)
}
