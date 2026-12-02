// Package snmp is a bounded, read-only SNMP/MIB acquisition engine.
//
// Read-only by construction: requests can only be GET, GETNEXT and GETBULK
// (ADR-041). The codec never constructs SET or any other write PDU, and any
// received message carrying one fails closed. All acquisition budgets are
// finite and explicit; nothing is inferred from silence or truncation.
package snmp

import (
	"errors"
	"fmt"
	"strconv"
)

// BER tag numbers used by SNMP (single-byte tags only; high-tag-number and
// constructed-octet encodings are rejected).
const (
	tagInteger     = 0x02
	tagOctetString = 0x04
	tagNull        = 0x05
	tagOID         = 0x06
	tagSequence    = 0x30
	tagIPAddress   = 0x40
	tagCounter32   = 0x41
	tagGauge32     = 0x42
	tagTimeTicks   = 0x43
	tagOpaque      = 0x44
	tagCounter64   = 0x46

	pduGetRequest     = 0xa0
	pduGetNextRequest = 0xa1
	pduResponse       = 0xa2
	pduSetRequest     = 0xa3
	pduTrapV1         = 0xa4
	pduGetBulkRequest = 0xa5
	pduInformRequest  = 0xa6
	pduTrapV2         = 0xa7
	pduReport         = 0xa8
)

// Strict decoding bounds (ADR-041).
const (
	maxMessageBytes = 65535
	maxTLSPayload   = 65000
	maxOIDArcs      = 32
	maxOIDBytes     = 256
	maxIntegerBytes = 8
)

var (
	ErrMalformed  = errors.New("snmp: malformed BER element")
	ErrTooLarge   = errors.New("snmp: element exceeds read-only bounds")
	ErrWritePDU   = errors.New("snmp: write/unsupported PDU refused")
	ErrBudget     = errors.New("snmp: acquisition budget exceeded")
	ErrAuth       = errors.New("snmp: authentication or privacy failure")
	ErrAuthority  = errors.New("snmp: current acquisition authority unavailable")
	ErrProtocol   = errors.New("snmp: protocol violation")
	ErrUnexpected = errors.New("snmp: unexpected response")
)

// appendTLV appends one minimal-length BER element.
func appendTLV(dst []byte, tag byte, payload []byte) []byte {
	dst = append(dst, tag)
	dst = appendLength(dst, len(payload))
	return append(dst, payload...)
}

func appendLength(dst []byte, n int) []byte {
	switch {
	case n < 0x80:
		return append(dst, byte(n))
	case n <= 0xff:
		return append(dst, 0x81, byte(n))
	case n <= 0xffff:
		return append(dst, 0x82, byte(n>>8), byte(n))
	case n <= 0xffffff:
		return append(dst, 0x83, byte(n>>16), byte(n>>8), byte(n))
	default:
		return append(dst, 0x84, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
}

// readTLV decodes one element with strict bounds and returns the rest.
func readTLV(data []byte) (tag byte, payload, rest []byte, err error) {
	if len(data) < 2 {
		return 0, nil, nil, ErrMalformed
	}
	tag = data[0]
	if tag&0x1f == 0x1f {
		return 0, nil, nil, ErrMalformed // high-tag-number form refused
	}
	l := int(data[1])
	head := 2
	if l&0x80 != 0 {
		n := l & 0x7f
		if n == 0 || n > 4 || len(data) < 2+n {
			return 0, nil, nil, ErrMalformed // indefinite or truncated length
		}
		l = 0
		for _, b := range data[2 : 2+n] {
			l = l<<8 | int(b)
		}
		head = 2 + n
		if l < 0x80 {
			return 0, nil, nil, ErrMalformed // non-minimal length refused
		}
	}
	if l > maxTLSPayload || len(data) < head+l {
		return 0, nil, nil, ErrTooLarge
	}
	return tag, data[head : head+l], data[head+l:], nil
}

// appendIntBER encodes a signed integer with minimal two's-complement form.
func appendIntBER(dst []byte, tag byte, v int64) []byte {
	var buf [maxInteger]byte
	n := putIntBER(buf[:], v)
	return appendTLV(dst, tag, buf[:n])
}

const maxInteger = 8

func putIntBER(buf []byte, v int64) int {
	var tmp [maxInteger]byte
	i := maxInteger - 1
	tmp[i] = byte(v)
	x := v >> 8
	for (v >= 0 && x != 0) || (v < 0 && x != -1) {
		i--
		tmp[i] = byte(x)
		x >>= 8
	}
	if (v >= 0 && tmp[i]&0x80 != 0) || (v < 0 && tmp[i]&0x80 == 0) {
		i--
		tmp[i] = byte(v >> 63) // sign octet: 0x00 or 0xff
	}
	copy(buf, tmp[i:])
	return maxInteger - i
}

func parseInteger(payload []byte) (int64, error) {
	if len(payload) == 0 || len(payload) > maxIntegerBytes {
		return 0, ErrMalformed
	}
	var v int64
	if payload[0]&0x80 != 0 {
		v = -1
	}
	for _, b := range payload {
		v = v<<8 | int64(b)
	}
	return v, nil
}

func parseUint(payload []byte) (uint64, error) {
	if len(payload) == 0 || len(payload) > maxIntegerBytes+1 {
		return 0, ErrMalformed
	}
	if len(payload) == maxIntegerBytes+1 && payload[0] != 0 {
		return 0, ErrTooLarge
	}
	var v uint64
	for _, b := range payload {
		v = v<<8 | uint64(b)
	}
	return v, nil
}

func appendUintBER(dst []byte, tag byte, v uint64) []byte {
	var tmp [9]byte
	i := 8
	tmp[i] = byte(v)
	for x := v >> 8; x != 0; x >>= 8 {
		i--
		tmp[i] = byte(x)
	}
	if tmp[i]&0x80 != 0 {
		i--
		tmp[i] = 0x00
	}
	return appendTLV(dst, tag, tmp[i:9])
}

// OID is a canonical dotted-decimal object identifier ("1.3.6.1.2.1").
type OID string

// ParseOID validates a dotted-decimal identifier with strict bounds.
func ParseOID(s string) (OID, error) {
	if len(s) == 0 || len(s) > maxOIDBytes || s[0] == '.' {
		return "", ErrMalformed
	}
	var out [maxOIDArcs]uint32
	n := 0
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '.' {
			if i == start {
				return "", ErrMalformed // empty arc
			}
			seg := s[start:i]
			if len(seg) > 1 && seg[0] == '0' {
				return "", ErrMalformed // non-canonical arc
			}
			v, err := strconv.ParseUint(seg, 10, 32)
			if err != nil || v > 0xffffffff {
				return "", ErrMalformed
			}
			if n >= maxOIDArcs {
				return "", ErrTooLarge
			}
			out[n] = uint32(v)
			n++
			start = i + 1
		}
	}
	if n < 2 || out[0] > 2 || (out[0] < 2 && out[1] >= 40) {
		return "", ErrMalformed
	}
	return OID(s), nil
}

func appendOID(dst []byte, oid OID) []byte {
	var buf [maxOIDBytes]byte
	n := 0
	var arcs [maxOIDArcs]uint32
	count := 0
	start := 0
	s := string(oid)
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '.' {
			v, _ := strconv.ParseUint(s[start:i], 10, 32)
			arcs[count] = uint32(v)
			count++
			start = i + 1
		}
	}
	n += putBase128(buf[n:], uint64(arcs[0])*40+uint64(arcs[1]))
	for _, a := range arcs[2:count] {
		n += putBase128(buf[n:], uint64(a))
	}
	return appendTLV(dst, tagOID, buf[:n])
}

func putBase128(buf []byte, v uint64) int {
	if v == 0 {
		buf[0] = 0
		return 1
	}
	n := 0
	for x := v; x != 0; x >>= 7 {
		n++
	}
	for i := n - 1; i >= 0; i-- {
		b := byte(v >> (7 * i))
		if i != 0 {
			b |= 0x80
		}
		buf[n-1-i] = b
	}
	return n
}

func parseOID(payload []byte) (OID, error) {
	if len(payload) == 0 || len(payload) > maxOIDBytes {
		return "", ErrMalformed
	}
	subids := []uint64{}
	cur := uint64(0)
	saw := false
	for _, b := range payload {
		if len(subids) >= maxOIDArcs {
			return "", ErrTooLarge
		}
		cur = cur<<7 | uint64(b&0x7f)
		if cur > 0xffffffff {
			return "", ErrTooLarge
		}
		saw = true
		if b&0x80 == 0 {
			subids = append(subids, cur)
			cur, saw = 0, false
		}
	}
	if saw || len(subids) < 1 {
		return "", ErrMalformed // truncated base-128
	}
	arcs := []uint64{subids[0] / 40, subids[0] % 40}
	if arcs[0] > 2 {
		arcs[0], arcs[1] = 2, subids[0]-80
	}
	arcs = append(arcs, subids[1:]...)
	out := ""
	for i, a := range arcs {
		if i > 0 {
			out += "."
		}
		out += strconv.FormatUint(a, 10)
	}
	oid, err := ParseOID(out)
	if err != nil {
		return "", err
	}
	return oid, nil
}

// value is one decoded varbind payload.
type value struct {
	tag      byte
	signed   int64
	unsigned uint64
	bytes    []byte
	oid      OID
}

func (v value) String() string {
	switch v.tag {
	case tagNull:
		return "NULL"
	case tagInteger:
		return strconv.FormatInt(v.signed, 10)
	case tagOID:
		return string(v.oid)
	case tagIPAddress, tagOctetString, tagOpaque:
		return fmt.Sprintf("%q", v.bytes)
	default:
		return strconv.FormatUint(v.unsigned, 10)
	}
}
