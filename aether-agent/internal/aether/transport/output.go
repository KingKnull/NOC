// Package transport supplies an Aether-only output for the existing NOC metric
// protocol. Telegraf owns collection, batching, buffering and WAL replay.
package transport

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/influxdata/telegraf"
	"github.com/influxdata/telegraf/config"
	"github.com/influxdata/telegraf/internal"
	commontls "github.com/influxdata/telegraf/plugins/common/tls"
	"github.com/influxdata/telegraf/plugins/outputs"
	jsonserializer "github.com/influxdata/telegraf/plugins/serializers/json"
)

const MaxBodyBytes = 256 * 1024
const MaxResponseBytes = 8192

var endpointPath = regexp.MustCompile(`^/api/v1/ingest/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}/telegraf$`)
var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{16,128}$`)

// Report contains only bounded safe categories and measured delivery facts.
type Report struct {
	LastAcknowledgedAt  *time.Time `json:"last_acknowledged_at"`
	AttemptedBatches    uint64     `json:"attempted_batches"`
	AcknowledgedBatches uint64     `json:"acknowledged_batches"`
	FailedBatches       uint64     `json:"failed_batches"`
	Outcome             string     `json:"outcome"`
	HTTPStatus          int        `json:"http_status"`
	Ambiguous           bool       `json:"ambiguous"`
	NextAttemptAt       *time.Time `json:"next_attempt_at"`
	LatencyNS           int64      `json:"latency_ns"`
}

// DeliveryError intentionally excludes URLs, response bodies and credentials.
type DeliveryError struct{ Code string }

func (e *DeliveryError) Error() string {
	return "aether delivery: " + e.Code + "; queued metrics retained"
}

type Output struct {
	URL         string          `toml:"url"`
	Token       config.Secret   `toml:"token"`
	Timeout     config.Duration `toml:"timeout"`
	Compression string          `toml:"compression"`
	commontls.ClientConfig

	writeMu    sync.Mutex
	stateMu    sync.Mutex
	client     *http.Client
	serializer *jsonserializer.Serializer
	report     Report
	failures   int
	now        func() time.Time
	jitter     func(time.Duration) time.Duration
}

func (*Output) SampleConfig() string {
	return "\n  # Use the approved operator export with runtime=aether.\n  url = \"${NOC_TELEGRAF_INGEST_URL}\"\n  token = \"${NOC_INGRESS_TOKEN}\"\n  timeout = \"10s\"\n  compression = \"gzip\"\n"
}

// ValidateConfiguration performs local validation; it never opens a connection.
func (o *Output) ValidateConfiguration() error {
	u, err := url.Parse(o.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !endpointPath.MatchString(u.Path) || strings.TrimSpace(o.URL) != o.URL || strings.HasSuffix(u.Host, ":") {
		return errors.New("aether output requires an explicit HTTPS NOC metric-ingress endpoint")
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return errors.New("aether output endpoint port is invalid")
		}
	}
	if o.Timeout != 0 && (time.Duration(o.Timeout) < time.Second || time.Duration(o.Timeout) > time.Minute) {
		return errors.New("aether output timeout must be 1–60 seconds")
	}
	if o.Compression != "" && o.Compression != "identity" && o.Compression != "gzip" {
		return errors.New("aether output compression must be identity or gzip")
	}
	if o.InsecureSkipVerify || o.Enable != nil && !*o.Enable || (o.TLSCert == "") != (o.TLSKey == "") || o.RenegotiationMethod != "" && o.RenegotiationMethod != "never" {
		return errors.New("aether output requires verified TLS and complete client-certificate pairs")
	}
	if o.TLSMinVersion != "" {
		version, e := commontls.ParseTLSVersion(o.TLSMinVersion)
		if e != nil || version < tls.VersionTLS12 {
			return errors.New("aether output requires TLS1.2 or newer")
		}
	}
	if o.Token.Empty() {
		return errors.New("aether output requires a bounded Bearer credential")
	}
	secret, err := o.Token.Get()
	if err != nil {
		return errors.New("aether output credential is unavailable")
	}
	defer secret.Destroy()
	if !bearerToken.MatchString(secret.String()) {
		return errors.New("aether output requires a bounded Bearer credential")
	}
	return nil
}

func (o *Output) Init() error {
	if err := o.ValidateConfiguration(); err != nil {
		return err
	}
	o.serializer = &jsonserializer.Serializer{TimestampUnits: config.Duration(time.Nanosecond)}
	if err := o.serializer.Init(); err != nil {
		return errors.New("aether JSON serializer initialization failed")
	}
	if o.now == nil {
		o.now = time.Now
	}
	if o.jitter == nil {
		o.jitter = func(base time.Duration) time.Duration {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(base)+1))
			if err != nil {
				return base / 2
			}
			return time.Duration(n.Int64())
		}
	}
	o.stateMu.Lock()
	o.report.Outcome = "not_attempted"
	o.stateMu.Unlock()
	return nil
}

func (o *Output) Connect() error {
	if o.serializer == nil {
		if err := o.Init(); err != nil {
			return err
		}
	}
	tlsConfig, err := o.ClientConfig.TLSConfig()
	if err != nil {
		return errors.New("aether TLS trust/client identity could not be loaded")
	}
	if tlsConfig == nil {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS13}
	}
	if o.TLSMinVersion == "" {
		tlsConfig.MinVersion = tls.VersionTLS13
	} else {
		tlsConfig.MinVersion, _ = commontls.ParseTLSVersion(o.TLSMinVersion)
	}
	timeout := time.Duration(o.Timeout)
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	o.client = &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{TLSClientConfig: tlsConfig, Proxy: nil, DisableCompression: true, DisableKeepAlives: true, MaxConnsPerHost: 1, ResponseHeaderTimeout: timeout, TLSHandshakeTimeout: timeout, MaxResponseHeaderBytes: 16 * 1024},
	}
	return nil
}

func (o *Output) Close() error {
	if o.client != nil {
		o.client.CloseIdleConnections()
	}
	return nil
}

func (o *Output) DeliveryStatus() Report {
	o.stateMu.Lock()
	defer o.stateMu.Unlock()
	r := o.report
	if r.LastAcknowledgedAt != nil {
		t := *r.LastAcknowledgedAt
		r.LastAcknowledgedAt = &t
	}
	if r.NextAttemptAt != nil {
		t := *r.NextAttemptAt
		r.NextAttemptAt = &t
	}
	return r
}

func (o *Output) failed(code string, status int, ambiguous bool, retryAfter time.Duration, latency int64) error {
	o.stateMu.Lock()
	defer o.stateMu.Unlock()
	if o.failures < 6 {
		o.failures++
	}
	base := min(time.Second*time.Duration(1<<uint(o.failures-1)), 30*time.Second)
	delay := min(base+o.jitter(base), time.Minute)
	delay = max(delay, min(retryAfter, time.Hour))
	next := o.now().Add(delay).UTC()
	o.report.FailedBatches++
	o.report.Outcome, o.report.HTTPStatus, o.report.Ambiguous = code, status, ambiguous
	o.report.LatencyNS, o.report.NextAttemptAt = latency, &next
	return &DeliveryError{Code: code}
}

func retryDelay(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds > 0 {
		return min(time.Duration(seconds)*time.Second, time.Hour)
	}
	if at, err := http.ParseTime(value); err == nil && at.After(now) {
		return min(at.Sub(now), time.Hour)
	}
	return 0
}

func (o *Output) Write(metrics []telegraf.Metric) error {
	o.writeMu.Lock()
	defer o.writeMu.Unlock()
	if o.client == nil {
		return &DeliveryError{Code: "not_connected"}
	}
	state := o.DeliveryStatus()
	if state.NextAttemptAt != nil && o.now().Before(*state.NextAttemptAt) {
		return &DeliveryError{Code: "backoff"}
	}
	if err := validateMetrics(metrics); err != nil {
		return o.failed("invalid_batch", 0, false, 0, 0)
	}
	body, err := o.serializer.SerializeBatch(metrics)
	if err != nil || len(body) > MaxBodyBytes {
		return o.failed("batch_byte_limit", 0, false, 0, 0)
	}
	encoding := "identity"
	if o.Compression == "gzip" {
		var compressed bytes.Buffer
		writer := gzip.NewWriter(&compressed)
		_, writeErr := writer.Write(body)
		closeErr := writer.Close()
		if writeErr != nil || closeErr != nil {
			return o.failed("compression_failed", 0, false, 0, 0)
		}
		if compressed.Len() < len(body) && compressed.Len() <= MaxBodyBytes {
			body, encoding = compressed.Bytes(), "gzip"
		}
	}
	request, err := http.NewRequest(http.MethodPost, o.URL, bytes.NewReader(body))
	if err != nil {
		return o.failed("request_failed", 0, false, 0, 0)
	}
	secret, err := o.Token.Get()
	if err != nil {
		return o.failed("credential_unavailable", 0, false, 0, 0)
	}
	if !bearerToken.MatchString(secret.String()) {
		secret.Destroy()
		return o.failed("credential_unavailable", 0, false, 0, 0)
	}
	request.Header.Set("Authorization", "Bearer "+secret.String())
	secret.Destroy()
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Encoding", encoding)
	request.Header.Set("User-Agent", "AetherAtlas "+internal.ProductToken())
	o.stateMu.Lock()
	o.report.AttemptedBatches++
	o.stateMu.Unlock()
	start := time.Now()
	response, err := o.client.Do(request)
	latency := time.Since(start).Nanoseconds()
	if err != nil {
		return o.failed("transport_failed", 0, true, 0, latency)
	}
	defer response.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
	if readErr != nil || len(data) > MaxResponseBytes {
		return o.failed("response_unverified", response.StatusCode, true, 0, latency)
	}
	if response.StatusCode != http.StatusNoContent {
		ambiguous := response.StatusCode != 400 && response.StatusCode != 401 && response.StatusCode != 403 && response.StatusCode != 413 && response.StatusCode != 422 && response.StatusCode != 429
		return o.failed("acknowledgement_refused", response.StatusCode, ambiguous, retryDelay(response.Header.Get("Retry-After"), o.now()), latency)
	}
	if len(data) != 0 || response.Header.Get("Content-Length") != "" && response.Header.Get("Content-Length") != "0" || len(response.TransferEncoding) != 0 || response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" {
		return o.failed("acknowledgement_unverified", response.StatusCode, true, 0, latency)
	}
	acknowledged := o.now().UTC()
	o.stateMu.Lock()
	o.failures = 0
	o.report.AcknowledgedBatches++
	o.report.LastAcknowledgedAt, o.report.NextAttemptAt = &acknowledged, nil
	o.report.Outcome, o.report.HTTPStatus, o.report.Ambiguous, o.report.LatencyNS = "acknowledged", response.StatusCode, false, latency
	o.stateMu.Unlock()
	return nil
}

func init() { outputs.Add("aether", func() telegraf.Output { return &Output{} }) }
