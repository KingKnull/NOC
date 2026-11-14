package platform

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func queueObject(now time.Time, fields Object) Object {
	row := NewObject(now, fields)
	if id := Str(fields, "id"); id != "" {
		row["id"] = id
	}
	return row
}

func queueFixture(t *testing.T, size int) (*fixture, time.Time) {
	t.Helper()
	f := newFixture(t)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	f.store.Clock = func() time.Time { return now }
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, table := range []string{"alerts", "notifications", "incidents"} {
			tx.mem.Rows[CoreWorkspace][table] = map[string]Object{}
		}
		for i := 1; i <= size; i++ {
			row := queueObject(now, Object{"id": fmt.Sprintf("71000000-0000-4000-8000-%012d", i), "summary": fmt.Sprintf("WAN signal %d", i), "state": "firing", "severity": "warning", "owner": "Responder", "site": "Tripoli DC", "acknowledged": false})
			if err := tx.Put(context.Background(), "alerts", row, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f, now
}
func queuePut(t *testing.T, f *fixture, table string, row Object) {
	t.Helper()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.Put(context.Background(), table, row, 0) }); err != nil {
		t.Fatal(err)
	}
}
func queuePage(t *testing.T, f *fixture, table string, options PageOptions) Page {
	t.Helper()
	var page Page
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		page, err = tx.Page(context.Background(), table, options)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return page
}
func TestQueueOrderRanksWholeScopeAndPagesStableTies(t *testing.T) {
	f, now := queueFixture(t, 250)
	critical := queueObject(now, Object{"id": "79000000-0000-4000-8000-000000000001", "summary": "Critical outside original UUID page", "state": "firing", "severity": "critical", "owner": "", "site": "Tripoli DC", "acknowledged": false})
	queuePut(t, f, "alerts", critical)
	queuePut(t, f, "alerts", queueObject(now, Object{"id": "70000000-0000-4000-8000-000000000001", "summary": "Other-site critical", "state": "firing", "severity": "critical", "site": "Hidden site"}))
	queuePut(t, f, "alerts", queueObject(now, Object{"id": "70000000-0000-4000-8000-000000000002", "summary": "Already recovered critical", "state": "recovered", "severity": "critical", "site": "Tripoli DC"}))
	queuePut(t, f, "alerts", queueObject(now, Object{"id": "70000000-0000-4000-8000-000000000003", "summary": "Forged shared-record label", "record_type": "service", "state": "firing", "severity": "critical", "site": ""}))
	options := PageOptions{Limit: 37, Sort: "priority", AllowedSites: []string{"Tripoli DC"}}
	seen := map[string]bool{}
	total := 0
	for {
		page := queuePage(t, f, "alerts", options)
		if total == 0 && Str(page.Items[0], "id") != Str(critical, "id") {
			t.Fatal("priority only sorted a UUID page", page.Items[0])
		}
		for _, row := range page.Items {
			id := Str(row, "id")
			if seen[id] {
				t.Fatal("tie duplicated across pages", id)
			}
			seen[id] = true
			total++
		}
		if page.NextCursor == "" {
			break
		}
		options.Cursor = page.NextCursor
	}
	if total != 252 || seen["70000000-0000-4000-8000-000000000001"] {
		t.Fatal("scope/pagination lost rows", total)
	}
	queuePut(t, f, "services", queueObject(now, Object{"record_type": "service", "name": "Shared catalogue", "site": ""}))
	shared := queuePage(t, f, "services", PageOptions{Sort: "owner", Query: "Shared catalogue", AllowedSites: []string{"Tripoli DC"}})
	if len(shared.Items) != 1 {
		t.Fatal("table-scoped shared catalogue became inaccessible", shared)
	}
}
func TestQueueOrderCursorReauthorizesAndSurvivesDeletedBoundary(t *testing.T) {
	f, _ := queueFixture(t, 6)
	options := PageOptions{Limit: 2, Sort: "age", Query: "WAN", AllowedSites: []string{"Tripoli DC"}, Authority: "operator-one:operator:active"}
	first := queuePage(t, f, "alerts", options)
	options.Cursor = first.NextCursor
	for _, change := range []func(*PageOptions){func(o *PageOptions) { o.Sort = "updated" }, func(o *PageOptions) { o.Query = "changed" }, func(o *PageOptions) { o.AllowedSites = []string{"Hidden site"} }, func(o *PageOptions) { o.Authority = "operator-two:operator:active" }, func(o *PageOptions) { o.Status = "recovered" }} {
		modified := options
		change(&modified)
		err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { _, err := tx.Page(context.Background(), "alerts", modified); return err })
		if err != ErrPageQuery {
			t.Fatal("stale query/scope cursor accepted", modified, err)
		}
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		delete(tx.mem.Rows[CoreWorkspace]["alerts"], Str(first.Items[1], "id"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	second := queuePage(t, f, "alerts", options)
	if len(second.Items) != 2 || Str(second.Items[0], "id") != "71000000-0000-4000-8000-000000000003" {
		t.Fatal("cursor depended on deleted boundary row", second)
	}
	for _, raw := range []string{"../alerts", strings.Repeat("x", 4097), queueCursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(`{"scope":"wrong","keys":[]}`)), first.NextCursor + "="} {
		options.Cursor = raw
		if _, err := decodeOrderedCursor(raw, queueScope(CoreWorkspace, "alerts", options), options.Sort); err != ErrPageQuery {
			t.Fatal("malformed cursor accepted", err)
		}
	}
}
func TestQueueOrderOriginalDeadlineBindingsAndUnknownClocks(t *testing.T) {
	f, now := queueFixture(t, 5)
	ids := []string{}
	for i := 1; i <= 5; i++ {
		ids = append(ids, fmt.Sprintf("71000000-0000-4000-8000-%012d", i))
	}
	for _, entry := range []Object{
		{"alert_id": ids[0], "site": "Tripoli DC", "stage": 0, "ack_deadline_at": Stamp(now.Add(-time.Minute))},
		{"alert_id": ids[0], "site": "Tripoli DC", "stage": 1, "ack_deadline_at": Stamp(now.Add(-time.Hour))},
		{"alert_id": ids[1], "site": "Tripoli DC", "stage": 0, "ack_deadline_at": Stamp(now.Add(time.Hour))},
		{"alert_id": ids[2], "site": "Tripoli DC", "stage": 0, "ack_deadline_at": "invalid clock"},
		{"alert_id": ids[3], "site": "Hidden site", "stage": 0, "ack_deadline_at": Stamp(now.Add(-2 * time.Hour))},
		{"alert_id": ids[4], "site": "Tripoli DC", "stage": 0, "ack_state": "acknowledged", "ack_deadline_at": Stamp(now.Add(-3 * time.Hour))},
	} {
		queuePut(t, f, "notifications", queueObject(now, entry))
	}
	page := queuePage(t, f, "alerts", PageOptions{Sort: "deadline", AllowedSites: []string{"Tripoli DC"}})
	if Str(page.Items[0], "id") != ids[2] || Str(page.Items[1], "id") != ids[0] || Str(page.Items[2], "id") != ids[1] {
		t.Fatal("unknown/original deadlines not explained", page.Items)
	}
	for _, row := range page.Items {
		info := monitoringProfile(row, "queue_order")
		switch Str(row, "id") {
		case ids[0]:
			if Str(info, "deadline_status") != "overdue" || Str(info, "ack_deadline_at") != queueClockKey(now.Add(-time.Minute)) {
				t.Fatal("later-stage deadline replaced original", info)
			}
		case ids[2]:
			if Str(info, "deadline_status") != "untrusted" {
				t.Fatal(info)
			}
		case ids[3], ids[4]:
			if Str(info, "deadline_status") != "not_scheduled" {
				t.Fatal("foreign/acknowledged page became pending deadline", info)
			}
		}
	}
}
func TestQueueOrderLatestUpdatesOwnerKeysAndMetadataSearch(t *testing.T) {
	f, now := queueFixture(t, 3)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 1; i <= 3; i++ {
			row, err := tx.Get(context.Background(), "alerts", fmt.Sprintf("71000000-0000-4000-8000-%012d", i))
			if err != nil {
				return err
			}
			row["owner"] = []string{"", "Maya", "علي"}[i-1]
			row["updated_at"] = []string{"bad clock", Stamp(now.Add(-time.Hour)), Stamp(now)}[i-1]
			row["timeline"] = []any{Object{"body": "restricted-marker", "audience": "restricted"}}
			tx.mem.Rows[CoreWorkspace]["alerts"][Str(row, "id")] = row
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page := queuePage(t, f, "alerts", PageOptions{Sort: "updated", Limit: 1})
	if Str(page.Items[0], "id") != "71000000-0000-4000-8000-000000000003" {
		t.Fatal("recent updates sorted oldest first", page)
	}
	page = queuePage(t, f, "alerts", PageOptions{Sort: "owner"})
	if Str(page.Items[0], "owner") != "" {
		t.Fatal("unowned queue hidden", page)
	}
	page = queuePage(t, f, "alerts", PageOptions{Sort: "priority", Query: "restricted-marker"})
	if len(page.Items) != 0 {
		t.Fatal("restricted timeline searchable")
	}
	page = queuePage(t, f, "alerts", PageOptions{Sort: "priority", Query: "Tripoli DC"})
	if len(page.Items) != 3 {
		t.Fatal("site query differs between operator and server")
	}
}
func TestQueueOrderHTTPValidatesSortAndScopeBeforeContinuation(t *testing.T) {
	f, _ := queueFixture(t, 3)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts"
	first := decodeObject(t, f.do("GET", path+"?sort=priority&limit=1", nil, 0, true))
	cursor := Str(first, "next_cursor")
	if !strings.HasPrefix(cursor, queueCursorPrefix) {
		t.Fatal(first)
	}
	if r := f.do("GET", path+"?sort=age&cursor="+cursor, nil, 0, true); r.Code != 400 {
		t.Fatal("sort changed under continuation", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	if r := f.do("GET", path+"?sort=priority&cursor="+cursor, nil, 0, true); r.Code != 400 {
		t.Fatal("scope changed under continuation", r.Code)
	}
	for _, url := range []string{path + "?sort=DROP%20TABLE", "/api/v1/workspaces/" + CoreWorkspace + "/incidents?sort=deadline"} {
		if r := f.do("GET", url, nil, 0, true); r.Code != 400 {
			t.Fatal("invalid order accepted", r.Code)
		}
	}
	if r := f.do("GET", path+"?sort=priority", nil, 0, false); r.Code != 401 {
		t.Fatal("unauthenticated queue", r.Code)
	}
}

// Execute the exact SQL in native PostgreSQL without a server listener. This
// proves sort/filter/clock/key parity, not live pgx/RLS/concurrency or capacity.
func TestQueueOrderProductionSQLMatchesModel(t *testing.T) {
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	if _, err := os.Stat(filepath.Join(bin, "postgres")); err != nil || os.Geteuid() == 0 {
		t.Skip("PostgreSQL 17 standalone binaries and non-root user required")
	}
	directory := filepath.Join(t.TempDir(), "data")
	if output, err := exec.Command(filepath.Join(bin, "initdb"), "-D", directory, "--no-locale", "--encoding=UTF8", "--auth=reject").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	f, now := queueFixture(t, 7)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 1; i <= 7; i++ {
			row, _ := tx.Get(context.Background(), "alerts", fmt.Sprintf("71000000-0000-4000-8000-%012d", i))
			row["severity"] = []string{"critical", "major", "warning", "info", "", "critical", "critical"}[i-1]
			row["owner"] = []string{"Maya", "", "علي", "Zoe", strings.Repeat("ش", 300), "Maya", "Maya"}[i-1]
			row["updated_at"] = []string{"bad", "2026-11-04T12:00:00.0000004Z", "2026-11-04T12:00:00.0000006Z", Stamp(now.Add(-time.Hour)), "9999-12-31T23:59:59.9999999Z", Stamp(now), Stamp(now)}[i-1]
			row["created_at"] = []string{"bad", Stamp(now.Add(-time.Hour)), Stamp(now), "0001-01-01T00:00:00Z", Stamp(now), Stamp(now), Stamp(now)}[i-1]
			if i == 2 || i == 3 {
				row["origin"] = "logs"
				row["log_rule_id"] = "72000000-0000-4000-8000-000000000001"
			}
			if i == 6 {
				row["acknowledged"] = true
			}
			if i == 7 {
				row["state"] = "recovered"
			}
			tx.mem.Rows[CoreWorkspace]["alerts"][Str(row, "id")] = row
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, clock := range []string{Stamp(now.Add(-time.Minute)), "bad", Stamp(now.Add(time.Minute)), "2026-11-04T12:00:00.0000006Z"} {
		queuePut(t, f, "notifications", queueObject(now, Object{"alert_id": fmt.Sprintf("71000000-0000-4000-8000-%012d", i+1), "site": "Tripoli DC", "stage": 0, "ack_deadline_at": clock}))
	}
	queuePut(t, f, "incidents", queueObject(now, Object{"summary": "WAN incident", "site": "Tripoli DC", "state": "open", "priority": "P1", "owner": "Maya", "owner_id": BootstrapUser}))
	var sql strings.Builder
	for _, table := range []string{"alerts", "notifications", "incidents"} {
		fmt.Fprintf(&sql, "CREATE TABLE %s(workspace_id uuid,id uuid,data jsonb);\n", table)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, table := range []string{"alerts", "notifications", "incidents"} {
			rows, err := tx.All(context.Background(), table)
			if err != nil {
				return err
			}
			for _, row := range rows {
				fmt.Fprintf(&sql, "INSERT INTO %s VALUES('%s','%s','%s');\n", table, CoreWorkspace, Str(row, "id"), strings.ReplaceAll(string(Marshal(row)), "'", "''"))
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"alerts", "incidents"} {
		for _, order := range []string{"priority", "age", "owner", "updated", "deadline"} {
			if !validPageSort(table, order) {
				continue
			}
			for _, refinement := range []PageOptions{{}, {OwnerID: BootstrapUser, Priority: "P1"}, {OwnerID: "unassigned"}, {Group: "logs"}, {RuleID: "72000000-0000-4000-8000-000000000001"}} {
				options := refinement
				options.Sort = order
				options.Limit = 3
				options.AllowedSites = []string{"Tripoli DC"}
				for pageNumber := 0; pageNumber < 2; pageNumber++ {
					expected := queuePage(t, f, table, options)
					keys, _ := decodeOrderedCursor(options.Cursor, queueScope(CoreWorkspace, table, options), order)
					query := orderedPageSQL(table, order)
					keyLiteral := "NULL::text[]"
					if keys != nil {
						parts := []string{}
						for _, key := range keys {
							parts = append(parts, "'"+strings.ReplaceAll(key, "'", "''")+"'")
						}
						keyLiteral = "ARRAY[" + strings.Join(parts, ",") + "]::text[]"
					}
					values := []string{"'" + CoreWorkspace + "'::uuid", "''", "''", "''", "ARRAY['Tripoli DC']::text[]", "''", "''", "''", "3", "false", "''", "''", "'" + Stamp(now) + "'::timestamptz", keyLiteral, "'" + options.OwnerID + "'", "'" + options.Priority + "'", "'" + options.RuleID + "'", "'" + options.Group + "'"}
					for i := len(values); i >= 1; i-- {
						query = strings.ReplaceAll(query, fmt.Sprintf("$%d", i), values[i-1])
					}
					ids := []string{}
					for _, row := range expected.Items {
						ids = append(ids, Str(row, "id"))
					}
					fmt.Fprintf(&sql, "DO $check$ DECLARE actual jsonb; BEGIN SELECT coalesce(jsonb_agg(data->>'id'),'[]'::jsonb) INTO actual FROM (%s) page; IF actual <> '%s'::jsonb THEN RAISE EXCEPTION 'queue parity failed %s %s: %%',actual; END IF; END $check$;\n", query, string(Marshal(ids)), table, order)
					options.Cursor = expected.NextCursor
					if options.Cursor == "" {
						break
					}
				}
			}
		}
	}
	// Native preparation also checks all parameter types, including the clock
	// parameter for collections that do not have paging deadline projections.
	fmt.Fprintf(&sql, "PREPARE generic_queue AS %s;\n", orderedPageSQL("incidents", "priority"))
	command := exec.Command(filepath.Join(bin, "postgres"), "--single", "-j", "-D", directory, "postgres")
	command.Stdin = strings.NewReader(sql.String() + "\n\n")
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "ERROR:") || strings.Contains(string(output), "FATAL:") {
		t.Fatal("production queue SQL failed", err, string(output))
	}
}
