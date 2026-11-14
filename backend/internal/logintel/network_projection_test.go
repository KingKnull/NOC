package logintel

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNetworkNormalizationUsesCaptureClockAndExactMetadata(t *testing.T) {
	received := time.Date(2026, 11, 14, 20, 0, 0, 0, time.UTC)
	observed := received.Add(-4 * time.Hour)
	fields := map[string]any{"schema_version": 1, "profile_hash": strings.Repeat("a", 64), "native_sha256": strings.Repeat("b", 64), "observed_at": observed.Format(time.RFC3339Nano), "kind": "conn", "src": "192.0.2.1", "dst": "192.0.2.2", "fields": map[string]string{"orig_bytes": "9007199254740993"}}
	raw, _ := json.Marshal(fields)
	for _, engine := range []string{"zeek", "suricata"} {
		e, err := Normalize(raw, NormalizeOptions{EventID: "record", WorkspaceID: "workspace", SourceID: "source", SourceType: engine, ReceivedAt: received})
		if err != nil || !e.Timestamp.Equal(observed) || !e.ObservedTimestamp.Equal(received) || !e.ReceivedTimestamp.Equal(received) {
			t.Fatal("capture and receipt clocks conflated", err, e)
		}
		if e.IngestionMetadata["timestamp_source"] != "network.observed_at" || e.IngestionMetadata["late_arrival"] != true || e.SourceIP != "192.0.2.1" || e.EventCategory != "network" {
			t.Fatal("network projection unavailable", e)
		}
		if e.RawBase64 != base64.StdEncoding.EncodeToString(raw) || e.StructuredFields["fields"].(map[string]any)["orig_bytes"] != "9007199254740993" {
			t.Fatal("canonical bytes or exact counters changed")
		}
		// The old parser retained the same searchable structure but used arrival
		// time. Upgrading a pending projection leaves protected raw bytes intact.
		e.Timestamp, e.ParserName = received, "json"
		ProjectNetworkMetadata(&e)
		if !e.Timestamp.Equal(observed) || e.RawBase64 != base64.StdEncoding.EncodeToString(raw) {
			t.Fatal("legacy pending projection could not recover capture clock")
		}
	}
	e, err := Normalize(raw, NormalizeOptions{EventID: "record", WorkspaceID: "workspace", SourceID: "source", SourceType: "json", ReceivedAt: received})
	if err != nil || !e.Timestamp.Equal(received) {
		t.Fatal("other source types changed")
	}
}

func TestNetworkProjectionPreservesRedactionAndInvalidClock(t *testing.T) {
	received := time.Now().UTC()
	raw := []byte(`{"schema_version":1,"profile_hash":"` + strings.Repeat("a", 64) + `","native_sha256":"` + strings.Repeat("b", 64) + `","observed_at":"2026-11-14T16:00:00Z","kind":"conn","src":"192.0.2.1","dst":"192.0.2.2"}`)
	e, err := Normalize(raw, NormalizeOptions{EventID: "record", WorkspaceID: "workspace", SourceID: "source", SourceType: "zeek", ReceivedAt: received, Redactions: []RedactionRule{{Name: "address", Pattern: `192\.0\.2\.1`, Replacement: "[redacted]", Fields: []string{"source_ip"}}}})
	if err != nil || e.SourceIP != "[redacted]" {
		t.Fatal("source redaction not applied", err)
	}
	e.ParserName = "json"
	ProjectNetworkMetadata(&e)
	if e.SourceIP != "[redacted]" {
		t.Fatal("pending projection recreated redacted field")
	}
	e.Timestamp = received
	e.StructuredFields["observed_at"] = "invalid"
	ProjectNetworkMetadata(&e)
	if !e.Timestamp.Equal(received) {
		t.Fatal("invalid source clock became evidence")
	}
}
