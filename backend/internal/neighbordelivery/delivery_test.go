package neighbordelivery

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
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

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/topology"
)

func scratch(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/var/tmp", "noc-neighbor-delivery-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func fixtureIdentity(origin string) Identity {
	i := Identity{WorkspaceID: "10000000-0000-4000-8000-000000000001", ProfileID: "20000000-0000-4000-8000-000000000001", ProfileVersion: 2, Origin: origin,
		Profile: topology.Definition{SchemaVersion: 1, ConnectorID: "30000000-0000-4000-8000-000000000001", ObserverAssetID: "40000000-0000-4000-8000-000000000001", Site: "Lab", LocalChassis: []topology.Identity{{Kind: "local", Value: "explicit-observer"}}, Protocols: []string{"lldp"}, FreshnessSeconds: 300, MaxObservationAgeSeconds: 86400},
		Binding: neighborcapture.Binding{InterfaceName: "fixture0", LocalChassis: topology.Identity{Kind: "local", Value: "explicit-observer"}, LocalPort: topology.Identity{Kind: "interface_name", Value: "explicit-port"}}}
	raw, _ := json.Marshal(topology.Object(i.Profile))
	i.ProfileHash = evidence.Hash(raw)
	return i
}

func rawFrame(index, size int) []byte {
	frame := []byte{1, 0x80, 0xc2, 0, 0, 0x0e, 2, 0, 0, 0, byte(index >> 8), byte(index), 0x88, 0xcc}
	for _, tlv := range []struct {
		typ   uint16
		value []byte
	}{{1, append([]byte{7}, []byte(fmt.Sprintf("peer-%d", index))...)}, {2, append([]byte{5}, []byte("Ethernet2")...)}, {3, []byte{0, 120}}, {0, nil}} {
		header := make([]byte, 2)
		binary.BigEndian.PutUint16(header, tlv.typ<<9|uint16(len(tlv.value)))
		frame = append(frame, header...)
		frame = append(frame, tlv.value...)
	}
	if size > len(frame) {
		frame = append(frame, make([]byte, size-len(frame))...)
	}
	return frame
}

func fixtureResult(t *testing.T, identity Identity, id string, frames, padding int) (neighborcapture.Options, neighborcapture.Result) {
	t.Helper()
	o := neighborcapture.Options{Profile: identity.Profile, ProfileHash: identity.ProfileHash, BatchID: id, Binding: identity.Binding, Duration: time.Second, MaxFrames: 100, MaxBytes: neighborcapture.MaxCaptureBytes, MaxFrameBytes: neighborcapture.MaxEthernetFrameBytes}
	end := time.Now().UTC()
	received := end.Add(-100 * time.Millisecond)
	r := neighborcapture.Result{StartedAt: end.Add(-500 * time.Millisecond), EndedAt: end, Frames: []neighborcapture.FrameEvidence{}, Batch: topology.Batch{SchemaVersion: 1, BatchID: id, ProfileHash: identity.ProfileHash, ObservedAt: end, Complete: false, Observations: []topology.Observation{}}, Stats: neighborcapture.Stats{SocketAccounting: neighborcapture.SocketAccountingUnknown, SocketAccountReason: "reader_unavailable", StopReason: "duration"}}
	for n := 0; n < frames; n++ {
		raw := rawFrame(n+1, padding)
		p, err := neighborcapture.Parse(raw, identity.Binding)
		if err != nil {
			t.Fatal(err)
		}
		p.Observation.SourceRowID = neighborcapture.RowID(identity.Profile.ObserverAssetID, p.Observation)
		age := 1
		p.Observation.AgeSeconds = &age
		r.Frames = append(r.Frames, neighborcapture.FrameEvidence{RawFrame: raw, SHA256: p.SHA256, SourceMAC: p.SourceMAC, ReceivedAt: received, HoldDelayNanoseconds: int64(100 * time.Millisecond), SourceRowID: p.Observation.SourceRowID, Observation: p.Observation})
		r.Batch.Observations = append(r.Batch.Observations, p.Observation)
		r.Stats.FramesRead++
		r.Stats.Observations++
		r.Stats.BytesCopied += len(raw)
		r.Stats.WireBytesSeen += int64(len(raw))
	}
	if err := r.Validate(o); err != nil {
		t.Fatal(err)
	}
	return o, r
}

func openFixtureSpool(t *testing.T, identity Identity, maxRecords int, maxBytes int64) (*Spool, SpoolOptions) {
	t.Helper()
	opts := SpoolOptions{Directory: filepath.Join(scratch(t), "spool"), Identity: identity, MaxRecords: maxRecords, MaxBytes: maxBytes}
	s, err := OpenSpool(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, opts
}

func tlsDestination(t *testing.T, server *httptest.Server) Destination {
	t.Helper()
	dir := scratch(t)
	credential := filepath.Join(dir, "credential")
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(credential, []byte("fixture-only-protected-credential-123456\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	return Destination{Origin: server.URL, CredentialFile: credential, CAFile: ca, TimeoutSeconds: 2}
}

func writeReceipt(w http.ResponseWriter, wire []byte) {
	var b topology.Batch
	_ = json.Unmarshal(wire, &b)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(Receipt{BatchID: b.BatchID, ReceivedAt: time.Now().UTC(), AcceptedCount: len(b.Observations), ProfileHash: b.ProfileHash, PayloadHash: evidence.Hash(wire)})
}

func TestHTTPSLostReceiptRestartExactRetryAndOriginalArchive(t *testing.T) {
	var mu sync.Mutex
	var original []byte
	var attempts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, err := io.ReadAll(io.LimitReader(r.Body, MaxWireBytes+1))
		if err != nil {
			t.Error(err)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/v1/ingest/30000000-0000-4000-8000-000000000001/neighbors" || r.Header.Get("Authorization") != "Bearer fixture-only-protected-credential-123456" {
			t.Error("wrong authorized wire destination")
		}
		mu.Lock()
		if original == nil {
			original = append([]byte(nil), wire...)
		} else if !bytes.Equal(original, wire) {
			t.Error("restart re-encoded exact wire batch")
		}
		mu.Unlock()
		if attempts.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		writeReceipt(w, wire)
	}))
	defer server.Close()
	identity := fixtureIdentity(server.URL)
	s, opts := openFixtureSpool(t, identity, 20, 8<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000001", 2, 128)
	record, err := s.Enqueue(o, r)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(opts.Directory, record.BatchID+".record"))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := NewSender(tlsDestination(t, server), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	status, err := sender.Deliver(context.Background(), s, 10)
	if !errors.Is(err, ErrUnconfirmed) || status.Confirmed != 0 || status.Pending != 1 {
		t.Fatal("ambiguous response erased pending original", status, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenSpool(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	status, err = sender.Deliver(context.Background(), s, 10)
	if err != nil || status.Confirmed != 1 || status.Pending != 0 || status.LastHTTPStatus != 202 {
		t.Fatal("exact retained retry failed", status, err)
	}
	after, err := os.ReadFile(filepath.Join(opts.Directory, record.BatchID+".record"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("acknowledgement rewrote/deleted immutable original", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenSpool(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stats, err := s.Stats()
	if err != nil || stats.Pending != 0 || stats.Acknowledged != 1 || stats.Records != 1 || !stats.OriginalsRetained {
		t.Fatal("archive was not durable through restart", stats, err)
	}
}

func TestMalformedReceiptsNeverAcknowledgeAndHTTPStatusRemainsVisible(t *testing.T) {
	var mode atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, _ := io.ReadAll(r.Body)
		var batch topology.Batch
		_ = json.Unmarshal(wire, &batch)
		if mode.Load() == 1 {
			w.WriteHeader(403)
			_, _ = io.WriteString(w, "secret external response must not be logged")
			return
		}
		receipt := map[string]any{"batch_id": batch.BatchID, "received_at": time.Now().UTC().Format(time.RFC3339Nano), "accepted_count": len(batch.Observations), "profile_hash": batch.ProfileHash, "payload_hash": evidence.Hash(wire)}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
		switch mode.Load() {
		case 2:
			receipt["batch_id"] = "50000000-0000-4000-8000-000000000099"
		case 3:
			receipt["accepted_count"] = 1
		case 4:
			receipt["profile_hash"] = strings.Repeat("a", 64)
		case 5:
			receipt["payload_hash"] = strings.Repeat("b", 64)
		case 6:
			delete(receipt, "accepted_count")
		case 7:
			receipt["accepted_count"] = nil
		case 8:
			receipt["extra"] = "untrusted"
		case 9:
			receipt["received_at"] = time.Now().Add(time.Hour).Format(time.RFC3339Nano)
		case 10:
			_, _ = io.WriteString(w, strings.Repeat("x", MaxReceiptBytes+1))
			return
		case 11:
			raw, _ := json.Marshal(receipt)
			_, _ = w.Write(append(raw, []byte("{}")...))
			return
		case 12:
			raw, _ := json.Marshal(receipt)
			_, _ = w.Write(append(raw[:len(raw)-1], []byte(`,"accepted_count":0}`)...))
			return
		case 13:
			receipt["accepted_count"] = 0.5
		}
		_ = json.NewEncoder(w).Encode(receipt)
	}))
	defer server.Close()
	identity := fixtureIdentity(server.URL)
	s, _ := openFixtureSpool(t, identity, 5, 2<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000002", 0, 0)
	if _, err := s.Enqueue(o, r); err != nil {
		t.Fatal(err)
	}
	sender, err := NewSender(tlsDestination(t, server), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	for n := int32(1); n <= 13; n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			mode.Store(n)
			status, err := sender.Deliver(context.Background(), s, 5)
			if err == nil || status.Pending != 1 || status.Confirmed != 0 {
				t.Fatal("nonbinding receipt erased data", status, err)
			}
			want := 202
			if n == 1 {
				want = 403
			}
			if status.LastHTTPStatus != want || strings.Contains(err.Error(), "secret") {
				t.Fatal("status classification lost or untrusted text leaked", status, err)
			}
		})
	}
	mode.Store(0)
	if status, err := sender.Deliver(context.Background(), s, 5); err != nil || status.Confirmed != 1 {
		t.Fatal("valid zero-observation receipt failed", status, err)
	}
}

func TestTLSRedirectTimeoutAndCredentialSecurity(t *testing.T) {
	var forwarded atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded.Add(1); w.WriteHeader(202) }))
	defer other.Close()
	var mode atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode.Load() == 1 {
			http.Redirect(w, r, other.URL, 307)
			return
		}
		if mode.Load() == 2 {
			time.Sleep(100 * time.Millisecond)
		}
		wire, _ := io.ReadAll(r.Body)
		writeReceipt(w, wire)
	}))
	defer server.Close()
	identity := fixtureIdentity(server.URL)
	s, _ := openFixtureSpool(t, identity, 10, 4<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000003", 1, 128)
	record, err := s.Enqueue(o, r)
	if err != nil {
		t.Fatal(err)
	}
	dest := tlsDestination(t, server)
	untrusted := dest
	untrusted.CAFile = ""
	sender, err := NewSender(untrusted, identity)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sender.Send(context.Background(), record); !errors.Is(err, ErrUnconfirmed) {
		t.Fatal("untrusted TLS accepted", err)
	}
	sender.Close()
	sender, err = NewSender(dest, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	mode.Store(1)
	if _, err = sender.Send(context.Background(), record); !errors.Is(err, ErrUnconfirmed) || forwarded.Load() != 0 {
		t.Fatal("redirect forwarded source credential", err)
	}
	mode.Store(2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err = sender.Send(ctx, record); !errors.Is(err, ErrUnconfirmed) {
		t.Fatal("timeout falsely acknowledged", err)
	}
	mode.Store(0)
	if err = os.Chmod(dest.CredentialFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = sender.Send(context.Background(), record); !errors.Is(err, ErrConfig) {
		t.Fatal("public credential read", err)
	}
	if err = os.Chmod(dest.CredentialFile, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dest.CredentialFile, []byte("protected-credential\nheader-injection-credential"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = sender.Send(context.Background(), record); !errors.Is(err, ErrConfig) {
		t.Fatal("credential header injection accepted", err)
	}
	if err = os.Remove(dest.CredentialFile); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(dest.CAFile, dest.CredentialFile); err != nil {
		t.Fatal(err)
	}
	if _, err = sender.Send(context.Background(), record); !errors.Is(err, ErrConfig) {
		t.Fatal("symlink credential read", err)
	}
	stats, err := s.Stats()
	if err != nil || stats.Pending != 1 || stats.Acknowledged != 0 {
		t.Fatal("failure path discarded original", stats, err)
	}
}

func TestSpoolSecurityQuotaLockReplacementAndRetainedAcknowledgedQuota(t *testing.T) {
	identity := fixtureIdentity("https://atlas.example")
	s, opts := openFixtureSpool(t, identity, 1, 2<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000004", 1, 128)
	record, err := s.Enqueue(o, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = OpenSpool(opts); !errors.Is(err, ErrConcurrent) {
		t.Fatal("same namespace admitted parallel writer", err)
	}
	receipt, _ := json.Marshal(Receipt{BatchID: record.BatchID, ReceivedAt: time.Now().UTC(), AcceptedCount: 1, ProfileHash: identity.ProfileHash, PayloadHash: record.WireSHA256})
	if err = s.Acknowledge(record.BatchID, receipt); err != nil {
		t.Fatal(err)
	}
	o2, r2 := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000005", 1, 128)
	if _, err = s.Enqueue(o2, r2); !errors.Is(err, ErrCapacity) {
		t.Fatal("acknowledged originals escaped retained quota", err)
	}
	if _, err = s.Enqueue(o, r); err != nil {
		t.Fatal("identical archived enqueue changed original", err)
	}
	lockPath := filepath.Join(opts.Directory, ".neighbor.lock")
	saved := filepath.Join(filepath.Dir(opts.Directory), "old.lock")
	if err = os.Rename(lockPath, saved); err != nil {
		t.Fatal(err)
	}
	marker, _ := os.ReadFile(saved)
	if err = os.WriteFile(lockPath, marker, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Stats(); !errors.Is(err, ErrIntegrity) {
		t.Fatal("replaced lock inode gained old writer authority", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(opts.Directory, "identity.json")); err != nil {
		t.Fatal(err)
	}
	if _, err = OpenSpool(opts); !errors.Is(err, ErrIntegrity) {
		t.Fatal("lost namespace identity silently reconstructed", err)
	}
}

func TestNearBoundRecordReopenExactBytesAndTamperRefusal(t *testing.T) {
	identity := fixtureIdentity("https://atlas.example")
	s, opts := openFixtureSpool(t, identity, 10, 8<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000006", 35, 9000)
	record, err := s.Enqueue(o, r)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(opts.Directory, record.BatchID+".record"))
	if err != nil || len(raw) < 500<<10 || len(raw) > MaxRecordBytes {
		t.Fatal("near-bound retained fixture not within intended supported budget", len(raw), err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenSpool(opts)
	if err != nil {
		t.Fatal("valid large original cannot reopen", err)
	}
	defer s.Close()
	queued, err := s.Pending(10)
	if err != nil || len(queued) != 1 || !bytes.Equal(queued[0].WirePayload, record.WirePayload) || !bytes.Equal(queued[0].OriginalCapture, record.OriginalCapture) {
		t.Fatal("large record was transformed on restart", err)
	}
	if _, err = s.Enqueue(o, r); err != nil {
		t.Fatal("valid supported near-bound retry failed", err)
	}
	if err = os.Chmod(filepath.Join(opts.Directory, record.BatchID+".record"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pending(10); !errors.Is(err, ErrIntegrity) {
		t.Fatal("unsafe original accepted", err)
	}
}

func TestConcurrentEnqueueExactIdentityAndOrphanFailClosed(t *testing.T) {
	identity := fixtureIdentity("https://atlas.example")
	s, opts := openFixtureSpool(t, identity, 10, 8<<20)
	o, r := fixtureResult(t, identity, "50000000-0000-4000-8000-000000000007", 1, 128)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Enqueue(o, r); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	stats, err := s.Stats()
	if err != nil || stats.Records != 1 || stats.Pending != 1 {
		t.Fatal("duplicate enqueue created multiple originals", stats, err)
	}
	if err = os.WriteFile(filepath.Join(opts.Directory, "orphan.partial"), []byte("retained uncertain bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pending(10); !errors.Is(err, ErrIntegrity) {
		t.Fatal("orphan was ignored or deleted", err)
	}
	if _, err = os.Stat(filepath.Join(opts.Directory, "orphan.partial")); err != nil {
		t.Fatal("orphan evidence removed", err)
	}
}

func TestLimitedPendingValidatesCompleteArchiveAndSortedCensus(t *testing.T) {
	for _, damage := range []string{"later-pending-original", "later-acknowledged-receipt", "orphan-receipt"} {
		t.Run(damage, func(t *testing.T) {
			identity := fixtureIdentity("https://atlas.example")
			s, opts := openFixtureSpool(t, identity, 10, 8<<20)
			for n := 8; n >= 1; n-- {
				id := fmt.Sprintf("60000000-0000-4000-8000-%012d", n)
				o, r := fixtureResult(t, identity, id, 1, 128)
				record, err := s.Enqueue(o, r)
				if err != nil {
					t.Fatal(err)
				}
				if n%2 == 0 {
					receipt, _ := json.Marshal(Receipt{BatchID: id, ReceivedAt: time.Now().UTC(), AcceptedCount: 1, ProfileHash: identity.ProfileHash, PayloadHash: record.WireSHA256})
					if err = s.Acknowledge(id, receipt); err != nil {
						t.Fatal(err)
					}
				}
			}
			pending, err := s.Pending(2)
			if err != nil || len(pending) != 2 || pending[0].BatchID != "60000000-0000-4000-8000-000000000001" || pending[1].BatchID != "60000000-0000-4000-8000-000000000003" {
				t.Fatal("limited pending lost stable batch ordering", err)
			}
			entries, err := os.ReadDir(opts.Directory)
			if err != nil {
				t.Fatal(err)
			}
			var retainedBytes int64
			for _, entry := range entries {
				info, err := entry.Info()
				if err != nil {
					t.Fatal(err)
				}
				retainedBytes += info.Size()
			}
			stats, err := s.Stats()
			if err != nil || stats.Records != 8 || stats.Pending != 4 || stats.Acknowledged != 4 || stats.RetainedBytes != retainedBytes {
				t.Fatal("limited read hid retained records or quota bytes", stats, retainedBytes, err)
			}
			var name string
			var damaged []byte
			switch damage {
			case "later-pending-original":
				name = "60000000-0000-4000-8000-000000000007.record"
				damaged = []byte("untrusted malformed retained original")
			case "later-acknowledged-receipt":
				name = "60000000-0000-4000-8000-000000000008.receipt"
				damaged = []byte("untrusted malformed retained receipt")
			case "orphan-receipt":
				name = "60000000-0000-4000-8000-000000000009.receipt"
				damaged = []byte("untrusted orphan receipt")
			}
			path := filepath.Join(opts.Directory, name)
			if err = os.WriteFile(path, damaged, 0600); err != nil {
				t.Fatal(err)
			}
			if records, err := s.Pending(2); !errors.Is(err, ErrIntegrity) || len(records) != 0 {
				t.Fatal("limited pending returned records from corrupt namespace", err)
			}
			if _, err := s.Stats(); !errors.Is(err, ErrIntegrity) {
				t.Fatal("inspection ignored late or orphan corruption", err)
			}
			if preserved, err := os.ReadFile(path); err != nil || !bytes.Equal(preserved, damaged) {
				t.Fatal("inspection removed corrupt evidence", err)
			}
		})
	}
}

func fixtureKernel(result neighborcapture.Result, state string, received, dropped uint64) *neighborcapture.KernelStats {
	k := &neighborcapture.KernelStats{SchemaVersion: 1, State: state, CounterBits: 32, WindowStartedAt: result.StartedAt, WindowEndedAt: result.EndedAt, ReceiveBufferBytes: 262144}
	switch state {
	case "measured":
		k.Received, k.Dropped = &received, &dropped
	case "unsupported":
		k.Reason = "packet_statistics_unsupported"
	case "unavailable":
		k.Reason = "packet_statistics_read_failed"
	}
	return k
}

func TestMixedKernelLegacyRestartExactRetryAndRetainedSummary(t *testing.T) {
	var attempts atomic.Int32
	var expectedMu sync.RWMutex
	expected := map[string][]byte{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		wire, err := io.ReadAll(request.Body)
		var batch topology.Batch
		decodeErr := json.Unmarshal(wire, &batch)
		expectedMu.RLock()
		expectedWire := expected[batch.BatchID]
		expectedMu.RUnlock()
		if err != nil || decodeErr != nil || !bytes.Equal(wire, expectedWire) || strings.Contains(string(wire), `"kernel"`) {
			t.Error("kernel summary changed existing normalized wire bytes", err)
		}
		if attempts.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		}
		writeReceipt(w, wire)
	}))
	defer server.Close()
	identity := fixtureIdentity(server.URL)
	s, opts := openFixtureSpool(t, identity, 10, 8<<20)
	originals := map[string][]byte{}
	for n, state := range []string{"legacy", "measured", "unsupported"} {
		id := fmt.Sprintf("70000000-0000-4000-8000-%012d", n+1)
		o, result := fixtureResult(t, identity, id, 1, 128)
		if state != "legacy" {
			// Drop and receive samples have independent uint32 wrap, so their
			// relationship is deliberately not inferred from numerical order.
			result.Stats.Kernel = fixtureKernel(result, state, 5, 9)
		}
		record, err := s.Enqueue(o, result)
		if err != nil {
			t.Fatal(err)
		}
		if state == "legacy" && bytes.Contains(record.OriginalCapture, []byte(`"kernel"`)) {
			t.Fatal("legacy original was rewritten with accounting")
		}
		expectedMu.Lock()
		expected[id] = append([]byte(nil), record.WirePayload...)
		expectedMu.Unlock()
		originals[id], err = os.ReadFile(filepath.Join(opts.Directory, id+".record"))
		if err != nil {
			t.Fatal(err)
		}
	}
	sender, err := NewSender(tlsDestination(t, server), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	if status, err := sender.Deliver(context.Background(), s, 10); !errors.Is(err, ErrUnconfirmed) || status.Confirmed != 0 || status.Pending != 3 {
		t.Fatal("ambiguous mixed delivery lost an original", status, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenSpool(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if status, err := sender.Deliver(context.Background(), s, 10); err != nil || status.Confirmed != 3 || status.Pending != 0 {
		t.Fatal("mixed originals could not retry exact bytes", status, err)
	}
	stats, err := s.Stats()
	k := stats.KernelAccounting
	if err != nil || stats.Acknowledged != 3 || k.Scope != "retained_local_captures" || k.CounterSemantics != "observed_uint32_modulo_socket_samples_may_wrap" || k.MeasuredRecords != 1 || k.UnsupportedRecords != 1 || k.LegacyUnknownRecords != 1 || k.UnavailableRecords != 0 || k.MeasuredSocketReceived != 5 || k.MeasuredSocketDropped != 9 {
		t.Fatal("retained accounting reclassified unknown or lost modulo samples", stats, err)
	}
	for id, before := range originals {
		after, err := os.ReadFile(filepath.Join(opts.Directory, id+".record"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("restart/ack changed exact legacy or kernel original", id, err)
		}
	}
	receipts := map[string][]byte{}
	for id := range originals {
		receipts[id], err = os.ReadFile(filepath.Join(opts.Directory, id+".receipt"))
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenSpool(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id, before := range receipts {
		after, err := os.ReadFile(filepath.Join(opts.Directory, id+".receipt"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("kernel status/restart changed exact receiver receipt", id, err)
		}
	}
	if restarted, err := s.Stats(); err != nil || restarted.KernelAccounting != k || restarted.Acknowledged != 3 {
		t.Fatal("acknowledged accounting was not durable", restarted, err)
	}
}

func TestKernelSummaryUsesUint64AndRetainedRecordQuota(t *testing.T) {
	identity := fixtureIdentity("https://atlas.example")
	s, _ := openFixtureSpool(t, identity, 25, 8<<20)
	const sample = uint64(1<<32 - 1)
	for n := 1; n <= 25; n++ {
		id := fmt.Sprintf("71000000-0000-4000-8000-%012d", n)
		o, result := fixtureResult(t, identity, id, 0, 0)
		result.Stats.Kernel = fixtureKernel(result, "measured", sample, sample)
		if _, err := s.Enqueue(o, result); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; n < 2; n++ {
		pending, err := s.Pending(1)
		if err != nil || len(pending) != 1 || pending[0].BatchID != "71000000-0000-4000-8000-000000000001" {
			t.Fatal("bounded pending prefix changed", err)
		}
		stats, err := s.Stats()
		if err != nil || stats.Records != 25 || stats.Pending != 25 || stats.KernelAccounting.MeasuredRecords != 25 || stats.KernelAccounting.MeasuredSocketReceived != 25*sample || stats.KernelAccounting.MeasuredSocketDropped != 25*sample {
			t.Fatal("summary overflowed uint32, hid later records or double counted rescan", stats, err)
		}
	}
	o, result := fixtureResult(t, identity, "71000000-0000-4000-8000-000000000026", 0, 0)
	result.Stats.Kernel = fixtureKernel(result, "measured", sample, sample)
	if _, err := s.Enqueue(o, result); !errors.Is(err, ErrCapacity) {
		t.Fatal("accounting increment bypassed retained record quota", err)
	}
}

func TestInvalidKernelOriginalEnqueueAndRecomputedHashTamperDenied(t *testing.T) {
	cases := map[string]func(*neighborcapture.KernelStats){
		"failed-unavailable-original": func(k *neighborcapture.KernelStats) {
			k.State = "unavailable"
			k.Received = nil
			k.Dropped = nil
			k.Reason = "packet_statistics_read_failed"
		},
		"missing-measured-counter": func(k *neighborcapture.KernelStats) { k.Dropped = nil },
		"uint32-overflow":          func(k *neighborcapture.KernelStats) { overflow := uint64(1 << 32); k.Received = &overflow },
		"unsupported-with-counters": func(k *neighborcapture.KernelStats) {
			k.State = "unsupported"
			k.Reason = "packet_statistics_unsupported"
		},
		"untrusted-reason": func(k *neighborcapture.KernelStats) { k.Reason = "untrusted secret external socket error" },
		"changed-window":   func(k *neighborcapture.KernelStats) { k.WindowEndedAt = k.WindowStartedAt.Add(time.Hour) },
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			identity := fixtureIdentity("https://atlas.example")
			s, opts := openFixtureSpool(t, identity, 10, 8<<20)
			o, result := fixtureResult(t, identity, "72000000-0000-4000-8000-000000000001", 1, 128)
			result.Stats.Kernel = fixtureKernel(result, "measured", 10, 2)
			record, err := s.Enqueue(o, result)
			if err != nil {
				t.Fatal(err)
			}
			damage(result.Stats.Kernel)
			if _, err := s.Enqueue(o, result); !errors.Is(err, ErrIntegrity) {
				t.Fatal("invalid accounting capture gained enqueue authority", err)
			}
			// Recompute all local hashes to prove the semantic original
			// validator, rather than only a stale digest, refuses this state.
			record.OriginalCapture, err = json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			record.OriginalSHA256 = evidence.Hash(record.OriginalCapture)
			raw, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(opts.Directory, record.BatchID+".record")
			if err = os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Stats(); !errors.Is(err, ErrIntegrity) {
				t.Fatal("recomputed hash bypassed accounting validation", err)
			}
			if pending, err := s.Pending(1); !errors.Is(err, ErrIntegrity) || len(pending) != 0 {
				t.Fatal("invalid accounting original reached delivery", err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			if reopened, err := OpenSpool(opts); !errors.Is(err, ErrIntegrity) {
				if reopened != nil {
					_ = reopened.Close()
				}
				t.Fatal("restart accepted semantically invalid accounting", err)
			}
			if preserved, err := os.ReadFile(path); err != nil || !bytes.Equal(preserved, raw) {
				t.Fatal("invalid original was erased during denial", err)
			}
		})
	}
}
