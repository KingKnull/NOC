package recovery

import (
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func physicalWALFixture() (PhysicalBaseSource, PhysicalWALSource, string) {
	base := physicalBaseFixture()
	h := strings.Repeat("c", 64)
	s := PhysicalWALSource{SchemaVersion: 1, Kind: "noc.physical-wal-source", BaseID: base.ID, BaseManifestSHA256: h, ClusterID: base.Origin.ClusterID, PostgreSQLVersion: base.PostgreSQLVersion, Range: PhysicalWALRange{1, base.WAL.StartLSN, "0/1200000"}, SegmentBytes: base.WALSegmentBytes, WALDumpToolSHA256: h, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), RecordsVerified: true}
	s.Entries = []PhysicalFileEntry{{Path: "wal-complete", Kind: "directory"}, {"wal-complete/000000010000000000000010", "file", 1 << 20, h}, {"wal-complete/000000010000000000000011", "file", 1 << 20, h}}
	s.DataBytes = 2 << 20
	return base, s, h
}

func TestPhysicalWALExactBoundariesRolloverAndWorkBounds(t *testing.T) {
	cases := []struct {
		start, end string
		bytes      int64
		first      string
		last       string
		count      int
	}{
		{"0/1000028", "0/1100000", 1 << 20, "000000010000000000000010", "000000010000000000000010", 1},
		{"0/1000028", "0/1100001", 1 << 20, "000000010000000000000010", "000000010000000000000011", 2},
		{"0/FFF00000", "1/100000", 1 << 20, "000000010000000000000FFF", "000000010000000100000000", 2},
		{"0/4000028", "0/8000000", 64 << 20, "000000010000000000000001", "000000010000000000000001", 1},
	}
	for _, c := range cases {
		names, err := physicalWALSegments(PhysicalWALRange{1, c.start, c.end}, c.bytes)
		if err != nil || len(names) != c.count || names[0] != c.first || names[len(names)-1] != c.last {
			t.Fatal("wrong exact WAL range/segment mapping", c, names, err)
		}
	}
	for _, r := range []PhysicalWALRange{{0, "0/1", "0/2"}, {1, "0/1", "0/1"}, {1, "0/1", "FFFFFFFF/FFFFFFFF"}} {
		if _, err := physicalWALSegments(r, 1<<20); err == nil {
			t.Fatal("unsupported/unbounded range accepted", r)
		}
	}
	if _, err := physicalWALSegments(PhysicalWALRange{1, "0/1", "0/2"}, 3<<20); err == nil {
		t.Fatal("unsupported segment size accepted")
	}
}

func TestPhysicalWALHeaderRejectsForeignLayoutAndBindings(t *testing.T) {
	header := make([]byte, 40)
	binary.LittleEndian.PutUint16(header[:2], 0xD116)
	binary.LittleEndian.PutUint16(header[2:4], 0x0002)
	binary.LittleEndian.PutUint32(header[4:8], 1)
	binary.LittleEndian.PutUint64(header[8:16], 0x1000000)
	binary.LittleEndian.PutUint64(header[24:32], 12345678)
	binary.LittleEndian.PutUint32(header[32:36], 1<<20)
	binary.LittleEndian.PutUint32(header[36:40], 8192)
	if err := physicalWALHeader(header, 12345678, 1, 0x1000000, 1<<20); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 2, 4, 8, 24, 32, 36} {
		changed := append([]byte{}, header...)
		changed[offset] ^= 0x40
		if err := physicalWALHeader(changed, 12345678, 1, 0x1000000, 1<<20); err == nil {
			t.Fatal("changed WAL header accepted", offset)
		}
	}
	if err := physicalWALHeader(header[:39], 12345678, 1, 0x1000000, 1<<20); err == nil {
		t.Fatal("truncated long header accepted")
	}
	header[2] = 0
	if err := physicalWALHeader(header, 12345678, 1, 0x1000000, 1<<20); err == nil {
		t.Fatal("missing long header flag accepted")
	}
}

func TestPhysicalWALSourceRequiresCompleteBaseBoundSelection(t *testing.T) {
	base, source, h := physicalWALFixture()
	if err := source.validate(base, h); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PhysicalWALSource){
		"target claim":          func(s *PhysicalWALSource) { s.TargetVerified = true },
		"release claim":         func(s *PhysicalWALSource) { s.ReleaseSupported = true },
		"missing record checks": func(s *PhysicalWALSource) { s.RecordsVerified = false },
		"wrong base":            func(s *PhysicalWALSource) { s.BaseID = "40000000-0000-4000-8000-000000000305" },
		"wrong manifest":        func(s *PhysicalWALSource) { s.BaseManifestSHA256 = strings.Repeat("d", 64) },
		"wrong cluster":         func(s *PhysicalWALSource) { s.ClusterID = "12345679" },
		"wrong timeline":        func(s *PhysicalWALSource) { s.Range.Timeline++ },
		"late start":            func(s *PhysicalWALSource) { s.Range.StartLSN = "0/1000030" },
		"short selection":       func(s *PhysicalWALSource) { s.Range.EndLSN = "0/1000080" },
		"missing segment":       func(s *PhysicalWALSource) { s.Entries = s.Entries[:2] },
		"extra segment":         func(s *PhysicalWALSource) { s.Entries = append(s.Entries, s.Entries[1]) },
		"wrong total":           func(s *PhysicalWALSource) { s.DataBytes++ },
		"wrong segment bytes":   func(s *PhysicalWALSource) { s.Entries[1].Bytes-- },
		"gap":                   func(s *PhysicalWALSource) { s.Entries[2].Path = "wal-complete/000000010000000000000012" },
		"special member":        func(s *PhysicalWALSource) { s.Entries[1].Kind = "symlink" },
		"unbound tool":          func(s *PhysicalWALSource) { s.WALDumpToolSHA256 = "" },
	} {
		t.Run(name, func(t *testing.T) {
			b, s, digest := physicalWALFixture()
			mutate(&s)
			if err := s.validate(b, digest); err == nil {
				t.Fatal("invalid WAL source accepted")
			}
		})
	}
}

func TestPhysicalWALAuthenticationPrecedesFiles(t *testing.T) {
	if _, err := CapturePhysicalWAL(context.Background(), "invalid-directory", "invalid-tool", VerifiedPhysicalBase{}, "0/1000000"); err == nil || strings.Contains(err.Error(), "directory") {
		t.Fatal("unauthenticated base reached WAL files", err)
	}
	if err := CheckPhysicalWALSource(context.Background(), "invalid-directory", "invalid-tool", VerifiedPhysicalBase{}, PhysicalWALSource{}); err == nil || strings.Contains(err.Error(), "directory") {
		t.Fatal("unauthenticated source reached WAL files", err)
	}
}
