package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelcontrol"
)

func sentinelGeneration(row Object) int64 {
	key := "generation"
	if Str(row, "agent_id") == "" {
		key = "certificate_generation"
	}
	n, _ := strconv.ParseInt(Str(row, key), 10, 64)
	return n
}

func sentinelCertificateRow(now time.Time, agent Object, id, generation, previous, pem, csrHash string) Object {
	row := NewObject(now, Object{"agent_id": agent["id"], "site": agent["site"], "asset_id": agent["asset_id"], "source_id": agent["source_id"], "generation": generation, "previous_sha256": previous, "state": "pending", "_certificate_pem": pem, "_csr_sha256": csrHash})
	row["id"] = id
	return row
}
func (t *Tx) sentinelCertificates(ctx context.Context, agent Object) ([]Object, error) {
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT data FROM sentinel_certificates WHERE workspace_id=$1 AND agent_id=$2 ORDER BY generation LIMIT 65", t.WS, Str(agent, "id"))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Object{}
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
		if len(out) > 64 {
			return nil, errSentinelCapacity
		}
		return out, nil
	}
	rows, err := t.sentinelRows(ctx, "sentinel_certificates")
	if err != nil {
		return nil, err
	}
	out := []Object{}
	for _, row := range rows {
		if Str(row, "agent_id") == Str(agent, "id") {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return sentinelGeneration(out[i]) < sentinelGeneration(out[j]) })
	if len(out) > 64 {
		return nil, errSentinelCapacity
	}
	return out, nil
}

// Capture history never grants transport authority. Current source/asset/revoke
// checks remain mandatory at admission and every projection fence.
func (t *Tx) sentinelCaptureAuthority(ctx context.Context, agent Object, fingerprint string, observed time.Time) error {
	row, err := t.sentinelCaptureCertificate(ctx, agent, fingerprint)
	if err != nil || Str(row, "site") != Str(agent, "site") || Str(row, "asset_id") != Str(agent, "asset_id") || Str(row, "source_id") != Str(agent, "source_id") || sentinelGeneration(row) > sentinelGeneration(agent) || Str(row, "state") != "active" && Str(row, "state") != "retired" {
		return errSentinelIdentity
	}
	before, e := time.Parse(time.RFC3339Nano, Str(row, "certificate_not_before"))
	expires, e2 := time.Parse(time.RFC3339Nano, Str(row, "certificate_expires_at"))
	if e != nil || e2 != nil || observed.Before(before) || !observed.Before(expires) || observed.After(t.now.Add(2*time.Minute)) {
		return errSentinelInput
	}
	if Str(row, "state") == "retired" {
		retired, e := time.Parse(time.RFC3339Nano, Str(row, "retired_at"))
		if e != nil || observed.After(retired) {
			return errSentinelIdentity
		}
	}
	return nil
}
func (t *Tx) sentinelCaptureCertificate(ctx context.Context, agent Object, fingerprint string) (Object, error) {
	if t.sql == nil {
		return t.sentinelFind(ctx, "sentinel_certificates", Object{"agent_id": agent["id"], "certificate_sha256": fingerprint})
	}
	var raw []byte
	if err := t.sql.QueryRow(ctx, "SELECT data FROM sentinel_certificates WHERE workspace_id=$1 AND agent_id=$2 AND certificate_sha256=$3", t.WS, Str(agent, "id"), fingerprint).Scan(&raw); err != nil {
		return nil, err
	}
	var row Object
	err := json.Unmarshal(raw, &row)
	return row, err
}

func (s *Server) sentinelRenew(w http.ResponseWriter, r *http.Request) {
	var request sentinel.RenewalRequest
	if sentinelDecode(r, &request, 24<<10) != nil || request.ProtocolVersion != sentinel.ProtocolVersion || !sentinel.IsUUID(request.RequestID) || !sentinel.IsSHA256(request.PreviousSHA256) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	csr, err := sentinelcontrol.ParseCSR(request.CSRPEM)
	if err != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var response sentinel.RenewalResponse
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		current, currentFingerprint, e := s.Sentinel.Authority.VerifyRetainedCertificate(Str(agent, "_certificate_pem"), Str(agent, "id"), t.WS, t.now)
		if e != nil || currentFingerprint != Str(agent, "certificate_sha256") || request.PreviousSHA256 != currentFingerprint || bytes.Equal(csr.RawSubjectPublicKeyInfo, current.RawSubjectPublicKeyInfo) {
			return errSentinelIdentity
		}
		existing, err := t.sentinelGet(r.Context(), "sentinel_certificates", request.RequestID)
		if err == nil {
			if Str(existing, "agent_id") != Str(agent, "id") || Str(existing, "previous_sha256") != request.PreviousSHA256 || Str(existing, "_csr_sha256") != sentinel.PayloadSHA256(csr.Raw) || Str(existing, "state") != "pending" {
				return ErrIdempotency
			}
			return sentinel.DecodeStrictJSON(Marshal(existing["_issuance"]), &response, 128<<10)
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		history, err := t.sentinelCertificates(r.Context(), agent)
		if err != nil {
			return err
		}
		if len(history) >= 64 {
			return errSentinelCapacity
		}
		generation := sentinelGeneration(agent)
		if len(history) != int(generation) {
			return ErrConflict
		}
		if generation > 1 {
			last, e := time.Parse(time.RFC3339Nano, Str(history[len(history)-1], "created_at"))
			if e != nil || t.now.Before(last.Add(time.Hour)) {
				return errSentinelCapacity
			}
		}
		certPEM, cert, err := s.Sentinel.Authority.Issue(csr, Str(agent, "id"), t.WS, t.now)
		if err != nil {
			return err
		}
		fingerprints := []string{}
		for _, row := range history {
			fingerprints = append(fingerprints, Str(row, "certificate_sha256"))
		}
		fingerprint := sentinel.PayloadSHA256(cert.Raw)
		fingerprints = append(fingerprints, fingerprint)
		response = sentinel.RenewalResponse{RequestID: request.RequestID, PreviousSHA256: request.PreviousSHA256, Generation: strconv.FormatInt(generation+1, 10), State: "pending", CaptureCertificates: fingerprints, Identity: sentinel.EnrollmentResponse{AgentID: Str(agent, "id"), WorkspaceID: t.WS, SiteID: Str(agent, "site"), AssetID: Str(agent, "asset_id"), SourceID: Str(agent, "source_id"), CertificatePEM: certPEM, IssuingCAPEM: s.Sentinel.Authority.PEM, ExpiresAt: cert.NotAfter, ConfigRevision: Str(agent, "desired_config_revision"), ConfigSHA256: Str(agent, "desired_config_sha256")}}
		row := sentinelCertificateRow(t.now, agent, request.RequestID, response.Generation, request.PreviousSHA256, certPEM, sentinel.PayloadSHA256(csr.Raw))
		row["certificate_sha256"], row["certificate_expires_at"], row["certificate_not_before"], row["_issuance"] = fingerprint, Stamp(cert.NotAfter), Stamp(cert.NotBefore), response
		return t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.certificate.issued", "sentinel_certificates", row, 0)
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, response)
}

// Pending certificates can call only their own activation. Validity and new-key
// possession are verified afresh even on an existing TLS connection.
func (s *Server) sentinelActivateCertificate(w http.ResponseWriter, r *http.Request) {
	var request sentinel.RenewalActivation
	if sentinelDecode(r, &request, 1024) != nil || request.ProtocolVersion != sentinel.ProtocolVersion || !sentinel.IsUUID(request.RequestID) || !sentinel.IsSHA256(request.PreviousSHA256) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var response sentinel.RenewalActivationResponse
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		if err := s.sentinelAvailable(); err != nil {
			return err
		}
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return errSentinelIdentity
		}
		if err = t.sentinelAgentScopeAuthority(r.Context(), agent); err != nil {
			return err
		}
		row, err := t.sentinelGet(r.Context(), "sentinel_certificates", request.RequestID)
		if err != nil || Str(row, "agent_id") != Str(agent, "id") || Str(row, "previous_sha256") != request.PreviousSHA256 {
			return errSentinelIdentity
		}
		var fingerprint string
		switch sentinelTransportMode(agent) {
		case "mtls":
			if len(r.Header.Values("Authorization")) != 0 || request.KeyProof != "" {
				return errSentinelIdentity
			}
			fingerprint, err = s.Sentinel.Authority.Verify(r.TLS, r.PathValue("id"), t.WS, t.now)
		case "token":
			if err = sentinelTransportToken(r, agent); err != nil {
				return err
			}
			cert, fp, e := s.Sentinel.Authority.VerifyRetainedCertificate(Str(row, "_certificate_pem"), Str(agent, "id"), t.WS, t.now)
			if e != nil || sentinel.VerifyTokenActivation(request, t.WS, Str(agent, "id"), fp, cert.PublicKey) != nil {
				return errSentinelIdentity
			}
			fingerprint = fp
		default:
			return errSentinelIdentity
		}
		if err != nil || fingerprint != Str(row, "certificate_sha256") {
			return errSentinelIdentity
		}
		response = sentinel.RenewalActivationResponse{RequestID: request.RequestID, AgentID: Str(agent, "id"), Generation: Str(row, "generation"), CertificateSHA256: fingerprint, State: "active"}
		if Str(row, "state") == "active" && Str(agent, "certificate_sha256") == fingerprint && Str(agent, "certificate_generation") == Str(row, "generation") {
			return nil
		}
		if Str(row, "state") != "pending" || sentinelGeneration(row) != sentinelGeneration(agent)+1 || Str(agent, "certificate_sha256") != request.PreviousSHA256 {
			return errSentinelIdentity
		}
		previous, err := t.sentinelFind(r.Context(), "sentinel_certificates", Object{"agent_id": agent["id"], "certificate_sha256": request.PreviousSHA256})
		if err != nil || Str(previous, "state") != "active" {
			return errSentinelIdentity
		}
		version := Num(row, "version")
		row["state"], row["activated_at"] = "active", Stamp(t.now)
		if err = t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.certificate.activated", "sentinel_certificates", row, version); err != nil {
			return err
		}
		version = Num(previous, "version")
		previous["state"], previous["retired_at"] = "retired", Stamp(t.now)
		if err = t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.certificate.retired", "sentinel_certificates", previous, version); err != nil {
			return err
		}
		version = Num(agent, "version")
		for _, key := range []string{"certificate_sha256", "certificate_expires_at", "certificate_not_before", "_certificate_pem", "_csr_sha256"} {
			agent[key] = row[key]
		}
		agent["certificate_generation"], agent["certificate_renewed_at"] = row["generation"], Stamp(t.now)
		delete(agent, "reported_renewal")
		return t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.certificate.current", "sentinel_agents", agent, version)
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, response)
}
