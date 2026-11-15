package platform

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logintel"
)

const logExportMaxInputs = 1000
const logExportMaxJobs = 1000
const logExportLease = 30 * time.Second
const logExportLifetime = 24 * time.Hour

var errLogExportInput = errors.New("invalid log export request")
var errLogExportBudget = errors.New("log export budget exceeded")
var errLogExportIncomplete = errors.New("log export frozen inputs unavailable")
var logExportSecretAssignment = regexp.MustCompile(`(?i)("?(?:password|passwd|secret|token|authorization|api[_-]?key)"?\s*[:=]\s*)(?:"[^"\r\n]*"|[^\s,;]+)`)
var logExportBearer = regexp.MustCompile(`(?i)Bearer\s+[a-z0-9._~+/-]+=*`)

type logExportRequest struct {
	Query         string `json:"q"`
	From          string `json:"from"`
	To            string `json:"to"`
	Format        string `json:"format"`
	CaseSensitive bool   `json:"case_sensitive"`
	Reason        string `json:"reason"`
}
type logExportDefinition struct {
	Version       int      `json:"version"`
	Query         string   `json:"q"`
	From          string   `json:"from"`
	To            string   `json:"to"`
	Format        string   `json:"format"`
	CaseSensitive bool     `json:"case_sensitive"`
	AsOf          string   `json:"as_of"`
	Sites         []string `json:"sites"`
}
type logExportCensusEntry struct {
	ID             string `json:"id"`
	SourceID       string `json:"source_id"`
	Site           string `json:"site"`
	PayloadSHA256  string `json:"payload_sha256"`
	Timestamp      string `json:"timestamp"`
	ProjectionHash string `json:"projection_sha256"`
}
type logExportManifest struct {
	Format        string              `json:"format"`
	WorkspaceID   string              `json:"workspace_id"`
	JobID         string              `json:"job_id"`
	Definition    logExportDefinition `json:"selection"`
	CensusSHA256  string              `json:"input_census_sha256"`
	InputCount    int                 `json:"input_count"`
	EventCount    int                 `json:"event_count"`
	Completeness  string              `json:"completeness"`
	Projection    string              `json:"projection"`
	Sort          []string            `json:"sort"`
	EvidenceScope string              `json:"evidence_scope"`
}

func (s *Server) registerLogExportRoutes() {
	register := func(pattern string, handler http.HandlerFunc) { s.mux.HandleFunc(pattern, s.logHandler(handler)) }
	register("POST /api/v1/workspaces/{ws}/logs/exports", s.createLogExport)
	register("GET /api/v1/workspaces/{ws}/logs/exports", s.listLogExports)
	register("GET /api/v1/workspaces/{ws}/logs/exports/{id}", s.getLogExport)
	register("GET /api/v1/workspaces/{ws}/logs/exports/{id}/download", s.downloadLogExport)
	register("POST /api/v1/workspaces/{ws}/logs/exports/{id}/cancel", s.cancelLogExport)
	register("GET /api/v1/workspaces/{ws}/logs/jobs/{id}", s.getLogExport)
}

func logExportNow(ctx context.Context, t *Tx) error {
	if t.sql != nil {
		return t.sql.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&t.now)
	}
	return nil
}
func logExportSites(m Membership) []string {
	sites := append([]string{}, m.Sites...)
	sort.Strings(sites)
	return sites
}
func logExportAuthority(m Membership) string {
	return HashToken(string(Marshal(Object{"workspace_id": m.ID, "role": m.Role, "sites": logExportSites(m)})))
}
func logExportOwner(ctx context.Context, t *Tx, p Principal, row Object) (Membership, error) {
	m, err := t.sharedViewMembership(ctx, p, false)
	if err != nil || !allowed(m, "engineer") || m.State != "active" || Str(row, "owner_id") != p.ID || Str(row, "authority_sha256") != logExportAuthority(m) {
		return m, ErrNotFound
	}
	return m, nil
}
func logExportKey(r *http.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 || !utf8.ValidString(key) || strings.ContainsAny(key, "\r\n\x00") {
		return "", errLogExportInput
	}
	return key, nil
}
func logExportParse(r *http.Request) (logExportRequest, error) {
	var input logExportRequest
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return input, errLogExportInput
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16385))
	if err != nil || len(raw) > 16384 || evidence.Strict(raw, &input) != nil {
		return input, errLogExportInput
	}
	if input.Format == "" {
		input.Format = "json"
	}
	from, e1 := time.Parse(time.RFC3339Nano, input.From)
	to, e2 := time.Parse(time.RFC3339Nano, input.To)
	if e1 != nil || e2 != nil || from.IsZero() || !to.After(from) || to.Sub(from) > 31*24*time.Hour || len(input.Query) > logintel.MaxQueryBytes || len(strings.TrimSpace(input.Reason)) < 1 || len(input.Reason) > 1000 || !utf8.ValidString(input.Reason) || (input.Format != "json" && input.Format != "csv") {
		return input, errLogExportInput
	}
	if _, err := logintel.ParseQuery(input.Query); err != nil {
		return input, errLogExportInput
	}
	input.From, input.To = from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano)
	return input, nil
}
func logExportFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errLogExportInput):
		problem(w, 400, "invalid_export_request", "Use an explicit interval of at most 31 days, a supported query, json/csv format, reason and bounded Idempotency-Key.")
	case errors.Is(err, errLogExportBudget):
		problem(w, 429, "export_budget_exceeded", "The complete export exceeds its receipt or retained-job budget. No partial export was accepted.")
	case errors.Is(err, errLogExportIncomplete):
		problem(w, 503, "export_input_unavailable", "The original receipt census could not be verified completely. Retry after input reconciliation.")
	default:
		failure(w, err)
	}
}
func logExportPublic(row Object, now time.Time) Object {
	fields := []string{"id", "workspace_id", "owner_id", "state", "phase", "version", "created_at", "updated_at", "started_at", "completed_at", "cancelled_at", "expires_at", "expected_input_count", "processed_input_count", "matched_event_count", "attempts", "error_code", "census_sha256", "definition_sha256", "artifact_sha256", "artifact_bytes", "definition"}
	out := Object{"job_kind": "log_export", "complete": Str(row, "state") == "completed"}
	for _, field := range fields {
		if value, ok := row[field]; ok {
			out[field] = value
		}
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(row, "expires_at"))
	available := Str(row, "state") == "completed" && err == nil && now.Before(expires)
	out["download_available"] = available
	if err == nil && !now.Before(expires) {
		out["expiry_state"] = "expired"
	}
	if available {
		out["download_url"] = "/api/v1/workspaces/" + Str(row, "workspace_id") + "/logs/exports/" + Str(row, "id") + "/download"
	}
	return out
}

// A redacted export deliberately omits original bytes and ingestion metadata.
// Marshal round-trip also isolates nested fields from the protected journal.
func logExportProjection(event logintel.Event) (logintel.Event, error) {
	event.RawMessage, event.RawBase64 = "", ""
	event.IngestionMetadata = nil
	var fields Object
	if err := json.Unmarshal(Marshal(event), &fields); err != nil {
		return event, err
	}
	var mask func(any)
	mask = func(value any) {
		switch object := value.(type) {
		case map[string]any:
			for key, child := range object {
				canonical := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
				switch canonical {
				case "rawmessage", "rawbase64", "originalbase64", "ingestionmetadata":
					delete(object, key)
					continue
				case "password", "passwd", "secret", "token", "authorization", "apikey", "accesstoken", "refreshtoken", "credential":
					object[key] = "[REDACTED]"
					continue
				}
				if text, ok := child.(string); ok {
					object[key] = logExportBearer.ReplaceAllString(logExportSecretAssignment.ReplaceAllString(text, "${1}[REDACTED]"), "Bearer [REDACTED]")
				} else {
					mask(child)
				}
			}
		case []any:
			for i, child := range object {
				if text, ok := child.(string); ok {
					object[i] = logExportBearer.ReplaceAllString(logExportSecretAssignment.ReplaceAllString(text, "${1}[REDACTED]"), "Bearer [REDACTED]")
				} else {
					mask(child)
				}
			}
		}
	}
	mask(map[string]any(fields))
	var projection logintel.Event
	err := json.Unmarshal(Marshal(fields), &projection)
	return projection, err
}
func (s *Server) logExportEntry(ctx context.Context, t *Tx, m Membership, id string) (logExportCensusEntry, logintel.Event, error) {
	var entry logExportCensusEntry
	receipt, err := t.logGet(ctx, "receipt", id)
	if err != nil || !visible(m, receipt) {
		return entry, logintel.Event{}, errLogExportIncomplete
	}
	state := Str(receipt, "state")
	if state != "accepted" && state != "indexing" && state != "indexed" {
		return entry, logintel.Event{}, errLogExportIncomplete
	}
	event, err := s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: t.WS, Sites: m.Sites}, id)
	if err != nil || event.EventID != id || event.WorkspaceID != t.WS || event.SourceID != Str(receipt, "source_id") || event.Site != Str(receipt, "site") || event.RawSHA256 != Str(receipt, "payload_sha256") || event.Timestamp.IsZero() {
		return entry, event, errLogExportIncomplete
	}
	projection, err := logExportProjection(event)
	if err != nil {
		return entry, event, errLogExportIncomplete
	}
	entry = logExportCensusEntry{ID: id, SourceID: event.SourceID, Site: event.Site, PayloadSHA256: event.RawSHA256, Timestamp: event.Timestamp.UTC().Format(time.RFC3339Nano), ProjectionHash: HashToken(string(Marshal(projection)))}
	return entry, projection, nil
}

func (s *Server) createLogExport(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.logScope(w, r, "engineer")
	if !ok {
		return
	}
	key, err := logExportKey(r)
	if err != nil {
		logExportFailure(w, err)
		return
	}
	input, err := logExportParse(r)
	if err != nil {
		logExportFailure(w, err)
		return
	}
	if len(r.URL.Query()) > 0 {
		logExportFailure(w, errLogExportInput)
		return
	}
	hash := HashToken(string(Marshal(input)))
	var response Object
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		m, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(m, "engineer") {
			return ErrNotFound
		}
		if err = logExportNow(r.Context(), t); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			row, err := t.logGet(r.Context(), "export", Str(cached, "id"))
			if err != nil {
				return err
			}
			if _, err = logExportOwner(r.Context(), t, p, row); err != nil {
				return err
			}
			response = logExportPublic(row, t.now)
			return nil
		}
		jobs, err := t.logPage(r.Context(), "export", "", "", Membership{ID: t.WS}, logExportMaxJobs+1)
		if err != nil {
			return err
		}
		if len(jobs) >= logExportMaxJobs {
			return errLogExportBudget
		}
		active := 0
		for _, job := range jobs {
			if Str(job, "state") == "queued" || Str(job, "state") == "running" {
				active++
			}
		}
		if active >= 16 {
			return errLogExportBudget
		}
		// Freeze only already committed receipt identities. Reading their trusted
		// event timestamps avoids mistaking reservation time for event time.
		receipts, err := t.logPage(r.Context(), "receipt", "", "", m, logExportMaxInputs+1)
		if err != nil {
			return err
		}
		if len(receipts) > logExportMaxInputs {
			return errLogExportBudget
		}
		from, _ := time.Parse(time.RFC3339Nano, input.From)
		to, _ := time.Parse(time.RFC3339Nano, input.To)
		ids := []string{}
		census := []logExportCensusEntry{}
		for _, receipt := range receipts {
			state := Str(receipt, "state")
			if state != "accepted" && state != "indexing" && state != "indexed" {
				continue
			}
			entry, event, err := s.logExportEntry(r.Context(), t, m, Str(receipt, "id"))
			if err != nil {
				return err
			}
			if event.Timestamp.Before(from) || !event.Timestamp.Before(to) {
				continue
			}
			ids = append(ids, entry.ID)
			census = append(census, entry)
		}
		definition := logExportDefinition{Version: 1, Query: input.Query, From: input.From, To: input.To, Format: input.Format, CaseSensitive: input.CaseSensitive, AsOf: Stamp(t.now), Sites: logExportSites(m)}
		row := NewObject(t.now, Object{"owner_id": p.ID, "authority_sha256": logExportAuthority(m), "state": "queued", "phase": "awaiting_worker", "definition": definition, "definition_sha256": HashToken(string(Marshal(definition))), "census": ids, "census_sha256": HashToken(string(Marshal(census))), "expected_input_count": len(ids), "processed_input_count": 0, "matched_event_count": 0, "attempts": 0, "reason": input.Reason, "expires_at": Stamp(t.now.Add(logExportLifetime)), "due_at": Stamp(t.now)})
		if len(Marshal(row)) > 60000 {
			return errLogExportBudget
		}
		if err = t.logPut(r.Context(), "export", row, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.ID, "logs.export.requested", Str(row, "id"), Object{"input_count": len(ids), "census_sha256": Str(row, "census_sha256"), "definition_sha256": Str(row, "definition_sha256")}); err != nil {
			return err
		}
		response = logExportPublic(row, t.now)
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": Str(row, "id")})
	})
	if err != nil {
		logExportFailure(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/workspaces/"+r.PathValue("ws")+"/logs/exports/"+Str(response, "id"))
	respond(w, http.StatusAccepted, response)
}

func (t *Tx) logExportRows(ctx context.Context, owner, authority, cursor string, limit int) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind='export' AND data->>'owner_id'=$2 AND data->>'authority_sha256'=$3 AND ($4='' OR id>NULLIF($4,'')::uuid) ORDER BY id LIMIT $5`, t.WS, owner, authority, cursor, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		return out, rows.Err()
	}
	for id, row := range t.mem.Rows[t.WS]["log:export"] {
		if id > cursor && Str(row, "owner_id") == owner && Str(row, "authority_sha256") == authority {
			out = append(out, Clone(row))
		}
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (s *Server) listLogExports(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.logScope(w, r, "engineer")
	if !ok {
		return
	}
	cursor := r.URL.Query().Get("cursor")
	if len(r.URL.Query()) > 1 || cursor != "" && !validID.MatchString(cursor) {
		logExportFailure(w, errLogExportInput)
		return
	}
	for key, values := range r.URL.Query() {
		if key != "cursor" || len(values) != 1 {
			logExportFailure(w, errLogExportInput)
			return
		}
	}
	out := []Object{}
	next := ""
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		m, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(m, "engineer") {
			return ErrNotFound
		}
		if err = logExportNow(r.Context(), t); err != nil {
			return err
		}
		rows, err := t.logExportRows(r.Context(), p.ID, logExportAuthority(m), cursor, 101)
		if err != nil {
			return err
		}
		if len(rows) > 100 {
			next = Str(rows[99], "id")
			rows = rows[:100]
		}
		for _, row := range rows {
			out = append(out, logExportPublic(row, t.now))
		}
		return nil
	})
	if err != nil {
		logExportFailure(w, err)
		return
	}
	respond(w, 200, Object{"items": out, "next_cursor": next})
}
func (s *Server) getLogExport(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.logScope(w, r, "engineer")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		logExportFailure(w, errLogExportInput)
		return
	}
	var out Object
	err := s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		row, err := t.logGet(r.Context(), "export", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = logExportOwner(r.Context(), t, p, row); err != nil {
			return err
		}
		if err = logExportNow(r.Context(), t); err != nil {
			return err
		}
		out = logExportPublic(row, t.now)
		return nil
	})
	if err != nil {
		logExportFailure(w, err)
		return
	}
	respond(w, 200, out)
}
func (s *Server) cancelLogExport(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.logScope(w, r, "engineer")
	if !ok {
		return
	}
	key, err := logExportKey(r)
	if err != nil {
		logExportFailure(w, err)
		return
	}
	version, err := logVersion(r)
	if err != nil {
		problem(w, 400, "invalid_export_version", "Use If-Match with the current job version.")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || len(raw) > 4096 || evidence.Strict(raw, &body) != nil || len(strings.TrimSpace(body.Reason)) < 1 || len(body.Reason) > 1000 {
		logExportFailure(w, errLogExportInput)
		return
	}
	hash := HashToken(string(raw) + r.Header.Get("If-Match"))
	var out Object
	err = s.Store.With(r.Context(), r.PathValue("ws"), func(t *Tx) error {
		row, err := t.logGet(r.Context(), "export", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = logExportOwner(r.Context(), t, p, row); err != nil {
			return err
		}
		if err = logExportNow(r.Context(), t); err != nil {
			return err
		}
		_, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			out = logExportPublic(row, t.now)
			return nil
		}
		if Num(row, "version") != version {
			return ErrConflict
		}
		if Str(row, "state") == "cancelled" || Str(row, "state") == "revoked" || Str(row, "state") == "expired" {
			return ErrConflict
		}
		row["state"], row["phase"], row["cancelled_at"], row["cancel_reason"] = "cancelled", "cancelled", Stamp(t.now), body.Reason
		delete(row, "lease_token")
		delete(row, "lease_until")
		if err = t.logRuntimePut(r.Context(), "export", row, version); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.ID, "logs.export.cancelled", Str(row, "id"), Object{"artifact_retained_encrypted": Str(row, "artifact_sha256") != ""}); err != nil {
			return err
		}
		out = logExportPublic(row, t.now)
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": Str(row, "id")})
	})
	if err != nil {
		logExportFailure(w, err)
		return
	}
	respond(w, 200, out)
}

func logExportDecode(row Object) (logExportDefinition, []string, error) {
	var definition logExportDefinition
	var ids []string
	if evidence.Strict(Marshal(row["definition"]), &definition) != nil || evidence.Strict(Marshal(row["census"]), &ids) != nil || definition.Version != 1 || len(ids) > logExportMaxInputs || Num(row, "expected_input_count") != int64(len(ids)) || Str(row, "definition_sha256") != HashToken(string(Marshal(definition))) {
		return definition, ids, errLogExportIncomplete
	}
	for i, id := range ids {
		if !validID.MatchString(id) || i > 0 && id <= ids[i-1] {
			return definition, ids, errLogExportIncomplete
		}
	}
	if _, err := logintel.ParseQuery(definition.Query); err != nil {
		return definition, ids, errLogExportIncomplete
	}
	if definition.Format != "json" && definition.Format != "csv" {
		return definition, ids, errLogExportIncomplete
	}
	return definition, ids, nil
}
func (s *Server) claimLogExport(ctx context.Context, ws string) (Object, error) {
	var claim Object
	err := s.Store.With(ctx, ws, func(t *Tx) error {
		if err := logExportNow(ctx, t); err != nil {
			return err
		}
		rows, err := t.logPage(ctx, "export", "", "", Membership{ID: ws}, logExportMaxJobs+1)
		if err != nil {
			return err
		}
		if len(rows) > logExportMaxJobs {
			return errLogExportBudget
		}
		sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "created_at") < Str(rows[j], "created_at") })
		for _, row := range rows {
			state := Str(row, "state")
			if state != "queued" && state != "running" {
				continue
			}
			if state == "running" {
				until, e := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
				if e != nil {
					return errLogExportIncomplete
				}
				if until.After(t.now) {
					continue
				}
			}
			if state == "queued" {
				due, e := time.Parse(time.RFC3339Nano, Str(row, "due_at"))
				if e != nil {
					return errLogExportIncomplete
				}
				if due.After(t.now) {
					continue
				}
			}
			expires, e := time.Parse(time.RFC3339Nano, Str(row, "expires_at"))
			if e != nil {
				return errLogExportIncomplete
			}
			if !t.now.Before(expires) {
				version := Num(row, "version")
				row["state"], row["phase"] = "expired", "expired"
				if err = t.logRuntimePut(ctx, "export", row, version); err != nil {
					return err
				}
				continue
			}
			if _, err = logExportOwner(ctx, t, Principal{ID: Str(row, "owner_id")}, row); err != nil {
				version := Num(row, "version")
				row["state"], row["phase"], row["error_code"] = "revoked", "revoked", "owner_authority_changed"
				if err = t.logRuntimePut(ctx, "export", row, version); err != nil {
					return err
				}
				if err = t.Audit(ctx, "log-export-worker", "logs.export.revoked", Str(row, "id"), Object{}); err != nil {
					return err
				}
				continue
			}
			version := Num(row, "version")
			row["state"], row["phase"], row["lease_token"], row["lease_until"], row["attempts"] = "running", "checking_frozen_inputs", ID(), Stamp(t.now.Add(logExportLease)), Num(row, "attempts")+1
			if Str(row, "started_at") == "" {
				row["started_at"] = Stamp(t.now)
			}
			if err = t.logRuntimePut(ctx, "export", row, version); err != nil {
				return err
			}
			claim = row
			return nil
		}
		return nil
	})
	return claim, err
}
func logExportClaimCurrent(ctx context.Context, t *Tx, claim Object) (Object, Membership, error) {
	row, err := t.logGet(ctx, "export", Str(claim, "id"))
	if err != nil {
		return row, Membership{}, err
	}
	if err = logExportNow(ctx, t); err != nil {
		return row, Membership{}, err
	}
	until, e := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
	expires, x := time.Parse(time.RFC3339Nano, Str(row, "expires_at"))
	if e != nil || x != nil || !until.After(t.now) || !expires.After(t.now) || Str(row, "state") != "running" || Str(row, "lease_token") != Str(claim, "lease_token") || Num(row, "version") != Num(claim, "version") {
		return row, Membership{}, ErrConflict
	}
	m, err := logExportOwner(ctx, t, Principal{ID: Str(row, "owner_id")}, row)
	return row, m, err
}
func logExportCSVSafe(value string) string {
	trim := strings.TrimLeft(value, " \t\r\n")
	if strings.ContainsAny(value, "\x00") {
		value = strings.ReplaceAll(value, "\x00", "")
	}
	if trim != "" && strings.ContainsRune("=+-@", rune(trim[0])) || strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") {
		return "'" + value
	}
	return value
}
func buildLogExportArtifact(manifest logExportManifest, events []logintel.Event) ([]byte, error) {
	var buffer bytes.Buffer
	if len(events) > logExportMaxInputs {
		return nil, errLogExportBudget
	}
	estimated := len(Marshal(manifest)) + 1024
	if manifest.Definition.Format == "json" {
		// Object projections avoid even empty original-field placeholders.
		rows := make([]Object, 0, len(events))
		for _, event := range events {
			estimated += len(Marshal(event)) + 32
			if estimated > logintel.MaxSavedExportBytes {
				return nil, errLogExportBudget
			}
			var row Object
			if json.Unmarshal(Marshal(event), &row) != nil {
				return nil, errLogExportIncomplete
			}
			delete(row, "raw_message")
			delete(row, "raw_base64")
			delete(row, "ingestion_metadata")
			rows = append(rows, row)
		}
		if err := json.NewEncoder(&buffer).Encode(Object{"manifest": manifest, "events": rows}); err != nil {
			return nil, err
		}
	} else {
		writer := csv.NewWriter(&buffer)
		headers := []string{"record_type", "metadata", "event_id", "timestamp", "received_timestamp", "site", "source_id", "hostname", "severity", "application", "message", "parser_name", "parser_version", "parse_status"}
		if err := writer.Write(headers); err != nil {
			return nil, err
		}
		metadata := make([]string, len(headers))
		metadata[0], metadata[1] = "manifest", string(Marshal(manifest))
		if err := writer.Write(metadata); err != nil {
			return nil, err
		}
		for _, event := range events {
			row := []string{"event", "", event.EventID, event.Timestamp.UTC().Format(time.RFC3339Nano), event.ReceivedTimestamp.UTC().Format(time.RFC3339Nano), event.Site, event.SourceID, event.Hostname, event.Severity, event.Application, event.Message, event.ParserName, event.ParserVersion, event.ParseStatus}
			for i, value := range row {
				row[i] = logExportCSVSafe(value)
			}
			if err := writer.Write(row); err != nil {
				return nil, err
			}
			if buffer.Len() > logintel.MaxSavedExportBytes {
				return nil, errLogExportBudget
			}
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			return nil, err
		}
	}
	if buffer.Len() > logintel.MaxSavedExportBytes {
		return nil, errLogExportBudget
	}
	return buffer.Bytes(), nil
}

func (s *Server) runClaimedLogExport(ctx context.Context, ws string, claim Object) error {
	definition, ids, buildErr := logExportDecode(claim)
	events := []logintel.Event{}
	census := []logExportCensusEntry{}
	var query *logintel.Query
	estimated := 16384
	if buildErr == nil {
		query, buildErr = logintel.ParseQuery(definition.Query)
	}
	for _, id := range ids {
		if buildErr != nil {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var entry logExportCensusEntry
		var event logintel.Event
		buildErr = s.Store.With(ctx, ws, func(t *Tx) error {
			_, m, err := logExportClaimCurrent(ctx, t, claim)
			if err != nil {
				return err
			}
			entry, event, err = s.logExportEntry(ctx, t, m, id)
			return err
		})
		if buildErr != nil {
			break
		}
		census = append(census, entry)
		if query.Match(event, definition.CaseSensitive) {
			estimated += len(Marshal(event)) + 32
			if estimated > logintel.MaxSavedExportBytes {
				buildErr = errLogExportBudget
				break
			}
			events = append(events, event)
		}
	}
	if buildErr == nil && HashToken(string(Marshal(census))) != Str(claim, "census_sha256") {
		buildErr = errLogExportIncomplete
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Timestamp.Equal(events[j].Timestamp) {
			return events[i].EventID < events[j].EventID
		}
		return events[i].Timestamp.Before(events[j].Timestamp)
	})
	var artifact []byte
	if buildErr == nil {
		manifest := logExportManifest{Format: "noc/log-export/v1", WorkspaceID: ws, JobID: Str(claim, "id"), Definition: definition, CensusSHA256: Str(claim, "census_sha256"), InputCount: len(ids), EventCount: len(events), Completeness: "complete", Projection: "redacted", Sort: []string{"timestamp", "event_id"}, EvidenceScope: "Frozen admitted receipts; no signature or original-byte evidence certification"}
		artifact, buildErr = buildLogExportArtifact(manifest, events)
	}
	return s.Store.With(ctx, ws, func(t *Tx) error {
		row, m, err := logExportClaimCurrent(ctx, t, claim)
		if err != nil {
			return err
		}
		if buildErr == nil {
			buildErr = s.Logs.Journal.SaveExport(ctx, logintel.Scope{WorkspaceID: ws, Sites: m.Sites}, Str(row, "id"), artifact)
		}
		// Publication can block on protected storage. Recheck lease/authority
		// after it returns; an expired owner cannot finalize the job.
		row, _, err = logExportClaimCurrent(ctx, t, claim)
		if err != nil {
			return err
		}
		version := Num(row, "version")
		if buildErr != nil {
			code := "input_unavailable"
			if errors.Is(buildErr, errLogExportBudget) || errors.Is(buildErr, logintel.ErrCapacity) || errors.Is(buildErr, logintel.ErrSearchBudget) {
				code = "artifact_budget_exceeded"
			}
			row["state"], row["phase"], row["error_code"] = "failed", "failed", code
		} else {
			row["state"], row["phase"], row["completed_at"], row["artifact_sha256"], row["artifact_bytes"], row["processed_input_count"], row["matched_event_count"] = "completed", "completed", Stamp(t.now), HashToken(string(artifact)), len(artifact), len(ids), len(events)
			delete(row, "error_code")
		}
		delete(row, "lease_token")
		delete(row, "lease_until")
		if err = t.logRuntimePut(ctx, "export", row, version); err != nil {
			return err
		}
		return t.Audit(ctx, "log-export-worker", "logs.export."+Str(row, "state"), Str(row, "id"), Object{"input_count": len(ids), "matched_event_count": len(events), "artifact_sha256": Str(row, "artifact_sha256"), "error_code": Str(row, "error_code")})
	})
}
func (s *Server) logExportCycle(ctx context.Context, ws string) error {
	claim, err := s.claimLogExport(ctx, ws)
	if err != nil || claim == nil {
		return err
	}
	return s.runClaimedLogExport(ctx, ws, claim)
}

// Export work has its own bounded scheduler; it cannot drain incident workers.
func (s *Server) RunLogExportWorker(ctx context.Context, report func(error)) {
	if s.Logs == nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	rotation := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			workspaces, err := s.Store.OperationalWorkspaces(ctx)
			if err != nil {
				report(err)
				continue
			}
			if len(workspaces) > 1000 {
				report(errLogExportBudget)
				continue
			}
			sort.Strings(workspaces)
			if len(workspaces) == 0 {
				continue
			}
			start := rotation % len(workspaces)
			rotation = (start + 1) % len(workspaces)
			cycle, cancel := context.WithTimeout(ctx, 20*time.Second)
			err = s.logExportCycle(cycle, workspaces[start])
			cancel()
			if err != nil && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNotFound) {
				report(err)
			}
		}
	}
}

func (s *Server) downloadLogExport(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.logScope(w, r, "engineer")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		logExportFailure(w, errLogExportInput)
		return
	}
	ws, id := r.PathValue("ws"), r.PathValue("id")
	var row Object
	var m Membership
	check := func(audit bool) error {
		if err := s.logSessionCurrent(r.Context(), r, p); err != nil {
			return err
		}
		return s.Store.With(r.Context(), ws, func(t *Tx) error {
			current, err := t.logGet(r.Context(), "export", id)
			if err != nil {
				return err
			}
			membership, err := logExportOwner(r.Context(), t, p, current)
			if err != nil {
				return err
			}
			if err = logExportNow(r.Context(), t); err != nil {
				return err
			}
			expires, e := time.Parse(time.RFC3339Nano, Str(current, "expires_at"))
			if e != nil || !expires.After(t.now) || Str(current, "state") != "completed" {
				return ErrNotFound
			}
			if row != nil && (Num(current, "version") != Num(row, "version") || Str(current, "artifact_sha256") != Str(row, "artifact_sha256")) {
				return ErrConflict
			}
			row, m = current, membership
			if audit {
				return t.Audit(r.Context(), p.ID, "logs.export.download", id, Object{"artifact_sha256": Str(row, "artifact_sha256"), "artifact_bytes": Num(row, "artifact_bytes")})
			}
			return nil
		})
	}
	if err := check(false); err != nil {
		logExportFailure(w, err)
		return
	}
	raw, err := s.Logs.Journal.ReadExport(r.Context(), logintel.Scope{WorkspaceID: ws, Sites: m.Sites}, id)
	if err != nil || len(raw) != int(Num(row, "artifact_bytes")) || HashToken(string(raw)) != Str(row, "artifact_sha256") {
		problem(w, 503, "export_artifact_unavailable", "The complete export artifact could not be independently verified.")
		return
	}
	if err = check(true); err != nil {
		logExportFailure(w, err)
		return
	}
	var definition logExportDefinition
	if json.Unmarshal(Marshal(row["definition"]), &definition) != nil {
		logExportFailure(w, errLogExportIncomplete)
		return
	}
	contentType := "application/json"
	if definition.Format == "csv" {
		contentType = "text/csv; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="log-export-`+id+`.`+definition.Format+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.Header().Set("X-Content-SHA256", Str(row, "artifact_sha256"))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	for len(raw) > 0 {
		if r.Context().Err() != nil || check(false) != nil {
			return
		}
		size := min(len(raw), 256<<10)
		if _, err = w.Write(raw[:size]); err != nil {
			return
		}
		raw = raw[size:]
	}
}
