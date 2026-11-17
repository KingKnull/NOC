package neighbordelivery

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
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

type Receipt struct {
	BatchID       string    `json:"batch_id"`
	ReceivedAt    time.Time `json:"received_at"`
	AcceptedCount int       `json:"accepted_count"`
	ProfileHash   string    `json:"profile_hash"`
	PayloadHash   string    `json:"payload_hash"`
}

func ValidateReceipt(raw []byte, record Record, now time.Time) error {
	if len(raw) < 1 || len(raw) > MaxReceiptBytes || !utf8.Valid(raw) {
		return ErrReceipt
	}
	var fields map[string]json.RawMessage
	if evidence.Strict(raw, &fields) != nil || len(fields) != 5 {
		return ErrReceipt
	}
	for _, name := range []string{"batch_id", "received_at", "accepted_count", "profile_hash", "payload_hash"} {
		value, ok := fields[name]
		if !ok || bytes.Equal(value, []byte("null")) {
			return ErrReceipt
		}
	}
	var receipt Receipt
	var batch topology.Batch
	if evidence.Strict(raw, &receipt) != nil || evidence.Strict(record.WirePayload, &batch) != nil || receipt.BatchID != record.BatchID || receipt.ProfileHash != record.Identity.ProfileHash || receipt.PayloadHash != record.WireSHA256 || receipt.AcceptedCount != len(batch.Observations) || receipt.ReceivedAt.IsZero() || receipt.ReceivedAt.After(now.Add(30*time.Second)) || receipt.ReceivedAt.Before(batch.ObservedAt.Add(-30*time.Second)) {
		return ErrReceipt
	}
	return nil
}

type Sender struct {
	destination Destination
	identity    Identity
	client      *http.Client
}

// HTTPError preserves only a bounded status and a fixed local classification.
// Untrusted response bodies, URLs and headers are never part of its message.
type HTTPError struct {
	StatusCode int
	cause      error
}

func (e *HTTPError) Error() string { return e.cause.Error() }
func (e *HTTPError) Unwrap() error { return e.cause }

func NewSender(dest Destination, identity Identity) (*Sender, error) {
	if identity.Validate() != nil || !validOrigin(dest.Origin) || dest.Origin != identity.Origin || !validPath(dest.CredentialFile) || dest.TimeoutSeconds < 1 || dest.TimeoutSeconds > 60 {
		return nil, ErrConfig
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	if dest.CAFile != "" {
		raw, err := ReadProtectedFile(dest.CAFile, 1<<20)
		if err != nil {
			return nil, ErrConfig
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(raw) {
			return nil, ErrConfig
		}
		tlsConfig.RootCAs = roots
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = tlsConfig
	transport.ResponseHeaderTimeout = time.Duration(dest.TimeoutSeconds) * time.Second
	transport.DialContext = (&net.Dialer{Timeout: time.Duration(dest.TimeoutSeconds) * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.MaxResponseHeaderBytes = 16 << 10
	client := &http.Client{Transport: transport, Timeout: time.Duration(dest.TimeoutSeconds) * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Sender{destination: dest, identity: identity, client: client}, nil
}

func (s *Sender) Close() { s.client.CloseIdleConnections() }

// Send never treats a transport success, a generic 2xx or an incomplete receipt
// as acknowledgement. Repeated calls send the retained original bytes unchanged.
func (s *Sender) Send(ctx context.Context, record Record) ([]byte, error) {
	if record.Validate(s.identity) != nil {
		return nil, ErrIntegrity
	}
	raw, err := ReadProtectedFile(s.destination.CredentialFile, 1024)
	if err != nil {
		return nil, ErrConfig
	}
	credential := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if len(credential) < 24 || len(credential) > 512 {
		return nil, ErrConfig
	}
	for _, c := range credential {
		if c < 33 || c > 126 {
			return nil, ErrConfig
		}
	}
	endpoint := strings.TrimSuffix(s.destination.Origin, "/") + "/api/v1/ingest/" + s.identity.Profile.ConnectorID + "/neighbors"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(record.WirePayload))
	if err != nil {
		return nil, ErrConfig
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+credential)
	response, err := s.client.Do(req)
	if err != nil {
		return nil, ErrUnconfirmed
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		if response.StatusCode < 100 || response.StatusCode > 599 {
			return nil, ErrUnconfirmed
		}
		return nil, &HTTPError{StatusCode: response.StatusCode, cause: ErrUnconfirmed}
	}
	if !strings.EqualFold(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]), "application/json") {
		return nil, &HTTPError{StatusCode: http.StatusAccepted, cause: ErrReceipt}
	}
	reply, err := io.ReadAll(io.LimitReader(response.Body, MaxReceiptBytes+1))
	if err != nil || ValidateReceipt(reply, record, time.Now()) != nil {
		return nil, &HTTPError{StatusCode: http.StatusAccepted, cause: ErrReceipt}
	}
	return reply, nil
}

type DeliveryStats struct {
	Attempted         int  `json:"attempted"`
	Confirmed         int  `json:"confirmed"`
	Pending           int  `json:"pending"`
	OriginalsRetained bool `json:"originals_retained"`
	LastHTTPStatus    int  `json:"last_http_status,omitempty"`
}

func (s *Sender) Deliver(ctx context.Context, spool *Spool, limit int) (DeliveryStats, error) {
	status := DeliveryStats{OriginalsRetained: true}
	records, err := spool.Pending(limit)
	if err != nil {
		return status, err
	}
	for _, record := range records {
		if err = ctx.Err(); err != nil {
			err = ErrUnconfirmed
			break
		}
		status.Attempted++
		status.LastHTTPStatus = 0
		receipt, sendErr := s.Send(ctx, record)
		if sendErr != nil {
			var rejection *HTTPError
			if errors.As(sendErr, &rejection) {
				status.LastHTTPStatus = rejection.StatusCode
			}
			err = sendErr
			break
		}
		status.LastHTTPStatus = http.StatusAccepted
		if ackErr := spool.Acknowledge(record.BatchID, receipt); ackErr != nil {
			err = ackErr
			break
		}
		status.Confirmed++
	}
	stats, scanErr := spool.Stats()
	if scanErr != nil {
		return status, scanErr
	}
	status.Pending = stats.Pending
	return status, err
}
