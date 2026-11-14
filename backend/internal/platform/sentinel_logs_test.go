package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/sentinel"
)

type enrolledLogsFixture struct {
	f        *fixture
	client   *sentinel.Client
	identity *sentinel.Identity
	local    sentinel.Config
	options  logcollector.Options
	path     string
}

func newEnrolledLogsFixture(t *testing.T) enrolledLogsFixture {
	return newEnrolledLogsFixtureWithHandler(t, nil)
}
func newEnrolledLogsFixtureWithHandler(t *testing.T, wrap func(http.Handler) http.Handler) enrolledLogsFixture {
	t.Helper()
	f, _ := newLogsFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	var handler http.Handler = f.s
	if wrap != nil {
		handler = wrap(handler)
	}
	host := sentinelLogsTLSHost(t, handler, trust)
	_, token := sentinelEnrollmentFixture(t, f)
	cp := sentinelEndpointConfig(t, host, trust)
	tokenPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenPath, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	enrolled, err := sentinel.Enroll(context.Background(), cp, tokenPath, "native-lab-host")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auth.log")
	managed := fmt.Sprintf("schema_version: 1\nrevision: 2\nsystem: {enabled: false}\nlogs:\n  enabled: true\n  poll_milliseconds: 100\n  files:\n    - id: auth\n      path: %s\n      max_lines: 1\n      assembly_timeout_seconds: 1\n      mode: live_recovery\n", path)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + enrolled.AgentID + "/configurations"
	result := f.keyed(base, Object{"configuration_yaml": managed}, 0, "logs-fixture-config")
	if result.Code != 201 {
		t.Fatal(result.Code, result.Body.String())
	}
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	result = f.do("POST", base+"/2/approve", Object{}, 0, true)
	restore()
	if result.Code != 200 {
		t.Fatal(result.Code, result.Body.String())
	}
	cfg, hash, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	client, err := sentinel.NewClient(cp, identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(); identity.Close() })
	logQ := sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "logs"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	local := cfg
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "metrics"), MaxBytes: 8 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	local.LogQueue = &logQ
	opts := logcollector.Options{Directory: logQ.Directory, MaxBytes: logQ.MaxBytes, MaxEvents: logQ.MaxEvents, ReserveBytes: uint64(logQ.ReserveBytes), SourceID: enrolled.SourceID, Sentinel: &logcollector.SentinelProvenance{AgentID: enrolled.AgentID, CertificateSHA256: identity.CertificateSHA256, ConfigRevision: "2", ConfigSHA256: hash}}
	return enrolledLogsFixture{f, client, identity, local, opts, path}
}
func logInputFromEvent(e logcollector.Event) LogInput {
	raw := e.RawBase64
	return LogInput{EventID: e.EventID, RawBase64: &raw, CollectorMetadata: &LogCollectorMetadata{InputID: e.InputID, InputGeneration: e.Generation, ObservedTimestamp: e.ObservedAt, Incomplete: e.Incomplete, IncompleteReason: e.Reason, CollectionMode: e.Mode, StartOffset: e.StartOffset, EndOffset: e.EndOffset, JournalCursor: e.Checkpoint.Cursor, JournalBootID: e.Checkpoint.BootID, Sentinel: e.Sentinel}}
}
func fixtureLogEvents(t *testing.T, x enrolledLogsFixture) (*logcollector.Store, []logcollector.Event, []byte) {
	t.Helper()
	line := []byte{'x', 0xff, '\r', '\n'}
	if err := os.WriteFile(x.path, append(append([]byte{}, line...), line...), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := logcollector.NewFileReader(store, x.local.Logs.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if n, err := reader.Poll(context.Background(), time.Now(), 8); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	events, err := store.Pending(8)
	if err != nil || len(events) != 2 {
		t.Fatal(err)
	}
	return store, events, line
}
func TestSentinelEnrolledLogsExactOriginalReplayAndAuthority(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	store, events, line := fixtureLogEvents(t, x)
	defer store.Close()
	ids, err := x.client.SendLogs(context.Background(), events)
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	if events[0].EventID == events[1].EventID {
		t.Fatal("equal lines collapsed")
	}
	for _, event := range events {
		id := logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, event.EventID)
		original, err := x.f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		raw, decodeErr := base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil || decodeErr != nil || !bytes.Equal(raw, line) || !strings.Contains(fmt.Sprint(original.IngestionMetadata["collector_metadata"]), x.options.Sentinel.ConfigSHA256) {
			t.Fatal("exact native original/provenance lost", err, decodeErr)
		}
	}
	store.Close()
	reopened, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if count, err := x.client.DeliverLogs(context.Background(), reopened); err != nil || count != 2 || reopened.Stats().QueuedEvents != 0 {
		t.Fatal("restart receipt replay failed", count, err)
	}
	var source Object
	if err = x.f.store.With(context.Background(), CoreWorkspace, func(t *Tx) error {
		var err error
		source, err = t.logGet(context.Background(), "source", x.options.SourceID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if Num(source, "received_events") != 2 {
		t.Fatal("retry advanced freshness/count")
	}
	bad := append([]logcollector.Event(nil), events...)
	bad[0].InputID = "unapproved"
	if ids, err := x.client.SendLogs(context.Background(), bad[:1]); err != nil || len(ids) != 0 {
		t.Fatal("unapproved input acknowledged", ids, err)
	}
	bad[0] = events[0]
	p := *bad[0].Sentinel
	p.ConfigSHA256 = strings.Repeat("f", 64)
	bad[0].Sentinel = &p
	if ids, err := x.client.SendLogs(context.Background(), bad[:1]); err != nil || len(ids) != 0 {
		t.Fatal("wrong config acknowledged", ids, err)
	}
	if _, err = x.f.s.acceptLog(context.Background(), CoreWorkspace, x.options.SourceID, "", "", logInputFromEvent(events[0])); !errors.Is(err, errLogInput) {
		t.Fatal("legacy path accepted native provenance", err)
	}
	input := logInputFromEvent(events[0])
	input.EventID = ID()
	input.CollectorMetadata.ObservedTimestamp = time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	if _, err = x.f.s.acceptLog(context.Background(), CoreWorkspace, x.options.SourceID, "", "", input, func(tx *Tx, source Object) error {
		return tx.sentinelLogEventAuthority(context.Background(), source, input.CollectorMetadata)
	}); !errors.Is(err, errLogInput) {
		t.Fatal("future clock accepted", err)
	}
	// Same identity with changed captured metadata conflicts, even with valid scope.
	changed := events[0]
	changed.ObservedAt = time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
	if ids, err := x.client.SendLogs(context.Background(), []logcollector.Event{changed}); err != nil || len(ids) != 0 {
		t.Fatal("changed provenance acknowledged", ids, err)
	}
	resultToken := x.f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/logs/sources/"+x.options.SourceID+"/rotate-credential", Object{"reason": "forbidden legacy token"}, Num(source, "version"), true)
	if resultToken.Code != 404 {
		t.Fatal("native source issued bearer", resultToken.Code, resultToken.Body.String())
	}
	// Revoke on an already reused TLS client. It must lose per-request authority.
	result := x.f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+x.identity.Enrollment.AgentID+"/revoke", Object{"reason": "native log regression"}, 0, true)
	if result.Code != 200 {
		t.Fatal(result.Body.String())
	}
	if _, err = x.client.SendLogs(context.Background(), events); err == nil {
		t.Fatal("revoked persistent client retained authority")
	}
	var receipt Object
	x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var e error
		receipt, e = tx.logGet(context.Background(), "receipt", logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, events[0].EventID))
		return e
	})
	if err = x.f.s.indexLogReceipt(context.Background(), CoreWorkspace, receipt); err != nil {
		t.Fatal(err)
	}
	x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var e error
		receipt, e = tx.logGet(context.Background(), "receipt", Str(receipt, "id"))
		return e
	})
	if Str(receipt, "state") != "quarantined" {
		t.Fatal("revoked receipt projected", receipt)
	}
}
func TestSentinelNativeLogAuthorityRecheckedAfterOriginalBeforeCommit(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	store, events, _ := fixtureLogEvents(t, x)
	defer store.Close()
	if _, err := x.client.SendLogs(context.Background(), events[:1]); err != nil {
		t.Fatal(err)
	}
	input := logInputFromEvent(events[1])
	calls := 0
	_, err := x.f.s.acceptLog(context.Background(), CoreWorkspace, x.options.SourceID, "", "", input, func(tx *Tx, source Object) error {
		calls++
		if calls == 2 {
			return ErrNotFound
		}
		return tx.sentinelLogEventAuthority(context.Background(), source, input.CollectorMetadata)
	})
	if !errors.Is(err, ErrNotFound) || calls != 2 {
		t.Fatal("authority not checked across original boundary", calls, err)
	}
	id := logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, input.EventID)
	if _, err = x.f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id); err != nil {
		t.Fatal("ambiguous original not preserved", err)
	}
	var receipt Object
	if err = x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { var e error; receipt, e = tx.logGet(context.Background(), "receipt", id); return e }); err != nil || Str(receipt, "state") != "staged" {
		t.Fatal("unapproved acceptance committed", receipt, err)
	}
	if n, err := x.client.DeliverLogs(context.Background(), store); err != nil || n != 2 {
		t.Fatal("staged retry failed", n, err)
	}
}
func TestSentinelEnrolledDaemonLogsAndDisconnectedRestart(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	line := []byte("Failed password for root\n")
	if err := os.WriteFile(x.path, line, 0600); err != nil {
		t.Fatal(err)
	}
	x.client.Close()
	x.identity.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- sentinel.RunEnrolled(ctx, x.local, nil) }()
	deadline := time.Now().Add(5 * time.Second)
	observed := false
	for time.Now().Before(deadline) {
		x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			source, e := tx.logGet(context.Background(), "source", x.options.SourceID)
			observed = e == nil && Num(source, "received_events") == 1
			return nil
		})
		if observed {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !observed {
		t.Fatal("enrolled daemon file-to-receipt did not flow")
	}
	// Use the already enrolled daemon's endpoint, but temporarily remove logs
	// runtime while stopped. Actual TLS/API returns503 and queued data persists.
	logs := x.f.s.Logs
	x.f.s.Logs = nil
	if err := os.WriteFile(x.path, append(append([]byte{}, line...), line...), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 350*time.Millisecond)
	if err := sentinel.RunEnrolled(ctx, x.local, nil); err != nil {
		t.Fatal(err)
	}
	cancel()
	x.f.s.Logs = logs
	store, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	if store.Stats().QueuedEvents != 1 {
		t.Fatal("disconnected restart lost data", store.Stats())
	}
	store.Close()
	ctx, cancel = context.WithTimeout(context.Background(), 650*time.Millisecond)
	if err := sentinel.RunEnrolled(ctx, x.local, nil); err != nil {
		t.Fatal(err)
	}
	cancel()
	store, err = logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if store.Stats().QueuedEvents != 0 {
		t.Fatal("reconnect did not replay", store.Stats())
	}
	// Configured input scope is report metadata, never proof of source honesty.
	var status Object
	x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var e error
		status, e = tx.sentinelGet(context.Background(), "sentinel_agents", x.options.Sentinel.AgentID)
		return e
	})
	if status["reported_logs"] == nil {
		t.Fatal("log health missing from heartbeat")
	}
	raw, _ := json.Marshal(status["reported_logs"])
	if bytes.Contains(raw, []byte(line)) || bytes.Contains(raw, []byte(x.path)) {
		t.Fatal("log content/path leaked through health")
	}
}

func TestSentinelLogsDisabledSourceAndMissingBindingPreserveOriginal(t *testing.T) {
	for _, condition := range []string{"disabled", "binding_removed"} {
		t.Run(condition, func(t *testing.T) {
			x := newEnrolledLogsFixture(t)
			store, events, _ := fixtureLogEvents(t, x)
			defer store.Close()
			if ids, err := x.client.SendLogs(context.Background(), events[:1]); err != nil || len(ids) != 1 {
				t.Fatal(err)
			}
			var receipt Object
			if err := x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				source, err := tx.logGet(context.Background(), "source", x.options.SourceID)
				if err != nil {
					return err
				}
				if condition == "disabled" {
					source["state"] = "disabled"
				} else {
					delete(source, "sentinel_agent_id")
				}
				if err = tx.logPut(context.Background(), "source", source, Num(source, "version")); err != nil {
					return err
				}
				receipt, err = tx.logGet(context.Background(), "receipt", logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, events[0].EventID))
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if ids, err := x.client.SendLogs(context.Background(), events); err != nil || len(ids) != 0 {
				t.Fatal("unavailable source acknowledged", ids, err)
			}
			if store.Stats().QueuedEvents != 2 {
				t.Fatal("unconfirmed queue deleted")
			}
			if err := x.f.s.indexLogReceipt(context.Background(), CoreWorkspace, receipt); err != nil {
				t.Fatal(err)
			}
			if len(x.f.s.Logs.Backend.(*logTestBackend).events) != 0 {
				t.Fatal("unapproved source reached index")
			}
			if _, err := x.f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, Str(receipt, "id")); err != nil {
				t.Fatal("original erased", err)
			}
		})
	}
}

func TestSentinelLogRouteActualTLSRejectsForeignWorkspaceAndSource(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	store, events, _ := fixtureLogEvents(t, x)
	defer store.Close()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(x.identity.Enrollment.IssuingCAPEM)) {
		t.Fatal("fixture CA")
	}
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{x.identity.Certificate}}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	path := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + x.options.Sentinel.AgentID + "/logs"
	body := logBatch{SourceID: x.options.SourceID, Events: []LogInput{logInputFromEvent(events[0])}}
	sentinelNativeCall(t, client, x.local.ControlPlane.Origin, "POST", strings.Replace(path, CoreWorkspace, LabWorkspace, 1), body, 401)
	body.SourceID = ID()
	sentinelNativeCall(t, client, x.local.ControlPlane.Origin, "POST", path, body, 401)
	body.SourceID = x.options.SourceID
	copy := *body.Events[0].CollectorMetadata.Sentinel
	copy.AgentID = ID()
	body.Events[0].CollectorMetadata.Sentinel = &copy
	reply := sentinelNativeCall(t, client, x.local.ControlPlane.Origin, "POST", path, body, 207)
	if Num(reply, "accepted") != 0 {
		t.Fatal("foreign agent metadata accepted")
	}
}
