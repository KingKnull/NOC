package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/platform"
	"noc.local/platform/internal/recovery"
)

func recoveryArtifactCommand(ctx context.Context, name string, args []string) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	directory := flags.String("directory", "", "Backup bundle or complete checkpoint directory")
	keyPath := flags.String("key", "", "Independently held Ed25519 private key for sealing, public key for verification/capture")
	output := flags.String("output", "", "New private artifact file (never overwritten)")
	sourcePath := flags.String("source", "", "Installation source file for sealing")
	manifest := flags.String("manifest", "", "Signed installation manifest")
	expected := flags.String("expected-sha256", "", "Current expected signed artifact digest from independent custody")
	indexPath := flags.String("index", "", "Independently protected complete workspace/checkpoint digest index")
	reason := flags.String("reason", "", "Required installation capture reason")
	pgBin := flags.String("pg-bin", "", "Directory containing trusted PostgreSQL 17 tools")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	publish := func(v any) error {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return evidence.Write(*output, raw)
	}
	switch name {
	case "backup-capture":
		dsn := os.Getenv("NOC_BACKUP_URL")
		if *directory == "" || dsn == "" {
			return fmt.Errorf("--directory NEW and NOC_BACKUP_URL are required")
		}
		source, err := recovery.CaptureBackup(ctx, dsn, recovery.BackupOptions{Directory: *directory, PGBin: *pgBin})
		if err != nil {
			return err
		}
		fmt.Printf("Snapshot backup %s captured for %d workspaces; independently sign backup-source.json before recovery use.\n", source.ID, len(source.Workspaces))
	case "backup-seal":
		if *directory == "" || *keyPath == "" || *output == "" {
			return fmt.Errorf("--directory, --key and --output are required")
		}
		raw, err := evidence.Read(filepath.Join(*directory, "backup-source.json"))
		if err != nil {
			return err
		}
		var source recovery.BackupSource
		if err = evidence.Strict(raw, &source); err != nil {
			return err
		}
		if err = source.Validate(); err != nil {
			return err
		}
		if err = recovery.CheckArchive(ctx, filepath.Join(*directory, "database.dump"), *pgBin, source.ArchiveSHA256, source.ArchiveSize); err != nil {
			return err
		}
		key, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealBackup(source, key, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed backup manifest written. Preserve this SHA256 independently: %s\n", evidence.Hash(sealed))
	case "backup-verify", "restore-check":
		if *directory == "" || *keyPath == "" || *expected == "" {
			return fmt.Errorf("--directory, --key and --expected-sha256 are required")
		}
		if name == "restore-check" && (*output == "" || os.Getenv("NOC_RECOVERY_URL") == "") {
			return fmt.Errorf("--output NEW and NOC_RECOVERY_URL are required for isolated read-only restore inspection")
		}
		raw, err := evidence.Read(filepath.Join(*directory, "backup-manifest.json"))
		if err != nil {
			return err
		}
		key, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		v, err := recovery.VerifyBackup(raw, key, *expected, time.Now())
		if err != nil {
			return err
		}
		if err = recovery.CheckArchive(ctx, filepath.Join(*directory, "database.dump"), *pgBin, v.Payload.ArchiveSHA256, v.Payload.ArchiveSize); err != nil {
			return err
		}
		if name == "backup-verify" {
			fmt.Printf("Verified backup manifest %s and archive bytes. Target data has not been checked.\n", v.Payload.ID)
			return nil
		}
		check, err := recovery.InspectRestoredBackup(ctx, os.Getenv("NOC_RECOVERY_URL"), v)
		if err != nil {
			return err
		}
		if err = publish(check); err != nil {
			return err
		}
		fmt.Printf("Isolated restored snapshot matches %d complete table fingerprints. Read-only inspection; operational release remains unsupported.\n", check.Tables)
	case "installation-capture":
		dsn := os.Getenv("NOC_BACKUP_URL")
		if *directory == "" || *indexPath == "" || *keyPath == "" || *output == "" || *reason == "" || dsn == "" {
			return fmt.Errorf("--directory, --index, --key, --reason, --output and NOC_BACKUP_URL are required")
		}
		raw, err := evidence.Read(*indexPath)
		if err != nil {
			return err
		}
		var index recovery.CheckpointIndex
		if err = evidence.Strict(raw, &index); err != nil {
			return err
		}
		key, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		source, err := platform.CaptureInstallation(ctx, dsn, *directory, index, key, *reason)
		if err != nil {
			return err
		}
		if err = publish(source); err != nil {
			return err
		}
		fmt.Printf("Current installation census captured with %d independently verified workspace checkpoints. Separate sealing required.\n", len(source.Workspaces))
	case "installation-seal":
		if *sourcePath == "" || *keyPath == "" || *output == "" {
			return fmt.Errorf("--source, --key and --output are required")
		}
		raw, err := evidence.Read(*sourcePath)
		if err != nil {
			return err
		}
		var source recovery.InstallationSource
		if err = evidence.Strict(raw, &source); err != nil {
			return err
		}
		key, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealInstallation(source, key, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed installation manifest written. Preserve this SHA256 independently: %s\n", evidence.Hash(sealed))
	case "installation-verify":
		if *manifest == "" || *keyPath == "" || *expected == "" {
			return fmt.Errorf("--manifest, --key and --expected-sha256 are required")
		}
		raw, err := evidence.Read(*manifest)
		if err != nil {
			return err
		}
		key, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		v, err := recovery.VerifyInstallation(raw, key, *expected, time.Now())
		if err != nil {
			return err
		}
		fmt.Printf("Verified signed installation manifest %s with %d workspace bindings. Operational release remains unsupported.\n", v.Payload.ID, len(v.Payload.Workspaces))
	}
	return nil
}
