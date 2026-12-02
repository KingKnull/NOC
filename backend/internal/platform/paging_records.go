package platform

import (
	"context"
	"encoding/json"
	"math/big"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const pagingReadBatch = 64

// Control-plane sweeps remain atomic. Each SQL result is bounded and closed
// before callbacks perform further reads/writes on the same pgx transaction.
// where/params are private fixed-query fragments; tables still use tableOK.
func (t *Tx) pagingWalk(ctx context.Context, table, where string, params []any, visit func(Object) (bool, error)) error {
	if !tableOK(table) {
		return ErrNotFound
	}
	if t.sql == nil {
		rows, err := t.All(ctx, table)
		if err != nil {
			return err
		}
		for _, row := range rows {
			stop, err := visit(row)
			if err != nil || stop {
				return err
			}
		}
		return nil
	}
	cursor := ""
	for {
		args := append([]any{t.WS}, params...)
		query := "SELECT r.id::text,r.data FROM " + table + " r WHERE r.workspace_id=$1 " + where
		if cursor != "" {
			args = append(args, cursor)
			query += " AND r.id>$" + pagingParam(len(args)) + "::uuid"
		}
		query += " ORDER BY r.id LIMIT 64"
		rows, err := t.sql.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		type item struct {
			id  string
			row Object
		}
		page := make([]item, 0, pagingReadBatch)
		for rows.Next() {
			var id string
			var raw []byte
			var row Object
			if err = rows.Scan(&id, &raw); err == nil {
				err = json.Unmarshal(raw, &row)
			}
			if err != nil {
				rows.Close()
				return err
			}
			page = append(page, item{id, row})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, item := range page {
			stop, err := visit(item.row)
			if err != nil || stop {
				return err
			}
		}
		if len(page) < pagingReadBatch {
			return nil
		}
		cursor = page[len(page)-1].id
	}
}

func pagingParam(n int) string { return strconv.Itoa(n) }

// Match Str's non-string/missing behavior for persisted metadata fields.
func pagingSQLString(document, field string) string {
	return "coalesce(CASE WHEN jsonb_typeof((" + document + ")->'" + field + "')='string' THEN (" + document + ")->>'" + field + "' END,'')"
}

func (t *Tx) pagingPolicies(ctx context.Context, alert Object) ([]Object, error) {
	if !severityValid(Str(alert, "source_severity")) {
		return nil, nil
	}
	selected := []Object{}
	exact, global := 0, 0
	where := " AND r.data->>'state'='active' AND " + pagingSQLString("r.data->'definition'", "connector_id") + "=$2 AND " + pagingSQLString("r.data->'definition'", "condition_key") + "=$3 AND " + pagingSQLString("r.data->'definition'", "site") + " IN ('',$4)"
	err := t.pagingWalk(ctx, "policies", where, []any{Str(alert, "connector_id"), Str(alert, "condition_key"), Str(alert, "site")}, func(policy Object) (bool, error) {
		def := policyDefinition(policy)
		if !policyEffective(policy, t.now) || !policyMatches(def, alert) {
			return false, nil
		}
		if Str(def, "site") == "" {
			if global < 2 {
				selected = append(selected, policy)
			}
			global++
		} else {
			if exact < 2 {
				selected = append(selected, policy)
			}
			exact++
		}
		return exact > 1, nil
	})
	return selected, err
}

func (t *Tx) pagingMaintenance(ctx context.Context, alert Object) (string, error) {
	if eventSignalKind(Str(alert, "signal_kind")) == "security" {
		return "", nil
	}
	id := ""
	where := " AND " + pagingSQLString("r.data", "asset_id") + "=$2"
	err := t.pagingWalk(ctx, "maintenance", where, []any{Str(alert, "asset_id")}, func(window Object) (bool, error) {
		if Str(window, "asset_id") == Str(alert, "asset_id") && maintenanceActive(window, t.now) {
			id = Str(window, "id")
			return true, nil
		}
		return false, nil
	})
	return id, err
}

// Canonical application UUIDs use the synchronized native index. Preserve the
// old Str comparison for malformed legacy identifiers instead of rewriting them.
func pagingAlertReference(alias, alertID string) string {
	if validID.MatchString(alertID) {
		return " AND " + alias + ".alert_id=$2::uuid"
	}
	return " AND " + pagingSQLString(alias+".data", "alert_id") + "=$2"
}

func (t *Tx) pagingNoticeExists(ctx context.Context, alertID string) (bool, error) {
	if t.sql != nil {
		var exists bool
		err := t.sql.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM notifications r WHERE r.workspace_id=$1 "+pagingAlertReference("r", alertID)+")", t.WS, alertID).Scan(&exists)
		return exists, err
	}
	rows, err := t.All(ctx, "notifications")
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if Str(row, "alert_id") == alertID {
			return true, nil
		}
	}
	return false, nil
}

func (t *Tx) pagingAlertNotices(ctx context.Context, alertID string, visit func(Object) (bool, error)) error {
	where := pagingAlertReference("r", alertID) + " AND r.data->>'state' IN ('pending','retry','suppressed')"
	return t.pagingWalk(ctx, "notifications", where, []any{alertID}, func(notice Object) (bool, error) {
		if Str(notice, "alert_id") != alertID {
			return false, nil
		}
		return visit(notice)
	})
}

func pagingInstant(at time.Time) pgtype.Numeric {
	key := new(big.Int).Mul(big.NewInt(at.Unix()), big.NewInt(1000000000))
	key.Add(key, big.NewInt(int64(at.Nanosecond())))
	return pgtype.Numeric{Int: key, Valid: true}
}
func pagingNumeric(value string) (pgtype.Numeric, error) {
	n, ok := new(big.Int).SetString(value, 10)
	if !ok {
		return pgtype.Numeric{}, ErrConflict
	}
	return pgtype.Numeric{Int: n, Valid: true}, nil
}

func (t *Tx) pagingRoots(ctx context.Context, visit func(Object) (bool, error)) error {
	// Keep orphan/invalid references visible to the existing Get error path.
	where := ` AND r.stage=0 AND r.root_id=r.id AND coalesce(r.data->>'ack_state','')<>'acknowledged'
 AND coalesce((SELECT coalesce(a.data->>'state','')='firing' AND coalesce(a.data->>'routing','')='active'
  AND a.data->'acknowledged' IS DISTINCT FROM 'true'::jsonb
  AND NOT EXISTS(SELECT 1 FROM notifications child WHERE child.workspace_id=r.workspace_id AND child.root_id=r.id AND child.stage=2)
  AND (public.paging_clock_ns(r.data->>'ack_deadline_at')<=$2::numeric OR public.paging_clock_ns(r.data->>'fallback_due_at')<=$2::numeric
   OR EXISTS(SELECT 1 FROM notifications child WHERE child.workspace_id=r.workspace_id AND child.root_id=r.id AND child.stage<2 AND child.data->>'delivery_state' IN ('failed','ambiguous')))
 FROM alerts a WHERE a.workspace_id=r.workspace_id AND a.id=r.alert_id),true)`
	return t.pagingWalk(ctx, "notifications", where, []any{pagingInstant(t.now)}, visit)
}
func (t *Tx) pagingChildren(ctx context.Context, rootID string) ([]Object, error) {
	children := []Object{}
	err := t.pagingWalk(ctx, "notifications", " AND r.root_id=$2::uuid", []any{rootID}, func(row Object) (bool, error) {
		if Str(row, "root_id") == rootID {
			children = append(children, row)
		}
		if t.sql != nil && len(children) > 3 {
			return false, ErrConflict
		}
		return false, nil
	})
	return children, err
}

func pagingBefore(a, b Object) bool {
	for _, key := range []string{"ack_deadline_at", "created_at"} {
		x, _ := time.Parse(time.RFC3339Nano, Str(a, key))
		y, _ := time.Parse(time.RFC3339Nano, Str(b, key))
		if !x.Equal(y) {
			return x.Before(y)
		}
	}
	return Str(a, "id") < Str(b, "id")
}

func (t *Tx) pagingDispatchCandidates(ctx context.Context, visit func(Object) (bool, error)) error {
	if t.sql == nil {
		rows, err := t.All(ctx, "notifications")
		if err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool { return pagingBefore(rows[i], rows[j]) })
		for _, row := range rows {
			stop, err := visit(row)
			if err != nil || stop {
				return err
			}
		}
		return nil
	}
	deadline := "public.paging_clock_ns(n.data->>'ack_deadline_at')"
	created := "public.paging_clock_ns(n.data->>'created_at')"
	identity := pagingSQLString("n.data", "id") + ` COLLATE "C"`
	var after []any
	for {
		args := []any{t.WS, pagingInstant(t.now)}
		query := `SELECT n.data,` + deadline + `::text,` + created + `::text,` + identity + `,n.id::text FROM notifications n WHERE n.workspace_id=$1
 AND coalesce(n.data->>'ack_state','')<>'acknowledged' AND n.data->>'state' IN ('pending','retry','dispatching')
 AND (n.data->>'state'<>'dispatching' OR public.paging_clock_ns(n.data->>'lease_until')<=$2::numeric)
 AND public.paging_clock_ns(n.data->>'next_attempt_at')<=$2::numeric`
		if after != nil {
			args = append(args, after...)
			query += " AND (" + deadline + "," + created + "," + identity + `,n.id)>($3::numeric,$4::numeric,$5::text COLLATE "C",$6::uuid)`
		}
		query += " ORDER BY " + deadline + "," + created + "," + identity + ",n.id LIMIT 64"
		rows, err := t.sql.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		type item struct {
			row                             Object
			deadline, created, identity, id string
		}
		page := make([]item, 0, pagingReadBatch)
		for rows.Next() {
			var raw []byte
			var x item
			if err = rows.Scan(&raw, &x.deadline, &x.created, &x.identity, &x.id); err == nil {
				err = json.Unmarshal(raw, &x.row)
			}
			if err != nil {
				rows.Close()
				return err
			}
			page = append(page, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, x := range page {
			stop, err := visit(x.row)
			if err != nil || stop {
				return err
			}
		}
		if len(page) < pagingReadBatch {
			return nil
		}
		x := page[len(page)-1]
		d, err := pagingNumeric(x.deadline)
		if err != nil {
			return err
		}
		c, err := pagingNumeric(x.created)
		if err != nil {
			return err
		}
		after = []any{d, c, x.identity, x.id}
	}
}
