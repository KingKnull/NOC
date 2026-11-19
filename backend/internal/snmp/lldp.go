package snmp

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"noc.local/platform/internal/topology"
)

// LLDP-MIB (IEEE 802.1AB) bounded identity decoding (ADR-041). Only the
// remote-neighbor identity columns and local port identity are read; ARP,
// FDB, interface, cable, circuit, VLAN and dependency tables remain out of
// scope and are never queried.

var (
	lldpRemSubtree     = mustOID("1.0.8802.1.1.2.1.4.1.1") // lldpRemTable
	lldpLocPortSubtree = mustOID("1.0.8802.1.1.2.1.3.7.1") // lldpLocPortTable
	lldpLocPortIdCol   = mustOID("1.0.8802.1.1.2.1.3.7.1.3")
)

// LLDPColumns are the exact OID columns acquired from the remote table
// (IEEE 802.1AB lldpRemEntry columns 4–10; index arcs are
// timeMark.localPortNum.remIndex).
var LLDPColumns = struct{ ChassisIDSubtype, ChassisID, PortIDSubtype, PortID, PortDesc, SysName, SysDesc OID }{
	ChassisIDSubtype: mustOID("1.0.8802.1.1.2.1.4.1.1.4"),
	ChassisID:        mustOID("1.0.8802.1.1.2.1.4.1.1.5"),
	PortIDSubtype:    mustOID("1.0.8802.1.1.2.1.4.1.1.6"),
	PortID:           mustOID("1.0.8802.1.1.2.1.4.1.1.7"),
	PortDesc:         mustOID("1.0.8802.1.1.2.1.4.1.1.8"),
	SysName:          mustOID("1.0.8802.1.1.2.1.4.1.1.9"),
	SysDesc:          mustOID("1.0.8802.1.1.2.1.4.1.1.10"),
}

// LLDPIndex identifies one remote neighbor row.
type LLDPIndex struct {
	TimeMark     uint32
	LocalPortNum uint32
	RemIndex     uint32
}

func (i LLDPIndex) String() string {
	return fmt.Sprintf("%d.%d.%d", i.TimeMark, i.LocalPortNum, i.RemIndex)
}

// LLDPRecord is one decoded remote-neighbor row with raw identities retained.
// Raw values that cannot be represented in the governed neighbor contract are
// kept here and reported as unmapped instead of being coerced (ADR-041).
type LLDPRecord struct {
	Index            LLDPIndex
	ChassisIDSubtype byte
	ChassisID        []byte
	PortIDSubtype    byte
	PortID           []byte
	PortDesc         string
	SysName          string
	SysDesc          string
	LocalPortID      string
}

// DecodeLLDP parses bounded acquired rows (from Walk results of the exact
// LLDP identity columns) into remote-neighbor records. Unknown OID columns
// are ignored; malformed indexes are refused.
func DecodeLLDP(rows []Observation) ([]LLDPRecord, error) {
	recs := map[LLDPIndex]*LLDPRecord{}
	order := []LLDPIndex{}
	for _, row := range rows {
		oid := row.OID
		col, idx, ok := lldpClassify(oid)
		if !ok {
			return nil, fmt.Errorf("%w: unexpected LLDP column %s", ErrUnexpected, oid)
		}
		rec := recs[idx]
		if rec == nil {
			rec = &LLDPRecord{Index: idx}
			recs[idx] = rec
			order = append(order, idx)
		}
		if err := lldpApply(rec, col, row); err != nil {
			return nil, err
		}
	}
	out := make([]LLDPRecord, 0, len(order))
	for _, k := range order {
		out = append(out, *recs[k])
	}
	return out, nil
}

const (
	colChassisID = iota
	colChassisSubtype
	colPortID
	colPortSubtype
	colPortDesc
	colSysName
	colSysDesc
	colLocPortID
)

// lldpClassify maps a walked OID to its column and row index. Index parsing
// is strict: the trailing index arcs must exactly match the row key shape.
func lldpClassify(oidStr string) (col int, idx LLDPIndex, ok bool) {
	o := string(oidStr)
	match := func(prefix string) ([]uint32, bool) {
		if !strings.HasPrefix(o, prefix+".") {
			return nil, false
		}
		parts := strings.Split(strings.TrimPrefix(o, prefix+"."), ".")
		if len(parts) == 0 {
			return nil, false
		}
		arcs := make([]uint32, 0, len(parts))
		for _, p := range parts {
			v, err := strconv.ParseUint(p, 10, 32)
			if err != nil {
				return nil, false
			}
			arcs = append(arcs, uint32(v))
		}
		return arcs, true
	}
	type cand struct {
		prefix string
		col    int
		nIndex int
	}
	for _, c := range []cand{
		{string(LLDPColumns.ChassisIDSubtype), colChassisSubtype, 3},
		{string(LLDPColumns.ChassisID), colChassisID, 3},
		{string(LLDPColumns.PortIDSubtype), colPortSubtype, 3},
		{string(LLDPColumns.PortID), colPortID, 3},
		{string(LLDPColumns.PortDesc), colPortDesc, 3},
		{string(LLDPColumns.SysName), colSysName, 3},
		{string(LLDPColumns.SysDesc), colSysDesc, 3},
	} {
		if arcs, hit := match(c.prefix); hit {
			if len(arcs) != c.nIndex {
				return 0, LLDPIndex{}, false
			}
			return c.col, LLDPIndex{TimeMark: arcs[0], LocalPortNum: arcs[1], RemIndex: arcs[2]}, true
		}
	}
	if arcs, hit := match(string(lldpLocPortIdCol)); hit { // lldpLocPortId
		if len(arcs) != 1 {
			return 0, LLDPIndex{}, false
		}
		return colLocPortID, LLDPIndex{LocalPortNum: arcs[0]}, true
	}
	return 0, LLDPIndex{}, false
}

func lldpApply(rec *LLDPRecord, col int, row Observation) error {
	switch col {
	case colChassisSubtype, colPortSubtype:
		v, err := strconv.ParseUint(row.Value, 10, 8)
		if err != nil {
			return ErrMalformed
		}
		if col == colChassisSubtype {
			rec.ChassisIDSubtype = byte(v)
		} else {
			rec.PortIDSubtype = byte(v)
		}
	case colChassisID, colPortID:
		raw := unquoteBytes(row.Value)
		if col == colChassisID {
			rec.ChassisID = raw
		} else {
			rec.PortID = raw
		}
	case colPortDesc:
		rec.PortDesc = printable(string(unquoteBytes(row.Value)))
	case colSysName:
		rec.SysName = printable(string(unquoteBytes(row.Value)))
	case colSysDesc:
		rec.SysDesc = printable(string(unquoteBytes(row.Value)))
	case colLocPortID:
		rec.LocalPortID = printable(string(unquoteBytes(row.Value)))
	}
	return nil
}

func unquoteBytes(rendered string) []byte {
	if s, err := strconv.Unquote(rendered); err == nil {
		return []byte(s)
	}
	return []byte(rendered)
}

func printable(s string) string {
	return strings.ToValidUTF8(s, "")
}

// Observation converts one decoded row into the governed neighbor contract.
// Values that cannot be represented as a valid Identity return an error; the
// caller must surface them as explicit unmapped evidence, never invent links.
func (r LLDPRecord) Observation(localChassis topology.Identity, localPort topology.Identity) (topology.Observation, error) {
	if localChassis.Validate(true) != nil {
		return topology.Observation{}, errors.New("snmp: local chassis identity is not contract-valid")
	}
	remoteChassis, err := chassisIdentity(r.ChassisIDSubtype, r.ChassisID)
	if err != nil {
		return topology.Observation{}, err
	}
	remotePort, err := portIdentity(r.PortIDSubtype, r.PortID)
	if err != nil {
		return topology.Observation{}, err
	}
	if localPort.Validate(false) != nil {
		// Fall back to the LLDP local port id when the caller has no mapping.
		if r.LocalPortID != "" {
			localPort = topology.Identity{Kind: "interface_name", Value: r.LocalPortID}
		}
		if localPort.Validate(false) != nil {
			return topology.Observation{}, errors.New("snmp: local port identity is not contract-valid")
		}
	}
	return topology.Observation{
		SourceRowID:   "snmp-lldp-" + r.Index.String(),
		Protocol:      "lldp",
		LocalChassis:  localChassis,
		LocalPort:     localPort,
		RemoteChassis: remoteChassis,
		RemotePort:    remotePort,
	}, nil
}

func chassisIdentity(subtype byte, raw []byte) (topology.Identity, error) {
	switch subtype {
	case 4: // macAddress
		return macIdentity(raw)
	case 5: // networkAddress
		return networkIdentity(raw)
	case 1: // chassisComponent
		return textIdentity("chassis_component", raw)
	case 7: // local
		return textIdentity("local", raw)
	default:
		return topology.Identity{}, fmt.Errorf("snmp: unmapped chassis subtype %d", subtype)
	}
}

func portIdentity(subtype byte, raw []byte) (topology.Identity, error) {
	switch subtype {
	case 3: // macAddress
		return macIdentity(raw)
	case 4: // networkAddress
		return networkIdentity(raw)
	case 1: // interfaceAlias
		return textIdentity("interface_alias", raw)
	case 2: // portComponent
		return textIdentity("port_component", raw)
	case 5: // interfaceName
		return textIdentity("interface_name", raw)
	case 7: // local
		return textIdentity("local", raw)
	default:
		return topology.Identity{}, fmt.Errorf("snmp: unmapped port subtype %d", subtype)
	}
}

func macIdentity(raw []byte) (topology.Identity, error) {
	if len(raw) != 6 {
		return topology.Identity{}, errors.New("snmp: mac identity is not six octets")
	}
	hw := net.HardwareAddr(raw)
	return topology.Identity{Kind: "mac", Value: hw.String()}, nil
}

func networkIdentity(raw []byte) (topology.Identity, error) {
	// LLDP networkAddress: 1-octet AFI (1=IPv4, 2=IPv6) followed by the address.
	if len(raw) < 2 {
		return topology.Identity{}, errors.New("snmp: network address is truncated")
	}
	var ip net.IP
	switch raw[0] {
	case 1:
		if len(raw) != 5 {
			return topology.Identity{}, errors.New("snmp: ipv4 network address is not four octets")
		}
		ip = net.IP(raw[1:])
	case 2:
		if len(raw) != 17 {
			return topology.Identity{}, errors.New("snmp: ipv6 network address is not sixteen octets")
		}
		ip = net.IP(raw[1:])
	default:
		return topology.Identity{}, fmt.Errorf("snmp: unmapped address family %d", raw[0])
	}
	s := ip.String()
	if net.ParseIP(s) == nil {
		return topology.Identity{}, errors.New("snmp: network address does not parse")
	}
	return topology.Identity{Kind: "network_address", Value: s}, nil
}

func textIdentity(kind string, raw []byte) (topology.Identity, error) {
	s := strings.ToValidUTF8(string(raw), "")
	if s == "" || len(s) > 256 {
		return topology.Identity{}, errors.New("snmp: text identity is empty or oversized")
	}
	return topology.Identity{Kind: kind, Value: s}, nil
}

// RemoteColumns returns the exact bounded OID column list the remote-neighbor
// acquisition walks. Local port identity is acquired separately via
// LocalPortColumn; no other LLDP-MIB table is in scope.
func RemoteColumns() []OID {
	return []OID{LLDPColumns.ChassisIDSubtype, LLDPColumns.ChassisID, LLDPColumns.PortIDSubtype,
		LLDPColumns.PortID, LLDPColumns.PortDesc, LLDPColumns.SysName, LLDPColumns.SysDesc}
}

// LocalPortColumn is the bounded local-port identity column.
func LocalPortColumn() OID { return lldpLocPortIdCol }

// RemoteEntry returns the lldpRemEntry subtree root. Walks target the
// approved column OIDs only; this root exists for confinement checks and
// explicit scope documentation.
func RemoteEntry() OID { return mustOID("1.0.8802.1.1.2.1.4.1.1") }
