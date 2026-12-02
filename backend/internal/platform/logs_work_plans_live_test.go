package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
)

func TestLogWorkRetainedPlansLive(t *testing.T) {
	if os.Getenv("NOC_TEST_LOG_WORK_PLANS") != "disposable-lab" {
		t.Skip("explicit disposable log-work SQL plan lab required")
	}
	lab := newPooledWorkspaceLab(t, 1)
	now := time.Date(2026, 12, 2, 1, 0, 0, 123456000, time.UTC)
	oracle := map[string]string{}
	if err := json.Unmarshal(schema046LogWorkQueries, &oracle); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"terminal", "active_due", "active_future", "staged_fresh", "legacy_due", "mixed_due"} {
		ws := ID()
		if _, err := lab.owner.Exec(lab.ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Labelled log-work plan cohort')", ws); err != nil {
			t.Fatal(err)
		}
		values := make([][]any, 0, 10000)
		for i := 0; i < 10000; i++ {
			id, state := ID(), "accepted"
			due := now.Add(-time.Minute)
			created := now.Add(-24*time.Hour + time.Duration(i)*time.Second)
			if scenario == "terminal" {
				state = "indexed"
			}
			if scenario == "active_future" {
				due = now.Add(24 * time.Hour)
			}
			if scenario == "staged_fresh" {
				state, created = "staged", now.Add(-10*time.Second)
			}
			dueText, createdText := Stamp(due), Stamp(created)
			if scenario == "legacy_due" || scenario == "mixed_due" && i%5 == 0 {
				dueText, createdText = due.Format("2006-01-02 15:04:05-07:00"), created.Format("2006-01-02 15:04:05-07:00")
			}
			row := Object{"id": id, "workspace_id": ws, "site": "Fixture", "version": 1, "state": state,
				"due_at": dueText, "created_at": createdText, "updated_at": Stamp(now), "padding": strings.Repeat("x", 1024),
				"fixture": "Synthetic query-plan receipt; not an admitted or indexed real event"}
			values = append(values, []any{ws, id, "receipt", Marshal(row), int64(1)})
		}
		if _, err := lab.owner.CopyFrom(lab.ctx, pgx.Identifier{"log_records"}, []string{"workspace_id", "id", "kind", "data", "version"}, pgx.CopyFromRows(values)); err != nil {
			t.Fatal(err)
		}
		seedLogWorkFixture(t, lab, ws, "rule", "enabled", Stamp(now.Add(-time.Minute)), Stamp(now.Add(-time.Hour)), 0)
		if _, err := lab.owner.Exec(lab.ctx, "ANALYZE log_records"); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			for _, kind := range []string{"receipt", "rule"} {
				limit, states, oldQuery := 80, "'staged','accepted','indexing'", oracle["receipt_fair"]
				if kind == "rule" {
					limit, states, oldQuery = 1, "'enabled'", oracle["single"]
				}
				if err := lab.store.With(lab.access(lab.ctx, ws), ws, func(tx *Tx) error {
					tx.now = now
					if _, err := tx.sql.Exec(lab.ctx, "SELECT set_config('plan_cache_mode',$1,true)", mode); err != nil {
						return err
					}
					before, err := logWorkOracle(lab.ctx, tx, kind, limit)
					if err != nil {
						return err
					}
					after, err := tx.logWork(lab.ctx, kind, limit)
					if err != nil {
						return err
					}
					for _, rows := range [][]Object{before, after} {
						sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") < Str(rows[j], "id") })
					}
					if !reflect.DeepEqual(before, after) || len(after) > limit {
						return fmt.Errorf("plan cohort selection differs: %s/%s/%s", scenario, mode, kind)
					}
					for _, variant := range []struct{ name, query string }{{"schema046_oracle", oldQuery}, {"schema047_current", logWorkQuery(kind, limit)}} {
						if _, err := tx.sql.Exec(lab.ctx, "PREPARE owned_log_work_plan(uuid,text,text[],integer,timestamptz) AS "+variant.query); err != nil {
							return err
						}
						// All literals are generated fixture UUIDs, fixed enum values or
						// a formatted fixed fixture clock. Product SQL stays parameterized.
						query := fmt.Sprintf("EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE owned_log_work_plan('%s','%s',ARRAY[%s],%d,'%s')", ws, kind, states, limit, Stamp(now))
						var plan []byte
						if err := tx.sql.QueryRow(lab.ctx, query).Scan(&plan); err != nil {
							return err
						}
						if _, err := tx.sql.Exec(lab.ctx, "DEALLOCATE owned_log_work_plan"); err != nil {
							return err
						}
						t.Logf("LOG_WORK_PLAN %s", Marshal(Object{"case": scenario, "workspace_rows": 10000, "kind": kind, "variant": variant.name,
							"schema": dbschema.Current, "mode": mode, "selected_rows": len(after), "plan": json.RawMessage(plan)}))
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var catalog []byte
	if err := lab.owner.QueryRow(lab.ctx, `SELECT jsonb_build_object(
 'schema',(SELECT max(version) FROM schema_migrations),
 'tables',(SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r'),
 'columns',(SELECT count(*) FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid WHERE c.relnamespace='public'::regnamespace AND c.relkind='r' AND a.attnum>0 AND NOT a.attisdropped),
 'indexes',(SELECT count(*) FROM pg_indexes WHERE schemaname='public'),
 'functions',(SELECT count(*) FROM pg_proc WHERE pronamespace='public'::regnamespace),
 'log_heap_bytes',pg_relation_size('log_records'), 'log_indexes_bytes',pg_indexes_size('log_records'))`).Scan(&catalog); err != nil {
		t.Fatal(err)
	}
	t.Logf("LOG_WORK_CATALOG %s", catalog)
}
