package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const operationalBase = "/api/v1/workspaces/" + CoreWorkspace

func (f *fixture) problemRecord(t *testing.T, site string) Object {
	t.Helper()
	r := f.do("POST", operationalBase+"/problems", Object{"summary": "Recurring access interruption", "owner_id": BootstrapUser, "impact": "Service access interrupted", "risk": "Recurrence possible", "action_plan": "Validate cause and corrective work", "due_at": Stamp(f.store.Clock().Add(7 * 24 * time.Hour)), "site": site}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) problemAction(t *testing.T, o Object, action string, body Object) Object {
	t.Helper()
	r := f.do("POST", operationalBase+"/problems/"+Str(o, "id")+"/"+action, body, Num(o, "version"), true)
	if r.Code != 200 {
		t.Fatal(action, r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) plainIncident(t *testing.T, site string) Object {
	t.Helper()
	r := f.do("POST", operationalBase+"/incidents", Object{"summary": "Access failure", "priority": "P2", "site": site}, 0, true)
	if r.Code != 201 {
		t.Fatal(r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) relatedView(t *testing.T, o Object, kind, suffix string) Object {
	t.Helper()
	r := f.do("GET", operationalBase+"/"+kind+"/"+Str(o, "id")+"/"+suffix, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) sourceSignal(t *testing.T, site, state string) Object {
	t.Helper()
	var a Object
	e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		a = NewObject(tx.now, Object{"summary": "Independent signal", "site": site, "state": state, "condition_key": ID(), "occurrence_id": ID(), "severity": "major"})
		return tx.Put(context.Background(), "alerts", a, 0)
	})
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func linkBody(kind, id, relation string) Object {
	return Object{"link_kind": kind, "target_id": id, "relation": relation, "reason": "Explicit investigation reference", "audience": "operational"}
}
func TestIncidentGroupingRequiresCurrentCohortReviewAndPreservesSignals(t *testing.T) {
	f := newFixture(t)
	o := f.plainIncident(t, "Tripoli DC")
	a := f.sourceSignal(t, "Tripoli DC", "firing")
	o = f.majorAction(t, o, "link", linkBody("alert", Str(a, "id"), "grouped-signal"))
	o = f.majorAction(t, o, "transition", Object{"state": "investigating"})
	o = f.majorAction(t, o, "transition", Object{"state": "monitoring"})
	path := operationalBase + "/incidents/" + Str(o, "id")
	body := Object{"state": "resolved", "evidence": "Service probes passed"}
	if r := f.do("POST", path+"/transition", body, Num(o, "version"), true); r.Code != 400 {
		t.Fatal("unreviewed group restored", r.Body.String())
	}
	review := f.relatedView(t, o, "incidents", "link-review")
	body["group_validation"], body["group_review_hash"] = "Every grouped signal reviewed", Str(review, "group_review_hash")
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		x, e := tx.Get(context.Background(), "alerts", Str(a, "id"))
		if e != nil {
			return e
		}
		x["summary"] = "New source revision"
		return tx.Put(context.Background(), "alerts", x, Num(x, "version"))
	}); e != nil {
		t.Fatal(e)
	}
	if r := f.do("POST", path+"/transition", body, Num(o, "version"), true); r.Code != 412 {
		t.Fatal("stale source cohort accepted", r.Body.String())
	}
	body["group_review_hash"] = Str(f.relatedView(t, o, "incidents", "link-review"), "group_review_hash")
	o = f.majorAction(t, o, "transition", body)
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		x, e := tx.Get(context.Background(), "alerts", Str(a, "id"))
		if e == nil && (Str(x, "state") != "firing" || x["acknowledged"] == true) {
			t.Fatal("restoration changed independent source")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	another := f.sourceSignal(t, "Tripoli DC", "firing")
	if r := f.do("POST", path+"/link", linkBody("alert", Str(another, "id"), "grouped-signal"), Num(o, "version"), true); r.Code != 412 {
		t.Fatal("firing source attached to restored incident", r.Body.String())
	}
}
func TestIncidentLinkPrivacyPaginationShapesAndCurrentScopeRetry(t *testing.T) {
	f := newFixture(t)
	reader := f.coverage(t)
	o := f.plainIncident(t, "Tripoli DC")
	hidden := f.plainIncident(t, "Remote DC")
	body := linkBody("incident", Str(hidden, "id"), "related")
	path := operationalBase + "/incidents/" + Str(o, "id")
	version := Num(o, "version")
	first := f.keyed(path+"/link", body, version, "edge-once")
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	o = decodeObject(t, first)
	if strings.Contains(first.Body.String(), Str(hidden, "id")) {
		t.Fatal("target copied into generic parent")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.Memberships[reader][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if r := f.keyed(path+"/link", body, version, "edge-once"); r.Code != 404 {
		t.Fatal("revoked target retry disclosed cached response", r.Body.String())
	}
	restore := f.asUser(t, reader)
	view := f.relatedView(t, o, "incidents", "links?limit=1")
	if len(view["items"].([]any)) != 0 || view["next_cursor"] != nil {
		t.Fatal("hidden edge affected pagination", view)
	}
	restore()
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = nil
	f.auth.mu.Unlock()
	invalid := Clone(body)
	invalid["system_ref"] = "local"
	if r := f.do("POST", path+"/link", invalid, Num(o, "version"), true); r.Code != 400 {
		t.Fatal("extraneous external ref accepted", r.Body.String())
	}
	if r := f.do("POST", path+"/link", linkBody("incident", Str(o, "id"), "related"), Num(o, "version"), true); r.Code != 412 {
		t.Fatal("self edge accepted", r.Body.String())
	}
	if r := f.do("POST", operationalBase+"/incidents/"+Str(hidden, "id")+"/link", linkBody("incident", Str(o, "id"), "recurrence"), Num(hidden, "version"), true); r.Code != 412 {
		t.Fatal("unordered duplicate edge accepted", r.Body.String())
	}
	external := Object{"link_kind": "carrier", "system_ref": "local/carrier", "record_ref": "C-22", "relation": "carrier-case", "reason": "Shared carrier case", "audience": "operational"}
	o = f.majorAction(t, o, "link", external)
	hidden = f.majorAction(t, hidden, "link", external)
	external["system_ref"] = "https://external.example"
	if r := f.do("POST", path+"/link", external, Num(o, "version"), true); r.Code != 400 {
		t.Fatal("URL identifier accepted", r.Body.String())
	}
}
func TestProblemOwnershipCauseAudienceAndWorkaroundExpiry(t *testing.T) {
	f := newFixture(t)
	reviewer := f.coverage(t)
	now := f.store.Clock()
	f.store.Clock = func() time.Time { return now }
	o := f.problemRecord(t, "Tripoli DC")
	due := Str(o, "due_at")
	o = f.problemAction(t, o, "analysis", Object{"method": "five-whys", "hypothesis": "Restricted suspected fault 718", "confidence": "probable", "evidence": "Restricted cause evidence 719", "audience": "restricted"})
	h := problemPart(o, "hypothesis")
	confirm := Object{"hypothesis_hash": Str(h, "hash"), "evidence": "Independent reproduction", "audience": "restricted"}
	path := operationalBase + "/problems/" + Str(o, "id")
	if r := f.do("POST", path+"/confirm-cause", confirm, Num(o, "version"), true); r.Code != 403 {
		t.Fatal("self-confirmed cause", r.Body.String())
	}
	restore := f.asUser(t, reviewer)
	o = f.problemAction(t, o, "confirm-cause", confirm)
	restore()
	o = f.problemAction(t, o, "workaround", Object{"body": "Restricted workaround 720", "evidence": "Controlled validation", "review_due_at": Stamp(now.Add(time.Hour)), "audience": "restricted"})
	approve := Object{"workaround_hash": Str(problemPart(o, "workaround"), "hash"), "evidence": "Independent workaround validation", "audience": "restricted"}
	restore = f.asUser(t, reviewer)
	o = f.problemAction(t, o, "approve-workaround", approve)
	restore()
	if o["known_error"] != true {
		t.Fatal("known error flag missing")
	}
	if r := f.do("GET", path, nil, 0, true); !strings.Contains(r.Body.String(), `"known_error_usable":true`) {
		t.Fatal(r.Body.String())
	}
	o = f.problemAction(t, o, "analysis", Object{"method": "timeline", "hypothesis": "New candidate", "confidence": "suspected", "evidence": "Further investigation", "audience": "operational"})
	if Str(problemPart(o, "confirmed_cause"), "hash") != Str(h, "hash") {
		t.Fatal("replacement discarded confirmed provenance")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Role = "operator"
	f.auth.mu.Unlock()
	restore = f.asUser(t, reviewer)
	for _, suffix := range []string{"", "/investigation"} {
		r := f.do("GET", path+suffix, nil, 0, true)
		if r.Code != 200 || strings.Contains(r.Body.String(), "Restricted suspected") || strings.Contains(r.Body.String(), "Restricted workaround") || strings.Contains(r.Body.String(), "Restricted cause evidence") {
			t.Fatal("restricted evidence escaped", r.Body.String())
		}
	}
	restore()
	now = now.Add(2 * time.Hour)
	if r := f.do("GET", path, nil, 0, true); !strings.Contains(r.Body.String(), `"known_error_usable":false`) || !strings.Contains(r.Body.String(), `"known_error":true`) {
		t.Fatal("expiry destroyed provenance or usable flag", r.Body.String())
	}
	o = f.problemAction(t, o, "assign", Object{"owner_id": BootstrapUser, "reason": "Retain ownership"})
	if Str(o, "due_at") != due {
		t.Fatal("assignment silently changed deadline")
	}
}
func TestProblemClosureRequiresIndependentTimedReviewAndCurrentLinkedCohort(t *testing.T) {
	f := newFixture(t)
	reviewer := f.coverage(t)
	now := f.store.Clock()
	f.store.Clock = func() time.Time { return now }
	o := f.problemRecord(t, "Tripoli DC")
	incident := f.plainIncident(t, "Tripoli DC")
	incident = f.majorAction(t, incident, "link", linkBody("problem", Str(o, "id"), "investigation"))
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "Service probes passed"})
	o = f.problemAction(t, o, "analysis", Object{"method": "fault-tree", "hypothesis": "Reproduced failure", "confidence": "probable", "evidence": "Lab failure", "audience": "operational"})
	restore := f.asUser(t, reviewer)
	o = f.problemAction(t, o, "confirm-cause", Object{"hypothesis_hash": Str(problemPart(o, "hypothesis"), "hash"), "evidence": "Independent reproduction", "audience": "operational"})
	restore()
	o = f.problemAction(t, o, "create-task", Object{"name": "Repair configuration", "kind": "corrective", "owner_id": BootstrapUser, "objective": "Correct fault", "validation_criteria": "Reproduction fails and service tests pass", "due_at": Stamp(now.Add(time.Hour)), "audience": "operational"})
	view := f.relatedView(t, o, "problems", "investigation")
	task := Object(view["tasks"].([]any)[0].(map[string]any))
	o = f.problemAction(t, o, "task-transition", Object{"task_id": Str(task, "id"), "state": "done", "evidence": "Corrective validation passed"})
	view = f.relatedView(t, o, "problems", "investigation")
	o = f.problemAction(t, o, "verify", Object{"window_hours": "24", "cohort_hash": Str(view, "cohort_hash"), "evidence": "Baseline complete", "audience": "operational"})
	o = f.problemAction(t, o, "request-close", Object{"mode": "corrected", "evidence": "Corrective review complete", "audience": "operational"})
	path := operationalBase + "/problems/" + Str(o, "id")
	body := Object{"request_hash": Str(problemPart(o, "closure_request"), "hash"), "cohort_hash": Str(view, "cohort_hash"), "evidence": "Independent close review", "audience": "operational"}
	restore = f.asUser(t, reviewer)
	if r := f.do("POST", path+"/close", body, Num(o, "version"), true); r.Code != 412 {
		t.Fatal("window bypassed", r.Body.String())
	}
	restore()
	now = now.Add(25 * time.Hour)
	incident = f.majorAction(t, incident, "note", Object{"body": "New observation", "audience": "operational"})
	restore = f.asUser(t, reviewer)
	if r := f.do("POST", path+"/close", body, Num(o, "version"), true); r.Code != 412 {
		t.Fatal("stale cohort closed", r.Body.String())
	}
	restore()
	view = f.relatedView(t, o, "problems", "investigation")
	o = f.problemAction(t, o, "verify", Object{"window_hours": "24", "cohort_hash": Str(view, "cohort_hash"), "evidence": "New baseline", "audience": "operational"})
	o = f.problemAction(t, o, "request-close", Object{"mode": "corrected", "evidence": "Window reviewed", "audience": "operational"})
	now = now.Add(24 * time.Hour)
	body["request_hash"], body["cohort_hash"] = Str(problemPart(o, "closure_request"), "hash"), Str(view, "cohort_hash")
	if r := f.do("POST", path+"/close", body, Num(o, "version"), true); r.Code != 403 {
		t.Fatal("owner closed own problem", r.Body.String())
	}
	restore = f.asUser(t, reviewer)
	o = f.problemAction(t, o, "close", body)
	restore()
	if Str(o, "state") != "closed" {
		t.Fatal(o)
	}
	count := len(f.relatedView(t, o, "problems", "investigation")["items"].([]any))
	o = f.problemAction(t, o, "reopen", Object{"reason": "New recurrence", "due_at": Stamp(now.Add(48 * time.Hour))})
	if len(problemPart(o, "closure")) == 0 || len(f.relatedView(t, o, "problems", "investigation")["items"].([]any)) != count+1 {
		t.Fatal("reopening discarded history")
	}
}
func TestProblemAcceptedRiskClosureRestrictedTasksAndArchiveReadiness(t *testing.T) {
	f := newFixture(t)
	reviewer := f.coverage(t)
	o := f.problemRecord(t, "Tripoli DC")
	o = f.problemAction(t, o, "create-task", Object{"name": "Restricted commitment 811", "kind": "preventive", "owner_id": BootstrapUser, "objective": "Restricted objective 812", "validation_criteria": "Restricted criteria 813", "due_at": Stamp(f.store.Clock().Add(time.Hour)), "audience": "restricted"})
	view := f.relatedView(t, o, "problems", "investigation")
	task := Object(view["tasks"].([]any)[0].(map[string]any))
	request := Object{"mode": "accepted-risk", "risk_acceptance": "Explicit business acceptance", "evidence": "Acceptance reference", "audience": "operational"}
	o = f.problemAction(t, o, "request-close", request)
	body := Object{"request_hash": Str(problemPart(o, "closure_request"), "hash"), "cohort_hash": Str(view, "cohort_hash"), "evidence": "Independent risk review", "audience": "operational"}
	restore := f.asUser(t, reviewer)
	if r := f.do("POST", operationalBase+"/problems/"+Str(o, "id")+"/close", body, Num(o, "version"), true); r.Code != 412 {
		t.Fatal("active task abandoned", r.Body.String())
	}
	restore()
	o = f.problemAction(t, o, "task-transition", Object{"task_id": Str(task, "id"), "state": "cancelled", "evidence": "Explicit cancellation and residual risk accepted"})
	if len(problemPart(o, "closure_request")) != 0 {
		t.Fatal("task update retained stale closure request")
	}
	o = f.problemAction(t, o, "request-close", request)
	view = f.relatedView(t, o, "problems", "investigation")
	body["request_hash"], body["cohort_hash"] = Str(problemPart(o, "closure_request"), "hash"), Str(view, "cohort_hash")
	restore = f.asUser(t, reviewer)
	o = f.problemAction(t, o, "close", body)
	restore()
	if Str(o, "cause_confidence") != "unknown" || len(problemPart(o, "confirmed_cause")) != 0 {
		t.Fatal("risk acceptance fabricated cause")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[reviewer][0].Role = "operator"
	f.auth.mu.Unlock()
	restore = f.asUser(t, reviewer)
	r := f.do("POST", operationalBase+"/handovers", Object{"name": "Problem handover", "summary": "Carry investigations"}, 0, true)
	if r.Code != 201 || strings.Contains(r.Body.String(), "Restricted commitment") || strings.Contains(r.Body.String(), "Restricted objective") {
		t.Fatal("restricted task leaked through handover", r.Body.String())
	}
	view = f.relatedView(t, o, "problems", "investigation")
	if len(view["tasks"].([]any)) != 0 {
		t.Fatal("restricted task exposed")
	}
	restore()
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		r, e := tx.ArchiveReadiness(context.Background())
		if e == nil && (Num(r, "open_problems") != 0 || Num(r, "open_problem_tasks") != 0) {
			t.Fatal("completed investigations still block archive", r)
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	o = f.problemAction(t, o, "reopen", Object{"reason": "New failure", "due_at": Stamp(f.store.Clock().Add(time.Hour))})
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		r, e := tx.ArchiveReadiness(context.Background())
		if e == nil && (Num(r, "open_problems") != 1 || r["eligible"] == true) {
			t.Fatal("open problem omitted from archive gate", r)
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
func TestProblemGlobalScopeSiteBindingsAndRevokedOwnerRetry(t *testing.T) {
	f := newFixture(t)
	owner := f.coverage(t)
	global := f.problemRecord(t, "")
	local := f.problemRecord(t, "Tripoli DC")
	remote := f.plainIncident(t, "Remote DC")
	if r := f.do("POST", operationalBase+"/incidents/"+Str(remote, "id")+"/link", linkBody("problem", Str(local, "id"), "investigation"), Num(remote, "version"), true); r.Code != 404 {
		t.Fatal("cross-site problem link accepted", r.Body.String())
	}
	remote = f.majorAction(t, remote, "link", linkBody("problem", Str(global, "id"), "investigation"))
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, owner)
	if r := f.do("GET", operationalBase+"/problems/"+Str(global, "id"), nil, 0, true); r.Code != 404 {
		t.Fatal("global investigation visible to site member", r.Body.String())
	}
	restore()
	local = f.problemAction(t, local, "assign", Object{"owner_id": owner, "reason": "Transfer ownership"})
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "engineer"
	f.auth.mu.Unlock()
	restore = f.asUser(t, owner)
	path := operationalBase + "/problems/" + Str(local, "id") + "/analysis"
	body := Object{"method": "timeline", "hypothesis": "Owner hypothesis", "confidence": "suspected", "evidence": "Source evidence", "audience": "operational"}
	version := Num(local, "version")
	r := f.keyed(path, body, version, "owner-analysis")
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	local = decodeObject(t, r)
	restore()
	local = f.problemAction(t, local, "assign", Object{"owner_id": BootstrapUser, "reason": "Owner replaced"})
	restore = f.asUser(t, owner)
	if r := f.keyed(path, body, version, "owner-analysis"); r.Code != 404 {
		t.Fatal("former owner replayed analysis", r.Body.String())
	}
	restore()
}
func TestIncidentLinkConcurrentRetriesRetirementAndBudget(t *testing.T) {
	f := newFixture(t)
	o := f.plainIncident(t, "Tripoli DC")
	target := f.plainIncident(t, "Tripoli DC")
	body := linkBody("incident", Str(target, "id"), "related")
	path := operationalBase + "/incidents/" + Str(o, "id")
	var wg sync.WaitGroup
	responses := make(chan string, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.keyed(path+"/link", body, Num(o, "version"), "concurrent-edge")
			responses <- fmt.Sprintf("%d:%s", r.Code, r.Body.String())
		}()
	}
	wg.Wait()
	close(responses)
	first := ""
	for r := range responses {
		if !strings.HasPrefix(r, "200:") {
			t.Fatal(r)
		}
		if first == "" {
			first = r
		} else if r != first {
			t.Fatal("replay changed parent")
		}
	}
	o = decodeObject(t, f.do("GET", path, nil, 0, true))
	view := f.relatedView(t, o, "incidents", "links")
	if len(view["items"].([]any)) != 1 {
		t.Fatal("duplicate edges", view)
	}
	link := Object(view["items"].([]any)[0].(map[string]any))
	o = f.majorAction(t, o, "retire-link", Object{"link_id": Str(link, "id"), "reason": "Explicit reclassification"})
	o = f.majorAction(t, o, "link", linkBody("incident", Str(target, "id"), "recurrence"))
	if len(f.relatedView(t, o, "incidents", "links")["items"].([]any)) != 2 {
		t.Fatal("retirement destroyed provenance")
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 99; i++ {
			link := NewObject(tx.now, Object{"incident_id": Str(o, "id"), "site": "Tripoli DC", "link_kind": "carrier", "system_ref": "local", "record_ref": fmt.Sprint(i), "relation": "carrier-case", "audience": "operational", "state": "active"})
			if e := tx.putRetained(context.Background(), "incident_links", link, 0); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if r := f.do("POST", path+"/link", Object{"link_kind": "carrier", "system_ref": "local", "record_ref": "overflow", "relation": "carrier-case", "reason": "Budget overflow", "audience": "operational"}, Num(o, "version"), true); r.Code != 400 {
		t.Fatal("link cap exceeded", r.Body.String())
	}
}

func TestIncidentGroupedRestorationRevokedScopeRetryAndHiddenReview(t *testing.T) {
	f := newFixture(t)
	o := f.plainIncident(t, "Tripoli DC")
	a := f.sourceSignal(t, "Remote DC", "firing")
	o = f.majorAction(t, o, "link", linkBody("alert", Str(a, "id"), "grouped-signal"))
	o = f.majorAction(t, o, "transition", Object{"state": "investigating"})
	o = f.majorAction(t, o, "transition", Object{"state": "monitoring"})
	review := f.relatedView(t, o, "incidents", "link-review")
	path := operationalBase + "/incidents/" + Str(o, "id")
	version := Num(o, "version")
	body := Object{"state": "resolved", "evidence": "Service tests passed", "group_validation": "All linked conditions reviewed", "group_review_hash": Str(review, "group_review_hash")}
	first := f.keyed(path+"/transition", body, version, "group-restoration")
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if r := f.keyed(path+"/transition", body, version, "group-restoration"); r.Code != 404 {
		t.Fatal("cached grouped closure bypassed target scope", r.Body.String())
	}
	if r := f.do("GET", path+"/link-review", nil, 0, true); r.Code != 404 || strings.Contains(r.Body.String(), Str(a, "id")) || strings.Contains(r.Body.String(), "group_review_hash") {
		t.Fatal("partial hidden cohort disclosed review", r.Body.String())
	}
	r := f.do("GET", operationalBase+"/snapshot", nil, 0, true)
	if r.Code != 200 || strings.Contains(r.Body.String(), Str(a, "id")) {
		t.Fatal("hidden grouped source leaked through snapshot", r.Body.String())
	}
}
func TestProblemKnownErrorFilteringAndCurrentTaskOwnership(t *testing.T) {
	f := newFixture(t)
	owner := f.coverage(t)
	o := f.problemRecord(t, "Tripoli DC")
	o = f.problemAction(t, o, "create-task", Object{"name": "Accountable corrective task", "kind": "corrective", "owner_id": owner, "objective": "Review source", "validation_criteria": "Service tests pass", "due_at": Stamp(f.store.Clock().Add(time.Hour)), "audience": "operational"})
	view := f.relatedView(t, o, "problems", "investigation")
	task := Object(view["tasks"].([]any)[0].(map[string]any))
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, owner)
	body := Object{"task_id": Str(task, "id"), "state": "done", "evidence": "A former engineer cannot complete current engineering obligations"}
	if r := f.do("POST", operationalBase+"/problems/"+Str(o, "id")+"/task-transition", body, Num(o, "version"), true); r.Code != 404 {
		t.Fatal("ineligible task owner completed engineering work", r.Body.String())
	}
	restore()
	o = f.problemAction(t, o, "task-owner", Object{"task_id": Str(task, "id"), "owner_id": BootstrapUser, "reason": "Replace no longer eligible owner"})
	view = f.relatedView(t, o, "problems", "investigation")
	if Str(Object(view["tasks"].([]any)[0].(map[string]any)), "due_at") != Str(task, "due_at") {
		t.Fatal("task assignment changed deadline")
	}
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		a, e := tx.Get(context.Background(), "problems", Str(o, "id"))
		if e != nil {
			return e
		}
		a["known_error"] = true
		return tx.Put(context.Background(), "problems", a, Num(a, "version"))
	}); e != nil {
		t.Fatal(e)
	}
	f.problemRecord(t, "Tripoli DC")
	r := f.do("GET", operationalBase+"/problems?known_error=true&limit=1", nil, 0, true)
	view = decodeObject(t, r)
	if r.Code != 200 || len(view["items"].([]any)) != 1 || view["next_cursor"] != nil {
		t.Fatal("known-error filter applied after pagination", r.Body.String())
	}
	if r := f.do("GET", operationalBase+"/problems?known_error=yes", nil, 0, true); r.Code != 400 {
		t.Fatal("invalid filter accepted")
	}
	if r := f.do("GET", operationalBase+"/alerts?known_error=true", nil, 0, true); r.Code != 400 {
		t.Fatal("known-error filter applied to unrelated kind")
	}
}

func TestIncidentRestrictedGroupedRestorationEvidenceStaysRestricted(t *testing.T) {
	f := newFixture(t)
	reader := f.coverage(t)
	o := f.plainIncident(t, "Tripoli DC")
	a := f.sourceSignal(t, "Tripoli DC", "firing")
	link := linkBody("alert", Str(a, "id"), "grouped-signal")
	link["audience"] = "restricted"
	o = f.majorAction(t, o, "link", link)
	o = f.majorAction(t, o, "transition", Object{"state": "investigating"})
	o = f.majorAction(t, o, "transition", Object{"state": "monitoring"})
	view := f.relatedView(t, o, "incidents", "link-review")
	o = f.majorAction(t, o, "transition", Object{"state": "resolved", "evidence": "Restricted restoration evidence 1202", "group_validation": "Restricted group validation 1203", "group_review_hash": Str(view, "group_review_hash")})
	view = f.relatedView(t, o, "incidents", "link-review")
	o = f.majorAction(t, o, "transition", Object{"state": "closed", "evidence": "Restricted closure evidence 1204", "group_validation": "Restricted closure group 1205", "group_review_hash": Str(view, "group_review_hash")})
	f.auth.mu.Lock()
	f.auth.Memberships[reader][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, reader)
	for _, path := range []string{operationalBase + "/incidents/" + Str(o, "id"), operationalBase + "/snapshot"} {
		r := f.do("GET", path, nil, 0, true)
		if r.Code != 200 || strings.Contains(r.Body.String(), "Restricted restoration evidence") || strings.Contains(r.Body.String(), "Restricted group validation") || strings.Contains(r.Body.String(), "Restricted closure evidence") || strings.Contains(r.Body.String(), "Restricted closure group") {
			t.Fatal("restricted grouped evidence escaped", r.Body.String())
		}
	}
	r := f.do("POST", operationalBase+"/handovers", Object{"name": "Restricted-group handover", "summary": "Carry service restoration"}, 0, true)
	if r.Code != 201 || strings.Contains(r.Body.String(), "Restricted restoration") || strings.Contains(r.Body.String(), "Restricted closure") {
		t.Fatal("restricted grouped evidence leaked through handover", r.Body.String())
	}
	restore()
}
