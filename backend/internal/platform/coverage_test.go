package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (f *fixture) monitoringAsset(t *testing.T) {
	t.Helper()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Find(context.Background(), "assets", Object{"source_id": "lab:host:1"})
		if err != nil {
			return err
		}
		f.asset, f.connector = Str(asset, "id"), Str(asset, "connector_id")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) approvedMonitoring(t *testing.T, checks string) (Object, time.Time) {
	t.Helper()
	f.monitoringAsset(t)
	ctx := context.Background()
	var asset Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(ctx, "assets", f.asset); return nil })
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset
	response := f.do("POST", path+"/monitoring-profile", Object{"profile_name": "WAN reachability", "checks_json": checks, "reason": "coverage-private-reason-8181"}, Num(asset, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	_ = json.Unmarshal(response.Body.Bytes(), &asset)
	if r := f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(asset, "version"), true); r.Code != 403 {
		t.Fatal("self approval succeeded", r.Code, r.Body.String())
	}
	second := f.coverage(t)
	restore := f.asUser(t, second)
	response = f.do("POST", path+"/approve-monitoring-profile", Object{}, Num(asset, "version"), true)
	restore()
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	_ = json.Unmarshal(response.Body.Bytes(), &asset)
	at, _ := time.Parse(time.RFC3339Nano, Str(monitoringProfile(asset, "monitoring_profile"), "activated_at"))
	return asset, at
}
func observation(asset Object, key string, at time.Time, status string) CheckObservation {
	o := CheckObservation{SchemaVersion: 1, SourceObservationID: ID(), SourceAssetID: Str(asset, "source_id"), CheckKey: key, ObservedAt: at, Status: status}
	if status == "observed" {
		sample := at
		o.SampledAt = &sample
	}
	return o
}

func TestMonitoringProfileIndependentApprovalAndCheckValidation(t *testing.T) {
	f := newFixture(t)
	f.monitoringAsset(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset + "/monitoring-profile"
	var version int64
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		o, _ := tx.Get(context.Background(), "assets", f.asset)
		version = Num(o, "version")
		return nil
	})
	for _, checks := range []string{`[]`, `[{"key":"a","max_age_seconds":59}]`, `[{"key":"a","max_age_seconds":300},{"key":"a","max_age_seconds":300}]`, `[{"key":"a","max_age_seconds":300,"url":"http://device"}]`, `[{"key":"a","max_age_seconds":300}] {}`} {
		r := f.do("POST", path, Object{"profile_name": "bad", "checks_json": checks, "reason": "validation"}, version, true)
		if r.Code != 400 {
			t.Fatal("invalid expected checks accepted", r.Code, r.Body.String())
		}
	}
	asset, _ := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	profile := monitoringProfile(asset, "monitoring_profile")
	if Num(profile, "revision") != 1 || profile["approved_by"] == profile["requested_by"] {
		t.Fatal("profile not independently approved", profile)
	}
}

func TestPeriodicCoverageOrderingDuplicateReceiptAndOriginalSamples(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300},{"key":"source:item:2","max_age_seconds":300}]`)
	now := activated.Add(20 * time.Second)
	f.store.Clock = func() time.Time { return now }
	first := observation(asset, "source:item:1", activated.Add(10*time.Second), "observed")
	r, err := f.store.Observe(ctx, CoreWorkspace, f.connector, first)
	if err != nil || Str(r, "disposition") != "accepted" {
		t.Fatal(r, err)
	}
	receipt := Str(r, "receipt_id")
	now = now.Add(time.Second)
	retry, err := f.store.Observe(ctx, CoreWorkspace, f.connector, first)
	if err != nil || Str(retry, "disposition") != "duplicate" || Str(retry, "receipt_id") != receipt {
		t.Fatal("retry not durable", retry, err)
	}
	changed := first
	changed.Status = "error"
	if _, err = f.store.Observe(ctx, CoreWorkspace, f.connector, changed); !errors.Is(err, ErrIdempotency) {
		t.Fatal("changed identity content accepted", err)
	}
	older := observation(asset, first.CheckKey, activated.Add(5*time.Second), "error")
	if r, err = f.store.Observe(ctx, CoreWorkspace, f.connector, older); err != nil || Str(r, "disposition") != "stale" {
		t.Fatal(r, err)
	}
	equal := observation(asset, first.CheckKey, first.ObservedAt, "disabled")
	if r, err = f.store.Observe(ctx, CoreWorkspace, f.connector, equal); err != nil || Str(r, "code") != "ordering_conflict" {
		t.Fatal(r, err)
	}
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		evidence, e := tx.checkEvidence(ctx, f.asset)
		if e != nil {
			return e
		}
		view := coverageView(asset, evidence, now)
		if Num(view, "expected_checks") != 2 || Num(view, "current_checks") != 1 || Str(view, "status") != "gap" {
			t.Fatal("missing expected check hidden", view)
		}
		if Str(evidence[first.CheckKey], "received_at") != Stamp(activated.Add(20*time.Second)) {
			t.Fatal("retry shifted admission evidence", evidence)
		}
		return nil
	})
	// A current collector query containing an old item sample is still a gap.
	now = activated.Add(10 * time.Minute)
	fresh := observation(asset, first.CheckKey, now, "observed")
	fresh.SampledAt = first.SampledAt
	if _, err = f.store.Observe(ctx, CoreWorkspace, f.connector, fresh); err != nil {
		t.Fatal(err)
	}
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+f.asset+"/coverage", nil, 0, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "stale_sample") || strings.Contains(response.Body.String(), `"current_checks":1`) {
		t.Fatal(response.Body.String())
	}
}

func TestObservationBindingsClockPauseAndCoverageScope(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	asset, activated := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := activated.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	cases := []struct {
		o    CheckObservation
		code string
	}{
		{observation(asset, "unexpected", now, "observed"), "unexpected_check"},
		{observation(Object{"source_id": "foreign-host"}, "source:item:1", now, "observed"), "unmapped_asset"},
		{observation(asset, "source:item:1", now.Add(2*time.Minute), "observed"), "source_clock_skew"},
	}
	for _, c := range cases {
		r, err := f.store.Observe(ctx, CoreWorkspace, f.connector, c.o)
		if err != nil || Str(r, "code") != c.code {
			t.Fatal(r, err)
		}
		retry, err := f.store.Observe(ctx, CoreWorkspace, f.connector, c.o)
		if err != nil || Str(retry, "code") != c.code {
			t.Fatal("rejected mapping not durable", retry, err)
		}
	}
	sample := observation(asset, "source:item:1", now, "observed")
	if _, err := f.store.Observe(ctx, LabWorkspace, f.connector, sample); err != ErrNotFound {
		t.Fatal("foreign connector bound", err)
	}
	second := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[second][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, second)
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+f.asset+"/coverage", nil, 0, true)
	restore()
	if response.Code != 404 {
		t.Fatal("coverage site leak", response.Body.String())
	}
	f.transitionWorkspace(t, "suspended", 1)
	if _, err := f.store.Observe(ctx, CoreWorkspace, f.connector, sample); err != ErrWorkspaceInactive {
		t.Fatal("observation bypassed suspension", err)
	}
}

func TestCoverageReportsUseExpectedDenominatorAndExcludeProfileNarrative(t *testing.T) {
	f := newFixture(t)
	asset, at := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := at.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	o := observation(asset, "source:item:1", now, "disabled")
	if _, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, o); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/reports/coverage"
	response := f.do("GET", path, nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), "coverage-private-reason-8181") || !strings.Contains(response.Body.String(), `"expected_checks":1`) || !strings.Contains(response.Body.String(), `"coverage_state":"disabled"`) {
		t.Fatal(response.Code, response.Body.String())
	}
	response = f.do("GET", path+"?format=csv", nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), "coverage-private-reason-8181") || !strings.Contains(response.Body.String(), "source:item:1") {
		t.Fatal(response.Body.String())
	}
}

func TestConcurrentObservationDeliveryCommitsOneReceipt(t *testing.T) {
	f := newFixture(t)
	asset, at := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := at.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	o := observation(asset, "source:item:1", now, "observed")
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := f.store.Observe(context.Background(), CoreWorkspace, f.connector, o)
			if err != nil {
				t.Error(err)
				return
			}
			if Str(r, "disposition") == "accepted" {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatal("duplicate receipt committed", accepted)
	}
}

func TestObservationIngressAuthenticationPerItemAndBatchLimits(t *testing.T) {
	f := newFixture(t)
	asset, at := f.approvedMonitoring(t, `[{"key":"source:item:1","max_age_seconds":300}]`)
	now := at.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	token := strings.Repeat("observation-token", 3)
	f.s.mu.Lock()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	f.s.mu.Unlock()
	path := "/api/v1/ingest/" + f.connector + "/observations"
	send := func(body any, credential string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+credential)
		result := httptest.NewRecorder()
		f.s.ServeHTTP(result, req)
		return result
	}
	o := observation(asset, "source:item:1", now, "observed")
	if r := send(Object{"observations": []CheckObservation{o}}, "wrong-token"); r.Code != 401 {
		t.Fatal("credential bypass", r.Body.String())
	}
	bad := o
	bad.SourceObservationID = ID()
	bad.SampledAt = nil
	r := send(Object{"observations": []CheckObservation{o, bad}}, token)
	if r.Code != 202 || !strings.Contains(r.Body.String(), `"disposition":"accepted"`) || !strings.Contains(r.Body.String(), `"code":"invalid_observation"`) {
		t.Fatal("per-item result failed", r.Code, r.Body.String())
	}
	if r := send(Object{"observations": []CheckObservation{o, o}}, token); r.Code != 400 {
		t.Fatal("duplicate batch accepted", r.Body.String())
	}
	if r := send(Object{"observations": []CheckObservation{}}, token); r.Code != 400 {
		t.Fatal("empty batch accepted")
	}
}
