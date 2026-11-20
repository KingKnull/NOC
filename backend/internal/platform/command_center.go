package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const commandItemLimit = 8

type commandSource struct {
	key, table, where, order string
	match                    func(Object, time.Time) bool
}

func commandClock(row Object, field string) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, Str(row, field))
	return at
}

func commandSQLClock(field string) string {
	value := "r.data->>'" + field + "'"
	return "CASE WHEN pg_input_is_valid(coalesce(" + value + ",''),'timestamp with time zone') THEN (" + value + ")::timestamptz END"
}

func commandOpen(row Object) bool {
	return Str(row, "state") != "closed" && Str(row, "state") != "resolved"
}
func commandSeverity(row Object) int {
	if rank, ok := map[string]int{"critical": 0, "major": 1, "warning": 2, "info": 3}[Str(row, "severity")]; ok {
		return rank
	}
	return 3
}

// These are fixed server queries, not a user-provided query language. Totals
// cover the current permitted estate, independently of snapshot page limits.
func commandSources() []commandSource {
	created := commandSQLClock("created_at")
	due := commandSQLClock("ack_deadline_at")
	last := commandSQLClock("last_seen")
	recent := commandSQLClock("updated_at")
	severity := "CASE r.data->>'severity' WHEN 'critical' THEN 0 WHEN 'major' THEN 1 WHEN 'warning' THEN 2 ELSE 3 END"
	budget := "CASE WHEN r.data->>'kind'='telegraf' AND jsonb_typeof(r.data#>'{collector_config,max_age_seconds}')='number' AND coalesce(r.data#>>'{collector_config,max_age_seconds}','') ~ '^[0-9]{3,5}$' THEN CASE WHEN (r.data#>>'{collector_config,max_age_seconds}')::integer BETWEEN 120 AND 86400 THEN (r.data#>>'{collector_config,max_age_seconds}')::integer ELSE 120 END ELSE 120 END"
	return []commandSource{
		{"priority_alerts", "alerts", "r.data->>'state'='firing'", severity + ", CASE WHEN coalesce(r.data->>'owner','')='' THEN 0 ELSE 1 END, " + created + " ASC NULLS FIRST, r.id", func(r Object, _ time.Time) bool { return Str(r, "state") == "firing" }},
		{"unacknowledged", "alerts", "r.data->>'state'='firing' AND coalesce(r.data->>'acknowledged','false')<>'true'", created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool { return Str(r, "state") == "firing" && r["acknowledged"] != true }},
		{"critical_unacknowledged", "alerts", "r.data->>'state'='firing' AND r.data->>'severity'='critical' AND coalesce(r.data->>'acknowledged','false')<>'true'", created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool {
			return Str(r, "state") == "firing" && Str(r, "severity") == "critical" && r["acknowledged"] != true
		}},
		{"active_incidents", "incidents", "coalesce(r.data->>'state','') NOT IN ('closed','resolved')", "CASE r.data->>'priority' WHEN 'P1' THEN 0 WHEN 'P2' THEN 1 ELSE 2 END," + created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool { return commandOpen(r) }},
		{"monitoring_failures", "alerts", "r.data->>'state'='firing' AND r.data->>'origin' IN ('coverage','metric_coverage')", severity + "," + created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool {
			return Str(r, "state") == "firing" && (Str(r, "origin") == "coverage" || Str(r, "origin") == "metric_coverage")
		}},
		{"unowned", "alerts", "r.data->>'state'='firing' AND coalesce(r.data->>'owner','')=''", severity + ", " + created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool { return Str(r, "state") == "firing" && Str(r, "owner") == "" }},
		{"overdue_acknowledgements", "notifications", "coalesce(r.data->>'stage','0')='0' AND coalesce(r.data->>'ack_state','')<>'acknowledged' AND " + due + " <= clock.at AND EXISTS(SELECT 1 FROM alerts a WHERE a.workspace_id=$1 AND a.id::text=r.data->>'alert_id' AND a.data->>'state'='firing' AND coalesce(a.data->>'acknowledged','false')<>'true' AND (cardinality($2::text[])=0 OR a.data->>'site'=ANY($2::text[])))", due + " ASC NULLS FIRST,r.id", func(r Object, at time.Time) bool {
			d := commandClock(r, "ack_deadline_at")
			return Num(r, "stage") == 0 && Str(r, "ack_state") != "acknowledged" && !d.IsZero() && !d.After(at)
		}},
		{"failed_pages", "notifications", "coalesce(r.data->>'ack_state','')<>'acknowledged' AND (r.data->>'state' IN ('retry','dead_letter','blocked') OR r.data->>'delivery_state' IN ('failed','ambiguous')) AND EXISTS(SELECT 1 FROM alerts a WHERE a.workspace_id=$1 AND a.id::text=r.data->>'alert_id' AND a.data->>'state'='firing' AND coalesce(a.data->>'acknowledged','false')<>'true' AND (cardinality($2::text[])=0 OR a.data->>'site'=ANY($2::text[])))", created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool {
			return Str(r, "ack_state") != "acknowledged" && (Str(r, "state") == "retry" || Str(r, "state") == "dead_letter" || Str(r, "state") == "blocked" || Str(r, "delivery_state") == "failed" || Str(r, "delivery_state") == "ambiguous")
		}},
		{"stale_collectors", "connectors", "coalesce(r.data->>'state','')<>'disabled' AND (" + last + " IS NULL OR " + last + " > clock.at+interval '60 seconds' OR " + last + " < clock.at - make_interval(secs => " + budget + "))", last + " ASC NULLS FIRST,r.id", func(r Object, at time.Time) bool {
			budget := int64(120)
			if Str(r, "kind") == "telegraf" {
				config := monitoringProfile(r, "collector_config")
				v := Num(config, "max_age_seconds")
				fractional := false
				if n, ok := config["max_age_seconds"].(float64); ok {
					fractional = n != float64(v)
				}
				if !fractional && v >= 120 && v <= 86400 {
					budget = v
				}
			}
			last := commandClock(r, "last_seen")
			return Str(r, "state") != "disabled" && (last.IsZero() || last.After(at.Add(time.Minute)) || at.Sub(last) > time.Duration(budget)*time.Second)
		}},
		{"major_incidents", "incidents", "coalesce(r.data->>'state','') NOT IN ('closed','resolved') AND r.data#>>'{major,active}'='true'", "CASE r.data->>'priority' WHEN 'P1' THEN 0 WHEN 'P2' THEN 1 ELSE 2 END," + created + " ASC NULLS FIRST,r.id", func(r Object, _ time.Time) bool { return commandOpen(r) && majorState(r)["active"] == true }},
		{"service_health", "services", "coalesce(r.data->>'state','unknown') IN ('unknown','degraded','down')", "CASE coalesce(r.data->>'state','unknown') WHEN 'down' THEN 0 WHEN 'degraded' THEN 1 ELSE 2 END,r.id", func(r Object, _ time.Time) bool {
			s := Str(r, "state")
			return s == "" || s == "unknown" || s == "degraded" || s == "down"
		}},
		{"recent_changes", "alerts", recent + " >= clock.recent_from AND " + recent + " <= clock.at", recent + " DESC,r.id", func(r Object, at time.Time) bool {
			updated := commandClock(r, "updated_at")
			return !updated.Before(at.Add(-15*time.Minute)) && !updated.After(at)
		}},
		{"recent_changes", "incidents", recent + " >= clock.recent_from AND " + recent + " <= clock.at", recent + " DESC,r.id", func(r Object, at time.Time) bool {
			updated := commandClock(r, "updated_at")
			return !updated.Before(at.Add(-15*time.Minute)) && !updated.After(at)
		}},
	}
}

func commandMetadata(row Object, kind string, now time.Time) Object {
	result := Object{"id": Str(row, "id"), "kind": kind, "version": Num(row, "version"), "summary": Str(row, "summary"), "name": Str(row, "name"), "site": Str(row, "site"), "state": Str(row, "state"), "severity": Str(row, "severity"), "priority": Str(row, "priority"), "owner": Str(row, "owner"), "service": Str(row, "service"), "created_at": Str(row, "created_at"), "updated_at": Str(row, "updated_at"), "observed_at": Str(row, "observed_at"), "last_seen": Str(row, "last_seen"), "acknowledged": row["acknowledged"] == true, "ack_deadline_at": Str(row, "ack_deadline_at"), "delivery_state": Str(row, "delivery_state"), "ack_state": Str(row, "ack_state"), "recipient_name": Str(row, "recipient_name"), "routing": Str(row, "routing")}
	for _, key := range []string{"asset_id", "asset_name", "connector_id", "origin", "condition_key", "detected_at", "detection_clock", "signal_kind"} {
		result[key] = Str(row, key)
	}
	major := majorState(row)
	result["next_update_at"], result["commander_name"] = Str(row, "next_update_at"), Str(row, "commander_name")
	if len(major) > 0 {
		result["next_update_at"], result["commander_name"] = Str(major, "next_update_at"), Str(major, "commander_name")
	}
	for _, key := range []string{"summary", "name", "owner", "service", "recipient_name", "commander_name", "asset_name"} {
		value := Str(result, key)
		if len(value) > 600 {
			end := 600
			for !utf8.RuneStart(value[end]) {
				end--
			}
			result[key] = value[:end]
		}
	}
	evidenceAt := commandClock(row, "observed_at")
	if kind == "connectors" {
		evidenceAt = commandClock(row, "last_seen")
	}
	status := "not_observed"
	if !evidenceAt.IsZero() {
		status = "recorded"
		if evidenceAt.After(now.Add(time.Minute)) {
			status = "future_clock"
		}
	}
	result["evidence_status"] = status
	return result
}

func commandBefore(a, b Object, key string) bool {
	clockKey := "created_at"
	switch key {
	case "priority_alerts", "unowned":
		if commandSeverity(a) != commandSeverity(b) {
			return commandSeverity(a) < commandSeverity(b)
		}
		if key == "priority_alerts" && (Str(a, "owner") == "") != (Str(b, "owner") == "") {
			return Str(a, "owner") == ""
		}
	case "overdue_acknowledgements":
		clockKey = "ack_deadline_at"
	case "stale_collectors":
		clockKey = "last_seen"
	case "recent_changes":
		x, y := commandClock(a, "updated_at"), commandClock(b, "updated_at")
		if !x.Equal(y) {
			return x.After(y)
		}
		return Str(a, "id") < Str(b, "id") || (Str(a, "id") == Str(b, "id") && Str(a, "kind") < Str(b, "kind"))
	case "major_incidents", "active_incidents":
		rank := func(o Object) int {
			switch Str(o, "priority") {
			case "P1":
				return 0
			case "P2":
				return 1
			default:
				return 2
			}
		}
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
	case "service_health":
		rank := map[string]int{"down": 0, "degraded": 1, "unknown": 2, "": 2}
		if rank[Str(a, "state")] != rank[Str(b, "state")] {
			return rank[Str(a, "state")] < rank[Str(b, "state")]
		}
		return Str(a, "id") < Str(b, "id")
	}
	x, y := commandClock(a, clockKey), commandClock(b, clockKey)
	if !x.Equal(y) {
		return x.Before(y)
	}
	if Str(a, "id") != Str(b, "id") {
		return Str(a, "id") < Str(b, "id")
	}
	return Str(a, "kind") < Str(b, "kind")
}

// The production projection transfers bounded metadata, never full incident
// histories, collector definitions/credentials, arbitrary evidence or errors.
func commandSQL(source commandSource) string {
	shared := "false"
	if sharedReadTable(source.table) {
		shared = "true"
	}
	fields := []string{"summary", "name", "site", "state", "severity", "priority", "owner", "service", "created_at", "updated_at", "observed_at", "last_seen", "ack_deadline_at", "delivery_state", "ack_state", "recipient_name", "routing", "asset_id", "asset_name", "connector_id", "origin", "condition_key", "detected_at", "detection_clock", "signal_kind"}
	parts := []string{"'id',r.id::text", "'version',r.version", "'kind','" + source.table + "'", "'acknowledged',coalesce(r.data->>'acknowledged','false')='true'", "'next_update_at',r.data#>>'{major,next_update_at}'", "'commander_name',r.data#>>'{major,commander_name}'"}
	for _, field := range fields {
		parts = append(parts, "'"+field+"',r.data->>'"+field+"'")
	}
	return `WITH clock AS (SELECT $3::timestamptz AS at,$4::timestamptz AS recent_from)
SELECT jsonb_build_object(` + strings.Join(parts, ",") + `),count(*) OVER()
FROM ` + source.table + ` r CROSS JOIN clock
WHERE r.workspace_id=$1 AND (cardinality($2::text[])=0 OR r.data->>'site'=ANY($2::text[]) OR (` + shared + ` AND coalesce(r.data->>'site','')=''))
AND (` + source.where + `)
ORDER BY ` + source.order + ` LIMIT $5`
}

func (t *Tx) commandSource(ctx context.Context, source commandSource, m Membership) ([]Object, int, error) {
	items := []Object{}
	total := 0
	if t.sql != nil {
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, commandSQL(source), t.WS, sites, Stamp(t.now), Stamp(t.now.Add(-15*time.Minute)), commandItemLimit)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err := rows.Scan(&raw, &total); err != nil {
				return nil, 0, err
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, 0, err
			}
			items = append(items, commandMetadata(row, source.table, t.now))
		}
		return items, total, rows.Err()
	}
	all, err := t.All(ctx, source.table)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range all {
		if !visible(m, row) || !source.match(row, t.now) {
			continue
		}
		if source.table == "notifications" {
			alert, err := t.Get(ctx, "alerts", Str(row, "alert_id"))
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return nil, 0, err
			}
			if !visible(m, alert) || Str(alert, "state") != "firing" || alert["acknowledged"] == true {
				continue
			}
		}
		total++
		items = append(items, commandMetadata(row, source.table, t.now))
	}
	sort.Slice(items, func(i, j int) bool { return commandBefore(items[i], items[j], source.key) })
	if len(items) > commandItemLimit {
		items = items[:commandItemLimit]
	}
	return items, total, nil
}

func (s *Server) commandCenter(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "The command center uses a fixed scoped projection.")
		return
	}
	out := Object{}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		workspace, err := t.Workspace(ctx)
		if err != nil {
			return err
		}
		groups := Object{}
		for _, source := range commandSources() {
			items, total, err := t.commandSource(ctx, source, m)
			if err != nil {
				return err
			}
			group, exists := groups[source.key].(Object)
			if !exists {
				group = Object{"total": 0, "items": []Object{}, "limit": commandItemLimit}
			}
			group["total"] = Num(group, "total") + int64(total)
			group["items"] = append(group["items"].([]Object), items...)
			groups[source.key] = group
		}
		for key, value := range groups {
			group := value.(Object)
			items := group["items"].([]Object)
			sort.Slice(items, func(i, j int) bool { return commandBefore(items[i], items[j], key) })
			if len(items) > commandItemLimit {
				items = items[:commandItemLimit]
			}
			group["items"], group["more_available"] = items, Num(group, "total") > int64(len(items))
		}
		estate, err := t.commandEstate(ctx, m)
		if err != nil {
			return err
		}
		out = Object{"estate": estate, "workspace_id": m.ID, "workspace_state": Str(workspace, "state"), "as_of": Stamp(t.now), "site_scope": m.Sites, "groups": groups, "recent_window_seconds": 900, "impact_model": "recorded_service_context_only", "measurement_note": "Current permitted records; priority by severity, missing owner and occurrence age. Recorded service names are context, not proven blast radius. Recent changes are latest alert/incident update timestamps, not a complete change ledger."}
		return nil
	})
	if err != nil {
		failure(w, fmt.Errorf("command center projection: %w", err))
		return
	}
	respond(w, 200, out)
}
