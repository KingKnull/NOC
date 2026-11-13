package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const maxTelemetryQueryBytes = 2 << 20
const maxTelemetryQuerySeries = 256

// encoding/json also matches struct fields case-insensitively. Reject aliases
// before typed decoding so differently cased keys cannot override partialness
// or other evidence that a second consumer would interpret differently.
func telemetryQueryKeys(raw json.RawMessage, allowed ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for key := range fields {
		known := false
		for _, candidate := range allowed {
			known = known || key == candidate
		}
		if !known {
			return false
		}
	}
	return true
}

// The store is outside PostgreSQL's RLS boundary. Check its returned evidence,
// not just the selector sent to it, before exporting anything to an operator.
func collectorQueryEvidence(raw json.RawMessage, metric string, scope map[string]string, start, end time.Time, step int) (json.RawMessage, error) {
	invalid := fmt.Errorf("telemetry query evidence is unavailable")
	if len(raw) > maxTelemetryQueryBytes || !utf8.Valid(raw) || step < 1 || end.Before(start) {
		return nil, invalid
	}
	var envelope struct {
		Status string `json:"status"`
		Data   *struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Metric map[string]json.RawMessage `json:"metric"`
				Values [][]json.RawMessage        `json:"values"`
			} `json:"result"`
		} `json:"data"`
		Warnings  []string        `json:"warnings,omitempty"`
		Infos     []string        `json:"infos,omitempty"`
		Stats     json.RawMessage `json:"stats,omitempty"`
		IsPartial bool            `json:"isPartial,omitempty"`
	}
	// Reuse bounded recursive duplicate-key rejection; no signature is implied.
	if evidence.Strict(raw, &envelope) != nil || envelope.Status != "success" || envelope.Data == nil || envelope.Data.ResultType != "matrix" || envelope.Data.Result == nil || len(envelope.Data.Result) > maxTelemetryQuerySeries || envelope.IsPartial || len(envelope.Warnings) > 0 {
		return nil, invalid
	}
	if !telemetryQueryKeys(raw, "status", "data", "warnings", "infos", "stats", "isPartial") {
		return nil, invalid
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if !telemetryQueryKeys(fields["data"], "resultType", "result") {
		return nil, invalid
	}
	var data map[string]json.RawMessage
	_ = json.Unmarshal(fields["data"], &data)
	var rows []json.RawMessage
	_ = json.Unmarshal(data["result"], &rows)
	for _, row := range rows {
		if !telemetryQueryKeys(row, "metric", "values") {
			return nil, invalid
		}
	}
	maxPoints := int(end.Sub(start)/(time.Duration(step)*time.Second)) + 1
	// VictoriaMetrics stores clocks at millisecond resolution.
	first, last := float64(start.UnixMilli())/1000, float64(end.UnixMilli())/1000
	seen := map[string]bool{}
	result := make([]Object, 0, len(envelope.Data.Result))
	for _, series := range envelope.Data.Result {
		if series.Metric == nil || len(series.Metric) > 37 || len(series.Values) < 1 || len(series.Values) > maxPoints {
			return nil, invalid
		}
		labels := map[string]string{}
		for key, rawLabel := range series.Metric {
			var value string
			if bytes.Equal(bytes.TrimSpace(rawLabel), []byte("null")) || json.Unmarshal(rawLabel, &value) != nil || !telemetryName.MatchString(key) || len(value) > 256 || strings.ContainsAny(value, "\r\n\x00") {
				return nil, invalid
			}
			if key != "__name__" && !telemetryTagAllow[key] {
				if _, required := scope[key]; !required {
					return nil, invalid
				}
			}
			labels[key] = value
		}
		if labels["__name__"] != metric {
			return nil, invalid
		}
		for key, value := range scope {
			if actual, present := labels[key]; !present || actual != value {
				return nil, invalid
			}
		}
		identity := string(Marshal(labels))
		if seen[identity] {
			return nil, invalid
		}
		seen[identity] = true
		previous := math.Inf(-1)
		for _, point := range series.Values {
			if len(point) != 2 {
				return nil, invalid
			}
			var clock float64
			var text string
			if bytes.Equal(bytes.TrimSpace(point[0]), []byte("null")) || json.Unmarshal(point[0], &clock) != nil || math.IsNaN(clock) || math.IsInf(clock, 0) || clock < first || clock > last || clock <= previous || bytes.Equal(bytes.TrimSpace(point[1]), []byte("null")) || json.Unmarshal(point[1], &text) != nil || len(text) > 128 || strings.TrimSpace(text) != text {
				return nil, invalid
			}
			value, err := strconv.ParseFloat(text, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, invalid
			}
			previous = clock
		}
		result = append(result, Object{"metric": labels, "values": series.Values})
	}
	// Return only validated fields. Store statistics/info are not scoped operator
	// evidence and may contain query details from the external failure domain.
	return Marshal(Object{"status": "success", "data": Object{"resultType": "matrix", "result": result}}), nil
}
