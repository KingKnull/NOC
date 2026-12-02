package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

// Interactive inference is a read-only assessment, not a durable worker job.
// Bound its complete request independently from transaction setup/admission;
// preserve any shorter caller deadline and the existing rollback/commit fence.
const assessmentTimeout = 5 * time.Second

// Defensive interactive-assessment limits, not qualified fleet sizing. A table
// must fit completely; returning an arbitrary prefix would invent evidence.
const assessmentTableRows = 5000
const assessmentTotalRows = 16000
const assessmentTotalBytes = 16 << 20
const assessmentRowBytes = 256 << 10

var errAssessmentCapacity = errors.New("interactive assessment retained-data budget exceeded")

type assessmentContextKey struct{}
type assessmentReadState struct {
	rows, bytes int
	cache       map[string][]Object
}

func boundedAssessmentContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithValue(parent, assessmentContextKey{}, true), assessmentTimeout)
}

// Used only by the three read-only interactive inference handlers carrying the
// private context marker. Durable workers and general Store.With are unchanged.
// Cache complete table reads within this transaction so per-service SLO models
// do not repeatedly fetch and decode identical evidence under the cursor lock.
func (t *Tx) assessmentRows(ctx context.Context, table string) ([]Object, error) {
	if !tableOK(table) {
		return nil, ErrNotFound
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.assessment == nil {
		t.assessment = &assessmentReadState{cache: map[string][]Object{}}
	}
	budget := t.assessment
	if result, ok := budget.cache[table]; ok {
		return result, nil
	}
	limit := min(assessmentTableRows, assessmentTotalRows-budget.rows)
	result := []Object{}
	accept := func(raw []byte) error {
		if len(result) >= limit || len(raw) == 0 || len(raw) > assessmentRowBytes || len(raw) > assessmentTotalBytes-budget.bytes {
			return errAssessmentCapacity
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var row Object
		if err := json.Unmarshal(raw, &row); err != nil {
			return err
		}
		result = append(result, row)
		budget.rows++
		budget.bytes += len(raw)
		return nil
	}
	if t.sql != nil {
		// Oversized JSON stays server-side. The sentinel row detects overflow
		// without materializing an unbounded collection or a huge payload.
		rows, err := t.sql.Query(ctx, fmt.Sprintf("SELECT CASE WHEN octet_length(data::text)<=$2 THEN data ELSE NULL END FROM %s WHERE workspace_id=$1 ORDER BY id LIMIT $3", table), t.WS, assessmentRowBytes, limit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = accept(raw); err != nil {
				return nil, err
			}
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.Rows[t.WS][table] {
			if err := accept(Marshal(row)); err != nil {
				return nil, err
			}
		}
		sort.Slice(result, func(i, j int) bool { return Str(result[i], "id") < Str(result[j], "id") })
	}
	budget.cache[table] = result
	return result, nil
}
