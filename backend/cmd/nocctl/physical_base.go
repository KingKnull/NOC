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

func physicalBaseCommand(ctx context.Context, name string, args []string) error {
	if name != "physical-base-capture" && name != "physical-base-seal" && name != "physical-base-verify" {
		return fmt.Errorf("unknown physical base command")
	}
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	directory := f.String("directory", "", "New base directory for capture; retained base directory for seal/verify")
	bin := f.String("pg-bin", "", "Explicit trusted matching PostgreSQL17 tool directory")
	var connection, reason, keyPath, output, manifest, expected string
	if name == "physical-base-capture" {
		f.StringVar(&connection, "connection-file", "", "Private explicit local primary PostgreSQL URL file")
		f.StringVar(&reason, "reason", "", "Required physical capture reason")
	} else {
		f.StringVar(&keyPath, "key", "", "Protected Ed25519 private key for sealing, public trust key for verification")
		if name == "physical-base-seal" {
			f.StringVar(&output, "output", "", "New physical-base manifest in a private directory")
		}
		if name == "physical-base-verify" {
			f.StringVar(&manifest, "manifest", "", "Independently signed physical-base manifest")
			f.StringVar(&expected, "expected-sha256", "", "Independently protected exact manifest digest")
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
	if *directory == "" || *bin == "" {
		return fmt.Errorf("--directory and --pg-bin are required")
	}
	if name == "physical-base-capture" {
		if connection == "" || strings.TrimSpace(reason) == "" {
			return fmt.Errorf("--connection-file and --reason are required")
		}
		if err := physicalOutput(*directory); err != nil {
			return err
		}
		raw, err := physicalPrivateRead(connection, 16384)
		if err != nil {
			return err
		}
		s, err := recovery.CapturePhysicalBase(ctx, strings.TrimSpace(string(raw)), recovery.PhysicalBaseOptions{Directory: *directory, PGBin: *bin, Reason: reason})
		if err != nil {
			return err
		}
		fmt.Printf("Vendor-verified physical base captured: %d filesystem entries. Completion source written beside the base directory; independent signing required. No SQL snapshot or operational release is claimed.\n", len(s.Inventory.Entries))
		return nil
	}
	if keyPath == "" {
		return fmt.Errorf("--key is required")
	}
	if name == "physical-base-seal" {
		if err := physicalOutput(output); err != nil {
			return err
		}
		raw, err := physicalPrivateRead(*directory+".source.json", evidence.MaxBytes)
		if err != nil {
			return err
		}
		var s recovery.PhysicalBaseSource
		if err = evidence.Strict(raw, &s); err != nil {
			return fmt.Errorf("invalid physical base source")
		}
		if err = recovery.CheckPhysicalBaseSource(ctx, *directory, *bin, s); err != nil {
			return err
		}
		value, err := physicalKey(keyPath, true)
		if err != nil {
			return fmt.Errorf("invalid protected physical base signing key")
		}
		sealed, err := recovery.SealPhysicalBase(s, value.(ed25519.PrivateKey), time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed physical-base manifest written. Preserve SHA256 independently: %s. Selected-point content/WAL/operational release remains unqualified.\n", evidence.Hash(sealed))
		return nil
	}
	if manifest == "" || expected == "" {
		return fmt.Errorf("--manifest and --expected-sha256 are required")
	}
	raw, err := physicalPrivateRead(manifest, evidence.MaxBytes)
	if err != nil {
		return err
	}
	value, err := physicalKey(keyPath, false)
	if err != nil {
		return fmt.Errorf("invalid protected physical base trust key")
	}
	v, err := recovery.VerifyPhysicalBase(raw, value.(ed25519.PublicKey), expected, time.Now())
	if err != nil {
		return err
	}
	if err = recovery.CheckPhysicalBase(ctx, *directory, *bin, v); err != nil {
		return err
	}
	fmt.Printf("Verified physical-base manifest, complete filesystem census and PostgreSQL backup integrity. Extra target WAL and selected-point contents have not been checked. Operational release remains unsupported.\n")
	return nil
}
