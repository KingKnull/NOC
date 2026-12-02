package snmp

import (
	"bytes"
	"crypto/subtle"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

type wireRequest struct {
	packet    *gosnmp.SnmpPacket
	discovery bool
	deadline  time.Time
}

// boundedConn deliberately exposes only connected net.Conn, never PacketConn:
// the library cannot accept another peer or bypass these Read/Write checks.
type boundedConn struct {
	net.Conn
	client *Client
}

func (c *boundedConn) Write(packet []byte) (int, error) {
	client := c.client
	var err error
	if client.sends >= 4*(client.cfg.Retries+1) {
		err = ErrBudget
	} else {
		err = client.guardRequest(packet)
	}
	if err == nil {
		client.sends++
		err = client.writePacket(client.runtime.Context, packet)
	}
	if err != nil {
		client.wireErr = err
		return 0, err
	}
	client.expected.deadline = client.deadline(client.runtime.Context)
	return len(packet), nil
}

func (c *boundedConn) Read(dst []byte) (int, error) {
	packet, err := c.client.readPacket(c.client.runtime.Context)
	if err == nil {
		err = c.client.guardResponse(packet)
	}
	if err == nil && len(packet) > len(dst) {
		err = ErrTooLarge
	}
	if err != nil {
		c.client.wireErr = err
		return 0, err
	}
	return copy(dst, packet), nil
}

func (c *Client) guardRequest(raw []byte) error {
	if len(raw) > maxMessageBytes {
		return ErrTooLarge
	}
	version, _, message, _, err := decodeMessage(raw)
	if err != nil {
		return err
	}
	if (c.cfg.Credentials == nil && version != versionV2c) || (c.cfg.Credentials != nil && version != versionV3) {
		return ErrProtocol
	}
	// This decoder sees only our own locally constructed request. Incoming
	// authenticated payloads are decoded by the library's authenticated send
	// path, never by its unauthenticated SnmpDecodePacket helper.
	// The library decryptor modifies its input in place. Inspect a private
	// copy so validation cannot replace the ciphertext that will be sent.
	// SnmpDecodePacket also initializes security parameters. Keep that work
	// on a disconnected inspector so it cannot reset the live sender's salt
	// counter or other request state. This is not a second polling transport.
	inspector := &gosnmp.GoSNMP{Version: c.runtime.Version, MsgFlags: c.runtime.MsgFlags, SecurityModel: c.runtime.SecurityModel, Logger: c.runtime.Logger}
	if c.runtime.SecurityParameters != nil {
		inspector.SecurityParameters = c.runtime.SecurityParameters.Copy()
	}
	packet, err := inspector.SnmpDecodePacket(append([]byte(nil), raw...))
	if err != nil {
		return ErrProtocol
	}
	discovery := version == versionV3 && message.flags&msgFlagAuth == 0
	if discovery {
		if len(c.engineID) != 0 || message.flags != msgFlagReportable || len(message.engineID) != 0 || len(message.userName) != 0 || packet.PDUType != gosnmp.GetRequest || len(packet.Variables) != 0 {
			return ErrAuth
		}
	} else {
		if packet.PDUType != gosnmp.PDUType(c.request.kind) || len(packet.Variables) != len(c.request.vars) {
			return ErrWritePDU
		}
		for i, variable := range packet.Variables {
			if variable.Type != gosnmp.Null || strings.TrimPrefix(variable.Name, ".") != string(c.request.vars[i].OID) {
				return ErrBudget
			}
		}
		if version == versionV3 && (message.flags&(msgFlagAuth|msgFlagPriv) != msgFlagAuth|msgFlagPriv || !bytes.Equal(message.engineID, c.engineID) || !bytes.Equal(message.userName, []byte(c.cfg.Credentials.UserName))) {
			return ErrAuth
		}
	}
	c.expected = wireRequest{packet: packet, discovery: discovery}
	return nil
}

func scopedContext(raw []byte) (engine, name, pdu []byte, err error) {
	tag, body, rest, err := readTLV(raw)
	if err != nil || tag != tagSequence || len(rest) != 0 {
		return nil, nil, nil, ErrMalformed
	}
	tag, engine, body, err = readTLV(body)
	if err != nil || tag != tagOctetString {
		return nil, nil, nil, ErrMalformed
	}
	tag, name, body, err = readTLV(body)
	if err != nil || tag != tagOctetString {
		return nil, nil, nil, ErrMalformed
	}
	return engine, name, body, nil
}

func (c *Client) guardResponse(raw []byte) error {
	if c.expected.packet == nil {
		return ErrUnexpected
	}
	version, community, message, pdu, err := decodeMessage(raw)
	if err != nil {
		return err
	}
	if version != int(c.expected.packet.Version) {
		return ErrAuth // a v3 request must never accept a v2c response
	}
	if version == versionV2c {
		if subtle.ConstantTimeCompare([]byte(community), []byte(c.cfg.Community)) != 1 {
			return ErrAuth
		}
		kind, response, err := parsePDU(pdu)
		if err != nil {
			return err
		}
		if kind != pduResponse || response.RequestID != int64(c.expected.packet.RequestID) {
			return ErrUnexpected
		}
		return nil
	}
	if message.msgID != int64(c.expected.packet.MsgID) || len(message.engineID) < 5 || len(message.engineID) > 32 || message.boots < 0 || message.boots > math.MaxInt32 || message.time < 0 || message.time > math.MaxInt32 {
		return ErrAuth
	}
	if c.expected.discovery {
		if message.flags&(msgFlagAuth|msgFlagPriv) != 0 || len(message.authParam) != 0 || len(message.privParam) != 0 || (len(message.userName) != 0 && !bytes.Equal(message.userName, []byte(c.cfg.Credentials.UserName))) {
			return ErrAuth
		}
		engine, name, body, err := scopedContext(message.scoped)
		if err != nil || !bytes.Equal(engine, message.engineID) || len(name) != 0 {
			return ErrProtocol
		}
		kind, response, err := parsePDU(body)
		if err != nil || kind != pduReport || response.ErrorStatus != 0 || response.ErrorIndex != 0 || (response.RequestID != int64(c.expected.packet.RequestID) && response.RequestID != 0) || len(response.Varbinds) != 1 {
			return ErrProtocol
		}
		variable := response.Varbinds[0]
		if variable.Tag != tagCounter32 || variable.Uint > math.MaxUint32 || (variable.OID != "1.3.6.1.6.3.15.1.1.4.0" && variable.OID != "1.3.6.1.6.3.15.1.1.3.0") {
			return ErrProtocol
		}
		c.engineID = append([]byte(nil), message.engineID...)
		return nil // only this nonce-bound Report may precede authentication
	}
	if c.cfg.Credentials == nil || !bytes.Equal(message.engineID, c.engineID) || !bytes.Equal(message.userName, []byte(c.cfg.Credentials.UserName)) || len(message.authParam) != authParamLen {
		return ErrAuth
	}
	if message.flags&(msgFlagAuth|msgFlagPriv) == msgFlagAuth {
		// USM time-window resynchronization reports can be authNoPriv, but
		// never ordinary values. The library still verifies their HMAC before
		// accepting parameters/retrying. Engine replacement needs fresh discovery.
		engine, name, body, err := scopedContext(message.scoped)
		if err != nil || !bytes.Equal(engine, c.engineID) || len(name) != 0 || len(message.privParam) != 0 {
			return ErrAuth
		}
		kind, response, err := parsePDU(body)
		if err != nil || kind != pduReport || response.ErrorStatus != 0 || response.ErrorIndex != 0 || (response.RequestID != int64(c.expected.packet.RequestID) && response.RequestID != 0) || len(response.Varbinds) != 1 || response.Varbinds[0].OID != "1.3.6.1.6.3.15.1.1.2.0" || response.Varbinds[0].Tag != tagCounter32 {
			return ErrAuth
		}
		return nil
	}
	if message.flags&(msgFlagAuth|msgFlagPriv) != msgFlagAuth|msgFlagPriv || len(message.privParam) != privSaltLen {
		return ErrAuth
	}
	parameters, ok := c.expected.packet.SecurityParameters.(*gosnmp.UsmSecurityParameters)
	if !ok || message.boots != int64(parameters.AuthoritativeEngineBoots) || message.time < int64(parameters.AuthoritativeEngineTime)-150 || message.time > int64(parameters.AuthoritativeEngineTime)+150 {
		return ErrAuth
	}
	return nil
}

func (c *Client) boundResponse(packet *gosnmp.SnmpPacket) (Response, error) {
	if packet == nil || c.expected.packet == nil || c.expected.discovery || packet.PDUType != gosnmp.GetResponse || packet.Version != c.expected.packet.Version || packet.RequestID != c.expected.packet.RequestID {
		return Response{}, ErrUnexpected
	}
	if len(packet.Variables) > maxVarbinds || (packet.Error == gosnmp.NoError && len(packet.Variables) == 0) || packet.Error > gosnmp.InconsistentName || (packet.Error == gosnmp.NoError && packet.ErrorIndex != 0) {
		return Response{}, ErrProtocol
	}
	if packet.Version == gosnmp.Version3 {
		parameters, ok := packet.SecurityParameters.(*gosnmp.UsmSecurityParameters)
		if !ok || parameters.UserName != c.cfg.Credentials.UserName || parameters.AuthoritativeEngineID != string(c.engineID) || packet.ContextEngineID != string(c.engineID) || packet.ContextName != "" {
			return Response{}, ErrAuth
		}
	}
	if c.request.kind == pduGetRequest && len(packet.Variables) != len(c.request.vars) {
		return Response{}, ErrProtocol
	}
	response := Response{RequestID: int64(packet.RequestID), ErrorStatus: int64(packet.Error), ErrorIndex: int64(packet.ErrorIndex)}
	for i, variable := range packet.Variables {
		value, err := libraryVarbind(variable)
		if err != nil {
			return Response{}, err
		}
		if c.request.kind == pduGetRequest && value.OID != c.request.vars[i].OID {
			return Response{}, ErrProtocol
		}
		response.Varbinds = append(response.Varbinds, value)
	}
	return response, nil
}

func libraryVarbind(variable gosnmp.SnmpPDU) (Varbind, error) {
	oid, err := ParseOID(strings.TrimPrefix(variable.Name, "."))
	if err != nil {
		return Varbind{}, ErrProtocol
	}
	value := Varbind{OID: oid, Tag: byte(variable.Type)}
	switch value.Tag {
	case tagNull, tagExceptionNoSuchObject, tagExceptionNoSuchInstance, tagExceptionEndOfMibView:
	case tagInteger:
		switch n := variable.Value.(type) {
		case int:
			value.Int = int64(n)
		case int32:
			value.Int = int64(n)
		case int64:
			value.Int = n
		default:
			return Varbind{}, ErrProtocol
		}
	case tagCounter32, tagGauge32, tagTimeTicks, tagCounter64:
		switch n := variable.Value.(type) {
		case uint:
			value.Uint = uint64(n)
		case uint32:
			value.Uint = uint64(n)
		case uint64:
			value.Uint = n
		case int:
			if n < 0 {
				return Varbind{}, ErrProtocol
			}
			value.Uint = uint64(n)
		case int64:
			if n < 0 {
				return Varbind{}, ErrProtocol
			}
			value.Uint = uint64(n)
		default:
			return Varbind{}, ErrProtocol
		}
		if value.Tag != tagCounter64 && value.Uint > math.MaxUint32 {
			return Varbind{}, ErrProtocol
		}
	case tagOctetString, tagOpaque:
		b, ok := variable.Value.([]byte)
		if !ok {
			return Varbind{}, ErrProtocol
		}
		value.Bytes = append([]byte(nil), b...)
	case tagIPAddress:
		s, ok := variable.Value.(string)
		if !ok || net.ParseIP(s).To4() == nil {
			return Varbind{}, ErrProtocol
		}
		value.Bytes = append([]byte(nil), net.ParseIP(s).To4()...)
	case tagOID:
		s, ok := variable.Value.(string)
		if !ok {
			return Varbind{}, ErrProtocol
		}
		value.OIDVal, err = ParseOID(strings.TrimPrefix(s, "."))
		if err != nil {
			return Varbind{}, ErrProtocol
		}
	default:
		return Varbind{}, ErrUnexpected
	}
	return value, nil
}

func oidAfter(next, previous OID) bool {
	a, b := strings.Split(string(next), "."), strings.Split(string(previous), ".")
	for i := 0; i < len(a) && i < len(b); i++ {
		x, xe := strconv.ParseUint(a[i], 10, 32)
		y, ye := strconv.ParseUint(b[i], 10, 32)
		if xe != nil || ye != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return len(a) > len(b)
}
