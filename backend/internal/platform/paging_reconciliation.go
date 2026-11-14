package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const maxDeliveryRevisions = 64
const reviewedGatewayContract = "delivery-id-v2"

var deliveryBindingFields = []string{"route_id", "route_version", "schedule_id", "schedule_version", "schedule_binding_version", "schedule_definition_sha256", "schedule_occurrence_start", "schedule_occurrence_end", "schedule_local_date", "recipient_id", "recipient_name", "primary_route", "fallback_route", "site", "channel"}

func deliveryPart(o Object, key string) Object {
	switch value := o[key].(type) {
	case Object:
		return value
	case map[string]any:
		return Object(value)
	default:
		return nil
	}
}

func deliveryIdentity(o Object) string {
	if id := Str(o, "delivery_id"); id != "" {
		return id
	}
	return Str(o, "id")
}

func deliveryBinding(o Object) Object {
	result := Object{}
	for _, key := range deliveryBindingFields {
		result[key] = o[key]
	}
	return Clone(result)
}

func deliveryBindingHash(o Object) string {
	return HashToken(string(Marshal(deliveryBinding(o))))
}

func reconciliationSourceHash(o Object) string {
	copy := Clone(o)
	for _, key := range []string{"reconciliation_candidate", "version", "updated_at"} {
		delete(copy, key)
	}
	return HashToken(string(Marshal(copy)))
}

func reconciliationReviewHash(o Object) string {
	copy := Clone(o)
	delete(copy, "sha256")
	return HashToken(string(Marshal(copy)))
}

// History snapshots are never rewritten by late callbacks. Only their separate
// callback projection changes, leaving the exact retired delivery intact.
func deliveryHistory(o Object) ([]Object, error) {
	if o["delivery_history"] == nil {
		return []Object{}, nil
	}
	raw, err := json.Marshal(o["delivery_history"])
	var rows []Object
	if err != nil || json.Unmarshal(raw, &rows) != nil || rows == nil || len(rows) > maxDeliveryRevisions {
		return nil, ErrConflict
	}
	seen := map[string]bool{}
	for _, row := range rows {
		snapshot := deliveryPart(row, "snapshot")
		id := Str(row, "delivery_id")
		if !validID.MatchString(id) || seen[id] || id == deliveryIdentity(o) || deliveryIdentity(snapshot) != id || Str(snapshot, "id") != Str(o, "id") || Str(snapshot, "site") != Str(o, "site") || Str(row, "snapshot_sha256") != HashToken(string(Marshal(Clone(snapshot)))) {
			return nil, ErrConflict
		}
		seen[id] = true
	}
	return rows, nil
}

func retiredDeliverySnapshot(o Object) Object {
	snapshot := Clone(o)
	delete(snapshot, "delivery_history")
	delete(snapshot, "reconciliation_candidate")
	return snapshot
}

func (t *Tx) reconciliationAuthority(ctx context.Context, o Object, m Membership) error {
	if err := t.RequireActive(ctx); err != nil {
		return err
	}
	if !visible(m, o) {
		return ErrNotFound
	}
	alert, err := t.Get(ctx, "alerts", Str(o, "alert_id"))
	if err != nil {
		return err
	}
	if !visible(m, alert) || Str(alert, "site") != Str(o, "site") {
		return ErrNotFound
	}
	return nil
}

func (t *Tx) eligibleFinalDelivery(ctx context.Context, o Object, m Membership) error {
	if err := t.reconciliationAuthority(ctx, o, m); err != nil {
		return err
	}
	history, err := deliveryHistory(o)
	if err != nil || (Str(o, "delivery_id") != "" && !reviewedDeliveryValid(o)) {
		return ErrConflict
	}
	attempted := Num(o, "attempts") > 0
	for _, previous := range history {
		attempted = attempted || Num(deliveryPart(previous, "snapshot"), "attempts") > 0
	}
	if Num(o, "stage") != 2 || Str(o, "channel") != "fallback" || !attempted || Str(o, "ack_state") != "awaiting" {
		return ErrConflict
	}
	state := Str(o, "state")
	if state != "pending" && state != "retry" && state != "gateway_accepted" && state != "dead_letter" {
		return ErrConflict
	}
	// Even an expired dispatch lease cannot prove a remote request ended.
	if Str(o, "owner") != "" || Str(o, "lease_until") != "" {
		return ErrConflict
	}
	root, err := t.Get(ctx, "notifications", Str(o, "root_id"))
	if err != nil {
		return err
	}
	if !visible(m, root) || Str(root, "site") != Str(o, "site") || Num(root, "stage") != 0 || Str(root, "root_id") != Str(root, "id") || Str(root, "alert_id") != Str(o, "alert_id") || Str(root, "ack_state") == "acknowledged" {
		return ErrConflict
	}
	for _, key := range []string{"ack_deadline_at", "fallback_due_at"} {
		deadline, err := time.Parse(time.RFC3339Nano, Str(o, key))
		if err != nil || Str(o, key) != Str(root, key) || deadline.After(t.now) {
			return ErrConflict
		}
	}
	alert, err := t.Get(ctx, "alerts", Str(o, "alert_id"))
	if err != nil {
		return err
	}
	if Str(alert, "state") != "firing" || Str(alert, "routing") != "active" || alert["acknowledged"] == true {
		return ErrConflict
	}
	windows, err := t.All(ctx, "maintenance")
	if err != nil {
		return err
	}
	for _, window := range windows {
		if eventSignalKind(Str(alert, "signal_kind")) != "security" && Str(window, "asset_id") == Str(alert, "asset_id") && maintenanceActive(window, t.now) {
			return ErrConflict
		}
	}
	old := Clone(o)
	if err := t.configureNotice(ctx, old); err != nil {
		return err
	}
	held := Str(old, "routing_status") != "configured"
	if !held {
		_, err := t.PagingMember(ctx, Str(old, "recipient_id"), Str(old, "site"))
		if err != nil && err != ErrNotFound {
			return err
		}
		held = err == ErrNotFound
	}
	if !held && state != "dead_letter" {
		return ErrConflict
	}
	if len(history) >= maxDeliveryRevisions {
		return fmt.Errorf("invalid reconciliation limit; retain and review the 64 existing delivery revisions")
	}
	return nil
}

func (t *Tx) reconciliationTarget(ctx context.Context, o Object) (Object, error) {
	next := Object{"id": Str(o, "id"), "alert_id": Str(o, "alert_id"), "root_id": Str(o, "root_id"), "site": Str(o, "site"), "stage": 2, "channel": "fallback", "attempts": 0, "created_at": Str(o, "created_at"), "ack_deadline_at": Str(o, "ack_deadline_at"), "fallback_due_at": Str(o, "fallback_due_at")}
	if err := t.configureNotice(ctx, next); err != nil {
		return nil, err
	}
	if Str(next, "routing_status") != "configured" {
		return nil, ErrConflict
	}
	return deliveryBinding(next), nil
}

func (t *Tx) applyPagingReconciliation(ctx context.Context, o Object, p Principal, m Membership, action string, body Object) error {
	permission := "engineer"
	if action == "reconcile-approve" {
		permission = "approve"
	}
	if !allowed(m, permission) {
		return ErrNotFound
	}
	if err := t.reconciliationAuthority(ctx, o, m); err != nil {
		return err
	}
	if action == "reconcile-withdraw" {
		if len(deliveryPart(o, "reconciliation_candidate")) == 0 || required(body, "reason") != nil || len(Str(body, "reason")) > 4000 || strings.ContainsRune(Str(body, "reason"), 0) {
			return fmt.Errorf("invalid withdrawal; current proposal and bounded reason are required")
		}
		candidate := deliveryPart(o, "reconciliation_candidate")
		if err := t.Audit(ctx, p.Name, "notification.reconciliation_withdrawn", Str(o, "id"), Object{"review_sha256": Str(candidate, "sha256"), "reason": Str(body, "reason")}); err != nil {
			return err
		}
		delete(o, "reconciliation_candidate")
		return nil
	}
	if err := t.eligibleFinalDelivery(ctx, o, m); err != nil {
		return err
	}
	next, err := t.reconciliationTarget(ctx, o)
	if err != nil {
		return err
	}
	if action == "reconcile-propose" {
		if len(deliveryPart(o, "reconciliation_candidate")) != 0 {
			return ErrConflict
		}
		if required(body, "reason", "gateway_review") != nil || len(Str(body, "reason")) > 4000 || len(Str(body, "gateway_review")) > 4000 || strings.ContainsRune(Str(body, "reason"), 0) || strings.ContainsRune(Str(body, "gateway_review"), 0) || Str(body, "gateway_contract") != reviewedGatewayContract {
			return fmt.Errorf("invalid reconciliation; reason, gateway_review and delivery-id-v2 gateway_contract are required")
		}
		candidate := Object{"schema_version": 1, "id": ID(), "notification_id": Str(o, "id"), "source_delivery_id": deliveryIdentity(o), "source_sha256": reconciliationSourceHash(o), "target": next, "target_sha256": deliveryBindingHash(next), "reason": Str(body, "reason"), "gateway_review": Str(body, "gateway_review"), "gateway_contract": reviewedGatewayContract, "requested_by": p.ID, "requested_by_name": p.Name, "requested_at": Stamp(t.now), "expires_at": Stamp(t.now.Add(30 * time.Minute)), "ack_deadline_at": Str(o, "ack_deadline_at"), "fallback_due_at": Str(o, "fallback_due_at")}
		candidate["sha256"] = reconciliationReviewHash(candidate)
		o["reconciliation_candidate"] = candidate
		return t.Audit(ctx, p.Name, "notification.reconciliation_proposed", Str(o, "id"), Object{"review": candidate})
	}
	if action != "reconcile-approve" {
		return ErrNotFound
	}
	candidate := deliveryPart(o, "reconciliation_candidate")
	if len(candidate) == 0 {
		return ErrConflict
	}
	if Str(candidate, "requested_by") == p.ID {
		return ErrSeparation
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(candidate, "expires_at"))
	if err != nil || !t.now.Before(expires) || Str(candidate, "sha256") != reconciliationReviewHash(candidate) || Str(candidate, "source_sha256") != reconciliationSourceHash(o) || Str(candidate, "source_delivery_id") != deliveryIdentity(o) || Str(candidate, "target_sha256") != deliveryBindingHash(next) || Str(candidate, "gateway_contract") != reviewedGatewayContract {
		return ErrConflict
	}
	if Str(body, "review_sha256") != Str(candidate, "sha256") || required(body, "duplicate_risk_acceptance") != nil || len(Str(body, "duplicate_risk_acceptance")) > 4000 || strings.ContainsRune(Str(body, "duplicate_risk_acceptance"), 0) {
		return fmt.Errorf("invalid approval; exact review_sha256 and explicit duplicate_risk_acceptance are required")
	}
	history, err := deliveryHistory(o)
	if err != nil {
		return err
	}
	snapshot := retiredDeliverySnapshot(o)
	history = append(history, Object{"delivery_id": deliveryIdentity(o), "snapshot": snapshot, "snapshot_sha256": HashToken(string(Marshal(snapshot))), "retired_at": Stamp(t.now)})
	approval := Clone(candidate)
	approval["approved_by"], approval["approved_by_name"], approval["approved_at"] = p.ID, p.Name, Stamp(t.now)
	approval["duplicate_risk_acceptance"] = Str(body, "duplicate_risk_acceptance")
	for _, key := range deliveryBindingFields {
		o[key] = next[key]
	}
	o["delivery_id"], o["delivery_schema_version"] = Str(candidate, "id"), 2
	o["delivery_revision"] = Num(o, "delivery_revision") + 1
	o["delivery_started_at"] = Stamp(t.now)
	o["reviewed_delivery_binding_sha256"] = deliveryBindingHash(o)
	o["reviewed_delivery_approval_sha256"] = HashToken(string(Marshal(Clone(approval))))
	o["delivery_history"], o["last_reconciliation"] = history, approval
	o["attempts"], o["generation"] = 0, Num(o, "generation")+1
	o["state"], o["routing_status"], o["next_attempt_at"] = "pending", "configured", Stamp(t.now)
	o["owner"], o["lease_until"], o["last_error"] = "", "", ""
	for _, key := range []string{"delivery_state", "delivery_callback_version", "gateway_delivery_occurred_at", "delivery_callback_received_at", "gateway_accepted_at", "reconciliation_candidate"} {
		delete(o, key)
	}
	return t.Audit(ctx, p.Name, "notification.reconciliation_approved", Str(o, "id"), Object{"old_delivery_id": Str(candidate, "source_delivery_id"), "delivery_id": deliveryIdentity(o), "review_sha256": Str(candidate, "sha256"), "duplicate_risk_acceptance": Str(body, "duplicate_risk_acceptance"), "ack_deadline_at": Str(o, "ack_deadline_at"), "fallback_due_at": Str(o, "fallback_due_at")})
}

func reviewedDeliveryValid(o Object) bool {
	history, err := deliveryHistory(o)
	if err != nil || int64(len(history)) != Num(o, "delivery_revision") {
		return false
	}
	approval := deliveryPart(o, "last_reconciliation")
	return validID.MatchString(Str(o, "delivery_id")) && Num(o, "delivery_schema_version") == 2 &&
		Num(o, "delivery_revision") > 0 && Str(approval, "id") == Str(o, "delivery_id") &&
		Str(approval, "target_sha256") == deliveryBindingHash(o) &&
		Str(o, "reviewed_delivery_binding_sha256") == deliveryBindingHash(o) &&
		Str(o, "reviewed_delivery_approval_sha256") == HashToken(string(Marshal(Clone(approval))))
}

// Recheck current site/member authority even when returning a mutation replay.
func (t *Tx) reconciliationReplayAuthority(ctx context.Context, o Object, p Principal, m Membership, action string) error {
	if err := t.reconciliationAuthority(ctx, o, m); err != nil {
		return err
	}
	if action != "reconcile-approve" {
		return nil
	}
	review := deliveryPart(o, "reconciliation_candidate")
	if len(review) == 0 {
		review = deliveryPart(o, "last_reconciliation")
	}
	if Str(review, "requested_by") == p.ID {
		return ErrSeparation
	}
	if target := deliveryPart(review, "target"); len(target) > 0 {
		_, err := t.PagingMember(ctx, Str(target, "recipient_id"), Str(o, "site"))
		return err
	}
	return nil
}

func callbackDelivery(o Object, id string) (Object, []Object, int, error) {
	history, err := deliveryHistory(o)
	if err != nil {
		return nil, nil, -1, err
	}
	if id == "" {
		id = Str(o, "id") // Legacy callbacks always describe the original delivery.
	}
	if id == deliveryIdentity(o) {
		if Str(o, "delivery_id") != "" && !reviewedDeliveryValid(o) {
			return nil, nil, -1, ErrConflict
		}
		return Clone(o), history, -1, nil
	}
	for index, row := range history {
		if Str(row, "delivery_id") != id {
			continue
		}
		selected := Clone(deliveryPart(row, "snapshot"))
		for _, key := range []string{"delivery_state", "delivery_callback_version", "gateway_delivery_occurred_at", "delivery_callback_received_at"} {
			if value, exists := row[key]; exists {
				selected[key] = value
			}
		}
		return selected, history, index, nil
	}
	return nil, nil, -1, ErrNotFound
}
