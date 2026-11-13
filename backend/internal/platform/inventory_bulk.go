package platform

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const inventoryReviewBatchLimit = 50

type InventoryReviewItem struct {
	CandidateID string `json:"candidate_id"`
	Version     int64  `json:"version"`
	Name        string `json:"name"`
	IP          string `json:"ip"`
	Type        string `json:"type"`
	Owner       string `json:"owner"`
	Service     string `json:"service"`
}

func (item InventoryReviewItem) fields(reason string) Object {
	return Object{"name": item.Name, "ip": item.IP, "type": item.Type, "owner": item.Owner, "service": item.Service, "reason": reason}
}

// Explicit reviewed fields and candidate versions are required for every item.
// Any conflict rolls back all assets, candidates, audit, cursors and retry state.
func (s *Server) bulkInventoryImport(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Items  []InventoryReviewItem `json:"items"`
		Reason string                `json:"reason"`
	}
	if err := decode(r, &body); err != nil || len(body.Items) < 1 || len(body.Items) > inventoryReviewBatchLimit || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		problem(w, 400, "invalid_request", "Supply 1–50 explicitly reviewed devices and a bounded review reason.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		problem(w, 400, "invalid_request", "Supply a stable Idempotency-Key of 1–128 characters for this batch.")
		return
	}
	seen := map[string]bool{}
	for _, item := range body.Items {
		if !validID.MatchString(item.CandidateID) || item.Version < 1 || seen[item.CandidateID] {
			problem(w, 400, "invalid_request", "Each device needs a unique candidate ID and current positive version.")
			return
		}
		seen[item.CandidateID] = true
		if err := validateReviewedAsset(item.fields(body.Reason)); err != nil {
			problem(w, 400, "invalid_request", err.Error())
			return
		}
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.RequireActive(r.Context()); err != nil {
			return err
		}
		candidates := make([]Object, 0, len(body.Items))
		// Recheck current candidate/source permissions before replaying cached IDs.
		for _, item := range body.Items {
			candidate, err := t.Get(r.Context(), "inventory_candidates", item.CandidateID)
			if err != nil {
				return err
			}
			if !visible(m, candidate) {
				return ErrNotFound
			}
			connector, err := t.Get(r.Context(), "connectors", Str(candidate, "connector_id"))
			if err != nil {
				return err
			}
			if !visible(m, connector) || Str(connector, "state") == "disabled" || Str(connector, "site") != Str(candidate, "site") || Str(connector, "inventory_scope_hash") != Str(candidate, "scope_hash") {
				return ErrNotFound
			}
			candidates = append(candidates, candidate)
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			var items []Object
			if err = json.Unmarshal(Marshal(cached["items"]), &items); err != nil {
				return err
			}
			for _, item := range items {
				asset, err := t.Get(r.Context(), "assets", Str(item, "asset_id"))
				if err != nil {
					return err
				}
				if !visible(m, asset) {
					return ErrNotFound
				}
			}
			result = cached
			return nil
		}
		items := make([]Object, 0, len(body.Items))
		for index, reviewed := range body.Items {
			candidate := candidates[index]
			if Num(candidate, "version") != reviewed.Version {
				return ErrConflict
			}
			if err = t.reviewInventory(r.Context(), candidate, p, m, "import-inventory", reviewed.fields(body.Reason)); err != nil {
				return err
			}
			if err = t.Put(r.Context(), "inventory_candidates", candidate, reviewed.Version); err != nil {
				return err
			}
			if err = t.Change(r.Context(), "inventory_candidates", reviewed.CandidateID, Str(candidate, "site")); err != nil {
				return err
			}
			items = append(items, Object{"candidate_id": reviewed.CandidateID, "candidate_version": Num(candidate, "version"), "asset_id": candidate["asset_id"], "site": candidate["site"]})
		}
		result = Object{"imported": len(items), "items": items, "completed_at": Stamp(t.now)}
		if err = t.Audit(r.Context(), p.Name, "inventory.batch_imported", key, Object{"count": len(items), "items": items, "reason": body.Reason}); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

func validateReviewedAsset(body Object) error {
	if required(body, "name", "type", "owner", "reason") != nil || len(Str(body, "name")) > 256 || len(Str(body, "type")) > 128 || len(Str(body, "owner")) > 256 || len(Str(body, "service")) > 256 || len(Str(body, "reason")) > 4000 || (Str(body, "ip") != "" && net.ParseIP(Str(body, "ip")) == nil) {
		return fmt.Errorf("invalid reviewed asset fields; name, type, owner, reason and a valid optional IP are required")
	}
	for _, key := range []string{"name", "ip", "type", "owner", "service", "reason"} {
		if strings.ContainsRune(Str(body, key), 0) {
			return fmt.Errorf("invalid reviewed asset fields; NUL characters are not permitted")
		}
	}
	return nil
}
