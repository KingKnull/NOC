package neighborcapture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"noc.local/platform/internal/topology"
)

func testOptions() Options {
	p := topology.Definition{SchemaVersion: 1, ConnectorID: "10000000-0000-4000-8000-000000000001", ObserverAssetID: "20000000-0000-4000-8000-000000000001", Site: "capture-fixture", LocalChassis: []topology.Identity{testBinding().LocalChassis}, Protocols: []string{"lldp", "cdp"}, FreshnessSeconds: 120, MaxObservationAgeSeconds: 600}
	raw, _ := json.Marshal(topology.Object(p))
	return Options{Profile: p, ProfileHash: Hash(raw), BatchID: "30000000-0000-4000-8000-000000000001", Binding: testBinding(), Duration: 5 * time.Millisecond, MaxFrames: 200, MaxBytes: 1 << 20, MaxFrameBytes: MaxEthernetFrameBytes}
}

type fixturePacket struct {
	raw      []byte
	outgoing bool
	n        int
	err      error
}
type fixtureReader struct {
	packets    []fixturePacket
	at, closed int
	closeErr   error
}

type accountingFixtureReader struct {
	*fixtureReader
	packets, drops uint64
	statsErr       error
}

func (r *accountingFixtureReader) PacketSocketStats() (uint64, uint64, error) {
	return r.packets, r.drops, r.statsErr
}

func (r *fixtureReader) Read(ctx context.Context, deadline time.Time, buf []byte) (int, bool, error) {
	if r.at == len(r.packets) {
		select {
		case <-ctx.Done():
			return 0, false, ctx.Err()
		case <-time.After(time.Until(deadline)):
			return 0, false, errCaptureDeadline
		}
	}
	p := r.packets[r.at]
	r.at++
	copy(buf, p.raw)
	n := len(p.raw)
	if p.n != 0 {
		n = p.n
	}
	return n, p.outgoing, p.err
}
func (r *fixtureReader) Close() error { r.closed++; return r.closeErr }
func captureFixture(t *testing.T, o Options, packets []fixturePacket) Result {
	t.Helper()
	reader := &fixtureReader{packets: packets}
	r, e := captureWithReader(context.Background(), o, reader)
	if e != nil || reader.closed != 1 {
		t.Fatalf("capture error/close:%v %d", e, reader.closed)
	}
	if e = r.Validate(o); e != nil {
		t.Fatal(e)
	}
	return r
}

func TestOptionsExactMapHashAndProtectedLocalBinding(t *testing.T) {
	o := testOptions()
	if e := o.Validate(); e != nil {
		t.Fatal(e)
	}
	structRaw, _ := json.Marshal(o.Profile)
	if Hash(structRaw) == o.ProfileHash {
		t.Fatal("fixture no longer distinguishes struct order from API map order")
	}
	o.ProfileHash = Hash(structRaw)
	if e := o.Validate(); !errors.Is(e, ErrOptions) {
		t.Fatal("direct struct hash accepted", e)
	}
	cases := map[string]func(*Options){
		"hash": func(o *Options) { o.ProfileHash = "a" }, "batch": func(o *Options) { o.BatchID = "bad" }, "schema": func(o *Options) { o.Profile.SchemaVersion = 2 },
		"unapproved_local": func(o *Options) { o.Binding.LocalChassis.Value = "different" }, "chassis_interface": func(o *Options) { o.Binding.LocalChassis = topology.Identity{Kind: "interface_name", Value: "eth0"} },
		"negative_duration": func(o *Options) { o.Duration = -time.Second }, "short_duration": func(o *Options) { o.Duration = time.Microsecond }, "long_duration": func(o *Options) { o.Duration = MaxCaptureDuration + time.Nanosecond },
		"no_frames": func(o *Options) { o.MaxFrames = 0 }, "too_many_frames": func(o *Options) { o.MaxFrames = MaxCaptureFrames + 1 },
		"small_bytes": func(o *Options) { o.MaxBytes = 63 }, "large_bytes": func(o *Options) { o.MaxBytes = MaxCaptureBytes + 1 }, "small_frame": func(o *Options) { o.MaxFrameBytes = 63 }, "large_frame": func(o *Options) { o.MaxFrameBytes = MaxEthernetFrameBytes + 1 },
	}
	for _, name := range []string{"", ".", "..", "/sys/class/net/eth0", "has space", "eth0\n", "eth0:1", "back\\slash", "longinterfacename"} {
		name := name
		cases["interface:"+name] = func(o *Options) { o.Binding.InterfaceName = name }
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o := testOptions()
			mutate(&o)
			if e := o.Validate(); !errors.Is(e, ErrOptions) {
				t.Fatal("unsafe option accepted", e)
			}
		})
	}
}

func TestCaptureFiniteClassificationDuplicateAndLocalHoldAge(t *testing.T) {
	unsupported := testLLDP(120)
	unsupported[16] = 6
	ignored := testLLDP(120)
	ignored[0] = 2
	packets := []fixturePacket{{raw: testLLDP(0)}, {raw: testLLDP(0)}, {raw: testCDP(120)}, {raw: ignored}, {raw: unsupported}, {raw: []byte{1, 2}}, {raw: testLLDP(1), outgoing: true}, {raw: testLLDP(1), n: MaxEthernetFrameBytes + 1}}
	r := captureFixture(t, testOptions(), packets)
	s := r.Stats
	if s.FramesRead != 8 || s.Observations != 2 || s.Duplicates != 1 || s.Ignored != 1 || s.Unsupported != 1 || s.Malformed != 1 || s.Outgoing != 1 || s.TruncatedFrames != 1 || s.StopReason != "duration" {
		t.Fatal(s)
	}
	for i, f := range r.Frames {
		if f.HoldDelayNanoseconds <= 0 || *f.Observation.AgeSeconds != ceilSeconds(time.Duration(f.HoldDelayNanoseconds)) || f.ReceivedAt.After(r.EndedAt) || !r.Batch.ObservedAt.Equal(r.EndedAt) || r.Batch.Complete {
			t.Fatal("local measured delay lost", i, f)
		}
	}
	if *r.Frames[0].Observation.TTLSeconds != 0 {
		t.Fatal("TTL zero withdrawal lost")
	}
	// Buffer reuse never overwrites retained originals.
	if !bytes.Equal(r.Frames[0].RawFrame, testLLDP(0)) || r.Frames[0].SHA256 != Hash(testLLDP(0)) {
		t.Fatal("retained bytes alias receive buffer")
	}
}

func TestCaptureRecordsSocketAccountingStatesAndZeroIsMeasured(t *testing.T) {
	cases := []struct {
		name, state, reason string
		packets, drops      uint64
		statsErr            error
		wantPackets         bool
	}{
		{name: "measured_zero", state: SocketAccountingMeasured, packets: 0, drops: 0, wantPackets: true},
		{name: "measured_counts", state: SocketAccountingMeasured, packets: 19, drops: 7, wantPackets: true},
		{name: "unsupported", state: SocketAccountingUnsupported, reason: "kernel_option_unsupported", statsErr: errPacketStatsUnsupported},
		{name: "query_failure", state: SocketAccountingUnknown, reason: "counter_query_failed", statsErr: errors.New("private syscall detail")},
		{name: "invalid_response", state: SocketAccountingUnknown, reason: "counter_response_invalid", statsErr: errPacketStatsInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := testOptions()
			reader := &accountingFixtureReader{fixtureReader: &fixtureReader{packets: []fixturePacket{{raw: testLLDP(120)}}}, packets: tc.packets, drops: tc.drops, statsErr: tc.statsErr}
			result, err := captureWithReader(context.Background(), o, reader)
			if err != nil {
				t.Fatal(err)
			}
			if result.Stats.SocketAccounting != tc.state || result.Stats.SocketAccountReason != tc.reason || reader.closed != 1 {
				t.Fatalf("socket accounting state/close differs: %+v closed=%d", result.Stats, reader.closed)
			}
			if tc.wantPackets {
				if result.Stats.SocketPackets == nil || result.Stats.SocketDrops == nil || *result.Stats.SocketPackets != tc.packets || *result.Stats.SocketDrops != tc.drops {
					t.Fatalf("socket counters differ: %+v", result.Stats)
				}
			} else if result.Stats.SocketPackets != nil || result.Stats.SocketDrops != nil {
				t.Fatalf("unavailable counters became numeric: %+v", result.Stats)
			}
			if err := result.Validate(o); err != nil {
				t.Fatal("valid accounting state rejected", err)
			}
		})
	}
}

func TestCaptureProtocolFilterAndAllFiniteLimits(t *testing.T) {
	t.Run("selected_protocol", func(t *testing.T) {
		o := testOptions()
		o.Profile.Protocols = []string{"lldp"}
		raw, _ := json.Marshal(topology.Object(o.Profile))
		o.ProfileHash = Hash(raw)
		r := captureFixture(t, o, []fixturePacket{{raw: testCDP(1)}, {raw: testLLDP(1)}})
		if r.Stats.Ignored != 1 || len(r.Frames) != 1 || r.Frames[0].Observation.Protocol != "lldp" {
			t.Fatal(r)
		}
	})
	t.Run("frame_limit_includes_malformed", func(t *testing.T) {
		o := testOptions()
		o.MaxFrames = 2
		r := captureFixture(t, o, []fixturePacket{{raw: []byte{1}}, {raw: []byte{2}}, {raw: testLLDP(1)}})
		if r.Stats.StopReason != "frame_limit" || len(r.Frames) != 0 || r.Stats.Malformed != 2 {
			t.Fatal(r)
		}
	})
	t.Run("byte_limit_bounds_copy", func(t *testing.T) {
		o := testOptions()
		o.MaxBytes = 70
		r := captureFixture(t, o, []fixturePacket{{raw: testLLDP(1)}, {raw: testLLDP(2)}})
		if r.Stats.StopReason != "byte_limit" || r.Stats.BytesCopied != 70 || r.Stats.WireBytesSeen != 128 || r.Stats.TruncatedFrames != 1 || len(r.Frames) != 1 {
			t.Fatal(r)
		}
	})
	t.Run("frame_size_truncation", func(t *testing.T) {
		o := testOptions()
		o.MaxFrameBytes = 64
		o.MaxFrames = 1
		raw := append(testLLDP(1), 0)
		r := captureFixture(t, o, []fixturePacket{{raw: raw}})
		if r.Stats.TruncatedFrames != 1 || r.Stats.BytesCopied != 64 || r.Stats.WireBytesSeen != 65 || len(r.Frames) != 0 {
			t.Fatal(r)
		}
	})
	t.Run("observation_limit", func(t *testing.T) {
		o := testOptions()
		o.Duration = time.Second
		packets := []fixturePacket{}
		for i := 0; i < 101; i++ {
			packets = append(packets, fixturePacket{raw: ethernet(lldpPayload([]byte{7, 'r'}, append([]byte{5}, []byte(strconv.Itoa(i))...), 120), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})})
		}
		r := captureFixture(t, o, packets)
		if r.Stats.StopReason != "observation_limit" || len(r.Frames) != 100 || r.Stats.FramesRead != 100 {
			t.Fatal(r)
		}
	})
}

func TestCaptureContextReadCloseErrorsRemainErrors(t *testing.T) {
	sentinel := errors.New("fixture receive failure")
	closeErr := errors.New("fixture close failure")
	for name, reader := range map[string]*fixtureReader{"read": {packets: []fixturePacket{{err: sentinel}}, closeErr: closeErr}, "close": {packets: []fixturePacket{{raw: testLLDP(1)}}, closeErr: closeErr}, "negative_length": {packets: []fixturePacket{{n: -1}}}} {
		t.Run(name, func(t *testing.T) {
			r, e := captureWithReader(context.Background(), testOptions(), reader)
			if e == nil || reader.closed != 1 {
				t.Fatal("failure swallowed", e, reader.closed)
			}
			if name == "read" && (!errors.Is(e, sentinel) || !errors.Is(e, closeErr)) {
				t.Fatal("joined errors lost", e)
			}
			if r.Validate(testOptions()) == nil {
				t.Fatal("failed read can be delivered")
			}
		})
	}
	t.Run("pre_cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		reader := &fixtureReader{}
		r, e := captureWithReader(ctx, testOptions(), reader)
		if !errors.Is(e, context.Canceled) || reader.closed != 1 || r.Validate(testOptions()) == nil {
			t.Fatal("cancel accepted", e, r)
		}
	})
	t.Run("waiting_cancelled", func(t *testing.T) {
		o := testOptions()
		o.Duration = time.Second
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()
		reader := &fixtureReader{}
		start := time.Now()
		r, e := captureWithReader(ctx, o, reader)
		if !errors.Is(e, context.DeadlineExceeded) || time.Since(start) > 250*time.Millisecond || reader.closed != 1 || r.Validate(o) == nil {
			t.Fatal("cancellation not bounded", e)
		}
	})
}

func cloneResult(t *testing.T, r Result) Result {
	t.Helper()
	raw, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	var out Result
	if e = json.Unmarshal(raw, &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func TestResultSocketAccountingValidationAndLegacyCompatibility(t *testing.T) {
	o := testOptions()
	o.MaxFrames = 1
	baseline := captureFixture(t, o, []fixturePacket{{raw: testLLDP(120)}})
	zero := uint64(0)
	cases := []struct {
		name   string
		mutate func(*Result)
		valid  bool
	}{
		{name: "measured_zero_is_present", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingMeasured
			r.Stats.SocketAccountReason = ""
			r.Stats.SocketPackets = &zero
			r.Stats.SocketDrops = &zero
		}, valid: true},
		{name: "unsupported_explicit", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingUnsupported
			r.Stats.SocketAccountReason = "kernel_option_unsupported"
			r.Stats.SocketPackets = nil
			r.Stats.SocketDrops = nil
		}, valid: true},
		{name: "unknown_explicit", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingUnknown
			r.Stats.SocketAccountReason = "counter_query_failed"
			r.Stats.SocketPackets = nil
			r.Stats.SocketDrops = nil
		}, valid: true},
		{name: "legacy_unmeasured", mutate: func(r *Result) {
			r.Stats.SocketAccounting = ""
			r.Stats.SocketAccountReason = ""
			r.Stats.SocketPackets = nil
			r.Stats.SocketDrops = nil
		}, valid: true},
		{name: "measured_missing_drop", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingMeasured
			r.Stats.SocketAccountReason = ""
			r.Stats.SocketPackets = &zero
			r.Stats.SocketDrops = nil
		}},
		{name: "unknown_with_zero", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingUnknown
			r.Stats.SocketAccountReason = "counter_query_failed"
			r.Stats.SocketPackets = &zero
			r.Stats.SocketDrops = nil
		}},
		{name: "unsupported_wrong_reason", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingUnsupported
			r.Stats.SocketAccountReason = "counter_query_failed"
			r.Stats.SocketPackets = nil
			r.Stats.SocketDrops = nil
		}},
		{name: "unknown_arbitrary_reason", mutate: func(r *Result) {
			r.Stats.SocketAccounting = SocketAccountingUnknown
			r.Stats.SocketAccountReason = "arbitrary"
			r.Stats.SocketPackets = nil
			r.Stats.SocketDrops = nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := cloneResult(t, baseline)
			tc.mutate(&result)
			err := result.Validate(o)
			if (err == nil) != tc.valid {
				t.Fatalf("validation result mismatch: valid=%t err=%v", tc.valid, err)
			}
		})
	}
}

func TestResultRestartExactProvenanceAndTamperDenial(t *testing.T) {
	o := testOptions()
	o.MaxFrames = 1
	r := captureFixture(t, o, []fixturePacket{{raw: testLLDP(120)}})
	restarted := cloneResult(t, r)
	if e := restarted.Validate(o); e != nil {
		t.Fatal("restart lost monotonic/wall mapping", e)
	}
	cases := map[string]func(*Result){
		"raw": func(r *Result) { r.Frames[0].RawFrame[18] ^= 1 }, "hash": func(r *Result) { r.Frames[0].SHA256 = "wrong" }, "source_mac": func(r *Result) { r.Frames[0].SourceMAC = "02:00:00:00:00:02" }, "source_row": func(r *Result) { r.Frames[0].SourceRowID = "row" },
		"local_identity": func(r *Result) { r.Frames[0].Observation.LocalPort.Value = "guessed" }, "remote_identity": func(r *Result) { r.Frames[0].Observation.RemotePort.Value = "different" }, "ttl": func(r *Result) { *r.Frames[0].Observation.TTLSeconds = 0 }, "age": func(r *Result) { *r.Frames[0].Observation.AgeSeconds = 0 },
		"batch_row": func(r *Result) { r.Batch.Observations[0].RemotePort.Value = "other" }, "complete": func(r *Result) { r.Batch.Complete = true }, "batch_id": func(r *Result) { r.Batch.BatchID = "30000000-0000-4000-8000-000000000002" }, "profile": func(r *Result) { r.Batch.ProfileHash = Hash(nil) }, "batch_clock": func(r *Result) { r.Batch.ObservedAt = r.EndedAt.Add(time.Second) },
		"receipt_before": func(r *Result) { r.Frames[0].ReceivedAt = r.StartedAt.Add(-time.Nanosecond) }, "receipt_after": func(r *Result) { r.Frames[0].ReceivedAt = r.EndedAt.Add(time.Nanosecond) }, "negative_hold": func(r *Result) { r.Frames[0].HoldDelayNanoseconds = -1 }, "wall_mapping": func(r *Result) { r.Frames[0].HoldDelayNanoseconds += int64(2 * time.Millisecond) }, "negative_window": func(r *Result) { r.StartedAt = r.EndedAt.Add(time.Second) }, "huge_window": func(r *Result) { r.StartedAt = r.EndedAt.Add(-o.Duration - 2*time.Second) },
		"nil_originals": func(r *Result) { r.Frames = nil }, "nil_batch_rows": func(r *Result) { r.Batch.Observations = nil }, "missing_rows": func(r *Result) { r.Batch.Observations = []topology.Observation{} }, "observation_count": func(r *Result) { r.Stats.Observations = 0 }, "negative_counter": func(r *Result) { r.Stats.Duplicates = -1 }, "overflow_counter": func(r *Result) { r.Stats.Duplicates = int(^uint(0) >> 1) }, "counter_total": func(r *Result) { r.Stats.Ignored++ }, "byte_quota": func(r *Result) { r.Stats.BytesCopied = o.MaxBytes + 1 }, "wire_mismatch": func(r *Result) { r.Stats.WireBytesSeen++ }, "missing_byte_counter": func(r *Result) { r.Stats.BytesCopied = 0; r.Stats.WireBytesSeen = 0 }, "frame_quota": func(r *Result) { r.Stats.FramesRead = o.MaxFrames + 1 }, "failed_stop": func(r *Result) { r.Stats.StopReason = "context" }, "false_byte_limit": func(r *Result) { r.Stats.StopReason = "byte_limit" }, "false_observation_limit": func(r *Result) { r.Stats.StopReason = "observation_limit" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := cloneResult(t, r)
			mutate(&bad)
			if e := bad.Validate(o); e == nil {
				t.Fatal("tampered artifact accepted")
			}
		})
	}
	t.Run("duplicated_original", func(t *testing.T) {
		o := testOptions()
		bad := cloneResult(t, r)
		bad.Frames = append(bad.Frames, bad.Frames[0])
		bad.Batch.Observations = append(bad.Batch.Observations, bad.Batch.Observations[0])
		bad.Stats.Observations = 2
		bad.Stats.FramesRead = 2
		bad.Stats.BytesCopied *= 2
		bad.Stats.WireBytesSeen *= 2
		bad.Stats.StopReason = "duration"
		if e := bad.Validate(o); e == nil {
			t.Fatal("duplicate retained row accepted")
		}
	})
}
