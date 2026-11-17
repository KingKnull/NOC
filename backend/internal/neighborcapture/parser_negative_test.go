package neighborcapture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func cdpTLV(typ uint16, value []byte) []byte {
	h := make([]byte, 4)
	binary.BigEndian.PutUint16(h, typ)
	binary.BigEndian.PutUint16(h[2:], uint16(4+len(value)))
	return append(h, value...)
}
func checksumCDP(pdu []byte) []byte {
	out := append([]byte{}, pdu...)
	out[2], out[3] = 0, 0
	binary.BigEndian.PutUint16(out[2:], cdpChecksum(out))
	return out
}
func testCDP(ttl byte) []byte {
	pdu := append([]byte{2, ttl, 0, 0}, cdpTLV(1, []byte("02:00:00:00:00:02"))...)
	pdu = append(pdu, cdpTLV(3, []byte("Ethernet1"))...)
	return cdpEthernet(checksumCDP(pdu))
}

func TestParserCDPStrictIdentityTLVLLCLengthAndVersions(t *testing.T) {
	for _, version := range []byte{1, 2} {
		f := testCDP(0)
		f[22] = version
		pdu := checksumCDP(f[22 : 14+int(binary.BigEndian.Uint16(f[12:]))])
		copy(f[22:], pdu)
		got, e := Parse(f, testBinding())
		if e != nil || got.Observation.RemoteChassis.Kind != "local" || got.Observation.RemoteChassis.Value != "02:00:00:00:00:02" || *got.Observation.TTLSeconds != 0 {
			t.Fatalf("Device ID was guessed or TTL zero lost: %+v %v", got, e)
		}
	}
	base := testCDP(120)
	for i := 14; i < 22; i++ {
		f := append([]byte{}, base...)
		f[i] ^= 1
		if _, e := Parse(f, testBinding()); !errors.Is(e, ErrMalformed) {
			t.Fatalf("LLC/SNAP byte%d accepted:%v", i, e)
		}
	}
	for _, length := range []uint16{0, 11, 1500} {
		f := append([]byte{}, base...)
		binary.BigEndian.PutUint16(f[12:], length)
		if _, e := Parse(f, testBinding()); !errors.Is(e, ErrMalformed) {
			t.Fatalf("bad declared length%d:%v", length, e)
		}
	}
	f := append([]byte{}, base...)
	f[22] = 3
	if _, e := Parse(f, testBinding()); !errors.Is(e, ErrUnsupported) {
		t.Fatal("version guessed", e)
	}
	goodDevice, goodPort := cdpTLV(1, []byte("device")), cdpTLV(3, []byte("port"))
	cases := map[string][]byte{
		"missing_device": goodPort, "missing_port": goodDevice, "empty_device": append(cdpTLV(1, nil), goodPort...),
		"duplicate_device":   append(append(append([]byte{}, goodDevice...), goodPort...), goodDevice...),
		"duplicate_port":     append(append(append([]byte{}, goodDevice...), goodPort...), goodPort...),
		"control_identity":   append(cdpTLV(1, []byte("device\n")), goodPort...),
		"invalid_utf8":       append(cdpTLV(1, []byte{0xff}), goodPort...),
		"oversized_identity": append(cdpTLV(1, bytes.Repeat([]byte{'d'}, 257)), goodPort...),
		"short_tlv":          {0, 1, 0, 3}, "overrun_tlv": {0, 1, 0, 30, 'a'},
		"trailing_byte": append(append(append([]byte{}, goodDevice...), goodPort...), 1),
	}
	many := append(append([]byte{}, goodDevice...), goodPort...)
	for i := 0; i < MaxTLVs; i++ {
		many = append(many, cdpTLV(42, nil)...)
	}
	cases["tlv_limit"] = many
	for name, tlvs := range cases {
		t.Run(name, func(t *testing.T) {
			pdu := checksumCDP(append([]byte{2, 120, 0, 0}, tlvs...))
			if _, e := Parse(cdpEthernet(pdu), testBinding()); e == nil {
				t.Fatal("malformed CDP accepted")
			}
		})
	}
	// Unknown, structurally bounded TLVs still participate in checksum binding.
	pdu := checksumCDP(append(append(append([]byte{2, 120, 0, 0}, goodDevice...), cdpTLV(42, []byte{1, 2, 3})...), goodPort...))
	if _, e := Parse(cdpEthernet(pdu), testBinding()); e != nil {
		t.Fatal("bounded unknown CDP TLV refused", e)
	}
}

func TestParserLLDPIdentityAndOptionalBounds(t *testing.T) {
	for _, chassis := range [][]byte{{7}, {4, 1, 2, 3, 4, 5}, {5, 2, 0x20, 1}, {7, 0xff}, append([]byte{7}, bytes.Repeat([]byte{'c'}, 256)...)} {
		if _, e := Parse(ethernet(lldpPayload(chassis, []byte{5, 'p'}, 1), 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding()); !errors.Is(e, ErrMalformed) {
			t.Fatal("invalid identity accepted", chassis, e)
		}
	}
	mandatory := lldpPayload([]byte{7, 'c'}, []byte{5, 'p'}, 1)
	mandatory = mandatory[:len(mandatory)-2]
	for _, tlv := range [][]byte{lldpTLV(4, bytes.Repeat([]byte{'a'}, 256)), lldpTLV(7, []byte{1, 2, 3}), lldpTLV(127, []byte{1, 2, 3}), {0, 1, 0}} {
		p := append(append(append([]byte{}, mandatory...), tlv...), 0, 0)
		if _, e := Parse(ethernet(p, 0x88cc, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}), testBinding()); e == nil {
			t.Fatal("malformed optional TLV accepted")
		}
	}
	f := testLLDP(1)
	f[12], f[13] = 0x08, 0x00
	if _, e := Parse(f, testBinding()); !errors.Is(e, ErrIgnored) {
		t.Fatal("neighbor destination alone admitted IP frame", e)
	}
}

func FuzzParseBounded(f *testing.F) {
	f.Add(testLLDP(0))
	f.Add(testLLDP(120))
	f.Add(testCDP(120))
	f.Add([]byte{})
	f.Add(bytes.Repeat([]byte{0xff}, 20))
	f.Fuzz(func(t *testing.T, frame []byte) {
		got, e := Parse(frame, testBinding())
		if e == nil && (got.SHA256 != Hash(frame) || got.Observation.TTLSeconds == nil || got.Observation.AgeSeconds != nil || got.Observation.LocalChassis != testBinding().LocalChassis || got.Observation.LocalPort != testBinding().LocalPort || len(frame) > MaxEthernetFrameBytes) {
			t.Fatal("successful parse violated provenance", got)
		}
	})
}
