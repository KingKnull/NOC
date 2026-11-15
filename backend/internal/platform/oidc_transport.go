package platform

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Discovery metadata and every server-side redirect share the same transport
// policy. Errors deliberately omit provider URLs and response bodies.
func validateOIDCURL(raw string, dev, issuer bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.Contains(raw, "#") ||
		(u.Scheme != "https" && (!dev || u.Scheme != "http")) || (issuer && (u.RawQuery != "" || u.ForceQuery)) {
		return fmt.Errorf("OIDC URLs must be absolute HTTPS URLs without credentials or fragments (HTTP allowed in development); issuer queries are forbidden")
	}
	return nil
}

type oidcTransport struct {
	base http.RoundTripper
	dev  bool
}

func (t oidcTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := validateOIDCURL(r.URL.String(), t.dev, false); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(r)
}

func (t oidcTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func discoverOIDC(ctx context.Context, cfg Config) (*oidc.Provider, *http.Client, error) {
	if err := validateOIDCURL(cfg.OIDCIssuer, cfg.Dev, true); err != nil {
		return nil, nil, err
	}
	base := http.DefaultClient
	if configured, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok && configured != nil {
		base = configured
	}
	client := *base
	if client.Timeout == 0 || client.Timeout > 15*time.Second {
		client.Timeout = 15 * time.Second
	}
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = oidcTransport{transport, cfg.Dev}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, &client), cfg.OIDCIssuer)
	if err != nil {
		return nil, nil, fmt.Errorf("OIDC discovery failed; verify provider availability and trusted TLS configuration")
	}
	var document struct {
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		Keys          string `json:"jwks_uri"`
	}
	if err := provider.Claims(&document); err != nil {
		return nil, nil, fmt.Errorf("OIDC discovery metadata is invalid")
	}
	for _, endpoint := range []string{document.Authorization, document.Token, document.Keys} {
		if err := validateOIDCURL(endpoint, cfg.Dev, false); err != nil {
			return nil, nil, err
		}
	}
	return provider, &client, nil
}
