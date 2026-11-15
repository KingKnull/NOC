package platform

import (
	"encoding/json"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/sentinel"
)

func sentinelLogAccountingFollows(next *logcollector.Accounting, previous any, now time.Time) bool {
	var old sentinel.LogHealth
	if raw := Marshal(previous); string(raw) != "null" {
		if json.Unmarshal(raw, &old) != nil {
			return false
		}
	}
	if old.Accounting != nil && (next == nil || !next.Follows(*old.Accounting)) {
		return false
	}
	if next == nil {
		return true
	}
	if next.Since.After(now.Add(2 * time.Minute)) {
		return false
	}
	for _, at := range []*time.Time{func() *time.Time {
		if next.LastBlock != nil {
			return &next.LastBlock.At
		}
		return nil
	}(), func() *time.Time {
		if next.LastGap != nil {
			return &next.LastGap.At
		}
		return nil
	}(), func() *time.Time {
		if next.LastOversized != nil {
			return &next.LastOversized.At
		}
		return nil
	}()} {
		if at != nil && at.After(now.Add(2*time.Minute)) {
			return false
		}
	}
	return true
}
