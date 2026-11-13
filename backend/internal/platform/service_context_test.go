package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func catalogBody(now time.Time, business string) Object {
	matrix := []Object{}
	for i, impact := range priorityLevels {
		for j, urgency := range priorityLevels {
			rank := i + j + 1
			if rank > 4 {
				rank = 4
			}
			matrix = append(matrix, Object{"impact": impact, "urgency": urgency, "priority": fmt.Sprint("P", rank)})
		}
	}
	return Object{"technical_owner_id": BootstrapUser, "business_owner_id": business, "support_hours": "24 hours daily; carrier faults handled by local operations", "timezone": "Africa/Tripoli", "criticality": "critical", "description": "Approved core network service boundary", "impact_definitions_json": `{"high":"Multiple sites unavailable","medium":"Limited service degradation","low":"Individual non-critical component"}`, "urgency_definitions_json": `{"high":"No acceptable workaround","medium":"Temporary workaround available","low":"Restoration can be scheduled"}`, "priority_matrix_json": string(Marshal(matrix)), "review_due_at": Stamp(now.Add(24 * time.Hour)), "reason": "Reviewed actual service ownership and business restoration matrix"}
}
func (f *fixture) createService(t *testing.T, site string) Object {
	t.Helper()
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/services", Object{"name": "Qualified service", "owner": "Pending catalogue", "site": site, "criticality": "high"}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) approveCatalog(t *testing.T, service Object, business string) Object {
	t.Helper()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(service, "id")
	r := f.do("POST", path+"/catalog-propose", catalogBody(f.store.Clock(), business), Num(service, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	proposed := decodeObject(t, r)
	restore := f.asUser(t, business)
	r = f.do("POST", path+"/catalog-approve", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func assessmentBody(service Object) Object {
	catalog := catalogSnapshot(service)
	return Object{"service_id": Str(service, "id"), "catalog_revision": fmt.Sprint(Num(catalog, "revision")), "catalog_definition_hash": Str(catalog, "definition_hash"), "impact": "high", "urgency": "high", "evidence": "Multiple sites validated without a usable workaround"}
}

func TestServiceCatalogueRequiresIndependentSelectedBusinessOwner(t *testing.T) {
	f := newFixture(t)
	service := f.createService(t, "Tripoli DC")
	owner := f.coverage(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(service, "id")
	r := f.do("POST", path+"/catalog-propose", catalogBody(f.store.Clock(), owner), Num(service, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	proposed := decodeObject(t, r)
	if Str(catalogSnapshot(proposed), "state") != "" || Str(proposed, "owner") != "Pending catalogue" {
		t.Fatal("proposal activated ownership or priority")
	}
	if r := f.do("POST", path+"/catalog-approve", Object{}, Num(proposed, "version"), true); r.Code != 403 {
		t.Fatal("proposer approved own catalogue", r.Code)
	}
	unrelated := f.coverage(t)
	restore := f.asUser(t, unrelated)
	r = f.do("POST", path+"/catalog-approve", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 404 {
		t.Fatal("unassigned lead approved business matrix", r.Code, r.Body.String())
	}
	restore = f.asUser(t, owner)
	r = f.do("POST", path+"/catalog-approve", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	approved := decodeObject(t, r)
	catalog := catalogSnapshot(approved)
	if Num(catalog, "revision") != 1 || Str(catalog, "approved_by") != owner || !catalogQualified(catalog, f.store.Clock()) || Str(approved, "state") != "unknown" || Str(approved, "criticality") != "critical" {
		t.Fatal("approved catalogue missing governance or inferred service health", approved)
	}
	history := f.do("GET", path+"/catalog-history", nil, 0, true)
	if history.Code != 200 || len(historyItems(t, decodeObject(t, history))) != 2 {
		t.Fatal("proposal/approval evidence missing", history.Body.String())
	}
}

func TestServiceCatalogueRejectsInvalidMatricesDimensionsOwnersAndExpiry(t *testing.T) {
	f := newFixture(t)
	service := f.createService(t, "Tripoli DC")
	owner := f.coverage(t)
	body := catalogBody(f.store.Clock(), owner)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(service, "id")
	for _, change := range []Object{{"timezone": "Local"}, {"priority_matrix_json": "[]"}, {"priority_matrix_json": `[{"impact":"high","impact":"low","urgency":"high","priority":"P1"}]`}, {"priority_matrix_json": Str(body, "priority_matrix_json") + " []"}, {"priority_matrix_json": strings.Replace(Str(body, "priority_matrix_json"), `"priority":"P1"`, `"priority":"P4"`, 1)}, {"impact_definitions_json": `{"high":"a","medium":"b","low":"c","extra":"d"}`}, {"impact_definitions_json": `{"high":"a","high":"b","medium":"c","low":"d"}`}, {"urgency_definitions_json": `{"high":"","medium":"b","low":"c"}`}, {"timezone": "Missing/Timezone"}, {"review_due_at": Stamp(f.store.Clock().Add(367 * 24 * time.Hour))}, {"criticality": "P1"}} {
		invalid := Clone(body)
		for key, value := range change {
			invalid[key] = value
		}
		if r := f.do("POST", path+"/catalog-propose", invalid, Num(service, "version"), true); r.Code != 400 {
			t.Fatal("invalid catalogue accepted", change, r.Code, r.Body.String())
		}
	}
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "viewer"
	f.auth.mu.Unlock()
	if r := f.do("POST", path+"/catalog-propose", body, Num(service, "version"), true); r.Code != 404 {
		t.Fatal("non-responder business owner selected", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "lead"
	f.auth.mu.Unlock()
	r := f.do("POST", path+"/catalog-propose", body, Num(service, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	proposed := decodeObject(t, r)
	due, _ := time.Parse(time.RFC3339Nano, Str(monitoringProfile(monitoringProfile(proposed, "catalog_candidate"), "definition"), "review_due_at"))
	f.store.Clock = func() time.Time { return due }
	restore := f.asUser(t, owner)
	r = f.do("POST", path+"/catalog-approve", Object{}, Num(proposed, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("expired candidate approved", r.Code, r.Body.String())
	}
	current := decodeObject(t, f.do("GET", path, nil, 0, true))
	if Num(current, "version") != Num(proposed, "version") || len(catalogSnapshot(current)) != 0 {
		t.Fatal("failed approval partially committed")
	}
}

func TestServiceRelationshipsAtomicRetryApprovalAndRetirement(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	service := f.createService(t, "")
	owner := f.coverage(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/asset_service_links"
	body := Object{"asset_id": f.asset, "service_id": Str(service, "id"), "reason": "Reviewed manual dependency"}
	var wg sync.WaitGroup
	responses := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.keyed(base, body, 0, "relationship-create-once")
			if r.Code != 201 {
				t.Error(r.Code, r.Body.String())
				return
			}
			responses <- r.Body.String()
		}()
	}
	wg.Wait()
	close(responses)
	first := ""
	for result := range responses {
		if first == "" {
			first = result
		} else if first != result {
			t.Fatal("retry returned different relationship")
		}
	}
	r := f.keyed(base, body, 0, "relationship-create-once")
	link := decodeObject(t, r)
	path := base + "/" + Str(link, "id")
	if r := f.do("POST", base, body, 0, true); r.Code != 412 {
		t.Fatal("second live pair allowed", r.Code)
	}
	if r := f.do("POST", path+"/approve", Object{}, Num(link, "version"), true); r.Code != 403 {
		t.Fatal("self-approved relationship", r.Code)
	}
	restore := f.asUser(t, owner)
	r = f.do("POST", path+"/approve", Object{}, Num(link, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	link = decodeObject(t, r)
	page := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/services/"+Str(service, "id")+"/components", nil, 0, true)
	if page.Code != 200 || len(historyItems(t, decodeObject(t, page))) != 1 {
		t.Fatal("approved component mapping missing", page.Body.String())
	}
	now := f.store.Clock().Add(6 * time.Minute)
	f.store.Clock = func() time.Time { return now }
	page = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/services/"+Str(service, "id")+"/components", nil, 0, true)
	component := monitoringProfile(historyItems(t, decodeObject(t, page))[0], "component")
	if Str(component, "state") != "unknown" || Str(component, "freshness") != "stale" {
		t.Fatal("old component health presented as current", component)
	}
	r = f.do("POST", path+"/retire", Object{"reason": "Dependency withdrawn"}, Num(link, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := f.do("POST", base, body, 0, true); r.Code != 201 {
		t.Fatal("new relationship cannot be proposed after retirement", r.Code, r.Body.String())
	}
}

func TestServiceSharedReadsAndMutationReplayRespectCurrentScope(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	owner := f.coverage(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	create := Object{"name": "Shared governed service", "owner": "Infrastructure", "site": ""}
	first := f.keyed(base+"/services", create, 0, "shared-service-create")
	if first.Code != 201 {
		t.Fatal(first.Code, first.Body.String())
	}
	shared := decodeObject(t, first)
	shared = f.approveCatalog(t, shared, owner)
	private := f.createService(t, "Benghazi edge")
	body := Object{"asset_id": f.asset, "service_id": Str(shared, "id"), "reason": "Shared service used by scoped component"}
	linkResponse := f.keyed(base+"/asset_service_links", body, 0, "scoped-shared-link")
	if linkResponse.Code != 201 {
		t.Fatal(linkResponse.Code, linkResponse.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	for _, suffix := range []string{"/services", "/snapshot", "/services/" + Str(shared, "id"), "/services/" + Str(shared, "id") + "/catalog-history"} {
		r := f.do("GET", base+suffix, nil, 0, true)
		if r.Code != 200 || strings.Contains(r.Body.String(), Str(private, "id")) {
			t.Fatal("shared/foreign service scope failed", suffix, r.Code, r.Body.String())
		}
	}
	if r := f.keyed(base+"/services", create, 0, "shared-service-create"); r.Code != 404 {
		t.Fatal("cached shared creation granted global writes", r.Code)
	}
	if r := f.do("POST", base+"/services/"+Str(shared, "id")+"/catalog-propose", catalogBody(f.store.Clock(), owner), Num(shared, "version"), true); r.Code != 404 {
		t.Fatal("site scope edited shared catalogue", r.Code)
	}
	if r := f.keyed(base+"/asset_service_links", body, 0, "scoped-shared-link"); r.Code != 201 {
		t.Fatal("shared read failed scoped component relation", r.Code, r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Benghazi edge"}
	f.auth.mu.Unlock()
	if r := f.keyed(base+"/asset_service_links", body, 0, "scoped-shared-link"); r.Code != 404 {
		t.Fatal("relationship replay bypassed current asset scope", r.Code)
	}
}

func TestServicePriorityAssessmentUsesApprovedMatrixAndReviewedAlertLink(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	owner := f.coverage(t)
	service := f.approveCatalog(t, f.createService(t, "Tripoli DC"), owner)
	f.apply(t, f.event("business-priority", "firing", 1))
	ctx := context.Background()
	var alert Object
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		alert, err = tx.Find(ctx, "alerts", Object{"occurrence_id": "business-priority"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	r := f.do("POST", base+"/incidents", Object{"summary": "Validate WAN business impact", "priority": "P3", "alert_id": Str(alert, "id")}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	incident := decodeObject(t, r)
	path := base + "/incidents/" + Str(incident, "id") + "/assess-priority"
	body := assessmentBody(service)
	if r := f.do("POST", path, body, Num(incident, "version"), true); r.Code != 404 {
		t.Fatal("free-text label became approved service dependency", r.Code)
	}
	r = f.do("POST", base+"/asset_service_links", Object{"asset_id": f.asset, "service_id": Str(service, "id"), "reason": "Device-to-service dependency verified"}, 0, true)
	link := decodeObject(t, r)
	restore := f.asUser(t, owner)
	r = f.do("POST", base+"/asset_service_links/"+Str(link, "id")+"/approve", Object{}, Num(link, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := f.keyed(path, body, Num(incident, "version"), "assess-once")
	retry := f.keyed(path, body, Num(incident, "version"), "assess-once")
	if first.Code != 200 || first.Body.String() != retry.Body.String() {
		t.Fatal(first.Code, first.Body.String(), retry.Body.String())
	}
	assessed := decodeObject(t, first)
	assessment := monitoringProfile(assessed, "priority_assessment")
	if Str(assessed, "priority") != "P1" || Num(assessment, "catalog_revision") != 1 || Str(assessment, "catalog_definition_hash") != Str(catalogSnapshot(service), "definition_hash") || !strings.Contains(first.Body.String(), "Priority assessed as P1") {
		t.Fatal("approved matrix/provenance not recorded", assessed)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(ctx, "alerts", Str(alert, "id"))
		if err != nil {
			return err
		}
		if Str(current, "source_severity") != Str(alert, "source_severity") || Str(current, "severity") != Str(alert, "severity") {
			t.Fatal("business priority changed technical severity")
		}
		current, err = tx.Get(ctx, "services", Str(service, "id"))
		if err != nil {
			return err
		}
		if Str(current, "state") != "unknown" {
			t.Fatal("component inferred service outage")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r = f.do("POST", base+"/services/"+Str(service, "id")+"/catalog-retire", Object{"reason": "Replace reviewed restoration matrix"}, Num(service, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	retained := decodeObject(t, f.do("GET", base+"/incidents/"+Str(incident, "id"), nil, 0, true))
	if string(Marshal(monitoringProfile(retained, "priority_assessment"))) != string(Marshal(assessment)) || Str(retained, "priority") != "P1" {
		t.Fatal("retirement rewrote incident assessment")
	}
}

func TestServicePriorityExpiryRetirementAndOwnerRevocationAreAtomic(t *testing.T) {
	for _, mode := range []string{"expired", "retired", "owner_revoked", "matrix_changed", "closed", "resolved"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			owner := f.coverage(t)
			service := f.approveCatalog(t, f.createService(t, "Tripoli DC"), owner)
			base := "/api/v1/workspaces/" + CoreWorkspace
			r := f.do("POST", base+"/incidents", Object{"summary": "Manual verified service incident", "priority": "P4", "site": "Tripoli DC"}, 0, true)
			incident := decodeObject(t, r)
			body := assessmentBody(service)
			switch mode {
			case "expired":
				due, _ := time.Parse(time.RFC3339Nano, Str(monitoringProfile(catalogSnapshot(service), "definition"), "review_due_at"))
				f.store.Clock = func() time.Time { return due }
			case "retired":
				r = f.do("POST", base+"/services/"+Str(service, "id")+"/catalog-retire", Object{"reason": "Matrix qualification withdrawn"}, Num(service, "version"), true)
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
			case "owner_revoked":
				f.auth.mu.Lock()
				f.auth.Users[owner] = User{ID: owner, Active: false}
				f.auth.mu.Unlock()
			case "matrix_changed":
				f.approveCatalog(t, service, owner)
			case "closed", "resolved":
				if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					current, err := tx.Get(context.Background(), "incidents", Str(incident, "id"))
					if err != nil {
						return err
					}
					current["state"] = mode
					if err = tx.Put(context.Background(), "incidents", current, Num(current, "version")); err != nil {
						return err
					}
					incident = current
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			r = f.do("POST", base+"/incidents/"+Str(incident, "id")+"/assess-priority", body, Num(incident, "version"), true)
			if r.Code != 412 && !(mode == "owner_revoked" && r.Code == 404) {
				t.Fatal("invalid current catalogue applied", mode, r.Code, r.Body.String())
			}
			current := decodeObject(t, f.do("GET", base+"/incidents/"+Str(incident, "id"), nil, 0, true))
			if Num(current, "version") != Num(incident, "version") || Str(current, "priority") != "P4" || len(monitoringProfile(current, "priority_assessment")) != 0 {
				t.Fatal("failed assessment partially changed incident", current)
			}
		})
	}
}

func TestServiceCatalogueHistoryPaginationAndAppliedEvidenceSurviveRevision(t *testing.T) {
	f := newFixture(t)
	owner := f.coverage(t)
	service := f.createService(t, "Tripoli DC")
	for i := 0; i < 26; i++ {
		service = f.approveCatalog(t, service, owner)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/services/" + Str(service, "id")
	r := f.do("GET", base+"/catalog-history", nil, 0, true)
	page := decodeObject(t, r)
	first := historyItems(t, page)
	if r.Code != 200 || len(first) != 50 || Num(page, "next_before_version") < 1 {
		t.Fatal("history not bounded/paged", r.Code, page)
	}
	r = f.do("GET", base+"/catalog-history?before_version="+fmt.Sprint(Num(page, "next_before_version")), nil, 0, true)
	second := historyItems(t, decodeObject(t, r))
	if r.Code != 200 || len(second) != 2 {
		t.Fatal("history final page incorrect", r.Code, r.Body.String())
	}
	seen := map[string]bool{}
	for _, item := range append(first, second...) {
		if seen[Str(item, "id")] {
			t.Fatal("duplicated history entry")
		}
		seen[Str(item, "id")] = true
	}
	if Num(catalogSnapshot(service), "revision") != 26 || Num(monitoringProfile(second[len(second)-1], "catalog"), "revision") != 1 {
		t.Fatal("retained revision evidence changed")
	}
}
