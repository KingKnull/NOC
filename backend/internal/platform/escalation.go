package platform

import (
	"context"
	"encoding/json"
	"time"
)

func (t *Tx) acknowledgeAlertPages(ctx context.Context, alertID, actorID, actorName, source string, exactSite ...string) error {
	if len(exactSite) == 0 && t.sql != nil {
		return t.pagingWalk(ctx, "notifications", pagingAlertReference("r", alertID)+" AND coalesce(r.data->>'ack_state','')<>'acknowledged'", []any{alertID}, func(notice Object) (bool, error) {
			if Str(notice, "alert_id") != alertID || Str(notice, "ack_state") == "acknowledged" {
				return false, nil
			}
			return false, t.acknowledgeOnePage(ctx, notice, actorID, actorName, source)
		})
	}

	var notices []Object
	var err error
	if len(exactSite) > 0 && t.sql != nil {
		rows, e := t.sql.Query(ctx, "SELECT data FROM notifications WHERE workspace_id=$1 AND data->>'alert_id'=$2 AND data->>'site'=$3 AND coalesce(data->>'ack_state','')<>'acknowledged' ORDER BY id LIMIT 1001", t.WS, alertID, exactSite[0])
		if e != nil {
			return e
		}
		for rows.Next() {
			var raw []byte
			var row Object
			if e = rows.Scan(&raw); e == nil {
				e = json.Unmarshal(raw, &row)
			}
			if e != nil {
				rows.Close()
				return e
			}
			notices = append(notices, row)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	} else {
		notices, err = t.All(ctx, "notifications")
	}
	if err != nil {
		return err
	}
	if len(exactSite) > 0 {
		matching := []Object{}
		for _, notice := range notices {
			if Str(notice, "alert_id") == alertID && Str(notice, "site") == exactSite[0] && Str(notice, "ack_state") != "acknowledged" {
				matching = append(matching, notice)
			}
		}
		if len(matching) > 1000 {
			return ErrConflict
		}
		notices = matching
	}
	for _, notice := range notices {
		if Str(notice, "alert_id") != alertID || Str(notice, "ack_state") == "acknowledged" {
			continue
		}
		if err = t.acknowledgeOnePage(ctx, notice, actorID, actorName, source); err != nil {
			return err
		}

	}
	return nil
}
func (t *Tx) acknowledgeOnePage(ctx context.Context, notice Object, actorID, actorName, source string) error {
	notice["ack_state"] = "acknowledged"
	notice["acknowledged_by"] = actorName
	notice["acknowledged_by_id"] = actorID
	notice["acknowledged_at"] = Stamp(t.now)
	notice["ack_source"] = source
	deadline, err := time.Parse(time.RFC3339Nano, Str(notice, "ack_deadline_at"))
	notice["ack_on_time"] = err == nil && !t.now.After(deadline)
	state := Str(notice, "state")
	if state == "pending" || state == "retry" || state == "suppressed" {
		notice["state"] = "cancelled"
	}
	if err := t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
		return err
	}
	if err := t.Audit(ctx, actorName, "notification.human_acknowledged", Str(notice, "id"), Object{"source": source, "ack_on_time": notice["ack_on_time"], "alert_id": Str(notice, "alert_id")}); err != nil {
		return err
	}
	if err := t.Change(ctx, "notifications", Str(notice, "id"), Str(notice, "site")); err != nil {
		return err
	}
	return nil
}

func (t *Tx) escalateOverdue(ctx context.Context) error {
	return t.pagingRoots(ctx, func(root Object) (bool, error) {
		if Num(root, "stage") != 0 || Str(root, "root_id") != Str(root, "id") || Str(root, "ack_state") == "acknowledged" {
			return false, nil
		}
		alert, err := t.Get(ctx, "alerts", Str(root, "alert_id"))
		if err != nil {
			return false, err
		}
		if Str(alert, "state") != "firing" || Str(alert, "routing") != "active" || alert["acknowledged"] == true {
			return false, nil
		}
		deadline, e1 := time.Parse(time.RFC3339Nano, Str(root, "ack_deadline_at"))
		fallback, e2 := time.Parse(time.RFC3339Nano, Str(root, "fallback_due_at"))
		if e1 != nil || e2 != nil {
			return false, nil
		}
		notices, err := t.pagingChildren(ctx, Str(root, "id"))
		if err != nil {
			return false, err
		}
		stages := map[int64]bool{0: true}
		deliveryFailure := false
		for _, notice := range notices {
			if Str(notice, "root_id") != Str(root, "id") {
				continue
			}
			stages[Num(notice, "stage")] = true
			if Num(notice, "stage") < 2 && (Str(notice, "delivery_state") == "failed" || Str(notice, "delivery_state") == "ambiguous") {
				deliveryFailure = true
			}
		}
		stage := int64(-1)
		if !stages[2] && (deliveryFailure || !t.now.Before(fallback)) {
			stage = 2
		} else if !stages[2] && !stages[1] && !t.now.Before(deadline) {
			stage = 1
		}
		if stage < 0 {
			return false, nil
		}
		child := notificationIntent(t.now, alert)
		child["root_id"] = Str(root, "id")
		child["stage"] = stage
		child["ack_deadline_at"] = Str(root, "ack_deadline_at")
		child["fallback_due_at"] = Str(root, "fallback_due_at")
		child["channel"] = "primary"
		child["escalation_reason"] = "original_acknowledgement_deadline_overdue"
		if stage == 2 {
			child["channel"] = "fallback"
			if deliveryFailure {
				child["escalation_reason"] = "gateway_delivery_failed_or_ambiguous"
			}
		}
		if err = t.configureNotice(ctx, child); err != nil {
			return false, err
		}
		if err = t.Put(ctx, "notifications", child, 0); err != nil {
			return false, err
		}
		if stage == 2 {
			for _, old := range notices {
				if Str(old, "root_id") != Str(root, "id") || Num(old, "stage") >= 2 {
					continue
				}
				state := Str(old, "state")
				if state == "pending" || state == "retry" || state == "suppressed" {
					old["state"] = "cancelled"
					old["cancellation_reason"] = "fallback_escalation_queued"
					if err = t.Put(ctx, "notifications", old, Num(old, "version")); err != nil {
						return false, err
					}
					if err = t.Change(ctx, "notifications", Str(old, "id"), Str(old, "site")); err != nil {
						return false, err
					}
				}
			}
		}
		if err = t.Audit(ctx, "worker", "notification.escalated", Str(child, "id"), Object{"root_id": Str(root, "id"), "stage": stage, "reason": Str(child, "escalation_reason")}); err != nil {
			return false, err
		}
		if err = t.Change(ctx, "notifications", Str(child, "id"), Str(child, "site")); err != nil {
			return false, err
		}
		return false, nil
	})
}
