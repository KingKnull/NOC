package logintel

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var clickHouseTextHeader = regexp.MustCompile(`(?s)^([0-9]{4}\.[0-9]{2}\.[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{6}) \[ *([0-9]{1,20}) *\] \{([^{}\r\n]{0,128})\} <(Trace|Debug|Information|Notice|Warning|Error|Critical|Fatal)> ([^\x00-\x1f\x7f]{1,255}?): (.+)$`)
var vmwareUSBArbitratorHeader = regexp.MustCompile(`(?s)^([0-9]{4}-[0-9]{2}-[0-9]{2}T[^ \r\n]{1,53}) -(EMERGENCY|ALERT|CRITICAL|ERROR|WARNING|NOTICE|INFO|DEBUG) vmware-usbarbitrator ([0-9]{1,20}) \[([^\]\r\n]{0,1000})\] (.+)$`)

// ClickHouse's text logger declares a local wall clock, thread id, query context,
// Poco level and logger component. Neither thread nor query context establishes
// process identity or authenticated resource/session scope.
func parseClickHouseText(e *Event, text string, opts NormalizeOptions) (bool, error) {
	parts := clickHouseTextHeader.FindStringSubmatch(text)
	if parts == nil || strings.TrimSpace(parts[5]) == "" {
		return false, nil
	}
	level := map[string]string{"Trace": "debug", "Debug": "debug", "Information": "info", "Notice": "notice", "Warning": "warning", "Error": "error", "Critical": "critical", "Fatal": "critical"}[parts[4]]
	e.ParserName = "clickhouse-text"
	e.Application = parts[5]
	e.Message = parts[6]
	for code, name := range syslogSeverity {
		if level == name {
			e.Severity, e.SeverityCode = name, code
		}
	}
	e.StructuredFields["thread_id"] = parts[2]
	if parts[3] != "" {
		e.StructuredFields["query_id"] = parts[3]
	}
	e.StructuredFields["log.level"] = parts[4]
	e.StructuredFields["logger.name"] = parts[5]
	e.IngestionMetadata["severity_basis"] = "explicit_application_level"
	e.IngestionMetadata["severity_mapping"] = "clickhouse_poco_to_syslog_v1"
	at, err := time.ParseInLocation("2006.01.02 15:04:05.000000", parts[1], opts.Location)
	if err != nil || at.Year() < 1970 || at.Year() > 9999 {
		e.IngestionMetadata["timestamp_status"] = "invalid"
		e.IngestionMetadata["original_timestamp"] = parts[1]
		return true, errors.New("invalid ClickHouse text timestamp")
	}
	e.Timestamp = at.UTC()
	e.IngestionMetadata["timestamp_status"] = "parsed"
	e.IngestionMetadata["timezone_inferred"] = opts.Location.String()
	e.ParseStatus = "parsed"
	return true, nil
}

// The program and complete header distinguish this explicit -LEVEL application
// format from an ordinary rsyslog hostname field that happens to be -INFO.
func parseVMwareUSBArbitrator(e *Event, text string, opts NormalizeOptions) (bool, error) {
	parts := vmwareUSBArbitratorHeader.FindStringSubmatch(text)
	if parts == nil {
		return false, nil
	}
	e.ParserName = "vmware-usbarbitrator"
	e.Application, e.ProcessName, e.ProcessID = "vmware-usbarbitrator", "vmware-usbarbitrator", parts[3]
	e.Message = parts[5]
	level := strings.ToLower(parts[2])
	for code, name := range syslogSeverity {
		if level == name {
			e.Severity, e.SeverityCode = name, code
		}
	}
	e.StructuredFields["log.level"] = parts[2]
	e.StructuredFields["application_header"] = parts[4]
	e.IngestionMetadata["severity_basis"] = "explicit_application_level"
	at, err := time.Parse(time.RFC3339Nano, parts[1])
	if err != nil || at.Year() < 1970 || at.Year() > 9999 {
		e.IngestionMetadata["timestamp_status"] = "invalid"
		e.IngestionMetadata["original_timestamp"] = parts[1]
		e.ParseStatus = "failed"
		e.IngestionMetadata["parse_error"] = "invalid VMware USB arbitrator timestamp"
		return true, errors.New("invalid VMware USB arbitrator timestamp")
	}
	e.Timestamp = at.UTC()
	e.IngestionMetadata["timestamp_status"] = "parsed"
	e.ParseStatus = "parsed"
	return true, nil
}
