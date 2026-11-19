package platform

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/neighbordelivery"
	"noc.local/platform/internal/topology"
)

// Actual synthetic LLDP Ethernet, deliberately not a claimed device capture.
func nativeDeliveryFrame(ttl uint16) []byte {
	frame := []byte{1, 0x80, 0xc2, 0, 0, 0x0e, 2, 0, 0, 0, 0, 2, 0x88, 0xcc}
	var lifetime [2]byte
	binary.BigEndian.PutUint16(lifetime[:], ttl)
	for _, tlv := range []struct {
		typ  uint16
		body []byte
	}{{1, append([]byte{7}, []byte("synthetic-neighbor")...)}, {2, append([]byte{5}, []byte("Ethernet1")...)}, {3, lifetime[:]}, {0, nil}} {
		var header [2]byte
		binary.BigEndian.PutUint16(header[:], tlv.typ<<9|uint16(len(tlv.body)))
		frame = append(frame, header[:]...)
		frame = append(frame, tlv.body...)
	}
	return frame
}

func TestNativeNeighborDeliveryMemory(t *testing.T) {
	f := newFixture(t)
	runNativeNeighborDelivery(t, f.store, f.auth, f.s, f.coverage(t))
}

func TestNativeNeighborDeliveryRestrictedPostgreSQL(t *testing.T) {
	if os.Getenv("NOC_TEST_NEIGHBOR_DELIVERY") != "disposable-lab" {
		t.Skip("NOC_TEST_NEIGHBOR_DELIVERY=disposable-lab and owned PostgreSQL17 noc_acceptance_lab administrator required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal("explicit disposable literal-loopback administrator required")
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	runNativeNeighborDelivery(t, store, auth, server, second)
}

func runNativeNeighborDelivery(t *testing.T, store *Store, auth *Auth, server *Server, reviewerID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	// Forward to the actual API; first commit loses its receipt, next receives a
	// malformed receipt. Neither case is substituted operational source data.
	var mode atomic.Int32
	mode.Store(1)
	var hashesMu sync.Mutex
	var hashes []string
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/ingest/") && strings.HasSuffix(r.URL.Path, "/neighbors") {
			raw, err := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
			if err != nil || len(raw) > 256*1024 {
				http.Error(w, "bounded fixture ingress", 413)
				return
			}
			hashesMu.Lock()
			hashes = append(hashes, HashToken(string(raw)))
			hashesMu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(raw))
			response := httptest.NewRecorder()
			server.ServeHTTP(response, r)
			if mode.Load() == 1 && response.Code == 202 {
				http.Error(w, "synthetic lost receipt after actual commit", 502)
				return
			}
			for key, values := range response.Header() {
				w.Header()[key] = values
			}
			w.WriteHeader(response.Code)
			if mode.Load() == 2 && response.Code == 202 {
				var receipt Object
				if err := json.Unmarshal(response.Body.Bytes(), &receipt); err != nil {
					t.Error("actual receipt decode failed")
					return
				}
				receipt["accepted_count"] = 99
				_, _ = w.Write(Marshal(receipt))
				return
			}
			_, _ = w.Write(response.Body.Bytes())
			return
		}
		server.ServeHTTP(w, r)
	}))
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 10 * time.Second
	defer client.CloseIdleConnections()
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Synthetic native delivery source", "kind": "telegraf", "site": "Tripoli DC"}, 0, 201)
	connectorID := Str(connector, "id")
	asset := call(requester, "POST", base+"/assets", Object{"name": "Synthetic passive observer", "type": "Switch", "source_id": "synthetic:passive-native", "connector_id": connectorID, "site": "Tripoli DC"}, 0, 201)
	profile := call(requester, "POST", base+"/topology/profiles", topologyProposal(connectorID, Str(asset, "id"), "observer-a"), 0, 201)
	profile = call(reviewer, "POST", base+"/topology/profiles/"+Str(profile, "id")+"/approve", Object{"reason": "Independent synthetic transport acceptance"}, Num(profile, "version"), 200)
	definition, err := topologyDefinition(profile)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal("protect the synthetic credential/spool fixture parent", err)
	}
	credential := filepath.Join(dir, "credential")
	ca := filepath.Join(dir, "ca.pem")
	if err = os.WriteFile(credential, []byte(Str(connector, "credential_token")), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	binding := neighborcapture.Binding{InterfaceName: "fixture0", LocalChassis: definition.LocalChassis[0], LocalPort: topology.Identity{Kind: "interface_name", Value: "Ethernet0"}}
	identity := neighbordelivery.Identity{WorkspaceID: CoreWorkspace, ProfileID: Str(profile, "id"), ProfileVersion: Num(profile, "version"), Profile: definition, ProfileHash: Str(profile, "profile_hash"), Binding: binding, Origin: api.URL}
	opts := neighborcapture.Options{Profile: definition, ProfileHash: identity.ProfileHash, BatchID: ID(), Binding: binding, Duration: time.Second, MaxFrames: 1, MaxBytes: 128 << 10, MaxFrameBytes: 9216}
	frameTTL := uint16(120)
	accountingState := "measured"
	makeResult := func() neighborcapture.Result {
		raw := nativeDeliveryFrame(frameTTL)
		parsed, err := neighborcapture.Parse(raw, binding)
		if err != nil {
			t.Fatal(err)
		}
		parsed.Observation.SourceRowID = neighborcapture.RowID(definition.ObserverAssetID, parsed.Observation)
		at := time.Now().UTC()
		zero := 0
		parsed.Observation.AgeSeconds = &zero
		result := neighborcapture.Result{StartedAt: at, EndedAt: at,
			Batch:  topology.Batch{SchemaVersion: 1, BatchID: opts.BatchID, ProfileHash: identity.ProfileHash, ObservedAt: at, Complete: false, Observations: []topology.Observation{parsed.Observation}},
			Frames: []neighborcapture.FrameEvidence{{SHA256: parsed.SHA256, RawFrame: raw, SourceMAC: parsed.SourceMAC, ReceivedAt: at, SourceRowID: parsed.Observation.SourceRowID, Observation: parsed.Observation}},
			Stats:  neighborcapture.Stats{FramesRead: 1, BytesCopied: len(raw), WireBytesSeen: int64(len(raw)), Observations: 1, SocketAccounting: neighborcapture.SocketAccountingUnknown, SocketAccountReason: "reader_unavailable", StopReason: "frame_limit"}}
		// Explicitly synthetic socket metadata exercises artifact/API boundaries.
		// Actual kernel measurements are tested separately in the isolated veth lab.
		if accountingState != "" {
			result.Stats.Kernel = &neighborcapture.KernelStats{SchemaVersion: 1, State: accountingState, CounterBits: 32,
				WindowStartedAt: at.Add(-time.Millisecond), WindowEndedAt: at.Add(time.Millisecond), ReceiveBufferBytes: 4096}
			if accountingState == "measured" {
				received, dropped := uint64(13), uint64(12)
				result.Stats.Kernel.Received, result.Stats.Kernel.Dropped = &received, &dropped
			} else {
				result.Stats.Kernel.Reason = "packet_statistics_unsupported"
			}
		}
		return result
	}
	spoolOptions := neighbordelivery.SpoolOptions{Directory: filepath.Join(dir, "spool"), Identity: identity, MaxRecords: 10, MaxBytes: 2 << 20}
	spool, err := neighbordelivery.OpenSpool(spoolOptions)
	if err != nil {
		t.Fatal("initialize protected original spool", err)
	}
	defer func() {
		if err := spool.Close(); err != nil {
			t.Error(err)
		}
	}()
	record, err := spool.Enqueue(opts, makeResult())
	if err != nil {
		t.Fatal("durably publish original capture", err)
	}
	if !bytes.Contains(record.OriginalCapture, []byte(`"kernel"`)) || bytes.Contains(record.WirePayload, []byte(`"kernel"`)) {
		t.Fatal("local socket metadata absent from original or leaked into normalized wire contract")
	}
	sender, err := neighbordelivery.NewSender(neighbordelivery.Destination{Origin: api.URL, CredentialFile: credential, CAFile: ca, TimeoutSeconds: 5}, identity)
	if err != nil {
		t.Fatal("initialize protected HTTPS sender", err)
	}
	defer sender.Close()
	if _, err = sender.Send(ctx, record); !errors.Is(err, neighbordelivery.ErrUnconfirmed) {
		t.Fatal("lost reply falsely acknowledged", err)
	}
	if err = spool.Close(); err != nil {
		t.Fatal(err)
	}
	spool, err = neighbordelivery.OpenSpool(spoolOptions)
	if err != nil {
		t.Fatal("restart", err)
	}
	pending, err := spool.Pending(10)
	if err != nil || len(pending) != 1 || !bytes.Equal(pending[0].WirePayload, record.WirePayload) || !bytes.Equal(pending[0].OriginalCapture, record.OriginalCapture) || pending[0].OriginalSHA256 != record.OriginalSHA256 {
		t.Fatal("restart lost or changed original", err)
	}
	mode.Store(2)
	if _, err = sender.Send(ctx, pending[0]); !errors.Is(err, neighbordelivery.ErrReceipt) {
		t.Fatal("malformed receipt falsely acknowledged", err)
	}
	mode.Store(0)
	current := call(requester, "GET", base+"/connectors/"+connectorID, nil, 0, 200)
	rotated := call(requester, "POST", base+"/connectors/"+connectorID+"/rotate-credential", Object{}, Num(current, "version"), 200)
	if _, err = sender.Send(ctx, record); err == nil {
		t.Fatal("obsolete credential accepted")
	}
	if err = os.WriteFile(credential, []byte(Str(rotated, "credential_token")), 0600); err != nil {
		t.Fatal(err)
	}
	receipt, err := sender.Send(ctx, record)
	if err != nil {
		t.Fatal("current credential exact retry", err)
	}
	if err = spool.Acknowledge(record.BatchID, receipt); err != nil {
		t.Fatal(err)
	}
	again, err := sender.Send(ctx, record)
	if err != nil || !bytes.Equal(again, receipt) {
		t.Fatal("exact server retry changed receipt", err)
	}
	stats, err := spool.Stats()
	if err != nil || stats.Acknowledged != 1 || stats.Pending != 0 || stats.Records != 1 || !stats.OriginalsRetained {
		t.Fatal("durable receipt/original status", err, stats)
	}
	if stats.KernelAccounting.MeasuredRecords != 1 || stats.KernelAccounting.MeasuredSocketReceived != 13 || stats.KernelAccounting.MeasuredSocketDropped != 12 || stats.KernelAccounting.LegacyUnknownRecords != 0 {
		t.Fatal("acknowledged original socket sample not retained in actual local status", stats.KernelAccounting)
	}
	original := call(requester, "GET", base+"/topology/batches/"+record.BatchID, nil, 0, 200)
	if original["complete"] != false || Str(original, "payload_hash") != record.WireSHA256 || Num(original, "item_count") != 1 {
		t.Fatal("actual retained original binding")
	}
	graph := call(requester, "GET", base+"/topology/graph?limit=50", nil, 0, 200)
	if Num(graph, "total") != 1 || topologyItems(t, graph, "links")[0]["complete"] != false {
		t.Fatal("passive evidence changed completeness")
	}
	// A changed lifetime has new original bytes but must update the same typed
	// neighbor row. A TTL-zero withdrawal cannot leave a duplicate fresh edge.
	opts.BatchID = ID()
	frameTTL = 0
	accountingState = "" // legacy originals remain unknown, not zero-loss samples
	withdrawal, err := spool.Enqueue(opts, makeResult())
	if err != nil {
		t.Fatal("durably retain changed lifetime", err)
	}
	status, err := sender.Deliver(ctx, spool, 10)
	if err != nil || status.Confirmed != 1 {
		t.Fatal("admit actual changed lifetime", err)
	}
	graph = call(requester, "GET", base+"/topology/graph?limit=50", nil, 0, 200)
	links := topologyItems(t, graph, "links")
	if Num(graph, "total") != 1 || len(links) != 1 || Num(links[0], "ttl_seconds") != 0 || Str(links[0], "freshness") != "stale" || Str(Object(topology.Object(links[0]["evidence"])), "batch_id") != withdrawal.BatchID {
		t.Fatal("changed packet produced duplicate or fresh withdrawn adjacency")
	}
	stats, err = spool.Stats()
	if err != nil || stats.Acknowledged != 2 || stats.Records != 2 || stats.Pending != 0 {
		t.Fatal("changed packet originals/receipts not retained", err)
	}
	if stats.KernelAccounting.MeasuredRecords != 1 || stats.KernelAccounting.LegacyUnknownRecords != 1 || stats.KernelAccounting.MeasuredSocketDropped != 12 {
		t.Fatal("legacy unknown original changed retained measured totals", stats.KernelAccounting)
	}
	opts.BatchID = ID()
	frameTTL = 120
	accountingState = "unsupported"
	second, err := spool.Enqueue(opts, makeResult())
	if err != nil {
		t.Fatal(err)
	}
	call(reviewer, "POST", base+"/topology/profiles/"+identity.ProfileID+"/revoke", Object{"reason": "Synthetic current-authority revocation"}, identity.ProfileVersion, 200)
	if _, err = sender.Deliver(ctx, spool, 10); err == nil {
		t.Fatal("revoked profile delivered")
	}
	if _, err = sender.Send(ctx, record); err == nil {
		t.Fatal("revoked profile exact retry accepted")
	}
	pending, err = spool.Pending(10)
	if err != nil || len(pending) != 1 || pending[0].BatchID != second.BatchID || !bytes.Equal(pending[0].WirePayload, second.WirePayload) {
		t.Fatal("revoked pending changed", err)
	}
	stats, err = spool.Stats()
	if err != nil || stats.KernelAccounting.UnsupportedRecords != 1 || stats.KernelAccounting.MeasuredRecords != 1 || stats.KernelAccounting.LegacyUnknownRecords != 1 || stats.KernelAccounting.UnavailableRecords != 0 || stats.KernelAccounting.MeasuredSocketReceived != 13 || stats.KernelAccounting.MeasuredSocketDropped != 12 {
		t.Fatal("mixed pending/acknowledged measured and unknown original status changed", err, stats.KernelAccounting)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		count, e := tx.topologyCount(ctx, "topology_neighbor_batches", connectorID)
		if e != nil {
			return e
		}
		if count != 2 {
			t.Fatal("retry/revocation duplicate persistence", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	hashesMu.Lock()
	defer hashesMu.Unlock()
	if len(hashes) < 6 {
		t.Fatal("actual HTTP attempts not exercised")
	}
	for _, hash := range hashes[:5] {
		if hash != record.WireSHA256 {
			t.Fatal("retained retry wire changed")
		}
	}
	t.Log("synthetic Ethernet/socket metadata -> exact mixed-version private originals/restart/status -> actual HTTPS current credential/profile -> unchanged normalized SQL/API graph; malformed/lost receipts unacknowledged; originals retained; actual kernel measurements separately qualified")
}
