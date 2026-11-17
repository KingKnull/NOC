//go:build linux && 386

package neighborcapture

import (
	"runtime"
	"syscall"
	"unsafe"
)

func readPacketStatistics(fd int) (raw [8]byte, length uint32, err error) {
	length = uint32(len(raw))
	// 386 multiplexes GETSOCKOPT as socketcall operation15; it has no
	// SYS_GETSOCKOPT constant. socklen_t and tpacket_stats remain uint32.
	arguments := [6]uintptr{uintptr(fd), syscall.SOL_PACKET, syscall.PACKET_STATISTICS, uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&length)), 0}
	_, _, errno := syscall.Syscall(syscall.SYS_SOCKETCALL, 15, uintptr(unsafe.Pointer(&arguments[0])), 0)
	runtime.KeepAlive(&arguments)
	runtime.KeepAlive(&raw)
	runtime.KeepAlive(&length)
	if errno != 0 {
		err = errno
	}
	return
}
