package platform

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var telemetryName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
var telemetryQueryName = regexp.MustCompile(`^telegraf_[A-Za-z0-9_]{1,131}$`)
var telegrafTemplates = map[string][]string{
	"host_linux": {}, "vsphere": {"endpoint"}, "snmp_v3": {"address", "username"},
	"probe_http": {"url"}, "probe_tcp": {"address", "port"},
	"probe_service": {"url", "resolver", "record_type", "expected_http_status", "certificate_warning_days", "tls_trust"},
	"flow_ipfix":    {"listen_ip", "port", "exporter_ip", "observation_domain_id", "template_id", "sampling_status"},
}

func collectorDefinitionHash(definition Object) string {
	canonical := Clone(definition)
	delete(canonical, "definition_hash")
	delete(canonical, "approved_by")
	delete(canonical, "approved_at")
	return HashToken(string(Marshal(canonical)))
}

// Absent mode is the commissioned legacy memory contract. Disk collection is
// explicit and independently reviewed because upstream still marks it experimental.
func collectorBufferMode(definition Object) (string, error) {
	mode := Str(definition, "buffer_mode")
	if mode == "" {
		mode = "memory"
	}
	if mode != "memory" && mode != "disk" {
		return "", fmt.Errorf("invalid collector buffer mode; choose memory or disk")
	}
	evidence := Str(definition, "buffer_evidence")
	if len(evidence) > 4000 || (mode == "disk" && strings.TrimSpace(evidence) == "") {
		return "", fmt.Errorf("invalid disk buffer evidence; record reserved storage, monitoring and restart qualification")
	}
	return mode, nil
}

func collectorBufferDirectory(connector, definition Object) string {
	return "/var/lib/telegraf-noc/buffer/" + Str(connector, "id") + "/" + Str(definition, "definition_hash")
}

func collectorSettings(template, text string) (Object, error) {
	keys, ok := telegrafTemplates[template]
	if !ok {
		return nil, fmt.Errorf("invalid collector template")
	}
	var settings Object
	decoder := json.NewDecoder(strings.NewReader(text))
	if decoder.Decode(&settings) != nil || settings == nil {
		return nil, fmt.Errorf("invalid collector settings JSON")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid collector settings JSON")
	}
	allowedKeys := append([]string{}, keys...)
	if template == "flow_ipfix" {
		allowedKeys = append(allowedKeys, "observed_asset_ids")
	}
	if _, err := cleanFields(settings, allowedKeys...); err != nil {
		return nil, err
	}
	if required(settings, keys...) != nil {
		return nil, fmt.Errorf("required collector settings are missing")
	}
	for _, key := range keys {
		if len(Str(settings, key)) > 512 || strings.ContainsAny(Str(settings, key), "\r\n\x00$") {
			return nil, fmt.Errorf("invalid collector setting")
		}
	}
	for _, key := range []string{"endpoint", "url"} {
		if value := Str(settings, key); value != "" {
			u, err := url.Parse(value)
			if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") || (template == "vsphere" && u.Scheme != "https") {
				return nil, fmt.Errorf("invalid approved collector URL")
			}
		}
	}
	if template == "snmp_v3" || template == "probe_tcp" {
		ip := net.ParseIP(Str(settings, "address"))
		if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
			return nil, fmt.Errorf("invalid literal collector target address")
		}
	}
	if template == "probe_tcp" {
		port, err := strconv.Atoi(Str(settings, "port"))
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid probe port")
		}
	}
	if template == "probe_service" {
		if err := validateServiceProbeSettings(settings); err != nil {
			return nil, err
		}
	}
	if template == "flow_ipfix" {
		if err := validateFlowSettings(settings); err != nil {
			return nil, err
		}
	}
	return settings, nil
}

func (t *Tx) configureCollector(ctx context.Context, connector Object, p Principal, m Membership, action string, body Object) error {
	if Str(connector, "kind") != "telegraf" || Str(connector, "state") == "disabled" {
		return ErrConflict
	}
	if action == "collector-propose" {
		if required(body, "template", "asset_id", "settings_json", "max_age_seconds", "reason") != nil || len(Str(body, "reason")) > 4000 {
			return fmt.Errorf("required collector enrollment fields are missing or invalid")
		}
		settings, err := collectorSettings(Str(body, "template"), Str(body, "settings_json"))
		if err != nil {
			return err
		}
		age, err := strconv.Atoi(Str(body, "max_age_seconds"))
		if err != nil || age < 120 || age > 86400 {
			return fmt.Errorf("invalid collector heartbeat budget; use 120–86400 seconds")
		}
		asset, err := t.Get(ctx, "assets", Str(body, "asset_id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) || Str(asset, "connector_id") != Str(connector, "id") || Str(asset, "site") != Str(connector, "site") {
			return ErrNotFound
		}
		if Str(body, "template") == "flow_ipfix" {
			if err = t.flowMappingAuthority(ctx, settings, Str(connector, "site"), m); err != nil {
				return err
			}
		}
		if !checkIdentity.MatchString(Str(asset, "source_id")) {
			return fmt.Errorf("invalid collector asset source identity")
		}
		current := monitoringProfile(connector, "collector_config")
		if len(current) > 0 && Str(current, "asset_id") != Str(asset, "id") {
			return fmt.Errorf("invalid collector asset change; enroll a separate integration")
		}
		bufferChoice := Clone(body)
		if _, supplied := body["buffer_mode"]; !supplied {
			bufferChoice["buffer_mode"] = Str(current, "buffer_mode")
			if _, supplied := body["buffer_evidence"]; !supplied {
				bufferChoice["buffer_evidence"] = Str(current, "buffer_evidence")
			}
		}
		bufferMode, err := collectorBufferMode(bufferChoice)
		if err != nil {
			return err
		}
		definition := Object{"template": Str(body, "template"), "settings": settings, "asset_id": Str(asset, "id"), "source_asset_id": Str(asset, "source_id"), "max_age_seconds": age, "buffer_mode": bufferMode, "buffer_evidence": Str(bufferChoice, "buffer_evidence"), "reason": Str(body, "reason"), "requested_by": p.ID, "requested_at": Stamp(t.now), "revision": Num(current, "revision") + 1}
		definition["definition_hash"] = collectorDefinitionHash(definition)
		connector["collector_candidate"] = definition
		return t.Audit(ctx, p.Name, "collector.proposed", Str(connector, "id"), Object{"definition": definition})
	}
	candidate := monitoringProfile(connector, "collector_candidate")
	if len(candidate) == 0 {
		return ErrConflict
	}
	if Str(candidate, "requested_by") == p.ID {
		return ErrSeparation
	}
	if Str(candidate, "definition_hash") != collectorDefinitionHash(candidate) {
		return ErrConflict
	}
	if _, err := collectorBufferMode(candidate); err != nil {
		return err
	}
	asset, err := t.Get(ctx, "assets", Str(candidate, "asset_id"))
	if err != nil {
		return err
	}
	if !visible(m, asset) || Str(asset, "connector_id") != Str(connector, "id") || Str(asset, "source_id") != Str(candidate, "source_asset_id") || Str(asset, "site") != Str(connector, "site") {
		return ErrNotFound
	}
	if _, err := collectorSettings(Str(candidate, "template"), string(Marshal(candidate["settings"]))); err != nil {
		return err
	}
	if Str(candidate, "template") == "flow_ipfix" {
		if err := t.flowMappingAuthority(ctx, monitoringProfile(candidate, "settings"), Str(connector, "site"), m); err != nil {
			return err
		}
		author, err := t.sharedViewMembership(ctx, Principal{ID: Str(candidate, "requested_by")}, false)
		if err != nil || !allowed(author, "configure") {
			return ErrNotFound
		}
		if err = t.flowMappingAuthority(ctx, monitoringProfile(candidate, "settings"), Str(connector, "site"), author); err != nil {
			return err
		}
	}
	asset["monitoring_profile_candidate"] = Object{"name": "Telegraf heartbeat and sample coverage", "collector_definition_hash": Str(candidate, "definition_hash"), "checks": []ExpectedCheck{{"telegraf:heartbeat", int(Num(candidate, "max_age_seconds"))}, {"telegraf:samples", int(Num(candidate, "max_age_seconds"))}}, "gap_alarm": CoverageAlarmPolicy{true, 60, 600, "warning"}, "requested_by": Str(candidate, "requested_by"), "requested_at": Str(candidate, "requested_at"), "reason": Str(candidate, "reason")}
	if Str(candidate, "template") == "probe_service" {
		profile := monitoringProfile(asset, "monitoring_profile_candidate")
		checks := profileChecks(profile)
		for _, stage := range serviceProbeStages {
			checks = append(checks, ExpectedCheck{serviceProbeCheck(stage), int(Num(candidate, "max_age_seconds"))})
		}
		profile["name"], profile["checks"] = "Service probe stage coverage", checks
	}
	if err := t.configureMonitoring(ctx, asset, p, "approve-monitoring-profile", Object{}); err != nil {
		return err
	}
	if err := t.Put(ctx, "assets", asset, Num(asset, "version")); err != nil {
		return err
	}
	if err := t.Change(ctx, "assets", Str(asset, "id"), Str(asset, "site")); err != nil {
		return err
	}
	if err := t.retireMetricConditions(ctx, connector, p.Name, "collector_configuration_replaced", &m); err != nil {
		return err
	}
	delete(connector, "condition_candidate")
	candidate["approved_by"], candidate["approved_at"] = p.ID, Stamp(t.now)
	connector["collector_config"] = candidate
	delete(connector, "collector_candidate")
	connector["state"] = "awaiting_events"
	return t.Audit(ctx, p.Name, "collector.approved", Str(connector, "id"), Object{"definition_hash": Str(candidate, "definition_hash"), "revision": Num(candidate, "revision")})
}

func renderTelegraf(origin string, connector, config Object, dev bool) string {
	settings := monitoringProfile(config, "settings")
	var body strings.Builder
	fmt.Fprintf(&body, "# NOC approved collector revision %d\n# Supply NOC_INGRESS_TOKEN from the protected local environment file.\n[global_tags]\n  noc_config_revision = %s\n\n[agent]\n  interval = \"60s\"\n  flush_interval = \"10s\"\n  metric_batch_size = 100\n  metric_buffer_limit = 10000\n  omit_hostname = false\n", Num(config, "revision"), strconv.Quote(Str(config, "definition_hash")))
	if Str(config, "buffer_mode") == "disk" {
		fmt.Fprintf(&body, "  # Qualified target: Telegraf 1.40.3; upstream experimental disk WAL.\n  # metric_buffer_limit does NOT limit disk size. Reserve and monitor storage.\n  # Drain this revision before approving a replacement or rotating credentials.\n  buffer_strategy = \"disk\"\n  buffer_disk_sync = true\n  buffer_directory = %s\n", strconv.Quote(collectorBufferDirectory(connector, config)))
	}
	body.WriteString("\n[[inputs.internal]]\n  collect_memstats = false\n\n")
	switch Str(config, "template") {
	case "host_linux":
		body.WriteString("[[inputs.cpu]]\n  percpu = true\n  totalcpu = true\n[[inputs.mem]]\n[[inputs.disk]]\n  ignore_fs = [\"tmpfs\", \"devtmpfs\", \"overlay\", \"squashfs\"]\n[[inputs.diskio]]\n[[inputs.net]]\n[[inputs.system]]\n")
	case "vsphere":
		fmt.Fprintf(&body, "[[inputs.vsphere]]\n  vcenters = [%s]\n  username = \"${VSPHERE_USERNAME}\"\n  password = \"${VSPHERE_PASSWORD}\"\n  tls_ca = \"/etc/telegraf/vsphere-ca.pem\"\n  insecure_skip_verify = false\n  vm_metric_include = [\"cpu.usage.average\", \"mem.usage.average\", \"net.bytesRx.average\", \"net.bytesTx.average\"]\n  host_metric_include = [\"cpu.usage.average\", \"mem.usage.average\"]\n", strconv.Quote(Str(settings, "endpoint")))
	case "snmp_v3":
		fmt.Fprintf(&body, "[[inputs.snmp]]\n  agents = [%s]\n  version = 3\n  sec_level = \"authPriv\"\n  sec_name = %s\n  auth_protocol = \"SHA\"\n  auth_password = \"${SNMP_AUTH_PASSWORD}\"\n  priv_protocol = \"AES\"\n  priv_password = \"${SNMP_PRIV_PASSWORD}\"\n  timeout = \"5s\"\n  retries = 1\n  [[inputs.snmp.field]]\n    name = \"uptime_ticks\"\n    oid = \".1.3.6.1.2.1.1.3.0\"\n  [[inputs.snmp.table]]\n    name = \"snmp_interface\"\n    [[inputs.snmp.table.field]]\n      name = \"if_index\"\n      oid = \".1.3.6.1.2.1.2.2.1.1\"\n      is_tag = true\n    [[inputs.snmp.table.field]]\n      name = \"oper_status\"\n      oid = \".1.3.6.1.2.1.2.2.1.8\"\n    [[inputs.snmp.table.field]]\n      name = \"in_octets\"\n      oid = \".1.3.6.1.2.1.2.2.1.10\"\n    [[inputs.snmp.table.field]]\n      name = \"out_octets\"\n      oid = \".1.3.6.1.2.1.2.2.1.16\"\n", strconv.Quote("udp://"+net.JoinHostPort(Str(settings, "address"), "161")), strconv.Quote(Str(settings, "username")))
	case "probe_http":
		fmt.Fprintf(&body, "[[inputs.http_response]]\n  urls = [%s]\n  response_timeout = \"5s\"\n  follow_redirects = false\n", strconv.Quote(Str(settings, "url")))
	case "probe_tcp":
		fmt.Fprintf(&body, "[[inputs.net_response]]\n  protocol = \"tcp\"\n  address = %s\n  timeout = \"5s\"\n", strconv.Quote(net.JoinHostPort(Str(settings, "address"), Str(settings, "port"))))
	case "probe_service":
		body.WriteString(renderServiceProbe(settings))
	case "flow_ipfix":
		body.WriteString(renderFlowInput(settings))
	}
	if Str(config, "template") == "flow_ipfix" {
		body.WriteString("\n# Agent metrics retain the numeric ingress; flows use the dedicated record endpoint.\n")
	}
	fmt.Fprintf(&body, "\n[[outputs.http]]\n  url = %s\n  method = \"POST\"\n  timeout = \"10s\"\n  data_format = \"json\"\n  json_timestamp_units = \"1ns\"\n  use_batch_format = true\n", strconv.Quote(strings.TrimSuffix(origin, "/")+"/api/v1/ingest/"+Str(connector, "id")+"/telegraf"))
	if !dev {
		body.WriteString("  tls_ca = \"/etc/telegraf/noc-ca.pem\"\n  insecure_skip_verify = false\n")
	}
	body.WriteString("  [outputs.http.headers]\n    Content-Type = \"application/json\"\n    Authorization = \"Bearer ${NOC_INGRESS_TOKEN}\"\n")
	if Str(config, "template") == "flow_ipfix" {
		text := body.String()
		text = strings.Replace(text, "[[outputs.http]]\n", "[[outputs.http]]\n  namepass = [\"internal_*\"]\n", 1)
		body.Reset()
		body.WriteString(text)
		fmt.Fprintf(&body, "\n[[outputs.http]]\n  namepass = [\"netflow\"]\n  url = %s\n  method = \"POST\"\n  timeout = \"10s\"\n  data_format = \"json\"\n  json_timestamp_units = \"1ns\"\n  use_batch_format = true\n", strconv.Quote(strings.TrimSuffix(origin, "/")+"/api/v1/ingest/"+Str(connector, "id")+"/flows"))
		if !dev {
			body.WriteString("  tls_ca = \"/etc/telegraf/noc-ca.pem\"\n  insecure_skip_verify = false\n")
		}
		body.WriteString("  [outputs.http.headers]\n    Content-Type = \"application/json\"\n    Authorization = \"Bearer ${NOC_INGRESS_TOKEN}\"\n")
	}
	configText := body.String()
	if Str(config, "template") == "probe_service" || Str(config, "template") == "flow_ipfix" {
		configText = strings.Replace(configText, "omit_hostname = false", "omit_hostname = true", 1)
	}
	return configText
}

func (s *Server) collectorConfig(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	requestedRuntime, requestErr := collectorRequestedRuntime(r)
	if requestErr != nil {
		problem(w, 400, "invalid_collector_runtime", "Choose exactly one collector runtime: telegraf or aether.")
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		source, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, source) || Str(source, "kind") != "telegraf" {
			return ErrNotFound
		}
		definition := monitoringProfile(source, "collector_config")
		if len(definition) == 0 || Str(source, "state") == "disabled" {
			return ErrConflict
		}
		bufferMode, err := collectorBufferMode(definition)
		if err != nil || Str(definition, "definition_hash") != collectorDefinitionHash(definition) {
			return ErrConflict
		}
		asset, err := t.Get(r.Context(), "assets", Str(definition, "asset_id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) || Str(asset, "connector_id") != Str(source, "id") || Str(asset, "site") != Str(source, "site") {
			return ErrNotFound
		}
		secrets := []string{"NOC_INGRESS_TOKEN"}
		if Str(definition, "template") == "vsphere" {
			secrets = append(secrets, "VSPHERE_USERNAME", "VSPHERE_PASSWORD")
		}
		if Str(definition, "template") == "snmp_v3" {
			secrets = append(secrets, "SNMP_AUTH_PASSWORD", "SNMP_PRIV_PASSWORD")
		}
		result = Object{"revision": Num(definition, "revision"), "definition_hash": Str(definition, "definition_hash"), "config": renderTelegraf(s.Config.PublicURL, source, definition, s.Config.Dev), "secret_variables": secrets}
		if requestedRuntime == "aether" {
			text, err := renderAetherCollector(s.Config.PublicURL, source, definition)
			if err != nil {
				return err
			}
			result["config"], result["runtime"] = text, "aether"
			result["qualification"] = "UNQUALIFIED"
			result["migration_warning"] = "Drain the previous output WAL or use a separately reviewed migration before switching runtime/configuration. Export does not activate an agent."
		}
		result["buffer_mode"] = bufferMode
		if bufferMode == "disk" {
			result["buffer_directory"] = collectorBufferDirectory(source, definition)
			result["telegraf_qualification_target"] = "1.40.3"
			if requestedRuntime == "aether" {
				result["telegraf_qualification_target"] = "aether-agent:UNQUALIFIED"
			}
		}
		detail := Object{"revision": Num(definition, "revision")}
		if requestedRuntime == "aether" { detail["runtime"] = "aether" }
		return t.Audit(r.Context(), p.Name, "collector.config-exported", Str(source, "id"), detail)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

type TelegrafMetric struct {
	Name      string                     `json:"name"`
	Tags      map[string]string          `json:"tags"`
	Fields    map[string]json.RawMessage `json:"fields"`
	Timestamp int64                      `json:"timestamp"`
}
type TelegrafBatch struct {
	Metrics []TelegrafMetric `json:"metrics"`
}

// Internal statistics use input/output/type to distinguish plugin series at the
// same timestamp. Dropping these tags would reject a real heartbeat batch as a
// duplicate (for example, internal_gather errors for cpu and mem).
var telemetryTagAllow = map[string]bool{"host": true, "input": true, "output": true, "type": true, "cpu": true, "disk": true, "device": true, "name": true, "fstype": true, "mode": true, "interface": true, "if_index": true, "agent_host": true, "vmname": true, "moid": true, "uuid": true, "instance": true, "source": true, "vcenter": true, "esxhostname": true, "dcname": true, "clustername": true, "datastore": true, "path": true, "server": true, "url": true, "port": true, "protocol": true, "method": true, "result": true, "status_code": true, "domain": true, "record_type": true, "rcode": true, "verification": true}

func metricForTemplate(template, name string) bool {
	if strings.HasPrefix(name, "internal_") {
		return true
	}
	switch template {
	case "host_linux":
		return name == "cpu" || name == "mem" || name == "disk" || name == "diskio" || name == "net" || name == "system"
	case "vsphere":
		return strings.HasPrefix(name, "vsphere_")
	case "snmp_v3":
		return name == "snmp" || name == "snmp_interface"
	case "probe_http":
		return name == "http_response"
	case "probe_tcp":
		return name == "net_response"
	case "probe_service":
		return name == "dns_query" || name == "net_response" || name == "x509_cert" || name == "http_response"
	}
	return false
}

// Share exact numeric semantics between storage and operational evaluation.
func numericTelegrafValue(raw json.RawMessage) (float64, bool, error) {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) || (len(raw) > 0 && raw[0] == '"') {
		return 0, false, nil
	}
	value, err := strconv.ParseFloat(string(raw), 64)
	if bytes.Equal(raw, []byte("true")) {
		value, err = 1, nil
	}
	if bytes.Equal(raw, []byte("false")) {
		value, err = 0, nil
	}
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false, invalidTelegraf("invalid_numeric_field", "invalid numeric Telegraf field")
	}
	return value, true, nil
}

func normalizeTelegraf(batch TelegrafBatch, ws string, source, config Object, now time.Time) ([]TelemetrySample, time.Time, time.Time, error) {
	if len(batch.Metrics) < 1 || len(batch.Metrics) > 100 {
		return nil, time.Time{}, time.Time{}, invalidTelegraf("batch_metric_budget", "invalid Telegraf batch; supply 1–100 metrics")
	}
	samples := []TelemetrySample{}
	var heartbeat, latest time.Time
	seen := map[string]bool{}
	for _, metric := range batch.Metrics {
		at := time.Unix(0, metric.Timestamp).UTC()
		if !telemetryName.MatchString(metric.Name) || !metricForTemplate(Str(config, "template"), metric.Name) || len(metric.Tags) > 32 || len(metric.Fields) > 128 || len(metric.Fields) == 0 {
			return nil, heartbeat, latest, invalidTelegraf("invalid_metric_scope", "invalid Telegraf metric, scope or sample clock")
		}
		if metric.Timestamp <= 0 {
			return nil, heartbeat, latest, invalidTelegraf("invalid_sample_clock", "invalid Telegraf metric, scope or sample clock")
		}
		if at.After(now.Add(time.Minute)) {
			return nil, heartbeat, latest, invalidTelegraf("future_sample_clock", "invalid Telegraf metric, scope or sample clock")
		}
		if now.Sub(at) > telegrafSampleAgeLimit {
			return nil, heartbeat, latest, invalidTelegraf("expired_sample", "invalid Telegraf metric, scope or sample clock")
		}
		if metric.Tags["noc_config_revision"] != Str(config, "definition_hash") {
			return nil, heartbeat, latest, invalidTelegraf("configuration_mismatch", "invalid Telegraf config revision; deploy the currently approved configuration")
		}
		if Str(config, "template") == "probe_service" && !strings.HasPrefix(metric.Name, "internal_") {
			if _, err := serviceProbeMetric(metric, config); err != nil {
				return nil, heartbeat, latest, invalidTelegraf("invalid_probe_evidence", err.Error())
			}
		}
		labels := map[string]string{"workspace_id": ws, "connector_id": Str(source, "id"), "asset_id": Str(config, "asset_id"), "site": Str(source, "site")}
		for key, value := range metric.Tags {
			if !telemetryName.MatchString(key) || len(value) > 256 || strings.ContainsAny(value, "\r\n\x00") {
				return nil, heartbeat, latest, invalidTelegraf("invalid_label", "invalid Telegraf label")
			}
			if key == "workspace_id" || key == "connector_id" || key == "asset_id" || key == "site" || key == "config_revision" {
				return nil, heartbeat, latest, invalidTelegraf("reserved_label", "invalid reserved Telegraf label")
			}
			if telemetryTagAllow[key] {
				labels[key] = value
			}
		}
		numeric := 0
		for field, raw := range metric.Fields {
			if !telemetryName.MatchString(field) {
				return nil, heartbeat, latest, invalidTelegraf("invalid_field_name", "invalid Telegraf field")
			}
			value, isNumeric, err := numericTelegrafValue(raw)
			if err != nil {
				return nil, heartbeat, latest, err
			}
			if !isNumeric {
				continue
			}
			metricLabels := map[string]string{}
			for key, value := range labels {
				metricLabels[key] = value
			}
			metricLabels["__name__"] = "telegraf_" + metric.Name + "_" + field
			identity := string(Marshal(metricLabels)) + ":" + strconv.FormatInt(metric.Timestamp/1e6, 10)
			if seen[identity] {
				return nil, heartbeat, latest, invalidTelegraf("duplicate_series_timestamp", "invalid duplicate Telegraf series timestamp")
			}
			seen[identity] = true
			samples = append(samples, TelemetrySample{Metric: metricLabels, Values: []float64{value}, Timestamps: []int64{metric.Timestamp / 1e6}})
			numeric++
			if len(samples) > 2000 {
				return nil, heartbeat, latest, invalidTelegraf("numeric_sample_budget", "invalid Telegraf sample budget")
			}
		}
		if numeric > 0 && at.After(latest) && !strings.HasPrefix(metric.Name, "internal_") {
			latest = at
		}
		if numeric > 0 && at.After(heartbeat) && strings.HasPrefix(metric.Name, "internal_") {
			heartbeat = at
		}
	}
	if len(samples) == 0 {
		return nil, heartbeat, latest, invalidTelegraf("no_numeric_samples", "invalid Telegraf batch without numeric samples")
	}
	return samples, heartbeat, latest, nil
}

var errCollectorCoverageConflict = errors.New("collector coverage conflict")
var errCollectorCoverageUnavailable = errors.New("collector coverage unavailable")

func (t *Tx) collectorIngressBinding(ctx context.Context, id string) (Object, Object, Object, error) {
	source, definition, asset, err := t.collectorApprovedBinding(ctx, id)
	if err == nil && collectorRepairFenced(source) {
		return nil, nil, nil, ErrConflict
	}
	return source, definition, asset, err
}

func (t *Tx) collectorApprovedBinding(ctx context.Context, id string) (Object, Object, Object, error) {
	source, err := t.Get(ctx, "connectors", id)
	if err != nil {
		return nil, nil, nil, err
	}
	definition := monitoringProfile(source, "collector_config")
	if Str(source, "kind") != "telegraf" || Str(source, "state") == "disabled" || len(definition) == 0 || Str(definition, "definition_hash") != collectorDefinitionHash(definition) {
		return nil, nil, nil, ErrConflict
	}
	asset, err := t.Get(ctx, "assets", Str(definition, "asset_id"))
	if err != nil {
		return nil, nil, nil, err
	}
	if Str(asset, "connector_id") != id || Str(asset, "source_id") != Str(definition, "source_asset_id") || Str(asset, "site") != Str(source, "site") {
		return nil, nil, nil, ErrConflict
	}
	profile := monitoringProfile(asset, "monitoring_profile")
	expected := map[string]bool{}
	for _, check := range profileChecks(profile) {
		expected[check.Key] = true
	}
	if !expected["telegraf:heartbeat"] || !expected["telegraf:samples"] || (Str(profile, "collector_definition_hash") != "" && Str(profile, "collector_definition_hash") != Str(definition, "definition_hash")) {
		return nil, nil, nil, ErrConflict
	}
	return source, definition, asset, nil
}

func (s *Server) collectorCredentialCurrent(ctx context.Context, t *Tx, connector, expectedHash string) error {
	var currentHash string
	var active bool
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT token_hash,active FROM connector_credentials WHERE workspace_id=$1 AND connector_id=$2", t.WS, connector).Scan(&currentHash, &active); err != nil {
			return err
		}
	} else {
		s.mu.Lock()
		credential, ok := s.credential[connector]
		s.mu.Unlock()
		currentHash, active = credential.Hash, ok && credential.WS == t.WS
	}
	if !active || subtle.ConstantTimeCompare([]byte(currentHash), []byte(expectedHash)) != 1 {
		return ErrConflict
	}
	return nil
}

func (s *Server) ingestTelegraf(w http.ResponseWriter, r *http.Request, ws string, source Object, credentialHash string) {
	var definition Object
	var profileSnapshot string
	now := time.Now()
	err := s.Store.With(r.Context(), ws, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		now = t.now
		var asset Object
		var err error
		source, definition, asset, err = t.collectorIngressBinding(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		if err := s.collectorCredentialCurrent(r.Context(), t, Str(source, "id"), credentialHash); err != nil {
			return err
		}
		profileSnapshot = string(Marshal(monitoringProfile(asset, "monitoring_profile")))
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	batch, wireBytes, decodeErr := readTelegrafBatchSized(r)
	if decodeErr != nil {
		problem(w, 400, "invalid_request", "Supply the Telegraf JSON batch format with nanosecond timestamps.")
		return
	}
	samples, heartbeat, latest, err := normalizeTelegraf(batch, ws, source, definition, now)
	if err != nil {
		problem(w, 400, "invalid_samples", err.Error())
		return
	}
	if s.Telemetry == nil {
		problem(w, 503, "telemetry_unconfigured", "The local time-series store has not been commissioned.")
		return
	}

	// Durable attempted-write budget, separate from source/operational evidence.
	// Recheck binding after decoding before reserving any capacity/store I/O.
	err = s.Store.With(r.Context(), ws, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		current, currentDefinition, asset, err := t.collectorIngressBinding(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		if Str(currentDefinition, "definition_hash") != Str(definition, "definition_hash") || Str(current, "site") != Str(source, "site") || Num(current, "credential_generation") != Num(source, "credential_generation") || Num(current, "collector_repair_generation") != Num(source, "collector_repair_generation") || string(Marshal(monitoringProfile(asset, "monitoring_profile"))) != profileSnapshot {
			return ErrConflict
		}
		if err := s.collectorCredentialCurrent(r.Context(), t, Str(source, "id"), credentialHash); err != nil {
			return err
		}
		return t.reserveTelemetry(r.Context(), Str(source, "id"), s.TelemetryCapacity, samples, wireBytes)
	})
	if err != nil {
		var limited *telemetryCapacityError
		if errors.Is(err, errTelemetryBatchCapacity) {
			problem(w, 422, "telemetry_batch_capacity", "This whole batch cannot fit the configured admission bursts or series limit. Preserve the original batch and review batch sizing or deployment policy; waiting alone cannot resolve this cost. No store write or operational evidence commit was attempted.")
			return
		}
		if errors.As(err, &limited) {
			w.Header().Set("Retry-After", strconv.FormatInt(limited.RetryAfter, 10))
			problem(w, 429, "telemetry_capacity", "Telemetry write capacity is exhausted ("+limited.Reason+"); preserve and retry the unchanged batch. Retry-After is an advisory earliest recheck, not a whole-batch acceptance guarantee. No samples were stored or operational evidence committed.")
			return
		}
		if errors.Is(err, errTelemetryPolicy) {
			problem(w, 503, "telemetry_capacity_policy", "The configured admission policy differs from durable state; reconcile the deployment policy before retrying.")
			return
		}
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) || errors.Is(err, ErrRecoveryQuarantined) {
			failure(w, err)
			return
		}
		problem(w, 503, "telemetry_capacity_unavailable", "Durable telemetry admission is unavailable; no store write was attempted.")
		return
	}
	if err := s.Telemetry.Write(r.Context(), samples); err != nil {
		problem(w, 503, "telemetry_unavailable", "The time-series store could not accept samples; retry this batch.")
		return
	}
	// External store acceptance is not atomic with this domain transaction.
	// Recheck the binding before either coverage clock can publish evidence.
	err = s.Store.With(r.Context(), ws, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		current, currentDefinition, asset, err := t.collectorIngressBinding(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		if Str(currentDefinition, "definition_hash") != Str(definition, "definition_hash") || Str(current, "site") != Str(source, "site") || Num(current, "credential_generation") != Num(source, "credential_generation") || Num(current, "collector_repair_generation") != Num(source, "collector_repair_generation") || string(Marshal(monitoringProfile(asset, "monitoring_profile"))) != profileSnapshot {
			return ErrConflict
		}
		if err := s.collectorCredentialCurrent(r.Context(), t, Str(source, "id"), credentialHash); err != nil {
			return err
		}
		// Receipt/projection, both detector transitions, audit/cursors, numeric
		// conditions and connector metadata commit or roll back together.
		if err := t.observeServiceProbe(r.Context(), current, currentDefinition, batch); err != nil {
			return err
		}
		for _, item := range []struct {
			key string
			at  time.Time
		}{{"telegraf:heartbeat", heartbeat}, {"telegraf:samples", latest}} {
			if item.at.IsZero() {
				continue
			}
			identity := HashToken(Str(definition, "definition_hash") + item.key + Stamp(item.at))
			result, err := t.observe(r.Context(), Str(source, "id"), CheckObservation{SchemaVersion: 1, SourceObservationID: "telegraf:" + identity, SourceAssetID: Str(definition, "source_asset_id"), CheckKey: item.key, ObservedAt: item.at, SampledAt: &item.at, Status: "observed"}, Str(definition, "definition_hash"))
			if err != nil || Str(result, "disposition") == "retry" {
				return fmt.Errorf("%w: %v", errCollectorCoverageUnavailable, err)
			}
			if Str(result, "disposition") == "rejected" {
				return errCollectorCoverageConflict
			}
		}
		previous, _ := time.Parse(time.RFC3339Nano, Str(current, "last_seen"))
		changed := false
		if heartbeat.After(previous) {
			current["last_seen"] = Stamp(heartbeat)
			current["state"] = "connected"
			changed = true
		}
		previousSample, _ := time.Parse(time.RFC3339Nano, Str(current, "last_sample_at"))
		if !latest.IsZero() && (latest.After(previousSample) || Str(current, "last_sample_definition_hash") != Str(definition, "definition_hash")) {
			current["last_sample_at"] = Stamp(latest)
			current["last_sample_count"] = len(samples)
			current["last_sample_definition_hash"] = Str(definition, "definition_hash")
			changed = true
		}
		conditionChanged, err := t.evaluateMetricConditions(r.Context(), current, batch)
		if err != nil {
			return err
		}
		repairChanged, err := t.observeCollectorRepair(r.Context(), current, heartbeat, latest)
		if err != nil {
			return err
		}
		if !changed && !conditionChanged && !repairChanged {
			return nil
		}
		if err := t.Put(r.Context(), "connectors", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Change(r.Context(), "connectors", Str(current, "id"), Str(current, "site"))
	})
	if err != nil {
		if errors.Is(err, errCollectorCoverageUnavailable) {
			problem(w, 503, "coverage_unavailable", "Samples were stored; no operational evidence was committed. Retry this batch.")
			return
		}
		if errors.Is(err, errCollectorCoverageConflict) {
			problem(w, 409, "coverage_conflict", "Samples were stored; no operational evidence was committed. Reconcile the approved configuration and source clocks.")
			return
		}
		failure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) collectorTelemetry(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	metric := r.URL.Query().Get("metric")
	if metric != "" && (!telemetryQueryName.MatchString(metric) || len(metric) > 140) {
		problem(w, 400, "invalid_query", "Supply an exact Telegraf metric name.")
		return
	}
	var source, definition Object
	var now time.Time
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		source, err = t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, source) || Str(source, "kind") != "telegraf" {
			return ErrNotFound
		}
		definition = monitoringProfile(source, "collector_config")
		if len(definition) == 0 {
			return ErrConflict
		}
		if Str(definition, "definition_hash") != collectorDefinitionHash(definition) {
			return ErrConflict
		}
		asset, err := t.Get(r.Context(), "assets", Str(definition, "asset_id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) || Str(asset, "connector_id") != Str(source, "id") || Str(asset, "source_id") != Str(definition, "source_asset_id") || Str(asset, "site") != Str(source, "site") {
			return ErrNotFound
		}
		now = t.now
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	window, err := collectorExplorerWindow(r.URL.Query(), now)
	if err != nil {
		problem(w, 400, "invalid_query", "Choose an exact metric and one window (15m, 1h, 6h, 24h), or a start/end timezone interval of 5 minutes to 24 hours within the last 30 days.")
		return
	}
	last, _ := time.Parse(time.RFC3339Nano, Str(source, "last_seen"))
	state := "current"
	if Str(source, "state") == "disabled" {
		state = "disabled"
	} else if collectorRepairFenced(source) {
		state = "repair_fenced"
	} else if last.IsZero() {
		state = "never_seen"
	} else if now.Sub(last) > time.Duration(Num(definition, "max_age_seconds"))*time.Second {
		state = "silent"
	}
	result := Object{"connector_id": Str(source, "id"), "asset_id": Str(definition, "asset_id"), "heartbeat_status": state, "last_seen": Str(source, "last_seen"), "last_sample_at": Str(source, "last_sample_at"), "last_sample_count": Num(source, "last_sample_count"), "max_age_seconds": Num(definition, "max_age_seconds"), "revision": Num(definition, "revision"), "as_of": Stamp(now), "store_configured": s.Telemetry != nil}
	result["definition_hash"] = Str(definition, "definition_hash")
	result["sample_freshness"] = collectorSampleFreshness(source, definition, now)
	if metric != "" {
		if s.Telemetry == nil {
			problem(w, 503, "telemetry_unconfigured", "Commission the local time-series store first.")
			return
		}
		selector := metric + "{workspace_id=" + strconv.Quote(m.ID) + ",connector_id=" + strconv.Quote(Str(source, "id")) + ",asset_id=" + strconv.Quote(Str(definition, "asset_id")) + ",site=" + strconv.Quote(Str(source, "site")) + "}"
		start, end, step := window.Start, window.End, window.Step
		data, err := s.Telemetry.Query(r.Context(), selector, start, end, step)
		if err == nil {
			data, err = collectorQueryEvidence(data, metric, map[string]string{"workspace_id": m.ID, "connector_id": Str(source, "id"), "asset_id": Str(definition, "asset_id"), "site": Str(source, "site")}, start, end, step)
		}
		if err != nil {
			problem(w, 503, "telemetry_unavailable", "The bounded time-series query is unavailable.")
			return
		}
		// The external query can outlive a session, site grant or approved
		// binding. Reauthenticate and reload the binding before exporting it.
		currentPrincipal, currentScope, permitted := s.scope(w, r, "read")
		if !permitted {
			return
		}
		if currentPrincipal.ID != p.ID {
			problem(w, 401, "unauthenticated", "The query session changed. Sign in again.")
			return
		}
		err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
			current, err := t.Get(r.Context(), "connectors", Str(source, "id"))
			if err != nil {
				return err
			}
			if !visible(currentScope, current) || Str(current, "site") != Str(source, "site") || Str(current, "kind") != "telegraf" {
				return ErrNotFound
			}
			currentDefinition := monitoringProfile(current, "collector_config")
			if Str(currentDefinition, "definition_hash") != Str(definition, "definition_hash") || Str(currentDefinition, "definition_hash") != collectorDefinitionHash(currentDefinition) || (Str(current, "state") == "disabled" && Str(source, "state") != "disabled") {
				return ErrConflict
			}
			asset, err := t.Get(r.Context(), "assets", Str(definition, "asset_id"))
			if err != nil {
				return err
			}
			if !visible(currentScope, asset) || Str(asset, "connector_id") != Str(source, "id") || Str(asset, "source_id") != Str(definition, "source_asset_id") || Str(asset, "site") != Str(source, "site") {
				return ErrNotFound
			}
			return nil
		})
		if err != nil {
			failure(w, err)
			return
		}
		result["series"] = data
		result["query"] = Object{"metric": metric, "start": Stamp(start), "end": Stamp(end), "step_seconds": step, "max_points_per_series": 61, "max_series": maxTelemetryQuerySeries}
		for key, value := range collectorMetricUnit(Str(definition, "template"), metric) {
			result[key] = value
		}
	}
	respond(w, 200, result)
}
