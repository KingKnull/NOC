package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/sentinel"
)

// Lab relay: the actual API receives and authenticates the same disposable leaf
// certificate. It never receives a trusted identity header. The relay's custody
// of this test key is explicitly outside installed TLS/IdP qualification.
type sentinelStandaloneProcess struct {
	t                           *testing.T
	ctx                         context.Context
	dir, operatorURL, nativeURL string
	command                     *exec.Cmd
	admin                       *pgx.Conn
	role                        string
	mu                          sync.Mutex
	certificate                 tls.Certificate
	native, anonymous, operator *http.Client
	snapshots                   []Object
}

func startSentinelStandaloneAPI(t *testing.T, ctx context.Context, store *Store, trust sentinelTestTrust, dir string, host *httptest.Server, vlOrigin, password string) *sentinelStandaloneProcess {
	t.Helper()
	binary := os.Getenv("NOC_TEST_SENTINEL_API_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("explicit actual standalone API executable required")
	}
	port := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := l.Addr().String()
		l.Close()
		return address
	}
	operatorAddress, nativeAddress := port(), port()
	issuer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		origin := "https://" + r.Host
		respond(w, 200, Object{"issuer": origin, "authorization_endpoint": origin + "/authorize", "token_endpoint": origin + "/token", "jwks_uri": origin + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	}))
	t.Cleanup(issuer.Close)
	write := func(name string, raw []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	copyFile := func(name, source string) string {
		raw, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		return write(name, raw)
	}
	serverCertificate := host.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(serverCertificate.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath := write("api-server.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverCertificate.Certificate[0]}))
	keyPath := write("api-server-key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
	caPath := copyFile("api-ca.pem", trust.cfg.CACertFile)
	caKeyPath := copyFile("api-ca-key.pem", trust.cfg.CAKeyFile)
	storagePath := copyFile("api-storage-key", trust.cfg.StorageKeyFile)
	issuerCA := write("fixture-issuer-ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuer.Certificate().Raw}))
	poolCfg := store.Pool.Config().ConnConfig
	dsn := poolCfg.ConnString()
	adminURL, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	adminURL.Path = "/" + poolCfg.Database
	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatal("owned profiling administrator unavailable")
	}
	if _, err := admin.Exec(ctx, "CREATE EXTENSION pg_stat_statements"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "SELECT pg_stat_statements_reset()"); err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	newClient := func() *http.Client {
		return &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	p := &sentinelStandaloneProcess{t: t, ctx: ctx, dir: dir, operatorURL: "http://" + operatorAddress, nativeURL: "https://" + nativeAddress, admin: admin, role: poolCfg.User, anonymous: newClient(), operator: newClient()}
	p.command = exec.CommandContext(ctx, binary)
	// Inherited deployment settings must never target real integrations.
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "NOC_") && !strings.HasPrefix(value, "PG") && !strings.HasPrefix(value, "SSL_CERT_") {
			p.command.Env = append(p.command.Env, value)
		}
	}
	settings := map[string]string{
		"NOC_DATABASE_URL": dsn, "NOC_ADDR": operatorAddress, "NOC_PUBLIC_URL": host.URL,
		"NOC_DEV_MODE": "0", "NOC_AUTH_MODE": "oidc", "NOC_OIDC_ISSUER": issuer.URL, "NOC_OIDC_CLIENT_ID": "labelled-lab-fixture", "SSL_CERT_FILE": issuerCA,
		"NOC_SENTINEL_ADDR": nativeAddress, "NOC_SENTINEL_SERVER_CERT_FILE": certPath, "NOC_SENTINEL_SERVER_KEY_FILE": keyPath,
		"NOC_SENTINEL_CA_CERT_FILE": caPath, "NOC_SENTINEL_CA_KEY_FILE": caKeyPath, "NOC_SENTINEL_JOURNAL_DIR": filepath.Join(dir, "api-samples"), "NOC_SENTINEL_STORAGE_KEY_FILE": storagePath,
		"NOC_LOGS_URL": vlOrigin, "NOC_LOGS_PASSWORD": password, "NOC_LOGS_ALLOWED_HOSTS": "127.0.0.1", "NOC_LOGS_ALLOW_INTERNAL_HTTP": "1",
		"NOC_LOGS_STORAGE_KEY_FILE": filepath.Join(dir, "logs-storage-key"), "NOC_LOGS_SPOOL_DIR": filepath.Join(dir, "originals"),
		"NOC_LOGS_SPOOL_MAX_BYTES": "134217728", "NOC_LOGS_SPOOL_MAX_EVENTS": "30000", "NOC_LOGS_WORKSPACE_MAX_BYTES": "134217728", "NOC_LOGS_WORKSPACE_MAX_EVENTS": "30000",
	}
	for k, v := range settings {
		p.command.Env = append(p.command.Env, k+"="+v)
	}
	log, err := os.OpenFile(filepath.Join(dir, "standalone-api.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	p.command.Stdout, p.command.Stderr = log, log
	if err := p.command.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.command.Wait(); log.Close() }()
	t.Cleanup(func() {
		p.command.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(12 * time.Second):
			p.command.Process.Kill()
			<-done
			t.Error("standalone API shutdown exceeded its bound")
		}
		p.snapshot("api-stopped")
		backupCtx, backupCancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer backupCancel()
		backupPath := filepath.Join(dir, "standalone-final.dump")
		backup := exec.CommandContext(backupCtx, "/usr/lib/postgresql/17/bin/pg_dump", "--format=custom", "--file="+backupPath, "--dbname="+adminURL.String())
		if out, err := backup.CombinedOutput(); err != nil {
			t.Errorf("owned standalone SQL snapshot failed: %v %s", err, out)
		} else {
			os.Chmod(backupPath, 0600)
			raw, err := os.ReadFile(backupPath)
			if err != nil {
				t.Error(err)
			} else {
				sum := sha256.Sum256(raw)
				if err := os.WriteFile(filepath.Join(dir, "standalone-final-dump.json"), Marshal(Object{"database": poolCfg.Database, "runtime_role": poolCfg.User, "dump_sha256": hex.EncodeToString(sum[:]), "bytes": len(raw), "api_stopped": true}), 0600); err != nil {
					t.Error(err)
				}
			}
		}
		for _, c := range []*http.Client{p.native, p.anonymous, p.operator} {
			if c != nil {
				c.CloseIdleConnections()
			}
		}
		admin.Close(context.Background())
	})
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := p.operator.Get(p.operatorURL + "/health/live")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		select {
		case err := <-done:
			done <- err
			t.Fatal("standalone API exited before readiness; inspect private API log")
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("standalone API live endpoint unavailable")
		}
		time.Sleep(100 * time.Millisecond)
	}
	p.snapshot("api-started")
	return p
}

func (p *sentinelStandaloneProcess) setIdentity(identity *sentinel.Identity) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.certificate = identity.Certificate
	transport := p.anonymous.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.Certificates = []tls.Certificate{identity.Certificate}
	p.native = &http.Client{Timeout: 25 * time.Second, Transport: transport, CheckRedirect: p.anonymous.CheckRedirect}
}

func (p *sentinelStandaloneProcess) verifyNativeDenials(identity *sentinel.Identity) []Object {
	p.t.Helper()
	foreign, missing := ID(), ID()
	if _, err := p.admin.Exec(p.ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Labelled foreign native workspace')", foreign); err != nil {
		p.t.Fatal(err)
	}
	base := "/api/v1/sentinel/" + identity.Enrollment.WorkspaceID + "/agents/" + identity.Enrollment.AgentID
	payload := Object{"source_id": identity.Enrollment.SourceID, "events": []Object{{"event_id": "labelled-denied-probe", "raw_message": "labelled development denied probe"}}}
	cases := []Object{}
	request := func(label string, client *http.Client, method, path string, body Object, headers map[string]string, status int) {
		r, err := http.NewRequestWithContext(p.ctx, method, p.nativeURL+path, bytes.NewReader(Marshal(body)))
		if err != nil {
			p.t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		resp, err := client.Do(r)
		if err != nil {
			p.t.Fatal("actual direct native denial unavailable", err)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
		resp.Body.Close()
		if err != nil || resp.StatusCode != status {
			p.t.Fatalf("direct %s status%d expected%d", label, resp.StatusCode, status)
		}
		cases = append(cases, Object{"case": label, "status": status, "response_sha256": sentinel.PayloadSHA256(raw)})
	}
	request("anonymous", p.anonymous, "POST", base+"/logs", payload, nil, 401)
	request("forged-headers", p.anonymous, "POST", base+"/logs", payload, map[string]string{"X-Sentinel-Agent-ID": identity.Enrollment.AgentID, "X-Forwarded-Client-Cert": strings.ReplaceAll(identity.Enrollment.CertificatePEM, "\n", " ")}, 401)
	request("missing-workspace", p.native, "POST", strings.Replace(base, identity.Enrollment.WorkspaceID, missing, 1)+"/logs", payload, nil, 404)
	request("existing-foreign-workspace", p.native, "POST", strings.Replace(base, identity.Enrollment.WorkspaceID, foreign, 1)+"/logs", payload, nil, 401)
	wrong := Clone(payload)
	wrong["source_id"] = foreign
	request("foreign-source", p.native, "POST", base+"/logs", wrong, nil, 401)
	request("operator-route", p.native, "GET", "/api/v1/workspaces/"+identity.Enrollment.WorkspaceID+"/sentinel", nil, nil, 404)
	var originals, cursors int
	if err := p.admin.QueryRow(p.ctx, "SELECT count(*) FROM log_records WHERE kind='receipt'").Scan(&originals); err != nil || originals != 0 {
		p.t.Fatal("denial accepted a receipt", originals, err)
	}
	if err := p.admin.QueryRow(p.ctx, "SELECT count(*) FROM ui_cursors WHERE workspace_id=ANY($1::uuid[])", []string{foreign, missing}).Scan(&cursors); err != nil || cursors != 0 {
		p.t.Fatal("denial committed foreign cursor", cursors, err)
	}
	if err := os.WriteFile(filepath.Join(p.dir, "direct-native-denials.json"), Marshal(cases), 0600); err != nil {
		p.t.Fatal(err)
	}
	return cases
}

func (p *sentinelStandaloneProcess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	client, origin := p.operator, p.operatorURL
	if strings.HasPrefix(r.URL.Path, "/api/v1/sentinel/") {
		client, origin = p.anonymous, p.nativeURL
		p.mu.Lock()
		if p.native != nil && r.TLS != nil && len(r.TLS.PeerCertificates) > 0 && bytes.Equal(r.TLS.PeerCertificates[0].Raw, p.certificate.Certificate[0]) {
			client = p.native
		}
		p.mu.Unlock()
	}
	req := r.Clone(r.Context())
	u, err := http.NewRequest(r.Method, origin+r.URL.RequestURI(), nil)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	req.URL = u.URL
	req.RequestURI = ""
	req.Host = u.URL.Host
	for _, h := range []string{"X-Forwarded-Client-Cert", "X-SSL-Client-Cert", "X-Client-Cert", "X-Sentinel-Agent-ID"} {
		req.Header.Del(h)
	}
	resp, err := client.Do(req)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer resp.Body.Close()
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (p *sentinelStandaloneProcess) snapshot(phase string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	row := Object{"at": Stamp(time.Now()), "phase": phase, "api_pid": p.command.Process.Pid}
	for _, name := range []string{"stat", "status", "io"} {
		if raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(p.command.Process.Pid), name)); err == nil {
			row["api_"+name] = string(raw)
		}
	}
	var queries, wal []byte
	var receiptStates []byte
	if err := p.admin.QueryRow(ctx, "SELECT coalesce(jsonb_object_agg(state,n),'{}') FROM (SELECT data->>'state' state,count(*) n FROM log_records WHERE kind='receipt' GROUP BY 1) s").Scan(&receiptStates); err != nil {
		row["receipt_state_error"] = err.Error()
	} else {
		row["receipt_states"] = json.RawMessage(receiptStates)
	}
	// Receipt selection starts with WITH. Include it in the normalized profile;
	// otherwise a slow work query silently disappears from the evidence.
	err := p.admin.QueryRow(ctx, `SELECT coalesce(jsonb_agg(s),'[]') FROM (SELECT queryid::text,query,calls,total_exec_time,rows,shared_blks_hit,shared_blks_read,shared_blk_read_time,shared_blk_write_time,wal_records,wal_bytes::text FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND userid=(SELECT oid FROM pg_roles WHERE rolname=$1) AND ltrim(query) ~* '^(SELECT|INSERT|UPDATE|DELETE|BEGIN|COMMIT|ROLLBACK|WITH)([[:space:]]|$)' ORDER BY total_exec_time DESC LIMIT 100) s`, p.role).Scan(&queries)
	if err != nil {
		row["query_error"] = err.Error()
	} else {
		row["queries"] = json.RawMessage(queries)
	}
	if err := p.admin.QueryRow(ctx, "SELECT to_jsonb(w) FROM pg_stat_wal w").Scan(&wal); err != nil {
		row["wal_error"] = err.Error()
	} else {
		row["wal"] = json.RawMessage(wal)
	}
	p.snapshots = append(p.snapshots, row)
	if err := os.WriteFile(filepath.Join(p.dir, "standalone-profile.json"), Marshal(p.snapshots), 0600); err != nil {
		p.t.Error(err)
	}
}

func (p *sentinelStandaloneProcess) evidence() Object {
	return Object{"api_binary_sha256": fileSHA256ForSentinel(p.t, os.Getenv("NOC_TEST_SENTINEL_API_BINARY")), "development": false, "auth_mode": "oidc", "scope": "actual non-race standalone API/direct TLS; lab TLS relay and HTTPS discovery fixture; SQL-created operator sessions, no installed IdP/proxy qualification", "profile": p.snapshots}
}
