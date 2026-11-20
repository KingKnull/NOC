// TEL-023 M3: signed agent transport (ADR-045).
//
// This file binds the verified-envelope core (internal/agentproof) to the
// platform. Two routes:
//
//	POST /osquery/agent/keys                  enroll or rotate a host public key
//	POST /osquery/agent/submissions           submit a signed run
//
// The point of the split from the operator route is authority. An operator
// route answers "may this person record a run for this host". These answer "is
// this bytes-blob really from this host, in this order, exactly once" - and they
// are only usable by the holder of the private key, because the signature covers
// the host, key, pack revision, sequence and nonce.
//
// Nothing here decrypts anything. A signature proves authorship, not secrecy, so
// transport confidentiality remains TLS and this file claims nothing more.
package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net/http"
	"sort"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/osquery"
)

// osqueryAgentKeyCreate enrolls (or re-enrolls) one host public key. An operator
// supplies the public half only; the platform never sees a private key and never
// generates one on a host's behalf.
func (s *Server) osqueryAgentKeyCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		HostKey   string `json:"host_key"`
		KeyID     string `json:"key_id"`
		PublicKey string `json:"public_key"`
		Reason    string `json:"reason"`
	}
	if err := decode(r, &body); err != nil {
		osqueryFailure(w, agentproof.ErrProof)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(body.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		osqueryFailure(w, agentproof.ErrProof)
		return
	}
	enrollment, err := agentproof.Enroll(body.HostKey, body.KeyID, ed25519.PublicKey(raw), body.Reason)
	if err != nil {
		osqueryFailure(w, agentproof.ErrProof)
		return
	}
	idempotency := r.Header.Get("Idempotency-Key")
	if idempotency == "" || len(idempotency) > 128 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, idempotency, hash)
		if err != nil {
			return err
		}
		if found {
			stored, err := t.discoveryGet(r.Context(), "osquery_agent_keys", Str(cached, "id"))
			if err != nil {
				return err
			}
			result = Clone(stored)
			return nil
		}
		// The host must already be an exactly enrolled osquery host. A key is
		// not a way to create a host.
		hosts, err := t.discoveryRows(r.Context(), "osquery_hosts")
		if err != nil {
			return err
		}
		enrolled := false
		for _, candidate := range hosts {
			if Str(candidate, "host_key") == body.HostKey {
				enrolled = Str(candidate, "state") == "enrolled"
				break
			}
		}
		if !enrolled {
			return osquery.ErrInput
		}
		keys, err := t.discoveryRows(r.Context(), "osquery_agent_keys")
		if err != nil {
			return err
		}
		for _, candidate := range keys {
			// Fingerprint is checked across every state, not only enrolled ones:
			// the same public key may never appear twice in the workspace at
			// all, so a retired key cannot be quietly re-enrolled for a second
			// host. The database enforces this with a unique index; this check
			// exists so the refusal is a clean 400 rather than surfacing as a
			// database error.
			if Str(candidate, "fingerprint") == enrollment.Fingerprint {
				if Str(candidate, "host_key") == body.HostKey && Str(candidate, "key_id") == body.KeyID {
					if Str(candidate, "state") != agentproof.StateEnrolled {
						return agentproof.ErrProof
					}
					// Re-submitting the same key is idempotent, not a second
					// enrollment.
					result = Clone(candidate)
					return nil
				}
				// One public key authorizes exactly one host and key id. The
				// same key enrolled twice would let one host submit as another.
				return agentproof.ErrProof
			}
			if Str(candidate, "host_key") == body.HostKey && Str(candidate, "key_id") == body.KeyID {
				// One key id names one public key: re-enrolling it with
				// different bytes is a substitution attempt.
				return agentproof.ErrProof
			}
		}
		record := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "osquery_agent_key",
			"host_key": body.HostKey, "key_id": body.KeyID,
			"public_key": enrollment.PublicKey, "fingerprint": enrollment.Fingerprint,
			"algorithm": "ed25519", "state": enrollment.State,
			"reason": body.Reason, "enrolled_by": p.ID,
		})
		if err := t.discoveryPut(r.Context(), "osquery_agent_keys", record, 0); err != nil {
			return err
		}
		if err := t.Audit(r.Context(), p.Name, "osquery_agent_key.enrolled", Str(record, "id"),
			Object{"host_key": body.HostKey, "key_id": body.KeyID,
				"fingerprint": enrollment.Fingerprint, "reason": body.Reason}); err != nil {
			return err
		}
		if err := t.Change(r.Context(), "osquery_agent_keys", Str(record, "id"), ""); err != nil {
			return err
		}
		if err := t.CacheMutation(r.Context(), p.ID, r.URL.Path, idempotency, hash, Object{"id": record["id"]}); err != nil {
			return err
		}
		result = Clone(record)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

// osqueryAgentKeyRetire retires one key. Retirement is terminal: an in-flight
// submission signed by a retired key is refused on arrival, including one whose
// envelope was already valid when it left the host.
func (s *Server) osqueryAgentKeyRetire(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || body.Reason == "" || len(body.Reason) > 4000 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		key, err := t.discoveryGet(r.Context(), "osquery_agent_keys", r.PathValue("id"))
		if err != nil {
			return err
		}
		enrollment := agentproof.Enrollment{HostKey: Str(key, "host_key"), KeyID: Str(key, "key_id"),
			PublicKey: Str(key, "public_key"), Fingerprint: Str(key, "fingerprint"),
			State: Str(key, "state"), Reason: Str(key, "reason")}
		retired, err := enrollment.Retire(body.Reason)
		if err != nil {
			return err
		}
		updated := Clone(key)
		updated["state"] = retired.State
		updated["reason"] = retired.Reason
		updated["retired_at"] = Stamp(t.now)
		if err := t.discoveryPut(r.Context(), "osquery_agent_keys", updated, Num(key, "version")); err != nil {
			return err
		}
		if err := t.Audit(r.Context(), p.Name, "osquery_agent_key.retired", Str(key, "id"),
			Object{"host_key": Str(key, "host_key"), "key_id": Str(key, "key_id"), "reason": body.Reason}); err != nil {
			return err
		}
		if err := t.Change(r.Context(), "osquery_agent_keys", Str(key, "id"), ""); err != nil {
			return err
		}
		result = Clone(updated)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, result)
}

// osqueryAgentSubmissionsGet lists the accepted receipt stream for one host, so
// an operator can see consumed sequences, the highest accepted sequence and the
// gaps that would exist if the stream were ever broken.
func (s *Server) osqueryAgentSubmissionsGet(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	hostKey := r.URL.Query().Get("host_key")
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		receipts, err := t.discoveryRows(r.Context(), "osquery_agent_receipts")
		if err != nil {
			return err
		}
		filtered := []Object{}
		for _, receipt := range receipts {
			if hostKey != "" && Str(receipt, "host_key") != hostKey {
				continue
			}
			filtered = append(filtered, receipt)
		}
		sort.Slice(filtered, func(i, j int) bool {
			if Str(filtered[i], "host_key") != Str(filtered[j], "host_key") {
				return Str(filtered[i], "host_key") < Str(filtered[j], "host_key")
			}
			if Str(filtered[i], "key_id") != Str(filtered[j], "key_id") {
				return Str(filtered[i], "key_id") < Str(filtered[j], "key_id")
			}
			return Num(filtered[i], "sequence") < Num(filtered[j], "sequence")
		})
		// Gaps are computed per (host, key) from the retained receipts, not
		// from a stored counter: a counter can be lost or restored stale, and
		// the evidence is the receipts.
		streams := map[string]*agentproof.Accepted{}
		for _, receipt := range filtered {
			stream := streams[Str(receipt, "host_key")+"\x00"+Str(receipt, "key_id")]
			if stream == nil {
				stream = &agentproof.Accepted{HostKey: Str(receipt, "host_key"), KeyID: Str(receipt, "key_id")}
				streams[Str(receipt, "host_key")+"\x00"+Str(receipt, "key_id")] = stream
			}
			for int64(len(stream.Receipts))+1 < Num(receipt, "sequence") {
				stream.Receipts = append(stream.Receipts, agentproof.Receipt{})
			}
			stream.Receipts = append(stream.Receipts, agentproof.Receipt{Sequence: Num(receipt, "sequence")})
		}
		keys := make([]string, 0, len(streams))
		for identity := range streams {
			keys = append(keys, identity)
		}
		sort.Strings(keys)
		summaries := []any{}
		for _, identity := range keys {
			stream := streams[identity]
			summary := Object{"host_key": stream.HostKey, "key_id": stream.KeyID,
				"accepted": len(filtered), "highest_sequence": int64(0),
				"missing_sequences": []any{}}
			if len(stream.Receipts) > 0 {
				summary["highest_sequence"] = int64(len(stream.Receipts))
			}
			gaps := stream.Gaps()
			missing := make([]any, 0, len(gaps))
			for _, gap := range gaps {
				missing = append(missing, gap)
			}
			summary["missing_sequences"] = missing
			summaries = append(summaries, summary)
		}
		items := make([]any, 0, len(filtered))
		for _, receipt := range filtered {
			items = append(items, Clone(receipt))
		}
		out = Object{"workspace_id": t.WS, "host_key": hostKey, "items": items,
			"streams": summaries, "limit": 200,
			"limitations": "A receipt names the exact envelope bytes it accepted and the sequence it consumed. Sequences are contiguous per key; anything listed in missing_sequences is an accepted submission this installation no longer holds, never a submission that never happened."}
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 200, out)
}

// osqueryAgentSubmissionCreate accepts one signed run from an agent.
//
// Authentication is the signature, not a session. A headless agent has no
// cookie and must not be given an operator credential, so this route resolves
// its own authority: TLS 1.3 at the edge (the same transport requirement the
// Sentinel agent already enforces), then the envelope's own signature, key and
// sequence. A submission that fails any of those is refused before a run row is
// written, and no partial evidence is retained.
func (s *Server) osqueryAgentSubmissionCreate(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.PathValue("ws")
	if !validID.MatchString(workspaceID) {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return
	}
	// The channel must be encrypted and modern before any proof is evaluated:
	// a signature proves authorship, not secrecy, so an unencrypted channel
	// cannot carry a submission.
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 {
		problem(w, 403, "insecure_transport", "Agent submissions require TLS 1.3 or newer.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, agentproof.MaxEnvelopeBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > agentproof.MaxEnvelopeBytes {
		osqueryFailure(w, agentproof.ErrProof)
		return
	}
	idempotency := r.Header.Get("Idempotency-Key")
	if idempotency == "" || len(idempotency) > 128 {
		osqueryFailure(w, osquery.ErrInput)
		return
	}
	hash := HashToken(string(raw))
	var result Object
	err = s.Store.With(r.Context(), workspaceID, func(t *Tx) error {
		cached, found, err := t.CachedMutation(r.Context(), workspaceID, r.URL.Path, idempotency, hash)
		if err != nil {
			return err
		}
		if found {
			run, err := t.discoveryGet(r.Context(), "osquery_runs", Str(cached, "id"))
			if err != nil {
				return err
			}
			result = Clone(run)
			return nil
		}
		// The envelope names its own host and key; resolving them from the
		// signed bytes (rather than from a header) is what makes the binding
		// meaningful.
		envelope, err := agentproof.PeekEnvelope(agentproof.DomainOsquery, raw)
		if err != nil {
			return agentproof.ErrProof
		}
		key, host, err := t.osqueryAgentKey(r.Context(), envelope.HostKey, envelope.KeyID)
		if err != nil {
			return err
		}
		public, ok := key.PublicKeyBytes()
		if !ok {
			return agentproof.ErrProof
		}
		seen, err := t.osqueryNonceSeen(r.Context(), envelope.Nonce)
		if err != nil {
			return err
		}
		lastSequence := t.osqueryLastSequence(r.Context(), key.HostKey, key.KeyID)
		verified, err := agentproof.Verify(agentproof.DomainOsquery, raw, agentproof.Key{HostKey: key.HostKey, KeyID: key.KeyID,
			Public: public, LastSequence: lastSequence}, t.now, seen)
		if err != nil {
			return err
		}
		// Contiguity is enforced here, not only inside agentproof.Accept: Verify
		// alone only demands a sequence above the last one, which would accept 3
		// after 1 and erase the fact that 2 never arrived. A gap is a lost
		// submission and has to be visible, so it is refused until the missing
		// sequence is resolved rather than skipped.
		if verified.Sequence != lastSequence+1 {
			return agentproof.ErrProof
		}
		// The inner payload must be a valid run for exactly the pack the
		// envelope signed. Otherwise the signature would cover a cover letter
		// while the capture claimed something else.
		var body osquery.RunProposal
		if err := decodeBytes(verified.Payload, &body); err != nil || body.Validate() != nil {
			return osquery.ErrInput
		}
		if body.HostKey != Str(host, "host_key") || body.Hostname != Str(host, "hostname") || body.Platform != Str(host, "platform") {
			return agentproof.ErrProof
		}
		if body.PackID != verified.PackID {
			return agentproof.ErrProof
		}
		pack, err := t.discoveryGet(r.Context(), "osquery_packs", body.PackID)
		if err != nil {
			return err
		}
		if Num(pack, "revision") != verified.PackRevision || Str(pack, "definition_hash") != verified.PackHash {
			return agentproof.ErrProof
		}
		if Str(pack, "platform") != body.Platform {
			return osquery.ErrInput
		}
		declared, err := osqueryDeclared(pack)
		if err != nil {
			return err
		}
		declaredByID := map[string]bool{}
		for _, query := range declared.List {
			declaredByID[query.ID] = true
		}
		for _, reported := range body.Results {
			if !declaredByID[reported.QueryID] {
				// A host cannot extend what it was asked.
				return osquery.ErrInput
			}
		}
		run, err := t.osqueryStoreRun(r.Context(), pack, host, body, Str(host, "host_key"), Object{
			"agent_key_id": verified.KeyID, "agent_sequence": verified.Sequence,
			"envelope_sha256": verified.EnvelopeHash, "envelope_issued_at": verified.IssuedAt})
		if err != nil {
			return err
		}
		receipt := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "osquery_agent_receipt",
			"host_key": verified.HostKey, "key_id": verified.KeyID,
			"sequence": verified.Sequence, "nonce": verified.Nonce,
			"envelope_sha256": verified.EnvelopeHash, "pack_id": verified.PackID,
			"pack_revision": verified.PackRevision, "pack_hash": verified.PackHash,
			"issued_at": verified.IssuedAt, "accepted_at": Stamp(t.now),
			"run_id": Str(run, "id"),
		})
		if err := t.discoveryPut(r.Context(), "osquery_agent_receipts", receipt, 0); err != nil {
			return err
		}
		if err := t.Audit(r.Context(), "osquery-agent:"+verified.HostKey, "osquery_agent.submission_accepted",
			Str(run, "id"), Object{"host_key": verified.HostKey, "key_id": verified.KeyID,
				"sequence": verified.Sequence, "envelope_sha256": verified.EnvelopeHash,
				"pack_id": verified.PackID, "pack_revision": verified.PackRevision}); err != nil {
			return err
		}
		if err := t.Change(r.Context(), "osquery_runs", Str(run, "id"), ""); err != nil {
			return err
		}
		if err := t.CacheMutation(r.Context(), workspaceID, r.URL.Path, idempotency, hash, Object{"id": run["id"]}); err != nil {
			return err
		}
		result = Clone(run)
		return nil
	})
	if err != nil {
		osqueryFailure(w, err)
		return
	}
	respond(w, 201, result)
}

// osqueryAgentKey resolves one enrolled key and its host, refusing a retired key
// or a revoked host. A key is authority for its host, and only while both are
// live.
func (t *Tx) osqueryAgentKey(ctx context.Context, hostKey, keyID string) (agentproof.Enrollment, Object, error) {
	keys, err := t.discoveryRows(ctx, "osquery_agent_keys")
	if err != nil {
		return agentproof.Enrollment{}, nil, err
	}
	var found agentproof.Enrollment
	for _, candidate := range keys {
		if Str(candidate, "host_key") != hostKey || Str(candidate, "key_id") != keyID {
			continue
		}
		if Str(candidate, "state") != agentproof.StateEnrolled {
			return agentproof.Enrollment{}, nil, agentproof.ErrProof
		}
		found = agentproof.Enrollment{HostKey: Str(candidate, "host_key"), KeyID: Str(candidate, "key_id"),
			PublicKey: Str(candidate, "public_key"), Fingerprint: Str(candidate, "fingerprint"),
			State: Str(candidate, "state"), Reason: Str(candidate, "reason")}
		break
	}
	if found.HostKey == "" {
		return agentproof.Enrollment{}, nil, agentproof.ErrProof
	}
	hosts, err := t.discoveryRows(ctx, "osquery_hosts")
	if err != nil {
		return agentproof.Enrollment{}, nil, err
	}
	for _, candidate := range hosts {
		if Str(candidate, "host_key") != hostKey {
			continue
		}
		if Str(candidate, "state") != "enrolled" {
			// A revoked host cannot submit through a key that outlived it.
			return agentproof.Enrollment{}, nil, agentproof.ErrProof
		}
		return found, candidate, nil
	}
	return agentproof.Enrollment{}, nil, agentproof.ErrProof
}

// osqueryLastSequence reports the highest sequence already accepted for one key.
// Zero means nothing has been accepted, which is different from "any sequence is
// fine": agentproof still requires the next submission to be exactly 1.
func (t *Tx) osqueryLastSequence(ctx context.Context, hostKey, keyID string) int64 {
	receipts, err := t.discoveryRows(ctx, "osquery_agent_receipts")
	if err != nil {
		return 0
	}
	var highest int64
	for _, receipt := range receipts {
		if Str(receipt, "host_key") != hostKey || Str(receipt, "key_id") != keyID {
			continue
		}
		if sequence := Num(receipt, "sequence"); sequence > highest {
			highest = sequence
		}
	}
	return highest
}

// osqueryNonceSeen reports whether this nonce was already consumed. A nonce is
// single-use across the installation, not per key, so a replay cannot be laundered
// through a second key.
func (t *Tx) osqueryNonceSeen(ctx context.Context, nonce string) (bool, error) {
	receipts, err := t.discoveryRows(ctx, "osquery_agent_receipts")
	if err != nil {
		return false, err
	}
	for _, receipt := range receipts {
		if Str(receipt, "nonce") == nonce {
			return true, nil
		}
	}
	return false, nil
}
