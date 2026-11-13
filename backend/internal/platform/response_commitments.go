package platform

import (
	"context"
	"sort"
	"strings"
	"time"
)

// This read model describes existing commitments and transition requirements.
// It neither validates an operator's evidence nor authorizes a transition.
func (t *Tx) incidentResponseReadiness(ctx context.Context, incident Object, m Membership, active bool) (Object, error) {
	tasks, err := t.incidentTasks(ctx, Str(incident, "id"))
	if err != nil {
		return nil, err
	}
	items := []Object{}
	owners := map[string]Object{}
	owner := func(id, name, site string) (Object, error) {
		if !active {
			return Object{"id": id, "name": name, "status": "retained_record"}, nil
		}
		if id == "" {
			status := "missing"
			if name != "" {
				status = "unverified"
			}
			return Object{"id": id, "name": name, "status": status}, nil
		}
		key := id + ":" + site
		if cached, ok := owners[key]; ok {
			return cached, nil
		}
		member, err := t.PagingMember(ctx, id, site)
		if err != nil && err != ErrNotFound {
			return nil, err
		}
		status := "ineligible"
		if err == nil {
			status, name = "eligible", Str(member, "name")
		}
		result := Object{"id": id, "name": name, "status": status}
		owners[key] = result
		return result, nil
	}
	add := func(id, kind, name, dueAt, ownerID, ownerName, site string) error {
		member, err := owner(ownerID, ownerName, site)
		if err != nil {
			return err
		}
		due, err := time.Parse(time.RFC3339Nano, dueAt)
		status := "pending"
		if err != nil || due.IsZero() {
			status = "invalid"
		} else if !due.After(t.now) {
			status = "overdue"
		}
		items = append(items, Object{"id": id, "kind": kind, "name": name, "due_at": dueAt, "deadline_status": status, "owner": member})
		return nil
	}
	major := majorState(incident)
	if major["active"] == true {
		if err := add(Str(incident, "id"), "communication", "Stakeholder update", Str(major, "next_update_at"), Str(major, "communications_lead_id"), Str(major, "communications_lead_name"), Str(incident, "site")); err != nil {
			return nil, err
		}
	}
	technical := 0
	complete := true
	for _, task := range tasks {
		if !visible(m, task) {
			complete = false
			continue
		}
		if Str(task, "state") != "active" {
			continue
		}
		if Str(task, "kind") == "technical" {
			technical++
		}
		if err := add(Str(task, "id"), Str(task, "kind"), Str(task, "name"), Str(task, "due_at"), Str(task, "lead_id"), Str(task, "lead_name"), Str(task, "site")); err != nil {
			return nil, err
		}
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if (Str(a, "deadline_status") == "invalid") != (Str(b, "deadline_status") == "invalid") {
			return Str(a, "deadline_status") == "invalid"
		}
		aDue, _ := time.Parse(time.RFC3339Nano, Str(a, "due_at"))
		bDue, _ := time.Parse(time.RFC3339Nano, Str(b, "due_at"))
		if !aDue.Equal(bDue) {
			return aDue.Before(bDue)
		}
		if Str(a, "kind") != Str(b, "kind") {
			return Str(a, "kind") < Str(b, "kind")
		}
		return Str(a, "id") < Str(b, "id")
	})
	overdue, invalid, invalidOwners := 0, 0, 0
	var next any
	for _, item := range items {
		switch Str(item, "deadline_status") {
		case "overdue":
			overdue++
		case "invalid":
			invalid++
		}
		if Str(item["owner"].(Object), "status") != "eligible" && active {
			invalidOwners++
		}
		if next == nil && Str(item, "deadline_status") != "invalid" {
			next = Clone(item)
		}
	}
	total := len(items)
	if len(items) > responseLimit {
		items = items[:responseLimit]
	}
	commitments := Object{"items": items, "total": total, "limit": responseLimit, "more_available": total > len(items), "scope_complete": complete, "overdue": overdue, "invalid_deadlines": invalid, "ineligible_owners": invalidOwners, "next_due": next}
	// A restricted or out-of-scope member of the full cohort must not produce a
	// partial review fingerprint, hidden identities, or a false all-clear.
	_, grouped, err := t.groupReview(ctx, incident, m)
	if err == nil && Str(incident, "alert_id") != "" {
		primary, primaryErr := t.Get(ctx, "alerts", Str(incident, "alert_id"))
		if primaryErr != nil {
			err = primaryErr
		} else if !visible(m, primary) {
			err = ErrNotFound
		}
	}
	if err != nil && err != ErrNotFound {
		return nil, err
	}
	review := Object{"status": "available"}
	if err == ErrNotFound {
		review["status"] = "unavailable"
	} else {
		review["grouped"] = grouped
	}
	evidence := func(field, audience, at string) Object {
		status := "missing"
		if strings.TrimSpace(Str(incident, field)) != "" {
			status = "recorded"
			if Str(incident, audience) == "restricted" && !allowed(m, "configure") {
				status = "restricted"
			}
		}
		return Object{"status": status, "at": Str(incident, at)}
	}
	restoration := evidence("restoration_evidence", "restoration_audience", "restored_at")
	restoration["current"] = Str(incident, "state") == "resolved" || Str(incident, "state") == "closed"
	if Str(restoration, "status") == "recorded" && restoration["current"] != true {
		restoration["status"] = "historical"
	}
	closure := evidence("resolution_summary", "resolution_audience", "closed_at")
	closure["current"] = Str(incident, "state") == "closed"
	if Str(closure, "status") == "recorded" && closure["current"] != true {
		closure["status"] = "historical"
	}
	nextState := map[string]string{"open": "investigating", "investigating": "monitoring", "monitoring": "resolved", "resolved": "closed", "closed": "investigating"}[Str(incident, "state")]
	requiresEvidence := nextState == "resolved" || nextState == "closed" || (nextState == "investigating" && (Str(incident, "state") == "resolved" || Str(incident, "state") == "closed"))
	return Object{
		"commitments": commitments,
		"recovery":    Object{"restoration": restoration, "closure": closure, "signal_review": review, "active_technical_workstreams": technical, "technical_scope_complete": complete, "major_active": major["active"] == true},
		"transition":  Object{"next_state": nextState, "evidence_required": requiresEvidence, "group_review_required": nextState == "resolved" || nextState == "closed", "command_stand_down_required": nextState == "closed" && major["active"] == true},
	}, nil
}
