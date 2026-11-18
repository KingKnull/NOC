//go:build linux

package neighborcapture

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"noc.local/platform/internal/topology"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLinuxInterfaceAndSelectedMulticastValidation(t *testing.T) {
	good := net.Interface{Index: 3, Name: "fixture", Flags: net.FlagUp, HardwareAddr: net.HardwareAddr{2, 0, 0, 0, 0, 1}}
	if !validEthernetInterface(good) {
		t.Fatal("valid fixture rejected")
	}
	for _, mutate := range []func(*net.Interface){func(i *net.Interface) { i.Index = 0 }, func(i *net.Interface) { i.Flags = 0 }, func(i *net.Interface) { i.Flags |= net.FlagLoopback }, func(i *net.Interface) { i.HardwareAddr = nil }, func(i *net.Interface) { i.HardwareAddr = net.HardwareAddr{0, 0, 0, 0, 0, 0} }, func(i *net.Interface) { i.HardwareAddr = net.HardwareAddr{1, 0, 0, 0, 0, 0} }} {
		i := good
		mutate(&i)
		if validEthernetInterface(i) {
			t.Fatal("unsafe native interface accepted", i)
		}
	}
	groups := multicastGroups([]string{"lldp"})
	if len(groups) != 3 {
		t.Fatal(groups)
	}
	for _, g := range groups {
		if !lldpDestination(g) {
			t.Fatal("non-LLDP membership", g)
		}
	}
	groups = multicastGroups([]string{"cdp"})
	if len(groups) != 1 || !bytes.Equal(groups[0], cdpDestination) {
		t.Fatal(groups)
	}
	o := testOptions()
	o.Binding.InterfaceName = "does-not-exist"
	if _, e := Capture(context.Background(), o); !errors.Is(e, ErrOptions) {
		t.Fatal("missing interface not refused", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Capture(ctx, testOptions()); !errors.Is(e, context.Canceled) {
		t.Fatal("pre-cancel opens interface", e)
	}
}

func TestDecodePacketStatisticsAcceptsKernelLayoutsAndRejectsInvalidLength(t *testing.T) {
	raw := make([]byte, 12)
	binary.NativeEndian.PutUint32(raw[0:4], 31)
	binary.NativeEndian.PutUint32(raw[4:8], 9)
	binary.NativeEndian.PutUint32(raw[8:12], 2)
	for _, length := range []uint32{8, 12} {
		packets, drops, err := decodePacketStatistics(raw, length)
		if err != nil || packets != 31 || drops != 9 {
			t.Fatalf("counter layout %d decoded as %d/%d: %v", length, packets, drops, err)
		}
	}
	for _, length := range []uint32{0, 7, 9, 13, ^uint32(0)} {
		if _, _, err := decodePacketStatistics(raw, length); err == nil {
			t.Fatalf("invalid statistics length accepted: %d", length)
		}
	}
}

type networkNamespaceIdentity struct{ device, inode uint64 }

func networkNamespaceFD(fd int) (networkNamespaceIdentity, error) {
	if fd < 3 {
		return networkNamespaceIdentity{}, fmt.Errorf("owned namespace descriptor required")
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return networkNamespaceIdentity{}, fmt.Errorf("inspect namespace descriptor: %w", err)
	}
	var filesystem syscall.Statfs_t
	if err := syscall.Fstatfs(fd, &filesystem); err != nil || filesystem.Type != 0x6e736673 {
		return networkNamespaceIdentity{}, fmt.Errorf("descriptor is not nsfs: %v", err)
	}
	// Linux nsfs ioctl NS_GET_NSTYPE: _IO(0xb7,3). Validate the kernel object,
	// not an asserted environment path or a namespace-looking text string.
	kind, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), 0xb703, 0)
	if errno != 0 || kind != syscall.CLONE_NEWNET {
		return networkNamespaceIdentity{}, fmt.Errorf("descriptor is not a network namespace: type=%d error=%v", kind, errno)
	}
	return networkNamespaceIdentity{device: uint64(stat.Dev), inode: uint64(stat.Ino)}, nil
}

func independentNetworkNamespaces(parentFD, currentFD int) error {
	parent, err := networkNamespaceFD(parentFD)
	if err != nil {
		return err
	}
	current, err := networkNamespaceFD(currentFD)
	if err != nil {
		return err
	}
	if parent == current {
		return fmt.Errorf("test transmission requires an independent network namespace")
	}
	return nil
}

func TestNativeNamespaceDescriptorGuardDeniesSameInvalidAndNonNamespace(t *testing.T) {
	// This guard unit test never transmits; it can inspect the process's own
	// readable namespace without access to another user's /proc entry.
	current, err := os.Open("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	same, err := os.Open("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	defer same.Close()
	if independentNetworkNamespaces(int(same.Fd()), int(current.Fd())) == nil {
		t.Fatal("same namespace descriptors accepted")
	}
	plain, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	for _, fd := range []int{0, -1, 1 << 30, int(plain.Fd())} {
		if independentNetworkNamespaces(fd, int(current.Fd())) == nil {
			t.Fatal("invalid or non-namespace descriptor accepted", fd)
		}
	}
	// A different namespace *type* cannot stand in for the parent network.
	user, err := os.Open("/proc/self/ns/user")
	if err != nil {
		t.Fatal(err)
	}
	defer user.Close()
	if independentNetworkNamespaces(int(user.Fd()), int(current.Fd())) == nil {
		t.Fatal("user namespace accepted as network namespace")
	}
}

// requireOwnedNativeLab fails closed before any test-only transmission. The
// dedicated runner creates these two interfaces in a fresh user/net namespace;
// environment opt-in alone is insufficient on a shared host namespace.
func requireOwnedNativeLab(t *testing.T) (net.Interface, net.Interface) {
	t.Helper()
	capture, peer := os.Getenv("NOC_TEST_NEIGHBOR_INTERFACE"), os.Getenv("NOC_TEST_NEIGHBOR_PEER")
	if capture == "" && peer == "" {
		t.Skip("requires scripts/run-neighbor-capture-lab.py owned user/network namespace and synthetic veth pair")
	}
	if capture != "ncapture0" || peer != "npeer0" {
		t.Fatal("exact isolated lab names required")
	}
	parentText := os.Getenv("NOC_TEST_NEIGHBOR_PARENT_NETNS_FD")
	parent, e := strconv.ParseUint(parentText, 10, 32)
	if e != nil || parent < 3 || parent >= 1<<20 || strconv.FormatUint(parent, 10) != parentText {
		t.Fatal("real inherited parent network namespace descriptor required")
	}
	current, e := os.Open("/proc/self/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	defer current.Close()
	if e = independentNetworkNamespaces(int(parent), int(current.Fd())); e != nil {
		t.Fatal(e)
	}
	mapping, e := os.ReadFile("/proc/self/uid_map")
	if e != nil {
		t.Fatal(e)
	}
	fields := strings.Fields(string(mapping))
	if len(fields) != 3 || fields[0] != "0" || fields[2] != "1" {
		t.Fatal("exact single-user namespace required")
	}
	if _, e = strconv.ParseUint(fields[1], 10, 32); e != nil {
		t.Fatal(e)
	}
	interfaces, e := net.Interfaces()
	if e != nil {
		t.Fatal(e)
	}
	var selected, other net.Interface
	for _, i := range interfaces {
		switch i.Name {
		case capture:
			selected = i
		case peer:
			other = i
		case "lo":
			if i.Flags&net.FlagLoopback == 0 {
				t.Fatal("unexpected loopback identity")
			}
		default:
			t.Fatal("unexpected interface in capture test namespace", i.Name)
		}
	}
	if len(interfaces) != 3 || !validEthernetInterface(selected) || !validEthernetInterface(other) || selected.Index == other.Index || bytes.Equal(selected.HardwareAddr, other.HardwareAddr) {
		t.Fatal("fresh synthetic interface pair missing")
	}
	return selected, other
}

type nativeTestSender struct {
	fd    int
	iface net.Interface
}

func newNativeTestSender(t *testing.T, iface net.Interface) *nativeTestSender {
	t.Helper()
	fd, e := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, 0)
	if e != nil {
		t.Fatal(e)
	}
	s := &nativeTestSender{fd: fd, iface: iface}
	t.Cleanup(func() {
		if e := syscall.Close(fd); e != nil {
			t.Errorf("test sender close:%v", e)
		}
	})
	return s
}
func (s *nativeTestSender) send(frame []byte) error {
	link := &syscall.SockaddrLinklayer{Ifindex: s.iface.Index, Protocol: uint16(kernelPacketProtocol(etherAll)), Halen: 6}
	copy(link.Addr[:], frame[:6])
	return syscall.Sendto(s.fd, frame, 0, link)
}

func TestNativeFiniteLLDPCDPAndPacketProvenance(t *testing.T) {
	capture, peer := requireOwnedNativeLab(t)
	sender := newNativeTestSender(t, peer)
	localSender := newNativeTestSender(t, capture)
	lldp, cdp := testLLDP(0), testCDP(120)
	copy(lldp[6:12], peer.HardwareAddr)
	copy(cdp[6:12], peer.HardwareAddr)
	spoof := testLLDP(20)
	copy(spoof[6:12], capture.HardwareAddr)
	outgoing := testLLDP(21)
	copy(outgoing[6:12], peer.HardwareAddr)
	o := testOptions()
	o.Duration = 350 * time.Millisecond
	o.MaxFrames = 300
	o.MaxBytes = 64 << 10
	sent := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		for i := 0; i < 25; i++ {
			for _, f := range [][]byte{lldp, cdp, spoof} {
				if e := sender.send(f); e != nil {
					sent <- e
					return
				}
			}
			if e := localSender.send(outgoing); e != nil {
				sent <- e
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		sent <- nil
	}()
	r, e := Capture(context.Background(), o)
	sendErr := <-sent
	if e != nil || sendErr != nil {
		t.Fatal("native receive/send failed", e, sendErr)
	}
	if e = r.Validate(o); e != nil {
		t.Fatal(e)
	}
	if r.Stats.StopReason != "duration" || r.Stats.Outgoing < 1 || r.Stats.Duplicates < 1 || len(r.Frames) != 2 || r.Batch.Complete || r.Stats.SocketAccounting != SocketAccountingMeasured || r.Stats.SocketPackets == nil || r.Stats.SocketDrops == nil {
		t.Fatalf("actual passive capture counters/coverage: %+v", r.Stats)
	}
	expected := map[string][]byte{Hash(lldp): lldp, Hash(cdp): cdp}
	for _, f := range r.Frames {
		raw, ok := expected[f.SHA256]
		if !ok || !bytes.Equal(raw, f.RawFrame) || f.SourceMAC != peer.HardwareAddr.String() || f.Observation.LocalPort != testBinding().LocalPort || f.Observation.LocalChassis != testBinding().LocalChassis || f.SourceRowID != RowID(o.Profile.ObserverAssetID, f.Observation) || f.HoldDelayNanoseconds <= 0 || *f.Observation.AgeSeconds < 1 {
			t.Fatal("native provenance/identity differs", f)
		}
	}
	if r.EndedAt.Sub(r.StartedAt) < o.Duration || r.EndedAt.Sub(r.StartedAt) > o.Duration+250*time.Millisecond {
		t.Fatal("native duration unbounded", r.EndedAt.Sub(r.StartedAt))
	}
}

func TestNativeSelectedProtocolAndCancellation(t *testing.T) {
	_, peer := requireOwnedNativeLab(t)
	sender := newNativeTestSender(t, peer)
	o := testOptions()
	o.Duration = 200 * time.Millisecond
	o.Profile.Protocols = []string{"lldp"}
	raw, _ := json.Marshal(topology.Object(o.Profile))
	o.ProfileHash = Hash(raw)
	lldp, cdp := testLLDP(120), testCDP(120)
	copy(lldp[6:12], peer.HardwareAddr)
	copy(cdp[6:12], peer.HardwareAddr)
	sent := make(chan error, 1)
	go func() {
		time.Sleep(25 * time.Millisecond)
		for i := 0; i < 12; i++ {
			for _, f := range [][]byte{lldp, cdp} {
				if e := sender.send(f); e != nil {
					sent <- e
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		sent <- nil
	}()
	r, e := Capture(context.Background(), o)
	sendErr := <-sent
	if e != nil || sendErr != nil || len(r.Frames) != 1 || r.Frames[0].Observation.Protocol != "lldp" {
		t.Fatal("disabled protocol normalized", e, sendErr, r.Stats)
	}
	o.Duration = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	started := time.Now()
	r, e = Capture(ctx, o)
	if !errors.Is(e, context.DeadlineExceeded) || time.Since(started) > 250*time.Millisecond || r.Validate(o) == nil {
		t.Fatal("native cancellation failed or could be delivered", e, r.Stats)
	}
}

func TestNativePacketSocketDropAccountingUnderSaturation(t *testing.T) {
	capture, peer := requireOwnedNativeLab(t)
	o := testOptions()
	o.Binding.InterfaceName = capture.Name
	reader, err := openPacketReader(o)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Errorf("close saturated test socket: %v", err)
		}
	}()
	if err := syscall.SetsockoptInt(reader.fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF, 1024); err != nil {
		t.Fatal("set bounded isolated receive buffer", err)
	}
	sender := newNativeTestSender(t, peer)
	frame := testLLDP(120)
	copy(frame[6:12], peer.HardwareAddr)
	for i := 0; i < 50000; i++ {
		if err := sender.send(frame); err != nil {
			t.Fatalf("send bounded saturation frame %d: %v", i, err)
		}
	}
	packets, drops, err := reader.PacketSocketStats()
	if err != nil {
		t.Fatal("read isolated packet socket statistics", err)
	}
	if packets == 0 || drops == 0 {
		t.Fatalf("isolated receive-queue saturation not measured: packets=%d drops=%d", packets, drops)
	}
}
