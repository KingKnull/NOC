package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func pagingReferenceClock(raw string) string {
	at, _ := time.Parse(time.RFC3339Nano, raw)
	value := new(big.Int).Mul(big.NewInt(at.Unix()), big.NewInt(1000000000))
	return value.Add(value, big.NewInt(int64(at.Nanosecond()))).String()
}

func TestPagingClockMatchesLegacyGoInstantsLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx := lab.ctx
	cases := []string{"", "invalid", "2026-02-30T00:00:00Z", "2026-01-01T00:00:60Z", "2026-01-01T24:00:00Z", "2026-01-01T00:00:00+25:00", "2026-01-01T00:00:00+01:61",
		"0000-01-01T00:00:00Z", "0000-02-29T00:00:00.000000001Z", "0001-01-01T00:00:00Z", "9999-12-31T23:59:59.999999999-24:60",
		"2026-12-02T1:02:03Z", "2026-12-02T01:02:03,123456789Z", "2026-12-02T01:02:03.12345678912345Z", "2026-12-02T01:02:03.123456499Z", "2026-12-02T01:02:03.123456500Z",
		"2026-12-02T01:02:03+24:60", "2026-12-02T01:02:03-00:60", "2026-12-02T01:02:03+00:00", "2026-12-02T01:02:03-00:00",
		"2026-12-02T01:02:03z", "2026-12-02 01:02:03Z", "2026-12-02T01:02:03.Z", "2026-12-02T01:02:03.Zjunk"}
	random := rand.New(rand.NewSource(54652))
	for i := 0; i < 1000; i++ {
		year := random.Intn(10000)
		month, day := random.Intn(14), random.Intn(34)
		hour, minute, second := random.Intn(26), random.Intn(63), random.Intn(63)
		zoneHour, zoneMinute := random.Intn(27), random.Intn(64)
		sign := "+"
		if i%2 == 0 {
			sign = "-"
		}
		fraction := fmt.Sprintf(".%09d", random.Intn(1000000000))
		if i%3 == 0 {
			fraction = strings.Replace(fraction, ".", ",", 1)
		}
		cases = append(cases, fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d%s%s%02d:%02d", year, month, day, hour, minute, second, fraction, sign, zoneHour, zoneMinute))
	}
	for _, zone := range []string{"UTC", "America/New_York", "Pacific/Kiritimati"} {
		t.Run(zone, func(t *testing.T) {
			tx, err := lab.store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			if _, err = tx.Exec(ctx, "SELECT set_config('TimeZone',$1,true),set_config('DateStyle','SQL, DMY',true)", zone); err != nil {
				t.Fatal(err)
			}
			for _, raw := range cases {
				var actual string
				if err = tx.QueryRow(ctx, "SELECT public.paging_clock_ns($1)::text", raw).Scan(&actual); err != nil {
					t.Fatalf("clock input %q: %v", raw, err)
				}
				if expected := pagingReferenceClock(raw); actual != expected {
					t.Fatalf("clock %q: SQL=%s Go=%s", raw, actual, expected)
				}
			}
		})
	}
	var immutable bool
	if err := lab.owner.QueryRow(ctx, "SELECT provolatile='i' AND NOT prosecdef FROM pg_proc WHERE oid='paging_clock_ns(text)'::regprocedure").Scan(&immutable); err != nil || !immutable {
		t.Fatal("clock volatility/security contract", err)
	}
	role := pgx.Identifier{lab.store.Pool.Config().ConnConfig.User}.Sanitize()
	if _, err := lab.owner.Exec(ctx, "REVOKE EXECUTE ON FUNCTION paging_clock_ns(text) FROM "+role); err != nil {
		t.Fatal(err)
	}
	err := lab.store.SchemaReady(ctx)
	if _, repair := lab.owner.Exec(ctx, "GRANT EXECUTE ON FUNCTION paging_clock_ns(text) TO "+role); repair != nil {
		t.Fatal(repair)
	}
	if err == nil {
		t.Fatal("readiness accepted missing clock authority")
	}
	if err = lab.store.SchemaReady(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPagingBoundedCandidatePriorityScopeAndDueLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx := lab.ctx
	now := time.Now().UTC()
	trace := &pagingCapacityTrace{}
	config := lab.store.Pool.Config()
	config.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := &Store{Pool: pool, Clock: func() time.Time { return now }}
	clocks := []string{"", "bad", "0000-02-29T00:00:00.123456789Z", "0001-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "2026-01-01T19:00:00-05:00", "2026-01-02T00:00:00.000000001Z", "2026-01-02T00:00:00.000000002Z", "2026-01-02T0:00:00,123456789Z"}
	values := [][]any{}
	expected := []Object{}
	for i := 0; i < 320; i++ {
		id := ID()
		row := Object{"id": id, "root_id": id, "stage": 0, "state": "pending", "ack_state": "awaiting", "version": 1, "ack_deadline_at": clocks[i%len(clocks)], "created_at": clocks[(i*7)%len(clocks)], "next_attempt_at": "", "lease_until": ""}
		if i%5 == 0 {
			row["state"] = "retry"
		}
		if i%7 == 0 {
			row["state"] = "dispatching"
			row["lease_until"] = Stamp(now.Add(-time.Nanosecond))
		}
		if i%11 == 0 {
			row["ack_state"] = "acknowledged"
		}
		if i%13 == 0 {
			row["next_attempt_at"] = Stamp(now.Add(time.Nanosecond))
		}
		if i%17 == 0 {
			row["state"] = "dispatching"
			row["lease_until"] = Stamp(now.Add(time.Nanosecond))
		}
		if i%19 == 0 {
			row["state"] = "cancelled"
		}
		state := Str(row, "state")
		due, _ := time.Parse(time.RFC3339Nano, Str(row, "next_attempt_at"))
		lease, _ := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
		if Str(row, "ack_state") != "acknowledged" && (state == "pending" || state == "retry" || state == "dispatching" && !lease.After(now)) && !due.After(now) {
			expected = append(expected, Clone(row))
		}
		for _, ws := range lab.scope[:2] {
			copy := Clone(row)
			copy["workspace_id"] = ws
			values = append(values, []any{ws, id, Marshal(copy), int64(1)})
		}
	}
	if _, err = lab.owner.CopyFrom(ctx, pgx.Identifier{"notifications"}, []string{"workspace_id", "id", "data", "version"}, pgx.CopyFromRows(values)); err != nil {
		t.Fatal(err)
	}
	sort.Slice(expected, func(i, j int) bool {
		for _, key := range []string{"ack_deadline_at", "created_at"} {
			a, _ := time.Parse(time.RFC3339Nano, Str(expected[i], key))
			b, _ := time.Parse(time.RFC3339Nano, Str(expected[j], key))
			if !a.Equal(b) {
				return a.Before(b)
			}
		}
		return Str(expected[i], "id") < Str(expected[j], "id")
	})
	for _, ws := range lab.scope[:2] {
		trace.reset()
		actual := []string{}
		err = store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
			return tx.pagingDispatchCandidates(ctx, func(row Object) (bool, error) {
				if Str(row, "workspace_id") != ws {
					return false, errors.New("candidate crossed workspace")
				}
				actual = append(actual, Str(row, "id"))
				return false, nil
			})
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(actual) != len(expected) {
			t.Fatal("candidate count", len(actual), len(expected))
		}
		for i, id := range actual {
			if id != Str(expected[i], "id") {
				t.Fatalf("priority mismatch at%d", i)
			}
		}
		_, _, maxRows := trace.values()
		if maxRows > pagingReadBatch {
			t.Fatal("unbounded candidate result", maxRows)
		}
	}
}

func TestPagingBoundedDispatcherPassesHeldPrefixAndSerializesClaimLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 4)
	ctx, ws := lab.ctx, lab.scope[0]
	now := time.Now().UTC()
	lab.store.Clock = func() time.Time { return now }
	people := []string{ID(), ID()}
	for i, id := range people {
		if _, err := lab.owner.Exec(ctx, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,$2,'local',$2)", id, fmt.Sprintf("paging-fixture-%s-%d", id, i)); err != nil {
			t.Fatal(err)
		}
		if _, err := lab.owner.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'engineer')", id, ws); err != nil {
			t.Fatal(err)
		}
	}
	eligible := ""
	err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		alert := NewObject(now, Object{"asset_id": lab.asset, "site": "Fixture", "state": "firing", "routing": "active", "source_severity": "critical", "severity": "critical", "classification_status": "source", "acknowledged": false})
		if err := tx.Put(ctx, "alerts", alert, 0); err != nil {
			return err
		}
		route := NewObject(now, Object{"state": "approved", "site": "Fixture", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(time.Hour)), "primary_route": "fixture.primary", "fallback_route": "fixture.fallback", "ack_timeout_seconds": 300})
		if err := tx.Put(ctx, "notification_routes", route, 0); err != nil {
			return err
		}
		duty := NewObject(now, Object{"state": "approved", "site": "Fixture", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(time.Hour)), "primary_id": people[0], "secondary_id": people[1]})
		if err := tx.Put(ctx, "oncall_schedules", duty, 0); err != nil {
			return err
		}
		for i := 0; i < 151; i++ {
			notice := notificationIntent(now, alert)
			notice["ack_deadline_at"], notice["fallback_due_at"] = Stamp(now.Add(time.Minute)), Stamp(now.Add(2*time.Minute))
			if i < 150 {
				notice["attempts"], notice["route_id"], notice["route_version"], notice["schedule_id"], notice["schedule_version"] = 1, ID(), 1, ID(), 1
			} else {
				notice["ack_deadline_at"] = Stamp(now.Add(3 * time.Minute))
				eligible = Str(notice, "id")
			}
			if err := tx.Put(ctx, "notifications", notice, 0); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pager := &testPager{}
	var group sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() { defer group.Done(); errs <- lab.store.DispatchOne(lab.access(ctx, ws), ws, ID(), pager) }()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if len(pager.sent) != 1 || pager.sent[0] != eligible {
		t.Fatal("held-prefix progress or exclusive claim failed", pager.sent)
	}
	if err = lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		row, err := tx.Get(ctx, "notifications", eligible)
		if err != nil {
			return err
		}
		if Str(row, "state") != "gateway_accepted" || Str(row, "ack_state") != "awaiting" {
			return errors.New("gateway acceptance confused with human acknowledgement")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPagingBoundedAlertProjectionConsistencyAndReadinessLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx, ws := lab.ctx, lab.scope[0]
	first := ID()
	rows := []Object{}
	for _, reference := range []any{first, "", "bad", strings.ToUpper(ID()), nil, 123, Object{"unknown": "retained"}} {
		row := NewObject(time.Now(), Object{"alert_id": reference, "stage": 0, "state": "cancelled", "ack_state": "awaiting", "fixture_unknown": Object{"preserve": "original JSON"}})
		row["root_id"] = Str(row, "id")
		err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error { return tx.Put(ctx, "notifications", row, 0) })
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
		var projected *string
		var data []byte
		if err = lab.owner.QueryRow(ctx, "SELECT alert_id::text,data FROM notifications WHERE workspace_id=$1 AND id=$2", ws, Str(row, "id")).Scan(&projected, &data); err != nil {
			t.Fatal(err)
		}
		expected := ""
		if raw, ok := reference.(string); ok && validID.MatchString(raw) {
			expected = raw
		}
		if expected == "" && projected != nil || expected != "" && (projected == nil || *projected != expected) {
			t.Fatal("native reference disagrees with preserved JSON")
		}
		var roundtrip Object
		if err = json.Unmarshal(data, &roundtrip); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(Clone(row), roundtrip) {
			t.Fatal("projection changed original metadata")
		}
		// The synchronization trigger overwrites a direct forged projection, and
		// does not change the JSON/version merely to maintain this derived column.
		if _, err = lab.owner.Exec(ctx, "UPDATE notifications SET alert_id=$1 WHERE workspace_id=$2 AND id=$3", ID(), ws, Str(row, "id")); err != nil {
			t.Fatal(err)
		}
		var stable []byte
		if err = lab.owner.QueryRow(ctx, "SELECT data FROM notifications WHERE workspace_id=$1 AND id=$2", ws, Str(row, "id")).Scan(&stable); err != nil || string(stable) != string(data) {
			t.Fatal("projection maintenance rewrote JSON", err)
		}
	}
	replacement := ID()
	if err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		row, err := tx.Get(ctx, "notifications", Str(rows[0], "id"))
		if err != nil {
			return err
		}
		row["alert_id"] = replacement
		if err = tx.Put(ctx, "notifications", row, Num(row, "version")); err != nil {
			return err
		}
		old, err := tx.pagingNoticeExists(ctx, first)
		if err != nil {
			return err
		}
		next, err := tx.pagingNoticeExists(ctx, replacement)
		if err != nil {
			return err
		}
		if old || !next {
			return errors.New("native lookup did not track JSON update")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := lab.owner.Exec(ctx, "ALTER TABLE notifications DISABLE TRIGGER notification_alert_projection"); err != nil {
		t.Fatal(err)
	}
	drift := lab.store.SchemaReady(ctx)
	// The validated CHECK remains a second fence even with this owned test
	// trigger deliberately disabled; ordinary runtime cannot disable it.
	err := lab.store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		_, err := tx.sql.Exec(ctx, "UPDATE notifications SET alert_id=$1 WHERE workspace_id=$2 AND id=$3", ID(), ws, Str(rows[0], "id"))
		return err
	})
	if _, repair := lab.owner.Exec(ctx, "ALTER TABLE notifications ENABLE TRIGGER notification_alert_projection"); repair != nil {
		t.Fatal(repair)
	}
	if drift == nil {
		t.Fatal("readiness accepted a disabled projection trigger")
	}
	requireRuntimeSQLState(t, err, "23514")
	var definition string
	if err = lab.owner.QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notification_alert_projection_matches'").Scan(&definition); err != nil {
		t.Fatal(err)
	}
	if _, err = lab.owner.Exec(ctx, "ALTER TABLE notifications DROP CONSTRAINT notification_alert_projection_matches"); err != nil {
		t.Fatal(err)
	}
	drift = lab.store.SchemaReady(ctx)
	if _, err = lab.owner.Exec(ctx, "ALTER TABLE notifications ADD CONSTRAINT notification_alert_projection_matches "+definition+" NOT VALID"); err != nil {
		t.Fatal(err)
	}
	if drift == nil {
		t.Fatal("readiness accepted a missing projection constraint")
	}
	if err = lab.store.SchemaReady(ctx); err == nil {
		t.Fatal("readiness accepted unvalidated projection consistency")
	}
	if _, err = lab.owner.Exec(ctx, "ALTER TABLE notifications VALIDATE CONSTRAINT notification_alert_projection_matches"); err != nil {
		t.Fatal(err)
	}
	if err = lab.store.SchemaReady(ctx); err != nil {
		t.Fatal("projection readiness did not recover", err)
	}
	var census []byte
	if err = lab.owner.QueryRow(ctx, `SELECT jsonb_build_object(
     'schema',(SELECT max(version) FROM schema_migrations),
     'tables',(SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r'),
     'columns',(SELECT count(*) FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid WHERE c.relnamespace='public'::regnamespace AND c.relkind='r' AND a.attnum>0 AND NOT a.attisdropped),
     'constraints',(SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace),
     'indexes',(SELECT count(*) FROM pg_indexes WHERE schemaname='public'),
     'policies',(SELECT count(*) FROM pg_policies WHERE schemaname='public'),
     'functions',(SELECT count(*) FROM pg_proc WHERE pronamespace='public'::regnamespace))`).Scan(&census); err != nil {
		t.Fatal(err)
	}
	t.Logf("PAGING_CATALOG %s", census)

}

func TestPagingBoundedLegacyAcknowledgementLive(t *testing.T) {
	lab := newPooledWorkspaceLab(t, 1)
	ctx, ws := lab.ctx, lab.scope[0]
	target, other := ID(), ID()
	values := [][]any{}
	for _, scope := range lab.scope[:2] {
		for i := 0; i < 430; i++ {
			alert := other
			if i < 130 {
				alert = target
			}
			id := ID()
			row := Object{"id": id, "workspace_id": scope, "version": 1, "root_id": id, "stage": 0, "alert_id": alert, "state": "gateway_accepted", "ack_state": "awaiting", "ack_deadline_at": Stamp(time.Now().Add(time.Hour)), "fixture": "labelled legacy acknowledgement"}
			values = append(values, []any{scope, id, Marshal(row), int64(1)})
		}
	}
	if _, err := lab.owner.CopyFrom(ctx, pgx.Identifier{"notifications"}, []string{"workspace_id", "id", "data", "version"}, pgx.CopyFromRows(values)); err != nil {
		t.Fatal(err)
	}
	trace := &pagingCapacityTrace{}
	cfg := lab.store.Pool.Config()
	cfg.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := &Store{Pool: pool}
	if err = store.With(lab.access(ctx, ws), ws, func(tx *Tx) error {
		return tx.acknowledgeAlertPages(ctx, target, ID(), "Labelled fixture actor", "fixture")
	}); err != nil {
		t.Fatal(err)
	}
	_, _, maxRows := trace.values()
	if maxRows > pagingReadBatch {
		t.Fatal("legacy acknowledgement query was unbounded", maxRows)
	}
	for _, scope := range lab.scope[:2] {
		var acknowledged, otherChanged int
		if err = lab.owner.QueryRow(ctx, "SELECT count(*) FILTER(WHERE alert_id=$2 AND data->>'ack_state'='acknowledged'),count(*) FILTER(WHERE alert_id=$3 AND data->>'ack_state'='acknowledged') FROM notifications WHERE workspace_id=$1", scope, target, other).Scan(&acknowledged, &otherChanged); err != nil {
			t.Fatal(err)
		}
		want := 0
		if scope == ws {
			want = 130
		}
		if acknowledged != want || otherChanged != 0 {
			t.Fatal("legacy acknowledgement crossed cohort/scope", acknowledged, otherChanged)
		}
	}
}
