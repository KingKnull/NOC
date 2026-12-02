package platform

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type requestMetric struct {
	Count   uint64
	Seconds float64
	Buckets [8]uint64
}
type processMetrics struct {
	mu       sync.Mutex
	started  time.Time
	requests map[string]*requestMetric
	ingress  map[string]uint64
}

var requestBuckets = [8]float64{.005, .01, .025, .05, .1, .25, 1, 5}

func newProcessMetrics() *processMetrics {
	return &processMetrics{started: time.Now(), requests: map[string]*requestMetric{}, ingress: map[string]uint64{}}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}
func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(body)
}
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type flushStatusWriter struct{ *statusWriter }

func (w *flushStatusWriter) Flush() {
	_ = w.FlushError()
}
func (w *flushStatusWriter) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}
func metricRoute(r *http.Request) string {
	pattern := r.Pattern
	if pattern == "" {
		return "unmatched"
	}
	if strings.Contains(pattern, "/stream") || strings.Contains(pattern, "/health/") || pattern == "GET /metrics" || pattern == "/" {
		return ""
	}
	// Patterns come from ServeMux, so resource IDs/query text never become labels.
	return pattern
}
func (m *processMetrics) observe(r *http.Request, status int, elapsed time.Duration) {
	route := metricRoute(r)
	if route == "" {
		return
	}
	if status == 0 {
		status = 200
	}
	class := strconv.Itoa(status/100) + "xx"
	if status < 100 || status > 599 {
		class = "other"
	}
	key := route + "\x00" + class
	m.mu.Lock()
	defer m.mu.Unlock()
	metric := m.requests[key]
	if metric == nil {
		metric = &requestMetric{}
		m.requests[key] = metric
	}
	metric.Count++
	seconds := elapsed.Seconds()
	metric.Seconds += seconds
	for i, bound := range requestBuckets {
		if seconds <= bound {
			metric.Buckets[i]++
		}
	}
}
func (m *processMetrics) observeIngress(items []Object) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range items {
		outcome := Str(item, "disposition")
		if outcome == "retry" {
			if Str(item, "code") == "workspace_paused" {
				outcome = "retry_paused"
			} else {
				outcome = "retry_dependency"
			}
		}
		if outcome == "rejected" {
			if Str(item, "code") == "event_conflict" {
				outcome = "conflict"
			} else {
				outcome = "invalid"
			}
		}
		switch outcome {
		case "accepted", "duplicate", "quarantined", "retry_paused", "retry_dependency", "conflict", "invalid":
			m.ingress[outcome]++
		}
	}
}
func (m *processMetrics) render() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out strings.Builder
	fmt.Fprintf(&out, "# HELP noc_process_start_time_seconds Process metrics initialization timestamp. Counters reset on restart.\n# TYPE noc_process_start_time_seconds gauge\nnoc_process_start_time_seconds %.3f\n", float64(m.started.UnixMilli())/1000)
	out.WriteString("# HELP noc_http_requests_total API requests by registered route and HTTP status class; streams/probes/metrics/static assets excluded.\n# TYPE noc_http_requests_total counter\n")
	keys := []string{}
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := strings.Split(key, "\x00")
		fmt.Fprintf(&out, "noc_http_requests_total{route=%q,status_class=%q} %d\n", parts[0], parts[1], m.requests[key].Count)
	}
	out.WriteString("# HELP noc_http_request_duration_seconds API request duration; same exclusions as request counters.\n# TYPE noc_http_request_duration_seconds histogram\n")
	for _, key := range keys {
		parts := strings.Split(key, "\x00")
		metric := m.requests[key]
		for i, bound := range requestBuckets {
			fmt.Fprintf(&out, "noc_http_request_duration_seconds_bucket{route=%q,status_class=%q,le=%q} %d\n", parts[0], parts[1], strconv.FormatFloat(bound, 'g', -1, 64), metric.Buckets[i])
		}
		fmt.Fprintf(&out, "noc_http_request_duration_seconds_bucket{route=%q,status_class=%q,le=\"+Inf\"} %d\nnoc_http_request_duration_seconds_sum{route=%q,status_class=%q} %.9f\nnoc_http_request_duration_seconds_count{route=%q,status_class=%q} %d\n", parts[0], parts[1], metric.Count, parts[0], parts[1], metric.Seconds, parts[0], parts[1], metric.Count)
	}
	out.WriteString("# HELP noc_ingress_items_total Authenticated bounded event items by observed receipt disposition; retry is not durable acceptance.\n# TYPE noc_ingress_items_total counter\n")
	for _, outcome := range []string{"accepted", "duplicate", "quarantined", "invalid", "conflict", "retry_paused", "retry_dependency"} {
		fmt.Fprintf(&out, "noc_ingress_items_total{outcome=%q} %d\n", outcome, m.ingress[outcome])
	}
	return out.String()
}
func metricGauge(out *strings.Builder, name, help string, value any) {
	fmt.Fprintf(out, "# HELP %s %s\n# TYPE %s gauge\n%s %v\n", name, help, name, name, value)
}
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	expected := os.Getenv("NOC_METRICS_TOKEN")
	if len(expected) < 24 {
		problem(w, 404, "not_found", "The endpoint is unavailable.")
		return
	}
	header := r.Header.Get("Authorization")
	provided := strings.TrimPrefix(header, "Bearer ")
	if !strings.HasPrefix(header, "Bearer ") || len(provided) > 128 || subtle.ConstantTimeCompare([]byte(HashToken(expected)), []byte(HashToken(provided))) != 1 {
		problem(w, 401, "invalid_metrics_identity", "Metrics authentication failed.")
		return
	}
	ctx, cancel := boundedHealthContext(r.Context())
	defer cancel()
	var out strings.Builder
	out.WriteString(s.instrumentation.render())
	s.Store.appendDatabaseMetrics(&out)
	s.appendNativeCapacityMetrics(&out)
	if s.Logs != nil {
		metricGauge(&out, "noc_logs_process_indexed_events", "Log events confirmed indexed by this process since startup.", s.Logs.Indexed.Load())
		metricGauge(&out, "noc_logs_process_worker_failures", "Log worker failures observed by this process since startup.", s.Logs.Failed.Load())
		metricGauge(&out, "noc_logs_process_rejected_items", "Authenticated rejected ingestion items observed by this process since startup.", s.Logs.IngestionRejected.Load())
		metricGauge(&out, "noc_logs_rejection_counter_unavailable", "Rejected item counters that could not be durably committed by this process.", s.Logs.RejectionCounterUnavailable.Load())
		metricGauge(&out, "noc_logs_process_search_failures", "Log search failures observed by this process since startup.", s.Logs.SearchFailed.Load())
		if usage, err := s.Logs.Journal.Usage(ctx); err == nil {
			metricGauge(&out, "noc_logs_journal_bytes", "Protected journal admission bytes including conservative reservations.", usage.Bytes)
			metricGauge(&out, "noc_logs_journal_capacity_bytes", "Configured protected journal byte capacity.", usage.MaxBytes)
			metricGauge(&out, "noc_logs_evidence_bytes", "Separately protected preserved evidence bytes.", usage.EvidenceBytes)
			metricGauge(&out, "noc_logs_unconfirmed_files", "Legacy ambiguous journal files retained for reconciliation.", usage.UnconfirmedFiles)
			metricGauge(&out, "noc_logs_journal_measurement_up", "Whether protected journal measurement succeeded.", 1)
		} else {
			metricGauge(&out, "noc_logs_journal_measurement_up", "Whether protected journal measurement succeeded.", 0)
		}
	}
	up := 1
	if s.Store.Pool != nil && s.Store.Pool.Ping(ctx) != nil {
		up = 0
	}
	metricGauge(&out, "noc_database_up", "Current database reachability; missing backlog samples on failure are unknown, not zero.", up)
	if up == 1 {
		health, err := s.Store.WorkerHealth(ctx)
		if err != nil {
			metricGauge(&out, "noc_backlog_measurement_up", "Whether durable queue and worker measurements succeeded.", 0)
		} else {
			metricGauge(&out, "noc_backlog_measurement_up", "Whether durable queue and worker measurements succeeded.", 1)
			for _, item := range []struct{ Name, Help, Key string }{
				{"noc_event_workers_alive", "Event-worker scan heartbeats within 30 seconds.", "event_workers"},
				{"noc_coverage_workers_alive", "Coverage-worker scan heartbeats within 30 seconds.", "coverage_workers"},
				{"noc_coverage_assets_due", "Active assets waiting for scheduled coverage evaluation.", "coverage_due_assets"},
				{"noc_coverage_assets_paused", "Retained coverage schedules in inactive workspaces.", "coverage_paused_assets"},
				{"noc_coverage_oldest_due_age_seconds", "Age of the oldest active coverage evaluation deadline; excludes paused workspaces.", "oldest_coverage_due_age_seconds"},
				{"noc_paging_workers_alive", "Paging-worker scan heartbeats within 30 seconds.", "paging_workers"},
				{"noc_event_queue_pending", "All accepted pending/leased event jobs, including inactive workspaces.", "pending_event_jobs"},
				{"noc_event_queue_paused", "Accepted jobs belonging to inactive workspaces.", "paused_event_jobs"},
				{"noc_event_queue_oldest_due_age_seconds", "Age of the oldest mutable scheduler deadline; leases may change it.", "oldest_due_age_seconds"},
				{"noc_event_queue_oldest_accepted_age_seconds", "Age of the oldest original admission or replay admission, independent of lease resets.", "oldest_accepted_job_age_seconds"},
				{"noc_event_queue_overdue_publication", "Accepted work still pending more than 5 seconds; includes paused work and unresolved actionable classification.", "overdue_publication_jobs"},
			} {
				metricGauge(&out, item.Name, item.Help, health[item.Key])
			}
		}
	} else {
		metricGauge(&out, "noc_backlog_measurement_up", "Whether durable queue and worker measurements succeeded.", 0)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(out.String()))
}
