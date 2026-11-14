package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"regexp"
	"strings"
	"time"
)

var sensitiveKeys = regexp.MustCompile(`(?i)(password|secret|token|authorization|community|private.?key)`)

func scrub(o Object) Object {
	out := Object{}
	for k, v := range o {
		if sensitiveKeys.MatchString(k) {
			continue
		}
		switch value := v.(type) {
		case map[string]any:
			out[k] = scrub(Object(value))
		case Object:
			out[k] = scrub(value)
		case []any:
			out[k] = scrubArray(value)
		default:
			out[k] = v
		}
	}
	return out
}
func scrubArray(values []any) []any {
	out := make([]any, len(values))
	for i, v := range values {
		switch value := v.(type) {
		case map[string]any:
			out[i] = scrub(Object(value))
		case Object:
			out[i] = scrub(value)
		case []any:
			out[i] = scrubArray(value)
		default:
			out[i] = value
		}
	}
	return out
}
func reservedNativeCondition(key string) bool {
	return strings.HasPrefix(key, "noc:coverage:") || strings.HasPrefix(key, "noc:metric:") || strings.HasPrefix(key, "noc:metric-gap:")
}
func eventSignalKind(kind string) string {
	if kind == "" {
		return "availability" // Preserve the existing external-event contract.
	}
	return kind
}
func ValidateEvent(e Event, now time.Time) error {
	if e.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema_version")
	}
	if reservedNativeCondition(e.ConditionKey) {
		return fmt.Errorf("invalid reserved condition identity")
	}
	if e.SourceEventID == "" || e.SourceAssetID == "" || e.ConditionKey == "" || e.OccurrenceID == "" || e.Summary == "" {
		return fmt.Errorf("event identity, asset, condition, occurrence and summary are required")
	}
	for _, s := range []string{e.SourceEventID, e.SourceAssetID, e.ConditionKey, e.OccurrenceID, e.Summary} {
		if len(s) > 1024 {
			return fmt.Errorf("event string exceeds 1024 bytes")
		}
	}
	if e.State != "firing" && e.State != "recovered" {
		return fmt.Errorf("state must be firing or recovered")
	}
	if e.Severity != "info" && e.Severity != "warning" && e.Severity != "major" && e.Severity != "critical" {
		return fmt.Errorf("invalid severity")
	}
	if kind := eventSignalKind(e.SignalKind); kind != "availability" && kind != "performance" && kind != "security" {
		return fmt.Errorf("invalid signal_kind; choose availability, performance or security")
	}
	if e.OccurredAt.IsZero() {
		return fmt.Errorf("occurred_at is required")
	}
	if e.StateVersion != nil && *e.StateVersion < 1 {
		return fmt.Errorf("state_version must be positive")
	}
	if len(e.Labels) > 30 {
		return fmt.Errorf("too many labels")
	}
	for k, v := range e.Labels {
		if len(k) > 64 || len(v) > 256 || sensitiveKeys.MatchString(k) {
			return fmt.Errorf("invalid or sensitive label")
		}
	}
	raw, _ := json.Marshal(e)
	if len(raw) > 16384 {
		return fmt.Errorf("event exceeds 16 KiB")
	}
	return nil
}
func (t *Tx) Find(ctx context.Context, table string, fields Object) (Object, error) {
	if !tableOK(table) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		raw, _ := json.Marshal(fields)
		var data []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND data @> $2::jsonb LIMIT 1", t.WS, raw).Scan(&data)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var o Object
		err = json.Unmarshal(data, &o)
		return o, err
	}
	all, err := t.All(ctx, table)
	if err != nil {
		return nil, err
	}
	for _, o := range all {
		matches := true
		for k, v := range fields {
			if fmt.Sprint(o[k]) != fmt.Sprint(v) {
				matches = false
				break
			}
		}
		if matches {
			return o, nil
		}
	}
	return nil, ErrNotFound
}
func (s *Store) Accept(ctx context.Context, ws, connector string, event Event) (Receipt, error) {
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock()
	}
	if err := ValidateEvent(event, now); err != nil {
		return Receipt{}, err
	}
	event.Evidence = scrub(event.Evidence)
	raw, _ := json.Marshal(event)
	hash := HashToken(string(raw))
	var receipt Receipt
	err := s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		connection, err := t.Get(ctx, "connectors", connector)
		if err != nil {
			return err
		}
		if Str(connection, "state") == "disabled" {
			return ErrNotFound
		}
		if t.sql != nil {
			var stored []byte
			err := t.sql.QueryRow(ctx, "SELECT id,payload_hash,status,reason,event,created_at FROM event_receipts WHERE workspace_id=$1 AND connector_id=$2 AND source_event_id=$3", ws, connector, event.SourceEventID).Scan(&receipt.ID, &receipt.Hash, &receipt.Status, &receipt.Reason, &stored, &receipt.Created)
			if err == nil {
				if receipt.Hash != hash {
					return ErrConflict
				}
				receipt.Status = "duplicate"
				return nil
			}
			if err != pgx.ErrNoRows {
				return err
			}
		} else {
			for _, r := range t.mem.Receipts {
				if r.Workspace == ws && r.Connector == connector && r.EventID == event.SourceEventID {
					if r.Hash != hash {
						return ErrConflict
					}
					receipt = r
					receipt.Status = "duplicate"
					return nil
				}
			}
		}
		receipt = Receipt{ID: ID(), Workspace: ws, Connector: connector, EventID: event.SourceEventID, Hash: hash, Status: "accepted", Event: event, Created: t.now}
		job := Job{ID: ID(), Workspace: ws, ReceiptID: receipt.ID, Due: t.now, AcceptedAt: t.now, State: "pending"}
		if event.OccurredAt.After(t.now.Add(2*time.Minute)) || event.OccurredAt.Before(t.now.Add(-90*24*time.Hour)) {
			receipt.Status = "quarantined"
			receipt.Reason = "source clock skew or event beyond replay horizon"
		}
		if t.sql != nil {
			_, err := t.sql.Exec(ctx, "INSERT INTO event_receipts(workspace_id,id,connector_id,source_event_id,payload_hash,event,status,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", ws, receipt.ID, connector, event.SourceEventID, hash, raw, receipt.Status, receipt.Reason)
			if err != nil {
				return err
			}
			if receipt.Status == "accepted" {
				if _, err = t.sql.Exec(ctx, "INSERT INTO jobs(workspace_id,id,receipt_id) VALUES($1,$2,$3)", ws, job.ID, receipt.ID); err != nil {
					return err
				}
				if _, err = t.sql.Exec(ctx, "INSERT INTO job_ready_metadata(workspace_id,job_id,due_at,accepted_at) SELECT $1,$2,$3,created_at FROM event_receipts WHERE workspace_id=$1 AND id=$4", ws, job.ID, t.now, receipt.ID); err != nil {
					return err
				}
			}
		} else {
			t.mem.Receipts[receipt.ID] = receipt
			if receipt.Status == "accepted" {
				t.mem.Jobs[job.ID] = job
			}
		}
		return t.Audit(ctx, "connector:"+connector, "event.received", receipt.ID, Object{"source_event_id": event.SourceEventID, "disposition": receipt.Status})
	})
	return receipt, err
}
func (s *Store) Claim(ctx context.Context, ws, owner string, lease time.Duration) (Job, error) {
	var job Job
	err := s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		if t.sql != nil {
			err := t.sql.QueryRow(ctx, "SELECT id,receipt_id,generation,attempts FROM jobs WHERE workspace_id=$1 AND due_at<=now() AND (state='pending' OR (state='leased' AND lease_until<=now())) ORDER BY due_at,id FOR UPDATE SKIP LOCKED LIMIT 1", ws).Scan(&job.ID, &job.ReceiptID, &job.Generation, &job.Attempts)
			if err != nil {
				return ErrNotFound
			}
			job.Workspace = ws
			job.Owner = owner
			job.Generation++
			job.Attempts++
			job.LeaseUntil = t.now.Add(lease)
			job.State = "leased"
			_, err = t.sql.Exec(ctx, "UPDATE jobs SET state='leased',owner=$3,generation=$4,attempts=attempts+1,lease_until=now()+$5::interval WHERE workspace_id=$1 AND id=$2", ws, job.ID, owner, job.Generation, fmt.Sprintf("%f seconds", lease.Seconds()))
			if err != nil {
				return err
			}
			_, err = t.sql.Exec(ctx, "UPDATE job_ready_metadata SET due_at=$3 WHERE workspace_id=$1 AND job_id=$2", ws, job.ID, job.LeaseUntil)
			return err
		}
		for _, candidate := range t.mem.Jobs {
			if candidate.Workspace == ws && (candidate.State == "pending" || candidate.State == "leased" && !candidate.LeaseUntil.After(t.now)) && !candidate.Due.After(t.now) {
				job = candidate
				break
			}
		}
		if job.ID == "" {
			return ErrNotFound
		}
		job.Owner = owner
		job.Generation++
		job.Attempts++
		job.State = "leased"
		job.LeaseUntil = t.now.Add(lease)
		t.mem.Jobs[job.ID] = job
		return nil
	})
	return job, err
}
func (t *Tx) lease(ctx context.Context, job Job) error {
	if t.sql != nil {
		var ok bool
		err := t.sql.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM jobs WHERE workspace_id=$1 AND id=$2 AND owner=$3 AND generation=$4 AND state='leased' AND lease_until>clock_timestamp())", t.WS, job.ID, job.Owner, job.Generation).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return ErrConflict
		}
		return nil
	}
	current := t.mem.Jobs[job.ID]
	if current.Owner != job.Owner || current.Generation != job.Generation || current.State != "leased" || !current.LeaseUntil.After(t.now) {
		return ErrConflict
	}
	return nil
}
func (s *Store) Process(ctx context.Context, job Job) error {
	return s.With(ctx, job.Workspace, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		if err := t.lease(ctx, job); err != nil {
			return err
		}
		var r Receipt
		if t.sql != nil {
			var raw []byte
			err := t.sql.QueryRow(ctx, "SELECT id,connector_id,event,status FROM event_receipts WHERE workspace_id=$1 AND id=$2", t.WS, job.ReceiptID).Scan(&r.ID, &r.Connector, &raw, &r.Status)
			if err != nil {
				return err
			}
			if err = json.Unmarshal(raw, &r.Event); err != nil {
				return err
			}
		} else {
			r = t.mem.Receipts[job.ReceiptID]
		}
		outcome, reason, err := t.apply(ctx, r)
		if err != nil {
			return err
		}
		if err = t.lease(ctx, job); err != nil {
			return err
		}
		if t.sql != nil {
			_, err = t.sql.Exec(ctx, "UPDATE event_receipts SET status=$3,reason=$4 WHERE workspace_id=$1 AND id=$2", t.WS, r.ID, outcome, reason)
			if err != nil {
				return err
			}
			tag, err := t.sql.Exec(ctx, "UPDATE jobs SET state='done' WHERE workspace_id=$1 AND id=$2 AND owner=$3 AND generation=$4 AND lease_until>clock_timestamp()", t.WS, job.ID, job.Owner, job.Generation)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrConflict
			}
			_, err = t.sql.Exec(ctx, "DELETE FROM job_ready_metadata WHERE workspace_id=$1 AND job_id=$2", t.WS, job.ID)
			return err
		}
		r.Status = outcome
		r.Reason = reason
		t.mem.Receipts[r.ID] = r
		job.State = "done"
		t.mem.Jobs[job.ID] = job
		return nil
	})
}
func (t *Tx) apply(ctx context.Context, r Receipt) (string, string, error) {
	e := r.Event
	signalKind := eventSignalKind(e.SignalKind)
	if reservedNativeCondition(e.ConditionKey) {
		return "quarantined", "reserved native detector identity", nil
	}
	asset, err := t.Find(ctx, "assets", Object{"source_id": e.SourceAssetID, "connector_id": r.Connector})
	if err == ErrNotFound {
		return "quarantined", "unknown asset mapping", nil
	}
	if err != nil {
		return "", "", err
	}
	if e.StateVersion == nil {
		return "quarantined", "source ordering requires reconciliation", nil
	}
	alert, findErr := t.Find(ctx, "alerts", Object{"connector_id": r.Connector, "condition_key": e.ConditionKey, "occurrence_id": e.OccurrenceID})
	expected := int64(0)
	if findErr == nil {
		if Str(alert, "origin") == "coverage" || metricOrigin(alert) {
			return "quarantined", "reserved native detector identity", nil
		}
		if Str(alert, "asset_id") != Str(asset, "id") {
			return "quarantined", "occurrence asset identity mismatch", nil
		}
		if eventSignalKind(Str(alert, "signal_kind")) != signalKind {
			return "quarantined", "occurrence signal kind changed", nil
		}
		expected = Num(alert, "version")
		if Num(alert, "state_version") >= *e.StateVersion {
			return "processed", "older transition preserved without state regression", t.Audit(ctx, "worker", "event.ignored_stale", Str(alert, "id"), Object{"receipt_id": r.ID})
		}
	} else if findErr == ErrNotFound {
		alert = NewObject(t.now, Object{"asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": Str(asset, "site"), "service": Str(asset, "service"), "connector_id": r.Connector, "condition_key": e.ConditionKey, "occurrence_id": e.OccurrenceID, "detection_recording_version": 1, "acknowledged": false, "owner": "", "timeline": []any{}})
	} else {
		return "", "", findErr
	}
	// Preserve first known firing evidence. Never backfill legacy occurrences
	// from a later transition or mistake a recovery for initial detection.
	if e.State == "firing" && Num(alert, "detection_recording_version") == 1 && Str(alert, "detected_at") == "" {
		alert["detected_at"], alert["detection_clock"] = Stamp(e.OccurredAt), "source_event"
	}
	alert["state"] = e.State
	alert["state_version"] = *e.StateVersion
	alert["severity"] = e.Severity
	alert["source_severity"] = e.Severity
	alert["signal_kind"] = signalKind
	alert["summary"] = e.Summary
	alert["observed_at"] = Stamp(e.OccurredAt)
	alert["received_at"] = Stamp(t.now)
	alert["evidence"] = e.Evidence
	alert["routing"] = "active"
	alert["maintenance_id"] = ""
	policies, err := t.All(ctx, "policies")
	if err != nil {
		return "", "", err
	}
	classifyAlert(alert, policies, t.now)
	windows, err := t.All(ctx, "maintenance")
	if err != nil {
		return "", "", err
	}
	for _, window := range windows {
		if signalKind != "security" && maintenanceActive(window, t.now) && Str(window, "asset_id") == Str(asset, "id") {
			alert["routing"] = "maintenance_suppressed"
			alert["maintenance_id"] = Str(window, "id")
		}
	}
	if err = t.Put(ctx, "alerts", alert, expected); err != nil {
		return "", "", err
	}
	// Only availability observations affect component state. Security/performance
	// findings and their clears cannot establish device or service restoration.
	if signalKind == "availability" {
		asset["state"] = map[string]string{"firing": "down", "recovered": "healthy"}[e.State]
		previousObservation, parseErr := time.Parse(time.RFC3339Nano, Str(asset, "last_seen"))
		if parseErr != nil || e.OccurredAt.After(previousObservation) {
			asset["last_seen"] = Stamp(e.OccurredAt)
		}
		existing, err := t.All(ctx, "alerts")
		if err != nil {
			return "", "", err
		}
		for _, other := range existing {
			if Str(other, "asset_id") == Str(asset, "id") && Str(other, "state") == "firing" && Str(other, "origin") != "coverage" && !metricOrigin(other) && eventSignalKind(Str(other, "signal_kind")) == "availability" {
				asset["state"] = "down"
			}
		}
		if err = t.Put(ctx, "assets", asset, Num(asset, "version")); err != nil {
			return "", "", err
		}
	}
	if e.State == "firing" && alert["routing"] == "active" && expected == 0 {
		notice := notificationIntent(t.now, alert)
		if err = t.configureNotice(ctx, notice); err != nil {
			return "", "", err
		}
		if err = t.Put(ctx, "notifications", notice, 0); err != nil {
			return "", "", err
		}
	}
	if err = t.Audit(ctx, "worker", "alert."+e.State, Str(alert, "id"), Object{"receipt_id": r.ID, "occurrence_id": e.OccurrenceID, "source_version": *e.StateVersion, "source_severity": e.Severity, "severity": Str(alert, "severity"), "policy_id": Str(alert, "policy_id"), "policy_definition_hash": Str(alert, "policy_definition_hash")}); err != nil {
		return "", "", err
	}
	return "processed", "", t.Change(ctx, "alerts", Str(alert, "id"), Str(asset, "site"))
}
func maintenanceActive(o Object, now time.Time) bool {
	start, e1 := time.Parse(time.RFC3339Nano, Str(o, "starts_at"))
	end, e2 := time.Parse(time.RFC3339Nano, Str(o, "ends_at"))
	return e1 == nil && e2 == nil && Str(o, "state") == "approved" && !now.Before(start) && now.Before(end)
}
func (s *Store) ReadyWorkspaces(ctx context.Context) ([]string, error) {
	out := []string{}
	if s.Pool != nil {
		rows, err := s.Pool.Query(ctx, "SELECT j.workspace_id FROM job_ready_metadata j JOIN workspaces w ON w.id=j.workspace_id WHERE j.due_at<=now() AND w.state='active' GROUP BY j.workspace_id ORDER BY min(j.due_at) LIMIT 64")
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
	seen := map[string]bool{}
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock()
	}
	for _, j := range s.mem.Jobs {
		if Str(s.mem.Workspaces[j.Workspace], "state") == "active" && j.State != "done" && (j.State != "leased" || !j.LeaseUntil.After(now)) && !seen[j.Workspace] {
			seen[j.Workspace] = true
			out = append(out, j.Workspace)
		}
	}
	return out, nil
}
func (s *Store) Worker(ctx context.Context, onError func(error)) {
	owner := "worker:" + ID()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	offset := 0
	lastSweep := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Since(lastSweep) >= time.Second {
				all, sweepErr := s.OperationalWorkspaces(ctx)
				if sweepErr != nil {
					onError(sweepErr)
				} else {
					for _, ws := range all {
						if sweepErr = s.ReevaluateRouting(ctx, ws); sweepErr != nil && sweepErr != ErrWorkspaceInactive {
							onError(sweepErr)
						}
					}
				}
				lastSweep = time.Now()
			}
			workspaces, err := s.ReadyWorkspaces(ctx)
			if err != nil {
				onError(err)
				continue
			}
			if err = s.Heartbeat(ctx, owner, "event"); err != nil {
				onError(err)
				continue
			}
			for i := 0; i < len(workspaces); i++ {
				ws := workspaces[(i+offset)%len(workspaces)]
				job, err := s.Claim(ctx, ws, owner, 30*time.Second)
				if err == nil {
					if err = s.Process(ctx, job); err != nil && err != ErrWorkspaceInactive {
						onError(err)
					}
				} else if err != ErrWorkspaceInactive && !strings.Contains(err.Error(), ErrNotFound.Error()) {
					onError(err)
				}
			}
			offset++
		}
	}
}
