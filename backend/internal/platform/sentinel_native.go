package platform

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelcontrol"
)

func (t *Tx) sentinelAgentAuthority(ctx context.Context, agent Object) error {
	if err := t.sentinelAgentScopeAuthority(ctx, agent); err != nil {
		return err
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(agent, "certificate_expires_at"))
	if err != nil || !t.now.Before(expires) {
		return errSentinelIdentity
	}
	return nil
}
func (t *Tx) sentinelAgentScopeAuthority(ctx context.Context, agent Object) error {
	if err := t.RequireActive(ctx); err != nil {
		return err
	}
	if Str(agent, "state") != "active" || Str(agent, "source_state") != "active" {
		return errSentinelIdentity
	}
	if _, err := t.sentinelAsset(ctx, agent); err != nil {
		return errSentinelIdentity
	}
	source, err := t.Get(ctx, "connectors", Str(agent, "source_id"))
	if err != nil || Str(source, "kind") != "native_sentinel" || Str(source, "state") != "active" || Str(source, "site") != Str(agent, "site") || Str(source, "sentinel_agent_id") != Str(agent, "id") || Str(source, "asset_id") != Str(agent, "asset_id") {
		return errSentinelIdentity
	}
	if t.sql != nil {
		var id string
		if err = t.sql.QueryRow(ctx, "SELECT id::text FROM connectors WHERE workspace_id=$1 AND id=$2 FOR SHARE", t.WS, Str(agent, "source_id")).Scan(&id); err != nil {
			return err
		}
	}
	return nil
}
func (s *Server) sentinelNative(ctx context.Context, t *Tx, r *http.Request) (Object, error) {
	if err := s.sentinelAvailable(); err != nil {
		return nil, err
	}
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 {
		return nil, errSentinelIdentity
	}
	agent, err := t.sentinelGet(ctx, "sentinel_agents", r.PathValue("id"))
	if err != nil {
		return nil, errSentinelIdentity
	}
	var fingerprint string
	switch sentinelTransportMode(agent) {
	case "mtls":
		if len(r.Header.Values("Authorization")) != 0 {
			return nil, errSentinelIdentity
		}
		fingerprint, err = s.Sentinel.Authority.Verify(r.TLS, r.PathValue("id"), t.WS, t.now)
	case "token":
		if err = sentinelTransportToken(r, agent); err != nil {
			return nil, err
		}
		_, fingerprint, err = s.Sentinel.Authority.VerifyRetainedCertificate(Str(agent, "_certificate_pem"), r.PathValue("id"), t.WS, t.now)
	default:
		return nil, errSentinelIdentity
	}
	if err != nil || Str(agent, "certificate_sha256") != fingerprint {
		return nil, errSentinelIdentity
	}
	if err = t.sentinelAgentAuthority(ctx, agent); err != nil {
		return nil, err
	}
	return agent, nil
}
func sentinelBindProducer(agent Object, producer string) error {
	if !sentinel.IsUUID(producer) {
		return errSentinelInput
	}
	old := Str(agent, "producer_id")
	if old != "" && old != producer {
		return errSentinelIdentity
	}
	agent["producer_id"] = producer
	return nil
}

func (s *Server) sentinelEnroll(w http.ResponseWriter, r *http.Request) {
	if err := s.sentinelAvailable(); err != nil {
		sentinelFailure(w, err)
		return
	}
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 {
		sentinelFailure(w, errSentinelIdentity)
		return
	}
	authorization := r.Header.Get("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") || len(authorization) != 7+64 {
		sentinelFailure(w, errSentinelIdentity)
		return
	}
	tokenHash := HashToken(strings.TrimPrefix(authorization, "Bearer "))
	var request sentinel.EnrollmentRequest
	if sentinelDecode(r, &request, 32<<10) != nil || request.ProtocolVersion != sentinel.ProtocolVersion || !sentinelHostname.MatchString(request.Hostname) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	csr, err := sentinelcontrol.ParseCSR(request.CSRPEM)
	if err != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	requestHash := sentinel.PayloadSHA256(Marshal(Object{"protocol_version": request.ProtocolVersion, "hostname": request.Hostname, "csr_der": csr.Raw}))
	var response sentinel.EnrollmentResponse
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		enrollment, err := t.sentinelFind(r.Context(), "sentinel_enrollments", Object{"_token_sha256": tokenHash})
		if err != nil {
			return errSentinelIdentity
		}
		expires, e := time.Parse(time.RFC3339Nano, Str(enrollment, "expires_at"))
		if e != nil || !t.now.Before(expires) || request.Hostname != Str(enrollment, "hostname") {
			return errSentinelIdentity
		}
		for _, check := range []struct{ id, action string }{{Str(enrollment, "proposed_by"), "engineer"}, {Str(enrollment, "approved_by"), "approve"}} {
			if _, err = t.sentinelOperator(r.Context(), Principal{ID: check.id}, enrollment, check.action); err != nil {
				return errSentinelIdentity
			}
		}
		if _, err = t.sentinelAsset(r.Context(), enrollment); err != nil {
			return errSentinelIdentity
		}
		if Str(enrollment, "state") == "enrolled" {
			if Str(enrollment, "_request_sha256") != requestHash {
				return errSentinelIdentity
			}
			agent, err := t.sentinelGet(r.Context(), "sentinel_agents", Str(enrollment, "agent_id"))
			if err != nil {
				return errSentinelIdentity
			}
			if err = t.sentinelAgentAuthority(r.Context(), agent); err != nil {
				return err
			}
			if Str(agent, "_csr_sha256") != sentinel.PayloadSHA256(csr.Raw) {
				return errSentinelIdentity
			}
			return sentinel.DecodeStrictJSON(Marshal(enrollment["_issuance"]), &response, 64<<10)
		}
		if Str(enrollment, "state") != "approved" {
			return errSentinelIdentity
		}
		agents, err := t.sentinelRows(r.Context(), "sentinel_agents")
		if err != nil {
			return err
		}
		if len(agents) >= 100 {
			return errSentinelCapacity
		}
		for _, agent := range agents {
			if Str(agent, "asset_id") == Str(enrollment, "asset_id") && Str(agent, "state") == "active" {
				return ErrConflict
			}
		}
		agentID, sourceID := ID(), ID()
		certPEM, cert, err := s.Sentinel.Authority.Issue(csr, agentID, t.WS, t.now)
		if err != nil {
			return err
		}
		source := NewObject(t.now, Object{"id": sourceID, "name": "SENTINEL · " + request.Hostname, "kind": "native_sentinel", "site": enrollment["site"], "asset_id": enrollment["asset_id"], "sentinel_agent_id": agentID, "state": "active", "description": "Native certificate-bound metrics source. No Telegraf credential or remote execution authority."})
		source["id"] = sourceID
		if err = t.Put(r.Context(), "connectors", source, 0); err != nil {
			return err
		}
		agent := NewObject(t.now, Object{"id": agentID, "site": enrollment["site"], "asset_id": enrollment["asset_id"], "source_id": sourceID, "hostname": request.Hostname, "state": "active", "source_state": "active", "certificate_sha256": sentinel.PayloadSHA256(cert.Raw), "certificate_expires_at": Stamp(cert.NotAfter), "certificate_not_before": Stamp(cert.NotBefore), "desired_config_revision": enrollment["config_revision"], "desired_config_sha256": enrollment["config_sha256"], "applied_config_revision": "", "applied_config_sha256": "", "_certificate_pem": certPEM, "_csr_sha256": sentinel.PayloadSHA256(csr.Raw), "enrollment_id": enrollment["id"]})
		agent["id"] = agentID
		agent["certificate_generation"] = "1"
		if err = t.sentinelRecord(r.Context(), agentID, "sentinel.enrolled", "sentinel_agents", agent, 0); err != nil {
			return err
		}
		history := sentinelCertificateRow(t.now, agent, agentID, "1", "", certPEM, sentinel.PayloadSHA256(csr.Raw))
		history["certificate_sha256"], history["certificate_expires_at"], history["certificate_not_before"], history["state"], history["activated_at"] = agent["certificate_sha256"], agent["certificate_expires_at"], agent["certificate_not_before"], "active", agent["created_at"]
		if err = t.sentinelRecord(r.Context(), agentID, "sentinel.certificate.initial", "sentinel_certificates", history, 0); err != nil {
			return err
		}
		configuration := NewObject(t.now, Object{"agent_id": agentID, "site": enrollment["site"], "asset_id": enrollment["asset_id"], "revision": enrollment["config_revision"], "sha256": enrollment["config_sha256"], "configuration_yaml": enrollment["configuration_yaml"], "state": "approved", "proposed_by": enrollment["proposed_by"], "approved_by": enrollment["approved_by"], "approved_at": enrollment["approved_at"]})
		if err = t.sentinelRecord(r.Context(), agentID, "sentinel.configuration.initial", "sentinel_configurations", configuration, 0); err != nil {
			return err
		}
		response = sentinel.EnrollmentResponse{AgentID: agentID, WorkspaceID: t.WS, SiteID: Str(agent, "site"), AssetID: Str(agent, "asset_id"), SourceID: sourceID, CertificatePEM: certPEM, IssuingCAPEM: s.Sentinel.Authority.PEM, ExpiresAt: cert.NotAfter, ConfigRevision: Str(agent, "desired_config_revision"), ConfigSHA256: Str(agent, "desired_config_sha256")}
		version := Num(enrollment, "version")
		enrollment["state"], enrollment["agent_id"], enrollment["_request_sha256"], enrollment["_issuance"] = "enrolled", agentID, requestHash, response
		return t.sentinelRecord(r.Context(), agentID, "sentinel.enrollment.consumed", "sentinel_enrollments", enrollment, version)
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, response)
}
func (s *Server) sentinelHeartbeat(w http.ResponseWriter, r *http.Request) {
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	for name, values := range query {
		if name != "log_input_status" || len(values) != 1 || values[0] != "1" {
			queryErr = errSentinelInput
		}
	}
	if queryErr != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	negotiated := query.Get("log_input_status") == "1"
	limit := 16 << 10
	if negotiated {
		limit = 32 << 10
	}
	var request sentinel.HeartbeatRequest
	if sentinelDecode(r, &request, limit) != nil || request.ProtocolVersion != 1 || !sentinel.IsUUID(request.ProducerID) || request.BootID != "" && !sentinel.IsUUID(request.BootID) || request.ObservedAt.IsZero() || request.Queue.Events < 0 || request.Queue.Bytes < 0 || request.Queue.MaxEvents < 1 || request.Queue.MaxEvents > 100000 || request.Queue.Events > request.Queue.MaxEvents || request.Queue.MaxBytes < 8<<20 || request.Queue.MaxBytes > 16<<30 || request.Queue.Bytes > request.Queue.MaxBytes {
		sentinelFailure(w, errSentinelInput)
		return
	}
	switch request.Queue.State {
	case "ready", "capacity", "integrity_failure", "closed":
	default:
		sentinelFailure(w, errSentinelInput)
		return
	}
	if request.Queue.TypedCapacityAccounting != nil || request.Queue.CapacityAccounting != nil && request.Queue.CapacityAccounting.Validate() != nil || !sentinelTypedQueueValid(request.RecordsQueue) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	if request.Logs != nil && (request.Logs.Validate() != nil || request.Logs.Queue.CapacityAccounting != nil || request.Logs.Queue.TypedCapacityAccounting != nil || request.Logs.InputStatus != nil && !negotiated) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	if request.Renewal != nil && request.Renewal.Validate() != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	if request.Software != nil && (request.Software.Validate() != nil || request.Software.Queue.CapacityAccounting != nil || request.Software.Queue.TypedCapacityAccounting != nil) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	if request.FileIntegrity != nil && (request.FileIntegrity.Validate() != nil || request.FileIntegrity.Queue.CapacityAccounting != nil || request.FileIntegrity.Queue.TypedCapacityAccounting != nil) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var response sentinel.HeartbeatResponse
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		if accounting := request.Queue.CapacityAccounting; accounting != nil {
			if accounting.Since.After(t.now.Add(2*time.Minute)) || accounting.LastRejectionAt != nil && accounting.LastRejectionAt.After(t.now.Add(2*time.Minute)) {
				return errSentinelInput
			}
		}
		var previous sentinel.QueueStats
		if raw := Marshal(agent["reported_queue"]); string(raw) != "null" {
			if json.Unmarshal(raw, &previous) != nil {
				return errSentinelInput
			}
			if previous.CapacityAccounting != nil && (request.Queue.CapacityAccounting == nil || !request.Queue.CapacityAccounting.Follows(*previous.CapacityAccounting)) {
				return errSentinelInput
			}
		}
		if request.ObservedAt.After(t.now.Add(5 * time.Minute)) {
			return errSentinelInput
		}
		if err = sentinelBindProducer(agent, request.ProducerID); err != nil {
			return err
		}
		if err = sentinelAppliedFence(agent, request.AppliedConfigRevision, request.AppliedConfigSHA256); err != nil {
			return err
		}
		if _, err = t.sentinelApprovedConfiguration(r.Context(), agent, request.AppliedConfigRevision, request.AppliedConfigSHA256); err != nil {
			return errSentinelIdentity
		}
		if !sentinelTypedQueueFollows(request.RecordsQueue, agent["reported_records_queue"], t.now) {
			return errSentinelInput
		}
		if request.RecordsQueue != nil {
			agent["reported_records_queue"] = request.RecordsQueue
		}
		if request.Logs != nil {
			if request.Logs.ObservedAt.After(t.now.Add(2*time.Minute)) || !sentinelLogAccountingFollows(request.Logs.Accounting, agent["reported_logs"], t.now) || !sentinelLogInputStatusFollows(request.Logs, agent["reported_logs"]) {
				return errSentinelInput
			}
			row, e := t.sentinelApprovedConfiguration(r.Context(), agent, request.AppliedConfigRevision, request.AppliedConfigSHA256)
			if e != nil {
				return errSentinelIdentity
			}
			cfg, _, e := sentinelManaged(Str(row, "configuration_yaml"))
			if e != nil {
				return e
			}
			permitted := map[string]bool{}
			if cfg.Logs != nil && cfg.Logs.Enabled {
				for _, f := range cfg.Logs.Files {
					permitted[f.ID] = true
				}
				for _, j := range cfg.Logs.Journals {
					permitted[j.ID] = true
				}
			}
			for id := range request.Logs.InputStates {
				if !permitted[id] {
					return errSentinelInput
				}
			}
			if request.Logs.InputStatus != nil && len(request.Logs.InputStates) != len(permitted) {
				return errSentinelInput
			}
			agent["reported_logs"] = request.Logs
		}
		version := Num(agent, "version")
		agent["last_contact_at"], agent["reported_boot_id"], agent["reported_queue"] = Stamp(t.now), request.BootID, request.Queue
		sentinelAdvanceObservation(agent, request.ObservedAt)
		if request.Renewal != nil {
			if request.Renewal.Generation != Str(agent, "certificate_generation") {
				return errSentinelInput
			}
			agent["reported_renewal"] = request.Renewal
		}
		if request.Software != nil {
			row, e := t.sentinelApprovedConfiguration(r.Context(), agent, request.AppliedConfigRevision, request.AppliedConfigSHA256)
			if e != nil {
				return e
			}
			cfg, _, e := sentinelManaged(Str(row, "configuration_yaml"))
			if e != nil || cfg.SoftwareInventory == nil || !cfg.SoftwareInventory.Enabled || request.Software.PackageCount > cfg.SoftwareInventory.MaxPackages || request.Software.ObservedAt.After(t.now.Add(2*time.Minute)) {
				return errSentinelInput
			}
			agent["reported_software"] = request.Software
		}
		if request.FileIntegrity != nil {
			row, e := t.sentinelApprovedConfiguration(r.Context(), agent, request.AppliedConfigRevision, request.AppliedConfigSHA256)
			if e != nil {
				return e
			}
			cfg, _, e := sentinelManaged(Str(row, "configuration_yaml"))
			if e != nil || cfg.FileIntegrity == nil || !cfg.FileIntegrity.Enabled || request.FileIntegrity.PolicySHA256 != cfg.FileIntegrity.ScopeSHA256() || request.FileIntegrity.FileCount > len(cfg.FileIntegrity.Files) || request.FileIntegrity.State != "starting" && request.FileIntegrity.FileCount != len(cfg.FileIntegrity.Files) || request.FileIntegrity.ObservedAt.After(t.now.Add(2*time.Minute)) {
				return errSentinelInput
			}
			agent["reported_file_integrity"] = request.FileIntegrity
		}
		agent["applied_config_revision"], agent["applied_config_sha256"] = request.AppliedConfigRevision, request.AppliedConfigSHA256
		if err = t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.contact", "sentinel_agents", agent, version); err != nil {
			return err
		}
		response = sentinel.HeartbeatResponse{AgentID: Str(agent, "id"), State: "active", ReceivedAt: t.now.UTC(), DesiredConfigRevision: Str(agent, "desired_config_revision"), DesiredConfigSHA256: Str(agent, "desired_config_sha256")}
		if negotiated {
			response.LogInputStatusFormat = 1
		}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, response)
}

// Reporting is monotonic; retained historical telemetry has a separate authority.
func sentinelAppliedFence(agent Object, revision, hash string) error {
	next, e := strconv.ParseUint(revision, 10, 64)
	if e != nil || next == 0 || strconv.FormatUint(next, 10) != revision || !sentinel.IsSHA256(hash) {
		return errSentinelInput
	}
	old := Str(agent, "applied_config_revision")
	if old == "" {
		return nil
	}
	prior, e := strconv.ParseUint(old, 10, 64)
	if e != nil || next < prior || next == prior && hash != Str(agent, "applied_config_sha256") {
		return errSentinelIdentity
	}
	return nil
}
func (s *Server) sentinelConfiguration(w http.ResponseWriter, r *http.Request) {
	var response sentinel.ConfigurationResponse
	query := r.URL.Query()
	for name, values := range query {
		if (name != "format" && name != "revision" && name != "sha256") || len(values) != 1 {
			sentinelFailure(w, errSentinelInput)
			return
		}
	}
	format, revision, hash := query.Get("format"), query.Get("revision"), query.Get("sha256")
	_, hasRevision := query["revision"]
	_, hasHash := query["sha256"]
	if format != "" && format != "approved-v1" || hasRevision != hasHash || hasRevision && (format != "approved-v1" || revision == "" || hash == "") {
		sentinelFailure(w, errSentinelInput)
		return
	}
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		if hasRevision {
			if err = sentinelAppliedFence(agent, revision, hash); err != nil {
				return err
			}
		} else {
			revision, hash = Str(agent, "desired_config_revision"), Str(agent, "desired_config_sha256")
		}
		row, err := t.sentinelApprovedConfiguration(r.Context(), agent, revision, hash)
		if err != nil {
			return err
		}
		response = sentinel.ConfigurationResponse{AgentID: Str(agent, "id"), Revision: Str(row, "revision"), SHA256: Str(row, "sha256"), ConfigurationYAML: Str(row, "configuration_yaml")}
		if format == "approved-v1" {
			response, err = s.Sentinel.Authority.ApproveConfiguration(response, sentinel.EnrollmentResponse{AgentID: Str(agent, "id"), WorkspaceID: t.WS, AssetID: Str(agent, "asset_id"), SourceID: Str(agent, "source_id"), SiteID: Str(agent, "site")}, t.now)
		}
		return err
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, response)
}
func (s *Server) sentinelConfigurationAck(w http.ResponseWriter, r *http.Request) {
	var request sentinel.ConfigurationAck
	if sentinelDecode(r, &request, 1024) != nil || request.State != "applied" {
		sentinelFailure(w, errSentinelInput)
		return
	}
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		if err = sentinelAppliedFence(agent, request.Revision, request.SHA256); err != nil {
			return err
		}
		if _, err = t.sentinelApprovedConfiguration(r.Context(), agent, request.Revision, request.SHA256); err != nil {
			return errSentinelIdentity
		}
		version := Num(agent, "version")
		agent["applied_config_revision"], agent["applied_config_sha256"], agent["applied_reported_at"], agent["last_contact_at"] = request.Revision, request.SHA256, Stamp(t.now), Stamp(t.now)
		return t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.configuration.reported_applied", "sentinel_agents", agent, version)
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, request)
}

func (s *Server) sentinelSamples(w http.ResponseWriter, r *http.Request) {
	var request sentinel.SampleRequest
	if sentinelDecode(r, &request, sentinel.MaxSampleBytes) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	canonical, err := sentinel.CanonicalSampleBytes(request)
	if err != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	hash := sentinel.PayloadSHA256(canonical)
	var response sentinel.SampleReceipt
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		if request.Sample.AgentID != Str(agent, "id") {
			return errSentinelIdentity
		}
		if err = sentinelBindProducer(agent, request.Sample.ProducerID); err != nil {
			return err
		}
		configuration, err := t.sentinelApprovedConfiguration(r.Context(), agent, request.Sample.ConfigRevision, request.Sample.ConfigSHA256)
		if err != nil {
			return errSentinelIdentity
		}
		if err = sentinelSampleScope(request.Sample, configuration); err != nil {
			return err
		}
		if err = t.sentinelCaptureAuthority(r.Context(), agent, request.Sample.CertificateSHA256, request.Sample.ObservedAt); err != nil {
			return err
		}
		existing, err := t.sentinelGet(r.Context(), "sentinel_samples", request.EventID)
		if err == nil {
			if Str(existing, "sha256") != hash || Str(existing, "agent_id") != Str(agent, "id") {
				return ErrIdempotency
			}
			if _, err = s.Sentinel.Journal.Get(r.Context(), t.WS, Str(agent, "id"), request.EventID, hash); err != nil {
				return err
			}
			received, e := time.Parse(time.RFC3339Nano, Str(existing, "received_at"))
			if e != nil {
				return e
			}
			response = sentinel.SampleReceipt{EventID: request.EventID, SHA256: hash, State: "accepted", ReceiptID: Str(existing, "receipt_id"), ReceivedAt: received}
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		duplicate, e := t.sentinelFind(r.Context(), "sentinel_samples", Object{"agent_id": agent["id"], "producer_id": request.Sample.ProducerID, "sequence": request.Sample.Sequence})
		if e == nil && duplicate != nil {
			return ErrIdempotency
		}
		if e != nil && !errors.Is(e, ErrNotFound) {
			return e
		}
		key, err := s.Sentinel.Journal.Put(r.Context(), t.WS, Str(agent, "id"), request.EventID, canonical)
		if err != nil {
			return err
		}
		receipt := NewObject(t.now, Object{"id": request.EventID, "receipt_id": ID(), "agent_id": agent["id"], "asset_id": agent["asset_id"], "source_id": agent["source_id"], "site": agent["site"], "producer_id": request.Sample.ProducerID, "sequence": request.Sample.Sequence, "certificate_sha256": request.Sample.CertificateSHA256, "config_revision": request.Sample.ConfigRevision, "config_sha256": request.Sample.ConfigSHA256, "collector": request.Sample.Collector, "sha256": hash, "journal_key": key, "received_at": Stamp(t.now), "observed_at": Stamp(request.Sample.ObservedAt), "measurements": len(request.Sample.Measurements), "state": "accepted", "projection_offset": 0, "projection_attempts": 0, "generation": 0})
		receipt["id"] = request.EventID
		version := Num(agent, "version")
		agent["last_contact_at"] = Stamp(t.now)
		sentinelAdvanceSample(agent, request)
		if err = t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.sample.observed", "sentinel_agents", agent, version); err != nil {
			return err
		}
		if err = t.sentinelRecord(r.Context(), Str(agent, "id"), "sentinel.sample.accepted", "sentinel_samples", receipt, 0); err != nil {
			return err
		}
		response = sentinel.SampleReceipt{EventID: request.EventID, SHA256: hash, State: "accepted", ReceiptID: Str(receipt, "receipt_id"), ReceivedAt: t.now.UTC()}
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, response)
}

func sentinelSampleScope(sample sentinel.Sample, row Object) error {
	cfg, hash, err := sentinelManaged(Str(row, "configuration_yaml"))
	if err != nil || hash != sample.ConfigSHA256 {
		return errSentinelInput
	}
	limit := 0
	allowedSources := map[string]bool{}
	prefixes := []string{}
	switch sample.Collector {
	case "system":
		if !cfg.System.Enabled {
			return errSentinelIdentity
		}
		limit = cfg.System.MaxMeasurements
		cpus := map[string]bool{}
		for _, m := range sample.Measurements {
			if m.Name == "cpu.time" || m.Name == "cpu.utilization" {
				cpus[m.Labels["cpu"]] = true
			}
		}
		if len(cpus) > cfg.System.MaxCPUs+1 {
			return errSentinelInput
		}
		if sentinel.ValidateCPUUtilization(sample, 2*time.Duration(cfg.System.Interval)) != nil {
			return errSentinelInput
		}
		for _, source := range []string{"boot_identity", "cpu_process", "cpu_utilization", "memory", "load", "uptime", "disk_io", "network", "filesystem"} {
			allowedSources[source] = true
		}
		prefixes = []string{"cpu.", "system.", "memory.", "disk_io.", "network.", "filesystem."}
	case "processes":
		if cfg.Processes == nil || !cfg.Processes.Enabled {
			return errSentinelIdentity
		}
		limit = cfg.Processes.MaxMeasurements
		allowedSources["processes"], allowedSources["process_command_line"] = true, true
		prefixes = []string{"process."}
	case "services":
		if cfg.Services == nil || !cfg.Services.Enabled {
			return errSentinelIdentity
		}
		limit = cfg.Services.MaxMeasurements
		allowedSources["services"] = true
		for _, unit := range cfg.Services.Units {
			allowedSources["service_unit."+sentinel.PayloadSHA256([]byte(unit))[:16]] = true
		}
		prefixes = []string{"service."}
	case "probes":
		if cfg.Probes == nil || !cfg.Probes.Enabled {
			return errSentinelIdentity
		}
		limit = cfg.Probes.MaxMeasurements
		allowedSources["probes"] = true
		for _, target := range cfg.Probes.Targets {
			allowedSources["probe."+target.ID] = true
		}
		prefixes = []string{"probe."}
	default:
		return errSentinelInput
	}
	if len(sample.Measurements) > limit {
		return errSentinelInput
	}
	for _, capability := range sample.Capabilities {
		if !allowedSources[capability.Source] {
			return errSentinelInput
		}
	}
	for _, measurement := range sample.Measurements {
		matched := false
		for _, prefix := range prefixes {
			matched = matched || strings.HasPrefix(measurement.Name, prefix)
		}
		if !matched || !allowedSources[measurement.Source] {
			return errSentinelInput
		}
		if sample.Collector == "processes" {
			if _, ok := measurement.Labels["command_line"]; ok && !cfg.Processes.IncludeCommandLine {
				return errSentinelIdentity
			}
			pid, e := strconv.ParseUint(measurement.Labels["pid"], 10, 32)
			if e != nil || pid == 0 {
				return errSentinelInput
			}
			uid, e := strconv.ParseUint(measurement.Labels["uid"], 10, 32)
			if e != nil {
				return errSentinelInput
			}
			selected := cfg.Processes.All
			for _, v := range cfg.Processes.PIDs {
				selected = selected || uint32(pid) == v
			}
			for _, v := range cfg.Processes.UIDs {
				selected = selected || uint32(uid) == v
			}
			for _, v := range cfg.Processes.Names {
				selected = selected || measurement.Labels["name"] == v
			}
			if !selected {
				return errSentinelIdentity
			}
		}
		if sample.Collector == "services" {
			unit := measurement.Labels["unit"]
			selected := false
			for _, v := range cfg.Services.Units {
				selected = selected || unit == v
			}
			if !selected || measurement.Source != "service_unit."+sentinel.PayloadSHA256([]byte(unit))[:16] {
				return errSentinelIdentity
			}
		}
		if sample.Collector == "probes" {
			unit, knownMetric := map[string]string{"probe.tcp_connected": "boolean", "probe.tcp_latency": "nanoseconds", "probe.dns_rcode": "code", "probe.dns_answers": "addresses", "probe.dns_latency": "nanoseconds", "probe.dns_expected_match": "boolean", "probe.tls_verified": "boolean", "probe.tls_latency": "nanoseconds", "probe.certificate_not_before": "seconds", "probe.certificate_not_after": "seconds", "probe.certificate_expiry": "seconds", "probe.certificate_warning": "boolean", "probe.http_status": "code", "probe.http_expected_match": "boolean", "probe.https_latency": "nanoseconds"}[measurement.Name]
			if !knownMetric || measurement.Kind != "gauge" || measurement.Unit != unit || unit == "boolean" && measurement.Value != "0" && measurement.Value != "1" {
				return errSentinelInput
			}
			matchedTarget := false
			for _, target := range cfg.Probes.Targets {
				if measurement.Labels["target_id"] != target.ID {
					continue
				}
				matchedTarget = measurement.Source == "probe."+target.ID && measurement.Labels["host"] == target.Host && measurement.Labels["protocol"] == target.Kind
				if target.Port > 0 {
					matchedTarget = matchedTarget && measurement.Labels["port"] == strconv.Itoa(int(target.Port))
				}
				if target.Kind == "dns" {
					matchedTarget = matchedTarget && measurement.Labels["resolver"] == target.Resolver && measurement.Labels["record_type"] == target.RecordType
				}
				if target.Kind == "https" && !strings.HasPrefix(measurement.Name, "probe.dns_") {
					matchedTarget = matchedTarget && measurement.Labels["path"] == target.Path
				}
				if strings.HasPrefix(measurement.Name, "probe.dns_") {
					matchedTarget = matchedTarget && target.Resolver != "" && measurement.Labels["resolver"] == target.Resolver && measurement.Labels["record_type"] == target.RecordType
				}
				if strings.HasPrefix(measurement.Name, "probe.tcp_") {
					matchedTarget = matchedTarget && target.Kind == "tcp"
				}
				if strings.HasPrefix(measurement.Name, "probe.tls_") || strings.HasPrefix(measurement.Name, "probe.certificate_") {
					matchedTarget = matchedTarget && target.Kind == "tls"
				}
				if strings.HasPrefix(measurement.Name, "probe.http_") || measurement.Name == "probe.https_latency" {
					matchedTarget = matchedTarget && target.Kind == "https"
				}
			}
			if !matchedTarget {
				return errSentinelIdentity
			}
		}
	}
	return nil
}
