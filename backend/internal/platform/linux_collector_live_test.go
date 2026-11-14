package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Real host inputs and native WAL use the existing Telegraf/ATLAS/VM path.
// The disposable lab identity and injected HTTP failures are disclosed; this
// cannot qualify native Sentinel, mTLS, production OIDC or power-loss durability.
func TestLinuxCollectorReliabilityLiveInstalledComponents(t *testing.T) {
	if os.Getenv("NOC_TEST_MONITORING_LOOP") != "disposable-lab" {
		t.Skip("explicit disposable-lab opt-in absent; Linux collection remains unqualified")
	}
	if runtime.GOOS != "linux" || !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_RUN_ID")) || !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_SOURCE_SHA256")) {
		t.Fatal("Linux and current qualification runner identity required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	u, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal("explicit disposable PostgreSQL origin required")
	}
	vmURL := os.Getenv("NOC_TEST_MONITORING_TELEMETRY_URL")
	vmOrigin, err := monitoringLoopOrigin(vmURL)
	if err != nil {
		t.Fatal("explicit disposable VictoriaMetrics origin required")
	}
	vm, err := NewVictoriaMetrics(vmURL, os.Getenv("NOC_TEST_MONITORING_TELEMETRY_PASSWORD"), []string{vmOrigin.Hostname()}, true)
	if err != nil || vm == nil {
		t.Fatal("authenticated disposable VictoriaMetrics required")
	}
	defer vm.Client.CloseIdleConnections()
	request, _ := http.NewRequestWithContext(ctx, "GET", vm.URL+"/metrics", nil)
	request.SetBasicAuth("noc", vm.Password)
	response, err := vm.Client.Do(request)
	if err != nil {
		t.Fatal("installed VictoriaMetrics transport unavailable")
	}
	metrics, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	response.Body.Close()
	if readErr != nil || response.StatusCode != 200 || !bytes.Contains(metrics, []byte("vm_app_version{")) || !bytes.Contains(metrics, []byte("victoria-metrics")) {
		t.Fatal("installed endpoint did not identify VictoriaMetrics")
	}
	executable := os.Getenv("NOC_TEST_TELEGRAF")
	if executable == "" {
		executable = "/usr/bin/telegraf"
	}
	version, err := exec.CommandContext(ctx, executable, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "Telegraf 1.40.3 ") {
		t.Fatal("reviewed Telegraf 1.40.3 executable required")
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal("reviewed Telegraf executable unavailable")
	}
	hostProfile := Object{"os": runtime.GOOS, "architecture": runtime.GOARCH}
	if release, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(release), "\n") {
			key, value, _ := strings.Cut(line, "=")
			if key == "ID" || key == "VERSION_ID" {
				hostProfile[key] = strings.Trim(value, "\"")
			}
		}
	}
	monitoringLoopEvidence(t, "prerequisites", Object{"telegraf": strings.TrimSpace(string(version)), "telegraf_sha256": fmt.Sprintf("%x", sha256.Sum256(binary)), "store_metrics_sha256": fmt.Sprintf("%x", sha256.Sum256(metrics)), "host_profile": hostProfile})
	store, secondary := monitoringLoopDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), u)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal("Linux lab API initialization failed")
	}
	var apiOffline, storeOffline atomic.Bool
	proxy := httputil.NewSingleHostReverseProxy(vmOrigin)
	proxy.Transport = &http.Transport{Proxy: nil}
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	storeGate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if storeOffline.Load() && r.URL.Path == "/api/v1/import" {
			w.WriteHeader(503)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer storeGate.Close()
	mediated, err := NewVictoriaMetrics(storeGate.URL, vm.Password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal("controlled store transport initialization failed")
	}
	defer mediated.Client.CloseIdleConnections()
	server.Telemetry = mediated
	var capture linuxCollectorCapture
	api := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/telegraf") {
			server.ServeHTTP(w, r)
			return
		}
		capture.inflight.Add(1)
		defer capture.inflight.Add(-1)
		raw, err := io.ReadAll(io.LimitReader(r.Body, 262145))
		r.Body.Close()
		if err != nil || len(raw) > 262144 {
			w.WriteHeader(413)
			return
		}
		phase := "online"
		if apiOffline.Load() {
			phase = "api_outage"
			w.WriteHeader(503)
			capture.record(raw, 503, phase)
			return
		}
		if storeOffline.Load() {
			phase = "store_outage"
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		writer := &monitoringLoopWriter{ResponseWriter: w}
		server.ServeHTTP(writer, r)
		capture.record(raw, writer.code, phase)
	}))
	api.StartTLS()
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 15 * time.Second
	defer client.CloseIdleConnections()
	operator := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, secondary)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, status int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", status)
	}
	connector := call(operator, "POST", base+"/connectors", Object{"name": "Linux reliability lab", "kind": "telegraf", "site": "Linux lab"}, 0, 201)
	token := Str(connector, "credential_token")
	connectorPath := base + "/connectors/" + Str(connector, "id")
	asset := call(operator, "POST", base+"/assets", Object{"name": "Actual Linux qualification host", "source_id": "lab:linux:host", "connector_id": Str(connector, "id"), "site": "Linux lab", "type": "server"}, 0, 201)
	connector = call(operator, "POST", connectorPath+"/collector-propose", Object{"template": "host_linux", "asset_id": Str(asset, "id"), "settings_json": "{}", "max_age_seconds": "3600", "buffer_mode": "disk", "buffer_evidence": "Disposable bounded transport outage, native WAL crash/replay; temporary 32 MiB inspection limit; no production quota claim", "reason": "Actual Linux inputs and existing control-plane path only"}, Num(connector, "version"), 200)
	call(operator, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 403)
	connector = call(reviewer, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 200)
	definition := monitoringProfile(connector, "collector_config")
	exported := Str(call(operator, "GET", connectorPath+"/collector-config", nil, 0, 200), "config")
	dir := t.TempDir()
	ca, configPath := filepath.Join(dir, "api-ca.pem"), filepath.Join(dir, "telegraf.conf")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600); err != nil {
		t.Fatal("temporary trusted API certificate write failed")
	}
	spool := filepath.Join(dir, "buffer", Str(connector, "id"), Str(definition, "definition_hash"))
	if err := os.MkdirAll(spool, 0700); err != nil {
		t.Fatal("temporary native spool creation failed")
	}
	config := exported
	for _, substitution := range [][2]string{{"interval = \"60s\"", "interval = \"2s\""}, {"flush_interval = \"10s\"", "flush_interval = \"1s\""}, {strconv.Quote(collectorBufferDirectory(connector, definition)), strconv.Quote(spool)}, {"  data_format = \"json\"", "  tls_ca = " + strconv.Quote(ca) + "\n  insecure_skip_verify = false\n  data_format = \"json\""}} {
		if strings.Count(config, substitution[0]) != 1 {
			t.Fatal("Linux export changed; review isolated lab substitutions")
		}
		config = strings.Replace(config, substitution[0], substitution[1], 1)
	}
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal("temporary collector configuration write failed")
	}
	agent := monitoringLoopAgent{t: t, ctx: ctx, executable: executable, config: configPath, token: token}
	defer agent.stop()
	agent.start()
	monitoringLoopAwait(t, ctx, "actual Linux host field coverage", func() bool { return linuxCollectorFields(capture.frames()) })
	agent.stop()
	monitoringLoopEvidence(t, "enrollment", Object{"connector_id": Str(connector, "id"), "asset_id": Str(asset, "id"), "collector": definition, "tls_verification_enabled": true, "configuration_sha256": HashToken(config), "exported_configuration_sha256": HashToken(exported), "test_overrides": Object{"interval_seconds": 2, "flush_seconds": 1, "spool": "private temporary revision-separated directory", "ca": "ephemeral trusted API certificate"}})
	ingress := "/api/v1/ingest/" + Str(connector, "id") + "/telegraf"
	freshness := func() Object {
		row := call(operator, "GET", connectorPath, nil, 0, 200)
		return Object{"last_seen": Str(row, "last_seen"), "last_sample_at": Str(row, "last_sample_at")}
	}
	cycles := []Object{}
	originals := [][]byte{}
	for _, name := range []string{"api_outage", "store_outage"} {
		before := freshness()
		if name == "api_outage" {
			apiOffline.Store(true)
		} else {
			storeOffline.Store(true)
		}
		agent.start()
		var rejected Object
		monitoringLoopAwait(t, ctx, "failed actual delivery during "+name, func() bool {
			for _, frame := range capture.frames() {
				if Str(frame, "phase") == name && Num(frame, "http_status") == 503 {
					batch, err := parseTelegrafBatch([]byte(Str(frame, "batch_json")), 262144)
					if err != nil {
						continue
					}
					// Select a valid numeric batch for an independent exact retry;
					// all observed fragments remain in the evidence trace.
					if _, _, _, err := normalizeTelegraf(batch, CoreWorkspace, connector, definition, time.Now().UTC()); err != nil {
						continue
					}
					rejected = frame
					return true
				}
			}
			return false
		})
		// SIGKILL deliberately exercises recovery without a graceful flush.
		cmd := agent.cmd
		agent.cmd = nil
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal("controlled collector crash failed")
		}
		if err := cmd.Wait(); err == nil {
			t.Fatal("controlled collector did not crash")
		}
		crashedAt := Stamp(time.Now().UTC())
		// Finish any already received HTTPS request before reading freshness.
		monitoringLoopAwait(t, ctx, "quiescent failed delivery", func() bool { return capture.inflight.Load() == 0 })
		afterOffline := freshness()
		if !bytes.Equal(Marshal(before), Marshal(afterOffline)) {
			t.Fatal("failed delivery advanced current host freshness")
		}
		wal := linuxCollectorWAL(t, spool)
		original := []byte(Str(rejected, "batch_json"))
		originals = append(originals, original)
		apiOffline.Store(false)
		storeOffline.Store(false)
		reconnectedAt := Stamp(time.Now().UTC())
		first := len(capture.frames())
		agent.start()
		monitoringLoopAwait(t, ctx, "exact original host metrics after native restart", func() bool {
			return linuxCollectorContains(original, capture.frames()[first:])
		})
		agent.stop()
		replayed := []int{}
		for _, frame := range capture.frames()[first:] {
			if Num(frame, "http_status") == 204 {
				replayed = append(replayed, int(Num(frame, "frame")))
			}
		}
		cycles = append(cycles, Object{"name": name, "before": before, "offline_after": afterOffline, "rejected_frame": rejected["frame"], "wal": wal, "crashed_at": crashedAt, "reconnected_at": reconnectedAt, "replay_frames": replayed})
	}
	duplicateBefore := freshness()
	for range 3 {
		monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(originals[0]), 0, token, 204)
	}
	duplicateAfter := freshness()
	if !bytes.Equal(Marshal(duplicateBefore), Marshal(duplicateAfter)) {
		t.Fatal("old duplicate replay fabricated current host freshness")
	}
	monitoringLoopEvidence(t, "replay", Object{"cycles": cycles, "duplicate_before": duplicateBefore, "duplicate_after": duplicateAfter, "duplicate_statuses": []int{204, 204, 204}})

	// Raw authenticated export preserves original sample clocks; query_range
	// resampling alone cannot prove that the original queued clocks survived.
	var exportedSamples []TelemetrySample
	var exportRaw []byte
	monitoringLoopAwait(t, ctx, "queryable original Linux outage samples", func() bool {
		selector := "{workspace_id=" + strconv.Quote(CoreWorkspace) + ",connector_id=" + strconv.Quote(Str(connector, "id")) + "}"
		query := url.Values{"match[]": {selector}}
		req, _ := http.NewRequestWithContext(ctx, "GET", vm.URL+"/api/v1/export?"+query.Encode(), nil)
		req.SetBasicAuth("noc", vm.Password)
		res, err := vm.Client.Do(req)
		if err != nil {
			return false
		}
		exportRaw, err = io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || len(exportRaw) > 4<<20 {
			return false
		}
		exportedSamples = nil
		decoder := json.NewDecoder(bytes.NewReader(exportRaw))
		for decoder.More() {
			var sample TelemetrySample
			if decoder.Decode(&sample) != nil || sample.Metric["workspace_id"] != CoreWorkspace || sample.Metric["connector_id"] != Str(connector, "id") || sample.Metric["asset_id"] != Str(asset, "id") || sample.Metric["site"] != "Linux lab" {
				return false
			}
			exportedSamples = append(exportedSamples, sample)
		}
		for _, raw := range originals {
			batch, err := parseTelegrafBatch(raw, 262144)
			if err != nil {
				return false
			}
			expected, _, _, err := normalizeTelegraf(batch, CoreWorkspace, connector, definition, time.Now().UTC())
			if err != nil || !linuxCollectorStored(expected, exportedSamples) {
				return false
			}
		}
		return true
	})
	verified := []string{}
	units := Object{}
	for _, measurement := range linuxCollectorRequired {
		metric := "telegraf_" + measurement.name + "_" + measurement.field
		result := call(operator, "GET", connectorPath+"/telemetry?metric="+metric, nil, 0, 200)
		if result["store_configured"] != true || result["series"] == nil {
			t.Fatal("scoped Linux host query unavailable")
		}
		verified = append(verified, metric)
		units[metric] = measurement.unit
	}
	monitoringLoopEvidence(t, "store_query", Object{"verified_metrics": verified, "verified_units": units, "exact_source_samples_present": true, "value_relative_tolerance": 1e-12, "value_absolute_tolerance": 1e-12, "export_sha256": HashToken(string(exportRaw)), "export_samples": len(exportedSamples)})
	domainFailure := linuxCollectorDomainFailure(t, ctx, u, server, vm, client, api.URL, ingress, Str(connector, "id"), token, definition, originals[0])
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(originals[0]), 0, "incorrect-lab-token", 401)
	var poisoned TelegrafBatch
	if json.Unmarshal(originals[0], &poisoned) != nil {
		t.Fatal("retained host frame could not be decoded")
	}
	poisoned.Metrics[0].Tags["workspace_id"] = LabWorkspace
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, poisoned, 0, token, 400)
	// Restrict the reviewer through the owner connection, then test the actual
	// application membership/site boundary using the existing SQL session.
	var database string
	if err := store.Pool.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
		t.Fatal("disposable runtime database binding unavailable")
	}
	ownerURL := *u
	ownerURL.Path = "/" + database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("disposable membership administrator unavailable")
	}
	_, err = owner.Exec(ctx, "UPDATE memberships SET sites='[\"Other site\"]'::jsonb WHERE user_id=$1 AND workspace_id=$2", secondary, CoreWorkspace)
	owner.Close(ctx)
	if err != nil {
		t.Fatal("disposable site restriction failed")
	}
	call(reviewer, "GET", connectorPath, nil, 0, 404)
	connector = call(operator, "GET", connectorPath, nil, 0, 200)
	connector = call(operator, "POST", connectorPath+"/rotate-credential", Object{}, Num(connector, "version"), 200)
	newToken := Str(connector, "credential_token")
	if newToken == "" || newToken == token {
		t.Fatal("collector credential did not rotate")
	}
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(originals[0]), 0, token, 401)
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(originals[0]), 0, newToken, 204)
	connector = call(operator, "GET", connectorPath, nil, 0, 200)
	call(operator, "POST", connectorPath+"/disable", Object{}, Num(connector, "version"), 200)
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(originals[0]), 0, newToken, 401)
	if capture.truncated.Load() {
		t.Fatal("Linux ingress evidence exceeded the capture budget")
	}
	monitoringLoopEvidence(t, "complete", Object{"production_ready": false, "full_g1_accepted": false, "post_store_domain_failure": domainFailure, "negative_statuses": Object{"wrong_token": 401, "reserved_workspace": 400, "site_scope": 404, "retired_token": 401, "new_token": 204, "disabled_token": 401}, "ingress_trace": capture.frames()})
}

var linuxCollectorRequired = []struct{ name, field, unit string }{
	{"cpu", "usage_idle", "percent"}, {"mem", "used_percent", "percent"}, {"disk", "used_percent", "percent"},
	{"diskio", "reads", "operations"}, {"net", "bytes_recv", "bytes"}, {"system", "uptime", "seconds"},
	{"internal_agent", "metrics_gathered", "metrics"},
}

type linuxCollectorCapture struct {
	mu        sync.Mutex
	trace     []Object
	inflight  atomic.Int64
	truncated atomic.Bool
}

func (c *linuxCollectorCapture) record(raw []byte, status int, phase string) {
	if status != 204 && status != 503 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.trace) >= 512 {
		c.truncated.Store(true)
		return
	}
	c.trace = append(c.trace, Object{"frame": len(c.trace) + 1, "batch_json": string(raw), "batch_json_sha256": HashToken(string(raw)), "batch_json_bytes": len(raw), "received_at": Stamp(time.Now().UTC()), "http_status": status, "phase": phase})
}
func (c *linuxCollectorCapture) frames() []Object {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Object(nil), c.trace...)
}
func linuxCollectorFields(frames []Object) bool {
	seen := map[string]bool{}
	for _, frame := range frames {
		if Num(frame, "http_status") != 204 {
			continue
		}
		var batch TelegrafBatch
		if json.Unmarshal([]byte(Str(frame, "batch_json")), &batch) != nil {
			return false
		}
		for _, metric := range batch.Metrics {
			for _, field := range linuxCollectorRequired {
				if metric.Name != field.name {
					continue
				}
				if value, numeric, err := numericTelegrafValue(metric.Fields[field.field]); numeric && err == nil && metric.Timestamp > 0 && value >= 0 && (field.unit != "percent" || value <= 100) {
					seen[field.name] = true
				}
			}
		}
	}
	return len(seen) == len(linuxCollectorRequired)
}
func linuxCollectorContains(raw []byte, frames []Object) bool {
	var batch TelegrafBatch
	if json.Unmarshal(raw, &batch) != nil || len(batch.Metrics) == 0 {
		return false
	}
	wanted, got := map[string]int{}, map[string]int{}
	for _, metric := range batch.Metrics {
		wanted[string(Marshal(metric))]++
	}
	for _, frame := range frames {
		if Num(frame, "http_status") != 204 || json.Unmarshal([]byte(Str(frame, "batch_json")), &batch) != nil {
			continue
		}
		for _, metric := range batch.Metrics {
			got[string(Marshal(metric))]++
		}
	}
	for key, count := range wanted {
		if got[key] < count {
			return false
		}
	}
	return true
}
func linuxCollectorWAL(t *testing.T, root string) Object {
	t.Helper()
	files := map[string]string{}
	var size int64
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || len(files) >= 10000 || size+info.Size() > 32<<20 {
			return fmt.Errorf("unsafe or over-budget temporary WAL")
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		files[relative] = fmt.Sprintf("%x", sha256.Sum256(content))
		size += info.Size()
		return nil
	}); err != nil || size == 0 || len(files) == 0 {
		t.Fatal("nonempty bounded native WAL unavailable after collector crash")
	}
	return Object{"files": len(files), "bytes": size, "sha256": HashToken(string(Marshal(files)))}
}
func linuxCollectorStored(expected, stored []TelemetrySample) bool {
	key := func(labels map[string]string, clock int64) string {
		return string(Marshal(labels)) + ":" + strconv.FormatInt(clock, 10)
	}
	points := map[string][]float64{}
	for _, sample := range stored {
		if len(sample.Values) != len(sample.Timestamps) {
			return false
		}
		for i, value := range sample.Values {
			points[key(sample.Metric, sample.Timestamps[i])] = append(points[key(sample.Metric, sample.Timestamps[i])], value)
		}
	}
	for _, sample := range expected {
		if len(sample.Values) != len(sample.Timestamps) || len(sample.Values) == 0 {
			return false
		}
		for i, value := range sample.Values {
			matched := false
			for _, storedValue := range points[key(sample.Metric, sample.Timestamps[i])] {
				// VM's decimal representation can round a float. Identities and
				// millisecond source clocks remain exact; numeric error is bounded.
				matched = matched || (!math.IsNaN(storedValue) && !math.IsInf(storedValue, 0) && math.Abs(storedValue-value) <= math.Max(1e-12, math.Abs(value)*1e-12))
			}
			if !matched {
				return false
			}
		}
	}
	return len(expected) > 0
}
