package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const alertTriageLimit = 50
const responseMemberLockSQL = "SELECT lock_response_member($1,$2)"

func (t *Tx) lockResponseMember(ctx context.Context, id string) (Object, error) {
	var raw []byte
	if err := t.sql.QueryRow(ctx, responseMemberLockSQL, t.WS, id).Scan(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, ErrNotFound
	}
	var row Object
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return row, nil
}

type AlertTriageItem struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}
type AlertTriageRequest struct {
	Operation string            `json:"operation"`
	Items     []AlertTriageItem `json:"items"`
	OwnerID   string            `json:"owner_id,omitempty"`
	Reason    string            `json:"reason"`
}

// Lock live SQL membership until commit. Never reuse the role/site scope from
// an earlier response or a batch's original attempt to authorize execution.
func (t *Tx) triageMembership(ctx context.Context, p Principal) (Membership, error) {
	m := Membership{ID: t.WS, State: "active"}
	if err := t.RequireActive(ctx); err != nil {
		return m, err
	}
	if t.sql != nil {
		row, err := t.lockResponseMember(ctx, p.ID)
		if err != nil {
			return m, err
		}
		m.Role = Str(row, "role")
		if err = json.Unmarshal(Marshal(row["sites"]), &m.Sites); err != nil {
			return m, err
		}
	} else {
		if t.identity == nil {
			return m, ErrNotFound
		}
		t.identity.mu.Lock()
		user := t.identity.Users[p.ID]
		for _, candidate := range t.identity.Memberships[p.ID] {
			if candidate.ID == t.WS && candidate.State == "active" {
				m = candidate
				break
			}
		}
		t.identity.mu.Unlock()
		if !user.Active {
			return m, ErrNotFound
		}
	}
	if !allowed(m, "write") {
		return m, ErrNotFound
	}
	return m, nil
}

// Domain rejections roll back one item; dependency/savepoint failures abort
// the batch transaction, including its success outcomes and retry record.
func (t *Tx) triageSavepoint(ctx context.Context, apply func() error) error {
	if t.sql != nil {
		parent := t.sql
		nested, err := parent.Begin(ctx)
		if err != nil {
			return err
		}
		t.sql = nested
		defer func() { t.sql = parent }()
		err = apply()
		if err != nil {
			if rollback := nested.Rollback(ctx); rollback != nil {
				return fmt.Errorf("triage rollback: %w", rollback)
			}
			return err
		}
		return nested.Commit(ctx)
	}
	raw, err := json.Marshal(t.mem)
	if err != nil {
		return err
	}
	var before MemoryState
	if err = json.Unmarshal(raw, &before); err != nil {
		return err
	}
	if err = apply(); err != nil {
		*t.mem = before
	}
	return err
}

func triageOutcome(item AlertTriageItem, status, code string) Object {
	return Object{"id": item.ID, "submitted_version": item.Version, "status": status, "code": code}
}
func triageVisible(m Membership, row Object) bool {
	// An alert cannot acquire shared-catalogue access through a forged label.
	return visible(m, Object{"site": Str(row, "site")})
}
func triageResult(id, operation, at string, items []Object, replayed bool) Object {
	changed, conflicts, unavailable := 0, 0, 0
	for _, item := range items {
		switch Str(item, "status") {
		case "applied":
			changed++
		case "conflict":
			conflicts++
		case "unavailable":
			unavailable++
		}
	}
	return Object{"batch_id": id, "operation": operation, "completed_at": at, "replayed": replayed, "total": len(items), "applied": changed, "conflicts": conflicts, "unavailable": unavailable, "items": items}
}

func (s *Server) bulkAlertTriage(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "write")
	if !ok {
		return
	}
	var body AlertTriageRequest
	if err := decode(r, &body); err != nil || len(r.URL.Query()) != 0 || len(body.Items) < 1 || len(body.Items) > alertTriageLimit || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || strings.ContainsRune(body.Reason, 0) || (body.Operation != "acknowledge" && body.Operation != "assign-owner") || (body.Operation == "acknowledge" && body.OwnerID != "") || (body.Operation == "assign-owner" && !validID.MatchString(body.OwnerID)) {
		problem(w, 400, "invalid_request", "Supply acknowledge or assign-owner, 1–50 explicit IDs/versions, a bounded reason and an assignment owner only for assign-owner.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		problem(w, 400, "invalid_request", "Supply a stable Idempotency-Key of 1–128 characters for this batch.")
		return
	}
	seen := map[string]bool{}
	for _, item := range body.Items {
		if !validID.MatchString(item.ID) || item.Version < 1 || seen[item.ID] {
			problem(w, 400, "invalid_request", "Every selected alert requires a unique ID and positive current version.")
			return
		}
		seen[item.ID] = true
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, err := t.triageMembership(ctx, p)
		if err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(ctx, p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			var stored []Object
			if err = json.Unmarshal(Marshal(cached["items"]), &stored); err != nil {
				return err
			}
			items := make([]Object, 0, len(stored))
			for index, item := range stored {
				row, e := t.Get(ctx, "alerts", body.Items[index].ID)
				if e != nil && !errors.Is(e, ErrNotFound) {
					return e
				}
				if errors.Is(e, ErrNotFound) || !triageVisible(current, row) {
					items = append(items, triageOutcome(body.Items[index], "unavailable", "not_found"))
					continue
				}
				// Replay is evidence of the original commit, never a new assignment.
				// Recheck recipient access and current handoff authority before export.
				if body.Operation == "assign-owner" && Str(item, "status") == "applied" {
					if t.sql != nil {
						if _, e = t.lockResponseMember(ctx, body.OwnerID); e != nil && !errors.Is(e, ErrNotFound) {
							return e
						}
					}
					target, e := t.PagingMember(ctx, body.OwnerID, Str(row, "site"))
					if e != nil && !errors.Is(e, ErrNotFound) {
						return e
					}
					permitted := allowed(current, "configure") || responseOwnerID(row) == p.ID || (responseOwnerID(row) == body.OwnerID && Str(item, "previous_owner_id") == p.ID)
					if target == nil || !permitted {
						items = append(items, triageOutcome(body.Items[index], "unavailable", "not_found"))
						continue
					}
				}
				items = append(items, item)
			}
			result = triageResult(Str(cached, "batch_id"), body.Operation, Str(cached, "completed_at"), items, true)
			return nil
		}
		items := make([]Object, 0, len(body.Items))
		batchID := ID()
		for _, item := range body.Items {
			row, e := t.Get(ctx, "alerts", item.ID)
			if e != nil && !errors.Is(e, ErrNotFound) {
				return e
			}
			if errors.Is(e, ErrNotFound) || !triageVisible(current, row) {
				items = append(items, triageOutcome(item, "unavailable", "not_found"))
				continue
			}
			if Num(row, "version") != item.Version {
				outcome := triageOutcome(item, "conflict", "version_changed")
				outcome["current_version"] = Num(row, "version")
				items = append(items, outcome)
				continue
			}
			previousOwner := responseOwnerID(row)
			e = t.triageSavepoint(ctx, func() error {
				if t.sql != nil {
					target := previousOwner
					if body.Operation == "assign-owner" {
						target = body.OwnerID
					}
					if validID.MatchString(target) {
						if _, err = t.lockResponseMember(ctx, target); err != nil && !errors.Is(err, ErrNotFound) {
							return err
						}
					}
				}
				if body.Operation == "acknowledge" {
					err = t.acknowledgeResponseAlert(ctx, row, p)
				} else {
					err = t.assignResponseOwner(ctx, "alerts", row, p, current, Object{"owner_id": body.OwnerID, "reason": body.Reason})
				}
				if err != nil {
					return err
				}
				if err = t.Put(ctx, "alerts", row, item.Version); err != nil {
					return err
				}
				if err = t.Audit(ctx, p.Name, "alerts."+body.Operation, item.ID, Object{"version": item.Version + 1, "state": Str(row, "state"), "batch_id": batchID, "reason": body.Reason}); err != nil {
					return err
				}
				return t.Change(ctx, "alerts", item.ID, Str(row, "site"))
			})
			switch {
			case errors.Is(e, ErrConflict):
				items = append(items, triageOutcome(item, "conflict", "state_changed"))
			case errors.Is(e, ErrNotFound):
				items = append(items, triageOutcome(item, "unavailable", "not_found"))
			case e != nil:
				return e
			default:
				outcome := triageOutcome(item, "applied", body.Operation)
				outcome["applied_version"], outcome["owner_id"], outcome["previous_owner_id"], outcome["acknowledged"] = Num(row, "version"), responseOwnerID(row), previousOwner, row["acknowledged"] == true
				items = append(items, outcome)
			}
		}
		result = triageResult(batchID, body.Operation, Stamp(t.now), items, false)
		if err = t.Audit(ctx, p.Name, "alerts.batch_triage", batchID, Object{"operation": body.Operation, "total": len(items), "applied": result["applied"], "conflicts": result["conflicts"], "unavailable": result["unavailable"], "reason": body.Reason}); err != nil {
			return err
		}
		return t.CacheMutation(ctx, p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
