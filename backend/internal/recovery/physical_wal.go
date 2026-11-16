package recovery

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

// PhysicalWALSource describes a checked, explicitly bounded one-timeline WAL
// selection. It is an unsigned observation; archive publication must bind it
// to independently authenticated base and encryption manifests. It does not
// establish that a requested time/name target is present or release authority.
type PhysicalWALSource struct {
	SchemaVersion      int                 `json:"schema_version"`
	Kind               string              `json:"kind"`
	BaseID             string              `json:"base_id"`
	BaseManifestSHA256 string              `json:"base_manifest_sha256"`
	ClusterID          string              `json:"cluster_id"`
	PostgreSQLVersion  int                 `json:"postgresql_version"`
	Range              PhysicalWALRange    `json:"wal_range"`
	SegmentBytes       int64               `json:"segment_bytes"`
	Entries            []PhysicalFileEntry `json:"entries"`
	DataBytes          int64               `json:"data_bytes"`
	WALDumpToolSHA256  string              `json:"waldump_tool_sha256"`
	CheckedAt          string              `json:"checked_at"`
	RecordsVerified    bool                `json:"records_verified"`
	TargetVerified     bool                `json:"target_verified"`
	ReleaseSupported   bool                `json:"release_supported"`
}

func physicalWALSegmentName(timeline uint32, number uint64, size int64) string {
	perID := uint64(1<<32) / uint64(size)
	return fmt.Sprintf("%08X%08X%08X", timeline, number/perID, number%perID)
}

func physicalWALSegments(r PhysicalWALRange, size int64) ([]string, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	if !validPhysicalSegmentBytes(size) {
		return nil, fmt.Errorf("supported physical WAL segment size required")
	}
	start, _ := physicalLSN(r.StartLSN)
	end, _ := physicalLSN(r.EndLSN)
	first, last := start/uint64(size), (end-1)/uint64(size)
	count := last - first + 1
	if count > MaxPhysicalEntries-1 || count > uint64(MaxArchiveBytes/size) {
		return nil, fmt.Errorf("physical WAL selection exceeds segment/byte bounds")
	}
	names := make([]string, 0, count)
	for n := first; n <= last; n++ {
		names = append(names, physicalWALSegmentName(r.Timeline, n, size))
	}
	return names, nil
}

func (s PhysicalWALSource) validate(base PhysicalBaseSource, baseHash string) error {
	if err := base.Validate(); err != nil {
		return err
	}
	if s.SchemaVersion != 1 || s.Kind != "noc.physical-wal-source" || s.BaseID != base.ID || !digest.MatchString(baseHash) || s.BaseManifestSHA256 != baseHash || s.ClusterID != base.Origin.ClusterID || s.PostgreSQLVersion != base.PostgreSQLVersion || s.SegmentBytes != base.WALSegmentBytes || s.Range.Timeline != base.WAL.Timeline || s.Range.StartLSN != base.WAL.StartLSN || !digest.MatchString(s.WALDumpToolSHA256) || !validClock(s.CheckedAt) || !s.RecordsVerified || s.TargetVerified || s.ReleaseSupported {
		return fmt.Errorf("complete physical WAL/base binding required")
	}
	end, err := physicalLSN(s.Range.EndLSN)
	baseEnd, _ := physicalLSN(base.WAL.EndLSN)
	if err != nil || end < baseEnd {
		return fmt.Errorf("selected WAL must cover official backup-required range")
	}
	names, err := physicalWALSegments(s.Range, s.SegmentBytes)
	if err != nil {
		return err
	}
	if len(s.Entries) != len(names)+1 || s.Entries[0] != (PhysicalFileEntry{Path: "wal-complete", Kind: "directory"}) || s.DataBytes != int64(len(names))*s.SegmentBytes {
		return fmt.Errorf("exact bounded WAL selection census required")
	}
	for i, name := range names {
		e := s.Entries[i+1]
		if e.Path != "wal-complete/"+name || e.Kind != "file" || e.Bytes != s.SegmentBytes || !digest.MatchString(e.SHA256) {
			return fmt.Errorf("gap-free physical WAL census required")
		}
	}
	raw, err := evidence.Canonical(s)
	if err != nil || len(raw) > int(MaxPhysicalInventoryBytes) {
		return fmt.Errorf("physical WAL metadata exceeds bounds")
	}
	return nil
}

// PG17 REL_17_11 xlog_internal.h, Linux amd64 MAXALIGN=8. The long
// first-page header has a 24-byte aligned standard header followed by sysid,
// segment size and WAL block size. pg_waldump checks records/pages afterwards.
func physicalWALHeader(raw []byte, cluster uint64, timeline uint32, position uint64, size int64) error {
	if len(raw) != 40 || binary.LittleEndian.Uint16(raw[:2]) != 0xD116 || binary.LittleEndian.Uint16(raw[2:4])&0x0002 == 0 || binary.LittleEndian.Uint16(raw[2:4])&^uint16(0x000F) != 0 || binary.LittleEndian.Uint32(raw[4:8]) != timeline || binary.LittleEndian.Uint64(raw[8:16]) != position || binary.LittleEndian.Uint64(raw[24:32]) != cluster || binary.LittleEndian.Uint32(raw[32:36]) != uint32(size) || binary.LittleEndian.Uint32(raw[36:40]) != 8192 {
		return fmt.Errorf("physical WAL PostgreSQL17/header/system/timeline/position differs")
	}
	return nil
}

func inspectPhysicalWAL(ctx context.Context, directory, bin string, base PhysicalBaseSource, baseHash, endLSN string) (PhysicalWALSource, error) {
	var out PhysicalWALSource
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return out, fmt.Errorf("physical WAL requires supported Linux amd64 layout")
	}
	if err := base.Validate(); err != nil {
		return out, err
	}
	r := PhysicalWALRange{Timeline: base.WAL.Timeline, StartLSN: base.WAL.StartLSN, EndLSN: endLSN}
	names, err := physicalWALSegments(r, base.WALSegmentBytes)
	if err != nil {
		return out, err
	}
	end, _ := physicalLSN(endLSN)
	baseEnd, _ := physicalLSN(base.WAL.EndLSN)
	if !digest.MatchString(baseHash) || end < baseEnd {
		return out, fmt.Errorf("physical WAL selection must cover authenticated backup-required range")
	}
	if err = physicalBaseStagingLocation(directory, base); err != nil {
		return out, err
	}
	relative, err := filepath.Rel(base.Origin.Directory, directory)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, "../")) {
		return out, fmt.Errorf("retained physical WAL must be outside original source directory")
	}
	entries, err := physicalTreeInventory(ctx, directory, "wal-complete")
	if err != nil {
		return out, err
	}
	tool, err := physicalToolIdentity(ctx, bin, "pg_waldump", base.PostgreSQLVersion)
	if err != nil {
		return out, err
	}
	out = PhysicalWALSource{SchemaVersion: 1, Kind: "noc.physical-wal-source", BaseID: base.ID, BaseManifestSHA256: baseHash, ClusterID: base.Origin.ClusterID, PostgreSQLVersion: base.PostgreSQLVersion, Range: r, SegmentBytes: base.WALSegmentBytes, Entries: entries, DataBytes: inventoryDataBytes(entries), WALDumpToolSHA256: tool, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), RecordsVerified: true}
	if err = out.validate(base, baseHash); err != nil {
		return PhysicalWALSource{}, err
	}
	cluster, _ := strconv.ParseUint(base.Origin.ClusterID, 10, 64)
	start, _ := physicalLSN(r.StartLSN)
	first := start / uint64(base.WALSegmentBytes)
	for i, name := range names {
		file, _, e := physicalFile(filepath.Join(directory, name), base.WALSegmentBytes)
		if e != nil {
			return PhysicalWALSource{}, e
		}
		var header [40]byte
		_, e = io.ReadFull(file, header[:])
		file.Close()
		if e != nil {
			return PhysicalWALSource{}, fmt.Errorf("complete physical WAL long header required")
		}
		if e = physicalWALHeader(header[:], cluster, r.Timeline, (first+uint64(i))*uint64(base.WALSegmentBytes), base.WALSegmentBytes); e != nil {
			return PhysicalWALSource{}, e
		}
	}
	dir, err := physicalDirectory(directory)
	if err != nil {
		return PhysicalWALSource{}, err
	}
	defer dir.Close()
	cmd := exec.CommandContext(ctx, filepath.Join(bin, "pg_waldump"), "--quiet", "--path=/proc/self/fd/3", "--timeline="+strconv.FormatUint(uint64(r.Timeline), 10), "--start="+r.StartLSN, "--end="+r.EndLSN)
	cmd.Env = physicalToolEnvironment()
	cmd.ExtraFiles = []*os.File{dir}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdout = &boundedDiscard{}
	cmd.Stderr = io.Discard
	if err = cmd.Run(); err != nil {
		return PhysicalWALSource{}, fmt.Errorf("PostgreSQL physical WAL record integrity failed")
	}
	after, err := physicalTreeInventory(ctx, directory, "wal-complete")
	if err != nil {
		return PhysicalWALSource{}, err
	}
	x, e1 := evidence.Canonical(entries)
	y, e2 := evidence.Canonical(after)
	if e1 != nil || e2 != nil || string(x) != string(y) {
		return PhysicalWALSource{}, fmt.Errorf("physical WAL changed during verification")
	}
	out.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return out, out.validate(base, baseHash)
}

func CapturePhysicalWAL(ctx context.Context, directory, bin string, verified VerifiedPhysicalBase, endLSN string) (PhysicalWALSource, error) {
	base, err := verified.Authenticated()
	if err != nil {
		return PhysicalWALSource{}, err
	}
	return inspectPhysicalWAL(ctx, directory, bin, base, verified.SHA256, endLSN)
}

// CheckPhysicalWALSource repeats actual record/file verification against an
// authenticated base. Archive consumers must separately authenticate the archive
// which binds this observation; unsigned WAL metadata alone supplies no trust.
func CheckPhysicalWALSource(ctx context.Context, directory, bin string, verified VerifiedPhysicalBase, source PhysicalWALSource) error {
	base, err := verified.Authenticated()
	if err != nil {
		return err
	}
	if err = source.validate(base, verified.SHA256); err != nil {
		return err
	}
	actual, err := inspectPhysicalWAL(ctx, directory, bin, base, verified.SHA256, source.Range.EndLSN)
	if err != nil {
		return err
	}
	actual.CheckedAt = source.CheckedAt
	x, e1 := evidence.Canonical(actual)
	y, e2 := evidence.Canonical(source)
	if e1 != nil || e2 != nil || string(x) != string(y) {
		return fmt.Errorf("physical WAL source differs from actual selection")
	}
	return nil
}
