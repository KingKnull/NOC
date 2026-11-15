package platform

import (
	"encoding/json"
	"time"

	"noc.local/platform/internal/sentinel"
)

func sentinelTypedQueueValid(q *sentinel.QueueStats) bool {
	if q == nil {
		return true
	}
	if q.CapacityAccounting != nil || q.Events < 0 || q.Bytes < 0 || q.MaxEvents < 1 || q.MaxEvents > 100000 || q.Events > q.MaxEvents || q.MaxBytes < 8<<20 || q.MaxBytes > 16<<30 || q.Bytes > q.MaxBytes {
		return false
	}
	switch q.State {
	case "ready", "capacity", "integrity_failure", "closed":
	default:
		return false
	}
	return q.TypedCapacityAccounting == nil || q.TypedCapacityAccounting.Validate() == nil
}

// The queue belongs to the registered producer even while collectors are
// disabled. Current native authentication and producer fences are owned by the
// enclosing contact transaction, so this grants no new ingestion authority.
func sentinelTypedQueueFollows(next *sentinel.QueueStats, previous any, now time.Time) bool {
	var old sentinel.QueueStats
	if raw := Marshal(previous); string(raw) != "null" {
		if json.Unmarshal(raw, &old) != nil {
			return false
		}
	}
	if old.TypedCapacityAccounting != nil && (next == nil || next.TypedCapacityAccounting == nil || !next.TypedCapacityAccounting.Follows(*old.TypedCapacityAccounting)) {
		return false
	}
	if next != nil && next.TypedCapacityAccounting != nil {
		a := next.TypedCapacityAccounting
		if a.Since.After(now.Add(2*time.Minute)) || a.LastRejectionAt != nil && a.LastRejectionAt.After(now.Add(2*time.Minute)) {
			return false
		}
	}
	return true
}
