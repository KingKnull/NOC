package platform

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

func (s *Server) ingestNeighbors(w http.ResponseWriter, r *http.Request, ws, connector, credentialHash string) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || len(r.URL.Query()) != 0 {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
	if e != nil || len(raw) > 256*1024 {
		problem(w, 413, "topology_size", "A neighbor batch must be at most256KiB.")
		return
	}
	var receipt Object
	e = s.Store.With(r.Context(), ws, func(t *Tx) error {
		if e := t.RequireActive(r.Context()); e != nil {
			return e
		}
		credential, e := s.topologyCredentialState(r.Context(), t, connector)
		if e != nil {
			return e
		}
		if credential["active"] != true || subtle.ConstantTimeCompare([]byte(Str(credential, "hash")), []byte(credentialHash)) != 1 {
			return ErrConflict
		}
		var err error
		receipt, err = t.admitTopologyBatch(r.Context(), connector, string(raw), "connector:"+connector, "topology.batch.admitted", nil)
		return err
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	respond(w, 202, receipt)
}

// admitTopologyBatch admits one strict six-key neighbor batch through the
// complete governed pipeline: approved-profile-by-hash resolution, binding
// verification, idempotent exact retry, capacity and validation gates, batch
// and link retention, audit, change and topology generation publication.
// Callers pass their own audit actor, action and detail; the batch's own
// profile_hash, payload_hash and accepted_count are always recorded.
func (t *Tx) admitTopologyBatch(ctx context.Context, connector, raw, actor, action string, detail Object) (Object, error) {
	var batch topology.Batch
	var original Object
	if !utf8.Valid([]byte(raw)) || evidence.Strict([]byte(raw), &batch) != nil || evidence.Strict([]byte(raw), &original) != nil || len(original) != 6 {
		return nil, topology.ErrInvalid
	}
	for _, key := range []string{"schema_version", "batch_id", "profile_hash", "observed_at", "complete", "observations"} {
		if original[key] == nil {
			return nil, topology.ErrInvalid
		}
	}
	var originalItems []Object
	if json.Unmarshal(Marshal(original["observations"]), &originalItems) != nil {
		return nil, topology.ErrInvalid
	}
	for _, o := range originalItems {
		for _, k := range []string{"ttl_seconds", "age_seconds"} {
			if value, exists := o[k]; exists && value == nil {
				return nil, topology.ErrInvalid
			}
		}
	}
	hash := HashToken(raw)
	c, e := t.Get(ctx, "connectors", connector)
	if e != nil {
		return nil, e
	}
	ps, e := topologyProfiles(c)
	if e != nil {
		return nil, e
	}
	var profile Object
	for _, p := range ps {
		if Str(p, "profile_hash") == batch.ProfileHash && Str(p, "state") == "approved" {
			if profile != nil {
				return nil, ErrConflict
			}
			profile = p
		}
	}
	if profile == nil {
		return nil, ErrConflict
	}
	if _, e = t.topologyProfileBinding(ctx, c, profile, true); e != nil {
		return nil, e
	}
	d, e := topologyDefinition(profile)
	if e != nil {
		return nil, e
	}
	var receipt Object
	old, e := t.topologyGet(ctx, "topology_neighbor_batches", batch.BatchID)
	if e == nil {
		if Str(old, "connector_id") != connector || Str(old, "payload_hash") != hash || Str(old, "raw_payload") != raw || Str(old, "profile_id") != Str(profile, "id") || Num(old, "profile_version") != Num(profile, "version") {
			return nil, ErrIdempotency
		}
		if e = json.Unmarshal(Marshal(old["receipt"]), &receipt); e != nil {
			return nil, e
		}
		return receipt, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return nil, e
	}
	count, e := t.topologyCount(ctx, "topology_neighbor_batches", connector)
	if e != nil {
		return nil, e
	}
	// Previously acknowledged exact retries remain readable despite source aging;
	// new admission must satisfy current clocks and all profile rules.
	if batch.Validate(d, t.now) != nil {
		return nil, topology.ErrInvalid
	}
	if count >= topologyBatchLimit {
		return nil, errTopologyCapacity
	}
	receipt = Object{"batch_id": batch.BatchID, "received_at": Stamp(t.now), "accepted_count": len(batch.Observations), "profile_hash": batch.ProfileHash, "payload_hash": hash}
	row := Object{"id": batch.BatchID, "connector_id": connector, "observer_asset_id": d.ObserverAssetID, "site": d.Site, "profile_id": profile["id"], "profile_version": profile["version"], "profile_hash": batch.ProfileHash, "payload_hash": hash, "observed_at": original["observed_at"], "received_at": receipt["received_at"], "complete": batch.Complete, "item_count": len(batch.Observations), "original": original, "raw_payload": raw, "receipt": receipt}
	if e = t.topologyInsert(ctx, "topology_neighbor_batches", row); e != nil {
		return nil, e
	}
	var observations []Object
	if e = json.Unmarshal(Marshal(original["observations"]), &observations); e != nil {
		return nil, e
	}
	for i, o := range observations {
		link := Clone(o)
		metadata := Object{"id": ID(), "connector_id": connector, "observer_asset_id": d.ObserverAssetID, "profile_id": profile["id"], "profile_hash": batch.ProfileHash, "batch_id": batch.BatchID, "item_ordinal": i, "site": d.Site, "observed_at": original["observed_at"], "received_at": receipt["received_at"], "complete": batch.Complete}
		for k, v := range metadata {
			link[k] = v
		}
		if e = t.topologyInsert(ctx, "topology_neighbor_links", link); e != nil {
			return nil, e
		}
	}
	audit := Object{"profile_hash": batch.ProfileHash, "payload_hash": hash, "accepted_count": len(batch.Observations)}
	for k, v := range detail {
		audit[k] = v
	}
	if e = t.Audit(ctx, actor, action, batch.BatchID, audit); e != nil {
		return nil, e
	}
	if e = t.Change(ctx, "topology", batch.BatchID, d.Site); e != nil {
		return nil, e
	}
	return receipt, t.publishTopologyGeneration(ctx)
}

func (t *Tx) topologyBatchVisible(ctx context.Context, m Membership, row Object) bool {
	if !visible(m, row) {
		return false
	}
	c, e := t.Get(ctx, "connectors", Str(row, "connector_id"))
	if e != nil || !visible(m, c) {
		return false
	}
	a, e := t.topologyAsset(ctx, Str(row, "observer_asset_id"))
	return e == nil && visible(m, a)
}
func publicTopologyBatch(row Object, detail bool) Object {
	out := Clone(row)
	delete(out, "raw_payload")
	if !detail {
		delete(out, "original")
	}
	return out
}
func (s *Server) topologyBatchList(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	items := []Object{}
	connector := r.URL.Query().Get("connector_id")
	if !topologyExactQuery(r, "connector_id") || connector != "" && !validID.MatchString(connector) {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		cm, e := t.topologyAuthority(r.Context(), p, nil, "read")
		if e != nil {
			return e
		}
		items, e = t.topologyBatchSummaries(r.Context(), cm, connector)
		return e
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	respond(w, 200, Object{"items": items, "limit": 20})
}
func (s *Server) topologyBatchDetail(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	if !validID.MatchString(r.PathValue("id")) || len(r.URL.Query()) != 0 {
		topologyFailure(w, topology.ErrInvalid)
		return
	}
	var out Object
	e := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		cm, e := t.topologyAuthority(r.Context(), p, nil, "read")
		if e != nil {
			return e
		}
		row, e := t.topologyGet(r.Context(), "topology_neighbor_batches", r.PathValue("id"))
		if e != nil {
			return e
		}
		if !t.topologyBatchVisible(r.Context(), cm, row) {
			return ErrNotFound
		}
		out = publicTopologyBatch(row, true)
		return nil
	})
	if e != nil {
		topologyFailure(w, e)
		return
	}
	respond(w, 200, out)
}
