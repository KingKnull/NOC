package platform

import (
	"context"
	"fmt"
	"unicode/utf8"
)

// Legacy acknowledged alerts identify their owner through acknowledged_by.
// A display name by itself is never proof of current member eligibility.
func responseOwnerID(row Object) string {
	if id := Str(row, "owner_id"); id != "" {
		return id
	}
	if row["acknowledged"] == true {
		return Str(row, "acknowledged_by")
	}
	return ""
}

func responseActive(kind string, row Object) bool {
	if kind == "alerts" {
		return Str(row, "state") == "firing"
	}
	return kind == "incidents" && (Str(row, "state") == "open" || Str(row, "state") == "investigating" || Str(row, "state") == "monitoring")
}

// Assignment does not acknowledge a signal, reset a page deadline or imply
// engagement. Leads/admins assign any eligible member. An operator may claim
// an unowned record for themselves or transfer a record they currently own.
func (t *Tx) assignmentInputs(ctx context.Context, kind string, row Object, m Membership, body Object) (Object, error) {
	if !visible(m, row) {
		return nil, ErrNotFound
	}
	if !responseActive(kind, row) {
		return nil, ErrConflict
	}
	if err := required(body, "owner_id", "reason"); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(Str(body, "reason")) > 4000 {
		return nil, fmt.Errorf("invalid assignment reason length")
	}
	target, err := t.PagingMember(ctx, Str(body, "owner_id"), Str(row, "site"))
	if err != nil {
		return nil, err
	}
	return target, nil
}

func (t *Tx) assignmentAuthority(ctx context.Context, kind string, row Object, p Principal, m Membership, body Object) (Object, error) {
	target, err := t.assignmentInputs(ctx, kind, row, m, body)
	if err != nil {
		return nil, err
	}
	currentID := responseOwnerID(row)
	if !allowed(m, "configure") && currentID != p.ID {
		// Name-only records require deliberate lead reconciliation rather than
		// silently treating an existing named owner as unassigned.
		if Str(body, "owner_id") != p.ID || currentID != "" || Str(row, "owner") != "" {
			return nil, ErrNotFound
		}
	}
	return target, nil
}

func (t *Tx) assignResponseOwner(ctx context.Context, kind string, row Object, p Principal, m Membership, body Object) error {
	target, err := t.assignmentAuthority(ctx, kind, row, p, m, body)
	if err != nil {
		return err
	}
	if responseOwnerID(row) == Str(target, "id") && Str(row, "owner") == Str(target, "name") {
		return ErrConflict
	}
	entry := Object{"action": "Response owner assigned", "author": p.Name, "actor_id": p.ID, "at": Stamp(t.now), "previous_owner_id": responseOwnerID(row), "previous_owner": Str(row, "owner"), "owner_id": Str(target, "id"), "owner": Str(target, "name"), "reason": Str(body, "reason"), "audience": "operational"}
	row["owner_id"], row["owner"] = Str(target, "id"), Str(target, "name")
	row["owner_assigned_at"], row["owner_assigned_by"] = Stamp(t.now), p.ID
	entries, _ := row["timeline"].([]any)
	row["timeline"] = append(entries, entry)
	return t.Audit(ctx, p.Name, kind+".owner_assigned", Str(row, "id"), entry)
}

// Shared by individual and batch acknowledgement. Ownership, source recovery
// and paging transport evidence remain distinct from this operator action.
func (t *Tx) acknowledgeResponseAlert(ctx context.Context, row Object, p Principal) error {
	if !responseActive("alerts", row) || row["acknowledged"] == true {
		return ErrConflict
	}
	previousOwnerID, previousOwner := responseOwnerID(row), Str(row, "owner")
	owner, err := t.PagingMember(ctx, previousOwnerID, Str(row, "site"))
	if err != nil && err != ErrNotFound {
		return err
	}
	row["acknowledged"] = true
	if err == ErrNotFound {
		row["owner"], row["owner_id"] = p.Name, p.ID
		row["owner_assigned_at"], row["owner_assigned_by"] = Stamp(t.now), p.ID
	} else {
		row["owner"], row["owner_id"] = Str(owner, "name"), Str(owner, "id")
	}
	row["acknowledged_by"], row["acknowledged_at"] = p.ID, Stamp(t.now)
	timeline, _ := row["timeline"].([]any)
	if previousOwnerID != Str(row, "owner_id") || previousOwner != Str(row, "owner") {
		timeline = append(timeline, Object{"action": "Response ownership established during acknowledgement", "actor_id": p.ID, "author": p.Name, "at": Stamp(t.now), "previous_owner_id": previousOwnerID, "previous_owner": previousOwner, "owner_id": Str(row, "owner_id"), "owner": Str(row, "owner"), "audience": "operational"})
	}
	row["timeline"] = append(timeline, Object{"action": "Alert acknowledged", "actor_id": p.ID, "author": p.Name, "at": Stamp(t.now), "owner_id": Str(row, "owner_id"), "owner": Str(row, "owner"), "audience": "operational"})
	return t.acknowledgeAlertPages(ctx, Str(row, "id"), p.ID, p.Name, "console", Str(row, "site"))
}
