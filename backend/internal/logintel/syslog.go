package logintel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func parseSyslog(e *Event, text string, opts NormalizeOptions) error {
	e.ParserName = "syslog"
	end := strings.IndexByte(text, '>')
	if end < 2 || end > 4 {
		return errors.New("invalid syslog priority")
	}
	priority, err := strconv.Atoi(text[1:end])
	if err != nil || priority < 0 || priority > 191 {
		return errors.New("syslog priority must be 0-191")
	}
	e.Priority = priority
	e.Facility = priority / 8
	e.SeverityCode = priority % 8
	e.Severity = syslogSeverity[e.SeverityCode]
	remainder := text[end+1:]
	if strings.HasPrefix(remainder, "1 ") {
		return parseRFC5424(e, remainder, opts)
	}
	if len(remainder) > 1 && remainder[0] >= '0' && remainder[0] <= '9' && strings.IndexByte(remainder, ' ') > 0 && strings.IndexByte(remainder, ' ') < 4 {
		return errors.New("unsupported syslog version")
	}
	return parseBSD(e, remainder, opts)
}

func parseRFC5424(e *Event, text string, opts NormalizeOptions) error {
	e.ParserName = "rfc5424"
	parts := strings.SplitN(text, " ", 7)
	if len(parts) != 7 {
		return errors.New("incomplete RFC5424 header")
	}
	limits := []int{3, 64, 255, 48, 128, 32}
	for i, value := range parts[:6] {
		if len(value) == 0 || len(value) > limits[i] {
			return fmt.Errorf("invalid RFC5424 header field %d", i)
		}
		for _, c := range value {
			if c < 33 || c > 126 {
				return errors.New("non-ASCII RFC5424 header")
			}
		}
	}
	if parts[1] != "-" {
		parseLogTimestamp(e, parts[1], opts.Location)
	}
	if parts[2] != "-" {
		e.Hostname = parts[2]
	}
	if parts[3] != "-" {
		e.Application = parts[3]
		e.ProcessName = parts[3]
	}
	if parts[4] != "-" {
		e.ProcessID = parts[4]
	}
	if parts[5] != "-" {
		e.EventCode = parts[5]
	}
	fields, message, err := parseStructuredData(parts[6])
	if err != nil {
		return err
	}
	e.StructuredFields["syslog_structured_data"] = fields
	e.Message = strings.TrimPrefix(message, "\uFEFF")
	e.ParseStatus = "parsed"
	return nil
}

// parseStructuredData enforces RFC5424's escaped quotes, backslashes and ]
// rather than splitting an SD element at the first closing bracket.
func parseStructuredData(input string) (map[string]any, string, error) {
	out := map[string]any{}
	if input == "-" {
		return out, "", nil
	}
	if strings.HasPrefix(input, "- ") {
		return out, input[2:], nil
	}
	pos := 0
	params := 0
	for pos < len(input) && input[pos] == '[' {
		pos++
		start := pos
		for pos < len(input) && input[pos] != ' ' && input[pos] != ']' {
			pos++
		}
		id := input[start:pos]
		if !validSDName(id) {
			return nil, "", errors.New("invalid syslog structured data ID")
		}
		if _, exists := out[id]; exists {
			return nil, "", errors.New("duplicate syslog structured data ID")
		}
		values := map[string]any{}
		for pos < len(input) && input[pos] == ' ' {
			pos++
			start = pos
			for pos < len(input) && input[pos] != '=' {
				pos++
				if pos-start > 32 {
					break
				}
			}
			name := input[start:pos]
			if !validSDName(name) || pos >= len(input) || input[pos] != '=' {
				return nil, "", errors.New("invalid structured data parameter")
			}
			pos++
			if pos >= len(input) || input[pos] != '"' {
				return nil, "", errors.New("structured data value must be quoted")
			}
			pos++
			var value strings.Builder
			closed := false
			for pos < len(input) {
				c := input[pos]
				pos++
				if c == '"' {
					closed = true
					break
				}
				if c == '\\' {
					if pos >= len(input) {
						return nil, "", errors.New("incomplete structured data escape")
					}
					next := input[pos]
					if next == '\\' || next == '"' || next == ']' {
						c = next
						pos++
					} else {
						value.WriteByte('\\')
					}
				} else if c == ']' {
					return nil, "", errors.New("unescaped structured data bracket")
				}
				value.WriteByte(c)
			}
			if !closed {
				return nil, "", errors.New("unterminated structured data value")
			}
			if _, exists := values[name]; exists {
				return nil, "", errors.New("duplicate structured data parameter")
			}
			params++
			if params > 128 {
				return nil, "", errors.New("structured data field budget exceeded")
			}
			values[name] = value.String()
		}
		if pos >= len(input) || input[pos] != ']' {
			return nil, "", errors.New("unterminated structured data element")
		}
		pos++
		out[id] = values
	}
	if len(out) == 0 {
		return nil, "", errors.New("missing RFC5424 structured data")
	}
	if pos == len(input) {
		return out, "", nil
	}
	if input[pos] != ' ' {
		return nil, "", errors.New("invalid structured data separator")
	}
	return out, input[pos+1:], nil
}

func validSDName(name string) bool {
	if len(name) < 1 || len(name) > 32 {
		return false
	}
	for _, c := range name {
		if c < 33 || c > 126 || c == '=' || c == ']' || c == '"' {
			return false
		}
	}
	return true
}

func parseBSD(e *Event, text string, opts NormalizeOptions) error {
	e.ParserName = "rfc3164"
	if len(text) < 16 {
		return errors.New("incomplete RFC3164 timestamp")
	}
	stamp := text[:15]
	at, err := time.ParseInLocation("Jan _2 15:04:05", stamp, opts.Location)
	if err != nil {
		e.IngestionMetadata["timestamp_status"] = "invalid"
		e.IngestionMetadata["original_timestamp"] = stamp
		return errors.New("invalid RFC3164 timestamp")
	}
	// BSD timestamps omit the year and zone. Choose the nearest receive year,
	// retaining the inference in metadata instead of asserting source certainty.
	received := opts.ReceivedAt.In(opts.Location)
	best := time.Date(received.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), 0, opts.Location)
	distance := func(a time.Time) time.Duration {
		d := received.Sub(a)
		if d < 0 {
			return -d
		}
		return d
	}
	for _, year := range []int{received.Year() - 1, received.Year() + 1} {
		candidate := time.Date(year, at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), 0, opts.Location)
		if distance(candidate) < distance(best) {
			best = candidate
		}
	}
	e.Timestamp = best.UTC()
	e.IngestionMetadata["timestamp_status"] = "inferred"
	e.IngestionMetadata["timezone_inferred"] = opts.Location.String()
	e.IngestionMetadata["year_inferred"] = true
	rest := strings.TrimLeft(text[15:], " ")
	separator := strings.IndexByte(rest, ' ')
	if separator < 1 {
		return errors.New("missing RFC3164 hostname or message")
	}
	e.Hostname = rest[:separator]
	if len(e.Hostname) > 255 {
		return errors.New("RFC3164 hostname budget exceeded")
	}
	e.Message = rest[separator+1:]
	if colon := strings.IndexByte(e.Message, ':'); colon > 0 && colon <= 128 {
		tag := e.Message[:colon]
		if !strings.ContainsAny(tag, " \t") {
			e.Application = tag
			e.ProcessName = tag
			if bracket := strings.IndexByte(tag, '['); bracket > 0 && strings.HasSuffix(tag, "]") {
				e.Application = tag[:bracket]
				e.ProcessName = e.Application
				e.ProcessID = tag[bracket+1 : len(tag)-1]
			}
			e.Message = strings.TrimLeft(e.Message[colon+1:], " ")
		}
	}
	e.ParseStatus = "parsed"
	return nil
}

func parseISOLogFile(e *Event, text string, opts NormalizeOptions) error {
	if matched, err := parseVMwareUSBArbitrator(e, strings.TrimSpace(text), opts); matched {
		return err
	}
	parts := strings.SplitN(text, " ", 3)
	if len(parts) != 3 {
		return errors.New("incomplete rsyslog RFC3339 file header")
	}
	parseLogTimestamp(e, parts[0], opts.Location)
	if e.IngestionMetadata["timestamp_status"] != "parsed" {
		return errors.New("invalid rsyslog file timestamp")
	}
	e.ParserName = "rsyslog-rfc3339"
	e.Hostname = parts[1]
	e.Message = parts[2]
	if colon := strings.IndexByte(e.Message, ':'); colon > 0 && colon <= 128 {
		tag := e.Message[:colon]
		if !strings.ContainsAny(tag, " \t") {
			e.Application = tag
			e.ProcessName = tag
			if bracket := strings.IndexByte(tag, '['); bracket > 0 && strings.HasSuffix(tag, "]") {
				e.Application = tag[:bracket]
				e.ProcessName = e.Application
				e.ProcessID = tag[bracket+1 : len(tag)-1]
			}
			e.Message = strings.TrimLeft(e.Message[colon+1:], " ")
		}
	}
	e.ParseStatus = "parsed"
	return nil
}
