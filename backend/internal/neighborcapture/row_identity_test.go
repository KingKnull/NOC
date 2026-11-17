package neighborcapture

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"noc.local/platform/internal/topology"
)

func TestParserTypedRowIdentityStableAcrossTTLFieldsPaddingAndBatches(t *testing.T) {
	base := testLLDP(120)
	first, e := Parse(base, testBinding())
	if e != nil {
		t.Fatal(e)
	}
	changedFields := lldpPayload(append([]byte{7}, []byte("remote-device")...), append([]byte{5}, []byte("Eth0")...), 0)
	changedFields = append(append(changedFields[:len(changedFields)-2], lldpTLV(5, []byte("new-device-name"))...), 0, 0)
	changed := ethernet(changedFields, 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})
	for _, raw := range [][]byte{testLLDP(0), changed, append(base, 0, 0, 0)} {
		got, e := Parse(raw, testBinding())
		if e != nil || got.Observation.SourceRowID != first.Observation.SourceRowID || got.SHA256 == first.SHA256 {
			t.Fatal("mutable frame bytes created new adjacency", e, got)
		}
	}
	source := append([]byte{}, base...)
	source[11] = 2
	got, e := Parse(source, testBinding())
	if e != nil || got.Observation.SourceRowID != first.Observation.SourceRowID || got.SourceMAC == first.SourceMAC {
		t.Fatal("MAC-looking provenance became topology identity", e)
	}
	o := testOptions()
	o.MaxFrames = 1
	a := captureFixture(t, o, []fixturePacket{{raw: base}})
	o.BatchID = "30000000-0000-4000-8000-000000000002"
	b := captureFixture(t, o, []fixturePacket{{raw: changed}})
	if a.Batch.BatchID == b.Batch.BatchID || a.Batch.Observations[0].SourceRowID != b.Batch.Observations[0].SourceRowID || a.Frames[0].SHA256 == b.Frames[0].SHA256 || *b.Batch.Observations[0].TTLSeconds != 0 {
		t.Fatal("successive batches fail stable withdrawal projection", a, b)
	}
	for _, mutate := range []func(*topology.Observation){func(o *topology.Observation) { o.Protocol = "cdp" }, func(o *topology.Observation) { o.LocalChassis.Value = "different-local" }, func(o *topology.Observation) { o.LocalPort.Value = "different-local-port" }, func(o *topology.Observation) { o.RemoteChassis.Value = "different-remote" }, func(o *topology.Observation) { o.RemotePort.Value = "different-remote-port" }, func(o *topology.Observation) { o.RemotePort.Kind = "local" }} {
		o := first.Observation
		mutate(&o)
		if sourceRowID(o) == first.Observation.SourceRowID {
			t.Fatal("exact typed endpoint/protocol change collided", o)
		}
	}
	o2 := first.Observation
	ttl, age := 0, 300
	o2.TTLSeconds = &ttl
	o2.AgeSeconds = &age
	if sourceRowID(o2) != first.Observation.SourceRowID {
		t.Fatal("timing changed typed row ID")
	}
}

type delayedFixtureReader struct {
	fixtureReader
	last time.Time
}

func (r *delayedFixtureReader) Read(ctx context.Context, deadline time.Time, buf []byte) (int, bool, error) {
	time.Sleep(time.Millisecond)
	n, out, e := r.fixtureReader.Read(ctx, deadline, buf)
	if e == nil {
		r.last = time.Now()
	}
	return n, out, e
}

func TestCaptureLatestTypedRowIncludesWithdrawalAndRepeatReceipt(t *testing.T) {
	first := testLLDP(120)
	withdrawal := testLLDP(0)
	fields := lldpPayload(append([]byte{7}, []byte("remote-device")...), append([]byte{5}, []byte("Eth0")...), 120)
	fields = append(append(fields[:len(fields)-2], lldpTLV(5, []byte("renamed"))...), 0, 0)
	middle := ethernet(fields, 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})
	o := testOptions()
	o.Duration = time.Second
	o.MaxFrames = 4
	reader := &delayedFixtureReader{fixtureReader: fixtureReader{packets: []fixturePacket{{raw: first}, {raw: middle}, {raw: withdrawal}, {raw: withdrawal}}}}
	r, e := captureWithReader(context.Background(), o, reader)
	if e != nil || r.Validate(o) != nil {
		t.Fatal(e)
	}
	if len(r.Frames) != 1 || r.Stats.Observations != 1 || r.Stats.CollapsedRows != 2 || r.Stats.Duplicates != 1 || r.Stats.FramesRead != 4 || !bytes.Equal(r.Frames[0].RawFrame, withdrawal) || *r.Batch.Observations[0].TTLSeconds != 0 || r.Frames[0].ReceivedAt.Before(reader.last) {
		t.Fatalf("latest original/receipt/withdrawal/counters differ: %+v %+v", r.Frames, r.Stats)
	}
	report := topology.Report{Observation: r.Batch.Observations[0], ObservedAt: r.Batch.ObservedAt, FreshnessSeconds: 120}
	if topology.Freshness(report, r.EndedAt) != "stale" {
		t.Fatal("selected withdrawal was not immediately stale")
	}
}

func TestCaptureExplicitObserverNamespacesAmbiguousTypedAliases(t *testing.T) {
	frame := testLLDP(120)
	first := testOptions()
	first.MaxFrames = 1
	second := testOptions()
	second.MaxFrames = 1
	second.Profile.ObserverAssetID = "20000000-0000-4000-8000-000000000002"
	raw, _ := json.Marshal(topology.Object(second.Profile))
	second.ProfileHash = Hash(raw)
	a := captureFixture(t, first, []fixturePacket{{raw: frame}})
	b := captureFixture(t, second, []fixturePacket{{raw: frame}})
	x, y := a.Batch.Observations[0], b.Batch.Observations[0]
	if x.SourceRowID == y.SourceRowID || len(x.SourceRowID) > 128 || x.LocalChassis != y.LocalChassis || x.LocalPort != y.LocalPort || a.Frames[0].SHA256 != b.Frames[0].SHA256 || x.SourceRowID != RowID(first.Profile.ObserverAssetID, x) || y.SourceRowID != RowID(second.Profile.ObserverAssetID, y) {
		t.Fatal("explicit observers with same aliases collided", x, y)
	}
	bad := cloneResult(t, a)
	bad.Frames[0].SourceRowID = y.SourceRowID
	bad.Frames[0].Observation.SourceRowID = y.SourceRowID
	bad.Batch.Observations[0].SourceRowID = y.SourceRowID
	if bad.Validate(first) == nil {
		t.Fatal("cross-observer original provenance accepted")
	}
}
