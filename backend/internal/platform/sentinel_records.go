package platform

import (
	"context"
	"errors"
	"net/http"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func softwareScope(cfg *sentinel.SoftwareInventoryConfig) string {
	return sentinelrecords.Hash(Marshal(Object{"manager": cfg.Manager, "source_id": "dpkg-status", "max_source_bytes": cfg.MaxSourceBytes, "max_packages": cfg.MaxPackages}))
}

func (t *Tx) sentinelTypedScope(ctx context.Context, agent Object, request sentinelrecords.Request) (Object, string, error) {
	if request.AgentID != Str(agent, "id") || request.ObservedAt.After(t.now.Add(5*time.Minute)) {
		return nil, "", errSentinelInput
	}
	if err := sentinelBindProducer(agent, request.ProducerID); err != nil {
		return nil, "", err
	}
	if err := t.sentinelCaptureAuthority(ctx, agent, request.CertificateSHA256, request.ObservedAt); err != nil {
		return nil, "", err
	}
	configuration, err := t.sentinelApprovedConfiguration(ctx, agent, request.ConfigRevision, request.ConfigSHA256)
	if err != nil {
		return nil, "", errSentinelIdentity
	}
	cfg, hash, err := sentinelManaged(Str(configuration, "configuration_yaml"))
	if err != nil || hash != request.ConfigSHA256 {
		return nil, "", errSentinelIdentity
	}
	current, err := t.sentinelApprovedConfiguration(ctx, agent, Str(agent, "desired_config_revision"), Str(agent, "desired_config_sha256"))
	if err != nil {
		return nil, "", errSentinelIdentity
	}
	desired, _, err := sentinelManaged(Str(current, "configuration_yaml"))
	if err != nil {
		return nil, "", errSentinelIdentity
	}
	if request.Category == sentinelrecords.CategorySoftware {
		if cfg.SoftwareInventory == nil || !cfg.SoftwareInventory.Enabled || len(request.Software.Packages) > cfg.SoftwareInventory.MaxPackages || desired.SoftwareInventory == nil || !desired.SoftwareInventory.Enabled || softwareScope(desired.SoftwareInventory) != softwareScope(cfg.SoftwareInventory) {
			return nil, "", errSentinelIdentity
		}
		return configuration, softwareScope(cfg.SoftwareInventory), nil
	}
	if request.Category != sentinelrecords.CategoryFIM || request.FileIntegrity == nil || cfg.FileIntegrity == nil || !cfg.FileIntegrity.Enabled || desired.FileIntegrity == nil || !desired.FileIntegrity.Enabled || cfg.FileIntegrity.ScopeSHA256() != desired.FileIntegrity.ScopeSHA256() || request.FileIntegrity.PolicySHA256 != cfg.FileIntegrity.ScopeSHA256() || len(request.FileIntegrity.Files) != len(cfg.FileIntegrity.Files) {
		return nil, "", errSentinelIdentity
	}
	expected := make(map[string]string, len(cfg.FileIntegrity.Files))
	for _, file := range cfg.FileIntegrity.Files {
		expected[file.ID] = file.Path
	}
	for _, file := range request.FileIntegrity.Files {
		if expected[file.ID] != file.Path {
			return nil, "", errSentinelIdentity
		}
	}
	return configuration, cfg.FileIntegrity.ScopeSHA256(), nil
}

func typedReceipt(row Object) sentinelrecords.Receipt {
	return sentinelrecords.Receipt{ProtocolVersion: sentinelrecords.ProtocolVersion, Format: Str(row, "format"), Category: Str(row, "category"), Stream: Str(row, "stream"), EventID: Str(row, "id"), AgentID: Str(row, "agent_id"), ProducerID: Str(row, "producer_id"), Sequence: Str(row, "sequence"), SHA256: Str(row, "sha256"), ReceiptID: Str(row, "receipt_id"), State: "accepted"}
}

func (s *Server) sentinelRecords(w http.ResponseWriter, r *http.Request) {
	var request sentinelrecords.Request
	if sentinelDecode(r, &request, sentinelrecords.MaxBytes) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	canonical, err := sentinelrecords.Canonical(request)
	if err != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	hash := sentinelrecords.Hash(canonical)
	var response sentinelrecords.Receipt
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		agent, err := s.sentinelNative(r.Context(), t, r)
		if err != nil {
			return err
		}
		configuration, scope, err := t.sentinelTypedScope(r.Context(), agent, request)
		if err != nil {
			return err
		}
		existing, err := t.sentinelGet(r.Context(), "sentinel_records", request.EventID)
		if err == nil {
			response = typedReceipt(existing)
			if !sentinelrecords.Matches(response, request, hash) {
				return ErrIdempotency
			}
			if _, err = s.Sentinel.Journal.GetRecord(r.Context(), t.WS, request.AgentID, request.EventID, hash); err != nil {
				return err
			}
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, e := t.sentinelFind(r.Context(), "sentinel_records", Object{"agent_id": request.AgentID, "producer_id": request.ProducerID, "sequence": request.Sequence}); e == nil {
			return ErrIdempotency
		} else if !errors.Is(e, ErrNotFound) {
			return e
		}
		if t.sql != nil {
			var count int
			if err = t.sql.QueryRow(r.Context(), "SELECT count(*) FROM sentinel_records WHERE workspace_id=$1 AND agent_id=$2", t.WS, request.AgentID).Scan(&count); err != nil {
				return err
			}
			if count >= 4096 {
				return errSentinelCapacity
			}
		} else {
			count := 0
			for _, row := range t.mem.Rows[t.WS]["sentinel_records"] {
				if Str(row, "agent_id") == request.AgentID {
					count++
				}
			}
			if count >= 4096 {
				return errSentinelCapacity
			}
		}
		key, err := s.Sentinel.Journal.PutRecord(r.Context(), t.WS, request.AgentID, request.EventID, canonical)
		if err != nil {
			return err
		}
		// NewObject allocates its own identity; assign reserved original ID after it.
		row := NewObject(t.now, Object{"receipt_id": ID(), "agent_id": request.AgentID, "asset_id": agent["asset_id"], "source_id": agent["source_id"], "site": agent["site"], "producer_id": request.ProducerID, "sequence": request.Sequence, "format": request.Format, "category": request.Category, "stream": request.Stream, "certificate_sha256": request.CertificateSHA256, "config_revision": request.ConfigRevision, "config_sha256": request.ConfigSHA256, "sha256": hash, "journal_key": key, "received_at": Stamp(t.now), "observed_at": Stamp(request.ObservedAt), "state": "accepted"})
		row["id"] = request.EventID
		version := Num(agent, "version")
		agent["last_record_id"], agent["last_record_at"], agent["last_record_category"], agent["last_record_state"] = request.EventID, Stamp(request.ObservedAt), request.Category, "accepted"
		if err = t.sentinelRecord(r.Context(), request.AgentID, "sentinel.record.observed", "sentinel_agents", agent, version); err != nil {
			return err
		}
		if err = t.sentinelRecord(r.Context(), request.AgentID, "sentinel.record.accepted", "sentinel_records", row, 0); err != nil {
			return err
		}
		snapshot := NewObject(t.now, Object{"agent_id": request.AgentID, "asset_id": agent["asset_id"], "source_id": agent["source_id"], "site": agent["site"], "sha256": hash, "observed_at": Stamp(request.ObservedAt), "received_at": Stamp(t.now), "state": "pending", "config_revision": request.ConfigRevision, "config_sha256": request.ConfigSHA256, "configuration_proposed_by": configuration["proposed_by"], "configuration_approved_by": configuration["approved_by"]})
		snapshot["id"] = request.EventID
		table, action := "sentinel_software_snapshots", "sentinel.software.received"
		if request.Category == sentinelrecords.CategorySoftware {
			snapshot["manager"], snapshot["source_generation"], snapshot["scope_sha256"], snapshot["collection_state"], snapshot["reason"], snapshot["package_count"] = request.Software.Manager, request.Software.SourceGeneration, scope, request.Software.State, request.Software.Reason, len(request.Software.Packages)
		} else {
			files := request.FileIntegrity
			snapshot["hash_algorithm"], snapshot["source_generation"], snapshot["policy_sha256"], snapshot["collection_state"], snapshot["reason"], snapshot["file_count"] = files.HashAlgorithm, files.SourceGeneration, scope, files.State, files.Reason, len(files.Files)
			table, action = "sentinel_fim_snapshots", "sentinel.fim.received"
		}
		if err = t.sentinelRecord(r.Context(), request.AgentID, action, table, snapshot, 0); err != nil {
			return err
		}
		response = typedReceipt(row)
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	respond(w, 200, response)
}

func (s *Server) softwareOriginal(ctx context.Context, row Object) (sentinelrecords.Request, error) {
	var request sentinelrecords.Request
	if err := s.sentinelAvailable(); err != nil {
		return request, err
	}
	raw, err := s.Sentinel.Journal.GetRecord(ctx, Str(row, "workspace_id"), Str(row, "agent_id"), Str(row, "id"), Str(row, "sha256"))
	if err != nil {
		return request, err
	}
	if sentinel.DecodeStrictJSON(raw, &request, sentinelrecords.MaxBytes) != nil || sentinelrecords.Validate(request) != nil || request.EventID != Str(row, "id") || request.AgentID != Str(row, "agent_id") || request.ConfigRevision != Str(row, "config_revision") || request.ConfigSHA256 != Str(row, "config_sha256") || Stamp(request.ObservedAt) != Str(row, "observed_at") || len(request.Software.Packages) != int(Num(row, "package_count")) || request.Software.State != Str(row, "collection_state") || request.Software.SourceGeneration != Str(row, "source_generation") {
		return request, errSentinelIdentity
	}
	return request, nil
}

type softwareDelta struct {
	BasisSnapshotID string                    `json:"basis_snapshot_id"`
	State           string                    `json:"state"`
	Added           []sentinelrecords.Package `json:"added"`
	Changed         []softwareChange          `json:"changed"`
	Absent          []sentinelrecords.Package `json:"absent"`
	Reason          string                    `json:"reason,omitempty"`
}
type softwareChange struct {
	Before sentinelrecords.Package `json:"before"`
	After  sentinelrecords.Package `json:"after"`
}

func softwareDiff(current, previous sentinelrecords.SoftwareSnapshot, basis string, sameScope bool) softwareDelta {
	d := softwareDelta{BasisSnapshotID: basis, State: "not_available", Added: []sentinelrecords.Package{}, Changed: []softwareChange{}, Absent: []sentinelrecords.Package{}}
	if current.State != "complete" {
		d.Reason = "incomplete_snapshot"
		return d
	}
	if basis != "" && (previous.State != "complete" || !sameScope) {
		d.Reason = "scope_changed"
		return d
	}
	d.State = "available"
	before := map[string]sentinelrecords.Package{}
	for _, p := range previous.Packages {
		before[sentinelrecords.PackageKey(p)] = p
	}
	for _, p := range current.Packages {
		key := sentinelrecords.PackageKey(p)
		old, ok := before[key]
		if !ok {
			d.Added = append(d.Added, p)
		} else if old != p {
			d.Changed = append(d.Changed, softwareChange{old, p})
		}
		delete(before, key)
	}
	for _, p := range previous.Packages {
		if _, ok := before[sentinelrecords.PackageKey(p)]; ok {
			d.Absent = append(d.Absent, p)
		}
	}
	return d
}
