//go:build linux

package neighborcapture

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"syscall"
	"testing"
	"time"
)

func TestKernelABIUsesOneNativeUint32ResetSampleAndNoRetry(t *testing.T) {
	for _, values := range [][2]uint32{{0, 0}, {0x01020304, 0x0a0b0c0d}, {math.MaxUint32, math.MaxUint32}} {
		calls := 0
		k, e := sampleKernelStatistics(17, time.Now().UTC(), 2304, func(fd int) (raw [8]byte, length uint32, err error) {
			calls++
			if fd != 17 {
				t.Fatal("wrong socket")
			}
			binary.NativeEndian.PutUint32(raw[:4], values[0])
			binary.NativeEndian.PutUint32(raw[4:], values[1])
			return raw, 8, nil
		})
		if e != nil || calls != 1 || k.State != "measured" || *k.Received != uint64(values[0]) || *k.Dropped != uint64(values[1]) {
			t.Fatal("native uint32 sample decoded incorrectly", e, k)
		}
	}
	for _, failure := range []error{syscall.EBADF, syscall.EINVAL, syscall.EINTR} {
		calls := 0
		k, e := sampleKernelStatistics(17, time.Now().UTC(), 2304, func(int) ([8]byte, uint32, error) { calls++; return [8]byte{}, 8, failure })
		if !errors.Is(e, failure) || calls != 1 || k.State != "unavailable" || k.Reason != "packet_statistics_read_failed" || k.Received != nil || k.Dropped != nil {
			t.Fatal("failed/reset sample was retried or invented zero", e, k)
		}
	}
	for _, failure := range []error{syscall.ENOPROTOOPT, syscall.EOPNOTSUPP, syscall.ENOSYS} {
		k, e := sampleKernelStatistics(17, time.Now().UTC(), 2304, func(int) ([8]byte, uint32, error) { return [8]byte{}, 8, failure })
		if e != nil || k.State != "unsupported" || k.Reason != "packet_statistics_unsupported" || k.Received != nil || k.Dropped != nil {
			t.Fatal("unsupported state fabricated measurement", e, k)
		}
	}
	for _, length := range []uint32{0, 4, 12, math.MaxUint32} {
		k, e := sampleKernelStatistics(17, time.Now().UTC(), 2304, func(int) ([8]byte, uint32, error) { return [8]byte{1, 2, 3, 4, 5, 6, 7, 8}, length, nil })
		if e == nil || k.State != "unavailable" || k.Reason != "packet_statistics_invalid_length" || k.Received != nil || k.Dropped != nil {
			t.Fatal("wrong returned ABI length decoded", e, k)
		}
	}
	if _, _, e := readPacketStatistics(-1); !errors.Is(e, syscall.EBADF) {
		t.Fatal("native getsockopt failure hidden", e)
	}
}

func TestNativeKernelSocketSaturationResetAndReopen(t *testing.T) {
	capture, peer := requireOwnedNativeLab(t)
	sender := newNativeTestSender(t, peer)
	o := testOptions()
	o.MaxBytes = 64
	o.MaxFrameBytes = 64
	reader, e := openPacketReader(o)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	frame := testLLDP(120)
	copy(frame[6:12], peer.HardwareAddr)
	for i := 0; i < 512; i++ {
		if e := sender.send(frame); e != nil {
			t.Fatal(e)
		}
	}
	// Quiesce test intake before observing reset so background namespace traffic
	// cannot be confused with another counter window. Pending frames stay queued.
	if e := syscall.Bind(reader.fd, &syscall.SockaddrLinklayer{Ifindex: capture.Index, Protocol: 0}); e != nil {
		t.Fatal(e)
	}
	k, e := reader.Accounting()
	if e != nil || k.State != "measured" || k.Received == nil || k.Dropped == nil || *k.Received < 512 || *k.Dropped == 0 || k.ReceiveBufferBytes < 1 {
		t.Fatal("bounded synthetic saturation did not report actual drops", e, k)
	}
	again, e := reader.Accounting()
	firstBytes, _ := json.Marshal(k)
	againBytes, _ := json.Marshal(again)
	if e != nil || string(firstBytes) != string(againBytes) {
		t.Fatal("final accounting read reset twice", e)
	}
	raw, length, e := readPacketStatistics(reader.fd)
	if e != nil || length != 8 || binary.NativeEndian.Uint32(raw[:4]) != 0 || binary.NativeEndian.Uint32(raw[4:]) != 0 {
		t.Fatal("PACKET_STATISTICS reset semantics differ", e, length, raw)
	}
	buf := make([]byte, 64)
	n, _, e := reader.Read(context.Background(), time.Now().Add(25*time.Millisecond), buf)
	if e != nil || n != len(frame) {
		t.Fatal("reset incorrectly discarded queued bytes", e, n)
	}
	raw, length, e = readPacketStatistics(reader.fd)
	if e != nil || length != 8 || binary.NativeEndian.Uint32(raw[:4]) != 0 || binary.NativeEndian.Uint32(raw[4:]) != 0 {
		t.Fatal("reading old queued packet changed receipt counters", e, raw)
	}
	fresh, e := openPacketReader(o)
	if e != nil {
		t.Fatal(e)
	}
	defer fresh.Close()
	if e := syscall.Bind(fresh.fd, &syscall.SockaddrLinklayer{Ifindex: capture.Index, Protocol: 0}); e != nil {
		t.Fatal(e)
	}
	newStats, e := fresh.Accounting()
	if e != nil || newStats.State != "measured" || newStats.Dropped == nil || *newStats.Dropped != 0 || newStats.Received == nil || *newStats.Received >= 512 || newStats.WindowStartedAt.Before(k.WindowEndedAt) {
		t.Fatal("fresh socket inherited prior saturation counters", e, newStats)
	}
	t.Logf("synthetic512: received_mod32=%d dropped_mod32=%d receive_buffer=%d; cached/reset/queued/reopen checks passed", *k.Received, *k.Dropped, k.ReceiveBufferBytes)
}

type gatedNativeReader struct {
	*linuxPacketReader
	sent   <-chan error
	waited bool
}

func (r *gatedNativeReader) Read(ctx context.Context, deadline time.Time, buf []byte) (int, bool, error) {
	if !r.waited {
		r.waited = true
		select {
		case e := <-r.sent:
			if e != nil {
				return 0, false, e
			}
		case <-ctx.Done():
			return 0, false, ctx.Err()
		}
	}
	return r.linuxPacketReader.Read(ctx, deadline, buf)
}

func TestNativeKernelSaturatedCaptureAndCancellationFinalize(t *testing.T) {
	_, peer := requireOwnedNativeLab(t)
	sender := newNativeTestSender(t, peer)
	o := testOptions()
	o.MaxBytes = 64
	o.MaxFrameBytes = 64
	o.Duration = time.Second
	reader, e := openPacketReader(o)
	if e != nil {
		t.Fatal(e)
	}
	sent := make(chan error, 1)
	frame := testLLDP(0)
	copy(frame[6:12], peer.HardwareAddr)
	go func() {
		for i := 0; i < 512; i++ {
			if e := sender.send(frame); e != nil {
				sent <- e
				return
			}
		}
		sent <- nil
	}()
	r, e := captureWithReader(context.Background(), o, &gatedNativeReader{linuxPacketReader: reader, sent: sent})
	if e != nil || r.Validate(o) != nil || r.Stats.Kernel == nil || r.Stats.Kernel.State != "measured" || r.Stats.Kernel.Dropped == nil || *r.Stats.Kernel.Dropped == 0 || r.Stats.Kernel.Received == nil || *r.Stats.Kernel.Received <= uint64(r.Stats.FramesRead) || r.Stats.StopReason != "byte_limit" {
		t.Fatal("native final sample omitted saturation/backlog or became invalid", e, r.Stats)
	}
	if *r.Batch.Observations[0].TTLSeconds != 0 {
		t.Fatal("saturation changed selected withdrawal")
	}
	cached, e := reader.Accounting()
	if e != nil || !cached.WindowEndedAt.Equal(r.Stats.Kernel.WindowEndedAt) {
		t.Fatal("closed socket accounting was sampled again", e)
	}
	o.Duration = 5 * time.Second
	o.MaxBytes = 64 << 10
	o.MaxFrameBytes = MaxEthernetFrameBytes
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	failed, e := Capture(ctx, o)
	if !errors.Is(e, context.DeadlineExceeded) || failed.Stats.Kernel == nil || failed.Stats.Kernel.State != "measured" || failed.Stats.Kernel.validate(failed, o) != nil || failed.Validate(o) == nil {
		t.Fatal("cancellation lost measured final sample or became deliverable", e, failed.Stats)
	}
	o.Duration = 30 * time.Millisecond
	fresh, e := Capture(context.Background(), o)
	if e != nil || fresh.Stats.Kernel == nil || fresh.Stats.Kernel.State != "measured" || fresh.Stats.Kernel.WindowStartedAt.Before(failed.Stats.Kernel.WindowEndedAt) {
		t.Fatal("next native capture omitted distinct socket window", e, fresh.Stats)
	}
}
