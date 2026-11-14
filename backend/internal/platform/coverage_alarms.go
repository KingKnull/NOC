package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"
)

type CoverageAlarmPolicy struct {
	Enabled             bool   `json:"enabled"`
	DelaySeconds        int    `json:"delay_seconds"`
	InitialGraceSeconds int    `json:"initial_grace_seconds"`
	Severity            string `json:"severity"`
}

func parseCoverageAlarm(text string) (CoverageAlarmPolicy, error) {
	if text == "" {
		return CoverageAlarmPolicy{}, nil
	}
	var raw struct {
		Enabled             *bool  `json:"enabled"`
		DelaySeconds        *int   `json:"delay_seconds"`
		InitialGraceSeconds *int   `json:"initial_grace_seconds"`
		Severity            string `json:"severity"`
	}
	decoder := json.NewDecoder(bytes.NewBufferString(text))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&raw) != nil || raw.Enabled == nil {
		return CoverageAlarmPolicy{}, fmt.Errorf("invalid coverage alarm policy")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return CoverageAlarmPolicy{}, fmt.Errorf("invalid coverage alarm policy")
	}
	if !*raw.Enabled {
		return CoverageAlarmPolicy{}, nil
	}
	if raw.DelaySeconds == nil || raw.InitialGraceSeconds == nil || *raw.DelaySeconds < 60 || *raw.DelaySeconds > 86400 || *raw.InitialGraceSeconds < 0 || *raw.InitialGraceSeconds > 86400 || (raw.Severity != "warning" && raw.Severity != "major" && raw.Severity != "critical") {
		return CoverageAlarmPolicy{}, fmt.Errorf("invalid coverage alarm timing/severity; explicit 60–86400s delay, 0–86400s initial grace and warning/major/critical are required")
	}
	return CoverageAlarmPolicy{true, *raw.DelaySeconds, *raw.InitialGraceSeconds, raw.Severity}, nil
}
func coveragePolicy(profile Object) CoverageAlarmPolicy {
	var policy CoverageAlarmPolicy
	_ = json.Unmarshal(Marshal(profile["gap_alarm"]), &policy)
	return policy
}
func coveragePolicyEnabled(profile Object) bool {
	p := coveragePolicy(profile)
	return p.Enabled && p.DelaySeconds >= 60 && p.DelaySeconds <= 86400 && p.InitialGraceSeconds >= 0 && p.InitialGraceSeconds <= 86400 && (p.Severity == "warning" || p.Severity == "major" || p.Severity == "critical") && len(profileChecks(profile)) > 0
}
func coveragePolicyHash(profile Object) string {
	return HashToken(string(Marshal(Object{"checks": profile["checks"], "gap_alarm": profile["gap_alarm"]})))
}

func (t *Tx) coverageStates(ctx context.Context, assetID string) (map[string]Object, error) {
	out := map[string]Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT check_key,data FROM coverage_alarm_state WHERE workspace_id=$1 AND asset_id=$2 ORDER BY check_key LIMIT 33", t.WS, assetID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			var raw []byte
			if err = rows.Scan(&key, &raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out[key] = row
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for key, row := range t.mem.CoverageAlarmState[t.WS+":"+assetID] {
			out[key] = Clone(row)
		}
	}
	if len(out) > 32 {
		return nil, fmt.Errorf("invalid coverage state budget")
	}
	return out, nil
}
func (t *Tx) putCoverageState(ctx context.Context, assetID, key string, row Object) error {
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "INSERT INTO coverage_alarm_state(workspace_id,asset_id,check_key,data) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id,asset_id,check_key) DO UPDATE SET data=EXCLUDED.data", t.WS, assetID, key, Marshal(row))
		return err
	}
	if t.mem.CoverageAlarmState == nil {
		t.mem.CoverageAlarmState = map[string]map[string]Object{}
	}
	id := t.WS + ":" + assetID
	if t.mem.CoverageAlarmState[id] == nil {
		t.mem.CoverageAlarmState[id] = map[string]Object{}
	}
	t.mem.CoverageAlarmState[id][key] = Clone(row)
	return nil
}
func (t *Tx) setCoverageDue(ctx context.Context, assetID string, at time.Time, earlierOnly bool) error {
	if t.sql != nil {
		expression := "EXCLUDED.due_at"
		if earlierOnly {
			expression = "least(coverage_due_metadata.due_at,EXCLUDED.due_at)"
		}
		_, err := t.sql.Exec(ctx, "INSERT INTO coverage_due_metadata(workspace_id,asset_id,due_at) VALUES($1,$2,$3) ON CONFLICT(workspace_id,asset_id) DO UPDATE SET due_at="+expression, t.WS, assetID, at)
		return err
	}
	if t.mem.CoverageDue == nil {
		t.mem.CoverageDue = map[string]map[string]string{}
	}
	if t.mem.CoverageDue[t.WS] == nil {
		t.mem.CoverageDue[t.WS] = map[string]string{}
	}
	previous, _ := time.Parse(time.RFC3339Nano, t.mem.CoverageDue[t.WS][assetID])
	if !earlierOnly || previous.IsZero() || at.Before(previous) {
		t.mem.CoverageDue[t.WS][assetID] = Stamp(at)
	}
	return nil
}
func (t *Tx) removeCoverageDue(ctx context.Context, assetID string) error {
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "DELETE FROM coverage_due_metadata WHERE workspace_id=$1 AND asset_id=$2", t.WS, assetID)
		return err
	}
	delete(t.mem.CoverageDue[t.WS], assetID)
	return nil
}

func (t *Tx) recoverCoverageAlert(ctx context.Context, state Object, actor, reason string) error {
	id := Str(state, "alert_id")
	if id == "" {
		return nil
	}
	alert, err := t.Get(ctx, "alerts", id)
	if err != nil {
		return err
	}
	if Str(alert, "origin") != "coverage" {
		return ErrConflict
	}
	if Str(alert, "state") == "firing" {
		expected := Num(alert, "version")
		alert["state"], alert["state_version"], alert["recovered_at"], alert["observed_at"], alert["recovery_reason"] = "recovered", Num(alert, "state_version")+1, Stamp(t.now), Stamp(t.now), reason
		if err = t.Put(ctx, "alerts", alert, expected); err != nil {
			return err
		}
		if err = t.Audit(ctx, actor, "coverage.recovered", id, Object{"reason": reason, "check_key": alert["check_key"], "profile_revision": alert["coverage_profile_revision"]}); err != nil {
			return err
		}
		if err = t.Change(ctx, "alerts", id, Str(alert, "site")); err != nil {
			return err
		}
	}
	state["last_alert_id"] = id
	delete(state, "alert_id")
	delete(state, "gap_since")
	return nil
}

// Replacing an approved profile retires the old detector cycle, not a device outage.
func (t *Tx) retireCoverage(ctx context.Context, assetID, actor string) error {
	states, err := t.coverageStates(ctx, assetID)
	if err != nil {
		return err
	}
	asset, err := t.Get(ctx, "assets", assetID)
	if err != nil {
		return err
	}
	keys := []string{}
	for key := range states {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		state := states[key]
		previous := Clone(state)
		if err = t.recoverCoverageAlert(ctx, state, actor, "profile_retired"); err != nil {
			return err
		}
		if err = t.recordMonitoringState(ctx, asset, key, previous, state, actor, "profile_retired", true); err != nil {
			return err
		}
	}
	if t.sql != nil {
		if _, err = t.sql.Exec(ctx, "DELETE FROM coverage_alarm_state WHERE workspace_id=$1 AND asset_id=$2", t.WS, assetID); err != nil {
			return err
		}
	} else {
		delete(t.mem.CoverageAlarmState, t.WS+":"+assetID)
	}
	return t.removeCoverageDue(ctx, assetID)
}
func (t *Tx) coverageObservation(ctx context.Context, asset, incoming Object, receiptID string) error {
	profile := monitoringProfile(asset, "monitoring_profile")
	if !coveragePolicyEnabled(profile) {
		return nil
	}
	key := Str(incoming, "check_key")
	current := false
	for _, check := range profileChecks(profile) {
		if check.Key == key {
			current = checkCoverageStatus(profile, check, incoming, t.now) == "current"
		}
	}
	if current {
		states, err := t.coverageStates(ctx, Str(asset, "id"))
		if err != nil {
			return err
		}
		if state := states[key]; state != nil {
			previous := Clone(state)
			// Preserve recovery even when good and bad evidence arrive between
			// scans. Receipt, alert transition and continuity reset commit together.
			if err = t.recoverCoverageAlert(ctx, state, "coverage-observation", "recent_check_evidence"); err != nil {
				return err
			}
			delete(state, "gap_since")
			delete(state, "eligible_at")
			state["continuity_reset_at"], state["last_good_observed_at"] = Stamp(t.now), incoming["observed_at"]
			state["coverage_state"] = "current"
			state["last_good_sampled_at"], state["last_good_receipt_id"] = incoming["sampled_at"], receiptID
			if err = t.recordMonitoringState(ctx, asset, key, previous, state, "coverage-observation", "recent_check_evidence", false); err != nil {
				return err
			}
			if err = t.putCoverageState(ctx, Str(asset, "id"), key, state); err != nil {
				return err
			}
		}
	}
	return t.setCoverageDue(ctx, Str(asset, "id"), t.now, true)
}

func (t *Tx) fireCoverageAlert(ctx context.Context, asset, profile, check, state Object, windows, policies []Object) error {
	policy := coveragePolicy(profile)
	key := Str(check, "key")
	alert := NewObject(t.now, Object{"asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": Str(asset, "site"), "service": Str(asset, "service"), "connector_id": Str(asset, "connector_id"), "condition_key": "noc:coverage:" + key, "occurrence_id": "noc:coverage:" + ID(), "check_key": key, "origin": "coverage", "state": "firing", "state_version": 1, "severity": policy.Severity, "source_severity": policy.Severity, "acknowledged": false, "owner": "", "detected_at": Stamp(t.now), "detection_clock": "local_evaluation", "observed_at": Stamp(t.now), "received_at": Stamp(t.now), "summary": "Monitoring coverage gap: " + Str(asset, "name") + " / " + key, "coverage_profile_revision": Num(profile, "revision"), "coverage_policy_hash": coveragePolicyHash(profile), "gap_since": state["gap_since"], "coverage_state": check["coverage_state"], "routing": "active", "timeline": []any{}, "evidence": Object{"meaning": "Recent check evidence is unavailable; this does not prove a device outage.", "check_key": key, "source_status": check["source_status"], "sampled_at": check["sampled_at"], "reconciled_at": check["observed_at"], "evaluated_at": Stamp(t.now), "gap_since": state["gap_since"], "profile_revision": Num(profile, "revision")}})
	classifyAlert(alert, policies, t.now)
	for _, window := range windows {
		if Str(window, "asset_id") == Str(asset, "id") && maintenanceActive(window, t.now) {
			alert["routing"], alert["maintenance_id"] = "maintenance_suppressed", Str(window, "id")
			break
		}
	}
	if err := t.Put(ctx, "alerts", alert, 0); err != nil {
		return err
	}
	state["alert_id"] = Str(alert, "id")
	if Str(alert, "routing") == "active" {
		notice := notificationIntent(t.now, alert)
		if err := t.configureNotice(ctx, notice); err != nil {
			return err
		}
		if err := t.Put(ctx, "notifications", notice, 0); err != nil {
			return err
		}
		if err := t.Change(ctx, "notifications", Str(notice, "id"), Str(asset, "site")); err != nil {
			return err
		}
	}
	if err := t.Audit(ctx, "coverage-worker", "coverage.firing", Str(alert, "id"), Object{"asset_id": asset["id"], "check_key": key, "profile_revision": profile["revision"], "policy_hash": coveragePolicyHash(profile), "gap_since": state["gap_since"], "coverage_state": check["coverage_state"]}); err != nil {
		return err
	}
	return t.Change(ctx, "alerts", Str(alert, "id"), Str(asset, "site"))
}
func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (s *Store) EvaluateCoverage(ctx context.Context, ws string, limit int) (int, error) {
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	processed := 0
	err := s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		assets := []Object{}
		if t.sql != nil {
			rows, err := t.sql.Query(ctx, "SELECT a.data FROM coverage_due_metadata d JOIN assets a ON a.workspace_id=d.workspace_id AND a.id=d.asset_id WHERE d.workspace_id=$1 AND d.due_at<=$2 ORDER BY d.due_at,d.asset_id LIMIT $3", ws, t.now, limit)
			if err != nil {
				return err
			}
			for rows.Next() {
				var raw []byte
				if err = rows.Scan(&raw); err != nil {
					rows.Close()
					return err
				}
				var asset Object
				if err = json.Unmarshal(raw, &asset); err != nil {
					rows.Close()
					return err
				}
				assets = append(assets, asset)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		} else {
			type due struct {
				id string
				at time.Time
			}
			ready := []due{}
			for id, text := range t.mem.CoverageDue[ws] {
				at, err := time.Parse(time.RFC3339Nano, text)
				if err == nil && !at.After(t.now) {
					ready = append(ready, due{id, at})
				}
			}
			sort.Slice(ready, func(i, j int) bool {
				if ready[i].at.Equal(ready[j].at) {
					return ready[i].id < ready[j].id
				}
				return ready[i].at.Before(ready[j].at)
			})
			if len(ready) > limit {
				ready = ready[:limit]
			}
			for _, row := range ready {
				asset, err := t.Get(ctx, "assets", row.id)
				if err != nil {
					return err
				}
				assets = append(assets, asset)
			}
		}
		if len(assets) == 0 {
			return nil
		}
		evidence, err := t.reportCheckEvidence(ctx, assets)
		if err != nil {
			return err
		}
		windows, err := t.All(ctx, "maintenance")
		if err != nil {
			return err
		}
		policies, err := t.All(ctx, "policies")
		if err != nil {
			return err
		}
		workspace, err := t.Workspace(ctx)
		if err != nil {
			return err
		}
		resumed, _ := time.Parse(time.RFC3339Nano, Str(workspace, "updated_at"))
		for _, asset := range assets {
			id := Str(asset, "id")
			metricNext, metricEnabled, err := t.evaluateMetricCoverageForAsset(ctx, asset)
			if err != nil {
				return err
			}
			profile := monitoringProfile(asset, "monitoring_profile")
			if !coveragePolicyEnabled(profile) {
				if err = t.retireCoverage(ctx, id, "coverage-worker"); err != nil {
					return err
				}
				if metricEnabled {
					if err := t.setCoverageDue(ctx, id, metricNext, false); err != nil {
						return err
					}
				}
				processed++
				continue
			}
			connection, err := t.Get(ctx, "connectors", Str(asset, "connector_id"))
			if err != nil {
				return err
			}
			if Str(connection, "site") != "" && Str(connection, "site") != Str(asset, "site") {
				return ErrConflict
			}
			view := coverageView(asset, evidence[id], t.now)
			states, err := t.coverageStates(ctx, id)
			if err != nil {
				return err
			}
			policy := coveragePolicy(profile)
			activated, _ := time.Parse(time.RFC3339Nano, Str(profile, "activated_at"))
			next := t.now.Add(time.Minute)
			for _, check := range view["checks"].([]Object) {
				key := Str(check, "key")
				state := states[key]
				previous := Object{}
				if state != nil {
					previous = Clone(state)
				}
				reason := "scheduled_evaluation"
				if state == nil {
					state = Object{"profile_revision": Num(profile, "revision")}
				}
				if Num(state, "profile_revision") != Num(profile, "revision") {
					return ErrConflict
				}
				previousEval, _ := time.Parse(time.RFC3339Nano, Str(state, "last_evaluated_at"))
				if previousEval.Before(resumed) && Str(state, "alert_id") == "" {
					if Str(state, "gap_since") != "" {
						reason = "workspace_resumed"
					}
					delete(state, "gap_since")
				}
				status := Str(check, "coverage_state")
				if Str(connection, "state") == "disabled" {
					status = "connector_disabled"
					check["coverage_state"] = status
				}
				if status == "current" {
					if err = t.recoverCoverageAlert(ctx, state, "coverage-worker", "recent_check_evidence"); err != nil {
						return err
					}
					delete(state, "gap_since")
					delete(state, "eligible_at")
					budget := time.Duration(Num(check, "max_age_seconds")) * time.Second
					for _, field := range []string{"observed_at", "sampled_at"} {
						at, _ := time.Parse(time.RFC3339Nano, Str(check, field))
						next = minTime(next, at.Add(budget).Add(time.Millisecond))
					}
				} else {
					since, parseErr := time.Parse(time.RFC3339Nano, Str(state, "gap_since"))
					if parseErr != nil {
						since = t.now
						state["gap_since"] = Stamp(since)
					}
					eligible := since.Add(time.Duration(policy.DelaySeconds) * time.Second)
					grace := activated.Add(time.Duration(policy.InitialGraceSeconds) * time.Second)
					if grace.After(eligible) {
						eligible = grace
					}
					state["eligible_at"] = Stamp(eligible)
					if Str(state, "alert_id") == "" {
						if !t.now.Before(eligible) {
							if err = t.fireCoverageAlert(ctx, asset, profile, check, state, windows, policies); err != nil {
								return err
							}
						} else {
							next = minTime(next, eligible)
						}
					}
				}
				state["coverage_state"], state["last_evaluated_at"] = status, Stamp(t.now)
				if err = t.recordMonitoringState(ctx, asset, key, previous, state, "coverage-worker", reason, false); err != nil {
					return err
				}
				if err = t.putCoverageState(ctx, id, key, state); err != nil {
					return err
				}
			}
			if metricEnabled {
				next = minTime(next, metricNext)
			}
			if !next.After(t.now) {
				next = t.now.Add(time.Millisecond)
			}
			if err = t.setCoverageDue(ctx, id, next, false); err != nil {
				return err
			}
			processed++
			if err = t.Change(ctx, "coverage", id, Str(asset, "site")); err != nil {
				return err
			}
		}
		return nil
	})
	return processed, err
}
func (s *Store) ReadyCoverageWorkspaces(ctx context.Context) ([]string, error) {
	out := []string{}
	if s.Pool != nil {
		rows, err := s.Pool.Query(ctx, "SELECT d.workspace_id FROM coverage_due_metadata d JOIN workspaces w ON w.id=d.workspace_id WHERE d.due_at<=now() AND w.state='active' GROUP BY d.workspace_id ORDER BY min(d.due_at),d.workspace_id LIMIT 64")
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
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock()
	}
	for ws, rows := range s.mem.CoverageDue {
		if Str(s.mem.Workspaces[ws], "state") != "active" {
			continue
		}
		for _, text := range rows {
			at, err := time.Parse(time.RFC3339Nano, text)
			if err == nil && !at.After(now) {
				out = append(out, ws)
				break
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
func (s *Store) CoverageWorker(ctx context.Context, onError func(error)) {
	owner := "coverage-worker:" + ID()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	lastHeartbeat := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			workspaces, err := s.ReadyCoverageWorkspaces(ctx)
			if err != nil {
				onError(err)
				continue
			}
			successful := true
			for _, ws := range workspaces {
				if _, err = s.EvaluateCoverage(ctx, ws, 25); err != nil && err != ErrWorkspaceInactive {
					onError(err)
					successful = false
				}
			}
			if successful && time.Since(lastHeartbeat) >= time.Second {
				if err = s.Heartbeat(ctx, owner, "coverage"); err != nil {
					onError(err)
				} else {
					lastHeartbeat = time.Now()
				}
			}
		}
	}
}
