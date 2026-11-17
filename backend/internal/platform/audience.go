package platform

// filterAudience is applied to read and mutation responses, including nested
// handover snapshots. Persisted incident histories remain complete.
func filterAudience(o Object, membership Membership) Object {
	out := Clone(o)
	// Observer profiles contain historical asset/site/identity bindings. Only the
	// topology endpoints can reauthorize each binding, including after moves.
	delete(out, "topology_profiles")
	if !allowed(membership, "configure") {
		for _, outcome := range []string{"restoration", "resolution"} {
			if Str(out, outcomeField(outcome, "audience")) == "restricted" {
				delete(out, outcomeField(outcome, "evidence"))
				delete(out, outcomeField(outcome, "review_reason"))
			}
		}
		if Str(out, "restoration_audience") == "restricted" {
			delete(out, "restoration_evidence")
		}
		if Str(out, "resolution_audience") == "restricted" {
			delete(out, "resolution_summary")
		}
		for _, key := range []string{"hypothesis", "confirmed_cause", "workaround", "approved_workaround", "verification", "closure_request", "closure"} {
			if Str(problemPart(out, key), "audience") == "restricted" {
				delete(out, key)
			}
		}
	}
	if Str(out, "validation_audience") == "restricted" && !allowed(membership, "configure") {
		delete(out, "validation_evidence")
	}
	if entries, ok := out["timeline"].([]any); ok {
		filtered := []any{}
		for _, raw := range entries {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if entry["audience"] == "restricted" && !allowed(membership, "configure") {
				continue
			}
			filtered = append(filtered, entry)
		}
		out["timeline"] = filtered
	}
	if snapshot, ok := out["snapshot"].(map[string]any); ok {
		for kind, raw := range snapshot {
			items, ok := raw.([]any)
			if !ok {
				continue
			}
			filtered := []any{}
			for _, item := range items {
				row, ok := item.(map[string]any)
				if ok && visible(membership, Object(row)) && !(row["audience"] == "restricted" && !allowed(membership, "configure")) {
					filtered = append(filtered, filterAudience(Object(row), membership))
				}
			}
			snapshot[kind] = filtered
		}
	}
	return out
}
