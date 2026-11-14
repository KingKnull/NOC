package platform

import (
	"context"
	"errors"
	"time"

	"noc.local/platform/internal/logintel"
)

// A committed network receipt proves retained acceptance, not survival of the
// asynchronous index's in-memory buffer. Authenticated exact replay can repair
// a missing indexed copy without changing original acceptance or source clocks.
// An unavailable/ambiguous index is not proof that an event is missing.
func (s *Server) reconcileNetworkReplayIndex(ctx context.Context, ws string, source, receipt Object, credentialHash string) (Object, error) {
	check, cancel := context.WithTimeout(ctx, 2*time.Second)
	_, err := s.Logs.Backend.Get(check, logintel.Scope{WorkspaceID: ws, Sites: []string{Str(source, "site")}}, Str(receipt, "id"))
	cancel()
	if !errors.Is(err, logintel.ErrEventNotFound) {
		return receipt, nil
	}
	var result Object
	err = s.Store.With(ctx, ws, func(tx *Tx) error {
		currentSource, e := tx.logGet(ctx, "source", Str(source, "id"))
		if e != nil {
			return e
		}
		if Num(currentSource, "version") != Num(source, "version") {
			return ErrConflict
		}
		p, e := tx.networkSourceAuthority(ctx, currentSource, nil)
		if e != nil {
			return e
		}
		if credentialHash != "" {
			if e = s.collectorCredentialCurrent(ctx, tx, Str(source, "id"), credentialHash); e != nil {
				return e
			}
		}
		current, e := tx.logGet(ctx, "receipt", Str(receipt, "id"))
		if e != nil {
			return e
		}
		if Str(current, "payload_sha256") != Str(receipt, "payload_sha256") {
			return logintel.ErrIdentityConflict
		}
		if _, e = networkReceiptRecord(current, currentSource, p, tx.now); e != nil {
			return e
		}
		result = current
		if Str(current, "state") != "indexed" {
			if Str(current, "state") == "accepted" || Str(current, "state") == "indexing" && current["acceptance_committed"] == true {
				return nil
			}
			return ErrConflict
		}
		if Num(current, "version") != Num(receipt, "version") {
			return ErrConflict
		}
		current["state"], current["due_at"], current["last_error"], current["acceptance_committed"] = "accepted", Stamp(tx.now), "index_copy_missing", true
		clearLogClaim(current)
		if e = tx.logRuntimePut(ctx, "receipt", current, Num(current, "version")); e != nil {
			return e
		}
		return tx.Audit(ctx, "collector:"+Str(source, "id"), "network.index.replay_requested", Str(receipt, "id"), Object{"reason": "missing_index_copy", "original_acceptance_preserved": true})
	})
	return result, err
}
