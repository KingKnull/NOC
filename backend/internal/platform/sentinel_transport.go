package platform

import (
	"crypto/subtle"
	"crypto/tls"
	"net/http"
	"strings"
	"time"

	"noc.local/platform/internal/sentinel"
)

func sentinelTransportObject(value any) Object {
	switch v := value.(type) {
	case Object:
		return v
	case map[string]any:
		return Object(v)
	}
	return nil
}

func sentinelTransportMode(agent Object) string {
	mode := Str(agent, "transport_authentication")
	if mode == "" {
		return "mtls"
	}
	return mode
}

// No certificate or legacy collector credential grants token authority. Re-run
// this check against current agent state at every existing native commit fence.
func sentinelTransportToken(r *http.Request, agent Object) error {
	values := r.Header.Values("Authorization")
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 || len(r.TLS.PeerCertificates) != 0 || len(values) != 1 || len(values[0]) != 71 || !strings.HasPrefix(values[0], "Bearer ") || !sentinel.IsSHA256(values[0][7:]) || !sentinel.IsSHA256(Str(agent, "_transport_token_sha256")) {
		return errSentinelIdentity
	}
	digest := HashToken(values[0][7:])
	if subtle.ConstantTimeCompare([]byte(digest), []byte(Str(agent, "_transport_token_sha256"))) != 1 {
		return errSentinelIdentity
	}
	return nil
}

func sentinelTransportRevision(agent Object) int64 {
	return Num(agent, "transport_revision")
}

func (s *Server) sentinelProposeTransport(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	if err := s.sentinelAvailable(); err != nil {
		sentinelFailure(w, err)
		return
	}
	var body struct {
		Authentication   string `json:"authentication"`
		TokenSHA256      string `json:"token_sha256"`
		ExpectedRevision int64  `json:"expected_revision"`
		Reason           string `json:"reason"`
	}
	key := r.Header.Get("Idempotency-Key")
	if sentinelDecode(r, &body, 8192) != nil || body.ExpectedRevision < 0 || body.ExpectedRevision >= 10000 || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || strings.ContainsAny(body.Reason, "\x00\r\n") || len(key) < 1 || len(key) > 128 || body.Authentication != "mtls" && body.Authentication != "token" || body.Authentication == "mtls" && body.TokenSHA256 != "" || body.Authentication == "token" && !sentinel.IsSHA256(body.TokenSHA256) {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var result Object
	bodyHash := HashToken(string(Marshal(body)))
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "engineer"); err != nil {
			return err
		}
		if err = t.sentinelAgentScopeAuthority(r.Context(), agent); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash)
		if err != nil {
			return err
		}
		if found {
			proposal := sentinelTransportObject(agent["transport_proposal"])
			if Str(proposal, "id") != Str(cached, "proposal_id") {
				return ErrConflict
			}
			result = agent
			return nil
		}
		if sentinelTransportRevision(agent) != body.ExpectedRevision || body.Authentication == "mtls" && sentinelTransportMode(agent) == "mtls" || body.Authentication == "token" && body.TokenSHA256 == Str(agent, "_transport_token_sha256") {
			return ErrConflict
		}
		// Retired fingerprints cannot be reactivated, including after mTLS revert.
		retired := sentinelTransportObject(agent["_transport_retired_tokens"])
		if body.Authentication == "token" && retired[body.TokenSHA256] != nil {
			return ErrConflict
		}
		intent := Num(agent, "transport_intent_revision")
		if intent >= 10000 {
			return errSentinelCapacity
		}
		version := Num(agent, "version")
		agent["transport_intent_revision"] = intent + 1
		agent["transport_proposal"] = Object{"id": ID(), "authentication": body.Authentication, "token_sha256": body.TokenSHA256, "expected_revision": body.ExpectedRevision, "reason": body.Reason, "state": "proposed", "proposed_by": p.ID, "created_at": Stamp(t.now), "expires_at": Stamp(t.now.Add(24 * time.Hour))}
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.transport.proposed", "sentinel_agents", agent, version); err != nil {
			return err
		}
		result = agent
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, bodyHash, Object{"proposal_id": sentinelTransportObject(agent["transport_proposal"])["id"]})
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 201, sentinelPublic(result))
}

func (s *Server) sentinelApproveTransport(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	if err := s.sentinelAvailable(); err != nil {
		sentinelFailure(w, err)
		return
	}
	var body struct{}
	if sentinelDecode(r, &body, 1024) != nil {
		sentinelFailure(w, errSentinelInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		agent, err := t.sentinelGet(r.Context(), "sentinel_agents", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.sentinelOperator(r.Context(), p, agent, "approve"); err != nil {
			return err
		}
		if err = t.sentinelAgentScopeAuthority(r.Context(), agent); err != nil {
			return err
		}
		proposal := sentinelTransportObject(agent["transport_proposal"])
		if Str(proposal, "id") != r.PathValue("proposal") {
			return ErrConflict
		}
		if Str(proposal, "proposed_by") == p.ID {
			return ErrSeparation
		}
		if _, err = t.sentinelOperator(r.Context(), Principal{ID: Str(proposal, "proposed_by")}, agent, "engineer"); err != nil {
			return err
		}
		if Str(proposal, "state") == "approved" {
			if Str(proposal, "approved_by") != p.ID || sentinelTransportRevision(agent) != Num(proposal, "expected_revision")+1 || sentinelTransportMode(agent) != Str(proposal, "authentication") {
				return ErrConflict
			}
			result = agent
			return nil
		}
		expires, e := time.Parse(time.RFC3339Nano, Str(proposal, "expires_at"))
		if e != nil || !t.now.Before(expires) || Str(proposal, "state") != "proposed" || sentinelTransportRevision(agent) != Num(proposal, "expected_revision") {
			return ErrConflict
		}
		mode, digest := Str(proposal, "authentication"), Str(proposal, "token_sha256")
		if mode != "mtls" && mode != "token" || mode == "token" && !sentinel.IsSHA256(digest) || mode == "mtls" && digest != "" {
			return errSentinelInput
		}
		retired := sentinelTransportObject(agent["_transport_retired_tokens"])
		if retired == nil {
			retired = Object{}
		}
		if mode == "token" && (retired[digest] != nil || digest == Str(agent, "_transport_token_sha256")) {
			return ErrConflict
		}
		if old := Str(agent, "_transport_token_sha256"); old != "" {
			retired[old] = Stamp(t.now)
		}
		if len(retired) > 64 {
			return errSentinelCapacity
		}
		version := Num(agent, "version")
		agent["_transport_retired_tokens"] = retired
		agent["transport_authentication"], agent["transport_revision"] = mode, Num(proposal, "expected_revision")+1
		agent["_transport_token_sha256"], agent["transport_token_fingerprint"] = digest, digest
		proposal["state"], proposal["approved_by"], proposal["approved_at"] = "approved", p.ID, Stamp(t.now)
		agent["transport_proposal"] = proposal
		if err = t.sentinelRecord(r.Context(), p.Name, "sentinel.transport.approved", "sentinel_agents", agent, version); err != nil {
			return err
		}
		result = agent
		return nil
	})
	if err != nil {
		sentinelFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, sentinelPublic(result))
}
