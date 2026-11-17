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

type physicalQuarantineCheckpoint struct {
	WorkspaceID string `json:"workspace_id"`
	physicalAdmissionTrust
}
type physicalQuarantineRequest struct {
	SchemaVersion int                            `json:"schema_version"`
	Kind          string                         `json:"kind"`
	Publication   physicalAdmissionRequest       `json:"publication"`
	Installation  physicalAdmissionTrust         `json:"installation"`
	Checkpoints   []physicalQuarantineCheckpoint `json:"checkpoints"`
	Reason        string                         `json:"reason"`
}

func physicalQuarantineCommand(ctx context.Context, args []string) error {
	return physicalAuthorityCommand(ctx, "physical-quarantine", args)
}

func physicalAuthorityCommand(ctx context.Context, name string, args []string) error {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	requestPath := f.String("request", "", "Private schema1 independent publication/current installation/checkpoint authorities")
	connectionPath := f.String("connection-file", "", "Private connection to the already promoted signed inspection clone")
	output := f.String("output", "", "New private committed quarantine receipt; no operational release")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *requestPath == "" || *connectionPath == "" || *output == "" {
		return fmt.Errorf("--request, --connection-file and --output required; no positional arguments")
	}
	if err := physicalOutput(*output); err != nil {
		return err
	}
	request, inputs, err := physicalQuarantineAuthorities(*requestPath)
	if err != nil {
		return err
	}
	connectionRaw, err := physicalPrivateRead(*connectionPath, 16384)
	if err != nil {
		return err
	}
	dsn := strings.TrimSpace(string(connectionRaw))
	files := request.Publication
	if name == "physical-reconcile" {
		result, operationErr := platform.ReconcilePhysicalRecovery(ctx, dsn, inputs,
			recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.ReferenceLog},
			recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.InspectionLog}, request.Reason)
		if len(result.Quarantine) == 0 {
			return operationErr
		}
		raw, err := json.Marshal(result)
		if err == nil {
			err = evidence.Write(*output, raw)
		}
		if err != nil {
			return fmt.Errorf("physical recovery phases may be committed; private output failed, inspect gate/receipts and retry with a new output: %w", err)
		}
		if operationErr != nil {
			return operationErr // The private output records partial progress only.
		}
		fmt.Println("All workspace access/evidence phases committed. Quarantine remains; fresh complete original/current-authority review required; no operational release.")
		return nil
	}
	receipt, err := recovery.QuarantinePhysicalRecovery(ctx, dsn, inputs,
		recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.ReferenceLog},
		recovery.PhysicalFiles{Bundle: files.Bundle, Inventory: files.Inventory, RecoveryLog: files.InspectionLog}, request.Reason)
	if err != nil {
		return err
	}
	if err = evidence.Write(*output, receipt); err != nil {
		return fmt.Errorf("quarantine committed; private receipt output failed, inspect gate and retry with a new output: %w", err)
	}
	fmt.Println("Physical quarantine committed with publication and current checkpoint binding. Fresh all-workspace reconciliation and original review remain required; no operational release.")
	return nil
}

func physicalQuarantineAuthorities(path string) (physicalQuarantineRequest, recovery.PhysicalQuarantineInputs, error) {
	var request physicalQuarantineRequest
	var inputs recovery.PhysicalQuarantineInputs
	raw, err := physicalPrivateRead(path, 1<<20)
	if err != nil {
		return request, inputs, err
	}
	if err = evidence.Strict(raw, &request); err != nil || request.SchemaVersion != 1 || request.Kind != "noc.physical-quarantine-request" || len(request.Checkpoints) < 1 || len(request.Checkpoints) > recovery.MaxWorkspaces {
		return request, inputs, fmt.Errorf("complete strict schema1 physical quarantine request required")
	}
	if strings.TrimSpace(request.Reason) == "" || len(request.Reason) > 4000 {
		return request, inputs, fmt.Errorf("physical recovery reason requires 1–4000 bytes")
	}
	publication, err := physicalAdmissionAuthorities(request.Publication)
	if err != nil {
		return request, inputs, err
	}
	read := func(t physicalAdmissionTrust) ([]byte, ed25519.PublicKey, error) {
		if t.Manifest == "" || t.PublicKey == "" || t.ExpectedSHA256 == "" {
			return nil, nil, fmt.Errorf("independent manifest/public key/digest required")
		}
		raw, err := physicalPrivateRead(t.Manifest, evidence.MaxBytes)
		if err != nil {
			return nil, nil, err
		}
		key, err := physicalKey(t.PublicKey, false)
		if err != nil {
			return nil, nil, err
		}
		return raw, key.(ed25519.PublicKey), nil
	}
	raw, key, err := read(request.Installation)
	if err != nil {
		return request, inputs, err
	}
	installation, err := recovery.VerifyInstallation(raw, key, request.Installation.ExpectedSHA256, time.Now())
	if err != nil {
		return request, inputs, err
	}
	inputs = recovery.PhysicalQuarantineInputs{Publication: publication, Installation: installation, Checkpoints: map[string]evidence.Verified{}}
	total := 0
	for _, trust := range request.Checkpoints {
		if !evidence.UUID.MatchString(trust.WorkspaceID) {
			return request, inputs, fmt.Errorf("valid checkpoint workspace required")
		}
		if _, exists := inputs.Checkpoints[trust.WorkspaceID]; exists {
			return request, inputs, fmt.Errorf("duplicate checkpoint workspace")
		}
		raw, key, err = read(trust.physicalAdmissionTrust)
		if err != nil {
			return request, inputs, err
		}
		total += len(raw)
		if total > recovery.MaxCheckpointBytes {
			return request, inputs, fmt.Errorf("complete physical checkpoint byte budget exceeded")
		}
		v, err := evidence.Verify(raw, key, trust.ExpectedSHA256, time.Now())
		if err != nil {
			return request, inputs, err
		}
		inputs.Checkpoints[trust.WorkspaceID] = v
	}
	// Authority authentication in the library also precedes retained artifact
	// reads/connection. The connection file is never loaded by deployment config.
	if _, err = recovery.BindPhysicalQuarantine(inputs); err != nil {
		return request, inputs, err
	}
	return request, inputs, nil
}
