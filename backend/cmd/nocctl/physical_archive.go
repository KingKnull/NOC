package main

import (
	"context"
	"crypto/ed25519"
	"flag"
	"fmt"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func physicalArchiveCommand(ctx context.Context, name string, args []string) error {
	if name != "physical-archive-publish" && name != "physical-archive-seal" && name != "physical-archive-verify" && name != "physical-archive-extract" {
		return fmt.Errorf("unknown physical archive command")
	}
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	directory := f.String("directory", "", "New encrypted publication directory, or existing encrypted bundle")
	baseManifest := f.String("base-manifest", "", "Independently signed physical-base manifest")
	baseKey := f.String("base-key", "", "Protected independent base public key")
	baseExpected := f.String("expected-base-sha256", "", "Independently protected exact base manifest digest")
	storageKey := f.String("storage-key", "", "Protected independently provisioned symmetric storage key")
	pgBin := f.String("pg-bin", "", "Explicit trusted matching PostgreSQL17 tool directory")
	gpgBin := f.String("gpg-bin", "", "Trusted GnuPG tool directory; default system tools")
	var baseDirectory, walDirectory, endLSN, reason, staging, keyPath, output, manifest, expected string
	if name == "physical-archive-publish" {
		f.StringVar(&baseDirectory, "base-directory", "", "Retained vendor-verified physical base directory")
		f.StringVar(&walDirectory, "wal-directory", "", "Private exact complete retained-WAL selection")
		f.StringVar(&endLSN, "end-lsn", "", "Explicit exclusive end of the complete WAL interval")
		f.StringVar(&reason, "reason", "", "Required physical archive publication reason")
	} else {
		f.StringVar(&staging, "staging-directory", "", "New private plaintext verification/extraction directory; preserved after checks")
		f.StringVar(&keyPath, "key", "", "Protected archive private signing key for seal; independent public key for verify/extract")
		if name == "physical-archive-seal" {
			f.StringVar(&output, "output", "", "New independently signed physical archive manifest")
		} else {
			f.StringVar(&manifest, "manifest", "", "Independently signed physical archive manifest")
			f.StringVar(&expected, "expected-sha256", "", "Independently protected exact archive manifest digest")
		}
	}
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *directory == "" || *baseManifest == "" || *baseKey == "" || *baseExpected == "" || *storageKey == "" || *pgBin == "" {
		return fmt.Errorf("--directory, --base-manifest, --base-key, --expected-base-sha256, --storage-key and --pg-bin are required")
	}
	if name == "physical-archive-publish" {
		if baseDirectory == "" || walDirectory == "" || endLSN == "" || strings.TrimSpace(reason) == "" {
			return fmt.Errorf("--base-directory, --wal-directory, --end-lsn and --reason are required")
		}
		if err := physicalOutput(*directory); err != nil {
			return err
		}
	} else {
		if staging == "" || keyPath == "" {
			return fmt.Errorf("--staging-directory and --key are required")
		}
		if err := physicalOutput(staging); err != nil {
			return err
		}
		if name == "physical-archive-seal" {
			if err := physicalOutput(output); err != nil {
				return err
			}
		} else if manifest == "" || expected == "" {
			return fmt.Errorf("--manifest and --expected-sha256 are required")
		}
	}
	baseRaw, err := physicalPrivateRead(*baseManifest, evidence.MaxBytes)
	if err != nil {
		return err
	}
	basePublic, err := physicalKey(*baseKey, false)
	if err != nil {
		return fmt.Errorf("invalid protected base trust key")
	}
	base, err := recovery.VerifyPhysicalBase(baseRaw, basePublic.(ed25519.PublicKey), *baseExpected, time.Now())
	if err != nil {
		return err
	}
	var source recovery.PhysicalArchiveSource
	var verified recovery.VerifiedPhysicalArchive
	if name == "physical-archive-seal" {
		raw, err := physicalPrivateRead(*directory+"/archive-source.json", evidence.MaxBytes)
		if err != nil {
			return err
		}
		if err := evidence.Strict(raw, &source); err != nil {
			return fmt.Errorf("invalid physical archive source")
		}
	} else if name != "physical-archive-publish" {
		raw, err := physicalPrivateRead(manifest, evidence.MaxBytes)
		if err != nil {
			return err
		}
		public, err := physicalKey(keyPath, false)
		if err != nil {
			return fmt.Errorf("invalid protected physical archive trust key")
		}
		verified, err = recovery.VerifyPhysicalArchive(raw, public.(ed25519.PublicKey), expected, time.Now())
		if err != nil {
			return err
		}
	}
	// Both independent authorities authenticate before symmetric key bytes are read.
	keyRaw, err := physicalPrivateRead(*storageKey, 65)
	if err != nil {
		return err
	}
	key, err := recovery.ParseStorageKey(keyRaw)
	if err != nil {
		return fmt.Errorf("invalid protected physical storage key")
	}
	options := recovery.PhysicalArchiveOptions{Directory: staging, PGBin: *pgBin, GPGBin: *gpgBin, EndLSN: endLSN, Reason: reason}
	switch name {
	case "physical-archive-publish":
		options.Directory = *directory
		source, err = recovery.ProtectPhysicalArchive(ctx, baseDirectory, walDirectory, base, key, options)
		if err != nil {
			return err
		}
		fmt.Printf("Encrypted physical archive published with verified base/WAL/census and decryption round trip. Independent archive signing required; no operational release. Ciphertext SHA256: %s\n", source.CiphertextSHA256)
	case "physical-archive-seal":
		if err := recovery.CheckPhysicalArchiveSource(ctx, *directory, source, base, key, options); err != nil {
			return err
		}
		private, err := physicalKey(keyPath, true)
		if err != nil {
			return fmt.Errorf("invalid protected physical archive signing key")
		}
		raw, err := recovery.SealPhysicalArchive(source, private.(ed25519.PrivateKey), time.Now())
		if err != nil {
			return err
		}
		if err := evidence.Write(output, raw); err != nil {
			return err
		}
		fmt.Printf("Signed physical archive manifest written; preserve SHA256 independently: %s. Checked plaintext remains in private staging; no operational release.\n", evidence.Hash(raw))
	case "physical-archive-verify":
		if err := recovery.CheckPhysicalArchive(ctx, *directory, verified, base, key, options); err != nil {
			return err
		}
		fmt.Println("Verified physical archive/base signatures, encryption integrity, exact files and PostgreSQL backup/WAL records. Checked plaintext remains in private staging; requested recovery targets and operational release remain unqualified.")
	case "physical-archive-extract":
		if err := recovery.ExtractPhysicalArchive(ctx, *directory, verified, base, key, options); err != nil {
			return err
		}
		fmt.Println("Physical base/WAL extracted into new private staging after complete signature, encryption, census and PostgreSQL integrity checks. Completion receipt written; no server execution, promotion or operational release.")
	}
	return nil
}
