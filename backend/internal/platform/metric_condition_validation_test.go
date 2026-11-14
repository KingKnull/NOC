package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func numericValidationPath(f *fixture) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/condition-validate"
}

func TestNumericPolicyValidationCompilesExactDraftWithoutOperationalChanges(t *testing.T) {
	f, source, _, _ := conditionFixture(t, numericRule())
	before := collectorDomainSnapshot(t, f)
	body := conditionProposal(source, numericRule())
	delete(body, "reason")
	delete(body, "qualification_evidence")
	response := f.do("POST", numericValidationPath(f), body, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := decodeObject(t, response)
	if Str(result, "policy_status") != "not_proposed" || Str(result, "evaluation_status") != "not_evaluated" || Str(result, "rules_json_sha256") != HashToken(Str(body, "rules_json")) || Str(result, "canonical_rules_sha256") != HashToken(Str(result, "canonical_rules_json")) || Num(result, "connector_version") != Num(source, "version") {
		t.Fatal(result)
	}
	var parsed []MetricConditionRule
	if json.Unmarshal([]byte(Str(result, "canonical_rules_json")), &parsed) != nil || len(parsed) != 1 || parsed[0].Key != numericRule().Key {
		t.Fatal(result)
	}
	if !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("validation changed source, policy, detector, alert, audit, jobs or paging")
	}
	// Even exact repeated validation does not create an idempotency/cache row.
	if response = f.do("POST", numericValidationPath(f), body, Num(source, "version"), true); response.Code != 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal(response.Code, response.Body.String())
	}
	// Explicit offline fixture capture for the console interoperability check.
	if path := os.Getenv("NOC_NUMERIC_VALIDATION_FIXTURE"); path != "" {
		definition := monitoringProfile(source, "collector_config")
		fixture := Object{"scope": "Real httptest API and MemoryStore; no installed API/database/collector", "request": body, "response": result, "connector": Object{"id": Str(source, "id"), "version": Num(source, "version"), "site": Str(source, "site"), "collector_config": Object{"definition_hash": definition["definition_hash"], "asset_id": definition["asset_id"], "source_asset_id": definition["source_asset_id"], "template": definition["template"]}}}
		if err := os.WriteFile(path, Marshal(fixture), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNumericPolicyValidationRejectsDuplicateAliasedAndUnboundedDefinitions(t *testing.T) {
	f, source, _, _ := conditionFixture(t, numericRule())
	body := conditionProposal(source, numericRule())
	delete(body, "reason")
	delete(body, "qualification_evidence")
	raw := Str(body, "rules_json")
	for _, text := range []string{strings.Replace(raw, `"fire_threshold":10`, `"fire_threshold":10,"fire_threshold":99`, 1), strings.Replace(raw, `"fire_threshold":10`, `"fire_threshold":10,"Fire_Threshold":99`, 1), strings.Replace(raw, `"host":"approved-host"`, `"host":"approved-host","\u0068ost":"other"`, 1), "[]", strings.Repeat(" ", 16001), strings.Replace(raw, `"clear_threshold":20`, `"clear_threshold":10`, 1)} {
		before := collectorDomainSnapshot(t, f)
		changed := Clone(body)
		changed["rules_json"] = text
		response := f.do("POST", numericValidationPath(f), changed, Num(source, "version"), true)
		if response.Code != 400 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if _, err := parseMetricConditions(strings.Replace(raw, `"fire_threshold":10`, `"fire_threshold":10,"Fire_Threshold":99`, 1), "host_linux"); err == nil {
		t.Fatal("aliased field silently overrode threshold")
	}
}

func TestNumericPolicyValidationRequiresCurrentScopeCSRFVersionAndBinding(t *testing.T) {
	for _, scenario := range []string{"version", "configuration", "csrf", "viewer", "site", "paused", "query"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _, _ := conditionFixture(t, numericRule())
			body := conditionProposal(source, numericRule())
			delete(body, "reason")
			delete(body, "qualification_evidence")
			version := Num(source, "version")
			code := 412
			switch scenario {
			case "version":
				version--
			case "configuration":
				body["collector_definition_hash"] = strings.Repeat("a", 64)
			case "viewer":
				f.auth.Memberships[f.user.ID][0].Role = "viewer"
				code = 403
			case "site":
				f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
				code = 404
			case "paused":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.Workspaces[CoreWorkspace]["state"] = "suspended"; return nil })
				code = 404
			case "csrf":
				code = 403
			case "query":
				code = 400
			}
			before := collectorDomainSnapshot(t, f)
			path := numericValidationPath(f)
			if scenario == "query" {
				path += "?unexpected=1"
			}
			request := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("If-Match", json.Number(string(Marshal(version))).String())
			request.AddCookie(f.cookie)
			if scenario != "csrf" {
				request.Header.Set("X-CSRF-Token", f.user.CSRF)
			}
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			if response.Code != code || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
}

func TestNumericPolicyValidationRechecksAuthorityAfterBodyRead(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "version"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _, _ := conditionFixture(t, numericRule())
			body := conditionProposal(source, numericRule())
			delete(body, "reason")
			delete(body, "qualification_evidence")
			var after []byte
			reader := &collectorReviewBody{Reader: bytes.NewReader(Marshal(body)), hook: func() {
				switch scenario {
				case "logout":
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				case "role":
					f.auth.Memberships[f.user.ID][0].Role = "viewer"
				case "site":
					f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
				case "version":
					_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
						row, _ := tx.Get(context.Background(), "connectors", f.connector)
						return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
					})
				}
				after = collectorDomainSnapshot(t, f)
			}}
			request := httptest.NewRequest("POST", numericValidationPath(f), reader)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", "http://noc.test")
			request.Header.Set("If-Match", string(Marshal(Num(source, "version"))))
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
			request.AddCookie(f.cookie)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			expected := map[string]int{"logout": 401, "role": 403, "site": 404, "version": 412}[scenario]
			if !reader.called || response.Code != expected || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal("authority change was not safely rejected after body read", response.Code, response.Body.String())
			}
		})
	}
}
