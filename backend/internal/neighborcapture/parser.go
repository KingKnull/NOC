// Package neighborcapture parses reported Ethernet neighbor advertisements and
// captures them passively. Local identities always come from an approved binding.
package neighborcapture

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"

	"noc.local/platform/internal/topology"
)

const MaxEthernetFrameBytes = 9216
const MaxTLVs = 64

var ErrMalformed = errors.New("malformed bounded neighbor frame")
var ErrIgnored = errors.New("frame is not a supported neighbor advertisement")
var ErrUnsupported = errors.New("neighbor capture or identity encoding is unsupported")
var ErrOptions = errors.New("invalid bounded neighbor capture configuration")

type Binding struct {
	InterfaceName string            `json:"interface_name"`
	LocalChassis  topology.Identity `json:"local_chassis"`
	LocalPort     topology.Identity `json:"local_port"`
}

func (b Binding) Validate() error {
	// Linux names are bounded bytes; forbid path/config ambiguity and controls.
	if len(b.InterfaceName) < 1 || len(b.InterfaceName) > 15 || b.InterfaceName == "." || b.InterfaceName == ".." || b.LocalChassis.Validate(true) != nil || b.LocalPort.Validate(false) != nil {
		return ErrOptions
	}
	for _, c := range []byte(b.InterfaceName) {
		if c <= 32 || c >= 127 || c == '/' || c == ':' || c == '\\' {
			return ErrOptions
		}
	}
	return nil
}

type Parsed struct {
	SHA256      string               `json:"sha256"`
	SourceMAC   string               `json:"source_mac"`
	Observation topology.Observation `json:"observation"`
}

func Hash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// sourceRowID identifies the reported typed adjacency, independently of mutable
// TTLs, optional TLVs and frame padding. The raw SHA remains separate provenance.
func sourceRowID(o topology.Observation) string {
	raw, _ := json.Marshal(map[string]any{"protocol": o.Protocol, "local_chassis": o.LocalChassis, "local_port": o.LocalPort, "remote_chassis": o.RemoteChassis, "remote_port": o.RemotePort})
	return "neighbor:" + Hash(raw)
}

// RowID scopes the exact typed adjacency to the explicitly governed observer.
// The caller supplies a validated profile observer UUID; Capture and Result
// validation enforce that profile. Typed chassis aliases are not unique assets.
func RowID(observerID string, o topology.Observation) string {
	return observerID + ":" + sourceRowID(o)
}

func lldpDestination(mac []byte) bool {
	return len(mac) == 6 && bytes.Equal(mac[:5], []byte{1, 0x80, 0xc2, 0, 0}) && (mac[5] == 0 || mac[5] == 3 || mac[5] == 0x0e)
}

var cdpDestination = []byte{1, 0, 0x0c, 0xcc, 0xcc, 0xcc}

// Parse retains TTL zero withdrawal. It never fills source-cache age or uses a
// frame source MAC as the deployment's local chassis identity.
func Parse(frame []byte, binding Binding) (Parsed, error) {
	var out Parsed
	if err := binding.Validate(); err != nil {
		return out, err
	}
	if len(frame) < 14 || len(frame) > MaxEthernetFrameBytes {
		return out, ErrMalformed
	}
	destination := frame[:6]
	if !lldpDestination(destination) && !bytes.Equal(destination, cdpDestination) {
		return out, ErrIgnored
	}
	source := frame[6:12]
	if source[0]&1 != 0 || bytes.Equal(source, make([]byte, 6)) {
		return out, ErrMalformed
	}
	typeOrLength, offset, tags := int(binary.BigEndian.Uint16(frame[12:14])), 14, 0
	for typeOrLength == 0x8100 || typeOrLength == 0x88a8 {
		if tags == 2 || len(frame)-offset < 4 || binary.BigEndian.Uint16(frame[offset:offset+2])&0xfff == 0xfff {
			return out, ErrMalformed
		}
		typeOrLength = int(binary.BigEndian.Uint16(frame[offset+2 : offset+4]))
		offset += 4
		tags++
	}
	var chassis, port topology.Identity
	var ttl int
	var protocol string
	var err error
	if typeOrLength == 0x88cc && lldpDestination(destination) {
		protocol = "lldp"
		chassis, port, ttl, err = parseLLDP(frame[offset:])
	} else if typeOrLength <= 1500 && bytes.Equal(destination, cdpDestination) {
		if typeOrLength < 12 || typeOrLength > len(frame)-offset {
			return out, ErrMalformed
		}
		protocol = "cdp"
		chassis, port, ttl, err = parseCDP(frame[offset : offset+typeOrLength])
	} else {
		return out, ErrIgnored
	}
	if err != nil {
		return out, err
	}
	out.SHA256, out.SourceMAC = Hash(frame), net.HardwareAddr(source).String()
	out.Observation = topology.Observation{Protocol: protocol,
		LocalChassis: binding.LocalChassis, LocalPort: binding.LocalPort, RemoteChassis: chassis, RemotePort: port, TTLSeconds: &ttl}
	out.Observation.SourceRowID = sourceRowID(out.Observation)
	return out, nil
}

func parseLLDP(data []byte) (chassis, port topology.Identity, ttl int, err error) {
	position, mandatory := 0, 0
	for count := 0; count < MaxTLVs; count++ {
		if len(data)-position < 2 {
			return chassis, port, ttl, ErrMalformed
		}
		h := binary.BigEndian.Uint16(data[position : position+2])
		position += 2
		typ, length := int(h>>9), int(h&0x1ff)
		if length > len(data)-position {
			return chassis, port, ttl, ErrMalformed
		}
		value := data[position : position+length]
		position += length
		if typ == 0 {
			if length != 0 || mandatory != 3 {
				return chassis, port, ttl, ErrMalformed
			}
			for _, b := range data[position:] {
				if b != 0 {
					return chassis, port, ttl, ErrMalformed
				}
			}
			return chassis, port, ttl, nil
		}
		if mandatory < 3 && typ != mandatory+1 {
			return chassis, port, ttl, ErrMalformed
		}
		switch typ {
		case 1, 2:
			if typ != mandatory+1 {
				return chassis, port, ttl, ErrMalformed
			}
			identity, e := parseLLDPIdentity(value, typ == 1)
			if e != nil {
				return chassis, port, ttl, e
			}
			if typ == 1 {
				chassis = identity
			} else {
				port = identity
			}
			mandatory++
		case 3:
			if mandatory != 2 || length != 2 {
				return chassis, port, ttl, ErrMalformed
			}
			ttl = int(binary.BigEndian.Uint16(value))
			mandatory++
		case 4, 5, 6:
			if length > 255 {
				return chassis, port, ttl, ErrMalformed
			}
		case 7:
			if length != 4 {
				return chassis, port, ttl, ErrMalformed
			}
		case 127:
			if length < 4 {
				return chassis, port, ttl, ErrMalformed
			}
		}
	}
	return chassis, port, ttl, ErrMalformed
}

func parseLLDPIdentity(value []byte, chassis bool) (topology.Identity, error) {
	var id topology.Identity
	if len(value) < 2 || len(value) > 256 {
		return id, ErrMalformed
	}
	subtype, raw := value[0], value[1:]
	macSubtype, addressSubtype := byte(3), byte(4)
	if chassis {
		macSubtype, addressSubtype = 4, 5
	}
	if subtype == macSubtype {
		if len(raw) != 6 {
			return id, ErrMalformed
		}
		id = topology.Identity{Kind: "mac", Value: net.HardwareAddr(raw).String()}
	} else if subtype == addressSubtype {
		if len(raw) < 2 {
			return id, ErrMalformed
		}
		if raw[0] == 1 && len(raw) == 5 || raw[0] == 2 && len(raw) == 17 {
			id = topology.Identity{Kind: "network_address", Value: net.IP(raw[1:]).String()}
		} else if raw[0] != 1 && raw[0] != 2 {
			return id, ErrUnsupported
		} else {
			return id, ErrMalformed
		}
	} else {
		kind := ""
		if chassis {
			switch subtype {
			case 1:
				kind = "chassis_component"
			case 7:
				kind = "local"
			}
		} else {
			switch subtype {
			case 1:
				kind = "interface_alias"
			case 2:
				kind = "port_component"
			case 5:
				kind = "interface_name"
			case 7:
				kind = "local"
			}
		}
		if kind == "" {
			return id, ErrUnsupported
		}
		id = topology.Identity{Kind: kind, Value: string(raw)}
	}
	if id.Validate(chassis) != nil {
		return topology.Identity{}, ErrMalformed
	}
	return id, nil
}

func parseCDP(data []byte) (chassis, port topology.Identity, ttl int, err error) {
	if len(data) < 12 || !bytes.Equal(data[:8], []byte{0xaa, 0xaa, 3, 0, 0, 0x0c, 0x20, 0}) {
		return chassis, port, ttl, ErrMalformed
	}
	data = data[8:]
	if data[0] != 1 && data[0] != 2 {
		return chassis, port, ttl, ErrUnsupported
	}
	if cdpChecksum(data) != 0 {
		return chassis, port, ttl, ErrMalformed
	}
	ttl = int(data[1])
	position, count := 4, 0
	seenChassis, seenPort := false, false
	for position < len(data) {
		if count >= MaxTLVs || len(data)-position < 4 {
			return chassis, port, ttl, ErrMalformed
		}
		typ, length := binary.BigEndian.Uint16(data[position:position+2]), int(binary.BigEndian.Uint16(data[position+2:position+4]))
		if length < 4 || length > len(data)-position {
			return chassis, port, ttl, ErrMalformed
		}
		value := data[position+4 : position+length]
		position += length
		count++
		switch typ {
		case 1:
			if seenChassis {
				return chassis, port, ttl, ErrMalformed
			}
			seenChassis = true
			// CDP Device ID has no chassis subtype. Preserve it as a reported
			// local identifier, including MAC-looking text; never guess a MAC.
			chassis = topology.Identity{Kind: "local", Value: string(value)}
			if chassis.Validate(true) != nil {
				return chassis, port, ttl, ErrMalformed
			}
		case 3:
			if seenPort {
				return chassis, port, ttl, ErrMalformed
			}
			seenPort = true
			port = topology.Identity{Kind: "interface_name", Value: string(value)}
			if port.Validate(false) != nil {
				return chassis, port, ttl, ErrMalformed
			}
		}
	}
	if !seenChassis || !seenPort {
		return chassis, port, ttl, ErrMalformed
	}
	return chassis, port, ttl, nil
}

// Cisco's odd-length checksum uses the trailing octet as the low byte and
// compensates its signed-addition quirk when the high bit is set. This is not
// RFC1071's ordinary odd-octet padding. All bytes, including unknown TLVs, bind.
func cdpChecksum(data []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(data); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(data[i : i+2]))
	}
	if len(data)&1 != 0 {
		last := uint32(data[len(data)-1])
		if last&0x80 != 0 {
			sum += 0xff00 + last - 1
		} else {
			sum += last
		}
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}
