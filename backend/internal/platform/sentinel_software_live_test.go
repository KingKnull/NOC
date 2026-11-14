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

// The first snapshot is collected from the actual read-only host dpkg database
// by a separate native process. Subsequent changed/partial/older snapshots are
// explicitly synthetic fixtures; no package installation or host write occurs.
func TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_SOFTWARE") != "disposable-lab" {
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
	if _, err = owner.Exec(ctx, `INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,'Independent software reviewer','local',$2)`, reviewerID, reviewerID); err != nil {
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
					if seen == nil {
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
	site := "Disposable software inventory site"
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
	managed := strings.Replace(softwareTestManaged, "system: {enabled: false}", "system: {enabled: true, interval: 1s, timeout: 1s}", 1)
	proposal := call(requester, "POST", base+"/enrollments", Object{"asset_id": assetID, "site": site, "hostname": "software-installed-host", "configuration_yaml": managed}, "software-enroll", 201)
	approved := call(approver, "POST", base+"/enrollments/"+Str(proposal, "id")+"/approve", Object{}, "", 200)
	cp := sentinelEndpointConfig(t, host, trust)
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")
	if err = os.WriteFile(tokenPath, []byte(Str(approved, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(ctx, cp, tokenPath, "software-installed-host")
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
	configRaw, _ := yaml.Marshal(local)
	configPath := filepath.Join(dir, "agent.yaml")
	if err = os.WriteFile(configPath, configRaw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `CREATE FUNCTION software_disposable_receipt_fault() RETURNS trigger LANGUAGE plpgsql AS $b$ BEGIN RAISE EXCEPTION 'explicit software receipt fault'; END $b$; CREATE TRIGGER software_disposable_receipt_fault BEFORE INSERT ON sentinel_records FOR EACH ROW EXECUTE FUNCTION software_disposable_receipt_fault()`); err != nil {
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
	var pending *sentinel.PendingRecord
	sentinelExpiryWait(t, ctx, 15*time.Second, "actual daemon did not capture dpkg original", func() bool {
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
	if pending.Request.Software.State != "complete" || len(pending.Request.Software.Packages) == 0 {
		t.Fatal("actual host coverage was not complete")
	}
	// A healthy numeric producer must not accelerate retrying the poisoned typed
	// head. Exercise the separate backoff against genuine SQL failures for 6s.
	observationStart := time.Now()
	sentinelExpiryWait(t, ctx, 8*time.Second, "bounded backoff observation did not finish", func() bool { return time.Since(observationStart) >= 6*time.Second })
	if attempts := recordAttempts.Load(); attempts < 2 || attempts > 4 {
		t.Fatal("typed retries ignored independent bounded backoff", attempts)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var samples int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1`, issued.AgentID).Scan(&samples); e != nil {
			return e
		}
		if samples < 2 {
			return errors.New("typed outage starved healthy numeric delivery")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("SIGKILL unexpectedly succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("killed child not reaped")
	}
	ciphertexts := sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record")
	if len(ciphertexts) != 1 {
		t.Fatal("unconfirmed original not retained as one encrypted queue item", len(ciphertexts))
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var receipts, snapshots int
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_records WHERE id=$1`, pending.Request.EventID).Scan(&receipts); e != nil {
			return e
		}
		if e := tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_software_snapshots WHERE id=$1`, pending.Request.EventID).Scan(&snapshots); e != nil {
			return e
		}
		if receipts != 0 || snapshots != 0 {
			return errors.New("SQL fault committed partial typed evidence")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `DROP TRIGGER software_disposable_receipt_fault ON sentinel_records; DROP FUNCTION software_disposable_receipt_fault()`); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewSentinelRuntime(trust.cfg)
	if err != nil {
		t.Fatal(err)
	}
	server.Sentinel = restarted
	if got := sentinelQueueFiles(t, local.RecordsQueue.Directory, "*.record"); !bytes.Equal(Marshal(got), Marshal(ciphertexts)) {
		t.Fatal("central restart rewrote endpoint ciphertext")
	}
	command, done = start()
	sentinelExpiryWait(t, ctx, 15*time.Second, "restarted daemon failed exact orphan replay", func() bool {
		var accepted bool
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
			accepted = e == nil && Str(row, "sha256") == pending.SHA256
			return e
		})
		return e == nil && accepted
	})
	sentinelExpiryWait(t, ctx, 5*time.Second, "committed record not acknowledged by daemon", func() bool {
		files, _ := filepath.Glob(filepath.Join(local.RecordsQueue.Directory, "*.record"))
		for _, p := range files {
			if filepath.Base(p) == "00000000000000000001.record" {
				return false
			}
		}
		return true
	})
	if err = command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("native graceful stop failed", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("native graceful stop not reaped")
	}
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
	queue, err := sentinel.OpenRecordOutbox(*local.RecordsQueue, issued.AgentID, pending.Request.ProducerID, identity.CertificateSHA256, identity.History())
	if err != nil {
		t.Fatal(err)
	}
	defer queue.Close()
	receipt, err := client.SendRecord(ctx, pending)
	if err != nil || !sentinelrecords.Matches(receipt, pending.Request, pending.SHA256) {
		t.Fatal("exact process receipt replay failed", err)
	}
	for _, mutate := range []func(*sentinelrecords.Request){
		func(r *sentinelrecords.Request) { r.EventID = ID() }, // same persistent sequence, different event
		func(r *sentinelrecords.Request) {
			r.EventID, r.Sequence = ID(), "999999"
			r.ObservedAt = identity.Certificate.Leaf.NotBefore.Add(-time.Second)
		},
	} {
		request := pending.Request
		mutate(&request)
		canonical, e := sentinelrecords.Canonical(request)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = client.SendRecord(ctx, &sentinel.PendingRecord{Request: request, Canonical: canonical, SHA256: sentinelrecords.Hash(canonical)}); e == nil {
			t.Fatal("conflicting sequence or unauthorized capture time accepted")
		}
	}
	raw, err := server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, pending.Request.EventID, pending.SHA256)
	if err != nil || !bytes.Equal(raw, pending.Canonical) {
		t.Fatal("central restarted original differs", err)
	}
	agentPath := base + "/agents/" + issued.AgentID
	softwarePath := agentPath + "/software"
	call(monitoringLoopActor{}, "GET", softwarePath, nil, "", 401)
	call(requester, "POST", softwarePath+"/"+pending.Request.EventID+"/publish", Object{"expected_version": 1, "reason": "Self review denied"}, "", 403)
	call(approver, "POST", softwarePath+"/"+pending.Request.EventID+"/publish", Object{"expected_version": 1, "reason": "Config approver review denied"}, "", 403)
	// A runtime SQL caller cannot commit review without the publication pointer.
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_software_snapshots", pending.Request.EventID)
		if e != nil {
			return e
		}
		row["state"], row["reviewed_by"], row["reviewed_at"], row["review_reason"], row["basis_snapshot_id"] = "published", reviewerID, Stamp(tx.now), "Missing pointer must roll back", ""
		return tx.sentinelPut(ctx, "sentinel_software_snapshots", row, 1)
	})
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatal("detached publication committed", err)
	}
	// Conversely, a receipt cannot commit without its matching snapshot.
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_records", pending.Request.EventID)
		if e != nil {
			return e
		}
		row["id"], row["receipt_id"], row["sequence"] = ID(), ID(), "1000000"
		return tx.sentinelPut(ctx, "sentinel_records", row, 0)
	})
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatal("detached receipt committed", err)
	}
	publish := func(id, reason string, status int) Object {
		return call(reviewer, "POST", softwarePath+"/"+id+"/publish", Object{"expected_version": 1, "reason": reason}, "", status)
	}
	initial := publish(pending.Request.EventID, "Review actual host metadata", 200)
	var delta softwareDelta
	if json.Unmarshal(Marshal(initial["delta"]), &delta) != nil || len(delta.Added) != len(pending.Request.Software.Packages) || len(delta.Absent) != 0 || delta.BasisSnapshotID != "" {
		t.Fatal("actual initial baseline invented removal")
	}
	publish(pending.Request.EventID, "Review actual host metadata", 200)
	publish(pending.Request.EventID, "Different retry reason", 412)
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='["Different disposable site"]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, reviewerID, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	call(reviewer, "GET", softwarePath, nil, "", 404)
	publish(pending.Request.EventID, "Review actual host metadata", 404)
	if _, err = owner.Exec(ctx, `UPDATE memberships SET sites='[]'::jsonb WHERE user_id=$1 AND workspace_id=$2`, reviewerID, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	// Drain any additional genuine startup captures before synthetic fixtures.
	for queue.Stats().Events > 0 {
		if _, err = client.DeliverRecord(ctx, queue); err != nil {
			t.Fatal(err)
		}
	}
	packages := append([]sentinelrecords.Package{}, pending.Request.Software.Packages...)
	if len(packages) < 2 {
		t.Fatal("test requires at least two actual package observations")
	}
	packages[0].Version = "9:99.0~explicit-fixture"
	fixtureRequest := softwareRequest(issued.ConfigSHA256, packages[:len(packages)-1], pending.Request.ObservedAt.Add(time.Second))
	second, err := queue.Enqueue(ctx, fixtureRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.DeliverRecord(ctx, queue); err != nil {
		t.Fatal(err)
	}
	current := publish(second.EventID, "Review explicitly synthetic delta fixture", 200)
	if json.Unmarshal(Marshal(current["delta"]), &delta) != nil || len(delta.Changed) != 1 || len(delta.Absent) != 1 || delta.BasisSnapshotID != pending.Request.EventID || delta.Changed[0].After.Version != "9:99.0~explicit-fixture" {
		t.Fatal("reviewed exact fixture delta differs")
	}
	older, err := queue.Enqueue(ctx, softwareRequest(issued.ConfigSHA256, []sentinelrecords.Package{}, pending.Request.ObservedAt))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.DeliverRecord(ctx, queue); err != nil {
		t.Fatal(err)
	}
	publish(older.EventID, "Older snapshot cannot replace current", 412)
	partialRequest := softwareRequest(issued.ConfigSHA256, []sentinelrecords.Package{}, pending.Request.ObservedAt.Add(2*time.Second))
	partialRequest.Software.State, partialRequest.Software.Reason, partialRequest.Software.SourceGeneration = "partial", "source_changed", ""
	partial, err := queue.Enqueue(ctx, partialRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.DeliverRecord(ctx, queue); err != nil {
		t.Fatal(err)
	}
	detail := call(requester, "GET", softwarePath+"/"+partial.EventID, nil, "", 200)
	if json.Unmarshal(Marshal(detail["delta"]), &delta) != nil || delta.State != "not_available" || len(delta.Absent) != 0 {
		t.Fatal("partial fixture inferred removal")
	}
	publish(partial.EventID, "Partial must not publish", 400)
	for _, table := range []string{"sentinel_records", "sentinel_software_snapshots", "sentinel_software_publications"} {
		var forced bool
		if err = store.Pool.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid=$1::regclass`, table).Scan(&forced); err != nil || !forced {
			t.Fatal("typed forced RLS absent", table, err)
		}
		for _, scope := range []string{"", LabWorkspace} {
			tx, e := store.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			_, e = tx.Exec(ctx, `SELECT set_config('app.workspace_id',$1,true)`, scope)
			var count int
			if e == nil {
				e = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count)
			}
			tx.Rollback(ctx)
			if e != nil || count != 0 {
				t.Fatal("typed RLS leaked", table, e)
			}
		}
	}
	for _, query := range []string{`UPDATE sentinel_records SET data=data WHERE id=$1`, `DELETE FROM sentinel_records WHERE id=$1`, `DELETE FROM sentinel_software_snapshots WHERE id=$1`} {
		err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, e := tx.sql.Exec(ctx, query, pending.Request.EventID); return e })
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatal("immutable typed provenance mutation allowed", err)
		}
	}
	if err = store.SchemaReady(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, ownerURL.String(), "", ""); err != nil {
		t.Fatal("current schema replay failed", err)
	}
	disabled := strings.Replace(strings.Replace(managed, "revision: 1", "revision: 2", 1), "software_inventory: {enabled: true}", "software_inventory: {enabled: false}", 1)
	call(requester, "POST", agentPath+"/configurations", Object{"configuration_yaml": disabled}, "software-disable", 201)
	call(approver, "POST", agentPath+"/configurations/2/approve", Object{}, "", 200)
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("disabled current scope accepted historical replay")
	}
	publish(second.EventID, "Review explicitly synthetic delta fixture", 401)
	call(requester, "GET", softwarePath+"/"+pending.Request.EventID, nil, "", 200)
	call(requester, "POST", agentPath+"/revoke", Object{"reason": "Disposable software verification complete"}, "", 200)
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("revoked typed source accepted record")
	}
	raw, err = server.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, issued.AgentID, pending.Request.EventID, pending.SHA256)
	if err != nil || !bytes.Equal(raw, pending.Canonical) {
		t.Fatal("revocation lost exact original", err)
	}
	t.Logf("actual native process dpkg packages=%d; SIGKILL/restart, encrypted orphan replay, exact receipt, independent review, synthetic delta/partial/order negatives, non-owner PostgreSQL29 RLS/atomic publication/schema replay/disable/revoke passed", len(pending.Request.Software.Packages))
}
