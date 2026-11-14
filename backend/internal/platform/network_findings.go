package platform

import (
	"context"
	"fmt"
	"net/http"
)

func (t *Tx) publicNetworkFinding(ctx context.Context, f Object, m Membership) (Object, error) {
	out := Clone(f)
	links, history := []Object{}, []Object{}
	restricted := false
	for _, link := range objectRows(f, "incident_links") {
		if Str(link, "audience") == "restricted" && !allowed(m, "configure") {
			restricted = true
			continue
		}
		inc, e := t.Get(ctx, "incidents", Str(link, "incident_id"))
		if e == ErrNotFound {
			continue
		}
		if e != nil {
			return nil, e
		}
		if visible(m, inc) && Str(inc, "site") == Str(f, "site") {
			links = append(links, link)
		}
	}
	for _, entry := range objectRows(f, "timeline") {
		if !allowed(m, "configure") && (Str(entry, "audience") == "restricted" || restricted && Str(entry, "action") == "link-incident" && Str(entry, "audience") == "") {
			continue
		}
		history = append(history, entry)
	}
	out["incident_links"], out["timeline"] = links, history
	return out, nil
}

// Point findings have no source-clear/timer transition. Every state change and
// incident link is an operator assessment, version fenced and audited.
func (s *Server) networkFindingAction(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "write")
	if !ok {
		return
	}
	expected, e := logVersion(r)
	if e != nil {
		problem(w, 400, "invalid_version", e.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	body := Object{}
	if e = decode(r, &body); e != nil {
		problem(w, 400, "invalid_action", e.Error())
		return
	}
	if _, e = cleanFields(body, "reason", "owner_id", "disposition", "incident_id", "audience"); e != nil || len(Str(body, "reason")) < 1 || len(Str(body, "reason")) > 1024 {
		problem(w, 400, "invalid_action", "A bounded review reason and supported fields are required.")
		return
	}
	var result Object
	e = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, e := t.sharedViewMembership(r.Context(), p, false)
		if e != nil || !allowed(current, "write") {
			return ErrNotFound
		}
		m = current
		result, e = t.logGet(r.Context(), "detection", r.PathValue("id"))
		if e != nil {
			return e
		}
		if !visible(m, result) || Str(result, "origin") != "network_point" {
			return ErrNotFound
		}
		if Num(result, "version") != expected {
			return ErrConflict
		}
		source, e := t.logGet(r.Context(), "source", Str(result, "source_id"))
		if e != nil {
			return e
		}
		profile, e := t.networkSourceAuthority(r.Context(), source, &m)
		if e != nil {
			return e
		}
		if Str(result, "network_profile_hash") != Str(source, "network_profile_hash") {
			return ErrConflict
		}
		receipt, e := t.logGet(r.Context(), "receipt", Str(result, "receipt_id"))
		if e != nil {
			return e
		}
		record, e := networkReceiptRecord(receipt, source, profile, t.now)
		if e != nil || record.Kind != "alert" || Str(receipt, "network_sha256") != Str(result, "network_sha256") {
			return ErrConflict
		}
		state, action := Str(result, "state"), r.PathValue("action")
		if state == "closed" {
			return ErrConflict
		}
		timeline := objectRows(result, "timeline")
		if len(timeline) >= 100 {
			return fmt.Errorf("invalid finding history budget reached")
		}
		owner := Str(result, "owner_id")
		canOwn := owner == p.ID || allowed(m, "configure")
		switch action {
		case "acknowledge":
			if state != "new" {
				return ErrConflict
			}
			if _, e = t.PagingMember(r.Context(), p.ID, Str(result, "site")); e != nil {
				return e
			}
			result["state"], result["owner_id"], result["acknowledged_at"] = "acknowledged", p.ID, Stamp(t.now)
		case "assign":
			if !canOwn || Str(body, "owner_id") == "" {
				return ErrNotFound
			}
			member, e := t.PagingMember(r.Context(), Str(body, "owner_id"), Str(result, "site"))
			if e != nil {
				return e
			}
			result["owner_id"], result["owner_name"] = Str(member, "id"), Str(member, "name")
		case "investigate":
			if !canOwn || owner == "" || state != "acknowledged" {
				return ErrConflict
			}
			if _, e = t.PagingMember(r.Context(), owner, Str(result, "site")); e != nil {
				return e
			}
			result["state"] = "investigating"
		case "disposition":
			if !canOwn || owner == "" || state != "investigating" {
				return ErrConflict
			}
			if _, e = t.PagingMember(r.Context(), owner, Str(result, "site")); e != nil {
				return e
			}
			d := Str(body, "disposition")
			if d != "benign" && d != "false_positive" && d != "confirmed" && d != "inconclusive" {
				return fmt.Errorf("invalid finding disposition")
			}
			result["disposition"], result["state"] = d, "disposed"
		case "close":
			if !canOwn || owner == "" || state != "disposed" {
				return ErrConflict
			}
			if _, e = t.PagingMember(r.Context(), owner, Str(result, "site")); e != nil {
				return e
			}
			result["state"], result["closed_at"] = "closed", Stamp(t.now)
		case "link-incident":
			if !canOwn || owner == "" {
				return ErrNotFound
			}
			incident, e := t.Get(r.Context(), "incidents", Str(body, "incident_id"))
			if e != nil || !visible(m, incident) || Str(incident, "site") != Str(result, "site") {
				return ErrNotFound
			}
			audience := Str(body, "audience")
			if audience == "" {
				audience = "operational"
			}
			if audience != "operational" && audience != "restricted" {
				return fmt.Errorf("invalid link audience")
			}
			if audience == "restricted" && !allowed(m, "configure") {
				return ErrNotFound
			}
			links := objectRows(result, "incident_links")
			if len(links) >= 20 {
				return fmt.Errorf("invalid incident link budget reached")
			}
			for _, link := range links {
				if Str(link, "incident_id") == Str(incident, "id") {
					return ErrConflict
				}
			}
			result["incident_links"] = append(links, Object{"incident_id": Str(incident, "id"), "audience": audience, "linked_by": p.ID, "linked_at": Stamp(t.now), "reason": Str(body, "reason")})
		default:
			return fmt.Errorf("invalid finding action")
		}
		audience := "operational"
		if action == "link-incident" && Str(body, "audience") == "restricted" {
			audience = "restricted"
		}
		result["timeline"] = append(timeline, Object{"at": Stamp(t.now), "actor_id": p.ID, "action": action, "audience": audience, "previous_state": state, "state": Str(result, "state"), "owner_id": Str(result, "owner_id"), "disposition": Str(result, "disposition"), "reason": Str(body, "reason")})
		if e = t.logPut(r.Context(), "detection", result, expected); e != nil {
			return e
		}
		if e = t.Change(r.Context(), "logs", Str(result, "id"), Str(result, "site")); e != nil {
			return e
		}
		if e = t.Audit(r.Context(), p.ID, "network.finding."+action, Str(result, "id"), Object{"reason": Str(body, "reason"), "previous_state": state, "state": Str(result, "state"), "disposition": Str(result, "disposition"), "owner_id": Str(result, "owner_id"), "incident_id": Str(body, "incident_id")}); e != nil {
			return e
		}
		result, e = t.publicNetworkFinding(r.Context(), result, m)
		return e
	})
	if e != nil {
		if hasInvalidNetworkAction(e) {
			problem(w, 400, "invalid_action", e.Error())
		} else {
			failure(w, e)
		}
		return
	}
	respond(w, 200, result)
}
func hasInvalidNetworkAction(e error) bool { return len(e.Error()) >= 7 && e.Error()[:7] == "invalid" }
