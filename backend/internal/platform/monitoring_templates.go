package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

func templateDefinition(o Object) Object { return monitoringProfile(o, "definition") }

func templateUsable(o Object, now time.Time) bool {
	definition := templateDefinition(o)
	due, err := time.Parse(time.RFC3339Nano, Str(definition, "review_due_at"))
	_, slotsErr := parseChecks(string(Marshal(definition["slots"])))
	return Str(o, "state") == "approved" && err == nil && slotsErr == nil && now.Before(due) &&
		Str(o, "definition_hash") == HashToken(string(Marshal(definition)))
}

func templateManageable(m Membership, o Object) bool {
	return visible(m, o) && (Str(o, "site") != "" || len(m.Sites) == 0)
}

func (s *Server) createMonitoringTemplate(ctx context.Context, t *Tx, p Principal, m Membership, body Object) (Object, error) {
	fields, err := cleanFields(body, "name", "owner", "site", "connector_kind", "device_type", "slots_json", "gap_alarm_json", "review_due_at", "qualification_evidence", "reason", "base_template_id")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "name", "owner", "connector_kind", "device_type", "slots_json", "review_due_at", "qualification_evidence", "reason"); err != nil {
		return nil, err
	}
	for key, max := range map[string]int{"name": 128, "owner": 256, "site": 256, "connector_kind": 64, "device_type": 128, "qualification_evidence": 4000, "reason": 4000} {
		if len(Str(fields, key)) > max || strings.ContainsRune(Str(fields, key), 0) {
			return nil, fmt.Errorf("invalid monitoring template field: %s", key)
		}
	}
	if !checkIdentity.MatchString(Str(fields, "connector_kind")) {
		return nil, fmt.Errorf("invalid connector kind")
	}
	if Str(fields, "connector_kind") != "telegraf" && !(s.Config.Dev && Str(fields, "connector_kind") == "lab") {
		return nil, fmt.Errorf("invalid supported connector kind")
	}
	if !templateManageable(m, fields) {
		return nil, ErrNotFound
	}
	slots, err := parseChecks(Str(fields, "slots_json"))
	if err != nil {
		return nil, err
	}
	alarm, err := parseCoverageAlarm(Str(fields, "gap_alarm_json"))
	if err != nil {
		return nil, err
	}
	due, err := time.Parse(time.RFC3339Nano, Str(fields, "review_due_at"))
	if err != nil || !due.After(t.now) || due.After(t.now.Add(366*24*time.Hour)) {
		return nil, fmt.Errorf("invalid template review deadline; supply a future time within one year")
	}
	total, err := t.Count(ctx, "monitoring_templates", nil)
	if err != nil {
		return nil, err
	}
	if total >= 2000 {
		return nil, fmt.Errorf("invalid template capacity; workspace retained revision budget of 2000 exceeded")
	}
	definition := Object{"name": Str(fields, "name"), "owner": Str(fields, "owner"), "site": Str(fields, "site"), "connector_kind": Str(fields, "connector_kind"), "device_type": Str(fields, "device_type"), "slots": slots, "gap_alarm": alarm, "review_due_at": Stamp(due), "qualification_evidence": Str(fields, "qualification_evidence")}
	// Hash the persisted JSON representation, including canonical object keys
	// inside check/alarm structs, so round trips cannot change approval identity.
	definition = Clone(definition)
	result := NewObject(t.now, Object{"record_type": "monitoring_template", "name": Str(fields, "name"), "owner": Str(fields, "owner"), "site": Str(fields, "site"), "state": "draft", "definition": definition, "definition_hash": HashToken(string(Marshal(definition))), "requested_by": p.ID, "requester": p.Name, "reason": Str(fields, "reason")})
	result["template_family_id"], result["template_revision"] = Str(result, "id"), int64(1)
	if baseID := Str(fields, "base_template_id"); baseID != "" {
		base, err := t.Get(ctx, "monitoring_templates", baseID)
		if err != nil {
			return nil, err
		}
		if !templateManageable(m, base) {
			return nil, ErrNotFound
		}
		for _, field := range []string{"site", "connector_kind", "device_type"} {
			if Str(templateDefinition(base), field) != Str(definition, field) {
				return nil, fmt.Errorf("invalid template revision scope; site, connector kind and device type stay fixed")
			}
		}
		family := Str(base, "template_family_id")
		revision := Num(base, "template_revision")
		if t.sql != nil {
			if err = t.sql.QueryRow(ctx, "SELECT coalesce(max(template_revision),0) FROM monitoring_templates WHERE workspace_id=$1 AND family_id=$2", t.WS, family).Scan(&revision); err != nil {
				return nil, err
			}
		} else {
			rows, err := t.All(ctx, "monitoring_templates")
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				if Str(row, "template_family_id") == family && Num(row, "template_revision") > revision {
					revision = Num(row, "template_revision")
				}
			}
		}
		result["base_template_id"], result["template_family_id"], result["template_revision"] = baseID, family, revision+1
	}
	return result, nil
}

func (t *Tx) applyTemplateAction(ctx context.Context, o Object, p Principal, action string, body Object) error {
	switch action {
	case "approve":
		if Str(o, "state") != "draft" {
			return ErrConflict
		}
		if Str(o, "requested_by") == p.ID {
			return ErrSeparation
		}
		probe := Clone(o)
		probe["state"] = "approved"
		if !templateUsable(probe, t.now) {
			return ErrConflict
		}
		o["state"], o["approved_by"], o["approved_at"] = "approved", p.ID, Stamp(t.now)
	case "retire":
		if Str(o, "state") == "retired" {
			return ErrConflict
		}
		if required(body, "reason") != nil || len(Str(body, "reason")) > 4000 || strings.ContainsRune(Str(body, "reason"), 0) {
			return fmt.Errorf("invalid template retirement reason")
		}
		o["state"], o["retired_by"], o["retired_at"], o["retirement_reason"] = "retired", p.ID, Stamp(t.now), Str(body, "reason")
	default:
		return ErrNotFound
	}
	return t.Audit(ctx, p.Name, "monitoring_template."+action, Str(o, "id"), Object{"definition_hash": o["definition_hash"], "template_revision": o["template_revision"], "reason": body["reason"]})
}

func (t *Tx) proposeTemplateProfile(ctx context.Context, asset Object, p Principal, m Membership, body Object) error {
	if required(body, "template_id", "template_version", "bindings_json", "reason") != nil || len(Str(body, "reason")) > 4000 || strings.ContainsRune(Str(body, "reason"), 0) {
		return fmt.Errorf("invalid template binding fields")
	}
	template, err := t.Get(ctx, "monitoring_templates", Str(body, "template_id"))
	if err != nil {
		return err
	}
	if !visible(m, template) {
		return ErrNotFound
	}
	if fmt.Sprint(Num(template, "version")) != Str(body, "template_version") || !templateUsable(template, t.now) {
		return ErrConflict
	}
	if Str(template, "site") != "" && Str(template, "site") != Str(asset, "site") {
		return ErrConflict
	}
	connector, err := t.Get(ctx, "connectors", Str(asset, "connector_id"))
	if err != nil {
		return err
	}
	definition := templateDefinition(template)
	if !visible(m, connector) || Str(connector, "state") == "disabled" || (Str(connector, "site") != "" && Str(connector, "site") != Str(asset, "site")) || !strings.EqualFold(Str(connector, "kind"), Str(definition, "connector_kind")) || !strings.EqualFold(Str(asset, "type"), Str(definition, "device_type")) {
		return ErrConflict
	}
	bindings, err := parseTemplateBindings(Str(body, "bindings_json"))
	if err != nil {
		return err
	}
	var slots []ExpectedCheck
	if json.Unmarshal(Marshal(definition["slots"]), &slots) != nil || len(bindings) != len(slots) {
		return fmt.Errorf("invalid check bindings; supply every template slot exactly once")
	}
	checks := []ExpectedCheck{}
	seen := map[string]bool{}
	for _, slot := range slots {
		key := bindings[slot.Key]
		if !checkIdentity.MatchString(key) || seen[key] {
			return fmt.Errorf("invalid check bindings; unique source keys are required for all slots")
		}
		seen[key] = true
		checks = append(checks, ExpectedCheck{key, slot.MaxAgeSeconds})
	}
	asset["monitoring_profile_candidate"] = Object{"name": Str(template, "name"), "checks": checks, "gap_alarm": definition["gap_alarm"], "reason": Str(body, "reason"), "requested_by": p.ID, "requested_at": Stamp(t.now), "template_id": Str(template, "id"), "template_family_id": template["template_family_id"], "template_revision": template["template_revision"], "template_version": template["version"], "template_definition_hash": template["definition_hash"], "template_owner": definition["owner"], "template_review_due_at": definition["review_due_at"], "bindings": bindings}
	if err = t.recordMonitoringProfile(ctx, asset, p, "profile_proposed"); err != nil {
		return err
	}
	return t.Audit(ctx, p.Name, "asset.template_proposed", Str(asset, "id"), Object{"template_id": template["id"], "template_revision": template["template_revision"], "template_definition_hash": template["definition_hash"], "checks": checks, "reason": body["reason"]})
}

func (t *Tx) validateTemplateCandidate(ctx context.Context, asset, profile Object) error {
	id := Str(profile, "template_id")
	if id == "" {
		return nil
	}
	template, err := t.Get(ctx, "monitoring_templates", id)
	if err != nil {
		return err
	}
	if !templateUsable(template, t.now) || Num(template, "version") != Num(profile, "template_version") || Str(template, "definition_hash") != Str(profile, "template_definition_hash") || (Str(template, "site") != "" && Str(template, "site") != Str(asset, "site")) {
		return ErrConflict
	}
	connector, err := t.Get(ctx, "connectors", Str(asset, "connector_id"))
	if err != nil {
		return err
	}
	definition := templateDefinition(template)
	if !strings.EqualFold(Str(connector, "kind"), Str(definition, "connector_kind")) || !strings.EqualFold(Str(asset, "type"), Str(definition, "device_type")) {
		return ErrConflict
	}
	return nil
}

func parseTemplateBindings(text string) (map[string]string, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("invalid check bindings JSON")
	}
	result := map[string]string{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("invalid check bindings JSON")
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("invalid check binding slot")
		}
		if _, found := result[key]; found {
			return nil, fmt.Errorf("invalid duplicate check binding slot")
		}
		var value string
		if decoder.Decode(&value) != nil || !checkIdentity.MatchString(value) || len(result) >= 32 {
			return nil, fmt.Errorf("invalid check bindings; supply at most 32 source check keys")
		}
		result[key] = value
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return nil, fmt.Errorf("invalid check bindings JSON")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid check bindings JSON")
	}
	return result, nil
}
