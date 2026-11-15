package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Discovery is a controlled transport fixture. This does not qualify a real
// identity provider, interactive login, installed identity or production trust.
func TestOIDCDiscoveryRejectsInsecureProductionEndpoints(t *testing.T) {
	for _, field := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		t.Run(field, func(t *testing.T) {
			var issuer string
			provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/.well-known/openid-configuration" {
					t.Errorf("unexpected credential/key endpoint request")
					http.Error(w, "unexpected", 500)
					return
				}
				document := map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
					"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys",
					"id_token_signing_alg_values_supported": []string{"RS256"}}
				document[field] = "http://127.0.0.1:1/credential-canary-must-not-be-contacted"
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(document)
			}))
			defer provider.Close()
			issuer = provider.URL
			ctx := oidc.ClientContext(context.Background(), provider.Client())
			store := NewMemory()
			_, err := NewServer(ctx, Config{AuthMode: "oidc", PublicURL: "https://operator.test", OIDCIssuer: issuer,
				OIDCClientID: "fixture-client", OIDCClientSecret: "fixture-secret"}, store, NewAuth(store))
			if err == nil {
				t.Fatal("production HTTPS issuer accepted an insecure discovered endpoint")
			}
		})
	}
}

func TestOIDCURLPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, raw          string
		dev, issuer, valid bool
	}{
		{"secure issuer path", "https://identity.example/realms/local", false, true, true},
		{"secure endpoint query", "https://other.example/token?tenant=local", false, false, true},
		{"development HTTP", "http://127.0.0.1:1234/realms/lab", true, true, true},
		{"production HTTP", "http://identity.example/token", false, false, false},
		{"userinfo", "https://private-fixture:secret@identity.example/token", false, false, false},
		{"fragment", "https://identity.example/token#private-fixture", false, false, false},
		{"empty fragment", "https://identity.example/token#", false, false, false},
		{"issuer query", "https://identity.example/realm?tenant=local", false, true, false},
		{"issuer empty query", "https://identity.example/realm?", false, true, false},
		{"missing endpoint", "", false, false, false},
		{"relative endpoint", "/token", false, false, false},
		{"invalid port", "https://identity.example:invalid/token", false, false, false},
		{"missing hostname", "https://:443/token", false, false, false},
		{"development arbitrary scheme", "ftp://identity.example/token", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOIDCURL(tc.raw, tc.dev, tc.issuer)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected URL policy result: valid=%v error=%v", tc.valid, err)
			}
			if err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatal("validation error exposed untrusted URL content")
			}
		})
	}
}

func TestOIDCTransportRejectsRedirectDowngrade(t *testing.T) {
	var contacts atomic.Int32
	canary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contacts.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer canary.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, canary.URL, http.StatusTemporaryRedirect)
	}))
	defer secure.Close()
	client := *secure.Client()
	client.Transport = oidcTransport{client.Transport, false}
	request, _ := http.NewRequest("POST", secure.URL, strings.NewReader("private-credential-fixture"))
	if response, err := client.Do(request); err == nil {
		response.Body.Close()
		t.Fatal("redirect downgrade was accepted")
	}
	if contacts.Load() != 0 {
		t.Fatal("HTTP canary received a credential-bearing redirected request")
	}
}

func TestOIDCDiscoverySecureAndDevelopmentCompatibility(t *testing.T) {
	for _, dev := range []bool{false, true} {
		t.Run(map[bool]string{false: "production HTTPS", true: "development HTTP"}[dev], func(t *testing.T) {
			var issuer string
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer,
					"authorization_endpoint": issuer + "/authorize?tenant=lab", "token_endpoint": issuer + "/token",
					"jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
			})
			var provider *httptest.Server
			if dev {
				provider = httptest.NewServer(handler)
			} else {
				provider = httptest.NewTLSServer(handler)
			}
			defer provider.Close()
			issuer = provider.URL
			ctx := oidc.ClientContext(context.Background(), provider.Client())
			store := NewMemory()
			if _, err := NewServer(ctx, Config{Dev: dev, AuthMode: "oidc", PublicURL: "https://operator.test",
				OIDCIssuer: issuer, OIDCClientID: "fixture-client"}, store, NewAuth(store)); err != nil {
				t.Fatalf("supported OIDC configuration rejected: %v", err)
			}
		})
	}
}
