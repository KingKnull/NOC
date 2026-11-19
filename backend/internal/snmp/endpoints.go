package snmp

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// EndpointColumns are the bounded ARP/FDB/interface-binding MIB columns.
// Retrieval stays read-only (GET/GETNEXT/GETBULK) under the same finite
// budgets as the LLDP identity columns. Entry type/status columns are not
// acquired: retained rows record exactly what the device table reported.
var EndpointColumns = struct{ ARPMac, ARPNet, FDBAddress, FDBPort, FdbPortIfIndex, IfName OID }{
	ARPMac:         mustOID("1.3.6.1.2.1.4.22.1.2"),   // ipNetToMediaPhysAddress
	ARPNet:         mustOID("1.3.6.1.2.1.4.22.1.3"),   // ipNetToMediaNetAddress
	FDBAddress:     mustOID("1.3.6.1.2.1.17.4.3.1.1"), // dot1dTpFdbAddress
	FDBPort:        mustOID("1.3.6.1.2.1.17.4.3.1.2"), // dot1dTpFdbPort
	FdbPortIfIndex: mustOID("1.3.6.1.2.1.17.1.4.1.2"), // dot1dBasePortIfIndex
	IfName:         mustOID("1.3.6.1.2.1.31.1.1.1.1"), // ifName
}

// ArpColumns returns the ARP-cache column roots shared-indexed by
// (ifIndex, network address).
func ArpColumns() []OID { return []OID{EndpointColumns.ARPMac, EndpointColumns.ARPNet} }

// FdbColumns returns the bridge-forwarding column roots shared-indexed by
// MAC address.
func FdbColumns() []OID { return []OID{EndpointColumns.FDBAddress, EndpointColumns.FDBPort} }

// FdbPortIfIndexColumn returns the bridge-port to interface-index mapping
// column used to resolve FDB bindings to interface names.
func FdbPortIfIndexColumn() OID { return EndpointColumns.FdbPortIfIndex }

// IfNameColumn returns the interface-name column used for interface binding.
func IfNameColumn() OID { return EndpointColumns.IfName }

// ArpRecord is one ARP-cache entry binding a network address and a physical
// address behind one local interface. Valid is false when any raw value could
// not be represented as validated identity evidence; such rows keep their
// structural key and interface index but leave identity fields empty rather
// than coerce them.
type ArpRecord struct {
	Key      string
	IfIndex  uint32
	Network  string // validated IP literal when Valid
	Physical string // validated canonical MAC when Valid
	Valid    bool
}

// FdbRecord is one bridge-forwarding entry binding a physical address to a
// local bridge port number. Valid behaves as ArpRecord.Valid.
type FdbRecord struct {
	Key      string
	Physical string // validated canonical MAC when Valid
	Port     uint32 // bridge port when Valid
	Valid    bool
}

// endpointClassify matches one walked OID string against a column root and
// returns the strict trailing index arcs.
func endpointClassify(oidStr, prefix string) ([]uint32, bool) {
	if !strings.HasPrefix(oidStr, prefix+".") {
		return nil, false
	}
	parts := strings.Split(strings.TrimPrefix(oidStr, prefix+"."), ".")
	if len(parts) == 0 || parts[0] == "" {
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

func macText(raw []byte) (string, bool) {
	if len(raw) != 6 {
		return "", false
	}
	return net.HardwareAddr(raw).String(), true
}

func arpIndexNet(arcs []uint32) (net.IP, bool) {
	// index shape: ifIndex, AFI, one arc per address byte (6 arcs IPv4, 18 IPv6)
	if len(arcs) < 3 {
		return nil, false
	}
	afi, body := arcs[1], arcs[2:]
	if (afi != 1 || len(body) != 4) && (afi != 2 || len(body) != 16) {
		return nil, false
	}
	raw := make([]byte, len(body))
	for i, a := range body {
		if a > 255 {
			return nil, false
		}
		raw[i] = byte(a)
	}
	ip := net.IP(raw)
	if ip == nil {
		return nil, false
	}
	return ip, true
}

func arpValueNet(raw []byte) (net.IP, uint32, bool) {
	if len(raw) != 5 && len(raw) != 17 {
		return nil, 0, false
	}
	afi := uint32(raw[0])
	ip := net.IP(raw[1:])
	if ip == nil || (afi != 1 && afi != 2) {
		return nil, 0, false
	}
	if afi == 1 && len(raw) != 5 {
		return nil, 0, false
	}
	if afi == 2 && len(raw) != 17 {
		return nil, 0, false
	}
	return ip, afi, true
}

// DecodeARP decodes walked ARP-cache rows (ArpColumns) into grouped entries.
// Rows from unexpected columns fail closed; entries with any unrepresentable
// raw value are retained with Valid=false and never coerced.
func DecodeARP(rows []Observation) ([]ArpRecord, error) {
	type entry struct {
		rec        ArpRecord
		sawMac     bool
		sawNet     bool
		netOK      bool
		macOK      bool
		indexNet   net.IP
		indexNetOK bool
		valueNet   net.IP
		valueAfi   uint32
	}
	entries := map[string]*entry{}
	order := []string{}
	for _, row := range rows {
		var arcs []uint32
		var hit bool
		var isMac bool
		if arcs, hit = endpointClassify(row.OID, string(EndpointColumns.ARPMac)); hit {
			isMac = true
		} else if arcs, hit = endpointClassify(row.OID, string(EndpointColumns.ARPNet)); hit {
			isMac = false
		} else {
			return nil, fmt.Errorf("%w: unexpected ARP column %s", ErrUnexpected, row.OID)
		}
		if len(arcs) < 3 {
			return nil, fmt.Errorf("%w: unexpected ARP index %s", ErrUnexpected, row.OID)
		}
		ifIndex := arcs[0]
		if ifIndex == 0 || ifIndex > 2147483647 {
			return nil, fmt.Errorf("%w: unexpected ARP index %s", ErrUnexpected, row.OID)
		}
		if _, ok := arpIndexNet(arcs); !ok {
			return nil, fmt.Errorf("%w: unexpected ARP index %s", ErrUnexpected, row.OID)
		}
		key := strings.TrimPrefix(row.OID, string(EndpointColumns.ARPMac)+".")
		if !isMac {
			key = strings.TrimPrefix(row.OID, string(EndpointColumns.ARPNet)+".")
		}
		e := entries[key]
		if e == nil {
			e = &entry{rec: ArpRecord{Key: key, IfIndex: ifIndex}}
			entries[key] = e
			order = append(order, key)
		}
		if isMac {
			e.sawMac = true
			mac, ok := macText(unquoteBytes(row.Value))
			e.macOK = ok
			if ok {
				e.rec.Physical = mac
			}
		} else {
			e.sawNet = true
			ip, afi, ok := arpValueNet(unquoteBytes(row.Value))
			e.valueNet, e.valueAfi = ip, afi
			e.netOK = ok
			if ok {
				e.rec.Network = ip.String()
			}
		}
		e.indexNet, e.indexNetOK = arpIndexNet(arcs)
	}
	out := make([]ArpRecord, 0, len(order))
	for _, key := range order {
		e := entries[key]
		e.rec.Valid = e.sawMac && e.sawNet && e.macOK && e.netOK && e.indexNetOK &&
			e.valueAfi != 0 && e.indexNet.String() == e.valueNet.String()
		if !e.rec.Valid {
			e.rec.Network, e.rec.Physical = "", ""
		}
		out = append(out, e.rec)
	}
	return out, nil
}

// DecodeFDB decodes walked bridge-forwarding rows (FdbColumns) into grouped
// entries with the same never-coerced discipline as DecodeARP.
func DecodeFDB(rows []Observation) ([]FdbRecord, error) {
	type entry struct {
		rec     FdbRecord
		sawMac  bool
		sawPort bool
		macOK   bool
		portOK  bool
	}
	entries := map[string]*entry{}
	order := []string{}
	for _, row := range rows {
		var arcs []uint32
		var hit bool
		var isMac bool
		if arcs, hit = endpointClassify(row.OID, string(EndpointColumns.FDBAddress)); hit {
			isMac = true
		} else if arcs, hit = endpointClassify(row.OID, string(EndpointColumns.FDBPort)); hit {
			isMac = false
		} else {
			return nil, fmt.Errorf("%w: unexpected FDB column %s", ErrUnexpected, row.OID)
		}
		if len(arcs) != 6 {
			return nil, fmt.Errorf("%w: unexpected FDB index %s", ErrUnexpected, row.OID)
		}
		for _, a := range arcs {
			if a > 255 {
				return nil, fmt.Errorf("%w: unexpected FDB index %s", ErrUnexpected, row.OID)
			}
		}
		key := strings.TrimPrefix(row.OID, string(EndpointColumns.FDBAddress)+".")
		if !isMac {
			key = strings.TrimPrefix(row.OID, string(EndpointColumns.FDBPort)+".")
		}
		e := entries[key]
		if e == nil {
			e = &entry{rec: FdbRecord{Key: key}}
			entries[key] = e
			order = append(order, key)
		}
		if isMac {
			e.sawMac = true
			raw := unquoteBytes(row.Value)
			mac, ok := macText(raw)
			e.macOK = ok && mac == indexMac(arcs).String()
			if e.macOK {
				e.rec.Physical = mac
			}
		} else {
			e.sawPort = true
			v, err := strconv.ParseUint(strings.TrimSpace(row.Value), 10, 16)
			e.portOK = err == nil
			if e.portOK {
				e.rec.Port = uint32(v)
			}
		}
	}
	out := make([]FdbRecord, 0, len(order))
	for _, key := range order {
		e := entries[key]
		e.rec.Valid = e.sawMac && e.sawPort && e.macOK && e.portOK
		if !e.rec.Valid {
			e.rec.Physical, e.rec.Port = "", 0
		}
		out = append(out, e.rec)
	}
	return out, nil
}

func indexMac(arcs []uint32) net.HardwareAddr {
	raw := make([]byte, 6)
	for i, a := range arcs {
		if i < 6 {
			raw[i] = byte(a)
		}
	}
	return net.HardwareAddr(raw)
}

// DecodeIfNames decodes walked ifName rows into the interface-binding map
// (ifIndex to name). Unrepresentable names are skipped, never coerced.
func DecodeIfNames(rows []Observation) (map[uint32]string, error) {
	out := map[uint32]string{}
	for _, row := range rows {
		arcs, hit := endpointClassify(row.OID, string(EndpointColumns.IfName))
		if !hit || len(arcs) != 1 || arcs[0] == 0 {
			return nil, fmt.Errorf("%w: unexpected ifName index %s", ErrUnexpected, row.OID)
		}
		name := printable(string(unquoteBytes(row.Value)))
		if name == "" || len(name) > 255 {
			continue
		}
		out[arcs[0]] = name
	}
	return out, nil
}

// DecodeFdbPortIfIndex decodes walked dot1dBasePortIfIndex rows into the
// bridge-port to interface-index binding map. Unrepresentable rows fail
// closed; the map only ever carries both-sided validated bindings.
func DecodeFdbPortIfIndex(rows []Observation) (map[uint32]uint32, error) {
	out := map[uint32]uint32{}
	for _, row := range rows {
		arcs, hit := endpointClassify(row.OID, string(EndpointColumns.FdbPortIfIndex))
		if !hit || len(arcs) != 1 || arcs[0] == 0 || arcs[0] > 65535 {
			return nil, fmt.Errorf("%w: unexpected dot1dBasePortIfIndex %s", ErrUnexpected, row.OID)
		}
		v, err := strconv.ParseUint(strings.TrimSpace(row.Value), 10, 32)
		if err != nil || v == 0 {
			return nil, fmt.Errorf("%w: unexpected dot1dBasePortIfIndex value %s", ErrUnexpected, row.OID)
		}
		out[arcs[0]] = uint32(v)
	}
	return out, nil
}
