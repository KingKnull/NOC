// TEL-024 M1: Zeek sensor governance and per-run loss accounting (ADR-045).
//
// The offline pilot already produced allowlisted metadata through an accepted
// `zeek` log source. This file adds the two governed surfaces the pilot could
// not provide:
//
//	/zeek/sensors  deliberately enrolled sensors with an immutable reviewed
//	               script set and declared visibility paths, retired
//	               explicitly and never deleted;
//	/zeek/runs     immutable per-analysis-run receipts: exact capture window,
//	               engine and script-set identity, and measured-or-unknown
//	               packet loss with capture lag.
//
// A receipt never reports loss it did not measure, coverage never claims
// complete visibility, and sessions are named only through a namespaced key
// because a Zeek UID is unique to one run.
package platform

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/zeekintel"
)

const (
	zeekSensorLimit = 20
	zeekRunLimit    = 5000
	zeekReadLimit   = 100
)

func zeekFailure(w http.ResponseWriter, err error) {
	if err == zeekintel.ErrInput || err == errSNMPInput {
		problem(w, 400, "invalid_zeek_sensor_evidence", "The submitted Zeek sensor evidence is not an interpretable bounded shape.")
		return
	}
	snmpFailure(w, err)
}

func (s *Server) registerZeekRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/sensors", s.zeekSensors)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/sensors", s.zeekSensorCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/sensors/{id}", s.zeekSensorGet)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/sensors/{id}/retire", s.zeekSensorRetire)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/sensors/{id}/coverage", s.zeekSensorCoverage)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/runs", s.zeekRuns)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/runs", s.zeekRunCreate)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/runs/{id}", s.zeekRunGet)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/session-keys", s.zeekSessionKey)
}

// zeekSensorPublic adds coverage computed from the sensor's own receipts. A
// sensor with no receipt is reported as having no coverage rather than as
// healthy.
func zeekSensorPublic(sensor Object, receipts []zeekintel.RunProposal, now time.Time) Object {
	public := Clone(sensor)
	coverage := zeekintel.Summarise(Str(sensor, "sensor_key"), receipts, now, time.Hour)
	public["runs"] = coverage.Runs
	public["measured_runs"] = coverage.MeasuredRuns
	public["unknown_loss_runs"] = coverage.UnknownRuns
	public["latest_window_to"] = coverage.LatestWindowTo
	public["stale"] = coverage.Runs > 0 && coverage.Stale
	if coverage.Runs == 0 {
		public["coverage"] = "no_receipts"
	}
	return public
}

func (s *Server) zeekSensors(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	state := r.URL.Query().Get("state")
	if state != "" && state != "enrolled" && state != "retired" {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		sensors, err := t.discoveryRows(r.Context(), "zeek_sensors")
		if err != nil {
			return err
		}
		receipts, err := t.zeekReceipts(r.Context())
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, sensor := range sensors {
			if state != "" && Str(sensor, "state") != state {
				continue
			}
			filtered = append(filtered, sensor)
		}
		sort.Slice(filtered, func(i, j int) bool { return Str(filtered[i], "name") < Str(filtered[j], "name") })
		items := []Object{}
		for _, sensor := range filtered {
			if len(items) == zeekReadLimit {
				break
			}
			items = append(items, zeekSensorPublic(sensor, receipts, t.now))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": zeekReadLimit,
			"limitations": "Sensor enrollment and receipts are evidence of one vantage point. no_receipts and stale sensors have unknown coverage; unobserved traffic is not absent traffic."}
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) zeekSensorGet(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	id := r.PathValue("id")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		sensor, err := t.discoveryGet(r.Context(), "zeek_sensors", id)
		if err != nil {
			return err
		}
		receipts, err := t.zeekReceipts(r.Context())
		if err != nil {
			return err
		}
		out = zeekSensorPublic(sensor, receipts, t.now)
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) zeekSensorCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body zeekintel.SensorProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		sensors, err := t.discoveryRows(r.Context(), "zeek_sensors")
		if err != nil {
			return err
		}
		receipts, err := t.zeekReceipts(r.Context())
		if err != nil {
			return err
		}
		if found {
			sensor, err := t.discoveryGet(r.Context(), "zeek_sensors", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, sensor, "engineer"); err != nil {
				return err
			}
			result = zeekSensorPublic(sensor, receipts, t.now)
			return nil
		}
		if len(sensors) >= zeekSensorLimit {
			return errSNMPBudget
		}
		for _, sensor := range sensors {
			// One key is one enrollment: a retired key is never reused.
			if Str(sensor, "sensor_key") == body.SensorKey {
				return zeekintel.ErrInput
			}
		}
		scripts := make([]any, 0, len(body.Scripts))
		for _, script := range body.Scripts {
			scripts = append(scripts, Object{"name": script.Name, "version": script.Version, "sha256": script.SHA256})
		}
		paths := make([]any, 0, len(body.Paths))
		for _, path := range body.Paths {
			paths = append(paths, path)
		}
		sensor := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "zeek_sensor",
			"sensor_key": body.SensorKey, "name": body.Name, "site": body.Site,
			"deployment": body.Deployment, "engine_version": body.EngineVersion, "mode": body.Mode,
			"scripts": scripts, "script_hash": zeekintel.ScriptHash(body.Scripts),
			"paths": paths, "state": "enrolled", "reason": body.Reason, "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "zeek_sensors", sensor, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "zeek_sensor.enrolled", Str(sensor, "id"), Object{"sensor_key": body.SensorKey, "deployment": body.Deployment, "engine_version": body.EngineVersion, "script_hash": Str(sensor, "script_hash"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_sensors", Str(sensor, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": sensor["id"]}); err != nil {
			return err
		}
		result = zeekSensorPublic(sensor, receipts, t.now)
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) zeekSensorRetire(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	id := r.PathValue("id")
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		sensor, err := t.discoveryGet(r.Context(), "zeek_sensors", id)
		if err != nil {
			return err
		}
		if Str(sensor, "state") != "enrolled" {
			return zeekintel.ErrInput
		}
		sensor["state"], sensor["retired_at"], sensor["retired_by"], sensor["retired_reason"] = "retired", Stamp(t.now), p.ID, body.Reason
		if err = t.discoveryPut(r.Context(), "zeek_sensors", sensor, Num(sensor, "version")); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "zeek_sensor.retired", id, Object{"sensor_key": Str(sensor, "sensor_key"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_sensors", id, ""); err != nil {
			return err
		}
		receipts, err := t.zeekReceipts(r.Context())
		if err != nil {
			return err
		}
		result = zeekSensorPublic(sensor, receipts, t.now)
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, result)
}

// zeekSensorCoverage reports exactly what the sensor delivered: measured
// versus unknown-loss runs, the worst measured loss and lag, the visible
// window and the exact engine/script identities. It never states that traffic
// outside those windows did not happen.
func (s *Server) zeekSensorCoverage(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	freshness := int64(3600)
	if raw := r.URL.Query().Get("fresh_seconds"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 60 || value > 86400 {
			zeekFailure(w, zeekintel.ErrInput)
			return
		}
		freshness = value
	}
	id := r.PathValue("id")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		sensor, err := t.discoveryGet(r.Context(), "zeek_sensors", id)
		if err != nil {
			return err
		}
		receipts, err := t.zeekReceipts(r.Context())
		if err != nil {
			return err
		}
		coverage := zeekintel.Summarise(Str(sensor, "sensor_key"), receipts, t.now, time.Duration(freshness)*time.Second)
		out = Object{"workspace_id": t.WS, "sensor": zeekSensorPublic(sensor, receipts, t.now),
			"coverage": Object{
				"runs": coverage.Runs, "measured_runs": coverage.MeasuredRuns, "unknown_runs": coverage.UnknownRuns,
				"latest_window_to": coverage.LatestWindowTo, "latest_observed_at": coverage.LatestObservedAt,
				"visible_from": coverage.VisibleFrom, "stale": coverage.Stale,
				"worst_per_mille": coverage.WorstPermille, "max_capture_lag_seconds": coverage.MaxLagSeconds,
				"engine_versions": coverage.EngineVersions, "script_hashes": coverage.ScriptHashes,
				"freshness_seconds": freshness,
			},
			"limitations": "Coverage is measured or explicitly unknown per run. Unknown loss is never reported as zero, and no window here establishes that unobserved traffic did not occur."}
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) zeekRuns(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	sensorKey := r.URL.Query().Get("sensor_key")
	if sensorKey != "" && (len(sensorKey) > 120 || strings.ContainsAny(sensorKey, "\x00\r\n")) {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "zeek_runs")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, run := range runs {
			if sensorKey != "" && Str(run, "sensor_key") != sensorKey {
				continue
			}
			filtered = append(filtered, run)
		}
		sort.Slice(filtered, func(i, j int) bool {
			if Str(filtered[i], "window_to") != Str(filtered[j], "window_to") {
				return Str(filtered[i], "window_to") > Str(filtered[j], "window_to")
			}
			return Str(filtered[i], "id") < Str(filtered[j], "id")
		})
		items := []Object{}
		for _, run := range filtered {
			if len(items) == zeekReadLimit {
				break
			}
			items = append(items, Clone(run))
		}
		out = Object{"workspace_id": t.WS, "items": items, "limit": zeekReadLimit,
			"limitations": "Receipts are immutable and newest window first. A run whose loss could not be measured stays unknown."}
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func (s *Server) zeekRunGet(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	id := r.PathValue("id")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		run, err := t.discoveryGet(r.Context(), "zeek_runs", id)
		if err != nil {
			return err
		}
		out = Clone(run)
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

// zeekRunCreate retains one immutable receipt. Only an enrolled sensor may
// report, and the receipt must match the sensor's immutable engine version,
// script-set hash and declared paths: a sensor cannot silently run a different
// script set or widen its own visibility.
func (s *Server) zeekRunCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body zeekintel.RunProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			run, err := t.discoveryGet(r.Context(), "zeek_runs", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, run, "engineer"); err != nil {
				return err
			}
			result = Clone(run)
			return nil
		}
		sensors, err := t.discoveryRows(r.Context(), "zeek_sensors")
		if err != nil {
			return err
		}
		var sensor Object
		for _, candidate := range sensors {
			if Str(candidate, "sensor_key") != body.SensorKey {
				continue
			}
			if Str(candidate, "state") != "enrolled" {
				return zeekintel.ErrInput
			}
			sensor = candidate
			break
		}
		if sensor == nil {
			return zeekintel.ErrInput
		}
		if Str(sensor, "engine_version") != body.EngineVersion || Str(sensor, "script_hash") != body.ScriptHash || Str(sensor, "deployment") != body.Deployment {
			return zeekintel.ErrInput
		}
		declared := map[string]bool{}
		if paths, ok := sensor["paths"].([]any); ok {
			for _, path := range paths {
				if text, ok := path.(string); ok {
					declared[text] = true
				}
			}
		}
		for _, path := range body.Paths {
			if !declared[path] {
				return zeekintel.ErrInput
			}
		}
		runs, err := t.discoveryRows(r.Context(), "zeek_runs")
		if err != nil {
			return err
		}
		if len(runs) >= zeekRunLimit {
			return errSNMPBudget
		}
		for _, run := range runs {
			// One run key per sensor: a replayed capture must get a new key so
			// its UIDs never collide with the original analysis.
			if Str(run, "sensor_key") == body.SensorKey && Str(run, "run_key") == body.RunKey {
				return zeekintel.ErrInput
			}
		}
		paths := make([]any, 0, len(body.Paths))
		for _, path := range body.Paths {
			paths = append(paths, path)
		}
		loss := zeekintel.Account(body.Packets)
		packets := Object{"state": body.Packets.State}
		if loss.State == "measured" {
			packets["total"], packets["dropped"] = loss.Total, loss.Dropped
			packets["per_mille"], packets["capture_lag_seconds"] = *loss.Permille, *loss.CaptureLagSeconds
		}
		run := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "zeek_run",
			"sensor_key": body.SensorKey, "run_key": body.RunKey, "deployment": body.Deployment,
			"engine_version": body.EngineVersion, "script_hash": body.ScriptHash,
			"window_from": body.WindowFrom, "window_to": body.WindowTo, "observed_at": body.ObservedAt,
			"packets": packets, "paths": paths, "state": zeekintel.RunState(body.Packets),
			"received_at": Stamp(t.now), "reason": body.Reason, "submitted_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "zeek_runs", run, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "zeek_run.retained", Str(run, "id"), Object{"sensor_key": body.SensorKey, "run_key": body.RunKey, "state": Str(run, "state"), "window_from": body.WindowFrom, "window_to": body.WindowTo, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_runs", Str(run, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": run["id"]}); err != nil {
			return err
		}
		result = Clone(run)
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 201, result)
}

// zeekSessionKey derives the only safe cross-run session name. Callers must
// supply the deployment, sensor, run and UID together; there is no bare-UID
// form, because a UID alone collides across runs and replays.
func (s *Server) zeekSessionKey(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	query := r.URL.Query()
	key, ok := zeekintel.SessionKey(query.Get("deployment"), query.Get("sensor_key"), query.Get("run_key"), query.Get("uid"))
	if !ok {
		zeekFailure(w, zeekintel.ErrInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "zeek_runs")
		if err != nil {
			return err
		}
		found := false
		for _, run := range runs {
			if Str(run, "sensor_key") == query.Get("sensor_key") && Str(run, "run_key") == query.Get("run_key") {
				found = true
			}
		}
		out = Object{"workspace_id": t.WS, "session_key": key,
			"deployment": query.Get("deployment"), "sensor_key": query.Get("sensor_key"),
			"run_key": query.Get("run_key"), "run_retained": found,
			"limitations": "The key namespaces a Zeek UID to one analysis run. A replay produces a different key, and a key for an unretained run is never evidence that the session existed."}
		return nil
	})
	if err != nil {
		zeekFailure(w, err)
		return
	}
	respond(w, 200, out)
}

// zeekReceipts rebuilds typed run proposals from the retained receipts so
// coverage is computed from evidence the platform actually stored, never from
// a caller-supplied summary.
func (t *Tx) zeekReceipts(ctx context.Context) ([]zeekintel.RunProposal, error) {
	rows, err := t.discoveryRows(ctx, "zeek_runs")
	if err != nil {
		return nil, err
	}
	out := make([]zeekintel.RunProposal, 0, len(rows))
	for _, row := range rows {
		receipt := zeekintel.RunProposal{
			SensorKey: Str(row, "sensor_key"), RunKey: Str(row, "run_key"),
			Deployment: Str(row, "deployment"), EngineVersion: Str(row, "engine_version"),
			ScriptHash: Str(row, "script_hash"), WindowFrom: Str(row, "window_from"),
			WindowTo: Str(row, "window_to"), ObservedAt: Str(row, "observed_at"),
		}
		if packets, ok := row["packets"].(map[string]any); ok {
			object := Object(packets)
			receipt.Packets = zeekintel.Packets{State: Str(object, "state"), Total: Num(object, "total"),
				Dropped: Num(object, "dropped"), CaptureLagSeconds: Num(object, "capture_lag_seconds")}
		}
		if paths, ok := row["paths"].([]any); ok {
			for _, path := range paths {
				if text, ok := path.(string); ok {
					receipt.Paths = append(receipt.Paths, text)
				}
			}
		}
		out = append(out, receipt)
	}
	return out, nil
}
