package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// discoverTopologyNeighbors resolves 1-hop visible neighbor assets for assetID
// from active link_claims and observed topology links without merging origins.
func (t *Tx) discoverTopologyNeighbors(ctx context.Context, p Principal, m Membership, assetID string) (map[string]Object, map[string]string, bool, error) {
	allAssets, err := t.All(ctx, "assets")
	if err != nil {
		return nil, nil, false, err
	}
	visibleAssets := map[string]Object{}
	assetByAlias := map[string]string{}
	for _, a := range allAssets {
		if !visible(m, a) {
			continue
		}
		aid := Str(a, "id")
		visibleAssets[aid] = a
		assetByAlias[aid] = aid
		if src := Str(a, "source_id"); src != "" {
			assetByAlias[src] = aid
		}
		if nm := Str(a, "name"); nm != "" {
			assetByAlias[nm] = aid
		}
	}
	neighborIDs := map[string]string{}
	topologyRestricted := false
	if _, authErr := t.discoveryAuthority(ctx, p, nil, "read"); authErr == nil {
		claims, err := t.discoveryRows(ctx, "link_claims")
		if err != nil {
			return nil, nil, false, err
		}
		if len(claims) > assessmentTableRows {
			return nil, nil, false, errAssessmentCapacity
		}
		observed, err := t.topologyLatestLinks(ctx)
		if err != nil {
			return nil, nil, false, err
		}
		_, edges := buildLinkGraph(claims, observed, nil, "", 1, linkClaimConflicts(claims), map[string][]string{})
		for _, edge := range edges {
			fromAid := assetByAlias[Str(edge, "from_device")]
			toAid := assetByAlias[Str(edge, "to_device")]
			if fromAid == assetID && toAid != "" && toAid != assetID {
				if _, exists := neighborIDs[toAid]; !exists {
					neighborIDs[toAid] = Str(edge, "origin") + ":" + Str(edge, "edge_id")
				}
			} else if toAid == assetID && fromAid != "" && fromAid != assetID {
				if _, exists := neighborIDs[fromAid]; !exists {
					neighborIDs[fromAid] = Str(edge, "origin") + ":" + Str(edge, "edge_id")
				}
			}
		}
	} else if errors.Is(authErr, ErrNotFound) {
		topologyRestricted = true
	} else {
		return nil, nil, false, authErr
	}
	return visibleAssets, neighborIDs, topologyRestricted, nil
}

// simulateMaintenanceImpact deterministically predicts affected services,
// SLO budget impact, overlapping maintenance collisions, active faults, and
// 1-hop topology adjacency for a proposed asset maintenance window (INT-014).
func (s *Server) simulateMaintenanceImpact(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := boundedAssessmentContext(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	p, m, ok := s.scope(w, r, "engineer")
	if !ok || !s.csrf(w, r, p) {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Impact simulation accepts no query parameters.")
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	fields, err := cleanFields(body, "asset_id", "starts_at", "ends_at")
	if err != nil || required(fields, "asset_id", "starts_at", "ends_at") != nil {
		problem(w, 400, "invalid_request", "Supply exact asset_id, starts_at, and ends_at timestamps.")
		return
	}
	assetID := Str(fields, "asset_id")
	if !validID.MatchString(assetID) {
		problem(w, 400, "invalid_request", "Invalid asset_id UUID.")
		return
	}
	start, err1 := time.Parse(time.RFC3339Nano, Str(fields, "starts_at"))
	end, err2 := time.Parse(time.RFC3339Nano, Str(fields, "ends_at"))
	if err1 != nil || err2 != nil || !end.After(start) || end.Sub(start) > 7*24*time.Hour {
		problem(w, 400, "invalid_request", "Maintenance interval must have end > start and span at most 7 days.")
		return
	}
	durationSec := end.Sub(start).Seconds()

	var result Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		asset, err := t.Get(ctx, "assets", assetID)
		if err != nil {
			return err
		}
		if !visible(m, asset) {
			return ErrNotFound
		}

		visibleAssets, neighborIDs, topologyRestricted, err := t.discoverTopologyNeighbors(ctx, p, m, assetID)
		if err != nil {
			return err
		}

		links, err := t.All(ctx, "asset_service_links")
		if err != nil {
			return err
		}
		services, err := t.All(ctx, "services")
		if err != nil {
			return err
		}
		serviceByID := map[string]Object{}
		for _, svc := range services {
			if visible(m, svc) {
				serviceByID[Str(svc, "id")] = svc
			}
		}

		type impactEntry struct {
			service  Object
			relation string
		}
		impactedMap := map[string]impactEntry{}
		for _, link := range links {
			if Str(link, "state") != "approved" {
				continue
			}
			sid := Str(link, "service_id")
			aid := Str(link, "asset_id")
			svc, ok := serviceByID[sid]
			if !ok {
				continue
			}
			if aid == assetID {
				impactedMap[sid] = impactEntry{service: svc, relation: "direct_component"}
			} else if _, isNeighbor := neighborIDs[aid]; isNeighbor {
				if _, already := impactedMap[sid]; !already {
					impactedMap[sid] = impactEntry{service: svc, relation: "topology_adjacent"}
				}
			}
		}

		impactedIDs := make([]string, 0, len(impactedMap))
		for sid := range impactedMap {
			impactedIDs = append(impactedIDs, sid)
		}
		sort.Strings(impactedIDs)

		impactedServices := []Object{}
		directCount, adjacentCount, budgetRiskCount, criticalSvcCount := 0, 0, 0, 0
		for _, sid := range impactedIDs {
			entry := impactedMap[sid]
			if entry.relation == "direct_component" {
				directCount++
			} else {
				adjacentCount++
			}
			if Str(entry.service, "criticality") == "critical" {
				criticalSvcCount++
			}
			windowDays := 7
			rawPol := monitoringProfile(entry.service, "slo_policy")
			if Str(rawPol, "state") == "active" {
				if d := Num(monitoringProfile(rawPol, "policy"), "window_days"); d > 0 {
					windowDays = int(d)
				}
			}
			sloFrom := t.now.UTC().Add(-time.Duration(windowDays) * 24 * time.Hour)
			_, sli, pol, _, _, err := t.computeServiceSLO(ctx, m, entry.service, sloFrom, t.now.UTC())
			if err != nil {
				return err
			}
			wouldExhaust := false
			excludeMaint := true
			var remainingBudget any
			if pol != nil {
				excludeMaint = pol.ExcludeMaintenance
				rem := numFloat(sli, "remaining_error_budget_seconds")
				remainingBudget = rem
				if !excludeMaint && durationSec > rem {
					wouldExhaust = true
					budgetRiskCount++
				}
			}
			impactedServices = append(impactedServices, Object{
				"service_id":                      sid,
				"service_name":                    Str(entry.service, "name"),
				"criticality":                     Str(entry.service, "criticality"),
				"site":                            Str(entry.service, "site"),
				"relation":                        entry.relation,
				"slo_configured":                  pol != nil,
				"exclude_maintenance":             excludeMaint,
				"remaining_error_budget_seconds":  remainingBudget,
				"would_exhaust_budget_if_counted": wouldExhaust,
				"burn_alert_state":                Str(sli, "burn_alert_state"),
			})
		}

		// Detect overlapping approved/requested maintenance windows on target or neighbor assets.
		maintRows, err := t.All(ctx, "maintenance")
		if err != nil {
			return err
		}
		overlaps := []Object{}
		for _, wRow := range maintRows {
			st := Str(wRow, "state")
			if st != "requested" && st != "approved" && st != "active" {
				continue
			}
			wa := Str(wRow, "asset_id")
			if wa != assetID {
				if _, ok := neighborIDs[wa]; !ok {
					continue
				}
			}
			ws, e1 := time.Parse(time.RFC3339Nano, Str(wRow, "starts_at"))
			we, e2 := time.Parse(time.RFC3339Nano, Str(wRow, "ends_at"))
			if e1 == nil && e2 == nil && ws.Before(end) && we.After(start) {
				overlaps = append(overlaps, Object{
					"id":         Str(wRow, "id"),
					"name":       Str(wRow, "name"),
					"asset_id":   wa,
					"asset_name": Str(wRow, "asset_name"),
					"state":      st,
					"starts_at":  Str(wRow, "starts_at"),
					"ends_at":    Str(wRow, "ends_at"),
				})
			}
		}

		// Count active firing alerts currently open on the target asset.
		alerts, err := t.All(ctx, "alerts")
		if err != nil {
			return err
		}
		openAlerts := 0
		for _, a := range alerts {
			if Str(a, "asset_id") == assetID && Str(a, "state") == "firing" {
				openAlerts++
			}
		}

		adjAssetList := []Object{}
		adjKeys := make([]string, 0, len(neighborIDs))
		for aid := range neighborIDs {
			adjKeys = append(adjKeys, aid)
		}
		sort.Strings(adjKeys)
		for _, aid := range adjKeys {
			a := visibleAssets[aid]
			adjAssetList = append(adjAssetList, Object{
				"asset_id":   aid,
				"name":       Str(a, "name"),
				"site":       Str(a, "site"),
				"provenance": neighborIDs[aid],
			})
		}

		// Deterministic transparent risk assessment (never AI/ML).
		riskFactors := []string{}
		if criticalSvcCount > 0 {
			riskFactors = append(riskFactors, "critical_service_in_blast_radius")
		}
		if budgetRiskCount > 0 {
			riskFactors = append(riskFactors, "slo_error_budget_at_risk")
		}
		if len(overlaps) > 0 {
			riskFactors = append(riskFactors, "overlapping_maintenance_window")
		}
		if openAlerts > 0 {
			riskFactors = append(riskFactors, "active_firing_alerts_on_target")
		}
		if len(adjAssetList) > 0 {
			riskFactors = append(riskFactors, "topology_adjacent_assets_present")
		}
		riskLevel := "low"
		switch {
		case budgetRiskCount > 0 || (criticalSvcCount > 0 && (len(overlaps) > 0 || openAlerts > 0)):
			riskLevel = "critical"
		case criticalSvcCount > 0 || len(overlaps) > 0 || openAlerts > 0:
			riskLevel = "high"
		case directCount > 0 || len(adjAssetList) > 0:
			riskLevel = "medium"
		}

		result = Object{
			"workspace_id":           m.ID,
			"asset_id":               assetID,
			"asset_name":             Str(asset, "name"),
			"site":                   Str(asset, "site"),
			"starts_at":              Stamp(start),
			"ends_at":                Stamp(end),
			"duration_seconds":       durationSec,
			"as_of":                  Stamp(t.now),
			"direct_service_count":   directCount,
			"adjacent_service_count": adjacentCount,
			"impacted_services":      impactedServices,
			"adjacent_assets":        adjAssetList,
			"overlapping_windows":    overlaps,
			"open_alerts_on_target":  openAlerts,
			"topology_restricted":    topologyRestricted,
			"risk_level":             riskLevel,
			"risk_factors":           riskFactors,
			"side_effects":           "none_read_only_simulation",
			"limitations":            fmt.Sprintf("Deterministic read-only simulation across approved asset_service_links (%d direct services) and 1-hop visible topology links (%d adjacent assets). Unlinked components, hidden sites, and multi-hop cascading dependencies remain unverified.", directCount, len(adjAssetList)),
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
