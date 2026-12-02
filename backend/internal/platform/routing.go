package platform

import (
	"context"
	"time"
)

// ReevaluateRouting preserves detection evidence while evaluating maintenance
// against absolute time. Repeated sweeps create at most one intent per alert.
func (s *Store) ReevaluateRouting(ctx context.Context, ws string) error {
	return s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		if err := t.pagingWalk(ctx, "alerts", "", nil, func(alert Object) (bool, error) {
			policies, err := t.pagingPolicies(ctx, alert)
			if err != nil {
				return false, err
			}

			if classifyAlert(alert, policies, t.now) {
				if err = t.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
					return false, err
				}
				if err = t.Audit(ctx, "worker", "alert.classification_changed", Str(alert, "id"), Object{"source_severity": Str(alert, "source_severity"), "severity": Str(alert, "severity"), "policy_id": Str(alert, "policy_id"), "policy_definition_hash": Str(alert, "policy_definition_hash"), "status": Str(alert, "classification_status")}); err != nil {
					return false, err
				}
				if err = t.Change(ctx, "alerts", Str(alert, "id"), Str(alert, "site")); err != nil {
					return false, err
				}
			}
			routing := "active"
			windowID, err := t.pagingMaintenance(ctx, alert)
			if err != nil {
				return false, err
			}
			if windowID != "" {
				routing = "maintenance_suppressed"
			}

			if metricOrigin(alert) && Str(alert, "condition_evaluation_state") != "active" {
				routing = "condition_retired"
				windowID = ""
			}
			if Str(alert, "routing") != routing || Str(alert, "maintenance_id") != windowID {
				alert["routing"] = routing
				alert["maintenance_id"] = windowID
				if err = t.Put(ctx, "alerts", alert, Num(alert, "version")); err != nil {
					return false, err
				}
				if err = t.Audit(ctx, "worker", "alert.routing_changed", Str(alert, "id"), Object{"routing": routing, "maintenance_id": windowID}); err != nil {
					return false, err
				}
				if err = t.Change(ctx, "alerts", Str(alert, "id"), Str(alert, "site")); err != nil {
					return false, err
				}
			}
			found, err := t.pagingNoticeExists(ctx, Str(alert, "id"))
			if err != nil {
				return false, err
			}
			if err = t.pagingAlertNotices(ctx, Str(alert, "id"), func(notice Object) (bool, error) {
				if Str(notice, "alert_id") != Str(alert, "id") {
					return false, nil
				}
				state := Str(notice, "state")
				// Already accepted requests retain their delivery history. Only undispatched
				// intents can be cancelled or paused by a later recovery/maintenance window.
				if state != "pending" && state != "retry" && state != "suppressed" {
					return false, nil
				}
				next := state
				if routing == "condition_retired" || Str(alert, "state") == "recovered" || Str(notice, "ack_state") == "acknowledged" || alert["acknowledged"] == true {
					next = "cancelled"
				} else if routing == "maintenance_suppressed" {
					next = "suppressed"
				} else if state == "suppressed" {
					next = "pending"
				}
				paused := notice["workspace_pause"] == true
				if next != state || paused {
					notice["state"] = next
					delete(notice, "workspace_pause")
					if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
						return false, err
					}
					if err = t.Change(ctx, "notifications", Str(notice, "id"), Str(notice, "site")); err != nil {
						return false, err
					}
				}
				return false, nil
			}); err != nil {
				return false, err
			}
			if !found && Str(alert, "state") == "firing" && routing == "active" {
				notice := notificationIntent(t.now, alert)
				if err = t.configureNotice(ctx, notice); err != nil {
					return false, err
				}
				if err = t.Put(ctx, "notifications", notice, 0); err != nil {
					return false, err
				}
				if err = t.Audit(ctx, "worker", "notification.intent_created", Str(notice, "id"), Object{"alert_id": Str(alert, "id")}); err != nil {
					return false, err
				}
				if err = t.Change(ctx, "notifications", Str(notice, "id"), Str(alert, "site")); err != nil {
					return false, err
				}
			}
			return false, nil
		}); err != nil {
			return err
		}
		return t.escalateOverdue(ctx)
	})
}
func notificationIntent(now time.Time, alert Object) Object {
	notice := NewObject(now, Object{"alert_id": Str(alert, "id"), "site": Str(alert, "site"), "state": "pending", "ack_state": "awaiting", "route": "unconfigured", "summary": Str(alert, "summary"), "severity": Str(alert, "severity"), "attempts": 0, "stage": 0, "channel": "primary", "ack_deadline_at": Stamp(now.Add(5 * time.Minute)), "fallback_due_at": Stamp(now.Add(10 * time.Minute)), "last_error": "Configure an approved local paging route before delivery."})
	notice["root_id"] = Str(notice, "id")
	notice["policy_id"], notice["policy_definition_hash"] = Str(alert, "policy_id"), Str(alert, "policy_definition_hash")
	return notice
}
func (s *Store) OperationalWorkspaces(ctx context.Context) ([]string, error) {
	out := []string{}
	if s.Pool != nil {
		rows, err := s.Pool.Query(ctx, "SELECT id FROM workspaces WHERE state='active' ORDER BY id")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var ws string
			if err = rows.Scan(&ws); err != nil {
				return nil, err
			}
			out = append(out, ws)
		}
		return out, rows.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ws := range s.mem.Rows {
		if Str(s.mem.Workspaces[ws], "state") == "active" {
			out = append(out, ws)
		}
	}
	return out, nil
}
