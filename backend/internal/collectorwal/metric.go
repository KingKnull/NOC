// Package collectorwal decodes the reviewed Telegraf 1.40.3 native metric wire
// shape. It opens no files or WAL library and performs no admission or replay.
package collectorwal

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math"
	"time"
	"unicode/utf8"
)

const MaxRecordBytes = 1 << 20

type wireTag struct{ Key, Value string }
type wireField struct {
	Key   string
	Value any
}
type wireMetric struct {
	MetricName   string
	MetricTags   []*wireTag
	MetricFields []*wireField
	MetricTime   time.Time
	MetricType   int
}
type serializedMetric struct {
	M   any
	TID uint64
}

func init() { gob.RegisterName("metric.metric", &wireMetric{}) }

type Metric struct {
	Name      string            `json:"name"`
	Tags      map[string]string `json:"tags"`
	Fields    map[string]any    `json:"fields"`
	Timestamp int64             `json:"timestamp"`
}

// Decode rejects tracking records: restoring their process-local tracking
// state or silently excluding them would misrepresent a complete export.
func Decode(raw []byte, revision string) (Metric, error) {
	var result Metric
	if len(raw) == 0 || len(raw) > MaxRecordBytes {
		return result, fmt.Errorf("record_byte_budget")
	}
	reader := bytes.NewReader(raw)
	var serialized serializedMetric
	if err := gob.NewDecoder(reader).Decode(&serialized); err != nil || reader.Len() != 0 {
		return result, fmt.Errorf("invalid_native_metric")
	}
	if serialized.TID != 0 {
		return result, fmt.Errorf("unsupported_tracking_metric")
	}
	m, ok := serialized.M.(*wireMetric)
	if !ok || m == nil || len(m.MetricName) == 0 || len(m.MetricName) > 1024 || !utf8.ValidString(m.MetricName) || len(m.MetricTags) > 128 || len(m.MetricFields) == 0 || len(m.MetricFields) > 128 || m.MetricType < 1 || m.MetricType > 5 {
		return result, fmt.Errorf("unsupported_native_metric_shape")
	}
	clock := m.MetricTime.UnixNano()
	if clock <= 0 || !time.Unix(0, clock).Equal(m.MetricTime) {
		return result, fmt.Errorf("unsupported_native_clock")
	}
	result = Metric{Name: m.MetricName, Tags: map[string]string{}, Fields: map[string]any{}, Timestamp: clock}
	for _, tag := range m.MetricTags {
		if tag == nil || len(tag.Key) == 0 || len(tag.Key) > 1024 || len(tag.Value) > 4096 || !utf8.ValidString(tag.Key) || !utf8.ValidString(tag.Value) {
			return Metric{}, fmt.Errorf("unsupported_native_tag")
		}
		if _, exists := result.Tags[tag.Key]; exists {
			return Metric{}, fmt.Errorf("duplicate_native_tag")
		}
		result.Tags[tag.Key] = tag.Value
	}
	if result.Tags["noc_config_revision"] != revision {
		return Metric{}, fmt.Errorf("native_revision_mismatch")
	}
	for _, field := range m.MetricFields {
		if field == nil || len(field.Key) == 0 || len(field.Key) > 1024 || !utf8.ValidString(field.Key) {
			return Metric{}, fmt.Errorf("unsupported_native_field")
		}
		if _, exists := result.Fields[field.Key]; exists {
			return Metric{}, fmt.Errorf("duplicate_native_field")
		}
		switch value := field.Value.(type) {
		case float64:
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return Metric{}, fmt.Errorf("nonfinite_native_field")
			}
		case int64, uint64, bool:
		case string:
			if len(value) > 4096 || !utf8.ValidString(value) {
				return Metric{}, fmt.Errorf("native_field_byte_budget")
			}
		default:
			return Metric{}, fmt.Errorf("unsupported_native_field_type")
		}
		result.Fields[field.Key] = field.Value
	}
	return result, nil
}
