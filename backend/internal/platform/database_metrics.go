package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	dbAcquire = iota
	dbQuery
	dbBatch
	dbCopy
	dbConnect
	dbPrepare
	dbOperationCount
)

const (
	dbPhaseAcquire = iota
	dbPhaseBegin
	dbPhaseSetup
	dbPhaseWorkspace
	dbPhaseAuthorization
	dbPhaseCallback
	dbPhaseCommit
	dbPhaseRollback
	dbPhaseHold
	dbPhaseTotal
	dbPhaseCount
)

const (
	dbWithAcquireFailed = iota
	dbWithBeginFailed
	dbWithAdmissionFailed
	dbWithCallbackFailed
	dbWithCommitFailed
	dbWithCommitRolledBack
	dbWithCommitted
	dbWithPanic
	dbWithOutcomeCount
)

var databaseOperations = [dbOperationCount]string{"acquire", "query", "batch", "copy", "connect", "prepare"}
var databasePhases = [dbPhaseCount]string{"pool_acquire", "begin", "setup", "workspace_admission", "authorization", "callback", "commit", "rollback", "cursor_hold", "total"}
var databaseWithOutcomes = [dbWithOutcomeCount]string{"acquire_failed", "begin_failed", "admission_failed", "callback_failed", "commit_failed", "commit_rolled_back", "committed", "panic"}
var databaseErrorNames = [...]string{"success", "admission_timeout", "canceled", "deadline", "deadlock", "serialization", "constraint", "permission", "authentication", "connection", "lock_unavailable", "query_canceled", "recovery_quarantined", "conflict", "not_found", "workspace_paused", "other", "panic"}
var databaseBuckets = [...]float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30}

type databaseDuration struct {
	count   uint64
	seconds float64
	buckets [len(databaseBuckets)]uint64
}

func (d *databaseDuration) observe(elapsed time.Duration) {
	seconds := elapsed.Seconds()
	if seconds < 0 {
		seconds = 0
	}
	d.count++
	d.seconds += seconds
	for i, bound := range databaseBuckets {
		if seconds <= bound {
			d.buckets[i]++
		}
	}
}

type databaseMetricData struct {
	operations      [dbOperationCount]databaseDuration
	operationErrors [dbOperationCount][len(databaseErrorNames)]uint64
	phases          [dbPhaseCount]databaseDuration
	outcomes        [dbWithOutcomeCount]uint64
	withErrors      [len(databaseErrorNames)]uint64
	withInflight    int64
	inflight        [dbOperationCount]int64
	cleanup         [2]uint64
}

type databaseMetrics struct {
	mu   sync.Mutex
	data databaseMetricData
}

func (m *databaseMetrics) operationStart(operation int) {
	m.mu.Lock()
	m.data.inflight[operation]++
	m.mu.Unlock()
}
func (m *databaseMetrics) operationEnd(operation int, elapsed time.Duration, err error) {
	class := databaseErrorClass(err)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.inflight[operation]--
	m.data.operations[operation].observe(elapsed)
	m.data.operationErrors[operation][class]++
}
func (m *databaseMetrics) phase(phase int, elapsed time.Duration) {
	m.mu.Lock()
	m.data.phases[phase].observe(elapsed)
	m.mu.Unlock()
}
func (m *databaseMetrics) withStart() {
	m.mu.Lock()
	m.data.withInflight++
	m.mu.Unlock()
}
func (m *databaseMetrics) withEnd(outcome int, elapsed time.Duration, err error) {
	class := databaseErrorClass(err)
	if outcome == dbWithPanic {
		class = 17 // no normal return; never record the named nil error as success
	}
	m.mu.Lock()
	m.data.withInflight--
	m.data.phases[dbPhaseTotal].observe(elapsed)
	m.data.outcomes[outcome]++
	m.data.withErrors[class]++
	m.mu.Unlock()
}
func (m *databaseMetrics) cleanupResult(err error) {
	i := 0
	if err != nil {
		i = 1
	}
	m.mu.Lock()
	m.data.cleanup[i]++
	m.mu.Unlock()
}
func (m *databaseMetrics) snapshot() databaseMetricData {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data
}

// Labels are a closed allowlist. SQL, arguments, error messages, object IDs,
// request routes and workspace/host identities are never retained.
func databaseErrorClass(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrDatabaseBusy):
		return 1
	case errors.Is(err, context.Canceled):
		return 2
	case errors.Is(err, context.DeadlineExceeded):
		return 3
	case errors.Is(err, ErrRecoveryQuarantined):
		return 12
	case errors.Is(err, ErrConflict), errors.Is(err, ErrIdempotency):
		return 13
	case errors.Is(err, ErrNotFound):
		return 14
	case errors.Is(err, ErrWorkspaceInactive):
		return 15
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == "40P01":
			return 4
		case pg.Code == "40001":
			return 5
		case strings.HasPrefix(pg.Code, "23"):
			return 6
		case pg.Code == "42501":
			return 7
		case strings.HasPrefix(pg.Code, "28"):
			return 8
		case strings.HasPrefix(pg.Code, "08"), pg.Code == "57P01", pg.Code == "57P02", pg.Code == "57P03":
			return 9
		case pg.Code == "55P03":
			return 10
		case pg.Code == "57014":
			return 11
		}
	}
	var network net.Error
	if errors.As(err, &network) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return 9
	}
	return 16
}

func databaseHistogram(out *strings.Builder, name, label, value string, d databaseDuration) {
	for i, bound := range databaseBuckets {
		fmt.Fprintf(out, "%s_bucket{%s=%q,le=%q} %d\n", name, label, value, strconv.FormatFloat(bound, 'g', -1, 64), d.buckets[i])
	}
	fmt.Fprintf(out, "%s_bucket{%s=%q,le=\"+Inf\"} %d\n%s_sum{%s=%q} %.9f\n%s_count{%s=%q} %d\n", name, label, value, d.count, name, label, value, d.seconds, name, label, value, d.count)
}

func (s *Store) appendDatabaseMetrics(out *strings.Builder) {
	configured := 0
	if s.Pool != nil {
		configured = 1
	}
	metricGauge(out, "noc_database_pool_configured", "Whether this process has a PostgreSQL pool; memory mode is not PostgreSQL evidence.", configured)
	if s.Pool == nil {
		return
	}
	tracing := 0
	if s.sqlTracing {
		tracing = 1
	}
	metricGauge(out, "noc_database_tracing_configured", "Whether this Store installed lifecycle tracing for its pool; direct custom pools may not have tracing.", tracing)
	p := s.Pool.Stat()
	for _, item := range []struct {
		name, help string
		value      any
	}{
		{"noc_database_pool_connections", "Pool connections currently constructed, acquired or idle.", p.TotalConns()},
		{"noc_database_pool_max_connections", "Configured maximum for this process pool, not server capacity.", p.MaxConns()},
		{"noc_database_pool_acquired_connections", "Connections currently checked out, not server active-query count.", p.AcquiredConns()},
		{"noc_database_pool_idle_connections", "Idle pool connections.", p.IdleConns()},
		{"noc_database_pool_constructing_connections", "Pool connections under construction.", p.ConstructingConns()},
	} {
		metricGauge(out, item.name, item.help, item.value)
	}
	for _, item := range []struct {
		name, help string
		value      any
	}{
		{"noc_database_pool_acquires_total", "Successful pool acquisitions including internal health and direct pool calls.", p.AcquireCount()},
		{"noc_database_pool_acquire_seconds_total", "Cumulative duration of successful driver acquisitions.", p.AcquireDuration().Seconds()},
		{"noc_database_pool_empty_acquires_total", "Successful acquisitions that waited for release or construction; excludes canceled attempts.", p.EmptyAcquireCount()},
		{"noc_database_pool_empty_acquire_seconds_total", "Driver wait time for successful empty-pool acquisitions only.", p.EmptyAcquireWaitTime().Seconds()},
		{"noc_database_pool_canceled_acquires_total", "Driver acquisitions canceled by context, including deadlines.", p.CanceledAcquireCount()},
		{"noc_database_pool_new_connections_total", "New connections opened by the pool.", p.NewConnsCount()},
		{"noc_database_pool_lifetime_destroyed_total", "Connections destroyed for maximum lifetime.", p.MaxLifetimeDestroyCount()},
		{"noc_database_pool_idle_destroyed_total", "Connections destroyed for maximum idle time; not every broken connection.", p.MaxIdleDestroyCount()},
	} {
		fmt.Fprintf(out, "# HELP %s %s\n# TYPE %s counter\n%s %v\n", item.name, item.help, item.name, item.name, item.value)
	}
	d := s.database.snapshot()
	metricGauge(out, "noc_database_pool_acquire_inflight", "Traced acquisition attempts not yet settled; includes construction/preparation, not only queued waiters.", d.inflight[dbAcquire])
	metricGauge(out, "noc_database_workspace_inflight", "PostgreSQL Store.With attempts not yet settled including cleanup.", d.withInflight)
	limits := s.limits.normalized()
	metricGauge(out, "noc_database_acquire_budget_seconds", "Store.With acquisition budget; shorter caller deadlines win.", limits.acquire.Seconds())
	metricGauge(out, "noc_database_admission_budget_seconds", "Store.With begin/setup/authorization budget, not a callback/commit timeout.", limits.admission.Seconds())
	out.WriteString("# HELP noc_database_operation_duration_seconds Client lifecycle duration including row consumption; nested operation kinds overlap.\n# TYPE noc_database_operation_duration_seconds histogram\n")
	for i, operation := range databaseOperations {
		databaseHistogram(out, "noc_database_operation_duration_seconds", "operation", operation, d.operations[i])
	}
	out.WriteString("# HELP noc_database_operations_inflight Traced client lifecycles not yet completed; open rows count until closed.\n# TYPE noc_database_operations_inflight gauge\n")
	for i, operation := range databaseOperations {
		fmt.Fprintf(out, "noc_database_operations_inflight{operation=%q} %d\n", operation, d.inflight[i])
	}
	out.WriteString("# HELP noc_database_operations_total Traced client operations by bounded result class; batch counts once, not every statement.\n# TYPE noc_database_operations_total counter\n")
	for i, operation := range databaseOperations {
		for j, outcome := range databaseErrorNames {
			fmt.Fprintf(out, "noc_database_operations_total{operation=%q,outcome=%q} %d\n", operation, outcome, d.operationErrors[i][j])
		}
	}
	out.WriteString("# HELP noc_database_workspace_phase_seconds Client Store.With phase spans; total/hold/components overlap and do not sum to server execution time.\n# TYPE noc_database_workspace_phase_seconds histogram\n")
	for i, phase := range databasePhases {
		databaseHistogram(out, "noc_database_workspace_phase_seconds", "phase", phase, d.phases[i])
	}
	out.WriteString("# HELP noc_database_workspace_operations_total Store.With outcomes; commit_failed is not confirmed rollback or retry permission.\n# TYPE noc_database_workspace_operations_total counter\n")
	for i, outcome := range databaseWithOutcomes {
		fmt.Fprintf(out, "noc_database_workspace_operations_total{outcome=%q} %d\n", outcome, d.outcomes[i])
	}
	out.WriteString("# HELP noc_database_workspace_results_total Store.With return error class; independent from cleanup/commit confirmation.\n# TYPE noc_database_workspace_results_total counter\n")
	for i, outcome := range databaseErrorNames {
		fmt.Fprintf(out, "noc_database_workspace_results_total{outcome=%q} %d\n", outcome, d.withErrors[i])
	}
	fmt.Fprintf(out, "# HELP noc_database_cleanup_total Actual uncommitted-transaction rollback attempts; failure is not rollback confirmation.\n# TYPE noc_database_cleanup_total counter\nnoc_database_cleanup_total{outcome=\"confirmed\"} %d\nnoc_database_cleanup_total{outcome=\"not_confirmed\"} %d\n", d.cleanup[0], d.cleanup[1])
}
