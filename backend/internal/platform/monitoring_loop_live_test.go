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
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
)

const monitoringLoopTest = "TestMonitoringLoopLiveInstalledComponents"
const monitoringLoopRuntimeProfileSQL = "SELECT current_setting('server_version_num')::integer,(SELECT max(version) FROM schema_migrations)"

// Deliberately opt-in: this creates/drops ONLY a random database and runtime
// role on an explicitly disposable, loopback PostgreSQL administrator endpoint.
// A real VictoriaMetrics store and Telegraf are required. Probe, gateway and
// local SQL identities are controlled lab fixtures, never production acceptance.
func TestMonitoringLoopLiveInstalledComponents(t *testing.T) {
	if os.Getenv("NOC_TEST_MONITORING_LOOP") != "disposable-lab" {
		t.Skip("explicit disposable-lab opt-in absent; live monitoring loop unqualified")
	}
	if !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_RUN_ID")) || !inventoryHash.MatchString(os.Getenv("NOC_MONITORING_LOOP_SOURCE_SHA256")) {
		t.Fatal("current qualification runner identity/source manifest required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	u, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	vmURL := os.Getenv("NOC_TEST_MONITORING_TELEMETRY_URL")
	vmOrigin, err := monitoringLoopOrigin(vmURL)
	if err != nil {
		t.Fatal("dedicated loopback VictoriaMetrics HTTP origin required")
	}
	vm, err := NewVictoriaMetrics(vmURL, os.Getenv("NOC_TEST_MONITORING_TELEMETRY_PASSWORD"), []string{vmOrigin.Hostname()}, true)
	if err != nil || vm == nil {
		t.Fatal("dedicated authenticated VictoriaMetrics settings required")
	}
	defer vm.Client.CloseIdleConnections()
	// Check declared component identity through the actual endpoint; this is
	// installed-path evidence, not independent provenance verification.
	req, _ := http.NewRequestWithContext(ctx, "GET", vm.URL+"/metrics", nil)
	req.SetBasicAuth("noc", vm.Password)
	res, err := vm.Client.Do(req)
	if err != nil {
		t.Fatal("dedicated VictoriaMetrics transport unavailable")
	}
	metrics, readErr := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	res.Body.Close()
	if readErr != nil || res.StatusCode != 200 || !bytes.Contains(metrics, []byte("vm_app_version{")) || !bytes.Contains(metrics, []byte("victoria-metrics")) {
		t.Fatal("dedicated endpoint did not identify VictoriaMetrics")
	}
	executable := os.Getenv("NOC_TEST_TELEGRAF")
	if executable == "" {
		executable = "/usr/bin/telegraf"
	}
	version, err := exec.CommandContext(ctx, executable, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "Telegraf 1.40.3 ") {
		t.Fatal("this scenario requires the reviewed Telegraf 1.40.3 executable")
	}

	executableFile, err := os.Open(executable)
	if err != nil {
		t.Fatal("reviewed agent binary unavailable")
	}
	agentDigest := sha256.New()
	_, hashErr := io.Copy(agentDigest, executableFile)
	executableFile.Close()
	if hashErr != nil {
		t.Fatal("reviewed agent binary could not be hashed")
	}
	monitoringLoopEvidence(t, "prerequisites", Object{"telegraf": strings.TrimSpace(string(version)), "telegraf_sha256": fmt.Sprintf("%x", agentDigest.Sum(nil)), "store_metrics_sha256": fmt.Sprintf("%x", sha256.Sum256(metrics)), "store": "actual authenticated VictoriaMetrics HTTP endpoint", "profile": "disposable controlled-component lab"})

	store, secondary := monitoringLoopDatabase(t, ctx, dsn, u)
	auth := NewAuth(store)
	// Prevent unrelated ambient installation settings from selecting a store.
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal("lab API initialization failed")
	}
	server.Telemetry = vm
	var capture monitoringLoopCapture
	api := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/telegraf") {
			server.ServeHTTP(w, r)
			return
		}
		raw, e := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
		r.Body.Close()
		if e != nil || len(raw) > 1<<20 {
			http.Error(w, "lab capture budget exceeded", 413)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		status := &monitoringLoopWriter{ResponseWriter: w}
		server.ServeHTTP(status, r)
		capture.record(raw, status.code)
	}))
	api.StartTLS()
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 15 * time.Second
	defer client.CloseIdleConnections()
	operator := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, secondary)
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, expected int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", expected)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	connector := call(operator, "POST", base+"/connectors", Object{"name": "Controlled lab probe", "kind": "telegraf", "site": "Loop lab"}, 0, 201)
	token := Str(connector, "credential_token")
	if token == "" {
		t.Fatal("API did not issue collector credential")
	}
	connectorPath := base + "/connectors/" + Str(connector, "id")
	asset := call(operator, "POST", base+"/assets", Object{"name": "Controlled HTTP endpoint", "source_id": "lab:monitoring:probe", "connector_id": Str(connector, "id"), "site": "Loop lab", "type": "service_probe"}, 0, 201)
	var probeStatus atomic.Int64
	probeStatus.Store(200)
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(probeStatus.Load()))
		_, _ = io.WriteString(w, "controlled monitoring-loop probe\n")
	}))
	defer probe.Close()
	connector = call(operator, "POST", connectorPath+"/collector-propose", Object{"template": "probe_http", "asset_id": Str(asset, "id"), "settings_json": string(Marshal(Object{"url": probe.URL})), "max_age_seconds": "3600", "reason": "Controlled component acceptance only; no estate support claim"}, Num(connector, "version"), 200)
	call(operator, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 403)
	connector = call(reviewer, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 200)

	// Start the real agent from the API export. Test-only cadence and CA path
	// are the only modifications; approved revision tags/output are preserved.
	config := Str(call(operator, "GET", connectorPath+"/collector-config", nil, 0, 200), "config")
	exportedConfigHash := HashToken(config)
	dir := t.TempDir()
	ca := filepath.Join(dir, "lab-api-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600); err != nil {
		t.Fatal("lab CA write failed")
	}
	if strings.Count(config, "interval = \"60s\"") != 1 || strings.Count(config, "flush_interval = \"10s\"") != 1 || strings.Count(config, "  data_format = \"json\"") != 1 {
		t.Fatal("export format changed; review test-only substitutions")
	}
	config = strings.Replace(config, "interval = \"60s\"", "interval = \"2s\"", 1)
	config = strings.Replace(config, "flush_interval = \"10s\"", "flush_interval = \"1s\"", 1)
	config = strings.Replace(config, "  data_format = \"json\"", "  tls_ca = "+strconv.Quote(ca)+"\n  insecure_skip_verify = false\n  data_format = \"json\"", 1)
	confPath := filepath.Join(dir, "telegraf.conf")
	if err := os.WriteFile(confPath, []byte(config), 0600); err != nil {
		t.Fatal("lab collector export write failed")
	}
	agent := monitoringLoopAgent{t: t, ctx: ctx, executable: executable, config: confPath, token: token}
	defer agent.stop()
	agent.start()
	monitoringLoopAwait(t, ctx, "actual healthy Telegraf batch", func() bool { return capture.probe(200) != nil })
	agent.stop()
	healthyRaw := capture.probe(200)
	rule := monitoringLoopProbeRule(t, healthyRaw)
	connector = call(operator, "GET", connectorPath, nil, 0, 200)
	proposal := Object{"rules_json": string(Marshal([]MetricConditionRule{rule})), "collector_definition_hash": Str(monitoringProfile(connector, "collector_config"), "definition_hash"), "reason": "Controlled HTTP 503 above 500; recovery at or below 299", "qualification_evidence": "Exact identity taken from actual healthy Telegraf batch; 2s interval, 4s sampled windows; lab fixtures only"}
	connector = call(operator, "POST", connectorPath+"/condition-propose", proposal, Num(connector, "version"), 200)
	approval := Object{"definition_hash": Str(monitoringProfile(connector, "condition_candidate"), "definition_hash")}
	call(operator, "POST", connectorPath+"/condition-approve", approval, Num(connector, "version"), 403)
	connector = call(reviewer, "POST", connectorPath+"/condition-approve", approval, Num(connector, "version"), 200)
	monitoringLoopEvidence(t, "enrollment", Object{"connector_id": Str(connector, "id"), "asset_id": Str(asset, "id"), "collector": monitoringProfile(connector, "collector_config"), "policy": monitoringProfile(connector, "condition_policy"), "rule": rule, "tls": "trusted ephemeral lab certificate; verification enabled", "test_overrides": Object{"interval_seconds": 2, "flush_seconds": 1, "ca_path": "ephemeral lab CA"}, "configuration_sha256": HashToken(config), "exported_configuration_sha256": exportedConfigHash, "baseline_batch_sha256": HashToken(string(healthyRaw))})

	// Configure duty and routes through actual API review, with no external
	// gateway or real recipient addresses. Callback keys exist only in this test.
	now := time.Now().UTC()
	for _, kind := range []string{"oncall_schedules", "notification_routes"} {
		body := Object{"name": "Controlled lab " + kind, "site": "Loop lab", "starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(time.Hour)), "reason": "Disposable gateway/SQL identities only"}
		if kind == "oncall_schedules" {
			body["primary_id"], body["secondary_id"] = BootstrapUser, secondary
		} else {
			body["primary_route"], body["fallback_route"], body["ack_timeout_seconds"] = "lab.primary", "lab.fallback", "300"
		}
		row := call(operator, "POST", base+"/"+kind, body, 0, 201)
		call(reviewer, "POST", base+"/"+kind+"/"+Str(row, "id")+"/approve", Object{}, Num(row, "version"), 200)
	}
	gatewayToken, callbackToken := Token(), Token()
	t.Setenv("NOC_PAGING_CALLBACK_TOKEN", callbackToken)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	var gatewayCapture monitoringLoopCapture
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+gatewayToken {
			w.WriteHeader(401)
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 65537))
		var notice Object
		if len(raw) > 65536 || json.Unmarshal(raw, &notice) != nil || r.Header.Get("Idempotency-Key") != Str(notice, "notification_id") || Str(notice, "route_ref") != "lab.primary" {
			w.WriteHeader(400)
			return
		}
		gatewayCapture.record(raw, 202)
		w.WriteHeader(202) // Transport acceptance only; callbacks are separate.
	}))
	defer gateway.Close()
	pager, err := NewWebhookPager(gateway.URL, gatewayToken, []string{"127.0.0.1"}, false)
	if err != nil {
		t.Fatal("lab pager initialization failed")
	}
	pager.Client = gateway.Client()
	pager.Client.Timeout = 5 * time.Second
	defer pager.Client.CloseIdleConnections()
	workerCtx, stopWorkers := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workerErrors := make(chan error, 16)
	onError := func(e error) {
		select {
		case workerErrors <- e:
		default:
		}
	}
	workers.Add(2)
	go func() { defer workers.Done(); store.Worker(workerCtx, onError) }()
	go func() { defer workers.Done(); store.PagingWorker(workerCtx, pager, onError) }()
	defer func() { stopWorkers(); workers.Wait() }()

	probeStatus.Store(503)
	agent.start()
	var alert Object
	monitoringLoopAwait(t, ctx, "one numeric fault occurrence", func() bool {
		rows := monitoringLoopRows(t, ctx, store, "alerts")
		if len(rows) != 1 {
			return false
		}
		alert = rows[0]
		return Str(alert, "origin") == "metric_condition" && Str(alert, "state") == "firing"
	})
	var notice Object
	monitoringLoopAwait(t, ctx, "real HTTPS gateway acceptance", func() bool {
		rows := monitoringLoopRows(t, ctx, store, "notifications")
		if len(rows) != 1 {
			return false
		}
		notice = rows[0]
		return Str(notice, "state") == "gateway_accepted" && gatewayCapture.count() == 1
	})
	agent.stop()
	if Str(notice, "delivery_state") == "delivered" || Str(notice, "ack_state") == "acknowledged" {
		t.Fatal("gateway acceptance falsely established delivery/engagement")
	}
	deadline := Str(notice, "ack_deadline_at")
	monitoringLoopEvidence(t, "fault_and_acceptance", Object{"alert": alert, "notification": notice, "gateway_requests": gatewayCapture.count()})

	// Replay precisely the agent's serialized batch after it has stopped.
	// The real store may repeat writes; operational freshness must not advance.
	before := call(operator, "GET", connectorPath, nil, 0, 200)
	replay := capture.probe(503)
	if replay == nil {
		t.Fatal("no actual serialized failure batch retained")
	}

	replayBatch, decodeErr := parseTelegrafBatch(replay, 262144)
	if decodeErr != nil {
		t.Fatal("actual replay frame could not be parsed")
	}
	replaySamples, _, _, normalizeErr := normalizeTelegraf(replayBatch, CoreWorkspace, before, monitoringProfile(before, "collector_config"), time.Now().UTC())
	if normalizeErr != nil {
		t.Fatal("actual replay frame no longer passes normalization")
	}
	quotaBefore, quotaErr := monitoringLoopQuota(ctx, store, Str(connector, "id"))
	if quotaErr != nil {
		t.Fatal("retained replay accounting unavailable")
	}
	previousQuota := quotaBefore
	replayReservations := []Object{}
	framesBefore := capture.count()
	for range 3 {
		monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/ingest/"+Str(connector, "id")+"/telegraf", json.RawMessage(replay), 0, token, 204)

		nextQuota, err := monitoringLoopQuota(ctx, store, Str(connector, "id"))
		if err != nil || !monitoringLoopQuotaDebit(previousQuota, nextQuota, server.TelemetryCapacity, len(replaySamples), len(replay)) {
			t.Fatal("actual replay attempt lost exact durable debit or changed series identity")
		}
		replayReservations = append(replayReservations, nextQuota)
		previousQuota = nextQuota
	}
	after := call(operator, "GET", connectorPath, nil, 0, 200)
	for _, key := range []string{"last_seen", "last_sample_at"} {
		if Str(before, key) != Str(after, key) {
			t.Fatal("replay advanced operational freshness")
		}
	}
	if !bytes.Equal(Marshal(monitoringProfile(before, "condition_states")), Marshal(monitoringProfile(after, "condition_states"))) || len(monitoringLoopRows(t, ctx, store, "alerts")) != 1 || len(monitoringLoopRows(t, ctx, store, "notifications")) != 1 || gatewayCapture.count() != 1 {
		t.Fatal("replay changed detector evidence or duplicated fault/page")
	}
	monitoringLoopEvidence(t, "replay", Object{"serialized_batch_hash": HashToken(string(replay)), "repeats": 3, "before_sample_at": Str(before, "last_sample_at"), "after_sample_at": Str(after, "last_sample_at"), "occurrences": 1, "notifications": 1, "before_heartbeat_at": Str(before, "last_seen"), "after_heartbeat_at": Str(after, "last_seen"), "before_detector_sha256": HashToken(string(Marshal(before["condition_states"]))), "after_detector_sha256": HashToken(string(Marshal(after["condition_states"]))), "frames_before": framesBefore, "frames_after": capture.count(), "admission": Object{"policy": server.TelemetryCapacity, "policy_sha256": server.TelemetryCapacity.hash(), "sample_cost": len(replaySamples), "byte_cost": len(replay), "before": quotaBefore, "reservations": replayReservations}})

	callback := pagingCallback{CallbackID: "lab-delivery-" + ID(), Workspace: CoreWorkspace, Notification: Str(notice, "id"), State: "delivered", StateVersion: 1, OccurredAt: time.Now().UTC()}
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/callbacks/primary", callback, 0, "incorrect-lab-token", 401)
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/callbacks/primary", callback, 0, callbackToken, 200)
	delivered := call(operator, "GET", base+"/notifications/"+Str(notice, "id"), nil, 0, 200)
	if Str(delivered, "delivery_state") != "delivered" || Str(delivered, "ack_state") == "acknowledged" || Str(delivered, "ack_deadline_at") != deadline {
		t.Fatal("delivery falsely acknowledged or reset deadline")
	}
	callback.CallbackID, callback.State, callback.Recipient = "lab-ack-"+ID(), "acknowledged", BootstrapUser
	callback.OccurredAt = time.Now().UTC()
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/callbacks/primary", callback, 0, callbackToken, 200)
	engaged := call(operator, "GET", base+"/notifications/"+Str(notice, "id"), nil, 0, 200)
	if Str(engaged, "ack_state") != "acknowledged" || Str(engaged, "ack_deadline_at") != deadline {
		t.Fatal("acknowledgement absent or deadline moved")
	}
	monitoringLoopEvidence(t, "delivery_and_engagement", Object{"delivered": delivered, "acknowledged": engaged, "recipient_scope": "SQL fixture identity; no independent human or external delivery"})

	alert = call(operator, "GET", base+"/alerts/"+Str(alert, "id"), nil, 0, 200)
	alert = call(operator, "POST", base+"/alerts/"+Str(alert, "id")+"/acknowledge", Object{}, Num(alert, "version"), 200)
	if alert["acknowledged"] != true || responseOwnerID(alert) != BootstrapUser || Str(alert, "state") != "firing" {
		t.Fatal("console acknowledgement confused ownership/recovery")
	}
	incident := call(operator, "POST", base+"/incidents", Object{"summary": "Controlled lab HTTP failure", "priority": "P1", "alert_id": Str(alert, "id")}, 0, 201)
	incidentPath := base + "/incidents/" + Str(incident, "id")
	for _, state := range []string{"investigating", "monitoring"} {
		incident = call(operator, "POST", incidentPath+"/transition", Object{"state": state}, Num(incident, "version"), 200)
	}
	probeStatus.Store(200)
	agent.start()
	monitoringLoopAwait(t, ctx, "sampled numeric recovery", func() bool {
		rows := monitoringLoopRows(t, ctx, store, "alerts")
		if len(rows) != 1 {
			return false
		}
		alert = rows[0]
		return Str(alert, "state") == "recovered" && Str(alert, "recovery_reason") == "approved_numeric_clear"
	})
	agent.stop()
	if Num(alert, "state_version") != 2 || Num(monitoringProfile(alert, "recovery_evidence"), "value") != 200 {
		t.Fatal("numeric recovery lost occurrence/value evidence")
	}
	incident = call(operator, "GET", incidentPath, nil, 0, 200)
	if Str(incident, "state") != "monitoring" || Str(incident, "restoration_evidence") != "" {
		t.Fatal("numeric clear automatically established incident restoration")
	}
	beforeAssessment := Clone(incident)
	// An independent HTTP client observes the controlled endpoint, separate
	// from the collector signal. This still does not validate a real service.
	probeRequest, _ := http.NewRequestWithContext(ctx, "GET", probe.URL, nil)
	probeClient := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
	defer probeClient.CloseIdleConnections()
	probeResult, err := probeClient.Do(probeRequest)
	if err != nil {
		t.Fatal("independent controlled probe unavailable")
	}
	probeBody, probeErr := io.ReadAll(io.LimitReader(probeResult.Body, 1024))
	probeResult.Body.Close()
	if probeErr != nil || probeResult.StatusCode != 200 || string(probeBody) != "controlled monitoring-loop probe\n" {
		t.Fatal("independent controlled recovery probe failed")
	}
	observedAt := Stamp(time.Now().UTC())
	assessment := "Controlled lab assessment only: separate HTTP client returned 200 with expected body at " + observedAt + "; numeric clear retained on alert " + Str(alert, "id") + ". No real service or independent human acceptance."
	call(operator, "POST", incidentPath+"/transition", Object{"state": "resolved"}, Num(incident, "version"), 400)
	for _, state := range []string{"resolved", "closed"} {
		incident = call(operator, "POST", incidentPath+"/transition", Object{"state": state, "evidence": assessment}, Num(incident, "version"), 200)
	}
	retained := call(operator, "GET", incidentPath, nil, 0, 200)
	if Str(retained, "restoration_evidence") != assessment || Str(retained, "resolution_summary") != assessment || Str(retained, "state") != "closed" {
		t.Fatal("recovery/closure assessment not retained")
	}
	monitoringLoopEvidence(t, "recovery_and_closure", Object{"alert": alert, "incident": retained, "independent_controlled_observation_at": observedAt, "body_hash": HashToken(string(probeBody)), "before_assessment": beforeAssessment, "evidence_free_resolution_status": 400, "recovery_batch_sha256": HashToken(string(capture.probe(200)))})

	// A 204 import alone is not evidence of queryable persistence. The normal
	// operator API uses a 60s step, which can omit this short controlled fault.
	// Verify both values with a 1s real-store query and the same scope validator;
	// also exercise the unchanged operator endpoint separately.
	var telemetry Object
	var stored json.RawMessage
	monitoringLoopAwait(t, ctx, "queryable real-store failure and recovery samples", func() bool {
		end := time.Now().UTC()
		start := end.Add(-5 * time.Minute)
		metric := "telegraf_http_response_http_response_code"
		scope := map[string]string{"workspace_id": CoreWorkspace, "connector_id": Str(connector, "id"), "asset_id": Str(asset, "id"), "site": "Loop lab"}

		labels := []string{"workspace_id=" + strconv.Quote(CoreWorkspace), "connector_id=" + strconv.Quote(Str(connector, "id")), "asset_id=" + strconv.Quote(Str(asset, "id")), "site=\"Loop lab\""}
		tagKeys := []string{}
		for key := range rule.IdentityTags {
			tagKeys = append(tagKeys, key)
		}
		sort.Strings(tagKeys)
		for _, key := range tagKeys {
			labels = append(labels, key+"="+strconv.Quote(rule.IdentityTags[key]))
		}
		selector := metric + "{" + strings.Join(labels, ",") + "}"

		data, err := vm.Query(ctx, selector, start, end, 1)
		if err != nil {
			return false
		}
		stored, err = collectorQueryEvidence(data, metric, scope, start, end, 1)
		return err == nil && monitoringLoopStoredValues(Object{"series": stored}, Str(connector, "id"), Str(asset, "id"), rule.IdentityTags)
	})
	telemetry = call(operator, "GET", connectorPath+"/telemetry?metric=telegraf_http_response_http_response_code", nil, 0, 200)
	if telemetry["store_configured"] != true || telemetry["series"] == nil {
		t.Fatal("scoped operator telemetry unavailable")
	}
	monitoringLoopEvidence(t, "store_query", Object{"operator_telemetry": telemetry, "validated_store_series": stored, "test_query_step_seconds": 1})
	stopWorkers()
	workers.Wait()
	select {
	case <-workerErrors:
		t.Fatal("actual worker loop reported an error; inspect lab prerequisites")
	default:
	}
	if capture.failures() != 0 || len(monitoringLoopRows(t, ctx, store, "alerts")) != 1 || len(monitoringLoopRows(t, ctx, store, "notifications")) != 1 || gatewayCapture.count() != 1 {
		t.Fatal("unexpected ingest rejection or extra fault/page")
	}
	var firing, recovered, callbacks, transitions int
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.sql.QueryRow(ctx, `SELECT count(*) FILTER(WHERE action='condition.firing'),count(*) FILTER(WHERE action='condition.recovered'),count(*) FILTER(WHERE action='notification.callback'),count(*) FILTER(WHERE action='incidents.transition') FROM audit_records WHERE workspace_id=$1`, CoreWorkspace).Scan(&firing, &recovered, &callbacks, &transitions)
	}); err != nil || firing != 1 || recovered != 1 || callbacks != 2 || transitions != 4 {
		t.Fatal("durable audit does not match controlled workflow")
	}
	monitoringLoopEvidence(t, "complete", Object{"production_ready": false, "full_g1_accepted": false, "scope": "actual component transport with controlled probe/gateway/local identities; in-process API and workers", "audit_counts": Object{"firing": firing, "recovered": recovered, "callbacks": callbacks, "incident_transitions": transitions}, "ingress_trace": capture.frames()})
}

func monitoringLoopEvidence(t *testing.T, stage string, detail Object) {
	t.Helper()

	record, err := monitoringLoopStageRecord(os.Getenv("NOC_MONITORING_LOOP_RUN_ID"), os.Getenv("NOC_MONITORING_LOOP_SOURCE_SHA256"), stage, detail, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	t.Log("NOC_MONITORING_LOOP_EVIDENCE " + string(Marshal(record)))
}

func monitoringLoopOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() || u.Port() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("explicit literal-loopback HTTP origin required")
	}
	return u, nil
}

func monitoringLoopAdmin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() || u.Port() == "" || u.Path != "/noc_acceptance_lab" || u.Fragment != "" {
		return nil, fmt.Errorf("explicit literal-loopback PostgreSQL URI with database noc_acceptance_lab required")
	}
	// A small allowlist prevents libpq connection/runtime overrides from
	// targeting another database, host, role or session configuration.
	for key := range u.Query() {
		if key != "sslmode" && key != "connect_timeout" {
			return nil, fmt.Errorf("unsupported lab administrator URI override")
		}
	}
	cfg, e := pgx.ParseConfig(raw)
	if e != nil || cfg.Database != "noc_acceptance_lab" || cfg.Host != u.Hostname() || cfg.User == "" {
		return nil, fmt.Errorf("lab administrator binding does not match")
	}
	return u, nil
}

func monitoringLoopDatabase(t *testing.T, ctx context.Context, dsn string, origin *url.URL) (*Store, string) {
	return disposableMonitoringDatabase(t, ctx, dsn, origin, true)
}

// Console qualification shares the same scoped database setup without emitting
// monitoring-loop stages. Installed collector scenarios always require stages
// bound to their externally supplied run identity and source manifest.
func disposableMonitoringDatabase(t *testing.T, ctx context.Context, dsn string, origin *url.URL, emitEvidence bool) (*Store, string) {
	t.Helper()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("dedicated lab administrator unavailable")
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	name, role := "noc_loop_"+Token()[:12], "noc_loop_runtime_"+Token()[:12]
	dbID, roleID := pgx.Identifier{name}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+dbID); err != nil {
		t.Fatal("disposable monitoring database creation failed")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+dbID+" WITH (FORCE)"); err != nil {
			t.Error("disposable monitoring database cleanup failed")
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+roleID); err != nil {
			t.Error("disposable monitoring role cleanup failed")
		}
	})
	u := *origin
	u.Path, u.RawPath = "/"+name, ""
	cfg, err := pgx.ParseConfig(u.String())
	if err != nil || cfg.Database != name || cfg.Host != origin.Hostname() {
		t.Fatal("disposable migration binding does not match")
	}
	password := Token()
	if err := Migrate(ctx, u.String(), role, password); err != nil {
		t.Fatal("disposable monitoring migrations failed")
	}
	owner, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal("disposable monitoring database owner unavailable")
	}
	defer owner.Close(context.Background())
	var actual string
	if err := owner.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != name {
		t.Fatal("disposable seed binding does not match")
	}
	secondary := ID()
	for _, person := range []struct{ id, name string }{{BootstrapUser, "Lab requester"}, {secondary, "Lab reviewer"}} {
		// Keep the UUID and text parameters separate: pgx's prepared statement
		// cannot infer one placeholder as both the uuid ID and a text identity.
		if _, err := owner.Exec(ctx, `INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,$3,'local',$2)`, person.id, person.id, person.name); err != nil {
			t.Fatal("lab identity seed failed")
		}
	}
	if _, err := owner.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'Disposable monitoring loop')`, CoreWorkspace); err != nil {
		t.Fatal("lab workspace seed failed")
	}
	if _, err := owner.Exec(ctx, `INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$3,'admin'),($2,$3,'lead')`, BootstrapUser, secondary, CoreWorkspace); err != nil {
		t.Fatal("lab membership seed failed")
	}
	u.User = url.UserPassword(role, password)
	runtime, err := pgx.ParseConfig(u.String())
	if err != nil || runtime.Database != name || runtime.User != role || runtime.Host != origin.Hostname() {
		t.Fatal("non-owner runtime binding does not match")
	}
	store, err := Open(ctx, Config{DatabaseURL: u.String()})
	if err != nil {
		t.Fatal("non-owner monitoring runtime unavailable")
	}
	t.Cleanup(store.Pool.Close)
	profile, err := store.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal("runtime profile snapshot unavailable")
	}
	defer profile.Rollback(context.Background())
	var versionNumber, schemaVersion int
	if err := profile.QueryRow(ctx, monitoringLoopRuntimeProfileSQL).Scan(&versionNumber, &schemaVersion); err != nil || versionNumber < 170000 || versionNumber >= 180000 || schemaVersion != dbschema.Current {
		t.Fatal("declared PostgreSQL 17/current schema profile does not match installed components")
	}
	var schemaVersions []int
	if err := profile.QueryRow(ctx, dbschema.CurrentVersionsSQL).Scan(&schemaVersions); err != nil {
		t.Fatal("runtime migration ledger unavailable")
	}
	if err := dbschema.ValidateCurrentVersions(schemaVersions); err != nil {
		t.Fatal("runtime migration ledger incomplete or unsupported")
	}
	var super, bypass, owns bool
	if err := profile.QueryRow(ctx, `SELECT r.rolsuper,r.rolbypassrls,d.datdba=r.oid FROM pg_roles r JOIN pg_database d ON d.datname=current_database() WHERE r.rolname=current_user`).Scan(&super, &bypass, &owns); err != nil || super || bypass || owns {
		t.Fatal("runtime must be non-owner, non-superuser and subject to RLS")
	}
	if emitEvidence {
		monitoringLoopEvidence(t, "database", Object{"database": name, "runtime_role": role, "non_owner": true, "superuser": false, "bypass_rls": false, "identity_scope": "separate fixture identities; no IdP qualification", "server_version_num": versionNumber, "schema_version": schemaVersion, "schema_versions": schemaVersions, "requester_id": BootstrapUser, "reviewer_id": secondary})
	}
	return store, secondary
}

type monitoringLoopActor struct {
	cookie *http.Cookie
	csrf   string
}

func monitoringLoopSession(t *testing.T, ctx context.Context, auth *Auth, id string) monitoringLoopActor {
	t.Helper()
	token, session, err := auth.CreateSession(ctx, User{ID: id})
	if err != nil {
		t.Fatal("lab SQL session creation failed")
	}
	return monitoringLoopActor{&http.Cookie{Name: "noc_session", Value: token}, session.CSRF}
}
func monitoringLoopCall(t *testing.T, ctx context.Context, client *http.Client, origin string, actor monitoringLoopActor, method, path string, body any, version int64, bearer string, expected int) Object {
	t.Helper()
	raw := Marshal(body)
	if serialized, ok := body.(json.RawMessage); ok {
		// Retries must send the original wire bytes. json.Marshal compacts a
		// RawMessage, changing the charged byte cost and evidence fingerprint.
		raw = serialized
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal("lab request construction failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if actor.cookie != nil {
		req.AddCookie(actor.cookie)
		req.Header.Set("X-CSRF-Token", actor.csrf)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if version > 0 {
		req.Header.Set("If-Match", fmt.Sprint(version))
	}
	if method == "POST" && actor.cookie != nil {
		req.Header.Set("Idempotency-Key", ID())
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal("actual lab HTTPS request failed")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 {
		t.Fatal("lab response over budget")
	}
	if res.StatusCode != expected {
		var problem Object
		_ = json.Unmarshal(data, &problem)
		if Str(problem, "code") == "invalid_samples" {
			// Normalizer messages are fixed strings and contain no endpoint data.
			t.Logf("NOC_LAB_SAMPLE_FAILURE %s", Str(problem, "message"))
		}
		t.Fatalf("%s %s: expected %d, received %d (%s)", method, strings.Split(path, "?")[0], expected, res.StatusCode, Str(problem, "code"))
	}
	if expected == 204 || len(data) == 0 {
		return Object{}
	}
	var result Object
	if json.Unmarshal(data, &result) != nil {
		t.Fatal("lab response was not an object")
	}
	return result
}

func monitoringLoopRows(t *testing.T, ctx context.Context, store *Store, table string) []Object {
	t.Helper()
	var rows []Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { var e error; rows, e = tx.All(ctx, table); return e }); err != nil {
		t.Fatal("live operational read failed")
	}
	return rows
}
func monitoringLoopAwait(t *testing.T, ctx context.Context, label string, ready func() bool) {
	t.Helper()
	timer := time.NewTimer(40 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		if ready() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("monitoring scenario deadline reached: " + label)
		case <-timer.C:
			t.Fatal("monitoring stage timed out: " + label)
		case <-tick.C:
		}
	}
}

type monitoringLoopWriter struct {
	http.ResponseWriter
	code int
}

func (w *monitoringLoopWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *monitoringLoopWriter) Write(raw []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(raw)
}

type monitoringLoopCapture struct {
	mu       sync.Mutex
	raw      [][]byte
	rejected int
	received []time.Time
	statuses []int
}

func (c *monitoringLoopCapture) record(raw []byte, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if status < 200 || status > 299 {
		c.rejected++
		return
	}
	if len(c.raw) >= 512 {
		c.rejected++
		return
	}
	c.raw = append(c.raw, append([]byte(nil), raw...))
	c.received = append(c.received, time.Now().UTC())
	c.statuses = append(c.statuses, status)
}

func (c *monitoringLoopCapture) frames() []Object {
	c.mu.Lock()
	defer c.mu.Unlock()
	frames := make([]Object, len(c.raw))
	for i, raw := range c.raw {
		frames[i] = Object{"frame": i + 1, "batch_json": string(raw), "batch_json_sha256": HashToken(string(raw)), "batch_json_bytes": len(raw), "received_at": Stamp(c.received[i]), "http_status": c.statuses[i]}
	}
	return frames
}
func (c *monitoringLoopCapture) count() int    { c.mu.Lock(); defer c.mu.Unlock(); return len(c.raw) }
func (c *monitoringLoopCapture) failures() int { c.mu.Lock(); defer c.mu.Unlock(); return c.rejected }
func (c *monitoringLoopCapture) probe(code int) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.raw) - 1; i >= 0; i-- {
		var batch TelegrafBatch
		if json.Unmarshal(c.raw[i], &batch) != nil {
			continue
		}
		for _, metric := range batch.Metrics {
			if metric.Name == "http_response" && string(metric.Fields["http_response_code"]) == strconv.Itoa(code) {
				return append([]byte(nil), c.raw[i]...)
			}
		}
	}
	return nil
}
func monitoringLoopProbeRule(t *testing.T, raw []byte) MetricConditionRule {
	t.Helper()
	var batch TelegrafBatch
	if json.Unmarshal(raw, &batch) != nil {
		t.Fatal("actual Telegraf batch could not be decoded")
	}
	for _, metric := range batch.Metrics {
		if metric.Name != "http_response" {
			continue
		}
		if string(metric.Fields["http_response_code"]) != "200" {
			t.Fatal("reviewed probe field missing")
		}
		tags := map[string]string{}
		for k, v := range metric.Tags {
			if conditionIdentityTag(k) {
				tags[k] = v
			} else if k != "noc_config_revision" && k != "result" && k != "status_code" {
				t.Fatal("actual probe emits an unsupported identity tag; review compatibility")
			}
		}
		return MetricConditionRule{Key: "controlled_http", Name: "Controlled HTTP server failure", Measurement: "http_response", Field: "http_response_code", IdentityTags: tags, Unit: "HTTP status code", Direction: "above", FireThreshold: 500, ClearThreshold: 299, FireSeconds: 4, RecoverySeconds: 4, MaxAgeSeconds: 60, Severity: "critical"}
	}
	t.Fatal("actual HTTP probe measurement absent")
	return MetricConditionRule{}
}

type monitoringLoopAgent struct {
	t                         *testing.T
	ctx                       context.Context
	executable, config, token string
	cmd                       *exec.Cmd
}

func (a *monitoringLoopAgent) start() {
	a.t.Helper()
	if a.cmd != nil {
		a.t.Fatal("lab agent already running")
	}
	a.cmd = exec.CommandContext(a.ctx, a.executable, "--config", a.config)
	a.cmd.Env = []string{"PATH=/usr/bin:/bin", "NOC_INGRESS_TOKEN=" + a.token}
	a.cmd.Stdout = io.Discard
	a.cmd.Stderr = io.Discard
	if err := a.cmd.Start(); err != nil {
		a.cmd = nil
		a.t.Fatal("installed lab agent could not start")
	}
}
func (a *monitoringLoopAgent) stop() {
	a.t.Helper()
	if a.cmd == nil {
		return
	}
	cmd := a.cmd
	a.cmd = nil
	_ = cmd.Process.Signal(os.Interrupt)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			a.t.Error("installed lab agent did not exit cleanly")
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		a.t.Error("installed lab agent required forced termination")
	}
}

func monitoringLoopStoredValues(row Object, connector, asset string, identity map[string]string) bool {
	// The operator API nests the sanitized matrix under series.
	var decoded struct {
		Series struct {
			Data struct {
				Result []struct {
					Metric map[string]string   `json:"metric"`
					Values [][]json.RawMessage `json:"values"`
				} `json:"result"`
			} `json:"data"`
		} `json:"series"`
	}
	if json.Unmarshal(Marshal(row), &decoded) != nil {
		return false
	}
	fault, clear := false, false
	for _, series := range decoded.Series.Data.Result {
		if series.Metric["connector_id"] != connector || series.Metric["asset_id"] != asset || series.Metric["workspace_id"] != CoreWorkspace || series.Metric["site"] != "Loop lab" {
			return false
		}

		if series.Metric["__name__"] != "telegraf_http_response_http_response_code" {
			return false
		}
		for key, value := range identity {
			if series.Metric[key] != value {
				return false
			}
		}
		for key := range series.Metric {
			if conditionIdentityTag(key) {
				if _, ok := identity[key]; !ok {
					return false
				}
			}
		}
		lastClock := float64(0)
		for _, pair := range series.Values {
			if len(pair) != 2 {
				return false
			}
			var clock float64
			if json.Unmarshal(pair[0], &clock) != nil || math.IsNaN(clock) || math.IsInf(clock, 0) || clock <= lastClock {
				return false
			}
			lastClock = clock
			var text string
			if json.Unmarshal(pair[1], &text) != nil {
				return false
			}
			value, e := strconv.ParseFloat(text, 64)
			if e != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				return false
			}
			fault = fault || value == 503
			clear = clear || value == 200
		}
	}
	return fault && clear
}
