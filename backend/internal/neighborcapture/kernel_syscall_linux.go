//go:build linux && !386

package neighborcapture

import (
	"runtime"
	"syscall"
	"unsafe"
)

func readPacketStatistics(fd int) (raw [8]byte, length uint32, err error) {
	length = uint32(len(raw))
	_, _, errno := syscall.Syscall6(syscall.SYS_GETSOCKOPT, uintptr(fd), syscall.SOL_PACKET, syscall.PACKET_STATISTICS, uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&length)), 0)
	runtime.KeepAlive(&raw)
	runtime.KeepAlive(&length)
	if errno != 0 {
		err = errno
	}
	return
}
