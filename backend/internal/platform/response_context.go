package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const responseLimit = 20

func (s *Server) alertResponseContext(w http.ResponseWriter, r *http.Request) {
	r.SetPathValue("kind", "alerts")
	s.responseContext(w, r)
}
func (s *Server) incidentResponseContext(w http.ResponseWriter, r *http.Request) {
	r.SetPathValue("kind", "incidents")
	s.responseContext(w, r)
}

func responseMetadata(row Object, kind string, now time.Time) Object {
	out := commandMetadata(row, kind, now)
	for _, field := range []string{"owner_id", "number", "channel", "routing_status", "fallback_due_at", "gateway_accepted_at", "delivery_callback_received_at", "acknowledged_at", "next_attempt_at", "root_id", "alert_id", "occurrence_id", "condition_key", "asset_id", "asset_name"} {
		out[field] = Str(row, field)
	}
	for _, field := range []string{"stage", "attempts"} {
		out[field] = Num(row, field)
	}
	return out
}

func responseQuery(kind, predicate string) string {
	fields := []string{"summary", "name", "site", "state", "severity", "priority", "owner", "service", "created_at", "updated_at", "observed_at", "last_seen", "acknowledged", "ack_deadline_at", "delivery_state", "ack_state", "recipient_name", "routing", "owner_id", "number", "channel", "routing_status", "fallback_due_at", "gateway_accepted_at", "delivery_callback_received_at", "acknowledged_at", "next_attempt_at", "root_id", "alert_id", "occurrence_id", "condition_key", "asset_id", "asset_name", "stage", "attempts"}
	parts := []string{"'id',r.id::text", "'version',r.version", "'next_update_at',r.data#>>'{major,next_update_at}'", "'commander_name',r.data#>>'{major,commander_name}'"}
	for _, field := range fields {
		parts = append(parts, "'"+field+"',r.data->'"+field+"'")
	}
	order := ""
	if kind == "incidents" {
		order = "CASE WHEN r.data->>'state' IN ('closed','resolved') THEN 1 ELSE 0 END,"
	}
	if kind == "alerts" {
		order = "CASE WHEN r.data->>'state'='firing' THEN 0 ELSE 1 END,"
	}
	return "SELECT jsonb_build_object(" + strings.Join(parts, ",") + "),count(*) OVER() FROM " + kind + " r WHERE r.workspace_id=$1 AND (cardinality($2::text[])=0 OR r.data->>'site'=ANY($2::text[])) AND $5::boolean IS NOT NULL AND (" + predicate + ") ORDER BY " + order + commandSQLClock("created_at") + " ASC NULLS FIRST,r.id LIMIT $3"
}

func responseLinkPredicate(source, target string) string {
	return "EXISTS(SELECT 1 FROM incident_links l WHERE l.workspace_id=$1 AND l.incident_id::text=" + source + " AND l.alert_id::text=" + target + " AND l.data->>'link_kind'='alert' AND l.data->>'state'='active' AND (coalesce(l.data->>'audience','operational')<>'restricted' OR $5::boolean) AND (cardinality($2::text[])=0 OR l.data->>'site'=ANY($2::text[])))"
}

func incidentPagingPredicate() string {
	return "EXISTS(SELECT 1 FROM alerts a WHERE a.workspace_id=$1 AND a.id::text=r.data->>'alert_id' AND a.data->>'site'=r.data->>'site' AND (cardinality($2::text[])=0 OR a.data->>'site'=ANY($2::text[])) AND (a.id::text=(SELECT i.data->>'alert_id' FROM incidents i WHERE i.workspace_id=$1 AND i.id::text=$4) OR " + responseLinkPredicate("$4", "a.id::text") + "))"
}

func (t *Tx) responseRows(ctx context.Context, kind, predicate, recordID string, m Membership, match func(Object) bool) (Object, error) {
	items := []Object{}
	total := 0
	if t.sql != nil {
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, responseQuery(kind, predicate), t.WS, sites, responseLimit, recordID, allowed(m, "configure"))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw, &total); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			items = append(items, responseMetadata(row, kind, t.now))
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		all, err := t.All(ctx, kind)
		if err != nil {
			return nil, err
		}
		for _, row := range all {
			if visible(m, row) && match(row) {
				total++
				items = append(items, responseMetadata(row, kind, t.now))
			}
		}
		sort.Slice(items, func(i, j int) bool {
			if kind == "incidents" && commandOpen(items[i]) != commandOpen(items[j]) {
				return commandOpen(items[i])
			}
			if kind == "alerts" && (Str(items[i], "state") == "firing") != (Str(items[j], "state") == "firing") {
				return Str(items[i], "state") == "firing"
			}
			a, b := commandClock(items[i], "created_at"), commandClock(items[j], "created_at")
			if !a.Equal(b) {
				return a.Before(b)
			}
			return Str(items[i], "id") < Str(items[j], "id")
		})
		if len(items) > responseLimit {
			items = items[:responseLimit]
		}
	}
	return Object{"items": items, "total": total, "limit": responseLimit, "more_available": total > len(items)}, nil
}

func (t *Tx) responseLinked(ctx context.Context, incident, alert string, m Membership) bool {
	for _, link := range t.mem.IncidentLinks[t.WS] {
		if Str(link, "incident_id") == incident && Str(link, "target_id") == alert && Str(link, "link_kind") == "alert" && Str(link, "state") == "active" {
			if _, _, err := t.linkReadAuthority(ctx, m, link); err == nil {
				return true
			}
		}
	}
	return false
}

func (t *Tx) responseMembers(ctx context.Context, site string) (Object, error) {
	ids := []string{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT u.id::text FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 AND u.active AND m.active AND m.role IN ('operator','engineer','lead','admin') AND (m.sites='[]'::jsonb OR m.sites ? $2) ORDER BY u.id LIMIT 201", t.WS, site)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	} else {
		t.identity.mu.Lock()
		for id := range t.identity.Memberships {
			ids = append(ids, id)
		}
		t.identity.mu.Unlock()
		sort.Strings(ids)
	}
	items := []Object{}
	more := false
	for _, id := range ids {
		member, err := t.PagingMember(ctx, id, site)
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		if len(items) == 200 {
			more = true
			break
		}
		items = append(items, member)
	}
	return Object{"items": items, "limit": 200, "more_available": more}, nil
}

func (s *Server) responseContext(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if (kind != "alerts" && kind != "incidents") || !validID.MatchString(id) {
		problem(w, 404, "not_found", "The response record is unavailable.")
		return
	}
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "Response context uses the current record and scope.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out := Object{}
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		row, err := t.Get(ctx, kind, id)
		if err != nil {
			return err
		}
		if !visible(m, row) {
			return ErrNotFound
		}
		workspace, err := t.Workspace(ctx)
		if err != nil {
			return err
		}
		active := Str(workspace, "state") == "active"
		ownerID := responseOwnerID(row)
		owner := Object{"id": ownerID, "name": Str(row, "owner"), "status": "missing"}
		if ownerID != "" || Str(row, "owner") != "" {
			owner["status"] = "unverified"
		}
		if !active || !responseActive(kind, row) {
			owner["status"] = "retained_record"
		} else if ownerID != "" {
			member, err := t.PagingMember(ctx, ownerID, Str(row, "site"))
			if err == nil {
				owner["name"], owner["status"] = Str(member, "name"), "eligible"
			} else if err == ErrNotFound {
				owner["status"] = "ineligible"
			} else {
				return err
			}
		}
		canAssign := active && responseActive(kind, row) && allowed(m, "write") && (allowed(m, "configure") || ownerID == p.ID)
		canClaim := active && responseActive(kind, row) && allowed(m, "write") && ownerID == "" && Str(row, "owner") == ""
		members := Object{"items": []Object{}, "limit": 200, "more_available": false}
		if canAssign {
			members, err = t.responseMembers(ctx, Str(row, "site"))
			if err != nil {
				return err
			}
		}
		groups := Object{}
		if kind == "alerts" {
			groups["paging"], err = t.responseRows(ctx, "notifications", "r.data->>'alert_id'=$4", id, m, func(v Object) bool { return Str(v, "alert_id") == id })
			if err != nil {
				return err
			}
			groups["incidents"], err = t.responseRows(ctx, "incidents", "r.data->>'alert_id'=$4 OR "+responseLinkPredicate("r.id::text", "$4"), id, m, func(v Object) bool { return Str(v, "alert_id") == id || t.responseLinked(ctx, Str(v, "id"), id, m) })
			if err != nil {
				return err
			}
		} else {
			groups["alerts"], err = t.responseRows(ctx, "alerts", "r.id::text=(SELECT i.data->>'alert_id' FROM incidents i WHERE i.workspace_id=$1 AND i.id::text=$4) OR "+responseLinkPredicate("$4", "r.id::text"), id, m, func(v Object) bool {
				return Str(v, "id") == Str(row, "alert_id") || t.responseLinked(ctx, id, Str(v, "id"), m)
			})
			if err != nil {
				return err
			}
			groups["paging"], err = t.responseRows(ctx, "notifications", incidentPagingPredicate(), id, m, func(v Object) bool {
				alert, getErr := t.Get(ctx, "alerts", Str(v, "alert_id"))
				return getErr == nil && visible(m, alert) && Str(alert, "site") == Str(v, "site") && (Str(alert, "id") == Str(row, "alert_id") || t.responseLinked(ctx, id, Str(alert, "id"), m))
			})
			if err != nil {
				return err
			}
		}
		out = Object{"workspace_id": m.ID, "workspace_state": Str(workspace, "state"), "record_id": id, "kind": kind, "record_version": Num(row, "version"), "as_of": Stamp(t.now), "owner": owner, "can_assign": canAssign, "can_claim_self": canClaim, "eligible_members": members, "groups": groups, "measurement_note": "Current permitted related records. Paging intents retain acceptance, delivery and engagement separately; attempt counters are not a complete gateway history. Recorded service context is not discovered blast radius."}
		out["service_diagnostics"], out["diagnostics_more_available"], err = t.responseServiceDiagnostics(ctx, row, kind, groups, m)
		if err != nil {
			return err
		}
		if kind == "incidents" {
			out["incident_response"], err = t.incidentResponseReadiness(ctx, row, m, active)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		failure(w, fmt.Errorf("response context: %w", err))
		return
	}
	respond(w, 200, out)
}
