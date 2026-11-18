//go:build linux

package neighborcapture

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	etherAll         = uint16(3)
	packetStatistics = 6 // Linux PACKET_STATISTICS from UAPI linux/if_packet.h.
)

// kernelPacketProtocol expresses the EtherType in native integer/network byte
// order without assuming the CPU's endianness.
func kernelPacketProtocol(etherType uint16) int {
	b := [2]byte{byte(etherType >> 8), byte(etherType)}
	return int(binary.NativeEndian.Uint16(b[:]))
}

func multicastGroups(protocols []string) [][]byte {
	out := [][]byte{}
	for _, p := range protocols {
		switch p {
		case "lldp":
			out = append(out, []byte{1, 0x80, 0xc2, 0, 0, 0}, []byte{1, 0x80, 0xc2, 0, 0, 3}, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})
		case "cdp":
			out = append(out, append([]byte{}, cdpDestination...))
		}
	}
	return out
}

type linuxPacketReader struct {
	fd                 int
	local              net.Interface
	boundAt            time.Time
	receiveBufferBytes int
	accountOnce        sync.Once
	account            KernelStats
	accountErr         error
}

func validEthernetInterface(iface net.Interface) bool {
	return iface.Index > 0 && int64(iface.Index) <= 1<<31-1 && iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagLoopback == 0 && len(iface.HardwareAddr) == 6 && iface.HardwareAddr[0]&1 == 0 && !bytes.Equal(iface.HardwareAddr, make([]byte, 6))
}

func openPacketReader(o Options) (*linuxPacketReader, error) {
	iface, err := net.InterfaceByName(o.Binding.InterfaceName)
	if err != nil || iface.Name != o.Binding.InterfaceName || !validEthernetInterface(*iface) {
		return nil, fmt.Errorf("%w: exact enabled Ethernet interface required", ErrOptions)
	}
	// Protocol zero receives nothing until binding the exact interface below.
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open passive Ethernet socket (CAP_NET_RAW required): %w", err)
	}
	fail := func(cause error) (*linuxPacketReader, error) {
		if e := syscall.Close(fd); e != nil {
			return nil, errors.Join(cause, fmt.Errorf("close failed passive socket: %w", e))
		}
		return nil, cause
	}
	boundAt := time.Now().UTC()
	if err = syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: uint16(kernelPacketProtocol(etherAll)), Ifindex: iface.Index}); err != nil {
		return fail(fmt.Errorf("bind exact passive interface: %w", err))
	}
	budget := o.MaxBytes
	if budget > 256<<10 {
		budget = 256 << 10
	}
	if err = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF, budget); err != nil {
		return fail(fmt.Errorf("bound passive socket receive buffer: %w", err))
	}
	receiveBuffer, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF)
	if err != nil || receiveBuffer < 1 || receiveBuffer > 512<<10 {
		return fail(fmt.Errorf("inspect bounded passive socket receive buffer: value=%d error=%v", receiveBuffer, err))
	}
	for _, group := range multicastGroups(o.Profile.Protocols) {
		// Linux packet_mreq is exactly int32,uint16,uint16,address[8].
		var membership [16]byte
		binary.NativeEndian.PutUint32(membership[:4], uint32(iface.Index))
		binary.NativeEndian.PutUint16(membership[4:6], syscall.PACKET_MR_MULTICAST)
		binary.NativeEndian.PutUint16(membership[6:8], 6)
		copy(membership[8:], group)
		// Use Go's architecture-aware setsockopt wrapper (386 uses socketcall).
		err := syscall.SetsockoptString(fd, syscall.SOL_PACKET, syscall.PACKET_ADD_MEMBERSHIP, string(membership[:]))
		if err != nil {
			return fail(fmt.Errorf("join selected passive multicast group: %w", err))
		}
	}
	return &linuxPacketReader{fd: fd, local: *iface, boundAt: boundAt, receiveBufferBytes: receiveBuffer}, nil
}

func decodePacketStatistics(raw []byte, length uint32) (uint64, uint64, error) {
	if length != 8 && length != 12 || uint64(length) > uint64(len(raw)) {
		return 0, 0, fmt.Errorf("%w: length %d", errPacketStatsInvalid, length)
	}
	return uint64(binary.NativeEndian.Uint32(raw[:4])), uint64(binary.NativeEndian.Uint32(raw[4:8])), nil
}

func (r *linuxPacketReader) PacketSocketStats() (uint64, uint64, error) {
	// PACKET_STATISTICS returns the packet/drop pair and resets those socket
	// counters. Read it only once, after capture, before closing this socket.
	var raw [12]byte
	length := uint32(len(raw))
	_, _, errno := syscall.Syscall6(syscall.SYS_GETSOCKOPT, uintptr(r.fd), uintptr(syscall.SOL_PACKET), uintptr(packetStatistics), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&length)), 0)
	runtime.KeepAlive(&raw)
	runtime.KeepAlive(&length)
	if errno == syscall.ENOPROTOOPT || errno == syscall.EOPNOTSUPP {
		return 0, 0, fmt.Errorf("%w: %v", errPacketStatsUnsupported, errno)
	}
	if errno != 0 {
		return 0, 0, errno
	}
	packets, drops, err := decodePacketStatistics(raw[:], length)
	if err != nil {
		return 0, 0, err
	}
	return packets, drops, nil
}

func (r *linuxPacketReader) Close() error { return syscall.Close(r.fd) }

func (r *linuxPacketReader) Read(ctx context.Context, deadline time.Time, buf []byte) (int, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		now := time.Now()
		if !now.Before(deadline) {
			return 0, false, errCaptureDeadline
		}
		wait := 50 * time.Millisecond
		if remaining := deadline.Sub(now); remaining < wait {
			wait = remaining
		}
		if until, ok := ctx.Deadline(); ok && until.Sub(now) < wait {
			wait = until.Sub(now)
			if wait <= 0 {
				continue
			}
		}
		poll := struct {
			FD      int32
			Events  int16
			Revents int16
		}{FD: int32(r.fd), Events: 1}
		timeout := syscall.NsecToTimespec(int64(wait))
		_, _, errno := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&poll)), 1, uintptr(unsafe.Pointer(&timeout)), 0, 0, 0)
		runtime.KeepAlive(&poll)
		runtime.KeepAlive(&timeout)
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 {
			return 0, false, fmt.Errorf("wait for passive neighbor frame: %w", errno)
		}
		if poll.Revents&0x38 != 0 {
			return 0, false, fmt.Errorf("passive Ethernet socket closed or failed")
		}
		if poll.Revents&1 == 0 {
			continue
		}
		n, _, _, from, err := syscall.Recvmsg(r.fd, buf, nil, syscall.MSG_TRUNC|syscall.MSG_DONTWAIT)
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK || err == syscall.EINTR {
			continue
		}
		if err != nil {
			return 0, false, fmt.Errorf("receive passive neighbor frame: %w", err)
		}
		link, ok := from.(*syscall.SockaddrLinklayer)
		if !ok {
			return 0, false, fmt.Errorf("native receive lacks Ethernet interface provenance")
		}
		outgoing := link.Ifindex != r.local.Index || link.Pkttype == syscall.PACKET_OUTGOING || n >= 12 && len(buf) >= 12 && bytes.Equal(buf[6:12], r.local.HardwareAddr)
		return n, outgoing, nil
	}
}

// Capture opens receive-only AF_PACKET on exactly the approved interface. It
// never sends packets, enters promiscuous mode or launches a shell/helper.
func Capture(ctx context.Context, o Options) (Result, error) {
	if err := o.Validate(); err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	reader, err := openPacketReader(o)
	if err != nil {
		return Result{}, err
	}
	result, err := captureWithReader(ctx, o, reader)
	current, e := net.InterfaceByName(o.Binding.InterfaceName)
	if e != nil || current.Name != reader.local.Name || current.Index != reader.local.Index || !validEthernetInterface(*current) || !bytes.Equal(current.HardwareAddr, reader.local.HardwareAddr) {
		result.Stats.StopReason = "interface_error"
		return result, errors.Join(err, fmt.Errorf("selected Ethernet interface identity/state changed during capture"))
	}
	return result, err
}
