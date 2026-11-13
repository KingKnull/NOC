package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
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
	cfg, err := pgx.ParseConfig(dsns[targetName])
	if err != nil {
		t.Fatal(err)
	}
	quote := func(v string) string {
		return "'" + strings.ReplaceAll(strings.ReplaceAll(v, "\\", "\\\\"), "'", "\\'") + "'"
	}
	service := "[noc_test_restore]\nhost=" + quote(cfg.Host) + "\nport=" + fmt.Sprint(cfg.Port) + "\nuser=" + quote(cfg.User) + "\npassword=" + quote(cfg.Password) + "\ndbname=" + quote(targetName) + "\n"
	q := u.Query()
	for _, k := range []string{"sslmode", "sslrootcert", "sslcert", "sslkey"} {
		if v := q.Get(k); v != "" {
			service += k + "=" + quote(v) + "\n"
		}
	}
	servicePath := filepath.Join(t.TempDir(), "pg_service.conf")
	if err = os.WriteFile(servicePath, []byte(service), 0600); err != nil {
		t.Fatal(err)
	}
	restore := exec.CommandContext(ctx, pgTool(bin, "pg_restore"), "--dbname=service=noc_test_restore", "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", restoreArchive)
	restore.Env = append(os.Environ(), "PGSERVICEFILE="+servicePath)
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
	if _, err = target.Exec(ctx, "UPDATE workspaces SET name='Altered target' WHERE id=$1", workspace); err != nil {
		t.Fatal(err)
	}
	if _, err = InspectRestoredBackup(ctx, dsns[targetName], verified); err == nil {
		t.Fatal("altered restored target accepted")
	}
}
