package diagnostics

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDiagnosticsWhitelistRedactsTransportAndUsesSeparateCredential(t *testing.T) {
	token := strings.Repeat("secret-metrics-", 3)
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		body := `{"status":"ok","description":"private-narrative-9812","token":"` + token + `"}`
		if r.URL.Path == "/health/ready" {
			body = `{"status":"ready","secret":"private-narrative-9812"}`
		}
		if r.URL.Path == "/metrics" {
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Fatal("metrics credential missing")
			}
			body = "noc_database_up 1\nnoc_backlog_measurement_up 1\nnoc_event_queue_pending 9\nnoc_database_up{secret=\"private-narrative-9812\"} 1\nprivate_narrative 11\nnoc_event_queue_paused NaN\n"
		} else if r.Header.Get("Authorization") != "" {
			t.Fatal("credential sent to public health probe")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	report, err := Collect(context.Background(), Options{APIURL: "https://noc.local", MetricsToken: token}, client)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "support.json")
	digest, err := Export(report, path)
	if err != nil || len(digest) != 64 {
		t.Fatal(digest, err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), token) || strings.Contains(string(raw), "private-narrative") || strings.Contains(string(raw), "noc.local") {
		t.Fatal("support export leaked source data", string(raw))
	}
	if len(report.Gauges) != 3 || report.Gauges["noc_event_queue_pending"] != 9 {
		t.Fatal(report.Gauges)
	}
	for _, c := range report.Checks {
		if c.Status != "passed" {
			t.Fatal(c)
		}
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("diagnostics are not private", info.Mode())
	}
	if _, err = Export(report, path); err == nil {
		t.Fatal("diagnostics overwrite accepted")
	}
}
func TestDiagnosticsRejectsUnsafeOriginAndDoesNotFollowRedirect(t *testing.T) {
	for _, endpoint := range []string{"http://noc.local", "https://user:secret@noc.local", "https://noc.local/a", "https://noc.local?token=secret", "https://noc.local?", "file:///etc/passwd"} {
		if _, err := NewClient(Options{APIURL: endpoint, Development: true}); err == nil {
			t.Fatal("unsafe origin accepted", endpoint)
		}
	}
	client, err := NewClient(Options{APIURL: "http://127.0.0.1:8728", Development: true})
	if err != nil {
		t.Fatal(err)
	}
	if client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("support inherited external proxy")
	}
	calls := 0
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://outside.invalid/secrets"}}, Body: io.NopCloser(strings.NewReader("secret-redirect-body"))}, nil
	})
	report, err := Collect(context.Background(), Options{APIURL: "http://127.0.0.1:8728", Development: true}, client)
	if err != nil || calls != 2 || report.Checks[0].Status != "failed" {
		t.Fatal(calls, report, err)
	}
}
func TestOfflineDiagnosticsMakesNoRequestsAndOversizeResponseIsFailed(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("offline probe executed"); return nil, nil })}
	report, err := Collect(context.Background(), Options{APIURL: "https://noc.local", Offline: true}, client)
	if err != nil || len(report.Checks) != 1 || report.Checks[0].Status != "unknown" {
		t.Fatal(report, err)
	}
	client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 65537))), Header: make(http.Header)}, nil
	})
	report, err = Collect(context.Background(), Options{APIURL: "https://noc.local"}, client)
	if err != nil || report.Checks[0].Status != "failed" {
		t.Fatal(report, err)
	}
}
