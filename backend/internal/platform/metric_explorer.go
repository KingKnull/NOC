package platform

import (
	"fmt"
	"net/url"
	"time"
)

type collectorQueryWindow struct {
	Start, End time.Time
	Step       int
}

// Each query has at most 61 evaluation points per series, irrespective of the
// window. This changes resolution, not the returned-series admission budget.
func collectorExplorerWindow(q url.Values, now time.Time) (collectorQueryWindow, error) {
	invalid := fmt.Errorf("invalid metric query window")
	for key, values := range q {
		if len(values) != 1 || (key != "metric" && key != "window" && key != "start" && key != "end") || values[0] == "" {
			return collectorQueryWindow{}, invalid
		}
	}
	if q.Get("metric") == "" && len(q) > 0 {
		return collectorQueryWindow{}, invalid
	}
	duration := time.Hour
	if q.Has("window") {
		switch q.Get("window") {
		case "15m":
			duration = 15 * time.Minute
		case "1h":
			duration = time.Hour
		case "6h":
			duration = 6 * time.Hour
		case "24h":
			duration = 24 * time.Hour
		default:
			return collectorQueryWindow{}, invalid
		}
	}
	result := collectorQueryWindow{Start: now.Add(-duration), End: now}
	if q.Has("start") || q.Has("end") {
		if q.Has("window") || !q.Has("start") || !q.Has("end") {
			return collectorQueryWindow{}, invalid
		}
		var err error
		result.Start, err = time.Parse(time.RFC3339Nano, q.Get("start"))
		if err != nil {
			return collectorQueryWindow{}, invalid
		}
		result.End, err = time.Parse(time.RFC3339Nano, q.Get("end"))
		if err != nil {
			return collectorQueryWindow{}, invalid
		}
		duration = result.End.Sub(result.Start)
		if duration < 5*time.Minute || duration > 24*time.Hour || result.End.After(now) || result.Start.Before(now.Add(-30*24*time.Hour)) {
			return collectorQueryWindow{}, invalid
		}
	}
	result.Step = int((duration + 60*time.Second - time.Nanosecond) / (60 * time.Second))
	return result, nil
}

func collectorMetricUnit(template, metric string) Object {
	// Units come from the fixed template field contract. Unrecognised fields
	// stay unspecified; no display conversion or vendor reset/rate inference.
	known := map[string]map[string]string{
		"host_linux":    {"telegraf_cpu_usage_idle": "percent", "telegraf_cpu_usage_user": "percent", "telegraf_cpu_usage_system": "percent", "telegraf_mem_used_percent": "percent", "telegraf_mem_used": "bytes", "telegraf_mem_available": "bytes", "telegraf_mem_total": "bytes", "telegraf_disk_used_percent": "percent", "telegraf_disk_used": "bytes", "telegraf_disk_free": "bytes", "telegraf_net_bytes_recv": "bytes", "telegraf_net_bytes_sent": "bytes"},
		"snmp_v3":       {"telegraf_snmp_uptime_ticks": "centiseconds"},
		"probe_http":    {"telegraf_http_response_response_time": "seconds"},
		"probe_tcp":     {"telegraf_net_response_response_time": "seconds"},
		"probe_service": {"telegraf_dns_query_query_time_ms": "milliseconds", "telegraf_net_response_response_time": "seconds", "telegraf_http_response_response_time": "seconds", "telegraf_x509_cert_expiry": "seconds"},
	}
	unit := known[template][metric]
	if unit == "" {
		return Object{"unit": "unspecified", "unit_status": "unverified"}
	}
	return Object{"unit": unit, "unit_status": "template_field_contract"}
}
