package main

import (
	"context"
	"crypto/ed25519"
	"flag"
	"fmt"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

type physicalAdmissionTrust struct {
	Manifest       string `json:"manifest"`
	PublicKey      string `json:"public_key"`
	ExpectedSHA256 string `json:"expected_sha256"`
}

type physicalAdmissionRequest struct {
	SchemaVersion int                    `json:"schema_version"`
	Kind          string                 `json:"kind"`
	Base          physicalAdmissionTrust `json:"base"`
	Archive       physicalAdmissionTrust `json:"archive"`
	Reference     physicalAdmissionTrust `json:"reference"`
	Inspection    physicalAdmissionTrust `json:"inspection"`
	Bundle        string                 `json:"bundle"`
	Inventory     string                 `json:"inventory"`
	ReferenceLog  string                 `json:"reference_log"`
	InspectionLog string                 `json:"inspection_log"`
}

func physicalAdmissionCommand(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("physical-admission-check", flag.ContinueOnError)
	requestPath := f.String("request", "", "Protected schema1 publication/reference/inspection trust and retained-file request")
	output := f.String("output", "", "New private unsigned publication-bound check; never operational release")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *requestPath == "" || *output == "" {
		return fmt.Errorf("--request and --output are required; no positional arguments")
	}
	if err := physicalOutput(*output); err != nil {
		return err
	}
	raw, err := physicalPrivateRead(*requestPath, 32768)
	if err != nil {
		return err
	}
	var request physicalAdmissionRequest
	if err = evidence.Strict(raw, &request); err != nil {
		return fmt.Errorf("invalid protected physical admission request")
	}
	inputs, err := physicalAdmissionAuthorities(request)
	if err != nil {
		return err
	}
	// All authorities and publication bounds are checked before retained bytes.
	result, err := recovery.CheckPhysicalPublication(ctx, inputs,
		recovery.PhysicalFiles{Bundle: request.Bundle, Inventory: request.Inventory, RecoveryLog: request.ReferenceLog},
		recovery.PhysicalFiles{Bundle: request.Bundle, Inventory: request.Inventory, RecoveryLog: request.InspectionLog})
	if err != nil {
		return err
	}
	raw, err = evidence.Canonical(result)
	if err != nil {
		return err
	}
	if err = evidence.Write(*output, raw); err != nil {
		return err
	}
	fmt.Println("Physical publication bound to both signed inspections and retained base/WAL/artifact/replay evidence. Fresh authority/content/holds/original review remains required; no operational release.")
	return nil
}

func physicalAdmissionAuthorities(request physicalAdmissionRequest) (recovery.PhysicalAdmissionInputs, error) {
	var inputs recovery.PhysicalAdmissionInputs
	if request.SchemaVersion != 1 || request.Kind != "noc.physical-admission-request" || request.Bundle == "" || request.Inventory == "" || request.ReferenceLog == "" || request.InspectionLog == "" {
		return inputs, fmt.Errorf("complete schema1 physical admission request required")
	}
	read := func(t physicalAdmissionTrust) ([]byte, ed25519.PublicKey, error) {
		if t.Manifest == "" || t.PublicKey == "" || t.ExpectedSHA256 == "" {
			return nil, nil, fmt.Errorf("four independently protected manifest/key/digest authorities required")
		}
		manifest, err := physicalPrivateRead(t.Manifest, evidence.MaxBytes)
		if err != nil {
			return nil, nil, err
		}
		key, err := physicalKey(t.PublicKey, false)
		if err != nil {
			return nil, nil, err
		}
		return manifest, key.(ed25519.PublicKey), nil
	}
	raw, key, err := read(request.Base)
	if err != nil {
		return inputs, err
	}
	inputs.Base, err = recovery.VerifyPhysicalBase(raw, key, request.Base.ExpectedSHA256, time.Now())
	if err != nil {
		return inputs, err
	}
	raw, key, err = read(request.Archive)
	if err != nil {
		return inputs, err
	}
	inputs.Archive, err = recovery.VerifyPhysicalArchive(raw, key, request.Archive.ExpectedSHA256, time.Now())
	if err != nil {
		return inputs, err
	}
	raw, key, err = read(request.Reference)
	if err != nil {
		return inputs, err
	}
	inputs.Reference, err = recovery.VerifyPhysicalReference(raw, key, request.Reference.ExpectedSHA256, time.Now())
	if err != nil {
		return inputs, err
	}
	raw, key, err = read(request.Inspection)
	if err != nil {
		return inputs, err
	}
	inputs.Inspection, err = recovery.VerifyPhysicalInspection(raw, key, request.Inspection.ExpectedSHA256, inputs.Reference, time.Now())
	return inputs, err
}
