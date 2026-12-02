package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

// Separate native process reads and hashes private disposable files over real
// mTLS. Only named test files are mutated; no production file is touched.
func TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_FIM") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17 and frozen native child binary required")
	}
	binary := os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute frozen native binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, approverID := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("disposable database owner unavailable")
	}
	defer owner.Close(context.Background())
	reviewerID := ID()
	if _, err = owner.Exec(ctx, `INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,'Independent FIM reviewer','local',$2)`, reviewerID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'lead')`, reviewerID, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_LOGS_URL", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	trust := sentinelTrust(t)
	server.Sentinel = trust.runtime
	host := sentinelTLSHost(t, server, trust)
	server.Config.PublicURL = host.URL
	var seenMu sync.Mutex
	var seen *sentinel.PendingRecord
	var recordAttempts atomic.Int32
	// Observe exact incoming bytes while keeping actual mTLS and handler/SQL.
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/records") {
			recordAttempts.Add(1)
			raw, e := io.ReadAll(io.LimitReader(r.Body, sentinelrecords.MaxBytes+1))
			if e != nil {
				w.WriteHeader(400)
				return
			}
			r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(raw))
			var request sentinelrecords.Request
			if json.Unmarshal(raw, &request) == nil {
				canonical, e := sentinelrecords.Canonical(request)
				if e == nil {
					seenMu.Lock()
					if seen == nil && request.Category == sentinelrecords.CategoryFIM {
						seen = &sentinel.PendingRecord{Request: request, Canonical: canonical, SHA256: sentinelrecords.Hash(canonical)}
					}
					seenMu.Unlock()
				}
			}
		}
		server.ServeHTTP(w, r)
	})
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	approver := monitoringLoopSession(t, ctx, auth, approverID)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	call := func(actor monitoringLoopActor, method, path string, body any, key string, expected int) Object {
		t.Helper()
		r, e := http.NewRequestWithContext(ctx, method, host.URL+path, bytes.NewReader(Marshal(body)))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", host.URL)
		if actor.cookie != nil {
			r.AddCookie(actor.cookie)
			r.Header.Set("X-CSRF-Token", actor.csrf)
		}
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		resp, e := operator.Do(r)
		if e != nil {
			t.Fatal("operator TLS request failed", e)
		}
		defer resp.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if e != nil || resp.StatusCode != expected {
			t.Fatalf("%s %s status%d expected%d: %s", method, path, resp.StatusCode, expected, raw)
		}
		var result Object
		if json.Unmarshal(raw, &result) != nil {
			t.Fatal("invalid operator response")
		}
		return result
	}
	site := "Disposable FIM site"
	var assetID string
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		source := NewObject(tx.now, Object{"name": "Existing fixture source", "kind": "telegraf", "site": site, "state": "active"})
		if e := tx.Put(ctx, "connectors", source, 0); e != nil {
			return e
		}
		asset := NewObject(tx.now, Object{"name": "Actual local host observation", "connector_id": source["id"], "source_id": "fixture:software:host", "site": site, "type": "Server", "state": "unknown"})
		assetID = Str(asset, "id")
		return tx.Put(ctx, "assets", asset, 0)
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel"
	filesDir := t.TempDir()
	firstPath, secondPath := filepath.Join(filesDir, "config"), filepath.Join(filesDir, "unit")
	for _, path := range []string{firstPath, secondPath} {
		if err = os.WriteFile(path, []byte("initial disposable contents"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 1s, timeout: 1s}\nsoftware_inventory: {enabled: true}\nfile_integrity:\n  enabled: true\n  interval: 1s\n  timeout: 1s\n  max_file_bytes: 1024\n  max_total_bytes: 2048\n  files:\n    - {id: config, path: " + firstPath + "}\n    - {id: unit, path: " + secondPath + "}\n"
	proposal := call(requester, "POST", base+"/enrollments", Object{"asset_id": assetID, "site": site, "hostname": "fim-installed-host", "configuration_yaml": managed}, "fim-enroll", 201)
	approved := call(approver, "POST", base+"/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")
	if err = os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, tokenPath, "fim-installed-host")
	if err != nil {
		t.Fatal(err)
	}
	local, _, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 16 << 20, MaxEvents: 64, ReserveBytes: 1 << 20}
	local.RecordsQueue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "records"), MaxBytes: 16 << 20, MaxEvents: 64, ReserveBytes: 1 << 20}
	local.FileIntegrityPaths = []string{firstPath, secondPath}
	configRaw, _ := yaml.Marshal(local)
	configPath := filepath.Join(dir, "agent.yaml")
	if err = os.WriteFile(configPath, configRaw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `CREATE FUNCTION fim_disposable_receipt_fault() RETURNS trigger LANGUAGE plpgsql AS $b$ BEGIN IF NEW.data->>'category'='file_integrity' THEN RAISE EXCEPTION 'explicit FIM receipt fault'; END IF; RETURN NEW; END $b$; CREATE TRIGGER fim_disposable_receipt_fault BEFORE INSERT ON sentinel_records FOR EACH ROW EXECUTE FUNCTION fim_disposable_receipt_fault()`); err != nil {
		t.Fatal(err)
	}
	start := func() (*exec.Cmd, <-chan error) {
		t.Helper()
		out, e := os.CreateTemp(dir, "daemon-*.log")
		if e != nil {
			t.Fatal(e)
		}
		command := exec.CommandContext(ctx, binary, "run", "--config", configPath)
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		command.Stdout, command.Stderr = out, out
		if e = command.Start(); e != nil {
			out.Close()
			t.Fatal(e)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait(); out.Close(); close(done) }()
		t.Cleanup(func() {
			command.Process.Kill()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("native software process not reaped")
			}
		})
		return command, done
	}
	command, done := start()
	stopChild := func(kill bool) {
		t.Helper()
		if kill {
			err = command.Process.Kill()
		} else {
			err = command.Process.Signal(syscall.SIGTERM)
		}
		if err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-done:
			if kill && e == nil || !kill && e != nil {
				t.Fatal("native stop outcome differs", e)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("child not reaped")
		}
	}
	var pending *sentinel.PendingRecord
	sentinelExpiryWait(t, ctx, 15*time.Second, "native FIM original absent", func() bool {
		seenMu.Lock()
		defer seenMu.Unlock()
		if seen == nil {
			return false
		}
		copy := *seen
		pending = &copy
		raw, e := server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, pending.Request.EventID, pending.SHA256)
		return e == nil && bytes.Equal(raw, pending.Canonical)
	})
	if pending.Request.FileIntegrity == nil || pending.Request.FileIntegrity.State != "complete" || len(pending.Request.FileIntegrity.Files) != 2 {
		t.Fatal("actual capture incomplete")
	}
	for _, file := range pending.Request.FileIntegrity.Files {
		if file.State != "present" || file.SHA256 != sentinelrecords.Hash([]byte("initial disposable contents")) {
			t.Fatal("actual file hash differs")
		}
	}
	stopChild(true)
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var count int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_records WHERE id=$1`, pending.Request.EventID).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			return errors.New("SQL fault committed receipt")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ciphertexts := sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record")
	if len(ciphertexts) == 0 {
		t.Fatal("unconfirmed encrypted original absent")
	}
	if _, err = owner.Exec(ctx, `DROP TRIGGER fim_disposable_receipt_fault ON sentinel_records; DROP FUNCTION fim_disposable_receipt_fault()`); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewSentinelRuntime(trust.cfg)
	if err != nil {
		t.Fatal(err)
	}
	server.Sentinel = restarted
	if !bytes.Equal(Marshal(ciphertexts), Marshal(sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record"))) {
		t.Fatal("central restart changed ciphertext")
	}
	command, done = start()
	sentinelExpiryWait(t, ctx, 15*time.Second, "FIM restart exact orphan replay failed", func() bool {
		var accepted bool
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
			accepted = e == nil && Str(row, "sha256") == pending.SHA256
			return e
		})
		return e == nil && accepted
	})
	agentPath := base + "/agents/" + issued.AgentID
	fimPath := agentPath + "/file-integrity"
	baseline := func(id, reason string, status int) Object {
		return call(reviewer, "POST", fimPath+"/"+id+"/baseline", Object{"expected_version": 1, "reason": reason}, "", status)
	}
	call(monitoringLoopActor{}, "GET", fimPath, nil, "", 401)
	for _, actor := range []monitoringLoopActor{requester, approver} {
		call(actor, "POST", fimPath+"/"+pending.Request.EventID+"/baseline", Object{"expected_version": 1, "reason": "Self review denied"}, "", 403)
	}
	var pgerr *pgconn.PgError
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_fim_snapshots", pending.Request.EventID)
		if e != nil {
			return e
		}
		row["state"], row["reviewed_by"], row["reviewed_at"], row["review_reason"], row["basis_snapshot_id"] = "baselined", reviewerID, Stamp(tx.now), "Detached baseline must fail", ""
		return tx.sentinelPut(ctx, "sentinel_fim_snapshots", row, 1)
	})
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatal("detached baseline committed", err)
	}
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
		if e != nil {
			return e
		}
		row["id"], row["receipt_id"], row["sequence"] = ID(), ID(), "1000000"
		return tx.sentinelPut(ctx, "sentinel_records", row, 0)
	})
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatal("detached FIM receipt committed", err)
	}
	initial := baseline(pending.Request.EventID, "Review actual private files", 200)
	fimTestComparison(t, initial, "not_available", "baseline_missing", "")
	baseline(pending.Request.EventID, "Review actual private files", 200)
	baseline(pending.Request.EventID, "Different retry", 412)
	// Genuine file mutations are made only in the disposable source directory.
	if err = os.WriteFile(firstPath, []byte("changed disposable contents"), 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(firstPath, 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(secondPath); err != nil {
		t.Fatal(err)
	}
	findCapture := func(predicate func(sentinelrecords.FileIntegritySnapshot) bool) string {
		t.Helper()
		var id string
		sentinelExpiryWait(t, ctx, 15*time.Second, "changed real FIM capture absent", func() bool {
			return store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				rows, e := tx.fimSummaries(ctx, issued.AgentID)
				if e != nil {
					return e
				}
				for _, row := range rows {
					r, e := server.fimOriginal(ctx, row)
					if e == nil && predicate(*r.FileIntegrity) {
						id = r.EventID
						return nil
					}
				}
				return errors.New("capture not found yet")
			}) == nil
		})
		return id
	}
	changedID := findCapture(func(s sentinelrecords.FileIntegritySnapshot) bool {
		return s.State == "complete" && s.Files[0].SHA256 == sentinelrecords.Hash([]byte("changed disposable contents")) && s.Files[0].Mode == "0644" && s.Files[1].State == "missing"
	})
	detail := call(requester, "GET", fimPath+"/"+changedID, nil, "", 200)
	changes := fimTestComparison(t, detail, "available", "", pending.Request.EventID)
	if len(changes) != 2 || !bytes.Equal(Marshal(changes[0].Kinds), Marshal([]string{"content_changed", "metadata_changed"})) || !bytes.Equal(Marshal(changes[1].Kinds), Marshal([]string{"missing"})) {
		t.Fatal("actual content/mode/missing comparison differs", changes)
	}
	incidentBody := Object{"expected_version": 1, "basis_snapshot_id": pending.Request.EventID, "summary": "Investigate actual disposable file comparison", "priority": "P3", "reason": "Explicit operator investigation; no actor attribution or acquired file contents"}
	incidentEndpoint := fimPath + "/" + changedID + "/incidents"
	// Failure after all domain/cache writes must roll back incident, audit and
	// both mutation references, without weakening their real SQL constraints.
	if _, err = owner.Exec(ctx, `CREATE FUNCTION fim_incident_commit_fault() RETURNS trigger LANGUAGE plpgsql AS $b$ BEGIN IF position('file-integrity/' IN NEW.operation)>0 THEN RAISE EXCEPTION 'explicit FIM incident COMMIT fault' USING ERRCODE='23514'; END IF; RETURN NULL; END $b$; CREATE CONSTRAINT TRIGGER fim_incident_commit_fault AFTER INSERT ON mutations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fim_incident_commit_fault()`); err != nil {
		t.Fatal(err)
	}
	call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 500)
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var incidents, audits, mutations int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE data->'sentinel_fim_reference'->>'snapshot_id'=$1`, changedID).Scan(&incidents); e != nil {
			return e
		}
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action='sentinel.fim.incident.created'`).Scan(&audits); e != nil {
			return e
		}
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM mutations WHERE operation=$1 OR operation=$1||'#comparison'`, incidentEndpoint).Scan(&mutations); e != nil {
			return e
		}
		if incidents != 0 || audits != 0 || mutations != 0 {
			return errors.New("failed incident COMMIT persisted partial reference/audit/cache")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `DROP TRIGGER fim_incident_commit_fault ON mutations; DROP FUNCTION fim_incident_commit_fault()`); err != nil {
		t.Fatal(err)
	}
	createdIncident := call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 200)
	var incident, reference Object
	if json.Unmarshal(Marshal(createdIncident["incident"]), &incident) != nil || json.Unmarshal(Marshal(createdIncident["reference"]), &reference) != nil || Str(reference, "snapshot_id") != changedID || Str(reference, "basis_snapshot_id") != pending.Request.EventID || Num(reference, "changed_path_count") != 2 || Str(incident, "owner_id") != BootstrapUser {
		t.Fatal("installed FIM incident source differs", createdIncident)
	}
	if bytes.Contains(Marshal(createdIncident), []byte(firstPath)) || bytes.Contains(Marshal(createdIncident), []byte(secondPath)) {
		t.Fatal("incident copied source paths")
	}
	ordinaryIncident := call(requester, "GET", "/api/v1/workspaces/"+CoreWorkspace+"/incidents/"+Str(incident, "id"), nil, "", 200)
	if !bytes.Equal(Marshal(ordinaryIncident["sentinel_fim_reference"]), Marshal(reference)) {
		t.Fatal("ordinary incident detail lost FIM reference")
	}
	baseline(changedID, "Review actual content and missing file", 200)
	for _, key := range []string{"fim-investigation", "fim-investigation-refreshed-browser"} {
		replayed := call(requester, "POST", incidentEndpoint, incidentBody, key, 200)
		var current Object
		json.Unmarshal(Marshal(replayed["incident"]), &current)
		if replayed["replayed"] != true || Str(current, "id") != Str(incident, "id") {
			t.Fatal("baseline advance or lost browser key duplicated incident", replayed)
		}
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var count int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE data->'sentinel_fim_reference'->>'snapshot_id'=$1`, changedID).Scan(&count); e != nil {
			return e
		}
		if count != 1 {
			return errors.New("comparison produced duplicate incidents")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Keep the original inode alive through rename to prove replacement identity.
	if err = os.Rename(firstPath, firstPath+".old"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(firstPath, []byte("replacement disposable contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(secondPath, []byte("reappeared disposable contents"), 0600); err != nil {
		t.Fatal(err)
	}
	replacedID := findCapture(func(s sentinelrecords.FileIntegritySnapshot) bool {
		return s.State == "complete" && s.Files[0].SHA256 == sentinelrecords.Hash([]byte("replacement disposable contents")) && s.Files[1].State == "present"
	})
	detail = call(requester, "GET", fimPath+"/"+replacedID, nil, "", 200)
	changes = fimTestComparison(t, detail, "available", "", changedID)
	if len(changes) != 2 || changes[0].Kinds[0] != "replaced" || changes[1].Kinds[0] != "created" {
		t.Fatal("actual replacement/reappearance comparison differs", changes)
	}
	// A budget failure is explicit partial coverage, never removal.
	if err = os.WriteFile(secondPath, bytes.Repeat([]byte("x"), 2048), 0600); err != nil {
		t.Fatal(err)
	}
	partialID := findCapture(func(s sentinelrecords.FileIntegritySnapshot) bool {
		return s.State == "partial" && s.Files[1].State == "unreadable"
	})
	detail = call(requester, "GET", fimPath+"/"+partialID, nil, "", 200)
	fimTestComparison(t, detail, "not_available", "incomplete_snapshot", changedID)
	baseline(partialID, "Partial must not advance baseline", 400)
	baseline(pending.Request.EventID, "Review actual private files", 412)
	// Stable files under a replaced parent still cannot establish removal from
	// the previous baseline's filesystem identity.
	if err = os.Rename(filesDir, filesDir+".old"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filesDir + ".old") })
	if err = os.Mkdir(filesDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{firstPath, secondPath} {
		if err = os.WriteFile(path, []byte("changed parent disposable contents"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	parentID := findCapture(func(s sentinelrecords.FileIntegritySnapshot) bool {
		return s.State == "complete" && s.Files[0].ParentInode != pending.Request.FileIntegrity.Files[0].ParentInode
	})
	detail = call(requester, "GET", fimPath+"/"+parentID, nil, "", 200)
	fimTestComparison(t, detail, "not_available", "parent_changed", changedID)
	stopChild(false)
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err := sentinel.NewClient(cp, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	queueHealth := sentinel.QueueStats{MaxBytes: 16 << 20, MaxEvents: 64, State: "ready"}
	fimHealth := sentinel.FIMHealth{ObservedAt: time.Now().UTC(), State: "captured", CollectionState: "complete", FileCount: 2, PolicySHA256: pending.Request.FileIntegrity.PolicySHA256, Queue: queueHealth}
	heartbeatRequest := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: pending.Request.ProducerID, ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: issued.ConfigSHA256, Queue: queueHealth, FileIntegrity: &fimHealth}
	// The real daemon has advertised permanent metric/typed accounting. A
	// hand-built family-health fixture must not downgrade either ledger.
	var reportedQueue, reportedRecordsQueue sentinel.QueueStats
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(Marshal(agent["reported_queue"]), &reportedQueue); err != nil {
			return err
		}
		return json.Unmarshal(Marshal(agent["reported_records_queue"]), &reportedRecordsQueue)
	}); err != nil {
		t.Fatal("actual native queue accounting unavailable", err)
	}
	if reportedQueue.CapacityAccounting == nil || reportedRecordsQueue.TypedCapacityAccounting == nil {
		t.Fatal("actual daemon did not advertise permanent queue accounting")
	}
	if _, err = client.Heartbeat(ctx, heartbeatRequest); err == nil {
		t.Fatal("family health fixture erased permanent queue accounting")
	}
	heartbeatRequest.Queue, heartbeatRequest.RecordsQueue = reportedQueue, &reportedRecordsQueue
	if _, err = client.Heartbeat(ctx, heartbeatRequest); err != nil {
		t.Fatal("installed FIM heartbeat rejected", err)
	}
	fimHealth.PolicySHA256 = strings.Repeat("1", 64)
	if _, err = client.Heartbeat(ctx, heartbeatRequest); err == nil {
		t.Fatal("forged installed FIM health policy accepted")
	}
	receipt, err := client.SendRecord(ctx, pending)
	if err != nil || !sentinelrecords.Matches(receipt, pending.Request, pending.SHA256) {
		t.Fatal("FIM exact receipt replay differs", err)
	}
	for _, mutate := range []func(*sentinelrecords.Request){func(r *sentinelrecords.Request) { r.EventID = ID() }, func(r *sentinelrecords.Request) {
		r.EventID, r.Sequence = ID(), "999999"
		r.ObservedAt = identity.Certificate.Leaf.NotBefore.Add(-time.Second)
	}} {
		r := pending.Request
		mutate(&r)
		raw, e := sentinelrecords.Canonical(r)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = client.SendRecord(ctx, &sentinel.PendingRecord{Request: r, Canonical: raw, SHA256: sentinelrecords.Hash(raw)}); e == nil {
			t.Fatal("sequence/capture negative accepted")
		}
	}
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='["Different disposable site"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, reviewerID, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	call(reviewer, "GET", fimPath, nil, "", 404)
	call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 404)
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='[]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, reviewerID, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	for _, actorID := range []string{reviewerID, approverID} {
		if _, err = owner.Exec(ctx, `UPDATE memberships SET role='operator' WHERE user_id=$1 AND workspace_id=$2`, actorID, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
		call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 404)
		if _, err = owner.Exec(ctx, `UPDATE memberships SET role='lead' WHERE user_id=$1 AND workspace_id=$2`, actorID, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"sentinel_records", "sentinel_fim_snapshots", "sentinel_fim_baselines"} {
		var forced bool
		if err = store.Pool.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid=$1::regclass`, table).Scan(&forced); err != nil || !forced {
			t.Fatal("forced RLS absent", table, err)
		}
		for _, scope := range []string{"", LabWorkspace} {
			tx, e := store.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			_, e = tx.Exec(ctx, `SELECT set_config('app.workspace_id',$1,true)`, scope)
			var n int
			if e == nil {
				e = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n)
			}
			tx.Rollback(ctx)
			if e != nil || n != 0 {
				t.Fatal("FIM RLS leaked", table, e)
			}
		}
	}
	for _, sql := range []string{`UPDATE sentinel_records SET data=data WHERE id=$1`, `DELETE FROM sentinel_records WHERE id=$1`, `DELETE FROM sentinel_fim_snapshots WHERE id=$1`} {
		err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, e := tx.sql.Exec(ctx, sql, pending.Request.EventID); return e })
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatal("immutable FIM mutation allowed", err)
		}
	}
	// Wrong-category projections are denied before COMMIT in both directions.
	for _, table := range []string{"sentinel_software_snapshots", "sentinel_fim_snapshots"} {
		err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, e := tx.sentinelGet(ctx, "sentinel_fim_snapshots", pending.Request.EventID)
			if e != nil {
				return e
			}
			if table == "sentinel_software_snapshots" {
				row["state"], row["manager"], row["package_count"], row["scope_sha256"] = "pending", "dpkg", 2, strings.Repeat("9", 64)
				return tx.sentinelPut(ctx, table, row, 0)
			}
			var raw []byte
			if e = tx.sql.QueryRow(ctx, `SELECT data FROM sentinel_software_snapshots WHERE agent_id=$1 LIMIT 1`, issued.AgentID).Scan(&raw); e != nil {
				return e
			}
			var software Object
			if e = json.Unmarshal(raw, &software); e != nil {
				return e
			}
			row["id"], row["sha256"], row["observed_at"], row["received_at"], row["state"] = software["id"], software["sha256"], software["observed_at"], software["received_at"], "pending"
			return tx.sentinelPut(ctx, table, row, 0)
		})
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatal("category projection accepted", table, err)
		}
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, ownerURL.String(), "", ""); err != nil {
		t.Fatal("schema30 replay failed", err)
	}
	disabled := strings.Replace(strings.Replace(managed, "revision: 1", "revision: 2", 1), "file_integrity:\n  enabled: true", "file_integrity:\n  enabled: false", 1)
	call(requester, "POST", agentPath+"/configurations", Object{"configuration_yaml": disabled}, "fim-disable", 201)
	call(approver, "POST", agentPath+"/configurations/2/approve", Object{}, "", 200)
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("disabled scope replay accepted")
	}
	baseline(changedID, "Review actual content and missing file", 401)
	call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 401)
	call(requester, "GET", fimPath+"/"+pending.Request.EventID, nil, "", 200)
	call(requester, "POST", agentPath+"/revoke", Object{"reason": "Disposable FIM verification complete"}, "", 200)
	call(requester, "POST", incidentEndpoint, incidentBody, "fim-investigation", 401)
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("revoked FIM source accepted")
	}
	raw, err := server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, pending.Request.EventID, pending.SHA256)
	if err != nil || !bytes.Equal(raw, pending.Canonical) {
		t.Fatal("revocation lost exact original", err)
	}
	t.Log("actual native private-file hashes/content/mode/replacement/missing/reappearance/budget failure, mTLS/non-owner PostgreSQL30, SIGKILL/orphan/replay, independent baseline/atomic pointer/RLS/category/replay/disable/revoke and explicit incident/reference/COMMIT rollback/exact retry/current reviewer fences passed; no production operation")
}
