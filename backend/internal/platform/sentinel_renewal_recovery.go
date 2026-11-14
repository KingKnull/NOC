package platform

import (
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
)

// Approval returns only an existing public issuance. It does not change agent
// authority; normal activation independently proves new-key possession.
func (s *Server) sentinelRecoverIssuance(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var body struct {
		PreviousSHA256 string `json:"previous_sha256"`
		CSRSHA256      string `json:"csr_sha256"`
		Reason         string `json:"reason"`
	}
	if sentinelDecode(r, &body, 8<<10) != nil || !sentinel.IsUUID(r.PathValue("request")) || !sentinel.IsSHA256(body.PreviousSHA256) || !sentinel.IsSHA256(body.CSRSHA256) || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || strings.ContainsAny(body.Reason, "\x00\r\n") {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var response sentinel.RenewalResponse
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := s.sentinelAvailable(); err != nil {
			return err
		}
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "approve"); err != nil {
			return err
		}
		if err = t.sentinelAgentScopeAuthority(r.Context(), agent); err != nil {
			return err
		}
		expires, err := time.Parse(time.RFC3339Nano, Str(agent, "certificate_expires_at"))
		if err != nil || t.now.Before(expires) || Str(agent, "certificate_sha256") != body.PreviousSHA256 {
			return ErrConflict
		}
		row, err := t.sentinelGet(r.Context(), "sentinel_certificates", r.PathValue("request"))
		if err != nil || Str(row, "agent_id") != Str(agent, "id") || Str(row, "previous_sha256") != body.PreviousSHA256 || Str(row, "_csr_sha256") != body.CSRSHA256 || Str(row, "state") != "pending" || sentinelGeneration(row) != sentinelGeneration(agent)+1 {
			return ErrConflict
		}
		if sentinel.DecodeStrictJSON(Marshal(row["_issuance"]), &response, 128<<10) != nil || response.RequestID != Str(row, "id") || response.PreviousSHA256 != body.PreviousSHA256 || response.Generation != strconv.FormatInt(sentinelGeneration(row), 10) || response.State != "pending" || response.Identity.AgentID != Str(agent, "id") || response.Identity.WorkspaceID != t.WS || response.Identity.SiteID != Str(agent, "site") || response.Identity.AssetID != Str(agent, "asset_id") || response.Identity.SourceID != Str(agent, "source_id") || response.Identity.IssuingCAPEM != s.Sentinel.Authority.PEM || response.Identity.CertificatePEM != Str(row, "_certificate_pem") {
			return ErrConflict
		}
		block, rest := pem.Decode([]byte(response.Identity.CertificatePEM))
		if block == nil || block.Type != "CERTIFICATE" || len(strings.TrimSpace(string(rest))) != 0 {
			return ErrConflict
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM([]byte(s.Sentinel.Authority.PEM)) || sentinel.PayloadSHA256(cert.Raw) != Str(row, "certificate_sha256") || !response.Identity.ExpiresAt.Equal(cert.NotAfter) {
			return ErrConflict
		}
		if _, err = cert.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: t.now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
			return errSentinelIdentity
		}
		history, err := t.sentinelCertificates(r.Context(), agent)
		if err != nil || len(history) != len(response.CaptureCertificates) {
			return ErrConflict
		}
		for n, h := range history {
			if response.CaptureCertificates[n] != Str(h, "certificate_sha256") {
				return ErrConflict
			}
		}
		return t.Audit(r.Context(), p.ID, "sentinel.certificate.recovery_approved_export", Str(row, "id"), Object{"agent_id": agent["id"], "site": agent["site"], "previous_sha256": body.PreviousSHA256, "csr_sha256": body.CSRSHA256, "certificate_sha256": row["certificate_sha256"], "generation": row["generation"], "reason": body.Reason})
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, response)
}
