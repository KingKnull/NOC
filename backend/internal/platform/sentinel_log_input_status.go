package platform

import (
	"bytes"
	"encoding/json"

	"noc.local/platform/internal/sentinel"
)

func sentinelLogInputStatusFollows(next *sentinel.LogHealth, previous any) bool {
	if next == nil || next.InputStatus == nil || previous == nil {
		return true
	}
	var old sentinel.LogHealth
	if json.Unmarshal(Marshal(previous), &old) != nil || old.Validate() != nil || next.ObservedAt.Before(old.ObservedAt) {
		return false
	}
	if old.InputStatus == nil {
		return true
	}
	for id, observation := range next.InputStatus.Inputs {
		prior, exists := old.InputStatus.Inputs[id]
		if !exists {
			continue
		}
		if observation.ObservedAt == nil || prior.ObservedAt == nil {
			// A fresh runtime may report pending again, but a replay at the
			// same report clock cannot erase a completed observation.
			if next.ObservedAt.Equal(old.ObservedAt) && !bytes.Equal(Marshal(observation), Marshal(prior)) {
				return false
			}
			continue
		}
		if observation.ObservedAt.Before(*prior.ObservedAt) || observation.ObservedAt.Equal(*prior.ObservedAt) && !bytes.Equal(Marshal(observation), Marshal(prior)) {
			return false
		}
	}
	return true
}
