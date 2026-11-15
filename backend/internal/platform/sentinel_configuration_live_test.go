package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelApprovedConfigurationInstalled(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_CONFIGURATION") != "disposable-lab" {
		t.Skip("requires scripts/run-sentinel-installed-release.py configuration mode")
	}
	if os.Geteuid() == 0 || !filepath.IsAbs(os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")) {
		t.Fatal("owned non-root lab and native binary required")
	}
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy_%t", legacy), func(t *testing.T) {
			sentinelInstalledConfiguration(t, legacy)
		})
	}
}

func sentinelInstalledConfiguration(t *testing.T, legacy bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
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
	var offline, holdSamples atomic.Bool
	holdSamples.Store(true)
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() || holdSamples.Load() && strings.HasSuffix(r.URL.Path, "/samples") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		server.ServeHTTP(w, r)
	})
	requester := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	operator := host.Client()
	operator.Timeout = 5 * time.Second
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, path string, body Object, status int) Object {
		return monitoringLoopCall(t, ctx, operator, host.URL, actor, "POST", path, body, 0, "", status)
	}
	site := "Explicit configuration acceptance lab"
	managed := "schema_version: 1\nrevision: 1\nsystem: {enabled: true, interval: 1s, timeout: 1s, filesystems: []}\n"
	source := call(requester, base+"/connectors", Object{"name": "Configuration lab", "kind": "telegraf", "site": site}, 201)
	asset := call(requester, base+"/assets", Object{"name": "Configuration lab host", "source_id": "lab:configuration", "connector_id": source["id"], "site": site, "type": "server"}, 201)
	proposal := call(requester, base+"/sentinel/enrollments", Object{"site": site, "asset_id": asset["id"], "hostname": "config-lab", "configuration_yaml": managed}, 201)
	approval := call(reviewer, base+"/sentinel/enrollments/"+Str(proposal, "id")+"/approve", Object{}, 200)
	dir := t.TempDir()
	cp := sentinelEndpointConfig(t, host, trust)
	cp.IdentityDirectory, cp.ServerCAFile, cp.MaxBytesPerSecond = filepath.Join(dir, "identity"), filepath.Join(dir, "ca.pem"), 8<<20
	ca, err := os.ReadFile(trust.capath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cp.ServerCAFile, ca, 0600); err != nil {
		t.Fatal(err)
	}
	local, _, err := sentinel.ParseManagedConfig([]byte(managed))
	if err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &cp
	local.Queue = &sentinel.QueueConfig{Directory: filepath.Join(dir, "samples"), MaxBytes: 16 << 20, MaxEvents: 100, ReserveBytes: 1 << 20}
	raw, err := yaml.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "agent.yaml")
	token := filepath.Join(dir, "token")
	if err = os.WriteFile(config, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(token, []byte(Str(approval, "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	binary := os.Getenv("NOC_TEST_SENTINEL_LOG_BINARY")
	cli := func(args ...string) {
		command := exec.CommandContext(ctx, binary, args...)
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC", "GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("owned native CLI failed: %v %s", err, out)
		}
	}
	cli("enroll", "--config", config, "--token-file", token, "--hostname", "config-lab")
	identity, err := sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	agentID := identity.Enrollment.AgentID
	firstFingerprint := identity.CertificateSHA256
	client, err := sentinel.NewClient(cp, identity)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := client.Configuration(ctx)
	client.Close()
	identity.Close()
	if err != nil || first.Approval == nil {
		t.Fatal("installed authority did not sign", err)
	}
	cache := filepath.Join(cp.IdentityDirectory, "applied.yaml")
	if legacy {
		if err = os.WriteFile(cache, []byte(managed), 0600); err != nil {
			t.Fatal(err)
		}
		offline.Store(true)
		command := exec.CommandContext(ctx, binary, "run", "--config", config)
		out, e := command.CombinedOutput()
		if e == nil || !strings.Contains(string(out), "sentinel_enrolled_runtime_failed") {
			t.Fatal("unsigned offline cache was accepted", e)
		}
		bytes, e := os.ReadFile(cache)
		if e != nil || string(bytes) != managed {
			t.Fatal("offline legacy refusal changed cache", e)
		}
		offline.Store(false)
	}
	type child struct {
		command *exec.Cmd
		done    chan error
		log     string
	}
	start := func(name string) child {
		path := filepath.Join(dir, name+".log")
		log, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		command := exec.CommandContext(ctx, binary, "run", "--config", config)
		command.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC", "GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
		command.Stdout, command.Stderr = log, log
		if e = command.Start(); e != nil {
			log.Close()
			t.Fatal(e)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait(); log.Close() }()
		t.Cleanup(func() { command.Process.Kill() })
		return child{command, done, path}
	}
	stop := func(c child) {
		if e := c.command.Process.Signal(syscall.SIGTERM); e != nil {
			t.Fatal(e)
		}
		select {
		case e := <-c.done:
			if e != nil {
				out, _ := os.ReadFile(c.log)
				t.Fatalf("native stop failed: %v %s", e, out)
			}
		case <-time.After(5 * time.Second):
			c.command.Process.Kill()
			<-c.done
			t.Fatal("owned native child not reaped")
		}
	}
	waitApplied := func(c child, revision string) {
		defer func() {
			if t.Failed() {
				_ = c.command.Process.Signal(syscall.SIGQUIT)
				time.Sleep(100 * time.Millisecond)
				out, _ := os.ReadFile(c.log)
				t.Logf("owned native diagnostics: %s", out)
			}
		}()
		sentinelExpiryWait(t, ctx, 25*time.Second, "native configuration did not apply", func() bool {
			out, _ := os.ReadFile(c.log)
			for _, line := range strings.Split(string(out), "\n") {
				var health sentinel.RuntimeHealth
				if json.Unmarshal([]byte(line), &health) == nil && health.AppliedRevision == revision {
					return true
				}
			}
			return false
		})
	}
	sampleHashes := func() map[string]string {
		result := map[string]string{}
		entries, e := os.ReadDir(local.Queue.Directory)
		if e != nil {
			return result
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".sample") {
				bytes, e := os.ReadFile(filepath.Join(local.Queue.Directory, entry.Name()))
				if e != nil {
					t.Fatal(e)
				}
				result[entry.Name()] = sentinel.PayloadSHA256(bytes)
			}
		}
		return result
	}
	firstRun := start("first")
	waitApplied(firstRun, "1")
	sentinelExpiryWait(t, ctx, 5*time.Second, "native retained original missing", func() bool { return len(sampleHashes()) > 0 })
	stop(firstRun)
	cacheRaw, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	var signed sentinel.ConfigurationResponse
	if err = sentinel.DecodeStrictJSON(cacheRaw, &signed, sentinel.MaxApprovedConfigurationBytes); err != nil || signed.Approval == nil {
		t.Fatal("cache not signed", err)
	}
	originals := sampleHashes()
	keyPath := filepath.Join(local.Queue.Directory, "state.json")
	queueBefore, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	var stateBefore map[string]any
	if err = json.Unmarshal(queueBefore, &stateBefore); err != nil {
		t.Fatal(err)
	}
	agentPath := base + "/sentinel/agents/" + agentID
	managed2 := strings.Replace(managed, "revision: 1", "revision: 2", 1)
	call(requester, agentPath+"/configurations", Object{"configuration_yaml": managed2}, 201)
	call(requester, agentPath+"/configurations/2/approve", Object{}, 403)
	call(reviewer, agentPath+"/configurations/2/approve", Object{}, 200)
	cli("renew", "--config", config)
	identity, err = sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Generation() != "2" || identity.CertificateSHA256 == firstFingerprint || identity.Enrollment.ConfigRevision != "2" {
		t.Fatal("actual renewed identity/desired configuration missing")
	}
	identity.Close()
	offline.Store(true)
	secondRun := start("offline-renewed")
	waitApplied(secondRun, "1")
	stop(secondRun)
	bytes, err := os.ReadFile(cache)
	if err != nil || !reflect.DeepEqual(cacheRaw, bytes) {
		t.Fatal("renewal/offline restart changed retained signed cache", err)
	}
	for name, hash := range originals {
		if sampleHashes()[name] != hash {
			t.Fatal("renewal rewrote retained ciphertext", name)
		}
	}
	queueAfter, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	var stateAfter map[string]any
	if err = json.Unmarshal(queueAfter, &stateAfter); err != nil {
		t.Fatal(err)
	}
	if stateBefore["key"] != stateAfter["key"] || stateBefore["producer_id"] != stateAfter["producer_id"] {
		t.Fatal("renewal changed queue key/producer")
	}
	offline.Store(false)
	holdSamples.Store(false)
	thirdRun := start("current")
	waitApplied(thirdRun, "2")
	sentinelExpiryWait(t, ctx, 8*time.Second, "actual retained SQL receipts missing", func() bool {
		count := 0
		e := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.sql.QueryRow(ctx, `SELECT count(*) FROM sentinel_samples WHERE agent_id=$1`, agentID).Scan(&count)
		})
		return e == nil && count >= len(originals)
	})
	stop(thirdRun)
	identity, err = sentinel.LoadIdentity(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err = sentinel.NewClient(cp, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if e := client.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: "1", SHA256: first.SHA256, State: "applied"}); e == nil {
		t.Fatal("installed stale ACK accepted")
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_agents", agentID)
		if e != nil {
			return e
		}
		if Str(row, "applied_config_revision") != "2" {
			return fmt.Errorf("SQL applied revision regressed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	call(requester, agentPath+"/revoke", Object{"reason": "explicit disposable acceptance denial"}, 200)
	if _, _, err = client.Configuration(ctx); err == nil {
		t.Fatal("installed revoked identity read configuration")
	}
	result := Object{"legacy": legacy, "actual_native_process": true, "non_owner_postgresql": true,
		"signed_cache": true, "unsigned_offline_denied": legacy, "renewal_before_apply_restart": true,
		"immutable_originals": len(originals), "queue_key_producer_preserved": true,
		"applied_high_water": true, "revocation_denied": true, "graceful_children_reaped": true}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("SENTINEL_CONFIGURATION_INSTALLED " + string(encoded))
}
