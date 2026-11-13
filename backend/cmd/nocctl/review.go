package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/platform"
	"noc.local/platform/internal/recovery"
)

type reviewTrust struct{ manifest, key, expected string }

func (t *reviewTrust) flags(f *flag.FlagSet, name string) {
	f.StringVar(&t.manifest, name+"-manifest", "", "Signed "+name+" artifact file")
	f.StringVar(&t.key, name+"-key", "", "Independently trusted "+name+" public signing key")
	f.StringVar(&t.expected, "expected-"+name+"-sha256", "", "Current "+name+" manifest digest from independent custody")
}
func (t reviewTrust) read() ([]byte, ed25519.PublicKey, error) {
	if t.manifest == "" || t.key == "" || t.expected == "" {
		return nil, nil, fmt.Errorf("each origin requires a manifest, independent public key and expected digest")
	}
	raw, err := evidence.Read(t.manifest)
	if err != nil {
		return nil, nil, err
	}
	key, err := evidence.PublicKey(t.key)
	return raw, key, err
}

func recoveryReviewCommand(ctx context.Context, name string, args []string) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	sourcePath := flags.String("source", "", "Unsigned inspection/review source file for independent sealing")
	manifest := flags.String("manifest", "", "Signed inspection/review manifest for verification")
	keyPath := flags.String("key", "", "Independent signing private key for sealing, trusted public key for verification")
	expected := flags.String("expected-sha256", "", "Current inspection/review manifest digest from independent custody")
	output := flags.String("output", "", "New private result file; existing files are refused")
	directory := flags.String("directory", "", "Complete independently indexed current workspace checkpoint directory")
	checkpointKey := flags.String("checkpoint-key", "", "Independently trusted current workspace checkpoint public key")
	reason := flags.String("reason", "", "Required read-only current target review reason")
	var b, i, r, s, p, pr reviewTrust
	b.flags(flags, "backup")
	i.flags(flags, "installation")
	r.flags(flags, "restore")
	s.flags(flags, "storage")
	p.flags(flags, "preservation")
	pr.flags(flags, "preservation-restore")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	sealing := name == "restore-check-seal" || name == "recovery-review-seal"
	verifying := name == "restore-check-verify" || name == "recovery-review-verify" || name == "recovery-review-check"
	if sealing && (*sourcePath == "" || *keyPath == "" || *output == "") {
		return fmt.Errorf("--source, --key PRIVATE and --output NEW are required")
	}
	if verifying && (*manifest == "" || *keyPath == "" || *expected == "") {
		return fmt.Errorf("--manifest, --key PUBLIC and --expected-sha256 are required")
	}
	if (name == "recovery-review" || name == "recovery-review-check") && (*output == "" || os.Getenv("NOC_RECOVERY_URL") == "" || os.Getenv("NOC_REFERENCE_URL") == "") {
		return fmt.Errorf("--output NEW, NOC_RECOVERY_URL and separate NOC_REFERENCE_URL are required")
	}
	if name == "recovery-review" && *reason == "" {
		return fmt.Errorf("--reason is required")
	}
	publish := func(value any) error {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return evidence.Write(*output, raw)
	}
	var review recovery.VerifiedReview
	if name == "recovery-review-verify" || name == "recovery-review-check" {
		raw, err := evidence.Read(*manifest)
		if err != nil {
			return err
		}
		pub, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		review, err = recovery.VerifyReview(raw, pub, *expected, time.Now())
		if err != nil {
			return err
		}
		if name == "recovery-review-verify" {
			fmt.Printf("Verified signed recovery review %s for %d workspaces. Scope: %s. Fresh target state has not been checked; release remains unsupported.\n", review.Payload.ID, len(review.Payload.Workspaces), review.Payload.Scope)
			return nil
		}
	}
	backupRaw, backupKey, err := b.read()
	if err != nil {
		return err
	}
	backup, err := recovery.VerifyBackup(backupRaw, backupKey, b.expected, time.Now())
	if err != nil {
		return err
	}
	if name == "restore-check-seal" || name == "restore-check-verify" {
		if name == "restore-check-seal" {
			raw, err := evidence.Read(*sourcePath)
			if err != nil {
				return err
			}
			var source recovery.RestoreCheck
			if err = evidence.Strict(raw, &source); err != nil {
				return err
			}
			private, err := evidence.PrivateKey(*keyPath)
			if err != nil {
				return err
			}
			sealed, err := recovery.SealRestore(source, backup, private, time.Now())
			if err != nil {
				return err
			}
			if err = evidence.Write(*output, sealed); err != nil {
				return err
			}
			fmt.Printf("Signed original restore inspection written. Preserve SHA256 independently: %s\n", evidence.Hash(sealed))
			return nil
		}
		raw, err := evidence.Read(*manifest)
		if err != nil {
			return err
		}
		pub, err := evidence.PublicKey(*keyPath)
		if err != nil {
			return err
		}
		verified, err := recovery.VerifyRestore(raw, pub, *expected, backup, time.Now())
		if err != nil {
			return err
		}
		fmt.Printf("Verified signed original restore inspection %s and independent backup binding. Current target state and operational release remain unverified.\n", verified.Payload.ID)
		return nil
	}
	installationRaw, installationKey, err := i.read()
	if err != nil {
		return err
	}
	installation, err := recovery.VerifyInstallation(installationRaw, installationKey, i.expected, time.Now())
	if err != nil {
		return err
	}
	restoreRaw, restoreKey, err := r.read()
	if err != nil {
		return err
	}
	restored, err := recovery.VerifyRestore(restoreRaw, restoreKey, r.expected, backup, time.Now())
	if err != nil {
		return err
	}
	storageRaw, storageKey, err := s.read()
	if err != nil {
		return err
	}
	storage, err := recovery.VerifyStorage(storageRaw, storageKey, s.expected, time.Now())
	if err != nil {
		return err
	}
	preservationRaw, preservationKey, err := p.read()
	if err != nil {
		return err
	}
	preservation, err := recovery.VerifyPreservation(preservationRaw, preservationKey, p.expected, backup, installation, time.Now())
	if err != nil {
		return err
	}
	inspectionRaw, inspectionKey, err := pr.read()
	if err != nil {
		return err
	}
	inspection, err := recovery.VerifyPreservationInspection(inspectionRaw, inspectionKey, pr.expected, preservation, backup, installation, time.Now())
	if err != nil {
		return err
	}
	if *directory == "" || *checkpointKey == "" {
		return fmt.Errorf("--directory and --checkpoint-key are required for the complete current workspace census")
	}
	checkpointPublic, err := evidence.PublicKey(*checkpointKey)
	if err != nil {
		return err
	}
	inputs := platform.ReviewInputs{Backup: backup, Installation: installation, Restore: restored, Storage: storage, Preservation: preservation, PreservationRestore: inspection, ReferenceDSN: os.Getenv("NOC_REFERENCE_URL")}
	switch name {
	case "recovery-review":
		source, err := platform.CaptureRecoveryReview(ctx, os.Getenv("NOC_RECOVERY_URL"), inputs, *directory, checkpointPublic, *reason)
		if err != nil {
			return err
		}
		if err = publish(source); err != nil {
			return err
		}
		fmt.Printf("Read-only recovery review captured for %d workspaces with authenticated full-content snapshot provenance. Independent sealing required; retained original history, custody and operational release remain unqualified.\n", len(source.Workspaces))
	case "recovery-review-seal":
		raw, err := evidence.Read(*sourcePath)
		if err != nil {
			return err
		}
		var source recovery.ReviewSource
		if err = evidence.Strict(raw, &source); err != nil {
			return err
		}
		if err = platform.ValidateReviewOrigins(source, inputs, *directory, checkpointPublic); err != nil {
			return err
		}
		private, err := evidence.PrivateKey(*keyPath)
		if err != nil {
			return err
		}
		sealed, err := recovery.SealReview(source, private, time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, sealed); err != nil {
			return err
		}
		fmt.Printf("Signed metadata/target-snapshot review written. Preserve SHA256 independently: %s. No runtime release authorized.\n", evidence.Hash(sealed))
	case "recovery-review-check":
		check, err := platform.CheckRecoveryReview(ctx, os.Getenv("NOC_RECOVERY_URL"), review, inputs, *directory, checkpointPublic)
		if err != nil {
			return err
		}
		if err = publish(check); err != nil {
			return err
		}
		fmt.Println("Fresh read-only target snapshot matches the independently signed metadata review. Installation remains quarantined; full held content/custody and release qualification remain incomplete.")
	default:
		return fmt.Errorf("unsupported recovery review command")
	}
	return nil
}
