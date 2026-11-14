package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrPageQuery = errors.New("invalid ordered page query")

const queueCursorPrefix = "q1."
const queueTimeLayout = "2006-01-02T15:04:05.000000Z"
const queueClockPattern = `^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`

var queueClockFormat = regexp.MustCompile(queueClockPattern)

type orderedCursor struct {
	Scope string   `json:"scope"`
	Keys  []string `json:"keys"`
}
type queueDeadline struct {
	at      time.Time
	invalid bool
	present bool
	active  bool
}

func validPageSort(table, value string) bool {
	switch value {
	case "", "id", "priority", "age", "owner", "updated":
		return true
	case "deadline":
		return table == "alerts"
	}
	return false
}
func queueScope(ws, table string, options PageOptions) string {
	sites := append([]string{}, options.AllowedSites...)
	sort.Strings(sites)
	return HashToken(string(Marshal(Object{"workspace": ws, "table": table, "sort": options.Sort, "q": options.Query, "status": options.Status, "site": options.Site, "severity": options.Severity, "acknowledged": options.Acknowledged, "known_error": options.KnownError, "asset_id": options.AssetID, "service_id": options.ServiceID, "sites": sites, "owner_id": options.OwnerID, "priority": options.Priority, "rule_id": options.RuleID, "group": options.Group, "authority": options.Authority})))
}
func queueKeyCount(order string) int {
	switch order {
	case "priority":
		return 8
	case "age", "updated":
		return 3
	case "owner":
		return 6
	case "deadline":
		return 7
	}
	return 0
}
func decodeOrderedCursor(raw, scope, order string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 4096 || !strings.HasPrefix(raw, queueCursorPrefix) {
		return nil, ErrPageQuery
	}
	body, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(raw, queueCursorPrefix))
	if err != nil || len(body) > 3072 {
		return nil, ErrPageQuery
	}
	var value orderedCursor
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || value.Scope != scope || len(value.Keys) != queueKeyCount(order) {
		return nil, ErrPageQuery
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, ErrPageQuery
	}
	for _, key := range value.Keys {
		if len(key) > 1024 || !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
			return nil, ErrPageQuery
		}
	}
	if !validID.MatchString(value.Keys[len(value.Keys)-1]) {
		return nil, ErrPageQuery
	}
	return value.Keys, nil
}
func encodeOrderedCursor(scope string, keys []string) string {
	return queueCursorPrefix + base64.RawURLEncoding.EncodeToString(Marshal(orderedCursor{scope, keys}))
}

func queueClock(raw string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, raw)
	if !queueClockFormat.MatchString(raw) || err != nil || at.UTC().Year() < 1 || at.UTC().Year() > 9999 {
		return time.Time{}
	}
	// PostgreSQL timestamps round to microseconds. Use that same key precision;
	// the original nanosecond source/occurrence timestamp remains untouched.
	at = at.UTC().Round(time.Microsecond)
	if at.Year() > 9999 {
		return time.Time{}
	}
	return at
}
func queueClockKey(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(queueTimeLayout)
}
func queueOwner(value string) string {
	text := []rune(value)
	if len(text) > 256 {
		text = text[:256]
	}
	return string(text)
}
func queueAction(table string, row Object) string {
	if table == "alerts" {
		if Str(row, "state") != "firing" {
			return "2"
		}
		if row["acknowledged"] == true {
			return "1"
		}
		return "0"
	}
	if Str(row, "state") == "closed" || Str(row, "state") == "resolved" || Str(row, "state") == "recovered" {
		return "2"
	}
	return "0"
}
func queueSeverity(row Object) string {
	if Str(row, "severity") != "" {
		return fmt.Sprint(commandSeverity(row))
	}
	switch Str(row, "priority") {
	case "P1":
		return "0"
	case "P2":
		return "1"
	case "P3":
		return "2"
	}
	return "3"
}
func (d queueDeadline) rank() string {
	if !d.active {
		return "3"
	}
	if d.invalid {
		return "0"
	}
	if !d.at.IsZero() {
		return "1"
	}
	return "2"
}
func (d queueDeadline) status(now time.Time) string {
	if !d.active {
		return "not_applicable"
	}
	if d.invalid {
		return "untrusted"
	}
	if d.at.IsZero() {
		return "not_scheduled"
	}
	if !d.at.After(now) {
		return "overdue"
	}
	return "scheduled"
}
func queueKeys(table string, row Object, order string, deadline queueDeadline) []string {
	created, updated := queueClock(Str(row, "created_at")), queueClock(Str(row, "updated_at"))
	known := func(at time.Time) string {
		if at.IsZero() {
			return "0"
		}
		return "1"
	}
	owned := "1"
	if Str(row, "owner") == "" {
		owned = "0"
	}
	action, severity, id := queueAction(table, row), queueSeverity(row), Str(row, "id")
	switch order {
	case "priority":
		return []string{action, severity, owned, deadline.rank(), queueClockKey(deadline.at), known(created), queueClockKey(created), id}
	case "age":
		return []string{known(created), queueClockKey(created), id}
	case "owner":
		return []string{owned, queueOwner(Str(row, "owner")), severity, known(created), queueClockKey(created), id}
	case "updated":
		return []string{known(updated), queueClockKey(updated), id}
	case "deadline":
		return []string{deadline.rank(), queueClockKey(deadline.at), action, severity, known(created), queueClockKey(created), id}
	}
	return nil
}
func queueCompare(a, b []string) int {
	for i := range a {
		if c := strings.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return 0
}
func queueMatches(row Object, table string, options PageOptions) bool {
	if len(options.AllowedSites) > 0 {
		permitted := sharedReadTable(table) && Str(row, "site") == ""
		for _, site := range options.AllowedSites {
			if Str(row, "site") == site {
				permitted = true
			}
		}
		if !permitted {
			return false
		}
	}
	if options.Status != "" && Str(row, "status") != options.Status && Str(row, "state") != options.Status {
		return false
	}
	for field, value := range map[string]string{"site": options.Site, "severity": options.Severity, "asset_id": options.AssetID, "service_id": options.ServiceID, "priority": options.Priority, "origin": options.Group} {
		if value != "" && Str(row, field) != value {
			return false
		}
	}
	if !queueRefinementMatches(row, options) {
		return false
	}
	if options.Acknowledged != "" && fmt.Sprint(row["acknowledged"]) != options.Acknowledged || options.KnownError != "" && fmt.Sprint(row["known_error"]) != options.KnownError {
		return false
	}
	metadata := strings.Join([]string{Str(row, "name"), Str(row, "summary"), Str(row, "owner"), Str(row, "ip"), Str(row, "service"), Str(row, "number"), Str(row, "source_id"), Str(row, "source_ip"), Str(row, "site")}, " ")
	return options.Query == "" || strings.Contains(strings.ToLower(metadata), strings.ToLower(options.Query))
}
func queueDecorate(row Object, table, order string, deadline queueDeadline, now time.Time) Object {
	result := Clone(row)
	if table == "alerts" {
		result["queue_order"] = Object{"sort": order, "ack_deadline_at": queueClockKey(deadline.at), "deadline_status": deadline.status(now), "basis": "original_stage_zero_notification", "as_of": Stamp(now)}
	}
	return result
}

func (t *Tx) orderedPage(ctx context.Context, table string, options PageOptions) (Page, error) {
	if !validPageSort(table, options.Sort) || queueKeyCount(options.Sort) == 0 {
		return Page{}, ErrPageQuery
	}
	scope := queueScope(t.WS, table, options)
	after, err := decodeOrderedCursor(options.Cursor, scope, options.Sort)
	if err != nil {
		return Page{}, err
	}
	if t.sql != nil {
		return t.orderedSQLPage(ctx, table, options, scope, after)
	}
	rows, err := t.All(ctx, table)
	if err != nil {
		return Page{}, err
	}
	deadlines := map[string]queueDeadline{}
	if table == "alerts" {
		for _, row := range rows {
			deadlines[Str(row, "id")] = queueDeadline{active: Str(row, "state") == "firing" && row["acknowledged"] != true}
		}
		notices, err := t.All(ctx, "notifications")
		if err != nil {
			return Page{}, err
		}
		assets := map[string]Object{}
		for _, row := range rows {
			assets[Str(row, "id")] = row
		}
		for _, notice := range notices {
			id := Str(notice, "alert_id")
			row := assets[id]
			d := deadlines[id]
			if row == nil || !d.active || Str(notice, "site") != Str(row, "site") || !visible(Membership{Sites: options.AllowedSites}, notice) || Num(notice, "stage") != 0 || Str(notice, "ack_state") == "acknowledged" {
				continue
			}
			d.present = true
			at := queueClock(Str(notice, "ack_deadline_at"))
			if at.IsZero() {
				d.invalid = true
			} else if d.at.IsZero() || at.Before(d.at) {
				d.at = at
			}
			deadlines[id] = d
		}
	}
	type item struct {
		row  Object
		keys []string
	}
	items := []item{}
	for _, row := range rows {
		if !queueMatches(row, table, options) {
			continue
		}
		keys := queueKeys(table, row, options.Sort, deadlines[Str(row, "id")])
		if after != nil {
			c := queueCompare(keys, after)
			if options.Sort == "updated" && c >= 0 || options.Sort != "updated" && c <= 0 {
				continue
			}
		}
		items = append(items, item{row, keys})
	}
	sort.Slice(items, func(i, j int) bool {
		c := queueCompare(items[i].keys, items[j].keys)
		if options.Sort == "updated" {
			return c > 0
		}
		return c < 0
	})
	out := Page{Items: []Object{}, Sort: options.Sort, AsOf: Stamp(t.now)}
	for i, item := range items {
		if i == options.Limit {
			out.NextCursor = encodeOrderedCursor(scope, items[i-1].keys)
			break
		}
		out.Items = append(out.Items, queueDecorate(item.row, table, options.Sort, deadlines[Str(item.row, "id")], t.now))
	}
	return out, nil
}

func queueSQLClock(value string) string {
	cast := "(" + value + ")::timestamptz"
	return "CASE WHEN coalesce(" + value + ",'') ~ '" + queueClockPattern + "' AND pg_input_is_valid(coalesce(" + value + ",''),'timestamp with time zone') THEN CASE WHEN " + cast + "> '0001-01-01T00:00:00Z'::timestamptz AND " + cast + "< '10000-01-01T00:00:00Z'::timestamptz THEN " + cast + " END END"
}
func queueSQLClockKey(clock string) string {
	return "coalesce(to_char((" + clock + ") AT TIME ZONE 'UTC','YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"'),'')"
}
func orderedPageSQL(table, order string) string {
	created, updated := queueSQLClock("r.data->>'created_at'"), queueSQLClock("r.data->>'updated_at'")
	known := func(clock string) string { return "CASE WHEN (" + clock + ") IS NULL THEN '0' ELSE '1' END" }
	action := "CASE WHEN r.data->>'state' IN ('closed','resolved','recovered') THEN '2' ELSE '0' END"
	if table == "alerts" {
		action = "CASE WHEN coalesce(r.data->>'state','')<>'firing' THEN '2' WHEN r.data->>'acknowledged'='true' THEN '1' ELSE '0' END"
	}
	severity := "CASE WHEN coalesce(r.data->>'severity','')<>'' THEN CASE r.data->>'severity' WHEN 'critical' THEN '0' WHEN 'major' THEN '1' WHEN 'warning' THEN '2' ELSE '3' END ELSE CASE r.data->>'priority' WHEN 'P1' THEN '0' WHEN 'P2' THEN '1' WHEN 'P3' THEN '2' ELSE '3' END END"
	owned := "CASE WHEN coalesce(r.data->>'owner','')='' THEN '0' ELSE '1' END"
	active := "coalesce(r.data->>'state','')='firing' AND coalesce(r.data->>'acknowledged','false')<>'true'"
	join, deadlineCTE, due, rank, status := "", "", "NULL::timestamptz", "'3'", "'not_applicable'"
	if table == "alerts" {
		clock := queueSQLClock("n.data->>'ack_deadline_at'")
		deadlineCTE = "deadline_rows AS (SELECT n.data->>'alert_id' AS alert_ref,coalesce(n.data->>'site','') AS site,min(" + clock + ") AS due,bool_or((" + clock + ") IS NULL) AS invalid FROM notifications n WHERE n.workspace_id=$1 AND (cardinality($5::text[])=0 OR n.data->>'site'=ANY($5::text[])) AND coalesce(n.data->>'stage','0')='0' AND coalesce(n.data->>'ack_state','')<>'acknowledged' GROUP BY n.data->>'alert_id',coalesce(n.data->>'site','')), "
		join = " LEFT JOIN deadline_rows d ON d.alert_ref=r.id::text AND d.site=coalesce(r.data->>'site','') AND " + active
		due = "d.due"
		rank = "CASE WHEN NOT (" + active + ") THEN '3' WHEN d.invalid THEN '0' WHEN d.due IS NOT NULL THEN '1' ELSE '2' END"
		status = "CASE WHEN NOT (" + active + ") THEN 'not_applicable' WHEN d.invalid THEN 'untrusted' WHEN d.due IS NULL THEN 'not_scheduled' WHEN d.due<=$13 THEN 'overdue' ELSE 'scheduled' END"
	}
	var keys []string
	switch order {
	case "priority":
		keys = []string{action, severity, owned, rank, queueSQLClockKey(due), known(created), queueSQLClockKey(created), "r.id::text"}
	case "age":
		keys = []string{known(created), queueSQLClockKey(created), "r.id::text"}
	case "updated":
		keys = []string{known(updated), queueSQLClockKey(updated), "r.id::text"}
	case "owner":
		keys = []string{owned, "left(coalesce(r.data->>'owner',''),256)", severity, known(created), queueSQLClockKey(created), "r.id::text"}
	case "deadline":
		keys = []string{rank, queueSQLClockKey(due), action, severity, known(created), queueSQLClockKey(created), "r.id::text"}
	}
	asset, service := "($11='' OR r.data->>'asset_id'=$11)", "($12='' OR r.data->>'service_id'=$12)"
	if table == "asset_service_links" {
		asset = "($11='' OR r.asset_id=NULLIF($11,'')::uuid)"
		service = "($12='' OR r.service_id=NULLIF($12,'')::uuid)"
	}
	direction, compare := "ASC", ">"
	if order == "updated" {
		direction, compare = "DESC", "<"
	}
	return "WITH clock AS (SELECT $13::timestamptz AS at), " + deadlineCTE + "candidates AS (SELECT r.data,ARRAY[" + strings.Join(keys, ",") + "] COLLATE \"C\" AS sort_keys," + due + " AS due_at," + status + " AS deadline_status FROM " + table + " r" + join + ` WHERE r.workspace_id=$1
 AND ($2='' OR r.data->>'status'=$2 OR r.data->>'state'=$2)
 AND ($3='' OR r.data->>'site'=$3) AND ($4='' OR r.data->>'severity'=$4)
 AND (cardinality($5::text[])=0 OR r.data->>'site'=ANY($5::text[]) OR ($10 AND coalesce(r.data->>'site','')=''))
 AND ($6='' OR position(lower($6) in lower(concat_ws(' ',r.data->>'name',r.data->>'summary',r.data->>'owner',r.data->>'ip',r.data->>'service',r.data->>'number',r.data->>'source_id',r.data->>'source_ip',r.data->>'site')))>0)
 AND ($7='' OR r.data->>'acknowledged'=$7) AND ($8='' OR r.data->>'known_error'=$8)
 AND ($15='' OR ($15='unassigned' AND coalesce(r.data->>'owner_id','')='') OR r.data->>'owner_id'=$15)
 AND ($16='' OR r.data->>'priority'=$16)
 AND ($17='' OR r.data->>'log_rule_id'=$17 OR (r.data->>'connector_id')||':'||(r.data->>'condition_key')=$17)
 AND ($18='' OR r.data->>'origin'=$18)
 AND ` + asset + " AND " + service + ") SELECT data,sort_keys,due_at,deadline_status FROM candidates WHERE ($14::text[] IS NULL OR sort_keys " + compare + " $14::text[] COLLATE \"C\") ORDER BY sort_keys " + direction + " LIMIT $9"
}
func (t *Tx) orderedSQLPage(ctx context.Context, table string, options PageOptions, scope string, after []string) (Page, error) {
	sites := options.AllowedSites
	if sites == nil {
		sites = []string{}
	}
	rows, err := t.sql.Query(ctx, orderedPageSQL(table, options.Sort), t.WS, options.Status, options.Site, options.Severity, sites, options.Query, options.Acknowledged, options.KnownError, options.Limit+1, sharedReadTable(table), options.AssetID, options.ServiceID, t.now, after, options.OwnerID, options.Priority, options.RuleID, options.Group)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	out := Page{Items: []Object{}, Sort: options.Sort, AsOf: Stamp(t.now)}
	var previous []string
	for rows.Next() {
		var raw []byte
		var keys []string
		var due *time.Time
		var status string
		if err = rows.Scan(&raw, &keys, &due, &status); err != nil {
			return Page{}, err
		}
		if len(out.Items) == options.Limit {
			out.NextCursor = encodeOrderedCursor(scope, previous)
			break
		}
		var row Object
		if err = json.Unmarshal(raw, &row); err != nil {
			return Page{}, err
		}
		if table == "alerts" {
			at := ""
			if due != nil {
				at = queueClockKey(due.UTC())
			}
			row["queue_order"] = Object{"sort": options.Sort, "ack_deadline_at": at, "deadline_status": status, "basis": "original_stage_zero_notification", "as_of": Stamp(t.now)}
		}
		out.Items = append(out.Items, row)
		previous = keys
	}
	return out, rows.Err()
}
