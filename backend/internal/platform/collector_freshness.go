package platform

import "time"

const telegrafSampleAgeLimit = 24 * time.Hour

// The newest accepted source clock cannot establish the oldest queued clock.
// Keep those different evidence claims explicit, including after replacement.
func collectorSampleFreshness(source, definition Object, now time.Time) Object {
	result := Object{"status": "not_observed", "age_seconds": nil, "freshness_budget_seconds": Num(definition, "max_age_seconds"), "ingress_max_sample_age_seconds": int64(telegrafSampleAgeLimit / time.Second), "local_backlog_age_status": "unverified"}
	text := Str(source, "last_sample_at")
	if text == "" {
		return result
	}
	sampled, err := time.Parse(time.RFC3339Nano, text)
	approved, approvalErr := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	if err != nil || approvalErr != nil || sampled.After(now) || approved.After(now) {
		result["status"] = "clock_unverified"
		return result
	}
	result["age_seconds"] = now.Sub(sampled).Seconds()
	if Str(source, "last_sample_definition_hash") == "" {
		result["status"] = "configuration_unverified"
	} else if Str(source, "last_sample_definition_hash") != Str(definition, "definition_hash") || sampled.Before(approved) {
		result["status"] = "before_configuration"
	} else if now.Sub(sampled) > time.Duration(Num(definition, "max_age_seconds"))*time.Second {
		result["status"] = "stale"
	} else {
		result["status"] = "current"
	}
	return result
}
