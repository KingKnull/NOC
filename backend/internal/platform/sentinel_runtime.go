package platform

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"

	"noc.local/platform/internal/recovery"
	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelcontrol"
)

type SentinelRuntimeConfig struct {
	CACertFile, CAKeyFile, JournalDirectory, StorageKeyFile string
	JournalMaxBytes                                         int64
	JournalMaxRecords                                       int
}
type SentinelRuntime struct {
	Authority *sentinelcontrol.Authority
	Journal   *sentinelcontrol.Journal
}

func NewSentinelRuntime(cfg SentinelRuntimeConfig) (*SentinelRuntime, error) {
	authority, err := sentinelcontrol.LoadAuthority(cfg.CACertFile, cfg.CAKeyFile)
	if err != nil {
		return nil, err
	}
	storage, err := recovery.ReadStorageKey(cfg.StorageKeyFile)
	if err != nil {
		return nil, err
	}
	key, err := storage.DeriveKey("noc/sentinel-sample-journal/v1")
	if err != nil {
		return nil, err
	}
	journal, err := sentinelcontrol.NewJournal(cfg.JournalDirectory, key, cfg.JournalMaxBytes, cfg.JournalMaxRecords)
	clear(key)
	if err != nil {
		return nil, err
	}
	return &SentinelRuntime{authority, journal}, nil
}
func (s *SentinelRuntime) TLSConfig() *tls.Config { return s.Authority.TLSConfig() }
func (s *SentinelRuntime) Close() error           { return nil }

var errSentinelInput = errors.New("sentinel_invalid_request")
var errSentinelUnavailable = errors.New("sentinel_runtime_unavailable")
var errSentinelIdentity = errors.New("sentinel_identity_not_authorized")
var errSentinelCapacity = errors.New("sentinel_retained_capacity")

func sentinelDecode(r *http.Request, out any, limit int) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, int64(limit+1)))
	if err != nil || sentinel.DecodeStrictJSON(raw, out, limit) != nil {
		return errSentinelInput
	}
	return nil
}
func sentinelFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errSentinelInput):
		problem(w, 400, "sentinel_invalid_request", "Supply the bounded exact Sentinel protocol/configuration request.")
	case errors.Is(err, errSentinelIdentity):
		problem(w, 401, "sentinel_identity_not_authorized", "The current native identity or enrollment authority is unavailable.")
	case errors.Is(err, errSentinelUnavailable):
		problem(w, 503, "sentinel_unavailable", "Native Sentinel trust and durable storage are not configured.")
	case errors.Is(err, errSentinelCapacity) || errors.Is(err, sentinelcontrol.ErrCapacity):
		problem(w, 422, "sentinel_capacity", "Retained native capacity is reached; existing originals and authority are preserved.")
	case errors.Is(err, sentinelcontrol.ErrConflict):
		failure(w, ErrIdempotency)
	default:
		failure(w, err)
	}
}

func (s *Server) RegisterSentinelRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel", s.sentinelList)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/enrollments", s.sentinelProposeEnrollment)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/enrollments/{id}/approve", s.sentinelApproveEnrollment)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel/agents/{id}", s.sentinelAgentDetail)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/revoke", s.sentinelRevoke)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/transport", s.sentinelProposeTransport)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/transport/{proposal}/approve", s.sentinelApproveTransport)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/certificates/{request}/recover-issuance", s.sentinelRecoverIssuance)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/configurations", s.sentinelProposeConfiguration)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/configurations/{revision}/approve", s.sentinelApproveConfiguration)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/enroll", s.sentinelEnroll)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/heartbeat", s.sentinelHeartbeat)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/samples", s.sentinelSamples)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/logs", s.sentinelLogs)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/records", s.sentinelRecords)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel/agents/{id}/software", s.sentinelSoftwareList)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel/agents/{id}/software/{snapshot}", s.sentinelSoftwareDetail)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/software/{snapshot}/publish", s.sentinelSoftwarePublish)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity", s.sentinelFIMList)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity/{snapshot}", s.sentinelFIMRead)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity/{snapshot}/baseline", s.sentinelFIMBaseline)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity/{snapshot}/incidents", s.sentinelFIMIncident)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/certificates/renew", s.sentinelRenew)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/certificates/activate", s.sentinelActivateCertificate)
	s.mux.HandleFunc("GET /api/v1/sentinel/{ws}/agents/{id}/configuration", s.sentinelConfiguration)
	s.mux.HandleFunc("POST /api/v1/sentinel/{ws}/agents/{id}/configuration/ack", s.sentinelConfigurationAck)
}
func (s *Server) sentinelAvailable() error {
	if s.Sentinel == nil {
		return errSentinelUnavailable
	}
	return nil
}
func (t *Tx) sentinelOperator(ctx context.Context, p Principal, row Object, action string) (Membership, error) {
	m, err := t.sharedViewMembership(ctx, p, action == "read")
	if err != nil {
		return m, err
	}
	if !allowed(m, action) || row != nil && !visible(m, row) {
		return m, ErrNotFound
	}
	return m, nil
}
