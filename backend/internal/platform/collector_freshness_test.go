package platform

import (
	"context"
	"testing"
	"time"
)

func TestCollectorSampleFreshnessKeepsUnknownAndPriorConfigurationDistinct(t *testing.T) {
	now := time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC)
	definition := Object{"max_age_seconds": 180, "approved_at": Stamp(now.Add(-time.Hour)), "definition_hash": "active-hash"}
	cases := []struct {
		name, sample, status string
		known                bool
	}{
		{"missing", "", "not_observed", false},
		{"invalid", "bad-clock", "clock_unverified", false},
		{"future", Stamp(now.Add(time.Second)), "clock_unverified", false},
		{"zero age", Stamp(now), "current", true},
		{"freshness boundary", Stamp(now.Add(-180 * time.Second)), "current", true},
		{"stale", Stamp(now.Add(-180*time.Second - time.Nanosecond)), "stale", true},
		{"prior configuration", Stamp(now.Add(-2 * time.Hour)), "before_configuration", true},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			result := collectorSampleFreshness(Object{"last_sample_at": scenario.sample, "last_sample_definition_hash": "active-hash"}, definition, now)
			if Str(result, "status") != scenario.status || (result["age_seconds"] != nil) != scenario.known || Str(result, "local_backlog_age_status") != "unverified" || Num(result, "ingress_max_sample_age_seconds") != 86400 {
				t.Fatal("sample evidence misrepresented", result)
			}
		})
	}
	for _, hash := range []string{"", "previous-hash"} {
		source := Object{"last_sample_at": Stamp(now), "last_sample_definition_hash": hash}
		result := collectorSampleFreshness(source, definition, now)
		expected := "before_configuration"
		if hash == "" {
			expected = "configuration_unverified"
		}
		if Str(result, "status") != expected {
			t.Fatal("unknown or old provenance became current", result)
		}
	}
	for _, approved := range []string{"", "invalid", Stamp(now.Add(time.Second))} {
		definition["approved_at"] = approved
		result := collectorSampleFreshness(Object{"last_sample_at": Stamp(now)}, definition, now)
		if Str(result, "status") != "clock_unverified" || result["age_seconds"] != nil {
			t.Fatal("untrusted approval clock manufactured current evidence", result)
		}
	}
}

func TestCollectorFreshSampleDoesNotEstablishLocalBacklogAge(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/telemetry"
	read := func() Object {
		t.Helper()
		response := f.do("GET", path, nil, 0, true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		return decodeObject(t, response)
	}
	initial := read()
	if initial["sample_freshness"].(map[string]any)["age_seconds"] != nil {
		t.Fatal("missing sample manufactured zero age", initial)
	}
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	current := read()
	if Str(current, "definition_hash") != Str(definition, "definition_hash") || current["sample_freshness"].(map[string]any)["status"] != "current" {
		t.Fatal("fresh evidence lost context", current)
	}
	now = now.Add(200 * time.Second)
	if stale := read()["sample_freshness"].(map[string]any); stale["status"] != "stale" || stale["local_backlog_age_status"] != "unverified" {
		t.Fatal("source silence manufactured a queue measurement", stale)
	}
	// A valid late batch may contain an older timestamp. It cannot replace
	// the newest accepted source clock or establish the oldest queued clock.
	now = now.Add(time.Second)
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	late := telegrafPayload(definition, approved.Add(time.Second), true)
	if response := f.sendTelegraf(token, late); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := read()["sample_freshness"].(map[string]any)
	if result["status"] != "current" || result["local_backlog_age_status"] != "unverified" {
		t.Fatal("late delivery confused newest evidence with backlog", result)
	}
	// Rejection beyond the admission horizon performs no store write and
	// does not manufacture a fresh source sample or a backlog measurement.
	now = now.Add(telegrafSampleAgeLimit)
	writes := store.Writes
	if response := f.sendTelegraf(token, late); response.Code != 400 || store.Writes != writes {
		t.Fatal("expired batch reached store", response.Code)
	}
	result = read()["sample_freshness"].(map[string]any)
	if result["status"] != "stale" || result["local_backlog_age_status"] != "unverified" {
		t.Fatal("expired ingress changed operational truth", result)
	}
}

func TestCollectorSampleProvenanceFencesFutureClockFromPreviousConfiguration(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	old := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(old, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	// Ingress permits bounded clock skew; it cannot authenticate an old
	// configuration's future timestamp as new-configuration evidence later.
	if response := f.sendTelegraf(token, telegrafPayload(old, now.Add(30*time.Second), true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.Get(context.Background(), "connectors", f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	current := monitoringProfile(source, "collector_config")
	result := collectorSampleFreshness(source, current, now.Add(35*time.Second))
	if Str(result, "status") != "before_configuration" {
		t.Fatal("old future clock became current evidence", result)
	}
	// A new configuration's first accepted clock can be earlier than the
	// previous configuration's skewed clock without inheriting its identity.
	now = now.Add(time.Second)
	batch := telegrafPayload(current, now, true)
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.Get(context.Background(), "connectors", f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if Str(source, "last_sample_definition_hash") != Str(current, "definition_hash") || Str(collectorSampleFreshness(source, current, now), "status") != "current" {
		t.Fatal("new accepted evidence inherited previous clock", source)
	}
	version := Num(source, "version")
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.Get(context.Background(), "connectors", f.connector)
		if err == nil && Num(row, "version") != version {
			t.Fatal("identical retry changed source version")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
