package platform

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func createIncidentTemplate(t *Tx, p Principal, m Membership, body Object) (Object, error) {
	o, err := cleanFields(body, "record_type", "name", "summary", "content", "risk", "site", "priority")
	if err != nil {
		return nil, err
	}
	if err = required(o, "name", "summary", "content", "priority", "site"); err != nil {
		return nil, err
	}
	for key, max := range map[string]int{"name": 120, "summary": 256, "content": 8000, "site": 256, "risk": 256} {
		if len(Str(o, key)) > max || strings.ContainsRune(Str(o, key), 0) {
			return nil, fmt.Errorf("invalid template %s", key)
		}
	}
	if !strings.Contains(" P1 P2 P3 P4 ", " "+Str(o, "priority")+" ") {
		return nil, fmt.Errorf("invalid template priority")
	}
	if !visible(m, o) {
		return nil, ErrNotFound
	}
	o["record_type"], o["state"], o["owner"], o["created_by"] = "incident_template", "draft", p.Name, p.ID
	return o, nil
}
func (t *Tx) incidentTemplateAuthority(ctx context.Context, m Membership, o Object) error {
	if Str(o, "record_type") != "incident_template" || !visible(m, o) {
		return ErrNotFound
	}
	if Str(o, "state") != "approved" {
		return ErrConflict
	}
	until, e := time.Parse(time.RFC3339Nano, Str(o, "review_date"))
	if e != nil || !t.now.Before(until) {
		return ErrConflict
	}
	reviewer, e := t.PagingMember(ctx, Str(o, "approved_by"), Str(o, "site"))
	if e != nil {
		return e
	}
	if !allowed(Membership{Role: Str(reviewer, "role")}, "approve") || Str(o, "approved_by") == Str(o, "created_by") {
		return ErrNotFound
	}
	return nil
}
func (t *Tx) applyIncidentTemplate(ctx context.Context, m Membership, o, body Object) error {
	id := Str(body, "template_id")
	if id == "" {
		if Str(body, "template_version") != "" {
			return fmt.Errorf("invalid template version without identity")
		}
		return nil
	}
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid template identity")
	}
	preset, err := t.Get(ctx, "runbooks", id)
	if err != nil {
		return err
	}
	version, err := strconv.Atoi(Str(body, "template_version"))
	if err != nil || version < 1 {
		return fmt.Errorf("invalid template version")
	}
	if Num(preset, "version") != int64(version) {
		return ErrConflict
	}
	if err = t.incidentTemplateAuthority(ctx, m, preset); err != nil {
		return err
	}
	if Str(o, "site") != "" && Str(o, "site") != Str(preset, "site") {
		return ErrNotFound
	}
	o["site"] = Str(preset, "site")
	for key, source := range map[string]string{"summary": "summary", "priority": "priority", "description": "content"} {
		if strings.TrimSpace(Str(o, key)) == "" {
			o[key] = Str(preset, source)
		}
	}
	o["template_id"], o["template_version"], o["template_provenance"] = id, version, Object{"name": Str(preset, "name"), "summary": Str(preset, "summary"), "priority": Str(preset, "priority"), "content": Str(preset, "content"), "approved_by": Str(preset, "approved_by"), "approved_at": Str(preset, "approved_at"), "review_date": Str(preset, "review_date")}
	return nil
}
func (t *Tx) reviewIncidentTemplate(ctx context.Context, p Principal, m Membership, o, body Object, action string) error {
	if Str(o, "record_type") != "incident_template" || !visible(m, o) {
		return ErrNotFound
	}
	if err := required(body, "reason"); err != nil {
		return err
	}
	if len(Str(body, "reason")) > 2048 || strings.ContainsRune(Str(body, "reason"), 0) {
		return fmt.Errorf("invalid review reason")
	}
	if action == "template-approve" {
		if p.ID == Str(o,"created_by") {return ErrSeparation}
		if !allowed(m, "approve") {
			return ErrNotFound
		}
		if Str(o, "state") != "draft" {
			return ErrConflict
		}
		o["state"], o["approved_by"], o["approved_at"], o["review_date"] = "approved", p.ID, Stamp(t.now), Stamp(t.now.Add(90*24*time.Hour))
	} else {
		if !allowed(m, "configure") {
			return ErrNotFound
		}
		if Str(o, "state") == "retired" {
			return ErrConflict
		}
		o["state"] = "retired"
	}
	o["review_reason"] = Str(body, "reason")
	return t.Audit(ctx, p.Name, "incident-template."+action, Str(o, "id"), Object{"reason": Str(body, "reason"), "reviewed_version": Num(o, "version")})
}
