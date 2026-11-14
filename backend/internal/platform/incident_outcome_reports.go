package platform

import (
	"context"
	"errors"
	"math/big"
	"time"
)

func incidentOutcomeReportFields() []string {
	fields := []string{"id", "number", "site", "state", "priority", "owner", "created_at", "alert_id", "reopened_at", "response_episode_id", "resolved_at", "resolved_by"}
	for _, outcome := range []string{"restoration", "resolution"} {
		for _, field := range outcomeMetadataFields {
			fields = append(fields, outcomeField(outcome, field))
		}
	}
	return fields
}

// Scope review can fail independently of access to the incident itself. Preserve
// that uncertainty rather than treating a hidden related signal as restored.
func (t *Tx) prepareOutcomeReport(ctx context.Context, rows []Object, m Membership, from, to time.Time) error {
	for _, row := range rows {
		opened, err := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
		if err != nil || opened.Before(from) || !opened.Before(to) || opened.After(t.now) {
			continue
		}
		if Str(row, outcomeField("restoration", "review_state")) != "approved" && Str(row, outcomeField("resolution", "review_state")) != "approved" {
			continue
		}
		hash, _, err := t.groupReview(ctx, row, m)
		if errors.Is(err, ErrNotFound) {
			row["outcome_scope_status"] = "restricted_scope"
			continue
		}
		if err != nil {
			return err
		}
		row["current_group_review_hash"] = hash
	}
	return nil
}

func incidentOutcomeReport(rows []Object, from, to, asOf time.Time) (Object, []Object) {
	stats := Object{"scanned_records": len(rows), "cohort_incidents": 0, "missing_or_invalid_opening": 0, "outside_interval": 0}
	totals := map[string]*big.Int{"restoration": new(big.Int), "resolution": new(big.Int)}
	for _, outcome := range []string{"restoration", "resolution"} {
		stats[outcome] = Object{"samples": 0, "open": 0, "unverified": 0, "previous_episode": 0, "changed_scope": 0, "restricted_scope": 0, "invalid_evidence": 0,
			"total_nanoseconds": "0", "mean_approved_seconds": nil}
	}
	items := []Object{}
	for _, row := range rows {
		opened, err := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
		if err != nil || opened.After(asOf) {
			stats["missing_or_invalid_opening"] = Num(stats, "missing_or_invalid_opening") + 1
			continue
		}
		if opened.Before(from) || !opened.Before(to) {
			stats["outside_interval"] = Num(stats, "outside_interval") + 1
			continue
		}
		stats["cohort_incidents"] = Num(stats, "cohort_incidents") + 1
		for _, outcome := range []string{"restoration", "resolution"} {
			key := func(field string) string { return outcomeField(outcome, field) }
			state := Str(row, "state")
			status := "sample"
			at, e1 := time.Parse(time.RFC3339Nano, Str(row, key("occurred_at")))
			requested, e2 := time.Parse(time.RFC3339Nano, Str(row, key("requested_at")))
			approved, e3 := time.Parse(time.RFC3339Nano, Str(row, key("approved_at")))
			switch {
			case state != "resolved" && state != "closed" && !(outcome == "restoration" && state == "monitoring"):
				status = "open"
			case Str(row, key("review_state")) != "approved":
				status = "unverified"
			case Str(row, key("episode_id")) != incidentEpisode(row):
				status = "previous_episode"
			case Str(row, "outcome_scope_status") == "restricted_scope":
				status = "restricted_scope"
			case Str(row, key("group_review_hash")) == "" || Str(row, key("group_review_hash")) != Str(row, "current_group_review_hash"):
				status = "changed_scope"
			case e1 != nil || e2 != nil || e3 != nil || at.Before(opened) || requested.Before(at) || approved.Before(requested) || approved.After(asOf) ||
				!validID.MatchString(Str(row, key("proposal_id"))) || !validID.MatchString(Str(row, key("requested_by"))) || !validID.MatchString(Str(row, key("approved_by"))) ||
				Str(row, key("requested_by")) == Str(row, key("approved_by")) || (Str(row, key("basis")) != "operator_confirmed" && Str(row, key("basis")) != "external_confirmed"):
				status = "invalid_evidence"
			}
			if status == "sample" && outcome == "resolution" {
				resolved, err := time.Parse(time.RFC3339Nano, Str(row, "resolved_at"))
				if err != nil || !resolved.Equal(at) || !validID.MatchString(Str(row, "resolved_by")) || Str(row, "resolved_by") == Str(row, key("approved_by")) {
					status = "invalid_evidence"
				}
			}
			if status == "sample" && Str(row, "reopened_at") != "" {
				reopened, err := time.Parse(time.RFC3339Nano, Str(row, "reopened_at"))
				if err != nil || at.Before(reopened) {
					status = "invalid_evidence"
				}
			}
			item := Object{"id": row["id"], "number": row["number"], "site": row["site"], "state": state, "priority": row["priority"], "created_at": row["created_at"],
				"outcome": outcome, "measurement_status": status, "approved_outcome_seconds": nil, "approved_outcome_nanoseconds": nil}
			// Only eligible evidence is exported. Hidden or changed linked scopes
			// cannot disclose the old outcome's provenance through this report.
			if status == "sample" {
				for _, field := range []string{"proposal_id", "occurred_at", "basis", "requested_by", "requested_at", "approved_by", "approved_at", "episode_id"} {
					item[field] = row[key(field)]
				}
				ns := exactElapsedNanoseconds(opened, at)
				item["approved_outcome_nanoseconds"], item["approved_outcome_seconds"] = ns.String(), exactSeconds(ns)
				totals[outcome].Add(totals[outcome], ns)
			}
			counts := stats[outcome].(Object)
			countKey := status
			if status == "sample" {
				countKey = "samples"
			}
			counts[countKey] = Num(counts, countKey) + 1
			items = append(items, item)
		}
	}
	for outcome, total := range totals {
		counts := stats[outcome].(Object)
		counts["total_nanoseconds"] = total.String()
		if samples := Num(counts, "samples"); samples > 0 {
			mean := new(big.Rat).SetFrac(total, big.NewInt(samples*1_000_000_000))
			counts["mean_approved_seconds"] = Object{"numerator": mean.Num().String(), "denominator": mean.Denom().String()}
		}
	}
	return stats, items
}
