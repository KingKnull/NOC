package platform

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

type PhysicalWorkspaceReconciliation struct {
	WorkspaceID string `json:"workspace_id"`
	Access      Object `json:"access_receipt,omitempty"`
	Evidence    Object `json:"evidence_receipt,omitempty"`
}

// A result describes committed phases only. Even a complete result requires
// fresh original/current-authority review and can never release quarantine.
type PhysicalReconciliationResult struct {
	SchemaVersion       int                               `json:"schema_version"`
	Kind                string                            `json:"kind"`
	Quarantine          json.RawMessage                   `json:"quarantine_receipt,omitempty"`
	Workspaces          []PhysicalWorkspaceReconciliation `json:"workspaces"`
	Completed           bool                              `json:"reconciliation_completed"`
	FailedWorkspace     string                            `json:"failed_workspace,omitempty"`
	FailedPhase         string                            `json:"failed_phase,omitempty"`
	FreshReviewRequired bool                              `json:"fresh_review_required"`
	ReleaseSupported    bool                              `json:"release_supported"`
}

// ReconcilePhysicalRecovery authenticates the complete cohort before any
// credentials or mutation in the physical admission library. It reuses the
// existing quarantine/access/evidence contracts without logical-proof coercion.
// Failed or ambiguous later commits leave quarantine and earlier phases intact.
func ReconcilePhysicalRecovery(ctx context.Context, dsn string, inputs recovery.PhysicalQuarantineInputs, referenceFiles, inspectionFiles recovery.PhysicalFiles, reason string) (PhysicalReconciliationResult, error) {
	out := PhysicalReconciliationResult{SchemaVersion: 1, Kind: "noc.physical-reconciliation-result", Workspaces: []PhysicalWorkspaceReconciliation{}, FreshReviewRequired: true}
	bound, err := recovery.BindPhysicalQuarantine(inputs)
	if err != nil {
		return out, err
	}
	out.Quarantine, err = recovery.QuarantinePhysicalRecovery(ctx, dsn, inputs, referenceFiles, inspectionFiles, reason)
	if err != nil {
		out.FailedPhase = "quarantine"
		return out, err
	}
	for _, w := range bound.Checkpoints {
		v := inputs.Checkpoints[w.WorkspaceID]
		row := PhysicalWorkspaceReconciliation{WorkspaceID: w.WorkspaceID}
		row.Access, err = reconcileRecoveryAccess(ctx, dsn, v, reason, out.Quarantine)
		if err != nil {
			out.FailedWorkspace, out.FailedPhase = w.WorkspaceID, "access"
			return out, fmt.Errorf("physical access phase failed; quarantine and prior receipts remain, inspect commit outcome: %w", err)
		}
		out.Workspaces = append(out.Workspaces, row)
		out.Workspaces[len(out.Workspaces)-1].Evidence, err = reconcileRecoveryEvidence(ctx, dsn, v, reason, out.Quarantine)
		if err != nil {
			// A receipt returned alongside a failed COMMIT is ambiguous, not a
			// known committed phase. Retain only the earlier successful access.
			out.Workspaces[len(out.Workspaces)-1].Evidence = nil
			out.FailedWorkspace, out.FailedPhase = w.WorkspaceID, "evidence"
			return out, fmt.Errorf("physical evidence phase failed; quarantine and prior receipts remain, inspect commit outcome: %w", err)
		}
	}
	out.Completed = true
	return out, nil
}

// The caller already holds the exclusive gate in the same serializable
// transaction. Exact jsonb receipt equality fences all publication/current
// origins, recovery identity and clocks. The selected checkpoint must also be
// in that exact durable cohort. Logical callers on a physical gate must also
// honor its checkpoint cohort; purely logical gates keep their old contracts.
// An empty non-nil physical fence is always refused.
func requirePhysicalRecoveryReceipt(ctx context.Context, tx pgx.Tx, receipt json.RawMessage, v evidence.Verified) error {
	return recovery.RequirePhysicalQuarantineReceiptTx(ctx, tx, receipt, v.Payload.InstallationID, v.Payload.Workspace.ID, v.EnvelopeSHA256)
}
