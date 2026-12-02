package transport

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/influxdata/telegraf"
)

var metricName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
var definitionHash = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Bound primitive values before serialization. Raw string bytes are a lower
// bound on JSON bytes; the final encoded payload has its own exact byte limit.
func validateMetrics(metrics []telegraf.Metric) error {
	bad := errors.New("invalid bounded NOC metric batch")
	if len(metrics) < 1 || len(metrics) > 2000 {
		return bad
	}
	rawBytes, numeric := 0, 0
	for _, metric := range metrics {
		if metric == nil || !metricName.MatchString(metric.Name()) {
			return bad
		}
		rawBytes += len(metric.Name())
		at := metric.Time().UnixNano()
		if at <= 0 || !time.Unix(0, at).Equal(metric.Time()) {
			return bad
		}
		tags, fields := metric.TagList(), metric.FieldList()
		if len(tags) > 32 || len(fields) < 1 || len(fields) > 128 {
			return bad
		}
		if hash, ok := metric.GetTag("noc_config_revision"); !ok || !definitionHash.MatchString(hash) {
			return bad
		}
		for _, tag := range tags {
			if !metricName.MatchString(tag.Key) || len(tag.Value) > 256 || !utf8.ValidString(tag.Value) || strings.ContainsAny(tag.Value, "\r\n\x00") {
				return bad
			}
			if tag.Key == "workspace_id" || tag.Key == "connector_id" || tag.Key == "asset_id" || tag.Key == "site" || tag.Key == "config_revision" {
				return bad
			}
			rawBytes += len(tag.Key) + len(tag.Value)
		}
		for _, field := range fields {
			if !metricName.MatchString(field.Key) {
				return bad
			}
			rawBytes += len(field.Key)
			switch value := field.Value.(type) {
			case float64:
				if math.IsNaN(value) || math.IsInf(value, 0) {
					return bad
				}
				numeric++
			case float32:
				if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
					return bad
				}
				numeric++
			case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, bool:
				numeric++
			case string:
				if !utf8.ValidString(value) {
					return bad
				}
				rawBytes += len(value)
			default:
				return bad
			}
			if numeric > 2000 || rawBytes > MaxBodyBytes {
				return bad
			}
		}
		if rawBytes > MaxBodyBytes {
			return bad
		}
	}
	if numeric == 0 {
		return bad
	}
	return nil
}
