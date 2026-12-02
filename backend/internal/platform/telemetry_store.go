package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type TelemetrySample struct {
	Metric     map[string]string `json:"metric"`
	Values     []float64         `json:"values"`
	Timestamps []int64           `json:"timestamps"`
}

type TelemetryStore interface {
	Write(context.Context, []TelemetrySample) error
	Query(context.Context, string, time.Time, time.Time, int) (json.RawMessage, error)
}

// TelemetryRetentionStore optionally deletes workspace-scoped time-series data
// after retention floor and legal-hold checks have been verified in PostgreSQL.
type TelemetryRetentionStore interface {
	DeleteWorkspaceSeries(context.Context, string) error
}

// VictoriaMetrics remains on a private management network. The operator never
// receives the store password or an unrestricted query endpoint.
type VictoriaMetrics struct {
	URL, Password string
	Client        *http.Client
}

func NewVictoriaMetrics(endpoint, password string, allowed []string, internalHTTP bool) (*VictoriaMetrics, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("invalid telemetry store origin")
	}
	permitted := false
	for _, host := range allowed {
		if strings.EqualFold(strings.TrimSpace(host), u.Hostname()) {
			permitted = true
		}
	}
	if !permitted || (u.Scheme != "https" && !(internalHTTP && u.Scheme == "http")) {
		return nil, fmt.Errorf("telemetry store requires approved HTTPS or explicitly configured private HTTP")
	}
	if len(password) < 24 || strings.ContainsAny(password, "\r\n") {
		return nil, fmt.Errorf("invalid telemetry store password")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &VictoriaMetrics{strings.TrimSuffix(endpoint, "/"), password, &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func TelemetryFromEnv() (TelemetryStore, error) {
	store, err := NewVictoriaMetrics(os.Getenv("NOC_TELEMETRY_URL"), os.Getenv("NOC_TELEMETRY_PASSWORD"), strings.Split(os.Getenv("NOC_TELEMETRY_ALLOWED_HOSTS"), ","), os.Getenv("NOC_TELEMETRY_ALLOW_INTERNAL_HTTP") == "1")
	if err != nil || store == nil {
		return nil, err
	}
	return store, nil
}

func (v *VictoriaMetrics) Write(ctx context.Context, samples []TelemetrySample) error {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for _, sample := range samples {
		if err := encoder.Encode(sample); err != nil {
			return fmt.Errorf("invalid telemetry sample")
		}
	}
	request, err := http.NewRequestWithContext(ctx, "POST", v.URL+"/api/v1/import", &body)
	if err != nil {
		return fmt.Errorf("invalid telemetry write")
	}
	request.SetBasicAuth("noc", v.Password)
	request.Header.Set("Content-Type", "application/stream+json")
	response, err := v.Client.Do(request)
	if err != nil {
		return fmt.Errorf("telemetry store unavailable")
	}
	defer response.Body.Close()
	// A successful status alone cannot complete an ambiguous transport result.
	// Keep the acknowledgement bounded and leave unchanged-batch retry ownership
	// with the caller; the store may already have accepted these samples.
	n, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 4097))
	if readErr != nil || n > 4096 {
		return fmt.Errorf("telemetry store unavailable")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("telemetry store rejected samples")
	}
	return nil
}

func (v *VictoriaMetrics) Query(ctx context.Context, selector string, start, end time.Time, step int) (json.RawMessage, error) {
	parameters := url.Values{"query": {selector}, "start": {start.Format(time.RFC3339Nano)}, "end": {end.Format(time.RFC3339Nano)}, "step": {fmt.Sprint(step)}}
	request, err := http.NewRequestWithContext(ctx, "GET", v.URL+"/api/v1/query_range?"+parameters.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("invalid telemetry query")
	}
	request.SetBasicAuth("noc", v.Password)
	response, err := v.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("telemetry store unavailable")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(body) > 2<<20 || response.StatusCode != 200 || !json.Valid(body) {
		return nil, fmt.Errorf("telemetry query unavailable or over budget")
	}
	var envelope struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.Status != "success" {
		return nil, fmt.Errorf("telemetry query failed")
	}
	return json.RawMessage(body), nil
}

func (v *VictoriaMetrics) DeleteWorkspaceSeries(ctx context.Context, workspaceID string) error {
	if !validID.MatchString(workspaceID) {
		return fmt.Errorf("invalid workspace scope for telemetry deletion")
	}
	form := url.Values{"match[]": {fmt.Sprintf(`{workspace_id="%s"}`, workspaceID)}}
	request, err := http.NewRequestWithContext(ctx, "POST", v.URL+"/api/v1/admin/tsdb/delete_series", strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("invalid telemetry deletion request")
	}
	request.SetBasicAuth("noc", v.Password)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := v.Client.Do(request)
	if err != nil {
		return fmt.Errorf("telemetry store unavailable for retention purge")
	}
	defer response.Body.Close()
	n, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 4097))
	if readErr != nil || n > 4096 {
		return fmt.Errorf("telemetry store retention response invalid")
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("telemetry store rejected retention purge")
	}
	return nil
}
