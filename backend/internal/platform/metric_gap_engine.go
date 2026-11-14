package platform

import "time"

// Shared gap timing; recovery still requires newly accepted ingestion.
func advanceMetricGap(rule MetricConditionRule, state, gap Object, approved, resumed, now time.Time, fire func() error) (time.Time, error) {
	next := now.Add(time.Minute)
	status := metricEvidenceStatus(state, rule, now)
	lastEval, _ := time.Parse(time.RFC3339Nano, Str(gap, "last_evaluated_at"))
	if status == "current" {
		// A firing gap requires new ingestion, even if a changed wall clock makes
		// an older value look fresh. Leave its original lost-evidence cycle intact.
		if Str(gap, "alert_id") == "" {
			delete(gap, "gap_since")
			delete(gap, "eligible_at")
			gap["phase"] = "current"
		} else {
			gap["phase"] = "awaiting_new_evidence"
		}
		at, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
		next = minTime(next, at.Add(time.Duration(rule.MaxAgeSeconds)*time.Second).Add(time.Nanosecond))
	} else {
		since, e := time.Parse(time.RFC3339Nano, Str(gap, "gap_since"))
		if e != nil {
			since = approved
			if status == "stale" {
				at, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
				since = at.Add(time.Duration(rule.MaxAgeSeconds) * time.Second).Add(time.Nanosecond)
			} else if status != "unobserved" {
				since = now
				if at, e := time.Parse(time.RFC3339Nano, Str(state, "rejected_at")); e == nil && !at.After(now) {
					since = at
				}
			}
		}
		if lastEval.Before(resumed) && Str(gap, "alert_id") == "" && resumed.After(since) {
			since = resumed
		}
		if since.Before(approved) {
			since = approved
		}
		gap["gap_since"] = Stamp(since)
		eligible := since.Add(time.Duration(rule.GapAlarm.DelaySeconds) * time.Second)
		grace := approved.Add(time.Duration(rule.GapAlarm.InitialGraceSeconds) * time.Second)
		if grace.After(eligible) {
			eligible = grace
		}
		gap["eligible_at"] = Stamp(eligible)
		gap["phase"] = "pending_gap"
		gap["status"] = status
		if Str(gap, "alert_id") != "" {
			gap["phase"] = "firing"
		} else if !now.Before(eligible) {
			if err := fire(); err != nil {
				return time.Time{}, err
			}
			gap["phase"] = "firing"
		} else {
			next = minTime(next, eligible)
		}
	}
	gap["status"], gap["last_evaluated_at"] = status, Stamp(now)
	return next, nil
}

func metricGapFiredState(state, gap Object, id string) {
	gap["alert_id"], gap["sample_at_fire"], gap["sample_hash_at_fire"] = id, Str(state, "last_sample_at"), Str(state, "last_sample_hash")
	after, _ := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
	field := "rejected_sample_at"
	if Str(gap, "status") == "stale" || Str(gap, "status") == "unobserved" {
		field = "gap_since"
	}
	raw := Str(state, field)
	if field == "gap_since" {
		raw = Str(gap, field)
	}
	if at, e := time.Parse(time.RFC3339Nano, raw); e == nil && at.After(after) {
		after = at
	}
	gap["recovery_sample_after"] = Stamp(after)
}
func metricGapCanRecover(state Object, point conditionPoint) bool {
	gap := monitoringProfile(state, "coverage")
	watermark, _ := time.Parse(time.RFC3339Nano, Str(gap, "recovery_sample_after"))
	return Str(gap, "alert_id") != "" && point.at.After(watermark) && point.identity != Str(gap, "sample_hash_at_fire")
}
func metricGapRecoveredState(state Object) {
	gap := monitoringProfile(state, "coverage")
	id := Str(gap, "alert_id")
	gap["last_alert_id"] = id
	delete(gap, "alert_id")
	delete(gap, "gap_since")
	delete(gap, "eligible_at")
	gap["status"], gap["phase"] = "current", "current"
	state["coverage"] = gap
}
