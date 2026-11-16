package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

type PhysicalFiles struct{ Bundle, Inventory, RecoveryLog string }

// CheckPhysicalArtifacts rechecks retained bytes for sealing or verification.
// It does not connect to a server or repeat the live process/log observations.
// The log can have appended since capture; its recorded prefix must still match.
func CheckPhysicalArtifacts(ctx context.Context, s PhysicalSnapshot, files PhysicalFiles) error {
	if s.Kind != "noc.physical-reference-source" && s.Kind != "noc.physical-inspection-source" {
		return fmt.Errorf("physical snapshot artifact kind required")
	}
	if err := s.validate(s.Kind); err != nil {
		return err
	}
	for _, artifact := range []struct {
		path, hash   string
		bytes, limit int64
	}{{files.Bundle, s.BundleSHA256, s.BundleBytes, MaxArchiveBytes}, {files.Inventory, s.InventorySHA256, s.InventoryBytes, MaxPhysicalInventoryBytes}} {
		n, err := physicalFileHash(ctx, artifact.path, artifact.hash, artifact.limit)
		if err != nil {
			return err
		}
		if n != artifact.bytes {
			return fmt.Errorf("physical artifact size differs from snapshot")
		}
	}
	f, info, err := physicalFile(files.RecoveryLog, MaxPhysicalLogBytes)
	if err != nil {
		return err
	}
	defer f.Close()
	if info.Size() < s.Log.Bytes {
		return fmt.Errorf("captured physical log prefix is truncated")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	raw := make([]byte, int(s.Log.Bytes))
	if _, err = io.ReadFull(f, raw); err != nil || hex.EncodeToString(sha256Sum(raw)) != s.Log.SHA256 {
		return fmt.Errorf("captured physical log prefix differs from snapshot")
	}
	return ctx.Err()
}

// CapturePhysicalReference observes an already restored and paused target. It
// never restores files, changes settings, starts a service or promotes a target.
// The caller separately reviews and signs this captured reference.
func CapturePhysicalReference(ctx context.Context, dsn string, origin PhysicalOrigin, target PhysicalTarget, bundleSHA256, inventorySHA256 string, files PhysicalFiles) (PhysicalReferenceSource, error) {
	s, err := inspectPhysicalSnapshot(ctx, dsn, origin, target, bundleSHA256, inventorySHA256, files)
	if err != nil {
		return PhysicalReferenceSource{}, err
	}
	s.Kind = "noc.physical-reference-source"
	out := PhysicalReferenceSource{s}
	return out, out.Validate()
}

func InspectPhysicalTarget(ctx context.Context, dsn string, reference VerifiedPhysicalReference, files PhysicalFiles) (PhysicalInspectionSource, error) {
	r, err := reference.Authenticated()
	if err != nil {
		return PhysicalInspectionSource{}, err
	}
	s, err := inspectPhysicalSnapshot(ctx, dsn, r.Origin, r.Target, r.BundleSHA256, r.InventorySHA256, files)
	if err != nil {
		return PhysicalInspectionSource{}, err
	}
	s.Kind = "noc.physical-inspection-source"
	out := PhysicalInspectionSource{s, r.ID, reference.SHA256}
	return out, out.Matches(reference)
}

func physicalConnection(dsn string) (*pgx.ConnConfig, error) {
	if runtime.GOOS != "linux" || len(dsn) > 16384 {
		return nil, fmt.Errorf("supported local Linux physical inspector required")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || !physicalEndpoint(u.Host) || u.Fragment != "" || u.User == nil || u.User.Username() == "" || u.Path == "" || u.Path == "/" {
		return nil, fmt.Errorf("explicit local physical inspection connection required")
	}
	for key, values := range u.Query() {
		if len(values) != 1 || (key != "sslmode" && key != "connect_timeout") {
			return nil, fmt.Errorf("physical inspection routing overrides are not supported")
		}
	}
	if u.Query().Get("sslmode") != "disable" {
		return nil, fmt.Errorf("explicit private loopback non-TLS profile required")
	}
	if value := u.Query().Get("connect_timeout"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 5 {
			return nil, fmt.Errorf("bounded physical connection timeout required")
		}
	}
	if os.Getenv("PGSERVICE") != "" || os.Getenv("PGSERVICEFILE") != "" || os.Getenv("PGHOSTADDR") != "" || os.Getenv("PGOPTIONS") != "" {
		return nil, fmt.Errorf("ambient physical connection routing/options are not accepted")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || cfg.Host != "127.0.0.1" || len(cfg.Fallbacks) != 0 || cfg.TLSConfig != nil {
		return nil, fmt.Errorf("one explicit local physical connection required")
	}
	for key := range cfg.RuntimeParams {
		if key != "application_name" {
			return nil, fmt.Errorf("ambient physical session parameters are not accepted")
		}
	}
	cfg.ConnectTimeout = 5 * time.Second
	return cfg, nil
}

func physicalSourceUnavailable(ctx context.Context, endpoint string) error {
	dialer := net.Dialer{Timeout: time.Second}
	c, err := dialer.DialContext(ctx, "tcp4", endpoint)
	if err == nil {
		c.Close()
		return fmt.Errorf("declared physical source endpoint is still reachable")
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("physical source unavailability is unproven")
	}
	return nil
}

func physicalPrivateInfo(info os.FileInfo, directory bool) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0077 != 0 || (directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) {
		return fmt.Errorf("private owned physical evidence object required")
	}
	return nil
}
func physicalFile(path string, limit int64) (*os.File, os.FileInfo, error) {
	if !physicalPath(path) {
		return nil, nil, fmt.Errorf("canonical physical evidence file path required")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("physical evidence file unavailable")
	}
	i, err := f.Stat()
	if err == nil {
		err = physicalPrivateInfo(i, false)
	}
	if err == nil && (i.Size() < 1 || i.Size() > limit) {
		err = fmt.Errorf("physical evidence byte bound exceeded")
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, i, nil
}
func physicalFileHash(ctx context.Context, path, expected string, limit int64) (int64, error) {
	f, i, err := physicalFile(path, limit)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		n, err := f.Read(buf)
		if n > 0 {
			size += int64(n)
			if size > i.Size() {
				return 0, fmt.Errorf("physical evidence grew during inspection")
			}
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	final, err := f.Stat()
	if err != nil || size != i.Size() || final.Size() != i.Size() || !final.ModTime().Equal(i.ModTime()) || hex.EncodeToString(h.Sum(nil)) != expected {
		return 0, fmt.Errorf("physical evidence bytes differ from expected digest")
	}
	return size, nil
}

func processParent(pid int) (int, error) {
	if pid < 1 {
		return 0, fmt.Errorf("live local process identity required")
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil || len(raw) > 16384 {
		return 0, fmt.Errorf("live local process unavailable")
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PPid:") {
			return strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "PPid:")))
		}
	}
	return 0, fmt.Errorf("local process parent unavailable")
}

type physicalHostBinding struct {
	directory   *os.File
	info        os.FileInfo
	postmaster  int
	backend     int
	bootID      string
	startTicks  uint64
	fileStarted int64
	endpoint    string
}

// Linux stat field 22 is an exact process-generation identity within one boot.
// comm may contain spaces and parentheses; splitting the entire line is unsafe.
func physicalProcessStart(raw []byte, pid int) (uint64, error) {
	if pid < 1 || len(raw) > 16384 {
		return 0, fmt.Errorf("bounded kernel process identity required")
	}
	end := strings.LastIndexByte(string(raw), ')')
	begin := strings.IndexByte(string(raw), '(')
	if begin < 2 || end <= begin || end+2 >= len(raw) || raw[begin-1] != ' ' || raw[end+1] != ' ' {
		return 0, fmt.Errorf("bounded kernel process identity required")
	}
	actual, err := strconv.Atoi(string(raw[:begin-1]))
	fields := strings.Fields(string(raw[end+2:]))
	if err != nil || actual != pid || len(fields) < 20 || len(fields[0]) != 1 || !strings.Contains("RSDTtWPI", fields[0]) {
		return 0, fmt.Errorf("live kernel process identity differs")
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || ticks == 0 || strconv.FormatUint(ticks, 10) != fields[19] {
		return 0, fmt.Errorf("kernel process start ticks required")
	}
	return ticks, nil
}

func physicalKernelIdentity(pid int) (string, uint64, error) {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil || len(boot) != 37 || boot[36] != '\n' || !evidence.UUID.Match(boot[:36]) {
		return "", 0, fmt.Errorf("kernel boot identity unavailable")
	}
	if pid < 1 {
		return "", 0, fmt.Errorf("live kernel process required")
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", 0, fmt.Errorf("kernel process identity unavailable")
	}
	ticks, err := physicalProcessStart(raw, pid)
	return string(boot[:36]), ticks, err
}

func bindPhysicalHost(dataDirectory string, backend int, endpoint string, origin PhysicalOrigin) (*physicalHostBinding, error) {
	if !physicalPath(dataDirectory) || dataDirectory == origin.Directory || endpoint == origin.Endpoint {
		return nil, fmt.Errorf("separate physical target directory/endpoint required")
	}
	binding, err := bindPhysicalServer(dataDirectory, backend, endpoint)
	if err != nil {
		return nil, err
	}
	if source, err := os.Stat(origin.Directory); err == nil && os.SameFile(source, binding.info) {
		binding.directory.Close()
		return nil, fmt.Errorf("physical target aliases the source directory")
	} else if err != nil && !os.IsNotExist(err) {
		binding.directory.Close()
		return nil, fmt.Errorf("physical source directory identity unavailable")
	}
	return binding, nil
}

// The same local kernel/directory binding applies to primary base capture and
// paused recovery inspection. Origin-separation admission belongs to the caller.
func bindPhysicalServer(dataDirectory string, backend int, endpoint string) (*physicalHostBinding, error) {
	if !physicalPath(dataDirectory) || !physicalEndpoint(endpoint) {
		return nil, fmt.Errorf("canonical local physical server required")
	}
	resolved, err := filepath.EvalSymlinks(dataDirectory)
	if err != nil || resolved != dataDirectory {
		return nil, fmt.Errorf("physical directory aliases are not accepted")
	}
	dir, err := os.OpenFile(dataDirectory, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("private target directory unavailable")
	}
	fail := func(err error) (*physicalHostBinding, error) { dir.Close(); return nil, err }
	info, err := dir.Stat()
	if err != nil {
		return fail(err)
	}
	if err = physicalPrivateInfo(info, true); err != nil {
		return fail(err)
	}
	parent, err := processParent(backend)
	if err != nil {
		return fail(err)
	}
	boot, ticks, err := physicalKernelIdentity(parent)
	if err != nil {
		return fail(err)
	}
	out := &physicalHostBinding{directory: dir, info: info, postmaster: parent, backend: backend, bootID: boot, startTicks: ticks, endpoint: endpoint}
	if err = out.recheck(); err != nil {
		return fail(err)
	}
	return out, nil
}

func (b *physicalHostBinding) recheck() error {
	boot, ticks, err := physicalKernelIdentity(b.postmaster)
	if err != nil || boot != b.bootID || ticks != b.startTicks {
		return fmt.Errorf("postmaster kernel process identity changed")
	}
	parent, err := processParent(b.backend)
	if err != nil || parent != b.postmaster {
		return fmt.Errorf("connected backend postmaster parent changed")
	}
	info, err := b.directory.Stat()
	if err != nil || !os.SameFile(info, b.info) {
		return fmt.Errorf("physical directory identity changed")
	}
	current, err := os.Lstat(b.directory.Name())
	if err != nil || !os.SameFile(current, b.info) || current.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("physical directory path changed")
	}
	if err = physicalPrivateInfo(current, true); err != nil {
		return err
	}
	fd, err := syscall.Openat(int(b.directory.Fd()), "postmaster.pid", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("physical postmaster identity unavailable")
	}
	f := os.NewFile(uintptr(fd), "postmaster.pid")
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return err
	}
	if err = physicalPrivateInfo(i, false); err != nil || i.Size() > 4096 {
		return fmt.Errorf("private bounded postmaster identity required")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(raw) > 4096 {
		return fmt.Errorf("postmaster identity read failed")
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 8 {
		return fmt.Errorf("complete postmaster identity required")
	}
	pid, err := strconv.Atoi(lines[0])
	if err != nil || pid != b.postmaster || lines[1] != b.directory.Name() {
		return fmt.Errorf("postmaster PID/directory differs from connected server")
	}
	fileStarted, err := strconv.ParseInt(lines[2], 10, 64)
	if err != nil || fileStarted <= 0 || (b.fileStarted != 0 && b.fileStarted != fileStarted) {
		return fmt.Errorf("postmaster PID-file start clock changed or invalid")
	}
	b.fileStarted = fileStarted
	_, port, _ := net.SplitHostPort(b.endpoint)
	if lines[3] != port {
		return fmt.Errorf("postmaster endpoint identity differs")
	}
	return nil
}

var physicalLogLine = regexp.MustCompile(`\[([0-9]+)\] LOG:  (.*)$`)
var physicalCommitBoundary = regexp.MustCompile(`^recovery stopping (before|after) (commit|abort) of transaction [0-9]+, time (.+)$`)

func physicalLogBoundary(ctx context.Context, tx pgx.Tx, raw []byte, postmaster int, target PhysicalTarget) (PhysicalRecoveryLog, error) {
	var result PhysicalRecoveryLog
	started := false
	stopPID := 0
	paused := false
	for _, line := range strings.Split(string(raw), "\n") {
		match := physicalLogLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		pid, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		message := match[2]
		if pid == postmaster && strings.HasPrefix(message, "starting PostgreSQL 17.") {
			started = true
			stopPID = 0
			paused = false
			result = PhysicalRecoveryLog{}
			continue
		}
		if !started {
			continue
		}
		if message == "pausing at the end of recovery" && pid == stopPID {
			paused = true
			continue
		}
		if target.Kind == "name" && strings.HasPrefix(message, "recovery stopping at restore point \""+target.Value+"\", time ") {
			stopPID = pid
			result.BoundaryKind = "name"
			result.BoundaryEvent = "restore_point"
			continue
		}
		if target.Kind == "time" {
			boundary := physicalCommitBoundary.FindStringSubmatch(message)
			if boundary == nil || len(boundary[3]) > 128 {
				continue
			}
			var at time.Time
			if err := tx.QueryRow(ctx, "SELECT $1::text::timestamptz", boundary[3]).Scan(&at); err != nil {
				return result, fmt.Errorf("unsupported physical recovery-log commit clock")
			}
			stopPID = pid
			result.BoundaryKind = boundary[1]
			result.BoundaryEvent = boundary[2]
			result.BoundaryTime = at.UTC().Format(time.RFC3339Nano)
		}
	}
	parent, err := processParent(stopPID)
	if !started || !paused || err != nil || parent != postmaster {
		return result, fmt.Errorf("current live startup-child target-stop/pause log evidence required")
	}
	result.StartupPID = stopPID
	result.TargetPaused = true
	result.SHA256 = hex.EncodeToString(sha256Sum(raw))
	result.Bytes = int64(len(raw))
	return result, nil
}
func sha256Sum(raw []byte) []byte { sum := sha256.Sum256(raw); return sum[:] }

func inspectPhysicalSnapshot(ctx context.Context, dsn string, origin PhysicalOrigin, target PhysicalTarget, bundleSHA256, inventorySHA256 string, files PhysicalFiles) (PhysicalSnapshot, error) {
	var out PhysicalSnapshot
	if err := origin.Validate(); err != nil {
		return out, err
	}
	if err := target.Validate(); err != nil {
		return out, err
	}
	if !digest.MatchString(bundleSHA256) || !digest.MatchString(inventorySHA256) {
		return out, fmt.Errorf("independently expected physical artifact digests required")
	}
	cfg, err := physicalConnection(dsn)
	if err != nil {
		return out, err
	}
	endpoint := net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))
	if endpoint == origin.Endpoint {
		return out, fmt.Errorf("source cannot be inspected as a restored physical target")
	}
	if err = physicalSourceUnavailable(ctx, origin.Endpoint); err != nil {
		return out, err
	}
	bundleBytes, err := physicalFileHash(ctx, files.Bundle, bundleSHA256, MaxArchiveBytes)
	if err != nil {
		return out, err
	}
	inventoryBytes, err := physicalFileHash(ctx, files.Inventory, inventorySHA256, MaxPhysicalInventoryBytes)
	if err != nil {
		return out, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return out, fmt.Errorf("local physical target connection failed")
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = BackupIdentity(ctx, tx); err != nil {
		return out, err
	}
	var recovering, paused bool
	var directory, actualEndpoint, iid, database, cluster, replay string
	var backend, pgVersion int
	var started, checked time.Time
	if err = tx.QueryRow(ctx, `SELECT pg_is_in_recovery(),pg_is_wal_replay_paused(),current_setting('data_directory'),host(inet_server_addr())||':'||inet_server_port()::text,pg_backend_pid(),pg_postmaster_start_time(),clock_timestamp(),current_setting('server_version_num')::integer,current_database(),system_identifier::text,pg_last_wal_replay_lsn()::text FROM pg_control_system()`).Scan(&recovering, &paused, &directory, &actualEndpoint, &backend, &started, &checked, &pgVersion, &database, &cluster, &replay); err != nil {
		return out, err
	}
	if !recovering || !paused {
		return out, fmt.Errorf("physical target is not paused in recovery")
	}
	if actualEndpoint != endpoint {
		return out, fmt.Errorf("physical server endpoint differs from explicit connection")
	}
	if database != origin.Database || cluster != origin.ClusterID {
		return out, fmt.Errorf("physical database/cluster differs from declared origin")
	}
	if pgVersion < 170000 || pgVersion >= 180000 {
		return out, fmt.Errorf("PostgreSQL17 physical target required")
	}
	if err = tx.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&iid); err != nil {
		return out, err
	}
	if iid != origin.InstallationID {
		return out, fmt.Errorf("physical installation identity differs from declared source")
	}
	if err = physicalSettings(ctx, tx, target); err != nil {
		return out, err
	}
	binding, err := bindPhysicalHost(directory, backend, endpoint, origin)
	if err != nil {
		return out, err
	}
	defer binding.directory.Close()
	log, info, err := physicalFile(files.RecoveryLog, MaxPhysicalLogBytes)
	if err != nil {
		return out, err
	}
	defer log.Close()
	checkLog := func() error {
		active, err := os.Stat(fmt.Sprintf("/proc/%d/fd/2", binding.postmaster))
		if err != nil || !os.SameFile(active, info) {
			return fmt.Errorf("physical recovery log is not the current postmaster stderr descriptor")
		}
		return nil
	}
	if err = checkLog(); err != nil {
		return out, err
	}
	raw := make([]byte, int(info.Size()))
	if _, err = io.ReadFull(log, raw); err != nil {
		return out, fmt.Errorf("physical log prefix unavailable")
	}
	logProof, err := physicalLogBoundary(ctx, tx, raw, binding.postmaster, target)
	if err != nil {
		return out, err
	}
	census, err := Census(ctx, tx)
	if err != nil {
		return out, err
	}
	data, err := FingerprintDatabase(ctx, tx)
	if err != nil {
		return out, err
	}
	var actor string
	var finalStarted time.Time
	if err = tx.QueryRow(ctx, "SELECT current_user,pg_is_in_recovery(),pg_is_wal_replay_paused(),pg_last_wal_replay_lsn()::text,clock_timestamp(),pg_postmaster_start_time()").Scan(&actor, &recovering, &paused, &actualEndpoint, &checked, &finalStarted); err != nil {
		return out, err
	}
	if !recovering || !paused || actualEndpoint != replay || !finalStarted.Equal(started) {
		return out, fmt.Errorf("physical target replay changed during inspection")
	}
	if err = physicalSettings(ctx, tx, target); err != nil {
		return out, err
	}
	if err = binding.recheck(); err != nil {
		return out, err
	}
	if err = checkLog(); err != nil {
		return out, err
	}
	if err = physicalSourceUnavailable(ctx, origin.Endpoint); err != nil {
		return out, err
	}
	host, err := os.Hostname()
	if err != nil {
		return out, err
	}
	id, err := artifactID()
	if err != nil {
		return out, err
	}
	st := binding.info.Sys().(*syscall.Stat_t)
	out = PhysicalSnapshot{SchemaVersion: 1, Kind: "noc.physical-reference-source", ID: id, Scope: PhysicalScope, Origin: origin, Target: target, BundleSHA256: bundleSHA256, BundleBytes: bundleBytes, InventorySHA256: inventorySHA256, InventoryBytes: inventoryBytes, DatabaseSchema: dbschema.Current, PostgreSQLVersion: pgVersion, Host: host, Directory: PhysicalDirectory{directory, uint64(st.Dev), st.Ino}, Endpoint: endpoint, PostmasterPID: binding.postmaster, PostmasterBootID: binding.bootID, PostmasterStartTicks: binding.startTicks, PostmasterStartedAt: started.UTC().Format(time.RFC3339Nano), PostmasterFileStartedAt: time.Unix(binding.fileStarted, 0).UTC().Format(time.RFC3339Nano), ReplayLSN: replay, Log: logProof, CheckedAt: checked.UTC().Format(time.RFC3339Nano), CheckedBy: actor, SourceEndpointUnavailable: true, DataVerified: true, ArtifactBytesVerified: true, Workspaces: census, Data: data, ReleaseSupported: false}
	if err = out.validate(out.Kind); err != nil {
		return PhysicalSnapshot{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return PhysicalSnapshot{}, err
	}
	return out, nil
}

func physicalSettings(ctx context.Context, tx pgx.Tx, target PhysicalTarget) error {
	var action, timeline, name, targetTime, targetLSN, targetXID, immediate, primary, archive, prefix, checksums string
	var inclusive bool
	var controlTimeline uint32
	if err := tx.QueryRow(ctx, `SELECT current_setting('recovery_target_action'),current_setting('recovery_target_timeline'),current_setting('recovery_target_name'),current_setting('recovery_target_time'),current_setting('recovery_target_lsn'),current_setting('recovery_target_xid'),current_setting('recovery_target'),current_setting('primary_conninfo'),current_setting('archive_mode'),current_setting('log_line_prefix'),current_setting('data_checksums'),current_setting('recovery_target_inclusive')::boolean,timeline_id FROM pg_control_checkpoint()`).Scan(&action, &timeline, &name, &targetTime, &targetLSN, &targetXID, &immediate, &primary, &archive, &prefix, &checksums, &inclusive, &controlTimeline); err != nil {
		return err
	}
	if action != "pause" || timeline != strconv.FormatUint(uint64(target.Timeline), 10) || controlTimeline != target.Timeline || targetLSN != "" || targetXID != "" || immediate != "" || primary != "" || archive != "off" || prefix != "%m [%p] " || checksums != "on" || inclusive != target.Inclusive {
		return fmt.Errorf("physical target settings/profile differ from explicit boundary")
	}
	if target.Kind == "name" {
		if name != target.Value || targetTime != "" {
			return fmt.Errorf("named physical target differs")
		}
		return nil
	}
	if name != "" || targetTime == "" {
		return fmt.Errorf("time physical target differs")
	}
	var at time.Time
	if err := tx.QueryRow(ctx, "SELECT $1::text::timestamptz", targetTime).Scan(&at); err != nil {
		return err
	}
	want, _ := time.Parse(time.RFC3339Nano, target.Value)
	if !at.Equal(want) {
		return fmt.Errorf("physical recovery target time differs")
	}
	return nil
}
