package neighborcapture

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"noc.local/platform/internal/topology"
)

func testBinding() Binding {
	return Binding{InterfaceName: "ncapture0", LocalChassis: topology.Identity{Kind: "local", Value: "explicit-observer"}, LocalPort: topology.Identity{Kind: "interface_name", Value: "explicit-approved-port"}}
}
func lldpTLV(typ int, value []byte) []byte {
	h := make([]byte, 2)
	binary.BigEndian.PutUint16(h, uint16(typ<<9|len(value)))
	return append(h, value...)
}
func ethernet(payload []byte, typ uint16, destination []byte) []byte {
	f := append([]byte{}, destination...)
	f = append(f, []byte{2, 0, 0, 0, 0, 1}...)
	f = append(f, byte(typ>>8), byte(typ))
	f = append(f, payload...)
	for len(f) < 64 {
		f = append(f, 0)
	}
	return f
}
func lldpPayload(chassis, port []byte, ttl uint16) []byte {
	v := append(lldpTLV(1, chassis), lldpTLV(2, port)...)
	v = append(v, lldpTLV(3, []byte{byte(ttl >> 8), byte(ttl)})...)
	return append(v, 0, 0)
}
func testLLDP(ttl uint16) []byte {
	return ethernet(lldpPayload(append([]byte{7}, []byte("remote-device")...), append([]byte{5}, []byte("Eth0")...), ttl), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})
}
func cdpEthernet(pdu []byte) []byte {
	payload := append([]byte{0xaa, 0xaa, 3, 0, 0, 0x0c, 0x20, 0}, pdu...)
	return ethernet(payload, uint16(len(payload)), cdpDestination)
}

func TestParserLLDPTypedIDsTTLZeroAndOriginalBinding(t *testing.T) {
	for _, ttl := range []uint16{0, 120, 65535} {
		frame := testLLDP(ttl)
		got, err := Parse(frame, testBinding())
		if err != nil || *got.Observation.TTLSeconds != int(ttl) || got.Observation.AgeSeconds != nil || got.SHA256 != Hash(frame) || got.Observation.SourceRowID != sourceRowID(got.Observation) || got.Observation.LocalChassis != testBinding().LocalChassis || got.Observation.LocalPort != testBinding().LocalPort || got.SourceMAC != "02:00:00:00:00:01" {
			t.Fatal("reported/local/original identities differ", got, err)
		}
		if got.Observation.RemoteChassis.Kind != "local" || got.Observation.RemoteChassis.Value != "remote-device" || got.Observation.RemotePort.Kind != "interface_name" {
			t.Fatal(got)
		}
	}
	for _, c := range []byte{0, 3, 0x0e} {
		f := testLLDP(1)
		f[5] = c
		if _, err := Parse(f, testBinding()); err != nil {
			t.Fatal("valid LLDP multicast rejected", c, err)
		}
	}
}

func TestParserLLDPRepresentableSubtypeAndAddressFamilies(t *testing.T) {
	chassis := [][]byte{{1, 'c'}, {4, 2, 0, 0, 0, 0, 1}, {5, 1, 192, 0, 2, 1}, {5, 2, 0x20, 1, 0xd, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, {7, 'l'}}
	ports := [][]byte{{1, 'a'}, {2, 'p'}, {3, 2, 0, 0, 0, 0, 2}, {4, 1, 192, 0, 2, 2}, {5, 'e'}, {7, 'l'}}
	for _, c := range chassis {
		for _, p := range ports {
			if _, err := Parse(ethernet(lldpPayload(c, p, 1), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding()); err != nil {
				t.Fatal("supported subtype rejected", c, p, err)
			}
		}
	}
	for _, c := range [][]byte{{2, 'a'}, {3, 'p'}, {6, 'e'}, {8, 'u'}, {5, 9, 1}} {
		_, err := Parse(ethernet(lldpPayload(c, []byte{5, 'e'}, 1), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding())
		if !errors.Is(err, ErrUnsupported) {
			t.Fatal("unsupported chassis guessed", c, err)
		}
	}
	for _, p := range [][]byte{{6, 'a'}, {9, 'x'}} {
		_, err := Parse(ethernet(lldpPayload([]byte{7, 'c'}, p, 1), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding())
		if !errors.Is(err, ErrUnsupported) {
			t.Fatal("unsupported port guessed", p, err)
		}
	}
}

func TestParserLLDPMandatoryOrderLengthDuplicatesAndPadding(t *testing.T) {
	base := lldpPayload([]byte{7, 'c'}, []byte{5, 'p'}, 1)
	cases := [][]byte{
		{0, 0}, append(lldpTLV(2, []byte{5, 'p'}), base...), append(base[:len(base)-2], append(lldpTLV(1, []byte{7, 'c'}), 0, 0)...),
		append(append([]byte{}, base...), 1), append(lldpTLV(1, []byte{4, 1, 2}), base...),
		lldpPayload([]byte{7, 0}, []byte{5, 'p'}, 1), lldpPayload([]byte{5, 1, 192, 0}, []byte{5, 'p'}, 1),
		append(append(lldpTLV(1, []byte{7, 'c'}), lldpTLV(2, []byte{5, 'p'})...), lldpTLV(3, []byte{1})...),
	}
	for i, payload := range cases {
		if _, err := Parse(ethernet(payload, 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding()); err == nil {
			t.Fatal("malformed TLV structure accepted", i)
		}
	}
	// Without Ethernet padding, missing End is malformed. Wire zero padding can
	// itself form the required End TLV and must remain valid.
	missing := ethernet(base[:len(base)-2], 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e})[:14+len(base)-2]
	if _, err := Parse(missing, testBinding()); err == nil {
		t.Fatal("missing unpadded End accepted")
	}
	// An advertised length cannot read beyond the captured bytes.
	f := testLLDP(1)
	f[14], f[15] = 3, 255
	if _, err := Parse(f, testBinding()); err == nil {
		t.Fatal("oversized TLV crossed captured length")
	}
	p := append([]byte{}, base[:len(base)-2]...)
	for i := 0; i < MaxTLVs; i++ {
		p = append(p, lldpTLV(9, nil)...)
	}
	p = append(p, 0, 0)
	if _, err := Parse(ethernet(p, 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding()); err == nil {
		t.Fatal("unbounded TLV stream accepted")
	}
}

func TestParserCDPIndependentEvenOddAndHighBitChecksumVectors(t *testing.T) {
	// Independently calculated Cisco checksum vectors; the second vector's last
	// UTF8 octet has its high bit set and exercises Cisco's signed-word quirk.
	for _, encoded := range []string{"027811990001000a6465766963650003000845746830", "02780e6a0001000b646576696365310003000845746830", "0278115c0001000a64657669636500030009457468c3a9"} {
		pdu, err := hex.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Parse(cdpEthernet(pdu), testBinding())
		if err != nil || got.Observation.Protocol != "cdp" || *got.Observation.TTLSeconds != 120 || got.Observation.RemoteChassis.Kind != "local" {
			t.Fatal("valid independent checksum vector refused", encoded, err, got)
		}
		changed := append([]byte{}, pdu...)
		changed[4] ^= 1
		if _, err := Parse(cdpEthernet(changed), testBinding()); err == nil {
			t.Fatal("checksum corruption accepted")
		}
	}
}

func TestParserEthernetProtocolVLANAndOriginalFrameBounds(t *testing.T) {
	base := testLLDP(1)
	for _, depth := range []int{1, 2} {
		f := append([]byte{}, base[:12]...)
		for i := 0; i < depth; i++ {
			f = append(f, 0x81, 0, 0, byte(i+1))
		}
		f = append(f, base[12:]...)
		if p, err := Parse(f, testBinding()); err != nil || p.SHA256 != Hash(f) {
			t.Fatal("valid VLAN tags not bound", depth, err)
		}
	}
	for _, f := range [][]byte{nil, base[:13], bytes.Repeat([]byte{0}, MaxEthernetFrameBytes+1), append(append([]byte{}, base[:12]...), []byte{0x81, 0, 0}...)} {
		if _, err := Parse(f, testBinding()); !errors.Is(err, ErrMalformed) {
			t.Fatal("frame boundary not rejected", len(f), err)
		}
	}
	f := append([]byte{}, base[:12]...)
	for i := 0; i < 3; i++ {
		f = append(f, 0x81, 0, 0, 1)
	}
	f = append(f, base[12:]...)
	if _, err := Parse(f, testBinding()); !errors.Is(err, ErrMalformed) {
		t.Fatal("VLAN depth not bounded")
	}
	f = append(append([]byte{}, base[:12]...), []byte{0x81, 0, 0x0f, 0xff}...)
	f = append(f, base[12:]...)
	if _, err := Parse(f, testBinding()); err == nil {
		t.Fatal("reserved VLAN ID accepted")
	}
	for _, source := range [][]byte{{1, 0, 0, 0, 0, 1}, {0, 0, 0, 0, 0, 0}} {
		f = append([]byte{}, base...)
		copy(f[6:12], source)
		if _, err := Parse(f, testBinding()); err == nil {
			t.Fatal("non-unicast source accepted")
		}
	}
	f = append([]byte{}, base...)
	f[0] = 2
	if _, err := Parse(f, testBinding()); !errors.Is(err, ErrIgnored) {
		t.Fatal("unapproved multicast/unicast destination accepted")
	}
}
