package platform

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
)

const reportRowLimit = 2000

var errReportLimit = errors.New("report exceeds synchronous metadata budget")

// Reports never select narrative bodies, histories, source evidence or credentials.
var reportFields = map[string][]string{
	"incident_outcomes": incidentOutcomeReportFields(),
	"incidents":         {"id", "number", "site", "state", "priority", "owner", "alert_id", "created_at", "restored_at", "closed_at", "reopened_at"},
	"alerts":            {"id", "asset_name", "site", "state", "severity", "origin", "occurrence_id", "created_at", "detected_at", "detection_clock", "observed_at", "received_at", "routing", "recovery_reason", "recovered_at", "maintenance_id", "policy_id", "condition_evaluation_state", "acknowledged", "acknowledged_by", "acknowledged_at"},
	"notifications":     {"id", "alert_id", "site", "stage", "channel", "route", "state", "delivery_state", "attempts", "gateway_accepted_at", "created_at", "last_error", "ack_state", "acknowledged_by_id", "acknowledged_at", "ack_source"},
	"assets":            {"id", "name", "site", "state", "connector_id", "source_id", "last_seen", "monitoring_profile"},
	"connectors":        {"id", "name", "site", "state", "last_seen", "source_time"},
	"services":          {"id", "name", "site", "criticality", "slo_policy"},
}

func (t *Tx) reportRows(ctx context.Context, table string, m Membership, site string) ([]Object, error) {
	fields, ok := reportFields[table]
	if !ok {
		return nil, ErrNotFound
	}
	if table == "incident_outcomes" {
		table = "incidents"
	}
	out := []Object{}
	if t.sql != nil {
		projection := []string{}
		for _, field := range fields {
			if field == "monitoring_profile" {
				projection = append(projection, "'monitoring_profile',jsonb_build_object('name',data->'monitoring_profile'->'name','revision',data->'monitoring_profile'->'revision','activated_at',data->'monitoring_profile'->'activated_at','checks',data->'monitoring_profile'->'checks')")
				continue
			}
			projection = append(projection, "'"+field+"',data->'"+field+"'")
		}
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, "SELECT jsonb_build_object("+strings.Join(projection, ",")+") FROM "+table+` WHERE workspace_id=$1
 AND ($2='' OR data->>'site'=$2) AND (cardinality($3::text[])=0 OR data->>'site'=ANY($3::text[])) ORDER BY id LIMIT $4`, t.WS, site, sites, reportRowLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		page, err := t.Page(ctx, table, PageOptions{Limit: 200, Site: site, AllowedSites: m.Sites})
		for err == nil {
			for _, row := range page.Items {
				projected := Object{}
				for _, field := range fields {
					if field == "monitoring_profile" {
						profile := monitoringProfile(row, field)
						projected[field] = Object{"name": profile["name"], "revision": profile["revision"], "activated_at": profile["activated_at"], "checks": profile["checks"]}
						continue
					}
					projected[field] = row[field]
				}
				out = append(out, projected)
			}
			if len(out) > reportRowLimit || page.NextCursor == "" {
				break
			}
			page, err = t.Page(ctx, table, PageOptions{Limit: 200, Cursor: page.NextCursor, Site: site, AllowedSites: m.Sites})
		}
		if err != nil {
			return nil, err
		}
	}
	if len(out) > reportRowLimit {
		return nil, errReportLimit
	}
	return out, nil
}

func incidentReport(rows []Object, from, to, asOf time.Time) (Object, []Object) {
	stats := Object{"scanned_records": len(rows), "cohort_incidents": 0, "missing_or_invalid_opening": 0, "outside_interval": 0,
		"restoration_samples": 0, "not_currently_restored": 0, "missing_restoration": 0, "invalid_restoration": 0,
		"mean_recorded_restoration_seconds": nil}
	items := []Object{}
	var total float64
	closure, closureTotal := newClosureSummary(), new(big.Int)
	stats["closure"] = closure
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
		item := Clone(row)
		recordIncidentClosure(item, opened, asOf, closure, closureTotal)
		item["recorded_restoration_seconds"] = nil
		status := "sample"
		restored, err := time.Parse(time.RFC3339Nano, Str(row, "restored_at"))
		switch {
		case Str(row, "state") != "resolved" && Str(row, "state") != "closed":
			status = "not_currently_restored"
		case Str(row, "restored_at") == "":
			status = "missing_restoration"
		case err != nil || restored.Before(opened) || restored.After(asOf):
			status = "invalid_restoration"
		default:
			seconds := restored.Sub(opened).Seconds()
			item["recorded_restoration_seconds"] = seconds
			total += seconds
			stats["restoration_samples"] = Num(stats, "restoration_samples") + 1
		}
		if status != "sample" {
			stats[status] = Num(stats, status) + 1
		}
		item["measurement_status"] = status
		items = append(items, item)
	}
	if samples := Num(stats, "restoration_samples"); samples > 0 {
		stats["mean_recorded_restoration_seconds"] = total / float64(samples)
	}
	finishClosureSummary(closure, closureTotal)
	return stats, items
}

func telemetryFreshness(row Object, asOf time.Time, budget time.Duration) string {
	if Str(row, "last_seen") == "" {
		return "never_observed"
	}
	stamp, err := time.Parse(time.RFC3339Nano, Str(row, "last_seen"))
	if err != nil {
		return "invalid_timestamp"
	}
	if stamp.After(asOf.Add(time.Minute)) {
		return "clock_skewed"
	}
	if asOf.Sub(stamp) > budget {
		return "stale"
	}
	return "current"
}

func coverageReport(assets, connectors []Object, asOf time.Time) (Object, []Object) {
	stats := Object{"assets": len(assets), "connectors": len(connectors), "bound_assets": 0, "unbound_assets": 0,
		"unverified_connector_bindings": 0, "current_assets": 0, "unknown_observed_assets": 0,
		"current_connector_heartbeats": 0, "disabled_connectors": 0,
		"asset_freshness": Object{}, "connector_freshness": Object{}}
	items := []Object{}
	known := map[string]Object{}
	for _, row := range connectors {
		known[Str(row, "id")] = row
		freshness := telemetryFreshness(row, asOf, 2*time.Minute)
		if Str(row, "state") == "disabled" {
			freshness = "disabled"
			stats["disabled_connectors"] = Num(stats, "disabled_connectors") + 1
		} else if freshness == "current" {
			stats["current_connector_heartbeats"] = Num(stats, "current_connector_heartbeats") + 1
		}
		counts := stats["connector_freshness"].(Object)
		counts[freshness] = Num(counts, freshness) + 1
		item := Clone(row)
		item["kind"], item["freshness"] = "connector", freshness
		items = append(items, item)
	}
	for _, row := range assets {
		binding := "unbound"
		if Str(row, "connector_id") != "" && Str(row, "source_id") != "" {
			binding = "bound"
			stats["bound_assets"] = Num(stats, "bound_assets") + 1
			if known[Str(row, "connector_id")] == nil {
				binding = "unverified_in_scope"
				stats["unverified_connector_bindings"] = Num(stats, "unverified_connector_bindings") + 1
			}
		} else {
			stats["unbound_assets"] = Num(stats, "unbound_assets") + 1
		}
		freshness := telemetryFreshness(row, asOf, 5*time.Minute)
		counts := stats["asset_freshness"].(Object)
		counts[freshness] = Num(counts, freshness) + 1
		if freshness == "current" {
			stats["current_assets"] = Num(stats, "current_assets") + 1
		}
		state := Str(row, "state")
		if state == "" || state == "unknown" {
			stats["unknown_observed_assets"] = Num(stats, "unknown_observed_assets") + 1
		}
		item := Clone(row)
		item["kind"], item["freshness"], item["binding_status"], item["observed_state"] = "asset", freshness, binding, state
		if freshness != "current" {
			item["state"] = "unknown"
		}
		items = append(items, item)
	}
	return stats, items
}

// Text cells are bounded and neutralized even when whitespace hides a formula.
func csvCell(text string) string {
	runes := []rune(text)
	if len(runes) > 1024 {
		text = string(runes[:1024]) + "…"
	}
	trimmed := strings.TrimLeftFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
	if strings.ContainsAny(text, "\t\r\n") || (trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0]))) {
		return "'" + text
	}
	return text
}

func reportCSV(report Object, items []Object) ([]byte, error) {
	fields := []string{"id", "number", "site", "state", "priority", "owner", "created_at", "restored_at", "closed_at", "measurement_status", "recorded_restoration_seconds", "reopened_at", "closure_measurement_status", "recorded_closure_seconds", "recorded_closure_nanoseconds"}
	if Str(report, "kind") == "coverage" {
		fields = []string{"kind", "id", "name", "site", "state", "observed_state", "freshness", "binding_status", "connector_id", "source_id", "last_seen", "source_time", "check_key", "coverage_state", "source_status", "profile_revision", "expected_checks", "current_checks", "max_age_seconds", "observed_at", "sampled_at", "received_at"}
	}
	if Str(report, "kind") == "acknowledgements" {
		fields = []string{"id", "asset_name", "site", "state", "severity", "origin", "occurrence_id", "detected_at", "detection_clock", "in_detection_cohort", "measurement_status", "first_human_ack_at", "first_human_ack_by_id", "first_human_ack_source", "first_human_ack_notification_id", "first_human_ack_escalation_stage", "recorded_acknowledgement_seconds", "recorded_acknowledgement_nanoseconds", "human_ack_evidence_records", "invalid_human_ack_evidence_records"}
	}
	if Str(report, "kind") == "outcomes" {
		fields = []string{"id", "number", "site", "state", "priority", "created_at", "outcome", "measurement_status", "occurred_at", "basis", "proposal_id", "episode_id", "requested_by", "requested_at", "approved_by", "approved_at", "approved_outcome_seconds", "approved_outcome_nanoseconds"}
	}
	if Str(report, "kind") == "sla" {
		fields = []string{"id", "name", "site", "criticality", "component_count", "slo_configured", "slo_policy_name", "target_availability_pct", "unknown_handling", "exclude_maintenance", "compliance_status", "burn_alert_state", "available_seconds", "unavailable_seconds", "unknown_seconds", "excluded_maintenance_seconds", "eligible_seconds", "measured_availability_pct", "remaining_error_budget_seconds"}
	}
	if Str(report, "kind") == "mttd" {
		fields = []string{"id", "asset_name", "site", "state", "severity", "origin", "occurrence_id", "detection_clock", "observed_at", "detected_at", "measurement_status", "recorded_detection_seconds", "recorded_detection_nanoseconds"}
	}
	if Str(report, "kind") == "noise" {
		fields = []string{"id", "asset_name", "site", "state", "severity", "origin", "occurrence_id", "routing", "condition_evaluation_state", "acknowledged", "incident_linked", "actionable", "noise_classification", "detected_at", "created_at", "recovered_at"}
	}
	if Str(report, "kind") == "paging" {
		fields = []string{"id", "alert_id", "site", "stage", "channel", "route", "state", "delivery_state", "attempts", "ack_state", "acknowledged_by_id", "acknowledged_at", "ack_source", "gateway_accepted_at", "created_at", "last_error"}
	}
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	header := append([]string{"report_id", "workspace_id", "as_of", "from", "to"}, fields...)
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	for _, item := range items {
		row := []string{Str(report, "report_id"), Str(report, "workspace_id"), Str(report, "as_of"), Str(report, "from"), Str(report, "to")}
		for _, key := range fields {
			cell := ""
			if v := item[key]; v != nil {
				cell = fmt.Sprint(v)
			}
			row = append(row, csvCell(cell))
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return out.Bytes(), writer.Error()
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	kind, format, site := r.PathValue("report"), r.URL.Query().Get("format"), r.URL.Query().Get("site")
	if kind != "incidents" && kind != "coverage" && kind != "acknowledgements" && kind != "outcomes" && kind != "sla" && kind != "mttd" && kind != "noise" && kind != "paging" {
		problem(w, 404, "not_found", "The report is unavailable.")
		return
	}
	for key, values := range r.URL.Query() {
		if len(values) != 1 || len(values[0]) > 256 || (key != "format" && key != "site" && !(kind != "coverage" && (key == "from" || key == "to"))) {
			problem(w, 400, "invalid_request", "Supply one bounded value for each supported report parameter.")
			return
		}
	}
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		problem(w, 400, "invalid_request", "Choose json or csv format.")
		return
	}
	if site != "" && !visible(m, Object{"site": site}) {
		problem(w, 404, "not_found", "The site is unavailable.")
		return
	}
	var from, to time.Time
	if kind != "coverage" {
		var err error
		from, err = time.Parse(time.RFC3339Nano, r.URL.Query().Get("from"))
		to, _ = time.Parse(time.RFC3339Nano, r.URL.Query().Get("to"))
		if err != nil || to.IsZero() || !from.Before(to) || to.Sub(from) > 366*24*time.Hour {
			problem(w, 400, "invalid_interval", "Supply explicit from/to timestamps with timezone, at most 366 days apart. The cohort interval is [from, to).")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result := Object{"report_id": ID(), "workspace_id": m.ID, "kind": kind, "site": site, "allowed_sites": m.Sites, "row_limit_per_collection": reportRowLimit, "truncated": false}
	var items []Object
	var csvBytes []byte
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		result["as_of"] = Stamp(t.now)
		var stats Object
		if kind == "incidents" {
			rows, err := t.reportRows(ctx, "incidents", m, site)
			if err != nil {
				return err
			}
			stats, items = incidentReport(rows, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "incident-opening-to-current-closure-v1"
			result["measurement_note"] = "Opening cohort [from,to), evaluated at as_of. Existing restoration duration uses currently resolved/closed records. Closure separately requires current closed state and a valid latest closed_at at or after the latest valid reopening. Durations run from original opening; restoration/closure may occur after to. Each mean has its own sample denominator; non-current, missing and invalid evidence is counted separately. Closure uses exact decimal seconds/nanoseconds and a rational mean. Site scope applies; queue search/status/priority/owner filters do not apply. This measures recorded coordination time, not verified restoration, service availability or outage duration."
		} else if kind == "outcomes" {
			rows, err := t.reportRows(ctx, "incident_outcomes", m, site)
			if err != nil {
				return err
			}
			if err = t.prepareOutcomeReport(ctx, rows, m, from, to); err != nil {
				return err
			}
			stats, items = incidentOutcomeReport(rows, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "incident-opening-to-approved-outcomes-v1"
			result["measurement_note"] = "Opening cohort [from,to), evaluated at as_of. Restoration and resolution have separate independently approved evidence and sample denominators. Each duration runs from original incident opening to its current episode's approved outcome timestamp; outcomes may occur after to. Resolution uses the recorded resolved transition, never closure. Open, unverified, previous-episode, changed/restricted-scope and invalid evidence are counted separately. Decimal seconds/nanoseconds and rational means preserve exact precision. Confirmed bases describe reviewed operator or external assertions, not automated proof of service availability. Two outcome rows per cohort incident."
		} else if kind == "acknowledgements" {
			alerts, err := t.reportRows(ctx, "alerts", m, site)
			if err != nil {
				return err
			}
			notices, err := t.reportRows(ctx, "notifications", m, site)
			if err != nil {
				return err
			}
			stats, items = acknowledgementReport(alerts, notices, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "detection-to-first-human-ack-v1"
			result["measurement_note"] = "Detection cohort [from,to), evaluated at as_of. One sample per alert occurrence uses its retained first-firing timestamp and earliest valid console or exact-site notification human acknowledgement, including escalations; acknowledgement may occur after to. Gateway acceptance and delivery do not count. Unknown detection rows cannot be assigned to the interval and are returned separately; unacknowledged firing and recovered records and invalid evidence remain explicit. Durations are exact decimal seconds/nanosecond strings; the mean is an exact rational number of seconds. Source clocks and local receipt clocks are declared per row. This measures recorded response time, not verified outage duration or availability."
		} else if kind == "sla" {
			services, err := t.reportRows(ctx, "services", m, site)
			if err != nil {
				return err
			}
			sort.Slice(services, func(i, j int) bool {
				ni, nj := Str(services[i], "name"), Str(services[j], "name")
				if ni != nj {
					return ni < nj
				}
				return Str(services[i], "id") < Str(services[j], "id")
			})
			stats = Object{
				"cohort_services":                len(services),
				"with_active_slo":                0,
				"compliant_services":             0,
				"breached_services":              0,
				"insufficient_evidence_services": 0,
				"no_slo_services":                0,
				"mean_measured_availability_pct": nil,
			}
			items = []Object{}
			var availSum float64
			availSamples := 0
			for _, svc := range services {
				breakdown, sli, pol, _, meta, err := t.computeServiceSLO(ctx, m, svc, from, to)
				if err != nil {
					return err
				}
				compliance := "no_slo"
				if pol != nil {
					stats["with_active_slo"] = Num(stats, "with_active_slo") + 1
					if sli["measured_availability_pct"] == nil {
						compliance = "insufficient_evidence"
						stats["insufficient_evidence_services"] = Num(stats, "insufficient_evidence_services") + 1
					} else {
						pct := numFloat(sli, "measured_availability_pct")
						availSum += pct
						availSamples++
						if pct >= pol.TargetAvailabilityPct {
							compliance = "compliant"
							stats["compliant_services"] = Num(stats, "compliant_services") + 1
						} else {
							compliance = "breached"
							stats["breached_services"] = Num(stats, "breached_services") + 1
						}
					}
				} else {
					stats["no_slo_services"] = Num(stats, "no_slo_services") + 1
					if sli["measured_availability_pct"] != nil {
						availSum += numFloat(sli, "measured_availability_pct")
						availSamples++
					}
				}
				row := Object{
					"id":                             Str(svc, "id"),
					"name":                           Str(svc, "name"),
					"site":                           Str(svc, "site"),
					"criticality":                    Str(svc, "criticality"),
					"component_count":                meta["component_count"],
					"slo_configured":                 pol != nil,
					"slo_policy_name":                Str(sli, "policy_name"),
					"target_availability_pct":        sli["target_availability_pct"],
					"unknown_handling":               Str(sli, "unknown_handling"),
					"exclude_maintenance":            pol != nil && pol.ExcludeMaintenance,
					"compliance_status":              compliance,
					"burn_alert_state":               Str(sli, "burn_alert_state"),
					"available_seconds":              breakdown.availableSeconds,
					"unavailable_seconds":            breakdown.unavailableSeconds,
					"unknown_seconds":                breakdown.unknownSeconds,
					"excluded_maintenance_seconds":   breakdown.excludedMaintenanceSeconds,
					"eligible_seconds":               sli["eligible_seconds"],
					"measured_availability_pct":      sli["measured_availability_pct"],
					"remaining_error_budget_seconds": sli["remaining_error_budget_seconds"],
				}
				items = append(items, row)
			}
			if availSamples > 0 {
				stats["mean_measured_availability_pct"] = availSum / float64(availSamples)
			}
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "service-availability-interval-sla-v1"
			result["measurement_note"] = "Deterministic service-level interval compliance over [from, to), evaluated at as_of across approved asset_service_links, monitoring observation windows, availability alerts, and approved maintenance exclusions. Unmonitored/stale spans remain unknown_seconds; insufficient evidence never becomes compliant."
		} else if kind == "mttd" {
			alerts, err := t.reportRows(ctx, "alerts", m, site)
			if err != nil {
				return err
			}
			stats, items = mttdReport(alerts, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "observation-to-first-detection-mttd-v1"
			result["measurement_note"] = "Detection cohort [from, to), evaluated at as_of. Computes observed_at to first-firing detected_at in exact integer nanoseconds while separating source_event, source_sample, and local_evaluation clocks. Missing or inverted clocks remain excluded from means."
		} else if kind == "noise" {
			alerts, err := t.reportRows(ctx, "alerts", m, site)
			if err != nil {
				return err
			}
			incidents, err := t.reportRows(ctx, "incidents", m, site)
			if err != nil {
				return err
			}
			connectors, err := t.reportRows(ctx, "connectors", m, site)
			if err != nil {
				return err
			}
			receipts, err := t.reportEventReceipts(ctx, connectors)
			if err != nil {
				return err
			}
			stats, items = noiseDedupReport(alerts, incidents, receipts, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "alert-actionability-and-receipt-dedup-v1"
			result["measurement_note"] = "Evaluated over [from, to) at as_of across permitted event_receipts, alerts, and incident links. Separates actionable (incident-linked or human-acknowledged) alerts from maintenance-suppressed, retired-rule, and unactioned auto-recovered alerts, and measures occurrence deduplication reduction."
		} else if kind == "paging" {
			notices, err := t.reportRows(ctx, "notifications", m, site)
			if err != nil {
				return err
			}
			stats, items = pagingDeliveryReport(notices, from, to, t.now)
			result["from"], result["to"] = Stamp(from), Stamp(to)
			result["formula_version"] = "paging-delivery-and-engagement-v1"
			result["measurement_note"] = "Notification creation cohort [from, to), evaluated at as_of. Separates local gateway acceptance, confirmed gateway delivery callbacks, ambiguous/retry/dead-letter failures, and human responder acknowledgements."
		} else {
			assets, err := t.reportRows(ctx, "assets", m, site)
			if err != nil {
				return err
			}
			connectors, err := t.reportRows(ctx, "connectors", m, site)
			if err != nil {
				return err
			}
			stats, items = coverageReport(assets, connectors, t.now)
			evidence, err := t.reportCheckEvidence(ctx, assets)
			if err != nil {
				return err
			}
			stats["profiled_assets"], stats["unprofiled_assets"], stats["covered_assets"], stats["expected_checks"], stats["current_checks"] = 0, 0, 0, 0, 0
			stats["check_coverage_states"] = Object{}
			assetItems := map[string]Object{}
			for _, item := range items {
				if Str(item, "kind") == "asset" {
					assetItems[Str(item, "id")] = item
				}
			}
			for _, asset := range assets {
				view := coverageView(asset, evidence[Str(asset, "id")], t.now)
				if Str(view, "status") == "unprofiled" {
					stats["unprofiled_assets"] = Num(stats, "unprofiled_assets") + 1
				} else {
					stats["profiled_assets"] = Num(stats, "profiled_assets") + 1
				}
				if Str(view, "status") == "covered" {
					stats["covered_assets"] = Num(stats, "covered_assets") + 1
				}
				for _, key := range []string{"expected_checks", "current_checks"} {
					stats[key] = Num(stats, key) + Num(view, key)
				}
				if item := assetItems[Str(asset, "id")]; item != nil {
					delete(item, "monitoring_profile")
					item["coverage_state"] = view["status"]
					item["expected_checks"], item["current_checks"], item["profile_revision"] = view["expected_checks"], view["current_checks"], view["profile_revision"]
				}
				for _, check := range view["checks"].([]Object) {
					counts := stats["check_coverage_states"].(Object)
					status := Str(check, "coverage_state")
					counts[status] = Num(counts, status) + 1
					row := Clone(check)
					row["kind"], row["id"], row["name"], row["site"], row["check_key"], row["profile_revision"] = "check", Str(asset, "id"), Str(asset, "name"), Str(asset, "site"), check["key"], view["profile_revision"]
					items = append(items, row)
				}
			}
			result["measurement_note"] = "Approved expected-check denominator and periodic reconciliation/sample evidence at as_of. Profiles require independent approval; earlier samples stay before_profile. Per-check freshness budgets are explicit; missing, disabled, error, stale and unprofiled states remain gaps. Collector heartbeat (120s) and event-fed freshness (300s) are separate evidence. Check coverage does not certify device health, historical uptime or service availability. Up to 32 check records per scoped asset; no partial report."
		}
		result["summary"], result["items"] = stats, items
		if format == "csv" {
			var err error
			csvBytes, err = reportCSV(result, items)
			if err != nil {
				return err
			}
		}
		return t.Audit(ctx, p.Name, "report."+format, Str(result, "report_id"), Object{"kind": kind, "site": site, "allowed_sites": m.Sites, "rows": len(items), "as_of": result["as_of"], "from": result["from"], "to": result["to"]})
	})
	if errors.Is(err, errReportLimit) {
		problem(w, 413, "report_limit", "The synchronous report exceeds 2,000 scoped records per collection. Narrow the site scope. No partial report was produced.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="noc-`+kind+`-`+Str(result, "report_id")+`.csv"`)
		w.Header().Set("X-NOC-Report-ID", Str(result, "report_id"))
		_, _ = w.Write(csvBytes)
		return
	}
	respond(w, 200, result)
}
