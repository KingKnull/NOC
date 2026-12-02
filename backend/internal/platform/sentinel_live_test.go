package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/sentinel"
)

// Runs only on an explicitly disposable PostgreSQL17 administrator endpoint.
// Creates/removes its own database/runtime role; shared lab data is untouched.
func TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection(t *testing.T) {
	runSentinelInstalledNativeClientPostgres(t, false, "")
}

func TestSentinelInstalledNativeClientPostgresVMProcessOutageRecovery(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_VM_RESTART") != "disposable-lab" {
		t.Skip("explicit owned VM process-restart runner required")
	}
	runSentinelInstalledNativeClientPostgres(t, true, "")
}

func TestSentinelInstalledNativeClientPostgresVMWriteCancellation(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_VM_BOUNDARY") != "cancel" {
		t.Skip("explicit owned authenticated VM cancellation lab required")
	}
	runSentinelInstalledNativeClientPostgres(t, false, "cancel")
}

func TestSentinelInstalledNativeClientPostgresVMAuthorityChangeDuringWrite(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_VM_BOUNDARY") != "revoke" {
		t.Skip("explicit owned authenticated VM authority lab required")
	}
	runSentinelInstalledNativeClientPostgres(t, false, "revoke")
}

func runSentinelInstalledNativeClientPostgres(t *testing.T, restartVM bool, projectionBoundary string) {
	t.Helper()
	if os.Getenv("NOC_TEST_SENTINEL") != "disposable-lab" {
		t.Skip("NOC_TEST_SENTINEL=disposable-lab, dedicated noc_acceptance_lab PostgreSQL17 and optional isolated VM endpoint required")
	}
	duration := 150 * time.Second
	if projectionBoundary == "cancel" {
		duration = 260 * time.Second // Includes the unchanged two-minute projection lease.
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	trust := sentinelTrust(t)
	server.Sentinel = trust.runtime
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}
	operatorClient := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, reviewerID)
	call := func(actor monitoringLoopActor, method, path string, body any, key string, expected int) Object {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, method, host.URL+path, bytes.NewReader(Marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", host.URL)
		if actor.cookie != nil {
			request.AddCookie(actor.cookie)
			request.Header.Set("X-CSRF-Token", actor.csrf)
		}
		if key != "" {
			request.Header.Set("Idempotency-Key", key)
		}
		response, err := operatorClient.Do(request)
		if err != nil {
			t.Fatal("disposable operator HTTPS request unavailable")
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		if err != nil || response.StatusCode != expected {
			t.Fatalf("operator %s %s status%d expected%d", method, path, response.StatusCode, expected)
		}
		var out Object
		if json.Unmarshal(raw, &out) != nil {
			t.Fatal("operator response malformed")
		}
		return out
	}
	var assetID string
	site := "Explicit disposable Sentinel site"
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		source := NewObject(tx.now, Object{"name": "Existing disposable Telegraf fixture source", "kind": "telegraf", "site": site, "state": "active"})
		if err := tx.Put(ctx, "connectors", source, 0); err != nil {
			return err
		}
		asset := NewObject(tx.now, Object{"name": "Existing disposable host", "connector_id": source["id"], "source_id": "fixture:existing:host", "site": site, "type": "Server", "state": "unknown"})
		assetID = Str(asset, "id")
		return tx.Put(ctx, "assets", asset, 0)
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel"
	call(monitoringLoopActor{}, "GET", base, nil, "", 401)
	body := Object{"site": site, "asset_id": assetID, "hostname": "native-installed-host", "configuration_yaml": sentinelTestManaged}
	enrollment := call(requester, "POST", base+"/enrollments", body, "installed-enrollment", 201)
	retryProposal := call(requester, "POST", base+"/enrollments", body, "installed-enrollment", 201)
	if Str(retryProposal, "id") != Str(enrollment, "id") {
		t.Fatal("proposal retry lost identity")
	}
	approvePath := base + "/enrollments/" + Str(enrollment, "id") + "/approve"
	call(requester, "POST", approvePath, Object{}, "", 403)
	approval := call(reviewer, "POST", approvePath, Object{}, "", 200)
	call(reviewer, "POST", approvePath, Object{}, "", 412)
	token := Str(approval, "enrollment_token")
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err = os.WriteFile(tokenFile, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := sentinelEndpointConfig(t, host, trust)
	issued, err := sentinel.Enroll(ctx, cfg, tokenFile, "native-installed-host")
	if err != nil {
		t.Fatal("installed enrollment failed", err)
	}
	identity, err := sentinel.LoadIdentity(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err := sentinel.NewClient(cfg, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	configuration, _, err := client.Configuration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = client.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: configuration.Revision, SHA256: configuration.SHA256, State: "applied"}); err != nil {
		t.Fatal(err)
	}
	queueCfg := sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "queue"), MaxBytes: 16 << 20, MaxEvents: 10, ReserveBytes: 1 << 20}
	queue, err := sentinel.OpenOutbox(queueCfg, issued.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { queue.Close() }()
	sample := sentinelLocalSample()
	sample.ConfigSHA256 = configuration.SHA256
	sampleRequest, err := queue.Enqueue(ctx, sample)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := queue.Next()
	if err != nil {
		t.Fatal(err)
	}
	canonical, _ := sentinel.CanonicalSampleBytes(sampleRequest)
	hash := sentinel.PayloadSHA256(canonical)
	// Inject a SQL receipt failure solely into this test-created database. The
	// actual HTTP handler must retain an encrypted original without committing a
	// success/audit/cursor or dropping the endpoint queue head.
	adminURL := *origin
	adminURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatal("disposable fault owner unavailable")
	}
	defer owner.Close(context.Background())
	faultDDL := `CREATE FUNCTION sentinel_disposable_receipt_fault() RETURNS trigger LANGUAGE plpgsql AS $b$ BEGIN RAISE EXCEPTION 'explicit disposable SQL receipt failure'; END $b$; CREATE TRIGGER sentinel_disposable_receipt_fault BEFORE INSERT ON sentinel_samples FOR EACH ROW EXECUTE FUNCTION sentinel_disposable_receipt_fault()`
	if _, err = owner.Exec(ctx, faultDDL); err != nil {
		t.Fatal("disposable SQL fault installation failed", err)
	}
	var beforeCursor int64
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.sql.QueryRow(ctx, `SELECT cursor FROM ui_cursors WHERE workspace_id=$1`, CoreWorkspace).Scan(&beforeCursor)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Send(ctx, pending); err == nil {
		t.Fatal("receipt failure falsely acknowledged")
	}
	raw, err := trust.runtime.Journal.Get(ctx, CoreWorkspace, issued.AgentID, sampleRequest.EventID, hash)
	if err != nil || !bytes.Equal(raw, canonical) {
		t.Fatal("durable orphan missing after SQL failure", err)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var count int
		var cursor int64
		if err := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE id=$1`, sampleRequest.EventID).Scan(&count); err != nil {
			return err
		}
		if err := tx.sql.QueryRow(ctx, `SELECT cursor FROM ui_cursors WHERE workspace_id=$1`, CoreWorkspace).Scan(&cursor); err != nil {
			return err
		}
		if count != 0 || cursor != beforeCursor {
			return errors.New("receipt failure committed partial domain evidence")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if queue.Stats().Events != 1 {
		t.Fatal("unconfirmed receipt dropped queue head")
	}
	if _, err = owner.Exec(ctx, `DROP TRIGGER sentinel_disposable_receipt_fault ON sentinel_samples; DROP FUNCTION sentinel_disposable_receipt_fault()`); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewSentinelRuntime(trust.cfg)
	if err != nil {
		t.Fatal(err)
	}
	server.Sentinel = restarted
	receipt, err := client.Send(ctx, pending)
	if err != nil || receipt.State != "accepted" {
		t.Fatal("durable orphan retry failed", err)
	}
	retry, err := client.Send(ctx, pending)
	if err != nil || retry != receipt {
		t.Fatal("installed receipt retry changed identity", err)
	}
	producer := queue.ProducerID()
	if err = queue.Close(); err != nil {
		t.Fatal(err)
	}
	queue, err = sentinel.OpenOutbox(queueCfg, issued.AgentID, identity.CertificateSHA256)
	if err != nil || queue.ProducerID() != producer {
		t.Fatal("endpoint queue restart changed producer", err)
	}
	pending, err = queue.Next()
	if err != nil {
		t.Fatal(err)
	}
	if err = queue.Acknowledge(pending, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Heartbeat(ctx, sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: producer, BootID: sample.BootID, ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: configuration.SHA256, Queue: queue.Stats()}); err != nil {
		t.Fatal(err)
	}
	secondYAML := strings.Replace(sentinelTestManaged, "revision: 1", "revision: 2", 1)
	agentPath := base + "/agents/" + issued.AgentID
	proposal := call(requester, "POST", agentPath+"/configurations", Object{"configuration_yaml": secondYAML}, "installed-config2", 201)
	if Str(proposal, "revision") != "2" {
		t.Fatal("configuration revision not exact string")
	}
	call(requester, "POST", agentPath+"/configurations/2/approve", Object{}, "", 403)
	call(reviewer, "POST", agentPath+"/configurations/2/approve", Object{}, "", 200)
	detail := call(requester, "GET", agentPath, nil, "", 200)
	agent := monitoringProfile(detail, "agent")
	if Str(agent, "desired_config_revision") != "2" || Str(agent, "applied_config_revision") != "1" {
		t.Fatal("desired and endpoint-applied configurations conflated")
	}
	configuration, _, err = client.Configuration(ctx)
	if err != nil || configuration.Revision != "2" {
		t.Fatal("approved desired config not delivered", err)
	}
	if err = client.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: "2", SHA256: configuration.SHA256, State: "applied"}); err != nil {
		t.Fatal(err)
	}
	// Schema readiness/replay, non-owner RLS and immutable originals/provenance.
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, adminURL.String(), "", ""); err != nil {
		t.Fatal("schema027 replay failed", err)
	}
	for _, table := range []string{"sentinel_enrollments", "sentinel_agents", "sentinel_configurations", "sentinel_samples"} {
		var forced bool
		if err = store.Pool.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid=$1::regclass`, table).Scan(&forced); err != nil || !forced {
			t.Fatal("native forced RLS absent", table, err)
		}
		for _, scope := range []string{"", LabWorkspace} {
			tx, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, `SELECT set_config('app.workspace_id',$1,true)`, scope)
			var count int
			if err == nil {
				err = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count)
			}
			tx.Rollback(ctx)
			if err != nil || count != 0 {
				t.Fatal("native unscoped/foreign RLS leaked", table, err)
			}
		}
	}
	deny := func(query string, id string) {
		t.Helper()
		err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, err := tx.sql.Exec(ctx, query, id); return err })
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatal("native immutable write fence failed", err)
		}
	}
	deny(`UPDATE sentinel_agents SET data=jsonb_set(jsonb_set(data,'{certificate_sha256}','"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`, issued.AgentID)
	deny(`UPDATE sentinel_samples SET data=jsonb_set(jsonb_set(data,'{sequence}','"2"'),'{version}',to_jsonb(version+1)),version=version+1 WHERE id=$1`, sampleRequest.EventID)
	deny(`DELETE FROM sentinel_samples WHERE id=$1`, sampleRequest.EventID)
	list := call(requester, "GET", base, nil, "", 200)
	serialized := Marshal(list)
	if bytes.Contains(serialized, []byte(token)) || bytes.Contains(serialized, []byte(HashToken(token))) || bytes.Contains(serialized, []byte("_certificate_pem")) {
		t.Fatal("operator native secret redaction failed")
	}
	// Real optional metric projection into a separately commissioned disposable
	// VictoriaMetrics instance. Original above remains exact; float64 is projection.
	vmOrigin := os.Getenv("NOC_TEST_SENTINEL_VM_URL")
	var outageEvidence Object
	if vmOrigin == "" {
		if restartVM || projectionBoundary != "" {
			t.Fatal("actual VM process/boundary mode requires its owned VM origin")
		}
		t.Log("actual VictoriaMetrics projection NOT RUN: explicit disposable VM URL absent")
	} else {
		vmURL, e := url.Parse(vmOrigin)
		if e != nil || vmURL.Scheme != "http" || vmURL.Hostname() != "127.0.0.1" || vmURL.Port() == "" || vmURL.User != nil || vmURL.Path != "" || vmURL.RawQuery != "" {
			t.Fatal("explicit literal-loopback disposable VM origin required")
		}
		vm, e := NewVictoriaMetrics(vmOrigin, strings.Repeat("disposable-lab-", 3), []string{"127.0.0.1"}, true)
		if e != nil {
			t.Fatal(e)
		}
		server.Telemetry = vm
		if projectionBoundary != "" {
			var revoke func()
			if projectionBoundary == "revoke" {
				revoke = func() {
					call(requester, "POST", agentPath+"/revoke", Object{"reason": "Disposable in-flight projection authority verification"}, "", 200)
				}
			}
			sentinelVMWriteBoundary(t, ctx, server, store, vm, sampleRequest, sample.ObservedAt, canonical, hash, projectionBoundary, revoke)
		} else if restartVM {
			outageEvidence = sentinelVMProcessOutage(t, ctx, server, store, vm, sampleRequest, canonical, hash)
		}
		var row Object
		if e = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var err error
			row, err = tx.sentinelGet(ctx, "sentinel_samples", sampleRequest.EventID)
			return err
		}); e != nil {
			t.Fatal("native projection receipt unavailable", e)
		}
		if projectionBoundary == "" {
			processed, processErr := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1)
			if processErr != nil || processed != 1 {
				t.Fatal("actual VM projection failed", processed, processErr)
			}
			if e = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				var err error
				row, err = tx.sentinelGet(ctx, "sentinel_samples", sampleRequest.EventID)
				return err
			}); e != nil || Str(row, "state") != "indexed" || Num(row, "projection_offset") != 1 {
				t.Fatalf("indexed receipt/progress missing: state=%q code=%q offset=%d error=%v", Str(row, "state"), Str(row, "projection_error"), Num(row, "projection_offset"), e)
			}
		} else if projectionBoundary == "cancel" && (Str(row, "state") != "indexed" || Num(row, "projection_offset") != 1) {
			t.Fatalf("canceled write did not recover after lease expiry: state=%q offset=%d", Str(row, "state"), Num(row, "projection_offset"))
		} else if projectionBoundary == "revoke" && (Str(row, "state") != "accepted" || Num(row, "projection_offset") != 0 || Str(row, "projection_owner") == "") {
			t.Fatalf("revoked authority crossed projection fence: state=%q offset=%d owner=%q", Str(row, "state"), Num(row, "projection_offset"), Str(row, "projection_owner"))
		}
		query := fmt.Sprintf(`sentinel_system_interrupts{tenant=%q,agent_id=%q}`, CoreWorkspace, issued.AgentID)
		// Preserve fractional capture time: rounding down to Unix seconds asks
		// VictoriaMetrics for a time before the sample was observed.
		queryURL := vmOrigin + "/api/v1/query?" + url.Values{"query": {query}, "time": {sample.ObservedAt.Format(time.RFC3339Nano)}, "nocache": {"1"}}.Encode()
		var observed bool
		for attempt := 0; attempt < 100; attempt++ {
			req, _ := http.NewRequestWithContext(ctx, "GET", queryURL, nil)
			req.SetBasicAuth("noc", vm.Password)
			resp, e := vm.Client.Do(req)
			if e != nil {
				t.Fatal("disposable VM query unavailable")
			}
			var result struct {
				Status string `json:"status"`
				Data   struct {
					Result []struct {
						Value []json.RawMessage `json:"value"`
					} `json:"result"`
				} `json:"data"`
			}
			decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatal("authenticated disposable VM query failed", resp.StatusCode)
			}
			if decodeErr == nil && result.Status == "success" && len(result.Data.Result) == 1 {
				value := result.Data.Result[0].Value
				if len(value) != 2 {
					t.Fatal("actual VM query omitted its value")
				}
				var number string
				if err := json.Unmarshal(value[1], &number); err != nil {
					t.Fatal(err)
				}
				projected, err := strconv.ParseFloat(number, 64)
				expected, parseErr := strconv.ParseFloat(sample.Measurements[0].Value, 64)
				if err != nil || parseErr != nil || projected != expected {
					t.Fatal("actual VM projected value differs from admitted sample")
				}
				observed = true
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
		if !observed {
			t.Fatal("actual VM query did not expose admitted sample in observed time range")
		}
		if restartVM {
			outageEvidence["indexed_after_restart"], outageEvidence["queried_after_restart"] = true, true
		}
		t.Log("actual VictoriaMetrics write+query passed; metric value is float64 projection, encrypted exact9007199254740993 original remains authoritative")
	}
	// Revoke current certificate in SQL-backed operator flow; retained originals
	// remain readable from the journal but native agent APIs reject future contact.
	if projectionBoundary != "revoke" {
		call(requester, "POST", agentPath+"/revoke", Object{"reason": "Explicit disposable installed verification"}, "", 200)
	}
	if _, _, err = client.Configuration(ctx); err == nil {
		t.Fatal("SQL revoked certificate retained API authority")
	}
	raw, err = server.Sentinel.Journal.Get(ctx, CoreWorkspace, issued.AgentID, sampleRequest.EventID, hash)
	if err != nil || !bytes.Equal(raw, canonical) {
		t.Fatal("revocation destroyed retained original", err)
	}
	if restartVM {
		outageEvidence["revocation_original_preserved"] = true
		t.Log("SENTINEL_VM_OUTAGE_EVIDENCE " + string(Marshal(outageEvidence)))
	}
	t.Log("actual PostgreSQL17/current-schema replay, non-owner forced RLS, native TLS1.3 client enrollment/config/ACK/first sample, durable SQL-failure orphan/restart/retry, queue producer restart, separate current approval, desired/applied distinction, secret redaction, immutable receipt/certificate fences and revoke passed; no production/multi-store/HA/renewal qualification")
}

// The parent owns the real VM processes. These fixed-name files coordinate only
// this explicit private lab; they are not product commands or recovery authority.
func sentinelVMProcessOutage(t *testing.T, ctx context.Context, server *Server, store *Store, vm *VictoriaMetrics, request sentinel.SampleRequest, canonical []byte, hash string) Object {
	t.Helper()
	directory := os.Getenv("NOC_TEST_SENTINEL_VM_RESTART_DIR")
	info, err := os.Lstat(directory)
	if !filepath.IsAbs(directory) || err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private owned VM-restart barrier directory required")
	}
	publish := func(name string) {
		t.Helper()
		file, err := os.OpenFile(filepath.Join(directory, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal("private VM-restart signal creation failed")
		}
		if _, err := io.WriteString(file, "owned-disposable-vm-restart-v1\n"); err != nil {
			file.Close()
			t.Fatal("private VM-restart signal write failed")
		}
		if err := file.Close(); err != nil {
			t.Fatal("private VM-restart signal close failed")
		}
	}
	wait := func(name string) {
		t.Helper()
		sentinelExpiryWait(t, ctx, 35*time.Second, "owned VM-restart parent signal missing", func() bool {
			info, err := os.Lstat(filepath.Join(directory, name))
			if errors.Is(err, os.ErrNotExist) {
				return false
			}
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
				t.Fatal("invalid private VM-restart parent signal")
			}
			return true
		})
	}
	publish("ready-to-stop")
	wait("store-stopped")
	vm.Client.CloseIdleConnections()
	if n, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil || n != 1 {
		t.Fatal("actual stopped-store projection did not record a retry attempt", n, err)
	}
	var row, agent Object
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		row, err = tx.sentinelGet(ctx, "sentinel_samples", request.EventID)
		if err != nil {
			return err
		}
		agent, err = tx.sentinelGet(ctx, "sentinel_agents", request.Sample.AgentID)
		return err
	}); err != nil {
		t.Fatal("actual stopped-store retained state unavailable")
	}
	if Str(row, "state") != "retry_pending" || Str(row, "projection_error") != "metric_store_unavailable_or_ambiguous" || Num(row, "projection_offset") != 0 || Str(row, "projection_owner") != "" || Str(agent, "last_sample_state") != "retry_pending" {
		t.Fatal("stopped-store failure lost retry/offset/claim or visible pending state")
	}
	original, err := server.Sentinel.Journal.Get(ctx, CoreWorkspace, request.Sample.AgentID, request.EventID, hash)
	if err != nil || !bytes.Equal(original, canonical) {
		t.Fatal("stopped-store projection changed the accepted original")
	}
	retryAt, err := time.Parse(time.RFC3339Nano, Str(row, "retry_at"))
	if err != nil || !retryAt.After(time.Now()) {
		t.Fatal("actual projection retry deadline missing or already expired")
	}
	if n, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil || n != 0 {
		t.Fatal("worker ignored stored dependency retry deadline", n, err)
	}
	publish("failure-observed")
	wait("store-restarted")
	timer := time.NewTimer(time.Until(retryAt) + 25*time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		t.Fatal("owned VM-restart retry wait cancelled")
	case <-timer.C:
	}
	return Object{"actual_vm_process_outage": true, "state_during_outage": Str(row, "state"), "offset_during_outage": Num(row, "projection_offset"), "released_projection_claim": true, "agent_pending_state_retained": true, "original_sha256": hash, "exact_original_preserved": true, "stored_retry_deadline_honored": true, "retry_at": Str(row, "retry_at"), "application_clock_or_backoff_changed": false, "synthetic_client_sample": true, "production_ready": false}
}

// The owned VM has already accepted the import before this barrier releases (or
// observes caller cancellation). This proves SQL receipt outcomes separately
// from a potentially completed external side effect.
func sentinelVMWriteBoundary(t *testing.T, ctx context.Context, server *Server, store *Store, vm *VictoriaMetrics, request sentinel.SampleRequest, observedAt time.Time, canonical []byte, hash, mode string, revoke func()) {
	t.Helper()
	if mode != "cancel" && mode != "revoke" || mode == "revoke" && revoke == nil {
		t.Fatal("invalid VM projection boundary mode")
	}
	accepted := make(chan struct{}, 1)
	release := make(chan struct{})
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/import" {
			http.NotFound(w, r)
			return
		}
		upstream := r.Clone(r.Context())
		origin, err := url.Parse(vm.URL)
		if err != nil {
			http.Error(w, "fixture origin invalid", http.StatusBadGateway)
			return
		}
		upstream.URL = &url.URL{Scheme: origin.Scheme, Host: origin.Host, Path: r.URL.Path}
		upstream.RequestURI, upstream.Host = "", origin.Host
		response, err := vm.Client.Do(upstream)
		if err != nil {
			http.Error(w, "owned VM write unavailable", http.StatusBadGateway)
			return
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
		response.Body.Close()
		if readErr != nil || len(body) > 4096 || response.StatusCode != http.StatusNoContent {
			http.Error(w, "owned VM write acknowledgement invalid", http.StatusBadGateway)
			return
		}
		accepted <- struct{}{}
		if mode == "cancel" {
			<-r.Context().Done()
			return
		}
		select {
		case <-release:
			w.WriteHeader(response.StatusCode)
		case <-r.Context().Done():
		}
	}))
	defer gate.Close()
	adapter, err := NewVictoriaMetrics(gate.URL, vm.Password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal("owned VM boundary adapter unavailable")
	}
	defer adapter.Client.CloseIdleConnections()
	server.Telemetry = adapter
	projectionCtx, cancelProjection := context.WithCancel(ctx)
	processedCh := make(chan struct {
		count int
		err   error
	}, 1)
	go func() {
		count, err := server.ProcessSentinelSamples(projectionCtx, CoreWorkspace, 1)
		processedCh <- struct {
			count int
			err   error
		}{count, err}
	}()
	select {
	case <-accepted:
	case <-ctx.Done():
		cancelProjection()
		t.Fatal("owned VM did not accept the projection before the boundary")
	case <-time.After(15 * time.Second):
		cancelProjection()
		t.Fatal("owned VM write barrier was not reached")
	}
	if mode == "cancel" {
		cancelProjection()
	} else {
		revoke()
		close(release)
	}
	var result struct {
		count int
		err   error
	}
	select {
	case result = <-processedCh:
	case <-ctx.Done():
		cancelProjection()
		t.Fatal("worker did not return from the VM boundary")
	case <-time.After(15 * time.Second):
		cancelProjection()
		t.Fatal("worker remained blocked after the VM boundary")
	}
	cancelProjection()
	if result.count != 1 || result.err == nil {
		t.Fatalf("ambiguous boundary returned count=%d error=%v", result.count, result.err)
	}
	var row Object
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var readErr error
		row, readErr = tx.sentinelGet(ctx, "sentinel_samples", request.EventID)
		return readErr
	}); err != nil {
		t.Fatal("SQL projection receipt unavailable after boundary")
	}
	lease, err := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
	if err != nil || !lease.After(time.Now()) || Str(row, "state") != "accepted" || Num(row, "projection_offset") != 0 || Str(row, "projection_owner") == "" {
		t.Fatalf("in-flight boundary lost its lease or advanced SQL state: state=%q offset=%d owner=%q lease=%q", Str(row, "state"), Num(row, "projection_offset"), Str(row, "projection_owner"), Str(row, "lease_until"))
	}
	original, err := server.Sentinel.Journal.Get(ctx, CoreWorkspace, request.Sample.AgentID, request.EventID, hash)
	if err != nil || !bytes.Equal(original, canonical) {
		t.Fatal("in-flight boundary changed accepted original", err)
	}
	if mode == "revoke" {
		var agent Object
		if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var readErr error
			agent, readErr = tx.sentinelGet(ctx, "sentinel_agents", request.Sample.AgentID)
			return readErr
		}); err != nil || Str(agent, "state") != "revoked" {
			t.Fatal("authority revocation did not commit before releasing VM reply", err)
		}
	}
	if count, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil || count != 0 {
		t.Fatal("live projection lease was ignored after the boundary", count, err)
	}
	query := fmt.Sprintf(`sentinel_system_interrupts{tenant=%q,agent_id=%q}`, CoreWorkspace, request.Sample.AgentID)
	queryURL := vm.URL + "/api/v1/query?" + url.Values{"query": {query}, "time": {observedAt.Format(time.RFC3339Nano)}, "nocache": {"1"}}.Encode()
	checkActual := func() bool {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
		req.SetBasicAuth("noc", vm.Password)
		response, err := vm.Client.Do(req)
		if err != nil {
			return false
		}
		defer response.Body.Close()
		var result struct {
			Status string `json:"status"`
			Data   struct {
				Result []struct {
					Value []json.RawMessage `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result) != nil || result.Status != "success" || len(result.Data.Result) != 1 {
			return false
		}
		return len(result.Data.Result[0].Value) == 2
	}
	visible := false
	for attempt := 0; attempt < 100; attempt++ {
		if visible = checkActual(); visible {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("actual VM visibility wait exceeded lab deadline")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !visible {
		t.Fatal("actual VM did not retain the import whose acknowledgement was interrupted")
	}
	evidence := Object{"mode": mode, "actual_vm_accepted_before_boundary": true, "worker_returned_error": true, "sql_state_after_boundary": Str(row, "state"), "sql_offset_after_boundary": Num(row, "projection_offset"), "claim_retained_until_lease_expiry": true, "exact_original_preserved": true, "external_query_visible_before_sql_completion": true, "immediate_pass_claimed_zero": true}
	if mode == "cancel" {
		timer := time.NewTimer(time.Until(lease) + 50*time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			t.Fatal("canceled-write lease expiry wait exceeded lab deadline")
		case <-timer.C:
		}
		server.Telemetry = vm
		if count, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil || count != 1 {
			t.Fatal("ambiguous accepted write did not recover after lease expiry", count, err)
		}
		if !checkActual() {
			t.Fatal("actual VM query lost the stable projection after retry")
		}
		evidence["lease_expired_before_retry"], evidence["indexed_after_retry"] = true, true
	} else {
		evidence["authority_revoked_before_response_release"] = true
		evidence["post_write_fence_withheld_indexing"] = true
	}
	t.Log("SENTINEL_VM_WRITE_BOUNDARY_EVIDENCE " + string(Marshal(evidence)))
}
