package platform

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) telemetryRetentionState() string {
	if s.Telemetry == nil {
		return "unconfigured"
	}
	if _, ok := s.Telemetry.(TelemetryRetentionStore); ok {
		return "hold_enforced_workspace_purge"
	}
	return "store_unsupported"
}

func (t *Tx) checkTelemetryPurgeEligible(ctx context.Context, expectedVersion int64) (Object, error) {
	ws, err := t.Workspace(ctx)
	if err != nil {
		return nil, err
	}
	if Str(ws, "state") != "archived" || Num(ws, "version") != expectedVersion {
		return nil, ErrConflict
	}
	if err := t.retentionFloor(ctx); err != nil {
		return nil, err
	}
	policy, err := t.currentRetentionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return nil, ErrConflict
	}
	if err := t.retentionPolicyUsable(ctx, policy); err != nil {
		return nil, err
	}
	holds, err := t.retentionRows(ctx, "retention_holds", 100, 0, "")
	if err != nil {
		return nil, err
	}
	for _, hold := range holds {
		if Str(hold, "state") != "released" {
			return nil, ErrConflict
		}
	}
	return policy, nil
}

// retentionTelemetryPurge enforces workspace archive state, retention floor,
// approved retention policy, and zero active legal holds before requesting
// series deletion on the external VictoriaMetrics store (TEL-006).
func (s *Server) retentionTelemetryPurge(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.retentionScope(w, r, true)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Telemetry purge accepts no query parameters.")
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	fields, err := cleanFields(body, "confirm_workspace_id", "reason")
	if err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if err := required(fields, "confirm_workspace_id", "reason"); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if Str(fields, "confirm_workspace_id") != m.ID || len(Str(fields, "reason")) > 4000 {
		problem(w, 400, "invalid_request", "Supply matching confirm_workspace_id and bounded reason.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current workspace version.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
	var cachedResult Object
	var cachedHit bool
	var policy Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.retentionAuthority(r.Context(), p.ID, true); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			cachedResult, cachedHit = cached, true
			return nil
		}
		policy, err = t.checkTelemetryPurgeEligible(r.Context(), expected)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if cachedHit {
		respond(w, 200, cachedResult)
		return
	}
	retStore, supported := s.Telemetry.(TelemetryRetentionStore)
	if s.Telemetry == nil || !supported {
		problem(w, 503, "telemetry_retention_unavailable", "External time-series store does not support workspace retention deletion.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := retStore.DeleteWorkspaceSeries(ctx, m.ID); err != nil {
		problem(w, 503, "telemetry_purge_failed", "External time-series retention purge did not confirm deletion.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.retentionAuthority(r.Context(), p.ID, true); err != nil {
			return err
		}
		currentPolicy, err := t.checkTelemetryPurgeEligible(r.Context(), expected)
		if err != nil {
			return err
		}
		result = Object{
			"id":               m.ID,
			"workspace_id":     m.ID,
			"version":          expected,
			"state":            "purged",
			"policy_id":        Str(currentPolicy, "id"),
			"reason":           Str(fields, "reason"),
			"as_of":            Stamp(t.now),
			"measurement_note": "External VictoriaMetrics series for this archived workspace were submitted for deletion after verifying retention floor and zero active legal holds. PostgreSQL operational records remain governed separately.",
		}
		if err := t.appendRetention(r.Context(), p, "telemetry.purged", result); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		failure(w, err)
		return
	}
	_ = policy
	respond(w, 200, result)
}
