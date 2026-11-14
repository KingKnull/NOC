package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"noc.local/platform/internal/dbschema"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

type BackupOptions struct {
	Directory string
	PGBin     string
}
type dumpRunner func(context.Context, string, string, string, *os.File) error

func pgTool(bin, name string) string {
	if bin == "" {
		return name
	}
	return filepath.Join(bin, name)
}
func dump(ctx context.Context, bin, dsn, snapshot string, out *os.File) error {
	cmd := exec.CommandContext(ctx, pgTool(bin, "pg_dump"), "--format=custom", "--no-owner", "--no-privileges", "--snapshot="+snapshot)
	environment, err := PostgresToolEnv(dsn)
	if err != nil {
		return err
	}
	cmd.Env = environment
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("snapshot pg_dump failed; inspect the protected local PostgreSQL service")
	}
	return nil
}

type boundedDiscard struct{ bytes int64 }

func (w *boundedDiscard) Write(b []byte) (int, error) {
	if w.bytes+int64(len(b)) > 16<<20 {
		return 0, fmt.Errorf("archive TOC exceeds bound")
	}
	w.bytes += int64(len(b))
	return len(b), nil
}
func archiveOpen(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 5 || info.Size() > MaxArchiveBytes {
		f.Close()
		return nil, nil, fmt.Errorf("archive must be a bounded regular file")
	}
	return f, info, nil
}
func archiveDigest(ctx context.Context, f *os.File) (string, int64, error) {
	if _, err := f.Seek(0, 0); err != nil {
		return "", 0, err
	}
	var head [5]byte
	if _, err := io.ReadFull(f, head[:]); err != nil || string(head[:]) != "PGDMP" {
		return "", 0, fmt.Errorf("PostgreSQL custom archive required")
	}
	h := sha256.New()
	h.Write(head[:])
	size := int64(5)
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		n, err := f.Read(buf)
		if n > 0 {
			size += int64(n)
			if size > MaxArchiveBytes {
				return "", 0, fmt.Errorf("archive size budget exceeded")
			}
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", 0, err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}
func archiveList(ctx context.Context, bin string, f *os.File) error {
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	// The tool receives the descriptor that was hashed, rather than reopening a
	// mutable pathname. Listing an archive executes no restore/database writes.
	cmd := exec.CommandContext(ctx, pgTool(bin, "pg_restore"), "--list", "/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{f}
	cmd.Stdout = &boundedDiscard{}
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PostgreSQL archive TOC verification failed")
	}
	return nil
}
func CheckArchive(ctx context.Context, path, bin, expected string, expectedSize int64) error {
	if !digest.MatchString(expected) || expectedSize < 5 || expectedSize > MaxArchiveBytes {
		return fmt.Errorf("expected archive fingerprint required")
	}
	f, before, err := archiveOpen(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hash, size, err := archiveDigest(ctx, f)
	if err != nil {
		return err
	}
	if hash != expected || size != expectedSize || before.Size() != size {
		return fmt.Errorf("archive bytes differ from signed proof")
	}
	if err = archiveList(ctx, bin, f); err != nil {
		return err
	}
	after, err := f.Stat()
	if err != nil {
		return err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return fmt.Errorf("archive changed during verification")
	}
	return nil
}
func CaptureBackup(ctx context.Context, dsn string, o BackupOptions) (BackupSource, error) {
	return captureBackup(ctx, dsn, o, dump)
}
func captureBackup(ctx context.Context, dsn string, o BackupOptions, run dumpRunner, witnesses ...*preservationObserver) (BackupSource, error) {
	var out BackupSource
	if o.Directory == "" {
		return out, fmt.Errorf("new private backup directory required")
	}
	if len(witnesses) > 1 || (len(witnesses) == 1 && (witnesses[0] == nil || witnesses[0].inspect == nil)) {
		return out, fmt.Errorf("invalid current-content snapshot inspector")
	}
	// Reservation is exclusive. The source file is the completion marker and is
	// published only after the synchronized archive and transaction succeed.
	if err := os.Mkdir(o.Directory, 0700); err != nil {
		return out, err
	}
	archive := filepath.Join(o.Directory, "database.dump")
	sourcePath := filepath.Join(o.Directory, "backup-source.json")
	preservationPath := filepath.Join(o.Directory, "preservation-source.json")
	complete := false
	defer func() {
		if !complete {
			os.Remove(archive)
			os.Remove(sourcePath)
			if len(witnesses) == 1 {
				os.Remove(preservationPath)
			}
			os.Remove(o.Directory)
		}
	}()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return out, fmt.Errorf("backup database connection failed; inspect protected local configuration")
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = BackupIdentity(ctx, tx); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return out, fmt.Errorf("normal installation backup admission required")
	}
	var schemaCount int
	var start time.Time
	var primary bool
	out.SchemaVersion = 1
	out.Kind = "noc.logical-backup-source"
	if err = tx.QueryRow(ctx, `SELECT gen_random_uuid(),i.id,current_database(),current_user,clock_timestamp(),current_setting('server_version_num')::integer,NOT pg_is_in_recovery(),(SELECT max(version) FROM schema_migrations),(SELECT count(*) FROM schema_migrations) FROM installation_identity i WHERE singleton`).Scan(&out.ID, &out.InstallationID, &out.Database, &out.CapturedBy, &start, &out.PostgreSQLVersion, &primary, &out.DatabaseSchema, &schemaCount); err != nil {
		return out, err
	}
	if !primary || out.DatabaseSchema != dbschema.Current || schemaCount != dbschema.Current || out.PostgreSQLVersion < 170000 || out.PostgreSQLVersion >= 180000 {
		return out, fmt.Errorf("supported normal PostgreSQL 17/schema %03d primary required", dbschema.Current)
	}
	if err = tx.QueryRow(ctx, `SELECT system_identifier::text FROM pg_control_system()`).Scan(&out.ClusterID); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT pg_current_wal_lsn()::text`).Scan(&out.WALAtSnapshot); err != nil {
		return out, err
	}
	out.StartedAt = start.UTC().Format(time.RFC3339Nano)
	var snapshot string
	if err = tx.QueryRow(ctx, "SELECT pg_export_snapshot()").Scan(&snapshot); err != nil {
		return out, err
	}
	out.Workspaces, err = Census(ctx, tx)
	if err != nil {
		return out, err
	}
	out.Data, err = FingerprintDatabase(ctx, tx)
	if err != nil {
		return out, err
	}
	var preservation PreservationContext
	if len(witnesses) == 1 {
		preservation, err = inspectPreservationSnapshot(ctx, tx, out, witnesses[0])
		if err != nil {
			return out, err
		}
	}
	file, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return out, err
	}
	if err = run(ctx, o.PGBin, dsn, snapshot, file); err != nil {
		file.Close()
		return out, err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return out, err
	}
	if err = file.Close(); err != nil {
		return out, err
	}
	f, info, err := archiveOpen(archive)
	if err != nil {
		return out, err
	}
	out.ArchiveSHA256, out.ArchiveSize, err = archiveDigest(ctx, f)
	f.Close()
	if err != nil {
		return out, err
	}
	if info.Size() != out.ArchiveSize {
		return out, fmt.Errorf("captured archive changed")
	}
	if err = CheckArchive(ctx, archive, o.PGBin, out.ArchiveSHA256, out.ArchiveSize); err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.CompletedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err = out.Validate(); err != nil {
		return out, err
	}
	if len(witnesses) == 1 {
		capture := PreservationCapture{SchemaVersion: 1, Kind: "noc.current-content-backup-source", Scope: PreservationScope, Backup: out, Current: preservation, ReleaseSupported: false}
		if err = capture.Validate(); err != nil {
			return out, err
		}
		if err = publishPreservationCapture(preservationPath, capture); err != nil {
			return out, err
		}
		witnesses[0].source = capture
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return out, err
	}
	if err = evidence.Write(sourcePath, raw); err != nil {
		return out, err
	}
	parent, err := os.Open(filepath.Dir(o.Directory))
	if err != nil {
		return out, err
	}
	err = parent.Sync()
	parent.Close()
	if err != nil {
		return out, err
	}
	complete = true
	return out, nil
}

type RestoreCheck struct {
	ID               string `json:"id"`
	SchemaVersion    int    `json:"schema_version"`
	Kind             string `json:"kind"`
	BackupID         string `json:"backup_id"`
	BackupSHA256     string `json:"backup_sha256"`
	InstallationID   string `json:"installation_id"`
	DatabaseSchema   int    `json:"database_schema"`
	TargetDatabase   string `json:"target_database"`
	TargetClusterID  string `json:"target_cluster_id"`
	CheckedAt        string `json:"checked_at"`
	CheckedBy        string `json:"checked_by"`
	Tables           int    `json:"tables"`
	DataVerified     bool   `json:"data_verified"`
	RestoreExecuted  bool   `json:"restore_executed"`
	ReleaseSupported bool   `json:"release_supported"`
}

func InspectRestoredBackup(ctx context.Context, dsn string, v VerifiedBackup) (RestoreCheck, error) {
	var out RestoreCheck
	_, err := v.Authenticated()
	if err != nil {
		return out, err
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return out, fmt.Errorf("restore inspection connection failed; inspect protected local configuration")
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	out, err = InspectRestoredBackupTx(ctx, tx, v)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// InspectRestoredBackupTx verifies the full original snapshot inside the exact
// read-only transaction later used for original-row recovery comparison.
func InspectRestoredBackupTx(ctx context.Context, tx pgx.Tx, v VerifiedBackup) (RestoreCheck, error) {
	var out RestoreCheck
	source, err := v.Authenticated()
	if err != nil {
		return out, err
	}
	var readOnly, isolation string
	if err = tx.QueryRow(ctx, "SHOW transaction_read_only").Scan(&readOnly); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolation); err != nil {
		return out, err
	}
	if readOnly != "on" || (isolation != "repeatable read" && isolation != "serializable") {
		return out, fmt.Errorf("complete snapshot inspection requires a read-only repeatable transaction")
	}
	if err = BackupIdentity(ctx, tx); err != nil {
		return out, err
	}
	var iid, db, actor, cluster string
	var schema, count, pgVersion int
	var at time.Time
	if err = tx.QueryRow(ctx, `SELECT i.id,current_database(),current_user,clock_timestamp(),(SELECT max(version) FROM schema_migrations),(SELECT count(*) FROM schema_migrations) FROM installation_identity i WHERE singleton`).Scan(&iid, &db, &actor, &at, &schema, &count); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT system_identifier::text FROM pg_control_system()`).Scan(&cluster); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT current_setting('server_version_num')::integer`).Scan(&pgVersion); err != nil {
		return out, err
	}
	if pgVersion < 170000 || pgVersion >= 180000 {
		return out, fmt.Errorf("PostgreSQL 17 restore target required")
	}
	if iid != source.InstallationID || schema != source.DatabaseSchema || count != schema {
		return out, fmt.Errorf("restored installation/schema differs from signed backup")
	}
	if db == source.Database && cluster == source.ClusterID {
		return out, fmt.Errorf("separate isolated restore target required")
	}
	census, err := Census(ctx, tx)
	if err != nil {
		return out, err
	}
	a, _ := evidence.Canonical(census)
	b, _ := evidence.Canonical(source.Workspaces)
	if string(a) != string(b) {
		return out, fmt.Errorf("restored workspace census differs")
	}
	data, err := FingerprintDatabase(ctx, tx)
	if err != nil {
		return out, err
	}
	a, _ = evidence.Canonical(data)
	b, _ = evidence.Canonical(source.Data)
	if string(a) != string(b) {
		return out, fmt.Errorf("restored schema/table content differs from signed snapshot")
	}
	id, err := artifactID()
	if err != nil {
		return out, err
	}
	out = RestoreCheck{ID: id, SchemaVersion: 1, Kind: "noc.logical-restore-check", BackupID: source.ID, BackupSHA256: v.SHA256, InstallationID: iid, DatabaseSchema: schema, TargetDatabase: db, TargetClusterID: cluster, CheckedAt: at.UTC().Format(time.RFC3339Nano), CheckedBy: actor, Tables: len(data.Tables), DataVerified: true, RestoreExecuted: false, ReleaseSupported: false}
	return out, out.MatchesBackup(v)
}
