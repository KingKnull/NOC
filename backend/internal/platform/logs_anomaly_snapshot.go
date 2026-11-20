package platform

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// Apply the current-definition filter before the read limit. Retained legacy
// statistics must not consume another definition's working-set allowance.
func (t *Tx) anomalyPage(ctx context.Context, kind string, namespaces []string) ([]Object, error) {
	rows := []Object{}
	if len(namespaces) == 0 {
		return rows, nil
	}
	if t.sql != nil {
		result, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND
   (($2='baseline' AND EXISTS(SELECT 1 FROM unnest($3::text[]) AS p(value) WHERE starts_with(data->>'key',p.value)))
   OR ($2='template' AND data->'definition'->>'namespace'=ANY($3::text[]))) ORDER BY id LIMIT 1001`, t.WS, kind, namespaces)
		if err != nil {
			return nil, err
		}
		defer result.Close()
		for result.Next() {
			var raw []byte
			if err := result.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		return rows, result.Err()
	}
	for _, row := range t.mem.Rows[t.WS]["log:"+kind] {
		selected := false
		for _, namespace := range namespaces {
			if kind == "baseline" && strings.HasPrefix(Str(row, "key"), namespace) || kind == "template" && Str(detectorDefinitionFrom(row["definition"]), "namespace") == namespace {
				selected = true
				break
			}
		}
		if selected {
			rows = append(rows, Clone(row))
		}
	}
	sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") < Str(rows[j], "id") })
	if len(rows) > 1001 {
		rows = rows[:1001]
	}
	return rows, nil
}
