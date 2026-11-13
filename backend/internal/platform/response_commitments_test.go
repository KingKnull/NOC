package platform

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func responsePart(t *testing.T, row Object, key string) Object {
	t.Helper()
	switch value := row[key].(type) {
	case Object:
		return value
	case map[string]any:
		return Object(value)
	default:
		t.Fatalf("missing object %s: %v", key, row)
		return nil
	}
}
func (f *fixture) readiness(t *testing.T, incident Object) Object {
	t.Helper()
	result := f.relatedView(t, incident, "incidents", "response")
	if Num(result, "record_version") != Num(incident, "version") {
		t.Fatal("readiness not bound to current incident", result)
	}
	return responsePart(t, result, "incident_response")
}

func TestResponseCommitmentsFullTotalsDeadlinesAndCurrentOwnerEligibility(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	f.store.Clock = func() time.Time { return now }
	incident, comms := f.majorIncident(t)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 27; i++ {
			kind, state, due := "technical", "active", Stamp(now.Add(time.Duration(i+1)*time.Hour))
			if i == 0 {
				due = "invalid"
			}
			if i == 1 {
				due = Stamp(now.Add(-time.Hour))
			}
			if i == 2 {
				kind = "review"
			}
			if i == 3 {
				kind = "corrective"
			}
			if i == 25 {
				state = "done"
			}
			if i == 26 {
				state = "cancelled"
			}
			task := NewObject(tx.now, Object{"incident_id": Str(incident, "id"), "site": "Tripoli DC", "name": fmt.Sprintf("Commitment %02d", i), "kind": kind, "state": state, "lead_id": comms, "lead_name": "Old display name", "due_at": due, "cycle": 1, "validation_evidence": "private-readiness-marker", "objective": "private-readiness-marker"})
			if err := tx.putIncidentTask(context.Background(), task, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The original communications deadline is reached exactly; it must remain
	// overdue rather than gaining a new window when the record is observed.
	now = now.Add(15 * time.Minute)
	view := f.readiness(t, incident)
	commitments := responsePart(t, view, "commitments")
	if Num(commitments, "total") != 26 || Num(commitments, "overdue") != 2 || Num(commitments, "invalid_deadlines") != 1 || len(commitments["items"].([]any)) != 20 || commitments["more_available"] != true {
		t.Fatal("incomplete or shifted commitments", commitments)
	}
	next := responsePart(t, commitments, "next_due")
	if Str(next, "name") != "Commitment 01" || Str(next, "deadline_status") != "overdue" || Str(responsePart(t, next, "owner"), "name") == "Old display name" {
		t.Fatal("next deadline or current owner incorrect", next)
	}
	if Num(responsePart(t, view, "recovery"), "active_technical_workstreams") != 23 || strings.Contains(string(Marshal(view)), "private-readiness-marker") {
		t.Fatal("truncated technical count or narrative leak", view)
	}
	f.auth.mu.Lock()
	user := f.auth.Users[comms]
	user.Active = false
	f.auth.Users[comms] = user
	f.auth.mu.Unlock()
	view = f.readiness(t, incident)
	if Num(responsePart(t, view, "commitments"), "ineligible_owners") != 26 {
		t.Fatal("revoked commitment owners remained eligible", view)
	}
}

func TestResponseRecoveryRequirementsFollowResolutionStandDownClosureAndReopen(t *testing.T) {
	f := newFixture(t)
	incident, comms := f.majorIncident(t)
	incident = f.majorAction(t, incident, "create-workstream", Object{"name": "Validate restored traffic", "lead_id": comms, "kind": "technical", "objective": "Validate service paths", "due_at": Stamp(f.store.Clock().Add(time.Hour))})
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
	view := f.readiness(t, incident)
	transition := responsePart(t, view, "transition")
	if Str(transition, "next_state") != "resolved" || transition["evidence_required"] != true || transition["command_stand_down_required"] != false {
		t.Fatal("resolution requirements differ from workflow", transition)
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "Representative service traffic and transactions verified"})
	resolvedContext := f.relatedView(t, incident, "incidents", "response")
	if Str(responsePart(t, resolvedContext, "owner"), "status") != "retained_record" || resolvedContext["can_assign"] != false {
		t.Fatal("terminal accountability invited a new owner assignment", resolvedContext)
	}
	view = f.readiness(t, incident)
	recovery := responsePart(t, view, "recovery")
	if Str(responsePart(t, recovery, "restoration"), "status") != "recorded" || responsePart(t, view, "transition")["command_stand_down_required"] != true || Num(recovery, "active_technical_workstreams") != 1 {
		t.Fatal("resolution incorrectly completed command or technical validation", view)
	}
	if response := f.do("POST", operationalBase+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "closed", "evidence": "Close early"}, Num(incident, "version"), true); response.Code != 412 {
		t.Fatal("active command no longer fences closure", response.Code)
	}
	coordination := f.relatedView(t, incident, "incidents", "coordination")
	task := Object(coordination["workstreams"].([]any)[0].(map[string]any))
	incident = f.majorAction(t, incident, "workstream-transition", Object{"workstream_id": Str(task, "id"), "state": "done", "evidence": "All representative paths verified"})
	incident = f.majorAction(t, incident, "stand-down", Object{"evidence": "Recovery validated; command may stand down", "review_owner_id": comms, "review_due_at": Stamp(f.store.Clock().Add(24 * time.Hour))})
	view = f.readiness(t, incident)
	if responsePart(t, view, "transition")["command_stand_down_required"] != false || Num(responsePart(t, view, "commitments"), "total") != 1 || Str(responsePart(t, responsePart(t, view, "commitments"), "next_due"), "kind") != "review" {
		t.Fatal("scheduled review was dropped or incorrectly blocked closure", view)
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "closed", "evidence": "Closure agreed with the service owner; review remains assigned"})
	view = f.readiness(t, incident)
	if Str(responsePart(t, responsePart(t, view, "recovery"), "closure"), "status") != "recorded" || responsePart(t, view, "transition")["evidence_required"] != true {
		t.Fatal("closure/reopening evidence requirements incorrect", view)
	}
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating", "evidence": "Customer reports recurrence; reopen the investigation"})
	view = f.readiness(t, incident)
	for _, key := range []string{"restoration", "closure"} {
		evidence := responsePart(t, responsePart(t, view, "recovery"), key)
		if Str(evidence, "status") != "historical" || evidence["current"] != false {
			t.Fatal("previous cycle became current recovery proof", evidence)
		}
	}
	if Num(responsePart(t, view, "commitments"), "total") != 1 {
		t.Fatal("reopening abandoned earlier review")
	}
}

func TestResponseRecoveryPartialScopeWithholdsFullReviewAndNarratives(t *testing.T) {
	f := newFixture(t)
	incident := f.plainIncident(t, "Tripoli DC")
	alert := f.sourceSignal(t, "Tripoli DC", "firing")
	body := linkBody("alert", Str(alert, "id"), "grouped-signal")
	body["audience"] = "restricted"
	incident = f.majorAction(t, incident, "link", body)
	incident = f.majorAction(t, incident, "transition", Object{"state": "investigating"})
	incident = f.majorAction(t, incident, "transition", Object{"state": "monitoring"})
	review := f.relatedView(t, incident, "incidents", "link-review")
	incident = f.majorAction(t, incident, "transition", Object{"state": "resolved", "evidence": "private-readiness-marker", "group_validation": "private-readiness-marker", "group_review_hash": Str(review, "group_review_hash")})
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	view := f.readiness(t, incident)
	recovery := responsePart(t, view, "recovery")
	signalReview := responsePart(t, recovery, "signal_review")
	if Str(signalReview, "status") != "unavailable" || signalReview["grouped"] != nil || Str(responsePart(t, recovery, "restoration"), "status") != "restricted" || strings.Contains(string(Marshal(view)), "private-readiness-marker") || strings.Contains(string(Marshal(view)), Str(alert, "id")) || strings.Contains(string(Marshal(view)), "group_review_hash") {
		t.Fatal("partial/restricted review disclosed proof or hidden records", view)
	}
	canonical := f.do("GET", operationalBase+"/incidents/"+Str(incident, "id"), nil, 0, true)
	if canonical.Code != 200 || strings.Contains(canonical.Body.String(), "private-readiness-marker") {
		t.Fatal("canonical evidence read leaked restricted recovery narrative", canonical.Code)
	}
	// A primary signal also needs authority, even with no additional grouping.
	other := f.plainIncident(t, "Tripoli DC")
	hidden := f.sourceSignal(t, "Benghazi", "firing")
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Get(context.Background(), "incidents", Str(other, "id"))
		if err != nil {
			return err
		}
		row["alert_id"] = Str(hidden, "id")
		if err = tx.Put(context.Background(), "incidents", row, Num(row, "version")); err != nil {
			return err
		}
		other = row
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	view = f.readiness(t, other)
	if Str(responsePart(t, responsePart(t, view, "recovery"), "signal_review"), "status") != "unavailable" {
		t.Fatal("inaccessible primary became a full review", view)
	}
}

func TestResponseCommitmentsScopeAndRetainedOwnershipStayExplicit(t *testing.T) {
	f := newFixture(t)
	incident := f.plainIncident(t, "Tripoli DC")
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, site := range []string{"Tripoli DC", "Benghazi"} {
			task := NewObject(tx.now, Object{"incident_id": Str(incident, "id"), "site": site, "name": site, "kind": "technical", "state": "active", "lead_id": BootstrapUser, "lead_name": "Historical owner", "due_at": "not-a-time"})
			if err := tx.putIncidentTask(ctx, task, 0); err != nil {
				return err
			}
		}
		view, err := tx.incidentResponseReadiness(ctx, incident, Membership{ID: CoreWorkspace, Role: "operator", Sites: []string{"Tripoli DC"}}, false)
		if err != nil {
			return err
		}
		commitments := responsePart(t, view, "commitments")
		if Num(commitments, "total") != 1 || commitments["scope_complete"] != false || Num(commitments, "invalid_deadlines") != 1 || Num(commitments, "ineligible_owners") != 0 || commitments["next_due"] != nil {
			t.Fatal("invalid/partial retained set appeared healthy", view)
		}
		first := commitments["items"].([]Object)[0]
		if Str(responsePart(t, first, "owner"), "status") != "retained_record" || strings.Contains(string(Marshal(view)), "Benghazi") {
			t.Fatal("retained ownership or scope leaked", view)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
