// Package diagnostics produces a fixed local support report. It never collects
// environment contents, database rows, logs, browser data, or arbitrary files.
package diagnostics

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Options struct {
	APIURL, MetricsToken, CAFile string
	Development, Offline         bool
}
type Check struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Guidance   string `json:"guidance"`
}
type Report struct {
	SchemaVersion int                `json:"schema_version"`
	GeneratedAt   string             `json:"generated_at"`
	OS            string             `json:"os"`
	Architecture  string             `json:"architecture"`
	CLIVersion    string             `json:"cli_version"`
	Checks        []Check            `json:"checks"`
	Gauges        map[string]float64 `json:"gauges"`
	Note          string             `json:"note"`
}

var gaugeNames = map[string]bool{"noc_process_start_time_seconds": true, "noc_database_up": true, "noc_backlog_measurement_up": true, "noc_event_workers_alive": true, "noc_paging_workers_alive": true, "noc_event_queue_pending": true, "noc_event_queue_paused": true, "noc_event_queue_oldest_due_age_seconds": true, "noc_event_queue_oldest_accepted_age_seconds": true, "noc_event_queue_overdue_publication": true, "noc_coverage_workers_alive": true, "noc_coverage_assets_due": true, "noc_coverage_assets_paused": true, "noc_coverage_oldest_due_age_seconds": true}

func validate(o Options) (*url.URL, error) {
	u, err := url.Parse(o.APIURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("diagnostics require an explicit local installation origin without credentials, path or query")
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(o.Development && loopback && u.Scheme == "http") {
		return nil, fmt.Errorf("diagnostics require HTTPS; development HTTP is restricted to loopback")
	}
	if o.MetricsToken != "" && (len(o.MetricsToken) < 24 || len(o.MetricsToken) > 8192 || strings.ContainsAny(o.MetricsToken, "\r\n")) {
		return nil, fmt.Errorf("invalid diagnostics metrics credential")
	}
	return u, nil
}

func NewClient(o Options) (*http.Client, error) {
	if _, err := validate(o); err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // Installation probes do not inherit a possibly external proxy.
	if o.CAFile != "" {
		f, err := os.Open(o.CAFile)
		if err != nil {
			return nil, fmt.Errorf("cannot read local CA file")
		}
		defer f.Close()
		pem, err := io.ReadAll(io.LimitReader(f, 256*1024+1))
		if err != nil || len(pem) > 256*1024 {
			return nil, fmt.Errorf("local CA file exceeds limit")
		}
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("invalid local CA file")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

func Collect(ctx context.Context, o Options, client *http.Client) (Report, error) {
	base, err := validate(o)
	if err != nil {
		return Report{}, err
	}
	report := Report{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano), OS: runtime.GOOS, Architecture: runtime.GOARCH, CLIVersion: "0.1.0", Checks: []Check{}, Gauges: map[string]float64{}, Note: "Local snapshot only. Probe success does not qualify device coverage, paging delivery, HA, backups or enterprise capacity. No environment values, URLs, credentials, logs, incident narratives or source payloads are exported. No upload is performed."}
	if o.Offline {
		report.Checks = append(report.Checks, Check{Name: "installation", Status: "unknown", Guidance: "Offline collection requested; component probes were not executed."})
		return report, nil
	}
	if client == nil {
		return report, fmt.Errorf("diagnostics client is required")
	}
	// Make redirect refusal apply even to supplied/test clients.
	localClient := *client
	localClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, path := range []string{"/health/live", "/health/ready", "/metrics"} {
		check := Check{Name: map[string]string{"/health/live": "api_process", "/health/ready": "api_readiness", "/metrics": "platform_measurements"}[path], Status: "unknown", Guidance: "Inspect local service status, HTTPS trust and commissioned dependencies."}
		if path == "/metrics" && o.MetricsToken == "" {
			check.Guidance = "Set the independent metrics credential to inspect platform gauges."
			report.Checks = append(report.Checks, check)
			continue
		}
		target := *base
		target.Path = path
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		req, _ := http.NewRequestWithContext(probeCtx, "GET", target.String(), nil)
		if path == "/metrics" {
			req.Header.Set("Authorization", "Bearer "+o.MetricsToken)
		}
		resp, err := localClient.Do(req)
		if err != nil {
			cancel()
			check.Status = "failed"
			report.Checks = append(report.Checks, check)
			continue
		}
		limit := int64(65536)
		if path == "/metrics" {
			limit = 1024 * 1024
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		resp.Body.Close()
		cancel()
		check.HTTPStatus = resp.StatusCode
		check.Status = "failed"
		if readErr == nil && int64(len(raw)) <= limit && resp.StatusCode == 200 {
			if path == "/metrics" {
				for _, line := range strings.Split(string(raw), "\n") {
					fields := strings.Fields(line)
					if len(fields) != 2 || !gaugeNames[fields[0]] {
						continue
					}
					value, err := strconv.ParseFloat(fields[1], 64)
					if err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 {
						report.Gauges[fields[0]] = value
					}
				}
				if up, ok := report.Gauges["noc_backlog_measurement_up"]; ok && up == 1 && report.Gauges["noc_database_up"] == 1 {
					check.Status = "passed"
					check.Guidance = "Measurements available; compare queue age and worker heartbeats with local runbooks."
				}
			} else {
				var body struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(raw, &body) == nil && ((path == "/health/live" && body.Status == "ok") || (path == "/health/ready" && body.Status == "ready")) {
					check.Status = "passed"
					check.Guidance = "Local probe passed at the collection time."
				}
			}
		}
		if check.Status == "failed" && path == "/health/ready" {
			check.Guidance = "Check database/schema compatibility and event-worker heartbeat; required paging readiness may also block this probe."
		}
		report.Checks = append(report.Checks, check)
	}
	return report, nil
}

var safeGauge = regexp.MustCompile(`^noc_[a-z_]+$`)

func Export(report Report, output string) (string, error) {
	// Export accepts only the fixed Collect report, with no raw transport fields.
	for key := range report.Gauges {
		if !safeGauge.MatchString(key) || !gaugeNames[key] {
			return "", fmt.Errorf("unsupported diagnostic gauge")
		}
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil || len(raw) > 1024*1024 {
		return "", fmt.Errorf("diagnostic report exceeds limit")
	}
	raw = append(raw, '\n')
	f, err := os.CreateTemp(filepath.Dir(output), ".noc-support-*")
	if err != nil {
		return "", err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return "", err
	}
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return "", err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	if err = os.Link(temp, output); err != nil {
		return "", fmt.Errorf("cannot publish diagnostics; destination must be new and on the same filesystem")
	}
	dir, err := os.Open(filepath.Dir(output))
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if err = dir.Sync(); err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
