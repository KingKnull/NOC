package sentinel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type ProbeCollector struct {
	mu     sync.Mutex
	config ProbeConfig
	roots  map[string]*x509.CertPool
	closed bool
	query  func(context.Context, string, string, string) (dnsProbeResult, error)
}

func NewProbeCollector(cfg ProbeConfig) (*ProbeCollector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	c := &ProbeCollector{config: cfg, roots: map[string]*x509.CertPool{}, query: querySelectedDNS}
	var system *x509.CertPool
	for _, t := range cfg.Targets {
		if t.Kind != "tls" && t.Kind != "https" {
			continue
		}
		var roots *x509.CertPool
		if t.TLSTrust == "system" {
			if system == nil {
				var err error
				system, err = x509.SystemCertPool()
				if err != nil {
					return nil, errors.New("sentinel_probe_system_trust_unavailable")
				}
			}
			roots = system
		} else {
			roots = x509.NewCertPool()
			certs, err := parseCertificates(t.CAPEM)
			if err != nil {
				return nil, err
			}
			for _, cert := range certs {
				roots.AddCert(cert)
			}
		}
		c.roots[t.ID] = roots
	}
	return c, nil
}
func (*ProbeCollector) Name() string { return "probes" }
func (c *ProbeCollector) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.roots = nil
	return nil
}
func probeMetric(name, unit, value string, labels map[string]string) Measurement {
	return metric(name, "gauge", unit, value, copyLabels(labels))
}
func latencyMetric(name string, duration time.Duration, labels map[string]string) Measurement {
	return probeMetric(name, "nanoseconds", strconv.FormatInt(max(0, duration.Nanoseconds()), 10), labels)
}
func probeErrorCode(err error) string {
	var timeout net.Error
	var verify *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return "probe_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.As(err, &verify):
		return "tls_verification_failed"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.Is(err, errMalformed):
		return "malformed_response"
	case errors.Is(err, errBudget):
		return "response_budget_exceeded"
	default:
		for _, code := range []string{"dns_response_error", "dns_no_address", "resolved_address_not_allowed", "dns_extended_response_unsupported", "http_unexpected_status", "http_body_incomplete", "invalid_http_status"} {
			if err != nil && err.Error() == code {
				return code
			}
		}
		return "probe_failed"
	}
}
func (c *ProbeCollector) resolve(ctx context.Context, t ProbeTarget, labels map[string]string) (netip.Addr, []Measurement, error) {
	if literalProbeIP(t.Host) {
		addr, _ := netip.ParseAddr(t.Host)
		return addr, nil, nil
	}
	if !containsExact(c.config.AllowedResolvers, t.Resolver) {
		return netip.Addr{}, nil, errors.New("dns_resolver_not_allowed")
	}
	answer, err := c.query(ctx, t.Resolver, t.Host, t.RecordType)
	if err != nil {
		return netip.Addr{}, nil, err
	}
	labels["resolver"] = t.Resolver
	labels["record_type"] = t.RecordType
	metrics := []Measurement{probeMetric("probe.dns_rcode", "code", strconv.Itoa(int(answer.rcode)), labels), probeMetric("probe.dns_answers", "addresses", strconv.Itoa(len(answer.addresses)), labels), latencyMetric("probe.dns_latency", answer.latency, labels)}
	if answer.rcode != 0 {
		return netip.Addr{}, metrics, errors.New("dns_response_error")
	}
	if len(answer.addresses) == 0 {
		return netip.Addr{}, metrics, errors.New("dns_no_address")
	}
	// Validate every returned address against this exact host's approved set,
	// not merely a global range. Never dial the hostname again after resolution.
	for _, addr := range answer.addresses {
		if !safeProbeIP(addr) || !containsExact(t.AllowedIPs, addr.String()) || !containsExact(c.config.AllowedAddresses, netip.AddrPortFrom(addr, t.Port).String()) {
			return netip.Addr{}, metrics, errors.New("resolved_address_not_allowed")
		}
	}
	return answer.addresses[0], metrics, nil
}
func (c *ProbeCollector) perform(ctx context.Context, t ProbeTarget) ([]Measurement, error) {
	labels := map[string]string{"target_id": t.ID, "host": t.Host, "protocol": t.Kind}
	if t.Port > 0 {
		labels["port"] = strconv.Itoa(int(t.Port))
	}
	if t.Kind == "dns" {
		labels["resolver"] = t.Resolver
		labels["record_type"] = t.RecordType
		answer, err := c.query(ctx, t.Resolver, t.Host, t.RecordType)
		if err != nil {
			return nil, err
		}
		match := answer.rcode == 0 && len(answer.addresses) > 0
		for _, addr := range answer.addresses {
			if !containsExact(t.ExpectedIPs, addr.String()) {
				match = false
			}
		}
		value := "0"
		if match {
			value = "1"
		}
		metrics := []Measurement{probeMetric("probe.dns_rcode", "code", strconv.Itoa(int(answer.rcode)), labels), probeMetric("probe.dns_answers", "addresses", strconv.Itoa(len(answer.addresses)), labels), probeMetric("probe.dns_expected_match", "boolean", value, labels), latencyMetric("probe.dns_latency", answer.latency, labels)}
		if answer.rcode != 0 {
			return metrics, errors.New("dns_response_error")
		}
		return metrics, nil
	}
	address, metrics, err := c.resolve(ctx, t, labels)
	if err != nil {
		return metrics, err
	}
	endpoint := netip.AddrPortFrom(address, t.Port).String()
	if !containsExact(c.config.AllowedAddresses, endpoint) || !containsExact(t.AllowedIPs, address.String()) {
		return metrics, errors.New("resolved_address_not_allowed")
	}
	labels["address"] = endpoint
	dialer := net.Dialer{}
	started := time.Now()
	if t.Kind == "https" {
		labels["path"] = t.Path
		transport := &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true, MaxConnsPerHost: 1, MaxResponseHeaderBytes: 16 << 10, TLSHandshakeTimeout: time.Duration(c.config.TargetTimeout), TLSClientConfig: &tls.Config{RootCAs: c.roots[t.ID], ServerName: t.Host, MinVersion: tls.VersionTLS12}, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if network != "tcp" || addr != net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port))) {
				return nil, errors.New("probe_transport_destination_conflict")
			}
			return dialer.DialContext(ctx, "tcp", endpoint)
		}}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		u := url.URL{Scheme: "https", Host: net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port))), Path: t.Path}
		request, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if err != nil {
			return metrics, err
		}
		response, err := client.Do(request)
		if err != nil {
			return append(metrics, latencyMetric("probe.https_latency", time.Since(started), labels)), err
		}
		defer response.Body.Close()
		if response.StatusCode < 100 || response.StatusCode > 599 {
			return metrics, errors.New("invalid_http_status")
		}
		match := "0"
		if response.StatusCode == t.ExpectedHTTPStatus {
			match = "1"
		}
		metrics = append(metrics, probeMetric("probe.http_status", "code", strconv.Itoa(response.StatusCode), labels), probeMetric("probe.http_expected_match", "boolean", match, labels))
		read, err := io.Copy(io.Discard, io.LimitReader(response.Body, int64(c.config.MaxResponseBytes)+1))
		metrics = append(metrics, latencyMetric("probe.https_latency", time.Since(started), labels))
		if read > int64(c.config.MaxResponseBytes) {
			return metrics, errBudget
		}
		if err != nil {
			return metrics, errors.New("http_body_incomplete")
		}
		if match == "0" {
			return metrics, errors.New("http_unexpected_status")
		}
		return metrics, nil
	}
	conn, err := dialer.DialContext(ctx, "tcp", endpoint)
	if t.Kind == "tcp" {
		value := "0"
		if err == nil {
			value = "1"
			conn.Close()
		}
		metrics = append(metrics, probeMetric("probe.tcp_connected", "boolean", value, labels), latencyMetric("probe.tcp_latency", time.Since(started), labels))
		return metrics, err
	}
	if err != nil {
		return metrics, err
	}
	defer conn.Close()
	tlsConn := tls.Client(conn, &tls.Config{RootCAs: c.roots[t.ID], ServerName: t.Host, MinVersion: tls.VersionTLS12})
	if deadline, ok := ctx.Deadline(); ok {
		tlsConn.SetDeadline(deadline)
	}
	err = tlsConn.HandshakeContext(ctx)
	value := "0"
	if err == nil {
		value = "1"
	}
	metrics = append(metrics, probeMetric("probe.tls_verified", "boolean", value, labels), latencyMetric("probe.tls_latency", time.Since(started), labels))
	if err != nil {
		return metrics, err
	}
	state := tlsConn.ConnectionState()
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		return metrics, errors.New("tls_chain_missing")
	}
	leaf := state.PeerCertificates[0]
	certLabels := copyLabels(labels)
	certLabels["certificate_sha256"] = PayloadSHA256(leaf.Raw)
	now := time.Now().Unix()
	expires := leaf.NotAfter.Unix() - now
	warning := "0"
	if expires <= int64(t.CertificateWarningDays)*86400 {
		warning = "1"
	}
	metrics = append(metrics, probeMetric("probe.certificate_not_before", "seconds", strconv.FormatInt(leaf.NotBefore.Unix(), 10), certLabels), probeMetric("probe.certificate_not_after", "seconds", strconv.FormatInt(leaf.NotAfter.Unix(), 10), certLabels), probeMetric("probe.certificate_expiry", "seconds", strconv.FormatInt(expires, 10), certLabels), probeMetric("probe.certificate_warning", "boolean", warning, certLabels))
	return metrics, nil
}
func (c *ProbeCollector) Collect(ctx context.Context) (Collection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return Collection{}, errors.New("sentinel_collector_closed")
	}
	if err := ctx.Err(); err != nil {
		return Collection{}, err
	}
	result := Collection{ObservedAt: time.Now().UTC(), Measurements: []Measurement{}, Capabilities: []Capability{}}
	partial := false
	for _, t := range c.config.Targets {
		if err := ctx.Err(); err != nil {
			return Collection{}, err
		}
		source := "probe." + t.ID
		maxMetrics := 2
		switch t.Kind {
		case "dns":
			maxMetrics = 4
		case "tls":
			maxMetrics = 6
		case "https":
			maxMetrics = 3
		}
		if t.Kind != "dns" && !literalProbeIP(t.Host) {
			maxMetrics += 3
		}
		if len(result.Measurements)+maxMetrics > c.config.MaxMeasurements {
			partial = true
			result.Capabilities = append(result.Capabilities, Capability{Source: source, State: "unavailable", Code: "cardinality_limit"})
			continue
		}
		targetCtx, cancel := context.WithTimeout(ctx, time.Duration(c.config.TargetTimeout))
		metrics, err := c.perform(targetCtx, t)
		if targetCtx.Err() != nil {
			err = targetCtx.Err()
		}
		cancel()
		state, code := "available", ""
		if err != nil {
			partial = true
			state = "partial"
			if len(metrics) == 0 {
				state = "unavailable"
			}
			code = probeErrorCode(err)
		}
		for _, m := range metrics {
			m.Source = source
			result.Measurements = append(result.Measurements, m)
		}
		result.Capabilities = append(result.Capabilities, Capability{Source: source, State: state, Code: code})
	}
	state := "available"
	if partial {
		state = "partial"
		if len(result.Measurements) == 0 {
			state = "unavailable"
		}
	}
	result.Capabilities = append(result.Capabilities, Capability{Source: "probes", State: state})
	return result, nil
}
