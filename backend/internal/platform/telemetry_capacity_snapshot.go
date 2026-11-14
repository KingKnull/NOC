package platform

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Fields are nullable when the retained state cannot support a projection.
// Zero is a known balance; absent state starts at the configured full burst.
type telemetryCapacityScope struct {
	BucketStatus          string  `json:"bucket_status"`
	RetainedPolicyHash    *string `json:"retained_policy_hash"`
	LastReservationAt     *string `json:"last_reservation_at"`
	AvailableSampleTokens *int64  `json:"available_sample_tokens"`
	AvailableByteTokens   *int64  `json:"available_byte_tokens"`
	SeriesStatus          string  `json:"series_status"`
	ActiveAttemptedSeries *int    `json:"active_attempted_series"`
	EarliestSeriesExpiry  *string `json:"earliest_series_expiry"`
}

func (t *Tx) telemetryCapacityScope(ctx context.Context, key string, policy TelemetryCapacityPolicy, limits TelemetryCapacityLimits, now time.Time, count, retained int, earliest *time.Time, registryErr error) (telemetryCapacityScope, error) {
	result := telemetryCapacityScope{BucketStatus: "unreserved", SeriesStatus: "current"}
	old, err := t.telemetryBucket(ctx, key)
	if err != nil {
		return result, err
	}
	if old != nil {
		if inventoryHash.MatchString(old.Policy) {
			result.RetainedPolicyHash = &old.Policy
		}
		if !old.Updated.IsZero() {
			stamp := Stamp(old.Updated)
			result.LastReservationAt = &stamp
		}
		result.BucketStatus = "current"
		if old.Updated.After(now) {
			result.BucketStatus = "clock_rollback"
		}
	}
	projected, _, err := prepareTelemetryBucket(old, policy.hash(), limits, now, 0, 0)
	if old == nil && retained > 0 {
		err = errTelemetryRetained
	}
	switch {
	case errors.Is(err, errTelemetryPolicy):
		result.BucketStatus = "policy_mismatch"
	case err != nil:
		result.BucketStatus = "invalid_retained_state"
	default:
		result.AvailableSampleTokens, result.AvailableByteTokens = &projected.Samples, &projected.Bytes
	}
	if registryErr != nil {
		result.SeriesStatus = "invalid_retained_state"
	} else {
		result.ActiveAttemptedSeries = &count
		if earliest != nil {
			expiry := Stamp(earliest.Add(time.Duration(policy.SeriesRetentionSeconds) * time.Second))
			result.EarliestSeriesExpiry = &expiry
		}
	}
	return result, nil
}

func (s *Server) collectorAdmissionCapacity(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Admission capacity accepts no query parameters.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current collector version.")
		return
	}
	if err = s.TelemetryCapacity.validate(); err != nil {
		problem(w, 503, "telemetry_capacity_unavailable", "The deployment admission policy is unavailable.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		member, err := t.triageMembership(r.Context(), p)
		if err != nil {
			return err
		}
		if !allowed(member, "engineer") {
			return ErrNotFound
		}
		source, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		definition, asset, err := t.conditionBinding(r.Context(), source, &member)
		if err != nil {
			return err
		}
		if Num(source, "version") != expected {
			return ErrConflict
		}
		// The PostgreSQL clock is sampled after acquiring the workspace lock.
		now := t.now
		if t.sql != nil {
			if err := t.sql.QueryRow(r.Context(), "SELECT clock_timestamp()").Scan(&now); err != nil {
				return err
			}
		}
		policy := s.TelemetryCapacity
		cutoff := now.Add(-time.Duration(policy.SeriesRetentionSeconds) * time.Second)
		stats, registryErr := t.telemetrySeriesStats(r.Context(), Str(source, "id"), cutoff)
		if registryErr != nil && !errors.Is(registryErr, errTelemetryRetained) {
			return registryErr
		}
		collector, err := t.telemetryCapacityScope(r.Context(), "collector:"+Str(source, "id"), policy, policy.Collector, now, stats.CollectorCount, stats.CollectorRetained, stats.CollectorEarliest, registryErr)
		if err != nil {
			return err
		}
		workspace, err := t.telemetryCapacityScope(r.Context(), "workspace", policy, policy.Workspace, now, stats.WorkspaceCount, stats.WorkspaceRetained, stats.WorkspaceEarliest, registryErr)
		if err != nil {
			return err
		}
		if workspace.BucketStatus == "unreserved" && collector.BucketStatus != "unreserved" {
			workspace.BucketStatus = "invalid_retained_state"
			workspace.AvailableSampleTokens, workspace.AvailableByteTokens = nil, nil
		}
		retainedStatus := "consistent"
		for _, scope := range []telemetryCapacityScope{collector, workspace} {
			if scope.BucketStatus == "policy_mismatch" && retainedStatus == "consistent" {
				retainedStatus = "policy_mismatch"
			}
			if scope.BucketStatus == "invalid_retained_state" || scope.SeriesStatus == "invalid_retained_state" {
				retainedStatus = "invalid_retained_state"
			}
		}
		var workspaceView any
		visibility := "restricted"
		if len(member.Sites) == 0 {
			workspaceView, visibility = workspace, "whole_workspace"
		}
		result = Object{"snapshot_kind": "telemetry-admission-capacity-v1", "workspace_id": t.WS, "connector_id": Str(source, "id"), "connector_version": expected, "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "site": Str(asset, "site"), "collector_definition_hash": Str(definition, "definition_hash"), "as_of": Stamp(now), "policy": policy, "policy_sha256": policy.hash(), "token_unit": telemetryTokenUnit, "series_window_starts_at": Stamp(cutoff), "retained_state_status": retainedStatus, "workspace_visibility": visibility, "workspace": workspaceView, "collector": collector, "admission_status": "not_attempted", "operational_changes": false, "measurement_note": "Configured attempted-write budgets only. Projected refill does not reserve capacity, renew series, reset retained policy or grant admission. A consistent snapshot is not a whole-batch eligibility check or measured capacity. Replay and failed/ambiguous external writes consume attempted capacity without refund. The attempted-series window is not metric retention, local disk/WAL quota, queue age/emptiness, delivery, source health or operational qualification. Workspace usage is restricted for site-scoped membership."}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) || errors.Is(err, ErrRecoveryQuarantined) {
			failure(w, err)
		} else {
			problem(w, 503, "telemetry_capacity_unavailable", "Durable admission state could not be read; no capacity projection is available.")
		}
		return
	}
	respond(w, 200, result)
}
