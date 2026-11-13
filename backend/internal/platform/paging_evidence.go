package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

const pagingEvidenceLimit = 50

var pagingEvidenceActions = []string{
	"notification.intent_created", "notification.escalated", "notification.dispatch_claimed",
	"notification.gateway_accepted", "notification.retry", "notification.dead_letter",
	"notification.cancelled", "notification.callback", "notification.human_acknowledged",
	"notification.reconciliation_approved",
}

// This records a local claim or committed result, never a proof of remote receipt.
func pagingAttemptEvidence(notice Object, result string) Object {
	out := Object{"delivery_id": deliveryIdentity(notice), "attempts": Num(notice, "attempts"), "generation": Num(notice, "generation"), "send_result": result}
	for _, key := range []string{"alert_id", "recipient_id", "recipient_name", "channel", "ack_deadline_at", "fallback_due_at"} {
		out[key] = Str(notice, key)
	}
	return out
}

func pagingDeliveryEvidence(notice Object, historical bool, retiredAt string) Object {
	out := Object{"delivery_id": deliveryIdentity(notice), "historical": historical, "retired_at": retiredAt, "attempts": Num(notice, "attempts")}
	for _, key := range []string{"state", "channel", "recipient_id", "recipient_name", "gateway_accepted_at", "delivery_state", "delivery_callback_received_at", "gateway_delivery_occurred_at", "ack_state", "acknowledged_at", "ack_deadline_at", "fallback_due_at"} {
		out[key] = Str(notice, key)
	}
	return out
}

func pagingEventEvidence(entry Object, currentDelivery string) Object {
	data := deliveryPart(entry, "data")
	id := Str(data, "delivery_id")
	binding := "unbound"
	if id != "" {
		binding = "historical"
		if id == currentDelivery {
			binding = "current"
		}
	}
	out := Object{"id": Str(entry, "id"), "recorded_at": Str(entry, "created_at"), "action": Str(entry, "action"), "actor": Str(entry, "actor"), "delivery_id": id, "delivery_binding": binding}
	for _, key := range []string{"callback_id", "state", "disposition", "occurred_at", "recipient_id", "recipient_name", "channel", "ack_deadline_at", "fallback_due_at", "send_result", "source"} {
		out[key] = Str(data, key)
	}
	for _, key := range []string{"attempts", "generation", "state_version"} {
		out[key] = Num(data, key)
	}
	return out
}

func pagingAuditQuery() string {
	// Only named fields cross this boundary. Never fetch arbitrary audit payloads.
	fields := []string{"delivery_id", "callback_id", "state", "disposition", "occurred_at", "recipient_id", "recipient_name", "channel", "ack_deadline_at", "fallback_due_at", "send_result", "source", "attempts", "generation", "state_version"}
	parts := []string{}
	for _, key := range fields {
		parts = append(parts, "'"+key+"',data->'"+key+"'")
	}
	return "SELECT id::text,created_at,actor,action,jsonb_build_object(" + strings.Join(parts, ",") + ") FROM audit_records WHERE workspace_id=$1 AND resource_id=$2 AND action=ANY($3::text[]) AND ($4::timestamptz IS NULL OR (created_at,id)<($4::timestamptz,$5::uuid)) ORDER BY created_at DESC,id DESC LIMIT $6"
}

func (t *Tx) pagingAuditPage(ctx context.Context, id, currentDelivery, scope, cursor string) (Object, error) {
	keys, err := decodeOrderedCursor(cursor, scope, "updated")
	if err != nil || (len(keys) > 0 && (keys[0] != "1" || queueClock(keys[1]).IsZero())) {
		return nil, ErrPageQuery
	}
	entries := []Object{}
	total := 0
	if t.sql != nil {
		if err = t.sql.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND resource_id=$2 AND action=ANY($3::text[])", t.WS, id, pagingEvidenceActions).Scan(&total); err != nil {
			return nil, err
		}
		var before any
		beforeID := "00000000-0000-4000-8000-000000000000"
		if len(keys) > 0 {
			before, beforeID = keys[1], keys[2]
		}
		rows, err := t.sql.Query(ctx, pagingAuditQuery(), t.WS, id, pagingEvidenceActions, before, beforeID, pagingEvidenceLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var at time.Time
			var eventID, actor, action string
			var raw []byte
			var data Object
			if err = rows.Scan(&eventID, &at, &actor, &action, &raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				return nil, err
			}
			entries = append(entries, Object{"id": eventID, "created_at": Stamp(at), "actor": actor, "action": action, "data": data})
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, entry := range t.mem.Audit[t.WS] {
			if Str(entry, "resource_id") != id || !slices.Contains(pagingEvidenceActions, Str(entry, "action")) {
				continue
			}
			total++
			at := queueClock(Str(entry, "created_at"))
			if len(keys) > 0 {
				before := queueClock(keys[1])
				if at.After(before) || (at.Equal(before) && Str(entry, "id") >= keys[2]) {
					continue
				}
			}
			entries = append(entries, entry)
		}
		sort.Slice(entries, func(i, j int) bool {
			a, b := queueClock(Str(entries[i], "created_at")), queueClock(Str(entries[j], "created_at"))
			if !a.Equal(b) {
				return a.After(b)
			}
			return Str(entries[i], "id") > Str(entries[j], "id")
		})
	}
	more := len(entries) > pagingEvidenceLimit
	if more {
		entries = entries[:pagingEvidenceLimit]
	}
	items := []Object{}
	for _, entry := range entries {
		items = append(items, pagingEventEvidence(entry, currentDelivery))
	}
	next := ""
	if more {
		last := entries[len(entries)-1]
		next = encodeOrderedCursor(scope, []string{"1", queueClockKey(queueClock(Str(last, "created_at"))), Str(last, "id")})
	}
	return Object{"items": items, "total": total, "limit": pagingEvidenceLimit, "more_available": more, "next_cursor": next}, nil
}

func (s *Server) pagingEvidence(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		problem(w, 404, "not_found", "Paging evidence is unavailable.")
		return
	}
	for key, values := range r.URL.Query() {
		if key != "cursor" || len(values) != 1 {
			problem(w, 400, "invalid_query", "Paging evidence accepts one continuation cursor.")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		notice, err := t.Get(ctx, "notifications", id)
		if err != nil {
			return err
		}
		if !visible(m, notice) {
			return ErrNotFound
		}
		alert, err := t.Get(ctx, "alerts", Str(notice, "alert_id"))
		if err != nil {
			return err
		}
		if !visible(m, alert) || Str(alert, "site") != Str(notice, "site") {
			return ErrNotFound
		}
		history, err := deliveryHistory(notice)
		if err != nil || (Str(notice, "delivery_id") != "" && !reviewedDeliveryValid(notice)) {
			if err == nil {
				err = ErrConflict
			}
			return err
		}
		scope := queueScope(m.ID, "paging-evidence:"+id+":"+Str(alert, "id"), PageOptions{Sort: "updated", AllowedSites: m.Sites, Authority: p.ID + ":" + m.Role + ":" + m.State})
		page, err := t.pagingAuditPage(ctx, id, deliveryIdentity(notice), scope, r.URL.Query().Get("cursor"))
		if err != nil {
			return err
		}
		deliveries := []Object{pagingDeliveryEvidence(notice, false, "")}
		for i := len(history) - 1; i >= 0; i-- {
			previous := history[i]
			snapshot := Clone(deliveryPart(previous, "snapshot"))
			for _, key := range []string{"delivery_state", "delivery_callback_received_at", "gateway_delivery_occurred_at"} {
				if value, exists := previous[key]; exists {
					snapshot[key] = value
				}
			}
			deliveries = append(deliveries, pagingDeliveryEvidence(snapshot, true, Str(previous, "retired_at")))
		}
		out = Object{"workspace_id": m.ID, "notification_id": id, "alert_id": Str(alert, "id"), "record_version": Num(notice, "version"), "as_of": Stamp(t.now), "deliveries": deliveries, "events": page, "measurement_note": "Retained local claims, results and accepted callbacks; no proof of recipient delivery beyond gateway assertions. Claims can lack results after interruption. Legacy events without delivery IDs remain unbound. Continuations read current authorized records, not an immutable snapshot."}
		return nil
	})
	if err == ErrPageQuery {
		problem(w, 400, "invalid_query", "Paging evidence cursor does not match the current record or authority.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
