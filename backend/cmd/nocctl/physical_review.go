package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/platform"
	"noc.local/platform/internal/recovery"
)

func physicalReviewCommand(ctx context.Context, name string, args []string) error {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	requestPath := f.String("request", "", "Private physical publication/current checkpoint trust request")
	connection := f.String("connection-file", "", "Private promoted inspection connection")
	reference := f.String("reference-connection-file", "", "Private original paused reference connection")
	source := f.String("source", "", "Private original review source to seal")
	manifest := f.String("manifest", "", "Independent physical review manifest")
	keyPath := f.String("key", "", "Independent review signer or verifier key")
	expected := f.String("expected-sha256", "", "Independently expected review manifest digest")
	output := f.String("output", "", "New private output; never releases quarantine")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *requestPath == "" || *output == "" {
		return fmt.Errorf("--request and --output required; no positional arguments")
	}
	if err := physicalOutput(*output); err != nil {
		return err
	}
	request, inputs, err := physicalQuarantineAuthorities(*requestPath)
	if err != nil {
		return err
	}
	files := request.Publication
	rf := recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.ReferenceLog}
	cf := recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.InspectionLog}
	if _, err = recovery.CheckPhysicalPublication(ctx, inputs.Publication, rf, cf); err != nil {
		return err
	}
	var result any
	var verified recovery.VerifiedPhysicalReview
	if name == "physical-review-seal" {
		if *source == "" || *keyPath == "" || *manifest != "" || *expected != "" || *connection != "" || *reference != "" {
			return fmt.Errorf("seal requires --source and --key; database and verification inputs refused")
		}
		raw, err := physicalPrivateRead(*source, evidence.MaxBytes)
		if err != nil {
			return err
		}
		var s recovery.PhysicalReviewSource
		if err = evidence.Strict(raw, &s); err != nil {
			return err
		}
		if err = s.Matches(inputs); err != nil {
			return err
		}
		key, err := physicalKey(*keyPath, true)
		if err != nil {
			return err
		}
		raw, err = recovery.SealPhysicalReview(s, inputs, key.(ed25519.PrivateKey), time.Now())
		if err != nil {
			return err
		}
		if err = evidence.Write(*output, raw); err != nil {
			return err
		}
		fmt.Println("Physical original review assertion signed. Database inspection was not repeated; quarantine remains.")
		return nil
	}
	if name == "physical-review-check" || name == "physical-review-verify" {
		if *manifest == "" || *keyPath == "" || *expected == "" || *source != "" {
			return fmt.Errorf("--manifest, --key and --expected-sha256 required; source refused")
		}
		raw, err := physicalPrivateRead(*manifest, evidence.MaxBytes)
		if err != nil {
			return err
		}
		key, err := physicalKey(*keyPath, false)
		if err != nil {
			return err
		}
		verified, err = recovery.VerifyPhysicalReview(raw, key.(ed25519.PublicKey), *expected, inputs, time.Now())
		if err != nil {
			return err
		}
		result = verified.Payload
	}
	if name == "physical-review-verify" {
		if *connection != "" || *reference != "" {
			return fmt.Errorf("offline verification refuses database connections")
		}
	} else {
		if *connection == "" || *reference == "" {
			return fmt.Errorf("--connection-file and --reference-connection-file required")
		}
		if name == "physical-review" && (*source != "" || *manifest != "" || *keyPath != "" || *expected != "") {
			return fmt.Errorf("capture refuses offline signing/verification inputs")
		}
		read := func(path string) (string, error) {
			raw, err := physicalPrivateRead(path, 16384)
			return strings.TrimSpace(string(raw)), err
		}
		dsn, err := read(*connection)
		if err != nil {
			return err
		}
		ref, err := read(*reference)
		if err != nil {
			return err
		}
		if name == "physical-review-check" {
			result, err = platform.CheckPhysicalRecoveryReview(ctx, dsn, ref, verified, inputs, rf, cf)
		} else {
			result, err = platform.CapturePhysicalRecoveryReview(ctx, dsn, ref, inputs, rf, cf, request.Reason)
		}
		if err != nil {
			return err
		}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if err = evidence.Write(*output, raw); err != nil {
		return err
	}
	if name == "physical-review-verify" {
		fmt.Println("Physical original review signature and origins verified; live inspection was not repeated. Quarantine remains.")
	} else {
		fmt.Println("Fresh physical original/reference/current-authority review passed. Quarantine remains; no operational release.")
	}
	return nil
}
