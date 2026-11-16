package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/logintel"
)

// Actual restricted SQL plus an explicitly fault-injected backend. The full
// standalone case independently exercises actual backend visibility.
func TestLogIndexBatchPostgresRollbackAndUnlockedBackend(t *testing.T) {
	if os.Getenv("NOC_TEST_LOG_INDEX_BATCH") != "disposable-lab" {
		t.Skip("explicit isolated PostgreSQL17 index batch lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewer := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	NewAuth(store)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(t.TempDir(), "originals"), Key: bytes.Repeat([]byte{7}, 32), MaxBytes: 8 << 20, MaxEvents: 200})
	if err != nil {
		t.Fatal(err)
	}
	base := &logTestBackend{events: map[string]logintel.Event{}}
	backend := &logReliabilityBackend{logTestBackend: base}
	server := &Server{Store: store, Logs: &LogRuntime{Journal: journal, Backend: backend}}
	source := NewObject(time.Now(), Object{"name": "Labelled SQL batch fixture", "state": "enabled", "site": "lab", "created_by": BootstrapUser, "approved_by": reviewer})
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.logPut(ctx, "source", source, 0) }); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	for i := 0; i < 100; i++ {
		age := 24 * time.Hour
		if i >= 50 {
			age = time.Minute
		}
		at := now.Add(-age)
		event, err := logintel.Normalize([]byte(fmt.Sprintf("labelled SQL batch event %d", i)), logintel.NormalizeOptions{EventID: ID(), WorkspaceID: CoreWorkspace, Site: "lab", SourceID: Str(source, "id"), ReceivedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := journal.Put(ctx, event); err != nil {
			t.Fatal(err)
		}
		row := NewObject(at, Object{"id": event.EventID, "source_id": event.SourceID, "site": "lab", "payload_sha256": event.RawSHA256, "state": "staged", "due_at": Stamp(at)})
		row["id"] = event.EventID
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.logPut(ctx, "receipt", row, 0) }); err != nil {
			t.Fatal(err)
		}
	}
	var selected []Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { var err error; selected, err = tx.logWork(ctx, "receipt", 80); return err }); err != nil {
		t.Fatal(err)
	}
	old, recent := 0, 0
	for _, row := range selected {
		at, _ := time.Parse(time.RFC3339Nano, Str(row, "created_at"))
		if at.Before(now.Add(-time.Hour)) {
			old++
		} else {
			recent++
		}
	}
	if old != 40 || recent != 40 {
		t.Fatal("SQL eligibility cohorts changed", old, recent)
	}
	// Fail the last selected row to prove the actual writer rolls back all80
	// updates rather than retaining a partially claimed/published batch.
	if _, err := owner.Exec(ctx, `CREATE FUNCTION fixture_index_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'labelled batch failure'; END $$`); err != nil {
		t.Fatal(err)
	}
	failAt := Str(selected[79], "id")
	installFailure := func(state string) {
		t.Helper()
		_, err := owner.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER fixture_index_failure BEFORE UPDATE ON log_records FOR EACH ROW WHEN (NEW.kind='receipt' AND NEW.id='%s'::uuid AND NEW.data->>'state'='%s') EXECUTE FUNCTION fixture_index_failure()`, failAt, state))
		if err != nil {
			t.Fatal(err)
		}
	}
	removeFailure := func() {
		t.Helper()
		if _, err := owner.Exec(ctx, `DROP TRIGGER fixture_index_failure ON log_records`); err != nil {
			t.Fatal(err)
		}
	}
	states := func(expected map[string]int) {
		t.Helper()
		actual := map[string]int{}
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			rows, err := tx.sql.Query(ctx, `SELECT data->>'state',count(*) FROM log_records WHERE workspace_id=$1 AND kind='receipt' GROUP BY data->>'state'`, CoreWorkspace)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var state string
				var count int
				if err := rows.Scan(&state, &count); err != nil {
					return err
				}
				actual[state] = count
			}
			return rows.Err()
		}); err != nil || string(Marshal(actual)) != string(Marshal(expected)) {
			t.Fatal("SQL batch states", actual, expected, err)
		}
	}
	installFailure("indexing")
	start := time.Now()
	if err := server.indexLogReceipts(ctx, CoreWorkspace, selected); err == nil || backend.writes != 0 {
		t.Fatal("claim failure did not roll back before backend", err, backend.writes)
	}
	claimFailureSeconds := time.Since(start).Seconds()
	states(map[string]int{"staged": 100})
	removeFailure()
	// A competing SQL commit must acquire the same cursor while Write is active.
	// This fails with a2s deadline if any writer transaction holds that lock.
	var cursorAccessSeconds float64
	backend.writeHook = func(writeCtx context.Context, events []logintel.Event) error {
		if len(events) != 80 {
			return errors.New("full batch absent")
		}
		probeCtx, stop := context.WithTimeout(writeCtx, 2*time.Second)
		defer stop()
		start := time.Now()
		err := store.With(probeCtx, CoreWorkspace, func(tx *Tx) error {
			var accepted int
			if err := tx.sql.QueryRow(probeCtx, `SELECT count(*) FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND data->>'state'='indexing' AND data->>'acceptance_committed'='true'`, CoreWorkspace).Scan(&accepted); err != nil {
				return err
			}
			if accepted != 80 {
				return errors.New("acceptance not committed before backend")
			}
			_, err := tx.sql.Exec(probeCtx, `UPDATE ui_cursors SET cursor=cursor WHERE workspace_id=$1`, CoreWorkspace)
			return err
		})
		cursorAccessSeconds = time.Since(start).Seconds()
		return err
	}
	installFailure("indexed")
	if err := server.indexLogReceipts(ctx, CoreWorkspace, selected); err == nil || backend.writes != 1 || len(base.events) != 80 || server.Logs.Indexed.Load() != 0 {
		t.Fatal("ambiguous final batch failure", err, backend.writes, len(base.events), server.Logs.Indexed.Load())
	}
	states(map[string]int{"indexing": 80, "staged": 20})
	removeFailure()
	// A restarted writer cannot reuse committed claims until expiry.
	if err := server.indexLogReceipts(ctx, CoreWorkspace, selected); err != nil || backend.writes != 1 {
		t.Fatal("live claims were reused", err, backend.writes)
	}
	now = now.Add(time.Minute)
	resumed := &Server{Store: store, Logs: server.Logs}
	for i := 0; i < 2; i++ {
		backend.writeHook = nil
		if err := resumed.logCycle(ctx, CoreWorkspace); err != nil {
			t.Fatal("SQL restart retry failed", err)
		}
	}
	states(map[string]int{"indexed": 100})
	if len(base.events) != 100 || server.Logs.Indexed.Load() != 100 {
		t.Fatal("SQL retry changed identity or count")
	}
	t.Log("SENTINEL_INDEX_BATCH_SQL_EVIDENCE " + string(Marshal(Object{"runtime_nonowner": true, "selected": 80, "oldest": old, "recent": recent, "claim_transaction_rollback": true, "final_transaction_rollback": true, "acceptance_before_backend": true, "stable_identity_expired_claim_retry": true, "backend_wait_cursor_unlocked": true, "cursor_access_seconds": cursorAccessSeconds, "failed_full_claim_seconds": claimFailureSeconds, "scope": "restricted SQL, real originals; injected backend and SQL failures, not actual backend capacity"})))
}
