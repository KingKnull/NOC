package platform

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
)

var sentinelLimits = map[string]int{"sentinel_agents": 100, "sentinel_enrollments": 100, "sentinel_configurations": 3200, "sentinel_samples": 100000, "sentinel_certificates": 6400, "sentinel_records": 100000, "sentinel_software_snapshots": 100000, "sentinel_software_publications": 100, "sentinel_fim_snapshots": 100000, "sentinel_fim_baselines": 100}

func sentinelTable(table string) bool { _, ok := sentinelLimits[table]; return ok }
func (t *Tx) sentinelGet(ctx context.Context, table, id string) (Object, error) {
	if !sentinelTable(table) || !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var row Object
		err = json.Unmarshal(raw, &row)
		return row, err
	}
	row := t.mem.Rows[t.WS][table][id]
	if row == nil {
		return nil, ErrNotFound
	}
	return Clone(row), nil
}
func (t *Tx) sentinelRows(ctx context.Context, table string) ([]Object, error) {
	if !sentinelTable(table) {
		return nil, ErrNotFound
	}
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 ORDER BY id LIMIT $2", t.WS, sentinelLimits[table]+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.Rows[t.WS][table] {
			out = append(out, Clone(row))
		}
	}
	if len(out) > sentinelLimits[table] {
		return nil, errSentinelCapacity
	}
	return out, nil
}
func (t *Tx) sentinelFind(ctx context.Context, table string, fields Object) (Object, error) {
	if !sentinelTable(table) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND data @> $2::jsonb LIMIT 1", t.WS, Marshal(fields)).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var row Object
		err = json.Unmarshal(raw, &row)
		return row, err
	}
	for _, row := range t.mem.Rows[t.WS][table] {
		matches := true
		for k, v := range fields {
			if Str(row, k) != Str(Object{k: v}, k) {
				matches = false
				break
			}
		}
		if matches {
			return Clone(row), nil
		}
	}
	return nil, ErrNotFound
}
func (t *Tx) sentinelPut(ctx context.Context, table string, row Object, expected int64) error {
	if !sentinelTable(table) || !validID.MatchString(Str(row, "id")) {
		return ErrNotFound
	}
	row["workspace_id"], row["version"], row["updated_at"] = t.WS, expected+1, Stamp(t.now)
	if t.sql != nil {
		if expected == 0 {
			_, err := t.sql.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", t.WS, Str(row, "id"), Marshal(row))
			return err
		}
		tag, err := t.sql.Exec(ctx, "UPDATE "+table+" SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(row, "id"), Marshal(row), expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	old := t.mem.Rows[t.WS][table][Str(row, "id")]
	if expected == 0 && (old != nil || len(t.mem.Rows[t.WS][table]) >= sentinelLimits[table]) {
		return errSentinelCapacity
	}
	if expected > 0 && (old == nil || Num(old, "version") != expected) {
		return ErrConflict
	}
	t.mem.Rows[t.WS][table][Str(row, "id")] = Clone(row)
	return nil
}
func sentinelPublic(row Object) Object {
	safe := Clone(row)
	if Str(row, "certificate_sha256") != "" && Str(row, "agent_id") == "" {
		safe["transport_authentication"] = sentinelTransportMode(row)
		safe["transport_revision"] = sentinelTransportRevision(row)
	}
	for key := range safe {
		if strings.HasPrefix(key, "_") {
			delete(safe, key)
		}
	}
	return safe
}
func (t *Tx) sentinelRecord(ctx context.Context, actor, action, table string, row Object, expected int64) error {
	if err := t.sentinelPut(ctx, table, row, expected); err != nil {
		return err
	}
	if err := t.Audit(ctx, actor, action, Str(row, "id"), Object{"site": row["site"], "agent_id": row["agent_id"], "asset_id": row["asset_id"], "state": row["state"], "sha256": row["sha256"], "revision": row["revision"]}); err != nil {
		return err
	}
	if strings.HasPrefix(action, "sentinel.transport.") {
		if err := t.Audit(ctx, actor, action+".profile", Str(row, "id"), Object{"site": row["site"], "authentication": sentinelTransportMode(row), "transport_revision": sentinelTransportRevision(row), "proposal": row["transport_proposal"]}); err != nil {
			return err
		}
	}
	return t.Change(ctx, table, Str(row, "id"), Str(row, "site"))
}
