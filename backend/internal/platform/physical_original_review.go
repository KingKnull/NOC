package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func CapturePhysicalRecoveryReview(ctx context.Context, dsn, referenceDSN string, inputs recovery.PhysicalQuarantineInputs, referenceFiles, inspectionFiles recovery.PhysicalFiles, reason string) (recovery.PhysicalReviewSource, error) {
	var out recovery.PhysicalReviewSource
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return out, fmt.Errorf("physical review reason requires 1–4000 bytes")
	}
	err := recovery.WithPhysicalReviewSnapshots(ctx, dsn, referenceDSN, inputs, referenceFiles, inspectionFiles, func(reference, target pgx.Tx, gate []any) error {
		out = recovery.PhysicalReviewSource{SchemaVersion: 1, Kind: "noc.physical-recovery-review-source", ID: ID(), Scope: recovery.PhysicalReviewScope, RecoveryID: gate[0].(string), RecoveryStartedAt: Stamp(gate[5].(time.Time)), Reason: reason, Prefixes: []recovery.RetainedPrefix{}}
		var receipt Object
		if err := json.Unmarshal(gate[6].([]byte), &receipt); err != nil {
			return err
		}
		raw, err := evidence.Canonical(receipt)
		if err != nil {
			return err
		}
		out.GateReceiptSHA256 = evidence.Hash(raw)
		binding, err := json.Marshal(receipt["physical_admission"])
		if err != nil {
			return err
		}
		if err = json.Unmarshal(binding, &out.Binding); err != nil {
			return err
		}
		if err = target.QueryRow(ctx, ReviewFenceSQL).Scan(&out.Fence.Sessions, &out.Fence.OIDCStates, &out.Fence.ActiveCredentials, &out.Fence.ActiveWorkspaces, &out.Fence.UnfencedJobs, &out.Fence.LivePagingIntents); err != nil {
			return err
		}
		if err = out.Fence.Validate(); err != nil {
			return err
		}
		out.Data, err = physicalOriginalRows(ctx, reference, target, inputs.Publication.Reference.Payload.Data, inputs.Checkpoints, gate)
		if err != nil {
			return err
		}
		out.Workspaces, err = recovery.Census(ctx, target)
		if err != nil {
			return err
		}
		for _, t := range inputs.Publication.Reference.Payload.Data.Tables {
			out.OriginalTables++
			out.OriginalRows += t.Rows
			switch t.Name {
			case "audit_records", "workspace_lifecycle", "recovery_access_receipts", "recovery_evidence_receipts":
				p := recovery.RetainedPrefix{Name: t.Name, Rows: t.Rows}
				if t.Rows > 0 {
					var through time.Time
					if err = reference.QueryRow(ctx, "SELECT max(created_at) FROM public."+pgx.Identifier{t.Name}.Sanitize()).Scan(&through); err != nil {
						return err
					}
					p.Through = Stamp(through)
				}
				out.Prefixes = append(out.Prefixes, p)
			}
		}
		if err = target.QueryRow(ctx, "SELECT current_user").Scan(&out.CapturedBy); err != nil {
			return err
		}
		out.CapturedAt = Stamp(time.Now())
		out.ReferenceVerified = true
		out.OriginalRowsVerified = true
		return out.Matches(inputs)
	})
	if err != nil {
		return recovery.PhysicalReviewSource{}, err
	}
	return out, nil
}

// PhysicalReviewCheck reports this live inspection separately from the signed
// source capture. It is an unsigned observation, never operational admission.
type PhysicalReviewCheck struct {
	SchemaVersion         int    `json:"schema_version"`
	Kind                  string `json:"kind"`
	ReviewSHA256          string `json:"review_sha256"`
	RecoveryID            string `json:"recovery_id"`
	InstallationID        string `json:"installation_id"`
	ObservationID         string `json:"observation_id"`
	CheckedAt             string `json:"checked_at"`
	CheckedBy             string `json:"checked_by"`
	TargetSnapshotMatches bool   `json:"target_snapshot_matches"`
	ReleaseSupported      bool   `json:"release_supported"`
}

func CheckPhysicalRecoveryReview(ctx context.Context, dsn, referenceDSN string, v recovery.VerifiedPhysicalReview, inputs recovery.PhysicalQuarantineInputs, referenceFiles, inspectionFiles recovery.PhysicalFiles) (PhysicalReviewCheck, error) {
	old, err := v.Authenticated(inputs)
	if err != nil {
		return PhysicalReviewCheck{}, err
	}
	fresh, err := CapturePhysicalRecoveryReview(ctx, dsn, referenceDSN, inputs, referenceFiles, inspectionFiles, old.Reason)
	if err != nil {
		return PhysicalReviewCheck{}, err
	}
	// Observation identity/clock may change; every origin, prefix, gate, current
	// raw table hash, workspace state and inspector identity must remain exact.
	comparison := fresh
	comparison.ID, comparison.CapturedAt = old.ID, old.CapturedAt
	if !reflect.DeepEqual(comparison, old) {
		return PhysicalReviewCheck{}, fmt.Errorf("physical review target/reference/current authority changed")
	}
	return PhysicalReviewCheck{SchemaVersion: 1, Kind: "noc.physical-recovery-review-check", ReviewSHA256: v.SHA256,
		RecoveryID: fresh.RecoveryID, InstallationID: inputs.Installation.Payload.InstallationID,
		ObservationID: fresh.ID, CheckedAt: fresh.CapturedAt, CheckedBy: fresh.CapturedBy,
		TargetSnapshotMatches: true, ReleaseSupported: false}, nil
}
