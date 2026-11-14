package platform

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestSoftwareSummariesTimestampOrderingBoundsAndIsolation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	agent := ID()
	at := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := range 18 {
			row := NewObject(tx.now, Object{"agent_id": agent, "received_at": Stamp(at.Add(time.Duration(i) * time.Nanosecond))})
			if err := tx.sentinelPut(ctx, "sentinel_software_snapshots", row, 0); err != nil {
				return err
			}
		}
		foreignAgent := NewObject(tx.now, Object{"agent_id": ID(), "received_at": Stamp(at.Add(time.Hour))})
		if err := tx.sentinelPut(ctx, "sentinel_software_snapshots", foreignAgent, 0); err != nil {
			return err
		}
		rows, err := tx.softwareSummaries(ctx, agent)
		if err != nil {
			return err
		}
		if len(rows) != 16 || Str(rows[0], "received_at") != Stamp(at.Add(17*time.Nanosecond)) || Str(rows[15], "received_at") != Stamp(at.Add(2*time.Nanosecond)) {
			t.Fatal("latest summaries ordered text or crossed agent boundary", rows)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, LabWorkspace, func(tx *Tx) error {
		rows, err := tx.softwareSummaries(ctx, agent)
		if err == nil && (rows == nil || len(rows) != 0) {
			t.Fatal("summaries crossed workspace boundary or omitted empty array", rows)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// Temporary SQL rows exercise the real summary query and its time precision,
// not typed-record storage, capture authority, RLS or installed qualification.
func TestSoftwareSummariesPostgresNanosecondsAndSecondRollover(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("explicit disposable PostgreSQL lab required")
	}
	if _, err := monitoringLoopAdmin(dsn); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	sql, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sql.Rollback(context.Background())
	if _, err = sql.Exec(ctx, `CREATE TEMP TABLE sentinel_software_snapshots(workspace_id uuid,agent_id uuid,id uuid,data jsonb) ON COMMIT DROP`); err != nil {
		t.Fatal(err)
	}
	agent := ID()
	at := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	times := []time.Time{at.Add(time.Second), at.Add(time.Second - time.Nanosecond)}
	for i := 17; i >= 0; i-- {
		times = append(times, at.Add(time.Duration(i)*time.Nanosecond))
	}
	for i, clock := range times {
		// Ascending IDs make timestamp ties produce the wrong order unless the
		// SQL preserves both nanoseconds and the preceding second boundary.
		id := fmt.Sprintf("20000000-0000-4000-8000-%012d", len(times)-i)
		if _, err = sql.Exec(ctx, `INSERT INTO sentinel_software_snapshots VALUES($1,$2,$3,$4)`, CoreWorkspace, agent, id, Marshal(Object{"id": id, "agent_id": agent, "received_at": Stamp(clock)})); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = sql.Exec(ctx, `INSERT INTO sentinel_software_snapshots VALUES($1,$2,$3,$4),($5,$6,$7,$8)`, LabWorkspace, agent, ID(), Marshal(Object{"received_at": Stamp(at.Add(time.Hour))}), CoreWorkspace, ID(), ID(), Marshal(Object{"received_at": Stamp(at.Add(time.Hour))})); err != nil {
		t.Fatal(err)
	}
	tx := &Tx{sql: sql, WS: CoreWorkspace}
	rows, err := tx.softwareSummaries(ctx, agent)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 16 {
		t.Fatal("summary bounds differ", len(rows))
	}
	for i, row := range rows {
		if Str(row, "received_at") != Stamp(times[i]) {
			t.Fatal("SQL rounded or misordered original timestamp", i, row, times[i])
		}
	}
}
