package platform

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func templateBody(now time.Time, site string) Object {
	return Object{"name": "Qualified router checks", "owner": "Network engineering", "site": site, "connector_kind": "lab", "device_type": "Router", "slots_json": `[{"key":"connectivity","max_age_seconds":300},{"key":"cpu","max_age_seconds":600}]`, "gap_alarm_json": `{"enabled":true,"delay_seconds":60,"initial_grace_seconds":120,"severity":"major"}`, "review_due_at": Stamp(now.Add(24 * time.Hour)), "qualification_evidence": "Local qualification record Q-2026-11", "reason": "Reviewed device check requirements"}
}
func (f *fixture) approvedTemplate(t *testing.T, site string) (Object, string) {
	t.Helper()
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates", templateBody(f.store.Clock(), site), 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	template := decodeObject(t, r)
	second := f.coverage(t)
	restore := f.asUser(t, second)
	r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates/"+Str(template, "id")+"/approve", Object{}, Num(template, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r), second
}
func (f *fixture) templateAsset(t *testing.T) Object {
	t.Helper()
	var asset Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(context.Background(), "assets")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if Str(row, "type") == "Router" && Str(row, "site") == "Tripoli DC" {
				asset = row
				f.asset = Str(row, "id")
				return nil
			}
		}
		return ErrNotFound
	}); err != nil {
		t.Fatal(err)
	}
	return asset
}
func templateBinding(template Object) Object {
	return Object{"template_id": Str(template, "id"), "template_version": strings.TrimSpace(string(Marshal(Num(template, "version")))), "bindings_json": `{"connectivity":"source:item:123","cpu":"source:item:456"}`, "reason": "Reviewed concrete device item identities"}
}

func TestMonitoringTemplateIndependentApprovalsAndBoundProfile(t *testing.T) {
	f := newFixture(t)
	asset := f.templateAsset(t)
	template, second := f.approvedTemplate(t, "")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + Str(asset, "id")
	r := f.do("POST", path+"/monitoring-template", templateBinding(template), Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	proposed := decodeObject(t, r)
	if len(monitoringProfile(proposed, "monitoring_profile")) != 0 {
		t.Fatal("template proposal activated without binding approval")
	}
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(proposed, "version"), true)
	if r.Code != 403 {
		t.Fatal("binding proposer approved own mapping", r.Code)
	}
	restore := f.asUser(t, second)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	profile := monitoringProfile(decodeObject(t, r), "monitoring_profile")
	checks := profileChecks(profile)
	if Str(profile, "template_id") != Str(template, "id") || Str(profile, "template_definition_hash") != Str(template, "definition_hash") || len(checks) != 2 || checks[0].Key != "source:item:123" || checks[1].MaxAgeSeconds != 600 || !coveragePolicyEnabled(profile) {
		t.Fatal("bound profile lost immutable source provenance", profile)
	}
	f.evaluateAlarms(t)
}

func TestMonitoringTemplateSharedReadDoesNotGrantGlobalWriteOrForeignSiteRead(t *testing.T) {
	f := newFixture(t)
	shared, second := f.approvedTemplate(t, "")
	private, _ := f.approvedTemplate(t, "Benghazi edge")
	f.auth.mu.Lock()
	f.auth.Memberships[second][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, second)
	defer restore()
	base := "/api/v1/workspaces/" + CoreWorkspace + "/monitoring_templates"
	r := f.do("GET", base, nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), Str(shared, "id")) || strings.Contains(r.Body.String(), Str(private, "id")) {
		t.Fatal("shared/site collection boundary failed", r.Body.String())
	}
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snapshot", nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), Str(shared, "id")) || strings.Contains(r.Body.String(), Str(private, "id")) {
		t.Fatal("shared/site snapshot boundary failed", r.Body.String())
	}
	r = f.do("POST", base+"/"+Str(shared, "id")+"/retire", Object{"reason": "Scoped caller cannot retire global knowledge"}, Num(shared, "version"), true)
	if r.Code != 404 {
		t.Fatal("site authority changed shared template", r.Code)
	}
	r = f.do("POST", base, templateBody(f.store.Clock(), ""), 0, true)
	if r.Code != 404 {
		t.Fatal("site authority created shared template", r.Code)
	}
	r = f.do("GET", base+"/"+Str(private, "id"), nil, 0, true)
	if r.Code != 404 {
		t.Fatal("foreign site template visible", r.Code)
	}
	r = f.do("POST", base, templateBody(f.store.Clock(), "Tripoli DC"), 0, true)
	if r.Code != 201 {
		t.Fatal("authorized site definition denied", r.Code, r.Body.String())
	}
}

func TestMonitoringTemplateRetirementAndExpiryPreserveAppliedEvidence(t *testing.T) {
	f := newFixture(t)
	asset := f.templateAsset(t)
	template, second := f.approvedTemplate(t, "")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + Str(asset, "id")
	r := f.do("POST", path+"/monitoring-template", templateBinding(template), Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	proposed := decodeObject(t, r)
	restore := f.asUser(t, second)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	applied := decodeObject(t, r)
	r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates/"+Str(template, "id")+"/retire", Object{"reason": "Replaced qualification definition"}, Num(template, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	r = f.do("POST", path+"/monitoring-template", templateBinding(template), Num(applied, "version"), true)
	if r.Code != 412 {
		t.Fatal("retired template proposed", r.Code)
	}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "assets", Str(asset, "id"))
		if err != nil {
			return err
		}
		if string(Marshal(monitoringProfile(current, "monitoring_profile"))) != string(Marshal(monitoringProfile(applied, "monitoring_profile"))) {
			t.Fatal("retirement rewrote approved profile")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	newTemplate, _ := f.approvedTemplate(t, "")
	due, _ := time.Parse(time.RFC3339Nano, Str(templateDefinition(newTemplate), "review_due_at"))
	f.store.Clock = func() time.Time { return due }
	r = f.do("POST", path+"/monitoring-template", templateBinding(newTemplate), Num(applied, "version"), true)
	if r.Code != 412 {
		t.Fatal("expired qualification applied", r.Code)
	}
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates/"+Str(newTemplate, "id"), nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"usable":false`) || !strings.Contains(r.Body.String(), `"review_overdue":true`) {
		t.Fatal("expired template presented as usable", r.Body.String())
	}
}

func TestMonitoringTemplateChangedAuthorityOrQualificationBlocksPendingApproval(t *testing.T) {
	f := newFixture(t)
	asset := f.templateAsset(t)
	template, second := f.approvedTemplate(t, "")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + Str(asset, "id")
	r := f.do("POST", path+"/monitoring-template", templateBinding(template), Num(asset, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	proposed := decodeObject(t, r)
	r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates/"+Str(template, "id")+"/retire", Object{"reason": "Qualification withdrawn before binding approval"}, Num(template, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	restore := f.asUser(t, second)
	r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("pending binding bypassed template retirement", r.Code)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Get(context.Background(), "assets", Str(asset, "id"))
		if err != nil {
			return err
		}
		if len(monitoringProfile(row, "monitoring_profile")) != 0 {
			t.Fatal("failed approval partially activated")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMonitoringTemplateRevisionConcurrencyAndDefinitionIsolation(t *testing.T) {
	f := newFixture(t)
	base, _ := f.approvedTemplate(t, "")
	body := templateBody(f.store.Clock(), "")
	body["base_template_id"] = Str(base, "id")
	body["owner"] = "New accountable owner"
	var wg sync.WaitGroup
	results := make(chan int64, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates", body, 0, true)
			if r.Code != 201 {
				t.Error(r.Code, r.Body.String())
				return
			}
			var row Object
			if err := json.Unmarshal(r.Body.Bytes(), &row); err != nil {
				t.Error(err)
				return
			}
			results <- Num(row, "template_revision")
		}()
	}
	wg.Wait()
	close(results)
	seen := map[int64]bool{}
	for revision := range results {
		if revision < 2 || revision > 5 || seen[revision] {
			t.Fatal("revision collision", revision)
		}
		seen[revision] = true
	}
	if len(seen) != 4 {
		t.Fatal("revision allocation incomplete", seen)
	}
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates/"+Str(base, "id"), nil, 0, true)
	if Str(templateDefinition(decodeObject(t, r)), "owner") != "Network engineering" {
		t.Fatal("new revision edited base definition")
	}
	body["site"] = "Tripoli DC"
	if r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/monitoring_templates", body, 0, true); r.Code != 400 {
		t.Fatal("family scope changed", r.Code, r.Body.String())
	}
}

func TestMonitoringTemplateRejectsIncompleteDuplicateAndMismatchedBindings(t *testing.T) {
	f := newFixture(t)
	asset := f.templateAsset(t)
	template, _ := f.approvedTemplate(t, "")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + Str(asset, "id") + "/monitoring-template"
	for _, bindings := range []string{`{}`, `{"connectivity":"source:item:123"}`, `{"connectivity":"source:item:123","cpu":"source:item:123"}`, `{"connectivity":"source:item:123","unknown":"source:item:456"}`, `{"connectivity":"source:item:123","cpu":123}`, `{"connectivity":"source:item:123","connectivity":"source:item:789","cpu":"source:item:456"}`, `{} {}`} {
		body := templateBinding(template)
		body["bindings_json"] = bindings
		if r := f.do("POST", path, body, Num(asset, "version"), true); r.Code != 400 {
			t.Fatal("invalid bindings accepted", bindings, r.Code, r.Body.String())
		}
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Get(context.Background(), "assets", Str(asset, "id"))
		if err != nil {
			return err
		}
		row["type"] = "Firewall"
		return tx.Put(context.Background(), "assets", row, Num(row, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if r := f.do("POST", path, templateBinding(template), Num(asset, "version")+1, true); r.Code != 412 {
		t.Fatal("template bound to unqualified device type", r.Code, r.Body.String())
	}
}

func TestMonitoringTemplateDefinitionApprovalAndExpiryGates(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/monitoring_templates"
	r := f.do("POST", base, templateBody(f.store.Clock(), ""), 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	draft := decodeObject(t, r)
	path := base + "/" + Str(draft, "id") + "/approve"
	if r := f.do("POST", path, Object{}, Num(draft, "version"), true); r.Code != 403 {
		t.Fatal("requester approved own definition", r.Code, r.Body.String())
	}
	second := f.coverage(t)
	due, _ := time.Parse(time.RFC3339Nano, Str(templateDefinition(draft), "review_due_at"))
	f.store.Clock = func() time.Time { return due }
	restore := f.asUser(t, second)
	r = f.do("POST", path, Object{}, Num(draft, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("overdue draft approved", r.Code, r.Body.String())
	}
	r = f.do("GET", base+"/"+Str(draft, "id"), nil, 0, true)
	if Str(decodeObject(t, r), "state") != "draft" {
		t.Fatal("failed approval changed definition state")
	}
	for _, deadline := range []time.Time{due.Add(-time.Second), due.Add(367 * 24 * time.Hour)} {
		body := templateBody(due, "")
		body["review_due_at"] = Stamp(deadline)
		if r := f.do("POST", base, body, 0, true); r.Code != 400 {
			t.Fatal("invalid review deadline accepted", r.Code)
		}
	}
}

func TestMonitoringTemplatePendingExpiryAndSourceChange(t *testing.T) {
	for _, mode := range []string{"review_expiry", "connector_kind", "connector_site", "connector_disabled"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			asset := f.templateAsset(t)
			template, second := f.approvedTemplate(t, "")
			path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + Str(asset, "id")
			r := f.do("POST", path+"/monitoring-template", templateBinding(template), Num(asset, "version"), true)
			if r.Code != 200 {
				t.Fatal(r.Code, r.Body.String())
			}
			proposed := decodeObject(t, r)
			if mode == "review_expiry" {
				due, _ := time.Parse(time.RFC3339Nano, Str(templateDefinition(template), "review_due_at"))
				f.store.Clock = func() time.Time { return due }
			} else if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				connector, err := tx.Get(context.Background(), "connectors", Str(asset, "connector_id"))
				if err != nil {
					return err
				}
				switch mode {
				case "connector_kind":
					connector["kind"] = "other"
				case "connector_site":
					connector["site"] = "Benghazi edge"
				case "connector_disabled":
					connector["state"] = "disabled"
				}
				return tx.Put(context.Background(), "connectors", connector, Num(connector, "version"))
			}); err != nil {
				t.Fatal(err)
			}
			restore := f.asUser(t, second)
			r = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(proposed, "version"), true)
			restore()
			if r.Code != 412 {
				t.Fatal("changed qualification/source bypassed approval", r.Code, r.Body.String())
			}
			r = f.do("GET", path, nil, 0, true)
			current := decodeObject(t, r)
			if Num(current, "version") != Num(proposed, "version") || len(monitoringProfile(current, "monitoring_profile")) != 0 {
				t.Fatal("failed approval partially committed")
			}
		})
	}
}

func TestMonitoringTemplateRetryRechecksSharedManagementAuthority(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/monitoring_templates"
	body := templateBody(f.store.Clock(), "")
	first := f.keyed(base, body, 0, "template-create-once")
	retry := f.keyed(base, body, 0, "template-create-once")
	if first.Code != 201 || first.Body.String() != retry.Body.String() {
		t.Fatal(first.Code, first.Body.String(), retry.Body.String())
	}
	draft := decodeObject(t, first)
	path := base + "/" + Str(draft, "id") + "/retire"
	retirement := Object{"reason": "Withdraw draft qualification"}
	first = f.keyed(path, retirement, Num(draft, "version"), "template-retire-once")
	retry = f.keyed(path, retirement, Num(draft, "version"), "template-retire-once")
	if first.Code != 200 || first.Body.String() != retry.Body.String() {
		t.Fatal(first.Code, first.Body.String(), retry.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if r := f.keyed(base, body, 0, "template-create-once"); r.Code != 404 {
		t.Fatal("create replay bypassed shared write restriction", r.Code)
	}
	if r := f.keyed(path, retirement, Num(draft, "version"), "template-retire-once"); r.Code != 404 {
		t.Fatal("action replay bypassed shared write restriction", r.Code)
	}
	if r := f.do("GET", base+"/"+Str(draft, "id"), nil, 0, true); r.Code != 200 {
		t.Fatal("shared read lost after site scope change", r.Code)
	}
}
