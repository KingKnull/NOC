package sentinel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func (c ControlPlaneConfig) Validate() error {
	if c.AuthenticationMode() != "mtls" && c.AuthenticationMode() != "token" || c.AuthenticationMode() == "token" && (!safeAbsolute(c.TokenFile) || pathsOverlap(c.TokenFile, c.IdentityDirectory) || c.TokenFile == c.ServerCAFile) || c.AuthenticationMode() == "mtls" && c.TokenFile != "" {
		return errors.New("sentinel_transport_authentication_configuration_invalid")
	}
	u, err := url.Parse(c.Origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || u.Hostname() == "" || len(c.Origin) > 2048 || strings.ContainsAny(c.Origin, "\x00\r\n") || !IsUUID(c.WorkspaceID) || !safeAbsolute(c.ServerCAFile) || !safeAbsolute(c.IdentityDirectory) || time.Duration(c.RequestTimeout) < time.Second || time.Duration(c.RequestTimeout) > time.Minute || c.MaxBytesPerSecond < 1024 || c.MaxBytesPerSecond > 64<<20 || len(c.AllowedHosts) < 1 || len(c.AllowedHosts) > 16 {
		return errors.New("sentinel_control_plane_configuration_invalid")
	}
	if u.Port() != "" {
		if _, err := net.LookupPort("tcp", u.Port()); err != nil {
			return errors.New("sentinel_control_plane_port_invalid")
		}
	}
	found := false
	seen := map[string]bool{}
	for _, host := range c.AllowedHosts {
		if host == "" || host != strings.ToLower(host) || len(host) > 253 || strings.ContainsAny(host, "/*@?#\\ \r\n\x00") || seen[host] {
			return errors.New("sentinel_allowed_host_invalid")
		}
		seen[host] = true
		if host == strings.ToLower(u.Hostname()) {
			found = true
		}
	}
	if !found {
		return errors.New("sentinel_destination_not_allowed")
	}
	return nil
}

type identityBundle struct {
	Format              int                `json:"format"`
	Origin              string             `json:"origin"`
	PrivateKeyPEM       string             `json:"private_key_pem"`
	Enrollment          EnrollmentResponse `json:"enrollment"`
	CaptureCertificates []string           `json:"capture_certificates,omitempty"`
	RenewedAt           time.Time          `json:"renewed_at,omitempty"`
}
type pendingEnrollment struct {
	Format        int               `json:"format"`
	WorkspaceID   string            `json:"workspace_id"`
	Origin        string            `json:"origin"`
	TokenSHA256   string            `json:"token_sha256"`
	PrivateKeyPEM string            `json:"private_key_pem"`
	Request       EnrollmentRequest `json:"request"`
}
type Identity struct {
	Enrollment          EnrollmentResponse
	Certificate         tls.Certificate
	CertificateSHA256   string
	CaptureCertificates []string
	RenewedAt           time.Time
	directory, lock     *os.File
}

func (i *Identity) Close() error {
	if i == nil || i.lock == nil {
		return nil
	}
	err := errors.Join(i.lock.Close(), i.directory.Close())
	i.lock = nil
	return err
}

func parseCertificates(raw string) ([]*x509.Certificate, error) {
	if len(raw) > 32<<10 {
		return nil, errors.New("sentinel_certificate_byte_limit")
	}
	var certificates []*x509.Certificate
	for len(strings.TrimSpace(raw)) > 0 {
		block, rest := pem.Decode([]byte(raw))
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) > 0 {
			return nil, errors.New("sentinel_certificate_pem_invalid")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, errors.New("sentinel_certificate_invalid")
		}
		certificates = append(certificates, cert)
		raw = string(rest)
		if len(certificates) > 4 {
			return nil, errors.New("sentinel_certificate_chain_limit")
		}
	}
	if len(certificates) == 0 {
		return nil, errors.New("sentinel_certificate_missing")
	}
	return certificates, nil
}
func validateIdentity(bundle identityBundle, workspace string) (*Identity, error) {
	return validateIdentityAt(bundle, workspace, time.Now())
}
func validateIdentityAt(bundle identityBundle, workspace string, at time.Time) (*Identity, error) {
	r := bundle.Enrollment
	if bundle.Format != 1 && bundle.Format != 2 || !IsUUID(r.AgentID) || r.WorkspaceID != workspace || !IsUUID(r.AssetID) || !IsUUID(r.SourceID) || r.SiteID == "" || len(r.SiteID) > 128 || strings.ContainsAny(r.SiteID, "\x00\r\n") || !positiveInteger(r.ConfigRevision) || !IsSHA256(r.ConfigSHA256) {
		return nil, errors.New("sentinel_enrollment_binding_invalid")
	}
	pair, err := tls.X509KeyPair([]byte(r.CertificatePEM), []byte(bundle.PrivateKeyPEM))
	if err != nil {
		return nil, errors.New("sentinel_enrollment_key_invalid")
	}
	key, ok := pair.PrivateKey.(ed25519.PrivateKey)
	if !ok || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("sentinel_enrollment_key_algorithm_invalid")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	if leaf.IsCA || leaf.SerialNumber.Sign() <= 0 || leaf.NotAfter.Sub(leaf.NotBefore) > 30*24*time.Hour || !leaf.NotAfter.Equal(r.ExpiresAt) || len(leaf.URIs) != 2 || len(leaf.DNSNames) > 0 || len(leaf.IPAddresses) > 0 || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return nil, errors.New("sentinel_enrollment_certificate_invalid")
	}
	agent, tenant := false, false
	for _, uri := range leaf.URIs {
		if uri.String() == AgentURI(r.AgentID) {
			agent = true
		}
		if uri.String() == WorkspaceURI(workspace) {
			tenant = true
		}
	}
	if !agent || !tenant {
		return nil, errors.New("sentinel_enrollment_san_invalid")
	}
	ca, err := parseCertificates(r.IssuingCAPEM)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	intermediates := x509.NewCertPool()
	for _, cert := range ca {
		if !cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
			return nil, errors.New("sentinel_enrollment_issuer_invalid")
		}
		roots.AddCert(cert)
	}
	for _, raw := range pair.Certificate[1:] {
		cert, err := x509.ParseCertificate(raw)
		if err != nil {
			return nil, err
		}
		intermediates.AddCert(cert)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, CurrentTime: at}); err != nil {
		return nil, errors.New("sentinel_enrollment_chain_invalid")
	}
	clientEKU := false
	for _, eku := range leaf.ExtKeyUsage {
		if eku == x509.ExtKeyUsageClientAuth {
			clientEKU = true
		}
	}
	if !clientEKU {
		return nil, errors.New("sentinel_enrollment_eku_invalid")
	}
	pair.Leaf = leaf
	fingerprint := PayloadSHA256(leaf.Raw)
	history := bundle.CaptureCertificates
	if bundle.Format == 1 {
		if len(history) != 0 || !bundle.RenewedAt.IsZero() {
			return nil, errors.New("sentinel_legacy_identity_history_invalid")
		}
		history = []string{fingerprint}
	} else if !validCertificateHistory(history, fingerprint) || !utcTime(bundle.RenewedAt) {
		return nil, errors.New("sentinel_identity_history_invalid")
	}
	return &Identity{Enrollment: r, Certificate: pair, CertificateSHA256: fingerprint, CaptureCertificates: append([]string(nil), history...), RenewedAt: bundle.RenewedAt}, nil
}

// LoadIdentity holds the identity lock until Close. An expired identity fails
// closed; its persisted files and sample backlog are retained for remediation.
func LoadIdentity(c ControlPlaneConfig) (*Identity, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	dir, lock, err := lockedDirectory(c.IdentityDirectory, "instance.lock")
	if err != nil {
		return nil, err
	}
	if _, err = inspectIdentityDirectory(dir, lock); err != nil {
		lock.Close()
		dir.Close()
		return nil, err
	}
	raw, err := readPrivateAt(dir, "identity.json", 64<<10)
	var bundle identityBundle
	if err == nil {
		err = DecodeStrictJSON(raw, &bundle, 64<<10)
	}
	var identity *Identity
	if err == nil && bundle.Origin != c.Origin {
		err = errors.New("sentinel_identity_origin_conflict")
	}
	if err == nil {
		entries, e := inspectIdentityDirectory(dir, lock)
		err = e
		if err == nil && hasConfigurationCandidate(entries) {
			var owner *Identity
			owner, err = validateIdentity(bundle, c.WorkspaceID)
			if err == nil {
				owner.directory, owner.lock = dir, lock
				_, err = inspectConfigurationCache(c, owner)
			}
		} else if err == nil {
			err = recoverRenewalPublication(dir, lock, c, bundle, raw)
		}
		if err == nil {
			raw, err = readPrivateAt(dir, "identity.json", 64<<10)
			if err == nil {
				err = DecodeStrictJSON(raw, &bundle, 64<<10)
			}
		}
	}
	if err == nil {
		identity, err = validateIdentity(bundle, c.WorkspaceID)
		if err != nil {
			// Historical validation grants no transport/capture authority. It is
			// used only to finish a durable already-issued pending renewal.
			identity, err = loadPendingRenewalIdentity(dir, bundle, c)
		}
	}
	if err == nil {
		err = reconcileInitialEnrollment(dir, lock, c, bundle, raw)
	}
	if err != nil {
		lock.Close()
		dir.Close()
		return nil, err
	}
	identity.directory = dir
	identity.lock = lock
	return identity, nil
}

// Enroll is explicit and retryable with the same protected token and persisted
// CSR/key after an ambiguous response. It never silently rotates an identity.
func Enroll(ctx context.Context, c ControlPlaneConfig, tokenFile, hostname string) (EnrollmentResponse, error) {
	var empty EnrollmentResponse
	if err := c.Validate(); err != nil {
		return empty, err
	}
	if hostname == "" || len(hostname) > 253 || strings.ContainsAny(hostname, "\x00\r\n\t ") {
		return empty, errors.New("sentinel_hostname_invalid")
	}
	tokenRaw, err := readSafeFile(tokenFile, 256, true)
	if err != nil {
		return empty, errors.New("sentinel_enrollment_token_file_unsafe")
	}
	token := strings.TrimSpace(string(tokenRaw))
	if len(token) < 32 || len(token) > 256 || strings.ContainsAny(token, "\r\n\t \x00") {
		return empty, errors.New("sentinel_enrollment_token_invalid")
	}
	dir, lock, err := lockedDirectory(c.IdentityDirectory, "instance.lock")
	if err != nil {
		return empty, err
	}
	defer dir.Close()
	defer lock.Close()
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return empty, err
	}
	if hasIdentityCandidate(entries) {
		return empty, ErrQueueIntegrity
	}
	if !entries["identity.json"] && (entries["applied.yaml"] || entries["renewal.json"]) {
		return empty, ErrQueueIntegrity
	}
	f, err := openAt(dir, "identity.json", syscall.O_RDONLY)
	if err == nil {
		f.Close()
		return empty, errors.New("sentinel_already_enrolled")
	}
	if !errors.Is(err, syscall.ENOENT) {
		return empty, err
	}
	var pending pendingEnrollment
	raw, err := readPrivateAt(dir, "pending.json", 16<<10)
	if errors.Is(err, syscall.ENOENT) {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return empty, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return empty, err
		}
		csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: hostname}}, key)
		if err != nil {
			return empty, err
		}
		pending = pendingEnrollment{Format: 1, WorkspaceID: c.WorkspaceID, Origin: c.Origin, TokenSHA256: PayloadSHA256([]byte(token)), PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), Request: EnrollmentRequest{ProtocolVersion: ProtocolVersion, Hostname: hostname, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))}}
		raw, err = json.Marshal(pending)
		if err != nil {
			return empty, err
		}
		if err = anonymousPrivateWrite(dir, "pending.json", raw); err != nil {
			return empty, err
		}
	} else if err != nil || DecodeStrictJSON(raw, &pending, 16<<10) != nil {
		return empty, errors.New("sentinel_pending_enrollment_invalid")
	}
	if err = pending.validate(c, hostname, PayloadSHA256([]byte(token))); err != nil {
		return empty, err
	}
	intentRaw := append([]byte(nil), raw...)
	client, err := newClient(c, nil)
	if err != nil {
		return empty, err
	}
	defer client.Close()
	body, err := json.Marshal(pending.Request)
	if err != nil {
		return empty, err
	}
	var response EnrollmentResponse
	if err = client.request(ctx, "POST", "/api/v1/sentinel/"+c.WorkspaceID+"/enroll", token, body, &response, 64<<10); err != nil {
		return empty, err
	}
	bundle := identityBundle{Format: 1, Origin: c.Origin, PrivateKeyPEM: pending.PrivateKeyPEM, Enrollment: response}
	if _, err = validateIdentity(bundle, c.WorkspaceID); err != nil {
		return empty, err
	}
	raw, err = json.Marshal(bundle)
	if err != nil {
		return empty, err
	}
	entries, err = inspectIdentityDirectory(dir, lock)
	if err != nil || entries["identity.json"] || entries["applied.yaml"] || entries["renewal.json"] {
		return empty, errors.Join(ErrQueueIntegrity, err)
	}
	currentIntent, err := readPrivateAt(dir, "pending.json", 16<<10)
	if err != nil || !bytes.Equal(currentIntent, intentRaw) {
		return empty, errors.Join(ErrQueueIntegrity, err)
	}
	if err = anonymousPrivateWrite(dir, "identity.json", raw); err != nil {
		return empty, err
	}
	if err = syscall.Unlinkat(int(dir.Fd()), "pending.json"); err != nil {
		return empty, err
	}
	if err = dir.Sync(); err != nil {
		return empty, err
	}
	return response, nil
}

type Client struct {
	config         ControlPlaneConfig
	identity       *Identity
	http           *http.Client
	transport      *http.Transport
	bandwidthMu    sync.Mutex
	nextSend       time.Time
	payloadSlot    chan struct{}
	controlSlot    chan struct{}
	logInputStatus atomic.Bool
}

func NewClient(c ControlPlaneConfig, identity *Identity) (*Client, error) {
	if identity == nil || identity.Enrollment.WorkspaceID != c.WorkspaceID {
		return nil, errors.New("sentinel_enrolled_identity_required")
	}
	return newClient(c, identity)
}
func newClient(c ControlPlaneConfig, identity *Identity) (*Client, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	raw, err := readSafeFile(c.ServerCAFile, 32<<10, false)
	if err != nil {
		return nil, errors.New("sentinel_server_ca_file_unsafe")
	}
	certs, err := parseCertificates(string(raw))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	for _, cert := range certs {
		if !cert.IsCA {
			return nil, errors.New("sentinel_server_ca_invalid")
		}
		roots.AddCert(cert)
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}
	if identity != nil && c.AuthenticationMode() == "mtls" {
		tlsConfig.Certificates = []tls.Certificate{identity.Certificate}
	}
	if identity != nil && c.AuthenticationMode() == "token" {
		if _, err := readTransportToken(c.TokenFile); err != nil {
			return nil, err
		}
	}
	t := &http.Transport{Proxy: nil, TLSClientConfig: tlsConfig, DialContext: (&net.Dialer{Timeout: time.Duration(c.RequestTimeout), KeepAlive: 30 * time.Second}).DialContext, TLSHandshakeTimeout: time.Duration(c.RequestTimeout), ResponseHeaderTimeout: time.Duration(c.RequestTimeout), MaxResponseHeaderBytes: 16 << 10, MaxIdleConns: 2, MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, DisableCompression: true}
	return &Client{config: c, identity: identity, transport: t,
		payloadSlot: make(chan struct{}, 1), controlSlot: make(chan struct{}, 1),
		http: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("sentinel_redirect_forbidden") }}}, nil
}
func (c *Client) Close() { c.transport.CloseIdleConnections() }

func (c *Client) request(ctx context.Context, method, path, token string, body []byte, out any, maxResponse int) error {
	return c.boundedRequest(ctx, false, method, path, token, body, out, maxResponse)
}

func (c *Client) telemetryRequest(ctx context.Context, path string, body []byte, out any, maxResponse int) error {
	return c.boundedRequest(ctx, true, "POST", path, "", body, out, maxResponse)
}

func (c *Client) boundedRequest(ctx context.Context, telemetry bool, method, path, token string, body []byte, out any, maxResponse int) error {
	if len(body) > MaxSampleBytes {
		return errors.New("sentinel_request_byte_limit")
	}
	if c.identity != nil && !c.identity.Current() {
		return errors.New("sentinel_identity_expired")
	}
	// One telemetry request leaves a connection eligible for control traffic.
	// Slot waits have their own unchanged network timeout, not payload credit.
	slot := c.controlSlot
	if telemetry {
		slot = c.payloadSlot
	}
	wait, cancelWait := context.WithTimeout(ctx, time.Duration(c.config.RequestTimeout))
	defer cancelWait()
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-wait.Done():
		return errors.New("sentinel_transport_unconfirmed")
	}
	var expires time.Time
	if c.identity != nil {
		if !c.identity.Current() {
			return errors.New("sentinel_identity_expired")
		}
		expires = c.identity.Certificate.Leaf.NotAfter
	}
	ctx, budget := newRequestBudget(ctx, time.Duration(c.config.RequestTimeout), len(body), c.config.MaxBytesPerSecond, expires)
	defer budget.close()
	req, err := http.NewRequestWithContext(ctx, method, c.config.Origin+path, &pacedBody{client: c, ctx: ctx, reader: bytes.NewReader(body), budget: budget})
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else if c.identity != nil && c.config.AuthenticationMode() == "token" {
		secret, err := readTransportToken(c.config.TokenFile)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	response, err := c.http.Do(req)
	budget.finishUpload()
	if err != nil {
		return errors.New("sentinel_transport_unconfirmed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return errors.New("sentinel_server_response_unconfirmed")
	}
	if response.Header.Get("Content-Encoding") != "" {
		return errors.New("sentinel_response_encoding_forbidden")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, int64(maxResponse)+1))
	if err != nil || ctx.Err() != nil {
		return errors.New("sentinel_response_incomplete")
	}
	return DecodeStrictJSON(raw, out, maxResponse)
}
func (c *Client) agentPath() string {
	return "/api/v1/sentinel/" + c.config.WorkspaceID + "/agents/" + c.identity.Enrollment.AgentID
}

func (c *Client) Send(ctx context.Context, p *PendingSample) (SampleReceipt, error) {
	var receipt SampleReceipt
	if p == nil || p.Request.Sample.AgentID != c.identity.Enrollment.AgentID || !c.identity.AcceptsCapture(p.Request.Sample.CertificateSHA256) || p.SHA256 != PayloadSHA256(p.Canonical) {
		return receipt, errors.New("sentinel_pending_sample_identity_invalid")
	}
	canonical, err := CanonicalSampleBytes(p.Request)
	if err != nil || !bytes.Equal(canonical, p.Canonical) {
		return receipt, errors.New("sentinel_pending_sample_payload_invalid")
	}
	if err := c.telemetryRequest(ctx, c.agentPath()+"/samples", p.Canonical, &receipt, 16<<10); err != nil {
		return receipt, err
	}
	if receipt.State != "accepted" || receipt.EventID != p.Request.EventID || receipt.SHA256 != p.SHA256 || !IsUUID(receipt.ReceiptID) || !utcTime(receipt.ReceivedAt) {
		return receipt, errors.New("sentinel_receipt_unconfirmed")
	}
	return receipt, nil
}

// Current does not assert server-side revocation status, only cert validity.
func (i *Identity) Current() bool {
	if i == nil || i.Certificate.Leaf == nil {
		return false
	}
	now := time.Now()
	return !now.Before(i.Certificate.Leaf.NotBefore) && now.Before(i.Certificate.Leaf.NotAfter)
}

// pacedBody bounds total payload bandwidth across concurrent requests to the
// configured rate with at most one 100ms/64KiB initial burst. Only deliberate
// local waits pause the network budget; all wall time has a finite deadline.
type pacedBody struct {
	client *Client
	ctx    context.Context
	reader *bytes.Reader
	budget *requestBudget
}

func (p *pacedBody) Close() error { p.budget.finishUpload(); return nil }

func (p *pacedBody) Read(out []byte) (int, error) {
	if p.reader.Len() == 0 {
		return 0, io.EOF
	}
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n := min(len(out), p.reader.Len(), int(min(int64(64<<10), max(int64(1), p.client.config.MaxBytesPerSecond/10))))
	if n == 0 {
		return 0, nil
	}
	p.client.bandwidthMu.Lock()
	slot := maxTime(time.Now(), p.client.nextSend)
	p.client.nextSend = slot.Add(time.Duration(int64(n) * int64(time.Second) / p.client.config.MaxBytesPerSecond))
	p.client.bandwidthMu.Unlock()
	wait := max(0, time.Until(slot))
	if wait > 0 {
		p.budget.pause()
	}
	completed := scheduledWait(p.ctx, wait)
	if wait > 0 {
		p.budget.resume()
	}
	if !completed {
		return 0, p.ctx.Err()
	}
	return p.reader.Read(out[:n])
}
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func (c *Client) Heartbeat(ctx context.Context, request HeartbeatRequest) (HeartbeatResponse, error) {
	var response HeartbeatResponse
	if request.ProtocolVersion != ProtocolVersion || !IsUUID(request.ProducerID) || !utcTime(request.ObservedAt) || !positiveInteger(request.AppliedConfigRevision) || !IsSHA256(request.AppliedConfigSHA256) {
		return response, errors.New("sentinel_heartbeat_invalid")
	}
	if request.Logs != nil {
		if err := request.Logs.Validate(); err != nil {
			return response, err
		}
		if !c.logInputStatus.Load() {
			copy := *request.Logs
			copy.InputStatus = nil
			request.Logs = &copy
		}
	}
	if request.Renewal != nil {
		if err := request.Renewal.Validate(); err != nil {
			return response, err
		}
	}
	raw, err := json.Marshal(request)
	limit := 16 << 10
	if request.Logs != nil && request.Logs.InputStatus != nil {
		limit = 32 << 10
	}
	if err == nil && len(raw) > limit {
		err = errors.New("sentinel_heartbeat_payload_limit")
	}
	if err == nil {
		err = c.request(ctx, "POST", c.agentPath()+"/heartbeat?log_input_status=1", "", raw, &response, 16<<10)
	}
	if err == nil && (response.AgentID != c.identity.Enrollment.AgentID || response.State != "active" || !utcTime(response.ReceivedAt) || !positiveInteger(response.DesiredConfigRevision) || !IsSHA256(response.DesiredConfigSHA256) || response.LogInputStatusFormat != 0 && response.LogInputStatusFormat != 1) {
		err = errors.New("sentinel_heartbeat_response_invalid")
	}
	c.logInputStatus.Store(err == nil && response.LogInputStatusFormat == 1)
	return response, err
}
func (c *Client) Configuration(ctx context.Context) (ConfigurationResponse, Config, error) {
	return c.configuration(ctx, "", "")
}
func (c *Client) configuration(ctx context.Context, revision, hash string) (ConfigurationResponse, Config, error) {
	var response ConfigurationResponse
	path := c.agentPath() + "/configuration?format=approved-v1"
	if revision != "" || hash != "" {
		if !positiveInteger(revision) || !IsSHA256(hash) {
			return response, Config{}, ErrQueueIntegrity
		}
		path += "&revision=" + revision + "&sha256=" + hash
	}
	if err := c.request(ctx, "GET", path, "", nil, &response, MaxApprovedConfigurationBytes); err != nil {
		return response, Config{}, err
	}
	cfg, err := VerifyApprovedConfiguration(response, c.identity, time.Now())
	if err == nil && revision != "" && (response.Revision != revision || response.SHA256 != hash) {
		err = ErrQueueIntegrity
	}
	return response, cfg, err
}
func (c *Client) AcknowledgeConfiguration(ctx context.Context, ack ConfigurationAck) error {
	if ack.State != "applied" || !positiveInteger(ack.Revision) || !IsSHA256(ack.SHA256) {
		return errors.New("sentinel_configuration_ack_invalid")
	}
	raw, err := json.Marshal(ack)
	if err != nil {
		return err
	}
	var response ConfigurationAck
	if err = c.request(ctx, "POST", c.agentPath()+"/configuration/ack", "", raw, &response, 16<<10); err != nil {
		return err
	}
	if response != ack {
		return errors.New("sentinel_configuration_ack_conflict")
	}
	return nil
}
