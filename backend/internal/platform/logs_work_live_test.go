package platform

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Exact SQL extracted before047 from the source-bound schema046 plan run.
// This oracle deliberately retains casts, parameters, fairness and NULL order.
//
//go:embed testdata/schema046_log_work_queries.json
var schema046LogWorkQueries []byte

func logWorkOracle(ctx context.Context, tx *Tx, kind string, limit int) ([]Object, error) {
	queries := map[string]string{}
	if err := json.Unmarshal(schema046LogWorkQueries, &queries); err != nil {
		return nil, err
	}
	query := queries["single"]
	if kind == "receipt" && limit > 1 {
		query = queries["receipt_fair"]
	}
	rows, err := tx.sql.Query(ctx, query, tx.WS, kind, map[string][]string{"receipt": {"staged", "accepted", "indexing"}, "rule": {"enabled"}}[kind], limit, tx.now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Object{}
	for rows.Next() {
		var raw []byte
		var row Object
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func logWorkSQLState(err error) string {
	if err == nil {
		return ""
	}
	var sql *pgconn.PgError
	if errors.As(err, &sql) {
		return sql.Code
	}
	return "non-SQL error: " + err.Error()
}

func seedLogWorkFixture(t *testing.T, lab *pooledWorkspaceLab, ws, kind, state string, due, created any, ordinal int) {
	t.Helper()
	id := ID()
	row := Object{"id": id, "workspace_id": ws, "version": 1, "site": "Fixture", "state": state,
		"due_at": due, "created_at": created, "updated_at": "2026-12-02T01:00:00Z", "fixture_ordinal": ordinal,
		"fixture_unknown": Object{"preserve": "labelled SELECT equivalence fixture"}}
	if _, err := lab.owner.Exec(lab.ctx, "INSERT INTO log_records(workspace_id,id,kind,data,version) VALUES($1,$2,$3,$4,1)", ws, id, kind, Marshal(row)); err != nil {
		t.Fatal(err)
	}
}

func TestLogWorkClockClassifiesExactSQLInstantsLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	clocks := []string{"2026-12-01T23:59:60Z", "2026-12-02T24:00:00+00:00", "2026-12-02T01:00:00.123456500Z", "2026-12-02T01:00:00.999999999Z"}
	for i := 0; i < 256; i++ {
		clock := time.Date(2+i*37%9996, time.Month(i%12+1), i%28+1, i%24, i%60, (i*7)%60, (i*7919)%1000000000, time.FixedZone("fixture", ((i%29)-14)*3600+(i%4)*900))
		clocks = append(clocks, clock.Format(time.RFC3339Nano))
	}
	comparisons := 0
	for _, zone := range []string{"UTC", "America/New_York", "Pacific/Kiritimati"} {
		for _, style := range []string{"ISO,MDY", "SQL,DMY", "German,DMY"} {
			t.Run(zone+"/"+style, func(t *testing.T) {
				if err := lab.store.With(lab.access(lab.ctx, lab.scope[0]), lab.scope[0], func(tx *Tx) error {
					if _, err := tx.sql.Exec(lab.ctx, "SELECT set_config('TimeZone',$1,true),set_config('DateStyle',$2,true)", zone, style); err != nil {
						return err
					}
					rows, err := tx.sql.Query(lab.ctx, "SELECT raw,public.log_work_clock_047(raw) IS NOT NULL AND public.log_work_clock_047(raw)=raw::timestamptz FROM unnest($1::text[]) raw", clocks)
					if err != nil {
						return err
					}
					defer rows.Close()
					for rows.Next() {
						var raw string
						var equal bool
						if err := rows.Scan(&raw, &equal); err != nil {
							return err
						}
						if !equal {
							return fmt.Errorf("classified clock differs from original SQL cast: %q", raw)
						}
						comparisons++
					}
					return rows.Err()
				}); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	if comparisons != len(clocks)*9 {
		t.Fatal("clock comparison count incomplete", comparisons)
	}
	for _, raw := range []string{"", "now", "today", "infinity", "-infinity", "2026-12-02", "2026-12-02 01:00:00+00", "2026-12-02T01:00Z", "2026-12-02T01:00:00", "12/02/2026 01:00:00+00", "0000-01-01T00:00:00Z", "2026-02-30T00:00:00Z", "2026-12-02T01:00:00+99:00"} {
		var legacy bool
		if err := lab.owner.QueryRow(lab.ctx, "SELECT public.log_work_clock_047($1) IS NULL", raw).Scan(&legacy); err != nil || !legacy {
			t.Fatal("legacy/invalid clock was assigned a stored key", raw, err)
		}
	}
	t.Logf("LOG_WORK_CLOCK_COMPARISONS %d", comparisons)
}

func TestLogWorkSelectionMatchesLegacySQLLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	now := time.Date(2026, 12, 2, 1, 0, 0, 123456000, time.UTC)
	ws := lab.scope[0]
	for i := 0; i < 270; i++ {
		state := []string{"accepted", "indexing", "staged", "indexed"}[i%4]
		due := any(Stamp(now.Add(time.Duration(i-140) * time.Second)))
		created := any(Stamp(now.Add(time.Duration(i-240) * time.Second)))
		if i%5 == 0 {
			due = "2026-12-02 00:59:00+00"
		}
		if i%7 == 0 {
			created = "2026-12-01 22:00:00 UTC"
		}
		if i%13 == 0 {
			created = nil
		}
		if i%17 == 0 {
			due = nil
		}
		if i%19 == 0 {
			due = "-infinity"
		}
		if i%23 == 0 {
			created = "infinity"
		}
		seedLogWorkFixture(t, lab, ws, "receipt", state, due, created, i)
	}
	for i, due := range []any{"2026-12-02T01:00:00.123456499Z", "2026-12-02T01:00:00.123456500Z", "2026-12-02T01:00:00.123456501Z", "2026-12-02T00:59:30Z", "12/02/2026 00:59:30+00", "2026-12-02T00:59Z"} {
		seedLogWorkFixture(t, lab, ws, "rule", "enabled", due, "2026-12-01T00:00:00Z", i)
	}
	// An invalid foreign workspace clock must not become an error or a result.
	seedLogWorkFixture(t, lab, lab.scope[1], "receipt", "accepted", "invalid foreign timestamp", "invalid foreign timestamp", 0)
	for _, zone := range []string{"UTC", "America/New_York", "Pacific/Kiritimati"} {
		for _, style := range []string{"ISO,MDY", "SQL,DMY"} {
			for _, kind := range []string{"receipt", "rule"} {
				for _, limit := range []int{0, 1, 2, 3, 7, 80, 81} {
					t.Run(fmt.Sprintf("%s/%s/%s/%d", zone, style, kind, limit), func(t *testing.T) {
						err := lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
							tx.now = now
							if _, err := tx.sql.Exec(lab.ctx, "SELECT set_config('TimeZone',$1,true),set_config('DateStyle',$2,true)", zone, style); err != nil {
								return err
							}
							expected, err := logWorkOracle(lab.ctx, tx, kind, limit)
							if err != nil {
								return err
							}
							actual, err := tx.logWork(lab.ctx, kind, limit)
							if err != nil {
								return err
							}
							if len(actual) > limit {
								return errors.New("log-work result exceeded its limit")
							}
							for _, rows := range [][]Object{expected, actual} {
								sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") < Str(rows[j], "id") })
							}
							if !reflect.DeepEqual(expected, actual) {
								return fmt.Errorf("canonical/legacy selection differs: original=%d current=%d", len(expected), len(actual))
							}
							return nil
						})
						if err != nil {
							t.Fatal(err)
						}
					})
				}
			}
		}
	}
}

func TestLogWorkLegacyInvalidAndMissingOutcomesLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	for _, input := range []struct {
		state        string
		due, created any
	}{
		{"accepted", "invalid", "2026-12-01T00:00:00Z"},
		{"accepted", "", "2026-12-01T00:00:00Z"},
		{"staged", "2026-12-01T00:00:00Z", "invalid"},
		{"accepted", "2026-12-01T00:00:00Z", "invalid"},
		{"accepted", nil, nil},
		{"accepted", "-infinity", nil},
		{"accepted", "2026-12-01T00:00:00", "2026-12-01 00:00:00 UTC"},
	} {
		ws := ID()
		if _, err := lab.owner.Exec(lab.ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Labelled legacy-clock fixture')", ws); err != nil {
			t.Fatal(err)
		}
		seedLogWorkFixture(t, lab, ws, "receipt", input.state, input.due, input.created, 0)
		for _, limit := range []int{0, 1, 3, 80} {
			err := lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
				tx.now = time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
				if _, err := tx.sql.Exec(lab.ctx, "SAVEPOINT log_work_oracle"); err != nil {
					return err
				}
				expected, originalErr := logWorkOracle(lab.ctx, tx, "receipt", limit)
				if _, err := tx.sql.Exec(lab.ctx, "ROLLBACK TO SAVEPOINT log_work_oracle"); err != nil {
					return err
				}
				actual, actualErr := tx.logWork(lab.ctx, "receipt", limit)
				if _, err := tx.sql.Exec(lab.ctx, "ROLLBACK TO SAVEPOINT log_work_oracle; RELEASE SAVEPOINT log_work_oracle"); err != nil {
					return err
				}
				if logWorkSQLState(originalErr) != logWorkSQLState(actualErr) || !reflect.DeepEqual(expected, actual) {
					return fmt.Errorf("legacy outcome differs: original state=%s current state=%s original rows=%d current rows=%d", logWorkSQLState(originalErr), logWorkSQLState(actualErr), len(expected), len(actual))
				}
				return nil
			})
			if err != nil {
				t.Fatal(input.state, input.due, input.created, limit, err)
			}
		}
	}
}

func TestLogWorkReadinessAndReplayRejectClockDriftLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	for _, drift := range []struct{ change, restore string }{
		{"ALTER FUNCTION log_work_clock_047(text) STABLE", "ALTER FUNCTION log_work_clock_047(text) IMMUTABLE"},
		{"ALTER FUNCTION log_work_clock_047(text) SET TimeZone='America/New_York'", "ALTER FUNCTION log_work_clock_047(text) SET TimeZone='UTC'"},
	} {
		if _, err := lab.owner.Exec(lab.ctx, drift.change); err != nil {
			t.Fatal(err)
		}
		readyErr := lab.store.SchemaReady(lab.ctx)
		migrationErr := Migrate(lab.ctx, lab.owner.Config().ConnString(), "", "")
		if _, err := lab.owner.Exec(lab.ctx, drift.restore); err != nil {
			t.Fatal(err)
		}
		if readyErr == nil || migrationErr == nil || !strings.Contains(migrationErr.Error(), "log-work clock function differs") {
			t.Fatal("clock drift was admitted/replaced behind stored keys", readyErr, migrationErr)
		}
		if err := lab.store.SchemaReady(lab.ctx); err != nil {
			t.Fatal("restored clock authority did not admit", err)
		}
	}
	var original string
	if err := lab.owner.QueryRow(lab.ctx, "SELECT pg_get_functiondef('public.log_work_clock_047(text)'::regprocedure)").Scan(&original); err != nil {
		t.Fatal(err)
	}
	drifted := strings.Replace(original, "BEGIN\n", "BEGIN\n -- owned semantic-noop body drift fixture\n", 1)
	if drifted == original {
		t.Fatal("function fixture body not found")
	}
	if _, err := lab.owner.Exec(lab.ctx, drifted); err != nil {
		t.Fatal(err)
	}
	readyErr := lab.store.SchemaReady(lab.ctx)
	migrationErr := Migrate(lab.ctx, lab.owner.Config().ConnString(), "", "")
	if _, err := lab.owner.Exec(lab.ctx, original); err != nil {
		t.Fatal(err)
	}
	if readyErr == nil || migrationErr == nil || !strings.Contains(migrationErr.Error(), "log-work clock function differs") {
		t.Fatal("body drift replaced/admitted behind stored keys", readyErr, migrationErr)
	}
	if _, err := lab.owner.Exec(lab.ctx, "GRANT EXECUTE ON FUNCTION log_work_clock_047(text) TO PUBLIC"); err != nil {
		t.Fatal(err)
	}
	err := lab.store.SchemaReady(lab.ctx)
	if _, restore := lab.owner.Exec(lab.ctx, "REVOKE EXECUTE ON FUNCTION log_work_clock_047(text) FROM PUBLIC"); restore != nil {
		t.Fatal(restore)
	}
	if err == nil {
		t.Fatal("readiness admitted public clock execution")
	}
	if _, err := lab.owner.Exec(lab.ctx, "ALTER INDEX log_work_ready_047 RENAME TO fixture_hidden_log_work_ready"); err != nil {
		t.Fatal(err)
	}
	err = lab.store.SchemaReady(lab.ctx)
	if _, restore := lab.owner.Exec(lab.ctx, "ALTER INDEX fixture_hidden_log_work_ready RENAME TO log_work_ready_047"); restore != nil {
		t.Fatal(restore)
	}
	if err == nil {
		t.Fatal("readiness admitted a missing readiness index")
	}
}
