package platform

// Anomaly pipeline orchestration (logs_anomaly_pipeline.go).
//
// One bounded cycle per workspace: read persisted detector configuration,
// compute template statistics and baselines from the retained window, run the
// enabled detectors, persist baselines/anomalies, and bridge qualifying
// anomalies into the existing alert + notification infrastructure (no second
// alert system). All state is PostgreSQL metadata; event evidence stays in
// VictoriaLogs and the encrypted journal keyed by event_id.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/logintel"
)

// DefaultDetectorConfigs are created once per workspace as disabled-by-default
// drafts; an authorized operator must enable them after reviewing thresholds.
func DefaultDetectorConfigs() []logintel.Config {
	base := func(kind, name string) logintel.Config {
		return logintel.Config{
			Type: kind, Name: name, GroupBy: []string{"hostname"},
			WindowSeconds: 300, Threshold: 3.5, MinSamples: 20,
			LearningSeconds: 86400, CooldownSeconds: 900,
			Severity: logintel.SeverityWarning, Enabled: false,
		}
	}
	volume := base(logintel.TypeVolume, "Log volume deviation")
	frequency := base(logintel.TypeFrequency, "Repeated event frequency")
	frequency.Threshold = 4
	novelty := base(logintel.TypeNovelty, "Unseen log template")
	novelty.GroupBy = nil
	statistical := base(logintel.TypeStatistical, "Numeric field deviation")
	statistical.Threshold = 4.5
	statistical.MinSamples = 30
	behavioral := base(logintel.TypeBehavioral, "User behaviour deviation")
	behavioral.GroupBy = nil
	behavioral.Threshold = 3
	sequence := base(logintel.TypeSequence, "Abnormal event sequence")
	sequence.GroupBy = nil
	sequence.Sequences = logintel.DefaultAnomalySequences()
	return []logintel.Config{volume, frequency, novelty, statistical, behavioral, sequence}
}

// detectorRecord is the persisted detector configuration envelope.
type detectorRecord struct {
	logintel.Config
	Version   int64  `json:"version"`
	Site      string `json:"site"`
	State     string `json:"state"`
	CreatedBy string `json:"created_by,omitempty"`
}

func decodeDetectors(objects []Object) ([]detectorRecord, error) {
	out := make([]detectorRecord, 0, len(objects))
	for _, object := range objects {
		raw := Marshal(object["definition"])
		var cfg logintel.Config
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("detector %s definition is invalid: %w", Str(object, "id"), err)
		}
		cfg.ID = Str(object, "id")
		if err := cfg.Validate(); err != nil {
			return nil, fmt.Errorf("detector %s definition is invalid: %w", Str(object, "id"), err)
		}
		out = append(out, detectorRecord{Config: cfg, Version: Num(object, "version"), Site: Str(object, "site"), State: Str(object, "state"), CreatedBy: Str(object, "created_by")})
	}
	return out, nil
}

func detectorObject(t *Tx, owner string, cfg logintel.Config, state string) Object {
	raw := Marshal(cfg)
	var definition Object
	_ = json.Unmarshal(raw, &definition)
	return NewObject(t.now, Object{"site": "", "owner_id": owner, "created_by": owner, "state": state, "definition": definition})
}

// ensureDetectorDefaults seeds the built-in detector catalogue on first use.
// It is idempotent and only runs when the workspace has no detector records.
func (t *Tx) ensureDetectorDefaults(ctx context.Context) ([]Object, error) {
	existing, err := t.logPage(ctx, "detector_config", "", "", Membership{ID: t.WS}, 100)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return existing, nil
	}
	for _, cfg := range DefaultDetectorConfigs() {
		record := detectorObject(t, "system", cfg, "disabled")
		if err := t.logPut(ctx, "detector_config", record, 0); err != nil {
			return nil, err
		}
		existing = append(existing, record)
	}
	return existing, nil
}

// anomalyCycleStats reports what one workspace cycle actually did.
type anomalyCycleStats struct {
	Workspace    string `json:"workspace_id"`
	Detectors    int    `json:"detectors"`
	DetectorRuns int    `json:"detector_runs"`
	Examined     int    `json:"events_examined"`
	Emitted      int    `json:"anomalies"`
	Baselines    int    `json:"baselines"`
	Templates    int    `json:"templates"`
	State        string `json:"state"`
	Detail       string `json:"detail,omitempty"`
}

// maxDetectorRunsPerCycle bounds how many detectors execute, and therefore the
// worst-case cycle duration, regardless of how many are enabled.
const maxDetectorRunsPerCycle = 12

// maxBaselinesPerCycle bounds how many persisted baselines one cycle refreshes.
// A cycle only sees prior series for baselines it read; learning a baseline it
// cannot read back next cycle would silently restart from zero every cycle, so
// new groups stop being admitted at the cap and the truncation is reported
// instead of being left implicit.
const maxBaselinesPerCycle = 1000

// RunAnomalyCycle evaluates every enabled detector for one workspace using a
// bounded retained window. It never panics on bad persisted configuration; a
// bad detector is reported and skipped, the rest continue.
func (s *Server) RunAnomalyCycle(ctx context.Context, ws string) (anomalyCycleStats, error) {
	return s.runAnomalyCycle(ctx, ws, nil)
}

// Manual cycles recheck the actor and scope inside both transactions.
func (s *Server) runAnomalyCycle(ctx context.Context, ws string, authorize func(context.Context, *Tx) (Membership, error)) (anomalyCycleStats, error) {
	stats := anomalyCycleStats{Workspace: ws, State: "skipped"}
	if s.Logs == nil || s.Logs.Backend == nil {
		return stats, errors.New("log store is not configured")
	}
	var (
		m          Membership
		detectors  []detectorRecord
		namespaces []string
		baselines  []Object
		templates  []Object
		now        time.Time
	)
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		now = t.now.UTC()
		current := Membership{ID: ws}
		if authorize != nil {
			var err error
			current, err = authorize(ctx, t)
			if err != nil {
				return err
			}
		}
		m = current
		detectorObjects, err := t.ensureDetectorDefaults(ctx)
		if err != nil {
			return err
		}
		visibleDetectors := make([]Object, 0, len(detectorObjects))
		for _, object := range detectorObjects {
			if visible(current, object) {
				visibleDetectors = append(visibleDetectors, object)
			}
		}
		detectors, err = decodeDetectors(visibleDetectors)
		if err != nil {
			return err
		}
		for _, detector := range detectors {
			if detector.State == "enabled" && detector.Enabled {
				namespaces = append(namespaces, detectorNamespace(detector))
			}
		}
		baselines, err = t.anomalyPage(ctx, "baseline", namespaces)
		if err != nil {
			return err
		}
		templates, err = t.anomalyPage(ctx, "template", namespaces)
		return err
	})
	if err != nil {
		return stats, err
	}
	m.State = "active"
	enabled := make([]detectorRecord, 0, len(detectors))
	for _, d := range detectors {
		if d.State == "enabled" && d.Enabled {
			enabled = append(enabled, d)
		}
	}
	stats.Detectors = len(enabled)
	if len(enabled) == 0 {
		stats.State = "configured_but_disabled"
		stats.Detail = "no detector is enabled for this workspace; defaults exist as disabled drafts"
		return stats, nil
	}
	// Scheduling is process-local and never supplies mutation authority. Rotate
	// even failed attempts so a slow first detector cannot starve later ones.
	s.Logs.anomalyRotationMu.Lock()
	if s.Logs.anomalyRotation == nil {
		s.Logs.anomalyRotation = map[string]int{}
	}
	rotation, known := s.Logs.anomalyRotation[ws]
	if !known && len(s.Logs.anomalyRotation) >= 1000 {
		s.Logs.anomalyRotationMu.Unlock()
		return stats, errors.New("anomaly workspace scheduling budget exceeded")
	}
	start := rotation % len(enabled)
	s.Logs.anomalyRotation[ws] = (start + 1) % len(enabled)
	s.Logs.anomalyRotationMu.Unlock()
	enabled = append(append([]detectorRecord(nil), enabled[start:]...), enabled[:start]...)
	// Two shapes of read:
	//  * cold start (no persisted baseline yet) reads the configured learning
	//    period once so a baseline can actually be learned;
	//  * steady state reads only the detection window. Baseline history comes
	//    from the persisted series, so a cycle never re-reads accumulated
	//    history from the event store.
	windowSeconds := 300
	for _, d := range enabled {
		if d.WindowSeconds > windowSeconds {
			windowSeconds = d.WindowSeconds
		}
		if d.Type == logintel.TypeSequence {
			sequences := d.Sequences
			if len(sequences) == 0 {
				sequences = logintel.DefaultAnomalySequences()
			}
			for _, spec := range sequences {
				if spec.WindowSecs > windowSeconds {
					windowSeconds = spec.WindowSecs
				}
			}
		}
	}
	from := now.Add(-time.Duration(windowSeconds*2) * time.Second)
	needsLearning := len(baselines) == 0
	for _, detector := range enabled {
		known := false
		for _, baseline := range baselines {
			prior := decodeBaseline(baseline)
			if strings.HasPrefix(Str(baseline, "key"), detectorNamespace(detector)) && !prior.Superseded && (prior.ExpiresAt.IsZero() || now.Before(prior.ExpiresAt)) {
				known = true
				break
			}
		}
		if !known {
			needsLearning = true
		}
	}
	if needsLearning {
		from = maxColdStartLookback(enabled, now)
	}
	events, err := s.logWindowAtBounded(ctx, m, from, now, now, logintel.MaxAnomalyEvents)
	if err != nil && errors.Is(err, logintel.ErrRuleBudget) && needsLearning {
		// A first cycle over a busy workspace can exceed the evidence budget.
		// Shrink the learning read honestly rather than failing forever; the
		// baseline simply accumulates fewer samples and stays in learning.
		for _, span := range []int{windowSeconds * 12, windowSeconds * 4, windowSeconds * 2} {
			shrunk := now.Add(-time.Duration(span) * time.Second)
			events, err = s.logWindowAtBounded(ctx, m, shrunk, now, now, logintel.MaxAnomalyEvents)
			if err == nil {
				from = shrunk
				stats.Detail = fmt.Sprintf("learning window truncated to %ds by the log evidence budget", span)
				break
			}
			if !errors.Is(err, logintel.ErrRuleBudget) {
				break
			}
		}
	}
	if err != nil {
		return stats, fmt.Errorf("anomaly evidence window: %w", err)
	}
	baselineKnown := map[string]bool{}
	baselineSnapshot := baselines
	baselineCapHit := len(baselines) > maxBaselinesPerCycle
	if baselineCapHit {
		baselines = baselines[:maxBaselinesPerCycle]
	}
	for _, b := range baselines {
		baselineKnown[Str(b, "key")] = true
	}
	stats.Examined = len(events)
	if len(events) == 0 {
		stats.State = "insufficient_data"
		stats.Detail = "no retained events in the evaluation window"
		return stats, nil
	}
	priorBaselines := make([]logintel.Baseline, 0, len(baselines))
	for _, b := range baselines {
		var baseline logintel.Baseline
		if raw := Marshal(b["definition"]); json.Unmarshal(raw, &baseline) == nil && baseline.Key != "" {
			priorBaselines = append(priorBaselines, baseline)
		}
	}
	priorTemplates := make([]logintel.TemplateStat, 0, len(templates))
	for _, tpl := range templates {
		var stat logintel.TemplateStat
		if raw := Marshal(tpl["definition"]); json.Unmarshal(raw, &stat) == nil && stat.ID != "" {
			priorTemplates = append(priorTemplates, stat)
		}
	}
	results := make([]logintel.AnomalyResult, 0, len(enabled))
	completed := make([]detectorRecord, 0, len(enabled))
	details := make([]string, 0, len(enabled))
	states := map[string]bool{}
	for _, d := range enabled {
		detector, ok := logintel.Detectors()[d.Type]
		if !ok {
			details = append(details, fmt.Sprintf("detector %s has unknown type %q", d.Type, d.Type))
			continue
		}
		// Two independent bounds: a count budget so a misconfiguration cannot
		// make one cycle unbounded, and the caller's deadline (the worker gives
		// the whole cycle 7s). Running out of time is not a detector failure:
		// the remaining detectors simply evaluate in the next cycle.
		if stats.DetectorRuns >= maxDetectorRunsPerCycle {
			details = append(details, "detector run budget reached; remaining detectors evaluate in the next cycle")
			break
		}
		if err := ctx.Err(); err != nil {
			details = append(details, "cycle deadline reached; remaining detectors evaluate in the next cycle")
			break
		}
		stats.DetectorRuns++
		namespace := detectorNamespace(d)
		detectorFrom := from
		for _, baseline := range baselines {
			if strings.HasPrefix(Str(baseline, "key"), namespace) {
				if resetAt, err := time.Parse(time.RFC3339Nano, Str(baseline, "retrained_at")); err == nil && resetAt.After(detectorFrom) {
					detectorFrom = resetAt
				}
			}
		}
		detectorEvents := events
		if d.Site != "" || detectorFrom.After(from) {
			detectorEvents = make([]logintel.Event, 0, len(events))
			for _, event := range events {
				if (d.Site == "" || event.Site == d.Site) && !event.Timestamp.Before(detectorFrom) {
					detectorEvents = append(detectorEvents, event)
				}
			}
		}
		detectorBaselines := make([]logintel.Baseline, 0, len(priorBaselines))
		for _, baseline := range priorBaselines {
			if strings.HasPrefix(baseline.Key, namespace) {
				baseline.Key = strings.TrimPrefix(baseline.Key, namespace)
				detectorBaselines = append(detectorBaselines, baseline)
			}
		}
		detectorTemplates := make([]logintel.TemplateStat, 0, len(priorTemplates))
		for _, template := range priorTemplates {
			if template.Namespace == namespace {
				template.ID = template.OriginalID
				detectorTemplates = append(detectorTemplates, template)
			}
		}
		detectorCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		res, err := detector.Detect(detectorCtx, logintel.AnomalyInput{
			Config: d.Config, Events: detectorEvents, From: detectorFrom, To: now, Now: now,
			Baselines: detectorBaselines, Templates: detectorTemplates,
		})
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				details = append(details, "cycle deadline reached; remaining detectors evaluate in the next cycle")
				break
			}
			details = append(details, fmt.Sprintf("%s detector: %v", d.Type, err))
			s.Logs.Failed.Add(1)
			continue
		}
		states[res.State] = true
		if res.Skipped != "" {
			details = append(details, fmt.Sprintf("%s: %s", d.Type, res.Skipped))
		}
		for i := range res.Baselines {
			res.Baselines[i].Key = namespace + res.Baselines[i].Key
			res.Baselines[i].Site = d.Site
		}
		for i := range res.Templates {
			template := &res.Templates[i]
			template.Site, template.Namespace, template.OriginalID = d.Site, namespace, template.ID
			template.ID = logintel.TemplateID("detector-template", namespace, template.OriginalID)
		}
		for i := range res.Anomalies {
			res.Anomalies[i].Site = d.Site
			res.Anomalies[i].ID = logintel.TemplateID("detector-anomaly", namespace, res.Anomalies[i].ID)
		}
		results = append(results, res)
		completed = append(completed, d)
	}
	if baselineCapHit {
		details = append(details, fmt.Sprintf("baseline read cap (%d) reached: only the first %d persisted baselines are refreshed this cycle, and new groups are not admitted until older baselines expire", maxBaselinesPerCycle, maxBaselinesPerCycle))
	}
	stats.State = anomalyCycleState(states)
	if len(results) == 0 {
		stats.State = "evaluation_failed"
		stats.Detail = strings.Join(details, "; ")
		return stats, fmt.Errorf("no anomaly detector completed: %s", stats.Detail)
	}
	if len(completed) < len(enabled) {
		stats.State = "partial"
	}
	if len(details) > 0 {
		stats.Detail = strings.Join(details, "; ")
	}
	// Persisting computed results is the commit step, not more reading: if the
	// evaluation deadline expired the results are still valid and atomic, so the
	// transaction gets its own bounded deadline instead of being rolled back.
	// Losing a whole cycle's baselines because the last detector was slow would
	// make the baseline series stall exactly when the workspace is busiest.
	commitCtx, cancelCommit := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancelCommit()
	// Persist baselines, templates, and anomalies in one workspace transaction.
	err = s.Store.With(commitCtx, ws, func(t *Tx) error {
		if err := t.RequireActive(commitCtx); err != nil {
			return err
		}
		currentScope := Membership{ID: ws}
		if authorize != nil {
			var err error
			currentScope, err = authorize(commitCtx, t)
			if err != nil {
				return err
			}
		}
		for _, detector := range completed {
			current, err := t.logGet(commitCtx, "detector_config", detector.ID)
			if err != nil {
				return err
			}
			if !visible(currentScope, current) {
				return ErrNotFound
			}
			if Num(current, "version") != detector.Version || Str(current, "state") != "enabled" {
				return ErrConflict
			}
		}
		// Workspace serialization fences concurrent cycles and operator retraining
		// before any metadata, alert, notification or audit writes.
		if err := t.anomalySnapshotUnchanged(commitCtx, "baseline", namespaces, baselineSnapshot); err != nil {
			return err
		}
		if err := t.anomalySnapshotUnchanged(commitCtx, "template", namespaces, templates); err != nil {
			return err
		}
		for _, res := range results {
			sort.Slice(res.Baselines, func(i, j int) bool { return res.Baselines[i].Key < res.Baselines[j].Key })
			for _, baseline := range res.Baselines {
				if !baselineKnown[baseline.Key] && (baselineCapHit || len(baselineKnown) >= maxBaselinesPerCycle) {
					// Refuse to learn a group whose series cannot be read back:
					// persisting it would restart its learning period forever.
					stats.State = "partial"
					stats.Detail = "baseline working-set limit reached; unadmitted groups are not scored"
					continue
				}
				if err := t.persistBaseline(commitCtx, baseline); err != nil {
					return err
				}
				stats.Baselines++
				baselineKnown[baseline.Key] = true
			}
			for _, template := range res.Templates {
				if err := t.persistTemplate(commitCtx, template); err != nil {
					return err
				}
				stats.Templates++
			}
		}
		seen := map[string]bool{}
		var detected []logintel.Anomaly
		var records []Object
		var owners []detectorRecord
		for index, res := range results {
			for _, anomaly := range res.Anomalies {
				if len(res.Baselines) > 0 && !baselineKnown[detectorNamespace(completed[index])+anomaly.Type+"|"+anomaly.GroupKey] {
					continue
				}
				if seen[anomaly.ID] {
					continue
				}
				seen[anomaly.ID] = true
				record, inserted, err := t.persistAnomaly(commitCtx, anomaly)
				if err != nil {
					return err
				}
				if !inserted {
					continue
				}
				stats.Emitted++
				detected = append(detected, anomaly)
				records = append(records, record)
				owners = append(owners, completed[index])
			}
		}
		// Cross-source correlation: only identity-backed links become
		// investigations; temporal proximity alone is never sufficient.
		for _, investigation := range logintel.Correlate(detected) {
			if err := t.persistCorrelation(commitCtx, investigation); err != nil {
				return err
			}
		}
		// Bridge qualifying anomalies into the existing alert pipeline. Info-level
		// observations stay in the anomaly queue and do not page anyone.
		for index, anomaly := range detected {
			if anomaly.Severity == logintel.SeverityInfo {
				continue
			}
			previous, err := t.anomalyCooldown(commitCtx, owners[index], anomaly)
			if err != nil {
				return err
			}
			if previous != nil {
				if err := t.suppressAnomalyNotification(commitCtx, records[index], previous, owners[index].CooldownSeconds); err != nil {
					return err
				}
				continue
			}
			if _, err := t.fireAnomalyAlert(commitCtx, records[index], anomaly); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		stats.Emitted, stats.Baselines, stats.Templates = 0, 0, 0
		stats.State = "commit_failed"
		return stats, err
	}
	return stats, nil
}

func detectorNamespace(detector detectorRecord) string {
	hash := sha256.Sum256(Marshal(Object{"definition": detector.Config, "site": detector.Site, "algorithm": logintel.ModelVersion}))
	return fmt.Sprintf("%s|%x|", detector.ID, hash)
}

func (t *Tx) anomalySnapshotUnchanged(ctx context.Context, kind string, namespaces []string, original []Object) error {
	current, err := t.anomalyPage(ctx, kind, namespaces)
	if err != nil {
		return err
	}
	if len(current) != len(original) {
		return ErrConflict
	}
	for i := range current {
		if Str(current[i], "id") != Str(original[i], "id") || Num(current[i], "version") != Num(original[i], "version") {
			return ErrConflict
		}
	}
	return nil
}

func anomalyCycleState(states map[string]bool) string {
	switch {
	case states[logintel.StateReady]:
		return "ready"
	case states[logintel.StateLearning]:
		return "learning"
	case states[logintel.StateInsufficientData]:
		return "insufficient_data"
	default:
		return "no_signal"
	}
}

// persistBaseline upserts one baseline keyed by its deterministic identity.
func (t *Tx) persistBaseline(ctx context.Context, baseline logintel.Baseline) error {
	id := logintel.TemplateID("baseline", baseline.Key, baseline.Key)
	raw := Marshal(baseline)
	var definition Object
	_ = json.Unmarshal(raw, &definition)
	record, err := t.logGet(ctx, "baseline", id)
	expected := int64(0)
	if err == nil {
		expected = Num(record, "version")
		if prior := decodeBaseline(record); prior.Superseded {
			// The stored baseline was reset by an operator: continue from the
			// computed baseline only, never resurrect the discarded series.
			baseline.Version = prior.Version
		}
		raw = Marshal(baseline)
		_ = json.Unmarshal(raw, &definition)
		record["definition"] = definition
		record["state"] = baseline.State
		record["key"] = baseline.Key
		record["sample_count"] = baseline.SampleCount
		record["trained_at"] = Stamp(baseline.TrainedAt)
		record["expires_at"] = Stamp(baseline.ExpiresAt)
		record["bucket_seconds"] = baseline.BucketSeconds
		return t.logPut(ctx, "baseline", record, expected)
	}
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	record = NewObject(t.now, Object{"site": baseline.Site, "state": baseline.State, "key": baseline.Key, "group_values": baseline.GroupValues, "definition": definition, "sample_count": baseline.SampleCount, "trained_at": Stamp(baseline.TrainedAt), "expires_at": Stamp(baseline.ExpiresAt), "bucket_seconds": baseline.BucketSeconds})
	// NewObject assigns a random id; the baseline identity must stay derived
	// from the group key, or every cycle would create another baseline.
	record["id"] = id
	return t.logPut(ctx, "baseline", record, 0)
}

// decodeBaseline reads the persisted statistics envelope.
func decodeBaseline(record Object) logintel.Baseline {
	var baseline logintel.Baseline
	if record == nil {
		return baseline
	}
	_ = json.Unmarshal(Marshal(record["definition"]), &baseline)
	if baseline.Key == "" {
		baseline.Key = Str(record, "key")
	}
	if baseline.State == "" {
		baseline.State = Str(record, "state")
	}
	return baseline
}

// persistTemplate records template lifecycle (first seen, last seen, count).
func (t *Tx) persistTemplate(ctx context.Context, template logintel.TemplateStat) error {
	record, err := t.logGet(ctx, "template", template.ID)
	raw := Marshal(template)
	var definition Object
	_ = json.Unmarshal(raw, &definition)
	if errors.Is(err, ErrNotFound) {
		created := NewObject(t.now, Object{"site": template.Site, "state": template.State, "definition": definition})
		created["id"] = template.ID
		created["first_seen"], created["last_seen"], created["count"] = Stamp(template.FirstSeen), Stamp(template.LastSeen), template.Count
		return t.logPut(ctx, "template", created, 0)
	}
	if err != nil {
		return err
	}
	created, _ := time.Parse(time.RFC3339Nano, Str(record, "first_seen"))
	template.FirstSeen = created
	raw = Marshal(template)
	_ = json.Unmarshal(raw, &definition)
	record["definition"] = definition
	record["state"] = "active"
	record["last_seen"] = Stamp(template.LastSeen)
	// Count describes this evaluated window. Re-reading overlapping evidence
	// cannot truthfully increment a lifetime counter.
	record["count"] = template.Count
	return t.logPut(ctx, "template", record, Num(record, "version"))
}

// persistAnomaly inserts the anomaly once. A duplicate identity is not an
// error: the same observation must not be reported twice.
func (t *Tx) persistAnomaly(ctx context.Context, anomaly logintel.Anomaly) (Object, bool, error) {
	if _, err := t.logGet(ctx, "anomaly", anomaly.ID); err == nil {
		return nil, false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	raw := Marshal(anomaly)
	var record Object
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, false, err
	}
	record["id"] = anomaly.ID
	record["site"] = anomaly.Site
	record["state"] = "open"
	record["version"] = int64(1)
	record["detected_at"] = Stamp(anomaly.DetectedAt)
	record["created_at"] = Stamp(t.now)
	record["updated_at"] = Stamp(t.now)
	if err := t.logPut(ctx, "anomaly", record, 0); err != nil {
		return nil, false, err
	}
	if err := t.Audit(ctx, "anomaly-worker", "logs.anomaly.detected", anomaly.ID, Object{"type": anomaly.Type, "severity": anomaly.Severity, "group_key": anomaly.GroupKey, "model_version": anomaly.ModelVersion}); err != nil {
		return nil, false, err
	}
	return record, true, nil
}

// persistCorrelation stores a cross-source investigation candidate.
func (t *Tx) persistCorrelation(ctx context.Context, investigation logintel.Investigation) error {
	id := investigation.ID
	if _, err := t.logGet(ctx, "investigation", id); err == nil {
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	record := NewObject(t.now, Object{"site": "", "state": "correlated", "anomaly_ids": investigation.AnomalyIDs, "assets": investigation.Assets, "users": investigation.Users, "rationale": investigation.Rationale, "window_start": Stamp(investigation.WindowStart), "window_end": Stamp(investigation.WindowEnd), "owner_id": "system"})
	record["id"] = id
	record["detected_at"] = Stamp(investigation.DetectedAt)
	if err := t.logPut(ctx, "investigation", record, 0); err != nil {
		return err
	}
	return t.Audit(ctx, "anomaly-worker", "logs.anomaly.correlated", id, Object{"anomaly_ids": investigation.AnomalyIDs, "assets": investigation.Assets})
}

// fireAnomalyAlert bridges an anomaly into the existing alert table. It is
// deduplicated by the anomaly record's stored alert_id, and uses the same alert
// lifecycle as every other AETHER detector (classifyAlert, maintenance,
// notification routing, audit, UI change feed).
func (t *Tx) fireAnomalyAlert(ctx context.Context, record Object, anomaly logintel.Anomaly) (string, error) {
	if Str(record, "alert_id") != "" {
		return "", nil
	}
	occurrence := "noc:log-anomaly:" + anomaly.ID
	assetID, assetName := anomaly.AssetID, anomaly.Hostname
	if assetID != "" {
		if asset, err := t.Get(ctx, "assets", assetID); err == nil {
			assetName = Str(asset, "name")
		}
	}
	alert := NewObject(t.now, Object{
		"asset_id": assetID, "asset_name": assetName, "site": Str(record, "site"),
		"condition_key": occurrence, "occurrence_id": occurrence,
		"origin": "log_anomaly", "anomaly_id": anomaly.ID, "anomaly_type": anomaly.Type,
		"state": "firing", "state_version": 1, "severity": anomalySeverity(anomaly.Severity),
		"source_severity": anomaly.Severity, "acknowledged": false, "owner": "",
		"detected_at": Stamp(anomaly.DetectedAt), "detection_clock": "log_anomaly_evaluation",
		"observed_at": Stamp(anomaly.WindowEnd), "received_at": Stamp(t.now),
		"summary": "Log anomaly: " + anomaly.Description,
		"routing": "active", "timeline": []any{},
		"evidence": Object{
			"meaning":           "Deterministic statistical deviation; not evidence of compromise.",
			"anomaly_score":     anomaly.AnomalyScore,
			"deviation_score":   anomaly.DeviationScore,
			"confidence":        anomaly.Confidence,
			"expected_baseline": anomaly.ExpectedBaseline,
			"observed_value":    anomaly.ObservedValue,
			"score_breakdown":   anomaly.ScoreBreakdown,
			"detection_method":  anomaly.DetectionMethod,
			"model_version":     anomaly.ModelVersion,
			"window_start":      Stamp(anomaly.WindowStart),
			"window_end":        Stamp(anomaly.WindowEnd),
			"event_ids":         anomaly.EventIDs,
			"group_values":      anomaly.GroupValues,
		},
	})
	// Optional UUID relationships must be absent when unknown: PostgreSQL's
	// generated asset_id column casts a present empty string as an invalid UUID.
	if assetID == "" {
		delete(alert, "asset_id")
	}
	policies, err := t.All(ctx, "policies")
	if err != nil {
		return "", err
	}
	classifyAlert(alert, policies, t.now)
	windows, err := t.All(ctx, "maintenance")
	if err != nil {
		return "", err
	}
	for _, window := range windows {
		applies := assetID != "" && Str(window, "asset_id") == assetID
		if !applies {
			applies = Str(window, "site") == "" && Str(window, "scope") == "workspace"
		}
		if applies && maintenanceActive(window, t.now) {
			alert["routing"], alert["maintenance_id"] = "maintenance_suppressed", Str(window, "id")
			break
		}
	}
	if err := t.Put(ctx, "alerts", alert, 0); err != nil {
		return "", err
	}
	if Str(alert, "routing") == "active" {
		notice := notificationIntent(t.now, alert)
		if err := t.configureNotice(ctx, notice); err != nil {
			return "", err
		}
		if err := t.Put(ctx, "notifications", notice, 0); err != nil {
			return "", err
		}
		if err := t.Change(ctx, "notifications", Str(notice, "id"), Str(alert, "site")); err != nil {
			return "", err
		}
	}
	if err := t.Audit(ctx, "anomaly-worker", "logs.anomaly.alert", Str(alert, "id"), Object{"anomaly_id": anomaly.ID, "severity": anomaly.Severity, "routing": alert["routing"]}); err != nil {
		return "", err
	}
	if err := t.Change(ctx, "alerts", Str(alert, "id"), Str(alert, "site")); err != nil {
		return "", err
	}
	record["alert_id"] = Str(alert, "id")
	record["alert_routing"] = alert["routing"]
	if err := t.logPut(ctx, "anomaly", record, Num(record, "version")); err != nil {
		return "", err
	}
	return Str(alert, "id"), nil
}

// anomalySeverity maps detector severity words onto the alert severity
// vocabulary used by every other AETHER detector.
func anomalySeverity(severity string) string {
	switch severity {
	case logintel.SeverityCritical:
		return "critical"
	case logintel.SeverityWarning:
		return "warning"
	default:
		return "info"
	}
}

// maxColdStartLookback keeps a learning period from exceeding the bounded
// evidence read.
func maxColdStartLookback(enabled []detectorRecord, now time.Time) time.Time {
	span := 2 * 3600
	for _, d := range enabled {
		if d.LearningSeconds > span {
			span = d.LearningSeconds
		}
	}
	if span > 26*3600 {
		span = 26 * 3600
	}
	return now.Add(-time.Duration(span) * time.Second)
}
