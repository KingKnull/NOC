package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func (t *Tx) softwareSummaries(ctx context.Context, agent string) ([]Object, error) {
	rows := []Object{}
	if t.sql != nil {
		// Strip the fraction before PostgreSQL's microsecond conversion, then
		// sort its zero-padded nanoseconds. Casting the complete timestamp alone
		// rounds submicrosecond observations together, including second rollover.
		result, err := t.sql.Query(ctx, `SELECT data FROM sentinel_software_snapshots WHERE workspace_id=$1 AND agent_id=$2 ORDER BY regexp_replace(data->>'received_at', '\.[0-9]+', '')::timestamptz DESC, COALESCE(rpad(substring(data->>'received_at' from '\.([0-9]+)'),9,'0'),'000000000') DESC,id LIMIT 16`, t.WS, agent)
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
			rows = append(rows, row)
		}
		return rows, result.Err()
	}
	received := map[string]time.Time{}
	for _, row := range t.mem.Rows[t.WS]["sentinel_software_snapshots"] {
		if Str(row, "agent_id") == agent {
			at, err := time.Parse(time.RFC3339Nano, Str(row, "received_at"))
			if err != nil {
				return nil, errSentinelIdentity
			}
			received[Str(row, "id")] = at
			rows = append(rows, Clone(row))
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

func (t *Tx) softwarePublication(ctx context.Context, agent string) (Object, error) {
	row, err := t.sentinelGet(ctx, "sentinel_software_publications", agent)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return row, err
}

func (s *Server) sentinelSoftwareList(w http.ResponseWriter, r *http.Request) {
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
		rows, err := t.softwareSummaries(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		publication, err := t.softwarePublication(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		result = Object{"workspace_id": t.WS, "agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"], "snapshots": rows, "published_snapshot_id": Str(publication, "snapshot_id"), "limitations": "Package metadata is an endpoint observation. Only independently reviewed complete snapshots publish component changes; presence is not a vulnerability or execution verdict."}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) softwareDetail(ctx context.Context, t *Tx, row Object) (Object, error) {
	request, err := s.softwareOriginal(ctx, row)
	if err != nil {
		return nil, err
	}
	basis := Str(row, "basis_snapshot_id")
	if Str(row, "state") != "published" {
		publication, e := t.softwarePublication(ctx, Str(row, "agent_id"))
		if e != nil {
			return nil, e
		}
		basis = Str(publication, "snapshot_id")
	}
	previous := sentinelrecords.SoftwareSnapshot{State: "complete", Packages: []sentinelrecords.Package{}}
	sameScope := true
	if basis != "" {
		old, e := t.sentinelGet(ctx, "sentinel_software_snapshots", basis)
		if e != nil {
			return nil, e
		}
		if Str(old, "agent_id") != Str(row, "agent_id") || Str(old, "asset_id") != Str(row, "asset_id") || Str(old, "site") != Str(row, "site") {
			return nil, errSentinelIdentity
		}
		prior, e := s.softwareOriginal(ctx, old)
		if e != nil {
			return nil, e
		}
		previous = prior.Software
		sameScope = Str(old, "scope_sha256") == Str(row, "scope_sha256")
	}
	full := sentinelPublic(row)
	full["packages"] = request.Software.Packages
	return Object{"snapshot": full, "delta": softwareDiff(request.Software, previous, basis, sameScope)}, nil
}

func (s *Server) sentinelSoftwareDetail(w http.ResponseWriter, r *http.Request) {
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
		row, err := t.sentinelGet(r.Context(), "sentinel_software_snapshots", r.PathValue("snapshot"))
		if err != nil {
			return err
		}
		if Str(row, "agent_id") != Str(agent, "id") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "site") != Str(agent, "site") {
			return ErrNotFound
		}
		result, err = s.softwareDetail(r.Context(), t, row)
		return err
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) sentinelSoftwarePublish(w http.ResponseWriter, r *http.Request) {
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
		row, err := t.sentinelGet(r.Context(), "sentinel_software_snapshots", r.PathValue("snapshot"))
		if err != nil {
			return err
		}
		if Str(row, "agent_id") != Str(agent, "id") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "site") != Str(agent, "site") {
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
		request, err := s.softwareOriginal(r.Context(), row)
		if err != nil {
			return err
		}
		_, scope, err := t.sentinelTypedScope(r.Context(), agent, request)
		if err != nil {
			return err
		}
		if scope != Str(row, "scope_sha256") || request.Software.State != "complete" {
			return errSentinelInput
		}
		publication, err := t.softwarePublication(r.Context(), Str(agent, "id"))
		if err != nil {
			return err
		}
		if Str(row, "state") == "published" && Str(row, "reviewed_by") == p.ID && Str(row, "review_reason") == body.Reason && body.ExpectedVersion+1 == Num(row, "version") && Str(publication, "snapshot_id") == Str(row, "id") {
			result, err = s.softwareDetail(r.Context(), t, row)
			if err == nil {
				result["published_snapshot_id"] = row["id"]
			}
			return err
		}
		if Str(row, "state") != "pending" || Num(row, "version") != body.ExpectedVersion {
			return ErrConflict
		}
		if publication != nil {
			at, e := time.Parse(time.RFC3339Nano, Str(publication, "observed_at"))
			if e != nil {
				return e
			}
			if !request.ObservedAt.After(at) {
				return ErrConflict
			}
		}
		// Read and validate every original used in the eventual delta before commit.
		if _, err = s.softwareDetail(r.Context(), t, row); err != nil {
			return err
		}
		row["state"], row["reviewed_by"], row["reviewed_at"], row["review_reason"], row["basis_snapshot_id"] = "published", p.ID, Stamp(t.now), body.Reason, Str(publication, "snapshot_id")
		if err = t.sentinelRecord(r.Context(), p.ID, "sentinel.software.published", "sentinel_software_snapshots", row, body.ExpectedVersion); err != nil {
			return err
		}
		expected := int64(0)
		if publication == nil {
			publication = NewObject(t.now, Object{"agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"]})
			publication["id"] = agent["id"]
		} else {
			expected = Num(publication, "version")
		}
		publication["snapshot_id"], publication["observed_at"], publication["scope_sha256"], publication["reviewed_by"], publication["reviewed_at"] = row["id"], row["observed_at"], scope, p.ID, Stamp(t.now)
		if err = t.sentinelRecord(r.Context(), p.ID, "sentinel.software.current", "sentinel_software_publications", publication, expected); err != nil {
			return err
		}
		result, err = s.softwareDetail(r.Context(), t, row)
		if err == nil {
			result["published_snapshot_id"] = row["id"]
		}
		return err
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}
