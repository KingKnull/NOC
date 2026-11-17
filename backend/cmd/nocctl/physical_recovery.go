package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func isPhysicalRecoveryCommand(name string) bool {
	switch name {
	case "physical-review", "physical-review-seal", "physical-review-verify", "physical-review-check":
		return true
	case "physical-admission-check", "physical-quarantine", "physical-reconcile":
		return true
	case "physical-base-capture", "physical-base-seal", "physical-base-verify":
		return true
	case "physical-archive-publish", "physical-archive-seal", "physical-archive-verify", "physical-archive-extract":
		return true
	case "physical-reference-capture", "physical-reference-seal", "physical-reference-verify", "physical-target-check", "physical-target-seal", "physical-target-verify":
		return true
	}
	return false
}

// These commands use explicit private files and never load deployment-wide
// secrets or accept a credential on the command line.
func physicalPrivateRead(path string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, fmt.Errorf("canonical absolute private input path required")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, fmt.Errorf("private input aliases or unavailable paths are refused")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("private input unavailable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("private input identity unavailable")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 1 || info.Size() > limit {
		return nil, fmt.Errorf("bounded regular same-owner private input required")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	final, statErr := f.Stat()
	if err != nil || statErr != nil || int64(len(raw)) != info.Size() || final.Size() != info.Size() || !final.ModTime().Equal(info.ModTime()) {
		return nil, fmt.Errorf("private input changed or exceeds bounds")
	}
	return raw, nil
}

func physicalOutput(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("canonical absolute new output path required")
	}
	dir := filepath.Dir(path)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return fmt.Errorf("canonical private output directory required")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("private output directory unavailable")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("same-owner private output directory required")
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("new output required; existing or unavailable destination refused")
	}
	return nil
}

func physicalKey(path string, private bool) (any, error) {
	raw, err := physicalPrivateRead(path, 16384)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(raw)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 || len(block.Headers) != 0 {
		return nil, fmt.Errorf("one protected Ed25519 PEM key required")
	}
	if private {
		if block.Type != "PRIVATE KEY" {
			return nil, fmt.Errorf("PKCS8 Ed25519 private key required")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, ok := parsed.(ed25519.PrivateKey)
		if err != nil || !ok {
			return nil, fmt.Errorf("PKCS8 Ed25519 private key required")
		}
		return key, nil
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("PKIX Ed25519 public key required")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := parsed.(ed25519.PublicKey)
	if err != nil || !ok {
		return nil, fmt.Errorf("PKIX Ed25519 public key required")
	}
	return key, nil
}

type physicalCaptureRequest struct {
	SchemaVersion   int                     `json:"schema_version"`
	Kind            string                  `json:"kind"`
	Origin          recovery.PhysicalOrigin `json:"origin"`
	Target          recovery.PhysicalTarget `json:"target"`
	BundleSHA256    string                  `json:"bundle_sha256"`
	InventorySHA256 string                  `json:"inventory_sha256"`
}

func physicalRecoveryCommand(ctx context.Context, name string, args []string) error {
	if name == "physical-review" || strings.HasPrefix(name, "physical-review-") {
		return physicalReviewCommand(ctx, name, args)
	}
	if name == "physical-quarantine" {
		return physicalQuarantineCommand(ctx, args)
	}
	if name == "physical-reconcile" {
		return physicalAuthorityCommand(ctx, name, args)
	}
	if name == "physical-admission-check" {
		return physicalAdmissionCommand(ctx, args)
	}
	if strings.HasPrefix(name, "physical-archive-") {
		return physicalArchiveCommand(ctx, name, args)
	}
	if strings.HasPrefix(name, "physical-base-") {
		return physicalBaseCommand(ctx, name, args)
	}
	if !isPhysicalRecoveryCommand(name) {
		return fmt.Errorf("unknown physical recovery command")
	}
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	var source, manifest, keyPath, expected, request, connection, output string
	var refManifest, refKey, refExpected string
	var files recovery.PhysicalFiles
	f.StringVar(&files.Bundle, "bundle", "", "Retained private encrypted physical bundle")
	f.StringVar(&files.Inventory, "inventory", "", "Retained private bundle inventory")
	f.StringVar(&files.RecoveryLog, "recovery-log", "", "Private actual or retained target stderr log")
	sealing := strings.HasSuffix(name, "-seal")
	verifying := strings.HasSuffix(name, "-verify")
	target := strings.HasPrefix(name, "physical-target-")
	if sealing {
		f.StringVar(&source, "source", "", "Captured unsigned physical source file")
	}
	if sealing || verifying {
		f.StringVar(&keyPath, "key", "", "Private Ed25519 PEM input: signing key for seal, public trust key for verify")
	}
	if verifying {
		f.StringVar(&manifest, "manifest", "", "Signed physical manifest")
		f.StringVar(&expected, "expected-sha256", "", "Independently protected digest of the exact signed manifest")
	}
	if sealing || !verifying {
		f.StringVar(&output, "output", "", "New artifact in a private directory; never overwritten")
	}
	if name == "physical-reference-capture" {
		f.StringVar(&request, "request", "", "Protected schema1 physical reference request with independent artifact hashes")
	}
	if name == "physical-reference-capture" || name == "physical-target-check" {
		f.StringVar(&connection, "connection-file", "", "Private target PostgreSQL URL file; explicit IPv4 loopback only")
	}
	if target {
		f.StringVar(&refManifest, "reference-manifest", "", "Independently signed physical reference")
		f.StringVar(&refKey, "reference-key", "", "Protected reference Ed25519 public trust key")
		f.StringVar(&refExpected, "expected-reference-sha256", "", "Independently protected exact reference manifest digest")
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
	if files.Bundle == "" || files.Inventory == "" || files.RecoveryLog == "" {
		return fmt.Errorf("--bundle, --inventory and --recovery-log are required")
	}
	if !verifying {
		if err := physicalOutput(output); err != nil {
			return err
		}
	}
	if sealing && (source == "" || keyPath == "") {
		return fmt.Errorf("--source and --key PRIVATE are required")
	}
	if verifying && (manifest == "" || keyPath == "" || expected == "") {
		return fmt.Errorf("--manifest, --key PUBLIC and --expected-sha256 are required")
	}
	readPublic := func(path string) (ed25519.PublicKey, error) {
		value, err := physicalKey(path, false)
		if err != nil {
			return nil, err
		}
		return value.(ed25519.PublicKey), nil
	}
	// Authenticate reference authority before reading any target credential.
	var reference recovery.VerifiedPhysicalReference
	if target {
		if refManifest == "" || refKey == "" || refExpected == "" {
			return fmt.Errorf("--reference-manifest, --reference-key and --expected-reference-sha256 are required")
		}
		raw, err := physicalPrivateRead(refManifest, evidence.MaxBytes)
		if err != nil {
			return err
		}
		pub, err := readPublic(refKey)
		if err != nil {
			return err
		}
		reference, err = recovery.VerifyPhysicalReference(raw, pub, refExpected, time.Now())
		if err != nil {
			return err
		}
	}
	publish := func(value any) error {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return evidence.Write(output, raw)
	}
	if name == "physical-reference-capture" || name == "physical-target-check" {
		var r physicalCaptureRequest
		if !target {
			raw, err := physicalPrivateRead(request, evidence.MaxBytes)
			if err != nil {
				return err
			}
			if err = evidence.Strict(raw, &r); err != nil {
				return fmt.Errorf("invalid physical reference request")
			}
			if r.SchemaVersion != 1 || r.Kind != "noc.physical-reference-request" {
				return fmt.Errorf("schema1 physical reference request required")
			}
			if err = r.Origin.Validate(); err != nil {
				return err
			}
			if err = r.Target.Validate(); err != nil {
				return err
			}
		}
		raw, err := physicalPrivateRead(connection, 16384)
		if err != nil {
			return err
		}
		dsn := strings.TrimSpace(string(raw))
		if target {
			s, err := recovery.InspectPhysicalTarget(ctx, dsn, reference, files)
			if err != nil {
				return err
			}
			if err = publish(s); err != nil {
				return err
			}
			fmt.Printf("Separate physical target matches %d tables and the signed replay boundary. Unsigned inspection written; operational release remains unsupported.\n", len(s.Data.Tables))
		} else {
			s, err := recovery.CapturePhysicalReference(ctx, dsn, r.Origin, r.Target, r.BundleSHA256, r.InventorySHA256, files)
			if err != nil {
				return err
			}
			if err = publish(s); err != nil {
				return err
			}
			fmt.Printf("Paused physical reference captured with %d table fingerprints. Independently review and sign the source; operational release remains unsupported.\n", len(s.Data.Tables))
		}
		return nil
	}
	if sealing {
		raw, err := physicalPrivateRead(source, evidence.MaxBytes)
		if err != nil {
			return err
		}
		var snapshot recovery.PhysicalSnapshot
		var ref recovery.PhysicalReferenceSource
		var inspected recovery.PhysicalInspectionSource
		if target {
			if err = evidence.Strict(raw, &inspected); err != nil {
				return fmt.Errorf("invalid physical inspection source")
			}
			if err = inspected.Matches(reference); err != nil {
				return err
			}
			snapshot = inspected.PhysicalSnapshot
		} else {
			if err = evidence.Strict(raw, &ref); err != nil {
				return fmt.Errorf("invalid physical reference source")
			}
			if err = ref.Validate(); err != nil {
				return err
			}
			snapshot = ref.PhysicalSnapshot
		}
		if err = recovery.CheckPhysicalArtifacts(ctx, snapshot, files); err != nil {
			return err
		}
		value, err := physicalKey(keyPath, true)
		if err != nil {
			return fmt.Errorf("invalid physical signing key")
		}
		key := value.(ed25519.PrivateKey)
		var sealed []byte
		if target {
			sealed, err = recovery.SealPhysicalInspection(inspected, reference, key, time.Now())
		} else {
			sealed, err = recovery.SealPhysicalReference(ref, key, time.Now())
		}
		if err != nil {
			return err
		}
		if err = evidence.Write(output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed physical manifest written. Preserve SHA256 independently: %s. Operational release remains unsupported.\n", evidence.Hash(sealed))
		return nil
	}
	raw, err := physicalPrivateRead(manifest, evidence.MaxBytes)
	if err != nil {
		return err
	}
	pub, err := readPublic(keyPath)
	if err != nil {
		return fmt.Errorf("invalid protected physical trust key")
	}
	var snapshot recovery.PhysicalSnapshot
	if target {
		v, err := recovery.VerifyPhysicalInspection(raw, pub, expected, reference, time.Now())
		if err != nil {
			return err
		}
		snapshot = v.Payload.PhysicalSnapshot
	} else {
		v, err := recovery.VerifyPhysicalReference(raw, pub, expected, time.Now())
		if err != nil {
			return err
		}
		snapshot = v.Payload.PhysicalSnapshot
	}
	if err = recovery.CheckPhysicalArtifacts(ctx, snapshot, files); err != nil {
		return err
	}
	fmt.Printf("Verified physical manifest, bundle, inventory and captured log prefix for %d tables. Retained-byte verification; live target has not been rechecked. Operational release remains unsupported.\n", len(snapshot.Data.Tables))
	return nil
}
