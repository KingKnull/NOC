package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
)

func collectorMetadata(raw []byte) *LogCollectorMetadata {
	return &LogCollectorMetadata{InputID: "auth-file", InputGeneration: "10000000-0000-4000-8000-000000000001", ObservedTimestamp: time.Now().UTC().Format(time.RFC3339Nano), CollectionMode: "live_recovery", EndOffset: int64(len(raw))}
}

func newCollectorContractSender(t *testing.T, source, token string, handler http.Handler) *logcollector.Sender {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	directory := t.TempDir()
	ca, credential := filepath.Join(directory, "ca.pem"), filepath.Join(directory, "source.token")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credential, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse(server.URL)
	sender, err := logcollector.NewSender(logcollector.Destination{Origin: server.URL, AllowedHosts: []string{origin.Hostname()}, CredentialFile: credential, CAFile: ca}, source)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func TestLogCollectorTLSOutboxReplayAfterAmbiguousReceipt(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	sourceID := Str(source, "id")
	var ambiguous atomic.Bool
	ambiguous.Store(true)
	sender := newCollectorContractSender(t, sourceID, token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result := httptest.NewRecorder()
		f.s.ServeHTTP(result, r)
		if result.Code != 202 {
			t.Errorf("sender contract rejected: %d %s", result.Code, result.Body.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(result.Code)
		if ambiguous.CompareAndSwap(true, false) {
			fmt.Fprint(w, `{"items":[`) // Acceptance committed; response is incomplete.
			return
		}
		w.Write(result.Body.Bytes())
	}))
	opts := logcollector.Options{Directory: filepath.Join(t.TempDir(), "outbox"), SourceID: sourceID, MaxBytes: 8 << 20, MaxEvents: 100}
	store, err := logcollector.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	path := filepath.Join(t.TempDir(), "auth.log")
	line := append([]byte("Failed password for root "), 0xff, '\r', '\n')
	if err = os.WriteFile(path, append(append([]byte{}, line...), line...), 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := logcollector.NewFileReader(store, logcollector.FileInput{ID: "auth-file", Path: path, MaxLines: 10, AssemblyTimeoutSeconds: 5, Mode: "live_recovery"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	if n, err := reader.Poll(context.Background(), time.Now(), 8); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	before, err := store.Pending(8)
	if err != nil || len(before) != 2 || before[0].EventID == before[1].EventID {
		t.Fatal(before, err)
	}
	if n, err := sender.Deliver(context.Background(), store); err == nil || n != 0 || store.Stats().QueuedEvents != 2 {
		t.Fatal("ambiguous response erased pending originals", n, err)
	}
	for _, event := range before {
		id := logEventID(CoreWorkspace, sourceID, event.EventID)
		original, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil || !bytes.Equal(raw, line) || logCollectorProvenance(original) == "" || original.WorkspaceID != CoreWorkspace || original.AssetID != f.asset {
			t.Fatal("original bytes/provenance/scope changed", original, err)
		}
		if receipt := logReliabilityRecord(t, f, "receipt", id); Str(receipt, "state") != "accepted" {
			t.Fatal(receipt)
		}
	}
	reader.Close()
	store.Close()
	reopened, err := logcollector.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reopened.Close() })
	if n, err := sender.Deliver(context.Background(), reopened); err != nil || n != 2 || reopened.Stats().QueuedEvents != 0 {
		t.Fatal("restart retry failed", n, err)
	}
	if got := logReliabilityRecord(t, f, "source", sourceID); Num(got, "received_events") != 2 {
		t.Fatal("identical occurrences merged or retries recounted", got)
	}
	if len(backend.events) != 0 {
		t.Fatal("receipt incorrectly implies indexed visibility")
	}
	if err = f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if len(backend.events) != 2 {
		t.Fatal("accepted occurrences did not index", len(backend.events))
	}
	for _, event := range backend.events {
		if _, exists := event.IngestionMetadata["collector_metadata"]; exists {
			t.Fatal("full protected provenance reached indexing backend")
		}
	}
}

func TestLogCollectorMetadataExactOffsetsAndConflict(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	raw := []byte("opaque\n")
	encoded := base64.StdEncoding.EncodeToString(raw)
	metadata := collectorMetadata(raw)
	metadata.StartOffset = 1<<53 + 1
	metadata.EndOffset = metadata.StartOffset + int64(len(raw))
	input := LogInput{EventID: "exact-offset", RawBase64: &encoded, CollectorMetadata: metadata}
	body := Object{"source_id": Str(source, "id"), "events": []LogInput{input}}
	w := logIngestTest(f, token, body)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	id := logEventID(CoreWorkspace, Str(source, "id"), input.EventID)
	original, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
	if err != nil {
		t.Fatal(err)
	}
	var retained LogCollectorMetadata
	canonical, _ := original.IngestionMetadata["collector_metadata"].(string)
	if json.Unmarshal([]byte(canonical), &retained) != nil || retained.StartOffset != metadata.StartOffset || retained.EndOffset != metadata.EndOffset {
		t.Fatal("int64 provenance rounded during journal read", canonical)
	}
	metadata.ObservedTimestamp = strings.Replace(metadata.ObservedTimestamp, "Z", "+00:00", 1)
	if w = logIngestTest(f, token, body); w.Code != 202 || !bytes.Contains(w.Body.Bytes(), []byte(`"duplicate":true`)) {
		t.Fatal("equivalent UTC representation conflicted", w.Code, w.Body.String())
	}
	metadata.StartOffset++
	metadata.EndOffset++
	if w = logIngestTest(f, token, body); w.Code != 207 || !bytes.Contains(w.Body.Bytes(), []byte(`"code":"identity_conflict"`)) || !bytes.Contains(w.Body.Bytes(), []byte(`"retryable":false`)) {
		t.Fatal("conflicting provenance accepted", w.Code, w.Body.String())
	}
	input.CollectorMetadata = nil
	if w = logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []LogInput{input}}); w.Code != 207 || !bytes.Contains(w.Body.Bytes(), []byte("identity_conflict")) {
		t.Fatal("metadata stripped on retry", w.Code, w.Body.String())
	}
}

func TestLogCollectorMixedItemsRetainRejectedOriginal(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	sender := newCollectorContractSender(t, Str(source, "id"), token, f.s)
	raw := []byte("good\n")
	metadata := collectorMetadata(raw)
	good := logcollector.Event{EventID: ID(), SourceID: Str(source, "id"), RawBase64: base64.StdEncoding.EncodeToString(raw), InputID: metadata.InputID, Generation: metadata.InputGeneration, ObservedAt: metadata.ObservedTimestamp, EndOffset: metadata.EndOffset, Mode: metadata.CollectionMode}
	bad := good
	bad.EventID, bad.RawBase64 = ID(), "%%%"
	accepted, err := sender.Send(context.Background(), []logcollector.Event{good, bad})
	if err != nil || len(accepted) != 1 || accepted[0] != good.EventID {
		t.Fatal("mixed batch acknowledgment lost item identity", accepted, err)
	}
	if receipt := logReliabilityRecord(t, f, "source", Str(source, "id")); Num(receipt, "received_events") != 1 {
		t.Fatal(receipt)
	}
}

func TestLogCollectorEnvelopeAndMetadataAdmission(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	raw := []byte("one\n")
	encoded := base64.StdEncoding.EncodeToString(raw)
	for _, fault := range []string{"invalid_base64", "unpadded", "padding_bits", "newlines", "oversized", "mixed", "span", "generation", "future", "reason", "journal_span", "journal_boot"} {
		t.Run(fault, func(t *testing.T) {
			m := collectorMetadata(raw)
			input := LogInput{EventID: fault, RawBase64: &encoded, CollectorMetadata: m}
			bad := ""
			switch fault {
			case "invalid_base64":
				bad = "%%%"
			case "unpadded":
				bad = "YQ"
			case "padding_bits":
				bad = "YR=="
			case "newlines":
				bad = "YQ==\n"
			case "oversized":
				bad = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{'x'}, 65537))
			case "mixed":
				input.RawMessage = "also supplied"
			case "span":
				m.EndOffset++
			case "generation":
				m.InputGeneration = "invalid"
			case "future":
				m.ObservedTimestamp = time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
			case "reason":
				m.Incomplete = true
				m.IncompleteReason = "unregistered_reason"
			case "journal_span":
				m.JournalCursor = "cursor"
				m.JournalBootID = "boot"
			case "journal_boot":
				m.JournalCursor = "cursor"
				m.EndOffset = 1
			}
			if bad != "" {
				input.RawBase64 = &bad
			}
			w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []LogInput{input}})
			if w.Code != 207 || Num(decodeObject(t, w), "accepted") != 0 {
				t.Fatal("invalid item accepted", w.Code, w.Body.String())
			}
		})
	}
	for _, item := range []string{
		`"event_id":"x","event_id":"y","raw_message":"one"`,
		`"event_id":"x","EVENT_ID":"y","raw_message":"one"`,
		`"event_id":"x","raw_message":"one","tenant_id":"forged"`,
		`"event_id":"x","raw_base64":"b25l","collector_metadata":null`,
	} {
		r := httptest.NewRequest("POST", "/api/v1/logs/ingest/batch", strings.NewReader(`{"source_id":"`+Str(source, "id")+`","events":[{`+item+`}]}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatal("ambiguous/spoofed envelope admitted", w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/api/v1/logs/ingest/batch", strings.NewReader("compressed data is not decoded"))
	r.Header.Set("Content-Encoding", "gzip")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatal("unsupported compressed envelope admitted", w.Code)
	}
}

func TestLogCollectorSourceJSONAndHistoricalMode(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	duplicate := json.RawMessage(`{"message":"one","message":"two"}`)
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []LogInput{{EventID: "source-json", Event: duplicate}}})
	if w.Code != 202 || !bytes.Contains(w.Body.Bytes(), []byte(`"parse_status":"failed"`)) {
		t.Fatal("malformed source JSON not preserved independently", w.Code, w.Body.String())
	}
	raw := []byte("historical failure\n")
	encoded := base64.StdEncoding.EncodeToString(raw)
	m := collectorMetadata(raw)
	m.CollectionMode = "backfill"
	m.ObservedTimestamp = time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339Nano)
	input := LogInput{EventID: "historical", RawBase64: &encoded, CollectorMetadata: m}
	w = logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []LogInput{input}})
	if w.Code != 202 {
		t.Fatal("historical offline record rejected", w.Code, w.Body.String())
	}
	original, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, logEventID(CoreWorkspace, Str(source, "id"), input.EventID))
	at, _ := time.Parse(time.RFC3339Nano, m.ObservedTimestamp)
	if err != nil || !original.Timestamp.Equal(at) || !original.ObservedTimestamp.Equal(at) || len(liveCollectorLogs([]logintel.Event{original})) != 0 {
		t.Fatal("historical replay promoted to live evidence", original, err)
	}
}

func TestLogCollectorWorkerQuarantinesChangedProvenance(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	now := time.Now().UTC()
	id := logReliabilityStage(t, f, source, "staged original", now, true)
	logReliabilityChange(t, f, "receipt", id, func(receipt Object) { receipt["collector_metadata_sha256"] = strings.Repeat("a", 64) })
	if err := f.s.indexLogReceipt(context.Background(), CoreWorkspace, logReliabilityRecord(t, f, "receipt", id)); err != nil {
		t.Fatal(err)
	}
	if receipt := logReliabilityRecord(t, f, "receipt", id); Str(receipt, "state") != "quarantined" || len(backend.events) != 0 {
		t.Fatal("mismatched provenance indexed", receipt)
	}
}
