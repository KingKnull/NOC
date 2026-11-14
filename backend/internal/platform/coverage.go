package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxExpectedChecks = 32

var checkIdentity = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,255}$`)

type ExpectedCheck struct {
	Key           string `json:"key"`
	MaxAgeSeconds int    `json:"max_age_seconds"`
}
type CheckObservation struct {
	SchemaVersion       int        `json:"schema_version"`
	SourceObservationID string     `json:"source_observation_id"`
	SourceAssetID       string     `json:"source_asset_id"`
	CheckKey            string     `json:"check_key"`
	ObservedAt          time.Time  `json:"observed_at"`
	SampledAt           *time.Time `json:"sampled_at,omitempty"`
	Status              string     `json:"status"`
}

func parseChecks(text string) ([]ExpectedCheck, error) {
	var checks []ExpectedCheck
	d := json.NewDecoder(bytes.NewBufferString(text))
	d.DisallowUnknownFields()
	if d.Decode(&checks) != nil || len(checks) < 1 || len(checks) > maxExpectedChecks {
		return nil, fmt.Errorf("invalid expected checks; supply 1–32 check definitions")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid checks JSON")
	}
	seen := map[string]bool{}
	for _, c := range checks {
		if !checkIdentity.MatchString(c.Key) || seen[c.Key] || c.MaxAgeSeconds < 60 || c.MaxAgeSeconds > 86400 {
			return nil, fmt.Errorf("invalid check identity or age; unique keys and 60–86400 seconds are required")
		}
		seen[c.Key] = true
	}
	return checks, nil
}
func monitoringProfile(o Object, key string) Object {
	v, _ := o[key].(map[string]any)
	if v == nil {
		v, _ = o[key].(Object)
	}
	return Object(v)
}
func profileChecks(profile Object) []ExpectedCheck {
	var checks []ExpectedCheck
	_ = json.Unmarshal(Marshal(profile["checks"]), &checks)
	return checks
}

func (t *Tx) configureMonitoring(ctx context.Context, asset Object, p Principal, action string, body Object) error {
	connection, err := t.Get(ctx, "connectors", Str(asset, "connector_id"))
	if err != nil {
		return err
	}
	if Str(connection, "state") == "disabled" || (Str(connection, "site") != "" && Str(connection, "site") != Str(asset, "site")) {
		return ErrConflict
	}
	if action == "monitoring-profile" {
		if required(body, "profile_name", "checks_json", "reason") != nil || len(Str(body, "profile_name")) > 128 || len(Str(body, "reason")) > 4000 {
			return fmt.Errorf("invalid monitoring profile name, checks or reason")
		}
		checks, err := parseChecks(Str(body, "checks_json"))
		if err != nil {
			return err
		}
		policy, err := parseCoverageAlarm(Str(body, "gap_alarm_json"))
		if err != nil {
			return err
		}
		asset["monitoring_profile_candidate"] = Object{"name": Str(body, "profile_name"), "checks": checks, "gap_alarm": policy, "reason": Str(body, "reason"), "requested_by": p.ID, "requested_at": Stamp(t.now)}
	} else {
		profile := monitoringProfile(asset, "monitoring_profile_candidate")
		if len(profile) == 0 {
			return ErrConflict
		}
		if Str(profile, "requested_by") == p.ID {
			return ErrSeparation
		}
		if err = t.validateTemplateCandidate(ctx, asset, profile); err != nil {
			return err
		}
		if err = t.retireCoverage(ctx, Str(asset, "id"), p.Name); err != nil {
			return err
		}
		profile["revision"] = Num(monitoringProfile(asset, "monitoring_profile"), "revision") + 1
		profile["approved_by"], profile["activated_at"] = p.ID, Stamp(t.now)
		profile["definition_hash"] = coveragePolicyHash(profile)
		asset["monitoring_profile"] = profile
		delete(asset, "monitoring_profile_candidate")
		if coveragePolicyEnabled(profile) {
			if err = t.setCoverageDue(ctx, Str(asset, "id"), t.now, false); err != nil {
				return err
			}
		}
	}
	if action != "monitoring-profile" {
		if err := t.scheduleMetricCoverage(ctx, connection, asset); err != nil {
			return err
		}
	}
	kind := "profile_proposed"
	if action != "monitoring-profile" {
		kind = "profile_activated"
	}
	if err = t.recordMonitoringProfile(ctx, asset, p, kind); err != nil {
		return err
	}
	return t.Audit(ctx, p.Name, "asset."+action, Str(asset, "id"), Object{"profile": asset["monitoring_profile"], "candidate": asset["monitoring_profile_candidate"]})
}

func validateObservation(o CheckObservation) error {
	if o.SchemaVersion != 1 || !checkIdentity.MatchString(o.SourceObservationID) || !checkIdentity.MatchString(o.SourceAssetID) || !checkIdentity.MatchString(o.CheckKey) || o.ObservedAt.IsZero() {
		return fmt.Errorf("invalid observation identity/time")
	}
	switch o.Status {
	case "observed":
		if o.SampledAt == nil || o.SampledAt.IsZero() {
			return fmt.Errorf("sampled_at is required for observed checks")
		}
	case "missing", "disabled", "error":
	default:
		return fmt.Errorf("invalid observation status")
	}
	if o.SampledAt != nil && (o.SampledAt.IsZero() || o.SampledAt.After(o.ObservedAt.Add(time.Minute))) {
		return fmt.Errorf("invalid sample clock")
	}
	return nil
}
func (t *Tx) checkEvidence(ctx context.Context, asset string) (map[string]Object, error) {
	out := map[string]Object{}
	record, err := t.Get(ctx, "assets", asset)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	for _, c := range profileChecks(monitoringProfile(record, "monitoring_profile")) {
		keys = append(keys, c.Key)
	}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT check_key,data FROM check_observations WHERE workspace_id=$1 AND asset_id=$2 AND check_key=ANY($3::text[]) ORDER BY check_key", t.WS, asset, keys)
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
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out[key] = o
		}
		return out, rows.Err()
	}
	for _, key := range keys {
		if o := t.mem.CheckObservations[t.WS+":"+asset][key]; o != nil {
			out[key] = Clone(o)
		}
	}
	return out, nil
}

func (t *Tx) reportCheckEvidence(ctx context.Context, assets []Object) (map[string]map[string]Object, error) {
	out := map[string]map[string]Object{}
	ids := []string{}
	for _, asset := range assets {
		id := Str(asset, "id")
		ids = append(ids, id)
		out[id] = map[string]Object{}
	}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT c.asset_id,c.check_key,c.data FROM check_observations c JOIN assets a ON a.workspace_id=c.workspace_id AND a.id=c.asset_id WHERE c.workspace_id=$1 AND c.asset_id=ANY($2::uuid[]) AND EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(a.data->'monitoring_profile'->'checks','[]'::jsonb)) v WHERE v->>'key'=c.check_key) LIMIT $3`, t.WS, ids, reportRowLimit*maxExpectedChecks+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var id, key string
			var raw []byte
			if err = rows.Scan(&id, &key, &raw); err != nil {
				return nil, err
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out[id][key] = o
			count++
			if count > reportRowLimit*maxExpectedChecks {
				return nil, errReportLimit
			}
		}
		return out, rows.Err()
	}
	for _, asset := range assets {
		id := Str(asset, "id")
		for _, c := range profileChecks(monitoringProfile(asset, "monitoring_profile")) {
			if o := t.mem.CheckObservations[t.WS+":"+id][c.Key]; o != nil {
				out[id][c.Key] = Clone(o)
			}
		}
	}
	return out, nil
}

// Receipt, latest projection and UI cursor commit together. Retrying receipt time never refreshes source evidence.
func (s *Store) Observe(ctx context.Context, ws, connector string, o CheckObservation) (Object, error) {
	if err := validateObservation(o); err != nil {
		return nil, err
	}
	var result Object
	err := s.With(ctx, ws, func(t *Tx) error {
		var err error
		result, err = t.observe(ctx, connector, o, "")
		return err
	})
	return result, err
}

// The caller owns the domain transaction. Telegraf uses this after rechecking
// its approved binding, so both coverage clocks and detector changes roll back
// together with connector metadata when any later admission step fails.
func (t *Tx) observe(ctx context.Context, connector string, o CheckObservation, collectorHash string) (Object, error) {
	return t.observeWithProbe(ctx, connector, o, collectorHash, nil)
}

// Probe evidence is constructed only from current-bound Telegraf inputs. The
// public observation schema deliberately cannot supply this internal metadata.
func (t *Tx) observeWithProbe(ctx context.Context, connector string, o CheckObservation, collectorHash string, probe Object) (Object, error) {
	ws := t.WS
	if err := validateObservation(o); err != nil {
		return nil, err
	}
	o.ObservedAt = o.ObservedAt.UTC()
	if o.SampledAt != nil {
		stamp := o.SampledAt.UTC()
		o.SampledAt = &stamp
	}
	hash := HashToken(string(Marshal(o)))
	if probe != nil {
		hash = HashToken(string(Marshal(Object{"observation": o, "diagnostic": probe})))
	}
	var result Object
	err := func() error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		connection, err := t.Get(ctx, "connectors", connector)
		if err != nil {
			return err
		}
		if Str(connection, "state") == "disabled" || collectorRepairFenced(connection) {
			return ErrNotFound
		}
		if collectorHash != "" {
			definition := monitoringProfile(connection, "collector_config")
			if Str(connection, "kind") != "telegraf" || Str(definition, "definition_hash") != collectorHash || collectorDefinitionHash(definition) != collectorHash {
				return ErrConflict
			}
		} else if Str(connection, "kind") == "telegraf" {
			return ErrConflict
		}
		composite := ws + ":" + connector + ":" + o.SourceObservationID
		var previous Object
		if t.sql != nil {
			var raw []byte
			err = t.sql.QueryRow(ctx, "SELECT data FROM observation_receipts WHERE workspace_id=$1 AND connector_id=$2 AND source_observation_id=$3", ws, connector, o.SourceObservationID).Scan(&raw)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if err == nil {
				if err = json.Unmarshal(raw, &previous); err != nil {
					return err
				}
			}
		} else {
			previous = t.mem.ObservationReceipts[composite]
		}
		if previous != nil {
			if Str(previous, "payload_hash") != hash {
				return ErrIdempotency
			}
			result = Clone(previous)
			if Str(result, "disposition") == "accepted" {
				result["disposition"] = "duplicate"
			}
			result = observationReceiptResponse(result)
			return nil
		}
		result = Object{"source_observation_id": o.SourceObservationID, "receipt_id": ID(), "disposition": "accepted", "payload_hash": hash}
		reject := func(code string) { result["disposition"], result["code"] = "rejected", code }
		asset, err := t.Find(ctx, "assets", Object{"connector_id": connector, "source_id": o.SourceAssetID})
		if err != nil && err != ErrNotFound {
			return err
		}
		switch {
		case err == ErrNotFound:
			reject("unmapped_asset")
		case Str(connection, "site") != "" && Str(connection, "site") != Str(asset, "site"):
			reject("site_binding_conflict")
		case o.ObservedAt.After(t.now.Add(time.Minute)):
			reject("source_clock_skew")
		default:
			profile := monitoringProfile(asset, "monitoring_profile")
			expected := false
			for _, c := range profileChecks(profile) {
				if c.Key == o.CheckKey {
					expected = true
				}
			}
			if !expected {
				reject("unexpected_check")
			} else {
				evidence, err := t.checkEvidence(ctx, Str(asset, "id"))
				if err != nil {
					return err
				}
				latest := evidence[o.CheckKey]
				latestAt, _ := time.Parse(time.RFC3339Nano, Str(latest, "observed_at"))
				incoming := Object{}
				_ = json.Unmarshal(Marshal(o), &incoming)
				incoming["received_at"] = Stamp(t.now)
				incoming["connector_id"] = connector
				if probe != nil {
					incoming["diagnostic"] = Clone(probe)
					incoming["receipt_id"] = Str(result, "receipt_id")
				}
				if collectorHash != "" {
					incoming["collector_definition_hash"] = collectorHash
				}
				// Prior-definition clocks cannot block the first evidence under
				// a replacement definition, even with permitted future skew.
				sameDefinition := collectorHash == "" || Str(latest, "collector_definition_hash") == collectorHash
				if latest != nil && sameDefinition && !o.ObservedAt.After(latestAt) {
					result["disposition"] = "stale"
					if o.ObservedAt.Equal(latestAt) && (Str(latest, "status") != o.Status || Str(latest, "sampled_at") != Str(incoming, "sampled_at") || string(Marshal(latest["diagnostic"])) != string(Marshal(incoming["diagnostic"]))) {
						reject("ordering_conflict")
					}
				} else {
					if t.sql != nil {
						_, err = t.sql.Exec(ctx, "INSERT INTO check_observations(workspace_id,asset_id,connector_id,check_key,data) VALUES($1,$2,$3,$4,$5) ON CONFLICT(workspace_id,asset_id,check_key) DO UPDATE SET data=EXCLUDED.data", ws, Str(asset, "id"), connector, o.CheckKey, Marshal(incoming))
						if err != nil {
							return err
						}
					} else {
						if t.mem.CheckObservations == nil {
							t.mem.CheckObservations = map[string]map[string]Object{}
						}
						k := ws + ":" + Str(asset, "id")
						if t.mem.CheckObservations[k] == nil {
							t.mem.CheckObservations[k] = map[string]Object{}
						}
						t.mem.CheckObservations[k][o.CheckKey] = incoming
					}
					if err = t.Change(ctx, "assets", Str(asset, "id"), Str(asset, "site")); err != nil {
						return err
					}
					if err = t.coverageObservation(ctx, asset, incoming, Str(result, "receipt_id")); err != nil {
						return err
					}
				}
			}
		}
		result["observation"] = o
		if probe != nil {
			result["diagnostic"] = Clone(probe)
		}
		if collectorHash != "" {
			result["collector_definition_hash"] = collectorHash
		}
		admitted := t.now.Truncate(time.Microsecond)
		result["received_at"] = Stamp(admitted)
		// Attribute history only after the current source/device/site binding
		// has been validated. Duplicate retries retain this original snapshot.
		if asset != nil && (Str(connection, "site") == Str(asset, "site") || Str(connection, "site") == "") {
			profile := monitoringProfile(asset, "monitoring_profile")
			result["asset_id"], result["site"] = Str(asset, "id"), Str(asset, "site")
			result["profile_revision"], result["profile_definition_hash"] = Num(profile, "revision"), Str(profile, "definition_hash")
			result["template_id"], result["template_revision"] = Str(profile, "template_id"), Num(profile, "template_revision")
			result["expected_check"], result["max_age_seconds"] = false, int64(0)
			for _, check := range profileChecks(profile) {
				if check.Key == o.CheckKey {
					result["expected_check"], result["max_age_seconds"] = true, check.MaxAgeSeconds
				}
			}
		}
		if t.sql != nil {
			_, err = t.sql.Exec(ctx, "INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)", ws, Str(result, "receipt_id"), connector, o.SourceObservationID, hash, Marshal(result), admitted)
			if err != nil {
				return err
			}
		} else {
			if t.mem.ObservationReceipts == nil {
				t.mem.ObservationReceipts = map[string]Object{}
			}
			t.mem.ObservationReceipts[composite] = Clone(result)
		}
		result = observationReceiptResponse(result)
		return nil
	}()
	return result, err
}

func (s *Server) ingestObservations(w http.ResponseWriter, r *http.Request, ws, connector string) {
	var body struct {
		Observations []CheckObservation `json:"observations"`
	}
	if decode(r, &body) != nil || len(body.Observations) < 1 || len(body.Observations) > 100 {
		problem(w, 400, "invalid_request", "Supply 1–100 bounded check observations.")
		return
	}
	seen := map[string]bool{}
	for _, o := range body.Observations {
		if seen[o.SourceObservationID] {
			problem(w, 400, "invalid_request", "Duplicate observation IDs within a batch are not allowed.")
			return
		}
		seen[o.SourceObservationID] = true
	}
	items := []Object{}
	for _, o := range body.Observations {
		if validateObservation(o) != nil {
			items = append(items, Object{"source_observation_id": o.SourceObservationID, "disposition": "rejected", "code": "invalid_observation"})
			continue
		}
		result, err := s.Store.Observe(r.Context(), ws, connector, o)
		if err != nil {
			disposition, code := "retry", "dependency_unavailable"
			if err == ErrWorkspaceInactive {
				code = "workspace_paused"
			}
			if err == ErrIdempotency {
				disposition, code = "rejected", "observation_conflict"
			}
			result = Object{"source_observation_id": o.SourceObservationID, "disposition": disposition, "code": code}
		}
		items = append(items, result)
	}
	respond(w, 202, Object{"items": items})
}

func checkCoverageStatus(profile Object, c ExpectedCheck, sample Object, now time.Time) string {
	activated, _ := time.Parse(time.RFC3339Nano, Str(profile, "activated_at"))
	at, err := time.Parse(time.RFC3339Nano, Str(sample, "observed_at"))
	sampled, sampleErr := time.Parse(time.RFC3339Nano, Str(sample, "sampled_at"))
	switch {
	case sample == nil:
		return "never_observed"
	case Str(profile, "collector_definition_hash") != "" && Str(sample, "collector_definition_hash") == "":
		return "collector_configuration_unverified"
	case Str(profile, "collector_definition_hash") != "" && Str(profile, "collector_definition_hash") != Str(sample, "collector_definition_hash"):
		return "before_collector_configuration"
	case err != nil:
		return "invalid_timestamp"
	case at.After(now.Add(time.Minute)):
		return "clock_skewed"
	case at.Before(activated):
		return "before_profile"
	case now.Sub(at) > time.Duration(c.MaxAgeSeconds)*time.Second:
		return "stale_reconciliation"
	case Str(sample, "status") != "observed":
		return Str(sample, "status")
	case sampleErr != nil:
		return "never_sampled"
	case sampled.After(now.Add(time.Minute)):
		return "clock_skewed"
	case sampled.Before(activated):
		return "before_profile"
	case now.Sub(sampled) > time.Duration(c.MaxAgeSeconds)*time.Second:
		return "stale_sample"
	}
	return "current"
}
func coverageView(asset Object, evidence map[string]Object, now time.Time) Object {
	profile := monitoringProfile(asset, "monitoring_profile")
	out := Object{"as_of": Stamp(now), "profile_name": Str(profile, "name"), "profile_revision": Num(profile, "revision"), "expected_checks": 0, "current_checks": 0, "states": Object{}, "checks": []Object{}, "status": "unprofiled", "definition": "Periodic sample coverage only; observations do not certify device or service health."}
	out["collector_definition_hash"] = Str(profile, "collector_definition_hash")
	checks := profileChecks(profile)
	if len(checks) == 0 {
		return out
	}
	items := []Object{}
	counts := Object{}
	for _, c := range checks {
		sample := evidence[c.Key]
		status := checkCoverageStatus(profile, c, sample, now)
		counts[status] = Num(counts, status) + 1
		if status == "current" {
			out["current_checks"] = Num(out, "current_checks") + 1
		}
		items = append(items, Object{"key": c.Key, "max_age_seconds": c.MaxAgeSeconds, "coverage_state": status, "source_status": Str(sample, "status"), "observed_at": Str(sample, "observed_at"), "sampled_at": Str(sample, "sampled_at"), "received_at": Str(sample, "received_at"), "collector_definition_hash": Str(sample, "collector_definition_hash")})
	}
	out["expected_checks"], out["checks"], out["states"], out["status"] = len(checks), items, counts, "gap"
	if Num(out, "current_checks") == int64(len(checks)) {
		out["status"] = "covered"
	}
	return out
}
func (s *Server) assetCoverage(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		asset, err := t.Get(r.Context(), "assets", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) {
			return ErrNotFound
		}
		evidence, err := t.checkEvidence(r.Context(), Str(asset, "id"))
		if err != nil {
			return err
		}
		result = coverageView(asset, evidence, t.now)
		result["asset_id"] = Str(asset, "id")
		result["gap_alarm_policy"] = coveragePolicy(monitoringProfile(asset, "monitoring_profile"))
		workspace, err := t.Workspace(r.Context())
		if err != nil {
			return err
		}
		result["detection_status"] = "active"
		if !coveragePolicyEnabled(monitoringProfile(asset, "monitoring_profile")) {
			result["detection_status"] = "disabled"
		} else if Str(workspace, "state") != "active" {
			result["detection_status"] = "workspace_paused"
		}
		states, err := t.coverageStates(r.Context(), Str(asset, "id"))
		if err != nil {
			return err
		}
		alarmChecks := []Object{}
		for _, check := range profileChecks(monitoringProfile(asset, "monitoring_profile")) {
			row := Clone(states[check.Key])
			if row == nil {
				row = Object{}
			}
			row["check_key"] = check.Key
			alarmChecks = append(alarmChecks, row)
		}
		result["alarm_checks"] = alarmChecks
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
