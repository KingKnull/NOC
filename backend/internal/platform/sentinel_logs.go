package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/sentinel"
)

func nativeLogSource(source Object) bool { return Str(source, "sentinel_agent_id") != "" }

// Configuration authority is re-resolved; approval and runtime reporting are
// separate facts. Retained approved revisions permit historical queue replay.
func (t *Tx) sentinelLogsConfiguration(ctx context.Context, agent Object, revision, hash string) (Object, sentinel.Config, error) {
	row, err := t.sentinelApprovedConfiguration(ctx, agent, revision, hash)
	if err != nil {
		return nil, sentinel.Config{}, ErrNotFound
	}
	cfg, actual, err := sentinelManaged(Str(row, "configuration_yaml"))
	if err != nil || actual != hash || cfg.Logs == nil || !cfg.Logs.Enabled || Str(row, "site") != Str(agent, "site") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "proposed_by") == Str(row, "approved_by") {
		return nil, cfg, ErrNotFound
	}
	for _, check := range []struct{ id, action string }{{Str(row, "proposed_by"), "engineer"}, {Str(row, "approved_by"), "approve"}} {
		if check.id == "" {
			return nil, cfg, ErrNotFound
		}
		if _, err = t.sentinelOperator(ctx, Principal{ID: check.id}, row, check.action); err != nil {
			return nil, cfg, ErrNotFound
		}
	}
	return row, cfg, nil
}
func (t *Tx) sentinelLogEventAuthority(ctx context.Context, source Object, m *LogCollectorMetadata) error {
	if !nativeLogSource(source) || m == nil || m.Sentinel == nil || m.Sentinel.Validate() != nil {
		return ErrNotFound
	}
	if t.sql != nil {
		var id string
		if err := t.sql.QueryRow(ctx, "SELECT id::text FROM sentinel_agents WHERE workspace_id=$1 AND id=$2 FOR SHARE", t.WS, Str(source, "sentinel_agent_id")).Scan(&id); err != nil {
			return ErrNotFound
		}
	}
	agent, err := t.sentinelGet(ctx, "sentinel_agents", Str(source, "sentinel_agent_id"))
	if err != nil || Str(source, "state") != "enabled" || Str(source, "id") != Str(agent, "source_id") || Str(source, "site") != Str(agent, "site") || Str(source, "asset_id") != Str(agent, "asset_id") || m.Sentinel.AgentID != Str(agent, "id") || m.Sentinel.CertificateSHA256 != Str(agent, "certificate_sha256") {
		return ErrNotFound
	}
	if err = t.sentinelAgentAuthority(ctx, agent); err != nil {
		return ErrNotFound
	}
	_, cfg, err := t.sentinelLogsConfiguration(ctx, agent, m.Sentinel.ConfigRevision, m.Sentinel.ConfigSHA256)
	if err != nil {
		return err
	}
	observed, e := time.Parse(time.RFC3339Nano, m.ObservedTimestamp)
	notBefore, e2 := time.Parse(time.RFC3339Nano, Str(agent, "certificate_not_before"))
	if e != nil || e2 != nil || observed.Before(notBefore) || observed.After(t.now.Add(2*time.Minute)) {
		return errLogInput
	}
	if m.JournalCursor == "" {
		for _, input := range cfg.Logs.Files {
			if input.ID == m.InputID && input.Mode == m.CollectionMode {
				return nil
			}
		}
	} else {
		for _, input := range cfg.Logs.Journals {
			if input.ID == m.InputID && input.Mode == m.CollectionMode {
				return nil
			}
		}
	}
	return ErrNotFound
}
func (t *Tx) sentinelLogOriginalAuthority(ctx context.Context, source Object, event logintel.Event) error {
	var m LogCollectorMetadata
	raw, ok := event.IngestionMetadata["collector_metadata"].(string)
	if !ok || json.Unmarshal([]byte(raw), &m) != nil {
		return ErrNotFound
	}
	return t.sentinelLogEventAuthority(ctx, source, &m)
}
func (s *Server) sentinelLogs(w http.ResponseWriter, r *http.Request) {
	if s.Logs == nil {
		problem(w, 503, "logs_unconfigured", "Configure the protected log journal and index first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if r.Header.Get("Authorization") != "" {
		sentinelFailure(w, errSentinelIdentity)
		return
	}
	if encoding := r.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		problem(w, 415, "unsupported_log_encoding", "Log ingestion accepts uncompressed JSON.")
		return
	}
	var body logBatch
	if err := decodeLogBatch(r, &body); err != nil || len(body.Events) < 1 || len(body.Events) > 8 || body.singleFields {
		sentinelFailure(w, errSentinelInput)
		return
	}
	err := s.Store.With(ctx, r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(ctx, t, r)
		if err != nil {
			return err
		}
		if body.SourceID != Str(agent, "source_id") {
			return errSentinelIdentity
		}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	items := []Object{}
	accepted := 0
	for i, input := range body.Events {
		_, metadata, _, err := resolveLogInput(input)
		if err == nil {
			err = s.Store.With(ctx, r.PathValue("ws"), func(t *Tx) error {
				agent, err := s.sentinelNative(ctx, t, r)
				if err != nil {
					return err
				}
				if metadata == nil || metadata.Sentinel == nil || metadata.Sentinel.AgentID != Str(agent, "id") || metadata.Sentinel.CertificateSHA256 != Str(agent, "certificate_sha256") {
					return ErrNotFound
				}
				row, _, err := t.sentinelLogsConfiguration(ctx, agent, metadata.Sentinel.ConfigRevision, metadata.Sentinel.ConfigSHA256)
				if err != nil {
					return err
				}
				source, err := t.logGet(ctx, "source", body.SourceID)
				if errors.Is(err, ErrNotFound) {
					source = NewObject(t.now, Object{"id": body.SourceID, "name": "SENTINEL · " + boundedSentinelLogHostname(Str(agent, "hostname")), "site": agent["site"], "asset_id": agent["asset_id"], "source_type": "linux", "timezone": "UTC", "state": "enabled", "sentinel_agent_id": agent["id"], "created_by": row["proposed_by"], "approved_by": row["approved_by"], "approved_at": row["approved_at"]})
					source["id"] = body.SourceID
					if err = t.sentinelLogEventAuthority(ctx, source, metadata); err != nil {
						return err
					}
					if err = t.logPut(ctx, "source", source, 0); err != nil {
						return err
					}
					return t.Audit(ctx, Str(agent, "id"), "sentinel.logs.source_bound", body.SourceID, Object{"config_revision": metadata.Sentinel.ConfigRevision, "config_sha256": metadata.Sentinel.ConfigSHA256})
				}
				if err != nil {
					return err
				}
				return t.sentinelLogEventAuthority(ctx, source, metadata)
			})
		}
		var receipt Object
		if err == nil {
			receipt, err = s.acceptLog(ctx, r.PathValue("ws"), body.SourceID, "", peer, input, func(t *Tx, source Object) error {
				agent, err := s.sentinelNative(ctx, t, r)
				if err != nil {
					return err
				}
				if Str(agent, "source_id") != body.SourceID {
					return ErrNotFound
				}
				return t.sentinelLogEventAuthority(ctx, source, metadata)
			})
		}
		if err != nil {
			s.Logs.IngestionRejected.Add(1)
			code, state, retry := "storage_unavailable", "unconfirmed", true
			if errors.Is(err, errLogInput) {
				code, state, retry = "invalid_event", "rejected", false
			} else if errors.Is(err, ErrIdempotency) || errors.Is(err, logintel.ErrIdentityConflict) {
				code, state, retry = "identity_conflict", "rejected", false
			} else if errors.Is(err, ErrNotFound) || errors.Is(err, errSentinelIdentity) || errors.Is(err, ErrConflict) {
				code = "source_unavailable"
			}
			items = append(items, Object{"index": i, "state": state, "code": code, "retryable": retry})
			continue
		}
		receipt["index"] = i
		items = append(items, receipt)
		accepted++
	}
	status := 202
	if accepted != len(body.Events) {
		status = 207
	}
	respond(w, status, Object{"items": items, "accepted": accepted, "rejected": len(body.Events) - accepted, "acceptance": "encrypted durable journal and committed receipt; search indexing is asynchronous"})
}

func boundedSentinelLogHostname(host string) string { return host[:min(len(host), 100)] }
