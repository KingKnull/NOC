package logintel

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"
)

func TestNormalizeGoDefaultSlogExplicitLevelAndLocalClock(t *testing.T) {
	options := logParseOptions()
	options.ReceivedAt = time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)
	options.Location = time.FixedZone("source-local", 2*60*60)
	for _, tc := range []struct {
		line, severity, message string
		code                    int
		nanos                   int
	}{
		{"2026/11/15 20:59:58 DEBUG reading state", "debug", "reading state", 7, 0},
		{"2026/11/15 20:59:58 INFO application starting address=127.0.0.1:8728", "info", "application starting address=127.0.0.1:8728", 6, 0},
		{"2026/11/15 20:59:58.123456 WARN retry deferred", "warning", "retry deferred", 4, 123456000},
		{"2026/11/15 20:59:58 ERROR request failed error=unavailable", "error", "request failed error=unavailable", 3, 0},
	} {
		t.Run(tc.severity, func(t *testing.T) {
			raw := []byte(tc.line + "\n")
			e, err := Normalize(raw, options)
			if err != nil {
				t.Fatal(err)
			}
			if e.Severity != tc.severity || e.SeverityCode != tc.code || e.Hostname != "" || e.Application != "" || e.Message != tc.message || e.ParserName != "go-default-slog" || e.ParseStatus != "parsed" {
				t.Fatalf("explicit application level was lost or fabricated identity added: severity=%s code=%d host=%q app=%q message=%q parser=%s status=%s", e.Severity, e.SeverityCode, e.Hostname, e.Application, e.Message, e.ParserName, e.ParseStatus)
			}
			want := time.Date(2026, 11, 15, 18, 59, 58, tc.nanos, time.UTC)
			if e.Timestamp != want || e.IngestionMetadata["timestamp_status"] != "parsed" || e.IngestionMetadata["timezone_inferred"] != options.Location.String() {
				t.Fatal("source-local clock lost", e.Timestamp, e.IngestionMetadata)
			}
			if e.SourceID != options.SourceID || e.WorkspaceID != options.WorkspaceID || e.SourceName != options.SourceName || e.Facility != -1 || e.Priority != -1 {
				t.Fatal("application header changed scope or invented syslog facility")
			}
			original, decodeErr := base64.StdEncoding.DecodeString(e.RawBase64)
			if decodeErr != nil || !bytes.Equal(original, raw) {
				t.Fatal("application original changed")
			}
		})
	}
}

func TestNormalizeApplicationTextDoesNotGuessSeverityOrHost(t *testing.T) {
	for _, text := range []string{
		"request failed error=unavailable",
		"reported ERROR in yesterday's report",
		"2026/11/15 20:59:58 request failed",
		"2026/11/15 20:59:58 INFO+2 additional source level",
		"2026/11/15 20:59:58 INFORMATION unsupported level",
		"2026/11/15 20:59:58 info lower-case ambiguous prefix",
		"2026/11/15 20:59:58 INFO",
	} {
		e, err := Normalize([]byte(text), logParseOptions())
		if err != nil || e.Severity != "unknown" || e.SeverityCode != -1 || e.Hostname != "" {
			t.Fatal("unreported severity or hostname was guessed", text, err, e.Severity, e.Hostname)
		}
	}
}

func TestNormalizeClickHouseTextUsesExplicitLevelThreadAndHistoricalClock(t *testing.T) {
	options := logParseOptions()
	options.Location = time.FixedZone("source-local", 2*60*60)
	options.ReceivedAt = time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		level, severity string
		code            int
	}{
		{"Trace", "debug", 7}, {"Debug", "debug", 7}, {"Information", "info", 6}, {"Notice", "notice", 5},
		{"Warning", "warning", 4}, {"Error", "error", 3}, {"Critical", "critical", 2}, {"Fatal", "critical", 2},
	} {
		t.Run(tc.level, func(t *testing.T) {
			raw := []byte("2026.11.02 03:04:05.123456 [ 123456789 ] {review-query-context} <" + tc.level + "> ExampleBackgroundWorker (fixture-store): Completed pass\n")
			e, err := Normalize(raw, options)
			if err != nil {
				t.Fatal(err)
			}
			if e.Severity != tc.severity || e.SeverityCode != tc.code || e.Hostname != "" || e.ProcessID != "" || e.ProcessName != "" || e.Application != "ExampleBackgroundWorker (fixture-store)" || e.Message != "Completed pass" || e.ParserName != "clickhouse-text" || e.ParseStatus != "parsed" {
				t.Fatalf("explicit ClickHouse record was not normalized faithfully: severity=%s code=%d host=%q pid=%q process=%q app=%q message=%q parser=%s status=%s", e.Severity, e.SeverityCode, e.Hostname, e.ProcessID, e.ProcessName, e.Application, e.Message, e.ParserName, e.ParseStatus)
			}
			if e.Timestamp != time.Date(2026, 11, 2, 1, 4, 5, 123456000, time.UTC) || e.IngestionMetadata["timestamp_status"] != "parsed" || e.IngestionMetadata["late_arrival"] != true || e.IngestionMetadata["timezone_inferred"] != options.Location.String() {
				t.Fatal("historical source-local timestamp was replaced by receipt time", e.Timestamp, e.IngestionMetadata)
			}
			if e.StructuredFields["thread_id"] != "123456789" || e.StructuredFields["query_id"] != "review-query-context" || e.StructuredFields["log.level"] != tc.level {
				t.Fatal("source-declared thread/context/level were lost", e.StructuredFields)
			}
			if e.SourceID != options.SourceID || e.WorkspaceID != options.WorkspaceID || e.SourceName != options.SourceName || e.Facility != -1 || e.Priority != -1 {
				t.Fatal("application header changed authenticated scope or invented syslog facility")
			}
			original, decodeErr := base64.StdEncoding.DecodeString(e.RawBase64)
			if decodeErr != nil || !bytes.Equal(original, raw) {
				t.Fatal("ClickHouse original changed")
			}
		})
	}
}

func TestNormalizeClickHouseTextRequiresCompleteHeaderAndPreservesUnknown(t *testing.T) {
	for _, text := range []string{
		"2026.11.02 03:04:05.123456 [ 123 ] {} <Verbose> Example: message",
		"2026.11.02 03:04:05.123456 [ 123 ] {} <Debug> no component separator",
		"2026.11.02 03:04:05.123456 [ not-a-thread-id ] {} <Information> Example: message",
		"2026.11.02 03:04:05.123456 <Debug> message without context header",
		"prefix 2026.11.02 03:04:05.123456 [ 123 ] {} <Error> Example: message",
	} {
		e, err := Normalize([]byte(text), logParseOptions())
		if err != nil || e.Severity != "unknown" || e.SeverityCode != -1 || e.Hostname != "" || e.ProcessID != "" {
			t.Fatal("partial record guessed severity or host/process", err, e.Severity, e.Hostname, e.ProcessID)
		}
	}
}

func TestNormalizeApplicationFormatsRetainInvalidClockAndApplyRedaction(t *testing.T) {
	options := logParseOptions()
	options.Redactions = []RedactionRule{{Name: "fixture-secret", Pattern: "fixture-secret", Replacement: "[REDACTED]"}}
	for _, tc := range []struct{ raw, parser string }{
		{"2026/13/15 20:59:58 ERROR operation failed token=fixture-secret", "go-default-slog"},
		{"2026.13.02 03:04:05.123456 [ 123 ] {fixture-secret} <Error> Example: operation failed token=fixture-secret", "clickhouse-text"},
		{"2026-13-02T03:04:05Z -ERROR vmware-usbarbitrator 234 [fixture token=fixture-secret] operation failed token=fixture-secret", "vmware-usbarbitrator"},
	} {
		t.Run(tc.parser, func(t *testing.T) {
			e, err := Normalize([]byte(tc.raw), options)
			if err != nil || e.ParserName != tc.parser || e.ParseStatus != "failed" || e.Severity != "error" || e.Timestamp != options.ReceivedAt || e.IngestionMetadata["timestamp_status"] != "invalid" || e.IngestionMetadata["original_timestamp"] == nil {
				t.Fatal("invalid source clock became a valid event clock", err, e.ParserName, e.ParseStatus, e.Severity, e.Timestamp, e.IngestionMetadata)
			}
			if bytes.Contains([]byte(e.Message), []byte("fixture-secret")) || e.StructuredFields["query_id"] == "fixture-secret" {
				t.Fatal("application message/query context bypassed configured redaction")
			}
			original, decodeErr := base64.StdEncoding.DecodeString(e.RawBase64)
			if decodeErr != nil || string(original) != tc.raw {
				t.Fatal("invalid-clock original or secret bytes were destroyed")
			}
		})
	}
}

func TestNormalizeClickHouseLoggerContextCannotBypassRedaction(t *testing.T) {
	options := logParseOptions()
	options.Redactions = []RedactionRule{{Name: "fixture-secret", Pattern: "fixture-secret", Replacement: "[REDACTED]"}}
	raw := []byte("2026.01.01 00:00:00.000001 [ 123 ] {} <Information> Example (fixture-secret): Source started")
	e, err := Normalize(raw, options)
	if err != nil || e.Application != "Example ([REDACTED])" || e.StructuredFields["logger.name"] != "Example ([REDACTED])" || e.StructuredFields["query_id"] != nil || e.ProcessID != "" {
		t.Fatal("logger context leaked or empty query context became an identity", err, e.Application, e.StructuredFields, e.ProcessID)
	}
	original, _ := base64.StdEncoding.DecodeString(e.RawBase64)
	if !bytes.Equal(original, raw) {
		t.Fatal("redaction changed protected original bytes")
	}
}

func TestNormalizeVMwareUSBArbitratorExplicitLevelDoesNotBecomeHostname(t *testing.T) {
	options := logParseOptions()
	for _, tc := range []struct {
		level, severity string
		code            int
	}{
		{"INFO", "info", 6}, {"WARNING", "warning", 4}, {"NOTICE", "notice", 5}, {"ERROR", "error", 3},
	} {
		t.Run(tc.level, func(t *testing.T) {
			raw := []byte("2025-12-31T23:59:58.123456+02:00 -" + tc.level + " vmware-usbarbitrator 234 [fixture reason=\"device state\"] device: Waiting for device\n")
			e, err := Normalize(raw, options)
			if err != nil || e.Severity != tc.severity || e.SeverityCode != tc.code || e.Hostname != "" || e.Application != "vmware-usbarbitrator" || e.ProcessName != "vmware-usbarbitrator" || e.ProcessID != "234" || e.Message != "device: Waiting for device" || e.ParserName != "vmware-usbarbitrator" || e.ParseStatus != "parsed" {
				t.Fatalf("source level became hostname or program/pid were lost: err=%v severity=%s host=%q app=%q process=%q pid=%q message=%q parser=%s status=%s", err, e.Severity, e.Hostname, e.Application, e.ProcessName, e.ProcessID, e.Message, e.ParserName, e.ParseStatus)
			}
			if e.Timestamp != time.Date(2025, 12, 31, 21, 59, 58, 123456000, time.UTC) || e.IngestionMetadata["timestamp_status"] != "parsed" || e.StructuredFields["log.level"] != tc.level || e.StructuredFields["application_header"] != "fixture reason=\"device state\"" {
				t.Fatal("explicit source clock or opaque application header lost", e.Timestamp, e.IngestionMetadata, e.StructuredFields)
			}
			original, decodeErr := base64.StdEncoding.DecodeString(e.RawBase64)
			if decodeErr != nil || !bytes.Equal(original, raw) || e.SourceID != options.SourceID || e.WorkspaceID != options.WorkspaceID || e.Facility != -1 || e.Priority != -1 {
				t.Fatal("original/scope changed or syslog facility fabricated")
			}
		})
	}
}

func TestNormalizeISOOrdinaryHostnameIsNotApplicationSeverity(t *testing.T) {
	for _, raw := range []string{
		"2025-12-31T23:59:58Z actual-host service[234]: INFO in the message only",
		"2025-12-31T23:59:58Z -INFO service[234]: a literal host-like field",
		"2025-12-31T23:59:58Z -INFO unqualified-program 234 [fixture] no recognized application format",
	} {
		e, err := Normalize([]byte(raw), logParseOptions())
		if err != nil || e.Severity != "unknown" || e.SeverityCode != -1 || e.ParserName != "rsyslog-rfc3339" {
			t.Fatal("generic host or message was incorrectly treated as application level", err, e.Severity, e.ParserName)
		}
	}
}
