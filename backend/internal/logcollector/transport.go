package logcollector

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Destination struct {
	Origin            string   `json:"origin"`
	AllowedHosts      []string `json:"allowed_hosts"`
	CredentialFile    string   `json:"credential_file"`
	CAFile            string   `json:"ca_file,omitempty"`
	CertificateFile   string   `json:"certificate_file,omitempty"`
	PrivateKeyFile    string   `json:"private_key_file,omitempty"`
	AllowLoopbackHTTP bool     `json:"allow_loopback_http"`
}
type Sender struct {
	destination Destination
	client      *http.Client
	SourceID    string
}

func NewSender(destination Destination, source string) (*Sender, error) {
	origin, err := url.Parse(destination.Origin)
	if err != nil || origin.Host == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" && origin.Path != "/" || !uuidPattern.MatchString(source) {
		return nil, errors.New("invalid_collector_destination")
	}
	allowed := false
	for _, host := range destination.AllowedHosts {
		if strings.EqualFold(host, origin.Hostname()) {
			allowed = true
		}
	}
	ip := net.ParseIP(origin.Hostname())
	if !allowed || origin.Scheme != "https" && !(origin.Scheme == "http" && destination.AllowLoopbackHTTP && ip != nil && ip.IsLoopback()) {
		return nil, errors.New("collector_https_origin_not_approved")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if destination.CAFile != "" {
		raw, err := ReadFile(destination.CAFile, 1<<20, false)
		if err != nil {
			return nil, errors.New("collector_ca_unavailable")
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(raw) {
			return nil, errors.New("collector_ca_invalid")
		}
		tlsConfig.RootCAs = roots
	}
	if destination.CertificateFile != "" || destination.PrivateKeyFile != "" {
		cert, err := ReadFile(destination.CertificateFile, 1<<20, false)
		if err != nil {
			return nil, errors.New("collector_client_certificate_unavailable")
		}
		key, err := ReadFile(destination.PrivateKeyFile, 16384, true)
		if err != nil {
			return nil, errors.New("collector_client_key_unavailable")
		}
		pair, err := tls.X509KeyPair(cert, key)
		if err != nil {
			return nil, errors.New("collector_client_certificate_invalid")
		}
		tlsConfig.Certificates = []tls.Certificate{pair}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = tlsConfig
	transport.ResponseHeaderTimeout = 10 * time.Second
	transport.DialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Sender{destination: destination, client: client, SourceID: source}, nil
}

type wireEvent struct {
	EventID   string         `json:"event_id"`
	RawBase64 string         `json:"raw_base64"`
	Metadata  map[string]any `json:"collector_metadata"`
}
type wireResponse struct {
	Items []struct {
		Index     int    `json:"index"`
		State     string `json:"state"`
		ReceiptID string `json:"receipt_id"`
		Code      string `json:"code"`
		Retryable bool   `json:"retryable"`
	} `json:"items"`
}

// Send acknowledges only explicit per-item durable states, never HTTP 2xx alone.
// Unknown, rejected and ambiguous items stay in the outbox for reconciliation.
func (s *Sender) Send(ctx context.Context, events []Event) ([]string, error) {
	if len(events) < 1 || len(events) > 8 {
		return nil, errors.New("invalid_collector_send_batch")
	}
	token, err := ReadFile(s.destination.CredentialFile, 1024, true)
	if err != nil {
		return nil, errors.New("collector_credential_unavailable")
	}
	credential := strings.TrimSpace(string(token))
	if len(credential) < 24 || len(credential) > 128 || strings.ContainsAny(credential, "\r\n") {
		return nil, errors.New("collector_credential_invalid")
	}
	body := struct {
		SourceID string      `json:"source_id"`
		Events   []wireEvent `json:"events"`
	}{SourceID: s.SourceID}
	for _, e := range events {
		if e.Sentinel != nil {
			return nil, errors.New("collector_native_event_requires_enrolled_transport")
		}
		body.Events = append(body.Events, wireEvent{EventID: e.EventID, RawBase64: e.RawBase64, Metadata: map[string]any{"input_id": e.InputID, "input_generation": e.Generation, "observed_timestamp": e.ObservedAt, "incomplete": e.Incomplete, "incomplete_reason": e.Reason, "collection_mode": e.Mode, "start_offset": e.StartOffset, "end_offset": e.EndOffset, "journal_cursor": e.Checkpoint.Cursor, "journal_boot_id": e.Checkpoint.BootID}})
	}
	raw, err := json.Marshal(body)
	if err != nil || len(raw) > 1<<20 {
		return nil, errors.New("collector_send_body_budget")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(s.destination.Origin, "/")+"/api/v1/logs/ingest/batch", bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("collector_request_invalid")
	}
	request.Header.Set("Authorization", "Bearer "+credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, errors.New("collector_delivery_unconfirmed")
	}
	defer response.Body.Close()
	if response.StatusCode != 202 && response.StatusCode != 207 {
		return nil, errors.New("collector_delivery_unconfirmed")
	}
	reply, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(reply) > 64<<10 {
		return nil, errors.New("collector_receipt_unavailable")
	}
	var result wireResponse
	d := json.NewDecoder(bytes.NewReader(reply))
	if d.Decode(&result) != nil || len(result.Items) != len(events) {
		return nil, errors.New("collector_receipt_incomplete")
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("collector_receipt_invalid")
	}
	seen := map[int]bool{}
	accepted := []string{}
	for _, item := range result.Items {
		if item.Index < 0 || item.Index >= len(events) || seen[item.Index] {
			return nil, errors.New("collector_receipt_index_invalid")
		}
		seen[item.Index] = true
		if item.State == "accepted" || item.State == "indexed" {
			if !uuidPattern.MatchString(item.ReceiptID) {
				return nil, errors.New("collector_receipt_identity_invalid")
			}
			accepted = append(accepted, events[item.Index].EventID)
		}
	}
	return accepted, nil
}

func (s *Sender) Deliver(ctx context.Context, store *Store) (int, error) {
	events, pendingErr := store.PendingFair(8)
	if pendingErr != nil {
		return 0, pendingErr
	}
	if len(events) == 0 {
		return 0, nil
	}
	accepted, err := s.Send(ctx, events)
	if err != nil {
		return 0, err
	}
	for i, id := range accepted {
		if err = store.Acknowledge(id); err != nil {
			return i, err
		}
	}
	return len(accepted), nil
}
