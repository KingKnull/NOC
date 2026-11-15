package logintel

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxEventBytes = 256 * 1024
const parserVersion = "1"

type NormalizeOptions struct {
	EventID, WorkspaceID, Site, SourceID, SourceName, SourceType, AssetID, PeerIP string
	ReceivedAt                                                                    time.Time
	Location                                                                      *time.Location
	MaxClockSkew                                                                  time.Duration
	Redactions                                                                    []RedactionRule
}

type RedactionRule struct {
	Name        string   `json:"name"`
	Pattern     string   `json:"pattern"`
	Replacement string   `json:"replacement"`
	Fields      []string `json:"fields,omitempty"`
}

var syslogSeverity = []string{"emergency", "alert", "critical", "error", "warning", "notice", "info", "debug"}
var goDefaultSlogHeader = regexp.MustCompile(`(?s)^([0-9]{4}/[0-9]{2}/[0-9]{2}) ([0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?) (DEBUG|INFO|WARN|ERROR) (.+)$`)

// Normalize retains exact source bytes separately from searchable text. Parse
// failures remain searchable with explicit status; invalid admission is rejected.
func Normalize(raw []byte, opts NormalizeOptions) (Event, error) {
	if len(raw) == 0 || len(raw) > MaxEventBytes {
		return Event{}, fmt.Errorf("event must contain 1-%d bytes", MaxEventBytes)
	}
	if opts.EventID == "" || opts.WorkspaceID == "" || opts.SourceID == "" || opts.ReceivedAt.IsZero() {
		return Event{}, errors.New("event identity, authenticated scope and received time are required")
	}
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	if opts.MaxClockSkew == 0 {
		opts.MaxClockSkew = 5 * time.Minute
	}
	if opts.MaxClockSkew < 0 {
		return Event{}, errors.New("clock skew allowance cannot be negative")
	}
	hash := sha256.Sum256(raw)
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	e := Event{SchemaVersion: 1, EventID: opts.EventID, Timestamp: opts.ReceivedAt.UTC(), ObservedTimestamp: opts.ReceivedAt.UTC(), ReceivedTimestamp: opts.ReceivedAt.UTC(), WorkspaceID: opts.WorkspaceID, Site: opts.Site, SourceID: opts.SourceID, SourceName: opts.SourceName, SourceType: opts.SourceType, AssetID: opts.AssetID, TransportPeerIP: opts.PeerIP, SourceIP: opts.PeerIP, Facility: -1, Severity: "unknown", SeverityCode: -1, Priority: -1, Message: text, RawMessage: text, RawBase64: base64.StdEncoding.EncodeToString(raw), RawSHA256: hex.EncodeToString(hash[:]), StructuredFields: map[string]any{}, ParserName: "plain", ParserVersion: parserVersion, ParseStatus: "unparsed", IngestionMetadata: map[string]any{"timestamp_status": "missing", "source_identity": "configured", "transport_peer_trusted": false}}
	if !utf8.Valid(raw) {
		e.IngestionMetadata["invalid_utf8"] = true
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		fields, err := decodeLogObject(trimmed)
		if err != nil {
			e.ParserName = "json"
			e.ParseStatus = "failed"
			e.IngestionMetadata["parse_error"] = err.Error()
		} else {
			e.ParserName = "json"
			e.ParseStatus = "parsed"
			e.StructuredFields = fields
			normalizeJSON(&e, fields, opts)
		}
	} else if len(trimmed) > 0 && trimmed[0] == '<' {
		if err := parseSyslog(&e, string(trimmed), opts); err != nil {
			e.ParseStatus = "failed"
			e.IngestionMetadata["parse_error"] = err.Error()
		}
	} else {
		if matched, err := parseClickHouseText(&e, string(trimmed), opts); matched {
			if err != nil {
				e.ParseStatus = "failed"
				e.IngestionMetadata["parse_error"] = err.Error()
			}
		} else if matched, err := parseGoDefaultSlog(&e, string(trimmed), opts); matched {
			if err != nil {
				e.ParseStatus = "failed"
				e.IngestionMetadata["parse_error"] = err.Error()
			}
		}
		if bytes.HasPrefix(trimmed, []byte("Start-Date:")) || bytes.HasPrefix(trimmed, []byte("Log started on:")) {
			header := strings.SplitN(string(trimmed), "\n", 2)[0]
			_, value, _ := strings.Cut(header, ":")
			value = strings.Join(strings.Fields(value), " ")
			parseLogTimestamp(&e, value, opts.Location)
			e.Application = "apt"
			e.ParserName = "apt"
			if e.IngestionMetadata["timestamp_status"] == "parsed" {
				e.ParseStatus = "parsed"
			}
		}
		// rsyslog file output commonly omits PRI but retains the BSD header.
		if len(text) >= 16 && text[3] == ' ' && text[6] == ' ' && text[9] == ':' && text[12] == ':' {
			_ = parseBSD(&e, text, opts)
		} else if len(text) >= 20 && text[4] == '-' && text[7] == '-' {
			_ = parseISOLogFile(&e, text, opts)
		}
	}
	ProjectNetworkMetadata(&e)
	classifyLog(&e)
	if !e.Timestamp.Equal(e.ReceivedTimestamp) {
		if e.Timestamp.After(e.ReceivedTimestamp.Add(opts.MaxClockSkew)) {
			e.IngestionMetadata["timestamp_status"] = "future_skew"
		} else if e.Timestamp.Before(e.ReceivedTimestamp.Add(-opts.MaxClockSkew)) {
			e.IngestionMetadata["late_arrival"] = true
		}
	}
	if err := RedactEvent(&e, opts.Redactions); err != nil {
		return Event{}, err
	}
	return e, nil
}

// The standard Go slog handler delegates its local date/time prefix to log's
// standard logger. Only its explicit canonical levels carry severity here;
// message keywords, the configured source name and transport peer are not host
// or level evidence.
func parseGoDefaultSlog(e *Event, text string, opts NormalizeOptions) (bool, error) {
	parts := goDefaultSlogHeader.FindStringSubmatch(text)
	if parts == nil {
		return false, nil
	}
	e.ParserName = "go-default-slog"
	e.Message = parts[4]
	level := strings.ToLower(parts[3])
	if level == "warn" {
		level = "warning"
	}
	for code, name := range syslogSeverity {
		if level == name {
			e.Severity, e.SeverityCode = name, code
		}
	}
	e.StructuredFields["log.level"] = parts[3]
	e.IngestionMetadata["severity_basis"] = "explicit_application_level"
	stamp := parts[1] + " " + parts[2]
	at, err := time.ParseInLocation("2006/01/02 15:04:05.999999", stamp, opts.Location)
	if err != nil || at.Year() < 1970 || at.Year() > 9999 {
		e.IngestionMetadata["timestamp_status"] = "invalid"
		e.IngestionMetadata["original_timestamp"] = stamp
		return true, errors.New("invalid Go default slog timestamp")
	}
	e.Timestamp = at.UTC()
	e.IngestionMetadata["timestamp_status"] = "parsed"
	e.IngestionMetadata["timezone_inferred"] = opts.Location.String()
	e.ParseStatus = "parsed"
	return true, nil
}

func decodeLogObject(raw []byte) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	count := 0
	value, err := readLogJSON(d, 0, &count)
	if err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errors.New("JSON must contain one object")
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("JSON log must be an object")
	}
	return fields, nil
}

func readLogJSON(d *json.Decoder, depth int, count *int) (any, error) {
	if depth > 8 || *count >= 512 {
		return nil, errors.New("JSON structure exceeds depth or field budget")
	}
	*count++
	t, err := d.Token()
	if err != nil {
		return nil, errors.New("malformed JSON")
	}
	switch t {
	case json.Delim('{'):
		out := map[string]any{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, errors.New("malformed JSON object")
			}
			k, ok := key.(string)
			if !ok || len(k) > 256 {
				return nil, errors.New("invalid JSON field")
			}
			if _, ok = out[k]; ok {
				return nil, errors.New("duplicate JSON key")
			}
			v, err := readLogJSON(d, depth+1, count)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		if end, err := d.Token(); err != nil || end != json.Delim('}') {
			return nil, errors.New("malformed JSON object")
		}
		return out, nil
	case json.Delim('['):
		out := []any{}
		for d.More() {
			v, err := readLogJSON(d, depth+1, count)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		if end, err := d.Token(); err != nil || end != json.Delim(']') {
			return nil, errors.New("malformed JSON array")
		}
		return out, nil
	default:
		if _, ok := t.(json.Delim); ok {
			return nil, errors.New("unexpected JSON delimiter")
		}
		return t, nil
	}
}

func logField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := fields[key]; ok {
			switch x := v.(type) {
			case string:
				return x
			case json.Number:
				return string(x)
			}
		}
		parts := strings.Split(key, ".")
		var v any = fields
		for _, part := range parts {
			object, ok := v.(map[string]any)
			if !ok {
				v = nil
				break
			}
			v = object[part]
		}
		switch x := v.(type) {
		case string:
			return x
		case json.Number:
			return string(x)
		}
	}
	return ""
}

func normalizeJSON(e *Event, f map[string]any, opts NormalizeOptions) {
	if message := logField(f, "message", "msg", "MESSAGE", "log.original"); message != "" {
		e.Message = message
	}
	e.Hostname = logField(f, "hostname", "host.name", "host", "_HOSTNAME")
	e.Application = logField(f, "application", "app", "SYSLOG_IDENTIFIER", "_COMM", "process.name")
	e.Service = logField(f, "service.name", "service", "_SYSTEMD_UNIT")
	e.ProcessName = logField(f, "process.name", "process_name", "_COMM")
	e.ProcessID = logField(f, "process.pid", "process_id", "pid", "_PID", "SYSLOG_PID")
	e.UserName = logField(f, "user.name", "user_name", "username", "user", "_UID")
	e.EventCategory = logField(f, "event.category", "event_category", "category")
	e.EventAction = logField(f, "event.action", "event_action", "action")
	e.EventOutcome = logField(f, "event.outcome", "event_outcome", "outcome")
	e.EventCode = logField(f, "event.code", "event_code", "code")
	if ip := logField(f, "source.ip", "source_ip", "srcip", "src"); net.ParseIP(ip) != nil {
		e.SourceIP = ip
	}
	if ip := logField(f, "destination.ip", "destination_ip", "dstip", "dst"); net.ParseIP(ip) != nil {
		e.DestinationIP = ip
	}
	if severity := strings.ToLower(logField(f, "severity", "level", "log.level")); severity != "" {
		if severity == "warn" {
			severity = "warning"
		}
		if severity == "err" {
			severity = "error"
		}
		for code, name := range syslogSeverity {
			if severity == name {
				e.Severity = name
				e.SeverityCode = code
			}
		}
	}
	if priority := logField(f, "PRIORITY", "severity_code"); priority != "" {
		if n, err := strconv.Atoi(priority); err == nil && n >= 0 && n <= 7 {
			e.SeverityCode = n
			e.Severity = syslogSeverity[n]
		}
	}
	if facility := logField(f, "SYSLOG_FACILITY", "facility"); facility != "" {
		if n, err := strconv.Atoi(facility); err == nil && n >= 0 && n <= 23 {
			e.Facility = n
		}
	}
	if e.Facility >= 0 && e.SeverityCode >= 0 {
		e.Priority = e.Facility*8 + e.SeverityCode
	}
	timestamp := logField(f, "timestamp", "@timestamp", "time", "datetime")
	if micros := logField(f, "__REALTIME_TIMESTAMP"); micros != "" {
		if n, err := strconv.ParseInt(micros, 10, 64); err == nil && n > 0 {
			e.Timestamp = time.UnixMicro(n).UTC()
			e.IngestionMetadata["timestamp_status"] = "parsed"
			e.ParserName = "journald"
		} else {
			e.IngestionMetadata["timestamp_status"] = "invalid"
			e.IngestionMetadata["original_timestamp"] = micros
		}
	} else if timestamp != "" {
		parseLogTimestamp(e, timestamp, opts.Location)
	}
}

func parseLogTimestamp(e *Event, value string, loc *time.Location) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999"} {
		if at, err := time.ParseInLocation(layout, value, loc); err == nil && at.Year() >= 1970 && at.Year() <= 9999 {
			e.Timestamp = at.UTC()
			e.IngestionMetadata["timestamp_status"] = "parsed"
			return
		}
	}
	e.IngestionMetadata["timestamp_status"] = "invalid"
	e.IngestionMetadata["original_timestamp"] = value
}

func RedactEvent(e *Event, rules []RedactionRule) error {
	if len(rules) > 32 {
		return errors.New("at most 32 redaction rules are supported")
	}
	for _, rule := range rules {
		if rule.Name == "" || len(rule.Name) > 80 || len(rule.Pattern) == 0 || len(rule.Pattern) > 1024 || len(rule.Replacement) > 256 || len(rule.Fields) > 32 {
			return errors.New("invalid redaction rule budget")
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			return errors.New("invalid RE2 redaction pattern")
		}
		selected := func(field string) bool {
			if len(rule.Fields) == 0 {
				return true
			}
			for _, name := range rule.Fields {
				if name == field {
					return true
				}
			}
			return false
		}
		for field, value := range map[string]*string{"message": &e.Message, "raw_message": &e.RawMessage, "user_name": &e.UserName, "hostname": &e.Hostname, "application": &e.Application, "source_ip": &e.SourceIP, "destination_ip": &e.DestinationIP} {
			if selected(field) {
				*value = re.ReplaceAllString(*value, rule.Replacement)
			}
		}
		if selected("structured_fields") {
			redactLogFields(e.StructuredFields, re, rule.Replacement)
		}
		if e.IngestionMetadata == nil {
			e.IngestionMetadata = map[string]any{}
		}
		e.IngestionMetadata["redacted"] = true
	}
	return nil
}

func redactLogFields(v any, re *regexp.Regexp, replacement string) {
	switch x := v.(type) {
	case map[string]any:
		for key, value := range x {
			if s, ok := value.(string); ok {
				x[key] = re.ReplaceAllString(s, replacement)
			} else {
				redactLogFields(value, re, replacement)
			}
		}
	case []any:
		for i, value := range x {
			if s, ok := value.(string); ok {
				x[i] = re.ReplaceAllString(s, replacement)
			} else {
				redactLogFields(value, re, replacement)
			}
		}
	}
}
