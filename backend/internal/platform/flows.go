package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/networkintel"
)

const flowRecordLimit = 5000

var errFlowCapacity = errors.New("flow record budget reached")
var flowFields = []string{"src", "dst", "src_port", "dst_port", "protocol", "in_bytes", "in_packets", "flow_start_ms", "flow_end_ms", "flow_id", "observation_domain_id", "template_id", "in_snmp", "out_snmp"}

// Only fixed input-validation reasons are safe to expose as invalid_flow.
// SQL, connection and admission failures keep the shared server-error mapping.
type flowInputError string

func (e flowInputError) Error() string { return string(e) }

func validateFlowSettings(settings Object) error {
	if _, err := flowMappedAssets(settings); err != nil {
		return err
	}
	for _, key := range []string{"listen_ip", "exporter_ip"} {
		ip := net.ParseIP(Str(settings, key))
		if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
			return fmt.Errorf("%s requires a literal unicast IP", key)
		}
	}
	for key, bounds := range map[string][2]uint64{"port": {1024, 65535}, "observation_domain_id": {0, 4294967295}, "template_id": {256, 65535}} {
		text := Str(settings, key)
		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil || n < bounds[0] || n > bounds[1] || strconv.FormatUint(n, 10) != text {
			return fmt.Errorf("invalid %s", key)
		}
	}
	if sampling := Str(settings, "sampling_status"); sampling != "unknown" && sampling != "unsampled" {
		return fmt.Errorf("sampling_status must be unknown or unsampled")
	}
	return nil
}

func flowMappedAssets(settings Object) ([]string, error) {
	ids := []string{}
	if Str(settings, "observed_asset_ids") == "" {
		return ids, nil
	}
	seen := map[string]bool{}
	for _, id := range strings.Split(Str(settings, "observed_asset_ids"), ",") {
		if !validID.MatchString(id) || seen[id] || len(ids) >= 16 {
			return nil, fmt.Errorf("invalid observed_asset_ids: at most 16 unique same-site UUIDs")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}
func (t *Tx) flowMappingAuthority(ctx context.Context, settings Object, site string, m Membership) error {
	ids, err := flowMappedAssets(settings)
	if err != nil {
		return err
	}
	for _, id := range ids {
		a, err := t.Get(ctx, "assets", id)
		if err != nil || !visible(m, a) || Str(a, "site") != site {
			return ErrNotFound
		}
	}
	return nil
}

func renderFlowInput(settings Object) string {
	return fmt.Sprintf("# Native Telegraf 1.40.3 IPFIX decoder; allow only reviewed exporter/fields.\n[[inputs.netflow]]\n  service_address = %s\n  protocol = \"ipfix\"\n  read_buffer_size = \"64KiB\"\n  fieldpass = [%s]\n  taginclude = [\"noc_config_revision\",\"source\",\"version\"]\n  [inputs.netflow.tagpass]\n    source = [%s]\n    version = [\"IPFIX\"]\n", strconv.Quote("udp://"+net.JoinHostPort(Str(settings, "listen_ip"), Str(settings, "port"))), quotedFlowFields(), strconv.Quote(Str(settings, "exporter_ip")))
}
func quotedFlowFields() string {
	out := []string{}
	for _, key := range flowFields {
		out = append(out, strconv.Quote(key))
	}
	return strings.Join(out, ",")
}

// Parse integer wire tokens directly. Counters remain decimal strings at the
// operator boundary so values above JavaScript's exact-integer range survive.
func flowUint(raw json.RawMessage, maximum uint64) (uint64, error) {
	text := string(raw)
	n, err := strconv.ParseUint(text, 10, 64)
	if err != nil || n > maximum || strconv.FormatUint(n, 10) != text {
		return 0, flowInputError("flow values require canonical unsigned integers")
	}
	return n, nil
}
func normalizedFlow(metric TelegrafMetric, definition Object, now time.Time) (Object, error) {
	settings := monitoringProfile(definition, "settings")
	if validateFlowSettings(settings) != nil || metric.Name != "netflow" || len(metric.Tags) != 3 || metric.Tags["noc_config_revision"] != Str(definition, "definition_hash") || metric.Tags["source"] != Str(settings, "exporter_ip") || metric.Tags["version"] != "IPFIX" || len(metric.Fields) != len(flowFields) {
		return nil, flowInputError("flow target, fields or revision differs from the approved IPFIX profile")
	}
	result := Object{}
	for _, key := range flowFields {
		raw, exists := metric.Fields[key]
		if !exists {
			return nil, flowInputError("required IPFIX evidence is missing")
		}
		if key == "src" || key == "dst" || key == "protocol" {
			var value string
			if json.Unmarshal(raw, &value) != nil {
				return nil, flowInputError("invalid flow address/protocol")
			}
			if key == "protocol" {
				if value != "tcp" && value != "udp" && value != "icmp" && value != "ipv6-icmp" {
					return nil, flowInputError("unsupported flow protocol")
				}
			} else {
				ip := net.ParseIP(value)
				if ip == nil {
					return nil, flowInputError("invalid flow address")
				}
				value = ip.String()
			}
			result[key] = value
			continue
		}
		max := ^uint64(0)
		if key == "src_port" || key == "dst_port" || key == "template_id" {
			max = 65535
		}
		if key == "observation_domain_id" || key == "in_snmp" || key == "out_snmp" {
			max = 4294967295
		}
		n, err := flowUint(raw, max)
		if err != nil {
			return nil, err
		}
		result[key] = strconv.FormatUint(n, 10)
	}
	if Str(result, "observation_domain_id") != Str(settings, "observation_domain_id") || Str(result, "template_id") != Str(settings, "template_id") {
		return nil, flowInputError("IPFIX domain or template differs from the approved profile")
	}
	start, _ := strconv.ParseInt(Str(result, "flow_start_ms"), 10, 64)
	end, _ := strconv.ParseInt(Str(result, "flow_end_ms"), 10, 64)
	observed := time.Unix(0, metric.Timestamp).UTC()
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	if metric.Timestamp <= 0 || observed.After(now.Add(time.Minute)) || now.Sub(observed) > 24*time.Hour || observed.Before(approved) || start <= 0 || end < start || end-start > int64((24*time.Hour)/time.Millisecond) || end > observed.Add(time.Minute).UnixMilli() || now.UnixMilli()-end > int64((24*time.Hour)/time.Millisecond) {
		return nil, flowInputError("invalid or stale flow clocks")
	}
	result["exporter_ip"] = Str(settings, "exporter_ip")
	result["sampling_status"] = Str(settings, "sampling_status")
	result["normalization_version"] = 1
	// Identity includes exporter/domain/flow ID and interval. A five-tuple alone
	// cannot identify a flow across exporter restarts, active timeout or NAT.
	identity := Object{}
	for _, key := range []string{"exporter_ip", "observation_domain_id", "flow_id", "flow_start_ms", "flow_end_ms"} {
		identity[key] = result[key]
	}
	identity["definition_hash"] = Str(definition, "definition_hash")
	result["record_key"] = HashToken(string(Marshal(identity)))
	result["sample_sha256"] = HashToken(string(Marshal(result)))
	result["observed_at"] = Stamp(observed)
	return result, nil
}

func flowBaseline(rows, matched []Object, definition, sampling string) Object {
	history := []string{}
	latest, protocol, port, end := "", "", "", ""
	if len(matched) > 0 {
		r := matched[0]
		latest, protocol, port, end = Str(r, "in_bytes"), Str(r, "protocol"), Str(r, "dst_port"), Str(r, "flow_end_ms")
	}
	clock, _ := strconv.ParseInt(end, 10, 64)
	for _, r := range rows {
		at, _ := strconv.ParseInt(Str(r, "flow_end_ms"), 10, 64)
		if Str(r, "definition_hash") == definition && Str(r, "protocol") == protocol && Str(r, "dst_port") == port && at < clock {
			history = append(history, Str(r, "in_bytes"))
		}
	}
	return Object{"cohort_protocol": protocol, "cohort_destination_port": port, "comparison": networkintel.Compare(history, latest, sampling)}
}

func (t *Tx) flowRows(ctx context.Context, connector string) ([]Object, error) {
	rows := []Object{}
	if t.sql != nil {
		data, err := t.sql.Query(ctx, "SELECT data FROM flow_records WHERE workspace_id=$1 AND connector_id=$2 ORDER BY record_key LIMIT 5001", t.WS, connector)
		if err != nil {
			return nil, err
		}
		defer data.Close()
		for data.Next() {
			var raw []byte
			if err := data.Scan(&raw); err != nil {
				return nil, err
			}
			var item Object
			if json.Unmarshal(raw, &item) != nil {
				return nil, ErrConflict
			}
			rows = append(rows, item)
		}
		return rows, data.Err()
	}
	for _, item := range t.mem.Rows[t.WS]["flow_records"] {
		if Str(item, "connector_id") == connector {
			rows = append(rows, Clone(item))
		}
	}
	if len(rows) > flowRecordLimit {
		return nil, errFlowCapacity
	}
	return rows, nil
}
func (t *Tx) insertFlow(ctx context.Context, row Object) error {
	if t.sql != nil {
		end, _ := strconv.ParseInt(Str(row, "flow_end_ms"), 10, 64)
		_, err := t.sql.Exec(ctx, "INSERT INTO flow_records(workspace_id,connector_id,record_key,definition_hash,site,end_ms,received_at,data) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", t.WS, Str(row, "connector_id"), Str(row, "record_key"), Str(row, "definition_hash"), Str(row, "site"), end, t.now, Marshal(row))
		return err
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS]["flow_records"] == nil {
		t.mem.Rows[t.WS]["flow_records"] = map[string]Object{}
	}
	t.mem.Rows[t.WS]["flow_records"][Str(row, "connector_id")+":"+Str(row, "record_key")] = Clone(row)
	return nil
}

func flowRecordValid(row, definition, source Object, ws string) bool {
	if Str(row, "workspace_id") != ws || Str(row, "connector_id") != Str(source, "id") || Str(row, "asset_id") != Str(definition, "asset_id") || Str(row, "site") != Str(source, "site") {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, Str(row, "observed_at"))
	if err != nil {
		return false
	}
	fields := map[string]json.RawMessage{}
	for _, key := range flowFields {
		if key == "src" || key == "dst" || key == "protocol" {
			fields[key] = Marshal(Str(row, key))
		} else {
			fields[key] = json.RawMessage(Str(row, key))
		}
	}
	checked, err := normalizedFlow(TelegrafMetric{Name: "netflow", Tags: map[string]string{"source": Str(row, "exporter_ip"), "version": "IPFIX", "noc_config_revision": Str(definition, "definition_hash")}, Fields: fields, Timestamp: at.UnixNano()}, definition, at)
	return err == nil && Str(checked, "record_key") == Str(row, "record_key") && Str(checked, "sample_sha256") == Str(row, "sample_sha256")
}
func (s *Server) ingestFlows(w http.ResponseWriter, r *http.Request, ws string, source Object, credentialHash string) {
	if len(r.URL.Query()) != 0 {
		problem(w, 400, "invalid_query", "Flow ingress accepts no query fields.")
		return
	}
	batch, _, err := readTelegrafBatchSized(r)
	if err != nil || len(batch.Metrics) < 1 || len(batch.Metrics) > 100 {
		problem(w, 400, "invalid_request", "Supply a bounded native Telegraf JSON batch.")
		return
	}
	var added, duplicate int
	err = s.Store.With(r.Context(), ws, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		current, definition, _, err := t.collectorIngressBinding(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		if Str(definition, "template") != "flow_ipfix" {
			return ErrConflict
		}
		if err := s.collectorCredentialCurrent(r.Context(), t, Str(source, "id"), credentialHash); err != nil {
			return err
		}
		previous, err := t.flowRows(r.Context(), Str(source, "id"))
		if err != nil {
			return err
		}
		seen := map[string]Object{}
		for _, row := range previous {
			seen[Str(row, "record_key")] = row
		}
		latest := time.Time{}
		for _, metric := range batch.Metrics {
			row, err := normalizedFlow(metric, definition, t.now)
			if err != nil {
				return err
			}
			key := Str(row, "record_key")
			if old := seen[key]; old != nil {
				if Str(old, "sample_sha256") != Str(row, "sample_sha256") {
					return ErrConflict
				}
				duplicate++
				continue
			}
			if len(seen) >= flowRecordLimit {
				return errFlowCapacity
			}
			row["workspace_id"], row["connector_id"], row["asset_id"], row["site"], row["definition_hash"] = ws, Str(source, "id"), Str(definition, "asset_id"), Str(current, "site"), Str(definition, "definition_hash")
			row["received_at"] = Stamp(t.now)
			row["receipt_id"] = ID()
			if err := t.insertFlow(r.Context(), row); err != nil {
				return err
			}
			seen[key] = row
			added++
			end, _ := strconv.ParseInt(Str(row, "flow_end_ms"), 10, 64)
			at := time.UnixMilli(end).UTC()
			if at.After(latest) {
				latest = at
			}
		}
		if added == 0 {
			return nil
		}
		identity := HashToken(Str(definition, "definition_hash") + "flow-samples" + Stamp(latest))
		receipt, err := t.observe(r.Context(), Str(source, "id"), CheckObservation{SchemaVersion: 1, SourceObservationID: "flow:" + identity, SourceAssetID: Str(definition, "source_asset_id"), CheckKey: "telegraf:samples", ObservedAt: latest, SampledAt: &latest, Status: "observed"}, Str(definition, "definition_hash"))
		if err != nil {
			return err
		}
		if Str(receipt, "disposition") == "rejected" || Str(receipt, "disposition") == "retry" {
			return ErrConflict
		}
		old, _ := time.Parse(time.RFC3339Nano, Str(current, "last_sample_at"))
		if latest.After(old) || Str(current, "last_sample_definition_hash") != Str(definition, "definition_hash") {
			current["last_sample_at"], current["last_sample_count"], current["last_sample_definition_hash"] = Stamp(latest), added, Str(definition, "definition_hash")
			if err := t.Put(r.Context(), "connectors", current, Num(current, "version")); err != nil {
				return err
			}
		}
		return t.Audit(r.Context(), "collector:"+Str(source, "id"), "flow.batch_accepted", Str(source, "id"), Object{"accepted": added, "duplicate": duplicate, "definition_hash": Str(definition, "definition_hash")})
	})
	if errors.Is(err, errFlowCapacity) {
		problem(w, 422, "flow_capacity", "The retained pilot record budget is full; preserve the batch and commission retention/capacity before further exports.")
		return
	}
	if err != nil {
		var input flowInputError
		if errors.As(err, &input) {
			problem(w, 400, "invalid_flow", input.Error())
		} else {
			failure(w, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) queryFlows(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	q := r.URL.Query()
	for key, values := range q {
		if len(values) != 1 || !strings.Contains("|window|src|dst|dst_port|protocol|interface|group|", "|"+key+"|") {
			problem(w, 400, "invalid_query", "Use one bounded flow window and exact filters.")
			return
		}
	}
	duration := map[string]time.Duration{"15m": 15 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour}[q.Get("window")]
	if q.Get("window") == "" {
		duration = time.Hour
	}
	if duration == 0 {
		problem(w, 400, "invalid_query", "Choose 15m, 1h, 6h or 24h.")
		return
	}
	for _, key := range []string{"src", "dst"} {
		if q.Get(key) != "" && net.ParseIP(q.Get(key)) == nil {
			problem(w, 400, "invalid_query", "Address filters require exact IP addresses.")
			return
		}
	}
	for _, key := range []string{"dst_port", "interface"} {
		if q.Get(key) != "" {
			max := uint64(4294967295)
			if key == "dst_port" {
				max = 65535
			}
			if _, err := flowUint(json.RawMessage(q.Get(key)), max); err != nil {
				problem(w, 400, "invalid_query", "Invalid exact port/interface.")
				return
			}
		}
	}
	protocol := q.Get("protocol")
	if protocol != "" && protocol != "tcp" && protocol != "udp" && protocol != "icmp" && protocol != "ipv6-icmp" {
		problem(w, 400, "invalid_query", "Unsupported flow protocol.")
		return
	}
	group := q.Get("group")
	if group == "" {
		group = "source"
	}
	if group != "source" && group != "destination" && group != "destination_port" && group != "conversation" {
		problem(w, 400, "invalid_query", "Unsupported flow grouping.")
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		result, err = t.flowSnapshot(r.Context(), r.PathValue("id"), m, t.now.Add(-duration), t.now, group, q)
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

func (t *Tx) flowSnapshot(ctx context.Context, connector string, m Membership, from, to time.Time, group string, q url.Values) (Object, error) {
	source, definition, asset, err := t.collectorApprovedBinding(ctx, connector)
	if err != nil {
		return nil, err
	}
	if Str(definition, "template") != "flow_ipfix" || !visible(m, source) || !visible(m, asset) {
		return nil, ErrNotFound
	}
	rows, err := t.flowRows(ctx, Str(source, "id"))
	if err != nil {
		return nil, err
	}
	matched := []Object{}
	groups := map[string]Object{}
	totals := new(big.Int)
	packets := new(big.Int)
	for _, row := range rows {
		if Str(row, "definition_hash") != Str(definition, "definition_hash") {
			continue
		}
		if !flowRecordValid(row, definition, source, m.ID) {
			return nil, ErrConflict
		}
		end, _ := strconv.ParseInt(Str(row, "flow_end_ms"), 10, 64)
		if end < from.UnixMilli() || end > to.UnixMilli() {
			continue
		}
		skip := false
		for key, field := range map[string]string{"src": "src", "dst": "dst", "dst_port": "dst_port", "protocol": "protocol", "interface": "in_snmp"} {
			value := q.Get(key)
			if key == "src" || key == "dst" {
				if ip := net.ParseIP(value); ip != nil {
					value = ip.String()
				}
			}
			if value != "" && value != Str(row, field) {
				skip = true
			}
		}
		if skip {
			continue
		}
		matched = append(matched, row)
		b, ok := new(big.Int).SetString(Str(row, "in_bytes"), 10)
		if !ok || b.Sign() < 0 {
			return nil, ErrConflict
		}
		p, ok := new(big.Int).SetString(Str(row, "in_packets"), 10)
		if !ok || p.Sign() < 0 {
			return nil, ErrConflict
		}
		totals.Add(totals, b)
		packets.Add(packets, p)
		key := Str(row, "src")
		if group == "destination" {
			key = Str(row, "dst")
		}
		if group == "destination_port" {
			key = Str(row, "protocol") + ":" + Str(row, "dst_port")
		}
		if group == "conversation" {
			key = net.JoinHostPort(Str(row, "src"), Str(row, "src_port")) + " → " + net.JoinHostPort(Str(row, "dst"), Str(row, "dst_port")) + " / " + Str(row, "protocol")
		}
		g := groups[key]
		if g == nil {
			g = Object{"key": key, "bytes": "0", "packets": "0", "records": 0}
			groups[key] = g
		}
		gb, _ := new(big.Int).SetString(Str(g, "bytes"), 10)
		gp, _ := new(big.Int).SetString(Str(g, "packets"), 10)
		g["bytes"], g["packets"], g["records"] = gb.Add(gb, b).String(), gp.Add(gp, p).String(), Num(g, "records")+1
	}
	ranked := []Object{}
	for _, g := range groups {
		ranked = append(ranked, g)
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, _ := new(big.Int).SetString(Str(ranked[i], "bytes"), 10)
		b, _ := new(big.Int).SetString(Str(ranked[j], "bytes"), 10)
		if c := a.Cmp(b); c != 0 {
			return c > 0
		}
		return Str(ranked[i], "key") < Str(ranked[j], "key")
	})
	sort.Slice(matched, func(i, j int) bool {
		a, _ := strconv.ParseInt(Str(matched[i], "flow_end_ms"), 10, 64)
		b, _ := strconv.ParseInt(Str(matched[j], "flow_end_ms"), 10, 64)
		if a != b {
			return a > b
		}
		return Str(matched[i], "record_key") < Str(matched[j], "record_key")
	})
	count, groupCount := len(matched), len(ranked)
	if len(matched) > 50 {
		matched = matched[:50]
	}
	if len(ranked) > 50 {
		ranked = ranked[:50]
	}
	latest, _ := time.Parse(time.RFC3339Nano, Str(source, "last_sample_at"))
	visibility := "not_observed"
	if Str(source, "last_sample_definition_hash") == Str(definition, "definition_hash") && !latest.IsZero() {
		visibility = "current_records"
		if latest.After(t.now) || t.now.Sub(latest) > time.Duration(Num(definition, "max_age_seconds"))*time.Second {
			visibility = "stale_records"
		}
	}
	result := Object{"workspace_id": m.ID, "connector_id": Str(source, "id"), "asset_id": Str(asset, "id"), "site": Str(source, "site"), "definition_hash": Str(definition, "definition_hash"), "as_of": Stamp(t.now), "from": Stamp(from), "to": Stamp(to), "group": group, "filters": Object{"src": q.Get("src"), "dst": q.Get("dst"), "dst_port": q.Get("dst_port"), "protocol": q.Get("protocol"), "interface": q.Get("interface")}, "bytes": totals.String(), "packets": packets.String(), "records": count, "items": matched, "top_talkers": ranked, "groups_total": groupCount, "more_available": count > 50 || groupCount > 50, "retained_records": len(rows), "record_limit": flowRecordLimit, "visibility": visibility, "sampling_status": Str(monitoringProfile(definition, "settings"), "sampling_status"), "measurement_note": "Reported delta counters for records ending in the selected window; full record bytes are attributed by end time, without prorating. No sampling scaling, session stitching, congestion or link-utilization claim. UDP loss, exporter authentication, header sequence/export clocks and template-cache lifecycle are unverified. Empty or stale records do not prove zero traffic or an exporter outage."}
	result["baseline"] = flowBaseline(rows, matched, Str(definition, "definition_hash"), Str(monitoringProfile(definition, "settings"), "sampling_status"))
	return result, nil
}
