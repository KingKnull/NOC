package platform

import (
	"context"
	"strings"
	"testing"
	"time"
)

func (f *fixture) majorIncident(t *testing.T) (Object, string) {
	t.Helper()
	comms := f.coverage(t)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/incidents", Object{"summary": "Major network interruption", "priority": "P1", "site": "Tripoli DC"}, 0, true)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	incident := decodeObject(t, response)
	body := Object{"criteria": "Two critical sites unreachable", "impact": "Local management connectivity lost", "restoration_priorities": "Restore core then validate remote sites", "commander_id": BootstrapUser, "communications_lead_id": comms, "war_room": "noc/major/core", "update_interval_seconds": "900"}
	return f.majorAction(t, incident, "declare-major", body), comms
}
func (f *fixture) majorAction(t *testing.T, incident Object, action string, body Object) Object {
	t.Helper()
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/incidents/"+Str(incident, "id")+"/"+action, body, Num(incident, "version"), true)
	if response.Code != 200 {
		t.Fatal(action, response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func TestMajorIncidentDeclarationCommandScopeAndSeparateOwners(t *testing.T) {
	f := newFixture(t)
	incident, comms := f.majorIncident(t)
	major := majorState(incident)
	if major["active"] != true || Str(major, "next_update_at") == "" {
		t.Fatal("command or deadline missing", major)
	}
	command := Object{"commander_id": BootstrapUser, "communications_lead_id": BootstrapUser, "war_room": "noc/major/core", "reason": "Combine roles"}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id") + "/command"
	if response := f.do("POST", path, command, Num(incident, "version"), true); response.Code != 400 {
		t.Fatal("commander took communications role", response.Body.String())
	}
	command["communications_lead_id"], command["war_room"] = comms, "https://external.example/room"
	if response := f.do("POST", path, command, Num(incident, "version"), true); response.Code != 400 {
		t.Fatal("unapproved external room accepted", response.Body.String())
	}
	foreign := ID()
	f.auth.mu.Lock()
	f.auth.Users[foreign] = User{ID: foreign, Name: "Foreign commander", Active: true}
	f.auth.Memberships[foreign] = []Membership{{ID: LabWorkspace, Role: "admin", State: "active"}}
	f.auth.mu.Unlock()
	command["commander_id"], command["war_room"] = foreign, "noc/major/core"
	if response := f.do("POST", path, command, Num(incident, "version"), true); response.Code != 404 {
		t.Fatal("foreign commander enrolled", response.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[comms][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, comms)
	if response := f.do("POST", path, Object{"commander_id": BootstrapUser, "communications_lead_id": comms, "war_room": "noc/major/new", "reason": "Operator takeover"}, Num(incident, "version"), true); response.Code != 404 {
		t.Fatal("operator took command", response.Body.String())
	}
	restore()
}
func TestMajorIncidentUpdateDeadlineAudienceAndRevokedRetry(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	incident, comms := f.majorIncident(t)
	original := Str(majorState(incident), "next_update_at")
	incident = f.majorAction(t, incident, "command", Object{"commander_id": BootstrapUser, "communications_lead_id": comms, "war_room": "noc/major/backup", "reason": "Room moved"})
	if Str(majorState(incident), "next_update_at") != original {
		t.Fatal("command handoff reset promised update")
	}
	now = now.Add(16 * time.Minute)
	incident = f.majorAction(t, incident, "decision", Object{"body": "restricted-coordination-8563", "audience": "restricted", "reason": "Security evidence discussion"})
	f.auth.mu.Lock()
	f.auth.Memberships[comms][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, comms)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id")
	if response := f.do("GET", path+"/coordination", nil, 0, true); response.Code != 200 || strings.Contains(response.Body.String(), "restricted-coordination-8563") || !strings.Contains(response.Body.String(), `"update_overdue":true`) {
		t.Fatal("restricted log leaked or overdue obligation hidden", response.Body.String())
	}
	body := Object{"body": "Core restored; remote validation pending", "audience": "operational", "channel": "noc/stakeholder-mail", "recipient_group": "service-owners", "evidence": "Local message reference COM-101"}
	updateVersion := Num(incident, "version")
	first := f.keyed(path+"/stakeholder-update", body, Num(incident, "version"), "major-update-once")
	second := f.keyed(path+"/stakeholder-update", body, Num(incident, "version"), "major-update-once")
	if first.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal("update retry shifted its obligation", first.Body.String(), second.Body.String())
	}
	incident = decodeObject(t, first)
	if majorState(incident)["last_update_late"] != true {
		t.Fatal("late update lost evidence")
	}
	restore()
	newComms := ID()
	f.auth.mu.Lock()
	f.auth.Users[newComms] = User{ID: newComms, Name: "New comms owner", Active: true}
	f.auth.Memberships[newComms] = []Membership{{ID: CoreWorkspace, Role: "operator", State: "active"}}
	f.auth.mu.Unlock()
	f.majorAction(t, incident, "command", Object{"commander_id": BootstrapUser, "communications_lead_id": newComms, "war_room": "noc/major/core", "reason": "Current comms owner replaced"})
	restore = f.asUser(t, comms)
	if response := f.keyed(path+"/stakeholder-update", body, updateVersion, "major-update-once"); response.Code != 404 {
		t.Fatal("former communications owner replayed an administrative response", response.Body.String())
	}
	restore()
}
func TestMajorIncidentWorkstreamsReviewClosureAndArchiveBlockers(t *testing.T) {
	f := newFixture(t)
	incident, comms := f.majorIncident(t)
	now := f.store.Clock()
	incident = f.majorAction(t, incident, "create-workstream", Object{"name": "Validate remote recovery", "lead_id": comms, "kind": "technical", "objective": "Prove restored paths and remaining risk", "due_at": Stamp(now.Add(time.Hour))})
	handoverResponse := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/handovers", Object{"name": "Major incident handover", "summary": "Outstanding technical validation", "incoming": "Incoming shift"}, 0, true)
	if handoverResponse.Code != 201 {
		t.Fatal(handoverResponse.Code, handoverResponse.Body.String())
	}
	handover := decodeObject(t, handoverResponse)
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "Representative service probes restored"})
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id")
	standDown := Object{"evidence": "Recovery verified", "review_owner_id": comms, "review_due_at": Stamp(now.Add(24 * time.Hour))}
	if response := f.do("POST", path+"/stand-down", standDown, Num(incident, "version"), true); response.Code != 412 {
		t.Fatal("active technical workstream abandoned", response.Body.String())
	}
	if response := f.do("POST", path+"/transition", Object{"state": "closed", "evidence": "Close active command"}, Num(incident, "version"), true); response.Code != 412 {
		t.Fatal("active major incident closed", response.Body.String())
	}
	response := f.do("GET", path+"/coordination", nil, 0, true)
	view := decodeObject(t, response)
	tasks := view["workstreams"].([]any)
	task := Object(tasks[0].(map[string]any))
	f.auth.mu.Lock()
	f.auth.Memberships[comms][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, comms)
	incident = f.majorAction(t, incident, "workstream-transition", Object{"workstream_id": Str(task, "id"), "state": "done", "evidence": "Site owners verified production traffic"})
	restore()
	frozen := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/handovers/"+Str(handover, "id"), nil, 0, true))
	snapshot := frozen["snapshot"].(map[string]any)
	frozenTask := Object(snapshot["incident_workstreams"].([]any)[0].(map[string]any))
	if Str(frozenTask, "state") != "active" {
		t.Fatal("live completion rewrote handover commitment evidence")
	}
	incident = f.majorAction(t, incident, "stand-down", standDown)
	incident = f.majorAction(t, incident, "transition", Object{"state": "closed", "evidence": "Command stood down; review owner committed"})
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		readiness, err := tx.ArchiveReadiness(context.Background())
		if err != nil {
			return err
		}
		if Num(readiness, "pending_reviews") != 1 || readiness["eligible"] == true {
			t.Fatal("scheduled review disappeared from archive gates", readiness)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	restore = f.asUser(t, comms)
	incident = f.majorAction(t, incident, "record-review", Object{"body": "Validated service recovery and assigned follow-ups", "audience": "operational", "cause_confidence": "probable", "validation_evidence": "REVIEW-1"})
	restore()
	incident = f.majorAction(t, incident, "create-workstream", Object{"name": "Corrective routing review", "lead_id": comms, "kind": "corrective", "objective": "Verify recurrence prevention", "due_at": Stamp(now.Add(7 * 24 * time.Hour))})
	response = f.do("GET", path+"/coordination", nil, 0, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"review_state":"recorded"`) {
		t.Fatal("post-incident review not recorded", response.Body.String())
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating", "evidence": "Recurrence confirmed"})
	incident = f.majorAction(t, incident, "resume-major", Object{"reason": "Recurring cross-site impact"})
	if Num(majorState(incident), "cycle") != 2 || majorState(incident)["active"] != true {
		t.Fatal("major command could not resume after reopening")
	}
}
func TestMajorCoordinationHistoryPagingFiltersRestrictedEntries(t *testing.T) {
	f := newFixture(t)
	incident, comms := f.majorIncident(t)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 405; i++ {
			incident["version"] = int64(i + 10)
			audience := "operational"
			if i%2 == 0 {
				audience = "restricted"
			}
			if err := tx.appendCoordination(ctx, incident, f.user, "decision", Object{"body": "Paged decision", "audience": audience}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[comms][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, comms)
	defer restore()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id") + "/coordination"
	response := f.do("GET", path, nil, 0, true)
	view := decodeObject(t, response)
	items := view["items"].([]any)
	if len(items) != 200 || Str(view, "next_cursor") == "" {
		t.Fatal("history lost bounded continuation", response.Body.String())
	}
	for _, raw := range items {
		if Str(Object(raw.(map[string]any)), "audience") == "restricted" {
			t.Fatal("restricted page disclosed")
		}
	}
	response = f.do("GET", path+"?before_version="+Str(view, "next_cursor"), nil, 0, true)
	if response.Code != 200 || len(decodeObject(t, response)["items"].([]any)) != 3 {
		t.Fatal("history continuation duplicated/lost permitted entries", response.Body.String())
	}
}

func TestMajorReassignmentAndRecurringCyclesPreserveOutstandingReviews(t *testing.T) {
	f := newFixture(t)
	incident, comms := f.majorIncident(t)
	now := f.store.Clock()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id") + "/coordination"
	incident = f.majorAction(t, incident, "create-workstream", Object{"name": "Validate restoration", "lead_id": comms, "kind": "technical", "objective": "Verify production traffic", "due_at": Stamp(now.Add(time.Hour))})
	view := decodeObject(t, f.do("GET", path, nil, 0, true))
	task := Object(view["workstreams"].([]any)[0].(map[string]any))
	f.auth.mu.Lock()
	user := f.auth.Users[comms]
	user.Active = false
	f.auth.Users[comms] = user
	f.auth.mu.Unlock()
	view = decodeObject(t, f.do("GET", path, nil, 0, true))
	if Str(Object(view["major"].(map[string]any)), "membership_status") != "requires_reassignment" {
		t.Fatal("revoked command owner not visible")
	}
	incident = f.majorAction(t, incident, "workstream-owner", Object{"workstream_id": Str(task, "id"), "lead_id": BootstrapUser, "reason": "Previous technical lead revoked"})
	view = decodeObject(t, f.do("GET", path, nil, 0, true))
	reassigned := Object(view["workstreams"].([]any)[0].(map[string]any))
	if Str(reassigned, "due_at") != Str(task, "due_at") {
		t.Fatal("reassignment shifted technical commitment")
	}
	incident = f.majorAction(t, incident, "workstream-transition", Object{"workstream_id": Str(task, "id"), "state": "done", "evidence": "Production traffic restored"})
	resolve := func() {
		incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
		incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "Recovery validated"})
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	resolve()
	incident = f.majorAction(t, incident, "stand-down", Object{"evidence": "Initial recovery validated", "review_owner_id": BootstrapUser, "review_due_at": Stamp(now.Add(24 * time.Hour))})
	firstReview := Str(majorState(incident), "review_task_id")
	firstDue := Str(majorState(incident), "review_due_at")
	newComms := ID()
	f.auth.mu.Lock()
	f.auth.Users[newComms] = User{ID: newComms, Name: "Replacement owner", Active: true}
	f.auth.Memberships[newComms] = []Membership{{ID: CoreWorkspace, Role: "operator", State: "active"}}
	f.auth.mu.Unlock()
	incident = f.majorAction(t, incident, "review-owner", Object{"review_owner_id": newComms, "reason": "Review ownership handed over"})
	if Str(majorState(incident), "review_due_at") != firstDue {
		t.Fatal("review handoff reset its deadline")
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating", "evidence": "Recurring service interruption"})
	incident = f.majorAction(t, incident, "command", Object{"commander_id": BootstrapUser, "communications_lead_id": newComms, "war_room": "noc/major/core", "reason": "Recommission current command roles"})
	incident = f.majorAction(t, incident, "resume-major", Object{"reason": "Renewed business impact"})
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		r, err := tx.ArchiveReadiness(context.Background())
		if err != nil {
			return err
		}
		if Num(r, "pending_reviews") != 1 {
			t.Fatal("resume hid the prior review", r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	resolve()
	incident = f.majorAction(t, incident, "stand-down", Object{"evidence": "Second recovery validated", "review_owner_id": BootstrapUser, "review_due_at": Stamp(now.Add(48 * time.Hour))})
	latestReview := Str(majorState(incident), "review_task_id")
	if latestReview == firstReview {
		t.Fatal("second cycle reused the first review obligation")
	}
	restore := f.asUser(t, newComms)
	incident = f.majorAction(t, incident, "record-review", Object{"body": "Cycle one formal review", "audience": "operational", "cause_confidence": "probable", "validation_evidence": "REVIEW-FIRST", "review_task_id": firstReview})
	restore()
	if Str(majorState(incident), "review_state") != "scheduled" {
		t.Fatal("old review completion fulfilled the new cycle")
	}
	incident = f.majorAction(t, incident, "record-review", Object{"body": "Restricted cycle two formal review", "audience": "restricted", "cause_confidence": "confirmed", "validation_evidence": "RESTRICTED-REVIEW-EVIDENCE-4983", "review_task_id": latestReview})
	restore = f.asUser(t, newComms)
	response := f.do("GET", path, nil, 0, true)
	restore()
	if response.Code != 200 || strings.Contains(response.Body.String(), "RESTRICTED-REVIEW-EVIDENCE-4983") || strings.Contains(response.Body.String(), "Restricted cycle two formal review") {
		t.Fatal("restricted review escaped through its completed task", response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		r, err := tx.ArchiveReadiness(context.Background())
		if err != nil {
			return err
		}
		if Num(r, "pending_reviews") != 0 {
			t.Fatal("completed reviews remained pending", r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMajorTaskBudgetReservesCapacityToStandDown(t *testing.T) {
	f := newFixture(t)
	incident, _ := f.majorIncident(t)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 199; i++ {
			task := NewObject(tx.now, Object{"incident_id": Str(incident, "id"), "site": "Tripoli DC", "name": "Historical corrective work", "kind": "corrective", "state": "done", "lead_id": BootstrapUser, "due_at": Stamp(tx.now.Add(time.Hour))})
			if err := tx.putIncidentTask(ctx, task, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id")
	response := f.do("POST", path+"/create-workstream", Object{"name": "One task too many", "lead_id": BootstrapUser, "kind": "technical", "objective": "Preserve review capacity", "due_at": Stamp(f.store.Clock().Add(time.Hour))}, Num(incident, "version"), true)
	if response.Code != 400 {
		t.Fatal("task admission consumed the reserved review slot", response.Body.String())
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "Recovery verified"})
	incident = f.majorAction(t, incident, "stand-down", Object{"evidence": "Command stood down safely at budget boundary", "review_owner_id": BootstrapUser, "review_due_at": Stamp(f.store.Clock().Add(24 * time.Hour))})
	incident = f.majorAction(t, incident, "record-review", Object{"body": "Formal review at capacity boundary", "audience": "operational", "cause_confidence": "unknown", "validation_evidence": "Review preserved"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating", "evidence": "New recurrence requires a separate coordination record"})
	response = f.do("POST", path+"/resume-major", Object{"reason": "Do not enter an unclosable command cycle"}, Num(incident, "version"), true)
	if response.Code != 400 {
		t.Fatal("resumed command without capacity for its mandatory review", response.Body.String())
	}
}
