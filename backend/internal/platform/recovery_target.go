package platform

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// InspectRecoveryTarget is commissioning-only, read-only repeatable-read. It
// returns positive metadata for exact replay/access review, never payloads/tokens.
func InspectRecoveryTarget(ctx context.Context, dsn string, source evidence.Payload) (evidence.Target, error) {
	var out evidence.Target
	if err := source.Validate(); err != nil {
		return out, err
	}
	workspace := source.Workspace.ID
	if !validID.MatchString(workspace) {
		return out, fmt.Errorf("invalid recovery workspace")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return out, err
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	out, err = inspectRecoveryTargetTx(ctx, tx, source)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func inspectRecoveryTargetTx(ctx context.Context, tx pgx.Tx, source evidence.Payload) (evidence.Target, error) {
	var out evidence.Target
	var err error
	workspace := source.Workspace.ID
	var owner bool
	if err = tx.QueryRow(ctx, "SELECT pg_has_role(current_user,relowner,'MEMBER') FROM pg_class WHERE oid='public.workspaces'::regclass").Scan(&owner); err != nil {
		return out, err
	}
	if !owner {
		return out, fmt.Errorf("recovery inspection requires the trusted database-owner identity")
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", workspace); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&out.InstallationID); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, "SELECT max(version) FROM schema_migrations").Scan(&out.DatabaseSchema); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, "SELECT state FROM workspaces WHERE id=$1", workspace).Scan(&out.WorkspaceState); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT CASE WHEN w.state='suspended' AND w.state_reason='Recovery quarantine' AND EXISTS(
 SELECT 1 FROM workspace_lifecycle l WHERE l.workspace_id=w.id AND l.version=w.version AND l.previous_state='active' AND l.next_state='suspended' AND l.reason='Recovery quarantine') THEN w.version-1 ELSE w.version END,
 CASE WHEN w.state='suspended' AND w.state_reason='Recovery quarantine' AND EXISTS(
 SELECT 1 FROM workspace_lifecycle l WHERE l.workspace_id=w.id AND l.version=w.version AND l.previous_state='active' AND l.next_state='suspended' AND l.reason='Recovery quarantine') THEN 'active' ELSE w.state END
 FROM workspaces w WHERE w.id=$1`, workspace).Scan(&out.BeforeRecoveryVersion, &out.BeforeRecoveryState); err != nil {
		return out, err
	}
	out.WorkspaceID = workspace
	if err = tx.QueryRow(ctx, "SELECT coalesce((SELECT cursor FROM ui_cursors WHERE workspace_id=$1),0)", workspace).Scan(&out.Cursor); err != nil {
		return out, err
	}
	out.Members = []evidence.Member{}
	out.Credentials = []evidence.Credential{}
	out.Batches = []evidence.Batch{}
	out.Targets = map[string][]string{}
	active := "u.active"
	if out.DatabaseSchema >= 19 {
		active = "(u.active AND m.active)"
	}
	rows, err := tx.Query(ctx, "SELECT u.id,u.issuer,u.subject,"+active+",m.role,m.sites FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 ORDER BY u.id LIMIT 20001", workspace)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var m evidence.Member
		var issuer, subject string
		if err = rows.Scan(&m.UserID, &issuer, &subject, &m.Active, &m.Role, &m.Sites); err != nil {
			rows.Close()
			return out, err
		}
		m.IdentityHash = evidence.IdentityHash(issuer, subject)
		if m.Sites == nil {
			m.Sites = []string{}
		}
		out.Members = append(out.Members, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Members) > evidence.MaxRecords {
		return out, fmt.Errorf("recovery membership budget exceeded")
	}
	rows, err = tx.Query(ctx, "SELECT connector_id,active FROM connector_credentials WHERE workspace_id=$1 ORDER BY connector_id LIMIT 20001", workspace)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c evidence.Credential
		if err = rows.Scan(&c.ConnectorID, &c.Active); err != nil {
			rows.Close()
			return out, err
		}
		out.Credentials = append(out.Credentials, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Credentials) > evidence.MaxRecords {
		return out, fmt.Errorf("recovery credential budget exceeded")
	}
	scoped := &Tx{sql: tx, WS: workspace}
	if out.DatabaseSchema >= 31 {
		out.TopologyConnectors, err = scoped.readTopologyGovernance(ctx)
		if err != nil {
			return out, err
		}
		out.TopologyObservers, err = readRecoveryTopologyObservers(ctx, tx, workspace, source, out.TopologyConnectors)
		if err != nil {
			return out, err
		}
	}
	for _, table := range []string{"retention_policies", "retention_holds", "retention_runs", "retention_entries", "deletion_ledger"} {
		rs, err := scoped.retentionRows(ctx, table, evidence.MaxRecords+1, 0, "")
		if err != nil {
			return out, err
		}
		if len(rs) > evidence.MaxRecords {
			return out, fmt.Errorf("recovery control budget exceeded")
		}
		projected := []evidence.Record{}
		section := map[string]string{"retention_policies": "policies", "retention_holds": "holds", "retention_runs": "runs", "retention_entries": "history", "deletion_ledger": "ledger"}[table]
		for _, r := range rs {
			projected = append(projected, evidence.Project(section, evidence.Record(r)))
		}
		switch table {
		case "retention_policies":
			out.Policies = projected
		case "retention_holds":
			out.Holds = projected
		case "retention_runs":
			out.Runs = projected
		case "retention_entries":
			out.History = projected
		case "deletion_ledger":
			out.Ledger = projected
		}
	}
	proof, err := evidence.DeletedBatches(source)
	if err != nil {
		return out, err
	}
	requested := []Object{}
	for _, b := range proof {
		requested = append(requested, Object{"snapshot_id": b.SnapshotID, "batch_index": b.Index})
	}
	rows, err = tx.Query(ctx, `SELECT b.snapshot_id,b.connector_id,b.batch_index,b.payload_hash,coalesce(b.original_item_count,jsonb_array_length(b.items)),coalesce(b.cleanup_run_id::text,'') FROM inventory_batches b JOIN jsonb_to_recordset($2::jsonb) AS wanted(snapshot_id uuid,batch_index integer) ON b.snapshot_id=wanted.snapshot_id AND b.batch_index=wanted.batch_index WHERE b.workspace_id=$1 ORDER BY b.snapshot_id,b.batch_index`, workspace, Marshal(requested))
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var b evidence.Batch
		if err = rows.Scan(&b.SnapshotID, &b.ConnectorID, &b.Index, &b.PayloadHash, &b.ItemCount, &b.CompactedRunID); err != nil {
			rows.Close()
			return out, err
		}
		out.Batches = append(out.Batches, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for kind, table := range map[string]string{"asset": "assets", "incident": "incidents", "problem": "problems", "inventory_snapshot": "inventory_snapshots"} {
		requested := []string{}
		for _, h := range source.Holds {
			if evidence.Text(h, "target_kind") == kind && evidence.Text(h, "state") != "released" {
				requested = append(requested, evidence.Text(h, "target_id"))
			}
		}
		ids := []string{}
		rows, err = tx.Query(ctx, "SELECT id FROM "+table+" WHERE workspace_id=$1 AND id=ANY($2::uuid[]) ORDER BY id", workspace, requested)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return out, err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		out.Targets[kind] = ids
	}
	// Match the same bounded artifact representation used by signature checks.
	if raw, err := json.Marshal(out); err != nil || len(raw) > evidence.MaxBytes {
		return out, fmt.Errorf("complete recovery metadata exceeds artifact bound")
	}
	return out, nil
}
