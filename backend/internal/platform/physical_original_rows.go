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

// physicalOriginalRows compares complete raw reference rows, including fields
// absent from the metadata projection. The caller must authenticate and freshly
// inspect the physical reference in this same read-only snapshot first. This is
// deliberately separate from the logical current-content transformation rules.
func physicalOriginalRows(ctx context.Context, reference, target pgx.Tx, original recovery.DatabaseProof, checkpoints map[string]evidence.Verified, gateArgs []any) (recovery.DatabaseProof, error) {
	var empty recovery.DatabaseProof
	if len(gateArgs) != 7 {
		return empty, fmt.Errorf("complete physical gate required")
	}
	for _, n := range []int{0, 1, 2, 3, 4} {
		if _, ok := gateArgs[n].(string); !ok {
			return empty, fmt.Errorf("invalid physical gate identity")
		}
	}
	for _, tx := range []pgx.Tx{reference, target} {
		var readOnly, isolation string
		if err := tx.QueryRow(ctx, "SELECT current_setting('transaction_read_only'),current_setting('transaction_isolation')").Scan(&readOnly, &isolation); err != nil {
			return empty, err
		}
		if readOnly != "on" || isolation != "repeatable read" {
			return empty, fmt.Errorf("physical originals require read-only repeatable snapshots")
		}
		if err := recovery.BackupIdentity(ctx, tx); err != nil {
			return empty, err
		}
	}
	refData, err := recovery.FingerprintDatabase(ctx, reference)
	if err != nil {
		return empty, err
	}
	if !reflect.DeepEqual(refData, original) {
		return empty, fmt.Errorf("physical original reference content/schema changed")
	}
	var receipt Object
	raw, ok := gateArgs[6].([]byte)
	if !ok {
		return empty, fmt.Errorf("actual physical gate receipt bytes required")
	}
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return empty, err
	}
	for field, query := range map[string]string{
		"sessions_revoked":               "SELECT count(*) FROM sessions",
		"oidc_states_revoked":            "SELECT count(*) FROM oidc_states",
		"credentials_revoked":            "SELECT count(*) FROM connector_credentials WHERE active",
		"jobs_fenced":                    "SELECT count(*) FROM jobs WHERE state<>'done'",
		"notification_intents_cancelled": "SELECT count(*) FROM notifications WHERE data->>'state' IN ('pending','retry','dispatching','suppressed','gateway_accepted','dead_letter')",
		"workspaces":                     "SELECT count(*) FROM workspaces",
	} {
		var expected int64
		if err = reference.QueryRow(ctx, query).Scan(&expected); err != nil {
			return empty, err
		}
		actual, err := reviewCount(receipt, field, expected)
		if err != nil || actual != expected {
			return empty, fmt.Errorf("physical quarantine %s differs from original census", field)
		}
	}
	current, err := recovery.FingerprintDatabase(ctx, target)
	if err != nil {
		return empty, err
	}
	if original.SchemaSHA256 != current.SchemaSHA256 || len(original.Tables) != len(current.Tables) {
		return empty, fmt.Errorf("physical original/current schema or table census differs")
	}
	stamp, ok := gateArgs[5].(time.Time)
	if !ok || stamp.IsZero() {
		return empty, fmt.Errorf("actual physical quarantine clock required")
	}
	census, err := recovery.Census(ctx, reference)
	if err != nil {
		return empty, err
	}
	if len(census) != len(checkpoints) {
		return empty, fmt.Errorf("complete original/current checkpoint census required")
	}
	// Overlay only columns changed by the actual recovery functions. SQL merges
	// these deltas into to_jsonb(original), retaining every unspecified column.
	members, workspaces, payloads, receipts := []Object{}, []Object{}, []Object{}, []Object{}
	lifecycleCount := int64(0)
	for _, base := range census {
		v, exists := checkpoints[base.ID]
		if !exists {
			return empty, fmt.Errorf("missing original workspace checkpoint")
		}
		if _, err := v.AuthenticatedCheckpoint(); err != nil {
			return empty, err
		}
		baseline, err := inspectRecoveryTargetTx(ctx, reference, v.Payload)
		if err != nil {
			return empty, err
		}
		baseline.BeforeRecoveryVersion, baseline.BeforeRecoveryState = base.Version, base.State
		if base.State == "active" {
			baseline.WorkspaceState = "suspended"
		}
		// Quarantine disabled all credentials before the access plan was built.
		for i := range baseline.Credentials {
			baseline.Credentials[i].Active = false
		}
		plan, err := evidence.BuildPlan(v, baseline)
		if err != nil {
			return empty, err
		}
		if !plan.Compatible {
			return empty, fmt.Errorf("original physical baseline incompatible with current checkpoint: %v", plan.Blockers)
		}
		actual, err := inspectRecoveryTargetTx(ctx, target, v.Payload)
		if err != nil {
			return empty, err
		}
		a, e, err := reviewReceipts(ctx, target, base.ID, gateArgs[0].(string), v, stamp, time.Now(), actual.Cursor)
		if err != nil {
			return empty, err
		}
		var carriedPlan []byte
		if err = target.QueryRow(ctx, "SELECT plan FROM recovery_access_receipts WHERE workspace_id=$1 AND recovery_id=$2", base.ID, gateArgs[0]).Scan(&carriedPlan); err != nil {
			return empty, err
		}
		var applied evidence.Plan
		if err = evidence.Strict(carriedPlan, &applied); err != nil || !reflect.DeepEqual(applied, plan) {
			return empty, fmt.Errorf("applied access plan differs from exact original baseline")
		}
		for _, action := range plan.Actions {
			delta := Object{}
			switch action.Kind {
			case "revoke_membership":
				delta["active"] = false
			case "restrict_membership":
				delta["role"], delta["sites"] = action.Role, action.SiteScope
			default:
				continue
			}
			members = append(members, Object{"workspace_id": base.ID, "user_id": action.ID, "delta": delta})
		}
		now := base
		currentCensus, err := recovery.Census(ctx, target)
		if err != nil {
			return empty, err
		}
		found := false
		for _, w := range currentCensus {
			if w.ID == base.ID {
				now = w
				found = true
				break
			}
		}
		if !found {
			return empty, fmt.Errorf("original physical workspace missing")
		}
		version, changed, err := reviewWorkspaceBaseline(now, base, v.Payload.Workspace)
		if err != nil {
			return empty, err
		}
		delta := Object{}
		if base.State == "active" {
			lifecycleCount++
			delta = Object{"state": "suspended", "version": base.Version + 1, "updated_at": stamp, "state_reason": "Recovery quarantine"}
		}
		if changed {
			lifecycleCount++
			at, err := time.Parse(time.RFC3339Nano, Str(e, "created_at"))
			if err != nil {
				return empty, err
			}
			archive, floor := any(nil), any(nil)
			if now.ArchivedAt != "" {
				x, err := time.Parse(time.RFC3339Nano, now.ArchivedAt)
				if err != nil {
					return empty, err
				}
				archive = x
			}
			if now.RetentionUntil != "" {
				x, err := time.Parse(time.RFC3339Nano, now.RetentionUntil)
				if err != nil {
					return empty, err
				}
				floor = x
			}
			delta = Object{"state": now.State, "version": version, "updated_at": at, "state_reason": "Recovery retained evidence reconciliation", "archived_at": archive, "retention_until": floor}
		}
		workspaces = append(workspaces, Object{"id": base.ID, "delta": delta})
		if err = reviewLifecycle(ctx, target, now, base, version, changed); err != nil {
			return empty, err
		}
		if err = reviewAudit(ctx, target, base.ID, gateArgs[0].(string), gateArgs[3].(string), gateArgs[4].(string), a, e); err != nil {
			return empty, err
		}
		for _, query := range []string{ReviewControlsSQL, ReviewDeletionSQL} {
			var mismatch bool
			if err = target.QueryRow(ctx, query, base.ID, Marshal(v.Payload)).Scan(&mismatch); err != nil {
				return empty, err
			}
			if mismatch {
				return empty, fmt.Errorf("physical signed controls/deletion differ")
			}
		}
		if err = physicalReceiptImportCounts(ctx, reference, base.ID, v.Payload, e); err != nil {
			return empty, err
		}
		if err = physicalOriginalControlsCompatible(ctx, reference, base.ID, v.Payload); err != nil {
			return empty, err
		}
		payloads = append(payloads, Object{"workspace_id": base.ID, "payload": v.Payload})
		receipts = append(receipts, Object{"workspace_id": base.ID, "payload": v.Payload, "access": a, "evidence": e, "base": base, "target": now, "changed": changed})
	}
	if err = physicalRecoveryAppendRows(ctx, reference, target, original, receipts, gateArgs); err != nil {
		return empty, err
	}
	for i, old := range original.Tables {
		now := current.Tables[i]
		if old.Name != now.Name {
			return empty, fmt.Errorf("physical original table census differs")
		}
		expected := old
		query := ""
		args := []any{}
		switch old.Name {
		case "sessions", "oidc_states":
			query = "SELECT NULL::text WHERE false"
		case "connector_credentials":
			query = recovery.ExpectedCredentialsSQL
		case "connectors":
			query, args = physicalExpectedTopologyConnectorsSQL, []any{Marshal(receipts)}
		case "jobs":
			query = recovery.ExpectedJobsSQL
		case "notifications":
			query, args = recovery.ExpectedNotificationsSQL, []any{gateArgs[6]}
		case "installation_recovery":
			query, args = recovery.ExpectedGateSQL, gateArgs
		case "memberships":
			query = `SELECT (to_jsonb(t)||coalesce(x.delta,'{}'::jsonb))::text AS raw FROM public.memberships t LEFT JOIN jsonb_to_recordset($1::jsonb) x(workspace_id uuid,user_id uuid,delta jsonb) ON x.workspace_id=t.workspace_id AND x.user_id=t.user_id ORDER BY raw COLLATE "C"`
			args = []any{Marshal(members)}
		case "workspaces":
			query = `SELECT (to_jsonb(t)||x.delta
 ||CASE WHEN x.delta?'updated_at' THEN jsonb_build_object('updated_at',(x.delta->>'updated_at')::timestamptz) ELSE '{}'::jsonb END
 ||CASE WHEN x.delta?'archived_at' THEN jsonb_build_object('archived_at',(x.delta->>'archived_at')::timestamptz) ELSE '{}'::jsonb END
 ||CASE WHEN x.delta?'retention_until' THEN jsonb_build_object('retention_until',(x.delta->>'retention_until')::timestamptz) ELSE '{}'::jsonb END)::text AS raw FROM public.workspaces t JOIN jsonb_to_recordset($1::jsonb) x(id uuid,delta jsonb) ON x.id=t.id ORDER BY raw COLLATE "C"`
			args = []any{Marshal(workspaces)}
		case "inventory_batches":
			query, args = physicalExpectedBatchesSQL, []any{Marshal(payloads)}
		case "retention_policies", "retention_holds", "retention_runs", "retention_entries", "deletion_ledger":
			query, err = physicalExpectedControlsSQL(old.Name)
			if err != nil {
				return empty, err
			}
			args = []any{Marshal(payloads)}
		case "audit_records", "workspace_lifecycle", "recovery_access_receipts", "recovery_evidence_receipts":
			// Complete old rows are checked below; only the exact recovery cohort
			// may append. Additional rows cannot hide behind a retained prefix.
			if err = physicalRetainedPrefix(ctx, reference, target, old); err != nil {
				return empty, err
			}
			extra := int64(len(census))
			if old.Name == "audit_records" {
				extra *= 4
			}
			if old.Name == "workspace_lifecycle" {
				extra = lifecycleCount
			}
			if now.Rows != old.Rows+extra {
				return empty, fmt.Errorf("unexpected physical recovery append census for %s", old.Name)
			}
			continue
		}
		if query != "" {
			// PostgreSQL output aliases cannot be used inside COLLATE expressions.
			query = `SELECT raw FROM (` + strings.TrimSuffix(query, ` ORDER BY raw COLLATE "C"`) + `) expected ORDER BY raw COLLATE "C"`
			if old.Name == "sessions" || old.Name == "oidc_states" {
				query = `SELECT NULL::text WHERE false`
			}
			expected, err = recovery.FingerprintRows(ctx, reference, old.Name, query, args...)
			if err != nil {
				return empty, err
			}
		}
		if expected != now {
			return empty, fmt.Errorf("physical original rows/content differ for %s", old.Name)
		}
	}
	return current, nil
}

func physicalRecoveryAppendRows(ctx context.Context, reference, target pgx.Tx, original recovery.DatabaseProof, receipts []Object, gate []any) error {
	for _, table := range original.Tables {
		var shape string
		switch table.Name {
		case "audit_records":
			shape = `to_jsonb(t)=jsonb_build_object('workspace_id',t.workspace_id,'id',t.id,'actor',t.actor,'action',t.action,'resource_id',t.resource_id,'data',t.data,'created_at',t.created_at)
 AND EXISTS(SELECT 1 FROM jsonb_to_recordset($2::jsonb) x(workspace_id uuid,access jsonb,evidence jsonb) WHERE x.workspace_id=t.workspace_id AND (
 (t.actor='database.'||current_user AND t.action='recovery.quarantined' AND t.resource_id=$3 AND t.data=jsonb_build_object('recovery_id',$3::text,'checkpoint_hash',$4::text,'reason',$5::text) AND t.created_at=(SELECT stamp FROM quarantine_clock))
 OR (t.actor='database.'||current_user AND t.action='recovery.physical_admitted' AND t.resource_id=$3 AND t.data=($6::jsonb)->'physical_admission' AND t.created_at=(SELECT stamp FROM quarantine_clock))
 OR (t.actor=current_user AND t.action='recovery.access_reconciled' AND t.resource_id=x.access->>'id' AND t.data=x.access AND EXISTS(SELECT 1 FROM recovery_access_receipts a WHERE a.workspace_id=t.workspace_id AND a.recovery_id::text=$3 AND a.receipt=x.access AND a.created_at=t.created_at))
 OR (t.actor='database.'||current_user AND t.action='recovery.evidence_reconciled' AND t.resource_id=x.evidence->>'id' AND t.data=x.evidence AND EXISTS(SELECT 1 FROM recovery_evidence_receipts e WHERE e.workspace_id=t.workspace_id AND e.recovery_id::text=$3 AND e.receipt=x.evidence AND e.created_at=t.created_at))))`
		case "workspace_lifecycle":
			shape = `to_jsonb(t)=jsonb_build_object('workspace_id',t.workspace_id,'id',t.id,'version',t.version,'actor',t.actor,'previous_state',t.previous_state,'next_state',t.next_state,'reason',t.reason,'created_at',t.created_at)
 AND t.actor='database.'||current_user AND EXISTS(SELECT 1 FROM jsonb_to_recordset($2::jsonb) x(workspace_id uuid,base jsonb,target jsonb,evidence jsonb,changed boolean) WHERE x.workspace_id=t.workspace_id AND (
 (x.base->>'state'='active' AND t.version=(x.base->>'version')::bigint+1 AND t.previous_state='active' AND t.next_state='suspended' AND t.reason='Recovery quarantine' AND t.created_at=(SELECT stamp FROM quarantine_clock))
 OR (x.changed AND t.version=(x.target->>'version')::bigint AND t.previous_state=CASE WHEN x.base->>'state'='active' THEN 'suspended' ELSE x.base->>'state' END AND t.next_state=x.target->>'state' AND t.reason='Recovery retained evidence reconciliation' AND EXISTS(SELECT 1 FROM recovery_evidence_receipts e WHERE e.workspace_id=t.workspace_id AND e.recovery_id::text=$3 AND e.receipt=x.evidence AND e.created_at=t.created_at))))`
		case "recovery_access_receipts":
			shape = `to_jsonb(t)=jsonb_build_object('workspace_id',t.workspace_id,'id',t.id,'recovery_id',t.recovery_id,'checkpoint_hash',t.checkpoint_hash,'payload_hash',t.payload_hash,'checkpoint',t.checkpoint,'source',t.source,'plan',t.plan,'receipt',t.receipt,'created_at',t.created_at)
 AND t.recovery_id::text=$3 AND EXISTS(SELECT 1 FROM jsonb_to_recordset($2::jsonb) x(workspace_id uuid,access jsonb) WHERE x.workspace_id=t.workspace_id AND t.receipt=x.access)
 AND t.receipt-ARRAY['schema_version','id','state','recovery_id','installation_id','workspace_id','checkpoint_hash','payload_hash','memberships_revoked','memberships_restricted','target_cursor','created_at','reason','release_supported','evidence_reconciled']='{}'::jsonb`
		case "recovery_evidence_receipts":
			shape = `to_jsonb(t)=jsonb_build_object('workspace_id',t.workspace_id,'id',t.id,'access_id',t.access_id,'recovery_id',t.recovery_id,'checkpoint_hash',t.checkpoint_hash,'receipt',t.receipt,'created_at',t.created_at)
 AND t.recovery_id::text=$3 AND EXISTS(SELECT 1 FROM jsonb_to_recordset($2::jsonb) x(workspace_id uuid,evidence jsonb,target jsonb) WHERE x.workspace_id=t.workspace_id AND t.receipt=x.evidence AND (t.receipt->>'retention_until')::timestamptz IS NOT DISTINCT FROM NULLIF(x.target->>'retention_until','')::timestamptz)
 AND t.receipt-ARRAY['schema_version','id','state','workspace_id','recovery_id','access_id','checkpoint_hash','controls_imported','history_entries_imported','ledger_entries_imported','batches_replayed','items_compacted','batches_absent','batches_already_compacted','retention_until','created_at','reason','release_supported']
 -CASE WHEN EXISTS(SELECT 1 FROM jsonb_to_recordset($2::jsonb) x(workspace_id uuid,payload jsonb) WHERE x.workspace_id=t.workspace_id AND x.payload->>'schema_version'='2')
 THEN ARRAY['topology_connectors_updated','topology_profiles_imported','topology_history_entries_imported'] ELSE ARRAY[]::text[] END='{}'::jsonb`
		default:
			continue
		}
		var through *time.Time
		if table.Rows > 0 {
			var at time.Time
			if err := reference.QueryRow(ctx, "SELECT max(created_at) FROM public."+pgx.Identifier{table.Name}.Sanitize()).Scan(&at); err != nil {
				return err
			}
			through = &at
		}
		// DEFAULT now() is the transaction clock shared by relational audit,
		// lifecycle and receipt rows. JSON receipts and the gate use the later
		// clock_timestamp(), so comparing those clocks for equality is invalid.
		// Bind all placeholders even when a particular shape does not use them.
		query := `WITH parameters AS (SELECT $1::timestamptz cutoff,$2::jsonb cohort,$3::text rid,$4::text hash,$5::text reason,$6::jsonb gate,$7::timestamptz started)
 ,quarantine_clock AS (SELECT min(created_at) stamp FROM public.audit_records WHERE resource_id=$3 AND action IN ('recovery.quarantined','recovery.physical_admitted') HAVING min(created_at)=max(created_at))
 SELECT EXISTS(SELECT 1 FROM public.` + pgx.Identifier{table.Name}.Sanitize() + ` t WHERE ($1::timestamptz IS NULL OR t.created_at>$1) AND NOT coalesce((` + shape + `) AND t.created_at>=$7::timestamptz-interval '5 minutes' AND t.created_at<=clock_timestamp()+interval '5 minutes',false))`
		var mismatch bool
		if err := target.QueryRow(ctx, query, through, Marshal(receipts), gate[0], gate[3], gate[4], gate[6], gate[5]).Scan(&mismatch); err != nil {
			return err
		}
		if mismatch {
			return fmt.Errorf("physical recovery append linkage/unknown fields differ for %s", table.Name)
		}
	}
	return nil
}

func physicalOriginalControlsCompatible(ctx context.Context, reference pgx.Tx, ws string, p evidence.Payload) error {
	for section, records := range map[string][]evidence.Record{"policies": p.Policies, "holds": p.Holds, "runs": p.Runs} {
		table := map[string]string{"policies": "retention_policies", "holds": "retention_holds", "runs": "retention_runs"}[section]
		for _, r := range records {
			var raw []byte
			err := reference.QueryRow(ctx, "SELECT data FROM public."+pgx.Identifier{table}.Sanitize()+" WHERE workspace_id=$1 AND id=$2", ws, evidence.Text(r, "id")).Scan(&raw)
			if err == pgx.ErrNoRows {
				continue
			}
			if err != nil {
				return err
			}
			var old evidence.Record
			if err = json.Unmarshal(raw, &old); err != nil {
				return err
			}
			if state := evidence.Text(old, "state"); state == "released" || state == "executed" || state == "cancelled" {
				a, _ := evidence.Canonical(old)
				b, _ := evidence.Canonical(r)
				if string(a) != string(b) {
					return fmt.Errorf("original terminal physical control changed")
				}
			}
		}
	}
	return nil
}

const physicalExpectedBatchesSQL = `WITH proof AS (
 SELECT x.workspace_id,r.data run,s.data snapshot,b.data batch
 FROM jsonb_to_recordset($1::jsonb) x(workspace_id uuid,payload jsonb)
 CROSS JOIN LATERAL jsonb_array_elements(x.payload->'ledger') l(data)
 JOIN LATERAL jsonb_array_elements(x.payload->'runs') r(data) ON r.data->>'id'=l.data->>'run_id'
 CROSS JOIN LATERAL jsonb_array_elements(r.data->'manifest'->'snapshots') s(data)
 CROSS JOIN LATERAL jsonb_array_elements(s.data->'batches') b(data)
)
 SELECT (CASE WHEN p.run IS NOT NULL AND t.compacted_at IS NULL THEN to_jsonb(t)||jsonb_build_object(
 'items','[]'::jsonb,'original_item_count',jsonb_array_length(t.items),'cleanup_run_id',(p.run->>'id')::uuid,'compacted_at',(p.run->>'executed_at')::timestamptz)
 ELSE to_jsonb(t) END)::text AS raw FROM public.inventory_batches t LEFT JOIN proof p
 ON p.workspace_id=t.workspace_id AND p.snapshot->>'snapshot_id'=t.snapshot_id::text AND (p.batch->>'batch_index')::integer=t.batch_index ORDER BY raw COLLATE "C"`

func physicalExpectedControlsSQL(table string) (string, error) {
	section := map[string]string{"retention_policies": "policies", "retention_holds": "holds", "retention_runs": "runs", "retention_entries": "history", "deletion_ledger": "ledger"}[table]
	if section == "" {
		return "", fmt.Errorf("unsupported physical control table")
	}
	fields := `'workspace_id',x.workspace_id,'id',(r.data->>'id')::uuid,'data',r.data`
	delta := `jsonb_build_object('version',(r.data->>'version')::bigint,'data',t.data||r.data)`
	if section == "history" || section == "ledger" {
		fields += `,'sequence',(r.data->>'sequence')::bigint`
		delta = `'{}'::jsonb` // Original immutable history/ledger never change.
	} else {
		fields += `,'version',(r.data->>'version')::bigint`
	}
	switch section {
	case "holds":
		fields += `,'target_kind',r.data->>'target_kind','target_id',(r.data->>'target_id')::uuid`
	case "runs":
		fields += `,'policy_id',(r.data->>'policy_id')::uuid`
	case "ledger":
		fields += `,'run_id',(r.data->>'run_id')::uuid`
	}
	return `SELECT (CASE WHEN t.id IS NULL THEN jsonb_build_object(` + fields + `) ELSE to_jsonb(t)||` + delta + ` END)::text AS raw
 FROM jsonb_to_recordset($1::jsonb) x(workspace_id uuid,payload jsonb) CROSS JOIN LATERAL jsonb_array_elements(x.payload->'` + section + `') r(data)
 LEFT JOIN public.` + pgx.Identifier{table}.Sanitize() + ` t ON t.workspace_id=x.workspace_id AND t.id::text=r.data->>'id' ORDER BY raw COLLATE "C"`, nil
}

func physicalRetainedPrefix(ctx context.Context, reference, target pgx.Tx, original recovery.TableProof) error {
	if original.Rows == 0 {
		return nil
	}
	var through time.Time
	name := pgx.Identifier{"public", original.Name}.Sanitize()
	if err := reference.QueryRow(ctx, "SELECT max(created_at) FROM "+name).Scan(&through); err != nil {
		return err
	}
	proof, err := recovery.FingerprintRows(ctx, target, original.Name, `SELECT to_jsonb(t)::text AS raw FROM `+name+` t WHERE created_at<=$1 ORDER BY to_jsonb(t)::text COLLATE "C"`, through)
	if err != nil {
		return err
	}
	if proof != original {
		return fmt.Errorf("physical retained original prefix differs for %s", original.Name)
	}
	return nil
}

// Import counts come from original full storage and the signed checkpoint, not
// from the receipt's own assertion. No count-only preservation claim is made.
func physicalReceiptImportCounts(ctx context.Context, reference pgx.Tx, ws string, p evidence.Payload, receipt Object) error {
	counts := map[string]int64{"controls_imported": 0, "history_entries_imported": 0, "ledger_entries_imported": 0, "batches_replayed": 0, "batches_absent": 0, "batches_already_compacted": 0, "items_compacted": 0}
	if err := physicalTopologyImportCounts(ctx, reference, ws, p, receipt); err != nil {
		return err
	}
	for section, records := range map[string][]evidence.Record{"policies": p.Policies, "holds": p.Holds, "runs": p.Runs, "history": p.History, "ledger": p.Ledger} {
		table := map[string]string{"policies": "retention_policies", "holds": "retention_holds", "runs": "retention_runs", "history": "retention_entries", "ledger": "deletion_ledger"}[section]
		for _, r := range records {
			var raw []byte
			err := reference.QueryRow(ctx, "SELECT data FROM public."+pgx.Identifier{table}.Sanitize()+" WHERE workspace_id=$1 AND id=$2", ws, evidence.Text(r, "id")).Scan(&raw)
			changed := err == pgx.ErrNoRows
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if !changed {
				var old evidence.Record
				if err := json.Unmarshal(raw, &old); err != nil {
					return err
				}
				changed = evidence.Number(old, "version") < evidence.Number(r, "version")
			}
			if changed {
				field := "controls_imported"
				if section == "history" {
					field = "history_entries_imported"
				}
				if section == "ledger" {
					field = "ledger_entries_imported"
				}
				counts[field]++
			}
		}
	}
	batches, err := evidence.DeletedBatches(p)
	if err != nil {
		return err
	}
	for _, b := range batches {
		var compacted bool
		err := reference.QueryRow(ctx, "SELECT compacted_at IS NOT NULL FROM public.inventory_batches WHERE workspace_id=$1 AND snapshot_id=$2 AND batch_index=$3", ws, b.SnapshotID, b.Index).Scan(&compacted)
		switch {
		case err == pgx.ErrNoRows:
			counts["batches_absent"]++
		case err != nil:
			return err
		case compacted:
			counts["batches_already_compacted"]++
		default:
			counts["batches_replayed"]++
			counts["items_compacted"] += b.ItemCount
		}
	}
	for field, expected := range counts {
		n, err := reviewCount(receipt, field, expected)
		if err != nil || n != expected {
			return fmt.Errorf("physical evidence receipt %s differs from original baseline", field)
		}
	}
	return nil
}
