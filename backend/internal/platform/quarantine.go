package platform

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"time"
)

var errReconcile = errors.New("source ordering and clock must be reconciled upstream before replay")

func (t *Tx) Receipt(ctx context.Context, id string) (Receipt, error) {
	r := Receipt{}
	if !validID.MatchString(id) {
		return r, ErrNotFound
	}
	if t.sql != nil {
		raw := []byte{}
		err := t.sql.QueryRow(ctx, "SELECT id,connector_id,source_event_id,payload_hash,status,reason,event,created_at FROM event_receipts WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&r.ID, &r.Connector, &r.EventID, &r.Hash, &r.Status, &r.Reason, &raw, &r.Created)
		if err == pgx.ErrNoRows {
			return r, ErrNotFound
		}
		if err != nil {
			return r, err
		}
		r.Workspace = t.WS
		err = json.Unmarshal(raw, &r.Event)
		return r, err
	}
	r, found := t.mem.Receipts[id]
	if !found || r.Workspace != t.WS {
		return Receipt{}, ErrNotFound
	}
	return r, nil
}
func (s *Server) quarantine(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if len(m.Sites) > 0 {
		problem(w, 403, "scope_denied", "Unmapped events require a workspace-wide engineering role.")
		return
	}
	items := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		ids := []string{}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT id FROM event_receipts WHERE workspace_id=$1 AND status='quarantined' ORDER BY created_at DESC,id LIMIT 200", m.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		} else {
			for id, receipt := range t.mem.Receipts {
				if receipt.Workspace == m.ID && receipt.Status == "quarantined" && len(ids) < 200 {
					ids = append(ids, id)
				}
			}
		}
		for _, id := range ids {
			receipt, err := t.Receipt(r.Context(), id)
			if err != nil {
				return err
			}
			e := receipt.Event
			items = append(items, Object{"id": id, "connector_id": receipt.Connector, "source_event_id": receipt.EventID, "source_asset_id": e.SourceAssetID, "summary": e.Summary, "reason": receipt.Reason, "state": receipt.Status, "occurred_at": Stamp(e.OccurredAt), "created_at": Stamp(receipt.Created), "state_version": e.StateVersion})
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Object{"items": items, "limit": 200})
}
func (s *Server) replay(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if len(m.Sites) > 0 {
		problem(w, 403, "scope_denied", "Replay requires workspace-wide engineering access.")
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
	if required(body, "reason") != nil {
		problem(w, 400, "invalid_request", "A reconciliation reason is required.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		problem(w, 400, "invalid_request", "Replay requires a bounded Idempotency-Key.")
		return
	}
	var result Object
	hash := HashToken(string(Marshal(body)))
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		receipt, err := t.Receipt(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		if receipt.Status != "quarantined" {
			return ErrConflict
		}
		e := receipt.Event
		if e.StateVersion == nil || e.OccurredAt.After(t.now.Add(2*time.Minute)) || e.OccurredAt.Before(t.now.Add(-90*24*time.Hour)) {
			return errReconcile
		}
		if _, err = t.Find(r.Context(), "assets", Object{"connector_id": receipt.Connector, "source_id": e.SourceAssetID}); err != nil {
			return err
		}
		job := Job{ID: ID(), Workspace: m.ID, ReceiptID: receipt.ID, Due: t.now, AcceptedAt: t.now, State: "pending"}
		if t.sql != nil {
			if _, err = t.sql.Exec(r.Context(), "UPDATE event_receipts SET status='accepted',reason='' WHERE workspace_id=$1 AND id=$2", m.ID, receipt.ID); err != nil {
				return err
			}
			if _, err = t.sql.Exec(r.Context(), "INSERT INTO jobs(workspace_id,id,receipt_id,due_at) VALUES($1,$2,$3,$4)", m.ID, job.ID, receipt.ID, t.now); err != nil {
				return err
			}
			if _, err = t.sql.Exec(r.Context(), "INSERT INTO job_ready_metadata(workspace_id,job_id,due_at,accepted_at) VALUES($1,$2,$3,$3)", m.ID, job.ID, t.now); err != nil {
				return err
			}
		} else {
			receipt.Status = "accepted"
			receipt.Reason = ""
			t.mem.Receipts[receipt.ID] = receipt
			t.mem.Jobs[job.ID] = job
		}
		if err = t.Audit(r.Context(), p.Name, "event.replay_requested", receipt.ID, Object{"reason": Str(body, "reason"), "connector_id": receipt.Connector}); err != nil {
			return err
		}
		result = Object{"id": receipt.ID, "receipt_id": receipt.ID, "disposition": "accepted"}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if errors.Is(err, errReconcile) {
		problem(w, 422, "reconciliation_required", err.Error())
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 202, result)
}
