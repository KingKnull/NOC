package platform

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
)

func (t *Tx) sentinelPending(ctx context.Context, limit int) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT data FROM sentinel_samples WHERE workspace_id=$1 AND data->>'state' IN ('accepted','retry_pending') AND coalesce((data->>'lease_until')::timestamptz,'epoch')<=$2 AND coalesce((data->>'retry_at')::timestamptz,'epoch')<=$2 ORDER BY data->>'received_at',id LIMIT $3`, t.WS, t.now, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		return out, rows.Err()
	}
	for _, row := range t.mem.Rows[t.WS]["sentinel_samples"] {
		if Str(row, "state") != "accepted" && Str(row, "state") != "retry_pending" {
			continue
		}
		lease, _ := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
		due, _ := time.Parse(time.RFC3339Nano, Str(row, "retry_at"))
		if !lease.After(t.now) && !due.After(t.now) {
			out = append(out, Clone(row))
		}
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "received_at") < Str(out[j], "received_at") })
	return out[:min(len(out), limit)], nil
}

// ProcessSentinelSamples advances retained accepted originals into the existing
// metric store. Reservation, external I/O and fenced receipt commits are separate.
// An ambiguous external result is retried at least once; it is never exact-once.
func (s *Server) ProcessSentinelSamples(ctx context.Context, ws string, limit int) (int, error) {
	if s.Sentinel == nil || s.Telemetry == nil {
		return 0, nil
	}
	if limit < 1 || limit > 16 {
		return 0, errSentinelInput
	}
	processed := 0
	for processed < limit {
		var claimed Object
		owner := ID()
		err := s.Store.With(ctx, ws, func(t *Tx) error {
			if err := t.RequireActive(ctx); err != nil {
				return err
			}
			rows, err := t.sentinelPending(ctx, 1)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return nil
			}
			claimed = rows[0]
			agent, err := t.sentinelGet(ctx, "sentinel_agents", Str(claimed, "agent_id"))
			if err != nil {
				return err
			}
			if err = t.sentinelAgentAuthority(ctx, agent); err != nil {
				version := Num(claimed, "version")
				claimed["state"], claimed["projection_error"] = "quarantined", "current_authority_unavailable"
				return t.sentinelRecord(ctx, "sentinel-projector", "sentinel.projection.quarantined", "sentinel_samples", claimed, version)
			}
			version := Num(claimed, "version")
			claimed["projection_owner"], claimed["lease_until"], claimed["generation"], claimed["projection_attempts"] = owner, Stamp(t.now.Add(2*time.Minute)), Num(claimed, "generation")+1, Num(claimed, "projection_attempts")+1
			return t.sentinelPut(ctx, "sentinel_samples", claimed, version)
		})
		if err != nil {
			return processed, err
		}
		if claimed == nil {
			return processed, nil
		}
		processed++
		if Str(claimed, "state") == "quarantined" {
			continue
		}
		err = s.sentinelProject(ctx, ws, claimed, owner)
		if err != nil {
			return processed, err
		}
	}
	return processed, nil
}
func sentinelProjectionBatch(request sentinel.SampleRequest, row Object, offset int) ([]TelemetrySample, int, error) {
	if offset < 0 || offset > len(request.Sample.Measurements) {
		return nil, offset, errSentinelInput
	}
	batch := []TelemetrySample{}
	wire := 0
	for next := offset; next < len(request.Sample.Measurements) && len(batch) < 256; next++ {
		m := request.Sample.Measurements[next]
		value, err := strconv.ParseFloat(m.Value, 64)
		if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, offset, errSentinelInput
		}
		labels := map[string]string{}
		for key, value := range m.Labels {
			labels[key] = value
		}
		for key, value := range map[string]string{"__name__": "sentinel_" + strings.ReplaceAll(m.Name, ".", "_"), "tenant": Str(row, "workspace_id"), "workspace_id": Str(row, "workspace_id"), "connector_id": Str(row, "source_id"), "site": Str(row, "site"), "asset_id": Str(row, "asset_id"), "source_id": Str(row, "source_id"), "agent_id": Str(row, "agent_id"), "producer_id": request.Sample.ProducerID, "collector": request.Sample.Collector, "sentinel_unit": m.Unit, "sentinel_kind": m.Kind} {
			labels[key] = value
		}
		sample := TelemetrySample{Metric: labels, Values: []float64{value}, Timestamps: []int64{request.Sample.ObservedAt.UnixMilli()}}
		cost := len(Marshal(sample)) + 1
		if cost > 262144 {
			return nil, offset, errSentinelInput
		}
		if wire+cost > 262144 {
			break
		}
		batch = append(batch, sample)
		wire += cost
	}
	return batch, offset + len(batch), nil
}
func (s *Server) sentinelProjectionFence(ctx context.Context, t *Tx, claimed Object, owner string) (Object, Object, error) {
	row, err := t.sentinelGet(ctx, "sentinel_samples", Str(claimed, "id"))
	if err != nil {
		return nil, nil, err
	}
	lease, e := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
	if e != nil || !t.now.Before(lease) || Str(row, "projection_owner") != owner || Num(row, "generation") != Num(claimed, "generation") || Str(row, "state") == "indexed" || Str(row, "state") == "quarantined" {
		return nil, nil, ErrConflict
	}
	agent, err := t.sentinelGet(ctx, "sentinel_agents", Str(row, "agent_id"))
	if err != nil {
		return nil, nil, err
	}
	if err = t.sentinelAgentAuthority(ctx, agent); err != nil {
		return nil, nil, err
	}
	if Str(row, "producer_id") != Str(agent, "producer_id") {
		return nil, nil, errSentinelIdentity
	}
	observed, e := time.Parse(time.RFC3339Nano, Str(row, "observed_at"))
	if e != nil {
		return nil, nil, errSentinelInput
	}
	if err = t.sentinelCaptureAuthority(ctx, agent, Str(row, "certificate_sha256"), observed); err != nil {
		return nil, nil, err
	}
	if _, err = t.sentinelApprovedConfiguration(ctx, agent, Str(row, "config_revision"), Str(row, "config_sha256")); err != nil {
		return nil, nil, err
	}
	return row, agent, nil
}
func (s *Server) sentinelProject(ctx context.Context, ws string, claimed Object, owner string) error {
	raw, err := s.Sentinel.Journal.Get(ctx, ws, Str(claimed, "agent_id"), Str(claimed, "id"), Str(claimed, "sha256"))
	var request sentinel.SampleRequest
	if err == nil {
		err = sentinel.DecodeStrictJSON(raw, &request, sentinel.MaxSampleBytes)
	}
	if err == nil {
		var canonical []byte
		canonical, err = sentinel.CanonicalSampleBytes(request)
		if err == nil && sentinel.PayloadSHA256(canonical) != Str(claimed, "sha256") {
			err = errSentinelInput
		}
	}
	if err != nil {
		return s.sentinelProjectionResult(ctx, ws, claimed, owner, "quarantined", "original_unavailable_or_invalid", int(Num(claimed, "projection_offset")))
	}
	offset := int(Num(claimed, "projection_offset"))
	for {
		batch, next, e := sentinelProjectionBatch(request, claimed, offset)
		if e != nil {
			return s.sentinelProjectionResult(ctx, ws, claimed, owner, "quarantined", "projection_shape_invalid", offset)
		}
		if len(batch) == 0 {
			return s.sentinelProjectionResult(ctx, ws, claimed, owner, "indexed", "", offset)
		}
		err = s.Store.With(ctx, ws, func(t *Tx) error {
			row, _, e := s.sentinelProjectionFence(ctx, t, claimed, owner)
			if e != nil {
				return e
			}
			if Num(row, "projection_offset") != int64(offset) {
				return ErrConflict
			}
			wire := 0
			for _, sample := range batch {
				wire += len(Marshal(sample)) + 1
			}
			return t.reserveTelemetry(ctx, Str(row, "source_id"), s.TelemetryCapacity, batch, wire)
		})
		if err != nil {
			if errors.Is(err, errSentinelIdentity) || errors.Is(err, ErrNotFound) {
				return s.sentinelProjectionResult(ctx, ws, claimed, owner, "quarantined", "current_authority_unavailable", offset)
			}
			return s.sentinelProjectionResult(ctx, ws, claimed, owner, "retry_pending", "capacity_or_authority_unavailable", offset)
		}
		writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = s.Telemetry.Write(writeCtx, batch)
		cancel()
		if err != nil {
			return s.sentinelProjectionResult(ctx, ws, claimed, owner, "retry_pending", "metric_store_unavailable_or_ambiguous", offset)
		}
		err = s.Store.With(ctx, ws, func(t *Tx) error {
			row, _, e := s.sentinelProjectionFence(ctx, t, claimed, owner)
			if e != nil {
				return e
			}
			version := Num(row, "version")
			row["projection_offset"], row["lease_until"] = next, Stamp(t.now.Add(2*time.Minute))
			return t.sentinelPut(ctx, "sentinel_samples", row, version)
		})
		if err != nil {
			return err
		}
		offset = next
	}
}
func (s *Server) sentinelProjectionResult(ctx context.Context, ws string, claimed Object, owner, state, code string, offset int) error {
	return s.Store.With(ctx, ws, func(t *Tx) error {
		row, err := t.sentinelGet(ctx, "sentinel_samples", Str(claimed, "id"))
		if err != nil {
			return err
		}
		if Str(row, "projection_owner") != owner || Num(row, "generation") != Num(claimed, "generation") {
			return ErrConflict
		}
		if state == "indexed" {
			if _, _, err = s.sentinelProjectionFence(ctx, t, claimed, owner); err != nil {
				return err
			}
		}
		version := Num(row, "version")
		row["state"], row["projection_error"], row["projection_offset"], row["projection_owner"], row["lease_until"] = state, code, offset, "", Stamp(t.now)
		if state == "retry_pending" {
			row["retry_at"] = Stamp(t.now.Add(30 * time.Second))
		}
		if err = t.sentinelRecord(ctx, "sentinel-projector", "sentinel.projection."+state, "sentinel_samples", row, version); err != nil {
			return err
		}
		agent, err := t.sentinelGet(ctx, "sentinel_agents", Str(row, "agent_id"))
		if err != nil {
			return err
		}
		if Str(agent, "last_sample_id") == Str(row, "id") && Str(agent, "state") == "active" {
			version = Num(agent, "version")
			agent["last_sample_state"] = state
			return t.sentinelPut(ctx, "sentinel_agents", agent, version)
		}
		return nil
	})
}
