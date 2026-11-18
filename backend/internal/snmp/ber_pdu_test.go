package snmp

import (
	"errors"
	"testing"
)

func TestBERIntegerRoundTripMinimal(t *testing.T) {
	cases := []struct {
		v    int64
		want []byte
	}{
		{0, []byte{0x00}},
		{1, []byte{0x01}},
		{127, []byte{0x7f}},
		{128, []byte{0x00, 0x80}},
		{255, []byte{0x00, 0xff}},
		{256, []byte{0x01, 0x00}},
		{-1, []byte{0xff}},
		{-128, []byte{0x80}},
		{-129, []byte{0xff, 0x7f}},
		{-256, []byte{0xff, 0x00}},
		{2147483647, []byte{0x7f, 0xff, 0xff, 0xff}},
		{-2147483648, []byte{0x80, 0x00, 0x00, 0x00}},
	}
	for _, c := range cases {
		out := appendIntBER(nil, tagInteger, c.v)
		tag, payload, rest, err := readTLV(out)
		if err != nil || tag != tagInteger || len(rest) != 0 {
			t.Fatalf("v=%d encode shape: %x %v", c.v, out, err)
		}
		if string(payload) != string(c.want) {
			t.Fatalf("v=%d minimal encoding: got %x want %x", c.v, payload, c.want)
		}
		back, err := parseInteger(payload)
		if err != nil || back != c.v {
			t.Fatalf("v=%d round trip: got %v %v", c.v, back, err)
		}
	}
}

func TestBERUintRoundTrip(t *testing.T) {
	for _, v := range []uint64{0, 1, 127, 128, 255, 4294967295, 1 << 63} {
		out := appendUintBER(nil, tagCounter64, v)
		tag, payload, rest, err := readTLV(out)
		if err != nil || tag != tagCounter64 || len(rest) != 0 {
			t.Fatalf("v=%d encode shape: %v", v, err)
		}
		back, err := parseUint(payload)
		if err != nil || back != v {
			t.Fatalf("v=%d round trip: got %v %v", v, back, err)
		}
	}
}

func TestBEROIDRoundTrip(t *testing.T) {
	oids := []string{"1.3.6.1.2.1.1.1.0", "1.0.8802.1.1.2.1.4.1.1.10.0.10.2", "2.999.3", "1.0"}
	for _, s := range oids {
		oid, err := ParseOID(s)
		if err != nil {
			t.Fatalf("ParseOID(%q): %v", s, err)
		}
		out := appendOID(nil, oid)
		tag, payload, rest, err := readTLV(out)
		if err != nil || tag != tagOID || len(rest) != 0 {
			t.Fatalf("oid %q encode shape: %v", s, err)
		}
		back, err := parseOID(payload)
		if err != nil || string(back) != s {
			t.Fatalf("oid %q round trip: got %q %v", s, back, err)
		}
	}
}

func TestBEROIDStrict(t *testing.T) {
	for _, s := range []string{"", ".1.3", "1.", "1..3", "01.2", "1.3.99999999999999999999", "1.3.-1"} {
		if _, err := ParseOID(s); err == nil {
			t.Fatalf("ParseOID(%q) accepted invalid input", s)
		}
	}
	// truncated base-128
	if _, err := parseOID([]byte{0x2b, 0x86}); err == nil {
		t.Fatal("truncated base-128 accepted")
	}
}

func TestBERTLVBounds(t *testing.T) {
	// non-minimal length refused
	if _, _, _, err := readTLV([]byte{0x04, 0x81, 0x01, 0x61}); err == nil {
		t.Fatal("non-minimal length accepted")
	}
	// indefinite length refused
	if _, _, _, err := readTLV([]byte{0x04, 0x80, 0x61, 0x00}); err == nil {
		t.Fatal("indefinite length accepted")
	}
	// high-tag-number refused
	if _, _, _, err := readTLV([]byte{0x1f, 0x01, 0x00}); err == nil {
		t.Fatal("high-tag-number form accepted")
	}
	// oversize payload refused
	if _, _, _, err := readTLV([]byte{0x04, 0x82, 0xff, 0xff, 0x00}); err == nil {
		t.Fatal("oversize element accepted")
	}
	// truncated
	if _, _, _, err := readTLV([]byte{0x04, 0x05, 0x00}); err == nil {
		t.Fatal("truncated element accepted")
	}
}

func TestPDUWriteRefusal(t *testing.T) {
	// No exported builder constructs a write request; Request with a write
	// kind must be refused at encode even when built in-package.
	r := Request{kind: pduSetRequest, vars: []Varbind{{OID: mustOID("1.3.6.1.2.1.1.1.0"), Tag: tagNull}}}
	if _, err := r.encodePDU(1); !errors.Is(err, ErrWritePDU) {
		t.Fatalf("SET request encoded: %v", err)
	}
	// A write PDU in response position fails closed.
	setPDU := appendIntBER(nil, tagInteger, 1)
	setPDU = appendIntBER(setPDU, tagInteger, 0)
	setPDU = appendIntBER(setPDU, tagInteger, 0)
	setPDU = appendTLV(setPDU, tagSequence, appendVarbinds(nil, []Varbind{{OID: mustOID("1.3.6.1.2.1.1.1.0"), Tag: tagInteger, Int: 1}}))
	setPDU = appendTLV(nil, pduSetRequest, setPDU)
	if _, _, err := parsePDU(setPDU); !errors.Is(err, ErrWritePDU) {
		t.Fatalf("SET response accepted: %v", err)
	}
	trap := appendTLV(nil, pduTrapV1, nil)
	if _, _, err := parsePDU(trap); !errors.Is(err, ErrWritePDU) {
		t.Fatalf("TRAP accepted in response position: %v", err)
	}
}

func TestPDURoundTrip(t *testing.T) {
	req := GetBulk(0, 25, mustOID("1.0.8802.1.1.2.1.4.1.1.10"))
	pdu, err := req.encodePDU(42)
	if err != nil {
		t.Fatal(err)
	}
	tag, body, rest, err := readTLV(pdu)
	if err != nil || tag != pduGetBulkRequest || len(rest) != 0 {
		t.Fatalf("bulk encode shape: %v", err)
	}
	// request-id
	tg, p, body, err := readTLV(body)
	if err != nil || tg != tagInteger {
		t.Fatal("request-id shape")
	}
	if v, _ := parseInteger(p); v != 42 {
		t.Fatalf("request-id=%d", v)
	}
	// non-repeaters + max-repetitions
	tg, p, body, err = readTLV(body)
	if err != nil || tg != tagInteger {
		t.Fatal("non-repeaters shape")
	}
	if v, _ := parseInteger(p); v != 0 {
		t.Fatalf("non-repeaters=%d", v)
	}
	tg, p, body, err = readTLV(body)
	if err != nil || tg != tagInteger {
		t.Fatal("max-repetitions shape")
	}
	if v, _ := parseInteger(p); v != 25 {
		t.Fatalf("max-repetitions=%d", v)
	}

	// response with exception value
	resp := appendIntBER(nil, tagInteger, 42)
	resp = appendIntBER(resp, tagInteger, 0)
	resp = appendIntBER(resp, tagInteger, 0)
	resp = appendTLV(resp, tagSequence, appendVarbinds(nil, []Varbind{
		{OID: mustOID("1.3.6.1.2.1.1.1.0"), Tag: tagOctetString, Bytes: []byte("x")},
		{OID: mustOID("1.3.6.1.2.1.1.2.0"), Tag: tagExceptionNoSuchInstance},
	}))
	resp = appendTLV(nil, pduResponse, resp)
	kind, parsed, err := parsePDU(resp)
	if err != nil || kind != pduResponse || parsed.RequestID != 42 || len(parsed.Varbinds) != 2 {
		t.Fatalf("response parse: %v %+v", err, parsed)
	}
	if parsed.Varbinds[1].Tag != tagExceptionNoSuchInstance {
		t.Fatalf("exception lost: %+v", parsed.Varbinds[1])
	}
}

func TestVarbindLimits(t *testing.T) {
	vars := make([]Varbind, maxVarbinds+1)
	for i := range vars {
		vars[i] = Varbind{OID: mustOID("1.3.6.1.2.1.1.1.0"), Tag: tagNull}
	}
	payload := appendVarbinds(nil, vars)
	if _, err := parseVarbinds(payload); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized varbind list accepted: %v", err)
	}
	req := Request{kind: pduGetRequest, vars: vars}
	if _, err := req.encodePDU(1); !errors.Is(err, ErrBudget) {
		t.Fatalf("oversized request encoded: %v", err)
	}
}

func TestMessageV2cRoundTrip(t *testing.T) {
	pdu, err := Get(mustOID("1.3.6.1.2.1.1.1.0")).encodePDU(7)
	if err != nil {
		t.Fatal(err)
	}
	msg := encodeV2c("pub-community", pdu)
	version, community, _, payload, err := decodeMessage(msg)
	if err != nil || version != versionV2c || community != "pub-community" || len(payload) == 0 {
		t.Fatalf("v2c round trip: %v %d %q", err, version, community)
	}
	req, err := parseTestRequest(payload)
	if err != nil || req.kind != pduGetRequest || req.reqID != 7 || len(req.vars) != 1 {
		t.Fatalf("inner PDU: %v %+v", err, req)
	}
}
