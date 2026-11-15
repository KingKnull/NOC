package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Health counts are bounded configuration/evaluation evidence, never alert counts.
func (s *Server) alertRuleHealth(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "Rule health uses the current workspace and sites.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items := []Object{}
	var asOf time.Time
	complete := true
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		asOf = t.now
		rules, err := t.logPage(ctx, "rule", "", "", m, 1001)
		if err != nil {
			return err
		}
		if len(rules) > 1000 {
			rules = rules[:1000]
			complete = false
		}
		for _, rule := range rules {
			if !logRecordVisible(p, m, "rule", rule) {
				continue
			}
			state := Str(rule, "execution_state")
			if state == "" {
				state = "unobserved"
			}
			if state == "complete" {
				at, e := time.Parse(time.RFC3339Nano, Str(rule, "last_window_end"))
				if e != nil || at.After(t.now) || t.now.Sub(at) > 15*time.Minute {
					state = "stale"
				}
			}
			coverage := Object{}
			_ = json.Unmarshal(Marshal(rule["coverage"]), &coverage)
			coverageState := Str(coverage, "state")
			if coverageState == "" {
				coverageState = "unverified"
			}
			if m.State != "active" {
				state = "workspace_inactive"
			}
			items = append(items, Object{"coverage": coverageState, "evaluation_freshness_seconds": 900, "id": Str(rule, "id"), "name": Str(rule, "name"), "group": "logs", "site": Str(rule, "site"), "configuration": Str(rule, "state"), "evaluation": state, "evaluated_at": Str(rule, "last_window_end")})
		}
		cursor := ""
		scanned := 0
		for {
			page, err := t.Page(ctx, "connectors", PageOptions{Limit: 200, Cursor: cursor, AllowedSites: m.Sites})
			if err != nil {
				return err
			}
			for _, source := range page.Items {
				if scanned >= 1000 || len(items) >= 2000 {
					complete = false
					break
				}
				scanned++
				if Str(source, "kind") != "telegraf" {
					continue
				}
				policy := monitoringProfile(source, "condition_policy")
				if len(policy) == 0 || !conditionPolicyVisible(m, policy) {
					continue
				}
				config := Str(policy, "state")
				definition := monitoringProfile(source, "collector_config")
				if config == "active" && Str(source, "state") != "disabled" {
					if _, _, err := t.conditionBinding(ctx, source, &m); err != nil {
						complete = false
						continue
					}
					if Str(policy, "definition_hash") != metricConditionHash(policy) {
						return ErrConflict
					}
					if Str(policy, "collector_definition_hash") != Str(definition, "definition_hash") {
						config = "configuration_changed"
					}
				}
				var rules []MetricConditionRule
				if json.Unmarshal(Marshal(policy["rules"]), &rules) != nil || len(rules) > maxMetricConditions {
					return ErrConflict
				}
				states := monitoringProfile(source, "condition_states")
				for _, rule := range rules {
					if len(items) >= 2000 {
						complete = false
						break
					}
					state := metricState(states[rule.Key])
					trust := Str(state, "trust_state")
					if trust == "" {
						trust = "unobserved"
					}
					at, e := time.Parse(time.RFC3339Nano, Str(state, "last_sample_at"))
					if trust == "current" && (e != nil || at.After(t.now) || t.now.Sub(at) > time.Duration(rule.MaxAgeSeconds)*time.Second) {
						trust = "stale"
					}
					if config != "active" {
						trust = config
					}
					if Str(source, "state") == "disabled" {
						trust = "collector_disabled"
					}
					if m.State != "active" {
						trust = "workspace_inactive"
					}
					items = append(items, Object{"id": Str(source, "id") + ":noc:metric:" + rule.Key, "name": rule.Name, "group": "metric_condition", "site": Str(source, "site"), "configuration": config, "evaluation": trust, "evaluated_at": Str(state, "last_sample_at")})
					if rule.GapAlarm != nil && len(items) >= 2000 {
						complete = false
					}
					if rule.GapAlarm != nil && len(items) < 2000 {
						gap := monitoringProfile(state, "coverage")
						configuration := "disabled"
						if rule.GapAlarm.Enabled && config == "active" {
							configuration = "active"
						}
						evaluation := metricEvidenceStatus(state, rule, t.now)
						if trust != "current" {
							evaluation = trust
						}
						at, e := time.Parse(time.RFC3339Nano, Str(gap, "last_evaluated_at"))
						if e != nil || at.After(t.now) || t.now.Sub(at) > time.Duration(rule.MaxAgeSeconds)*time.Second {
							evaluation = "stale_or_unobserved"
						}
						if evaluation == "" {
							evaluation = "unobserved"
						}
						items = append(items, Object{"id": Str(source, "id") + ":noc:metric-gap:" + rule.Key, "name": rule.Name + " evidence gap", "group": "metric_coverage", "site": Str(source, "site"), "configuration": configuration, "evaluation": evaluation, "evaluated_at": Str(gap, "last_evaluated_at")})
					}
				}
			}
			if page.NextCursor == "" {
				break
			}
			if scanned >= 1000 || len(items) >= 2000 {
				complete = false
				break
			}
			cursor = page.NextCursor
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	counts := Object{"total": len(items), "enabled": 0, "disabled": 0, "errors": 0, "unknown_or_stale": 0}
	for _, item := range items {
		if Str(item, "configuration") == "enabled" || Str(item, "configuration") == "active" {
			counts["enabled"] = Num(counts, "enabled") + 1
		} else {
			counts["disabled"] = Num(counts, "disabled") + 1
		}
		evaluation := Str(item, "evaluation")
		if evaluation == "incomplete" || evaluation == "error" || evaluation == "failed" {
			counts["errors"] = Num(counts, "errors") + 1
		} else if evaluation != "complete" && evaluation != "current" || (Str(item, "group") == "logs" && Str(item, "coverage") != "sufficient") {
			counts["unknown_or_stale"] = Num(counts, "unknown_or_stale") + 1
		}
	}
	respond(w, 200, Object{"items": items, "counts": counts, "complete": complete, "as_of": Stamp(asOf), "scan_limit_per_family": 1000, "max_items": 2000, "measurement_note": "Log rules and numeric/evidence-gap rules. Counts describe visible stored configuration and evaluation evidence; enabled configuration does not establish successful evaluation or monitoring coverage. Truncated counts are lower bounds. Maintenance suppression affects alert routing and is not an evaluation error or an inactive rule count."})
}
