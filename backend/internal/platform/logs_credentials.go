package platform

import (
	"net/http"
	"strings"
)

// Collector lookup never accepts a workspace from the payload or query.
func (s *Server) collectorLogReceipt(w http.ResponseWriter, r *http.Request) {
	if s.Logs == nil {
		problem(w, 503, "logs_unconfigured", "The log subsystem is not configured.")
		return
	}
	q := r.URL.Query()
	if len(q) != 1 || len(q["source_id"]) != 1 {
		problem(w, 400, "invalid_receipt_query", "Supply one source_id.")
		return
	}
	source := q.Get("source_id")
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		problem(w, 401, "invalid_source", "Log source authentication failed.")
		return
	}
	ws, hash, err := s.logCredential(r.Context(), source, strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		problem(w, 401, "invalid_source", "Log source authentication failed.")
		return
	}
	var result Object
	err = s.Store.With(r.Context(), ws, func(t *Tx) error {
		if err := s.collectorCredentialCurrent(r.Context(), t, source, hash); err != nil {
			return err
		}
		row, err := t.logGet(r.Context(), "receipt", r.PathValue("id"))
		if err != nil || Str(row, "source_id") != source {
			return ErrNotFound
		}
		result = Object{"receipt_id": Str(row, "id"), "event_id": Str(row, "id"), "state": Str(row, "state"), "parse_status": Str(row, "parse_status"), "payload_sha256": Str(row, "payload_sha256"), "created_at": Str(row, "created_at"), "indexed_at": Str(row, "indexed_at"), "last_error": Str(row, "last_error"), "duplicate": false}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, result)
}
