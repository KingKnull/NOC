package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const maxCollectorReplayBytes = 64 << 10

type telegrafValidationError struct{ code, message string }

func (e *telegrafValidationError) Error() string { return e.message }
func invalidTelegraf(code, message string) error { return &telegrafValidationError{code, message} }

// Preserve exact field spellings and reject recursive duplicate keys before
// normalization; encoding/json otherwise accepts aliases and last-key wins.
func parseTelegrafBatch(raw []byte, limit int) (TelegrafBatch, error) {
	var batch TelegrafBatch
	if len(raw) > limit || !utf8.Valid(raw) || !telemetryQueryKeys(raw, "metrics") || evidence.Strict(raw, &batch) != nil {
		return batch, fmt.Errorf("invalid Telegraf JSON")
	}
	var envelope map[string]json.RawMessage
	_ = json.Unmarshal(raw, &envelope)
	var metrics []json.RawMessage
	if json.Unmarshal(envelope["metrics"], &metrics) != nil {
		return batch, fmt.Errorf("invalid Telegraf metrics")
	}
	for _, metric := range metrics {
		if !telemetryQueryKeys(metric, "name", "tags", "fields", "timestamp") {
			return batch, fmt.Errorf("invalid Telegraf metric fields")
		}
	}
	return batch, nil
}

func readTelegrafBatch(r *http.Request) (TelegrafBatch, error) {
	batch, _, err := readTelegrafBatchSized(r)
	return batch, err
}
func readTelegrafBatchSized(r *http.Request) (TelegrafBatch, int, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return TelegrafBatch{}, 0, fmt.Errorf("invalid content type")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 262145))
	if err != nil {
		return TelegrafBatch{}, 0, err
	}
	batch, err := parseTelegrafBatch(raw, 262144)
	return batch, len(raw), err
}

func collectorReplayReview(batch TelegrafBatch, raw string, ws string, source, definition Object, now time.Time) Object {
	samples, _, _, err := normalizeTelegraf(batch, ws, source, definition, now)
	status, code := "passes_ingress_validation", "none"
	var sampleCount any = len(samples)
	if err != nil {
		status, code, sampleCount = "requires_repair", "invalid_batch", nil
		var validation *telegrafValidationError
		if errors.As(err, &validation) {
			code = validation.code
		}
	}
	// These clocks describe only the submitted batch, never the local WAL.
	var oldest, newest time.Time
	validClocks := len(batch.Metrics) > 0
	for _, metric := range batch.Metrics {
		if metric.Timestamp <= 0 {
			validClocks = false
			break
		}
		at := time.Unix(0, metric.Timestamp).UTC()
		if oldest.IsZero() || at.Before(oldest) {
			oldest = at
		}
		if newest.IsZero() || at.After(newest) {
			newest = at
		}
	}
	var clocks any
	if validClocks {
		var age any
		if !oldest.After(now) {
			age = now.Sub(oldest).Seconds()
		}
		clocks = Object{"oldest_at": Stamp(oldest), "newest_at": Stamp(newest), "oldest_age_seconds": age, "future_clock_present": newest.After(now)}
	}
	return Object{"review_kind": "collector-replay-review-v1", "workspace_id": ws, "connector_id": Str(source, "id"), "asset_id": Str(definition, "asset_id"), "definition_hash": Str(definition, "definition_hash"), "revision": Num(definition, "revision"), "as_of": Stamp(now), "batch_sha256": HashToken(raw), "batch_bytes": len([]byte(raw)), "metric_count": len(batch.Metrics), "numeric_sample_count": sampleCount, "status": status, "validation_code": code, "batch_clocks": clocks, "ingress_max_sample_age_seconds": int64(telegrafSampleAgeLimit / time.Second), "local_backlog_age_status": "unverified", "admission_status": "not_attempted", "repair_authorization": "not_granted", "measurement_note": "This checks the submitted batch against the approved configuration at the snapshot. It does not establish delivery, current coverage, queue emptiness, oldest local queued age or device/service health. It does not approve repair or replay, verify source truth, check receipt ordering conflicts, or test dependencies/collector credentials."}
}

func (s *Server) reviewCollectorReplay(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Replay review accepts no query fields.")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		problem(w, 400, "invalid_request", "Supply a serialized JSON batch and approved definition hash.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 262145))
	var body struct {
		DefinitionHash string `json:"collector_definition_hash"`
		BatchJSON      string `json:"batch_json"`
	}
	if err != nil || len(raw) > 262144 || !utf8.Valid(raw) || !telemetryQueryKeys(raw, "collector_definition_hash", "batch_json") || evidence.Strict(raw, &body) != nil || len(body.BatchJSON) > maxCollectorReplayBytes || !inventoryHash.MatchString(body.DefinitionHash) {
		problem(w, 400, "invalid_request", "Supply one unambiguous JSON batch of at most 64 KiB and the approved definition hash.")
		return
	}
	batch, err := parseTelegrafBatch([]byte(body.BatchJSON), maxCollectorReplayBytes)
	if err != nil {
		problem(w, 400, "invalid_request", "The batch must have exact JSON fields, valid UTF-8 and no duplicate keys.")
		return
	}
	current, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if current.ID != p.ID {
		problem(w, 401, "unauthenticated", "The review session changed. Sign in again.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		source, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, source) || Str(source, "kind") != "telegraf" {
			return ErrNotFound
		}
		source, definition, asset, err := t.collectorApprovedBinding(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) {
			return ErrNotFound
		}
		if Str(definition, "definition_hash") != body.DefinitionHash {
			return ErrConflict
		}
		result = collectorReplayReview(batch, body.BatchJSON, m.ID, source, definition, t.now)
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
