package platform

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"sort"
)

func (t *Tx) logGet(ctx context.Context, kind, id string) (Object, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND id=$3", t.WS, kind, id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var o Object
		err = json.Unmarshal(raw, &o)
		return o, err
	}
	o := t.mem.Rows[t.WS]["log:"+kind][id]
	if o == nil {
		return nil, ErrNotFound
	}
	return Clone(o), nil
}
func (t *Tx) logPut(ctx context.Context, kind string, o Object, expected int64) error {
	return t.logWrite(ctx, kind, o, expected, true)
}
func (t *Tx) logRuntimePut(ctx context.Context, kind string, o Object, expected int64) error {
	return t.logWrite(ctx, kind, o, expected, false)
}
func (t *Tx) logWrite(ctx context.Context, kind string, o Object, expected int64, history bool) error {
	o["workspace_id"], o["version"], o["updated_at"] = t.WS, expected+1, Stamp(t.now)
	if _, ok := o["site"]; !ok {
		o["site"] = ""
	}
	if t.sql != nil {
		var err error
		if expected == 0 {
			_, err = t.sql.Exec(ctx, "INSERT INTO log_records(workspace_id,id,kind,data,version) VALUES($1,$2,$3,$4,1)", t.WS, Str(o, "id"), kind, Marshal(o))
		} else {
			tag, e := t.sql.Exec(ctx, "UPDATE log_records SET data=$4,version=version+1 WHERE workspace_id=$1 AND id=$2 AND kind=$3 AND version=$5", t.WS, Str(o, "id"), kind, Marshal(o), expected)
			err = e
			if err == nil && tag.RowsAffected() != 1 {
				return ErrConflict
			}
		}
		if err != nil {
			return err
		}
		if history && (kind == "source" || kind == "rule" || kind == "retention" || kind == "saved_search" || kind == "detector_config") {
			_, err = t.sql.Exec(ctx, "INSERT INTO log_record_history(workspace_id,record_id,version,data) VALUES($1,$2,$3,$4)", t.WS, Str(o, "id"), expected+1, Marshal(o))
		}
		return err
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	table := "log:" + kind
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	old := t.mem.Rows[t.WS][table][Str(o, "id")]
	if expected == 0 && old != nil || expected > 0 && (old == nil || Num(old, "version") != expected) {
		return ErrConflict
	}
	t.mem.Rows[t.WS][table][Str(o, "id")] = Clone(o)
	if history && (kind == "source" || kind == "rule" || kind == "retention" || kind == "saved_search" || kind == "detector_config") {
		history := table + ":history"
		if t.mem.Rows[t.WS][history] == nil {
			t.mem.Rows[t.WS][history] = map[string]Object{}
		}
		entry := Clone(o)
		entry["record_id"] = Str(o, "id")
		entry["id"] = ID()
		t.mem.Rows[t.WS][history][Str(entry, "id")] = entry
	}
	return nil
}
func (t *Tx) logPage(ctx context.Context, kind, state, cursor string, m Membership, limit int) ([]Object, error) {
	if limit < 1 || limit > 1001 {
		limit = 101
	}
	out := []Object{}
	if t.sql != nil {
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND ($3='' OR data->>'state'=$3) AND ($4='' OR id>NULLIF($4,'')::uuid) AND (cardinality($5::text[])=0 OR data->>'site'=ANY($5::text[])) ORDER BY id LIMIT $6`, t.WS, kind, state, cursor, sites, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for id, o := range t.mem.Rows[t.WS]["log:"+kind] {
		if id <= cursor || state != "" && Str(o, "state") != state || !visible(m, o) {
			continue
		}
		out = append(out, Clone(o))
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
