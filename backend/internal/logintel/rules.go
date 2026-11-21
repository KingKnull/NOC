package logintel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const MaxRuleEvents = 100000

var ErrRuleBudget = errors.New("log rule evaluation budget exceeded")

type Condition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}
type SequenceStep struct {
	Name       string      `json:"name"`
	Conditions []Condition `json:"conditions"`
	MinCount   int         `json:"min_count"`
}
type Suppression struct {
	Name       string      `json:"name"`
	Conditions []Condition `json:"conditions"`
	StartsAt   time.Time   `json:"starts_at"`
	EndsAt     time.Time   `json:"ends_at"`
}
type RuleSchedule struct {
	Timezone    string `json:"timezone"`
	Weekdays    []int  `json:"weekdays"`
	StartMinute int    `json:"start_minute"`
	EndMinute   int    `json:"end_minute"`
	Outside     bool   `json:"outside"`
}
type Rule struct {
	ID                     string         `json:"id"`
	Name                   string         `json:"name"`
	Description            string         `json:"description"`
	WorkspaceID            string         `json:"workspace_id"`
	Site                   string         `json:"site"`
	Version                int            `json:"version"`
	Status                 string         `json:"status"`
	Type                   string         `json:"type"`
	Query                  string         `json:"query"`
	Conditions             []Condition    `json:"conditions"`
	GroupBy                []string       `json:"group_by"`
	DistinctField          string         `json:"distinct_field,omitempty"`
	Threshold              int            `json:"threshold"`
	Aggregation            string         `json:"aggregation,omitempty"`
	AggregateField         string         `json:"aggregate_field,omitempty"`
	NumericThreshold       float64        `json:"numeric_threshold,omitempty"`
	Comparison             string         `json:"comparison,omitempty"`
	WindowSeconds          int            `json:"window_seconds"`
	IntervalSeconds        int            `json:"interval_seconds"`
	CooldownSeconds        int            `json:"cooldown_seconds"`
	AllowedLatenessSeconds int            `json:"allowed_lateness_seconds"`
	Severity               string         `json:"severity"`
	DataRequirements       []string       `json:"data_requirements"`
	RequiredFields         []string       `json:"required_fields"`
	Sequence               []SequenceStep `json:"sequence,omitempty"`
	Exceptions             []Condition    `json:"exceptions,omitempty"`
	AllowList              []Condition    `json:"allow_list,omitempty"`
	DenyList               []Condition    `json:"deny_list,omitempty"`
	Suppressions           []Suppression  `json:"suppressions,omitempty"`
	Schedule               *RuleSchedule  `json:"schedule,omitempty"`
	FalsePositiveNotes     string         `json:"false_positive_notes"`
	CreateIncident         bool           `json:"create_incident"`
}
type Detection struct {
	MITREAttack        *AttackMapping    `json:"mitre_attack,omitempty"`
	ID                 string            `json:"id"`
	RuleID             string            `json:"rule_id"`
	RuleName           string            `json:"rule_name"`
	RuleVersion        int               `json:"rule_version"`
	RuleSHA256         string            `json:"rule_sha256"`
	Description        string            `json:"description"`
	Severity           string            `json:"severity"`
	Timestamp          time.Time         `json:"timestamp"`
	WorkspaceID        string            `json:"workspace_id"`
	Site               string            `json:"site"`
	GroupKey           string            `json:"group_key"`
	GroupValues        map[string]string `json:"group_values"`
	SourceEventIDs     []string          `json:"source_event_ids"`
	MatchedConditions  []Condition       `json:"matched_conditions"`
	Query              string            `json:"query"`
	WindowStart        time.Time         `json:"window_start"`
	WindowEnd          time.Time         `json:"window_end"`
	AffectedAssets     []string          `json:"affected_assets"`
	MatchCount         int               `json:"match_count"`
	AggregateValue     float64           `json:"aggregate_value,omitempty"`
	Evidence           map[string]any    `json:"evidence"`
	FalsePositiveNotes string            `json:"false_positive_notes"`
}
type CoverageReport struct {
	State              string   `json:"state"`
	Required           []string `json:"required"`
	Missing            []string `json:"missing"`
	MissingFieldEvents int      `json:"missing_field_events"`
	Explanation        string   `json:"explanation"`
}
type SuppressedMatch struct {
	EventID string `json:"event_id"`
	Reason  string `json:"reason"`
}
type Evaluation struct {
	Detections    []Detection       `json:"detections"`
	Coverage      CoverageReport    `json:"coverage"`
	Examined      int               `json:"examined"`
	Eligible      int               `json:"eligible"`
	IgnoredLate   int               `json:"ignored_late"`
	IgnoredSkewed int               `json:"ignored_skewed"`
	Suppressed    []SuppressedMatch `json:"suppressed"`
	WindowStart   time.Time         `json:"window_start"`
	WindowEnd     time.Time         `json:"window_end"`
}

type compiledCondition struct {
	condition  Condition
	expression *regexp.Regexp
}
type compiledRule struct {
	query                               *Query
	conditions, exceptions, allow, deny []compiledCondition
	sequence                            [][]compiledCondition
	suppressions                        [][]compiledCondition
	location                            *time.Location
}

// RuleHash binds the complete immutable definition, including version and scope.
func RuleHash(rule Rule) string {
	b, _ := json.Marshal(rule)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func compileConditions(conditions []Condition) ([]compiledCondition, error) {
	if len(conditions) > 64 {
		return nil, fmt.Errorf("at most 64 conditions are supported")
	}
	compiled := make([]compiledCondition, 0, len(conditions))
	for _, c := range conditions {
		if c.Field == "" || len(c.Field) > 128 || len(c.Value) > 2048 {
			return nil, fmt.Errorf("invalid condition field or value size")
		}
		if !validRuleField(c.Field) {
			return nil, fmt.Errorf("unsupported condition field %q", c.Field)
		}
		switch c.Operator {
		case "eq", "neq", "contains", "icontains", "prefix", "exists", "not_exists", "gt", "gte", "lt", "lte", "regex", "iregex":
		default:
			return nil, fmt.Errorf("unsupported condition operator %q", c.Operator)
		}
		cc := compiledCondition{condition: c}
		if c.Operator == "regex" || c.Operator == "iregex" {
			pattern := c.Value
			if c.Operator == "iregex" {
				pattern = "(?i)" + pattern
			}
			expr, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("invalid RE2 expression: %w", err)
			}
			cc.expression = expr
		}
		if c.Operator == "gt" || c.Operator == "gte" || c.Operator == "lt" || c.Operator == "lte" {
			v, err := strconv.ParseFloat(c.Value, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("invalid finite numeric comparison")
			}
		}
		compiled = append(compiled, cc)
	}
	return compiled, nil
}

func validRuleField(field string) bool {
	if strings.HasPrefix(field, "structured_fields.") {
		key := strings.TrimPrefix(field, "structured_fields.")
		return key != "" && len(key) <= 96 && !strings.ContainsAny(key, " \t\r\n|()\"'")
	}
	switch field {
	case "event_id", "workspace_id", "site", "host", "hostname", "source", "source_name", "source_id", "source_type", "source_ip", "destination_ip", "transport_peer_ip", "asset_id", "severity", "severity_code", "facility", "priority", "application", "service", "process", "process_name", "process_id", "user", "user_name", "event.category", "event_category", "event.action", "event_action", "event.outcome", "event_outcome", "event.code", "event_code", "message", "timestamp", "received_timestamp", "parse_status", "parser_name":
		return true
	}
	return false
}

func compileRule(rule Rule) (*compiledRule, error) {
	if rule.ID == "" || len(rule.ID) > 128 || rule.Name == "" || len(rule.Name) > 200 || len(rule.Description) > 4096 || rule.Version < 1 {
		return nil, fmt.Errorf("rule identity, name and version are required")
	}
	if len(rule.WorkspaceID) > 128 || len(rule.Site) > 256 || len(rule.FalsePositiveNotes) > 4096 || math.IsNaN(rule.NumericThreshold) || math.IsInf(rule.NumericThreshold, 0) {
		return nil, fmt.Errorf("invalid rule scope, explanation or numeric threshold")
	}
	for _, requirement := range rule.DataRequirements {
		if requirement == "" || len(requirement) > 256 {
			return nil, fmt.Errorf("invalid data requirement")
		}
	}
	switch rule.Status {
	case "draft", "testing", "enabled", "disabled", "archived":
	default:
		return nil, fmt.Errorf("invalid rule lifecycle state")
	}
	switch rule.Type {
	case "match", "threshold", "frequency", "count", "aggregation", "sequence":
	default:
		return nil, fmt.Errorf("invalid rule type")
	}
	switch rule.Severity {
	case "emergency", "alert", "critical", "error", "warning", "notice", "info", "debug":
	default:
		return nil, fmt.Errorf("invalid rule severity")
	}
	if rule.WindowSeconds < 1 || rule.WindowSeconds > 86400 || rule.IntervalSeconds < 1 || rule.IntervalSeconds > 86400 || rule.CooldownSeconds < 0 || rule.CooldownSeconds > 604800 || rule.AllowedLatenessSeconds < 0 || rule.AllowedLatenessSeconds > 3600 {
		return nil, fmt.Errorf("invalid rule time or scheduling bounds")
	}
	if rule.Threshold < 1 || rule.Threshold > MaxRuleEvents || len(rule.GroupBy) > 8 || len(rule.RequiredFields) > 32 || len(rule.DataRequirements) > 32 || len(rule.Suppressions) > 32 {
		return nil, fmt.Errorf("invalid threshold or rule cardinality")
	}
	for _, field := range append(append([]string{}, rule.GroupBy...), rule.RequiredFields...) {
		if !validRuleField(field) {
			return nil, fmt.Errorf("unsupported rule field %q", field)
		}
	}
	if rule.DistinctField != "" && !validRuleField(rule.DistinctField) {
		return nil, fmt.Errorf("unsupported distinct field")
	}
	if rule.Type == "aggregation" {
		switch rule.Aggregation {
		case "sum", "avg", "min", "max", "distinct":
		default:
			return nil, fmt.Errorf("unsupported aggregation")
		}
		if !validRuleField(rule.AggregateField) || math.IsNaN(rule.NumericThreshold) || math.IsInf(rule.NumericThreshold, 0) {
			return nil, fmt.Errorf("invalid aggregate field or threshold")
		}
		switch rule.Comparison {
		case "gt", "gte", "lt", "lte", "eq":
		default:
			return nil, fmt.Errorf("invalid aggregate comparison")
		}
	}
	q, err := ParseQuery(rule.Query)
	if err != nil {
		return nil, err
	}
	c := &compiledRule{query: q, location: time.UTC}
	if c.conditions, err = compileConditions(rule.Conditions); err != nil {
		return nil, err
	}
	if c.exceptions, err = compileConditions(rule.Exceptions); err != nil {
		return nil, err
	}
	if c.allow, err = compileConditions(rule.AllowList); err != nil {
		return nil, err
	}
	if c.deny, err = compileConditions(rule.DenyList); err != nil {
		return nil, err
	}
	if rule.Type == "sequence" {
		if len(rule.Sequence) < 2 || len(rule.Sequence) > 8 {
			return nil, fmt.Errorf("sequence needs 2 to 8 stages")
		}
		for _, step := range rule.Sequence {
			if step.MinCount < 1 || step.MinCount > MaxRuleEvents || len(step.Conditions) == 0 {
				return nil, fmt.Errorf("invalid sequence count or empty stage")
			}
			cc, err := compileConditions(step.Conditions)
			if err != nil {
				return nil, err
			}
			c.sequence = append(c.sequence, cc)
		}
	}
	for _, suppression := range rule.Suppressions {
		if suppression.Name == "" || len(suppression.Name) > 128 || len(suppression.Conditions) == 0 || suppression.StartsAt.IsZero() || !suppression.EndsAt.After(suppression.StartsAt) || suppression.EndsAt.Sub(suppression.StartsAt) > 366*24*time.Hour {
			return nil, fmt.Errorf("suppression requires named conditions and finite absolute interval")
		}
		cc, err := compileConditions(suppression.Conditions)
		if err != nil {
			return nil, err
		}
		c.suppressions = append(c.suppressions, cc)
	}
	if schedule := rule.Schedule; schedule != nil {
		if schedule.Timezone == "" || len(schedule.Weekdays) == 0 || len(schedule.Weekdays) > 7 || schedule.StartMinute < 0 || schedule.StartMinute >= 1440 || schedule.EndMinute < 0 || schedule.EndMinute > 1440 || schedule.StartMinute == schedule.EndMinute {
			return nil, fmt.Errorf("invalid rule schedule")
		}
		seen := map[int]bool{}
		for _, day := range schedule.Weekdays {
			if day < 0 || day > 6 || seen[day] {
				return nil, fmt.Errorf("invalid schedule weekday")
			}
			seen[day] = true
		}
		c.location, err = time.LoadLocation(schedule.Timezone)
		if err != nil {
			return nil, fmt.Errorf("unknown schedule timezone: %w", err)
		}
	}
	return c, nil
}

func ValidateRule(rule Rule) error { _, err := compileRule(rule); return err }

// ValidRuleTransition describes editing controls; approval/current authority stay in the application.
func ValidRuleTransition(from, to string) bool {
	switch from {
	case "draft":
		return to == "testing" || to == "archived"
	case "testing":
		return to == "enabled" || to == "draft" || to == "archived"
	case "enabled":
		return to == "disabled"
	case "disabled":
		return to == "testing" || to == "enabled" || to == "archived"
	}
	return false
}

// CooldownActive is deterministic; callers must read and commit cooldown state
// in the same fenced domain transaction as detection/incident publication.
func CooldownActive(previous, current Detection, seconds int) bool {
	return seconds > 0 && previous.WorkspaceID == current.WorkspaceID && previous.RuleID == current.RuleID && previous.Site == current.Site && previous.GroupKey == current.GroupKey && !current.Timestamp.Before(previous.Timestamp) && current.Timestamp.Before(previous.Timestamp.Add(time.Duration(seconds)*time.Second))
}

func matchesCondition(event Event, c compiledCondition) bool {
	value, exists := FieldValue(event, c.condition.Field)
	switch c.condition.Operator {
	case "exists":
		return exists && value != ""
	case "not_exists":
		return !exists || value == ""
	}
	if !exists {
		return false
	}
	switch c.condition.Operator {
	case "eq":
		return value == c.condition.Value
	case "neq":
		return value != c.condition.Value
	case "contains":
		return strings.Contains(value, c.condition.Value)
	case "icontains":
		return strings.Contains(strings.ToLower(value), strings.ToLower(c.condition.Value))
	case "prefix":
		return strings.HasPrefix(value, c.condition.Value)
	case "regex", "iregex":
		return c.expression.MatchString(value)
	case "gt", "gte", "lt", "lte":
		x, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
		y, _ := strconv.ParseFloat(c.condition.Value, 64)
		return compareNumber(x, y, c.condition.Operator)
	}
	return false
}
func matchesAll(event Event, conditions []compiledCondition) bool {
	for _, c := range conditions {
		if !matchesCondition(event, c) {
			return false
		}
	}
	return true
}
func matchesAny(event Event, conditions []compiledCondition) bool {
	for _, c := range conditions {
		if matchesCondition(event, c) {
			return true
		}
	}
	return false
}
func compareNumber(x, y float64, operator string) bool {
	switch operator {
	case "gt":
		return x > y
	case "gte":
		return x >= y
	case "lt":
		return x < y
	case "lte":
		return x <= y
	case "eq":
		return x == y
	}
	return false
}

func scheduleMatches(at time.Time, schedule *RuleSchedule, location *time.Location) bool {
	if schedule == nil {
		return true
	}
	local := at.In(location)
	minute := local.Hour()*60 + local.Minute()
	day := int(local.Weekday())
	within := false
	for _, weekday := range schedule.Weekdays {
		if schedule.StartMinute < schedule.EndMinute {
			within = within || (weekday == day && minute >= schedule.StartMinute && minute < schedule.EndMinute)
		} else {
			within = within || (weekday == day && minute >= schedule.StartMinute) || ((weekday+1)%7 == day && minute < schedule.EndMinute)
		}
	}
	if schedule.Outside {
		return !within
	}
	return within
}

func ruleGroup(rule Rule, event Event) (string, map[string]string, bool) {
	values := map[string]string{"workspace_id": event.WorkspaceID, "site": event.Site}
	for _, field := range rule.GroupBy {
		value, ok := FieldValue(event, field)
		if !ok || value == "" {
			return "", nil, false
		}
		values[field] = value
	}
	b, _ := json.Marshal(values)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), values, true
}

// Evaluate is side-effect free and also supports historical simulation. It never
// creates incidents, advances a checkpoint or applies cooldown state.
func Evaluate(rule Rule, events []Event, from, to time.Time) ([]Detection, error) {
	result, err := EvaluateDetailed(rule, events, from, to)
	return result.Detections, err
}
func EvaluateDetailed(rule Rule, events []Event, from, to time.Time) (Evaluation, error) {
	return EvaluateWithCoverage(rule, events, from, to, nil)
}

// availableData must come from current collector/source health, not a rule or
// untrusted log payload. An omitted declaration leaves negative findings unknown.
func EvaluateWithCoverage(rule Rule, events []Event, from, to time.Time, availableData []string) (Evaluation, error) {
	result := Evaluation{Detections: []Detection{}, Suppressed: []SuppressedMatch{}, WindowStart: from.UTC(), WindowEnd: to.UTC(), Coverage: CoverageReport{State: "unverified", Required: append([]string{}, rule.DataRequirements...), Missing: []string{}, Explanation: "Historical events cannot prove collector coverage or absence of matching activity."}}
	c, err := compileRule(rule)
	if err != nil {
		return result, err
	}
	if rule.WorkspaceID == "" {
		return result, fmt.Errorf("evaluation requires an authority-bound workspace")
	}
	if from.IsZero() || to.IsZero() || !to.After(from) || to.Sub(from) > time.Duration(rule.WindowSeconds)*time.Second || len(events) > MaxRuleEvents {
		return result, ErrRuleBudget
	}
	if availableData != nil {
		available := map[string]bool{}
		for _, name := range availableData {
			available[name] = true
		}
		for _, required := range rule.DataRequirements {
			if !available[required] {
				result.Coverage.Missing = append(result.Coverage.Missing, required)
			}
		}
		if len(result.Coverage.Missing) > 0 {
			result.Coverage.State = "insufficient_data"
			result.Coverage.Explanation = "Required current source telemetry is unavailable; no negative detection conclusion is valid."
		} else {
			result.Coverage.State = "declared_available"
			result.Coverage.Explanation = "Required telemetry was declared available by the caller; scope/freshness qualification remains the caller's responsibility."
		}
	}
	groups := map[string][]Event{}
	groupValues := map[string]map[string]string{}
	identities := map[string]string{}
	totalBytes := 0
	for _, event := range events {
		if event.WorkspaceID != rule.WorkspaceID || rule.Site != "" && event.Site != rule.Site {
			continue
		}
		result.Examined++
		if event.Timestamp.IsZero() || event.Timestamp.Before(from) || !event.Timestamp.Before(to) {
			continue
		}
		status, _ := event.IngestionMetadata["timestamp_status"].(string)
		if status == "invalid" || status == "skewed" || status == "clock_skew" || status == "future" || status == "future_skew" {
			result.IgnoredSkewed++
			continue
		}
		if event.ReceivedTimestamp.After(to.Add(time.Duration(rule.AllowedLatenessSeconds) * time.Second)) {
			result.IgnoredLate++
			continue
		}
		if event.EventID == "" {
			return result, fmt.Errorf("event identity is required for deterministic evaluation")
		}
		encoded, err := json.Marshal(event)
		if err != nil {
			return result, fmt.Errorf("invalid stored event: %w", err)
		}
		totalBytes += len(encoded)
		if len(encoded) > 262144 || totalBytes > 32<<20 {
			return result, ErrRuleBudget
		}
		digest := sha256.Sum256(encoded)
		hash := hex.EncodeToString(digest[:])
		if old, exists := identities[event.EventID]; exists {
			if old != hash {
				return result, fmt.Errorf("conflicting immutable event identity")
			}
			continue
		}
		identities[event.EventID] = hash
		if !c.query.Match(event, false) || !matchesAll(event, c.conditions) || !scheduleMatches(event.Timestamp, rule.Schedule, c.location) {
			continue
		}
		if matchesAny(event, c.exceptions) {
			result.Suppressed = append(result.Suppressed, SuppressedMatch{event.EventID, "exception"})
			continue
		}
		if matchesAny(event, c.allow) {
			result.Suppressed = append(result.Suppressed, SuppressedMatch{event.EventID, "allow_list"})
			continue
		}
		if len(c.deny) > 0 && !matchesAny(event, c.deny) {
			continue
		}
		suppressed := false
		for i, suppression := range rule.Suppressions {
			if !event.Timestamp.Before(suppression.StartsAt) && event.Timestamp.Before(suppression.EndsAt) && matchesAll(event, c.suppressions[i]) {
				result.Suppressed = append(result.Suppressed, SuppressedMatch{event.EventID, "suppression:" + suppression.Name})
				suppressed = true
				break
			}
		}
		if suppressed {
			continue
		}
		missing := false
		for _, field := range rule.RequiredFields {
			value, ok := FieldValue(event, field)
			if !ok || value == "" {
				missing = true
				break
			}
		}
		if missing {
			result.Coverage.MissingFieldEvents++
			continue
		}
		key, values, ok := ruleGroup(rule, event)
		if !ok {
			result.Coverage.MissingFieldEvents++
			continue
		}
		result.Eligible++
		groups[key] = append(groups[key], event)
		groupValues[key] = values
	}
	if result.Coverage.MissingFieldEvents > 0 {
		result.Coverage.State = "insufficient_data"
		result.Coverage.Explanation = "Some candidate events lack fields needed for deterministic evaluation."
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := groups[key]
		sort.Slice(group, func(i, j int) bool {
			if group[i].Timestamp.Equal(group[j].Timestamp) {
				return group[i].EventID < group[j].EventID
			}
			return group[i].Timestamp.Before(group[j].Timestamp)
		})
		matched := group
		count := len(group)
		aggregate := float64(count)
		if rule.DistinctField != "" {
			distinct := map[string]bool{}
			for _, event := range group {
				value, ok := FieldValue(event, rule.DistinctField)
				if ok && value != "" {
					distinct[value] = true
				}
			}
			count = len(distinct)
		}
		if rule.Type == "sequence" {
			matched = sequenceMatches(rule, c, group)
			count = len(matched)
			if len(matched) == 0 {
				continue
			}
		}
		if rule.Type == "aggregation" {
			var valid bool
			aggregate, valid = aggregateEvents(rule, group)
			if !valid {
				result.Coverage.State = "insufficient_data"
				result.Coverage.MissingFieldEvents += len(group)
				result.Coverage.Explanation = "Aggregate fields are missing, malformed or outside finite numeric bounds."
				continue
			}
			if !compareNumber(aggregate, rule.NumericThreshold, rule.Comparison) {
				continue
			}
		} else if rule.Type != "sequence" && count < rule.Threshold {
			continue
		}
		detection := makeDetection(rule, matched, key, groupValues[key], from, to, count, aggregate)
		result.Detections = append(result.Detections, detection)
	}
	sort.Slice(result.Suppressed, func(i, j int) bool { return result.Suppressed[i].EventID < result.Suppressed[j].EventID })
	return result, nil
}

// Stages require strictly increasing event timestamps. An ID tie-break provides
// stable presentation but cannot prove causal ordering between tied timestamps.
func sequenceMatches(rule Rule, c *compiledRule, events []Event) []Event {
	stage, count := 0, 0
	matches := []Event{}
	var lastStageAt time.Time
	for _, event := range events {
		if stage >= len(c.sequence) {
			break
		}
		if stage > 0 && !event.Timestamp.After(lastStageAt) {
			continue
		}
		if !matchesAll(event, c.sequence[stage]) {
			continue
		}
		matches = append(matches, event)
		count++
		if count >= rule.Sequence[stage].MinCount {
			lastStageAt = event.Timestamp
			stage++
			count = 0
		}
	}
	if stage != len(c.sequence) {
		return nil
	}
	return matches
}
func aggregateEvents(rule Rule, events []Event) (float64, bool) {
	values := []float64{}
	distinct := map[string]bool{}
	for _, event := range events {
		raw, ok := FieldValue(event, rule.AggregateField)
		if !ok || raw == "" {
			return 0, false
		}
		if rule.Aggregation == "distinct" {
			distinct[raw] = true
			continue
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, false
		}
		values = append(values, value)
	}
	if rule.Aggregation == "distinct" {
		return float64(len(distinct)), true
	}
	if len(values) == 0 {
		return 0, false
	}
	value := values[0]
	if rule.Aggregation == "sum" || rule.Aggregation == "avg" {
		value = 0
	}
	for _, sample := range values {
		switch rule.Aggregation {
		case "sum", "avg":
			value += sample
		case "min":
			value = math.Min(value, sample)
		case "max":
			value = math.Max(value, sample)
		}
	}
	if rule.Aggregation == "avg" {
		value /= float64(len(values))
	}
	return value, !math.IsNaN(value) && !math.IsInf(value, 0)
}
func makeDetection(rule Rule, events []Event, key string, values map[string]string, from, to time.Time, count int, aggregate float64) Detection {
	ids := []string{}
	assets := map[string]bool{}
	hashes := map[string]string{}
	for _, event := range events {
		ids = append(ids, event.EventID)
		if event.AssetID != "" {
			assets[event.AssetID] = true
		}
		if event.RawSHA256 != "" {
			hashes[event.EventID] = event.RawSHA256
		}
	}
	assetIDs := []string{}
	for asset := range assets {
		assetIDs = append(assetIDs, asset)
	}
	sort.Strings(assetIDs)
	definition := RuleHash(rule)
	identity, _ := json.Marshal(struct {
		Rule, Group string
		From, To    time.Time
		Events      []string
	}{definition, key, from.UTC(), to.UTC(), ids})
	digest := sha256.Sum256(identity)
	matched := append([]Condition{}, rule.Conditions...)
	for _, step := range rule.Sequence {
		matched = append(matched, step.Conditions...)
	}
	return Detection{ID: hex.EncodeToString(digest[:]), RuleID: rule.ID, RuleName: rule.Name, RuleVersion: rule.Version, RuleSHA256: definition, Description: rule.Description, Severity: rule.Severity, Timestamp: to.UTC(), WorkspaceID: rule.WorkspaceID, Site: values["site"], GroupKey: key, GroupValues: values, SourceEventIDs: ids, MatchedConditions: matched, Query: rule.Query, WindowStart: from.UTC(), WindowEnd: to.UTC(), AffectedAssets: assetIDs, MatchCount: count, AggregateValue: aggregate, Evidence: map[string]any{"event_sha256": hashes, "time_basis": "event_timestamp", "window_bounds": "[from,to)", "sequence_timestamp_ties": "not_causal", "coverage": "source_coverage_requires_external_verification"}, FalsePositiveNotes: rule.FalsePositiveNotes}
}
