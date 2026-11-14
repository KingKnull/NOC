package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func (t *Tx) fimSummaries(ctx context.Context, agent string) ([]Object, error) {
	rows := []Object{}
	if t.sql != nil {
		result, err := t.sql.Query(ctx, "SELECT data FROM sentinel_fim_snapshots WHERE workspace_id=$1 AND agent_id=$2 ORDER BY (data->>'received_at')::timestamptz DESC,id LIMIT 16", t.WS, agent)
		if err != nil {
			return nil, err
		}
		defer result.Close()
		for result.Next() {
			var raw []byte
			var row Object
			if err = result.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			rows = append(rows, sentinelPublic(row))
		}
		return rows, result.Err()
	}
	received := map[string]time.Time{}
	for _, row := range t.mem.Rows[t.WS]["sentinel_fim_snapshots"] {
		if Str(row, "agent_id") == agent {
			at, err := time.Parse(time.RFC3339Nano, Str(row, "received_at"))
			if err != nil {
				return nil, errSentinelIdentity
			}
			received[Str(row, "id")] = at
			rows = append(rows, sentinelPublic(row))
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := received[Str(rows[i], "id")], received[Str(rows[j], "id")]
		if a.Equal(b) {
			return Str(rows[i], "id") < Str(rows[j], "id")
		}
		return a.After(b)
	})
	if len(rows) > 16 {
		rows = rows[:16]
	}
	return rows, nil
}

func (t *Tx) fimPointer(ctx context.Context, agentID string) (Object, error) {
	row, err := t.sentinelGet(ctx, "sentinel_fim_baselines", agentID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return row, err
}

func (s *Server) sentinelFIMList(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "read"); err != nil {
			return err
		}
		rows, err := t.fimSummaries(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		pointer, err := t.fimPointer(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		result = Object{"workspace_id": t.WS, "agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"], "snapshots": rows, "baseline_snapshot_id": Str(pointer, "snapshot_id"), "limitations": "Read-only file hashes and metadata are bounded endpoint observations. Baselines require independent operator review. Comparisons do not identify actors or intermediate changes; incomplete observations and changed scope or parent identity cannot establish absence."}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

// fimOriginal binds every comparison to exact protected canonical evidence.
// Operational source identity belongs to the snapshot row, not the payload.
func (s *Server) fimOriginal(ctx context.Context, row Object) (sentinelrecords.Request, error) {
	var request sentinelrecords.Request
	if err := s.sentinelAvailable(); err != nil {
		return request, err
	}
	raw, err := s.Sentinel.Journal.GetRecord(ctx, Str(row, "workspace_id"), Str(row, "agent_id"), Str(row, "id"), Str(row, "sha256"))
	if err != nil {
		return request, err
	}
	if sentinel.DecodeStrictJSON(raw, &request, sentinelrecords.MaxBytes) != nil || sentinelrecords.Validate(request) != nil || request.Category != sentinelrecords.CategoryFIM || request.FileIntegrity == nil {
		return request, errSentinelIdentity
	}
	canonical, err := sentinelrecords.Canonical(request)
	files := request.FileIntegrity
	if err != nil || !bytes.Equal(canonical, raw) || sentinelrecords.Hash(raw) != Str(row, "sha256") || request.EventID != Str(row, "id") || request.AgentID != Str(row, "agent_id") || request.ConfigRevision != Str(row, "config_revision") || request.ConfigSHA256 != Str(row, "config_sha256") || Stamp(request.ObservedAt) != Str(row, "observed_at") || len(files.Files) != int(Num(row, "file_count")) || files.HashAlgorithm != Str(row, "hash_algorithm") || files.PolicySHA256 != Str(row, "policy_sha256") || files.SourceGeneration != Str(row, "source_generation") || files.State != Str(row, "collection_state") || files.Reason != Str(row, "reason") {
		return request, errSentinelIdentity
	}
	return request, nil
}

type fimChange struct {
	ID     string                   `json:"id"`
	Path   string                   `json:"path"`
	Kinds  []string                 `json:"kinds"`
	Before sentinelrecords.FIMEntry `json:"before"`
	After  sentinelrecords.FIMEntry `json:"after"`
}

func fimComparison(before, after sentinelrecords.FileIntegritySnapshot) Object {
	result := Object{"state": "not_available", "changes": []fimChange{}}
	if before.State != "complete" || after.State != "complete" || sentinelrecords.ValidateFileIntegrity(before) != nil || sentinelrecords.ValidateFileIntegrity(after) != nil {
		result["reason"] = "incomplete_snapshot"
		return result
	}
	before, after = sentinelrecords.CloneFileIntegrity(before), sentinelrecords.CloneFileIntegrity(after)
	if before.PolicySHA256 != after.PolicySHA256 || before.HashAlgorithm != after.HashAlgorithm || len(before.Files) != len(after.Files) {
		result["reason"] = "scope_changed"
		return result
	}
	for i, old := range before.Files {
		current := after.Files[i]
		if old.ID != current.ID || old.Path != current.Path {
			result["reason"] = "scope_changed"
			return result
		}
	}
	// Validate every parent before inferring any change in the snapshot.
	for i, old := range before.Files {
		current := after.Files[i]
		if old.ParentDevice != current.ParentDevice || old.ParentInode != current.ParentInode {
			result["reason"] = "parent_changed"
			return result
		}
	}
	changes := []fimChange{}
	for i, old := range before.Files {
		current := after.Files[i]
		kinds := []string{}
		switch {
		case old.State == "missing" && current.State == "present":
			kinds = append(kinds, "created")
		case old.State == "present" && current.State == "missing":
			kinds = append(kinds, "missing")
		case old.State == "present" && current.State == "present":
			if old.Device != current.Device || old.Inode != current.Inode {
				kinds = append(kinds, "replaced")
			}
			if old.SHA256 != current.SHA256 {
				kinds = append(kinds, "content_changed")
			}
			if old.Mode != current.Mode || old.UID != current.UID || old.GID != current.GID || old.LinkCount != current.LinkCount || old.Size != current.Size || old.ModifiedAt != current.ModifiedAt || old.ChangedAt != current.ChangedAt {
				kinds = append(kinds, "metadata_changed")
			}
		}
		if len(kinds) > 0 {
			changes = append(changes, fimChange{ID: current.ID, Path: current.Path, Kinds: kinds, Before: old, After: current})
		}
	}
	result["state"], result["changes"] = "available", changes
	return result
}

func (s *Server) fimDetail(ctx context.Context, t *Tx, row Object) (Object, error) {
	request, err := s.fimOriginal(ctx, row)
	if err != nil {
		return nil, err
	}
	basis := Str(row, "basis_snapshot_id")
	if Str(row, "state") != "baselined" {
		pointer, e := t.fimPointer(ctx, Str(row, "agent_id"))
		if e != nil {
			return nil, e
		}
		basis = Str(pointer, "snapshot_id")
	}
	comparison := Object{"baseline_snapshot_id": basis, "state": "not_available", "reason": "baseline_missing", "changes": []fimChange{}}
	if basis != "" {
		old, e := t.sentinelGet(ctx, "sentinel_fim_snapshots", basis)
		if e != nil {
			return nil, e
		}
		if Str(old, "agent_id") != Str(row, "agent_id") || Str(old, "asset_id") != Str(row, "asset_id") || Str(old, "site") != Str(row, "site") || Str(old, "source_id") != Str(row, "source_id") || Str(old, "state") != "baselined" {
			return nil, errSentinelIdentity
		}
		prior, e := s.fimOriginal(ctx, old)
		if e != nil {
			return nil, e
		}
		comparison = fimComparison(*prior.FileIntegrity, *request.FileIntegrity)
		comparison["baseline_snapshot_id"] = basis
	}
	full := sentinelPublic(row)
	full["files"] = request.FileIntegrity.Files
	return Object{"snapshot": full, "comparison": comparison}, nil
}

func (s *Server) sentinelFIMRead(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "read"); err != nil {
			return err
		}
		row, err := t.sentinelGet(r.Context(), "sentinel_fim_snapshots", r.PathValue("snapshot"))
		if err != nil {
			return err
		}
		if Str(row, "agent_id") != Str(agent, "id") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "site") != Str(agent, "site") || Str(row, "source_id") != Str(agent, "source_id") {
			return ErrNotFound
		}
		result, err = s.fimDetail(r.Context(), t, row)
		return err
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) sentinelFIMBaseline(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var body struct {
		ExpectedVersion int64  `json:"expected_version"`
		Reason          string `json:"reason"`
	}
	if sentinelDecode(r, &body, 8192) != nil || body.ExpectedVersion < 1 || len(body.Reason) > 4000 || strings.TrimSpace(body.Reason) == "" || strings.ContainsRune(body.Reason, 0) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "approve"); err != nil {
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
		if p.ID == Str(row, "configuration_proposed_by") || p.ID == Str(row, "configuration_approved_by") {
			return ErrSeparation
		}
		for _, check := range []struct{ id, action string }{{Str(row, "configuration_proposed_by"), "engineer"}, {Str(row, "configuration_approved_by"), "approve"}} {
			if _, err = t.sentinelOperator(r.Context(), Principal{ID: check.id}, row, check.action); err != nil {
				return err
			}
		}
		request, err := s.fimOriginal(r.Context(), row)
		if err != nil {
			return err
		}
		configuration, policy, err := t.sentinelTypedScope(r.Context(), agent, request)
		if err != nil {
			return err
		}
		if Str(configuration, "proposed_by") != Str(row, "configuration_proposed_by") || Str(configuration, "approved_by") != Str(row, "configuration_approved_by") || policy != Str(row, "policy_sha256") || request.FileIntegrity.State != "complete" {
			return errSentinelInput
		}
		pointer, err := t.fimPointer(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		// Reconcile a lost reply only while this exact review remains current.
		if Str(row, "state") == "baselined" && Str(row, "reviewed_by") == p.ID && Str(row, "review_reason") == body.Reason && body.ExpectedVersion+1 == Num(row, "version") && Str(pointer, "snapshot_id") == Str(row, "id") {
			result, err = s.fimDetail(r.Context(), t, row)
			if err == nil {
				result["baseline_snapshot_id"] = row["id"]
			}
			return err
		}
		if Str(row, "state") != "pending" || Num(row, "version") != body.ExpectedVersion {
			return ErrConflict
		}
		if pointer != nil {
			at, e := time.Parse(time.RFC3339Nano, Str(pointer, "observed_at"))
			if e != nil {
				return errSentinelIdentity
			}
			if !request.ObservedAt.After(at) {
				return ErrConflict
			}
		}
		// Validate all evidence referenced by the review before changing state.
		if _, err = s.fimDetail(r.Context(), t, row); err != nil {
			return err
		}
		row["state"], row["reviewed_by"], row["reviewed_at"], row["review_reason"], row["basis_snapshot_id"] = "baselined", p.ID, Stamp(t.now), body.Reason, Str(pointer, "snapshot_id")
		if err = t.sentinelRecord(r.Context(), p.ID, "sentinel.fim.baselined", "sentinel_fim_snapshots", row, body.ExpectedVersion); err != nil {
			return err
		}
		expected := int64(0)
		if pointer == nil {
			pointer = NewObject(t.now, Object{"agent_id": agent["id"], "asset_id": agent["asset_id"], "source_id": agent["source_id"], "site": agent["site"]})
			pointer["id"] = agent["id"]
		} else {
			expected = Num(pointer, "version")
		}
		pointer["snapshot_id"], pointer["observed_at"], pointer["policy_sha256"], pointer["reviewed_by"], pointer["reviewed_at"] = row["id"], row["observed_at"], policy, p.ID, Stamp(t.now)
		if err = t.sentinelRecord(r.Context(), p.ID, "sentinel.fim.baseline.current", "sentinel_fim_baselines", pointer, expected); err != nil {
			return err
		}
		result, err = s.fimDetail(r.Context(), t, row)
		if err == nil {
			result["baseline_snapshot_id"] = row["id"]
		}
		return err
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}
