package snmp

import (
	"errors"
	"strconv"
	"testing"
)

func obs(oid string, raw []byte) Observation {
	return Observation{Agent: "127.0.0.1:161", OID: oid, Tag: "OCTET STRING", Value: strconv.Quote(string(raw))}
}

func obsInt(oid string, v int64) Observation {
	return Observation{Agent: "127.0.0.1:161", OID: oid, Tag: "INTEGER", Value: strconv.FormatInt(v, 10)}
}

var macBytes = []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}

func TestDecodeARPValidEntriesBindNetworkAndPhysical(t *testing.T) {
	rows := []Observation{
		obs("1.3.6.1.2.1.4.22.1.2.10.1.192.0.2.1", macBytes),
		obs("1.3.6.1.2.1.4.22.1.3.10.1.192.0.2.1", append([]byte{0x01}, 192, 0, 2, 1)),
		obs("1.3.6.1.2.1.4.22.1.2.11.2.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1", macBytes),
		obs("1.3.6.1.2.1.4.22.1.3.11.2.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1", append([]byte{0x02}, 0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1)),
	}
	records, err := DecodeARP(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records %d", len(records))
	}
	v4, v6 := records[0], records[1]
	if !v4.Valid || v4.IfIndex != 10 || v4.Network != "192.0.2.1" || v4.Physical != "00:11:22:33:44:55" {
		t.Fatal(v4)
	}
	if !v6.Valid || v6.IfIndex != 11 || v6.Network != "2001:db8::1" || v6.Physical != "00:11:22:33:44:55" {
		t.Fatal(v6)
	}
}

func TestDecodeARPUnmappedValuesAreNeverCoerced(t *testing.T) {
	// value network disagrees with index network: never coerced to one identity
	rows := []Observation{
		obs("1.3.6.1.2.1.4.22.1.2.10.1.192.0.2.1", macBytes),
		obs("1.3.6.1.2.1.4.22.1.3.10.1.192.0.2.1", append([]byte{0x01}, 198, 51, 100, 1)),
	}
	records, err := DecodeARP(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Valid || records[0].Network != "" || records[0].Physical != "" {
		t.Fatal(records)
	}
	// one-sided entry (MAC row only) is structural evidence, not a binding
	rows = []Observation{obs("1.3.6.1.2.1.4.22.1.2.10.1.192.0.2.1", macBytes)}
	records, err = DecodeARP(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Valid || records[0].IfIndex != 10 {
		t.Fatal(records)
	}
	// malformed MAC length is unmapped, not shortened
	rows = []Observation{
		obs("1.3.6.1.2.1.4.22.1.2.10.1.192.0.2.1", []byte{0x00, 0x11}),
		obs("1.3.6.1.2.1.4.22.1.3.10.1.192.0.2.1", append([]byte{0x01}, 192, 0, 2, 1)),
	}
	records, err = DecodeARP(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Valid || records[0].Physical != "" {
		t.Fatal(records)
	}
}

func TestDecodeARPRejectsUnexpectedColumnsAndIndexes(t *testing.T) {
	if _, err := DecodeARP([]Observation{obs("1.3.6.1.2.1.4.22.1.4.10.1.192.0.2.1", macBytes)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err)
	}
	if _, err := DecodeARP([]Observation{obs("1.3.6.1.2.1.4.22.1.2.10.1.192.0.2", macBytes)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err) // IPv4 value needs the 4-byte index shape
	}
	if _, err := DecodeARP([]Observation{obs("1.3.6.1.2.1.4.22.1.2.0.1.192.0.2.1", macBytes)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err) // ifIndex 0 is not an interface
	}
}

func TestDecodeFDBBindsMacToBridgePort(t *testing.T) {
	rows := []Observation{
		obs("1.3.6.1.2.1.17.4.3.1.1.0.17.34.51.68.85", macBytes),
		obsInt("1.3.6.1.2.1.17.4.3.1.2.0.17.34.51.68.85", 3),
	}
	records, err := DecodeFDB(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || !records[0].Valid || records[0].Physical != "00:11:22:33:44:55" || records[0].Port != 3 {
		t.Fatal(records)
	}
	// value MAC disagrees with the index MAC: unmapped, never coerced
	rows = []Observation{
		obs("1.3.6.1.2.1.17.4.3.1.1.0.17.34.51.68.85", []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}),
		obsInt("1.3.6.1.2.1.17.4.3.1.2.0.17.34.51.68.85", 3),
	}
	records, err = DecodeFDB(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Valid || records[0].Physical != "" {
		t.Fatal(records)
	}
	// non-numeric port is unmapped
	rows = []Observation{
		obs("1.3.6.1.2.1.17.4.3.1.1.0.17.34.51.68.85", macBytes),
		obsInt("1.3.6.1.2.1.17.4.3.1.2.0.17.34.51.68.85", 1<<40),
	}
	records, err = DecodeFDB(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Valid || records[0].Port != 0 {
		t.Fatal(records)
	}
	if _, err := DecodeFDB([]Observation{obs("1.3.6.1.2.1.17.4.3.1.3.0.17.34.51.68.85", macBytes)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err)
	}
	if _, err := DecodeFDB([]Observation{obs("1.3.6.1.2.1.17.4.3.1.1.0.17.34.51.68", macBytes)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err) // MAC index is exactly six arcs
	}
}

func TestDecodeIfNamesBindsInterfaces(t *testing.T) {
	rows := []Observation{
		obs("1.3.6.1.2.1.31.1.1.1.1.10", []byte("Gi0/1")),
		obs("1.3.6.1.2.1.31.1.1.1.1.11", []byte("Eth1/2")),
	}
	names, err := DecodeIfNames(rows)
	if err != nil {
		t.Fatal(err)
	}
	if names[10] != "Gi0/1" || names[11] != "Eth1/2" {
		t.Fatal(names)
	}
	if _, err := DecodeIfNames([]Observation{obs("1.3.6.1.2.1.31.1.1.1.1", []byte("x"))}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err)
	}
}

func TestDecodeFdbPortIfIndexBindsBridgePorts(t *testing.T) {
	rows := []Observation{
		obsInt("1.3.6.1.2.1.17.1.4.1.2.3", 7),
		obsInt("1.3.6.1.2.1.17.1.4.1.2.4", 9),
	}
	mapping, err := DecodeFdbPortIfIndex(rows)
	if err != nil {
		t.Fatal(err)
	}
	if mapping[3] != 7 || mapping[4] != 9 {
		t.Fatal(mapping)
	}
	if _, err := DecodeFdbPortIfIndex([]Observation{obsInt("1.3.6.1.2.1.17.1.4.1.2.0", 7)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err)
	}
	if _, err := DecodeFdbPortIfIndex([]Observation{obsInt("1.3.6.1.2.1.17.1.4.1.2.3", 0)}); !errors.Is(err, ErrUnexpected) {
		t.Fatal(err)
	}
}
