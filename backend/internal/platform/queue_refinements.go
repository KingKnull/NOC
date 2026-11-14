package platform

import (
	"fmt"
	"strings"
)

func queueRefinementMatches(row Object, o PageOptions) bool {
	if o.OwnerID != "" && (o.OwnerID == "unassigned" && Str(row, "owner_id") != "" || o.OwnerID != "unassigned" && Str(row, "owner_id") != o.OwnerID) {
		return false
	}
	if o.Priority != "" && Str(row, "priority") != o.Priority || o.Group != "" && Str(row, "origin") != o.Group {
		return false
	}
	return o.RuleID == "" || Str(row, "log_rule_id") == o.RuleID || Str(row, "connector_id")+":"+Str(row, "condition_key") == o.RuleID
}
func validateQueueRefinements(kind string, o PageOptions) error {
	invalid := fmt.Errorf("invalid queue refinement")
	if o.OwnerID != "" && (kind != "incidents" || o.OwnerID != "unassigned" && !validID.MatchString(o.OwnerID)) {
		return invalid
	}
	if o.Priority != "" && (kind != "incidents" || !strings.Contains(" P1 P2 P3 P4 ", " "+o.Priority+" ")) {
		return invalid
	}
	if o.Group != "" && (kind != "alerts" || o.Group != "logs" && o.Group != "metric_condition" && o.Group != "metric_coverage") {
		return invalid
	}
	if o.RuleID != "" {
		if kind != "alerts" || len(o.RuleID) > 256 {
			return invalid
		}
		if !validID.MatchString(o.RuleID) {
			parts := strings.SplitN(o.RuleID, ":", 2)
			if len(parts) != 2 || !validID.MatchString(parts[0]) {
				return invalid
			}
			key := strings.TrimPrefix(strings.TrimPrefix(parts[1], "noc:metric-gap:"), "noc:metric:")
			if key == parts[1] || !telemetryName.MatchString(key) {
				return invalid
			}
		}
	}
	return nil
}

func validOperatorFilter(view, filter string) bool {
	parts := strings.Split(filter, "|")
	if view == "incidents" && len(parts) == 4 && parts[0] == "incident" {
		statusOK := parts[1] == ""
		for _, state := range []string{"open", "investigating", "monitoring", "resolved", "closed"} {
			statusOK = statusOK || parts[1] == state
		}
		ownerOK := parts[3] == "" || parts[3] == "me" || parts[3] == "unassigned"
		owner := parts[3]
		if owner == "me" {
			owner = ""
		}
		return statusOK && ownerOK && validateQueueRefinements(view, PageOptions{Priority: parts[2], OwnerID: owner}) == nil
	}
	return view == "alerts" && len(parts) == 3 && parts[0] == "alert" && validateQueueRefinements(view, PageOptions{RuleID: parts[1], Group: parts[2]}) == nil
}
