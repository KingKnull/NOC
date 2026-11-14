package sentinel

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"
)

const maxDNSProbeBytes = 4096

type dnsProbeResult struct {
	rcode     uint16
	addresses []netip.Addr
	latency   time.Duration
}

func dnsQueryWire(host, record string) ([]byte, uint16, error) {
	if !probeDNSName(host) || (record != "A" && record != "AAAA") {
		return nil, 0, errMalformed
	}
	var id [2]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, 0, err
	}
	query := make([]byte, 12)
	copy(query, id[:])
	query[2] = 1
	query[5] = 1
	for _, label := range strings.Split(host, ".") {
		query = append(query, byte(len(label)))
		query = append(query, label...)
	}
	query = append(query, 0, 0, 1, 0, 1)
	if record == "AAAA" {
		query[len(query)-3] = 28
	}
	return query, binary.BigEndian.Uint16(id[:]), nil
}

// dnsWireName bounds both pointer following and decoded label allocation.
func dnsWireName(raw []byte, offset int) (string, int, error) {
	if offset < 0 || offset >= len(raw) {
		return "", 0, errMalformed
	}
	pos := offset
	next := -1
	labels := []string{}
	size := 0
	seen := map[int]bool{}
	pointers := 0
	for hops := 0; hops < 160; hops++ {
		if pos >= len(raw) || seen[pos] {
			return "", 0, errMalformed
		}
		seen[pos] = true
		n := int(raw[pos])
		if n&0xc0 == 0xc0 {
			pointers++
			if pointers > 16 {
				return "", 0, errBudget
			}
			if pos+1 >= len(raw) {
				return "", 0, errMalformed
			}
			if next < 0 {
				next = pos + 2
			}
			pos = (n&63)<<8 | int(raw[pos+1])
			continue
		}
		if n&0xc0 != 0 || n > 63 || pos+1+n > len(raw) {
			return "", 0, errMalformed
		}
		pos++
		if n == 0 {
			if next < 0 {
				next = pos
			}
			return strings.Join(labels, "."), next, nil
		}
		label := string(raw[pos : pos+n])
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return "", 0, errMalformed
			}
		}
		size += n + 1
		if size > 254 {
			return "", 0, errMalformed
		}
		labels = append(labels, strings.ToLower(label))
		pos += n
	}
	return "", 0, errMalformed
}
func parseDNSProbe(raw []byte, id uint16, host, record string) (dnsProbeResult, error) {
	var result dnsProbeResult
	if len(raw) < 12 || len(raw) > maxDNSProbeBytes || binary.BigEndian.Uint16(raw[:2]) != id || raw[2]&0x80 == 0 || raw[2]&0x78 != 0 || raw[2]&0x02 != 0 || binary.BigEndian.Uint16(raw[4:6]) != 1 {
		return result, errMalformed
	}
	result.rcode = uint16(raw[3] & 15)
	answers := int(binary.BigEndian.Uint16(raw[6:8]))
	other := int(binary.BigEndian.Uint16(raw[8:10])) + int(binary.BigEndian.Uint16(raw[10:12]))
	if answers > 32 || other > 32 {
		return result, errBudget
	}
	name, pos, err := dnsWireName(raw, 12)
	if err != nil || name != host || pos+4 > len(raw) {
		return result, errMalformed
	}
	wanted := uint16(1)
	if record == "AAAA" {
		wanted = 28
	}
	if binary.BigEndian.Uint16(raw[pos:pos+2]) != wanted || binary.BigEndian.Uint16(raw[pos+2:pos+4]) != 1 {
		return result, errMalformed
	}
	pos += 4
	type answer struct {
		name string
		addr netip.Addr
	}
	records := []answer{}
	aliases := map[string]string{}
	for i := 0; i < answers+other; i++ {
		owner, next, err := dnsWireName(raw, pos)
		if err != nil || next+10 > len(raw) {
			return result, errMalformed
		}
		pos = next
		typ, class := binary.BigEndian.Uint16(raw[pos:pos+2]), binary.BigEndian.Uint16(raw[pos+2:pos+4])
		length := int(binary.BigEndian.Uint16(raw[pos+8 : pos+10]))
		pos += 10
		if pos+length > len(raw) {
			return result, errMalformed
		}
		if i < answers && class == 1 {
			if typ == 5 {
				alias, end, err := dnsWireName(raw, pos)
				if err != nil || end != pos+length || !probeDNSName(alias) {
					return result, errMalformed
				}
				if old, ok := aliases[owner]; ok && old != alias {
					return result, errMalformed
				}
				aliases[owner] = alias
			} else if typ == wanted {
				var addr netip.Addr
				if typ == 1 && length == 4 {
					var a [4]byte
					copy(a[:], raw[pos:pos+length])
					addr = netip.AddrFrom4(a)
				} else if typ == 28 && length == 16 {
					var a [16]byte
					copy(a[:], raw[pos:pos+length])
					addr = netip.AddrFrom16(a)
				} else {
					return result, errMalformed
				}
				records = append(records, answer{owner, addr})
			}
		}
		// EDNS extended response codes are unsupported, never silently NOERROR.
		if typ == 41 && raw[pos-6] != 0 {
			return result, errors.New("dns_extended_response_unsupported")
		}
		pos += length
	}
	if pos != len(raw) {
		return result, errMalformed
	}
	canonical := host
	seen := map[string]bool{}
	for hops := 0; hops < 16; hops++ {
		next, ok := aliases[canonical]
		if !ok {
			break
		}
		if seen[canonical] {
			return result, errMalformed
		}
		seen[canonical] = true
		canonical = next
		if hops == 15 {
			return result, errBudget
		}
	}
	unique := map[netip.Addr]bool{}
	for _, r := range records {
		if r.name == canonical && !unique[r.addr] {
			unique[r.addr] = true
			result.addresses = append(result.addresses, r.addr)
		}
	}
	sort.Slice(result.addresses, func(i, j int) bool { return result.addresses[i].Less(result.addresses[j]) })
	return result, nil
}

func querySelectedDNS(ctx context.Context, resolver, host, record string) (dnsProbeResult, error) {
	var empty dnsProbeResult
	if _, ok := ctx.Deadline(); !ok {
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		ctx = bounded
	}
	if !approvedAddress(resolver) {
		return empty, errors.New("dns_resolver_not_literal")
	}
	query, id, err := dnsQueryWire(host, record)
	if err != nil {
		return empty, err
	}
	started := time.Now()
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "udp", resolver)
	if err != nil {
		return empty, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if err = writeDNSBytes(conn, query); err != nil {
		return empty, err
	}
	raw := make([]byte, maxDNSProbeBytes+1)
	n, err := conn.Read(raw)
	if err != nil {
		return empty, err
	}
	if n > maxDNSProbeBytes {
		return empty, errBudget
	}
	raw = raw[:n]
	if n >= 12 && raw[2]&2 != 0 {
		// Same selected IP:port only; bounded DNS-over-TCP fallback on TC.
		stream, err := dialer.DialContext(ctx, "tcp", resolver)
		if err != nil {
			return empty, err
		}
		defer stream.Close()
		stopTCP := context.AfterFunc(ctx, func() { stream.Close() })
		defer stopTCP()
		if deadline, ok := ctx.Deadline(); ok {
			stream.SetDeadline(deadline)
		}
		framed := make([]byte, 2, len(query)+2)
		binary.BigEndian.PutUint16(framed, uint16(len(query)))
		framed = append(framed, query...)
		if err = writeDNSBytes(stream, framed); err != nil {
			return empty, err
		}
		var length [2]byte
		if _, err = io.ReadFull(stream, length[:]); err != nil {
			return empty, err
		}
		size := int(binary.BigEndian.Uint16(length[:]))
		if size < 12 || size > maxDNSProbeBytes {
			return empty, errBudget
		}
		raw = make([]byte, size)
		if _, err = io.ReadFull(stream, raw); err != nil {
			return empty, err
		}
	}
	result, err := parseDNSProbe(raw, id, host, record)
	result.latency = time.Since(started)
	return result, err
}

func writeDNSBytes(conn net.Conn, raw []byte) error {
	n, err := conn.Write(raw)
	if err == nil && n != len(raw) {
		return io.ErrShortWrite
	}
	return err
}
