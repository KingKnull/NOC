package recovery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// RequirePhysicalQuarantineReceiptTx checks the durable gate and audit linkage
// inside the caller's already gate-locked transaction. A receipt comparison
// alone cannot fence independently changed relational columns or audit rows.
// Purely logical gates retain their original contract only when no physical
// receipt is supplied. This does not verify transformed original content or
// authorize normal operation.
func RequirePhysicalQuarantineReceiptTx(ctx context.Context, tx pgx.Tx, expected json.RawMessage, installationID, workspaceID, checkpointHash string) error {
	if expected != nil && !json.Valid(expected) {
		return fmt.Errorf("valid committed physical quarantine receipt required")
	}
	var intact bool
	err := tx.QueryRow(ctx, `SELECT CASE WHEN NOT (receipt ? 'physical_admission') THEN
 $1::jsonb IS NULL AND NOT EXISTS(SELECT 1 FROM public.audit_records a WHERE a.action='recovery.physical_admitted' AND a.resource_id=g.recovery_id::text)
 ELSE coalesce(state='quarantined' AND installation_id=$2 AND ($1::jsonb IS NULL OR receipt=$1::jsonb)
 AND receipt->'schema_version'='1'::jsonb
 AND receipt->>'state'=state AND receipt->>'recovery_id'=recovery_id::text
 AND receipt->>'installation_id'=installation_id::text
 AND receipt->>'workspace_id'=workspace_id::text
 AND receipt->>'checkpoint_hash'=checkpoint_hash
 AND (receipt->>'started_at')::timestamptz=started_at
 AND (receipt->>'workspaces')::integer=(SELECT count(*) FROM public.workspaces)
 AND receipt->'release_supported'='false'::jsonb
 AND receipt->'physical_admission'->'schema_version'='1'::jsonb
 AND receipt->'physical_admission'->>'kind'='noc.physical-quarantine-binding'
 AND receipt->'physical_admission'->'release_supported'='false'::jsonb
 AND (receipt->'physical_admission'->'publication'->>'checked_at')::timestamptz<=started_at
 AND receipt->'physical_admission'->'checkpoints'->0->>'workspace_id'=workspace_id::text
 AND receipt->'physical_admission'->'checkpoints'->0->>'checkpoint_sha256'=checkpoint_hash
 AND jsonb_array_length(receipt->'physical_admission'->'checkpoints')=(SELECT count(*) FROM public.workspaces)
 AND NOT EXISTS(SELECT 1 FROM public.workspaces w WHERE
 (SELECT count(*) FROM jsonb_array_elements(receipt->'physical_admission'->'checkpoints') c WHERE c->>'workspace_id'=w.id::text)<>1)
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(receipt->'physical_admission'->'checkpoints') c
 WHERE c->>'workspace_id'=$3 AND c->>'checkpoint_sha256'=$4)
 AND (SELECT count(*) FROM public.audit_records a WHERE a.action='recovery.physical_admitted' AND a.resource_id=g.recovery_id::text)=(SELECT count(*) FROM public.workspaces)
 AND NOT EXISTS(SELECT 1 FROM public.workspaces w WHERE
 (SELECT count(*) FROM public.audit_records a WHERE a.workspace_id=w.id AND a.action='recovery.physical_admitted'
 AND a.resource_id=g.recovery_id::text AND a.actor='database.'||current_user AND a.data=receipt->'physical_admission')<>1)
 AND (SELECT count(*) FROM public.audit_records a WHERE a.action='recovery.quarantined' AND a.resource_id=g.recovery_id::text)=(SELECT count(*) FROM public.workspaces)
 AND NOT EXISTS(SELECT 1 FROM public.workspaces w WHERE
 (SELECT count(*) FROM public.audit_records a WHERE a.workspace_id=w.id AND a.action='recovery.quarantined'
 AND a.resource_id=g.recovery_id::text AND a.actor='database.'||current_user
 AND a.data=jsonb_build_object('recovery_id',g.recovery_id,'checkpoint_hash',g.checkpoint_hash,'reason',g.reason))<>1),false) END
 FROM public.installation_recovery g WHERE singleton`, []byte(expected), installationID, workspaceID, checkpointHash).Scan(&intact)
	if err != nil {
		return err
	}
	if !intact {
		return fmt.Errorf("physical quarantine receipt/gate/audit linkage or current checkpoint changed")
	}
	return nil
}
