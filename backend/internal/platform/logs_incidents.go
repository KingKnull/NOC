package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"noc.local/platform/internal/logintel"
	"sort"
	"time"
)

func (t *Tx) logFind(ctx context.Context, kind string, fields Object) (Object, error) {
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM log_records WHERE workspace_id=$1 AND kind=$2 AND data @> $3::jsonb ORDER BY (data->>'created_at') DESC,id DESC LIMIT 1", t.WS, kind, Marshal(fields)).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var o Object
		err = json.Unmarshal(raw, &o)
		return o, err
	}
	var latest Object
	for _, o := range t.mem.Rows[t.WS]["log:"+kind] {
		matches := true
		for key, value := range fields {
			if fmt.Sprint(o[key]) != fmt.Sprint(value) {
				matches = false
			}
		}
		if matches && (latest == nil || Str(o, "created_at") > Str(latest, "created_at")) {
			latest = Clone(o)
		}
	}
	if latest == nil {
		return nil, ErrNotFound
	}
	return latest, nil
}
func (s *Server) commitLogDetection(ctx context.Context, t *Tx, p Principal, m Membership, rule logintel.Rule, d logintel.Detection) error {
	id := logEventID(t.WS, rule.ID, d.ID)
	if _, err := t.logGet(ctx, "detection", id); err == nil {
		return nil
	} else if err != ErrNotFound {
		return err
	}
	record := NewObject(t.now, Object{"site": d.Site, "rule_id": rule.ID, "rule_sha256": d.RuleSHA256, "group_key": d.GroupKey, "detection": d, "state": "detected", "event_ids": d.SourceEventIDs})
	record["id"] = id
	if old, err := t.logFind(ctx, "detection", Object{"rule_id": rule.ID, "group_key": d.GroupKey}); err == nil {
		var previous logintel.Detection
		if json.Unmarshal(Marshal(old["detection"]), &previous) != nil {
			return ErrConflict
		}
		if logintel.CooldownActive(previous, d, rule.CooldownSeconds) {
			record["state"], record["suppression_reason"] = "suppressed", "cooldown"
			return t.logPut(ctx, "detection", record, 0)
		}
	} else if err != ErrNotFound {
		return err
	}
	assets := []Object{}
	for _, assetID := range d.AffectedAssets {
		asset, err := t.Get(ctx, "assets", assetID)
		if err != nil || !visible(m, asset) || Str(asset, "site") != d.Site {
			return ErrNotFound
		}
		assets = append(assets, asset)
	}
	if len(assets) == 0 {
		record["state"] = "unmapped"
		record["reason"] = "log source has no reviewed asset mapping"
		if err := t.logPut(ctx, "detection", record, 0); err != nil {
			return err
		}
		return t.Audit(ctx, "log-worker", "logs.detection.unmapped", id, Object{"rule_id": rule.ID})
	}
	// Use existing alert classification, maintenance and paging contracts. A log
	// finding is a security/performance signal, never a device-down observation.
	asset := assets[0]
	alert, err := t.Find(ctx, "alerts", Object{"origin": "logs", "log_group_key": d.GroupKey, "log_rule_id": rule.ID, "state": "firing"})
	expected := int64(0)
	newAlert := false
	if err == ErrNotFound {
		alert = NewObject(t.now, Object{"origin": "logs", "signal_kind": "security", "log_rule_id": rule.ID, "log_group_key": d.GroupKey, "asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": d.Site, "service": Str(asset, "service"), "summary": rule.Name, "severity": d.Severity, "state": "firing", "acknowledged": false, "owner": "", "timeline": []any{}, "detected_at": Stamp(d.Timestamp), "detection_recording_version": 1, "routing": "active"})
		newAlert = true
	} else if err != nil {
		return err
	} else {
		expected = Num(alert, "version")
	}
	alert["last_log_detection_id"], alert["observed_at"], alert["received_at"] = id, Stamp(d.Timestamp), Stamp(t.now)
	alert["log_event_ids"] = d.SourceEventIDs
	policies, err := t.All(ctx, "policies")
	if err != nil {
		return err
	}
	classifyAlert(alert, policies, t.now)
	if err = t.Put(ctx, "alerts", alert, expected); err != nil {
		return err
	}
	record["alert_id"] = Str(alert, "id")
	if newAlert {
		notice := notificationIntent(t.now, alert)
		if err = t.configureNotice(ctx, notice); err != nil {
			return err
		}
		if err = t.Put(ctx, "notifications", notice, 0); err != nil {
			return err
		}
		if err = t.Change(ctx, "notifications", Str(notice, "id"), d.Site); err != nil {
			return err
		}
	}
	if rule.CreateIncident {
		incident, err := t.Find(ctx, "incidents", Object{"log_rule_id": rule.ID, "log_group_key": d.GroupKey})
		if err == nil && Str(incident, "state") == "closed" {
			incident = nil
			err = ErrNotFound
		}
		if err == ErrNotFound {
			member, err := t.PagingMember(ctx, p.ID, d.Site)
			if err != nil {
				return err
			}
			p.Name = Str(member, "name")
			priority := map[string]string{"critical": "P1", "major": "P2", "warning": "P3", "info": "P4"}[d.Severity]
			if priority == "" {
				priority = "P3"
			}
			incident, err = s.createResource(ctx, t, p, m, "incidents", Object{"summary": rule.Name, "priority": priority, "alert_id": Str(alert, "id"), "site": d.Site})
			if err != nil {
				return err
			}
			incident["log_rule_id"], incident["log_group_key"], incident["log_event_ids"], incident["log_detection_id"] = rule.ID, d.GroupKey, d.SourceEventIDs, id
			if err = t.Put(ctx, "incidents", incident, 0); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			incident["log_event_ids"], incident["log_detection_id"] = d.SourceEventIDs, id
			if err = t.Put(ctx, "incidents", incident, Num(incident, "version")); err != nil {
				return err
			}
		}
		record["incident_id"] = Str(incident, "id")
		if err = t.Change(ctx, "incidents", Str(incident, "id"), d.Site); err != nil {
			return err
		}
	}
	if err = t.logPut(ctx, "detection", record, 0); err != nil {
		return err
	}
	if err = t.Change(ctx, "alerts", Str(alert, "id"), d.Site); err != nil {
		return err
	}
	return t.Audit(ctx, "log-worker", "logs.detection.created", id, Object{"rule_id": rule.ID, "rule_sha256": d.RuleSHA256, "alert_id": Str(alert, "id"), "incident_id": Str(record, "incident_id"), "matches": d.MatchCount})
}
func (s *Server) linkLogIncident(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "write")
	if !ok {
		return
	}
	body := struct {
		EventIDs []string `json:"event_ids"`
		Reason   string   `json:"reason"`
	}{}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if err := decode(r, &body); err != nil || len(body.EventIDs) < 1 || len(body.EventIDs) > 100 || body.Reason == "" {
		problem(w, 400, "invalid_link", "Supply 1 to 100 event IDs and a reason.")
		return
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 400, "invalid_version", err.Error())
		return
	}
	events := []logintel.Event{}
	for _, id := range body.EventIDs {
		e, err := s.Logs.Journal.Get(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, id)
		if err != nil {
			logBackendFailure(w, err)
			return
		}
		events = append(events, e)
	}
	var incident Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		incident, err = t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil || !visible(m, incident) {
			return ErrNotFound
		}
		if Num(incident, "version") != expected {
			return ErrConflict
		}
		for _, e := range events {
			if e.Site != Str(incident, "site") {
				return ErrNotFound
			}
		}
		ids := map[string]bool{}
		var existing []string
		if value, ok := incident["log_event_ids"]; ok {
			if err = json.Unmarshal(Marshal(value), &existing); err != nil {
				return err
			}
			for _, id := range existing {
				ids[id] = true
			}
		}
		for _, id := range body.EventIDs {
			ids[id] = true
		}
		all := []string{}
		for id := range ids {
			all = append(all, id)
		}
		if len(all) > 1000 {
			return fmt.Errorf("incident log reference budget exceeded")
		}
		sort.Strings(all)
		incident["log_event_ids"] = all
		timeline, _ := incident["timeline"].([]any)
		incident["timeline"] = append(timeline, Object{"action": "Log evidence linked", "author": p.Name, "at": Stamp(t.now), "event_ids": body.EventIDs, "reason": body.Reason})
		if err = t.Put(r.Context(), "incidents", incident, expected); err != nil {
			return err
		}
		return t.Audit(r.Context(), p.ID, "logs.incident.linked", Str(incident, "id"), Object{"event_count": len(body.EventIDs)})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, incident)
}
func (s *Server) logInvestigation(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	var incident Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		incident, err = t.Get(r.Context(), "incidents", r.PathValue("id"))
		if err != nil || !visible(m, incident) {
			return ErrNotFound
		}
		incident = filterAudience(incident, m)
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	var ids []string
	if json.Unmarshal(Marshal(incident["log_event_ids"]), &ids) != nil {
		ids = []string{}
	}
	events := []logintel.Event{}
	items := []Object{}
	complete := len(ids) <= 100
	if len(ids) > 100 {
		ids = ids[:100]
	}
	for _, id := range ids {
		e, err := s.Logs.Backend.Get(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, id)
		if err != nil {
			complete = false
			continue
		}
		e.RawBase64 = ""
		e.RawMessage = ""
		events = append(events, e)
		items = append(items, Object{"at": Stamp(e.Timestamp), "kind": "log", "action": e.EventAction, "resource_id": id})
	}
	timeline, _ := incident["timeline"].([]any)
	for _, value := range timeline {
		entry, _ := value.(map[string]any)
		if entry != nil {
			items = append(items, Object{"at": entry["at"], "kind": "operator", "action": entry["action"], "resource_id": Str(incident, "id")})
		}
	}
	items = append(items, Object{"at": Str(incident, "created_at"), "kind": "incident", "action": "Incident opened", "resource_id": Str(incident, "id")})
	sort.SliceStable(items, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, Str(items[i], "at"))
		b, _ := time.Parse(time.RFC3339Nano, Str(items[j], "at"))
		return a.Before(b)
	})
	if _, err = s.logCurrent(r.Context(), r, p, m); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Object{"incident_id": Str(incident, "id"), "events": events, "items": items, "complete": complete})
}
