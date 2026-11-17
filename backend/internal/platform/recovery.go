package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/evidence"
)

var ErrRecoveryQuarantined = errors.New("installation is quarantined for recovery")

func recoveryError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "55000" {
		return ErrRecoveryQuarantined
	}
	return err
}

// RecoveryReady checks the persistent installation fence. A missing row is a
// failure; startup and request handlers must never infer normal operation.
func (s *Store) RecoveryReady(ctx context.Context) error {
	if s.Pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.mem.RecoveryQuarantined {
			return ErrRecoveryQuarantined
		}
		return nil // The domain harness is never an application runtime fallback.
	}
	var state string
	if err := s.Pool.QueryRow(ctx, "SELECT state FROM installation_recovery WHERE singleton").Scan(&state); err != nil {
		return err
	}
	if state != "normal" {
		return ErrRecoveryQuarantined
	}
	return nil
}

func verifiedRecovery(v evidence.Verified) error {
	if _, err := v.AuthenticatedCheckpoint(); err != nil {
		return err
	}
	// AuthenticatedCheckpoint rechecks the original signature, payload digest and
	// exported metadata. Validation needs no fabricated recovery target census.
	return v.Payload.Validate()
}

// QuarantineRecovery atomically fences an entire isolated restored installation.
// It is a separate durable phase: a later reconciliation failure retains it.
func QuarantineRecovery(ctx context.Context, dsn string, v evidence.Verified, reason string) (Object, error) {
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
	var raw []byte
	err = conn.QueryRow(ctx, "SELECT quarantine_installation($1,$2,$3,$4)", v.Payload.InstallationID, v.Payload.Workspace.ID, v.EnvelopeSHA256, reason).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var receipt Object
	err = json.Unmarshal(raw, &receipt)
	return receipt, err
}

// ReconcileRecoveryAccess checks current target metadata and applies only
// restrictive membership actions in one transaction. It carries the verified
// source/proposed deletion actions as retained evidence, without claiming that
// compaction/holds/ledger reconciliation is complete or authorizing release.
func ReconcileRecoveryAccess(ctx context.Context, dsn string, v evidence.Verified, reason string) (Object, error) {
	return reconcileRecoveryAccess(ctx, dsn, v, reason, nil)
}

func reconcileRecoveryAccess(ctx context.Context, dsn string, v evidence.Verified, reason string, physicalReceipt json.RawMessage) (Object, error) {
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
	var state, rid, installation, initialWorkspace, initialHash string
	if err = tx.QueryRow(ctx, "SELECT state,coalesce(recovery_id::text,''),coalesce(installation_id::text,''),coalesce(workspace_id::text,''),coalesce(checkpoint_hash,'') FROM installation_recovery WHERE singleton FOR UPDATE").Scan(&state, &rid, &installation, &initialWorkspace, &initialHash); err != nil {
		return nil, err
	}
	if state != "quarantined" || installation != v.Payload.InstallationID {
		return nil, fmt.Errorf("matching durable recovery quarantine required")
	}
	if err = requirePhysicalRecoveryReceipt(ctx, tx, physicalReceipt, v); err != nil {
		return nil, err
	}
	ws := v.Payload.Workspace.ID
	if ws == initialWorkspace && initialHash != v.EnvelopeSHA256 {
		return nil, fmt.Errorf("initial workspace checkpoint differs from quarantine binding")
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
		return nil, err
	}
	var previousHash string
	var previous []byte
	err = tx.QueryRow(ctx, "SELECT checkpoint_hash,receipt FROM recovery_access_receipts WHERE recovery_id=$1 AND workspace_id=$2", rid, ws).Scan(&previousHash, &previous)
	if err == nil {
		if previousHash != v.EnvelopeSHA256 {
			return nil, fmt.Errorf("workspace recovery already bound to different checkpoint")
		}
		var receipt Object
		if err = json.Unmarshal(previous, &receipt); err != nil {
			return nil, err
		}
		return receipt, tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}
	// Normal application commits are excluded by the installation fence. These
	// locks also serialize enrollment/commissioning paths in this workspace.
	if _, err = tx.Exec(ctx, "SELECT id FROM workspaces WHERE id=$1 FOR UPDATE", ws); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "SELECT u.id FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 ORDER BY u.id FOR UPDATE OF u,m", ws); err != nil {
		return nil, err
	}
	target, err := inspectRecoveryTargetTx(ctx, tx, v.Payload)
	if err != nil {
		return nil, err
	}
	if target.DatabaseSchema != dbschema.Current {
		return nil, fmt.Errorf("recovery access application requires schema %03d", dbschema.Current)
	}
	plan, err := evidence.BuildPlan(v, target)
	if err != nil {
		return nil, err
	}
	if !plan.Compatible {
		return nil, fmt.Errorf("recovery reconciliation blocked: %s", strings.Join(plan.Blockers, ", "))
	}
	revoked, restricted := 0, 0
	for _, action := range plan.Actions {
		switch action.Kind {
		case "revoke_membership":
			if _, err = tx.Exec(ctx, "UPDATE memberships SET active=false WHERE workspace_id=$1 AND user_id=$2", ws, action.ID); err != nil {
				return nil, err
			}
			revoked++
		case "restrict_membership":
			if _, err = tx.Exec(ctx, "UPDATE memberships SET role=$3,sites=$4 WHERE workspace_id=$1 AND user_id=$2", ws, action.ID, action.Role, Marshal(action.SiteScope)); err != nil {
				return nil, err
			}
			restricted++
		}
	}
	// Revoke again in the reconciliation transaction; no restored sessions,
	// sign-in state or credentials may survive either recovery phase.
	if _, err = tx.Exec(ctx, "DELETE FROM sessions"); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM oidc_states"); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "UPDATE connector_credentials SET active=false WHERE active"); err != nil {
		return nil, err
	}
	var stamp time.Time
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&stamp); err != nil {
		return nil, err
	}
	id := ID()
	checkpoint, err := v.AuthenticatedCheckpoint()
	if err != nil {
		return nil, err
	}
	receipt := Object{"schema_version": 1, "id": id, "state": "access_reconciled", "recovery_id": rid, "installation_id": installation, "workspace_id": ws, "checkpoint_hash": v.EnvelopeSHA256, "payload_hash": v.PayloadSHA256, "memberships_revoked": revoked, "memberships_restricted": restricted, "target_cursor": target.Cursor, "created_at": Stamp(stamp), "reason": reason, "release_supported": false, "evidence_reconciled": false}
	if _, err = tx.Exec(ctx, "INSERT INTO recovery_access_receipts(workspace_id,id,recovery_id,checkpoint_hash,payload_hash,checkpoint,source,plan,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", ws, id, rid, v.EnvelopeSHA256, v.PayloadSHA256, checkpoint, Marshal(v), Marshal(plan), Marshal(receipt)); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,current_user,'recovery.access_reconciled',$3,$4)", ws, ID(), id, Marshal(receipt)); err != nil {
		return nil, err
	}
	return receipt, tx.Commit(ctx)
}
