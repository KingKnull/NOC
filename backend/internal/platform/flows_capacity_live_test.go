package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type flowStorageLab struct {
	ctx        context.Context
	f          *fixture
	owner      *pgx.Conn
	definition Object
	token      string
	now        time.Time
}

func newFlowStorageLab(t *testing.T) *flowStorageLab {
	t.Helper()
	if os.Getenv("NOC_TEST_FLOW_STORAGE") != "disposable-lab" {
		t.Skip("explicit disposable current-schema PostgreSQL flow-storage lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	t.Cleanup(cancel)
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewer := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("owned flow database unavailable")
	}
	t.Cleanup(func() { _ = owner.Close(context.Background()) })
	auth := NewAuth(store)
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "http://noc.test"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	actor := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	f := &fixture{s: server, store: store, auth: auth, cookie: actor.cookie, user: Principal{ID: BootstrapUser, CSRF: actor.csrf}, asset: ID(), connector: ID()}
	var source Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		source = NewObject(tx.now, Object{"name": "Explicit disposable flow source", "kind": "telegraf", "site": "Disposable flow site", "state": "awaiting_approval"})
		source["id"] = f.connector
		if err := tx.Put(ctx, "connectors", source, 0); err != nil {
			return err
		}
		asset := NewObject(tx.now, Object{"name": "Explicit disposable flow host", "site": "Disposable flow site", "connector_id": f.connector, "source_id": "lab:host:1", "ip": "192.0.2.10", "type": "Server", "state": "unknown"})
		asset["id"] = f.asset
		return tx.Put(ctx, "assets", asset, 0)
	}); err != nil {
		t.Fatal(err)
	}
	token := Token()
	if _, err := owner.Exec(ctx, "INSERT INTO connector_credentials(workspace_id,connector_id,token_hash,active) VALUES($1,$2,$3,true)", CoreWorkspace, f.connector, HashToken(token)); err != nil {
		t.Fatal(err)
	}
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "flow_ipfix", "asset_id": f.asset, "settings_json": string(Marshal(flowSettings())), "max_age_seconds": "180", "reason": "Explicit disposable real-SQL flow profile"})
	review := monitoringLoopSession(t, ctx, auth, reviewer)
	f.cookie, f.user = review.cookie, Principal{ID: reviewer, CSRF: review.csrf}
	source = conditionAction(t, f, source, "collector-approve", Object{})
	f.cookie, f.user = actor.cookie, Principal{ID: BootstrapUser, CSRF: actor.csrf}
	lab := &flowStorageLab{ctx: ctx, f: f, owner: owner, definition: monitoringProfile(source, "collector_config"), token: token, now: time.Now().UTC().Add(time.Second)}
	store.Clock = func() time.Time { return lab.now }
	return lab
}

func (l *flowStorageLab) send(metrics ...TelegrafMetric) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/ingest/"+l.f.connector+"/flows", bytes.NewReader(Marshal(TelegrafBatch{Metrics: metrics}))).WithContext(l.ctx)
	r.Header.Set("Authorization", "Bearer "+l.token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	l.f.s.ServeHTTP(w, r)
	return w
}

func (l *flowStorageLab) snapshot(t *testing.T) []byte {
	t.Helper()
	var raw []byte
	err := l.owner.QueryRow(l.ctx, `SELECT jsonb_build_object(
 'flow_count',(SELECT count(*) FROM flow_records),
 'flow_hash',(SELECT md5(string_agg(record_key||data::text,'' ORDER BY record_key)) FROM flow_records),
 'connector',(SELECT data FROM connectors WHERE workspace_id=$1 AND id=$2),
 'audit',(SELECT count(*) FROM audit_records),
 'changes',(SELECT count(*) FROM ui_changes),
 'observations',(SELECT count(*) FROM check_observations),
 'cursor',(SELECT cursor FROM ui_cursors WHERE workspace_id=$1))`, CoreWorkspace, l.f.connector).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFlowStorageCapacityAtomicityAndGrowthLive(t *testing.T) {
	l := newFlowStorageLab(t)
	points := []Object{}
	durations := []float64{}
	admitted := 0
	for _, target := range []int{100, 1000, 4999} {
		for admitted < target {
			count := min(100, target-admitted)
			batch := make([]TelegrafMetric, count)
			for i := range batch {
				batch[i] = flowMetric(l.definition, l.now, uint64(admitted+i+1), 9007199254740993)
			}
			at := time.Now()
			response := l.send(batch...)
			durations = append(durations, time.Since(at).Seconds())
			if response.Code != 204 {
				t.Fatal("actual flow admission failed", response.Code, response.Body.String())
			}
			admitted += count
		}
		var count, jsonBytes, columnBytes, tableBytes, indexBytes, totalBytes int64
		if err := l.owner.QueryRow(l.ctx, `SELECT count(*),sum(octet_length(data::text)),sum(pg_column_size(data)),pg_table_size('flow_records'),pg_indexes_size('flow_records'),pg_total_relation_size('flow_records') FROM flow_records`).Scan(&count, &jsonBytes, &columnBytes, &tableBytes, &indexBytes, &totalBytes); err != nil {
			t.Fatal(err)
		}
		if count != int64(target) {
			t.Fatal("retained flow count differs", count, target)
		}
		points = append(points, Object{"records": count, "json_text_bytes": jsonBytes, "stored_json_column_bytes": columnBytes, "table_toast_bytes": tableBytes, "index_bytes": indexBytes, "total_relation_bytes": totalBytes})
	}
	for _, mode := range []string{"conflict", "malformed"} {
		t.Run(mode+"_rolls_back_prior_valid_record", func(t *testing.T) {
			before := l.snapshot(t)
			bad := flowMetric(l.definition, l.now, 1, 7)
			expected := 412
			if mode == "malformed" {
				bad.Fields["in_bytes"] = json.RawMessage("1.5")
				expected = 400
			}
			response := l.send(flowMetric(l.definition, l.now, 5000, 9), bad)
			if response.Code != expected || !bytes.Equal(before, l.snapshot(t)) {
				t.Fatal("rejected flow batch changed flow/source/audit/cursor state", response.Code)
			}
		})
	}
	before := l.snapshot(t)
	var group sync.WaitGroup
	responses := make(chan int, 2)
	for _, id := range []uint64{5000, 5001} {
		group.Add(1)
		go func(id uint64) { defer group.Done(); responses <- l.send(flowMetric(l.definition, l.now, id, 5)).Code }(id)
	}
	group.Wait()
	close(responses)
	statuses := []int{}
	for status := range responses {
		statuses = append(statuses, status)
	}
	sort.Ints(statuses)
	if len(statuses) != 2 || statuses[0] != 204 || statuses[1] != 422 {
		t.Fatal("concurrent admission exceeded or missed the actual retained boundary", statuses)
	}
	var count int
	if err := l.owner.QueryRow(l.ctx, "SELECT count(*) FROM flow_records").Scan(&count); err != nil || count != flowRecordLimit {
		t.Fatal("flow cap differs", count, err)
	}
	if bytes.Equal(before, l.snapshot(t)) {
		t.Fatal("successful boundary request did not persist")
	}
	full := l.snapshot(t)
	if response := l.send(flowMetric(l.definition, l.now, 1, 9007199254740993)); response.Code != 204 || !bytes.Equal(full, l.snapshot(t)) {
		t.Fatal("exact duplicate at capacity mutated or was rejected", response.Code)
	}
	if response := l.send(flowMetric(l.definition, l.now, 6000, 1)); response.Code != 422 || !bytes.Equal(full, l.snapshot(t)) {
		t.Fatal("full flow cap mutated retained state", response.Code)
	}
	for _, query := range []string{"UPDATE flow_records SET site=site", "DELETE FROM flow_records"} {
		err := l.f.store.With(l.ctx, CoreWorkspace, func(tx *Tx) error { _, err := tx.sql.Exec(l.ctx, query); return err })
		if logWorkSQLState(err) != "42501" {
			t.Fatal("runtime could mutate retained evidence", err)
		}
	}
	var visible int
	if err := l.f.store.Pool.QueryRow(l.ctx, "SELECT count(*) FROM flow_records").Scan(&visible); err != nil || visible != 0 {
		t.Fatal("unscoped runtime saw retained flows", visible, err)
	}
	l.now = l.now.Add(25 * time.Hour)
	view := flowQuery(t, l.f, "")
	if Num(view, "retained_records") != 5000 || Num(view, "records") != 0 {
		t.Fatal("query time window became retention or stale data remained current", view)
	}
	if response := l.send(flowMetric(l.definition, l.now, 6001, 1)); response.Code != 422 {
		t.Fatal("age-only progression reclaimed retained capacity", response.Code)
	}
	t.Logf("DATABASE_FLOW_STORAGE_RESULT %s", Marshal(Object{"schema": 47, "cohorts": points, "successful_batch_seconds": durations, "concurrent_boundary_statuses": statuses, "retained_limit": count, "exact_duplicate_at_capacity_unchanged": true, "failed_batch_state_unchanged": true, "age_25h_did_not_delete_or_reclaim": true, "runtime_mutation_and_unscoped_read_denied": true, "actual_sql_and_http_handlers": true, "synthetic_decoded_flow_fixture": true, "native_exporter_vm_vl_and_enterprise_capacity": false}))
}

func TestFlowStorageSQLErrorIsSafeServerFailureLive(t *testing.T) {
	l := newFlowStorageLab(t)
	if _, err := l.owner.Exec(l.ctx, `CREATE FUNCTION fixture_flow_insert_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'private-flow-sql-error-marker' USING ERRCODE='23514'; END $$;
 CREATE TRIGGER fixture_flow_insert_failure BEFORE INSERT ON flow_records FOR EACH ROW EXECUTE FUNCTION fixture_flow_insert_failure()`); err != nil {
		t.Fatal(err)
	}
	before := l.snapshot(t)
	response := l.send(flowMetric(l.definition, l.now, 1, 10))
	if response.Code != 500 || strings.Contains(response.Body.String(), "private-flow-sql-error-marker") || strings.Contains(response.Body.String(), "SQLSTATE") || !bytes.Equal(before, l.snapshot(t)) {
		t.Errorf("SQL fault became input error, leaked internals, or changed committed state: status=%d private_marker=%t sqlstate=%t state_unchanged=%t", response.Code, strings.Contains(response.Body.String(), "private-flow-sql-error-marker"), strings.Contains(response.Body.String(), "SQLSTATE"), bytes.Equal(before, l.snapshot(t)))
	}
	t.Logf("DATABASE_FLOW_ERROR_RESULT %s", Marshal(Object{"status": response.Code, "private_marker_exposed": strings.Contains(response.Body.String(), "private-flow-sql-error-marker"), "sqlstate_exposed": strings.Contains(response.Body.String(), "SQLSTATE"), "committed_state_unchanged": bytes.Equal(before, l.snapshot(t))}))
}

func TestFlowStorageAdmissionFailureRetains503Live(t *testing.T) {
	l := newFlowStorageLab(t)
	var source Object
	if err := l.f.store.With(l.ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.Get(l.ctx, "connectors", l.f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	l.f.store.limits = databaseLimits{time.Second, 100 * time.Millisecond}
	held, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unlock := func() { once.Do(func() { close(release) }) }
	defer unlock()
	done := make(chan error, 1)
	go func() {
		done <- l.f.store.With(l.ctx, CoreWorkspace, func(*Tx) error {
			close(held)
			select {
			case <-release:
				return nil
			case <-l.ctx.Done():
				return l.ctx.Err()
			}
		})
	}()
	select {
	case <-held:
	case err := <-done:
		t.Fatal("holder did not reach its callback", err)
	case <-l.ctx.Done():
		t.Fatal(l.ctx.Err())
	}
	r := httptest.NewRequest("POST", "/api/v1/ingest/"+l.f.connector+"/flows", bytes.NewReader(Marshal(TelegrafBatch{Metrics: []TelegrafMetric{flowMetric(l.definition, l.now, 1, 5)}}))).WithContext(l.ctx)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	// The outer credential lookup is exercised by the other real SQL/HTTP
	// cases. Invoke the bound inner handler here to isolate its own admission.
	l.f.s.ingestFlows(w, r, CoreWorkspace, source, HashToken(l.token))
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if w.Code != 503 || !strings.Contains(w.Body.String(), "database_busy") || w.Header().Get("Retry-After") != "" {
		t.Fatal("inner flow handler lost transient admission semantics", w.Code)
	}
	t.Logf("DATABASE_FLOW_ADMISSION_RESULT %s", Marshal(Object{"status": w.Code, "database_busy": strings.Contains(w.Body.String(), "database_busy"), "retry_after_absent": w.Header().Get("Retry-After") == "", "bound_inner_handler_only": true}))
}
