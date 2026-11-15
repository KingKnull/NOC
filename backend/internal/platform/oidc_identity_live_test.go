package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
)

const oidcInstalledTest = "TestOIDCInstalledKeycloakPGXBrowserCurrentAuthority"

// This test requires its private launcher: no operational identity, database,
// service or credential is used. Authority mutations are controlled owner SQL,
// not qualification of a directory federation or administrative UI workflow.
func TestOIDCInstalledKeycloakPGXBrowserCurrentAuthority(t *testing.T) {
	if os.Getenv("NOC_TEST_OIDC_INSTALLED") != "disposable-lab" {
		t.Skip("explicit disposable identity lab absent; installed OIDC unqualified")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	settingsPath := os.Getenv("NOC_OIDC_BROWSER_SETTINGS")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal("private identity lab settings unavailable")
	}
	var settings struct {
		Issuer, ClientID, ClientSecret, LocalUserID, AdminUsername, AdminPassword, Container string
		Enrolled                                                                             struct{ Subject string }
	}
	if json.Unmarshal(raw, &settings) != nil || !strings.HasPrefix(settings.Container, "noc-oidc-lab-") {
		t.Fatal("invalid disposable identity lab settings")
	}
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	store, _ := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("private owner connection unavailable")
	}
	defer owner.Close(context.Background())
	mutate := func(sql string, args ...any) {
		t.Helper()
		if _, err := owner.Exec(ctx, sql, args...); err != nil {
			t.Fatal("controlled identity authority mutation failed")
		}
	}
	mutate("UPDATE users SET issuer=$2,subject=$3 WHERE id=$1", settings.LocalUserID, settings.Issuer, settings.Enrolled.Subject)
	auth := NewAuth(store)
	ca, err := os.ReadFile(os.Getenv("NOC_OIDC_CA"))
	if err != nil {
		t.Fatal("lab CA unavailable")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		t.Fatal("invalid lab CA")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	for _, key := range []string{"NOC_TELEMETRY_URL", "NOC_TELEMETRY_CAPACITY_FILE", "NOC_LOGS_URL", "NOC_LOG_ORIGINAL_DIR"} {
		t.Setenv(key, "")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	apiOrigin := os.Getenv("NOC_OIDC_API")
	cfg := Config{AuthMode: "oidc", PublicURL: apiOrigin, OIDCIssuer: settings.Issuer,
		OIDCClientID: settings.ClientID, OIDCClientSecret: settings.ClientSecret, FrontendDir: filepath.Join(root, "frontend", "dist")}
	s, err := NewServer(oidc.ClientContext(ctx, client), cfg, store, auth)
	if err != nil {
		t.Fatal("production-mode OIDC server initialization failed", err)
	}
	certificate, err := tls.LoadX509KeyPair(os.Getenv("NOC_OIDC_CERT"), os.Getenv("NOC_OIDC_KEY"))
	if err != nil {
		t.Fatal("lab API certificate unavailable")
	}
	api := httptest.NewUnstartedServer(s)
	api.Listener.Close()
	parsed, _ := url.Parse(apiOrigin)
	api.Listener, err = net.Listen("tcp", parsed.Host)
	if err != nil {
		t.Fatal("private API listener unavailable")
	}
	api.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	api.StartTLS()
	defer api.Close()
	if api.URL != apiOrigin {
		t.Fatal("API origin differs from exact registered redirect URI")
	}
	untrustedAPI := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer untrustedAPI.Close()
	var checks []string
	record := func(name string) { checks = append(checks, name); t.Log("OIDC_INSTALLED_CHECK", name) }
	call := func(method, path, token, csrf string, body any, expected int) (*http.Response, Object) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, method, apiOrigin+path, bytes.NewReader(Marshal(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", apiOrigin)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "noc_session", Value: token})
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal("actual trusted lab API request failed")
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		response.Body.Close()
		if err != nil || response.StatusCode != expected {
			t.Fatalf("identity API %s: expected %d received %d", strings.Split(path, "?")[0], expected, response.StatusCode)
		}
		var result Object
		_ = json.Unmarshal(data, &result)
		return response, result
	}
	type browserResult struct {
		Checks                  []string
		Session                 *struct{ Token, CSRF string }
		Authorization, Callback string
	}
	browser := func(mode string) browserResult {
		t.Helper()
		resultPath := filepath.Join(t.TempDir(), "private-browser-result.json")
		cmd := exec.CommandContext(ctx, os.Getenv("NOC_NODE"), filepath.Join(root, "frontend", "scripts", "installed-oidc.mjs"))
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "NOC_OIDC_BROWSER_MODE="+mode, "NOC_OIDC_BROWSER_RESULT="+resultPath, "NOC_OIDC_UNTRUSTED_API="+untrustedAPI.URL)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("real provider browser %s failed: %s", mode, output)
		}
		fmt.Print(string(output))
		raw, err := os.ReadFile(resultPath)
		var result browserResult
		if err != nil || json.Unmarshal(raw, &result) != nil {
			t.Fatal("private browser evidence unavailable")
		}
		return result
	}
	first := browser("login")
	if first.Session == nil {
		t.Fatal("no real browser session")
	}
	token, csrf := first.Session.Token, first.Session.CSRF
	_, me := call("GET", "/api/v1/me", token, "", nil, 200)
	if Str(me, "id") != settings.LocalUserID {
		t.Fatal("exact subject mapped to wrong local identity")
	}
	var sessionCount, stateCount int
	var expiry time.Time
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE token_hash=$1", HashToken(token)).Scan(&sessionCount); err != nil || sessionCount != 1 {
		t.Fatal("hashed PostgreSQL session absent")
	}
	if err := owner.QueryRow(ctx, "SELECT expires_at FROM sessions WHERE token_hash=$1", HashToken(token)).Scan(&expiry); err != nil || time.Until(expiry) < 7*time.Hour || time.Until(expiry) > 8*time.Hour {
		t.Fatal("unexpected app session lifetime")
	}
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM oidc_states").Scan(&stateCount); err != nil || stateCount != 0 {
		t.Fatal("successful login state was not consumed")
	}
	record("actual_provider_exact_subject_hashed_sql_session")
	callback, _ := url.Parse(first.Callback)
	authorization, _ := url.Parse(first.Authorization)
	state := authorization.Query().Get("state")
	callbackRequest, _ := http.NewRequestWithContext(ctx, "GET", apiOrigin+callback.RequestURI(), nil)
	callbackRequest.AddCookie(&http.Cookie{Name: "noc_oidc_state", Value: state})
	replay, err := client.Do(callbackRequest)
	if err != nil {
		t.Fatal("callback replay transport failed")
	}
	replay.Body.Close()
	if replay.StatusCode != 403 {
		t.Fatal("consumed callback was replayable")
	}
	record("successful_callback_replay_denied")
	// Genuine login states are persisted by the API, then expired/mismatched by
	// the controlled lab. Invalid exchange consumes state before network IO.
	for _, scenario := range []string{"mismatch", "expiry", "exchange"} {
		login, _ := call("GET", "/auth/login", "", "", nil, 302)
		destination, _ := url.Parse(login.Header.Get("Location"))
		state := destination.Query().Get("state")
		cookie := state
		expected := 403
		if scenario == "mismatch" {
			cookie = Token()
		}
		if scenario == "expiry" {
			mutate("UPDATE oidc_states SET expires_at=now()-interval '1 second' WHERE state_hash=$1", HashToken(state))
		}
		if scenario == "exchange" {
			expected = 401
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", apiOrigin+"/auth/callback?state="+url.QueryEscape(state)+"&code=invalid-disposable-code", nil)
		req.AddCookie(&http.Cookie{Name: "noc_oidc_state", Value: cookie})
		response, err := client.Do(req)
		if err != nil {
			t.Fatal("state negative transport failed")
		}
		response.Body.Close()
		if response.StatusCode != expected {
			t.Fatal("state/expiry/exchange refusal failed")
		}
		if scenario == "exchange" {
			response, err = client.Do(req)
			if err != nil {
				t.Fatal("failed exchange replay unavailable")
			}
			response.Body.Close()
			if response.StatusCode != 403 {
				t.Fatal("failed exchange state was reusable")
			}
		}
		mutate("DELETE FROM oidc_states WHERE state_hash=$1", HashToken(state))
		record("callback_" + scenario + "_denied")
	}
	browser("unknown")
	mutate("UPDATE users SET subject=$2 WHERE id=$1", settings.LocalUserID, ID())
	browser("wrong_mapping")
	mutate("UPDATE users SET subject=$2 WHERE id=$1", settings.LocalUserID, settings.Enrolled.Subject)
	mutate("UPDATE users SET issuer=$2 WHERE id=$1", settings.LocalUserID, settings.Issuer+"/wrong")
	browser("wrong_mapping")
	mutate("UPDATE users SET issuer=$2 WHERE id=$1", settings.LocalUserID, settings.Issuer)
	record("unknown_subject_and_wrong_exact_issuer_denied")
	base := "/api/v1/workspaces/" + CoreWorkspace
	_, connector := call("POST", base+"/connectors", token, csrf, Object{"name": "Controlled identity scope", "site": "Identity lab A", "kind": "telegraf"}, 201)
	_, asset := call("POST", base+"/assets", token, csrf, Object{"name": "Controlled OIDC site record", "site": "Identity lab A", "type": "server", "source_id": "controlled:identity:host", "connector_id": Str(connector, "id")}, 201)
	assetPath := base + "/assets/" + Str(asset, "id")
	call("GET", assetPath, token, "", nil, 200)
	call("POST", base+"/assets", token, "", Object{"name": "CSRF must fail"}, 403)
	mutate("UPDATE memberships SET role='viewer' WHERE user_id=$1", settings.LocalUserID)
	call("POST", base+"/assets", token, csrf, Object{"name": "Revoked role must fail"}, 403)
	mutate("UPDATE memberships SET role='admin',sites=$2::jsonb WHERE user_id=$1", settings.LocalUserID, `["Identity lab B"]`)
	call("GET", assetPath, token, "", nil, 404)
	mutate("UPDATE memberships SET sites='[]',active=false WHERE user_id=$1", settings.LocalUserID)
	call("GET", base+"/assets", token, "", nil, 404)
	mutate("UPDATE memberships SET active=true WHERE user_id=$1", settings.LocalUserID)
	mutate("UPDATE users SET active=false WHERE id=$1", settings.LocalUserID)
	call("GET", "/api/v1/me", token, "", nil, 401)
	mutate("UPDATE users SET active=true WHERE id=$1", settings.LocalUserID)
	mutate("UPDATE sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1", HashToken(token))
	call("GET", "/api/v1/me", token, "", nil, 401)
	mutate("UPDATE sessions SET expires_at=now()+interval '1 hour' WHERE token_hash=$1", HashToken(token))
	record("csrf_current_role_site_membership_user_and_session_expiry")
	// Real provider disable proves the current boundary: existing app sessions
	// remain authorized by local state; no back-channel IdP revocation is claimed.
	providerParts := strings.SplitN(settings.Issuer, "/realms/", 2)
	providerUser, realm := providerParts[0], providerParts[1]
	setProviderEnabled := func(enabled bool) {
		t.Helper()
		form := url.Values{"client_id": {"admin-cli"}, "grant_type": {"password"}, "username": {settings.AdminUsername}, "password": {settings.AdminPassword}}
		tokenRequest, _ := http.NewRequestWithContext(ctx, "POST", providerUser+"/realms/master/protocol/openid-connect/token", strings.NewReader(form.Encode()))
		tokenRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokenResponse, err := client.Do(tokenRequest)
		if err != nil {
			t.Fatal("private provider admin authentication unavailable")
		}
		var adminToken struct {
			AccessToken string `json:"access_token"`
		}
		err = json.NewDecoder(io.LimitReader(tokenResponse.Body, 1<<20)).Decode(&adminToken)
		tokenResponse.Body.Close()
		if err != nil || tokenResponse.StatusCode != 200 || adminToken.AccessToken == "" {
			t.Fatal("private provider admin authentication refused")
		}
		req, _ := http.NewRequestWithContext(ctx, "PUT", providerUser+"/admin/realms/"+realm+"/users/"+settings.Enrolled.Subject, bytes.NewReader(Marshal(Object{"enabled": enabled})))
		req.Header.Set("Authorization", "Bearer "+adminToken.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		response, err := client.Do(req)
		if err != nil {
			t.Fatal("private real provider identity update unavailable")
		}
		response.Body.Close()
		if response.StatusCode != 204 {
			t.Fatal("private real provider identity update refused")
		}
	}
	setProviderEnabled(false)
	call("GET", "/api/v1/me", token, "", nil, 200)
	browser("disabled")
	record("idp_disable_blocks_new_login_but_local_session_remains_explicit")
	setProviderEnabled(true)
	mutate(`CREATE FUNCTION noc_oidc_refuse_logout() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'controlled logout persistence failure'; END $$`)
	mutate(`CREATE TRIGGER noc_oidc_refuse_logout BEFORE DELETE ON sessions FOR EACH ROW EXECUTE FUNCTION noc_oidc_refuse_logout()`)
	failedLogout, _ := call("POST", "/auth/logout", token, csrf, nil, 500)
	if len(failedLogout.Cookies()) != 0 {
		t.Fatal("failed logout cleared browser credentials before SQL persistence")
	}
	call("GET", "/api/v1/me", token, "", nil, 200)
	mutate(`DROP TRIGGER noc_oidc_refuse_logout ON sessions`)
	mutate(`DROP FUNCTION noc_oidc_refuse_logout()`)
	record("logout_persistence_failure_reports_error_and_preserves_session")
	call("POST", "/auth/logout", token, csrf, nil, 200)
	call("GET", "/api/v1/me", token, "", nil, 401)
	last := browser("logout")
	call("GET", "/api/v1/me", last.Session.Token, "", nil, 401)
	record("api_and_browser_logout_replay_denied")
	// Stop/start only the launcher's uniquely owned disposable provider.
	if output, err := exec.CommandContext(ctx, "docker", "stop", "--time", "5", settings.Container).CombinedOutput(); err != nil {
		t.Fatalf("private provider stop failed: %s", output)
	}
	login, _ := call("GET", "/auth/login", "", "", nil, 302)
	destination, _ := url.Parse(login.Header.Get("Location"))
	state = destination.Query().Get("state")
	req, _ := http.NewRequestWithContext(ctx, "GET", apiOrigin+"/auth/callback?state="+url.QueryEscape(state)+"&code=disposable-outage-code", nil)
	req.AddCookie(&http.Cookie{Name: "noc_oidc_state", Value: state})
	response, err := client.Do(req)
	if err != nil {
		t.Fatal("provider outage API request failed")
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatal("provider outage produced false login success")
	}
	if output, err := exec.CommandContext(ctx, "docker", "start", settings.Container).CombinedOutput(); err != nil {
		t.Fatalf("private provider restart failed: %s", output)
	}
	monitoringLoopAwait(t, ctx, "private provider restart", func() bool {
		request, _ := http.NewRequestWithContext(ctx, "GET", settings.Issuer+"/.well-known/openid-configuration", nil)
		response, err := client.Do(request)
		if err != nil {
			return false
		}
		response.Body.Close()
		return response.StatusCode == 200
	})
	browser("login")
	record("actual_provider_outage_refused_then_restart_login_recovered")
	var dbVersion int
	if err := owner.QueryRow(ctx, "SELECT current_setting('server_version_num')::integer").Scan(&dbVersion); err != nil {
		t.Fatal("database version unavailable")
	}
	evidence := Object{"format": "oidc-installed-v1", "checks": checks, "postgres_version_num": dbVersion, "production_mode": true,
		"browser_tls": "temporary explicit SPKI pin; ignoreHTTPSErrors=false", "api_tls": "ephemeral trusted CA; hostname verification enabled",
		"authority_mutations": "controlled lab owner SQL; not administrative workflow acceptance", "qualification": "controlled technical scope",
		"limitations": []string{"IdP disable does not revoke existing eight-hour app sessions", "MFA/AD/LDAP/directory federation unqualified", "no human or independent Sanad acceptance", "provider trust and production estate unqualified"}}
	if err := os.WriteFile(os.Getenv("NOC_OIDC_RESULT"), Marshal(evidence), 0600); err != nil {
		t.Fatal("private installed evidence write failed")
	}
}
