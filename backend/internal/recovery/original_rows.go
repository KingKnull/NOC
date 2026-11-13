package recovery

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const OriginalRowsScope = "complete_original_rows_after_exact_recovery_transformations"

// Every unspecified column and JSON field survives these exact transformations.
// $1 is the physical quarantine clock, never a caller-supplied approximation.
const ExpectedWorkspacesSQL = `SELECT raw FROM (SELECT (CASE WHEN t.state='active' THEN to_jsonb(t)||jsonb_build_object('state','suspended','version',t.version+1,'updated_at',$1::timestamptz,'state_reason','Recovery quarantine') ELSE to_jsonb(t) END)::text AS raw FROM public.workspaces t) AS expected ORDER BY raw COLLATE "C"`
const ExpectedCredentialsSQL = `SELECT raw FROM (SELECT (to_jsonb(t)||jsonb_build_object('active',false))::text AS raw FROM public.connector_credentials t) AS expected ORDER BY raw COLLATE "C"`
const ExpectedMembershipsSQL = `SELECT raw FROM (SELECT (to_jsonb(t)||jsonb_build_object('active',t.active AND u.active,'sites',CASE WHEN t.active AND u.active THEN coalesce((SELECT jsonb_agg(value ORDER BY value::text COLLATE "C") FROM jsonb_array_elements(t.sites)), '[]'::jsonb) ELSE t.sites END))::text AS raw FROM public.memberships t JOIN public.users u ON u.id=t.user_id) AS expected ORDER BY raw COLLATE "C"`
const ExpectedJobsSQL = `SELECT raw FROM (SELECT (CASE WHEN t.state='done' THEN to_jsonb(t) ELSE to_jsonb(t)||jsonb_build_object('state','pending','owner','','lease_until',NULL,'generation',t.generation+1) END)::text AS raw FROM public.jobs t) AS expected ORDER BY raw COLLATE "C"`
const ExpectedNotificationsSQL = `SELECT raw FROM (SELECT (CASE WHEN t.data->>'state' IN ('pending','retry','dispatching','suppressed','gateway_accepted','dead_letter') THEN to_jsonb(t)||jsonb_build_object('version',t.version+1,'data',t.data||jsonb_build_object('state','cancelled','owner','','lease_until','','generation',coalesce((t.data->>'generation')::bigint,0)+1,'version',t.version+1,'updated_at',($1::jsonb)->'started_at','recovery_cancelled',true)) ELSE to_jsonb(t) END)::text AS raw FROM public.notifications t) AS expected ORDER BY raw COLLATE "C"`

// $1..$7 are read from the actual physical quarantine gate and checked receipt.
const ExpectedGateSQL = `SELECT raw FROM (SELECT (to_jsonb(t)||jsonb_build_object('state','quarantined','recovery_id',$1::uuid,'installation_id',$2::uuid,'workspace_id',$3::uuid,'checkpoint_hash',$4::text,'reason',$5::text,'started_at',$6::timestamptz,'receipt',$7::jsonb))::text AS raw FROM public.installation_recovery t) AS expected ORDER BY raw COLLATE "C"`

type RetainedPrefix struct {
	Name    string `json:"name"`
	Rows    int64  `json:"rows"`
	Through string `json:"through"`
}
type OriginalRowsCheck struct {
	Scope            string           `json:"scope"`
	Reference        RestoreCheck     `json:"reference"`
	Tables           int              `json:"tables"`
	OriginalRows     int64            `json:"original_rows"`
	Prefixes         []RetainedPrefix `json:"prefixes"`
	ContentVerified  bool             `json:"content_verified"`
	ReleaseSupported bool             `json:"release_supported"`
}

func prefixTable(name string) bool {
	switch name {
	case "audit_records", "workspace_lifecycle", "recovery_access_receipts", "recovery_evidence_receipts":
		return true
	}
	return false
}
func (s OriginalRowsCheck) MatchesBackup(b VerifiedBackup) error {
	if s.Scope != OriginalRowsScope || !s.ContentVerified || s.ReleaseSupported || s.Tables < 1 || s.Tables > MaxTables || s.OriginalRows < 0 || s.OriginalRows > MaxRows {
		return fmt.Errorf("invalid complete original-row preservation assertion")
	}
	if err := s.Reference.MatchesBackup(b); err != nil {
		return err
	}
	source, err := b.Authenticated()
	if err != nil {
		return err
	}
	if s.Tables != len(source.Data.Tables) || s.Reference.Tables != s.Tables {
		return fmt.Errorf("original-row table census differs")
	}
	var count int64
	n := 0
	for _, table := range source.Data.Tables {
		count += table.Rows
		if !prefixTable(table.Name) {
			continue
		}
		if n >= len(s.Prefixes) {
			return fmt.Errorf("complete original retained-prefix census required")
		}
		p := s.Prefixes[n]
		n++
		if p.Name != table.Name || p.Rows != table.Rows || (p.Rows == 0 && p.Through != "") || (p.Rows > 0 && !validClock(p.Through)) {
			return fmt.Errorf("original retained-prefix binding differs")
		}
	}
	if n != len(s.Prefixes) || count != s.OriginalRows {
		return fmt.Errorf("original retained-prefix/row census differs")
	}
	return nil
}

// FingerprintRows uses the same table domain, C ordering, raw PostgreSQL JSON
// and length framing as the independently signed complete backup fingerprint.
func FingerprintRows(ctx context.Context, tx pgx.Tx, name, query string, args ...any) (TableProof, error) {
	var out TableProof
	if !tableName.MatchString(name) {
		return out, fmt.Errorf("invalid original-row table name")
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	h := newRowHasher(name)
	for rows.Next() {
		var row string
		if err = rows.Scan(&row); err != nil {
			return out, err
		}
		if err = h.add(row); err != nil {
			return out, err
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	return TableProof{Name: name, Rows: h.rows, SHA256: hex.EncodeToString(h.sum.Sum(nil))}, nil
}

// InspectOriginalRows authenticates the complete actual reference and current
// fingerprints inside these exact read-only snapshots. Public asserted checks
// or a different earlier transaction cannot substitute for actual inspection.
func InspectOriginalRows(ctx context.Context, referenceTx, currentTx pgx.Tx, b VerifiedBackup, gateArgs []any) (OriginalRowsCheck, DatabaseProof, error) {
	var empty OriginalRowsCheck
	var data DatabaseProof
	if _, err := b.Authenticated(); err != nil {
		return empty, data, err
	}
	var readOnly, isolation, db, cluster string
	if err := currentTx.QueryRow(ctx, "SHOW transaction_read_only").Scan(&readOnly); err != nil {
		return empty, data, err
	}
	if err := currentTx.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolation); err != nil {
		return empty, data, err
	}
	if readOnly != "on" || (isolation != "repeatable read" && isolation != "serializable") {
		return empty, data, fmt.Errorf("original-row review requires read-only repeatable snapshots")
	}
	if err := BackupIdentity(ctx, currentTx); err != nil {
		return empty, data, err
	}
	if err := currentTx.QueryRow(ctx, "SELECT current_database(),system_identifier::text FROM pg_control_system()").Scan(&db, &cluster); err != nil {
		return empty, data, err
	}
	reference, err := InspectRestoredBackupTx(ctx, referenceTx, b)
	if err != nil {
		return empty, data, err
	}
	if reference.TargetDatabase == db && reference.TargetClusterID == cluster {
		return empty, data, fmt.Errorf("separate isolated original reference database required")
	}
	data, err = FingerprintDatabase(ctx, currentTx)
	if err != nil {
		return empty, data, err
	}
	check, err := verifyOriginalRows(ctx, referenceTx, currentTx, b, reference, data, gateArgs)
	return check, data, err
}

func verifyOriginalRows(ctx context.Context, referenceTx, currentTx pgx.Tx, b VerifiedBackup, reference RestoreCheck, current DatabaseProof, gateArgs []any) (OriginalRowsCheck, error) {
	var out OriginalRowsCheck
	if err := reference.MatchesBackup(b); err != nil {
		return out, err
	}
	source, err := b.Authenticated()
	if err != nil {
		return out, err
	}
	if err = current.Validate(); err != nil {
		return out, err
	}
	if source.Data.SchemaSHA256 != current.SchemaSHA256 || len(source.Data.Tables) != len(current.Tables) || len(gateArgs) != 7 {
		return out, fmt.Errorf("complete original/current schema, table census and physical gate required")
	}
	stamp, ok := gateArgs[5].(time.Time)
	if !ok || stamp.IsZero() {
		return out, fmt.Errorf("physical quarantine clock required")
	}
	out = OriginalRowsCheck{Scope: OriginalRowsScope, Reference: reference, Tables: len(source.Data.Tables), Prefixes: []RetainedPrefix{}, ContentVerified: true}
	for n, old := range source.Data.Tables {
		now := current.Tables[n]
		if old.Name != now.Name {
			return OriginalRowsCheck{}, fmt.Errorf("original/current table census differs")
		}
		out.OriginalRows += old.Rows
		expected := old
		var query string
		var args []any
		switch old.Name {
		case "sessions", "oidc_states":
			expected = TableProof{Name: old.Name, Rows: 0, SHA256: hex.EncodeToString(newRowHasher(old.Name).sum.Sum(nil))}
		case "workspaces":
			query, args = ExpectedWorkspacesSQL, []any{stamp}
		case "connector_credentials":
			query = ExpectedCredentialsSQL
		case "memberships":
			query = ExpectedMembershipsSQL
		case "jobs":
			query = ExpectedJobsSQL
		case "notifications":
			query, args = ExpectedNotificationsSQL, []any{gateArgs[6]}
		case "installation_recovery":
			query, args = ExpectedGateSQL, gateArgs
		}
		if query != "" {
			expected, err = FingerprintRows(ctx, referenceTx, old.Name, query, args...)
			if err != nil {
				return OriginalRowsCheck{}, err
			}
			if expected.Rows != old.Rows {
				return OriginalRowsCheck{}, fmt.Errorf("original transformation lost rows from %s", old.Name)
			}
		}
		if prefixTable(old.Name) {
			prefix := RetainedPrefix{Name: old.Name, Rows: old.Rows}
			if old.Rows > 0 {
				var through time.Time
				q := `SELECT max(created_at) FROM ` + pgx.Identifier{"public", old.Name}.Sanitize()
				if err = referenceTx.QueryRow(ctx, q).Scan(&through); err != nil {
					return OriginalRowsCheck{}, err
				}
				prefix.Through = through.UTC().Format(time.RFC3339Nano)
				q = `SELECT to_jsonb(t)::text FROM ` + pgx.Identifier{"public", old.Name}.Sanitize() + ` t WHERE t.created_at<=$1 ORDER BY to_jsonb(t)::text COLLATE "C"`
				now, err = FingerprintRows(ctx, currentTx, old.Name, q, through)
				if err != nil {
					return OriginalRowsCheck{}, err
				}
			} else {
				now = expected
			}
			out.Prefixes = append(out.Prefixes, prefix)
		}
		if expected != now {
			return OriginalRowsCheck{}, fmt.Errorf("original rows/content differ after recovery for %s", old.Name)
		}
	}
	return out, out.MatchesBackup(b)
}
