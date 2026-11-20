package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func commandFixtureRows(now time.Time) map[string][]Object {
	rows := map[string][]Object{}
	for i := 0; i < 250; i++ {
		row := NewObject(now.Add(-40*time.Minute), Object{"summary": fmt.Sprintf("Routine fault %d", i), "state": "firing", "severity": "info", "owner": "Duty operator", "site": "Tripoli DC", "acknowledged": false})
		row["id"] = fmt.Sprintf("71000000-0000-4000-8000-%012d", i+1)
		row["updated_at"] = Stamp(now.Add(-30 * time.Minute))
		rows["alerts"] = append(rows["alerts"], row)
	}
	critical := NewObject(now.Add(-10*time.Minute), Object{"summary": "Critical circuit failure", "state": "firing", "severity": "critical", "owner": "", "service": "Payments (recorded)", "site": "Tripoli DC", "acknowledged": false, "observed_at": Stamp(now.Add(2 * time.Minute)), "evidence": Object{"secret": "private-marker-722"}, "timeline": []any{Object{"audience": "restricted", "body": "private-marker-722"}}})
	critical["id"], critical["updated_at"] = "79000000-0000-4000-8000-000000000001", Stamp(now.Add(-2*time.Minute))
	owned := NewObject(now.Add(-5*time.Hour), Object{"summary": "Owned critical fault", "state": "firing", "severity": "critical", "owner": "Duty engineer", "site": "Tripoli DC", "acknowledged": false})
	owned["updated_at"] = Stamp(now.Add(-20 * time.Minute))
	hidden := NewObject(now, Object{"summary": "Hidden other-site fault", "state": "firing", "severity": "critical", "site": "Benghazi", "acknowledged": false})
	recovered := NewObject(now, Object{"summary": "Recovered link", "state": "recovered", "severity": "critical", "site": "Tripoli DC", "acknowledged": false})
	rows["alerts"] = append(rows["alerts"], critical, owned, hidden, recovered)
	root := NewObject(now.Add(-3*time.Minute), Object{"summary": "Primary page", "site": "Tripoli DC", "alert_id": Str(critical, "id"), "stage": 0, "ack_state": "pending", "ack_deadline_at": Stamp(now.Add(-time.Minute)), "state": "retry", "recipient_name": "Primary responder", "last_error": "private-marker-722"})
	secondary := NewObject(now, Object{"summary": "Fallback page", "site": "Tripoli DC", "alert_id": Str(critical, "id"), "stage": 2, "ack_state": "pending", "ack_deadline_at": Stamp(now.Add(-time.Minute)), "state": "dead_letter", "delivery_state": "ambiguous"})
	old := NewObject(now, Object{"summary": "Resolved historical page", "site": "Tripoli DC", "alert_id": Str(recovered, "id"), "stage": 0, "ack_state": "pending", "ack_deadline_at": Stamp(now.Add(-time.Hour)), "state": "dead_letter"})
	crossSite := NewObject(now, Object{"summary": "Cross-site alert binding", "site": "Tripoli DC", "alert_id": Str(hidden, "id"), "stage": 0, "ack_state": "pending", "ack_deadline_at": Stamp(now.Add(-time.Hour)), "state": "dead_letter"})
	rows["notifications"] = []Object{root, secondary, old, crossSite}
	for _, input := range []struct {
		name, state, clock string
		budget             int
	}{
		{"Silent collector", "connected", Stamp(now.Add(-5 * time.Minute)), 0},
		{"Future-clock collector", "connected", Stamp(now.Add(61 * time.Second)), 0},
		{"Unseen collector", "awaiting_approval", "", 0},
		{"Approved 180s collector", "connected", Stamp(now.Add(-150 * time.Second)), 180},
		{"Approved daily collector", "connected", Stamp(now.Add(-12 * time.Hour)), 86400},
		{"Disabled collector", "disabled", Stamp(now.Add(-5 * time.Hour)), 0},
	} {
		row := NewObject(now, Object{"name": input.name, "kind": "lab", "site": "Tripoli DC", "state": input.state, "last_seen": input.clock, "credential_token": "private-marker-722"})
		if input.budget > 0 {
			row["kind"], row["collector_config"] = "telegraf", Object{"max_age_seconds": input.budget, "settings": Object{"password": "private-marker-722"}}
		}
		rows["connectors"] = append(rows["connectors"], row)
	}
	for _, invalid := range []any{100, 99999, "86400", 180.5, "not-a-budget"} {
		rows["connectors"] = append(rows["connectors"], NewObject(now, Object{"name": "Invalid budget collector", "kind": "telegraf", "site": "Tripoli DC", "state": "connected", "last_seen": Stamp(now.Add(-150 * time.Second)), "collector_config": Object{"max_age_seconds": invalid}}))
	}
	rows["incidents"] = []Object{
		NewObject(now.Add(-time.Minute), Object{"summary": "Major service response", "site": "Tripoli DC", "state": "investigating", "priority": "P1", "major": Object{"active": true, "commander_name": "Incident commander", "next_update_at": Stamp(now.Add(time.Minute)), "impact": "private-marker-722"}}),
		NewObject(now.Add(-time.Minute), Object{"summary": "Closed major response", "site": "Tripoli DC", "state": "closed", "major": Object{"active": true}}),
		NewObject(now, Object{"summary": "Hidden incident", "site": "Benghazi", "state": "investigating", "major": Object{"active": true}}),
	}
	rows["services"] = []Object{
		NewObject(now, Object{"record_type": "service", "name": "Shared unknown service", "site": "", "state": "unknown"}),
		NewObject(now, Object{"record_type": "service", "name": "Degraded local service", "site": "Tripoli DC", "state": "degraded"}),
		NewObject(now, Object{"record_type": "service", "name": "Hidden down service", "site": "Benghazi", "state": "down"}),
	}
	return rows
}

func TestCommandCenterScopedTotalsPriorityDeadlinesAndPositiveMetadata(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	f.store.Clock = func() time.Time { return now }
	rows := commandFixtureRows(now)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, table := range Tables {
			tx.mem.Rows[CoreWorkspace][table] = map[string]Object{}
		}
		for table, values := range rows {
			for _, value := range values {
				if err := tx.Put(context.Background(), table, value, 0); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/command-center", nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := decodeObject(t, response)
	groups := Object(result["groups"].(map[string]any))
	expected := map[string]int64{"priority_alerts": 252, "unacknowledged": 252, "unowned": 1, "overdue_acknowledgements": 1, "failed_pages": 2, "stale_collectors": 8, "major_incidents": 1, "service_health": 2}
	for key, total := range expected {
		group := Object(groups[key].(map[string]any))
		if Num(group, "total") != total {
			t.Fatal(key, group)
		}
		if len(group["items"].([]any)) > commandItemLimit {
			t.Fatal("unbounded result", key)
		}
	}
	priority := Object(groups["priority_alerts"].(map[string]any))
	first := Object(priority["items"].([]any)[0].(map[string]any))
	if Str(first, "id") != "79000000-0000-4000-8000-000000000001" || Str(first, "evidence_status") != "future_clock" || priority["more_available"] != true {
		t.Fatal("priority depends on UUID page or hides uncertainty", first)
	}
	major := Object(groups["major_incidents"].(map[string]any))
	item := Object(major["items"].([]any)[0].(map[string]any))
	if Str(item, "commander_name") != "Incident commander" || Str(item, "next_update_at") != Stamp(now.Add(time.Minute)) {
		t.Fatal("major commitment context lost", item)
	}
	for _, secret := range []string{"private-marker-722", "Hidden other-site fault", "Hidden incident", "Hidden down service", "Cross-site alert binding", "Resolved historical page", "credential_token", "timeline", "collector_config"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Fatal("scope or positive projection leaked", secret)
		}
	}
	for _, query := range []string{"?site=Benghazi", "?limit=50000", "?workspace=" + LabWorkspace} {
		if r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/command-center"+query, nil, 0, true); r.Code != 400 {
			t.Fatal("unbounded query language accepted", r.Code)
		}
	}
	if r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/command-center", nil, 0, false); r.Code != 401 {
		t.Fatal("unauthenticated command center", r.Code)
	}
}

func TestCommandCenterClocksAndStableProjection(t *testing.T) {
	now := time.Now().UTC()
	rows := commandFixtureRows(now)
	for _, source := range commandSources() {
		sql := commandSQL(source)
		for _, requirement := range []string{"r.workspace_id=$1", "cardinality($2::text[])", "count(*) OVER()", "LIMIT $5", "jsonb_build_object"} {
			if !strings.Contains(sql, requirement) {
				t.Fatal("missing scoped bounded projection", source.key, requirement)
			}
		}
		if strings.Contains(sql, "SELECT r.data,") {
			t.Fatal("raw source transferred", source.key)
		}
	}
	for _, value := range []string{"", "bad clock", Stamp(now.Add(61 * time.Second))} {
		row := NewObject(now, Object{"observed_at": value, "summary": strings.Repeat("a", 599) + strings.Repeat("ش", 700), "evidence": Object{"secret": "redact"}})
		projected := commandMetadata(row, "alerts", now)
		if Str(projected, "evidence_status") == "recorded" {
			t.Fatal("invalid/future source clock certified", projected)
		}
		if _, exists := projected["evidence"]; exists {
			t.Fatal("arbitrary source evidence exported")
		}
		if text := Str(projected, "summary"); !utf8.ValidString(text) || len(text) > 600 {
			t.Fatal("invalid bounded UTF-8 metadata")
		}
	}
	if !commandBefore(rows["alerts"][250], rows["alerts"][251], "priority_alerts") {
		t.Fatal("missing ownership did not precede already-owned equal severity")
	}
}

// This exercises the exact generated production SQL in PostgreSQL 17 standalone
// mode. It is query/metadata/clock parity evidence, not live pgx or RLS proof.
func TestCommandCenterProductionSQLInStandalonePostgres(t *testing.T) {
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	if _, err := os.Stat(filepath.Join(bin, "postgres")); err != nil || os.Geteuid() == 0 {
		t.Skip("PostgreSQL 17 standalone binaries and a non-root user required")
	}
	directory := filepath.Join(t.TempDir(), "data")
	if output, err := exec.Command(filepath.Join(bin, "initdb"), "-D", directory, "--no-locale", "--encoding=UTF8", "--auth=reject").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	now := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	fixture := commandFixtureRows(now)
	var sql strings.Builder
	for _, table := range Tables {
		fmt.Fprintf(&sql, "CREATE TABLE %s(workspace_id uuid,id uuid,data jsonb,version bigint);\n", table)
	}
	for table, rows := range fixture {
		for _, row := range rows {
			fmt.Fprintf(&sql, "INSERT INTO %s VALUES('%s','%s','%s',1);\n", table, CoreWorkspace, Str(row, "id"), strings.ReplaceAll(string(Marshal(row)), "'", "''"))
		}
	}
	expected := map[string]int{"priority_alerts": 252, "unacknowledged": 252, "unowned": 1, "overdue_acknowledgements": 1, "failed_pages": 2, "stale_collectors": 8, "major_incidents": 1, "service_health": 2}
	for _, source := range commandSources() {
		query := commandSQL(source)
		for key, value := range map[string]string{"$1": "'" + CoreWorkspace + "'::uuid", "$2": "ARRAY['Tripoli DC']::text[]", "$3": "'" + Stamp(now) + "'::timestamptz", "$4": "'" + Stamp(now.Add(-15*time.Minute)) + "'::timestamptz", "$5": fmt.Sprint(commandItemLimit)} {
			query = strings.ReplaceAll(query, key, value)
		}
		fmt.Fprintf(&sql, "DO $check$ DECLARE items jsonb; BEGIN SELECT jsonb_agg(row_to_json(projected)) INTO items FROM (%s) projected; ", query)
		if total, exists := expected[source.key]; exists {
			fmt.Fprintf(&sql, "IF (items->0->>'count')::int <> %d THEN RAISE EXCEPTION 'command total mismatch: %s'; END IF; ", total, source.key)
		}
		if source.key == "priority_alerts" {
			sql.WriteString("IF items->0->'jsonb_build_object'->>'id' <> '79000000-0000-4000-8000-000000000001' THEN RAISE EXCEPTION 'priority page lost high UUID critical fault'; END IF; ")
		}
		sql.WriteString("IF jsonb_array_length(items)>8 THEN RAISE EXCEPTION 'unbounded command results'; END IF; END $check$;\n")
	}
	for _, table := range []string{"assets", "connectors", "services"} {
		query := commandEstateSQL(table)
		for key, value := range map[string]string{"$1": "'" + CoreWorkspace + "'::uuid", "$2": "ARRAY['Tripoli DC']::text[]", "$3": fmt.Sprint(reportRowLimit + 1)} {
			query = strings.ReplaceAll(query, key, value)
		}
		fmt.Fprintf(&sql, "DO $check$ DECLARE items jsonb; BEGIN SELECT jsonb_agg(projected.jsonb_build_object) INTO items FROM (%s) projected; IF items::text LIKE '%%private-marker-722%%' OR items::text LIKE '%%Hidden down service%%' THEN RAISE EXCEPTION 'estate scope/projection leak'; END IF; END $check$;\n", query)
	}
	command := exec.Command(filepath.Join(bin, "postgres"), "--single", "-j", "-D", directory, "postgres")
	command.Stdin = strings.NewReader(sql.String() + "\n\n")
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "ERROR:") || strings.Contains(string(output), "FATAL:") {
		t.Fatal("production command SQL failed", err, string(output))
	}
}
