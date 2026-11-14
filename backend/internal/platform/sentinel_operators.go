package platform

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
)

var sentinelHostname = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)

func (t *Tx) sentinelAsset(ctx context.Context, row Object) (Object, error) {
	asset, err := t.Get(ctx, "assets", Str(row, "asset_id"))
	if err != nil {
		return nil, err
	}
	if Str(asset, "site") != Str(row, "site") || Str(asset, "state") == "retired" || Str(asset, "state") == "disabled" {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var id string
		if err = t.sql.QueryRow(ctx, "SELECT id::text FROM assets WHERE workspace_id=$1 AND id=$2 FOR SHARE", t.WS, Str(row, "asset_id")).Scan(&id); err != nil {
			return nil, err
		}
	}
	return asset, nil
}
func sentinelManaged(raw string) (sentinel.Config, string, error) {
	cfg, hash, err := sentinel.ParseManagedConfig([]byte(raw))
	if err != nil || cfg.System.MaxMeasurements > sentinel.MaxSampleMeasurements {
		return cfg, "", errSentinelInput
	}
	return cfg, hash, nil
}

func (s *Server) sentinelList(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	agents, enrollments, configurations := []Object{}, []Object{}, []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, err := t.sentinelOperator(r.Context(), p, nil, "read")
		if err != nil {
			return err
		}
		for _, item := range []struct {
			table string
			out   *[]Object
		}{{"sentinel_agents", &agents}, {"sentinel_enrollments", &enrollments}, {"sentinel_configurations", &configurations}} {
			rows, e := t.sentinelRows(r.Context(), item.table)
			if e != nil {
				return e
			}
			for _, row := range rows {
				if visible(current, row) {
					*item.out = append(*item.out, sentinelPublic(row))
				}
			}
			sort.Slice(*item.out, func(i, j int) bool { return Str((*item.out)[i], "created_at") > Str((*item.out)[j], "created_at") })
		}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, Object{"enabled": s.Sentinel != nil, "agents": agents, "enrollments": enrollments, "configurations": configurations, "limits": Object{"agents": 100, "enrollments": 100, "configurations_per_agent": 32}, "limitations": "Contact and applied configuration are endpoint reports, not monitoring coverage. Native renewal and multi-store recovery are not qualified."})
}
func (s *Server) sentinelAgentDetail(w http.ResponseWriter, r *http.Request) {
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
		rows, err := t.sentinelRows(r.Context(), "sentinel_configurations")
		if err != nil {
			return err
		}
		configs := []Object{}
		for _, row := range rows {
			if Str(row, "agent_id") == Str(agent, "id") {
				configs = append(configs, sentinelPublic(row))
			}
		}
		history, err := t.sentinelCertificates(r.Context(), agent)
		if err != nil {
			return err
		}
		certificates := []Object{}
		for _, row := range history {
			certificates = append(certificates, sentinelPublic(row))
		}
		result = Object{"agent": sentinelPublic(agent), "configurations": configs, "certificates": certificates}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) sentinelProposeEnrollment(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if err := s.sentinelAvailable(); err != nil {
		sentinelFailure(w, err)
		return
	}
	var body struct {
		Site     string `json:"site"`
		AssetID  string `json:"asset_id"`
		Hostname string `json:"hostname"`
		YAML     string `json:"configuration_yaml"`
	}
	if sentinelDecode(r, &body, 128<<10) != nil || body.Site == "" || len(body.Site) > 128 || strings.ContainsAny(body.Site, "\x00\r\n") || !sentinel.IsUUID(body.AssetID) || !sentinelHostname.MatchString(body.Hostname) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	cfg, hash, err := sentinelManaged(body.YAML)
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 {
		sentinelFailure(w, errSentinelInput)
		return
	}
	bodyHash := HashToken(string(Marshal(body)))
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		scope := Object{"site": body.Site, "asset_id": body.AssetID}
		if _, err := t.sentinelOperator(r.Context(), p, scope, "engineer"); err != nil {
			return err
		}
		if _, err := t.sentinelAsset(r.Context(), scope); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash)
		if err != nil {
			return err
		}
		if found {
			result, err = t.sentinelGet(r.Context(), "sentinel_enrollments", Str(cached, "id"))
			return err
		}
		rows, err := t.sentinelRows(r.Context(), "sentinel_enrollments")
		if err != nil {
			return err
		}
		if len(rows) >= 100 {
			return errSentinelCapacity
		}
		result = NewObject(t.now, Object{"site": body.Site, "asset_id": body.AssetID, "hostname": body.Hostname, "configuration_yaml": body.YAML, "config_revision": strconv.FormatUint(cfg.Revision, 10), "config_sha256": hash, "proposed_by": p.ID, "state": "proposed"})
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.enrollment.proposed", "sentinel_enrollments", result, 0); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash, Object{"id": result["id"]})
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 201, sentinelPublic(result))
}

func (s *Server) sentinelApproveEnrollment(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	if err := s.sentinelAvailable(); err != nil {
		sentinelFailure(w, err)
		return
	}
	var body struct{}
	if sentinelDecode(r, &body, 1024) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var result Object
	token := ""
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.sentinelGet(r.Context(), "sentinel_enrollments", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, row, "approve"); err != nil {
			return err
		}
		if Str(row, "state") != "proposed" {
			return ErrConflict
		}
		if Str(row, "proposed_by") == p.ID {
			return ErrSeparation
		}
		if _, err = t.sentinelOperator(r.Context(), Principal{ID: Str(row, "proposed_by")}, row, "engineer"); err != nil {
			return err
		}
		if _, err = t.sentinelAsset(r.Context(), row); err != nil {
			return err
		}
		if _, _, err = sentinelManaged(Str(row, "configuration_yaml")); err != nil {
			return err
		}
		token = Token()
		version := Num(row, "version")
		row["state"], row["approved_by"], row["approved_at"], row["expires_at"], row["_token_sha256"] = "approved", p.ID, Stamp(t.now), Stamp(t.now.Add(15*time.Minute)), HashToken(token)
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.enrollment.approved", "sentinel_enrollments", row, version); err != nil {
			return err
		}
		result = sentinelPublic(row)
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, Object{"enrollment": result, "enrollment_token": token, "expires_at": result["expires_at"]})
}
func (s *Server) sentinelRevoke(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "configure")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if sentinelDecode(r, &body, 8192) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "configure"); err != nil {
			return err
		}
		if Str(agent, "state") != "active" {
			return ErrConflict
		}
		version := Num(agent, "version")
		agent["state"], agent["source_state"], agent["revoked_at"], agent["revoked_by"], agent["revocation_reason"] = "revoked", "revoked", Stamp(t.now), p.ID, body.Reason
		source, err := t.Get(r.Context(), "connectors", Str(agent, "source_id"))
		if err != nil {
			return err
		}
		source["state"] = "disabled"
		if err = t.Put(r.Context(), "connectors", source, Num(source, "version")); err != nil {
			return err
		}
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.revoked", "sentinel_agents", agent, version); err != nil {
			return err
		}
		result = sentinelPublic(agent)
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) sentinelProposeConfiguration(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		YAML string `json:"configuration_yaml"`
	}
	if sentinelDecode(r, &body, 128<<10) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	cfg, hash, err := sentinelManaged(body.YAML)
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 {
		sentinelFailure(w, errSentinelInput)
		return
	}
	bodyHash := HashToken(string(Marshal(body)))
	revision := strconv.FormatUint(cfg.Revision, 10)
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "engineer"); err != nil {
			return err
		}
		if Str(agent, "state") != "active" {
			return ErrConflict
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash)
		if err != nil {
			return err
		}
		if found {
			result, err = t.sentinelGet(r.Context(), "sentinel_configurations", Str(cached, "id"))
			return err
		}
		rows, err := t.sentinelRows(r.Context(), "sentinel_configurations")
		if err != nil {
			return err
		}
		count := 0
		maxRevision := uint64(0)
		for _, row := range rows {
			if Str(row, "agent_id") == Str(agent, "id") {
				previous, _, e := sentinelManaged(Str(row, "configuration_yaml"))
				if e != nil {
					return e
				}
				if sentinel.ValidateLogScopeEvolution(previous, cfg) != nil {
					return errSentinelInput
				}
				count++
				rev, e := strconv.ParseUint(Str(row, "revision"), 10, 64)
				if e != nil {
					return errSentinelInput
				}
				maxRevision = max(maxRevision, rev)
			}
		}
		if count >= 32 {
			return errSentinelCapacity
		}
		if cfg.Revision <= maxRevision {
			return ErrConflict
		}
		result = NewObject(t.now, Object{"agent_id": agent["id"], "asset_id": agent["asset_id"], "site": agent["site"], "revision": revision, "sha256": hash, "configuration_yaml": body.YAML, "state": "proposed", "proposed_by": p.ID})
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.configuration.proposed", "sentinel_configurations", result, 0); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash, Object{"id": result["id"]})
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 201, sentinelPublic(result))
}
func (s *Server) sentinelApproveConfiguration(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var body struct{}
	if sentinelDecode(r, &body, 1024) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "approve"); err != nil {
			return err
		}
		if _, err = t.sentinelAsset(r.Context(), agent); err != nil {
			return err
		}
		if Str(agent, "state") != "active" {
			return ErrConflict
		}
		row, err := t.sentinelFind(r.Context(), "sentinel_configurations", Object{"agent_id": agent["id"], "revision": r.PathValue("revision")})
		if err != nil {
			return err
		}
		if Str(row, "state") != "proposed" {
			return ErrConflict
		}
		if Str(row, "proposed_by") == p.ID {
			return ErrSeparation
		}
		if _, err = t.sentinelOperator(r.Context(), Principal{ID: Str(row, "proposed_by")}, row, "engineer"); err != nil {
			return err
		}
		cfg, hash, err := sentinelManaged(Str(row, "configuration_yaml"))
		if err != nil || hash != Str(row, "sha256") {
			return errSentinelInput
		}
		current, e := strconv.ParseUint(Str(agent, "desired_config_revision"), 10, 64)
		if e != nil || cfg.Revision <= current {
			return ErrConflict
		}
		version := Num(row, "version")
		row["state"], row["approved_by"], row["approved_at"] = "approved", p.ID, Stamp(t.now)
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.configuration.approved", "sentinel_configurations", row, version); err != nil {
			return err
		}
		version = Num(agent, "version")
		agent["desired_config_revision"], agent["desired_config_sha256"] = row["revision"], row["sha256"]
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.configuration.desired", "sentinel_agents", agent, version); err != nil {
			return err
		}
		result = sentinelPublic(row)
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (t *Tx) sentinelApprovedConfiguration(ctx context.Context, agent Object, revision, hash string) (Object, error) {
	row, err := t.sentinelFind(ctx, "sentinel_configurations", Object{"agent_id": agent["id"], "revision": revision})
	if err != nil {
		return nil, err
	}
	if Str(row, "state") != "approved" || Str(row, "sha256") != hash {
		return nil, errSentinelIdentity
	}
	return row, nil
}
func sentinelIsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }
