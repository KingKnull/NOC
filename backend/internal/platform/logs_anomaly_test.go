package platform

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// Synthetic, clearly labelled fixtures. Nothing here represents production
// telemetry, and nothing is ingested through the collector contract.

func seedAnomalyEvents(t *testing.T, backend *logTestBackend, site string, buckets, perBucket int) {
	t.Helper()
	now := time.Now().UTC()
	backend.mu.Lock()
	defer backend.mu.Unlock()
	for b := 0; b < buckets; b++ {
		at := now.Add(-time.Duration(buckets-b) * 5 * time.Minute)
		count := perBucket
		if b == buckets-1 {
			count = perBucket * 40
		}
		for i := 0; i < count; i++ {
			id := ID()
			backend.events[CoreWorkspace+"/"+id] = logintel.Event{
				EventID: id, Timestamp: at.Add(time.Duration(i) * time.Millisecond), ReceivedTimestamp: at,
				WorkspaceID: CoreWorkspace, Site: site, SourceID: "fixture-source", SourceName: "fixture source",
				SourceType: "linux", Hostname: "fixture-host", Severity: "info",
				EventCategory: "system", EventAction: "heartbeat", EventOutcome: "success",
				Message: "fixture heartbeat from synthetic test data", StructuredFields: map[string]any{},
			}
		}
	}
}

// seedDetectors runs one detection cycle, which seeds the built-in detector
// drafts. Reading the list is deliberately side-effect free, so a test that
// needs the defaults must let the worker (or a manual evaluation) create them.
func seedDetectors(t *testing.T, f *fixture) {
	t.Helper()
	if _, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
}

// detectorID returns the persisted id of a built-in detector by type.
func detectorID(t *testing.T, f *fixture, kind string) string {
	t.Helper()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/detectors"
	w := f.do("GET", path, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	items, _ := decodeObject(t, w)["items"].([]any)
	for _, raw := range items {
		row := raw.(map[string]any)
		if definition, ok := row["definition"].(map[string]any); ok && StringOf(definition["type"]) == kind {
			return StringOf(row["id"])
		}
	}
	t.Fatalf("detector %s not seeded", kind)
	return ""
}

func enabledVolumeDetector(t *testing.T, f *fixture) Object {
	t.Helper()
	seedDetectors(t, f)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/detectors"
	w := f.do("GET", path, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	page := decodeObject(t, w)
	items, _ := page["items"].([]any)
	for _, raw := range items {
		row := raw.(map[string]any)
		definition, _ := row["definition"].(map[string]any)
		if StringOf(definition["type"]) != logintel.TypeVolume {
			continue
		}
		// The stored definition carries server-owned keys (id, version,
		// timestamps) that the update contract refuses; send only fields the
		// author actually supplies.
		authored := []string{"type", "name", "group_by", "window_seconds", "threshold", "min_samples", "learning_seconds", "cooldown_seconds", "severity", "exclude_templates", "sequences"}
		body := map[string]any{}
		for _, key := range authored {
			if value, ok := definition[key]; ok {
				body[key] = value
			}
		}
		body["min_samples"] = 4
		body["threshold"] = 3.5
		body["window_seconds"] = 300
		body["state"] = "enabled"
		body["enabled"] = true
		body["site"] = ""
		reviewer, cookie := logsReviewer(t, f)
		reviewerPath := path + "/" + StringOf(row["id"])
		w := logDoAs(f, reviewer, cookie, "PUT", reviewerPath, body, int64(row["version"].(float64)))
		if w.Code != 200 {
			t.Fatal("enable detector:", w.Code, w.Body.String())
		}
		return decodeObject(t, w)
	}
	t.Fatal("volume detector default missing")
	return nil
}

func StringOf(v any) string { s, _ := v.(string); return s }

// detectorRow reads one detector record from the list endpoint, which is the
// only way the API exposes persisted detector state.
func detectorRow(t *testing.T, f *fixture, id string) Object {
	t.Helper()
	w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/detectors", nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	items, _ := decodeObject(t, w)["items"].([]any)
	for _, raw := range items {
		if row, ok := raw.(map[string]any); ok && StringOf(row["id"]) == id {
			return row
		}
	}
	t.Fatalf("detector %s not found", id)
	return nil
}

// sessionFor creates an authenticated principal for an existing test user.
func sessionFor(t *testing.T, f *fixture, userID string) (Principal, *http.Cookie) {
	t.Helper()
	f.auth.mu.Lock()
	user := f.auth.Users[userID]
	f.auth.mu.Unlock()
	token, session, err := f.auth.CreateSession(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	return Principal{ID: user.ID, Name: user.Name, CSRF: session.CSRF}, &http.Cookie{Name: "noc_session", Value: token}
}

func TestAnomalyDetectorDefaultsAndAuthorisation(t *testing.T) {
	f, _ := newLogsFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/detectors"
	// Reading is side-effect free: no configuration exists before a cycle.
	if w := f.do("GET", path, nil, 0, true); w.Code != 200 || !strings.Contains(w.Body.String(), "No detector configuration exists yet") {
		t.Fatalf("expected an honest empty detector list: %d %s", w.Code, w.Body.String())
	}
	seedDetectors(t, f)
	w := f.do("GET", path, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	page := decodeObject(t, w)
	items, _ := page["items"].([]any)
	if len(items) != len(DefaultDetectorConfigs()) {
		t.Fatalf("expected %d seeded detectors, got %d", len(DefaultDetectorConfigs()), len(items))
	}
	for _, raw := range items {
		row := raw.(map[string]any)
		if row["state"] != "disabled" {
			t.Fatalf("detectors must be disabled drafts: %v", row["state"])
		}
	}
	// Engineers may read but not configure detectors.
	engineerID := ID()
	f.auth.mu.Lock()
	f.auth.Users[engineerID] = User{ID: engineerID, Name: "engineer", Username: "engineer-anomaly", Issuer: "local", Active: true}
	f.auth.Memberships[engineerID] = []Membership{{ID: CoreWorkspace, Role: "engineer", State: "active"}}
	f.auth.mu.Unlock()
	engineer, engineerCookie := sessionFor(t, f, engineerID)
	first := items[0].(map[string]any)
	body := map[string]any{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5}
	w = logDoAs(f, engineer, engineerCookie, "POST", path, body, 0)
	if w.Code != 403 {
		t.Fatalf("engineer configured a detector: %d %s", w.Code, w.Body.String())
	}
	w = logDoAs(f, engineer, engineerCookie, "PUT", path+"/"+StringOf(first["id"]), body, 1)
	if w.Code != 403 {
		t.Fatalf("engineer updated a detector: %d %s", w.Code, w.Body.String())
	}
	// Unauthenticated and cross-workspace access is refused.
	if w := f.do("GET", path, nil, 0, false); w.Code != 401 {
		t.Fatalf("unauthenticated list: %d", w.Code)
	}
	other := "/api/v1/workspaces/" + ID() + "/logs/detectors"
	if w := f.do("GET", other, nil, 0, true); w.Code != 404 {
		t.Fatalf("cross-workspace access: %d %s", w.Code, w.Body.String())
	}
}

func TestAnomalyDetectorValidationRejectsUnsafeConfig(t *testing.T) {
	f, _ := newLogsFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/detectors"
	reviewer, cookie := logsReviewer(t, f)
	cases := []Object{
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "site": true},
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "enabled": nil},
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "state": "archived"},
		{"type": "machine-learning", "window_seconds": 300, "threshold": 3.5, "min_samples": 5},
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5},
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "group_by": []any{"message"}},
		{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "unknown_field": true},
		{"type": logintel.TypeSequence, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "sequences": []any{Object{"name": "", "steps": []any{Object{"category": "authentication"}}, "min_occurrences": 1}}},
	}
	for _, body := range cases {
		w := logDoAs(f, reviewer, cookie, "POST", path, body, 0)
		if w.Code != 400 {
			t.Fatalf("unsafe detector accepted (%v): %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestAnomalyPipelineProducesExplainableAnomalyAndAlert(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	enabledVolumeDetector(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stats, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Detectors != 1 || stats.Examined == 0 {
		t.Fatalf("cycle did not evaluate the detector: %+v", stats)
	}
	if stats.Emitted == 0 {
		t.Fatalf("no anomaly emitted from a 40x volume spike: %+v", stats)
	}
	// Persisted anomaly is explainable and linked to evidence.
	var record Object
	err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(ctx, "anomaly", "", "", Membership{ID: CoreWorkspace}, 10)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			t.Fatal("anomaly not persisted")
		}
		record = rows[0]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if Str(record, "explanation") == "" || record["expected_baseline"] == nil || record["observed_value"] == nil {
		t.Fatalf("anomaly is not explainable: %+v", record)
	}
	if Str(record, "alert_id") == "" {
		t.Fatalf("anomaly did not link to the existing alert pipeline: %+v", record)
	}
	// Deduplication: a second cycle must not duplicate the same observation.
	before := stats.Emitted
	stamp := Str(record, "detected_at")
	if _, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(ctx, "anomaly", "", "", Membership{ID: CoreWorkspace}, 100)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, row := range rows {
			if seen[Str(row, "id")] {
				t.Fatalf("duplicate anomaly record %s", Str(row, "id"))
			}
			seen[Str(row, "id")] = true
		}
		if len(rows) < before {
			t.Fatalf("anomalies disappeared: %d < %d", len(rows), before)
		}
		return nil
	})
	if stamp == "" {
		t.Fatal("detected_at missing")
	}
}

func TestAnomalyAPIFeedbackInvestigationAndBaselines(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	enabledVolumeDetector(t, f)
	ctx := context.Background()
	if _, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	list := "/api/v1/workspaces/" + CoreWorkspace + "/logs/anomalies"
	w := f.do("GET", list, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	page := decodeObject(t, w)
	items, _ := page["items"].([]any)
	if len(items) == 0 {
		t.Fatal("anomaly list empty after detection")
	}
	id := StringOf(items[0].(map[string]any)["id"])
	detail := f.do("GET", list+"/"+id, nil, 0, true)
	if detail.Code != 200 {
		t.Fatal(detail.Code, detail.Body.String())
	}
	if f.do("POST", list+"/"+id+"/feedback", Object{"feedback": "compromised"}, 0, true).Code != 400 {
		t.Fatal("invalid feedback accepted")
	}
	feedback := f.do("POST", list+"/"+id+"/feedback", Object{"feedback": "false_positive", "note": "scheduled backup job"}, Num(Object(items[0].(map[string]any)), "version"), true)
	if feedback.Code != 200 {
		t.Fatal(feedback.Code, feedback.Body.String())
	}
	if Str(decodeObject(t, feedback), "feedback") != "false_positive" {
		t.Fatal("feedback not recorded")
	}
	investigation := f.do("POST", list+"/"+id+"/investigate", Object{"note": "checking change window"}, Num(decodeObject(t, feedback), "version"), true)
	if investigation.Code != 201 {
		t.Fatal(investigation.Code, investigation.Body.String())
	}
	for _, field := range []string{"anomaly_id", "owner_id", "event_ids", "explanation"} {
		if _, ok := decodeObject(t, investigation)[field]; !ok {
			t.Fatalf("investigation missing %s", field)
		}
	}
	baselines := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/baselines", nil, 0, true)
	if baselines.Code != 200 {
		t.Fatal(baselines.Code, baselines.Body.String())
	}
	baselinePage := decodeObject(t, baselines)
	rows, _ := baselinePage["items"].([]any)
	if len(rows) == 0 {
		t.Fatal("no baseline persisted")
	}
	row := rows[0].(map[string]any)
	retrainPath := "/api/v1/workspaces/" + CoreWorkspace + "/logs/baselines/" + StringOf(row["id"]) + "/retrain"
	if w := f.do("POST", retrainPath, Object{}, int64(row["version"].(float64)), true); w.Code != 200 {
		t.Fatalf("retrain: %d %s", w.Code, w.Body.String())
	}
	if again := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/baselines", nil, 0, true); again.Code != 200 || !strings.Contains(again.Body.String(), `"learning"`) {
		t.Fatalf("retrained baseline not in learning state: %d %s", again.Code, again.Body.String())
	}
	if w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/anomaly-overview", nil, 0, true); w.Code != 200 {
		t.Fatalf("overview: %d %s", w.Code, w.Body.String())
	}
	if w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/templates", nil, 0, true); w.Code != 200 {
		t.Fatalf("templates: %d %s", w.Code, w.Body.String())
	}
}

func TestAnomalyCycleWithoutEnabledDetectorsIsHonest(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 5, 2)
	stats, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	if stats.State != "configured_but_disabled" || stats.Emitted != 0 {
		t.Fatalf("disabled engine claimed work: %+v", stats)
	}
	w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/anomaly-overview", nil, 0, true)
	overview := decodeObject(t, w)
	if Str(overview, "engine_state") != "disabled" {
		t.Fatalf("overview engine_state=%v", overview["engine_state"])
	}
}

func TestAnomalyDetectorCreationAndManualEvaluationAreGuarded(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/detectors"
	body := Object{"type": logintel.TypeVolume, "name": "operator volume", "window_seconds": 300, "threshold": 3.5, "min_samples": 5}
	// Creation cannot start detection immediately.
	enabled := Object{}
	for key, value := range body {
		enabled[key] = value
	}
	enabled["state"] = "enabled"
	if w := f.do("POST", path, enabled, 0, true); w.Code != 400 || !strings.Contains(w.Body.String(), "created disabled") {
		t.Fatalf("create-with-enabled: %d %s", w.Code, w.Body.String())
	}
	w := f.do("POST", path, body, 0, true)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	created := decodeObject(t, w)
	if Str(created, "state") != "disabled" {
		t.Fatalf("new detector state=%v", created["state"])
	}
	id := Str(created, "id")
	// A definition flag alone cannot start detection: `state` is the control.
	if w := f.do("PUT", path+"/"+id, Object{"type": logintel.TypeVolume, "window_seconds": 600, "threshold": 4, "min_samples": 5, "enabled": true}, Num(created, "version"), true); w.Code != 400 || !strings.Contains(w.Body.String(), "disabled detector") {
		t.Fatalf("enable without state: %d %s", w.Code, w.Body.String())
	}
	// The mirror contradiction is rejected too, in the state that would
	// otherwise disable a running detector while its definition claims it runs.
	if w := f.do("PUT", path+"/"+id, Object{"type": logintel.TypeVolume, "window_seconds": 300, "threshold": 3.5, "min_samples": 5, "state": "disabled", "enabled": true}, Num(created, "version"), true); w.Code != 400 || !strings.Contains(w.Body.String(), "disabled detector") {
		t.Fatalf("disable with enabled flag: %d %s", w.Code, w.Body.String())
	}
	// Both rejections rolled back: the stored detector is unchanged.
	stored := detectorRow(t, f, id)
	if Num(stored, "version") != Num(created, "version") || Str(stored, "state") != "disabled" {
		t.Fatalf("rejected update changed the detector: %+v", stored)
	}
	if definition, _ := stored["definition"].(map[string]any); definition["threshold"] != 3.5 || definition["enabled"] != false {
		t.Fatalf("rejected update changed the definition: %+v", definition)
	}
	// Manual evaluation validates the path id before doing any work.
	if w := f.do("POST", path+"/"+ID()+"/evaluate", Object{}, 0, true); w.Code != 404 {
		t.Fatalf("evaluate unknown detector: %d %s", w.Code, w.Body.String())
	}
	stats := f.do("POST", path+"/"+id+"/evaluate", Object{}, 0, true)
	if stats.Code != 200 {
		t.Fatalf("evaluate: %d %s", stats.Code, stats.Body.String())
	}
	cycle := decodeObject(t, stats)
	// The created detector is still disabled, so the run honestly reports no
	// configuration rather than pretending it detected something.
	if Str(cycle, "state") != "configured_but_disabled" || Num(cycle, "anomalies") != 0 {
		t.Fatalf("disabled evaluation: %+v", cycle)
	}
	if _, ok := cycle["detector_runs"]; !ok {
		t.Fatalf("cycle stats missing detector_runs: %+v", cycle)
	}
}
