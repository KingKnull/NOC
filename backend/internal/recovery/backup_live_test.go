package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/db"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

// This exercise needs a dedicated test server. It creates two disposable
// databases and validates their resolved names before migration or restore.
func TestBackupLivePGXExportedSnapshotRestoreAndTamper(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; live exported-snapshot backup/restore unverified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("test server connection failed")
	}
	defer admin.Close(ctx)
	var token [8]byte
	rand.Read(token[:])
	suffix := hex.EncodeToString(token[:])
	sourceName, targetName := "noc_backup_source_"+suffix, "noc_backup_target_"+suffix
	conns := map[string]*pgx.Conn{}
	dsns := map[string]string{}
	for _, name := range []string{sourceName, targetName} {
		quoted := pgx.Identifier{name}.Sanitize()
		if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if c := conns[name]; c != nil {
				c.Close(cleanup)
			}
			if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
				t.Error("disposable database cleanup failed")
			}
		}()
		copyURL := *u
		copyURL.Path = "/" + name
		copyURL.RawPath = ""
		query := copyURL.Query()
		query.Del("dbname")
		query.Del("database")
		copyURL.RawQuery = query.Encode()
		config, err := pgx.ParseConfig(copyURL.String())
		if err != nil || config.Database != name {
			t.Fatal("test URL database override")
		}
		conn, err := pgx.Connect(ctx, copyURL.String())
		if err != nil {
			t.Fatal("disposable database connection failed")
		}
		conns[name] = conn
		dsns[name] = copyURL.String()
		var actual string
		if err = conn.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != name {
			t.Fatal("resolved test database differs; no writes attempted")
		}
	}
	source, target := conns[sourceName], conns[targetName]
	migrations, err := db.Migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range migrations {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, err := db.Migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = source.Exec(ctx, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	workspace := "30000000-0000-4000-8000-000000000001"
	if _, err = source.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Original snapshot')", workspace); err != nil {
		t.Fatal(err)
	}
	collector := "40000000-0000-4000-8000-000000000021"
	if _, err = source.Exec(ctx, "INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,'{}',1)", workspace, collector); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Exec(ctx, "INSERT INTO telemetry_admission_buckets VALUES($1,'workspace',$2,1000000,2000000,clock_timestamp())", workspace, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Exec(ctx, "INSERT INTO telemetry_series_registry VALUES($1,$2,$3,clock_timestamp())", workspace, collector, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	logID := "40000000-0000-4000-8000-000000000023"
	if _, err = source.Exec(ctx, `INSERT INTO log_records(workspace_id,id,kind,data,version) VALUES($1::uuid,$2::uuid,'source',jsonb_build_object('id',$2::uuid::text,'workspace_id',$1::uuid::text,'site','Isolated backup fixture','version',1,'created_at','2026-11-14T00:00:00Z','updated_at','2026-11-14T00:00:00Z','name','Original retained log source'),1)`, workspace, logID); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Exec(ctx, `INSERT INTO log_record_history(workspace_id,record_id,version,data) SELECT workspace_id,id,version,data FROM log_records WHERE workspace_id=$1 AND id=$2`, workspace, logID); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Exec(ctx, `INSERT INTO flow_records(workspace_id,connector_id,record_key,definition_hash,site,end_ms,received_at,data) VALUES($1,$2,$3,$4,'Isolated backup fixture',1794614400000,clock_timestamp(),'{"octets":"9007199254740993","packets":"5","fixture":true}')`, workspace, collector, strings.Repeat("d", 64), strings.Repeat("e", 64)); err != nil {
		t.Fatal(err)
	}
	native := seedNativeBackupHistory(t, ctx, source, workspace)
	topologyOriginals := seedTopologyBackupHistory(t, ctx, source, workspace)
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	dir := filepath.Join(t.TempDir(), "backup")
	run := func(ctx context.Context, bin, dsn, snapshot string, out *os.File) error {
		// This commit happens after the fingerprint and exported snapshot, before
		// pg_dump. A dump with no shared snapshot would capture the changed name.
		if _, err := source.Exec(ctx, "UPDATE workspaces SET name='Concurrent later write' WHERE id=$1", workspace); err != nil {
			return err
		}
		return dump(ctx, bin, dsn, snapshot, out)
	}
	captured, err := captureBackup(ctx, dsns[sourceName], BackupOptions{Directory: dir, PGBin: bin}, run)
	if err != nil {
		t.Fatal(err)
	}
	if captured.Workspaces[0].Name != "Original snapshot" {
		t.Fatal("source snapshot was not isolated")
	}
	for name, expected := range map[string]int64{"telemetry_admission_buckets": 1, "telemetry_series_registry": 1, "log_records": 1, "log_record_history": 1, "flow_records": 1, "sentinel_agents": 1, "sentinel_enrollments": 1, "sentinel_configurations": 1, "sentinel_certificates": 3, "sentinel_samples": 1} {
		found := false
		for _, table := range captured.Data.Tables {
			if table.Name == name && table.Rows == expected {
				found = true
			}
		}
		if !found {
			t.Fatalf("schema-%03d backup omitted %s", dbschema.Current, name)
		}
	}
	if err = CheckArchive(ctx, filepath.Join(dir, "database.dump"), bin, captured.ArchiveSHA256, captured.ArchiveSize); err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sealed, err := SealBackup(captured, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyBackup(sealed, pub, evidence.Hash(sealed), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Credentials stay in a private service file, rather than process arguments.
	restoreArchive := filepath.Join(dir, "database.dump")
	protectedRoot := t.TempDir()
	t.Run("EncryptedIndependentKeyRecovery", func(t *testing.T) {
		if os.Getenv("NOC_TEST_GPG") != "1" {
			t.Skip("NOC_TEST_GPG not enabled; database restore from genuinely encrypted recovered archive unverified")
		}
		keyPath := filepath.Join(protectedRoot, "storage-key")
		if _, err := GenerateStorageKey(keyPath); err != nil {
			t.Fatal(err)
		}
		key, err := ReadStorageKey(keyPath)
		if err != nil {
			t.Fatal(err)
		}
		recoveryKeyPath := filepath.Join(protectedRoot, "independent-key-copy")
		keyBytes, err := os.ReadFile(keyPath)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(recoveryKeyPath, keyBytes, 0600); err != nil {
			t.Fatal(err)
		}
		options := StorageOptions{Directory: filepath.Join(protectedRoot, "encrypted"), PGBin: bin, GPGBin: os.Getenv("NOC_GPG_BIN"), Reason: "Disposable encrypted restore/key recovery"}
		protected, err := ProtectBackup(ctx, restoreArchive, verified, key, options)
		if err != nil {
			t.Fatal(err)
		}
		storagePub, storagePrivate, _ := ed25519.GenerateKey(rand.Reader)
		sealed, err := SealStorage(protected, storagePrivate, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		storage, err := VerifyStorage(sealed, storagePub, evidence.Hash(sealed), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(keyPath); err != nil {
			t.Fatal(err)
		}
		recoveredKey, err := ReadStorageKey(recoveryKeyPath)
		if err != nil {
			t.Fatal(err)
		}
		recovered := options
		recovered.Directory = filepath.Join(protectedRoot, "decrypted")
		if err = DecryptBackup(ctx, options.Directory, storage, verified, recoveredKey, recovered); err != nil {
			t.Fatal(err)
		}
		restoreArchive = filepath.Join(recovered.Directory, "database.dump")
	})
	toolEnvironment, err := PostgresToolEnv(dsns[targetName])
	if err != nil {
		t.Fatal(err)
	}
	restore := exec.CommandContext(ctx, pgTool(bin, "pg_restore"), "--dbname="+targetName, "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", restoreArchive)
	restore.Env = toolEnvironment
	restore.Stdout = io.Discard
	restore.Stderr = io.Discard
	if err = restore.Run(); err != nil {
		t.Fatal("disposable pg_restore failed; inspect protected test service configuration")
	}
	checked, err := InspectRestoredBackup(ctx, dsns[targetName], verified)
	if err != nil || !checked.DataVerified || checked.RestoreExecuted || checked.ReleaseSupported {
		t.Fatal("restored snapshot comparison failed", err)
	}
	if _, err = InspectRestoredBackup(ctx, dsns[sourceName], verified); err == nil {
		t.Fatal("live source accepted as isolated restored target")
	}
	t.Run("NativeCertificateHistoryAndReceipt", func(t *testing.T) {
		native.checkRestored(t, ctx, target)
		topologyOriginals.checkRestored(t, ctx, target)
	})
	t.Run("MigrationGapAtSameCountMaximum", func(t *testing.T) {
		var appliedAt time.Time
		if err := target.QueryRow(ctx, "DELETE FROM schema_migrations WHERE version=1 RETURNING applied_at").Scan(&appliedAt); err != nil {
			t.Fatal(err)
		}
		if _, err := target.Exec(ctx, "INSERT INTO schema_migrations(version,applied_at) VALUES(0,$1)", appliedAt); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil || !strings.Contains(err.Error(), "migration set") {
			t.Fatal("missing migration passed trusted restore admission", err)
		}
		if _, err := target.Exec(ctx, "UPDATE schema_migrations SET version=1 WHERE version=0"); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err != nil {
			t.Fatal("restored exact migration ledger no longer matches signed backup", err)
		}
	})
	t.Run("AdmissionStateTamper", func(t *testing.T) {
		if _, err := target.Exec(ctx, "UPDATE telemetry_admission_buckets SET sample_tokens=0 WHERE workspace_id=$1", workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil {
			t.Fatal("changed admission credits passed signed restore inspection")
		}
		if _, err := target.Exec(ctx, "UPDATE telemetry_admission_buckets SET sample_tokens=1000000 WHERE workspace_id=$1", workspace); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("SeriesRegistryTamper", func(t *testing.T) {
		if _, err := target.Exec(ctx, "UPDATE telemetry_series_registry SET series_hash=$1 WHERE workspace_id=$2", strings.Repeat("c", 64), workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil {
			t.Fatal("changed series identity passed signed restore inspection")
		}
		if _, err := target.Exec(ctx, "UPDATE telemetry_series_registry SET series_hash=$1 WHERE workspace_id=$2", strings.Repeat("b", 64), workspace); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("RetainedLogSourceTamper", func(t *testing.T) {
		if _, err := target.Exec(ctx, "UPDATE log_records SET data=jsonb_set(data,'{name}',to_jsonb('Altered source'::text)) WHERE workspace_id=$1 AND id=$2", workspace, logID); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil {
			t.Fatal("altered retained log metadata passed signed restore inspection")
		}
		if _, err := target.Exec(ctx, "UPDATE log_records SET data=jsonb_set(data,'{name}',to_jsonb('Original retained log source'::text)) WHERE workspace_id=$1 AND id=$2", workspace, logID); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectRestoredBackup(ctx, dsns[targetName], verified); err != nil {
			t.Fatal("restored log source no longer matches signed backup", err)
		}
	})
	if _, err = target.Exec(ctx, "UPDATE workspaces SET name='Altered target' WHERE id=$1", workspace); err != nil {
		t.Fatal(err)
	}
	if _, err = InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil {
		t.Fatal("altered restored target accepted")
	}
	if _, err = target.Exec(ctx, "UPDATE workspaces SET name='Original snapshot' WHERE id=$1", workspace); err != nil {
		t.Fatal(err)
	}
	t.Run("NativeCertificateFencesAndChangedAuthority", func(t *testing.T) {
		native.checkFencesAndAdvance(t, ctx, target, dsns[targetName], verified)
	})
}
