package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"noc.local/platform/internal/logintel"
	"time"
)

func (s *Server) logInstallationID(ctx context.Context) (string, error) {
	if s.Store.Pool != nil {
		var id string
		err := s.Store.Pool.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&id)
		return id, err
	}
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	if s.Store.mem.InstallationID == "" {
		s.Store.mem.InstallationID = ID()
	}
	return s.Store.mem.InstallationID, nil
}
func (s *Server) preserveLogEvidence(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	body := struct {
		IncidentID       string   `json:"incident_id"`
		EventIDs         []string `json:"event_ids"`
		Reason           string   `json:"reason"`
		CustodyReference string   `json:"custody_reference"`
	}{}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if err := decode(r, &body); err != nil || len(body.EventIDs) < 1 || len(body.EventIDs) > 100 || len(body.Reason) < 1 || len(body.Reason) > 2048 || len(body.CustodyReference) > 256 {
		problem(w, 400, "invalid_acquisition", "Supply an incident, 1 to 100 event IDs and a bounded acquisition reason.")
		return
	}
	var incident Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		incident, err = t.Get(r.Context(), "incidents", body.IncidentID)
		if err != nil || !visible(m, incident) {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	ids := map[string]bool{}
	for _, id := range body.EventIDs {
		if !validID.MatchString(id) || ids[id] {
			problem(w, 400, "invalid_acquisition", "Event IDs must be distinct valid identities.")
			return
		}
		ids[id] = true
		e, err := s.Logs.Journal.Get(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, id)
		if err != nil {
			logBackendFailure(w, err)
			return
		}
		if e.Site != Str(incident, "site") {
			failure(w, ErrNotFound)
			return
		}
	}
	installationID, err := s.logInstallationID(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	evidenceID := ID()
	bundle, err := s.Logs.Journal.Preserve(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: []string{Str(incident, "site")}}, evidenceID, body.EventIDs, logintel.AcquisitionMetadata{InstallationID: installationID, ActorID: p.ID, CaseID: body.IncidentID, Reason: body.Reason, CustodyReference: body.CustodyReference, AcquiredAt: time.Now().UTC()})
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	var record Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		currentM, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(currentM, "configure") {
			return ErrNotFound
		}
		current, err := t.Get(r.Context(), "incidents", body.IncidentID)
		if err != nil || !visible(currentM, current) || Str(current, "site") != Str(incident, "site") {
			return ErrNotFound
		}
		record = NewObject(t.now, Object{"site": Str(current, "site"), "incident_id": body.IncidentID, "state": "preserved", "event_count": len(body.EventIDs), "manifest_sha256": bundle.ManifestSHA256, "manifest": bundle.Manifest, "acquired_by": p.ID, "completeness": "selected_ids_only", "ordinary_retention_excluded": true})
		record["id"] = evidenceID
		if err = t.logPut(r.Context(), "evidence", record, 0); err != nil {
			return err
		}
		timeline, _ := current["timeline"].([]any)
		current["timeline"] = append(timeline, Object{"at": Stamp(t.now), "action": "Log evidence preserved", "author": p.Name, "evidence_id": evidenceID, "manifest_sha256": bundle.ManifestSHA256})
		if err = t.Put(r.Context(), "incidents", current, Num(current, "version")); err != nil {
			return err
		}
		return t.Audit(r.Context(), p.ID, "logs.evidence.preserved", evidenceID, Object{"incident_id": body.IncidentID, "manifest_sha256": bundle.ManifestSHA256, "event_count": len(body.EventIDs)})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 201, record)
}
func (s *Server) downloadLogEvidence(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "audit")
	if !ok {
		return
	}
	var record Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		record, err = t.logGet(r.Context(), "evidence", r.PathValue("id"))
		if err != nil || !visible(m, record) {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	bundle, err := s.Logs.Journal.ReadEvidence(r.Context(), logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, r.PathValue("id"))
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	verification, err := logintel.VerifyEvidence(bundle, Str(record, "manifest_sha256"))
	if err != nil {
		problem(w, 409, "evidence_integrity_failed", "Preserved evidence differs from its recorded integrity reference.")
		return
	}
	if _, err = s.logCurrent(r.Context(), r, p, m); err != nil {
		failure(w, err)
		return
	}
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		return t.Audit(r.Context(), p.ID, "logs.evidence.exported", r.PathValue("id"), Object{"manifest_sha256": Str(record, "manifest_sha256"), "verification": verification})
	})
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=aether-log-evidence-%s.json", r.PathValue("id")))
	if _, err = s.logCurrent(r.Context(), r, p, m); err != nil {
		w.Header().Del("Content-Disposition")
		failure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, bundle)
}
func logEvidenceObject(value any) (Object, error) {
	var o Object
	err := json.Unmarshal(Marshal(value), &o)
	return o, err
}
