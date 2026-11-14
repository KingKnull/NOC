package platform

import (
	"net/http"
	"strconv"
	"strings"
)

// Validate a draft using the same parser/binding as proposal. There are no
// samples, detector state, policy writes, audit entries or paging decisions.
func (s *Server) validateMetricConditions(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Numeric policy validation accepts no query parameters.")
		return
	}
	body, err := readCollectorRepair(r, []string{"collector_definition_hash", "rules_json"})
	if err != nil || len(body) != 2 || required(body, "collector_definition_hash", "rules_json") != nil || !inventoryHash.MatchString(Str(body, "collector_definition_hash")) {
		problem(w, 400, "invalid_request", "Supply exact rules_json and current collector_definition_hash strings.")
		return
	}
	current, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if current.ID != p.ID {
		problem(w, 401, "unauthenticated", "Numeric policy validation session changed.")
		return
	}
	expected, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || expected < 1 {
		problem(w, 428, "version_required", "Supply the current collector version.")
		return
	}
	var result Object
	var invalidRules error
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		member, err := t.triageMembership(r.Context(), current)
		if err != nil {
			return err
		}
		if !allowed(member, "engineer") {
			return ErrNotFound
		}
		source, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		definition, asset, err := t.conditionBinding(r.Context(), source, &member)
		if err != nil {
			return err
		}
		if Num(source, "version") != expected || Str(definition, "definition_hash") != Str(body, "collector_definition_hash") {
			return ErrConflict
		}
		rules, err := parseMetricConditions(Str(body, "rules_json"), Str(definition, "template"))
		if err != nil {
			invalidRules = err
			return err
		}
		canonical := string(Marshal(rules))
		result = Object{"validation_kind": "numeric-policy-validation-v1", "workspace_id": t.WS, "connector_id": Str(source, "id"), "connector_version": Num(source, "version"), "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "site": Str(asset, "site"), "collector_definition_hash": Str(definition, "definition_hash"), "template": Str(definition, "template"), "as_of": Stamp(t.now), "rules_json_sha256": HashToken(Str(body, "rules_json")), "rules_json_bytes": len(Str(body, "rules_json")), "canonical_rules_json": canonical, "canonical_rules_sha256": HashToken(canonical), "policy_status": "not_proposed", "evaluation_status": "not_evaluated", "measurement_note": "Only rule structure, supported measurement family and current collector/asset binding were validated. Complete series identity, units, counter meaning and failure/recovery behavior require real sample commissioning. No samples were replayed, no policy proposed/approved and no detector, coverage, alert or paging state changed."}
		return nil
	})
	if err != nil {
		if invalidRules != nil {
			problem(w, 400, "invalid_rules", invalidRules.Error())
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
