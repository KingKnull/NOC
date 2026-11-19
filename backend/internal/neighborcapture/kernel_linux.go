//go:build linux

package neighborcapture

import (
	"encoding/binary"
	"errors"
	"fmt"
	"syscall"
	"time"
)

type packetStatisticsGetter func(int) ([8]byte, uint32, error)

func sampleKernelStatistics(fd int, started time.Time, receiveBuffer int, get packetStatisticsGetter) (KernelStats, error) {
	k := KernelStats{SchemaVersion: 1, CounterBits: 32, WindowStartedAt: started, ReceiveBufferBytes: receiveBuffer}
	// Do not retry: PACKET_STATISTICS resets counters, even when subsequent
	// copying to user memory fails. A second read would describe another window.
	raw, length, err := get(fd)
	k.WindowEndedAt = time.Now().UTC()
	if err != nil {
		if errors.Is(err, syscall.ENOPROTOOPT) || errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.ENOSYS) {
			k.State = "unsupported"
			k.Reason = "packet_statistics_unsupported"
			return k, nil
		}
		k.State = "unavailable"
		k.Reason = "packet_statistics_read_failed"
		return k, fmt.Errorf("read packet socket statistics: %w", err)
	}
	if length != 8 {
		k.State = "unavailable"
		k.Reason = "packet_statistics_invalid_length"
		return k, fmt.Errorf("packet statistics ABI returned length %d, expected8", length)
	}
	received, dropped := uint64(binary.NativeEndian.Uint32(raw[:4])), uint64(binary.NativeEndian.Uint32(raw[4:]))
	k.State = "measured"
	k.Received = &received
	k.Dropped = &dropped
	return k, nil
}

func (r *linuxPacketReader) Accounting() (KernelStats, error) {
	r.accountOnce.Do(func() {
		r.account, r.accountErr = sampleKernelStatistics(r.fd, r.boundAt, r.receiveBufferBytes, readPacketStatistics)
	})
	return r.account, r.accountErr
}
