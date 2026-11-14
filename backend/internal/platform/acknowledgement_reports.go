package platform

import (
	"math/big"
	"strings"
	"time"
)

// Do not use time.Duration or floating point for retained measurement evidence:
// a historical interval can exceed Duration's range or float's integer precision.
func exactElapsedNanoseconds(start, end time.Time) *big.Int {
	seconds := new(big.Int).Sub(big.NewInt(end.Unix()), big.NewInt(start.Unix()))
	seconds.Mul(seconds, big.NewInt(1_000_000_000))
	return seconds.Add(seconds, big.NewInt(int64(end.Nanosecond()-start.Nanosecond())))
}

func exactSeconds(ns *big.Int) string {
	seconds := new(big.Rat).SetFrac(ns, big.NewInt(1_000_000_000)).FloatString(9)
	return strings.TrimRight(strings.TrimRight(seconds, "0"), ".")
}

func acknowledgementReport(alerts, notices []Object, from, to, asOf time.Time) (Object, []Object) {
	stats := Object{"scanned_alerts": len(alerts), "scanned_notifications": len(notices), "cohort_alerts": 0, "outside_interval": 0,
		"missing_detection": 0, "invalid_detection": 0, "acknowledgement_samples": 0, "unacknowledged_firing": 0,
		"recovered_without_acknowledgement": 0, "invalid_acknowledgement": 0, "invalid_human_ack_evidence_records": 0,
		"total_recorded_acknowledgement_nanoseconds": "0", "mean_recorded_acknowledgement_seconds": nil}
	items := []Object{}
	byAlert := map[string][]Object{}
	for _, notice := range notices {
		byAlert[Str(notice, "alert_id")] = append(byAlert[Str(notice, "alert_id")], notice)
	}
	total := new(big.Int)
	for _, alert := range alerts {
		detected, err := time.Parse(time.RFC3339Nano, Str(alert, "detected_at"))
		status := "sample"
		switch {
		case Str(alert, "detected_at") == "":
			status = "missing_detection"
		case err != nil || detected.After(asOf) || !knownDetectionClock(Str(alert, "detection_clock")):
			status = "invalid_detection"
		case detected.Before(from) || !detected.Before(to):
			stats["outside_interval"] = Num(stats, "outside_interval") + 1
			continue
		}
		inCohort := status == "sample"
		if inCohort {
			stats["cohort_alerts"] = Num(stats, "cohort_alerts") + 1
		}
		item := Clone(alert)
		// Raw acknowledgement fields may refer to a later console action. Export
		// only the selected human evidence, with its original notification stage.
		for _, key := range []string{"acknowledged", "acknowledged_by", "acknowledged_at"} {
			delete(item, key)
		}
		item["in_detection_cohort"] = inCohort
		item["recorded_acknowledgement_seconds"], item["recorded_acknowledgement_nanoseconds"] = nil, nil
		item["human_ack_evidence_records"], item["invalid_human_ack_evidence_records"] = 0, 0
		var first time.Time
		firstEvidenceKey := ""
		consider := func(at, actor, source, noticeID string, stage any) {
			item["human_ack_evidence_records"] = Num(item, "human_ack_evidence_records") + 1
			stamp, parseErr := time.Parse(time.RFC3339Nano, at)
			if parseErr != nil || !validID.MatchString(actor) || stamp.After(asOf) || (inCohort && stamp.Before(detected)) ||
				(source != "console" && source != "gateway.primary" && source != "gateway.fallback") {
				item["invalid_human_ack_evidence_records"] = Num(item, "invalid_human_ack_evidence_records") + 1
				return
			}
			// Stable ties select console evidence first, then the notification UUID.
			evidenceKey := noticeID + ":" + source
			if first.IsZero() || stamp.Before(first) || (stamp.Equal(first) && evidenceKey < firstEvidenceKey) {
				first, firstEvidenceKey = stamp, evidenceKey
				item["first_human_ack_at"], item["first_human_ack_by_id"], item["first_human_ack_source"] = Stamp(stamp), actor, source
				item["first_human_ack_notification_id"], item["first_human_ack_escalation_stage"] = noticeID, stage
			}
		}
		if alert["acknowledged"] == true {
			consider(Str(alert, "acknowledged_at"), Str(alert, "acknowledged_by"), "console", "", nil)
		}
		for _, notice := range byAlert[Str(alert, "id")] {
			if Str(notice, "site") == Str(alert, "site") && Str(notice, "ack_state") == "acknowledged" {
				consider(Str(notice, "acknowledged_at"), Str(notice, "acknowledged_by_id"), Str(notice, "ack_source"), Str(notice, "id"), notice["stage"])
			}
		}
		stats["invalid_human_ack_evidence_records"] = Num(stats, "invalid_human_ack_evidence_records") + Num(item, "invalid_human_ack_evidence_records")
		if inCohort {
			switch {
			case !first.IsZero():
				ns := exactElapsedNanoseconds(detected, first)
				item["recorded_acknowledgement_nanoseconds"], item["recorded_acknowledgement_seconds"] = ns.String(), exactSeconds(ns)
				total.Add(total, ns)
			case Num(item, "human_ack_evidence_records") > 0:
				status = "invalid_acknowledgement"
			case Str(alert, "state") == "recovered":
				status = "recovered_without_acknowledgement"
			default:
				status = "unacknowledged_firing"
			}
		}
		if status == "sample" {
			stats["acknowledgement_samples"] = Num(stats, "acknowledgement_samples") + 1
		} else {
			stats[status] = Num(stats, status) + 1
		}
		item["measurement_status"] = status
		items = append(items, item)
	}
	stats["total_recorded_acknowledgement_nanoseconds"] = total.String()
	if count := Num(stats, "acknowledgement_samples"); count > 0 {
		mean := new(big.Rat).SetFrac(total, big.NewInt(count*1_000_000_000))
		stats["mean_recorded_acknowledgement_seconds"] = Object{"numerator": mean.Num().String(), "denominator": mean.Denom().String()}
	}
	return stats, items
}

func knownDetectionClock(clock string) bool {
	return clock == "source_event" || clock == "source_sample" || clock == "local_evaluation"
}
