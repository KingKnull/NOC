package logcollector

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testSource = "10000000-0000-4000-8000-000000000001"

func testOptions(t *testing.T) Options {
	t.Helper()
	return Options{Directory: filepath.Join(t.TempDir(), "private-buffer"), SourceID: testSource, MaxBytes: 8 << 20, MaxEvents: 100}
}
func testStore(t *testing.T, opts Options) *Store {
	t.Helper()
	store, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}
func testReader(t *testing.T, store *Store, path string) *FileReader {
	t.Helper()
	reader, err := NewFileReader(store, FileInput{ID: "auth-file", Path: path, MaxLines: 256, AssemblyTimeoutSeconds: 5, Mode: "live_recovery"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	return reader
}
func write(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func appendFile(t *testing.T, path string, raw []byte) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err = file.Write(raw); err != nil {
		t.Fatal(err)
	}
}
func pending(t *testing.T, store *Store) []Event {
	t.Helper()
	events, err := store.Pending(100)
	if err != nil {
		t.Fatal(err)
	}
	return events
}
func original(t *testing.T, event Event) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(event.RawBase64)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFileOffsetsAndIdenticalOccurrencesSurviveRestart(t *testing.T) {
	opts := testOptions(t)
	store := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "auth.log")
	raw := []byte("same failure\r\nsame failure\r\n")
	write(t, path, raw)
	reader := testReader(t, store, path)
	count, err := reader.Poll(context.Background(), time.Now(), 64)
	if err != nil || count != 2 {
		t.Fatalf("capture %d %v", count, err)
	}
	events := pending(t, store)
	if len(events) != 2 || events[0].EventID == events[1].EventID || !bytes.Equal(original(t, events[0]), []byte("same failure\r\n")) {
		t.Fatal("identical occurrences were lost/changed")
	}
	for _, event := range events {
		ciphertext, err := os.ReadFile(filepath.Join(opts.Directory, event.EventID+".event"))
		if err != nil || bytes.Contains(ciphertext, []byte(event.RawBase64)) {
			t.Fatal("original is plaintext")
		}
	}
	reader.Close()
	store.Close()
	reopened := testStore(t, opts)
	again := pending(t, reopened)
	if len(again) != 2 || again[0].EventID != events[0].EventID || again[1].EventID != events[1].EventID {
		t.Fatal("restart changed occurrence IDs")
	}
	next := testReader(t, reopened, path)
	if count, err = next.Poll(context.Background(), time.Now(), 64); err != nil || count != 0 {
		t.Fatalf("restart duplicated already captured offsets: %d %v", count, err)
	}
}

func TestArchivedPrefixBoundaryCapturesNewLinesAndRotationsWithoutSkipping(t *testing.T) {
	opts := testOptions(t)
	store := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "service.log")
	archived := []byte("retained separately\n")
	write(t, path, append(append([]byte{}, archived...), []byte("new arrival\n")...))
	input := FileInput{ID: "service", Path: path, MaxLines: 1, AssemblyTimeoutSeconds: 1, Mode: "live_recovery", InitialOffset: int64(len(archived)), InitialSHA256: Hash(archived)}
	reader, err := NewFileReader(store, input)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if got := pending(t, store); len(got) != 1 || string(original(t, got[0])) != "new arrival\n" {
		t.Fatal("prefix lost or duplicated")
	}
	reader.Close()
	store.Close()
	store = testStore(t, opts)
	reader, err = NewFileReader(store, input)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 0 || err != nil {
		t.Fatal("restart reapplied prefix", n, err)
	}
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	write(t, path, []byte("rotated\n"))
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal("rotation skipped", n, err)
	}
	other := testStore(t, testOptions(t))
	bad, err := NewFileReader(other, input)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if _, err := bad.Poll(context.Background(), time.Now(), 64); !errors.Is(err, ErrInputGap) || len(pending(t, other)) != 0 {
		t.Fatal("changed archived prefix silently skipped", err)
	}
}

func TestRenameRotationDrainsOldDescriptorAndFindsItAfterRestart(t *testing.T) {
	opts := testOptions(t)
	store := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "application.log")
	write(t, path, []byte("old first\n"))
	reader := testReader(t, store, path)
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	rotated := path + ".1"
	if err := os.Rename(path, rotated); err != nil {
		t.Fatal(err)
	}
	appendFile(t, rotated, []byte("old late\n"))
	write(t, path, []byte("new first\n"))
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 2 || err != nil {
		t.Fatalf("rotation failed: %d %v", n, err)
	}
	reader.Close()
	store.Close()
	appendFile(t, rotated, []byte("old restart\n"))
	reopened := testStore(t, opts)
	next := testReader(t, reopened, path)
	if n, err := next.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatalf("renamed inode not recovered: %d %v", n, err)
	}
	seen := map[string]bool{}
	for _, event := range pending(t, reopened) {
		seen[string(original(t, event))] = true
	}
	for _, want := range []string{"old first\n", "old late\n", "old restart\n", "new first\n"} {
		if !seen[want] {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestCopyTruncateStartsGenerationAndReportsGap(t *testing.T) {
	store := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "copytruncate.log")
	write(t, path, []byte("original long generation\n"))
	reader := testReader(t, store, path)
	if n, err := reader.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	old := store.Active("auth-file")
	write(t, path, []byte("new\n"))
	n, err := reader.Poll(context.Background(), time.Now(), 64)
	if n != 1 || err == nil || store.Active("auth-file") == old {
		t.Fatalf("truncate hidden: %d %v", n, err)
	}
	events := pending(t, store)
	if len(events) != 2 {
		t.Fatal("truncation occurrence discarded")
	}
}

func TestFullBufferNeverAdvancesUnreadOffset(t *testing.T) {
	opts := testOptions(t)
	opts.MaxEvents = 1
	store := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "full.log")
	write(t, path, []byte("one\ntwo\n"))
	reader := testReader(t, store, path)
	n, err := reader.Poll(context.Background(), time.Now(), 64)
	if n != 1 || !errors.Is(err, ErrCapacity) {
		t.Fatalf("quota did not stop capture: %d %v", n, err)
	}
	p := store.Positions("auth-file")[0]
	if p.Offset != 4 {
		t.Fatalf("uncaptured source skipped at %d", p.Offset)
	}
	event := pending(t, store)[0]
	if err = store.Acknowledge(event.EventID); err != nil {
		t.Fatal(err)
	}
	if n, err = reader.Poll(context.Background(), time.Now(), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	next := pending(t, store)[0]
	if string(original(t, next)) != "two\n" || next.StartOffset != 4 {
		t.Fatal("backpressure lost source bytes")
	}
}

func TestMultilineBoundariesDeadlineAndQuarantine(t *testing.T) {
	store := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "stack.log")
	write(t, path, []byte("START error\n  frame1\nSTART next\n"))
	reader, err := NewFileReader(store, FileInput{ID: "multiline", Path: path, StartPattern: "^START", MaxLines: 3, AssemblyTimeoutSeconds: 5, Mode: "backfill"})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	now := time.Now()
	if n, err := reader.Poll(context.Background(), now, 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if raw := string(original(t, pending(t, store)[0])); raw != "START error\n  frame1\n" {
		t.Fatalf("separator changed %q", raw)
	}
	if n, err := reader.Poll(context.Background(), now.Add(6*time.Second), 64); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	events := pending(t, store)
	if !events[1].Incomplete || events[1].Reason != "multiline_deadline" {
		t.Fatal("deadline pretended complete event")
	}
	appendFile(t, path, []byte("START oversized\nline2\nline3\nline4\n"))
	pBefore := store.Positions("multiline")[0].Offset
	if _, err := reader.Poll(context.Background(), now.Add(7*time.Second), 64); !errors.Is(err, ErrOversized) {
		t.Fatalf("multiline limit did not quarantine: %v", err)
	}
	if store.Positions("multiline")[0].Offset != pBefore {
		t.Fatal("quarantined bytes skipped")
	}
}

func TestCrashBetweenOutboxAndCheckpointReconcilesStableIdentity(t *testing.T) {
	opts := testOptions(t)
	store := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "recovery.log")
	write(t, path, []byte("one\ntwo\n"))
	reader := testReader(t, store, path)
	if _, err := reader.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	before := pending(t, store)
	store.mu.Lock()
	generation := store.state.Active["auth-file"]
	p := store.state.Positions[generation]
	p.Offset = 0
	p.AnchorBytes = 0
	p.AnchorSHA256 = ""
	store.state.Positions[generation] = p
	if err := store.save(); err != nil {
		t.Fatal(err)
	}
	store.mu.Unlock()
	reader.Close()
	store.Close()
	reopened := testStore(t, opts)
	next := testReader(t, reopened, path)
	if n, err := next.Poll(context.Background(), time.Now(), 64); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	after := pending(t, reopened)
	if len(after) != 2 || after[0].EventID != before[0].EventID || after[1].EventID != before[1].EventID {
		t.Fatal("recovery recreated identities")
	}
}

func TestConcurrentOwnershipAndCiphertextCorruptionFailClosed(t *testing.T) {
	opts := testOptions(t)
	store := testStore(t, opts)
	if duplicate, err := Open(opts); err == nil {
		duplicate.Close()
		t.Fatal("two processes acquired same spool")
	}
	path := filepath.Join(t.TempDir(), "private.log")
	write(t, path, []byte{0xff, 0, 'x', '\n'})
	reader := testReader(t, store, path)
	if _, err := reader.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	event := pending(t, store)[0]
	if !bytes.Equal(original(t, event), []byte{0xff, 0, 'x', '\n'}) {
		t.Fatal("invalid UTF8 was replaced")
	}
	file := filepath.Join(opts.Directory, event.EventID+".event")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	write(t, file, raw)
	if _, err = store.Pending(8); !errors.Is(err, ErrIntegrity) {
		t.Fatal("corrupt original returned")
	}
	reader.Close()
	store.Close()
	if reopened, err := Open(opts); err == nil {
		reopened.Close()
		t.Fatal("corrupt startup became empty success")
	}
}

func tlsSender(t *testing.T, handler http.HandlerFunc) (*Sender, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	credential := filepath.Join(dir, "credential")
	write(t, credential, []byte("collector-test-credential-123456"))
	cert, err := x509.ParseCertificate(server.TLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	ca := filepath.Join(dir, "ca.pem")
	write(t, ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
	sender, err := NewSender(Destination{Origin: server.URL, AllowedHosts: []string{"127.0.0.1"}, CredentialFile: credential, CAFile: ca}, testSource)
	if err != nil {
		t.Fatal(err)
	}
	return sender, server
}

func TestTLSDeliveryInspectsEachReceiptAndPreservesUnknownItems(t *testing.T) {
	store := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "delivery.log")
	write(t, path, []byte("one\ntwo\n"))
	reader := testReader(t, store, path)
	if _, err := reader.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	before := pending(t, store)
	sender, _ := tlsSender(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer collector-test-credential-123456" {
			t.Error("source credential missing")
		}
		var body struct {
			SourceID string      `json:"source_id"`
			Events   []wireEvent `json:"events"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.SourceID != testSource || len(body.Events) != 2 {
			t.Error("wrong wire body")
		}
		if raw, _ := base64.StdEncoding.DecodeString(body.Events[0].RawBase64); string(raw) != "one\n" {
			t.Error("wire changed original")
		}
		w.WriteHeader(207)
		fmt.Fprint(w, `{"items":[{"index":0,"state":"accepted","receipt_id":"20000000-0000-4000-8000-000000000001"},{"index":1,"state":"unconfirmed","retryable":true}]}`)
	})
	n, err := sender.Deliver(context.Background(), store)
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
	after := pending(t, store)
	if len(after) != 1 || after[0].EventID != before[1].EventID {
		t.Fatal("HTTP success removed unconfirmed item")
	}
}

func TestAmbiguousTLSReplyRetriesSameProducerID(t *testing.T) {
	store := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "ambiguous.log")
	write(t, path, []byte("one\n"))
	reader := testReader(t, store, path)
	if _, err := reader.Poll(context.Background(), time.Now(), 64); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	ids := []string{}
	sender, _ := tlsSender(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Events []wireEvent `json:"events"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		ids = append(ids, body.Events[0].EventID)
		attempt := len(ids)
		mu.Unlock()
		if attempt == 1 {
			connection, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
			} else {
				connection.Close()
			}
			return
		}
		w.WriteHeader(202)
		fmt.Fprint(w, `{"items":[{"index":0,"state":"accepted","receipt_id":"20000000-0000-4000-8000-000000000001"}]}`)
	})
	if n, err := sender.Deliver(context.Background(), store); n != 0 || err == nil || store.Stats().QueuedEvents != 1 {
		t.Fatal("ambiguous write erased source")
	}
	if n, err := sender.Deliver(context.Background(), store); n != 1 || err != nil || store.Stats().QueuedEvents != 0 {
		t.Fatal(n, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ids) != 2 || ids[0] != ids[1] {
		t.Fatal("retry created a new occurrence")
	}
}

func TestUnknownReceiptAndRedirectNeverAcknowledge(t *testing.T) {
	for _, reply := range []string{`{}`, `{"items":[{"index":0,"state":"staged"}]}`, `{"items":[{"index":3,"state":"accepted","receipt_id":"20000000-0000-4000-8000-000000000001"}]}`} {
		t.Run(reply, func(t *testing.T) {
			store := testStore(t, testOptions(t))
			path := filepath.Join(t.TempDir(), "unknown.log")
			write(t, path, []byte("one\n"))
			reader := testReader(t, store, path)
			reader.Poll(context.Background(), time.Now(), 64)
			sender, _ := tlsSender(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202); fmt.Fprint(w, reply) })
			sender.Deliver(context.Background(), store)
			if store.Stats().QueuedEvents != 1 {
				t.Fatal("nonaccepted receipt erased event")
			}
		})
	}
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Store(true) }))
	defer target.Close()
	sender, _ := tlsSender(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) })
	e := Event{EventID: "20000000-0000-4000-8000-000000000001", SourceID: testSource, RawBase64: base64.StdEncoding.EncodeToString([]byte("one"))}
	if _, err := sender.Send(context.Background(), []Event{e}); err == nil || redirected.Load() {
		t.Fatal("redirect leaked credential")
	}
}

func TestJournaldFixedCursorRecoveryAndUnavailableCursorGap(t *testing.T) {
	store := testStore(t, testOptions(t))
	script := filepath.Join(t.TempDir(), "journalctl-fixture")
	code := `#!/usr/bin/python3
import json,sys
args=sys.argv[1:]
cursor=next((x.split('=',1)[1] for x in args if x.startswith('--after-cursor=')),None)
if cursor=='vacuumed': sys.exit(1)
rows=[{'__CURSOR':'cursor-1','_BOOT_ID':'boot-one','MESSAGE':'one'},{'__CURSOR':'cursor-2','_BOOT_ID':'boot-one','MESSAGE':'two'}]
start=0 if cursor is None else next((i+1 for i,r in enumerate(rows) if r['__CURSOR']==cursor),len(rows))
for row in rows[start:]: print(json.dumps(row))
`
	write(t, script, []byte(code))
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	reader, err := NewJournalReader(store, JournalInput{ID: "journal", Units: []string{"sshd.service"}, Since: "2026-11-14T00:00:00Z", Mode: "backfill", JournalctlPath: script})
	if err != nil {
		t.Fatal(err)
	}
	fixtureJournalCommand(reader)
	if n, err := reader.Poll(context.Background(), 1); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := reader.Poll(context.Background(), 8); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := reader.Poll(context.Background(), 8); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if len(pending(t, store)) != 2 {
		t.Fatal("journal cursor duplicated/skipped entries")
	}
	store.mu.Lock()
	generation := store.state.Active["journal"]
	p := store.state.Positions[generation]
	p.Cursor = "vacuumed"
	store.state.Positions[generation] = p
	store.save()
	store.mu.Unlock()
	if _, err := reader.Poll(context.Background(), 8); err == nil {
		t.Fatal("vacuumed cursor silently restarted")
	}
}

func TestNetworkOutageDoesNotBlockCaptureOrShutdown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.log")
	write(t, path, []byte("first\n"))
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	sender, server := tlsSender(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	// The handler deliberately never reads the request body. Its request context
	// need not observe peer cancellation until an I/O operation occurs. Release
	// the fixture before tlsSender's server cleanup, independently of Run's
	// cancellation and the unchanged shutdown deadline below.
	t.Cleanup(func() { close(release) })
	opts := testOptions(t)
	cfg := Config{Format: "noc/linux-log-collector/v1", SourceID: testSource, Directory: opts.Directory, MaxBytes: opts.MaxBytes, MaxEvents: opts.MaxEvents, PollMilliseconds: 100, Destination: sender.destination, Files: []FileInput{{ID: "file", Path: path, MaxLines: 256, AssemblyTimeoutSeconds: 5, Mode: "live_recovery"}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	var final Status
	go func() { done <- Run(ctx, cfg, func(status Status) { final = status }) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("delivery never started")
	}
	appendFile(t, path, []byte("second\n"))
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		server.CloseClientConnections()
		t.Fatal("collector did not stop")
	}
	if final.CapturedThisProcess < 2 || final.Buffer.QueuedEvents != 2 {
		t.Fatalf("network outage blocked buffering: %+v", final)
	}
	reopened := testStore(t, opts)
	if len(pending(t, reopened)) != 2 {
		t.Fatal("shutdown lost buffered source")
	}
}

func TestInputAndConfigBoundsAreExplicit(t *testing.T) {
	store := testStore(t, testOptions(t))
	path := filepath.Join(t.TempDir(), "oversized.log")
	write(t, path, []byte(strings.Repeat("x", MaxEventBytes+1)))
	reader := testReader(t, store, path)
	if _, err := reader.Poll(context.Background(), time.Now(), 64); !errors.Is(err, ErrOversized) {
		t.Fatal("oversized source did not quarantine")
	}
	if store.Stats().QueuedEvents != 0 || store.Positions("auth-file")[0].Offset != 0 {
		t.Fatal("quarantined source advanced")
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	linked := testReader(t, store, link)
	if _, err := linked.Poll(context.Background(), time.Now(), 64); err == nil {
		t.Fatal("input symlink accepted")
	}
}
