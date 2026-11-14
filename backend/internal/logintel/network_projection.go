package logintel

import (
	"encoding/hex"
	"time"
)

// ProjectNetworkMetadata supplies searchable fields for canonical envelopes
// already admitted by a reviewed dedicated network source. It preserves receipt
// and ingestion clocks and exact originals. Older pending originals can receive
// the same projection without rewriting their protected journal records.
// Calling after redaction must not recreate a redacted field from raw bytes.
func ProjectNetworkMetadata(e *Event) {
	if e.SourceType != "zeek" && e.SourceType != "suricata" {
		return
	}
	f := e.StructuredFields
	if logField(f, "schema_version") != "1" {
		return
	}
	for _, key := range []string{"profile_hash", "native_sha256"} {
		value := logField(f, key)
		if len(value) != 64 {
			return
		}
		if _, err := hex.DecodeString(value); err != nil {
			return
		}
	}
	kind := logField(f, "kind")
	switch kind {
	case "conn", "dns", "tls", "alert", "stats":
	default:
		return
	}
	at, err := time.Parse(time.RFC3339Nano, logField(f, "observed_at"))
	if err != nil || at.IsZero() {
		return
	}
	e.Timestamp = at.UTC()
	e.ParserName, e.ParserVersion, e.ParseStatus = "network_metadata", "1", "parsed"
	e.Application, e.EventCategory, e.EventAction = e.SourceType, "network", kind
	e.Message = e.SourceType + " " + kind + " metadata"
	if e.IngestionMetadata["redacted"] != true {
		e.SourceIP, e.DestinationIP = logField(f, "src"), logField(f, "dst")
	}
	if e.IngestionMetadata == nil {
		e.IngestionMetadata = map[string]any{}
	}
	e.IngestionMetadata["timestamp_status"] = "parsed"
	e.IngestionMetadata["timestamp_source"] = "network.observed_at"
	if at.Before(e.ReceivedTimestamp.Add(-2 * time.Minute)) {
		e.IngestionMetadata["late_arrival"] = true
	}
}
