package platform

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/collectorauth"
	"noc.local/platform/internal/evidence"
)

var collectorRepairFields = map[string][]string{
	"collector-repair-fence":     {"collector_definition_hash", "reason"},
	"collector-repair-refresh":   {"repair_id", "collector_definition_hash", "reason"},
	"collector-repair-propose":   {"repair_id", "plan_json", "reason"},
	"collector-repair-approve":   {"repair_id", "plan_sha256", "loss_acceptance"},
	"collector-repair-execution": {"repair_id", "plan_sha256", "execution_sha256", "execution_evidence"},
	"collector-repair-release":   {"repair_id", "plan_sha256", "execution_sha256", "release_review"},
	"collector-repair-cancel":    {"repair_id", "no_change_sha256", "reason"},
}

func collectorRepairPermission(action string) string {
	if action == "collector-repair-approve" || action == "collector-repair-release" || action == "collector-repair-cancel" {
		return "approve"
	}
	return "engineer"
}

// Absent metadata is the legacy contract. Malformed repair metadata fails
// closed: a missing/unknown flag must never silently remove a durable fence.
func collectorRepairFenced(source Object) bool {
	if _, exists := source["collector_repair"]; !exists {
		return false
	}
	repair := monitoringProfile(source, "collector_repair")
	if Str(repair, "state") != "awaiting_source_evidence" && Str(repair, "state") != "post_release_streams_observed" {
		return true
	}
	return repair["admission_fenced"] != false
}

func readCollectorRepair(r *http.Request, keys []string) (Object, error) {
	if r.URL.RawQuery != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, fmt.Errorf("invalid collector repair request")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 65537))
	var body Object
	if err != nil || len(raw) > 65536 || !utf8.Valid(raw) || !telemetryQueryKeys(raw, keys...) || evidence.Strict(raw, &body) != nil {
		return nil, fmt.Errorf("invalid bounded unambiguous collector repair request")
	}
	return cleanFields(body, keys...)
}

// The archive and local fence are operator reports, not server-observed host
// facts. Exact bytes remain bound to the immutable proposal and audit record.
type collectorQuarantinePlan = collectorauth.Plan

func parseCollectorQuarantinePlan(raw string) (collectorQuarantinePlan, error) {
	return collectorauth.ParsePlan(raw)
}

func collectorRepairBinding(ws string, source, definition, asset Object) Object {
	return Object{"workspace_id": ws, "collector_id": Str(source, "id"), "site": Str(source, "site"), "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "collector_definition_hash": Str(definition, "definition_hash"), "credential_generation": Num(source, "credential_generation"), "monitoring_profile_sha256": HashToken(string(Marshal(monitoringProfile(asset, "monitoring_profile"))))}
}

func (t *Tx) collectorRepairAuthority(ctx context.Context, source Object, p Principal, action string) (Membership, Object, error) {
	m, err := t.triageMembership(ctx, p)
	if err != nil {
		return m, nil, err
	}
	if !allowed(m, collectorRepairPermission(action)) || !visible(m, source) {
		return m, nil, ErrNotFound
	}
	_, definition, asset, err := t.collectorApprovedBinding(ctx, Str(source, "id"))
	if err != nil {
		return m, nil, err
	}
	if !visible(m, asset) || Str(definition, "buffer_mode") != "disk" {
		return m, nil, ErrConflict
	}
	return m, collectorRepairBinding(t.WS, source, definition, asset), nil
}

// Lock each current user/membership, including the retained proposer and
// approver, in a stable order. Removed roles/sites invalidate old approvals.
func (t *Tx) collectorRepairMembers(ctx context.Context, source Object, roles map[string]string) error {
	ids := []string{}
	for id := range roles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m, err := t.triageMembership(ctx, Principal{ID: id})
		if err != nil {
			return err
		}
		if !allowed(m, roles[id]) || !visible(m, source) {
			return ErrNotFound
		}
	}
	return nil
}

func collectorRepairGeneration(source Object) error {
	generation := Num(source, "collector_repair_generation")
	if generation < 0 || generation >= 1000000000 {
		return ErrConflict
	}
	source["collector_repair_generation"] = generation + 1
	return nil
}

func (t *Tx) collectorRepairCachedAuthority(ctx context.Context, source Object, p Principal, action string) error {
	_, binding, err := t.collectorRepairAuthority(ctx, source, p, action)
	if err != nil {
		return err
	}
	repair := monitoringProfile(source, "collector_repair")
	if Str(repair, "binding_sha256") != HashToken(string(Marshal(binding))) {
		return ErrConflict
	}
	roles := map[string]string{}
	for _, item := range []struct{ part, key, permission string }{{"proposal", "requested_by", "engineer"}, {"approval", "approved_by", "approve"}, {"execution", "reported_by", "engineer"}} {
		if id := Str(monitoringProfile(repair, item.part), item.key); id != "" {
			if roles[id] != "approve" {
				roles[id] = item.permission
			}
		}
	}
	if action == "collector-repair-approve" {
		until, err := time.Parse(time.RFC3339Nano, Str(monitoringProfile(repair, "approval"), "expires_at"))
		if err != nil || !t.now.Before(until) {
			return ErrConflict
		}
	}
	return t.collectorRepairMembers(ctx, source, roles)
}

func (t *Tx) applyCollectorRepair(ctx context.Context, source Object, p Principal, action string, body Object) error {
	_, binding, err := t.collectorRepairAuthority(ctx, source, p, action)
	if err != nil {
		return err
	}
	if err := required(body, collectorRepairFields[action]...); err != nil {
		return err
	}
	for key, value := range body {
		text, ok := value.(string)
		if !ok || (key != "plan_json" && (len(text) > 4000 || !utf8.ValidString(text) || strings.ContainsRune(text, 0))) {
			return fmt.Errorf("invalid collector repair field")
		}
	}
	repair := monitoringProfile(source, "collector_repair")
	previousRepair := Clone(repair)
	// A restored original can contain rejected or already delivered records.
	// The old quarantine/loss approval must never release this new state.
	if _, exists := repair["backout"]; exists {
		return ErrConflict
	}
	if action == "collector-repair-fence" {
		if collectorRepairFenced(source) || Str(body, "collector_definition_hash") != Str(binding, "collector_definition_hash") {
			return ErrConflict
		}
		if err := collectorRepairGeneration(source); err != nil {
			return err
		}
		repair = Object{"id": ID(), "state": "fenced", "admission_fenced": true, "binding": binding, "binding_sha256": HashToken(string(Marshal(binding))), "fenced_by": p.ID, "fenced_at": Stamp(t.now), "fence_reason": Str(body, "reason"), "local_fence_status": "unverified", "local_queue_status": "unverified", "service_recovery_status": "unverified"}
	} else {
		if len(repair) == 0 || Str(body, "repair_id") != Str(repair, "id") || !collectorRepairFenced(source) {
			return ErrConflict
		}
		if action == "collector-repair-refresh" {
			if Str(body, "collector_definition_hash") != Str(binding, "collector_definition_hash") {
				return ErrConflict
			}
			if err := collectorRepairGeneration(source); err != nil {
				return err
			}
			repair["binding"], repair["binding_sha256"] = binding, HashToken(string(Marshal(binding)))
			repair["state"] = "fenced"
			for _, key := range []string{"proposal", "approval", "execution"} {
				delete(repair, key)
			}
		} else {
			if Str(repair, "binding_sha256") != HashToken(string(Marshal(binding))) {
				return ErrConflict
			}
			proposal := monitoringProfile(repair, "proposal")
			approval := monitoringProfile(repair, "approval")
			execution := monitoringProfile(repair, "execution")
			switch action {
			case "collector-repair-propose":
				if len(execution) != 0 {
					return ErrConflict
				}
				plan, err := parseCollectorQuarantinePlan(Str(body, "plan_json"))
				if err != nil {
					return err
				}
				proposal = Object{"plan_json": Str(body, "plan_json"), "plan_sha256": HashToken(Str(body, "plan_json")), "plan": plan, "requested_by": p.ID, "requested_at": Stamp(t.now), "reason": Str(body, "reason")}
				repair["proposal"], repair["state"] = proposal, "proposed"
				delete(repair, "approval")
			case "collector-repair-approve", "collector-repair-execution", "collector-repair-release":
				if Str(proposal, "plan_sha256") != HashToken(Str(proposal, "plan_json")) || Str(body, "plan_sha256") != Str(proposal, "plan_sha256") || len(proposal) == 0 {
					return ErrConflict
				}
				if _, err := parseCollectorQuarantinePlan(Str(proposal, "plan_json")); err != nil {
					return ErrConflict
				}
				roles := map[string]string{Str(proposal, "requested_by"): "engineer"}
				if action == "collector-repair-approve" {
					if p.ID == Str(proposal, "requested_by") {
						return ErrSeparation
					}
					repair["approval"] = Object{"plan_sha256": Str(proposal, "plan_sha256"), "approved_by": p.ID, "approved_at": Stamp(t.now), "expires_at": Stamp(t.now.Add(time.Hour)), "loss_acceptance": Str(body, "loss_acceptance")}
					repair["changes_possible"] = true
					repair["state"] = "approved"
					if len(execution) != 0 {
						repair["state"] = "execution_reported"
					}
				} else {
					if len(approval) == 0 || Str(approval, "plan_sha256") != Str(proposal, "plan_sha256") || Str(approval, "approved_by") == Str(proposal, "requested_by") || !inventoryHash.MatchString(Str(body, "execution_sha256")) {
						return ErrConflict
					}
					roles[Str(approval, "approved_by")] = "approve"
					if action == "collector-repair-execution" {
						if len(execution) != 0 {
							return ErrConflict
						}
						repair["execution"] = Object{"execution_sha256": Str(body, "execution_sha256"), "reported_by": p.ID, "reported_at": Stamp(t.now), "evidence": Str(body, "execution_evidence"), "verification_status": "operator_report_only"}
						repair["state"] = "execution_reported"
					} else {
						until, err := time.Parse(time.RFC3339Nano, Str(approval, "expires_at"))
						if err != nil || !t.now.Before(until) || len(execution) == 0 || Str(body, "execution_sha256") != Str(execution, "execution_sha256") {
							return ErrConflict
						}
						if p.ID == Str(proposal, "requested_by") || p.ID == Str(execution, "reported_by") {
							return ErrSeparation
						}
						if roles[Str(execution, "reported_by")] != "approve" {
							roles[Str(execution, "reported_by")] = "engineer"
						}
						if err := collectorRepairGeneration(source); err != nil {
							return err
						}
						collectorRepairRelease(source, repair, p, t.now, false)
						repair["release_review"] = Str(body, "release_review")
					}
				}
				if err := t.collectorRepairMembers(ctx, source, roles); err != nil {
					return err
				}
			case "collector-repair-cancel":
				if repair["changes_possible"] == true || len(approval) != 0 || len(execution) != 0 || !inventoryHash.MatchString(Str(body, "no_change_sha256")) {
					return ErrConflict
				}
				if p.ID == Str(repair, "fenced_by") {
					return ErrSeparation
				}
				if err := collectorRepairGeneration(source); err != nil {
					return err
				}
				collectorRepairRelease(source, repair, p, t.now, true)
				repair["no_change_sha256"] = Str(body, "no_change_sha256")
			default:
				return ErrNotFound
			}
		}
	}
	source["collector_repair"] = repair
	if collectorRepairFenced(source) {
		source["state"] = "repair_fenced"
	}
	// Retain each exact proposal/approval/report and the old binding at refresh.
	// This is operational metadata, never the raw spool/configuration contents.
	audit := Object{"actor_id": p.ID, "repair": Clone(repair), "local_operation_status": "not_executed_by_api"}
	if action == "collector-repair-refresh" {
		audit["previous_repair"] = previousRepair
	}
	for _, key := range []string{"reason", "loss_acceptance", "execution_evidence", "release_review"} {
		if note := Str(body, key); note != "" {
			audit["review_note"] = note
			break
		}
	}
	return t.Audit(ctx, p.Name, action, Str(source, "id"), audit)
}

func collectorRepairRelease(source, repair Object, p Principal, now time.Time, cancelled bool) {
	repair["admission_fenced"], repair["state"] = false, "awaiting_source_evidence"
	repair["released_by"], repair["released_at"], repair["cancelled_without_reported_changes"] = p.ID, Stamp(now), cancelled
	repair["baseline_heartbeat_at"], repair["baseline_sample_at"] = Str(source, "last_seen"), Str(source, "last_sample_at")
	source["state"] = "awaiting_events"
}

// Accepted original source clocks must cross both the release time and the
// pre-release baseline. Old replay or future skew cannot prove fresh restart.
func (t *Tx) observeCollectorRepair(ctx context.Context, source Object, heartbeat, sample time.Time) (bool, error) {
	repair := monitoringProfile(source, "collector_repair")
	if collectorRepairFenced(source) || Str(repair, "state") != "awaiting_source_evidence" {
		return false, nil
	}
	released, err := time.Parse(time.RFC3339Nano, Str(repair, "released_at"))
	if err != nil || released.After(t.now) {
		return false, nil
	}
	definition := monitoringProfile(source, "collector_config")
	if Str(monitoringProfile(repair, "binding"), "collector_definition_hash") != Str(definition, "definition_hash") {
		return false, nil
	}
	changed := false
	for _, item := range []struct {
		key, baseline string
		at            time.Time
	}{{"post_release_heartbeat_at", "baseline_heartbeat_at", heartbeat}, {"post_release_sample_at", "baseline_sample_at", sample}} {
		baseline, _ := time.Parse(time.RFC3339Nano, Str(repair, item.baseline))
		previous, _ := time.Parse(time.RFC3339Nano, Str(repair, item.key))
		if !item.at.Before(released) && item.at.After(baseline) && item.at.After(previous) && !item.at.After(t.now) && t.now.Sub(item.at) <= time.Duration(Num(definition, "max_age_seconds"))*time.Second {
			repair[item.key], changed = Stamp(item.at), true
		}
	}
	h, e1 := time.Parse(time.RFC3339Nano, Str(repair, "post_release_heartbeat_at"))
	s, e2 := time.Parse(time.RFC3339Nano, Str(repair, "post_release_sample_at"))
	budget := time.Duration(Num(definition, "max_age_seconds")) * time.Second
	if e1 == nil && e2 == nil && !h.After(t.now) && !s.After(t.now) && t.now.Sub(h) <= budget && t.now.Sub(s) <= budget {
		repair["state"], repair["streams_observed_at"] = "post_release_streams_observed", Stamp(t.now)
		if err := t.Audit(ctx, "collector", "collector.repair_streams_observed", Str(source, "id"), Object{"repair_id": Str(repair, "id"), "heartbeat_at": Stamp(h), "sample_at": Stamp(s), "service_recovery_status": "unverified", "local_queue_status": "unverified"}); err != nil {
			return false, err
		}
		changed = true
	}
	source["collector_repair"] = repair
	return changed, nil
}
