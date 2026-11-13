package platform

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"os"
	"strings"
	"time"
)

type pagingCallback struct {
	CallbackID   string    `json:"callback_id"`
	Workspace    string    `json:"workspace_id"`
	Notification string    `json:"notification_id"`
	Delivery     string    `json:"delivery_id,omitempty"`
	Recipient    string    `json:"recipient_id"`
	State        string    `json:"state"`
	StateVersion int64     `json:"state_version"`
	OccurredAt   time.Time `json:"occurred_at"`
}

func (t *Tx) cachedCallback(ctx context.Context, gateway, id, hash string) (Object, bool, error) {
	if t.sql != nil {
		var stored string
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT payload_hash,response FROM gateway_callbacks WHERE workspace_id=$1 AND gateway=$2 AND callback_id=$3", t.WS, gateway, id).Scan(&stored, &raw)
		if err == pgx.ErrNoRows {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if stored != hash {
			return nil, false, ErrIdempotency
		}
		var result Object
		err = json.Unmarshal(raw, &result)
		return result, true, err
	}
	entry := t.mem.Callbacks[t.WS+":"+gateway+":"+id]
	if entry == nil {
		return nil, false, nil
	}
	if Str(entry, "hash") != hash {
		return nil, false, ErrIdempotency
	}
	return Clone(entry["response"].(map[string]any)), true, nil
}
func (t *Tx) saveCallback(ctx context.Context, gateway, id, hash string, result Object) error {
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "INSERT INTO gateway_callbacks(workspace_id,gateway,callback_id,payload_hash,response) VALUES($1,$2,$3,$4,$5)", t.WS, gateway, id, hash, Marshal(result))
		return err
	}
	if t.mem.Callbacks == nil {
		t.mem.Callbacks = map[string]Object{}
	}
	t.mem.Callbacks[t.WS+":"+gateway+":"+id] = Object{"hash": hash, "response": Clone(result)}
	return nil
}
func (s *Server) pagingCallback(w http.ResponseWriter, r *http.Request) {
	gateway := r.PathValue("gateway")
	key := "NOC_PAGING_CALLBACK_TOKEN"
	if gateway == "fallback" {
		key = "NOC_FALLBACK_PAGING_CALLBACK_TOKEN"
	} else if gateway != "primary" {
		problem(w, 401, "invalid_gateway", "Paging callback authentication failed.")
		return
	}
	expected := os.Getenv(key)
	header := r.Header.Get("Authorization")
	token := strings.TrimPrefix(header, "Bearer ")
	if len(expected) < 24 || len(token) > 128 || !strings.HasPrefix(header, "Bearer ") || subtle.ConstantTimeCompare([]byte(HashToken(expected)), []byte(HashToken(token))) != 1 {
		problem(w, 401, "invalid_gateway", "Paging callback authentication failed.")
		return
	}
	var body pagingCallback
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if body.CallbackID == "" || len(body.CallbackID) > 128 || !validID.MatchString(body.Workspace) || !validID.MatchString(body.Notification) || (body.Delivery != "" && !validID.MatchString(body.Delivery)) || body.StateVersion < 1 || body.OccurredAt.IsZero() || (body.State != "delivered" && body.State != "failed" && body.State != "acknowledged") {
		problem(w, 400, "invalid_request", "Supply bounded callback identity, notification, workspace, state/version and source time.")
		return
	}
	scopes := strings.Split(os.Getenv("NOC_PAGING_CALLBACK_WORKSPACES"), ",")
	permitted := s.Config.Dev && os.Getenv("NOC_PAGING_CALLBACK_WORKSPACES") == ""
	for _, scope := range scopes {
		if strings.TrimSpace(scope) == body.Workspace {
			permitted = true
		}
	}
	if !permitted {
		problem(w, 403, "gateway_scope_denied", "Gateway is not enrolled for this workspace.")
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), body.Workspace, func(t *Tx) error {
		cached, found, err := t.cachedCallback(r.Context(), gateway, body.CallbackID, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		notice, err := t.Get(r.Context(), "notifications", body.Notification)
		if err != nil {
			return err
		}
		selected, history, historicalIndex, err := callbackDelivery(notice, body.Delivery)
		if err != nil {
			return err
		}
		if Str(selected, "channel") != gateway || Num(selected, "attempts") < 1 {
			return ErrNotFound
		}
		started := Str(selected, "delivery_started_at")
		if started == "" {
			started = Str(selected, "created_at")
		}
		created, err := time.Parse(time.RFC3339Nano, started)
		if err != nil {
			return err
		}
		if body.OccurredAt.After(t.now.Add(2*time.Minute)) || body.OccurredAt.Before(created.Add(-2*time.Minute)) {
			return errReconcile
		}
		disposition := "recorded"
		if body.State == "acknowledged" {
			member, err := t.PagingMember(r.Context(), body.Recipient, Str(selected, "site"))
			if err != nil {
				return err
			}
			if body.Recipient != Str(selected, "recipient_id") {
				return ErrNotFound
			}
			if Str(notice, "ack_state") == "acknowledged" {
				disposition = "duplicate"
			} else {
				if err = t.acknowledgeAlertPages(r.Context(), Str(notice, "alert_id"), body.Recipient, Str(member, "name"), "gateway."+gateway); err != nil {
					return err
				}
				notice, err = t.Get(r.Context(), "notifications", body.Notification)
				if err != nil {
					return err
				}
				notice["gateway_ack_occurred_at"] = Stamp(body.OccurredAt)
				notice["gateway_ack_delivery_id"] = deliveryIdentity(selected)
				notice["ack_callback_version"] = body.StateVersion
				if err = t.Put(r.Context(), "notifications", notice, Num(notice, "version")); err != nil {
					return err
				}
			}
		} else {
			previous := Num(selected, "delivery_callback_version")
			if body.StateVersion < previous {
				disposition = "stale"
			} else if body.StateVersion == previous {
				if Str(selected, "delivery_state") != body.State {
					return ErrConflict
				}
				disposition = "duplicate"
			} else {
				// Delivery evidence never changes the human acknowledgement or lease fields.
				selected["delivery_state"] = body.State
				selected["delivery_callback_version"] = body.StateVersion
				selected["gateway_delivery_occurred_at"] = Stamp(body.OccurredAt)
				selected["delivery_callback_received_at"] = Stamp(t.now)
				if historicalIndex < 0 {
					notice = selected
				} else {
					for _, key := range []string{"delivery_state", "delivery_callback_version", "gateway_delivery_occurred_at", "delivery_callback_received_at"} {
						history[historicalIndex][key] = selected[key]
					}
					notice["delivery_history"] = history
				}
				if err = t.Put(r.Context(), "notifications", notice, Num(notice, "version")); err != nil {
					return err
				}
				if err = t.Change(r.Context(), "notifications", body.Notification, Str(notice, "site")); err != nil {
					return err
				}
			}
		}
		if historicalIndex >= 0 && body.State != "acknowledged" {
			disposition = "historical_" + disposition
		}
		result = Object{"notification_id": body.Notification, "delivery_id": deliveryIdentity(selected), "historical_delivery": historicalIndex >= 0, "disposition": disposition, "delivery_state": Str(selected, "delivery_state"), "ack_state": Str(notice, "ack_state")}
		if err = t.Audit(r.Context(), "gateway."+gateway, "notification.callback", body.Notification, Object{"callback_id": body.CallbackID, "delivery_id": deliveryIdentity(selected), "historical_delivery": historicalIndex >= 0, "state": body.State, "state_version": body.StateVersion, "disposition": disposition, "occurred_at": Stamp(body.OccurredAt), "recipient_id": body.Recipient}); err != nil {
			return err
		}
		return t.saveCallback(r.Context(), gateway, body.CallbackID, hash, result)
	})
	if err == errReconcile {
		problem(w, 422, "source_clock_invalid", "Callback timing requires reconciliation.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
