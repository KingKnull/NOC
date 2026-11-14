package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var serviceProbeStages = []string{"dns", "tcp", "tls", "http"}

func serviceProbeCheck(stage string) string { return "telegraf:probe:" + stage }

func serviceProbeEndpoint(settings Object) (string, string) {
	u, _ := url.Parse(Str(settings, "url"))
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return u.Hostname(), port
}

func validateServiceProbeSettings(settings Object) error {
	u, err := url.Parse(Str(settings, "url"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("service probe requires an HTTPS URL without credentials, query or fragment")
	}
	host := u.Hostname()
	if len(Str(settings, "url")) > 256 || len(host) > 253 || net.ParseIP(host) != nil {
		return fmt.Errorf("service probe requires a DNS hostname and an endpoint of at most 256 bytes")
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("invalid service DNS hostname")
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return fmt.Errorf("invalid service DNS hostname; use its ASCII DNS representation")
			}
		}
	}
	if port := u.Port(); port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 || strconv.Itoa(value) != port {
			return fmt.Errorf("invalid service endpoint port")
		}
	}
	resolver := net.ParseIP(Str(settings, "resolver"))
	if resolver == nil || resolver.IsUnspecified() || resolver.IsMulticast() {
		return fmt.Errorf("DNS resolver must be an approved literal unicast IP address")
	}
	if record := Str(settings, "record_type"); record != "A" && record != "AAAA" {
		return fmt.Errorf("service DNS record type must be A or AAAA")
	}
	for key, bounds := range map[string][2]int{"expected_http_status": {100, 599}, "certificate_warning_days": {1, 365}} {
		text := Str(settings, key)
		value, err := strconv.Atoi(text)
		if err != nil || value < bounds[0] || value > bounds[1] || strconv.Itoa(value) != text {
			return fmt.Errorf("invalid %s", key)
		}
	}
	if trust := Str(settings, "tls_trust"); trust != "system" && trust != "local" {
		return fmt.Errorf("TLS trust must be system or local")
	}
	return nil
}

// Fixed input/field/tag lists avoid arbitrary code, payload export, unstable
// certificate identities and accidental expansion to unapproved targets.
func renderServiceProbe(settings Object) string {
	host, port := serviceProbeEndpoint(settings)
	quote := strconv.Quote
	ca := ""
	if Str(settings, "tls_trust") == "local" {
		ca = "  tls_ca = \"/etc/telegraf/service-ca.pem\"\n"
	}
	return fmt.Sprintf("# Independent stage probes, not one reconstructed transaction.\n"+
		"[[inputs.dns_query]]\n  servers = [%s]\n  domains = [%s]\n  record_type = %s\n  network = \"udp\"\n  port = 53\n  timeout = \"5s\"\n  fieldpass = [\"result_code\", \"rcode_value\", \"query_time_ms\"]\n  taginclude = [\"noc_config_revision\", \"server\", \"domain\", \"record_type\"]\n"+
		"[[inputs.net_response]]\n  protocol = \"tcp\"\n  address = %s\n  timeout = \"5s\"\n  fieldpass = [\"result_code\", \"response_time\"]\n  taginclude = [\"noc_config_revision\", \"server\", \"port\", \"protocol\"]\n"+
		"[[inputs.x509_cert]]\n  sources = [%s]\n  timeout = \"5s\"\n  server_name = %s\n  exclude_root_certs = true\n%s  fieldpass = [\"verification_code\", \"expiry\", \"startdate\", \"enddate\"]\n  taginclude = [\"noc_config_revision\", \"source\"]\n"+
		"[[inputs.http_response]]\n  urls = [%s]\n  method = \"GET\"\n  response_timeout = \"5s\"\n  response_status_code = %s\n  response_body_max_size = \"64KiB\"\n  follow_redirects = false\n  insecure_skip_verify = false\n%s  fieldpass = [\"result_code\", \"http_response_code\", \"response_status_code_match\", \"response_time\"]\n  taginclude = [\"noc_config_revision\", \"server\", \"method\"]\n",
		quote(Str(settings, "resolver")), quote(host), quote(Str(settings, "record_type")), quote(net.JoinHostPort(host, port)),
		quote("tcp://"+net.JoinHostPort(host, port)), quote(host), ca, quote(Str(settings, "url")), Str(settings, "expected_http_status"), ca)
}

func serviceProbeMetric(metric TelegrafMetric, definition Object) (Object, error) {
	settings := monitoringProfile(definition, "settings")
	if err := validateServiceProbeSettings(settings); err != nil {
		return nil, err
	}
	host, port := serviceProbeEndpoint(settings)
	stage := ""
	identity := map[string]string{}
	fields := []string{}
	switch metric.Name {
	case "dns_query":
		stage, identity, fields = "dns", map[string]string{"server": Str(settings, "resolver"), "domain": host, "record_type": Str(settings, "record_type")}, []string{"result_code", "rcode_value", "query_time_ms"}
	case "net_response":
		stage, identity, fields = "tcp", map[string]string{"server": host, "port": port, "protocol": "tcp"}, []string{"result_code", "response_time"}
	case "x509_cert":
		stage, identity, fields = "tls", map[string]string{"source": "tcp://" + net.JoinHostPort(host, port)}, []string{"verification_code", "expiry", "startdate", "enddate"}
	case "http_response":
		stage, identity, fields = "http", map[string]string{"server": Str(settings, "url"), "method": "GET"}, []string{"result_code", "http_response_code", "response_status_code_match", "response_time"}
	default:
		return nil, fmt.Errorf("invalid service probe measurement")
	}
	if len(metric.Tags) != len(identity)+1 || metric.Tags["noc_config_revision"] != Str(definition, "definition_hash") {
		return nil, fmt.Errorf("service probe tags must match the approved target and configuration")
	}
	for key, value := range identity {
		if metric.Tags[key] != value {
			return nil, fmt.Errorf("service probe target identity mismatch")
		}
	}
	values := Object{}
	for key, raw := range metric.Fields {
		allowed := false
		for _, field := range fields {
			allowed = allowed || field == key
		}
		value, numeric, err := numericTelegrafValue(raw)
		trimmed := bytes.TrimSpace(raw)
		if !allowed || !numeric || err != nil || bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
			return nil, fmt.Errorf("service probe fields must be declared finite numeric evidence")
		}
		values[key] = value
	}
	codeField, maximum := "result_code", 2
	if stage == "tls" {
		codeField, maximum = "verification_code", 1
	} else if stage == "http" {
		maximum = 6
	}
	code, ok := values[codeField].(float64)
	if !ok || code < 0 || code > float64(maximum) || code != float64(int(code)) {
		return nil, fmt.Errorf("invalid service probe result code")
	}
	for key, value := range values {
		v := value.(float64)
		if (key == "query_time_ms" || key == "response_time") && v < 0 {
			return nil, fmt.Errorf("invalid negative probe duration")
		}
		if key != "query_time_ms" && key != "response_time" && (v < -1e12 || v > 1e12 || v != float64(int64(v))) {
			return nil, fmt.Errorf("invalid integer probe evidence")
		}
	}
	if stage == "dns" {
		rcode, present := values["rcode_value"].(float64)
		if code == 0 && (!present || rcode < 0) || present && (rcode < -1 || rcode > 65535) {
			return nil, fmt.Errorf("successful DNS response requires a valid response code")
		}
	}
	if stage == "tls" {
		for _, key := range []string{"expiry", "startdate", "enddate"} {
			if _, ok := values[key]; !ok {
				return nil, fmt.Errorf("certificate inspection requires validity and expiry evidence")
			}
		}
		if values["enddate"].(float64) <= values["startdate"].(float64) {
			return nil, fmt.Errorf("invalid certificate validity interval")
		}
	}
	if stage == "http" && (code == 0 || code == 6) {
		status, statusOK := values["http_response_code"].(float64)
		match, matchOK := values["response_status_code_match"].(float64)
		expected, _ := strconv.Atoi(Str(settings, "expected_http_status"))
		wanted := float64(0)
		if status == float64(expected) {
			wanted = 1
		}
		if !statusOK || status < 100 || status > 599 || !matchOK || match != wanted || code == 0 && wanted != 1 || code == 6 && wanted != 0 {
			return nil, fmt.Errorf("HTTP status evidence disagrees with the approved response policy")
		}
	}
	result := Object{"stage": stage, "measurement": metric.Name, "fields": values, "identity_tags": identity}
	result["sample_sha256"] = HashToken(string(Marshal(Object{"evidence": result, "timestamp": metric.Timestamp})))
	return result, nil
}

func (t *Tx) observeServiceProbe(ctx context.Context, source, definition Object, batch TelegrafBatch) error {
	if Str(definition, "template") != "probe_service" {
		return nil
	}
	metrics := append([]TelegrafMetric{}, batch.Metrics...)
	sort.SliceStable(metrics, func(i, j int) bool { return metrics[i].Timestamp < metrics[j].Timestamp })
	for _, metric := range metrics {
		if strings.HasPrefix(metric.Name, "internal_") {
			continue
		}
		probe, err := serviceProbeMetric(metric, definition)
		if err != nil {
			return err
		}
		at := time.Unix(0, metric.Timestamp).UTC()
		identity := HashToken(Str(definition, "definition_hash") + Str(probe, "stage") + Str(probe, "sample_sha256"))
		result, err := t.observeWithProbe(ctx, Str(source, "id"), CheckObservation{SchemaVersion: 1, SourceObservationID: "telegraf:probe:" + identity, SourceAssetID: Str(definition, "source_asset_id"), CheckKey: serviceProbeCheck(Str(probe, "stage")), ObservedAt: at, SampledAt: &at, Status: "observed"}, Str(definition, "definition_hash"), probe)
		if err != nil || Str(result, "disposition") == "retry" {
			return fmt.Errorf("%w: %v", errCollectorCoverageUnavailable, err)
		}
		if Str(result, "disposition") == "rejected" {
			return errCollectorCoverageConflict
		}
	}
	return nil
}

// Only allowlisted structured fields cross the investigation/history boundary.
func publicProbeEvidence(evidence Object) Object {
	if evidence == nil {
		return nil
	}
	fields, tags := Object{}, Object{}
	for key, value := range monitoringProfile(evidence, "fields") {
		if key == "result_code" || key == "rcode_value" || key == "query_time_ms" || key == "response_time" || key == "verification_code" || key == "expiry" || key == "startdate" || key == "enddate" || key == "http_response_code" || key == "response_status_code_match" {
			if _, numeric, err := numericTelegrafValue(Marshal(value)); err == nil && numeric {
				fields[key] = value
			}
		}
	}
	var identity map[string]string
	_ = json.Unmarshal(Marshal(evidence["identity_tags"]), &identity)
	for key, value := range identity {
		if (key == "server" || key == "domain" || key == "record_type" || key == "port" || key == "protocol" || key == "source" || key == "method") && len(value) <= 256 {
			tags[key] = value
		}
	}
	return Object{"stage": Str(evidence, "stage"), "measurement": Str(evidence, "measurement"), "fields": fields, "identity_tags": tags, "sample_sha256": Str(evidence, "sample_sha256")}
}

func serviceProbeEvidenceValid(probe, definition Object, at time.Time) bool {
	var tags map[string]string
	if json.Unmarshal(Marshal(probe["identity_tags"]), &tags) != nil || tags == nil {
		return false
	}
	tags["noc_config_revision"] = Str(definition, "definition_hash")
	var fields map[string]json.RawMessage
	if json.Unmarshal(Marshal(probe["fields"]), &fields) != nil {
		return false
	}
	checked, err := serviceProbeMetric(TelegrafMetric{Name: Str(probe, "measurement"), Tags: tags, Fields: fields, Timestamp: at.UnixNano()}, definition)
	return err == nil && Str(checked, "stage") == Str(probe, "stage") && Str(checked, "sample_sha256") == Str(probe, "sample_sha256")
}

func probeOutcome(stage string, fields, settings Object, at, now time.Time) (string, string) {
	code := Num(fields, "result_code")
	switch stage {
	case "dns":
		if code == 1 {
			return "timeout", "Selected DNS resolver did not answer within the probe timeout."
		}
		rcode := Num(fields, "rcode_value")
		if code == 0 && rcode == 0 {
			return "noerror", "Selected resolver returned NOERROR; this does not verify the expected address."
		}
		if rcode <= 0 {
			return "query_error", "DNS query failed; the probe does not identify the underlying cause."
		}
		names := map[int64]string{1: "FORMERR", 2: "SERVFAIL", 3: "NXDOMAIN", 4: "NOTIMP", 5: "REFUSED"}
		name := names[rcode]
		if name == "" {
			name = "RCODE " + strconv.FormatInt(rcode, 10)
		}
		return "dns_response_error", "Selected resolver returned " + name + "."
	case "tcp":
		if code == 0 {
			return "connected", "TCP connection established using the collector's system resolver."
		}
		if code == 1 {
			return "timeout", "TCP connection timed out; a drop, path failure or missing response is possible."
		}
		return "connection_failed", "TCP connection failed; this result does not distinguish refusal from other connection errors."
	case "tls":
		end := time.Unix(Num(fields, "enddate"), 0)
		if !end.After(now) {
			return "expired", "The inspected certificate has expired."
		}
		if Num(fields, "startdate") > now.Unix() {
			return "not_yet_valid", "The inspected certificate is not yet valid."
		}
		if Num(fields, "verification_code") != 0 {
			return "verification_failed", "Certificate verification failed; inspect the collector locally for the exact reason."
		}
		days, _ := strconv.Atoi(Str(settings, "certificate_warning_days"))
		if end.Sub(now) <= time.Duration(days)*24*time.Hour {
			return "expiring", "The inspected certificate expires within the approved warning window."
		}
		return "verified", "Certificate verification passed at the source sample time; the HTTP probe independently verifies TLS."
	case "http":
		if code == 0 {
			return "expected_status", "HTTPS response matched the approved status code."
		}
		if code == 6 {
			return "unexpected_status", "HTTPS responded with an unexpected status code."
		}
		if code == 4 {
			return "timeout", "HTTPS request timed out; its failing phase is not established."
		}
		if code == 5 {
			return "dns_error", "HTTPS request encountered a system-resolver DNS error."
		}
		if code == 2 {
			return "body_read_error", "HTTPS response could not be read within the configured bounds."
		}
		return "request_failed", "HTTPS request failed; TLS, connection or other transport errors remain possible."
	}
	return "unverified", "Probe evidence could not be interpreted."
}

func (t *Tx) serviceDiagnostics(ctx context.Context, asset, source, definition Object) (Object, error) {
	evidence, err := t.checkEvidence(ctx, Str(asset, "id"))
	if err != nil {
		return nil, err
	}
	settings := monitoringProfile(definition, "settings")
	items := []Object{}
	profile := monitoringProfile(asset, "monitoring_profile")
	for _, stage := range serviceProbeStages {
		key := serviceProbeCheck(stage)
		sample := evidence[key]
		coverage := "unprofiled"
		for _, check := range profileChecks(profile) {
			if check.Key == key {
				coverage = checkCoverageStatus(profile, check, sample, t.now)
			}
		}
		probe := monitoringProfile(sample, "diagnostic")
		if sample != nil && Str(sample, "collector_definition_hash") != Str(definition, "definition_hash") {
			coverage = "before_collector_configuration"
		} else if Str(profile, "collector_definition_hash") != Str(definition, "definition_hash") {
			coverage = "collector_configuration_unverified"
		}
		item := Object{"stage": stage, "check_key": key, "coverage_state": coverage, "outcome": "unavailable", "summary": "No current trusted observation for this stage.", "observed_at": Str(sample, "observed_at"), "received_at": Str(sample, "received_at"), "receipt_id": Str(sample, "receipt_id")}
		if probe != nil {
			item["evidence"] = publicProbeEvidence(probe)
		}
		at, _ := time.Parse(time.RFC3339Nano, Str(sample, "sampled_at"))
		if coverage == "current" && (at.After(t.now) || probe == nil || Str(probe, "stage") != stage || !serviceProbeEvidenceValid(probe, definition, at)) {
			item["coverage_state"] = "evidence_unverified"
		} else if coverage == "current" {
			item["outcome"], item["summary"] = probeOutcome(stage, monitoringProfile(probe, "fields"), settings, at, t.now)
		}
		items = append(items, item)
	}
	return Object{"schema_version": 1, "workspace_id": t.WS, "asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "connector_id": Str(source, "id"), "site": Str(asset, "site"), "definition_hash": Str(definition, "definition_hash"), "revision": Num(definition, "revision"), "as_of": Stamp(t.now), "settings": settings, "stages": items, "measurement_note": "Independent source observations at the named collector site. DNS uses the selected resolver; TCP, certificate and HTTP probes use system resolution. These probes do not establish one transaction, root cause, device availability or verified service restoration."}, nil
}

func (s *Server) collectorServiceDiagnostics(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "Service diagnostics use the approved target and current scope.")
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		source, definition, asset, err := t.collectorApprovedBinding(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, source) || !visible(m, asset) || Str(definition, "template") != "probe_service" {
			return ErrNotFound
		}
		result, err = t.serviceDiagnostics(r.Context(), asset, source, definition)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

func (t *Tx) responseServiceDiagnostics(ctx context.Context, row Object, kind string, groups Object, m Membership) ([]Object, bool, error) {
	ids := []string{}
	if kind == "alerts" {
		ids = append(ids, Str(row, "asset_id"))
	} else {
		for _, item := range objectRows(monitoringProfile(groups, "alerts"), "items") {
			ids = append(ids, Str(item, "asset_id"))
		}
	}
	seen := map[string]bool{}
	items := []Object{}
	more := false
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		asset, err := t.Get(ctx, "assets", id)
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if !visible(m, asset) || Str(asset, "site") != Str(row, "site") {
			continue
		}
		source, err := t.Get(ctx, "connectors", Str(asset, "connector_id"))
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		definition := monitoringProfile(source, "collector_config")
		if !visible(m, source) || Str(source, "state") == "disabled" || Str(definition, "template") != "probe_service" || Str(definition, "asset_id") != id || Str(definition, "source_asset_id") != Str(asset, "source_id") || Str(source, "site") != Str(asset, "site") || collectorDefinitionHash(definition) != Str(definition, "definition_hash") {
			continue
		}
		if len(items) == 5 {
			more = true
			continue
		}
		item, err := t.serviceDiagnostics(ctx, asset, source, definition)
		if err != nil {
			return nil, false, err
		}
		items = append(items, item)
	}
	return items, more, nil
}
