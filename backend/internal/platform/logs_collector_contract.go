package platform

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
)

// LogCollectorMetadata is producer provenance, never workspace/site authority.
// Offsets remain int64 through decoding and canonical hashing.
type LogCollectorMetadata struct {
	Sentinel          *logcollector.SentinelProvenance `json:"sentinel,omitempty"`
	InputID           string                           `json:"input_id"`
	InputGeneration   string                           `json:"input_generation"`
	ObservedTimestamp string                           `json:"observed_timestamp"`
	Incomplete        bool                             `json:"incomplete"`
	IncompleteReason  string                           `json:"incomplete_reason"`
	CollectionMode    string                           `json:"collection_mode"`
	StartOffset       int64                            `json:"start_offset"`
	EndOffset         int64                            `json:"end_offset"`
	JournalCursor     string                           `json:"journal_cursor"`
	JournalBootID     string                           `json:"journal_boot_id"`
}

// Decode only schema-owned fields here. The event field is source evidence:
// duplicate keys inside source JSON remain a parser failure, not an envelope
// ambiguity. Base64 is required for arbitrary non-UTF-8 source bytes.
func uniqueLogFields(raw []byte, allowed ...string) (map[string]json.RawMessage, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%w: invalid envelope encoding", errLogInput)
	}
	permit := map[string]bool{}
	for _, key := range allowed {
		permit[key] = true
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("%w: object required", errLogInput)
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		token, err = d.Token()
		key, ok := token.(string)
		if err != nil || !ok || !permit[key] || fields[key] != nil {
			return nil, fmt.Errorf("%w: unknown or duplicate envelope field", errLogInput)
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return nil, fmt.Errorf("%w: malformed envelope", errLogInput)
		}
		fields[key] = value
	}
	if token, err = d.Token(); err != nil || token != json.Delim('}') {
		return nil, fmt.Errorf("%w: malformed envelope", errLogInput)
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: one object required", errLogInput)
	}
	return fields, nil
}

func (m *LogCollectorMetadata) UnmarshalJSON(raw []byte) error {
	if len(raw) > 4096 {
		return fmt.Errorf("%w: collector metadata budget", errLogInput)
	}
	fields, err := uniqueLogFields(raw, "input_id", "input_generation", "observed_timestamp", "incomplete", "incomplete_reason", "collection_mode", "start_offset", "end_offset", "journal_cursor", "journal_boot_id", "sentinel")
	if err != nil {
		return err
	}
	for _, key := range []string{"input_id", "input_generation", "observed_timestamp", "incomplete", "collection_mode", "start_offset", "end_offset"} {
		if fields[key] == nil {
			return fmt.Errorf("%w: required collector metadata missing", errLogInput)
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%w: null collector metadata", errLogInput)
		}
	}
	if fields["sentinel"] != nil {
		var p logcollector.SentinelProvenance
		if logcollector.StrictJSON(fields["sentinel"], &p) != nil || p.Validate() != nil {
			return fmt.Errorf("%w: invalid native provenance", errLogInput)
		}
	}
	type metadata LogCollectorMetadata
	return json.Unmarshal(raw, (*metadata)(m))
}

func logPayloadForms(fields map[string]json.RawMessage) int {
	count := 0
	for _, key := range []string{"raw_message", "raw_base64", "event"} {
		if fields[key] != nil {
			count++
		}
	}
	return count
}

func (input *LogInput) UnmarshalJSON(raw []byte) error {
	fields, err := uniqueLogFields(raw, "event_id", "raw_message", "raw_base64", "event", "collector_metadata")
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(fields["collector_metadata"]), []byte("null")) {
		return fmt.Errorf("%w: null collector metadata", errLogInput)
	}
	type logInput LogInput
	if err = json.Unmarshal(raw, (*logInput)(input)); err != nil {
		return err
	}
	input.payloadForms = logPayloadForms(fields)
	return nil
}

func (batch *logBatch) UnmarshalJSON(raw []byte) error {
	fields, err := uniqueLogFields(raw, "source_id", "events", "event_id", "raw_message", "raw_base64", "event", "collector_metadata")
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(fields["collector_metadata"]), []byte("null")) {
		return fmt.Errorf("%w: null collector metadata", errLogInput)
	}
	type batchInput logBatch
	if err = json.Unmarshal(raw, (*batchInput)(batch)); err != nil {
		return err
	}
	batch.payloadForms = logPayloadForms(fields)
	batch.singleFields = batch.payloadForms > 0 || fields["event_id"] != nil || fields["collector_metadata"] != nil
	return nil
}

func decodeLogBatch(r *http.Request, batch *logBatch) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return fmt.Errorf("invalid log envelope media type")
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil || len(raw) > 1<<20 {
		return fmt.Errorf("invalid or oversized log envelope")
	}
	return json.Unmarshal(raw, batch)
}

func boundedCollectorText(value string, max int) bool {
	return value != "" && len(value) <= max && utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) == -1
}

func resolveLogInput(input LogInput) ([]byte, *LogCollectorMetadata, string, error) {
	forms := input.payloadForms
	if forms == 0 { // Internal source listeners construct LogInput directly.
		if input.RawMessage != "" {
			forms++
		}
		if len(input.Event) > 0 {
			forms++
		}
		if input.RawBase64 != nil {
			forms++
		}
	}
	if forms != 1 {
		return nil, nil, "", fmt.Errorf("%w: supply one raw representation", errLogInput)
	}
	raw := []byte(input.RawMessage)
	if input.RawBase64 != nil {
		encoded := *input.RawBase64
		if len(encoded) > base64.StdEncoding.EncodedLen(65536) || strings.ContainsAny(encoded, "\r\n") {
			return nil, nil, "", fmt.Errorf("%w: base64 budget or encoding", errLogInput)
		}
		var err error
		raw, err = base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			return nil, nil, "", fmt.Errorf("%w: invalid base64", errLogInput)
		}
	} else if len(input.Event) > 0 {
		raw = input.Event
	}
	if len(raw) < 1 || len(raw) > 65536 {
		return nil, nil, "", fmt.Errorf("%w: source byte budget", errLogInput)
	}
	if input.CollectorMetadata == nil {
		return raw, nil, "", nil
	}
	m := *input.CollectorMetadata
	if m.Sentinel != nil && m.Sentinel.Validate() != nil {
		return nil, nil, "", fmt.Errorf("%w: invalid native provenance", errLogInput)
	}
	at, err := time.Parse(time.RFC3339Nano, m.ObservedTimestamp)
	if err != nil || at.Before(time.Unix(0, 0)) || !boundedCollectorText(m.InputID, 128) || !validID.MatchString(m.InputGeneration) || m.StartOffset < 0 || m.EndOffset <= m.StartOffset || m.CollectionMode != "backfill" && m.CollectionMode != "live_recovery" {
		return nil, nil, "", fmt.Errorf("%w: invalid collector provenance", errLogInput)
	}
	if m.Incomplete && m.IncompleteReason != "unterminated_line" && m.IncompleteReason != "multiline_deadline" || !m.Incomplete && m.IncompleteReason != "" {
		return nil, nil, "", fmt.Errorf("%w: invalid incomplete-record status", errLogInput)
	}
	span := m.EndOffset - m.StartOffset
	if m.JournalCursor == "" {
		if m.JournalBootID != "" || span != int64(len(raw)) {
			return nil, nil, "", fmt.Errorf("%w: invalid file byte span", errLogInput)
		}
	} else if !boundedCollectorText(m.JournalCursor, 2048) || !boundedCollectorText(m.JournalBootID, 128) || span != 1 || m.Incomplete {
		return nil, nil, "", fmt.Errorf("%w: invalid journal record span", errLogInput)
	}
	m.ObservedTimestamp = at.UTC().Format(time.RFC3339Nano)
	canonical, err := json.Marshal(m)
	if err != nil || len(canonical) > 4096 {
		return nil, nil, "", fmt.Errorf("%w: collector metadata budget", errLogInput)
	}
	return raw, &m, HashToken(string(canonical)), nil
}

func logCollectorProvenance(event logintel.Event) string {
	hash, _ := event.IngestionMetadata["collector_metadata_sha256"].(string)
	metadata, present := event.IngestionMetadata["collector_metadata"]
	if !present && hash == "" {
		return ""
	} // Legacy originals.
	canonical, ok := metadata.(string)
	if !ok || hash == "" || HashToken(canonical) != hash {
		return "invalid_collector_provenance"
	}
	return hash
}

func enrichCollectorLog(event *logintel.Event, metadata *LogCollectorMetadata, hash string) {
	if metadata == nil {
		return
	}
	at, _ := time.Parse(time.RFC3339Nano, metadata.ObservedTimestamp)
	event.ObservedTimestamp = at
	// Keep canonical JSON as a string: generic metadata maps otherwise decode
	// int64 offsets through float64 when reopening a protected original.
	canonical, _ := json.Marshal(metadata)
	event.IngestionMetadata["collector_metadata"] = string(canonical)
	event.IngestionMetadata["collector_metadata_sha256"] = hash
	event.IngestionMetadata["collection_mode"] = metadata.CollectionMode
	event.IngestionMetadata["collection_incomplete"] = metadata.Incomplete
	if event.IngestionMetadata["timestamp_status"] == "missing" {
		event.Timestamp = at
		event.IngestionMetadata["timestamp_status"] = "collector_observed_substitute"
		if event.ReceivedTimestamp.Sub(at) > 2*time.Minute {
			event.IngestionMetadata["late_arrival"] = true
		}
	}
}

// Operational evaluation excludes backfill/incomplete input. Historical rule
// testing uses the complete searchable event set and creates no live incident.
func liveCollectorLogs(events []logintel.Event) []logintel.Event {
	eligible := make([]logintel.Event, 0, len(events))
	for _, event := range events {
		if event.SourceType == "suricata" || event.SourceType == "zeek" {
			continue
		}
		if event.IngestionMetadata["collection_mode"] == "backfill" || event.IngestionMetadata["collection_incomplete"] == true {
			continue
		}
		eligible = append(eligible, event)
	}
	return eligible
}
