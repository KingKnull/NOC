package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"noc.local/platform/internal/dbschema"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

func (t *Tx) captureEvidence(ctx context.Context, p Principal, reason string) (evidence.Source, error) {
	if err := required(Object{"reason": reason}, "reason"); err != nil {
		return evidence.Source{}, err
	}
	if len(reason) > 4000 {
		return evidence.Source{}, fmt.Errorf("invalid capture reason length")
	}
	if err := t.evidenceCaptureAuthority(ctx, p.ID); err != nil {
		return evidence.Source{}, err
	}
	ws, err := t.Workspace(ctx)
	if err != nil {
		return evidence.Source{}, err
	}
	payload := evidence.Payload{SchemaVersion: 2, DatabaseSchema: dbschema.Current, CaptureID: ID(), CapturedAt: Stamp(t.now.UTC().Truncate(time.Microsecond)), CapturedBy: p.ID, Reason: reason, Workspace: evidence.Workspace{ID: t.WS, Name: Str(ws, "name"), State: Str(ws, "state"), Version: Num(ws, "version"), ArchivedAt: Str(ws, "archived_at"), RetentionUntil: Str(ws, "retention_until")}, Members: []evidence.Member{}, Credentials: []evidence.Credential{}, Policies: []evidence.Record{}, Holds: []evidence.Record{}, Runs: []evidence.Record{}, History: []evidence.Record{}, Ledger: []evidence.Record{}}
	if t.sql != nil {
		var captured time.Time
		if err = t.sql.QueryRow(ctx, "SELECT clock_timestamp(),max(version) FROM schema_migrations").Scan(&captured, &payload.DatabaseSchema); err != nil {
			return evidence.Source{}, err
		}
		payload.CapturedAt = Stamp(captured.UTC().Truncate(time.Microsecond))
		if err = t.sql.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&payload.InstallationID); err != nil {
			return evidence.Source{}, err
		}
		if err = t.sql.QueryRow(ctx, "SELECT cursor FROM ui_cursors WHERE workspace_id=$1", t.WS).Scan(&payload.SourceCursor); err != nil {
			return evidence.Source{}, err
		}
		members, err := t.sql.Query(ctx, `SELECT u.id,u.issuer,u.subject,(u.active AND m.active),m.role,m.sites FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 ORDER BY u.id LIMIT 20001`, t.WS)
		if err != nil {
			return evidence.Source{}, err
		}
		for members.Next() {
			var m evidence.Member
			var issuer, subject string
			if err = members.Scan(&m.UserID, &issuer, &subject, &m.Active, &m.Role, &m.Sites); err != nil {
				members.Close()
				return evidence.Source{}, err
			}
			m.IdentityHash = evidence.IdentityHash(issuer, subject)
			if m.Sites == nil {
				m.Sites = []string{}
			}
			sort.Strings(m.Sites)
			payload.Members = append(payload.Members, m)
		}
		err = members.Err()
		members.Close()
		if err != nil {
			return evidence.Source{}, err
		}
		credentials, err := t.sql.Query(ctx, "SELECT connector_id,active FROM connector_credentials WHERE workspace_id=$1 ORDER BY connector_id LIMIT 20001", t.WS)
		if err != nil {
			return evidence.Source{}, err
		}
		for credentials.Next() {
			var c evidence.Credential
			if err = credentials.Scan(&c.ConnectorID, &c.Active); err != nil {
				credentials.Close()
				return evidence.Source{}, err
			}
			payload.Credentials = append(payload.Credentials, c)
		}
		err = credentials.Err()
		credentials.Close()
		if err != nil {
			return evidence.Source{}, err
		}
	} else {
		if t.mem.InstallationID == "" {
			t.mem.InstallationID = ID()
		}
		payload.InstallationID = t.mem.InstallationID
		payload.SourceCursor = t.mem.Cursor[t.WS]
		t.identity.mu.Lock()
		for id, u := range t.identity.Users {
			for _, m := range t.identity.Memberships[id] {
				if m.ID == t.WS {
					sites := append([]string{}, m.Sites...)
					sort.Strings(sites)
					payload.Members = append(payload.Members, evidence.Member{UserID: id, IdentityHash: evidence.IdentityHash(u.Issuer, u.Subject), Active: u.Active, Role: m.Role, Sites: sites})
				}
			}
		}
		t.identity.mu.Unlock()
		sort.Slice(payload.Members, func(i, j int) bool { return payload.Members[i].UserID < payload.Members[j].UserID })
		credentials, present := t.mem.EvidenceCredentials[t.WS]
		if !present {
			return evidence.Source{}, fmt.Errorf("memory evidence tests require injected credential baseline")
		}
		for _, row := range credentials {
			payload.Credentials = append(payload.Credentials, evidence.Credential{ConnectorID: Str(row, "connector_id"), Active: row["active"] == true})
		}
		sort.Slice(payload.Credentials, func(i, j int) bool { return payload.Credentials[i].ConnectorID < payload.Credentials[j].ConnectorID })
	}
	topology, err := t.readTopologyGovernance(ctx)
	if err != nil {
		return evidence.Source{}, err
	}
	payload.TopologyConnectors = &topology
	targets := map[string]*[]evidence.Record{"policies": &payload.Policies, "holds": &payload.Holds, "runs": &payload.Runs, "history": &payload.History, "ledger": &payload.Ledger}
	count := len(payload.Members) + len(payload.Credentials) + evidence.TopologyRecordCount(payload.TopologyConnectors)
	for _, section := range []string{"policies", "holds", "runs", "history", "ledger"} {
		rows, err := t.retentionRows(ctx, retentionSections[section], evidence.MaxRecords+1, 0, "")
		if err != nil {
			return evidence.Source{}, err
		}
		count += len(rows)
		if count > evidence.MaxRecords {
			return evidence.Source{}, fmt.Errorf("complete evidence exceeds 20000-record budget; no partial checkpoint")
		}
		for _, row := range rows {
			*targets[section] = append(*targets[section], evidence.Project(section, evidence.Record(row)))
		}
	}
	source, err := evidence.NewSource(payload)
	if err != nil {
		return source, err
	}
	raw, err := json.Marshal(source)
	if err != nil {
		return source, err
	}
	if t.sql != nil {
		captured, _ := time.Parse(time.RFC3339Nano, payload.CapturedAt)
		_, err = t.sql.Exec(ctx, "INSERT INTO evidence_checkpoints(workspace_id,id,payload_hash,source_cursor,captured_at,data) VALUES($1,$2,$3,$4,$5,$6)", t.WS, payload.CaptureID, source.PayloadSHA256, payload.SourceCursor, captured, raw)
		if err != nil {
			return source, err
		}
	} else {
		if t.mem.EvidenceCheckpoints == nil {
			t.mem.EvidenceCheckpoints = map[string]Object{}
		}
		var row Object
		_ = json.Unmarshal(raw, &row)
		t.mem.EvidenceCheckpoints[t.WS+":"+payload.CaptureID] = row
	}
	if err = t.Audit(ctx, p.Name, "evidence.captured", payload.CaptureID, Object{"payload_sha256": source.PayloadSHA256, "source_cursor": payload.SourceCursor, "record_count": count, "reason": reason}); err != nil {
		return source, err
	}
	return source, nil
}
func (s *Server) captureEvidenceCheckpoint(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.retentionScope(w, r, true)
	if !ok {
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if _, err := cleanFields(body, "reason"); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.evidenceCaptureAuthority(r.Context(), p.ID); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		source, err := t.captureEvidence(r.Context(), p, Str(body, "reason"))
		if err != nil {
			return err
		}
		if err = json.Unmarshal(Marshal(source), &result); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if err == ErrNotFound || err == ErrIdempotency {
			failure(w, err)
		} else {
			problem(w, 400, "invalid_request", err.Error())
		}
		return
	}
	respond(w, 200, result)
}
func (s *Server) evidenceCheckpoint(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.retentionScope(w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		failure(w, ErrNotFound)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.retentionAuthority(r.Context(), p.ID, false); err != nil {
			return err
		}
		var raw []byte
		if t.sql != nil {
			err := t.sql.QueryRow(r.Context(), "SELECT data FROM evidence_checkpoints WHERE workspace_id=$1 AND id=$2", m.ID, id).Scan(&raw)
			if err == pgx.ErrNoRows {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		} else {
			row := t.mem.EvidenceCheckpoints[m.ID+":"+id]
			if row == nil {
				return ErrNotFound
			}
			raw = Marshal(row)
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return err
		}
		return t.Audit(r.Context(), p.Name, "evidence.downloaded", id, Object{"payload_sha256": Str(result, "payload_sha256")})
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

func (t *Tx) evidenceCaptureAuthority(ctx context.Context, actor string) error {
	if t.sql == nil {
		return t.retentionAuthority(ctx, actor, true)
	}
	var locked bool
	if err := t.sql.QueryRow(ctx, "SELECT lock_evidence_capture($1,$2)", t.WS, actor).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return ErrNotFound
	}
	return nil
}
