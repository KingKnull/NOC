package platform

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"noc.local/platform/internal/logintel"
	"strings"
	"time"
)

type LogInput struct {
	EventID           string                `json:"event_id"`
	RawMessage        string                `json:"raw_message,omitempty"`
	Event             json.RawMessage       `json:"event,omitempty"`
	RawBase64         *string               `json:"raw_base64,omitempty"`
	CollectorMetadata *LogCollectorMetadata `json:"collector_metadata,omitempty"`
	payloadForms      int
}

var errLogInput = errors.New("invalid log input")

type logBatch struct {
	SourceID          string                `json:"source_id"`
	Events            []LogInput            `json:"events,omitempty"`
	EventID           string                `json:"event_id,omitempty"`
	RawMessage        string                `json:"raw_message,omitempty"`
	Event             json.RawMessage       `json:"event,omitempty"`
	RawBase64         *string               `json:"raw_base64,omitempty"`
	CollectorMetadata *LogCollectorMetadata `json:"collector_metadata,omitempty"`
	payloadForms      int
	singleFields      bool
}

func logEventID(ws, source, id string) string {
	sum := sha256.Sum256([]byte(ws + "\x00" + source + "\x00" + id))
	b := sum[:16]
	b[6] = (b[6] & 15) | 0x50
	b[8] = (b[8] & 63) | 0x80
	x := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", x[:8], x[8:12], x[12:16], x[16:20], x[20:])
}
func (s *Server) logCredential(ctx context.Context, source, token string) (string, string, error) {
	if !validID.MatchString(source) || token == "" || len(token) > 128 {
		return "", "", ErrNotFound
	}
	hash := HashToken(token)
	var ws, stored string
	var active bool
	if s.Store.Pool != nil {
		err := s.Store.Pool.QueryRow(ctx, "SELECT workspace_id,token_hash,active FROM connector_credentials WHERE connector_id=$1", source).Scan(&ws, &stored, &active)
		if err != nil {
			return "", "", ErrNotFound
		}
	} else {
		s.mu.Lock()
		c, ok := s.credential[source]
		s.mu.Unlock()
		ws, stored, active = c.WS, c.Hash, ok
	}
	if !active || subtle.ConstantTimeCompare([]byte(stored), []byte(hash)) != 1 {
		return "", "", ErrNotFound
	}
	return ws, hash, nil
}
func logRedactions(source Object) ([]logintel.RedactionRule, error) {
	// Default masking affects search records; byte-exact originals remain encrypted.
	rules := []logintel.RedactionRule{{Name: "credential assignments", Pattern: `(?i)(password|passwd|secret|token|authorization|api[_-]?key)\s*[:=]\s*[^\s,;]+`, Replacement: "[REDACTED]"}, {Name: "bearer", Pattern: `(?i)Bearer\s+[a-z0-9._~+/-]+=*`, Replacement: "Bearer [REDACTED]"}}
	if value, ok := source["redactions"]; ok {
		var extra []logintel.RedactionRule
		if err := json.Unmarshal(Marshal(value), &extra); err != nil || len(extra) > 32 {
			return nil, fmt.Errorf("invalid masking configuration")
		}
		rules = append(rules, extra...)
	}
	return rules, nil
}
func (s *Server) acceptLog(ctx context.Context, ws, sourceID, credentialHash, peer string, input LogInput, authority ...func(*Tx, Object) error) (Object, error) {
	if len(input.EventID) > 256 || input.EventID == "" || strings.ContainsAny(input.EventID, "\r\n\x00") {
		return nil, fmt.Errorf("%w: event_id must be a bounded stable producer identity", errLogInput)
	}
	raw, metadata, metadataHash, err := resolveLogInput(input)
	if err != nil {
		return nil, err
	}
	if len(authority) > 1 || metadata != nil && metadata.Sentinel != nil && len(authority) == 0 {
		return nil, fmt.Errorf("%w: native provenance requires enrolled route", errLogInput)
	}
	id := logEventID(ws, sourceID, input.EventID)
	payloadHash := HashToken(string(raw))
	var source, receipt Object
	err = s.Store.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		var err error
		source, err = t.logGet(ctx, "source", sourceID)
		if err != nil {
			return err
		}
		if nativeLogSource(source) && len(authority) == 0 {
			return ErrNotFound
		}
		if len(authority) == 1 {
			if err = authority[0](t, source); err != nil {
				return err
			}
		}
		if Str(source, "state") != "enabled" {
			return ErrNotFound
		}
		if networkSource(source) {
			if _, err = t.networkSourceAuthority(ctx, source, nil); err != nil {
				return err
			}
		}
		if metadata != nil {
			observed, _ := time.Parse(time.RFC3339Nano, metadata.ObservedTimestamp)
			if observed.After(t.now.Add(2 * time.Minute)) {
				return fmt.Errorf("%w: future collector observation", errLogInput)
			}
		}
		if credentialHash != "" {
			if err = s.collectorCredentialCurrent(ctx, t, sourceID, credentialHash); err != nil {
				return err
			}
		}
		old, err := t.logGet(ctx, "receipt", id)
		if err == nil {
			if Str(old, "payload_sha256") != payloadHash || Str(old, "source_id") != sourceID || Str(old, "collector_metadata_sha256") != metadataHash {
				return ErrIdempotency
			}
			if old["network_record"] != nil {
				p, e := sourceNetworkProfile(source)
				if e != nil {
					return e
				}
				if _, e = networkReceiptRecord(old, source, p, t.now); e != nil {
					return e
				}
			}
			receipt = old
			return nil
		}
		if err != ErrNotFound {
			return err
		}
		if err = t.reserveLogAdmission(ctx, sourceID, len(raw)); err != nil {
			return err
		}
		receipt = NewObject(t.now, Object{"id": id, "site": Str(source, "site"), "source_id": sourceID, "producer_event_id_sha256": HashToken(input.EventID), "payload_sha256": payloadHash, "state": "staged", "source_version": Num(source, "version"), "due_at": Stamp(t.now), "attempts": 0})
		receipt["id"] = id
		if metadataHash != "" {
			receipt["collector_metadata_sha256"] = metadataHash
		}
		if err = t.stageNetworkRecord(ctx, source, receipt, raw); err != nil {
			return err
		}
		return t.logPut(ctx, "receipt", receipt, 0)
	})
	if err != nil {
		return nil, err
	}
	if Str(receipt, "state") == "quarantined" {
		return nil, fmt.Errorf("receipt quarantined; authenticated operator reconciliation required")
	}
	if Str(receipt, "state") == "indexed" || Str(receipt, "state") == "accepted" {
		original, readErr := s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: ws}, id)
		if readErr != nil {
			return nil, readErr
		}
		if original.RawSHA256 != payloadHash || original.SourceID != sourceID || logCollectorProvenance(original) != metadataHash {
			return nil, logintel.ErrIdentityConflict
		}
		if networkSource(source) && Str(receipt, "state") == "indexed" {
			receipt, readErr = s.reconcileNetworkReplayIndex(ctx, ws, source, receipt, credentialHash)
			if readErr != nil {
				return nil, readErr
			}
		}
		return Object{"event_id": id, "receipt_id": id, "state": Str(receipt, "state"), "duplicate": true}, nil
	}
	location := time.UTC
	if name := Str(source, "timezone"); name != "" {
		location, err = time.LoadLocation(name)
		if err != nil {
			return nil, fmt.Errorf("invalid source timezone")
		}
	}
	rules, err := logRedactions(source)
	if err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, Str(receipt, "created_at"))
	e, err := logintel.Normalize(raw, logintel.NormalizeOptions{EventID: id, WorkspaceID: ws, Site: Str(source, "site"), SourceID: sourceID, SourceName: Str(source, "name"), SourceType: Str(source, "source_type"), AssetID: Str(source, "asset_id"), PeerIP: peer, ReceivedAt: at, Location: location, MaxClockSkew: 2 * time.Minute, Redactions: rules})
	if err != nil {
		return nil, err
	}
	enrichCollectorLog(&e, metadata, metadataHash)
	stored, duplicate, err := s.Logs.Journal.Put(ctx, e)
	if err != nil {
		return nil, err
	}
	if logCollectorProvenance(stored) != metadataHash {
		return nil, logintel.ErrIdentityConflict
	}
	err = s.Store.With(ctx, ws, func(t *Tx) error {
		current, err := t.logGet(ctx, "source", sourceID)
		if err != nil {
			return err
		}
		if len(authority) == 1 {
			if err = authority[0](t, current); err != nil {
				return err
			}
		}
		if Str(current, "state") != "enabled" || Num(current, "version") != Num(source, "version") {
			return ErrConflict
		}
		if credentialHash != "" {
			if err = s.collectorCredentialCurrent(ctx, t, sourceID, credentialHash); err != nil {
				return err
			}
		}
		receipt, err = t.logGet(ctx, "receipt", id)
		if err != nil {
			return err
		}
		if Str(receipt, "state") != "staged" {
			return nil
		}
		if err = t.commitNetworkRecord(ctx, current, receipt, stored); err != nil {
			return err
		}
		receipt["state"], receipt["parse_status"], receipt["raw_sha256"] = "accepted", stored.ParseStatus, stored.RawSHA256
		if err = t.logPut(ctx, "receipt", receipt, Num(receipt, "version")); err != nil {
			return err
		}
		current["last_received_at"] = Stamp(t.now)
		current["received_events"] = Num(current, "received_events") + 1
		if stored.ParseStatus == "failed" {
			current["parsing_failures"] = Num(current, "parsing_failures") + 1
		}
		if err = t.logRuntimePut(ctx, "source", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Audit(ctx, "collector:"+sourceID, "logs.accepted", id, Object{"source_id": sourceID, "parse_status": stored.ParseStatus, "raw_sha256": stored.RawSHA256})
	})
	if err != nil {
		return nil, err
	}
	return Object{"event_id": id, "receipt_id": id, "state": "accepted", "duplicate": duplicate, "parse_status": stored.ParseStatus}, nil
}
func (t *Tx) reserveLogAdmission(ctx context.Context, source string, bytes int) error {
	limits := []TelemetryCapacityLimits{{SamplesPerSecond: 5000, SampleBurst: 10000, BytesPerSecond: 8 << 20, ByteBurst: 16 << 20}, {SamplesPerSecond: 1000, SampleBurst: 2000, BytesPerSecond: 2 << 20, ByteBurst: 4 << 20}}
	keys := []string{"logs:workspace", "logs:source:" + source}
	buckets := make([]telemetryBucket, 2)
	for i, key := range keys {
		old, err := t.telemetryBucket(ctx, key)
		if err != nil {
			return err
		}
		b, limited, err := prepareTelemetryBucket(old, HashToken("logs-admission-v1"), limits[i], t.now, 1, int64(bytes))
		if err != nil {
			return err
		}
		if limited != nil {
			return limited
		}
		buckets[i] = b
	}
	for i, key := range keys {
		if err := t.putTelemetryBucket(ctx, key, buckets[i]); err != nil {
			return err
		}
	}
	return nil
}
func (s *Server) ingestLogs(w http.ResponseWriter, r *http.Request) {
	if s.Logs == nil {
		problem(w, 503, "logs_unconfigured", "Configure the local log store and protected spool first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if encoding := r.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		problem(w, 415, "unsupported_log_encoding", "Log ingestion accepts uncompressed JSON.")
		return
	}
	var body logBatch
	if err := decodeLogBatch(r, &body); err != nil {
		problem(w, 400, "invalid_log_batch", err.Error())
		return
	}
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		problem(w, 401, "invalid_source", "Log source authentication failed.")
		return
	}
	ws, hash, err := s.logCredential(ctx, body.SourceID, strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		problem(w, 401, "invalid_source", "Log source authentication failed.")
		return
	}
	inputs := body.Events
	if len(inputs) == 0 {
		inputs = []LogInput{{EventID: body.EventID, RawMessage: body.RawMessage, Event: body.Event, RawBase64: body.RawBase64, CollectorMetadata: body.CollectorMetadata, payloadForms: body.payloadForms}}
	} else if body.singleFields {
		problem(w, 400, "invalid_log_batch", "Do not mix single-event and batch fields.")
		return
	}
	if len(inputs) > 256 {
		problem(w, 400, "invalid_log_batch", "At most 256 events are accepted per batch.")
		return
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	items := []Object{}
	accepted := 0
	for i, input := range inputs {
		receipt, err := s.acceptLog(ctx, ws, body.SourceID, hash, peer, input)
		if err != nil {
			s.Logs.IngestionRejected.Add(1)
			counterErr := s.Store.With(ctx, ws, func(t *Tx) error {
				source, err := t.logGet(ctx, "source", body.SourceID)
				if err != nil {
					return err
				}
				source["ingestion_failures"] = Num(source, "ingestion_failures") + 1
				return t.logRuntimePut(ctx, "source", source, Num(source, "version"))
			})
			if counterErr != nil {
				s.Logs.RejectionCounterUnavailable.Add(1)
			}
			code := "storage_unavailable"
			retry := true
			if errors.Is(err, errLogInput) {
				code = "invalid_event"
				retry = false
			}
			if errors.Is(err, logintel.ErrIdentityConflict) || errors.Is(err, ErrIdempotency) {
				code = "identity_conflict"
				retry = false
			} else if errors.Is(err, logintel.ErrCapacity) {
				code = "capacity_exhausted"
				retry = true
			} else {
				var limited *telemetryCapacityError
				if errors.As(err, &limited) {
					code = "rate_limited"
					retry = true
				} else if err == ErrConflict || err == ErrNotFound || errors.Is(err, ErrWorkspaceInactive) {
					code = "source_unavailable"
					retry = true
				}
			}
			state := "rejected"
			if retry {
				state = "unconfirmed"
			}
			item := Object{"index": i, "state": state, "code": code, "retryable": retry}
			if input.EventID != "" && len(input.EventID) <= 256 {
				item["receipt_id"] = logEventID(ws, body.SourceID, input.EventID)
				item["event_id"] = item["receipt_id"]
			}
			items = append(items, item)
			continue
		}
		receipt["index"] = i
		items = append(items, receipt)
		accepted++
	}
	status := 202
	if accepted != len(inputs) {
		status = 207
	}
	respond(w, status, Object{"items": items, "accepted": accepted, "rejected": len(inputs) - accepted, "acceptance": "encrypted durable journal and committed receipt; search indexing is asynchronous"})
}
