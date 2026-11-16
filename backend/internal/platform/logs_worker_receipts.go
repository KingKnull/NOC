package platform

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"noc.local/platform/internal/logintel"
)

// One bounded batch amortizes verified backend visibility waits without raising
// the former four-batch workspace cycle's total selected-record limit.
const logReceiptBatchSize = 80
const logClaimDuration = 30 * time.Second
const logIndexBatchBytes = 8 << 20

// Claim identity survives process restarts. Version, generation, owner and
// expiration must all agree before a worker may publish a final domain state.
func setLogClaim(o Object, owner string, now time.Time) {
	o["claim_owner"], o["claim_generation"] = owner, Num(o, "claim_generation")+1
	o["claim_expires_at"], o["due_at"] = Stamp(now.Add(logClaimDuration)), Stamp(now.Add(logClaimDuration))
}
func logClaimCurrent(current, claim Object, now time.Time) bool {
	expires, err := time.Parse(time.RFC3339Nano, Str(current, "claim_expires_at"))
	return err == nil && now.Before(expires) && Str(current, "claim_owner") != "" &&
		Str(current, "claim_owner") == Str(claim, "claim_owner") &&
		Num(current, "claim_generation") == Num(claim, "claim_generation") &&
		Num(current, "version") == Num(claim, "version")
}
func clearLogClaim(o Object) {
	delete(o, "claim_owner")
	delete(o, "claim_expires_at")
}

func (t *Tx) logApprovedAuthority(ctx context.Context, record Object) (Principal, Membership, error) {
	if err := ctx.Err(); err != nil {
		return Principal{}, Membership{}, err
	}
	if err := t.RequireActive(ctx); err != nil {
		return Principal{}, Membership{}, err
	}
	if nativeLogSource(record) {
		agent, err := t.sentinelGet(ctx, "sentinel_agents", Str(record, "sentinel_agent_id"))
		if err != nil || Str(agent, "source_id") != Str(record, "id") || Str(agent, "site") != Str(record, "site") || Str(agent, "asset_id") != Str(record, "asset_id") || Str(record, "state") != "enabled" {
			return Principal{}, Membership{}, ErrNotFound
		}
		if err = t.sentinelAgentAuthority(ctx, agent); err != nil {
			return Principal{}, Membership{}, ErrNotFound
		}
		row, err := t.sentinelApprovedConfiguration(ctx, agent, Str(agent, "desired_config_revision"), Str(agent, "desired_config_sha256"))
		if err != nil || Str(row, "proposed_by") == Str(row, "approved_by") {
			return Principal{}, Membership{}, ErrNotFound
		}
		if _, err = t.sentinelOperator(ctx, Principal{ID: Str(row, "proposed_by")}, row, "engineer"); err != nil {
			return Principal{}, Membership{}, ErrNotFound
		}
		reviewer := Principal{ID: Str(row, "approved_by")}
		m, err := t.sentinelOperator(ctx, reviewer, row, "approve")
		return reviewer, m, err
	}
	author, reviewer := Str(record, "created_by"), Str(record, "approved_by")
	if author == "" || reviewer == "" || author == reviewer {
		return Principal{}, Membership{}, ErrNotFound
	}
	for _, id := range []string{author, reviewer} {
		member, err := t.sharedViewMembership(ctx, Principal{ID: id}, false)
		if err != nil || !allowed(member, "configure") || !visible(member, record) {
			return Principal{}, Membership{}, ErrNotFound
		}
		if id == reviewer {
			return Principal{ID: reviewer}, member, nil
		}
	}
	return Principal{}, Membership{}, ErrNotFound
}

func (s *Server) indexLogReceipt(ctx context.Context, ws string, snapshot Object) error {
	return s.indexLogReceipts(ctx, ws, []Object{snapshot})
}

func (s *Server) indexLogReceipts(ctx context.Context, ws string, snapshots []Object) error {
	if len(snapshots) > logReceiptBatchSize {
		snapshots = snapshots[:logReceiptBatchSize]
	}
	claims := []Object{}
	owner := ID()
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		for _, snapshot := range snapshots {
			claim, err := t.logGet(ctx, "receipt", Str(snapshot, "id"))
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			state := Str(claim, "state")
			due, dueErr := time.Parse(time.RFC3339Nano, Str(claim, "due_at"))
			if Num(claim, "version") != Num(snapshot, "version") || dueErr != nil || due.After(t.now) || (state != "staged" && state != "accepted" && state != "indexing") {
				continue
			}
			if state == "staged" {
				created, err := time.Parse(time.RFC3339Nano, Str(claim, "created_at"))
				// A live ingestion request gets time to finish publishing its original.
				if err != nil || created.Add(logClaimDuration).After(t.now) {
					continue
				}
			}
			if state != "indexing" {
				claim["acceptance_committed"] = state == "accepted"
			} else if _, exists := claim["acceptance_committed"]; !exists {
				// Older workers marked indexing only after a committed acceptance.
				claim["acceptance_committed"] = Str(claim, "raw_sha256") != "" && Str(claim, "raw_sha256") == Str(claim, "payload_sha256")
			}
			claim["state"], claim["attempts"] = "indexing", Num(claim, "attempts")+1
			setLogClaim(claim, owner, t.now)
			if err = t.logRuntimePut(ctx, "receipt", claim, Num(claim, "version")); err != nil {
				return err
			}
			claims = append(claims, claim)
		}
		return nil
	})
	if err != nil || len(claims) == 0 {
		return err
	}

	type original struct {
		claim    Object
		event    logintel.Event
		err      error
		metadata *LogCollectorMetadata
	}
	originals := make([]original, 0, len(claims))
	for _, claim := range claims {
		e, err := s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: ws}, Str(claim, "id"))
		if err == nil && (e.EventID != Str(claim, "id") || e.WorkspaceID != ws || e.RawSHA256 != Str(claim, "payload_sha256") || e.SourceID != Str(claim, "source_id") || e.Site != Str(claim, "site") || logCollectorProvenance(e) != Str(claim, "collector_metadata_sha256")) {
			err = logintel.ErrIdentityConflict
		}
		if err == nil && e.ParserName != "network_metadata" {
			// Upgrade older pending metadata projections using retained searchable
			// fields only; protected originals and redactions remain unchanged.
			logintel.ProjectNetworkMetadata(&e)
		}
		var metadata *LogCollectorMetadata
		if raw, ok := e.IngestionMetadata["collector_metadata"].(string); ok {
			var m LogCollectorMetadata
			if json.Unmarshal([]byte(raw), &m) == nil {
				metadata = &m
			}
		}
		originals = append(originals, original{claim: claim, event: e, err: err, metadata: metadata})
	}
	// Commit recovered acceptance and custody before any backend indexing occurs.
	ready := []original{}
	batchBytes := 0
	err = s.Store.With(ctx, ws, func(t *Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		for _, item := range originals {
			current, err := t.logGet(ctx, "receipt", Str(item.claim, "id"))
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			if !logClaimCurrent(current, item.claim, t.now) || Str(current, "state") != "indexing" {
				continue
			}
			if item.err != nil {
				state, code := logOriginalFailure(item.err)
				if state == "retry" {
					state = "accepted"
					if current["acceptance_committed"] != true {
						state = "staged"
					}
				}
				current["state"], current["last_error"], current["due_at"] = state, code, Stamp(t.now.Add(30*time.Second))
				clearLogClaim(current)
				if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
					return err
				}
				if err = t.Audit(ctx, "log-worker", "logs.index."+state, Str(current, "id"), Object{"reason": code}); err != nil {
					return err
				}
				s.Logs.Failed.Add(1)
				continue
			}
			sourceCheck, sourceErr := t.logGet(ctx, "source", Str(current, "source_id"))
			if sourceErr == nil && nativeLogSource(sourceCheck) || item.metadata != nil && item.metadata.Sentinel != nil {
				if sourceErr == nil {
					sourceErr = t.sentinelLogOriginalAuthority(ctx, sourceCheck, item.event)
				}
				if sourceErr != nil {
					current["state"], current["last_error"] = "quarantined", "native_source_authority_changed"
					clearLogClaim(current)
					if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
						return err
					}
					if err = t.Audit(ctx, "log-worker", "logs.index.quarantined", Str(current, "id"), Object{"reason": "native_source_authority_changed"}); err != nil {
						return err
					}
					continue
				}
			} else if sourceErr != nil && !errors.Is(sourceErr, ErrNotFound) {
				return sourceErr
			}
			if current["acceptance_committed"] != true {
				source, err := t.logGet(ctx, "source", Str(current, "source_id"))
				if err == nil && (Str(source, "state") != "enabled" || Str(source, "site") != item.event.Site || Str(source, "asset_id") != item.event.AssetID) {
					err = ErrNotFound
				}
				if err == nil {
					_, _, err = t.logApprovedAuthority(ctx, source)
				}
				if err == nil {
					err = t.commitNetworkRecord(ctx, source, current, item.event)
				}
				if err != nil {
					if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrConflict) && !errors.Is(err, logintel.ErrIdentityConflict) {
						return err
					}
					current["state"], current["last_error"] = "quarantined", "source_authority_changed"
					clearLogClaim(current)
					if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
						return err
					}
					if err = t.Audit(ctx, "log-worker", "logs.index.quarantined", Str(current, "id"), Object{"reason": "source_authority_changed"}); err != nil {
						return err
					}
					continue
				}
				current["acceptance_committed"], current["accepted_at"], current["parse_status"], current["raw_sha256"] = true, Stamp(t.now), item.event.ParseStatus, item.event.RawSHA256
				source["received_events"], source["last_received_at"] = Num(source, "received_events")+1, Stamp(t.now)
				if item.event.ParseStatus == "failed" {
					source["parsing_failures"] = Num(source, "parsing_failures") + 1
				}
				if err = t.logRuntimePut(ctx, "source", source, Num(source, "version")); err != nil {
					return err
				}
				if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
					return err
				}
				if err = t.Audit(ctx, "collector:"+item.event.SourceID, "logs.accepted", item.event.EventID, Object{"reconciled": true, "source_id": item.event.SourceID, "raw_sha256": item.event.RawSHA256, "parse_status": item.event.ParseStatus}); err != nil {
					return err
				}
			}
			item.claim = current
			item.event.RawMessage, item.event.RawBase64 = "", ""
			item.event.StructuredFields = map[string]any(scrub(Object(item.event.StructuredFields)))
			item.event.IngestionMetadata = map[string]any(scrub(Object(item.event.IngestionMetadata)))
			delete(item.event.IngestionMetadata, "collector_metadata")
			size := len(Marshal(item.event))
			if batchBytes+size > logIndexBatchBytes {
				current["state"], current["due_at"], current["last_error"] = "accepted", Stamp(t.now.Add(5*time.Second)), "index_batch_budget"
				clearLogClaim(current)
				if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
					return err
				}
				continue
			}
			batchBytes += size
			ready = append(ready, item)
		}
		return nil
	})
	if err != nil || len(ready) == 0 {
		return err
	}
	events := make([]logintel.Event, len(ready))
	for i, item := range ready {
		events[i] = item.event
	}
	writeErr := s.Logs.Backend.Write(ctx, events)
	indexed := int64(0)
	err = s.Store.With(ctx, ws, func(t *Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		for _, item := range ready {
			current, err := t.logGet(ctx, "receipt", Str(item.claim, "id"))
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			if !logClaimCurrent(current, item.claim, t.now) || Str(current, "state") != "indexing" {
				continue
			}
			if item.metadata != nil && item.metadata.Sentinel != nil {
				source, authErr := t.logGet(ctx, "source", Str(current, "source_id"))
				if authErr == nil {
					authErr = t.sentinelLogEventAuthority(ctx, source, item.metadata)
				}
				if authErr != nil {
					current["state"], current["last_error"] = "quarantined", "native_source_authority_changed"
					clearLogClaim(current)
					if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
						return err
					}
					if err = t.Audit(ctx, "log-worker", "logs.index.quarantined", Str(current, "id"), Object{"reason": "native_source_authority_changed_after_write"}); err != nil {
						return err
					}
					continue
				}
			}
			if writeErr == nil {
				current["state"], current["indexed_at"] = "indexed", Stamp(t.now)
				delete(current, "last_error")
				indexed++
			} else {
				// A timeout may follow a successful backend commit. Keep the original
				// and retry the same stable event identity; never claim exactly-once.
				current["state"], current["last_error"], current["due_at"] = "accepted", "storage_write_unconfirmed", Stamp(t.now.Add(time.Duration(min(300, 5*Num(current, "attempts")))*time.Second))
			}
			clearLogClaim(current)
			if err = t.logRuntimePut(ctx, "receipt", current, Num(current, "version")); err != nil {
				return err
			}
			if err = t.Audit(ctx, "log-worker", "logs.index."+Str(current, "state"), Str(current, "id"), Object{"attempt": Num(current, "attempts"), "claim_generation": Num(current, "claim_generation")}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.Logs.Indexed.Add(indexed)
	}
	if writeErr != nil {
		s.Logs.Failed.Add(int64(len(ready)))
	}
	return err
}

func logOriginalFailure(err error) (string, string) {
	if errors.Is(err, logintel.ErrEventNotFound) {
		return "quarantined", "protected_original_missing"
	}
	if errors.Is(err, logintel.ErrIdentityConflict) {
		return "quarantined", "protected_original_mismatch"
	}
	var pathErr *os.PathError
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &pathErr) {
		return "retry", "protected_original_unavailable"
	}
	return "quarantined", "protected_original_corrupt"
}
