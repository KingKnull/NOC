package platform

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (f *fixture) scrape(token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/metrics", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func TestMetricsUseIndependentAuthenticationAndFixedRouteLabels(t *testing.T) {
	f := newFixture(t)
	t.Setenv("NOC_METRICS_TOKEN", "")
	if response := f.scrape(""); response.Code != 404 {
		t.Fatal("unconfigured metrics exposed")
	}
	token := strings.Repeat("m", 32)
	t.Setenv("NOC_METRICS_TOKEN", token)
	if response := f.scrape("invalid"); response.Code != 401 {
		t.Fatal("metrics identity bypassed")
	}
	for i := 0; i < 12; i++ {
		f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets/"+ID()+"?q=private-query-marker-821", nil, 0, true)
	}
	f.do("GET", "/health/live", nil, 0, false)
	response := f.scrape(token)
	if response.Code != 200 || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatal(response.Code, response.Body.String())
	}
	for _, secret := range []string{token, CoreWorkspace, "private-query-marker-821", "GET /metrics", "GET /health/live"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Fatal("sensitive/high-cardinality metric label", secret)
		}
	}
	if !strings.Contains(response.Body.String(), `noc_http_requests_total{route="GET /api/v1/workspaces/{ws}/{kind}/{id}",status_class="4xx"} 12`) {
		t.Fatal("resource IDs did not collapse to registered route", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "noc_backlog_measurement_up 1") {
		t.Fatal("durable measurements unavailable", response.Body.String())
	}
}
func TestMetricsHistogramConcurrentRecordingAndPanicFailures(t *testing.T) {
	f := newFixture(t)
	f.s.mux.HandleFunc("GET /api/v1/failure-test", func(w http.ResponseWriter, r *http.Request) { panic("private-exception-body") })
	response := f.do("GET", "/api/v1/failure-test", nil, 0, true)
	if response.Code != 500 {
		t.Fatal("panic not recorded as API failure")
	}
	m := newProcessMetrics()
	r := httptest.NewRequest("GET", "/api/v1/workspaces/private/assets", nil)
	r.Pattern = "GET /api/v1/workspaces/{ws}/{kind}"
	var group sync.WaitGroup
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 100; j++ {
				m.observe(r, 200, 50*time.Millisecond)
				_ = m.render()
			}
		}()
	}
	group.Wait()
	output := m.render()
	if !strings.Contains(output, `noc_http_requests_total{route="GET /api/v1/workspaces/{ws}/{kind}",status_class="2xx"} 1600`) || !strings.Contains(output, `le="0.05"} 1600`) || !strings.Contains(output, `le="0.025"} 0`) {
		t.Fatal("histogram/counter lost concurrent samples", output)
	}
	if strings.Contains(f.s.instrumentation.render(), "private-exception-body") || !strings.Contains(f.s.instrumentation.render(), `route="GET /api/v1/failure-test",status_class="5xx"} 1`) {
		t.Fatal("panic failure mislabeled or exposed exception")
	}
}
func TestBacklogAdmissionAgeSurvivesLeaseAndWorkspacePause(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	_, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, f.event("backlog-age", "firing", 1))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.store.Claim(context.Background(), CoreWorkspace, "age-worker", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(12 * time.Second)
	health, err := f.store.WorkerHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if health["oldest_accepted_job_age_seconds"] != float64(12) || health["oldest_due_age_seconds"] != float64(0) || Num(health, "overdue_publication_jobs") != 1 {
		t.Fatal("lease concealed admitted backlog age", health)
	}
	f.transitionWorkspace(t, "suspended", 1)
	health, err = f.store.WorkerHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if Num(health, "paused_event_jobs") != 1 || health["oldest_accepted_job_age_seconds"] != float64(12) {
		t.Fatal("suspension concealed retained backlog", health)
	}
}
func TestIngressMetricsDoNotCountRetryAsDurableAcceptance(t *testing.T) {
	f := newFixture(t)
	token := Token()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	event := f.event("metric-ingress", "firing", 1)
	post := func(event Event) {
		r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/events", bytes.NewReader(Marshal(Object{"events": []Event{event}})))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		if w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	workspace := f.transitionWorkspace(t, "suspended", 1)
	post(event)
	f.transitionWorkspace(t, "active", Num(workspace, "version"))
	post(event)
	post(event)
	event.Severity = "invalid"
	event.SourceEventID = ID()
	post(event)
	output := f.s.instrumentation.render()
	for _, outcome := range []string{"retry_paused", "accepted", "duplicate", "invalid"} {
		if !strings.Contains(output, fmt.Sprintf("noc_ingress_items_total{outcome=%q} 1", outcome)) {
			t.Fatal("wrong durable ingress outcome", output)
		}
	}
}
