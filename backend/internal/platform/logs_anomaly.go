package platform

// Log Intelligence anomaly APIs (logs_anomaly.go).
//
// Deterministic statistics only, per ADR-011: no ML, no Isolation Forest.
// Storage: PostgreSQL log_records kinds baseline/anomaly/detector_config/
// template/investigation (migration 043). Event evidence remains in
// VictoriaLogs and the encrypted journal, referenced by event_id.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/logintel"
)

func (s *Server) registerAnomalyRoutes() {
	register := func(pattern string, handler http.HandlerFunc) { s.mux.HandleFunc(pattern, s.logHandler(handler)) }
	register("GET /api/v1/workspaces/{ws}/logs/anomaly-overview", s.anomalyOverview)
	register("GET /api/v1/workspaces/{ws}/logs/anomalies", s.listAnomalies)
	register("GET /api/v1/workspaces/{ws}/logs/anomalies/{id}", s.getAnomaly)
	register("POST /api/v1/workspaces/{ws}/logs/anomalies/{id}/feedback", s.anomalyFeedback)
	register("POST /api/v1/workspaces/{ws}/logs/anomalies/{id}/investigate", s.anomalyInvestigate)
	register("GET /api/v1/workspaces/{ws}/logs/baselines", s.listBaselines)
	register("POST /api/v1/workspaces/{ws}/logs/baselines/{id}/retrain", s.retrainBaseline)
	register("GET /api/v1/workspaces/{ws}/logs/detectors", s.listDetectors)
	register("POST /api/v1/workspaces/{ws}/logs/detectors", s.createDetector)
	register("PUT /api/v1/workspaces/{ws}/logs/detectors/{id}", s.updateDetector)
	register("POST /api/v1/workspaces/{ws}/logs/detectors/{id}/evaluate", s.evaluateDetectors)
	register("GET /api/v1/workspaces/{ws}/logs/templates", s.listTemplates)
	register("GET /api/v1/workspaces/{ws}/logs/anomaly-investigations", s.listAnomalyInvestigations)
}

func anomalyMutationAllowed(m Membership) bool {
	return m.State == "active" && (m.Role == "admin" || m.Role == "lead")
}

// anomalyOverview reports real subsystem state; nothing here is a placeholder.
func (s *Server) anomalyOverview(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var anomalies, baselines, engineBaselines []Object
	var detectors []detectorRecord
	var templateCount int
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		anomalies, err = t.logPage(ctx, "anomaly", "", "", m, 1001)
		if err != nil {
			return err
		}
		if baselines, err = t.logPage(ctx, "baseline", "", "", m, 1001); err != nil {
			return err
		}
		objects, err := t.logPage(ctx, "detector_config", "", "", m, 100)
		if err != nil {
			return err
		}
		detectors, err = decodeDetectors(objects)
		if err != nil {
			return err
		}
		prefixes := []string{}
		for _, detector := range detectors {
			if detector.State == "enabled" && detector.Enabled {
				prefixes = append(prefixes, detectorNamespace(detector))
			}
		}
		engineBaselines, err = t.anomalyPage(ctx, "baseline", prefixes)
		if err != nil {
			return err
		}
		templates, err := t.logPage(ctx, "template", "", "", m, 1001)
		templateCount = len(templates)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	bySeverity := map[string]int{}
	open := 0
	for _, a := range anomalies {
		bySeverity[Str(a, "severity")]++
		if Str(a, "state") == "open" {
			open++
		}
	}
	baselineStates := map[string]int{}
	for _, b := range baselines {
		baselineStates[Str(b, "state")]++
	}
	enabled := 0
	for _, d := range detectors {
		if d.State == "enabled" && d.Enabled {
			enabled++
		}
	}
	health := s.Logs.Backend.Health(ctx)
	currentBaselines := []Object{}
	for _, detector := range detectors {
		if detector.State != "enabled" || !detector.Enabled {
			continue
		}
		for _, baseline := range engineBaselines {
			if strings.HasPrefix(Str(baseline, "key"), detectorNamespace(detector)) {
				currentBaselines = append(currentBaselines, baseline)
			}
		}
	}
	engineState := anomalyEngineState(enabled, currentBaselines, nil)
	if !health.Available {
		engineState = "unavailable"
	}
	respond(w, 200, Object{
		"total_anomalies":      len(anomalies),
		"open_anomalies":       open,
		"critical_anomalies":   bySeverity[logintel.SeverityCritical],
		"warning_anomalies":    bySeverity[logintel.SeverityWarning],
		"info_anomalies":       bySeverity[logintel.SeverityInfo],
		"templates_tracked":    templateCount,
		"baselines_total":      len(baselines),
		"baselines_by_state":   baselineStates,
		"detectors_total":      len(detectors),
		"detectors_enabled":    enabled,
		"engine_state":         engineState,
		"model_version":        logintel.ModelVersion,
		"detection_method":     "median/MAD robust z-score, EWMA, CUSUM, template lifecycle, ordered sequences (deterministic; AI-free per ADR-011)",
		"storage":              health,
		"evidence_store":       "VictoriaLogs index + encrypted journal originals",
		"evaluation_interval":  "log worker cycle",
		"attack_chain_claimed": false,
		// Counts saturate at the page bound; saying so avoids implying the
		// totals are exact when a busy workspace exceeds it.
		"counts_complete": len(anomalies) < 1001 && len(baselines) < 1001 && templateCount < 1001,
	})
}

func anomalyEngineState(enabled int, baselines, anomalies []Object) string {
	ready := 0
	for _, b := range baselines {
		if Str(b, "state") == logintel.StateReady {
			ready++
		}
	}
	switch {
	case enabled == 0:
		return "disabled"
	case ready == 0 && len(anomalies) == 0:
		return "learning"
	case ready > 0:
		return "detecting"
	default:
		return "insufficient_data"
	}
}

func (s *Server) listAnomalies(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	query := r.URL.Query()
	for key := range query {
		switch key {
		case "state", "severity", "type", "limit":
		default:
			problem(w, 400, "unknown_parameter", "unknown query parameter "+key)
			return
		}
	}
	limit := 200
	if raw := query.Get("limit"); raw != "" {
		parsed, err := parseAnomalyLimit(raw)
		if err != nil {
			problem(w, 400, "invalid_limit", err.Error())
			return
		}
		limit = parsed
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var items []Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		items, err = t.logPage(ctx, "anomaly", "", "", m, 1001)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	out := make([]Object, 0, len(items))
	for _, item := range items {
		if state := query.Get("state"); state != "" && Str(item, "state") != state {
			continue
		}
		if severity := query.Get("severity"); severity != "" && Str(item, "severity") != severity {
			continue
		}
		if kind := query.Get("type"); kind != "" && Str(item, "type") != kind {
			continue
		}
		out = append(out, item)
	}
	out = sortedAnomalies(out)
	total := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	// complete means every stored anomaly was read and filtered, not that the
	// page holds all of them: a filtered, truncated page is still honest.
	respond(w, 200, Object{"items": out, "count": total, "returned": len(out), "complete": len(items) < 1001})
}

func parseAnomalyLimit(raw string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 500 {
		return 0, errors.New("limit must be 1..500")
	}
	return value, nil
}

func (s *Server) getAnomaly(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var record Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		record, err = t.logGet(ctx, "anomaly", r.PathValue("id"))
		if err != nil || !visible(m, record) {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, record)
}

// errEnableRequiresFlag keeps activation unambiguous: the definition's enabled
// flag and the record state must agree before a detector can start running.
var errEnableRequiresFlag = errors.New("enabling a detector requires enabled=true")

// errStateFlagMismatch rejects the mirror case, where a request disables the
// detector record but leaves the definition claiming it is enabled.
var errStateFlagMismatch = errors.New("a disabled detector cannot keep definition.enabled=true")

var anomalyFeedbackKinds = map[string]string{
	"true_positive":       "true_positive",
	"false_positive":      "false_positive",
	"expected_behavior":   "expected_behavior",
	"benign_anomaly":      "benign_anomaly",
	"needs_investigation": "needs_investigation",
}

func (s *Server) anomalyFeedback(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "write")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	body := Object{}
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_feedback", err.Error())
		return
	}
	for key := range body {
		if key != "feedback" && key != "note" {
			problem(w, 400, "invalid_feedback", "unknown feedback field "+key)
			return
		}
	}
	feedback := Str(body, "feedback")
	if _, ok := anomalyFeedbackKinds[feedback]; !ok {
		problem(w, 400, "invalid_feedback", "feedback must be one of true_positive, false_positive, expected_behavior, benign_anomaly, needs_investigation")
		return
	}
	note := Str(body, "note")
	if len(note) > 2048 {
		problem(w, 400, "invalid_feedback", "note exceeds 2048 characters")
		return
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 428, "version_required", "Supply If-Match with the current anomaly version.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var record Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "write") {
			return ErrNotFound
		}
		record, err = t.logGet(ctx, "anomaly", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		if Num(record, "version") != expected {
			return ErrConflict
		}
		record["feedback"], record["feedback_by"], record["feedback_at"], record["feedback_note"] = feedback, p.ID, Stamp(t.now), note
		// Feedback is advisory for baselines: it never retrains automatically.
		record["retrain_suggested"] = feedback == "false_positive" || feedback == "expected_behavior"
		if err := t.logPut(ctx, "anomaly", record, expected); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.anomaly.feedback", Str(record, "id"), Object{"feedback": feedback, "note": note})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, record)
}

func (s *Server) anomalyInvestigate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "write")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	body := Object{}
	if r.ContentLength > 0 {
		if err := decode(r, &body); err != nil {
			problem(w, 400, "invalid_investigation", err.Error())
			return
		}
	}
	note := Str(body, "note")
	if len(note) > 4096 {
		problem(w, 400, "invalid_investigation", "note exceeds 4096 characters")
		return
	}
	for field := range body {
		if field != "note" {
			problem(w, 400, "invalid_investigation", "unknown field "+field)
			return
		}
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 428, "version_required", "Supply If-Match with the current anomaly version.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var investigation Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "write") {
			return ErrNotFound
		}
		record, err := t.logGet(ctx, "anomaly", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		if Num(record, "version") != expected {
			return ErrConflict
		}
		if id := Str(record, "investigation_id"); id != "" {
			investigation, err = t.logGet(ctx, "investigation", id)
			return err
		}
		eventIDs := []string{}
		if raw, okn := record["event_ids"]; okn {
			_ = json.Unmarshal(Marshal(raw), &eventIDs)
		}
		investigation = NewObject(t.now, Object{
			"site": Str(record, "site"), "owner_id": p.ID, "created_by": p.ID, "state": "open",
			"anomaly_id": Str(record, "id"), "asset_id": Str(record, "asset_id"),
			"hostname": Str(record, "hostname"), "event_ids": eventIDs,
			"explanation": Str(record, "explanation"), "note": note,
			"detection_method": Str(record, "detection_method"),
			"model_version":    Str(record, "model_version"),
			"window_start":     Str(record, "window_start"), "window_end": Str(record, "window_end"),
			"rationale": "Operator opened an investigation from anomaly " + Str(record, "id"),
		})
		if err := t.logPut(ctx, "investigation", investigation, 0); err != nil {
			return err
		}
		record["state"] = "investigating"
		record["investigation_id"] = Str(investigation, "id")
		if err := t.logPut(ctx, "anomaly", record, expected); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.anomaly.investigated", Str(record, "id"), Object{"investigation_id": Str(investigation, "id")})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 201, investigation)
}

func (s *Server) listBaselines(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var items []Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		items, err = t.logPage(ctx, "baseline", "", "", m, 1001)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	sort.Slice(items, func(i, j int) bool {
		if Str(items[i], "key") == Str(items[j], "key") {
			return Str(items[i], "id") < Str(items[j], "id")
		}
		return Str(items[i], "key") < Str(items[j], "key")
	})
	respond(w, 200, Object{"items": items, "count": len(items), "complete": len(items) < 1001, "retrain": "retraining invalidates the current statistics and requires a fresh learning period"})
}

func (s *Server) retrainBaseline(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	if !anomalyMutationAllowed(m) {
		problem(w, 403, "insufficient_role", "Retraining requires administrator or lead permission.")
		return
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 428, "version_required", "Supply If-Match with the current baseline version.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var record Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return ErrNotFound
		}
		record, err = t.logGet(ctx, "baseline", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		if Num(record, "version") != expected {
			return ErrConflict
		}
		priorDefinition := Clone(detectorDefinitionFrom(record["definition"]))
		// Retraining discards the learned series so the detector re-learns from
		// new complete windows; nothing is carried over silently.
		reset := logintel.Baseline{Key: Str(record, "key"), State: logintel.StateLearning, TrainedAt: t.now, Superseded: true}
		record["definition"] = detectorDefinitionFrom(reset)
		record["state"] = logintel.StateLearning
		record["sample_count"] = 0
		record["retrained_at"] = Stamp(t.now)
		record["retrained_by"] = p.ID
		record["reset_reason"] = "operator-requested retraining; prior statistics remain in audit history only"
		if err := t.logPut(ctx, "baseline", record, expected); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.baseline.retrain", Str(record, "id"), Object{"key": Str(record, "key"), "previous_version": expected, "previous_baseline": priorDefinition})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, record)
}

func (s *Server) listDetectors(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var items []Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		items, err = t.logPage(ctx, "detector_config", "", "", m, 100)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	sort.Slice(items, func(i, j int) bool { return Str(items[i], "id") < Str(items[j], "id") })
	note := "Detectors are disabled drafts until an administrator or lead enables them; enabling is audited."
	if len(items) == 0 {
		note = "No detector configuration exists yet. The detection worker seeds the built-in detectors as disabled drafts on its first cycle, so this list is empty until that cycle has run at least once."
	}
	respond(w, 200, Object{"items": items, "count": len(items), "complete": len(items) < 100, "model_version": logintel.ModelVersion, "note": note})
}

func (s *Server) createDetector(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	if !anomalyMutationAllowed(m) {
		problem(w, 403, "insufficient_role", "Detector configuration requires administration or lead permission.")
		return
	}
	cfg, body, ok := s.decodeDetectorBody(w, r)
	if !ok {
		return
	}
	// A new detector always starts disabled: enabling is a separate audited
	// action with an exact version, so creation cannot silently start detection.
	if Str(body, "state") == "enabled" || cfg.Enabled {
		problem(w, 400, "invalid_detector", "A new detector is created disabled; enable it as a separate audited action.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var record Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return ErrNotFound
		}
		record = NewObject(t.now, Object{"site": Str(body, "site"), "owner_id": p.ID, "created_by": p.ID, "state": "disabled"})
		if !visible(current, record) {
			return ErrNotFound
		}
		cfg.ID = Str(record, "id")
		record["definition"] = detectorDefinition(cfg)
		if err := t.logPut(ctx, "detector_config", record, 0); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.detector.created", Str(record, "id"), Object{"type": cfg.Type, "threshold": cfg.Threshold})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 201, record)
}

// detectorDefinitionFrom renders any persisted definition value, keeping the
// stored shape identical to what the detector decodes.
func detectorDefinitionFrom(value any) Object {
	var definition Object
	_ = json.Unmarshal(Marshal(value), &definition)
	return definition
}

func detectorDefinition(cfg logintel.Config) Object {
	var definition Object
	_ = json.Unmarshal(Marshal(cfg), &definition)
	return definition
}

// decodeDetectorBody enforces the detector contract before persistence.
func (s *Server) decodeDetectorBody(w http.ResponseWriter, r *http.Request) (logintel.Config, Object, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	body := Object{}
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_detector", err.Error())
		return logintel.Config{}, nil, false
	}
	allowedFields := map[string]bool{"type": true, "name": true, "group_by": true, "window_seconds": true, "threshold": true, "min_samples": true, "learning_seconds": true, "cooldown_seconds": true, "severity": true, "enabled": true, "exclude_templates": true, "sequences": true, "site": true, "state": true, "novelty_min_count": true, "rare_share": true, "min_repetitions": true, "baseline_update": true}
	for key := range body {
		if !allowedFields[key] {
			problem(w, 400, "invalid_detector", "unknown detector field "+key)
			return logintel.Config{}, nil, false
		}
	}
	for _, field := range []string{"site", "state"} {
		if value, exists := body[field]; exists {
			if text, ok := value.(string); !ok || len(text) > 256 {
				problem(w, 400, "invalid_detector", field+" must be a bounded string")
				return logintel.Config{}, nil, false
			}
		}
	}
	if value, exists := body["enabled"]; exists {
		if _, ok := value.(bool); !ok {
			problem(w, 400, "invalid_detector", "enabled must be a boolean")
			return logintel.Config{}, nil, false
		}
	}
	if state := Str(body, "state"); state != "" && state != "enabled" && state != "disabled" {
		problem(w, 400, "invalid_detector", "state must be enabled or disabled")
		return logintel.Config{}, nil, false
	}
	var cfg logintel.Config
	definitionBody := Object{}
	for key, value := range body {
		if key != "site" && key != "state" {
			definitionBody[key] = value
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(Marshal(definitionBody)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		problem(w, 400, "invalid_detector", err.Error())
		return logintel.Config{}, nil, false
	}
	switch cfg.Severity {
	case "", logintel.SeverityInfo, logintel.SeverityWarning, logintel.SeverityCritical:
	default:
		problem(w, 400, "invalid_detector", "severity must be info, warning or critical")
		return logintel.Config{}, nil, false
	}
	if cfg.Severity == "" {
		cfg.Severity = logintel.SeverityWarning
	}
	if cfg.MinSamples == 0 {
		problem(w, 400, "invalid_detector", "min_samples is required; a detector may not invent a baseline")
		return logintel.Config{}, nil, false
	}
	if cfg.WindowSeconds == 0 {
		problem(w, 400, "invalid_detector", "window_seconds is required")
		return logintel.Config{}, nil, false
	}
	if cfg.Threshold == 0 {
		problem(w, 400, "invalid_detector", "threshold is required")
		return logintel.Config{}, nil, false
	}
	if err := cfg.Validate(); err != nil {
		problem(w, 400, "invalid_detector", err.Error())
		return logintel.Config{}, nil, false
	}
	return cfg, body, true
}

func (s *Server) updateDetector(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	if !anomalyMutationAllowed(m) {
		problem(w, 403, "insufficient_role", "Detector configuration requires administration or lead permission.")
		return
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 428, "version_required", "Supply If-Match with the current detector version.")
		return
	}
	cfg, body, ok := s.decodeDetectorBody(w, r)
	if !ok {
		return
	}
	state := Str(body, "state")
	if state != "" && state != "enabled" && state != "disabled" {
		problem(w, 400, "invalid_detector", "state must be enabled or disabled")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var record Object
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return ErrNotFound
		}
		record, err = t.logGet(ctx, "detector_config", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		if Num(record, "version") != expected {
			return ErrConflict
		}
		cfg.ID = Str(record, "id")
		// Enabling is what makes a detector act, so it must be explicit: a
		// definition-only edit can neither start nor stop detection, because
		// `state` defaults to the stored value.
		if state == "" {
			state = Str(record, "state")
		}
		// `state` is the single activation control. When the request omits
		// `enabled` the flag follows the effective state, so editing a
		// detector's threshold can neither switch detection off by accident nor
		// leave it claiming to run while disabled.
		if explicitFlag, given := body["enabled"].(bool); given {
			cfg.Enabled = explicitFlag
		} else {
			cfg.Enabled = state == "enabled"
		}
		// The record state and the definition flag must agree in both
		// directions; a mismatch is rejected and nothing is written.
		if state == "enabled" && !cfg.Enabled {
			return errEnableRequiresFlag
		}
		if state != "enabled" && cfg.Enabled {
			return errStateFlagMismatch
		}
		record["definition"] = detectorDefinition(cfg)
		record["state"] = state
		if site, exists := body["site"]; exists {
			record["site"] = site
		}
		if !visible(current, record) {
			return ErrNotFound
		}
		if err := t.logPut(ctx, "detector_config", record, expected); err != nil {
			return err
		}
		return t.Audit(ctx, p.ID, "logs.detector.updated", Str(record, "id"), Object{"type": cfg.Type, "state": state, "threshold": cfg.Threshold, "window_seconds": cfg.WindowSeconds, "min_samples": cfg.MinSamples})
	})
	if errors.Is(err, errEnableRequiresFlag) || errors.Is(err, errStateFlagMismatch) {
		// A rejected state change is a contract error, not a server failure:
		// the transaction rolled back, so the stored detector is untouched.
		problem(w, 400, "invalid_detector", err.Error()+"; the stored detector is unchanged.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, record)
}

// evaluateDetectors runs one bounded cycle on demand. It mutates stored
// baselines/anomalies exactly as the worker does, and is audited.
func (s *Server) evaluateDetectors(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	if !anomalyMutationAllowed(m) {
		problem(w, 403, "insufficient_role", "Manual detector evaluation requires administration or lead permission.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	// The path id is required by the route but a cycle is workspace-wide; it is
	// validated against the caller's current scope so a typo, or an id from
	// another site, cannot silently evaluate something else. A workspace with no
	// detector configuration returns 404 here, which is honest: nothing exists
	// to evaluate against until the worker's first cycle seeds the drafts.
	if err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(ctx, p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return ErrNotFound
		}
		record, err := t.logGet(ctx, "detector_config", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		return nil
	}); err != nil {
		failure(w, err)
		return
	}
	stats, err := s.runAnomalyCycle(ctx, m.ID, func(authorityCtx context.Context, t *Tx) (Membership, error) {
		current, err := t.sharedViewMembership(authorityCtx, p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return Membership{}, ErrNotFound
		}
		return current, nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	// The cycle already committed its own results, so it cannot be undone; but
	// an unrecorded audit would leave an unaudited mutation. Say exactly that
	// instead of returning a body that looks like a clean, audited run.
	if err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(ctx, p, false)
		if err != nil || !allowed(current, "configure") || !anomalyMutationAllowed(current) {
			return ErrNotFound
		}
		record, err := t.logGet(ctx, "detector_config", r.PathValue("id"))
		if err != nil || !visible(current, record) {
			return ErrNotFound
		}
		return t.Audit(ctx, p.ID, "logs.detector.evaluated", m.ID, Object{"emitted": stats.Emitted, "examined": stats.Examined, "state": stats.State, "detector_runs": stats.DetectorRuns})
	}); err != nil {
		slog.Error("log anomaly evaluation audit failed", "error", err.Error())
		problem(w, 500, "audit_unavailable", "The detector cycle completed, but its audit entry could not be recorded. Inspect persisted baselines and anomalies directly before relying on this run.")
		return
	}
	respond(w, 200, stats)
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var items []Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		items, err = t.logPage(ctx, "template", "", "", m, 1001)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	sort.Slice(items, func(i, j int) bool { return Num(items[i], "count") > Num(items[j], "count") })
	respond(w, 200, Object{"items": items, "count": len(items), "complete": len(items) < 1001, "extraction": "fixed lexical tokenizer shared with the Log Intelligence pattern view; interchangeable with an external template miner"})
}

func (s *Server) listAnomalyInvestigations(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var items []Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		items, err = t.logPage(ctx, "investigation", "", "", m, 501)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	if _, err := s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	items = sortedAnomalies(items)
	respond(w, 200, Object{"items": items, "count": len(items), "complete": len(items) < 501})
}

// sortedAnomalies orders detection and investigation records newest first with
// a stable tiebreak, so pagination and operator scans are deterministic.
func sortedAnomalies(items []Object) []Object {
	sort.SliceStable(items, func(i, j int) bool {
		if Str(items[i], "detected_at") == Str(items[j], "detected_at") {
			return Str(items[i], "created_at") > Str(items[j], "created_at")
		}
		left, right := Str(items[i], "detected_at"), Str(items[j], "detected_at")
		if left == "" || right == "" {
			return Str(items[i], "created_at") > Str(items[j], "created_at")
		}
		return left > right
	})
	return items
}
