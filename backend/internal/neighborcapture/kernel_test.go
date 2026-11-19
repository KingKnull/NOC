package neighborcapture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"
)

func testKernel(r Result) KernelStats {
	received, dropped := uint64(1), uint64(0)
	return KernelStats{SchemaVersion: 1, State: "measured", CounterBits: 32, Received: &received, Dropped: &dropped, WindowStartedAt: r.StartedAt, WindowEndedAt: r.EndedAt, ReceiveBufferBytes: 262144}
}

type combinedAccountingFixtureReader struct {
	*fixtureReader
	accountingCalls int
	legacyCalls     int
}

func (r *combinedAccountingFixtureReader) Accounting() (KernelStats, error) {
	r.accountingCalls++
	received, dropped := uint64(19), uint64(7)
	return KernelStats{SchemaVersion: 1, State: "measured", CounterBits: 32, Received: &received, Dropped: &dropped,
		WindowStartedAt: time.Now().Add(-100 * time.Millisecond), WindowEndedAt: time.Now().Add(100 * time.Millisecond), ReceiveBufferBytes: 4096}, nil
}

func (r *combinedAccountingFixtureReader) PacketSocketStats() (uint64, uint64, error) {
	r.legacyCalls++
	return 19, 7, nil
}

func TestCombinedAccountingUsesOneResetOnReadSampleForBothSchemas(t *testing.T) {
	o := testOptions()
	o.MaxFrames = 1
	reader := &combinedAccountingFixtureReader{fixtureReader: &fixtureReader{packets: []fixturePacket{{raw: testLLDP(120)}}}}
	result, err := captureWithReader(context.Background(), o, reader)
	if err != nil {
		t.Fatal(err)
	}
	if reader.accountingCalls != 1 || reader.legacyCalls != 0 {
		t.Fatalf("reset-on-read socket accounting was sampled more than once: kernel=%d legacy=%d", reader.accountingCalls, reader.legacyCalls)
	}
	if result.Stats.Kernel == nil || result.Stats.Kernel.State != "measured" || result.Stats.SocketAccounting != SocketAccountingMeasured || result.Stats.SocketPackets == nil || result.Stats.SocketDrops == nil || *result.Stats.SocketPackets != 19 || *result.Stats.SocketDrops != 7 {
		t.Fatalf("compatibility fields differ from the one kernel sample: %+v", result.Stats)
	}
}

func TestKernelLegacyUnknownAndExactBatchCompatibility(t *testing.T) {
	o := testOptions()
	o.MaxFrames = 1
	r := captureFixture(t, o, []fixturePacket{{raw: testLLDP(120)}})
	legacy, _ := json.Marshal(r)
	if bytes.Contains(legacy, []byte(`"kernel"`)) {
		t.Fatal("legacy unknown fabricated a kernel sample")
	}
	before, _ := json.Marshal(r.Batch)
	k := testKernel(r)
	r.Stats.Kernel = &k
	if err := r.Validate(o); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r.Batch)
	if !bytes.Equal(before, after) {
		t.Fatal("kernel accounting changed exact outbound batch bytes")
	}
	restarted := cloneResult(t, r)
	if restarted.Validate(o) != nil {
		t.Fatal("kernel sample did not round trip")
	}
	// Modulo observations have no total ordering with independently wrapping
	// counters or frames processed. These values must not become exact loss.
	*r.Stats.Kernel.Received = 0
	*r.Stats.Kernel.Dropped = math.MaxUint32
	if err := r.Validate(o); err != nil {
		t.Fatal("independent uint32 wrap observations rejected", err)
	}
	unknown := k
	unknown.State = "unsupported"
	unknown.Received = nil
	unknown.Dropped = nil
	unknown.Reason = "packet_statistics_unsupported"
	r.Stats.Kernel = &unknown
	if err := r.Validate(o); err != nil {
		t.Fatal("explicit unsupported sample rejected", err)
	}
	raw, _ := json.Marshal(unknown)
	if bytes.Contains(raw, []byte(`"received"`)) || bytes.Contains(raw, []byte(`"dropped"`)) {
		t.Fatal("unknown accounting encoded invented zeros")
	}
}

func TestKernelTamperedBoundsStatesAndFailureDenial(t *testing.T) {
	o := testOptions()
	o.MaxFrames = 1
	baseline := captureFixture(t, o, []fixturePacket{{raw: testLLDP(120)}})
	k := testKernel(baseline)
	baseline.Stats.Kernel = &k
	cases := map[string]func(*KernelStats){
		"schema": func(k *KernelStats) { k.SchemaVersion = 2 }, "width": func(k *KernelStats) { k.CounterBits = 64 }, "state": func(k *KernelStats) { k.State = "unknown" }, "missing_received": func(k *KernelStats) { k.Received = nil }, "missing_dropped": func(k *KernelStats) { k.Dropped = nil }, "oversized_received": func(k *KernelStats) { *k.Received = 1 << 32 }, "oversized_dropped": func(k *KernelStats) { *k.Dropped = 1 << 32 }, "measured_reason": func(k *KernelStats) { k.Reason = "ignored failure" },
		"zero_buffer": func(k *KernelStats) { k.ReceiveBufferBytes = 0 }, "negative_buffer": func(k *KernelStats) { k.ReceiveBufferBytes = -1 }, "buffer_bound": func(k *KernelStats) { k.ReceiveBufferBytes = (512 << 10) + 1 },
		"zero_start": func(k *KernelStats) { k.WindowStartedAt = time.Time{} }, "zero_end": func(k *KernelStats) { k.WindowEndedAt = time.Time{} }, "start_after": func(k *KernelStats) { k.WindowStartedAt = k.WindowStartedAt.Add(time.Nanosecond) }, "too_early": func(k *KernelStats) { k.WindowStartedAt = k.WindowStartedAt.Add(-time.Second - time.Nanosecond) }, "end_before": func(k *KernelStats) { k.WindowEndedAt = k.WindowEndedAt.Add(-time.Nanosecond) }, "end_too_late": func(k *KernelStats) { k.WindowEndedAt = k.WindowEndedAt.Add(time.Second + time.Nanosecond) },
		"unsupported_zero_invented": func(k *KernelStats) { k.State = "unsupported"; k.Reason = "packet_statistics_unsupported" }, "unsupported_bad_reason": func(k *KernelStats) {
			k.State = "unsupported"
			k.Received = nil
			k.Dropped = nil
			k.Reason = "ENOPROTOOPT"
		},
		"unavailable_as_success": func(k *KernelStats) {
			k.State = "unavailable"
			k.Received = nil
			k.Dropped = nil
			k.Reason = "packet_statistics_read_failed"
		}, "unavailable_length_as_success": func(k *KernelStats) {
			k.State = "unavailable"
			k.Received = nil
			k.Dropped = nil
			k.Reason = "packet_statistics_invalid_length"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := cloneResult(t, baseline)
			mutate(bad.Stats.Kernel)
			if bad.Validate(o) == nil {
				t.Fatal("tampered/failed kernel sample became successful original")
			}
		})
	}
}

type kernelAccountingFixtureReader struct {
	fixtureReader
	started              time.Time
	state, reason        string
	failure              error
	calls                int
	accountedBeforeClose bool
}

func (r *kernelAccountingFixtureReader) Accounting() (KernelStats, error) {
	r.calls++
	r.accountedBeforeClose = r.closed == 0
	k := KernelStats{SchemaVersion: 1, State: r.state, CounterBits: 32, WindowStartedAt: r.started, WindowEndedAt: time.Now().UTC(), ReceiveBufferBytes: 2304, Reason: r.reason}
	if r.state == "measured" {
		received, dropped := uint64(1), uint64(0)
		k.Received = &received
		k.Dropped = &dropped
	}
	return k, r.failure
}

func TestKernelFinalizationOccursBeforeCloseAndFailuresStayFailed(t *testing.T) {
	accountErr, readErr, closeErr := errors.New("fixture statistics failure"), errors.New("fixture receive failure"), errors.New("fixture close failure")
	for _, state := range []string{"measured", "unsupported", "unavailable"} {
		t.Run(state, func(t *testing.T) {
			o := testOptions()
			o.MaxFrames = 1
			reader := &kernelAccountingFixtureReader{fixtureReader: fixtureReader{packets: []fixturePacket{{raw: testLLDP(120)}}}, started: time.Now().UTC(), state: state}
			if state == "unsupported" {
				reader.reason = "packet_statistics_unsupported"
			}
			if state == "unavailable" {
				reader.reason = "packet_statistics_read_failed"
				reader.failure = accountErr
			}
			r, e := captureWithReader(context.Background(), o, reader)
			if reader.calls != 1 || reader.closed != 1 || !reader.accountedBeforeClose || r.Stats.Kernel == nil || r.Stats.Kernel.State != state {
				t.Fatal("statistics/close ordering or explicit state lost", e, r.Stats)
			}
			if state == "unavailable" {
				if !errors.Is(e, accountErr) || r.Stats.StopReason != "accounting_error" || r.Validate(o) == nil {
					t.Fatal("accounting error became success", e)
				}
			} else if e != nil || r.Validate(o) != nil {
				t.Fatal(e)
			}
		})
	}
	t.Run("joined_read_account_close", func(t *testing.T) {
		reader := &kernelAccountingFixtureReader{fixtureReader: fixtureReader{packets: []fixturePacket{{err: readErr}}, closeErr: closeErr}, started: time.Now().UTC(), state: "unavailable", reason: "packet_statistics_read_failed", failure: accountErr}
		r, e := captureWithReader(context.Background(), testOptions(), reader)
		if !errors.Is(e, readErr) || !errors.Is(e, accountErr) || !errors.Is(e, closeErr) || reader.calls != 1 || reader.closed != 1 || r.Validate(testOptions()) == nil {
			t.Fatal("joined failure context lost", e)
		}
	})
	t.Run("cancel_measured", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		reader := &kernelAccountingFixtureReader{started: time.Now().UTC(), state: "measured"}
		r, e := captureWithReader(ctx, testOptions(), reader)
		if !errors.Is(e, context.Canceled) || reader.calls != 1 || r.Stats.Kernel == nil || r.Stats.Kernel.State != "measured" || r.Validate(testOptions()) == nil {
			t.Fatal("cancellation omitted statistics or became success", e)
		}
	})
}
