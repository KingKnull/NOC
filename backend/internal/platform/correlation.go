package platform

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"
)

// incidentRootCause computes a transparent, strictly deterministic AI-free causal
// hypothesis ranking for concurrent alerts based on primary incident link,
// 1-hop topology adjacency, approved service co-membership, availability signal,
// temporal precedence, and matching site (INT-001, INT-003, INT-004).
func (s *Server) incidentRootCause(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := boundedAssessmentContext(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Root-cause correlation accepts no query parameters.")
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		inc, err := t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, inc) {
			return ErrNotFound
		}
		incSite := Str(inc, "site")
		openedAt, _ := time.Parse(time.RFC3339Nano, Str(inc, "created_at"))
		primaryAlertID := Str(inc, "alert_id")
		primaryAssetID := Str(inc, "asset_id")
		if primaryAlertID != "" && primaryAssetID == "" {
			if pa, err := t.Get(r.Context(), "alerts", primaryAlertID); err == nil && visible(m, pa) {
				primaryAssetID = Str(pa, "asset_id")
				if incSite == "" {
					incSite = Str(pa, "site")
				}
			}
		}

		var neighborIDs map[string]string
		topologyRestricted := false
		if primaryAssetID != "" {
			var err error
			_, neighborIDs, topologyRestricted, err = t.discoverTopologyNeighbors(r.Context(), p, m, primaryAssetID)
			if err != nil {
				return err
			}
		} else {
			neighborIDs = map[string]string{}
		}

		// Collect approved service dependencies of primaryAssetID and map peer assets.
		links, err := t.All(r.Context(), "asset_service_links")
		if err != nil {
			return err
		}
		primaryServices := map[string]bool{}
		for _, link := range links {
			if Str(link, "state") == "approved" && primaryAssetID != "" && Str(link, "asset_id") == primaryAssetID {
				primaryServices[Str(link, "service_id")] = true
			}
		}
		if sid := Str(inc, "service_id"); sid != "" {
			primaryServices[sid] = true
		}
		peerServiceAssets := map[string][]string{}
		for _, link := range links {
			if Str(link, "state") != "approved" {
				continue
			}
			sid := Str(link, "service_id")
			aid := Str(link, "asset_id")
			if primaryServices[sid] && aid != "" {
				peerServiceAssets[aid] = append(peerServiceAssets[aid], sid)
			}
		}

		alerts, err := t.All(r.Context(), "alerts")
		if err != nil {
			return err
		}
		type rankedCandidate struct {
			item  Object
			score int
			at    time.Time
		}
		candidates := []rankedCandidate{}
		for _, a := range alerts {
			if !visible(m, a) {
				continue
			}
			aid := Str(a, "id")
			aAssetID := Str(a, "asset_id")
			aState := Str(a, "state")
			detectedAt, errDet := time.Parse(time.RFC3339Nano, Str(a, "detected_at"))
			if errDet != nil {
				detectedAt, _ = time.Parse(time.RFC3339Nano, Str(a, "created_at"))
			}
			// Exclude recovered faults older than 24h before opening or firing > 30m after opening.
			if !openedAt.IsZero() && !detectedAt.IsZero() {
				if aState != "firing" && openedAt.Sub(detectedAt) > 24*time.Hour {
					continue
				}
				if detectedAt.Sub(openedAt) > 30*time.Minute {
					continue
				}
			}

			score := 0
			factors := []string{}
			if aid == primaryAlertID && primaryAlertID != "" {
				score += 25
				factors = append(factors, "incident_primary_alert")
			}
			if _, isNeigh := neighborIDs[aAssetID]; isNeigh {
				score += 40
				factors = append(factors, "topology_neighbor_fault")
			}
			if sharedSvcs := peerServiceAssets[aAssetID]; len(sharedSvcs) > 0 {
				score += 30
				factors = append(factors, "shared_service_dependency")
			}
			if eventSignalKind(Str(a, "signal_kind")) == "availability" {
				score += 15
				factors = append(factors, "availability_outage_signal")
			}
			if !openedAt.IsZero() && !detectedAt.IsZero() && !detectedAt.After(openedAt) && openedAt.Sub(detectedAt) <= 2*time.Hour {
				score += 20
				factors = append(factors, "preceded_incident_opening")
			}
			if incSite != "" && Str(a, "site") == incSite {
				score += 10
				factors = append(factors, "same_site")
			}
			if score < 25 {
				continue
			}
			sort.Strings(factors)
			candidates = append(candidates, rankedCandidate{
				score: score,
				at:    detectedAt,
				item: Object{
					"alert_id":    aid,
					"asset_id":    aAssetID,
					"asset_name":  Str(a, "asset_name"),
					"site":        Str(a, "site"),
					"severity":    Str(a, "severity"),
					"signal_kind": eventSignalKind(Str(a, "signal_kind")),
					"state":       aState,
					"routing":     Str(a, "routing"),
					"detected_at": Str(a, "detected_at"),
					"summary":     Str(a, "summary"),
					"score":       score,
					"factors":     factors,
				},
			})
		}

		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].score != candidates[j].score {
				return candidates[i].score > candidates[j].score
			}
			if !candidates[i].at.Equal(candidates[j].at) {
				if candidates[i].at.IsZero() {
					return false
				}
				if candidates[j].at.IsZero() {
					return true
				}
				return candidates[i].at.Before(candidates[j].at)
			}
			return Str(candidates[i].item, "alert_id") < Str(candidates[j].item, "alert_id")
		})
		truncated := false
		if len(candidates) > 25 {
			candidates = candidates[:25]
			truncated = true
		}
		rankedItems := make([]Object, 0, len(candidates))
		for _, c := range candidates {
			rankedItems = append(rankedItems, c.item)
		}
		out = Object{
			"workspace_id":         m.ID,
			"incident_id":          Str(inc, "id"),
			"primary_alert_id":     primaryAlertID,
			"primary_asset_id":     primaryAssetID,
			"as_of":                Stamp(t.now),
			"topology_restricted":  topologyRestricted,
			"hypotheses_truncated": truncated,
			"items":                rankedItems,
			"scoring_model":        "deterministic-rule-graph-v1",
			"limitations":          "Deterministic temporal, topology-graph, and service-dependency correlation score only (ADR-011; zero machine learning or AI). Never an independent probability or verified root cause.",
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}

// workspaceSuppressions projects explainable alert suppressions alongside active
// and upcoming maintenance windows and classification policies (DET-011).
func (s *Server) workspaceSuppressions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := boundedAssessmentContext(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	limit := 50
	for key, vals := range r.URL.Query() {
		if key != "limit" || len(vals) != 1 {
			problem(w, 400, "invalid_request", "Unsupported query parameter on suppressions read.")
			return
		}
		n, err := strconv.Atoi(vals[0])
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "limit must be between 1 and 100.")
			return
		}
		limit = n
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		alerts, err := t.All(r.Context(), "alerts")
		if err != nil {
			return err
		}
		windows, err := t.All(r.Context(), "maintenance")
		if err != nil {
			return err
		}
		winByID := map[string]Object{}
		activeWindows := []Object{}
		for _, win := range windows {
			if !visible(m, win) {
				continue
			}
			wid := Str(win, "id")
			winByID[wid] = win
			if maintenanceActive(win, t.now) || Str(win, "state") == "approved" {
				activeWindows = append(activeWindows, Object{
					"id": wid, "name": Str(win, "name"), "asset_id": Str(win, "asset_id"),
					"asset_name": Str(win, "asset_name"), "site": Str(win, "site"),
					"state": Str(win, "state"), "active_now": maintenanceActive(win, t.now),
					"starts_at": Str(win, "starts_at"), "ends_at": Str(win, "ends_at"),
				})
			}
		}

		items := []Object{}
		for _, a := range alerts {
			if !visible(m, a) {
				continue
			}
			routing := Str(a, "routing")
			condState := Str(a, "condition_evaluation_state")
			if (routing == "" || routing == "active") && condState != "retired" && Str(a, "policy_id") == "" {
				continue
			}
			mid := Str(a, "maintenance_id")
			mw := winByID[mid]
			reason := "policy_or_routing"
			explanation := fmt.Sprintf("Alert routing state is %q.", routing)
			switch {
			case routing == "maintenance_suppressed" || mid != "":
				reason = "maintenance_window"
				explanation = fmt.Sprintf("Non-security alert suppressed during approved maintenance window %s (%s).", Str(mw, "name"), mid)
			case condState == "retired" || routing == "condition_retired":
				reason = "detector_retired"
				explanation = "Numeric/coverage rule retired; historical firing alert preserved without automatic clear."
			case Str(a, "policy_id") != "":
				reason = "classification_policy"
				explanation = fmt.Sprintf("Severity or routing modified by approved workspace policy %s.", Str(a, "policy_id"))
			}
			items = append(items, Object{
				"alert_id":           Str(a, "id"),
				"asset_id":           Str(a, "asset_id"),
				"asset_name":         Str(a, "asset_name"),
				"site":               Str(a, "site"),
				"state":              Str(a, "state"),
				"severity":           Str(a, "severity"),
				"routing":            routing,
				"suppression_reason": reason,
				"explanation":        explanation,
				"maintenance_id":     mid,
				"maintenance_name":   Str(mw, "name"),
				"policy_id":          Str(a, "policy_id"),
				"summary":            Str(a, "summary"),
				"observed_at":        Str(a, "observed_at"),
			})
		}
		sort.Slice(items, func(i, j int) bool {
			return Str(items[i], "observed_at") > Str(items[j], "observed_at")
		})
		truncated := false
		if len(items) > limit {
			items = items[:limit]
			truncated = true
		}
		out = Object{
			"workspace_id":        m.ID,
			"as_of":               Stamp(t.now),
			"suppressed_count":    len(items),
			"items_truncated":     truncated,
			"items":               items,
			"maintenance_windows": activeWindows,
			"measurement_note":    "Explainable suppression view across current routing flags, active maintenance windows, retired detectors, and classification policies. Security alerts remain pageable during maintenance.",
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
