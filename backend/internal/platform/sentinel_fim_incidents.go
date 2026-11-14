package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"noc.local/platform/internal/sentinelrecords"
)

type fimIncidentRequest struct {
	ExpectedVersion int64  `json:"expected_version"`
	BasisSnapshotID string `json:"basis_snapshot_id"`
	Summary         string `json:"summary"`
	Priority        string `json:"priority"`
	Reason          string `json:"reason"`
}

// Resolve only immutable retained originals. Mutable baseline pointers are
// checked for first creation, never substituted into an exact committed retry.
func (s *Server) fimIncidentBasis(ctx context.Context, t *Tx, agent Object, row Object, id string) (Object, Object, error) {
	basis, err := t.sentinelGet(ctx, "sentinel_fim_snapshots", id)
	if err != nil {
		return nil, nil, err
	}
	if Str(basis, "state") != "baselined" || id == Str(row, "id") || Str(basis, "agent_id") != Str(row, "agent_id") || Str(basis, "asset_id") != Str(row, "asset_id") || Str(basis, "site") != Str(row, "site") || Str(basis, "source_id") != Str(row, "source_id") {
		return nil, nil, errSentinelInput
	}
	for _, actor := range []struct{ id, action string }{{Str(basis, "configuration_proposed_by"), "engineer"}, {Str(basis, "configuration_approved_by"), "approve"}, {Str(basis, "reviewed_by"), "approve"}} {
		if _, err = t.sentinelOperator(ctx, Principal{ID: actor.id}, basis, actor.action); err != nil {
			return nil, nil, err
		}
	}
	if Str(basis, "reviewed_by") == Str(basis, "configuration_proposed_by") || Str(basis, "reviewed_by") == Str(basis, "configuration_approved_by") {
		return nil, nil, errSentinelIdentity
	}
	before, err := s.fimOriginal(ctx, basis)
	if err != nil {
		return nil, nil, err
	}
	configuration, _, err := t.sentinelTypedScope(ctx, agent, before)
	if err != nil {
		return nil, nil, err
	}
	if Str(configuration, "proposed_by") != Str(basis, "configuration_proposed_by") || Str(configuration, "approved_by") != Str(basis, "configuration_approved_by") {
		return nil, nil, errSentinelIdentity
	}
	after, err := s.fimOriginal(ctx, row)
	if err != nil {
		return nil, nil, err
	}
	if !after.ObservedAt.After(before.ObservedAt) {
		return nil, nil, errSentinelInput
	}
	comparison := fimComparison(*before.FileIntegrity, *after.FileIntegrity)
	changes, _ := comparison["changes"].([]fimChange)
	if Str(comparison, "state") != "available" || len(changes) == 0 {
		return nil, nil, errSentinelInput
	}
	return basis, comparison, nil
}

func (s *Server) sentinelFIMIncident(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body fimIncidentRequest
	key := r.Header.Get("Idempotency-Key")
	if sentinelDecode(r, &body, 8192) != nil || body.ExpectedVersion < 1 || !sentinelrecords.IsUUID(body.BasisSnapshotID) || strings.TrimSpace(body.Summary) == "" || len(body.Summary) > 256 || strings.ContainsRune(body.Summary, 0) || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || strings.ContainsRune(body.Reason, 0) || (body.Priority != "P1" && body.Priority != "P2" && body.Priority != "P3" && body.Priority != "P4") || strings.TrimSpace(key) == "" || len(key) > 128 || strings.ContainsRune(key, 0) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	body.Summary, body.Reason = strings.TrimSpace(body.Summary), strings.TrimSpace(body.Reason)
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		current, err := t.sentinelOperator(r.Context(), p, agent, "engineer")
		if err != nil {
			return err
		}
		if err = t.sentinelAgentAuthority(r.Context(), agent); err != nil {
			return err
		}
		row, err := t.sentinelGet(r.Context(), "sentinel_fim_snapshots", r.PathValue("snapshot"))
		if err != nil {
			return err
		}
		if Str(row, "agent_id") != Str(agent, "id") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "site") != Str(agent, "site") || Str(row, "source_id") != Str(agent, "source_id") {
			return ErrNotFound
		}
		original, err := s.fimOriginal(r.Context(), row)
		if err != nil {
			return err
		}
		configuration, _, err := t.sentinelTypedScope(r.Context(), agent, original)
		if err != nil {
			return err
		}
		if Str(configuration, "proposed_by") != Str(row, "configuration_proposed_by") || Str(configuration, "approved_by") != Str(row, "configuration_approved_by") {
			return errSentinelIdentity
		}
		for _, actor := range []struct{ id, action string }{{Str(row, "configuration_proposed_by"), "engineer"}, {Str(row, "configuration_approved_by"), "approve"}} {
			if _, err = t.sentinelOperator(r.Context(), Principal{ID: actor.id}, row, actor.action); err != nil {
				return err
			}
		}
		basis, comparison, err := s.fimIncidentBasis(r.Context(), t, agent, row, body.BasisSnapshotID)
		if err != nil {
			return err
		}
		changes := comparison["changes"].([]fimChange)
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		// A second actor/snapshot/basis cache prevents duplicate investigations
		// if navigation or refresh loses the browser's original request key.
		comparisonOperation := r.URL.Path + "#comparison"
		if !found {
			cached, found, err = t.CachedMutation(r.Context(), p.ID, comparisonOperation, body.BasisSnapshotID, hash)
			if err != nil {
				return err
			}
		}
		if found {
			incident, err := t.Get(r.Context(), "incidents", Str(cached, "id"))
			if err != nil {
				return err
			}
			if !visible(current, incident) || Str(incident, "site") != Str(agent, "site") {
				return ErrNotFound
			}
			var reference Object
			if json.Unmarshal(Marshal(incident["sentinel_fim_reference"]), &reference) != nil || Str(reference, "format") != "aether/sentinel-fim-incident/v1" || Str(reference, "agent_id") != Str(agent, "id") || Str(reference, "asset_id") != Str(agent, "asset_id") || Str(reference, "snapshot_id") != Str(row, "id") || Str(reference, "snapshot_sha256") != Str(row, "sha256") || Str(reference, "basis_snapshot_id") != Str(basis, "id") || Str(reference, "basis_sha256") != Str(basis, "sha256") || Str(reference, "request_sha256") != hash || Str(reference, "reviewed_by") != p.ID || Num(reference, "snapshot_version") != body.ExpectedVersion || Str(reference, "workspace_id") != t.WS || Str(reference, "site") != Str(agent, "site") || Str(reference, "policy_sha256") != Str(row, "policy_sha256") || Str(reference, "observed_at") != Str(row, "observed_at") || Str(reference, "basis_observed_at") != Str(basis, "observed_at") || Str(reference, "baseline_reviewed_by") != Str(basis, "reviewed_by") || Num(reference, "changed_path_count") != int64(len(changes)) {
				return ErrConflict
			}
			result = Object{"incident": incident, "reference": reference, "replayed": true}
			return nil
		}
		if Num(row, "version") != body.ExpectedVersion {
			return ErrConflict
		}
		detail, err := s.fimDetail(r.Context(), t, row)
		if err != nil {
			return err
		}
		var currentComparison Object
		if json.Unmarshal(Marshal(detail["comparison"]), &currentComparison) != nil || Str(currentComparison, "baseline_snapshot_id") != body.BasisSnapshotID {
			return ErrConflict
		}
		incident, err := s.createResource(r.Context(), t, p, current, "incidents", Object{"summary": body.Summary, "priority": body.Priority, "site": Str(agent, "site"), "description": body.Reason})
		if err != nil {
			return err
		}
		reference := Object{"format": "aether/sentinel-fim-incident/v1", "workspace_id": t.WS, "agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"], "snapshot_id": row["id"], "snapshot_version": body.ExpectedVersion, "snapshot_sha256": row["sha256"], "observed_at": row["observed_at"], "basis_snapshot_id": basis["id"], "basis_sha256": basis["sha256"], "basis_observed_at": basis["observed_at"], "baseline_reviewed_by": basis["reviewed_by"], "policy_sha256": row["policy_sha256"], "changed_path_count": len(changes), "reviewed_by": p.ID, "reviewed_at": Stamp(t.now), "request_sha256": hash, "scope": "Retained hash/metadata comparison; no contents, attributed actor or evidence acquisition"}
		incident["sentinel_fim_reference"] = reference
		if err = t.Put(r.Context(), "incidents", incident, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.ID, "sentinel.fim.incident.created", Str(incident, "id"), Object{"agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"], "snapshot_id": row["id"], "snapshot_sha256": row["sha256"], "basis_snapshot_id": basis["id"], "basis_sha256": basis["sha256"], "changed_path_count": len(changes)}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "incidents", Str(incident, "id"), Str(agent, "site")); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": incident["id"]}); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, comparisonOperation, body.BasisSnapshotID, hash, Object{"id": incident["id"]}); err != nil {
			return err
		}
		result = Object{"incident": incident, "reference": reference, "replayed": false}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}
