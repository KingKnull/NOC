package logintel

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidQuery = errors.New("invalid AETHER log query")

const MaxQueryBytes = 4096
const MaxQueryTokens = 256
const MaxQueryDepth = 24
const orderedTimestampLayout = "2006-01-02T15:04:05.000000000Z"

// Query is an immutable validated AST. User text never becomes a backend pipe.
type Query struct{ root *queryNode }
type queryNode struct {
	op, field, value string
	left, right      *queryNode
}
type queryToken struct{ kind, value string }
type queryParser struct {
	tokens    []queryToken
	at, depth int
}

func queryError(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidQuery, reason) }

func queryTokens(input string) ([]queryToken, error) {
	if !utf8.ValidString(input) {
		return nil, queryError("invalid UTF-8 query")
	}
	if len(input) > MaxQueryBytes {
		return nil, queryError("query exceeds 4096 bytes")
	}
	var out []queryToken
	for i := 0; i < len(input); {
		if input[i] < 32 && input[i] != '\t' && input[i] != '\n' && input[i] != '\r' {
			return nil, queryError("control character")
		}
		if strings.ContainsRune(" \t\r\n", rune(input[i])) {
			i++
			continue
		}
		ch := input[i]
		switch ch {
		case '(', ')':
			out = append(out, queryToken{string(ch), string(ch)})
			i++
		case '"':
			start := i
			i++
			for i < len(input) && input[i] != '"' {
				if input[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(input) {
				return nil, queryError("unterminated quoted phrase")
			}
			i++
			value, err := strconv.Unquote(input[start:i])
			if err != nil {
				return nil, queryError("invalid quoted phrase")
			}
			if value == "" {
				return nil, queryError("empty phrase")
			}
			out = append(out, queryToken{"value", value})
		case '=', '!', '>', '<':
			start := i
			i++
			if i < len(input) && input[i] == '=' {
				i++
			}
			op := input[start:i]
			if op == "!" {
				return nil, queryError("use NOT or !=")
			}
			out = append(out, queryToken{"compare", op})
		default:
			start := i
			for i < len(input) && !strings.ContainsRune(" \t\r\n()\"=!<>", rune(input[i])) {
				if strings.ContainsRune("|`{}[];", rune(input[i])) || input[i] < 32 {
					return nil, queryError("backend syntax is not supported")
				}
				i++
			}
			value := input[start:i]
			if value == "" {
				return nil, queryError("invalid token")
			}
			kind := "word"
			if value == "AND" || value == "OR" || value == "NOT" {
				kind = value
			}
			out = append(out, queryToken{kind, value})
		}
		if len(out) > MaxQueryTokens {
			return nil, queryError("too many query tokens")
		}
	}
	return out, nil
}

func ParseQuery(input string) (*Query, error) {
	tokens, err := queryTokens(strings.TrimSpace(input))
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return &Query{root: &queryNode{op: "all"}}, nil
	}
	p := queryParser{tokens: tokens}
	root, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.at != len(tokens) {
		return nil, queryError("unexpected token")
	}
	return &Query{root: root}, nil
}
func (p *queryParser) peek(kind string) bool {
	return p.at < len(p.tokens) && p.tokens[p.at].kind == kind
}
func (p *queryParser) take() queryToken { t := p.tokens[p.at]; p.at++; return t }
func (p *queryParser) parseOr() (*queryNode, error) {
	n, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek("OR") {
		p.take()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		n = &queryNode{op: "or", left: n, right: right}
	}
	return n, nil
}
func (p *queryParser) parseAnd() (*queryNode, error) {
	n, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.at < len(p.tokens) && !p.peek("OR") && !p.peek(")") {
		if p.peek("AND") {
			p.take()
		}
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		n = &queryNode{op: "and", left: n, right: right}
	}
	return n, nil
}
func (p *queryParser) parseUnary() (*queryNode, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > MaxQueryDepth {
		return nil, queryError("query nesting exceeds limit")
	}
	if p.at >= len(p.tokens) {
		return nil, queryError("missing expression")
	}
	if p.peek("NOT") {
		p.take()
		n, err := p.parseUnary()
		return &queryNode{op: "not", left: n}, err
	}
	if p.peek("(") {
		p.take()
		n, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if !p.peek(")") {
			return nil, queryError("unclosed parenthesis")
		}
		p.take()
		return n, nil
	}
	t := p.take()
	if t.kind != "word" && t.kind != "value" {
		return nil, queryError("expected text or field filter")
	}
	if t.kind == "value" {
		return &queryNode{op: "text", value: t.value}, nil
	}
	if t.value == "*" {
		return &queryNode{op: "all"}, nil
	}
	field, value, colon := strings.Cut(t.value, ":")
	op := "="
	if colon || p.peek("compare") {
		name, ok := canonicalField(field)
		if !ok {
			return nil, queryError("unknown or protected field")
		}
		if !colon || value == "" {
			if p.peek("compare") {
				op = p.take().value
			}
			if p.at >= len(p.tokens) {
				return nil, queryError("missing field value")
			}
			v := p.take()
			if v.kind != "word" && v.kind != "value" {
				return nil, queryError("invalid field value")
			}
			value = v.value
		}
		if len(value) > 1024 || value == "" {
			return nil, queryError("field value exceeds limit")
		}
		if op != "=" && op != "!=" {
			if !numericField(name) && name != "timestamp" && name != "received_timestamp" {
				return nil, queryError("ordering requires numeric or timestamp field")
			}
			if numericField(name) {
				if _, err := strconv.ParseInt(value, 10, 64); err != nil {
					return nil, queryError("comparison requires integer")
				}
			}
		}
		if name == "timestamp" || name == "received_timestamp" {
			at, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				return nil, queryError("timestamp must be RFC3339")
			}
			value = at.UTC().Format(orderedTimestampLayout)
		}
		if colon && op == "=" && (name == "message" || name == "raw_message") {
			op = "contains"
		}
		return &queryNode{op: op, field: name, value: value}, nil
	}
	return &queryNode{op: "text", value: t.value}, nil
}

var queryFieldAliases = map[string]string{
	"host": "hostname", "hostname": "hostname", "source": "source_name", "source_name": "source_name", "source_id": "source_id", "source_type": "source_type",
	"severity": "severity", "severity_code": "severity_code", "facility": "facility", "priority": "priority", "application": "application", "service": "service",
	"user": "user_name", "user_name": "user_name", "process": "process_name", "process_name": "process_name", "process_id": "process_id",
	"event.category": "event_category", "event_category": "event_category", "event.action": "event_action", "event_action": "event_action",
	"event.outcome": "event_outcome", "event_outcome": "event_outcome", "event.code": "event_code", "event_code": "event_code",
	"source_ip": "source_ip", "source.ip": "source_ip", "destination_ip": "destination_ip", "destination.ip": "destination_ip", "transport_peer_ip": "transport_peer_ip",
	"asset_id": "asset_id", "site": "site", "event_id": "event_id", "timestamp": "timestamp", "received_timestamp": "received_timestamp",
	"message": "message", "raw_message": "raw_message", "parser_name": "parser_name", "parser_version": "parser_version", "parse_status": "parse_status",
}
var structuredQueryField = regexp.MustCompile(`^structured_fields\.[A-Za-z][A-Za-z0-9_.-]{0,63}$`)

func canonicalField(field string) (string, bool) {
	if v, ok := queryFieldAliases[field]; ok {
		return v, true
	}
	return field, structuredQueryField.MatchString(field)
}
func numericField(field string) bool {
	return field == "facility" || field == "priority" || field == "severity_code"
}

// FieldValue exposes only the query allowlist, never protected scope credentials.
func FieldValue(event Event, field string) (string, bool) {
	if field == "workspace_id" {
		return event.WorkspaceID, true
	}
	field, ok := canonicalField(field)
	if !ok {
		return "", false
	}
	switch field {
	case "hostname":
		return event.Hostname, true
	case "source_name":
		return event.SourceName, true
	case "source_id":
		return event.SourceID, true
	case "source_type":
		return event.SourceType, true
	case "severity":
		return event.Severity, true
	case "severity_code":
		return strconv.Itoa(event.SeverityCode), true
	case "facility":
		return strconv.Itoa(event.Facility), true
	case "priority":
		return strconv.Itoa(event.Priority), true
	case "application":
		return event.Application, true
	case "service":
		return event.Service, true
	case "user_name":
		return event.UserName, true
	case "process_name":
		return event.ProcessName, true
	case "process_id":
		return event.ProcessID, true
	case "event_category":
		return event.EventCategory, true
	case "event_action":
		return event.EventAction, true
	case "event_outcome":
		return event.EventOutcome, true
	case "event_code":
		return event.EventCode, true
	case "source_ip":
		return event.SourceIP, true
	case "destination_ip":
		return event.DestinationIP, true
	case "transport_peer_ip":
		return event.TransportPeerIP, true
	case "asset_id":
		return event.AssetID, true
	case "site":
		return event.Site, true
	case "event_id":
		return event.EventID, true
	case "timestamp":
		return event.Timestamp.UTC().Format(orderedTimestampLayout), true
	case "received_timestamp":
		return event.ReceivedTimestamp.UTC().Format(orderedTimestampLayout), true
	case "message":
		return event.Message, true
	case "raw_message":
		return event.RawMessage, true
	case "parser_name":
		return event.ParserName, true
	case "parser_version":
		return event.ParserVersion, true
	case "parse_status":
		return event.ParseStatus, true
	}
	if strings.HasPrefix(field, "structured_fields.") {
		key := strings.TrimPrefix(field, "structured_fields.")
		value, exists := event.StructuredFields[key]
		if !exists {
			var current any = event.StructuredFields
			for _, part := range strings.Split(key, ".") {
				m, ok := current.(map[string]any)
				if !ok {
					return "", false
				}
				current, exists = m[part]
				if !exists {
					return "", false
				}
			}
			value = current
		}
		switch value.(type) {
		case string, bool, float64, int, int64, uint64, json.Number:
			return fmt.Sprint(value), true
		}
	}
	return "", false
}

func (q *Query) Match(event Event, caseSensitive bool) bool {
	return q != nil && q.root != nil && q.root.match(event, caseSensitive)
}
func (n *queryNode) match(event Event, cs bool) bool {
	switch n.op {
	case "all":
		return true
	case "and":
		return n.left.match(event, cs) && n.right.match(event, cs)
	case "or":
		return n.left.match(event, cs) || n.right.match(event, cs)
	case "not":
		return !n.left.match(event, cs)
	case "text":
		return queryContains(event.Message, n.value, cs)
	}
	value, ok := FieldValue(event, n.field)
	if !ok {
		return n.op == "!="
	}
	wanted := n.value
	if n.op == ">" || n.op == ">=" || n.op == "<" || n.op == "<=" {
		comparison := strings.Compare(value, wanted)
		if numericField(n.field) {
			v, e1 := strconv.ParseInt(value, 10, 64)
			w, e2 := strconv.ParseInt(wanted, 10, 64)
			if e1 != nil || e2 != nil {
				return false
			}
			if v < w {
				comparison = -1
			} else if v > w {
				comparison = 1
			} else {
				comparison = 0
			}
		}
		switch n.op {
		case ">":
			return comparison > 0
		case ">=":
			return comparison >= 0
		case "<":
			return comparison < 0
		case "<=":
			return comparison <= 0
		}
	}
	switch n.op {
	case "contains":
		return queryContains(value, wanted, cs)
	case "!=":
		if !cs {
			return !strings.EqualFold(value, wanted)
		}
		return value != wanted
	default:
		if !cs {
			return strings.EqualFold(value, wanted)
		}
		return value == wanted
	}
}

func queryContains(value, wanted string, cs bool) bool {
	if cs {
		return strings.Contains(value, wanted)
	}
	matched, _ := regexp.MatchString("(?i)"+regexp.QuoteMeta(wanted), value)
	return matched
}

func backendField(field string) string {
	if field == "message" {
		return "_msg"
	}
	return field
}
func regexLiteral(value string, cs, exact bool) string {
	if exact {
		value = "^" + regexp.QuoteMeta(value) + "$"
	} else {
		value = regexp.QuoteMeta(value)
	}
	if !cs {
		value = "(?i)" + value
	}
	return strconv.Quote(value)
}

// LogsQL returns only a filter expression. Backend scope/time/budgets are separate.
func (q *Query) LogsQL(caseSensitive bool) string {
	if q == nil || q.root == nil {
		return "*"
	}
	return q.root.logsQL(caseSensitive)
}
func (n *queryNode) logsQL(cs bool) string {
	switch n.op {
	case "all":
		return "*"
	case "and":
		return "(" + n.left.logsQL(cs) + " AND " + n.right.logsQL(cs) + ")"
	case "or":
		return "(" + n.left.logsQL(cs) + " OR " + n.right.logsQL(cs) + ")"
	case "not":
		return "NOT (" + n.left.logsQL(cs) + ")"
	case "text":
		return "_msg:~" + regexLiteral(n.value, cs, false)
	}
	field := backendField(n.field)
	switch n.op {
	case "contains":
		return field + ":~" + regexLiteral(n.value, cs, false)
	case "!=":
		return "NOT (" + field + ":~" + regexLiteral(n.value, cs, true) + ")"
	case "=":
		if cs {
			return field + ":=" + strconv.Quote(n.value)
		}
		return field + ":~" + regexLiteral(n.value, false, true)
	default:
		if numericField(n.field) {
			return field + ":" + n.op + n.value
		}
		return field + ":" + n.op + strconv.Quote(n.value)
	}
}

func validQueryText(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
