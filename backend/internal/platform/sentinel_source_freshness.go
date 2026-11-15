package platform

import (
	"time"

	"noc.local/platform/internal/sentinel"
)

func sentinelAdvanceObservation(agent Object, observed time.Time) {
	previous, err := time.Parse(time.RFC3339Nano, Str(agent, "last_observed_at"))
	if err != nil || observed.After(previous) {
		agent["last_observed_at"] = Stamp(observed)
	}
}

// Receipt arrival order is independent of capture time. Preserve the ID paired
// with the newest accepted observation so older projection cannot change it.
func sentinelAdvanceSample(agent Object, request sentinel.SampleRequest) {
	previous, err := time.Parse(time.RFC3339Nano, Str(agent, "last_sample_at"))
	if err != nil || request.Sample.ObservedAt.After(previous) {
		agent["last_sample_at"], agent["last_sample_state"], agent["last_sample_id"] = Stamp(request.Sample.ObservedAt), "accepted", request.EventID
	}
	sentinelAdvanceObservation(agent, request.Sample.ObservedAt)
}
