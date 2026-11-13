package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type collectorReviewBody struct {
	io.Reader
	hook   func()
	called bool
}

func (b *collectorReviewBody) Read(p []byte) (int, error) {
	if !b.called {
		b.called = true
		b.hook()
	}
	return b.Reader.Read(p)
}

func TestCollectorReplayReviewRechecksAuthorityAfterReadingPayload(t *testing.T) {
	for _, scenario := range []struct {
		name string
		code int
	}{{"logout", 401}, {"role withdrawn", 403}, {"site withdrawn", 404}, {"configuration replaced", 412}, {"disabled", 412}, {"workspace suspended", 404}} {
		t.Run(scenario.name, func(t *testing.T) {
			f, source, _ := telegrafFixture(t)
			source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
			definition := monitoringProfile(source, "collector_config")
			path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/replay-review"
			body := Marshal(Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": string(Marshal(telegrafPayload(definition, time.Now(), true)))})
			var after []byte
			reader := &collectorReviewBody{Reader: bytes.NewReader(body), hook: func() {
				switch scenario.name {
				case "logout":
					if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
						t.Fatal(err)
					}
				case "role withdrawn", "site withdrawn":
					f.auth.mu.Lock()
					if scenario.name == "role withdrawn" {
						f.auth.Memberships[f.user.ID][0].Role = "viewer"
					} else {
						f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
					}
					f.auth.mu.Unlock()
				case "configuration replaced":
					source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
				case "disabled", "workspace suspended":
					if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
						if scenario.name == "workspace suspended" {
							tx.mem.Workspaces[CoreWorkspace]["state"] = "suspended"
							return nil
						}
						current, err := tx.Get(context.Background(), "connectors", f.connector)
						if err != nil {
							return err
						}
						current["state"] = "disabled"
						return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
					}); err != nil {
						t.Fatal(err)
					}
				}
				after = collectorDomainSnapshot(t, f)
			}}
			request := httptest.NewRequest("POST", path, io.NopCloser(reader))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", "http://noc.test")
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
			request.AddCookie(f.cookie)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			if response.Code != scenario.code || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal("obsolete review authority was accepted", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorReplayReviewSharesIngressValidationWithoutOperationalChanges(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	store := &testTelemetryStore{Fail: true}
	f.s.Telemetry = store
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/replay-review"
	for _, scenario := range []struct {
		name, code string
		change     func(*TelegrafBatch)
	}{
		{"valid", "none", func(b *TelegrafBatch) {
			b.Metrics[0].Tags["host"] = "private-host-marker"
			b.Metrics[0].Fields["usage_idle"] = json.RawMessage("0")
		}},
		{"expired", "expired_sample", func(b *TelegrafBatch) {
			b.Metrics[0].Timestamp = now.Add(-telegrafSampleAgeLimit - time.Nanosecond).UnixNano()
		}},
		{"future", "future_sample_clock", func(b *TelegrafBatch) { b.Metrics[0].Timestamp = now.Add(time.Minute + time.Nanosecond).UnixNano() }},
		{"invalid clock", "invalid_sample_clock", func(b *TelegrafBatch) { b.Metrics[0].Timestamp = 0 }},
		{"old revision", "configuration_mismatch", func(b *TelegrafBatch) { b.Metrics[0].Tags["noc_config_revision"] = "old" }},
		{"reserved scope", "reserved_label", func(b *TelegrafBatch) { b.Metrics[0].Tags["workspace_id"] = LabWorkspace }},
		{"duplicate", "duplicate_series_timestamp", func(b *TelegrafBatch) { b.Metrics = append(b.Metrics, b.Metrics[0]) }},
		{"nonfinite numeric", "invalid_numeric_field", func(b *TelegrafBatch) { b.Metrics[0].Fields["usage_idle"] = json.RawMessage("1e400") }},
		{"no numeric", "no_numeric_samples", func(b *TelegrafBatch) {
			for i := range b.Metrics {
				b.Metrics[i].Fields = map[string]json.RawMessage{"value": json.RawMessage("null")}
			}
		}},
		{"missing metrics", "batch_metric_budget", func(b *TelegrafBatch) { b.Metrics = nil }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			batch := telegrafPayload(definition, now, true)
			scenario.change(&batch)
			raw := string(Marshal(batch))
			before := collectorDomainSnapshot(t, f)
			response := f.do("POST", path, Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": raw}, 0, true)
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			result := decodeObject(t, response)
			if Str(result, "validation_code") != scenario.code || Str(result, "batch_sha256") != HashToken(raw) || Str(result, "admission_status") != "not_attempted" || Str(result, "repair_authorization") != "not_granted" || Str(result, "local_backlog_age_status") != "unverified" {
				t.Fatal(result)
			}
			if scenario.code == "none" {
				if Str(result, "status") != "passes_ingress_validation" || Num(result, "numeric_sample_count") != 2 {
					t.Fatal("zero value or valid input lost", result)
				}
			} else if Str(result, "status") != "requires_repair" || result["numeric_sample_count"] != nil {
				t.Fatal("invalid input manufactured a valid sample count", result)
			}
			if strings.Contains(response.Body.String(), "private-host-marker") || strings.Contains(response.Body.String(), "usage_idle") {
				t.Fatal("raw source labels/fields leaked")
			}
			if store.Writes != 0 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("review changed operational state")
			}
			if scenario.code != "none" {
				if ingress := f.sendTelegraf(token, batch); ingress.Code != 400 || store.Writes != 0 {
					t.Fatal("review diverged from admission", ingress.Code)
				}
			}
		})
	}
}

func TestCollectorReplayReviewClocksStaySubmittedEvidenceAndExpire(t *testing.T) {
	f, source, _ := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = nil
	batch := telegrafPayload(definition, now, true)
	raw := string(Marshal(batch))
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/replay-review"
	review := func() Object {
		t.Helper()
		r := f.do("POST", path, Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": raw}, 0, true)
		if r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
		return decodeObject(t, r)
	}
	result := review()
	clocks := result["batch_clocks"].(map[string]any)
	if clocks["oldest_age_seconds"] != float64(0) || Str(result, "status") != "passes_ingress_validation" {
		t.Fatal("zero submitted age changed", result)
	}
	now = now.Add(telegrafSampleAgeLimit + time.Nanosecond)
	result = review()
	if Str(result, "validation_code") != "expired_sample" || Str(result, "batch_sha256") != HashToken(raw) || Str(result, "local_backlog_age_status") != "unverified" {
		t.Fatal("snapshot expiry lost original evidence", result)
	}
	batch = telegrafPayload(definition, now.Add(30*time.Second), true)
	result = collectorReplayReview(batch, string(Marshal(batch)), CoreWorkspace, source, definition, now)
	if result["batch_clocks"].(Object)["oldest_age_seconds"] != nil || result["batch_clocks"].(Object)["future_clock_present"] != true {
		t.Fatal("future age manufactured zero", result)
	}
}

func TestCollectorStrictBatchParsingRejectsAmbiguousInputBeforeStore(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	valid := string(Marshal(telegrafPayload(definition, time.Now(), true)))
	for _, raw := range []string{
		strings.Replace(valid, `"metrics":`, `"Metrics":`, 1),
		strings.Replace(valid, `"timestamp":`, `"Timestamp":`, 1),
		strings.Replace(valid, `"usage_idle":75.25`, `"usage_idle":75.25,"usage_idle":0`, 1),
		strings.Replace(valid, `"name":"cpu"`, `"name":"cpu","name":"mem"`, 1),
		strings.Replace(valid, `"metrics":`, `"unexpected":0,"metrics":`, 1),
		valid + valid, string([]byte{0xff}), strings.Repeat(" ", 262145) + valid,
	} {
		before := collectorDomainSnapshot(t, f)
		request := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/telegraf", strings.NewReader(raw))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		f.s.ServeHTTP(response, request)
		if response.Code != 400 || store.Writes != 0 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal("ambiguous input admitted", response.Code, response.Body.String())
		}
	}
}

func TestCollectorReplayReviewEnforcesScopeCSRFAndCurrentDefinition(t *testing.T) {
	f, source, _ := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	body := Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": string(Marshal(telegrafPayload(definition, time.Now(), true)))}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/replay-review"
	if r := f.do("POST", path, body, 0, false); r.Code != 401 {
		t.Fatal(r.Code)
	}
	request := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(f.cookie)
	denied := httptest.NewRecorder()
	f.s.ServeHTTP(denied, request)
	if denied.Code != 403 {
		t.Fatal("missing CSRF admitted", denied.Code)
	}
	for _, badPath := range []string{strings.Replace(path, CoreWorkspace, LabWorkspace, 1), path + "?ignored=true"} {
		r := f.do("POST", badPath, body, 0, true)
		if r.Code != 404 && r.Code != 400 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	other := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[other][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, other)
	if r := f.do("POST", path, body, 0, true); r.Code != 404 {
		t.Fatal("foreign site review allowed", r.Code)
	}
	restore()
	oldHash := Str(definition, "definition_hash")
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	if r := f.do("POST", path, body, 0, true); r.Code != 412 {
		t.Fatal("stale client definition allowed", oldHash, r.Code)
	}
	body["collector_definition_hash"] = Str(monitoringProfile(source, "collector_config"), "definition_hash")
	if r := f.do("POST", path, body, 0, true); r.Code != 200 || Str(decodeObject(t, r), "validation_code") != "configuration_mismatch" {
		t.Fatal("old batch mislabeled current", r.Code, r.Body.String())
	}
}

func TestCollectorReplayReviewRejectsMalformedAndOversizedReview(t *testing.T) {
	f, source, _ := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/replay-review"
	for _, raw := range []string{`{}`, `{"metrics":[],"metrics":[]}`, `{"Metrics":[]}`, strings.Repeat(" ", maxCollectorReplayBytes+1) + `{"metrics":[]}`, `{"metrics":[{"timestamp":1.5}]}`} {
		before := collectorDomainSnapshot(t, f)
		response := f.do("POST", path, Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": raw}, 0, true)
		if response.Code != 400 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal(response.Code, response.Body.String())
		}
	}
}
