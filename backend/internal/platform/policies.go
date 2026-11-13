package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

func severityValid(severity string) bool {
	return severity == "info" || severity == "warning" || severity == "major" || severity == "critical"
}
func policyDefinition(policy Object) Object {
	switch definition := policy["definition"].(type) {
	case map[string]any:
		return Object(definition)
	case Object:
		return definition
	}
	return nil
}
func policyEffective(policy Object, now time.Time) bool {
	def := policyDefinition(policy)
	return Str(policy, "state") == "active" && severityValid(Str(def, "severity")) && Str(policy, "definition_hash") == HashToken(string(Marshal(def))) && effectiveDefinition(def, now)
}
func effectiveDefinition(def Object, now time.Time) bool {
	start, end, err := operationalInterval(def)
	return err == nil && !now.Before(start) && now.Before(end)
}
func policyMatches(def, alert Object) bool {
	return Str(def, "connector_id") == Str(alert, "connector_id") && Str(def, "condition_key") == Str(alert, "condition_key") && (Str(def, "site") == "" || Str(def, "site") == Str(alert, "site"))
}
func (s *Server) createPolicy(ctx context.Context, t *Tx, p Principal, m Membership, body Object) (Object, error) {
	fields, err := cleanFields(body, "name", "summary", "reason", "site", "connector_id", "condition_key", "severity", "starts_at", "ends_at", "base_policy_id")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "name", "reason", "connector_id", "condition_key", "severity", "starts_at", "ends_at"); err != nil {
		return nil, err
	}
	if !severityValid(Str(fields, "severity")) || len(Str(fields, "condition_key")) > 1024 {
		return nil, fmt.Errorf("invalid classification severity/condition identity")
	}
	start, end, err := operationalInterval(fields)
	if err != nil || !end.After(t.now) || end.Sub(start) > 366*24*time.Hour {
		return nil, fmt.Errorf("invalid classification policy interval; use at most one year")
	}
	connection, err := t.Get(ctx, "connectors", Str(fields, "connector_id"))
	if err != nil || !visible(m, connection) || !visible(m, fields) {
		return nil, ErrNotFound
	}
	if Str(connection, "site") != "" && Str(connection, "site") != Str(fields, "site") {
		return nil, fmt.Errorf("invalid policy scope for monitoring source")
	}
	definition := Object{"site": Str(fields, "site"), "connector_id": Str(fields, "connector_id"), "condition_key": Str(fields, "condition_key"), "severity": Str(fields, "severity"), "starts_at": Stamp(start), "ends_at": Stamp(end)}
	policy := NewObject(t.now, fields)
	policy["starts_at"], policy["ends_at"] = Stamp(start), Stamp(end)
	policy["definition"], policy["definition_hash"] = definition, HashToken(string(Marshal(definition)))
	policy["policy_family_id"], policy["policy_revision"] = Str(policy, "id"), int64(1)
	policy["state"], policy["requester_id"], policy["requester"] = "draft", p.ID, p.Name
	if baseID := Str(fields, "base_policy_id"); baseID != "" {
		base, err := t.Get(ctx, "policies", baseID)
		if err != nil || !visible(m, base) || policyDefinition(base) == nil {
			return nil, ErrNotFound
		}
		for _, key := range []string{"site", "connector_id", "condition_key"} {
			if Str(policyDefinition(base), key) != Str(definition, key) {
				return nil, fmt.Errorf("invalid revision scope; source/site/condition are fixed within a policy family")
			}
		}
		policies, err := t.All(ctx, "policies")
		if err != nil {
			return nil, err
		}
		revision := Num(base, "policy_revision")
		for _, other := range policies {
			if Str(other, "policy_family_id") == Str(base, "policy_family_id") && Num(other, "policy_revision") > revision {
				revision = Num(other, "policy_revision")
			}
		}
		policy["policy_family_id"], policy["policy_revision"] = Str(base, "policy_family_id"), revision+1
	}
	return policy, nil
}

// classification changes presentation severity without changing observed state or routing.
func classification(alert Object, policies []Object, now time.Time) (string, Object, string) {
	source := Str(alert, "source_severity")
	if !severityValid(source) {
		return Str(alert, "severity"), nil, "source_severity_missing"
	}
	var exact, global Object
	exactCount, globalCount := 0, 0
	for _, policy := range policies {
		def := policyDefinition(policy)
		if !policyEffective(policy, now) || !policyMatches(def, alert) {
			continue
		}
		if Str(def, "site") == "" {
			global = policy
			globalCount++
		} else {
			exact = policy
			exactCount++
		}
	}
	if exactCount > 1 || (exactCount == 0 && globalCount > 1) {
		return source, nil, "ambiguous_policy"
	}
	selected := global
	if exactCount == 1 {
		selected = exact
	}
	if selected == nil {
		return source, nil, "source"
	}
	return Str(policyDefinition(selected), "severity"), selected, "classified"
}
func classifyAlert(alert Object, policies []Object, now time.Time) bool {
	severity, policy, status := classification(alert, policies, now)
	changed := Str(alert, "severity") != severity || Str(alert, "classification_status") != status || Str(alert, "policy_id") != Str(policy, "id") || Str(alert, "policy_definition_hash") != Str(policy, "definition_hash") || Num(alert, "policy_revision") != Num(policy, "policy_revision")
	if changed {
		alert["severity"], alert["classification_status"] = severity, status
		alert["policy_id"], alert["policy_definition_hash"], alert["policy_revision"] = Str(policy, "id"), Str(policy, "definition_hash"), Num(policy, "policy_revision")
	}
	return changed
}

// A bounded current-state sample; it never invokes ingress, routing, paging or automation.
func (t *Tx) policySample(ctx context.Context, def Object, m Membership) ([]Object, bool, error) {
	out := []Object{}
	if t.sql != nil {
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, `SELECT data FROM alerts WHERE workspace_id=$1
   AND data->>'connector_id'=$2 AND data->>'condition_key'=$3
   AND ($4='' OR data->>'site'=$4)
   AND (cardinality($5::text[])=0 OR data->>'site'=ANY($5::text[]))
   ORDER BY id LIMIT 201`, t.WS, Str(def, "connector_id"), Str(def, "condition_key"), Str(def, "site"), sites)
		if err != nil {
			return nil, false, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, false, err
			}
			var alert Object
			if err = json.Unmarshal(raw, &alert); err != nil {
				return nil, false, err
			}
			if len(out) == 200 {
				return out, true, nil
			}
			out = append(out, alert)
		}
		return out, false, rows.Err()
	}
	rows, err := t.All(ctx, "alerts")
	if err != nil {
		return nil, false, err
	}
	for _, alert := range rows {
		if !visible(m, alert) || !policyMatches(def, alert) {
			continue
		}
		if len(out) == 200 {
			return out, true, nil
		}
		out = append(out, alert)
	}
	return out, false, nil
}
func (t *Tx) previewPolicy(ctx context.Context, policy Object, m Membership) (Object, error) {
	def := policyDefinition(policy)
	if def == nil || Str(policy, "definition_hash") != HashToken(string(Marshal(def))) {
		return nil, ErrConflict
	}
	alerts, truncated, err := t.policySample(ctx, def, m)
	if err != nil {
		return nil, err
	}
	samples := []Object{}
	matches, changes, missing := 0, 0, 0
	for _, alert := range alerts {
		if !policyMatches(def, alert) {
			continue
		}
		matches++
		if !severityValid(Str(alert, "source_severity")) {
			missing++
		}
		if Str(alert, "severity") != Str(def, "severity") {
			changes++
		}
		samples = append(samples, Object{"alert_id": Str(alert, "id"), "alert_version": Num(alert, "version"), "state": Str(alert, "state"), "site": Str(alert, "site"), "current_severity": Str(alert, "severity"), "source_severity": Str(alert, "source_severity"), "proposed_severity": Str(def, "severity")})
	}
	baseDefinition := Object{}
	if Str(policy, "base_policy_id") != "" {
		base, err := t.Get(ctx, "policies", Str(policy, "base_policy_id"))
		if err != nil || !visible(m, base) {
			return nil, ErrNotFound
		}
		baseDefinition = policyDefinition(base)
	}
	diff := Object{}
	for _, key := range []string{"site", "connector_id", "condition_key", "severity", "starts_at", "ends_at"} {
		if Str(baseDefinition, key) != Str(def, key) {
			diff[key] = Object{"before": Str(baseDefinition, key), "after": Str(def, key)}
		}
	}
	return Object{"preview_id": ID(), "definition_hash": Str(policy, "definition_hash"), "sample_hash": HashToken(string(Marshal(samples))), "generated_at": Stamp(t.now), "sampled_alerts": len(alerts), "matching_alerts": matches, "severity_changes": changes, "source_severity_missing": missing, "truncated": truncated, "samples": samples, "diff": diff, "scope_sites": m.Sites, "mode": "current_state_classification_only", "limitation": "At most 200 matching current in-scope records, ordered by ID. This is not historical replay or proof of unseen fault detection. No delivery, state, suppression or automation is simulated."}, nil
}
func (t *Tx) validatePolicyPreview(ctx context.Context, policy Object, m Membership) error {
	var previous Object
	switch raw := policy["preview"].(type) {
	case map[string]any:
		previous = Object(raw)
	case Object:
		previous = raw
	}
	generated, err := time.Parse(time.RFC3339Nano, Str(previous, "generated_at"))
	if err != nil || generated.After(t.now) || t.now.Sub(generated) > 30*time.Minute || previous["truncated"] == true || Num(previous, "source_severity_missing") > 0 {
		return fmt.Errorf("invalid or incomplete policy preview; refresh within 30 minutes on a complete sample with source severity")
	}
	// Validate with the policy's full scope rather than the approving person's narrower sample.
	if len(m.Sites) > 0 && Str(policy, "site") == "" {
		return ErrNotFound
	}
	current, err := t.previewPolicy(ctx, policy, Membership{Sites: func() []string {
		if Str(policy, "site") != "" {
			return []string{Str(policy, "site")}
		}
		return nil
	}()})
	if err != nil {
		return err
	}
	if Str(previous, "definition_hash") != Str(policy, "definition_hash") || Str(previous, "sample_hash") != Str(current, "sample_hash") || Num(previous, "sampled_alerts") != Num(current, "sampled_alerts") || current["truncated"] == true {
		return ErrConflict
	}
	return nil
}
func (t *Tx) activatePolicy(ctx context.Context, policy Object, m Membership) error {
	if Str(policy, "state") != "approved" || Str(policy, "approved_definition_hash") != Str(policy, "definition_hash") {
		return ErrConflict
	}
	preview, _ := policy["preview"].(map[string]any)
	if Str(policy, "approved_preview_id") != Str(preview, "preview_id") || Str(policy, "approved_sample_hash") != Str(preview, "sample_hash") {
		return ErrConflict
	}
	if err := t.validatePolicyPreview(ctx, policy, m); err != nil {
		return err
	}
	def := policyDefinition(policy)
	start, end, err := operationalInterval(def)
	if err != nil || !end.After(t.now) {
		return ErrConflict
	}
	policies, err := t.All(ctx, "policies")
	if err != nil {
		return err
	}
	for _, other := range policies {
		otherDef := policyDefinition(other)
		if Str(other, "state") != "active" || Str(other, "id") == Str(policy, "id") {
			continue
		}
		if Str(otherDef, "site") != Str(def, "site") || Str(otherDef, "connector_id") != Str(def, "connector_id") || Str(otherDef, "condition_key") != Str(def, "condition_key") {
			continue
		}
		a, b, err := operationalInterval(otherDef)
		if err == nil && start.Before(b) && a.Before(end) {
			return ErrConflict
		}
	}
	return nil
}
