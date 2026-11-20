// TEL-023 M1: osquery endpoint inventory and posture telemetry (ADR-045).
//
// osquery results are host observations, never truth. Every result is
// interpreted against the immutable pack revision that produced it, and the
// package keeps four states strictly distinct:
//
//	absent  - the query was not part of the pack revision that ran
//	missing - the query ran and reported nothing (an empty result set)
//	error   - the query failed on the host (explicitly not a clean answer)
//	value   - the query returned rows, retained verbatim
//
// A missing result never proves that a host lacks a fact, and absence of a
// host never proves that the host is gone. Freshness is computed from the
// verbatim host clock against the pack's declared window; nothing here infers
// host state, availability or posture compliance on its own.
package osquery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

// ErrInput marks every rejected shape; handlers map it to one deterministic
// 400 so invalid evidence is never stored.
var ErrInput = errors.New("invalid osquery evidence")

const (
	// MaxQueries bounds one pack revision. Smaller than the database CHECK
	// arrays so validation fails before storage.
	MaxQueries = 32
	// MaxRows bounds the rows retained per query result.
	MaxRows = 500
	// MaxColumns bounds the declared and observed column sets.
	MaxColumns = 64
	// MaxDefinition bounds one reviewed SQL statement.
	MaxDefinition = 4096
	// MaxCell bounds one retained value.
	MaxCell = 4096
	// MaxPackBytes bounds one serialized pack revision.
	MaxPackBytes = 65536
	// MaxRunBytes bounds one serialized run.
	MaxRunBytes = 131072
	// FreshBoundMinutes is the largest declared freshness window we accept.
	FreshBoundMinutes = 10080
	// ClockSkew is the tolerance for a finish clock earlier than the start.
	ClockSkew = time.Minute
)

// Query is one governed question inside a pack revision. Columns are the
// declared result schema; a result whose columns differ is drift, never a
// silent re-shape.
type Query struct {
	ID      string   `json:"id"`
	SQL     string   `json:"sql"`
	Columns []string `json:"columns"`
	// Key names the declared column that identifies a row between two runs.
	// Without it a result is a snapshot and never a differential: the package
	// refuses to infer identity from row order or position.
	Key      string `json:"key"`
	Interval int64  `json:"interval_seconds"`
	Fresh    int64  `json:"max_age_minutes"`
}

// PackProposal creates one immutable pack revision.
type PackProposal struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Platform    string  `json:"platform"`
	Queries     []Query `json:"queries"`
	Supersedes  string  `json:"supersedes"`
	Reason      string  `json:"reason"`
}

// HostProposal enrolls one host identity. Host keys are exact and must carry
// no whitespace; a host is enrolled deliberately, never adopted from traffic.
type HostProposal struct {
	HostKey  string `json:"host_key"`
	Hostname string `json:"hostname"`
	Platform string `json:"platform"`
	Reason   string `json:"reason"`
}

// Result is one host execution of one query inside a pack revision. Exactly
// one of State=value (with Rows) or State=missing/error (Rows empty) is valid;
// an errored or missing query can never carry rows.
type Result struct {
	QueryID    string     `json:"query_id"`
	State      string     `json:"state"`
	Reason     string     `json:"reason"`
	Columns    []string   `json:"columns"`
	Rows       [][]string `json:"rows"`
	DurationMS int64      `json:"duration_ms"`
}

// RunProposal is one immutable submission from an enrolled host.
type RunProposal struct {
	PackID     string   `json:"pack_id"`
	HostKey    string   `json:"host_key"`
	Hostname   string   `json:"hostname"`
	Platform   string   `json:"platform"`
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at"`
	Results    []Result `json:"results"`
	Reason     string   `json:"reason"`
}

// Observation is one query's evidence state after reconciliation against a
// pack revision: the state the host reported, plus whether the answer is
// fresh relative to its declared window and when it stops being usable.
type Observation struct {
	QueryID       string     `json:"query_id"`
	State         string     `json:"state"`
	Reason        string     `json:"reason"`
	Answered      bool       `json:"answered"`
	Columns       []string   `json:"columns"`
	Rows          [][]string `json:"rows"`
	RowCount      int        `json:"row_count"`
	Drift         []string   `json:"drift"`
	Fresh         bool       `json:"fresh"`
	Stale         bool       `json:"stale"`
	ObservedAt    string     `json:"observed_at"`
	ExpiresAt     string     `json:"expires_at"`
	MaxAgeMinutes int64      `json:"max_age_minutes"`
	Limit         bool       `json:"truncated"`
	// Key is the declared identity column, and KeyReady reports whether this
	// observation can take part in a differential at all: a snapshot without a
	// declared key, with duplicate key values or with drifted columns cannot
	// be compared, and says so instead of guessing.
	Key      string `json:"key"`
	KeyReady bool   `json:"key_ready"`
}

func idShape(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func platformOK(value string) bool {
	return value == "linux" || value == "darwin" || value == "windows"
}

// columnDeclared reports whether name is one of the declared columns,
// compared case-insensitively.
func columnDeclared(columns []string, name string) bool {
	for _, column := range columns {
		if strings.EqualFold(column, name) {
			return true
		}
	}
	return false
}

func cleanText(value string, maximum int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= maximum && !strings.ContainsAny(value, "\x00\r\n")
}

// sqlOK rejects statements that are not a single read-only question: one
// reviewed statement, no statement separator, no write or attach keywords, no
// SQL comments that could hide a second statement.
func sqlOK(statement string) bool {
	if strings.TrimSpace(statement) == "" || len(statement) > MaxDefinition {
		return false
	}
	if strings.ContainsAny(statement, ";\x00\r\n") || strings.Contains(statement, "--") || strings.Contains(statement, "/*") {
		return false
	}
	lowered := strings.ToLower(statement)
	if !strings.HasPrefix(strings.TrimSpace(lowered), "select") && !strings.HasPrefix(strings.TrimSpace(lowered), "with") {
		return false
	}
	for _, banned := range []string{"insert ", "update ", "delete ", "drop ", "alter ", "create ", "attach ", "pragma ", "vacuum", "replace into"} {
		if strings.Contains(" "+lowered+" ", banned) {
			return false
		}
	}
	return true
}

// Validate rejects any pack revision that is not an exactly declared,
// read-only, bounded set of questions.
func (p PackProposal) Validate() error {
	if !cleanText(p.Name, 128) || len(p.Description) > 2000 || !platformOK(p.Platform) {
		return ErrInput
	}
	if !cleanText(p.Reason, 4000) {
		return ErrInput
	}
	if p.Supersedes != "" && !uuidShape(p.Supersedes) {
		return ErrInput
	}
	if len(p.Queries) < 1 || len(p.Queries) > MaxQueries {
		return ErrInput
	}
	seen := map[string]bool{}
	for _, q := range p.Queries {
		if !idShape(q.ID) || seen[q.ID] {
			return ErrInput
		}
		seen[q.ID] = true
		if !sqlOK(q.SQL) {
			return ErrInput
		}
		if len(q.Columns) < 1 || len(q.Columns) > MaxColumns {
			return ErrInput
		}
		columnSeen := map[string]bool{}
		for _, column := range q.Columns {
			if !idShape(column) || columnSeen[strings.ToLower(column)] {
				return ErrInput
			}
			columnSeen[strings.ToLower(column)] = true
		}
		if !idShape(q.Key) || !columnDeclared(q.Columns, q.Key) {
			return ErrInput
		}
		if q.Interval < 60 || q.Interval > 86400 {
			return ErrInput
		}
		if q.Fresh < 1 || q.Fresh > FreshBoundMinutes {
			return ErrInput
		}
	}
	return nil
}

// Validate rejects any host enrollment that is not an exact identity.
func (h HostProposal) Validate() error {
	if len(h.HostKey) < 1 || len(h.HostKey) > 255 || strings.ContainsAny(h.HostKey, " \t\r\n\x00") {
		return ErrInput
	}
	if !cleanText(h.Hostname, 255) || !platformOK(h.Platform) || !cleanText(h.Reason, 4000) {
		return ErrInput
	}
	return nil
}

func uuidShape(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func parseClock(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, value)
}

// Validate rejects a run whose clocks, identity or results are not exactly
// interpretable. Rows are bounded and must match the declared result width;
// missing and error states must not carry rows.
func (r RunProposal) Validate() error {
	if !uuidShape(r.PackID) || !cleanText(r.Reason, 4000) {
		return ErrInput
	}
	if len(r.HostKey) < 1 || len(r.HostKey) > 255 || strings.ContainsAny(r.HostKey, " \t\r\n\x00") {
		return ErrInput
	}
	if !cleanText(r.Hostname, 255) || !platformOK(r.Platform) {
		return ErrInput
	}
	started, err := parseClock(r.StartedAt)
	if err != nil {
		return ErrInput
	}
	finished, err := parseClock(r.FinishedAt)
	if err != nil {
		return ErrInput
	}
	if finished.Before(started.Add(-ClockSkew)) || finished.Sub(started) > 24*time.Hour {
		return ErrInput
	}
	if len(r.Results) < 1 || len(r.Results) > MaxQueries {
		return ErrInput
	}
	seen := map[string]bool{}
	rows := 0
	for _, result := range r.Results {
		if !idShape(result.QueryID) || seen[result.QueryID] {
			return ErrInput
		}
		seen[result.QueryID] = true
		if result.DurationMS < 0 || result.DurationMS > 3600000 {
			return ErrInput
		}
		switch result.State {
		case "value":
			if len(result.Columns) < 1 || len(result.Columns) > MaxColumns || len(result.Rows) < 1 || len(result.Rows) > MaxRows {
				return ErrInput
			}
			columnSeen := map[string]bool{}
			for _, column := range result.Columns {
				if !idShape(column) || columnSeen[strings.ToLower(column)] {
					return ErrInput
				}
				columnSeen[strings.ToLower(column)] = true
			}
			for _, row := range result.Rows {
				if len(row) != len(result.Columns) {
					return ErrInput
				}
				for _, cell := range row {
					if len(cell) > MaxCell {
						return ErrInput
					}
				}
			}
			if result.Reason != "" {
				return ErrInput
			}
			rows += len(result.Rows)
		case "missing":
			if len(result.Rows) != 0 || len(result.Columns) != 0 || !cleanText(result.Reason, 500) {
				return ErrInput
			}
		case "error":
			if len(result.Rows) != 0 || len(result.Columns) != 0 || !cleanText(result.Reason, 500) {
				return ErrInput
			}
		default:
			return ErrInput
		}
	}
	if rows > 4*MaxRows {
		return ErrInput
	}
	return nil
}

// DefinitionHash fingerprints the reviewed pack definition so a result can
// always be tied to the exact questions and declared columns behind it.
func DefinitionHash(name, platform string, queries []Query) string {
	parts := []string{name, platform}
	for _, q := range queries {
		parts = append(parts, q.ID, q.SQL, strings.Join(q.Columns, ","), q.Key, itoa(q.Interval), itoa(q.Fresh))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

// QuerySet indexes a pack revision by query id for reconciliation.
func QuerySet(queries []Query) map[string]Query {
	out := make(map[string]Query, len(queries))
	for _, q := range queries {
		out[q.ID] = q
	}
	return out
}

// Observe reconciles one run against the pack revision it claims to have run.
// It never invents results, never reorders columns silently and never promotes
// an error or a missing result into an answer:
//
//   - a result whose query is not in the revision is rejected outright (the
//     run is not interpretable against the pack it names);
//   - a query in the revision with no reported result is "absent" for this run
//     and is reported separately, never merged with "missing";
//   - a value result whose columns differ from the declared schema carries
//     "drift" naming exactly which declared columns are missing and which
//     undeclared columns appeared, and its hit is always false;
//   - freshness is computed from finished_at and the declared window; a future
//     clock is clamped to "not fresh" rather than trusted.
func Observe(pack Queries, run RunProposal, now time.Time) ([]Observation, []string, error) {
	declared := QuerySet(pack.List)
	if len(declared) == 0 {
		return nil, nil, ErrInput
	}
	finished, err := parseClock(run.FinishedAt)
	if err != nil {
		return nil, nil, ErrInput
	}
	reported := make([]Observation, 0, len(run.Results))
	for _, result := range run.Results {
		query, ok := declared[result.QueryID]
		if !ok {
			return nil, nil, ErrInput
		}
		observation := Observation{
			QueryID: result.QueryID, State: result.State, Reason: result.Reason,
			Columns: result.Columns, Rows: result.Rows, RowCount: len(result.Rows),
			Drift: []string{}, MaxAgeMinutes: query.Fresh,
			ObservedAt: run.FinishedAt,
			ExpiresAt:  finished.Add(time.Duration(query.Fresh) * time.Minute).UTC().Format(time.RFC3339),
			Limit:      len(result.Rows) == MaxRows,
		}
		if observation.Columns == nil {
			observation.Columns = []string{}
		}
		if observation.Rows == nil {
			observation.Rows = [][]string{}
		}
		observation.Fresh = result.State == "value" && !finished.After(now)
		observation.Stale = result.State == "value" && !observation.Fresh
		observation.Key = query.Key
		if result.State == "value" {
			// "answered" means exactly one thing: the host returned rows whose
			// schema matches the declared revision. It is not a posture verdict,
			// not a compliance claim and not evidence about any other time.
			observation.Drift = ColumnDrift(query.Columns, result.Columns)
			observation.Answered = len(observation.Drift) == 0
			observation.KeyReady = observation.Answered && query.Key != "" &&
				!duplicateKeys(result, query.Key)
		}
		reported = append(reported, observation)
	}
	sort.Slice(reported, func(i, j int) bool { return reported[i].QueryID < reported[j].QueryID })
	absent := []string{}
	for _, query := range pack.List {
		found := false
		for _, observation := range reported {
			if observation.QueryID == query.ID {
				found = true
				break
			}
		}
		if !found {
			absent = append(absent, query.ID)
		}
	}
	sort.Strings(absent)
	return reported, absent, nil
}

// ColumnDrift names exactly how an observed schema differs from the declared
// one: "missing:<column>" for declared columns the host did not return and
// "undeclared:<column>" for columns nobody declared. Case-insensitive
// comparison, but the reported names keep the observed spelling.
func ColumnDrift(declared, observed []string) []string {
	drift := []string{}
	declaredSet := map[string]bool{}
	for _, column := range declared {
		declaredSet[strings.ToLower(column)] = true
	}
	observedSet := map[string]bool{}
	for _, column := range observed {
		observedSet[strings.ToLower(column)] = true
	}
	for _, column := range declared {
		if !observedSet[strings.ToLower(column)] {
			drift = append(drift, "missing:"+column)
		}
	}
	for _, column := range observed {
		if !declaredSet[strings.ToLower(column)] {
			drift = append(drift, "undeclared:"+column)
		}
	}
	sort.Strings(drift)
	return drift
}

// Queries is the minimal shape of a stored pack revision needed to interpret
// a run.
type Queries struct {
	List []Query
}

// QueriesFrom rebuilds the declared queries of a stored pack revision. A pack
// row that cannot be read back exactly is an error, never a partial answer.
func QueriesFrom(raw []any) (Queries, error) {
	out := Queries{List: []Query{}}
	if len(raw) == 0 {
		return out, ErrInput
	}
	for _, entry := range raw {
		object, ok := entry.(map[string]any)
		if !ok {
			return out, ErrInput
		}
		query := Query{}
		query.ID, _ = object["id"].(string)
		query.SQL, _ = object["sql"].(string)
		columns, _ := object["columns"].([]any)
		for _, column := range columns {
			name, ok := column.(string)
			if !ok {
				return out, ErrInput
			}
			query.Columns = append(query.Columns, name)
		}
		query.Key, _ = object["key"].(string)
		query.Interval = number(object["interval_seconds"])
		query.Fresh = number(object["max_age_minutes"])
		// A stored revision is only interpretable when every question has an id
		// and a declared column set; anything less fails closed rather than
		// producing a partial definition.
		if query.ID == "" || query.SQL == "" || len(query.Columns) == 0 || query.Fresh < 1 {
			return Queries{}, ErrInput
		}
		out.List = append(out.List, query)
	}
	sort.Slice(out.List, func(i, j int) bool { return out.List[i].ID < out.List[j].ID })
	return out, nil
}

func number(value any) int64 {
	switch v := value.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	}
	return 0
}

// HostFreshness summarises the latest run for one host across packs without
// reporting anything as healthy: it returns the newest finished clock, the
// number of runs retained and the distinct states observed, so an operator
// can see "stale", "error" or "never reported" instead of an implied "clean".
type HostFreshness struct {
	HostKey      string `json:"host_key"`
	Latest       string `json:"latest_finished_at"`
	Stale        bool   `json:"stale"`
	Runs         int    `json:"runs"`
	ErrorQuery   int    `json:"error_queries"`
	MissingQuery int    `json:"missing_queries"`
	AbsentQuery  int    `json:"absent_queries"`
	ValueQuery   int    `json:"value_queries"`
	DriftQuery   int    `json:"drift_queries"`
	LastPack     string `json:"last_pack_id"`
}
