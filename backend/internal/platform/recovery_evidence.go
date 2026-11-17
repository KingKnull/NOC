package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"strings"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// ReconcileRecoveryEvidence re-verifies carried signed evidence and recomputes
// the target plan in a serializable transaction. The SQL importer retains
// original controls/history/ledger and performs only authenticated past
// inventory body deletions. It never releases the installation fence.
func ReconcileRecoveryEvidence(ctx context.Context, dsn string, v evidence.Verified, reason string) (Object, error) {
	return reconcileRecoveryEvidence(ctx, dsn, v, reason, nil)
}

func reconcileRecoveryEvidence(ctx context.Context, dsn string, v evidence.Verified, reason string, physicalReceipt json.RawMessage) (Object, error) {
	if err := verifiedRecovery(v); err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return nil, fmt.Errorf("recovery reason requires 1–4000 bytes")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var owner bool
	if err = tx.QueryRow(ctx, "SELECT pg_has_role(current_user,relowner,'MEMBER') FROM pg_class WHERE oid='public.workspaces'::regclass").Scan(&owner); err != nil {
		return nil, err
	}
	if !owner {
		return nil, fmt.Errorf("trusted recovery owner required")
	}
	var rid, installation, state string
	if err = tx.QueryRow(ctx, "SELECT state,coalesce(recovery_id::text,''),coalesce(installation_id::text,'') FROM installation_recovery WHERE singleton FOR UPDATE").Scan(&state, &rid, &installation); err != nil {
		return nil, err
	}
	if state != "quarantined" || installation != v.Payload.InstallationID {
		return nil, fmt.Errorf("matching durable recovery quarantine required")
	}
	if err = requirePhysicalRecoveryReceipt(ctx, tx, physicalReceipt, v); err != nil {
		return nil, err
	}
	ws := v.Payload.Workspace.ID
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
		return nil, err
	}
	var accessID string
	var carried []byte
	if err = tx.QueryRow(ctx, `SELECT id,checkpoint FROM recovery_access_receipts WHERE recovery_id=$1 AND workspace_id=$2
 AND checkpoint_hash=$3 AND payload_hash=$4 AND source=$5::jsonb`, rid, ws, v.EnvelopeSHA256, v.PayloadSHA256, Marshal(v)).Scan(&accessID, &carried); err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("matching current signed access receipt required")
		}
		return nil, err
	}
	if evidence.Hash(carried) != v.EnvelopeSHA256 {
		return nil, fmt.Errorf("carried signed checkpoint bytes differ")
	}
	// Identical retries return their original receipt. A receipt documents the
	// past reconciliation; it cannot authorize release of subsequently changed
	// metadata. Release must independently recheck the target cohort.
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT receipt FROM recovery_evidence_receipts WHERE recovery_id=$1 AND workspace_id=$2 AND checkpoint_hash=$3", rid, ws, v.EnvelopeSHA256).Scan(&raw)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if err == pgx.ErrNoRows {
		if _, err = tx.Exec(ctx, "SELECT id FROM workspaces WHERE id=$1 FOR UPDATE", ws); err != nil {
			return nil, err
		}
		target, err := inspectRecoveryTargetTx(ctx, tx, v.Payload)
		if err != nil {
			return nil, err
		}
		if target.DatabaseSchema != dbschema.Current {
			return nil, fmt.Errorf("recovery evidence application requires schema %03d", dbschema.Current)
		}
		plan, err := evidence.BuildPlan(v, target)
		if err != nil {
			return nil, err
		}
		if !plan.Compatible {
			return nil, fmt.Errorf("recovery reconciliation blocked: %s", strings.Join(plan.Blockers, ", "))
		}
		if err = requireRepresentedRecoveryControlJSON(ctx, tx, ws); err != nil {
			return nil, err
		}
		// SQL independently rechecks exact controls, sequence prefixes and locked
		// snapshot/batch cohorts before any retained evidence can be committed.
		if err = tx.QueryRow(ctx, "SELECT apply_recovery_evidence($1,$2,$3,$4)", ws, accessID, v.EnvelopeSHA256, reason).Scan(&raw); err != nil {
			return nil, err
		}
	}
	var receipt Object
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return nil, err
	}
	return receipt, tx.Commit(ctx)
}

// The existing SQL importer replaces a versioned control's entire JSON body
// with its signed projection. That contract cannot preserve additional original
// keys. Refuse before any import/compaction, rather than erase keys and discover
// the loss during a later original-row review. A new preservation contract needs
// its own SQL/trigger migration and qualification; this guard grants none.
func requireRepresentedRecoveryControlJSON(ctx context.Context, tx pgx.Tx, workspace string) error {
	for _, section := range []string{"policies", "holds", "runs"} {
		table := map[string]string{"policies": "retention_policies", "holds": "retention_holds", "runs": "retention_runs"}[section]
		var unrepresented bool
		query := `SELECT EXISTS(SELECT 1 FROM public.` + pgx.Identifier{table}.Sanitize() + ` t
 CROSS JOIN LATERAL jsonb_object_keys(t.data) AS original_key(name)
 WHERE t.workspace_id=$1 AND NOT(original_key.name=ANY($2::text[])))`
		if err := tx.QueryRow(ctx, query, workspace, evidence.Fields[section]).Scan(&unrepresented); err != nil {
			return err
		}
		if unrepresented {
			return fmt.Errorf("unrepresented original retention JSON in %s; preserve complete originals and commission a compatible recovery contract", table)
		}
	}
	return nil
}
