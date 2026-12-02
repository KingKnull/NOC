package platform

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestDatabasePolicyConfigurationAndErrorIdentity(t *testing.T) {
	t.Setenv("NOC_DATABASE_ACQUIRE_TIMEOUT", "")
	t.Setenv("NOC_DATABASE_ADMISSION_TIMEOUT", "")
	p, err := databaseLimitsFromEnv()
	if err != nil || p.acquire != 5*time.Second || p.admission != 5*time.Second {
		t.Fatal("unconfigured admission defaults differ", p, err)
	}
	for _, key := range []string{"NOC_DATABASE_ACQUIRE_TIMEOUT", "NOC_DATABASE_ADMISSION_TIMEOUT"} {
		for _, value := range []string{"0", "-1s", "99ms", "5m1s", "private-configuration-marker"} {
			t.Setenv(key, value)
			_, err := databaseLimitsFromEnv()
			if err == nil || err.Error() != "invalid "+key+": use a duration between 100ms and 5m" {
				t.Fatal("bad admission configuration was accepted/disclosed", key)
			}
		}
		for _, value := range []string{"100ms", "1.5s", "5m"} {
			t.Setenv(key, value)
			if _, err := databaseLimitsFromEnv(); err != nil {
				t.Fatal("bounded admission configuration rejected", key, err)
			}
		}
		t.Setenv(key, "")
	}
	parent, cancelParent := context.WithCancel(context.Background())
	cancelParent()
	bounded, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if err := databaseAdmissionError(parent, bounded, context.DeadlineExceeded); err != context.Canceled {
		t.Fatal("caller cancellation lost", err)
	}
	if err := databaseAdmissionError(context.Background(), bounded, context.DeadlineExceeded); !errors.Is(err, ErrDatabaseBusy) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("internal budget did not retain typed identity", err)
	}
	constraint := &pgconn.PgError{Code: "23505", Message: "private-error-marker"}
	if err := databaseAdmissionError(parent, bounded, constraint); err != constraint {
		t.Fatal("unrelated SQL failure replaced by timing", err)
	}
	if err := databaseAdmissionError(parent, bounded, ErrNotFound); err != ErrNotFound {
		t.Fatal("unrelated domain error replaced by timing", err)
	}
	w := httptest.NewRecorder()
	failure(w, databaseAdmissionError(context.Background(), bounded, context.DeadlineExceeded))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "database_busy") || w.Header().Get("Retry-After") != "" {
		t.Fatal("busy response lost safe transient semantics", w.Code)
	}
}

func TestDatabaseMetricsBoundedClassificationAndRace(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{nil, "success"}, {ErrDatabaseBusy, "admission_timeout"}, {context.Canceled, "canceled"}, {context.DeadlineExceeded, "deadline"},
		{&pgconn.PgError{Code: "40P01"}, "deadlock"}, {&pgconn.PgError{Code: "40001"}, "serialization"},
		{&pgconn.PgError{Code: "23505"}, "constraint"}, {&pgconn.PgError{Code: "42501"}, "permission"},
		{&pgconn.PgError{Code: "28P01"}, "authentication"}, {io.EOF, "connection"},
		{&pgconn.PgError{Code: "55P03"}, "lock_unavailable"}, {&pgconn.PgError{Code: "57014"}, "query_canceled"},
		{ErrRecoveryQuarantined, "recovery_quarantined"}, {ErrConflict, "conflict"}, {ErrNotFound, "not_found"}, {ErrWorkspaceInactive, "workspace_paused"},
		{errors.New("private-error-marker"), "other"},
	} {
		if got := databaseErrorNames[databaseErrorClass(test.err)]; got != test.want {
			t.Fatal("fixed result classifier differs", got, test.want)
		}
	}
	var metrics databaseMetrics
	var group sync.WaitGroup
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 200; j++ {
				metrics.operationStart(dbQuery)
				metrics.withStart()
				metrics.phase(dbPhaseCallback, time.Millisecond)
				metrics.operationEnd(dbQuery, time.Millisecond, nil)
				metrics.withEnd(dbWithCommitted, time.Millisecond, nil)
				_ = metrics.snapshot()
			}
		}()
	}
	group.Wait()
	s := metrics.snapshot()
	if s.operations[dbQuery].count != 3200 || s.phases[dbPhaseCallback].count != 3200 || s.outcomes[dbWithCommitted] != 3200 || s.inflight[dbQuery] != 0 || s.withInflight != 0 {
		t.Fatal("concurrent observations lost or left in flight")
	}
	trace := &databaseTracer{metrics: &metrics}
	ctx := trace.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT private-query-marker", Args: []any{"private-bind-marker"}})
	trace.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: &pgconn.PgError{Code: "40P01", Message: "private-error-marker"}})
	s = metrics.snapshot()
	if s.operationErrors[dbQuery][databaseErrorClass(&pgconn.PgError{Code: "40P01"})] != 1 {
		t.Fatal("traced deadlock not classified")
	}
	metrics.withStart()
	metrics.withEnd(dbWithPanic, time.Millisecond, nil)
	if metrics.snapshot().withErrors[17] != 1 {
		t.Fatal("panic with no normal return counted as success")
	}
	store := NewMemory()
	var text strings.Builder
	store.appendDatabaseMetrics(&text)
	if !strings.Contains(text.String(), "noc_database_pool_configured 0") || strings.Contains(text.String(), "noc_database_operation_duration_seconds") {
		t.Fatal("memory mode fabricated PostgreSQL observations")
	}
}

func TestWorkerMetricsBindingAndActualIdentity(t *testing.T) {
	t.Setenv("NOC_WORKER_METRICS_ADDR", "")
	t.Setenv("NOC_METRICS_TOKEN", "")
	if server, err := WorkerMetricsServer(nil); err != nil || server != nil {
		t.Fatal("worker listener appeared without opt-in", err)
	}
	for _, address := range []string{"0.0.0.0:9000", "[::]:9000", "localhost:9000", "192.0.2.1:9000", "127.0.0.1:private-address-marker"} {
		t.Setenv("NOC_WORKER_METRICS_ADDR", address)
		if _, err := WorkerMetricsServer(NewMemory()); err == nil || strings.Contains(err.Error(), "private-address-marker") {
			t.Fatal("unsafe worker binding accepted/disclosed")
		}
	}
	t.Setenv("NOC_WORKER_METRICS_ADDR", "127.0.0.1:0")
	if _, err := WorkerMetricsServer(NewMemory()); err == nil {
		t.Fatal("worker exporter allowed missing installation identity")
	}
	token := "private-worker-metrics-identity-fixture"
	t.Setenv("NOC_METRICS_TOKEN", token)
	server, err := WorkerMetricsServer(NewMemory())
	if err != nil {
		t.Fatal(err)
	}
	if server.WriteTimeout <= 3*time.Second || server.ReadHeaderTimeout == 0 {
		t.Fatal("dedicated finite exporter lost I/O bounds")
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
		if err := <-served; err != nil && err != http.ErrServerClosed {
			t.Error(err)
		}
	})
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 4 * time.Second}
	defer client.CloseIdleConnections()
	for _, test := range []struct {
		path, bearer string
		status       int
	}{{"/metrics", "", 401}, {"/metrics", "wrong-fixture", 401}, {"/metrics", token, 200}, {"/api/v1/workspaces", token, 404}} {
		req, _ := http.NewRequest("GET", "http://"+listener.Addr().String()+test.path, nil)
		if test.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+test.bearer)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		response.Body.Close()
		if err != nil || response.StatusCode != test.status || strings.Contains(string(body), token) {
			t.Fatal("actual worker exporter identity/bounds differ", response.StatusCode, err)
		}
		if test.status == 200 && !strings.Contains(string(body), "noc_database_pool_configured 0") {
			t.Fatal("actual worker memory fixture hid unconfigured PostgreSQL")
		}
		if test.status == 401 && strings.Contains(string(body), "noc_database_pool_configured") {
			t.Fatal("unauthorized worker scrape exposed metrics")
		}
	}
}
