package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

var monitoringKinds = map[string][]string{
	"": {}, "profile": {"profile_proposed", "profile_activated"}, "detector": {"detector_transition", "detector_baseline", "detector_retired"},
	"profile_proposed": {"profile_proposed"}, "profile_activated": {"profile_activated"}, "detector_transition": {"detector_transition"}, "detector_baseline": {"detector_baseline"}, "detector_retired": {"detector_retired"},
}

// Positive snapshots keep source identities, qualification narratives and
// arbitrary configuration bodies out of monitoring read surfaces.
func monitoringProfileSummary(profile Object) Object {
	return Object{"name": Str(profile, "name"), "revision": Num(profile, "revision"), "definition_hash": coveragePolicyHash(profile), "checks": profileChecks(profile), "gap_alarm": coveragePolicy(profile),
		"requested_by": Str(profile, "requested_by"), "approved_by": Str(profile, "approved_by"), "requested_at": Str(profile, "requested_at"), "activated_at": Str(profile, "activated_at"),
		"template_id": Str(profile, "template_id"), "template_revision": Num(profile, "template_revision"), "template_definition_hash": Str(profile, "template_definition_hash")}
}
func monitoringStateSummary(state Object) Object {
	status := "not_observed"
	if len(state) > 0 {
		status = "clear"
		if Str(state, "gap_since") != "" {
			status = "pending"
		}
		if Str(state, "alert_id") != "" {
			status = "firing"
		}
	}
	return Object{"detector_state": status, "coverage_state": Str(state, "coverage_state"), "gap_since": Str(state, "gap_since"), "eligible_at": Str(state, "eligible_at"), "alert_id": Str(state, "alert_id"), "profile_revision": Num(state, "profile_revision")}
}
func (t *Tx) appendMonitoring(ctx context.Context, asset Object, kind, actor string, data Object) error {
	entry := Clone(data)
	entry["id"], entry["asset_id"], entry["connector_id"], entry["site"], entry["entry_kind"], entry["actor"], entry["recorded_at"] = ID(), Str(asset, "id"), Str(asset, "connector_id"), Str(asset, "site"), kind, actor, Stamp(t.now.UTC().Truncate(time.Microsecond))
	if t.sql != nil {
		var sequence int64
		err := t.sql.QueryRow(ctx, "INSERT INTO monitoring_entry_sequences(workspace_id,asset_id,last_sequence) VALUES($1,$2,1) ON CONFLICT(workspace_id,asset_id) DO UPDATE SET last_sequence=monitoring_entry_sequences.last_sequence+1 RETURNING last_sequence", t.WS, Str(asset, "id")).Scan(&sequence)
		if err != nil {
			return err
		}
		entry["sequence"] = sequence
		_, err = t.sql.Exec(ctx, "INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES($1,$2,$3,$4,$5,$6)", t.WS, Str(asset, "id"), Str(entry, "id"), sequence, t.now.UTC().Truncate(time.Microsecond), Marshal(entry))
		return err
	}
	if t.mem.MonitoringEntries == nil {
		t.mem.MonitoringEntries = map[string][]Object{}
	}
	if t.mem.MonitoringSequences == nil {
		t.mem.MonitoringSequences = map[string]int64{}
	}
	key := t.WS + ":" + Str(asset, "id")
	sequence := t.mem.MonitoringSequences[key] + 1
	t.mem.MonitoringSequences[key] = sequence
	entry["sequence"] = sequence
	t.mem.MonitoringEntries[key] = append(t.mem.MonitoringEntries[key], entry)
	return nil
}
func (t *Tx) recordMonitoringProfile(ctx context.Context, asset Object, p Principal, kind string) error {
	field := "monitoring_profile_candidate"
	if kind == "profile_activated" {
		field = "monitoring_profile"
	}
	return t.appendMonitoring(ctx, asset, kind, p.Name, Object{"actor_id": p.ID, "asset_version": Num(asset, "version") + 1, "profile": monitoringProfileSummary(monitoringProfile(asset, field))})
}
func (t *Tx) recordMonitoringState(ctx context.Context, asset Object, key string, before, after Object, actor, reason string, retired bool) error {
	previous, next := monitoringStateSummary(before), monitoringStateSummary(after)
	kind := "detector_transition"
	if retired {
		kind = "detector_retired"
		next["detector_state"] = "retired"
	} else if string(Marshal(previous)) == string(Marshal(next)) {
		if before["timeline_recorded"] == true {
			after["timeline_recorded"] = true
			return nil
		}
		kind = "detector_baseline"
	}
	alertID := Str(next, "alert_id")
	if alertID == "" {
		alertID = Str(previous, "alert_id")
	}
	data := Object{"check_key": key, "reason": reason, "before": previous, "after": next, "alert_id": alertID, "profile": monitoringProfileSummary(monitoringProfile(asset, "monitoring_profile")), "evaluated_at": Str(after, "last_evaluated_at"), "continuity_reset_at": Str(after, "continuity_reset_at")}
	if reason == "recent_check_evidence" {
		data["receipt_id"], data["sampled_at"], data["observed_at"] = Str(after, "last_good_receipt_id"), Str(after, "last_good_sampled_at"), Str(after, "last_good_observed_at")
	}
	if Str(next, "detector_state") == "firing" && Str(previous, "detector_state") != "firing" && alertID != "" {
		alert, err := t.Get(ctx, "alerts", alertID)
		if err != nil {
			return err
		}
		data["routing_at_firing"], data["maintenance_id_at_firing"] = Str(alert, "routing"), Str(alert, "maintenance_id")
	}
	err := t.appendMonitoring(ctx, asset, kind, actor, data)
	if err == nil {
		after["timeline_recorded"] = true
	}
	return err
}
func monitoringEntryItem(entry Object) Object {
	out := Object{}
	for _, key := range []string{"id", "sequence", "asset_id", "site", "entry_kind", "recorded_at", "actor", "actor_id", "asset_version", "check_key", "reason", "before", "after", "alert_id", "profile", "evaluated_at", "continuity_reset_at", "receipt_id", "sampled_at", "observed_at", "routing_at_firing", "maintenance_id_at_firing"} {
		if v, ok := entry[key]; ok {
			out[key] = v
		}
	}
	// Rebuild nested fields rather than trusting retained rows to stay narrow.
	if profile := monitoringProfile(entry, "profile"); len(profile) > 0 {
		p := Object{}
		for _, key := range []string{"name", "revision", "definition_hash", "checks", "gap_alarm", "requested_by", "approved_by", "requested_at", "activated_at", "template_id", "template_revision", "template_definition_hash"} {
			if v, ok := profile[key]; ok {
				p[key] = v
			}
		}
		p["checks"], p["gap_alarm"] = profileChecks(profile), coveragePolicy(profile)
		out["profile"] = p
	}
	for _, key := range []string{"before", "after"} {
		if state := monitoringProfile(entry, key); len(state) > 0 {
			p := Object{}
			for _, field := range []string{"detector_state", "coverage_state", "gap_since", "eligible_at", "alert_id", "profile_revision"} {
				if v, ok := state[field]; ok {
					p[field] = v
				}
			}
			out[key] = p
		}
	}
	return out
}
func (t *Tx) monitoringTimelinePage(ctx context.Context, asset string, m Membership, cursor, check, kind string, limit int) (Object, error) {
	entries := []Object{}
	kinds := monitoringKinds[kind]
	if kinds == nil {
		kinds = []string{}
	}
	sites := m.Sites
	if sites == nil {
		sites = []string{}
	}
	anchor := int64(0)
	if t.sql != nil {
		if cursor != "" {
			err := t.sql.QueryRow(ctx, `SELECT sequence FROM monitoring_entries WHERE workspace_id=$1 AND asset_id=$2 AND id=$3 AND ($4='' OR data->>'check_key'=$4) AND (cardinality($5::text[])=0 OR data->>'entry_kind'=ANY($5::text[])) AND (cardinality($6::text[])=0 OR data->>'site'=ANY($6::text[]))`, t.WS, asset, cursor, check, kinds, sites).Scan(&anchor)
			if err == pgx.ErrNoRows {
				return nil, errHistoryCursor
			}
			if err != nil {
				return nil, err
			}
		}
		rows, err := t.sql.Query(ctx, `SELECT data FROM monitoring_entries WHERE workspace_id=$1 AND asset_id=$2 AND ($3::bigint=0 OR sequence<$3) AND ($4='' OR data->>'check_key'=$4) AND (cardinality($5::text[])=0 OR data->>'entry_kind'=ANY($5::text[])) AND (cardinality($6::text[])=0 OR data->>'site'=ANY($6::text[])) ORDER BY sequence DESC LIMIT $7`, t.WS, asset, anchor, check, kinds, sites, limit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			entries = append(entries, row)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.MonitoringEntries[t.WS+":"+asset] {
			if !visible(m, row) || check != "" && Str(row, "check_key") != check {
				continue
			}
			matches := len(kinds) == 0
			for _, k := range kinds {
				if Str(row, "entry_kind") == k {
					matches = true
				}
			}
			if matches {
				entries = append(entries, Clone(row))
			}
		}
		sort.Slice(entries, func(i, j int) bool { return Num(entries[i], "sequence") > Num(entries[j], "sequence") })
		if cursor != "" {
			position := -1
			for i, row := range entries {
				if Str(row, "id") == cursor {
					position = i
					break
				}
			}
			if position < 0 {
				return nil, errHistoryCursor
			}
			entries = entries[position+1:]
		}
	}
	next := ""
	if len(entries) > limit {
		entries = entries[:limit]
		next = Str(entries[len(entries)-1], "id")
	}
	items := []Object{}
	for _, row := range entries {
		items = append(items, monitoringEntryItem(row))
	}
	return Object{"asset_id": asset, "as_of": Stamp(t.now), "items": items, "next_cursor": next, "definition": "Retained profile changes and detector evaluations in per-device commit sequence. Baselines observe existing state; earlier history is not reconstructed. Coverage is sample evidence, not device/service availability."}, nil
}
func (s *Server) assetMonitoringTimeline(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	cursor, check, kind := r.URL.Query().Get("cursor"), r.URL.Query().Get("check_key"), r.URL.Query().Get("entry_kind")
	limit := 25
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "Timeline limit must be 1–100.")
			return
		}
		limit = n
	}
	_, validKind := monitoringKinds[kind]
	if !validKind || cursor != "" && !validID.MatchString(cursor) || check != "" && !checkIdentity.MatchString(check) {
		problem(w, 400, "invalid_request", "Invalid monitoring timeline filter or cursor.")
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		asset, err := t.Get(r.Context(), "assets", r.PathValue("id"))
		if err != nil || !visible(m, asset) {
			return ErrNotFound
		}
		out, err = t.monitoringTimelinePage(r.Context(), Str(asset, "id"), m, cursor, check, kind, limit)
		return err
	})
	if err != nil {
		if errors.Is(err, errHistoryCursor) {
			problem(w, 400, "invalid_cursor", "Timeline cursor is unavailable in this device/check/type/site scope.")
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
