package recovery

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

const PhysicalBaseScope = "vendor_verified_postgresql_cluster_files_without_sql_snapshot_claim"

type PhysicalWALRange struct {
	Timeline uint32 `json:"Timeline"`
	StartLSN string `json:"Start-LSN"`
	EndLSN   string `json:"End-LSN"`
}

type physicalPGManifestFile struct {
	Path         string `json:"Path"`
	EncodedPath  string `json:"Encoded-Path,omitempty"`
	Size         int64  `json:"Size"`
	LastModified string `json:"Last-Modified"`
	Algorithm    string `json:"Checksum-Algorithm"`
	Checksum     string `json:"Checksum"`
}
type physicalPGManifest struct {
	Version  int                      `json:"PostgreSQL-Backup-Manifest-Version"`
	SystemID uint64                   `json:"System-Identifier"`
	Files    []physicalPGManifestFile `json:"Files"`
	WAL      []PhysicalWALRange       `json:"WAL-Ranges"`
	Checksum string                   `json:"Manifest-Checksum"`
}

func physicalLSN(raw string) (uint64, error) {
	parts := strings.Split(raw, "/")
	if len(parts) != 2 || len(parts[0]) > 8 || len(parts[1]) > 8 {
		return 0, fmt.Errorf("bounded PostgreSQL LSN required")
	}
	hi, e1 := strconv.ParseUint(parts[0], 16, 32)
	lo, e2 := strconv.ParseUint(parts[1], 16, 32)
	if e1 != nil || e2 != nil || fmt.Sprintf("%X/%X", hi, lo) != raw {
		return 0, fmt.Errorf("canonical PostgreSQL LSN required")
	}
	return hi<<32 | lo, nil
}

func (r PhysicalWALRange) validate() error {
	a, e1 := physicalLSN(r.StartLSN)
	b, e2 := physicalLSN(r.EndLSN)
	if r.Timeline == 0 || e1 != nil || e2 != nil || a == 0 || b <= a {
		return fmt.Errorf("explicit physical backup WAL range required")
	}
	return nil
}

type PhysicalBaseSource struct {
	SchemaVersion           int                   `json:"schema_version"`
	Kind                    string                `json:"kind"`
	ID                      string                `json:"id"`
	Scope                   string                `json:"scope"`
	Origin                  PhysicalOrigin        `json:"origin"`
	DatabaseSchema          int                   `json:"database_schema"`
	PostgreSQLVersion       int                   `json:"postgresql_version"`
	SourceDirectory         PhysicalDirectory     `json:"source_directory"`
	PostmasterPID           int                   `json:"postmaster_pid"`
	PostmasterBootID        string                `json:"postmaster_boot_id"`
	PostmasterStartTicks    uint64                `json:"postmaster_start_ticks"`
	PostmasterStartedAt     string                `json:"postmaster_started_at"`
	PostmasterFileStartedAt string                `json:"postmaster_pid_file_started_at"`
	StartedAt               string                `json:"started_at"`
	CompletedAt             string                `json:"completed_at"`
	CapturedBy              string                `json:"captured_by"`
	Reason                  string                `json:"reason"`
	WAL                     PhysicalWALRange      `json:"backup_required_wal"`
	WALSegmentBytes         int64                 `json:"wal_segment_bytes"`
	WALObservedBefore       string                `json:"wal_observed_before"`
	WALObservedAfter        string                `json:"wal_observed_after"`
	ManifestSHA256          string                `json:"postgresql_manifest_sha256"`
	Inventory               PhysicalFileInventory `json:"inventory"`
	BasebackupToolSHA256    string                `json:"basebackup_tool_sha256"`
	VerifybackupToolSHA256  string                `json:"verifybackup_tool_sha256"`
	NormalPrimaryObserved   bool                  `json:"normal_primary_observed"`
	LiveSourceChecked       bool                  `json:"live_source_checked"`
	VendorBackupVerified    bool                  `json:"vendor_backup_verified"`
	SQLSnapshotClaim        bool                  `json:"sql_snapshot_claim"`
	ReleaseSupported        bool                  `json:"release_supported"`
}

func validPhysicalSegmentBytes(n int64) bool { return n >= 1<<20 && n <= 1<<30 && n&(n-1) == 0 }

func (s PhysicalBaseSource) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "noc.physical-base-source" || !evidence.UUID.MatchString(s.ID) || s.Scope != PhysicalBaseScope || s.DatabaseSchema != dbschema.Current || s.PostgreSQLVersion < 170000 || s.PostgreSQLVersion >= 180000 || s.SourceDirectory.Path != s.Origin.Directory || s.SourceDirectory.Device == 0 || s.SourceDirectory.Inode == 0 || s.PostmasterPID < 1 || !evidence.UUID.MatchString(s.PostmasterBootID) || s.PostmasterStartTicks == 0 || !validClock(s.PostmasterStartedAt) || !validClock(s.PostmasterFileStartedAt) || !validClock(s.StartedAt) || !validClock(s.CompletedAt) || strings.TrimSpace(s.CapturedBy) == "" || len(s.CapturedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 || !validPhysicalSegmentBytes(s.WALSegmentBytes) || !digest.MatchString(s.ManifestSHA256) || !digest.MatchString(s.BasebackupToolSHA256) || !digest.MatchString(s.VerifybackupToolSHA256) || !s.NormalPrimaryObserved || !s.LiveSourceChecked || !s.VendorBackupVerified || s.SQLSnapshotClaim || s.ReleaseSupported {
		return fmt.Errorf("invalid complete physical base source")
	}
	if err := s.Origin.Validate(); err != nil {
		return err
	}
	cluster, err := strconv.ParseUint(s.Origin.ClusterID, 10, 64)
	if err != nil || cluster == 0 || strconv.FormatUint(cluster, 10) != s.Origin.ClusterID {
		return fmt.Errorf("canonical physical base system identifier required")
	}
	if err := s.WAL.validate(); err != nil {
		return err
	}
	if s.Inventory.Kind != "noc.physical-base-inventory" {
		return fmt.Errorf("physical base inventory required")
	}
	if err := s.Inventory.Validate(); err != nil {
		return err
	}
	before, e1 := physicalLSN(s.WALObservedBefore)
	after, e2 := physicalLSN(s.WALObservedAfter)
	start, _ := physicalLSN(s.WAL.StartLSN)
	end, _ := physicalLSN(s.WAL.EndLSN)
	if e1 != nil || e2 != nil || before > start || end > after {
		return fmt.Errorf("physical base WAL observations differ from official range")
	}
	at, _ := time.Parse(time.RFC3339Nano, s.StartedAt)
	completed, _ := time.Parse(time.RFC3339Nano, s.CompletedAt)
	started, _ := time.Parse(time.RFC3339Nano, s.PostmasterStartedAt)
	fileStarted, _ := time.Parse(time.RFC3339Nano, s.PostmasterFileStartedAt)
	if completed.Before(at) || started.After(completed) || fileStarted.After(completed) || fileStarted.Nanosecond() != 0 {
		return fmt.Errorf("physical base capture clocks differ")
	}
	for _, entry := range s.Inventory.Entries {
		if entry.Path == "base-backup/backup_manifest" && entry.SHA256 == s.ManifestSHA256 {
			return nil
		}
	}
	return fmt.Errorf("physical base official manifest hash is absent from census")
}

type VerifiedPhysicalBase struct {
	Payload PhysicalBaseSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealPhysicalBase(s PhysicalBaseSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CompletedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("physical base completion is ahead of signer")
	}
	return seal("noc.physical-base-manifest", s, key, now)
}
func VerifyPhysicalBase(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedPhysicalBase, error) {
	var s PhysicalBaseSource
	if err := verify("noc.physical-base-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPhysicalBase{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedPhysicalBase{}, err
	}
	return VerifiedPhysicalBase{s, expected, append([]byte{}, raw...), append(ed25519.PublicKey{}, key...)}, nil
}
func (v VerifiedPhysicalBase) Authenticated() (PhysicalBaseSource, error) {
	b, err := VerifyPhysicalBase(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return PhysicalBaseSource{}, err
	}
	x, e1 := evidence.Canonical(v.Payload)
	y, e2 := evidence.Canonical(b.Payload)
	if e1 != nil || e2 != nil || string(x) != string(y) {
		return PhysicalBaseSource{}, fmt.Errorf("verified physical base metadata changed")
	}
	return b.Payload, nil
}

type PhysicalBaseOptions struct {
	Directory string
	PGBin     string
	Reason    string
}

func physicalToolEnvironment() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "TZ=UTC"}
}

func physicalToolIdentity(ctx context.Context, bin, name string, pgVersion int) (string, error) {
	tool := filepath.Join(bin, name)
	if !physicalPath(tool) {
		return "", fmt.Errorf("explicit trusted PostgreSQL tool directory required")
	}
	f, err := os.OpenFile(tool, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("trusted physical backup tool unavailable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 || info.Size() > 128<<20 {
		return "", fmt.Errorf("bounded immutable executable PostgreSQL tool required")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || (st.Uid != 0 && st.Uid != uint32(os.Geteuid())) {
		return "", fmt.Errorf("trusted PostgreSQL executable owner required")
	}
	h, _, err := physicalHashFile(ctx, f, info.Size())
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, tool, "--version")
	cmd.Env = physicalToolEnvironment()
	cmd.WaitDelay = 2 * time.Second
	var output statusCapture
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	err = cmd.Run()
	fields := strings.Fields(output.data.String())
	if err != nil || output.exceeded || len(fields) < 3 || fields[0] != name || fields[1] != "(PostgreSQL)" || fields[2] != fmt.Sprintf("17.%d", pgVersion-170000) {
		return "", fmt.Errorf("matching PostgreSQL17 physical backup tool required")
	}
	return h, nil
}

func readPhysicalPGManifest(directory string) (physicalPGManifest, string, error) {
	var s physicalPGManifest
	f, info, err := physicalFile(filepath.Join(directory, "backup_manifest"), MaxPhysicalInventoryBytes)
	if err != nil {
		return s, "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, MaxPhysicalInventoryBytes+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return s, "", fmt.Errorf("bounded physical backup manifest required")
	}
	if err = evidence.Strict(raw, &s); err != nil {
		return s, "", fmt.Errorf("unsupported or ambiguous PostgreSQL backup manifest")
	}
	if s.Version != 2 || s.SystemID == 0 || !digest.MatchString(s.Checksum) || len(s.Files) < 1 || len(s.Files) > MaxPhysicalEntries || len(s.WAL) != 1 {
		return s, "", fmt.Errorf("PostgreSQL17 one-timeline complete backup manifest required")
	}
	if err = s.WAL[0].validate(); err != nil {
		return s, "", err
	}
	seen := map[string]bool{}
	for _, e := range s.Files {
		if !physicalMemberPath(e.Path) || e.EncodedPath != "" || e.Size < 0 || e.Size > MaxArchiveBytes || e.Algorithm != "SHA256" || !digest.MatchString(e.Checksum) || e.LastModified == "" || seen[e.Path] {
			return s, "", fmt.Errorf("complete SHA256 physical backup manifest files required")
		}
		seen[e.Path] = true
	}
	return s, evidence.Hash(raw), nil
}

func verifyPhysicalBaseFiles(ctx context.Context, directory, bin string, s PhysicalBaseSource) error {
	if err := physicalBaseStagingLocation(directory, s); err != nil {
		return err
	}
	entries, err := physicalTreeInventory(ctx, directory, "base-backup")
	if err != nil {
		return err
	}
	actual := PhysicalFileInventory{1, "noc.physical-base-inventory", entries, inventoryDataBytes(entries)}
	if !physicalSameInventory(actual, s.Inventory) {
		return fmt.Errorf("physical base files differ from source inventory")
	}
	version, _, err := physicalFile(filepath.Join(directory, "PG_VERSION"), 3)
	if err != nil {
		return err
	}
	rawVersion, err := io.ReadAll(version)
	version.Close()
	if err != nil || string(rawVersion) != "17\n" {
		return fmt.Errorf("PostgreSQL17 physical base version file required")
	}
	manifest, h, err := readPhysicalPGManifest(directory)
	if err != nil {
		return err
	}
	if h != s.ManifestSHA256 || strconv.FormatUint(manifest.SystemID, 10) != s.Origin.ClusterID || manifest.WAL[0] != s.WAL {
		return fmt.Errorf("physical base manifest/source origin or WAL differs")
	}
	toolHash, err := physicalToolIdentity(ctx, bin, "pg_verifybackup", s.PostgreSQLVersion)
	if err != nil {
		return err
	}
	if toolHash != s.VerifybackupToolSHA256 {
		return fmt.Errorf("physical verification tool differs from source")
	}
	dir, err := physicalDirectory(directory)
	if err != nil {
		return err
	}
	defer dir.Close()
	command := exec.CommandContext(ctx, filepath.Join(bin, "pg_verifybackup"), "--exit-on-error", "/proc/self/fd/3")
	command.Env = physicalToolEnvironment()
	command.ExtraFiles = []*os.File{dir}
	command.Stdout = &boundedDiscard{}
	command.Stderr = io.Discard
	command.WaitDelay = 2 * time.Second
	if err = command.Run(); err != nil {
		return fmt.Errorf("PostgreSQL physical backup verification failed")
	}
	entries, err = physicalTreeInventory(ctx, directory, "base-backup")
	if err != nil {
		return err
	}
	actual = PhysicalFileInventory{1, "noc.physical-base-inventory", entries, inventoryDataBytes(entries)}
	if !physicalSameInventory(actual, s.Inventory) {
		return fmt.Errorf("physical base changed during vendor verification")
	}
	return nil
}

func CheckPhysicalBase(ctx context.Context, directory, bin string, v VerifiedPhysicalBase) error {
	s, err := v.Authenticated()
	if err != nil {
		return err
	}
	return verifyPhysicalBaseFiles(ctx, directory, bin, s)
}

// CapturePhysicalBase uses a bounded tar stream with fetched required WAL. It
// leaves private failure residue and never publishes a completion source on an
// incomplete capture. The file census makes no SQL snapshot/content assertion.
func CapturePhysicalBase(ctx context.Context, dsn string, o PhysicalBaseOptions) (PhysicalBaseSource, error) {
	var s PhysicalBaseSource
	if runtime.GOARCH != "amd64" || !physicalPath(o.Directory) || !physicalPath(o.PGBin) || strings.TrimSpace(o.Reason) == "" || len(o.Reason) > 4000 {
		return s, fmt.Errorf("supported local physical base capture options required")
	}
	parent, err := physicalDirectory(filepath.Dir(o.Directory))
	if err != nil {
		return s, err
	}
	parent.Close()
	for _, p := range []string{o.Directory, o.Directory + ".tar.partial", o.Directory + ".source.json"} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			return s, fmt.Errorf("new physical base destinations required")
		}
	}
	cfg, err := physicalConnection(dsn)
	if err != nil {
		return s, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return s, fmt.Errorf("physical base source connection failed")
	}
	defer conn.Close(ctx)
	// Physical bytes are not one SQL snapshot. Acquire the migration interlock
	// before current admission reads; a snapshot taken before a blocked lock
	// could otherwise conceal a just-committed migration from this capture.
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return s, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "LOCK TABLE schema_migrations IN SHARE MODE"); err != nil {
		return s, err
	}
	if err = BackupIdentity(ctx, tx); err != nil {
		return s, err
	}
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return s, fmt.Errorf("normal installation physical backup admission required")
	}
	var directory, endpoint, iid, cluster, database, actor, checksums string
	var started, checked time.Time
	var backend, version int
	var primary, tablespaces bool
	var timeline uint32
	var segment int64
	query := `SELECT current_setting('data_directory'),host(inet_server_addr())||':'||inet_server_port()::text,pg_backend_pid(),pg_postmaster_start_time(),clock_timestamp(),current_setting('server_version_num')::integer,current_database(),current_user,system_identifier::text,NOT pg_is_in_recovery(),current_setting('data_checksums'),pg_size_bytes(current_setting('wal_segment_size')),pg_current_wal_lsn()::text,(SELECT timeline_id FROM pg_control_checkpoint()),EXISTS(SELECT 1 FROM pg_tablespace WHERE pg_tablespace_location(oid)<>'') FROM pg_control_system()`
	var walBefore string
	if err = tx.QueryRow(ctx, query).Scan(&directory, &endpoint, &backend, &started, &checked, &version, &database, &actor, &cluster, &primary, &checksums, &segment, &walBefore, &timeline, &tablespaces); err != nil {
		return s, err
	}
	if !primary || checksums != "on" || version < 170000 || version >= 180000 || tablespaces || !validPhysicalSegmentBytes(segment) || timeline == 0 || endpoint != net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))) {
		return s, fmt.Errorf("checksummed PostgreSQL17 normal local primary without external tablespaces required")
	}
	if err = tx.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&iid); err != nil {
		return s, err
	}
	relative, err := filepath.Rel(directory, o.Directory)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, "../")) {
		return s, fmt.Errorf("physical base destination must be outside source data directory")
	}
	binding, err := bindPhysicalServer(directory, backend, endpoint)
	if err != nil {
		return s, err
	}
	defer binding.directory.Close()
	baseTool, err := physicalToolIdentity(ctx, o.PGBin, "pg_basebackup", version)
	if err != nil {
		return s, err
	}
	verifyTool, err := physicalToolIdentity(ctx, o.PGBin, "pg_verifybackup", version)
	if err != nil {
		return s, err
	}
	if err = os.Mkdir(o.Directory, 0700); err != nil {
		return s, err
	}
	tarPath := o.Directory + ".tar.partial"
	stream, err := os.OpenFile(tarPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return s, err
	}
	defer stream.Close()
	cmd := exec.CommandContext(ctx, filepath.Join(o.PGBin, "pg_basebackup"), "--format=tar", "--pgdata=-", "--wal-method=fetch", "--checkpoint=spread", "--manifest-checksums=SHA256", "--no-password", "--no-slot")
	cmd.Env = append(physicalToolEnvironment(), "PGHOST="+cfg.Host, "PGPORT="+strconv.Itoa(int(cfg.Port)), "PGDATABASE="+cfg.Database, "PGUSER="+cfg.User, "PGPASSWORD="+cfg.Password, "PGSSLMODE=disable", "PGCONNECT_TIMEOUT=5")
	cmd.Stdout = &boundedFileWriter{stream, 0, MaxArchiveBytes}
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 2 * time.Second
	if err = cmd.Run(); err != nil {
		return s, fmt.Errorf("bounded physical pg_basebackup failed; private residue retained")
	}
	if err = stream.Sync(); err != nil {
		return s, err
	}
	if _, err = stream.Seek(0, 0); err != nil {
		return s, err
	}
	if err = extractPhysicalBaseTar(ctx, stream, o.Directory); err != nil {
		return s, err
	}
	entries, err := physicalTreeInventory(ctx, o.Directory, "base-backup")
	if err != nil {
		return s, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Kind == "directory" {
			p := strings.TrimPrefix(entries[i].Path, "base-backup")
			if err = syncDirectory(o.Directory + p); err != nil {
				return s, err
			}
		}
	}
	manifest, manifestHash, err := readPhysicalPGManifest(o.Directory)
	if err != nil {
		return s, err
	}
	if strconv.FormatUint(manifest.SystemID, 10) != cluster || manifest.WAL[0].Timeline != timeline {
		return s, fmt.Errorf("captured base manifest differs from inspected primary")
	}
	var walAfter string
	var finalStarted time.Time
	if err = tx.QueryRow(ctx, "SELECT NOT pg_is_in_recovery(),pg_postmaster_start_time(),pg_current_wal_lsn()::text").Scan(&primary, &finalStarted, &walAfter); err != nil {
		return s, err
	}
	if !primary || !finalStarted.Equal(started) {
		return s, fmt.Errorf("physical source changed during capture")
	}
	if err = binding.recheck(); err != nil {
		return s, err
	}
	st := binding.info.Sys().(*syscall.Stat_t)
	id, err := artifactID()
	if err != nil {
		return s, err
	}
	s = PhysicalBaseSource{SchemaVersion: 1, Kind: "noc.physical-base-source", ID: id, Scope: PhysicalBaseScope, Origin: PhysicalOrigin{directory, endpoint, cluster, iid, database}, DatabaseSchema: dbschema.Current, PostgreSQLVersion: version, SourceDirectory: PhysicalDirectory{directory, uint64(st.Dev), st.Ino}, PostmasterPID: binding.postmaster, PostmasterBootID: binding.bootID, PostmasterStartTicks: binding.startTicks, PostmasterStartedAt: started.UTC().Format(time.RFC3339Nano), PostmasterFileStartedAt: time.Unix(binding.fileStarted, 0).UTC().Format(time.RFC3339Nano), StartedAt: checked.UTC().Format(time.RFC3339Nano), CompletedAt: time.Now().UTC().Format(time.RFC3339Nano), CapturedBy: actor, Reason: o.Reason, WAL: manifest.WAL[0], WALSegmentBytes: segment, WALObservedBefore: walBefore, WALObservedAfter: walAfter, ManifestSHA256: manifestHash, Inventory: PhysicalFileInventory{1, "noc.physical-base-inventory", entries, inventoryDataBytes(entries)}, BasebackupToolSHA256: baseTool, VerifybackupToolSHA256: verifyTool, NormalPrimaryObserved: true, LiveSourceChecked: true, VendorBackupVerified: true}
	if err = s.Validate(); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = verifyPhysicalBaseFiles(ctx, o.Directory, o.PGBin, s); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = binding.recheck(); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = BackupIdentity(ctx, tx); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = stream.Close(); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = os.Remove(tarPath); err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = syncDirectory(filepath.Dir(o.Directory)); err != nil {
		return PhysicalBaseSource{}, err
	}
	s.CompletedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err = s.Validate(); err != nil {
		return PhysicalBaseSource{}, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return PhysicalBaseSource{}, err
	}
	if err = evidence.Write(o.Directory+".source.json", raw); err != nil {
		return PhysicalBaseSource{}, err
	}
	return s, nil
}
