package platform

import (
	"context"
	"encoding/json"
	"math/big"
	"sort"
	"time"
)

func (t *Tx) reportEventReceipts(ctx context.Context, connectors []Object) ([]Object, error) {
	allowedConn := make(map[string]bool, len(connectors))
	connSites := make(map[string]string, len(connectors))
	connIDs := make([]string, 0, len(connectors))
	for _, c := range connectors {
		cid := Str(c, "id")
		if cid != "" {
			allowedConn[cid] = true
			connSites[cid] = Str(c, "site")
			connIDs = append(connIDs, cid)
		}
	}
	if len(connIDs) == 0 {
		return []Object{}, nil
	}
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT id::text, connector_id::text, source_event_id, event, status, reason, created_at FROM event_receipts WHERE workspace_id=$1 AND connector_id = ANY($2::uuid[]) ORDER BY id LIMIT $3`, t.WS, connIDs, reportRowLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, connID, sourceEventID, status, reason string
			var rawEv []byte
			var createdAt time.Time
			if err := rows.Scan(&id, &connID, &sourceEventID, &rawEv, &status, &reason, &createdAt); err != nil {
				return nil, err
			}
			var ev Event
			_ = json.Unmarshal(rawEv, &ev)
			out = append(out, Object{
				"id":              id,
				"connector_id":    connID,
				"site":            connSites[connID],
				"source_event_id": sourceEventID,
				"condition_key":   ev.ConditionKey,
				"occurrence_id":   ev.OccurrenceID,
				"source_asset_id": ev.SourceAssetID,
				"status":          status,
				"reason":          reason,
				"created_at":      Stamp(createdAt.UTC()),
			})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, r := range t.mem.Receipts {
			if r.Workspace != t.WS || !allowedConn[r.Connector] {
				continue
			}
			out = append(out, Object{
				"id":              r.ID,
				"connector_id":    r.Connector,
				"site":            connSites[r.Connector],
				"source_event_id": r.EventID,
				"condition_key":   r.Event.ConditionKey,
				"occurrence_id":   r.Event.OccurrenceID,
				"source_asset_id": r.Event.SourceAssetID,
				"status":          r.Status,
				"reason":          r.Reason,
				"created_at":      Stamp(r.Created),
			})
		}
		sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	}
	if len(out) > reportRowLimit {
		return nil, errReportLimit
	}
	return out, nil
}

func mttdReport(alerts []Object, from, to, asOf time.Time) (Object, []Object) {
	stats := Object{
		"scanned_alerts":               len(alerts),
		"cohort_alerts":                0,
		"outside_interval":             0,
		"detection_samples":            0,
		"missing_or_invalid_detection": 0,
		"missing_observation":          0,
		"invalid_observation":          0,
		"source_event_clocks":          0,
		"source_sample_clocks":         0,
		"local_evaluation_clocks":      0,
		"mean_detection_seconds":       nil,
		"max_detection_seconds":        nil,
		"mean_detection_ratio":         nil,
	}
	items := []Object{}
	totalNS := new(big.Int)
	var maxNS *big.Int
	var totalFloat float64
	var maxFloat float64
	for _, alert := range alerts {
		detected, err := time.Parse(time.RFC3339Nano, Str(alert, "detected_at"))
		clk := Str(alert, "detection_clock")
		if Str(alert, "detected_at") == "" || err != nil || detected.After(asOf) || !knownDetectionClock(clk) {
			stats["missing_or_invalid_detection"] = Num(stats, "missing_or_invalid_detection") + 1
			continue
		}
		if detected.Before(from) || !detected.Before(to) {
			stats["outside_interval"] = Num(stats, "outside_interval") + 1
			continue
		}
		stats["cohort_alerts"] = Num(stats, "cohort_alerts") + 1
		switch clk {
		case "source_event":
			stats["source_event_clocks"] = Num(stats, "source_event_clocks") + 1
		case "source_sample":
			stats["source_sample_clocks"] = Num(stats, "source_sample_clocks") + 1
		case "local_evaluation":
			stats["local_evaluation_clocks"] = Num(stats, "local_evaluation_clocks") + 1
		}
		item := Clone(alert)
		item["recorded_detection_seconds"] = nil
		item["recorded_detection_nanoseconds"] = nil
		obsRaw := Str(alert, "observed_at")
		obs, obsErr := time.Parse(time.RFC3339Nano, obsRaw)
		status := "sample"
		switch {
		case obsRaw == "":
			status = "missing_observation"
			stats["missing_observation"] = Num(stats, "missing_observation") + 1
		case obsErr != nil || obs.After(detected) || obs.After(asOf):
			status = "invalid_observation"
			stats["invalid_observation"] = Num(stats, "invalid_observation") + 1
		default:
			ns := exactElapsedNanoseconds(obs, detected)
			item["recorded_detection_nanoseconds"] = ns.String()
			item["recorded_detection_seconds"] = exactSeconds(ns)
			lagSec := detected.Sub(obs).Seconds()
			totalFloat += lagSec
			if Num(stats, "detection_samples") == 0 || lagSec > maxFloat {
				maxFloat = lagSec
			}
			totalNS.Add(totalNS, ns)
			if maxNS == nil || ns.Cmp(maxNS) > 0 {
				maxNS = new(big.Int).Set(ns)
			}
			stats["detection_samples"] = Num(stats, "detection_samples") + 1
		}
		item["measurement_status"] = status
		items = append(items, item)
	}
	if n := Num(stats, "detection_samples"); n > 0 {
		stats["mean_detection_seconds"] = totalFloat / float64(n)
		stats["max_detection_seconds"] = maxFloat
		mean := new(big.Rat).SetFrac(totalNS, big.NewInt(n*1_000_000_000))
		stats["mean_detection_ratio"] = Object{"numerator": mean.Num().String(), "denominator": mean.Denom().String()}
	}
	return stats, items
}

func noiseDedupReport(alerts, incidents, receipts []Object, from, to, asOf time.Time) (Object, []Object) {
	linkedAlertIDs := map[string]bool{}
	for _, inc := range incidents {
		if aid := Str(inc, "alert_id"); aid != "" {
			linkedAlertIDs[aid] = true
		}
	}
	stats := Object{
		"scanned_alerts":               len(alerts),
		"scanned_receipts":             len(receipts),
		"cohort_alerts":                0,
		"outside_interval":             0,
		"actionable_alerts":            0,
		"incident_linked_alerts":       0,
		"acknowledged_alerts":          0,
		"maintenance_suppressed":       0,
		"retired_alerts":               0,
		"auto_recovered_unactioned":    0,
		"active_unactioned_alerts":     0,
		"actionable_rate_pct":          nil,
		"noise_or_unactioned_rate_pct": nil,
		"total_receipts":               0,
		"accepted_or_processed":        0,
		"quarantined_receipts":         0,
		"distinct_occurrences":         0,
		"coalesced_events":             0,
		"dedup_reduction_pct":          nil,
	}
	occKeys := map[string]bool{}
	for _, rc := range receipts {
		at, err := time.Parse(time.RFC3339Nano, Str(rc, "created_at"))
		if err != nil || at.After(asOf) || at.Before(from) || !at.Before(to) {
			continue
		}
		stats["total_receipts"] = Num(stats, "total_receipts") + 1
		if Str(rc, "status") == "quarantined" {
			stats["quarantined_receipts"] = Num(stats, "quarantined_receipts") + 1
			continue
		}
		stats["accepted_or_processed"] = Num(stats, "accepted_or_processed") + 1
		occ := Str(rc, "connector_id") + ":" + Str(rc, "condition_key") + ":" + Str(rc, "occurrence_id")
		occKeys[occ] = true
	}
	if processed := Num(stats, "accepted_or_processed"); processed > 0 {
		distinct := int64(len(occKeys))
		coalesced := processed - distinct
		if coalesced < 0 {
			coalesced = 0
		}
		stats["distinct_occurrences"] = distinct
		stats["coalesced_events"] = coalesced
		stats["dedup_reduction_pct"] = (float64(coalesced) * 100.0) / float64(processed)
	}

	items := []Object{}
	for _, alert := range alerts {
		stampStr := Str(alert, "detected_at")
		if stampStr == "" {
			stampStr = Str(alert, "created_at")
		}
		at, err := time.Parse(time.RFC3339Nano, stampStr)
		if err != nil || at.After(asOf) || at.Before(from) || !at.Before(to) {
			stats["outside_interval"] = Num(stats, "outside_interval") + 1
			continue
		}
		stats["cohort_alerts"] = Num(stats, "cohort_alerts") + 1
		aid := Str(alert, "id")
		incLinked := linkedAlertIDs[aid]
		acked := alert["acknowledged"] == true
		actionable := incLinked || acked
		routing := Str(alert, "routing")
		condState := Str(alert, "condition_evaluation_state")
		suppressed := routing == "maintenance_suppressed"
		retired := condState == "retired" || routing == "condition_retired"

		classification := "active_unactioned"
		switch {
		case actionable:
			classification = "actionable"
			stats["actionable_alerts"] = Num(stats, "actionable_alerts") + 1
		case suppressed:
			classification = "maintenance_suppressed"
			stats["maintenance_suppressed"] = Num(stats, "maintenance_suppressed") + 1
		case retired:
			classification = "detector_retired"
			stats["retired_alerts"] = Num(stats, "retired_alerts") + 1
		case Str(alert, "state") == "recovered":
			classification = "auto_recovered_unactioned"
			stats["auto_recovered_unactioned"] = Num(stats, "auto_recovered_unactioned") + 1
		default:
			stats["active_unactioned_alerts"] = Num(stats, "active_unactioned_alerts") + 1
		}
		if incLinked {
			stats["incident_linked_alerts"] = Num(stats, "incident_linked_alerts") + 1
		}
		if acked {
			stats["acknowledged_alerts"] = Num(stats, "acknowledged_alerts") + 1
		}
		item := Clone(alert)
		item["incident_linked"] = incLinked
		item["actionable"] = actionable
		item["noise_classification"] = classification
		items = append(items, item)
	}
	if cohort := Num(stats, "cohort_alerts"); cohort > 0 {
		stats["actionable_rate_pct"] = (float64(Num(stats, "actionable_alerts")) * 100.0) / float64(cohort)
		noiseCount := Num(stats, "maintenance_suppressed") + Num(stats, "retired_alerts") + Num(stats, "auto_recovered_unactioned")
		stats["noise_or_unactioned_rate_pct"] = (float64(noiseCount) * 100.0) / float64(cohort)
	}
	return stats, items
}

func pagingDeliveryReport(notices []Object, from, to, asOf time.Time) (Object, []Object) {
	stats := Object{
		"scanned_notifications":    len(notices),
		"cohort_notifications":     0,
		"outside_interval":         0,
		"gateway_accepted_count":   0,
		"delivered_callback_count": 0,
		"ambiguous_count":          0,
		"retry_count":              0,
		"dead_letter_count":        0,
		"cancelled_count":          0,
		"pending_count":            0,
		"human_acknowledged_count": 0,
		"delivery_confirmed_pct":   nil,
		"responder_engagement_pct": nil,
		"by_channel":               Object{},
	}
	items := []Object{}
	for _, n := range notices {
		at, err := time.Parse(time.RFC3339Nano, Str(n, "created_at"))
		if err != nil || at.After(asOf) || at.Before(from) || !at.Before(to) {
			stats["outside_interval"] = Num(stats, "outside_interval") + 1
			continue
		}
		stats["cohort_notifications"] = Num(stats, "cohort_notifications") + 1
		st := Str(n, "state")
		ds := Str(n, "delivery_state")
		if st == "gateway_accepted" || Str(n, "gateway_accepted_at") != "" {
			stats["gateway_accepted_count"] = Num(stats, "gateway_accepted_count") + 1
		}
		if ds == "delivered" {
			stats["delivered_callback_count"] = Num(stats, "delivered_callback_count") + 1
		}
		if ds == "ambiguous" {
			stats["ambiguous_count"] = Num(stats, "ambiguous_count") + 1
		}
		switch st {
		case "retry":
			stats["retry_count"] = Num(stats, "retry_count") + 1
		case "dead_letter":
			stats["dead_letter_count"] = Num(stats, "dead_letter_count") + 1
		case "cancelled":
			stats["cancelled_count"] = Num(stats, "cancelled_count") + 1
		case "pending", "dispatching":
			stats["pending_count"] = Num(stats, "pending_count") + 1
		}
		if Str(n, "ack_state") == "acknowledged" {
			stats["human_acknowledged_count"] = Num(stats, "human_acknowledged_count") + 1
		}
		ch := Str(n, "channel")
		if ch == "" {
			ch = "primary"
		}
		channels := stats["by_channel"].(Object)
		channels[ch] = Num(channels, ch) + 1
		item := Clone(n)
		item["measurement_status"] = st
		if ds != "" {
			item["measurement_status"] = st + ":" + ds
		}
		items = append(items, item)
	}
	if cohort := Num(stats, "cohort_notifications"); cohort > 0 {
		stats["delivery_confirmed_pct"] = (float64(Num(stats, "delivered_callback_count")) * 100.0) / float64(cohort)
		stats["responder_engagement_pct"] = (float64(Num(stats, "human_acknowledged_count")) * 100.0) / float64(cohort)
	}
	return stats, items
}
