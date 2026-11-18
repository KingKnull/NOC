package snmp

// SNMP message wrappers (RFC 3412/3416). Encoding covers only the message
// shapes a read-only manager sends; decoding accepts only manager-response
// shapes and fails closed on anything else.

const (
	versionV2c = 1
	versionV3  = 3

	msgFlagAuth       = 0x01
	msgFlagPriv       = 0x02
	msgFlagReportable = 0x04

	securityModelUSM = 3
)

// encodeV2c wraps a request PDU in a v2c message.
func encodeV2c(community string, pdu []byte) []byte {
	body := appendIntBER(nil, tagInteger, versionV2c)
	body = appendTLV(body, tagOctetString, []byte(community))
	body = append(body, pdu...)
	return appendTLV(nil, tagSequence, body)
}

// v3Message is a decoded SNMPv3 message envelope.
type v3Message struct {
	msgID     int64
	flags     byte
	engineID  []byte
	boots     int64
	time      int64
	userName  []byte
	authParam []byte
	privParam []byte
	scoped    []byte // raw scopedPDU TLV (plaintext form)
	crypted   []byte // encrypted scopedPDU payload when privacy was used
}

// encodeV3 assembles an SNMPv3 message. usm is the serialized security
// parameters; scoped is either the plaintext scopedPDU TLV (no privacy) or an
// OCTET STRING TLV wrapping the ciphertext (privacy).
func encodeV3(msgID int64, flags byte, usm, scoped []byte) []byte {
	var global []byte
	global = appendIntBER(global, tagInteger, msgID)
	global = appendIntBER(global, tagInteger, maxMessageBytes)
	global = appendTLV(global, tagOctetString, []byte{flags})
	global = appendIntBER(global, tagInteger, securityModelUSM)

	body := appendIntBER(nil, tagInteger, versionV3)
	body = appendTLV(body, tagSequence, global)
	body = appendTLV(body, tagOctetString, usm)
	body = append(body, scoped...)
	return appendTLV(nil, tagSequence, body)
}

// decodeMessage decodes an SNMP response envelope. It returns the version and
// the inner payload the client needs; write-shaped messages fail closed at the
// PDU layer.
func decodeMessage(data []byte) (version int, community string, v3 v3Message, pduPayload []byte, err error) {
	tag, body, rest, err := readTLV(data)
	if err != nil {
		return 0, "", v3, nil, err
	}
	if tag != tagSequence || len(rest) != 0 {
		return 0, "", v3, nil, ErrMalformed
	}
	t, vPayload, after, err := readTLV(body)
	if err != nil || t != tagInteger {
		return 0, "", v3, nil, ErrMalformed
	}
	ver, err := parseInteger(vPayload)
	if err != nil {
		return 0, "", v3, nil, err
	}
	switch ver {
	case versionV2c:
		t, cPayload, after, err := readTLV(after)
		if err != nil || t != tagOctetString {
			return 0, "", v3, nil, ErrMalformed
		}
		return versionV2c, string(cPayload), v3, after, nil
	case versionV3:
		t, gPayload, after, err := readTLV(after)
		if err != nil || t != tagSequence {
			return 0, "", v3, nil, ErrMalformed
		}
		msgID, flags, err := parseGlobalData(gPayload)
		if err != nil {
			return 0, "", v3, nil, err
		}
		t, usmPayload, after, err := readTLV(after)
		if err != nil || t != tagOctetString {
			return 0, "", v3, nil, ErrMalformed
		}
		usm, err := parseUSM(usmPayload)
		if err != nil {
			return 0, "", v3, nil, err
		}
		v3 = v3Message{msgID: msgID, flags: flags, engineID: usm.engineID, boots: usm.boots, time: usm.time,
			userName: usm.userName, authParam: usm.authParam, privParam: usm.privParam}
		if flags&msgFlagPriv != 0 {
			t, crypted, rest, err := readTLV(after)
			if err != nil || t != tagOctetString || len(rest) != 0 {
				return 0, "", v3, nil, ErrMalformed
			}
			v3.crypted = append([]byte(nil), crypted...)
			return versionV3, "", v3, nil, nil
		}
		// plaintext scopedPDU is a SEQUENCE TLV carried inline
		t, _, rest, err := readTLV(after)
		if err != nil || t != tagSequence || len(rest) != 0 {
			return 0, "", v3, nil, ErrMalformed
		}
		v3.scoped = append([]byte(nil), after...)
		return versionV3, "", v3, after, nil
	default:
		return 0, "", v3, nil, ErrProtocol
	}
}

func parseGlobalData(payload []byte) (int64, byte, error) {
	t, idPayload, after, err := readTLV(payload)
	if err != nil || t != tagInteger {
		return 0, 0, ErrMalformed
	}
	id, err := parseInteger(idPayload)
	if err != nil {
		return 0, 0, err
	}
	t, maxPayload, after, err := readTLV(after)
	if err != nil || t != tagInteger {
		return 0, 0, ErrMalformed
	}
	maxSize, err := parseInteger(maxPayload)
	if err != nil || maxSize < 484 {
		return 0, 0, ErrProtocol
	}
	t, flagsPayload, after, err := readTLV(after)
	if err != nil || t != tagOctetString || len(flagsPayload) != 1 {
		return 0, 0, ErrMalformed
	}
	t, modelPayload, after, err := readTLV(after)
	if err != nil || t != tagInteger || len(after) != 0 {
		return 0, 0, ErrMalformed
	}
	model, err := parseInteger(modelPayload)
	if err != nil || model != securityModelUSM {
		return 0, 0, ErrProtocol
	}
	flags := flagsPayload[0]
	if flags&^(msgFlagAuth|msgFlagPriv|msgFlagReportable) != 0 {
		return 0, 0, ErrProtocol
	}
	if flags&msgFlagPriv != 0 && flags&msgFlagAuth == 0 {
		return 0, 0, ErrProtocol // noPrivAuth is refused: authPriv only
	}
	return id, flags, nil
}

type usmFields struct {
	engineID  []byte
	boots     int64
	time      int64
	userName  []byte
	authParam []byte
	privParam []byte
}

func parseUSM(payload []byte) (usmFields, error) {
	var u usmFields
	tag, body, rest, err := readTLV(payload)
	if err != nil || tag != tagSequence || len(rest) != 0 {
		return u, ErrMalformed
	}
	t, e, body, err := readTLV(body)
	if err != nil || t != tagOctetString {
		return u, ErrMalformed
	}
	u.engineID = append([]byte(nil), e...)
	t, b, body, err := readTLV(body)
	if err != nil || t != tagInteger {
		return u, ErrMalformed
	}
	if u.boots, err = parseInteger(b); err != nil {
		return u, err
	}
	t, tm, body, err := readTLV(body)
	if err != nil || t != tagInteger {
		return u, ErrMalformed
	}
	if u.time, err = parseInteger(tm); err != nil {
		return u, err
	}
	t, n, body, err := readTLV(body)
	if err != nil || t != tagOctetString {
		return u, ErrMalformed
	}
	u.userName = append([]byte(nil), n...)
	t, a, body, err := readTLV(body)
	if err != nil || t != tagOctetString || (len(a) != 0 && len(a) != 12) {
		return u, ErrMalformed
	}
	u.authParam = append([]byte(nil), a...)
	t, p, body, err := readTLV(body)
	if err != nil || t != tagOctetString || len(body) != 0 {
		return u, ErrMalformed
	}
	u.privParam = append([]byte(nil), p...)
	return u, nil
}

func encodeUSM(u usmFields) []byte {
	body := appendTLV(nil, tagOctetString, u.engineID)
	body = appendIntBER(body, tagInteger, u.boots)
	body = appendIntBER(body, tagInteger, u.time)
	body = appendTLV(body, tagOctetString, u.userName)
	body = appendTLV(body, tagOctetString, u.authParam)
	body = appendTLV(body, tagOctetString, u.privParam)
	return appendTLV(nil, tagSequence, body)
}

// tlvAt decodes one element at an absolute offset for position tracking.
func tlvAt(data []byte, off int) (tag byte, payloadStart, next int, err error) {
	if off < 0 || off+2 > len(data) {
		return 0, 0, 0, ErrMalformed
	}
	tag = data[off]
	if tag&0x1f == 0x1f {
		return 0, 0, 0, ErrMalformed
	}
	l := int(data[off+1])
	head := off + 2
	if l&0x80 != 0 {
		n := l & 0x7f
		if n == 0 || n > 4 || off+2+n > len(data) {
			return 0, 0, 0, ErrMalformed
		}
		l = 0
		for _, b := range data[off+2 : off+2+n] {
			l = l<<8 | int(b)
		}
		head = off + 2 + n
		if l < 0x80 {
			return 0, 0, 0, ErrMalformed
		}
	}
	if l > maxTLSPayload || head+l > len(data) {
		return 0, 0, 0, ErrTooLarge
	}
	return tag, head, head + l, nil
}

// findAuthField returns the absolute offset of the 12-byte USM auth parameter
// value inside a serialized SNMPv3 message, or -1 when the shape is wrong.
func findAuthField(msg []byte) int {
	tag, seq, end, err := tlvAt(msg, 0)
	if err != nil || tag != tagSequence || end != len(msg) {
		return -1
	}
	_, _, pos, err := tlvAt(msg, seq) // version
	if err != nil {
		return -1
	}
	_, _, pos, err = tlvAt(msg, pos) // globalData
	if err != nil {
		return -1
	}
	tag, usmValue, _, err := tlvAt(msg, pos) // securityParameters OCTET STRING
	if err != nil || tag != tagOctetString {
		return -1
	}
	tag, inner, _, err := tlvAt(msg, usmValue) // USM SEQUENCE
	if err != nil || tag != tagSequence {
		return -1
	}
	for i := 0; i < 5; i++ {
		tag, start, next, err := tlvAt(msg, inner)
		if err != nil {
			return -1
		}
		if i == 4 {
			if tag != tagOctetString {
				return -1
			}
			return start
		}
		inner = next
	}
	return -1
}

// zeroAuthParams returns the message with the USM auth parameter value
// zeroed, for digest verification per RFC 3414 §7.3.1.
func zeroAuthParams(msg []byte) []byte {
	off := findAuthField(msg)
	if off < 0 {
		return msg
	}
	out := append([]byte(nil), msg...)
	copy(out[off:off+authParamLen], make([]byte, authParamLen))
	return out
}

// encodeScoped assembles the plaintext scopedPDU TLV around a request PDU.
func encodeScoped(engineID, context []byte, pdu []byte) []byte {
	body := appendTLV(nil, tagOctetString, engineID)
	body = appendTLV(body, tagOctetString, context)
	body = append(body, pdu...)
	return appendTLV(nil, tagSequence, body)
}

// parseScoped extracts the inner PDU payload from a plaintext scopedPDU TLV.
func parseScoped(scoped []byte) ([]byte, error) {
	tag, body, rest, err := readTLV(scoped)
	if err != nil || tag != tagSequence || len(rest) != 0 {
		return nil, ErrMalformed
	}
	t, _, body, err := readTLV(body)
	if err != nil || t != tagOctetString {
		return nil, ErrMalformed
	}
	t, _, body, err = readTLV(body)
	if err != nil || t != tagOctetString {
		return nil, ErrMalformed
	}
	return body, nil
}
