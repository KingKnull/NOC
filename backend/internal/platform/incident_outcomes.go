package platform

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var errOutcomeEvidence = errors.New("invalid outcome evidence")

var outcomeProposalFields = []string{"outcome", "occurred_at", "basis", "evidence"}
var outcomeApprovalFields = []string{"outcome", "proposal_id", "review_reason"}
var outcomeMetadataFields = []string{"proposal_id", "review_state", "occurred_at", "basis", "episode_id", "requested_by", "requested_at", "approved_by", "approved_at", "group_review_hash"}

// Legacy episodes remain explicitly identified; their resolution timestamp is
// never inferred from restoration, closure or the latest update time.
func incidentEpisode(row Object) string {
	if episode := Str(row, "response_episode_id"); episode != "" {
		return episode
	}
	return "legacy:" + Str(row, "id")
}

func outcomeField(outcome, field string) string { return outcome + "_outcome_" + field }

func (t *Tx) applyIncidentOutcome(ctx context.Context, row Object, p Principal, m Membership, action string, body Object) error {
	outcome := Str(body, "outcome")
	if outcome != "restoration" && outcome != "resolution" {
		return errOutcomeEvidence
	}
	state := Str(row, "state")
	if state != "monitoring" && state != "resolved" && state != "closed" {
		return ErrConflict
	}
	if outcome == "resolution" && state != "resolved" && state != "closed" {
		return ErrConflict
	}
	groupHash, _, err := t.groupReview(ctx, row, m)
	if err != nil {
		return err
	}
	audience, err := t.groupEvidenceAudience(ctx, row)
	if err != nil {
		return err
	}
	key := func(field string) string { return outcomeField(outcome, field) }
	if action == "propose" {
		at, parseErr := time.Parse(time.RFC3339Nano, Str(body, "occurred_at"))
		opened, openingErr := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
		if parseErr != nil || openingErr != nil || at.Before(opened) || at.After(t.now) {
			return errOutcomeEvidence
		}
		if reopened := Str(row, "reopened_at"); reopened != "" {
			start, err := time.Parse(time.RFC3339Nano, reopened)
			if err != nil || at.Before(start) {
				return errOutcomeEvidence
			}
		}
		basis := Str(body, "basis")
		if basis != "operator_confirmed" && basis != "external_confirmed" {
			return errOutcomeEvidence
		}
		if outcome == "resolution" {
			resolved, err := time.Parse(time.RFC3339Nano, Str(row, "resolved_at"))
			if err != nil || !at.Equal(resolved) || !validID.MatchString(Str(row, "resolved_by")) {
				return ErrConflict
			}
		}
		for _, field := range outcomeMetadataFields {
			delete(row, key(field))
		}
		row[key("proposal_id")], row[key("review_state")] = ID(), "proposed"
		row[key("occurred_at")], row[key("basis")], row[key("episode_id")] = Stamp(at), basis, incidentEpisode(row)
		row[key("requested_by")], row[key("requested_at")] = p.ID, Stamp(t.now)
		row[key("group_review_hash")] = groupHash
		row[key("evidence")], row[key("audience")] = Str(body, "evidence"), audience
		delete(row, key("review_reason"))
	} else {
		if !validID.MatchString(Str(body, "proposal_id")) || Str(row, key("proposal_id")) != Str(body, "proposal_id") ||
			Str(row, key("review_state")) != "proposed" || Str(row, key("episode_id")) != incidentEpisode(row) || Str(row, key("group_review_hash")) != groupHash {
			return ErrConflict
		}
		if Str(row, key("requested_by")) == p.ID || (outcome == "resolution" && Str(row, "resolved_by") == p.ID) {
			return ErrSeparation
		}
		if _, err := t.PagingMember(ctx, Str(row, key("requested_by")), Str(row, "site")); err != nil {
			return err
		}
		at, e1 := time.Parse(time.RFC3339Nano, Str(row, key("occurred_at")))
		opened, e2 := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
		if e1 != nil || e2 != nil || at.Before(opened) || at.After(t.now) {
			return errOutcomeEvidence
		}
		if outcome == "resolution" {
			resolved, err := time.Parse(time.RFC3339Nano, Str(row, "resolved_at"))
			if err != nil || !at.Equal(resolved) {
				return ErrConflict
			}
		}
		row[key("review_state")], row[key("approved_by")], row[key("approved_at")] = "approved", p.ID, Stamp(t.now)
		row[key("review_reason")], row[key("audience")] = Str(body, "review_reason"), audience
	}
	entry := Object{"action": "Incident " + outcome + " outcome " + action, "author": p.Name, "actor_id": p.ID, "at": Stamp(t.now), "outcome": outcome,
		"proposal_id": row[key("proposal_id")], "occurred_at": row[key("occurred_at")], "basis": row[key("basis")], "episode_id": row[key("episode_id")],
		"requested_by": row[key("requested_by")], "approved_by": row[key("approved_by")], "evidence": row[key("evidence")], "review_reason": row[key("review_reason")], "audience": audience}
	entries, _ := row["timeline"].([]any)
	row["timeline"] = append(entries, entry)
	return t.Audit(ctx, p.Name, "incident.outcome_"+action, Str(row, "id"), entry)
}

func (s *Server) incidentOutcome(w http.ResponseWriter, r *http.Request) {
	action, permission, fields := "propose", "write", outcomeProposalFields
	if strings.HasSuffix(r.URL.Path, "/outcome-approve") {
		action, permission, fields = "approve", "approve", outcomeApprovalFields
	}
	p, _, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" || !validID.MatchString(r.PathValue("id")) {
		problem(w, 400, "invalid_request", "Supply a valid incident ID and no query parameters.")
		return
	}
	body, err := readCollectorRepair(r, fields)
	if err != nil || len(body) != len(fields) || required(body, fields...) != nil {
		problem(w, 400, "invalid_request", "Supply the exact bounded outcome fields.")
		return
	}
	for _, value := range body {
		if len(value.(string)) > 4000 {
			problem(w, 400, "invalid_request", "Outcome evidence is limited to 4,000 bytes per field.")
			return
		}
	}
	current, m, ok := s.scope(w, r, permission)
	if !ok {
		return
	}
	if current.ID != p.ID {
		problem(w, 401, "unauthenticated", "The outcome review session changed.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current incident version.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil || !visible(m, row) {
			return ErrNotFound
		}
		if Num(row, "version") != expected {
			return ErrConflict
		}
		if err := t.applyIncidentOutcome(r.Context(), row, p, m, action, body); err != nil {
			return err
		}
		if err := t.Put(r.Context(), "incidents", row, expected); err != nil {
			return err
		}
		if err := t.Change(r.Context(), "incidents", Str(row, "id"), Str(row, "site")); err != nil {
			return err
		}
		result = filterAudience(row, m)
		return nil
	})
	if errors.Is(err, errOutcomeEvidence) {
		problem(w, 400, "invalid_outcome", "Supply a confirmed basis and a timestamp between incident opening and now. Resolution must match its recorded transition.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
