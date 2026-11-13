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

func preservationCommand(ctx context.Context, name string, args []string) error {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	directory := f.String("directory", "", "New backup bundle for capture; existing verified archive bundle for sealing/inspection")
	checkpointDirectory := f.String("checkpoint-directory", "", "Complete independently indexed current workspace checkpoint directory")
	checkpointKey := f.String("checkpoint-key", "", "Independent current checkpoint public signing key")
	manifest := f.String("manifest", "", "Signed preservation/inspection manifest for verification")
	source := f.String("source", "", "Unsigned full current-content restore inspection source for sealing")
	keyPath := f.String("key", "", "Independent private signer key for seal; trusted public key for verify")
	expected := f.String("expected-sha256", "", "Current preservation/inspection digest from independent custody")
	output := f.String("output", "", "New private artifact; existing files are refused")
	reason := f.String("reason", "", "Required current-content preservation reason")
	pgBin := f.String("pg-bin", "", "Directory containing trusted PostgreSQL 17 tools")
	var b, i, p reviewTrust
	b.flags(f, "backup")
	i.flags(f, "installation")
	p.flags(f, "preservation")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *checkpointDirectory == "" || *checkpointKey == "" {
		return fmt.Errorf("--checkpoint-directory and --checkpoint-key are required")
	}
	if name == "preservation-capture" && (*directory == "" || *reason == "" || os.Getenv("NOC_BACKUP_URL") == "") {
		return fmt.Errorf("--directory NEW, --reason and NOC_BACKUP_URL are required")
	}
	if name == "preservation-seal" && (*directory == "" || *keyPath == "" || *output == "") {
		return fmt.Errorf("--directory, --key PRIVATE and --output NEW are required")
	}
	if (name == "preservation-verify" || name == "preservation-restore-verify") && (*manifest == "" || *keyPath == "" || *expected == "") {
		return fmt.Errorf("--manifest, --key PUBLIC and --expected-sha256 are required")
	}
	if name == "preservation-verify" && *directory == "" {
		return fmt.Errorf("--directory is required for actual archive verification")
	}
	if name == "preservation-restore-check" && (*directory == "" || *output == "" || os.Getenv("NOC_RECOVERY_URL") == "") {
		return fmt.Errorf("--directory, --output NEW and NOC_RECOVERY_URL are required")
	}
	if name == "preservation-restore-seal" && (*source == "" || *keyPath == "" || *output == "") {
		return fmt.Errorf("--source, --key PRIVATE and --output NEW are required")
	}
	iRaw, iKey, err := i.read()
	if err != nil {
		return err
	}
	installation, err := recovery.VerifyInstallation(iRaw, iKey, i.expected, time.Now())
	if err != nil {
		return err
	}
	checkpointPublic, err := evidence.PublicKey(*checkpointKey)
	if err != nil {
		return err
	}
	if name == "preservation-capture" {
		captured, err := platform.CapturePreservation(ctx, os.Getenv("NOC_BACKUP_URL"), recovery.BackupOptions{Directory: *directory, PGBin: *pgBin}, installation, *checkpointDirectory, checkpointPublic, *reason)
		if err != nil {
			return err
		}
		fmt.Printf("Complete current-content backup %s captured for %d independently indexed workspaces. Separately seal backup-source.json and preservation-source.json. No operational release authorized.\n", captured.Backup.ID, len(captured.Current.Workspaces))
		return nil
	}
	bRaw, bKey, err := b.read()
	if err != nil {
		return err
	}
	backup, err := recovery.VerifyBackup(bRaw, bKey, b.expected, time.Now())
	if err != nil {
		return err
	}
	if name == "preservation-seal" {
		raw, err := evidence.Read(filepath.Join(*directory, "preservation-source.json"))
		if err != nil {
			return err
		}
		var captured recovery.PreservationCapture
		if err = evidence.Strict(raw, &captured); err != nil {
			return err
		}
		if err = platform.ValidatePreservationOrigins(captured, backup, installation, *checkpointDirectory, checkpointPublic); err != nil {
			return err
		}
		if err = recovery.CheckArchive(ctx, filepath.Join(*directory, "database.dump"), *pgBin, backup.Payload.ArchiveSHA256, backup.Payload.ArchiveSize); err != nil {
			return err
		}
		private, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealPreservation(captured, backup, installation, private, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed current-content archive/checkpoint binding written. Preserve SHA256 independently: %s\n", evidence.Hash(sealed))
		return nil
	}
	var preservation recovery.VerifiedPreservation
	if name == "preservation-verify" {
		raw, err := evidence.Read(*manifest)
		if err != nil {
			return err
		}
		public, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		preservation, err = recovery.VerifyPreservation(raw, public, *expected, backup, installation, time.Now())
		if err != nil {
			return err
		}
	} else {
		raw, public, err := p.read()
		if err != nil {
			return err
		}
		preservation, err = recovery.VerifyPreservation(raw, public, p.expected, backup, installation, time.Now())
		if err != nil {
			return err
		}
	}
	if err = platform.ValidatePreservationOrigins(preservation.Payload.PreservationCapture, backup, installation, *checkpointDirectory, checkpointPublic); err != nil {
		return err
	}
	if name == "preservation-verify" || name == "preservation-restore-check" {
		if err = recovery.CheckArchive(ctx, filepath.Join(*directory, "database.dump"), *pgBin, backup.Payload.ArchiveSHA256, backup.Payload.ArchiveSize); err != nil {
			return err
		}
	}
	switch name {
	case "preservation-verify":
		fmt.Printf("Verified complete current-content archive bytes, independent origin signatures and %d checkpoint bindings. Actual restore, external custody and operational release remain separate.\n", len(preservation.Payload.Current.Workspaces))
	case "preservation-restore-check":
		check, err := recovery.InspectPreservedRestore(ctx, os.Getenv("NOC_RECOVERY_URL"), preservation, backup, installation)
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(check, "", "  ")
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, raw); err != nil {
			return err
		}
		fmt.Printf("Complete restored current-content snapshot matches %d supported tables before quarantine. Independently seal the inspection; quarantine/access/evidence/review/release gates remain required.\n", check.Inspection.Tables)
	case "preservation-restore-seal":
		raw, err := evidence.Read(*source)
		if err != nil {
			return err
		}
		var check recovery.PreservationInspection
		if err = evidence.Strict(raw, &check); err != nil {
			return err
		}
		private, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealPreservationInspection(check, preservation, backup, installation, private, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed complete current-content restore inspection written. Preserve SHA256 independently: %s. No runtime release authorized.\n", evidence.Hash(sealed))
	case "preservation-restore-verify":
		raw, err := evidence.Read(*manifest)
		if err != nil {
			return err
		}
		public, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		checked, err := recovery.VerifyPreservationInspection(raw, public, *expected, preservation, backup, installation, time.Now())
		if err != nil {
			return err
		}
		fmt.Printf("Verified signed current-content restore inspection %s and all independent origins. Fresh post-quarantine state, custody and release remain unverified.\n", checked.Payload.Inspection.ID)
	default:
		return fmt.Errorf("unsupported preservation command")
	}
	return nil
}
