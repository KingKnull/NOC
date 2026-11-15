package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

func TestLogParserUpgradePreservesCommittedReplayAndParsesNewOccurrences(t *testing.T) {
	formats := []struct {
		name, raw, parser, legacyParser, legacyHost, legacyStatus string
		timestamp                                                 time.Time
	}{
		{"clickhouse", "2026.11.14 08:00:00.123456 [ 123 ] {fixture-query} <Error> ExampleBackgroundWorker: operation result preserved\r\n", "clickhouse-text", "plain", "", "unparsed", time.Date(2026, 11, 14, 8, 0, 0, 123456000, time.UTC)},
		{"go_default_slog", "2026/11/14 08:00:00 ERROR operation result preserved\r\n", "go-default-slog", "plain", "", "unparsed", time.Date(2026, 11, 14, 8, 0, 0, 0, time.UTC)},
		{"vmware_usb", "2026-11-14T08:00:00.123456Z -ERROR vmware-usbarbitrator 234 [fixture context] operation result preserved\r\n", "vmware-usbarbitrator", "rsyslog-rfc3339", "-ERROR", "parsed", time.Date(2026, 11, 14, 8, 0, 0, 123456000, time.UTC)},
	}
	for _, format := range formats {
		for _, state := range []string{"accepted", "indexed"} {
			t.Run(format.name+"/"+state, func(t *testing.T) {
				ctx := context.Background()
				f, backend := newLogsFixture(t)
				now := time.Now().UTC()
				f.store.Clock = func() time.Time { return now }
				source, token := enabledLogSource(t, f)
				sourceID := Str(source, "id")
				encoded := base64.StdEncoding.EncodeToString([]byte(format.raw))
				metadata := &LogCollectorMetadata{InputID: "parser-upgrade-file", InputGeneration: "10000000-0000-4000-8000-000000000001", ObservedTimestamp: Stamp(now.Add(-time.Hour)), CollectionMode: "backfill", StartOffset: 1<<53 + 1, EndOffset: 1<<53 + 1 + int64(len(format.raw))}
				input := LogInput{EventID: "retained-occurrence", RawBase64: &encoded, CollectorMetadata: metadata}
				raw, canonicalMetadata, provenance, err := resolveLogInput(input)
				if err != nil {
					t.Fatal(err)
				}
				id := logEventID(CoreWorkspace, sourceID, input.EventID)
				// This is an explicit historical normalized fixture, not a call to
				// today's parser with an expectation rewritten from its result.
				// VMware's prior generic ISO parser treated -ERROR as a hostname.
				legacy := logintel.Event{SchemaVersion: 1, EventID: id, WorkspaceID: CoreWorkspace, Site: Str(source, "site"), SourceID: sourceID, SourceName: Str(source, "name"), SourceType: Str(source, "source_type"), AssetID: Str(source, "asset_id"), Timestamp: now.Add(-time.Hour), ObservedTimestamp: now.Add(-time.Hour), ReceivedTimestamp: now.Add(-30 * time.Minute), Hostname: format.legacyHost, Severity: "unknown", SeverityCode: -1, Facility: -1, Priority: -1, Message: format.raw, RawMessage: format.raw, RawBase64: encoded, RawSHA256: HashToken(string(raw)), ParserName: format.legacyParser, ParserVersion: "1", ParseStatus: format.legacyStatus, StructuredFields: map[string]any{}, IngestionMetadata: map[string]any{"timestamp_status": "missing", "source_identity": "configured", "transport_peer_trusted": false}}
				if format.name == "vmware_usb" {
					legacy.Timestamp = format.timestamp
					legacy.IngestionMetadata["timestamp_status"] = "parsed"
					legacy.Message = strings.SplitN(strings.TrimSpace(format.raw), " ", 3)[2]
				}
				enrichCollectorLog(&legacy, canonicalMetadata, provenance)
				if _, duplicate, err := f.s.Logs.Journal.Put(ctx, legacy); err != nil || duplicate {
					t.Fatal("historical fixture publication failed", duplicate, err)
				}
				if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
					if err := tx.reserveLogAdmission(ctx, sourceID, len(raw)); err != nil {
						return err
					}
					receipt := NewObject(legacy.ReceivedTimestamp, Object{"site": legacy.Site, "source_id": sourceID, "producer_event_id_sha256": HashToken(input.EventID), "payload_sha256": legacy.RawSHA256, "collector_metadata_sha256": provenance, "raw_sha256": legacy.RawSHA256, "source_version": Num(source, "version"), "state": "accepted", "parse_status": legacy.ParseStatus, "due_at": Stamp(legacy.ReceivedTimestamp), "attempts": 0})
					receipt["id"] = id
					if err := tx.logPut(ctx, "receipt", receipt, 0); err != nil {
						return err
					}
					current, err := tx.logGet(ctx, "source", sourceID)
					if err != nil {
						return err
					}
					current["received_events"], current["last_received_at"] = 1, Stamp(legacy.ReceivedTimestamp)
					return tx.logRuntimePut(ctx, "source", current, Num(current, "version"))
				}); err != nil {
					t.Fatal(err)
				}
				if state == "indexed" {
					if err := f.s.logCycle(ctx, CoreWorkspace); err != nil {
						t.Fatal(err)
					}
				}
				originalBefore, err := f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if err != nil || logCollectorProvenance(originalBefore) != provenance {
					t.Fatal("historical provenance missing", err)
				}
				receiptBefore := logReliabilityRecord(t, f, "receipt", id)
				sourceBefore := logReliabilityRecord(t, f, "source", sourceID)
				usageBefore, err := f.s.Logs.Journal.Usage(ctx)
				if err != nil || Str(receiptBefore, "state") != state {
					t.Fatal("historical receipt state missing", receiptBefore, err)
				}
				indexBefore, indexErr := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if state == "accepted" && !errors.Is(indexErr, logintel.ErrEventNotFound) || state == "indexed" && indexErr != nil {
					t.Fatal("fixture index state differs", indexErr)
				}
				response := logIngestTest(f, token, Object{"source_id": sourceID, "events": []LogInput{input}})
				if response.Code != http.StatusAccepted {
					t.Fatal(response.Code, response.Body.String())
				}
				items := decodeObject(t, response)["items"].([]any)
				item := items[0].(map[string]any)
				if item["duplicate"] != true || Str(item, "receipt_id") != id || Str(item, "state") != state {
					t.Fatal("replay changed committed receipt", item)
				}
				originalAfter, err := f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if err != nil || !bytes.Equal(Marshal(originalBefore), Marshal(originalAfter)) || logCollectorProvenance(originalAfter) != provenance {
					t.Fatal("parser upgrade rewrote retained normalization/original/provenance", err)
				}
				usageAfter, err := f.s.Logs.Journal.Usage(ctx)
				if err != nil || !bytes.Equal(Marshal(usageBefore), Marshal(usageAfter)) || !bytes.Equal(Marshal(receiptBefore), Marshal(logReliabilityRecord(t, f, "receipt", id))) || !bytes.Equal(Marshal(sourceBefore), Marshal(logReliabilityRecord(t, f, "source", sourceID))) {
					t.Fatal("replay changed receipt, source freshness/count or original accounting", err)
				}
				indexAfter, afterIndexErr := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if state == "indexed" && (afterIndexErr != nil || !bytes.Equal(Marshal(indexBefore), Marshal(indexAfter))) || state == "accepted" && !errors.Is(afterIndexErr, logintel.ErrEventNotFound) {
					t.Fatal("replay reparsed or prematurely indexed retained event", afterIndexErr)
				}

				newMetadata := *metadata
				newMetadata.StartOffset += int64(len(raw))
				newMetadata.EndOffset += int64(len(raw))
				fresh := LogInput{EventID: "new-occurrence", RawBase64: &encoded, CollectorMetadata: &newMetadata}
				_, _, freshProvenance, err := resolveLogInput(fresh)
				if err != nil || freshProvenance == provenance {
					t.Fatal("new occurrence fixture lacks distinct exact provenance", err)
				}
				response = logIngestTest(f, token, Object{"source_id": sourceID, "events": []LogInput{fresh}})
				if response.Code != http.StatusAccepted {
					t.Fatal(response.Code, response.Body.String())
				}
				freshID := logEventID(CoreWorkspace, sourceID, fresh.EventID)
				parsed, err := f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, freshID)
				if err != nil || parsed.ParserName != format.parser || parsed.ParseStatus != "parsed" || parsed.Severity != "error" || parsed.SeverityCode != 3 || parsed.Hostname != "" || !parsed.Timestamp.Equal(format.timestamp) || parsed.RawBase64 != encoded || parsed.RawSHA256 != legacy.RawSHA256 || parsed.EventID == id || logCollectorProvenance(parsed) != freshProvenance {
					t.Fatal("new occurrence did not use current parser with distinct provenance", parsed, err)
				}
				if Num(logReliabilityRecord(t, f, "source", sourceID), "received_events") != 2 {
					t.Fatal("new physical occurrence was merged with retained record")
				}
				if err := f.s.logCycle(ctx, CoreWorkspace); err != nil {
					t.Fatal(err)
				}
				retainedIndex, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if err != nil || retainedIndex.ParserName != originalBefore.ParserName || retainedIndex.Hostname != originalBefore.Hostname || retainedIndex.Severity != "unknown" || !retainedIndex.Timestamp.Equal(originalBefore.Timestamp) {
					t.Fatal("indexing reinterpreted retained normalization", retainedIndex, err)
				}
				freshIndex, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, freshID)
				if err != nil || freshIndex.ParserName != format.parser || freshIndex.Severity != "error" || freshIndex.Hostname != "" {
					t.Fatal("new normalized occurrence was not indexed", freshIndex, err)
				}
				originalFinal, err := f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
				if err != nil || !bytes.Equal(Marshal(originalBefore), Marshal(originalFinal)) || logCollectorProvenance(originalFinal) != provenance {
					t.Fatal("new occurrence/indexing rewrote historical original", err)
				}
			})
		}
	}
}
