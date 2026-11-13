package main

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func storageArtifactCommand(ctx context.Context, name string, args []string) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	directory := flags.String("directory", "", "Existing signed plaintext or encrypted backup directory")
	outputDirectory := flags.String("output-directory", "", "New private encrypted or recovered plaintext directory")
	output := flags.String("output", "", "New private storage-key or signed storage-manifest file")
	keyPath := flags.String("key", "", "Independently held storage-manifest signing private key or verification public key")
	backupKeyPath := flags.String("backup-key", "", "Independently trusted original-backup public signing key")
	storageKeyPath := flags.String("storage-key", "", "Protected separately recoverable 256-bit storage key file")
	expected := flags.String("expected-sha256", "", "Current encrypted storage-manifest digest from independent custody")
	expectedBackup := flags.String("expected-backup-sha256", "", "Independently expected original signed backup-manifest digest")
	reason := flags.String("reason", "", "Required protection/custody reason")
	gpgBin := flags.String("gpg-bin", "", "Directory containing trusted GnuPG gpg and gpgconf tools")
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
	switch name {
	case "backup-keygen":
		if *output == "" {
			return fmt.Errorf("--output NEW is required")
		}
		id, err := recovery.GenerateStorageKey(*output)
		if err != nil {
			return err
		}
		fmt.Printf("Private backup storage key written; preserve independent recovery custody. Key ID: %s\n", id)
		return nil
	case "backup-key-info":
		if *storageKeyPath == "" {
			return fmt.Errorf("--storage-key is required")
		}
		key, err := recovery.ReadStorageKey(*storageKeyPath)
		if err != nil {
			return err
		}
		fmt.Printf("Backup storage key ID: %s\n", key.ID())
		return nil
	}
	if *directory == "" || *backupKeyPath == "" || *storageKeyPath == "" {
		return fmt.Errorf("--directory, --backup-key and --storage-key are required")
	}
	if name == "backup-protect" && (*expectedBackup == "" || *outputDirectory == "" || *reason == "") {
		return fmt.Errorf("--expected-backup-sha256, --output-directory NEW and --reason are required")
	}
	if name == "backup-storage-seal" && (*keyPath == "" || *expectedBackup == "" || *output == "") {
		return fmt.Errorf("--key PRIVATE, --expected-backup-sha256 and --output NEW are required")
	}
	if (name == "backup-storage-verify" || name == "backup-decrypt") && (*keyPath == "" || *expected == "") {
		return fmt.Errorf("--key PUBLIC and --expected-sha256 are required")
	}
	if name == "backup-decrypt" && *outputDirectory == "" {
		return fmt.Errorf("--output-directory NEW is required")
	}
	var storage recovery.VerifiedStorage
	var source recovery.StorageSource
	if name == "backup-storage-verify" || name == "backup-decrypt" {
		raw, err := evidence.Read(filepath.Join(*directory, "storage-manifest.json"))
		if err != nil {
			return err
		}
		public, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		storage, err = recovery.VerifyStorage(raw, public, *expected, time.Now())
		if err != nil {
			return err
		}
		source = storage.Payload
		// The independently trusted storage signature carries the exact original
		// backup digest; a separate trusted backup key must still authenticate it.
		if *expectedBackup != "" && *expectedBackup != source.BackupManifestSHA256 {
			return fmt.Errorf("independently expected original backup digest differs from the signed storage binding")
		}
		*expectedBackup = source.BackupManifestSHA256
	}
	if name == "backup-storage-seal" {
		raw, err := evidence.Read(filepath.Join(*directory, "storage-source.json"))
		if err != nil {
			return err
		}
		if err = evidence.Strict(raw, &source); err != nil {
			return err
		}
		if err = source.Validate(); err != nil {
			return err
		}
	}
	backupRaw, err := evidence.Read(filepath.Join(*directory, "backup-manifest.json"))
	if err != nil {
		return err
	}
	backupPublic, err := evidence.PublicKey(*backupKeyPath)
	if err != nil {
		return err
	}
	backup, err := recovery.VerifyBackup(backupRaw, backupPublic, *expectedBackup, time.Now())
	if err != nil {
		return err
	}
	key, err := recovery.ReadStorageKey(*storageKeyPath)
	if err != nil {
		return err
	}
	switch name {
	case "backup-protect":
		protected, err := recovery.ProtectBackup(ctx, filepath.Join(*directory, "database.dump"), backup, key, recovery.StorageOptions{Directory: *outputDirectory, GPGBin: *gpgBin, PGBin: *pgBin, Reason: *reason})
		if err != nil {
			return err
		}
		fmt.Printf("Encrypted backup %s created and decrypt-to-hash verified. Independently seal storage-source.json.\n", protected.ID)
	case "backup-storage-seal":
		if err = recovery.CheckStorageSource(ctx, *directory, *gpgBin, source, backup, key); err != nil {
			return err
		}
		private, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealStorage(source, private, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed encrypted storage manifest written. Preserve this SHA256 independently: %s\n", evidence.Hash(sealed))
	case "backup-storage-verify":
		if err = recovery.CheckProtectedBackup(ctx, *directory, *gpgBin, storage, backup, key); err != nil {
			return err
		}
		fmt.Println("Verified signed encrypted archive, independent storage key and exact recovered logical-backup bytes. Target restore and operational release remain unverified.")
	case "backup-decrypt":
		if err = recovery.DecryptBackup(ctx, *directory, storage, backup, key, recovery.StorageOptions{Directory: *outputDirectory, GPGBin: *gpgBin, PGBin: *pgBin}); err != nil {
			return err
		}
		fmt.Println("Verified logical backup recovered into a new private plaintext bundle. Isolated restore, current evidence reconciliation and independent release remain required.")
	}
	return nil
}
