package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/logintel"
)

func TestNetworkMetadataRealStoreConsoleRecovery(t *testing.T) {
	if os.Getenv("NOC_NETWORK_REAL_STORE") != "disposable-lab" {
		t.Skip("explicit network real-store/browser disposable lab required")
	}
	runNetworkMetadataInstalledPilot(t, true)
}

type networkPilotReplay struct {
	token   string
	payload Object
}
type networkPilotCall func(monitoringLoopActor, string, string, any, int64, int) Object

type networkRealStoreLab struct {
	ctx          context.Context
	backend      *logintel.VictoriaLogs
	dir, binary  string
	command      *exec.Cmd
	done         chan error
	sourceCounts map[string]int64
	sourceClocks map[string]string
	browsers     []Object
	indexErrors  atomic.Int64
	crashLost    int64
}

func newNetworkRealStoreLab(t *testing.T, ctx context.Context) *networkRealStoreLab {
	t.Helper()
	binary := os.Getenv("NOC_TEST_VICTORIALOGS_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("explicit isolated VictoriaLogs executable required")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	listener.Close()
	dir, password := t.TempDir(), Token()+Token()
	if err = os.WriteFile(filepath.Join(dir, "password"), []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	backend, err := logintel.NewVictoriaLogs(origin, password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	l := &networkRealStoreLab{ctx: ctx, dir: dir, binary: binary, backend: backend, sourceCounts: map[string]int64{}, sourceClocks: map[string]string{}}
	t.Cleanup(func() { l.stop(t, syscall.SIGTERM); backend.Client.CloseIdleConnections() })
	l.start(t)
	// Actual process failure, with data directory preserved for restart.
	l.stop(t, syscall.SIGKILL)
	return l
}

func (l *networkRealStoreLab) start(t *testing.T) {
	t.Helper()
	log, err := os.OpenFile(filepath.Join(l.dir, "index.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	l.command = exec.CommandContext(l.ctx, l.binary, "-httpListenAddr="+strings.TrimPrefix(l.backend.URL, "http://"), "-storageDataPath="+filepath.Join(l.dir, "data"), "-retentionPeriod=30d", "-httpAuth.username=noc", "-httpAuth.password=file://"+filepath.Join(l.dir, "password"), "-memory.allowedBytes=67108864", "-inmemoryDataFlushInterval=1h")
	l.command.Stdout, l.command.Stderr = log, log
	if err = l.command.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	l.done = make(chan error, 1)
	command, done := l.command, l.done
	go func() { done <- command.Wait(); log.Close() }()
	deadline := time.Now().Add(10 * time.Second)
	for !l.backend.Health(l.ctx).Available {
		if time.Now().After(deadline) {
			t.Fatal("actual index readiness failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (l *networkRealStoreLab) stop(t *testing.T, signal syscall.Signal) {
	t.Helper()
	if l.command == nil {
		return
	}
	l.command.Process.Signal(signal)
	select {
	case <-l.done:
	case <-time.After(5 * time.Second):
		l.command.Process.Kill()
		<-l.done
		t.Error("index required forced cleanup")
	}
	l.command = nil
}

func networkPilotSearchPath(base, from, to string) string {
	return base + "/logs/search?" + url.Values{"from": {from}, "to": {to}, "limit": {"100"}}.Encode()
}

func (l *networkRealStoreLab) assertPending(t *testing.T, ctx context.Context, store *Store, sources []Object) {
	t.Helper()
	err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, source := range sources {
			s, e := tx.logGet(ctx, "source", Str(source, "id"))
			if e != nil {
				return e
			}
			l.sourceCounts[Str(s, "id")], l.sourceClocks[Str(s, "id")] = Num(s, "received_events"), Str(s, "last_received_at")
			rows, e := tx.networkReceipts(ctx, Str(s, "id"))
			if e != nil {
				return e
			}
			for _, r := range rows {
				if Str(r, "state") != "accepted" || Str(r, "raw_sha256") == "" || Str(r, "raw_sha256") != Str(r, "payload_sha256") {
					t.Fatal("outage discarded or misreported receipt")
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (l *networkRealStoreLab) indexWithWorker(t *testing.T, ctx context.Context, s *Server, sources []Object, count int) {
	t.Helper()
	worker, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); s.RunLogWorker(worker, func(error) { l.indexErrors.Add(1) }) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(30 * time.Second)
	for {
		indexed := 0
		err := s.Store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			for _, source := range sources {
				rows, e := tx.networkReceipts(ctx, Str(source, "id"))
				if e != nil {
					return e
				}
				for _, r := range rows {
					if Str(r, "state") == "indexed" {
						indexed++
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if indexed == count {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("worker did not resume actual indexing: %d/%d errors=%d", indexed, count, l.indexErrors.Load())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (l *networkRealStoreLab) assertIndex(t *testing.T, ctx context.Context, s *Server, sources []Object, originals map[string][]byte, searchPath string, actor monitoringLoopActor, call networkPilotCall) {
	t.Helper()
	result := call(actor, "GET", searchPath, nil, 0, 200)
	if result["complete"] != true || result["count_exact"] != true || Num(result, "count") != int64(len(originals)) || len(objectRows(result, "events")) != len(originals) {
		t.Fatal("actual search incomplete", result)
	}
	for id, raw := range originals {
		got, err := l.backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{"Network pilot"}}, id)
		if err != nil || got.RawMessage != "" || got.RawBase64 != "" || got.RawSHA256 != HashToken(string(raw)) {
			t.Fatal("index altered or leaked original", err)
		}
		original, e := s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		decoded, e2 := base64.StdEncoding.DecodeString(original.RawBase64)
		if e != nil || e2 != nil || !bytes.Equal(decoded, raw) {
			t.Fatal("reopened canonical custody lost", e, e2)
		}
		if _, e = l.backend.Get(ctx, logintel.Scope{WorkspaceID: LabWorkspace}, id); !errors.Is(e, logintel.ErrEventNotFound) {
			t.Fatal("index workspace isolation failed", e)
		}
		if _, e = l.backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{"foreign site"}}, id); !errors.Is(e, logintel.ErrEventNotFound) {
			t.Fatal("index site isolation failed", e)
		}
		detail := call(actor, "GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/events/"+id, nil, 0, 200)
		if Str(detail, "event_id") != id || Str(detail, "raw_base64") != "" {
			t.Fatal("event detail changed identity or leaked bytes")
		}
		protected := call(actor, "GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/events/"+id+"/original", nil, 0, 200)
		if Str(protected, "raw_sha256") != HashToken(string(raw)) {
			t.Fatal("protected API fingerprint changed")
		}
		// Index retains the admitted metadata in its normalized network envelope.
		var canonical Object
		if json.Unmarshal(raw, &canonical) != nil {
			t.Fatal("canonical fixture invalid")
		}
		if !bytes.Contains(Marshal(got), []byte(Str(canonical, "native_sha256"))) || !bytes.Contains(Marshal(got), []byte(Str(canonical, "profile_hash"))) {
			t.Fatal("indexed native/profile identity lost")
		}
	}
	// A second actual index crash after writes proves restart visibility as well
	// as recovery of receipts accepted before the initial outage.
	l.stop(t, syscall.SIGKILL)
	call(actor, "GET", searchPath, nil, 0, 503)
	l.start(t)
	result = call(actor, "GET", searchPath, nil, 0, 200)
	l.crashLost = int64(len(originals)) - Num(result, "count")
	if l.crashLost <= 0 || result["count_exact"] != true {
		t.Fatal("controlled unflushed crash did not exercise missing index copies")
	}
}

func (l *networkRealStoreLab) assertReplay(t *testing.T, ctx context.Context, s *Server, sources []Object, count int) {
	t.Helper()
	actual := 0
	err := s.Store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, source := range sources {
			current, e := tx.logGet(ctx, "source", Str(source, "id"))
			if e != nil {
				return e
			}
			if Num(current, "received_events") != l.sourceCounts[Str(source, "id")] || Str(current, "last_received_at") != l.sourceClocks[Str(source, "id")] {
				t.Fatal("restart replay advanced count/freshness")
			}
			rows, e := tx.networkReceipts(ctx, Str(source, "id"))
			if e != nil {
				return e
			}
			actual += len(rows)
		}
		return nil
	})
	if err != nil || actual != count {
		t.Fatal("restart replay multiplied receipts", err)
	}
}

func (l *networkRealStoreLab) browser(t *testing.T, ctx context.Context, api *httptest.Server, actor monitoringLoopActor, incident Object, from, to string, count int, phase string) {
	t.Helper()
	script, node, dir := os.Getenv("NOC_NETWORK_BROWSER_SCRIPT"), os.Getenv("NOC_NODE"), os.Getenv("NOC_NETWORK_ARTIFACT_DIR")
	if !filepath.IsAbs(script) || !filepath.IsAbs(dir) || !filepath.IsAbs(node) {
		t.Fatal("explicit browser executable/script/artifacts required")
	}
	spki := sha256.Sum256(api.Certificate().RawSubjectPublicKeyInfo)
	config := Object{"origin": api.URL, "spki": base64.StdEncoding.EncodeToString(spki[:]), "cookie": Object{"name": actor.cookie.Name, "value": actor.cookie.Value}, "workspace": CoreWorkspace, "incident": Str(incident, "id"), "from": from, "to": to, "count": count, "phase": phase, "artifacts": dir}
	secret := filepath.Join(t.TempDir(), "browser-session.json")
	if err := os.WriteFile(secret, Marshal(config), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, node, script)
	command.Env = append(os.Environ(), "NOC_NETWORK_BROWSER_CONFIG="+secret)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("actual network console failed: %s", out)
	}
	var evidence Object
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "NETWORK_CONSOLE_EVIDENCE ") {
			json.Unmarshal([]byte(strings.TrimPrefix(line, "NETWORK_CONSOLE_EVIDENCE ")), &evidence)
		}
	}
	if evidence == nil || evidence["passed"] != true {
		t.Fatal("missing real console evidence")
	}
	l.browsers = append(l.browsers, evidence)
}

func (l *networkRealStoreLab) finishFinding(t *testing.T, ctx context.Context, s *Server, requester, reviewer monitoringLoopActor, reviewerID string, incident Object, end string, call networkPilotCall) {
	t.Helper()
	network := call(requester, "GET", "/api/v1/workspaces/"+CoreWorkspace+"/incidents/"+Str(incident, "id")+"/network?window=24h&to="+end, nil, 0, 200)
	for _, sensor := range objectRows(network, "sensors") {
		for _, f := range objectRows(sensor, "findings") {
			if Str(f, "state") != "acknowledged" {
				t.Fatal("real browser action not persisted")
			}
			path := "/api/v1/workspaces/" + CoreWorkspace + "/network/findings/" + Str(f, "id") + "/"
			f = call(requester, "POST", path+"assign", Object{"reason": "Independent offline review", "owner_id": reviewerID}, Num(f, "version"), 200)
			f = call(reviewer, "POST", path+"investigate", Object{"reason": "Inspect native originals"}, Num(f, "version"), 200)
			f = call(reviewer, "POST", path+"link-incident", Object{"reason": "Explicit offline relationship", "incident_id": Str(incident, "id")}, Num(f, "version"), 200)
			f = call(reviewer, "POST", path+"disposition", Object{"reason": "Original benign marker", "disposition": "benign"}, Num(f, "version"), 200)
			f = call(reviewer, "POST", path+"close", Object{"reason": "Offline review complete"}, Num(f, "version"), 200)
			call(reviewer, "POST", path+"close", Object{"reason": "Stale version"}, Num(f, "version")-1, 412)
		}
	}
}

func (l *networkRealStoreLab) assertRevoked(t *testing.T, ctx context.Context, api *httptest.Server, requester, reviewer monitoringLoopActor, incident Object, sources []Object, originals map[string][]byte, from, to string, call networkPilotCall) {
	t.Helper()
	base := "/api/v1/workspaces/" + CoreWorkspace
	result := call(reviewer, "GET", networkPilotSearchPath(base, from, to), nil, 0, 200)
	if Num(result, "count") != 0 || len(objectRows(result, "events")) != 0 || result["count_exact"] != true {
		t.Fatal("persisted site restriction leaked indexed events")
	}
	for id := range originals {
		call(reviewer, "GET", base+"/logs/events/"+id, nil, 0, 404)
		call(reviewer, "GET", base+"/logs/events/"+id+"/original", nil, 0, 404)
	}
	for _, source := range sources {
		call(requester, "GET", base+"/network/sources/"+Str(source, "id"), nil, 0, 404)
	}
	call(requester, "GET", networkPilotSearchPath("/api/v1/workspaces/"+LabWorkspace, from, to), nil, 0, 404)
}

func (l *networkRealStoreLab) evidence(count int, pcap string) Object {
	return Object{"scope": "SEC503 offline metadata; actual index and built console; localhost only", "schema_version": dbschema.Current, "actual_victorialogs": true, "victorialogs_binary_sha256": fileSHA256ForNetwork(l.binary), "accepted_metadata": count, "pcap_sha256": pcap, "index_sigkill_restarts": 2, "lost_unflushed_index_copies": l.crashLost, "missing_index_repaired_by_exact_replay": true, "pilot_flush_interval": "1h; fault injection only", "api_pool_journal_reopened": true, "actual_worker_resumed": true, "search_unavailable_http": 503, "exact_search_count": count, "canonical_originals_exact_after_reopen": true, "raw_bytes_excluded_from_index": true, "replay_preserves_counts_and_freshness": true, "workspace_site_isolation": true, "persisted_site_restriction": true, "browser_runs": l.browsers, "api_mocked": false, "human_qualification": false, "production_ready": false}
}

func fileSHA256ForNetwork(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "unavailable"
	}
	return HashToken(string(raw))
}
