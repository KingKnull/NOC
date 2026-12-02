package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Only the dedicated runner may opt into newly owned loopback stores. Fixture
// identities and synthetic Telegraf-format input do not qualify a real producer,
// production identity, crash recovery, host-loss durability or enterprise load.
func TestVictoriaMetricsAmbiguousWriteLivePostgresEvidence(t *testing.T) {
	if os.Getenv("NOC_TEST_VM_RESPONSE") != "disposable-lab" {
		t.Skip("explicit disposable VM-response lab opt-in absent")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	adminOrigin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal("explicit disposable PostgreSQL administrator required")
	}
	vmOrigin, err := monitoringLoopOrigin(os.Getenv("NOC_TEST_MONITORING_TELEMETRY_URL"))
	if err != nil {
		t.Fatal("dedicated literal-loopback VictoriaMetrics required")
	}
	vm, err := NewVictoriaMetrics(vmOrigin.String(), os.Getenv("NOC_TEST_MONITORING_TELEMETRY_PASSWORD"), []string{vmOrigin.Hostname()}, true)
	if err != nil || vm == nil {
		t.Fatal("authenticated dedicated VictoriaMetrics required")
	}
	defer vm.Client.CloseIdleConnections()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, vm.URL+"/metrics", nil)
	request.SetBasicAuth("noc", vm.Password)
	response, err := vm.Client.Do(request)
	if err != nil {
		t.Fatal("dedicated VictoriaMetrics identity unavailable")
	}
	identity, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	response.Body.Close()
	if readErr != nil || response.StatusCode != 200 || !bytes.Contains(identity, []byte("vm_app_version{")) || !bytes.Contains(identity, []byte("v1.154.0")) {
		t.Fatal("reviewed actual VictoriaMetrics version required")
	}

	store, reviewerID := disposableMonitoringDatabase(t, ctx, dsn, adminOrigin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal("isolated SQL-backed API unavailable")
	}
	var recovered atomic.Bool
	var imports atomic.Int32
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/import" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		upstream := r.Clone(r.Context())
		upstream.URL = &url.URL{Scheme: vmOrigin.Scheme, Host: vmOrigin.Host, Path: r.URL.Path}
		upstream.RequestURI = ""
		upstream.Host = vmOrigin.Host
		res, err := vm.Client.Do(upstream)
		if err != nil {
			t.Error("owned real-store import transport failed")
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 4097))
		if err != nil || len(raw) > 4096 || res.StatusCode != http.StatusNoContent {
			t.Error("owned real store did not complete normal import acknowledgement")
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		imports.Add(1)
		if !recovered.Load() {
			// The real store accepted first. Only its downstream response is
			// faulted, so retry can duplicate an already accepted write.
			w.Header().Set("Content-Length", "64")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "private-fixture-incomplete-ack")
			return
		}
		w.WriteHeader(res.StatusCode)
	}))
	defer gate.Close()
	adapter, err := NewVictoriaMetrics(gate.URL, vm.Password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer adapter.Client.CloseIdleConnections()
	server.Telemetry = adapter
	api := httptest.NewTLSServer(server)
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	defer client.CloseIdleConnections()
	operator := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, expected int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", expected)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace
	connector := call(operator, "POST", base+"/connectors", Object{"name": "VM acknowledgement fixture", "kind": "telegraf", "site": "VM response lab"}, 0, 201)
	token := Str(connector, "credential_token")
	connectorPath := base + "/connectors/" + Str(connector, "id")
	asset := call(operator, "POST", base+"/assets", Object{"name": "Synthetic VM response source", "source_id": "lab:vm-response:source", "connector_id": Str(connector, "id"), "site": "VM response lab", "type": "server"}, 0, 201)
	connector = call(operator, "POST", connectorPath+"/collector-propose", Object{"template": "host_linux", "asset_id": Str(asset, "id"), "settings_json": "{}", "max_age_seconds": "180", "reason": "Disposable real-store response ambiguity verification"}, Num(connector, "version"), 200)
	connector = call(reviewer, "POST", connectorPath+"/collector-approve", Object{}, Num(connector, "version"), 200)
	definition := monitoringProfile(connector, "collector_config")
	now := time.Now().UTC()
	batch := telegrafPayload(definition, now, true)
	batch.Metrics[0].Fields["usage_idle"] = json.RawMessage("0")
	raw := json.RawMessage(Marshal(batch))
	expected, _, _, err := normalizeTelegraf(batch, CoreWorkspace, connector, definition, now)
	if err != nil || len(expected) != 2 {
		t.Fatal("synthetic approved sample normalization failed")
	}
	ownerURL := *adminOrigin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("owned lab snapshot reader unavailable")
	}
	defer owner.Close(context.Background())
	snapshot, tables := commitLabSnapshot(t, ctx, owner)
	before := snapshot()
	result := monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, http.MethodPost, "/api/v1/ingest/"+Str(connector, "id")+"/telegraf", raw, 0, token, 503)
	if imports.Load() != 1 || !strings.Contains(string(Marshal(result)), "telemetry_unavailable") || bytes.Contains(Marshal(result), []byte("private-fixture")) || !bytes.Equal(before, snapshot()) {
		t.Fatal("ambiguous acknowledgement advanced SQL evidence, retried or leaked")
	}
	var retainedTokens int64
	var retainedSeries int
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		if err := tx.sql.QueryRow(ctx, "SELECT sample_tokens FROM telemetry_admission_buckets WHERE workspace_id=$1 AND scope_key=$2", CoreWorkspace, "collector:"+Str(connector, "id")).Scan(&retainedTokens); err != nil {
			return err
		}
		return tx.sql.QueryRow(ctx, "SELECT count(*) FROM telemetry_series_registry WHERE workspace_id=$1 AND connector_id=$2", CoreWorkspace, Str(connector, "id")).Scan(&retainedSeries)
	}); err != nil || retainedTokens != (server.TelemetryCapacity.Collector.SampleBurst-2)*telemetryTokenUnit || retainedSeries != 2 {
		t.Fatal("actual SQL attempted-write cost did not survive ambiguity")
	}
	// This confirms the adverse case: VM already has the exact samples while
	// PostgreSQL correctly withholds operational acceptance. It is not data loss.
	stored := commitLabExport(t, ctx, vm, Str(connector, "id"), expected)
	recovered.Store(true)
	monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, http.MethodPost, "/api/v1/ingest/"+Str(connector, "id")+"/telegraf", raw, 0, token, 204)
	current := call(operator, http.MethodGet, connectorPath, nil, 0, 200)
	if imports.Load() != 2 || Str(current, "last_seen") != Stamp(now) || Str(current, "last_sample_at") != Stamp(now) {
		t.Fatal("explicit unchanged-batch retry did not commit exact source clocks")
	}
	start, end := now.Add(-time.Minute), time.Now().UTC().Add(time.Second)
	metric := "telegraf_cpu_usage_idle"
	scope := map[string]string{"workspace_id": CoreWorkspace, "connector_id": Str(connector, "id"), "asset_id": Str(asset, "id"), "site": "VM response lab"}
	selector := metric + "{workspace_id=" + strconv.Quote(CoreWorkspace) + ",connector_id=" + strconv.Quote(Str(connector, "id")) + "}"
	var validated json.RawMessage
	monitoringLoopAwait(t, ctx, "actual queryable zero", func() bool {
		query, err := vm.Query(ctx, selector, start, end, 1)
		if err == nil {
			validated, err = collectorQueryEvidence(query, metric, scope, start, end, 1)
		}
		return err == nil && bytes.Contains(validated, []byte(`,"0"]`))
	})
	missingWorkspace := ID()
	missing, err := vm.Query(ctx, metric+"{workspace_id="+strconv.Quote(missingWorkspace)+"}", start, end, 1)
	if err != nil {
		t.Fatal("actual missing-series query unavailable")
	}
	missing, err = collectorQueryEvidence(missing, metric, map[string]string{"workspace_id": missingWorkspace}, start, end, 1)
	if err != nil || !bytes.Contains(missing, []byte(`"result":[]`)) {
		t.Fatal("missing evidence was confused with valid zero")
	}
	t.Logf("VM_RESPONSE_LIVE_RESULT %s", Marshal(Object{"schema": 47, "runtime": "non-owner PostgreSQL17 with RLS", "vm_version": "v1.154.0", "synthetic_producer": true, "failed_ingress_status": 503, "retry_ingress_status": 204, "real_store_imports": imports.Load(), "operational_tables_unchanged_after_failure": len(tables), "attempt_cost_retained": true, "accepted_before_truncated_response": true, "stored_before_retry_sha256": HashToken(string(stored)), "validated_zero": validated, "validated_missing": missing, "exact_retry_body_sha256": HashToken(string(raw)), "production_qualified": false}))
}
