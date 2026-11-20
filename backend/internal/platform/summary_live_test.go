package platform

import (
	"context"
	"os"
	"testing"
	"time"
)

// The SQL branch of SummaryCounts is the one that is actually served by a
// deployed instance, and it disagreed with every other reader about a state-less
// incident and about a non-boolean acknowledgement. This runs the real retained
// rows through pgx against a disposable database, because the memory fixture
// cannot fail on the SQL text: `NOT IN` over a NULL is unknown, so the row is
// dropped, and none of it is observable without PostgreSQL.
func TestSummaryCountsLivePGXAgreesWithRetainedRowSemantics(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("disposable PostgreSQL administrator absent; /summary counts unqualified")
	}
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	store, _ := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	incidents := []Object{
		{"summary": "explicit open", "state": "open", "site": "Tripoli"},
		{"summary": "no state recorded", "site": "Tripoli"},
		{"summary": "restored original", "status": "in_progress", "site": "Tripoli"},
		{"summary": "blank state", "state": "", "site": "Tripoli"},
		{"summary": "explicitly done", "state": "resolved", "site": "Tripoli"},
		{"summary": "explicitly done", "state": "closed", "site": "Tripoli"},
	}
	alerts := []Object{
		{"summary": "absent", "state": "firing", "site": "Tripoli"},
		{"summary": "bool false", "state": "firing", "acknowledged": false, "site": "Tripoli"},
		{"summary": "string false", "state": "firing", "acknowledged": "false", "site": "Tripoli"},
		{"summary": "bool true", "state": "firing", "acknowledged": true, "site": "Tripoli"},
		{"summary": "string true", "state": "firing", "acknowledged": "true", "site": "Tripoli"},
	}
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for _, row := range incidents {
			if err := tx.Put(ctx, "incidents", NewObject(now, row), 0); err != nil {
				return err
			}
		}
		for _, row := range alerts {
			if err := tx.Put(ctx, "alerts", NewObject(now, row), 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var counts Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		counts, err = tx.SummaryCounts(ctx, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// open, stateless, in_progress and blank are open; resolved and closed are not.
	if got := Num(counts, "open_incidents"); got != 4 {
		t.Fatalf("open_incidents = %d, want 4: a state-less incident must not be reported closed", got)
	}
	if got := Num(counts, "active_alerts"); got != 5 {
		t.Fatalf("active_alerts = %d, want 5", got)
	}
	if got := Num(counts, "unacknowledged_alerts"); got != 3 {
		t.Fatalf("unacknowledged_alerts = %d, want 3: absent and non-true acknowledgements are unacknowledged", got)
	}
	// Site scoping must survive the predicate change.
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		counts, err = tx.SummaryCounts(ctx, []string{"Misrata"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if Num(counts, "open_incidents") != 0 || Num(counts, "unacknowledged_alerts") != 0 {
		t.Fatalf("site scope leaked retained rows: %v", counts)
	}
}
