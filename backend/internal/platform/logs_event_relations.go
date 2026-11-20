package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"noc.local/platform/internal/logintel"
)

// Exact persisted evidence references; temporal overlap alone is not a link.
// Pagination uses the existing metadata identity order and workspace/site scope.
func (t *Tx) logEventDetections(ctx context.Context, id, cursor string, m Membership) ([]Object, error) {
	if t.sql == nil {
		// The memory store is a test component, but must exercise the same
		// selection-before-limit contract as PostgreSQL for arbitrarily many rows.
		rows := []Object{}
		for rowID, row := range t.mem.Rows[t.WS]["log:detection"] {
			if rowID <= cursor || !visible(m, row) {
				continue
			}
			var eventIDs []string
			if err := json.Unmarshal(Marshal(row["event_ids"]), &eventIDs); err != nil {
				return nil, err
			}
			for _, eventID := range eventIDs {
				if eventID == id {
					rows = append(rows, Clone(row))
					break
				}
			}
		}
		sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") < Str(rows[j], "id") })
		if len(rows) > 101 {
			rows = rows[:101]
		}
		return rows, nil
	}
	sites := m.Sites
	if sites == nil {
		sites = []string{}
	}
	rows, err := t.sql.Query(ctx, `SELECT data FROM log_records
		WHERE workspace_id=$1 AND kind='detection'
		AND data @> $2::jsonb AND ($3='' OR id>NULLIF($3,'')::uuid)
		AND (cardinality($4::text[])=0 OR data->>'site'=ANY($4::text[]))
		ORDER BY id LIMIT 101`, t.WS, Marshal(Object{"event_ids": []string{id}}), cursor, sites)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Object{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var row Object
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Server) logEventRelations(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	id, cursor := r.PathValue("id"), r.URL.Query().Get("cursor")
	for key, values := range r.URL.Query() {
		if key != "cursor" || len(values) != 1 {
			problem(w, 400, "invalid_query", "Only one bounded metadata cursor is supported.")
			return
		}
	}
	if !validID.MatchString(id) || cursor != "" && !validID.MatchString(cursor) {
		problem(w, 400, "invalid_query", "Invalid event or cursor identity.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if _, err := s.Logs.Backend.Get(ctx, logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, id); err != nil {
		logBackendFailure(w, err)
		return
	}
	items, next := []Object{}, ""
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		rows, err := t.logEventDetections(ctx, id, cursor, m)
		if err != nil {
			return err
		}
		if len(rows) > 100 {
			next = Str(rows[99], "id")
			rows = rows[:100]
		}
		for _, row := range rows {
			var detection logintel.Detection
			if err := json.Unmarshal(Marshal(row["detection"]), &detection); err != nil {
				return err
			}
			item := Object{"id": Str(row, "id"), "rule_name": detection.RuleName, "severity": detection.Severity, "timestamp": Stamp(detection.Timestamp), "state": Str(row, "state")}
			for field, kind := range map[string]string{"alert_id": "alerts", "incident_id": "incidents"} {
				linkedID := Str(row, field)
				if linkedID == "" {
					continue
				}
				linked, err := t.Get(ctx, kind, linkedID)
				if err == ErrNotFound {
					continue
				}
				if err != nil {
					return err
				}
				if visible(m, linked) {
					item[field] = linkedID
				}
			}
			items = append(items, item)
		}
		return nil
	})
	if err == nil {
		_, err = s.logCurrent(ctx, r, p, m)
	}
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, Object{"event_id": id, "items": items, "next_cursor": next, "limit": 100, "basis": "exact persisted event_ids reference"})
}
