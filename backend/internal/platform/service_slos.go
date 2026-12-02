package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const maxSLOWindowDays = 90
const maxServiceComponentsForAvailability = 200

// ServiceSLOPolicy governs an independently approved service availability
// objective, denominator handling, and deterministic error-budget burn rules
// (INT-009 through INT-012).
type ServiceSLOPolicy struct {
	Name                   string  `json:"name"`
	TargetAvailabilityPct  float64 `json:"target_availability_pct"`
	WindowDays             int     `json:"window_days"`
	ExcludeMaintenance     bool    `json:"exclude_maintenance"`
	UnknownHandling        string  `json:"unknown_handling"` // "exclude" or "count_as_bad"
	FastBurnThreshold      float64 `json:"fast_burn_threshold"`
	SlowBurnThreshold      float64 `json:"slow_burn_threshold"`
	QualificationEvidence  string  `json:"qualification_evidence"`
}

func parseServiceSLOPolicy(raw string) (ServiceSLOPolicy, error) {
	var policy ServiceSLOPolicy
	if len(raw) > 8000 || !utf8.ValidString(raw) || evidence.Strict([]byte(raw), &policy) != nil {
		return policy, fmt.Errorf("invalid SLO policy JSON")
	}
	if !exactTelemetryKeys([]byte(raw), "name", "target_availability_pct", "window_days", "exclude_maintenance", "unknown_handling", "fast_burn_threshold", "slow_burn_threshold", "qualification_evidence") {
		return policy, fmt.Errorf("invalid or missing SLO policy fields")
	}
	policy.Name = strings.TrimSpace(policy.Name)
	policy.QualificationEvidence = strings.TrimSpace(policy.QualificationEvidence)
	if policy.Name == "" || utf8.RuneCountInString(policy.Name) > 128 || policy.QualificationEvidence == "" || utf8.RuneCountInString(policy.QualificationEvidence) > 2000 {
		return policy, fmt.Errorf("SLO policy requires name and qualification_evidence")
	}
	if math.IsNaN(policy.TargetAvailabilityPct) || math.IsInf(policy.TargetAvailabilityPct, 0) || policy.TargetAvailabilityPct <= 0 || policy.TargetAvailabilityPct >= 100 {
		return policy, fmt.Errorf("target_availability_pct must be strictly between 0 and 100")
	}
	if policy.WindowDays < 1 || policy.WindowDays > maxSLOWindowDays {
		return policy, fmt.Errorf("window_days must be 1 to 90")
	}
	if policy.UnknownHandling != "exclude" && policy.UnknownHandling != "count_as_bad" {
		return policy, fmt.Errorf("unknown_handling must be 'exclude' or 'count_as_bad'")
	}
	if math.IsNaN(policy.FastBurnThreshold) || math.IsInf(policy.FastBurnThreshold, 0) || math.IsNaN(policy.SlowBurnThreshold) || math.IsInf(policy.SlowBurnThreshold, 0) || policy.SlowBurnThreshold <= 0 || policy.FastBurnThreshold < policy.SlowBurnThreshold {
		return policy, fmt.Errorf("burn thresholds must be finite positive numbers with fast_burn_threshold >= slow_burn_threshold")
	}
	return policy, nil
}

func serviceSLOHash(candidate Object) string {
	canon := Object{}
	for _, key := range []string{"policy", "service_id", "site", "revision", "requested_by", "requested_at", "reason"} {
		canon[key] = candidate[key]
	}
	var normalized Object
	if json.Unmarshal(Marshal(canon), &normalized) != nil {
		return ""
	}
	return HashToken(string(Marshal(normalized)))
}

type timeSpan struct {
	start, end time.Time
}

func spanContains(spans []timeSpan, at time.Time) bool {
	for _, span := range spans {
		if !at.Before(span.start) && at.Before(span.end) {
			return true
		}
	}
	return false
}

type componentAvailabilityModel struct {
	assetID     string
	observed    []timeSpan
	unavailable []timeSpan
	maintenance []timeSpan
}

func parseWindowInterval(r *http.Request, now time.Time, defaultDays int) (time.Time, time.Time, error) {
	q := r.URL.Query()
	for key, values := range q {
		if len(values) != 1 || (key != "window" && key != "from" && key != "to") || values[0] == "" {
			return time.Time{}, time.Time{}, fmt.Errorf("unsupported availability query parameter")
		}
	}
	if q.Has("window") && (q.Has("from") || q.Has("to")) {
		return time.Time{}, time.Time{}, fmt.Errorf("specify either window or from/to")
	}
	if q.Has("from") || q.Has("to") {
		if !q.Has("from") || !q.Has("to") {
			return time.Time{}, time.Time{}, fmt.Errorf("both from and to are required")
		}
		from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
		if err1 != nil || err2 != nil || !to.After(from) || to.After(now.Add(time.Minute)) || to.Sub(from) > maxSLOWindowDays*24*time.Hour {
			return time.Time{}, time.Time{}, fmt.Errorf("availability window must be positive and at most 90 days")
		}
		return from.UTC(), to.UTC(), nil
	}
	dur := time.Duration(defaultDays) * 24 * time.Hour
	if dur <= 0 {
		dur = 24 * time.Hour
	}
	if q.Has("window") {
		switch q.Get("window") {
		case "1h":
			dur = time.Hour
		case "24h":
			dur = 24 * time.Hour
		case "7d":
			dur = 7 * 24 * time.Hour
		case "30d":
			dur = 30 * 24 * time.Hour
		default:
			return time.Time{}, time.Time{}, fmt.Errorf("window must be 1h, 24h, 7d, or 30d")
		}
	}
	return now.UTC().Add(-dur), now.UTC(), nil
}

func (t *Tx) buildComponentModels(ctx context.Context, m Membership, serviceID string, from, to time.Time, excludeMaintenance bool) ([]componentAvailabilityModel, bool, error) {
	links, err := t.All(ctx, "asset_service_links")
	if err != nil {
		return nil, false, err
	}
	assetIDs := []string{}
	seenAssets := map[string]bool{}
	for _, link := range links {
		if Str(link, "service_id") != serviceID || Str(link, "state") != "approved" {
			continue
		}
		aid := Str(link, "asset_id")
		if aid == "" || seenAssets[aid] {
			continue
		}
		seenAssets[aid] = true
		assetIDs = append(assetIDs, aid)
	}
	sort.Strings(assetIDs)
	truncated := false
	if len(assetIDs) > maxServiceComponentsForAvailability {
		assetIDs = assetIDs[:maxServiceComponentsForAvailability]
		truncated = true
	}
	alerts, err := t.All(ctx, "alerts")
	if err != nil {
		return nil, false, err
	}
	maintenanceRows, err := t.All(ctx, "maintenance")
	if err != nil {
		return nil, false, err
	}
	models := make([]componentAvailabilityModel, 0, len(assetIDs))
	for _, aid := range assetIDs {
		asset, err := t.Get(ctx, "assets", aid)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return nil, false, err
		}
		if !visible(m, asset) {
			continue
		}
		model := componentAvailabilityModel{assetID: aid}
		profile := monitoringProfile(asset, "monitoring_profile")
		if len(profile) > 0 {
			obsStart := from
			if act, err := time.Parse(time.RFC3339Nano, Str(profile, "activated_at")); err == nil && act.After(obsStart) {
				obsStart = act
			}
			obsEnd := to
			if lastSeen, err := time.Parse(time.RFC3339Nano, Str(asset, "last_seen")); err == nil {
				// Bound trustworthy coverage to recent observation + configured grace (default 15m).
				freshBound := lastSeen.Add(15 * time.Minute)
				if freshBound.Before(obsEnd) {
					obsEnd = freshBound
				}
			} else {
				// Never monitored yet -> zero observed coverage.
				obsEnd = obsStart
			}
			if obsEnd.After(obsStart) {
				model.observed = append(model.observed, timeSpan{start: obsStart, end: obsEnd})
			}
		}
		for _, alert := range alerts {
			if Str(alert, "asset_id") != aid {
				continue
			}
			if sk := Str(alert, "signal_kind"); sk == "performance" || sk == "security" {
				continue
			}
			startAt, err := time.Parse(time.RFC3339Nano, Str(alert, "detected_at"))
			if err != nil {
				startAt, err = time.Parse(time.RFC3339Nano, Str(alert, "created_at"))
				if err != nil {
					continue
				}
			}
			endAt := to
			if Str(alert, "state") == "recovered" {
				for _, rk := range []string{"recovered_at", "observed_at", "updated_at"} {
					if recAt, err := time.Parse(time.RFC3339Nano, Str(alert, rk)); err == nil {
						endAt = recAt
						break
					}
				}
			}
			if startAt.Before(from) {
				startAt = from
			}
			if endAt.After(to) {
				endAt = to
			}
			if endAt.After(startAt) {
				model.unavailable = append(model.unavailable, timeSpan{start: startAt, end: endAt})
				// An active or recovered availability alert is itself direct observation during that span.
				model.observed = append(model.observed, timeSpan{start: startAt, end: endAt})
			}
		}
		if excludeMaintenance {
			for _, w := range maintenanceRows {
				if Str(w, "asset_id") != aid {
					continue
				}
				st := Str(w, "state")
				if st != "approved" && st != "active" && st != "expired" {
					continue
				}
				wStart, err1 := time.Parse(time.RFC3339Nano, Str(w, "starts_at"))
				wEnd, err2 := time.Parse(time.RFC3339Nano, Str(w, "ends_at"))
				if err1 != nil || err2 != nil {
					continue
				}
				if wStart.Before(from) {
					wStart = from
				}
				if wEnd.After(to) {
					wEnd = to
				}
				if wEnd.After(wStart) {
					model.maintenance = append(model.maintenance, timeSpan{start: wStart, end: wEnd})
				}
			}
		}
		models = append(models, model)
	}
	return models, truncated, nil
}

type availabilityBreakdown struct {
	availableSeconds           float64
	unavailableSeconds         float64
	unknownSeconds             float64
	excludedMaintenanceSeconds float64
}

func evaluateIntervalBreakdown(models []componentAvailabilityModel, from, to time.Time) availabilityBreakdown {
	totalSec := to.Sub(from).Seconds()
	if len(models) == 0 || totalSec <= 0 {
		return availabilityBreakdown{unknownSeconds: math.Max(0, totalSec)}
	}
	pointsMap := map[int64]time.Time{from.UnixNano(): from, to.UnixNano(): to}
	addSpan := func(s timeSpan) {
		if s.end.After(from) && s.start.Before(to) {
			st, en := s.start, s.end
			if st.Before(from) {
				st = from
			}
			if en.After(to) {
				en = to
			}
			pointsMap[st.UnixNano()] = st
			pointsMap[en.UnixNano()] = en
		}
	}
	for _, m := range models {
		for _, s := range m.observed {
			addSpan(s)
		}
		for _, s := range m.unavailable {
			addSpan(s)
		}
		for _, s := range m.maintenance {
			addSpan(s)
		}
	}
	points := make([]time.Time, 0, len(pointsMap))
	for _, pt := range pointsMap {
		points = append(points, pt)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Before(points[j]) })

	var out availabilityBreakdown
	for i := 0; i+1 < len(points); i++ {
		segStart, segEnd := points[i], points[i+1]
		dt := segEnd.Sub(segStart).Seconds()
		if dt <= 0 {
			continue
		}
		allMaint := true
		anyUnavail := false
		allObserved := true
		for _, m := range models {
			inMaint := spanContains(m.maintenance, segStart)
			if !inMaint {
				allMaint = false
			}
			if spanContains(m.unavailable, segStart) && !inMaint {
				anyUnavail = true
			}
			if !spanContains(m.observed, segStart) && !inMaint {
				allObserved = false
			}
		}
		switch {
		case allMaint:
			out.excludedMaintenanceSeconds += dt
		case anyUnavail:
			out.unavailableSeconds += dt
		case allObserved:
			out.availableSeconds += dt
		default:
			out.unknownSeconds += dt
		}
	}
	return out
}

func computeSLOBudget(policy *ServiceSLOPolicy, b, shortB availabilityBreakdown, windowSec, shortSec float64) Object {
	out := Object{"slo_configured": policy != nil}
	observed := b.availableSeconds + b.unavailableSeconds
	out["observed_seconds"] = observed
	if policy == nil {
		var pct any
		if observed > 0 {
			pct = (b.availableSeconds / observed) * 100.0
		}
		out["measured_availability_pct"] = pct
		out["burn_alert_state"] = "slo_not_configured"
		return out
	}
	eligible := observed
	bad := b.unavailableSeconds
	shortEligible := shortB.availableSeconds + shortB.unavailableSeconds
	shortBad := shortB.unavailableSeconds
	if policy.UnknownHandling == "count_as_bad" {
		eligible += b.unknownSeconds
		bad += b.unknownSeconds
		shortEligible += shortB.unknownSeconds
		shortBad += shortB.unknownSeconds
	}
	var measuredPct any
	if eligible > 0 {
		measuredPct = ((eligible - bad) / eligible) * 100.0
	}
	errorBudgetRatio := (100.0 - policy.TargetAvailabilityPct) / 100.0
	allowedSec := windowSec * errorBudgetRatio
	remainingSec := allowedSec - bad
	consumedPct := 0.0
	if allowedSec > 0 {
		consumedPct = (bad / allowedSec) * 100.0
	}
	var windowBurn, shortBurn any
	burnState := "insufficient_evidence"
	if eligible > 0 && errorBudgetRatio > 0 {
		wb := (bad / eligible) / errorBudgetRatio
		windowBurn = wb
		burnState = "normal"
		sb := 0.0
		if shortEligible > 0 && shortSec > 0 {
			sb = (shortBad / shortEligible) / errorBudgetRatio
			shortBurn = sb
		}
		if wb >= policy.FastBurnThreshold || (shortEligible > 0 && sb >= policy.FastBurnThreshold && wb >= policy.SlowBurnThreshold) {
			burnState = "fast_burn"
		} else if wb >= policy.SlowBurnThreshold || (shortEligible > 0 && sb >= policy.SlowBurnThreshold) {
			burnState = "slow_burn"
		}
	}
	out["policy_name"] = policy.Name
	out["target_availability_pct"] = policy.TargetAvailabilityPct
	out["unknown_handling"] = policy.UnknownHandling
	out["eligible_seconds"] = eligible
	out["bad_seconds"] = bad
	out["measured_availability_pct"] = measuredPct
	out["allowed_error_budget_seconds"] = allowedSec
	out["consumed_error_budget_seconds"] = bad
	out["remaining_error_budget_seconds"] = remainingSec
	out["error_budget_consumed_pct"] = consumedPct
	out["window_burn_rate"] = windowBurn
	out["short_window_burn_rate"] = shortBurn
	out["burn_alert_state"] = burnState
	return out
}

func (t *Tx) computeServiceSLO(ctx context.Context, m Membership, service Object, from, to time.Time) (availabilityBreakdown, Object, *ServiceSLOPolicy, Object, Object, error) {
	var activePolicy *ServiceSLOPolicy
	rawPolicy := monitoringProfile(service, "slo_policy")
	if Str(rawPolicy, "state") == "active" {
		var p ServiceSLOPolicy
		if json.Unmarshal(Marshal(rawPolicy["policy"]), &p) == nil && p.WindowDays > 0 {
			activePolicy = &p
		}
	}
	excludeMaint := true
	if activePolicy != nil {
		excludeMaint = activePolicy.ExcludeMaintenance
	}
	models, truncated, err := t.buildComponentModels(ctx, m, Str(service, "id"), from, to, excludeMaint)
	if err != nil {
		return availabilityBreakdown{}, nil, nil, nil, nil, err
	}
	breakdown := evaluateIntervalBreakdown(models, from, to)
	shortFrom := to.Add(-time.Hour)
	if shortFrom.Before(from) {
		shortFrom = from
	}
	shortBreakdown := evaluateIntervalBreakdown(models, shortFrom, to)
	sli := computeSLOBudget(activePolicy, breakdown, shortBreakdown, to.Sub(from).Seconds(), to.Sub(shortFrom).Seconds())
	meta := Object{
		"component_count":      len(models),
		"components_truncated": truncated,
		"slo_policy":           rawPolicy,
		"slo_candidate":        monitoringProfile(service, "slo_candidate"),
	}
	return breakdown, sli, activePolicy, rawPolicy, meta, nil
}

func (s *Server) serviceAvailability(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out Object
	var queryErr error
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		service, err := t.Get(ctx, "services", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, service) {
			return ErrNotFound
		}
		rawPolicy := monitoringProfile(service, "slo_policy")
		defaultDays := 7
		if Str(rawPolicy, "state") == "active" {
			var p ServiceSLOPolicy
			if json.Unmarshal(Marshal(rawPolicy["policy"]), &p) == nil && p.WindowDays > 0 {
				defaultDays = p.WindowDays
			}
		}
		from, to, err := parseWindowInterval(r, t.now, defaultDays)
		if err != nil {
			queryErr = err
			return err
		}
		breakdown, sli, _, _, meta, err := t.computeServiceSLO(ctx, m, service, from, to)
		if err != nil {
			return err
		}
		out = Object{
			"workspace_id":                 m.ID,
			"service_id":                   Str(service, "id"),
			"service_name":                 Str(service, "name"),
			"service_version":              Num(service, "version"),
			"from":                         Stamp(from),
			"to":                           Stamp(to),
			"as_of":                        Stamp(t.now),
			"component_count":              meta["component_count"],
			"components_truncated":         meta["components_truncated"],
			"available_seconds":            breakdown.availableSeconds,
			"unavailable_seconds":          breakdown.unavailableSeconds,
			"unknown_seconds":              breakdown.unknownSeconds,
			"excluded_maintenance_seconds": breakdown.excludedMaintenanceSeconds,
			"sli":                          sli,
			"slo_policy":                   meta["slo_policy"],
			"slo_candidate":                meta["slo_candidate"],
			"measurement_note":             "Availability intervals are derived deterministically from approved component bindings, observed coverage windows, availability alerts, and maintenance exclusions. Unmonitored or stale intervals remain explicitly unknown rather than healthy.",
		}
		return nil
	})
	if err != nil {
		if queryErr != nil {
			problem(w, 400, "invalid_query", queryErr.Error())
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) serviceSLOMutation(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		perm := "engineer"
		if action == "slo-approve" || action == "slo-retire" {
			perm = "lead"
		}
		p, m, ok := s.scope(w, r, perm)
		if !ok || !s.csrf(w, r, p) {
			return
		}
		if r.URL.RawQuery != "" {
			problem(w, 400, "invalid_request", "SLO mutations accept no query parameters.")
			return
		}
		expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
		if err != nil || expected < 1 {
			problem(w, 428, "version_required", "Supply the current service version.")
			return
		}
		var body Object
		if err := decode(r, &body); err != nil {
			problem(w, 400, "invalid_request", err.Error())
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if len(key) > 128 {
			problem(w, 400, "invalid_request", "Idempotency key is too long.")
			return
		}
		hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
		var result Object
		var invalid error
		err = s.Store.With(ctx, m.ID, func(t *Tx) error {
			cached, found, err := t.CachedMutation(ctx, p.ID, r.URL.Path, key, hash)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
			service, err := t.Get(ctx, "services", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !serviceManageable(m, service) {
			return ErrNotFound
		}
		if Num(service, "version") != expected {
			return ErrConflict
		}
		switch action {
		case "slo-propose":
			fields, err := cleanFields(body, "policy_json", "reason")
			if err != nil || required(fields, "policy_json", "reason") != nil || utf8.RuneCountInString(Str(fields, "reason")) > 4000 {
				invalid = fmt.Errorf("SLO proposal requires policy_json and reason")
				return invalid
			}
			policy, err := parseServiceSLOPolicy(Str(fields, "policy_json"))
			if err != nil {
				invalid = err
				return invalid
			}
			current := monitoringProfile(service, "slo_policy")
			candidate := Object{
				"policy":       policy,
				"service_id":   Str(service, "id"),
				"site":         Str(service, "site"),
				"revision":     Num(current, "revision") + 1,
				"requested_by": p.ID,
				"requested_at": Stamp(t.now),
				"reason":       Str(fields, "reason"),
				"state":        "draft",
			}
			candidate["definition_hash"] = serviceSLOHash(candidate)
			service["slo_candidate"] = candidate
			if err := t.Put(ctx, "services", service, expected); err != nil {
				return err
			}
			if err := t.Audit(ctx, p.Name, "service.slo_proposed", Str(service, "id"), candidate); err != nil {
				return err
			}
		case "slo-approve":
			fields, err := cleanFields(body, "definition_hash", "reason")
			if err != nil || required(fields, "definition_hash", "reason") != nil || utf8.RuneCountInString(Str(fields, "reason")) > 4000 {
				invalid = fmt.Errorf("SLO approval requires definition_hash and reason")
				return invalid
			}
			candidate := monitoringProfile(service, "slo_candidate")
			if len(candidate) == 0 || Str(candidate, "definition_hash") != Str(fields, "definition_hash") || Str(candidate, "definition_hash") != serviceSLOHash(candidate) {
				return ErrConflict
			}
			if Str(candidate, "requested_by") == p.ID {
				return ErrSeparation
			}
			candidate["state"], candidate["approved_by"], candidate["approved_at"], candidate["approval_reason"] = "active", p.ID, Stamp(t.now), Str(fields, "reason")
			service["slo_policy"] = candidate
			service["slo"] = fmt.Sprintf("%.3g%% (%dd)", numFloat(monitoringProfile(candidate, "policy"), "target_availability_pct"), Num(monitoringProfile(candidate, "policy"), "window_days"))
			delete(service, "slo_candidate")
			if err := t.Put(ctx, "services", service, expected); err != nil {
				return err
			}
			if err := t.Audit(ctx, p.Name, "service.slo_approved", Str(service, "id"), candidate); err != nil {
				return err
			}
		case "slo-retire":
			fields, err := cleanFields(body, "definition_hash", "reason")
			if err != nil || required(fields, "definition_hash", "reason") != nil || utf8.RuneCountInString(Str(fields, "reason")) > 4000 {
				invalid = fmt.Errorf("SLO retirement requires definition_hash and reason")
				return invalid
			}
			current := monitoringProfile(service, "slo_policy")
			if Str(current, "state") != "active" || Str(current, "definition_hash") != Str(fields, "definition_hash") {
				return ErrConflict
			}
			current["state"], current["retired_by"], current["retired_at"], current["retirement_reason"] = "retired", p.ID, Stamp(t.now), Str(fields, "reason")
			service["slo_policy"] = current
			service["slo"] = "Retired"
			if err := t.Put(ctx, "services", service, expected); err != nil {
				return err
			}
			if err := t.Audit(ctx, p.Name, "service.slo_retired", Str(service, "id"), current); err != nil {
				return err
			}
		default:
			return ErrNotFound
		}
		if err := t.Change(ctx, "services", Str(service, "id"), Str(service, "site")); err != nil {
			return err
		}
		result = service
		return t.CacheMutation(ctx, p.ID, r.URL.Path, key, hash, result)
		})
		if err != nil {
			if invalid != nil {
				problem(w, 400, "invalid_request", invalid.Error())
				return
			}
			failure(w, err)
			return
		}
		respond(w, 200, result)
	}
}

func numFloat(o Object, key string) float64 {
	if o == nil {
		return 0
	}
	switch v := o[key].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	}
	return 0
}

// serviceEvaluateBurnAlert deterministically triggers or recovers an alert for an
// active SLO policy based on multi-window error-budget burn rate evaluation (INT-012).
func (s *Server) serviceEvaluateBurnAlert(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, m, ok := s.scope(w, r, "engineer")
	if !ok || !s.csrf(w, r, p) {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Burn-alert evaluation accepts no query parameters.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current service version in If-Match.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if _, err := cleanFields(body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
	var result Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		cached, found, err := t.CachedMutation(ctx, p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		service, err := t.Get(ctx, "services", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !serviceManageable(m, service) {
			return ErrNotFound
		}
		if Num(service, "version") != expected {
			return ErrConflict
		}
		rawPolicy := monitoringProfile(service, "slo_policy")
		if Str(rawPolicy, "state") != "active" {
			return ErrConflict
		}
		var pol ServiceSLOPolicy
		if json.Unmarshal(Marshal(rawPolicy["policy"]), &pol) != nil || pol.WindowDays < 1 {
			return ErrConflict
		}
		from := t.now.UTC().Add(-time.Duration(pol.WindowDays) * 24 * time.Hour)
		to := t.now.UTC()
		_, sli, _, _, _, err := t.computeServiceSLO(ctx, m, service, from, to)
		if err != nil {
			return err
		}
		burnState := Str(sli, "burn_alert_state")
		serviceID := Str(service, "id")
		occID := "noc:slo:burn:" + serviceID
		existing, findErr := t.Find(ctx, "alerts", Object{"occurrence_id": occID})
		if findErr != nil && !errors.Is(findErr, ErrNotFound) {
			return findErr
		}
		policies, err := t.All(ctx, "policies")
		if err != nil {
			return err
		}
		actionTaken := "none"
		alertID := Str(existing, "id")
		alertState := Str(existing, "state")
		switch burnState {
		case "fast_burn", "slow_burn":
			sev := "major"
			if burnState == "fast_burn" {
				sev = "critical"
			}
			ev := Clone(sli)
			ev["policy_definition_hash"] = Str(rawPolicy, "definition_hash")
			ev["evaluated_at"] = Stamp(t.now)
			if errors.Is(findErr, ErrNotFound) {
				alert := NewObject(t.now, Object{
					"service_id":       serviceID,
					"service":          Str(service, "name"),
					"site":             Str(service, "site"),
					"condition_key":    occID,
					"occurrence_id":    occID,
					"origin":           "slo_burn",
					"signal_kind":      "availability",
					"state":            "firing",
					"state_version":    int64(1),
					"severity":         sev,
					"source_severity":  sev,
					"acknowledged":     false,
					"owner":            "",
					"detected_at":      Stamp(t.now),
					"detection_clock":  "local_evaluation",
					"observed_at":      Stamp(t.now),
					"received_at":      Stamp(t.now),
					"routing":          "active",
					"summary":          fmt.Sprintf("SLO %s: %s (target %.3g%%)", strings.ReplaceAll(burnState, "_", " "), Str(service, "name"), pol.TargetAvailabilityPct),
					"timeline":         []any{},
					"evidence":         ev,
				})
				classifyAlert(alert, policies, t.now)
				if err := t.Put(ctx, "alerts", alert, 0); err != nil {
					return err
				}
				alertID = Str(alert, "id")
				alertState = "firing"
				actionTaken = "alert_fired"
				if Str(alert, "routing") == "active" {
					notice := notificationIntent(t.now, alert)
					if err := t.configureNotice(ctx, notice); err != nil {
						return err
					}
					if err := t.Put(ctx, "notifications", notice, 0); err != nil {
						return err
					}
				}
			} else if Str(existing, "state") == "recovered" {
				ver := Num(existing, "version")
				existing["state"], existing["state_version"] = "firing", Num(existing, "state_version")+1
				existing["severity"], existing["source_severity"] = sev, sev
				existing["detected_at"], existing["observed_at"], existing["received_at"] = Stamp(t.now), Stamp(t.now), Stamp(t.now)
				existing["acknowledged"], existing["routing"], existing["evidence"] = false, "active", ev
				delete(existing, "recovered_at")
				delete(existing, "recovery_reason")
				classifyAlert(existing, policies, t.now)
				if err := t.Put(ctx, "alerts", existing, ver); err != nil {
					return err
				}
				alertState = "firing"
				actionTaken = "alert_refired"
				if Str(existing, "routing") == "active" {
					notice := notificationIntent(t.now, existing)
					if err := t.configureNotice(ctx, notice); err != nil {
						return err
					}
					if err := t.Put(ctx, "notifications", notice, 0); err != nil {
						return err
					}
				}
			} else {
				ver := Num(existing, "version")
				changed := Str(existing, "severity") != sev
				existing["severity"], existing["source_severity"], existing["observed_at"], existing["evidence"] = sev, sev, Stamp(t.now), ev
				if err := t.Put(ctx, "alerts", existing, ver); err != nil {
					return err
				}
				if changed {
					actionTaken = "alert_escalated"
				} else {
					actionTaken = "alert_retained"
				}
			}
		case "normal":
			if !errors.Is(findErr, ErrNotFound) && Str(existing, "state") == "firing" {
				ver := Num(existing, "version")
				existing["state"], existing["state_version"] = "recovered", Num(existing, "state_version")+1
				existing["recovered_at"], existing["observed_at"], existing["recovery_reason"] = Stamp(t.now), Stamp(t.now), "slo_burn_normalized"
				existing["evidence"] = Clone(sli)
				if err := t.Put(ctx, "alerts", existing, ver); err != nil {
					return err
				}
				alertState = "recovered"
				actionTaken = "alert_recovered"
			}
		case "insufficient_evidence":
			actionTaken = "none_insufficient_evidence"
		}
		if err := t.Audit(ctx, p.Name, "service.slo_burn_evaluated", serviceID, Object{
			"burn_alert_state": burnState,
			"action_taken":     actionTaken,
			"alert_id":         alertID,
		}); err != nil {
			return err
		}
		if err := t.Change(ctx, "services", serviceID, Str(service, "site")); err != nil {
			return err
		}
		result = Object{
			"workspace_id":     m.ID,
			"service_id":       serviceID,
			"burn_alert_state": burnState,
			"action_taken":     actionTaken,
			"alert_id":         alertID,
			"alert_state":      alertState,
			"sli":              sli,
			"as_of":            Stamp(t.now),
		}
		return t.CacheMutation(ctx, p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
