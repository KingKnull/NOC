package snmp

import "strconv"

// Varbind is one OID/value pair. Values are typed by their BER application
// tag. Only the decoded forms produced by ParseResponse are exposed; there is
// no API that constructs a write request (ADR-041).
type Varbind struct {
	OID    OID
	Tag    byte // tagInteger, tagOctetString, tagNull, tagOID, tagCounter32, ...
	Int    int64
	Uint   uint64
	Bytes  []byte
	OIDVal OID
}

// String renders the decoded value for observations and diagnostics.
func (v Varbind) String() string {
	switch v.Tag {
	case tagNull:
		return "NULL"
	case tagInteger:
		return strconv.FormatInt(v.Int, 10)
	case tagOID:
		return string(v.OIDVal)
	case tagCounter32, tagGauge32, tagTimeTicks, tagCounter64:
		return strconv.FormatUint(v.Uint, 10)
	case tagExceptionNoSuchObject:
		return "noSuchObject"
	case tagExceptionNoSuchInstance:
		return "noSuchInstance"
	case tagExceptionEndOfMibView:
		return "endOfMibView"
	default:
		return strconv.Quote(string(v.Bytes))
	}
}

// Varbind constructors for request encoding. Requests are read-only by
// construction: the only exported request builders are Get, GetNext and
// GetBulk, and the PDU encoder refuses every other PDU kind.
func Get(oid OID) Request {
	return Request{kind: pduGetRequest, vars: []Varbind{{OID: oid, Tag: tagNull}}}
}
func GetNext(oid OID) Request {
	return Request{kind: pduGetNextRequest, vars: []Varbind{{OID: oid, Tag: tagNull}}}
}

// Request is an untransmitted, read-only SNMP request. Build it with Get,
// GetNext or GetBulk; there is no builder for any write PDU.
type Request struct {
	kind           byte
	vars           []Varbind
	maxRepetitions uint32
	nonRepeaters   uint32
}

// GetBulk builds a GETBULK request with finite repetition bounds. Both
// non-repeaters and max-repetitions are clamped to the read-only walk budget.
func GetBulk(nonRepeaters, maxRepetitions uint32, oids ...OID) Request {
	if nonRepeaters > uint32(len(oids)) {
		nonRepeaters = uint32(len(oids))
	}
	if maxRepetitions > maxWalkRepetitions {
		maxRepetitions = maxWalkRepetitions
	}
	r := Request{kind: pduGetBulkRequest, nonRepeaters: nonRepeaters, maxRepetitions: maxRepetitions}
	for _, o := range oids {
		r.vars = append(r.vars, Varbind{OID: o, Tag: tagNull})
	}
	return r
}

const maxWalkRepetitions = 25

const (
	tagExceptionNoSuchObject   = 0x80
	tagExceptionNoSuchInstance = 0x81
	tagExceptionEndOfMibView   = 0x82
)

// maxVarbinds bounds any single request or response.
const maxVarbinds = 64

func appendVarbinds(dst []byte, vars []Varbind) []byte {
	for _, v := range vars {
		item := appendOID(nil, v.OID)
		switch v.Tag {
		case tagNull:
			item = appendTLV(item, tagNull, nil)
		case tagInteger:
			item = appendIntBER(item, tagInteger, v.Int)
		default:
			item = appendTLV(item, v.Tag, v.Bytes)
		}
		dst = appendTLV(dst, tagSequence, item)
	}
	return dst
}

func parseVarbinds(payload []byte) ([]Varbind, error) {
	var vars []Varbind
	for len(payload) > 0 {
		tag, item, rest, err := readTLV(payload)
		if err != nil {
			return nil, err
		}
		if tag != tagSequence {
			return nil, ErrMalformed
		}
		oidTag, oidPayload, after, err := readTLV(item)
		if err != nil || oidTag != tagOID {
			return nil, ErrMalformed
		}
		oid, err := parseOID(oidPayload)
		if err != nil {
			return nil, err
		}
		vTag, vPayload, after2, err := readTLV(after)
		if err != nil || len(after2) != 0 {
			return nil, ErrMalformed
		}
		v := Varbind{OID: oid, Tag: vTag}
		switch vTag {
		case tagExceptionNoSuchObject, tagExceptionNoSuchInstance, tagExceptionEndOfMibView:
			if len(vPayload) != 0 {
				return nil, ErrMalformed
			}
		case tagNull:
			if len(vPayload) != 0 {
				return nil, ErrMalformed
			}
		case tagInteger:
			v.Int, err = parseInteger(vPayload)
			if err != nil {
				return nil, err
			}
		case tagCounter32, tagGauge32, tagTimeTicks, tagCounter64:
			v.Uint, err = parseUint(vPayload)
			if err != nil {
				return nil, err
			}
		case tagOctetString, tagIPAddress, tagOpaque:
			v.Bytes = append([]byte(nil), vPayload...)
		case tagOID:
			v.OIDVal, err = parseOID(vPayload)
			if err != nil {
				return nil, err
			}
		default:
			return nil, ErrUnexpected
		}
		vars = append(vars, v)
		if len(vars) > maxVarbinds {
			return nil, ErrTooLarge
		}
		payload = rest
	}
	return vars, nil
}

// encodePDU serializes a request PDU. Every PDU kind outside GET/GETNEXT/
// GETBULK is refused here, which makes write operations unconstructible.
func (r Request) encodePDU(requestID int32) ([]byte, error) {
	var body []byte
	switch r.kind {
	case pduGetRequest, pduGetNextRequest, pduGetBulkRequest:
	default:
		return nil, ErrWritePDU
	}
	if len(r.vars) < 1 || len(r.vars) > maxVarbinds {
		return nil, ErrBudget
	}
	body = appendIntBER(body, tagInteger, int64(requestID))
	if r.kind == pduGetBulkRequest {
		body = appendIntBER(body, tagInteger, int64(r.nonRepeaters))
		body = appendIntBER(body, tagInteger, int64(r.maxRepetitions))
	} else {
		body = appendIntBER(body, tagInteger, 0) // error-status
		body = appendIntBER(body, tagInteger, 0) // error-index
	}
	body = appendTLV(body, tagSequence, appendVarbinds(nil, r.vars))
	return appendTLV(nil, r.kind, body), nil
}

// Response is a decoded RESPONSE/REPORT PDU. Write PDUs are refused at parse.
type Response struct {
	Report      bool
	RequestID   int64
	ErrorStatus int64
	ErrorIndex  int64
	Varbinds    []Varbind
}

func parsePDU(payload []byte) (byte, Response, error) {
	tag, body, rest, err := readTLV(payload)
	if err != nil {
		return 0, Response{}, err
	}
	if len(rest) != 0 {
		return 0, Response{}, ErrMalformed
	}
	switch tag {
	case pduResponse, pduReport:
	default:
		// SET, TRAP, INFORM and any request PDU in a response position fail closed.
		return 0, Response{}, ErrWritePDU
	}
	t, idPayload, after, err := readTLV(body)
	if err != nil || t != tagInteger {
		return 0, Response{}, ErrMalformed
	}
	id, err := parseInteger(idPayload)
	if err != nil {
		return 0, Response{}, err
	}
	t, statusPayload, after, err := readTLV(after)
	if err != nil || t != tagInteger {
		return 0, Response{}, ErrMalformed
	}
	status, err := parseInteger(statusPayload)
	if err != nil {
		return 0, Response{}, err
	}
	t, indexPayload, after, err := readTLV(after)
	if err != nil || t != tagInteger {
		return 0, Response{}, ErrMalformed
	}
	index, err := parseInteger(indexPayload)
	if err != nil {
		return 0, Response{}, err
	}
	t, varsPayload, after, err := readTLV(after)
	if err != nil || t != tagSequence || len(after) != 0 {
		return 0, Response{}, ErrMalformed
	}
	vars, err := parseVarbinds(varsPayload)
	if err != nil {
		return 0, Response{}, err
	}
	return tag, Response{Report: tag == pduReport, RequestID: id, ErrorStatus: status, ErrorIndex: index, Varbinds: vars}, nil
}
