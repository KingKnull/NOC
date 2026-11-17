package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/topology"
)

const topologyBatchLimit = 500
const topologyGenerationLimit = 10000

var errTopologyCapacity = errors.New("retained topology capacity exceeded")
var errTopologyChanged = errors.New("topology generation authority changed")
var errTopologyExpired = errors.New("topology generation expired")

func topologyTable(table string) bool {
	return table == "topology_neighbor_batches" || table == "topology_neighbor_links" || table == "topology_graph_generations"
}
func topologySelect(table string) string {
	switch table {
	case "topology_neighbor_batches":
		return "jsonb_build_object('id',id,'connector_id',connector_id,'observer_asset_id',observer_asset_id,'site',site,'profile_id',profile_id,'profile_version',profile_version,'profile_hash',profile_hash,'payload_hash',payload_hash,'observed_at',original->>'observed_at','received_at',receipt->>'received_at','complete',complete,'item_count',item_count,'original',original,'raw_payload',raw_payload,'receipt',receipt)"
	case "topology_graph_generations":
		return "jsonb_build_object('id',id,'revision',revision,'as_of',as_of,'data',data)"
	default:
		return "data"
	}
}
func (t *Tx) topologyQueryRows(ctx context.Context, q string, args ...any) ([]Object, error) {
	rows, e := t.sql.Query(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Object{}
	bytes := 0
	for rows.Next() {
		var raw []byte
		var o Object
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		bytes += len(raw)
		if bytes > 16*1024*1024 || len(out) >= 1000 {
			return nil, errTopologyCapacity
		}
		if e = json.Unmarshal(raw, &o); e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (t *Tx) topologyRows(ctx context.Context, table string) ([]Object, error) {
	if !topologyTable(table) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		return t.topologyQueryRows(ctx, "SELECT "+topologySelect(table)+" FROM "+table+" WHERE workspace_id=$1 ORDER BY id LIMIT 1001", t.WS)
	}
	out := []Object{}
	for _, o := range t.mem.Rows[t.WS][table] {
		out = append(out, Clone(o))
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	return out, nil
}
func (t *Tx) topologyGet(ctx context.Context, table, id string) (Object, error) {
	if !topologyTable(table) || !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		e := t.sql.QueryRow(ctx, "SELECT "+topologySelect(table)+" FROM "+table+" WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if e != nil {
			return nil, e
		}
		if len(raw) > 1024*1024 {
			return nil, errTopologyCapacity
		}
		var o Object
		e = json.Unmarshal(raw, &o)
		return o, e
	}
	o := t.mem.Rows[t.WS][table][id]
	if o == nil {
		return nil, ErrNotFound
	}
	return Clone(o), nil
}
func (t *Tx) topologyCount(ctx context.Context, table, connector string) (int, error) {
	if !topologyTable(table) {
		return 0, ErrNotFound
	}
	if t.sql != nil {
		q := "SELECT count(*) FROM " + table + " WHERE workspace_id=$1"
		args := []any{t.WS}
		if connector != "" {
			q += " AND connector_id=$2"
			args = append(args, connector)
		}
		var n int
		e := t.sql.QueryRow(ctx, q, args...).Scan(&n)
		return n, e
	}
	n := 0
	for _, o := range t.mem.Rows[t.WS][table] {
		if connector == "" || Str(o, "connector_id") == connector {
			n++
		}
	}
	return n, nil
}
func (t *Tx) topologyConnectorRows(ctx context.Context) ([]Object, error) {
	if t.sql != nil {
		return t.topologyQueryRows(ctx, "SELECT jsonb_build_object('id',id,'site',data->'site','state',data->'state','topology_profiles',data->'topology_profiles') FROM connectors WHERE workspace_id=$1 AND data ? 'topology_profiles' ORDER BY id LIMIT 1001", t.WS)
	}
	return t.All(ctx, "connectors")
}
func (t *Tx) topologyAsset(ctx context.Context, id string) (Object, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		e := t.sql.QueryRow(ctx, "SELECT jsonb_build_object('id',id,'name',data->'name','site',data->'site','connector_id',data->'connector_id') FROM assets WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if e != nil {
			return nil, e
		}
		if len(raw) > 4096 {
			return nil, errTopologyCapacity
		}
		var o Object
		e = json.Unmarshal(raw, &o)
		return o, e
	}
	return t.Get(ctx, "assets", id)
}

// History is scoped independently of present source usability. Moving or
// disabling a source never removes an authorized operator's retained evidence.
func (t *Tx) topologyProfileHistory(ctx context.Context, c, p Object, m Membership) (bool, error) {
	d, e := topologyDefinition(p)
	if e != nil || topologyHash(d) != Str(p, "profile_hash") || d.ConnectorID != Str(c, "id") {
		return false, topology.ErrInvalid
	}
	if !visible(m, p) || !visible(m, c) {
		return false, nil
	}
	a, e := t.topologyAsset(ctx, d.ObserverAssetID)
	if errors.Is(e, ErrNotFound) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	return visible(m, a), nil
}
func (t *Tx) topologyBatchSummaries(ctx context.Context, m Membership, connector string) ([]Object, error) {
	if t.sql != nil {
		sites := append([]string{}, m.Sites...)
		return t.topologyQueryRows(ctx, `SELECT jsonb_build_object('id',b.id,'connector_id',b.connector_id,'observer_asset_id',b.observer_asset_id,'site',b.site,'profile_id',b.profile_id,'profile_version',b.profile_version,'profile_hash',b.profile_hash,'payload_hash',b.payload_hash,'observed_at',b.original->>'observed_at','received_at',b.receipt->>'received_at','complete',b.complete,'item_count',b.item_count,'receipt',b.receipt) FROM topology_neighbor_batches b JOIN connectors c ON c.workspace_id=b.workspace_id AND c.id=b.connector_id JOIN assets a ON a.workspace_id=b.workspace_id AND a.id=b.observer_asset_id WHERE b.workspace_id=$1 AND ($2='' OR b.connector_id=NULLIF($2,'')::uuid) AND (cardinality($3::text[])=0 OR (b.site=ANY($3::text[]) AND c.data->>'site'=ANY($3::text[]) AND a.data->>'site'=ANY($3::text[]))) ORDER BY b.received_at DESC,b.id DESC LIMIT 20`, t.WS, connector, sites)
	}
	out := []Object{}
	for _, o := range t.mem.Rows[t.WS]["topology_neighbor_batches"] {
		if (connector == "" || Str(o, "connector_id") == connector) && t.topologyBatchVisible(ctx, m, o) {
			out = append(out, publicTopologyBatch(o, false))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ai, _ := topologyClock(out[i], "received_at")
		aj, _ := topologyClock(out[j], "received_at")
		if ai.Equal(aj) {
			return Str(out[i], "id") > Str(out[j], "id")
		}
		return ai.After(aj)
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}
func (t *Tx) topologyLatestLinks(ctx context.Context) ([]Object, error) {
	if t.sql != nil {
		return t.topologyQueryRows(ctx, "SELECT data FROM (SELECT DISTINCT ON(profile_id,data->>'source_row_id') id,data,profile_id,observed_at,received_at FROM topology_neighbor_links WHERE workspace_id=$1 ORDER BY profile_id,data->>'source_row_id',observed_at DESC,received_at DESC,id DESC) latest ORDER BY id LIMIT 1001", t.WS)
	}
	return t.topologyRows(ctx, "topology_neighbor_links")
}
func (t *Tx) topologySelectedLinks(ctx context.Context, ids []string) ([]Object, error) {
	if len(ids) > 1000 {
		return nil, errTopologyCapacity
	}
	for _, id := range ids {
		if !validID.MatchString(id) {
			return nil, topology.ErrInvalid
		}
	}
	if t.sql != nil {
		return t.topologyQueryRows(ctx, "SELECT data FROM topology_neighbor_links WHERE workspace_id=$1 AND id=ANY($2::uuid[]) ORDER BY id", t.WS, ids)
	}
	out := []Object{}
	for _, id := range ids {
		o, e := t.topologyGet(ctx, "topology_neighbor_links", id)
		if e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, nil
}
func (t *Tx) topologyCurrentGeneration(ctx context.Context, revision int64) (Object, error) {
	if t.sql != nil {
		var raw []byte
		e := t.sql.QueryRow(ctx, "SELECT "+topologySelect("topology_graph_generations")+" FROM topology_graph_generations WHERE workspace_id=$1 AND revision=$2", t.WS, revision).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if e != nil {
			return nil, e
		}
		var o Object
		e = json.Unmarshal(raw, &o)
		return o, e
	}
	for _, o := range t.mem.Rows[t.WS]["topology_graph_generations"] {
		if Num(o, "revision") == revision {
			return Clone(o), nil
		}
	}
	return nil, ErrNotFound
}
func (t *Tx) topologyInsert(ctx context.Context, table string, o Object) error {
	if !topologyTable(table) {
		return ErrNotFound
	}
	if t.sql != nil {
		var e error
		switch table {
		case "topology_neighbor_batches":
			_, e = t.sql.Exec(ctx, `INSERT INTO topology_neighbor_batches(workspace_id,id,connector_id,observer_asset_id,site,profile_id,profile_version,profile_hash,payload_hash,observed_at,received_at,complete,item_count,original,raw_payload,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, t.WS, o["id"], o["connector_id"], o["observer_asset_id"], o["site"], o["profile_id"], o["profile_version"], o["profile_hash"], o["payload_hash"], o["observed_at"], o["received_at"], o["complete"], o["item_count"], Marshal(o["original"]), o["raw_payload"], Marshal(o["receipt"]))
		case "topology_neighbor_links":
			_, e = t.sql.Exec(ctx, `INSERT INTO topology_neighbor_links(workspace_id,id,connector_id,observer_asset_id,remote_asset_id,site,batch_id,item_ordinal,profile_id,profile_hash,observed_at,received_at,data,version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,1)`, t.WS, o["id"], o["connector_id"], o["observer_asset_id"], nil, o["site"], o["batch_id"], o["item_ordinal"], o["profile_id"], o["profile_hash"], o["observed_at"], o["received_at"], Marshal(o))
		case "topology_graph_generations":
			_, e = t.sql.Exec(ctx, `INSERT INTO topology_graph_generations(workspace_id,id,revision,as_of,data) VALUES($1,$2,$3,$4,$5)`, t.WS, o["id"], o["revision"], o["as_of"], Marshal(o["data"]))
		}
		return e
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	if t.mem.Rows[t.WS][table][Str(o, "id")] != nil {
		return ErrIdempotency
	}
	t.mem.Rows[t.WS][table][Str(o, "id")] = Clone(o)
	return nil
}
func (t *Tx) topologyRevision(ctx context.Context) (int64, error) {
	var n int64
	if t.sql != nil {
		e := t.sql.QueryRow(ctx, "SELECT coalesce(max(cursor),0) FROM ui_changes WHERE workspace_id=$1 AND kind='topology'", t.WS).Scan(&n)
		return n, e
	}
	for _, c := range t.mem.Changes[t.WS] {
		if c.Kind == "topology" && c.Cursor > n {
			n = c.Cursor
		}
	}
	return n, nil
}

func topologyProfiles(c Object) ([]Object, error) {
	profiles := []Object{}
	if c["topology_profiles"] == nil {
		return profiles, nil
	}
	if json.Unmarshal(Marshal(c["topology_profiles"]), &profiles) != nil || len(profiles) > 50 {
		return nil, topology.ErrInvalid
	}
	return profiles, nil
}
func topologyDefinition(p Object) (topology.Definition, error) {
	var d topology.Definition
	e := json.Unmarshal(Marshal(p), &d)
	if e != nil || d.Validate() != nil {
		return d, topology.ErrInvalid
	}
	return d, nil
}
func topologyHash(d topology.Definition) string {
	return HashToken(string(Marshal(topology.Object(d))))
}
func (t *Tx) topologyAuthority(ctx context.Context, p Principal, o Object, action string) (Membership, error) {
	m, e := t.sharedViewMembership(ctx, p, false)
	if e != nil {
		return m, e
	}
	if !allowed(m, action) || o != nil && !visible(m, o) {
		return m, ErrNotFound
	}
	return m, nil
}
func (t *Tx) topologyProfileBinding(ctx context.Context, c, p Object, current bool) (Object, error) {
	d, e := topologyDefinition(p)
	if e != nil || topologyHash(d) != Str(p, "profile_hash") || Str(c, "id") != d.ConnectorID || Str(c, "site") != d.Site || Str(c, "state") == "disabled" {
		return nil, ErrNotFound
	}
	a, e := t.topologyAsset(ctx, d.ObserverAssetID)
	if e != nil {
		return nil, e
	}
	if Str(a, "connector_id") != d.ConnectorID || Str(a, "site") != d.Site {
		return nil, ErrNotFound
	}
	if current {
		if Str(p, "state") != "approved" || Str(p, "requested_by") == Str(p, "approved_by") {
			return nil, ErrNotFound
		}
		if _, e = t.topologyAuthority(ctx, Principal{ID: Str(p, "requested_by")}, p, "engineer"); e != nil {
			return nil, e
		}
		if _, e = t.topologyAuthority(ctx, Principal{ID: Str(p, "approved_by")}, p, "approve"); e != nil {
			return nil, e
		}
	}
	return a, nil
}
func (t *Tx) topologyProfileLookup(ctx context.Context, id string) (Object, Object, error) {
	if !validID.MatchString(id) {
		return nil, nil, ErrNotFound
	}
	cs, e := t.topologyConnectorRows(ctx)
	if e != nil {
		return nil, nil, e
	}
	for _, c := range cs {
		ps, e := topologyProfiles(c)
		if e != nil {
			return nil, nil, e
		}
		for _, p := range ps {
			if Str(p, "id") == id {
				// The list is a bounded projection. Mutations require the complete
				// authoritative connector and optimistic version, preserving its
				// existing collector definitions and other domains.
				full, e := t.Get(ctx, "connectors", Str(c, "id"))
				if e != nil {
					return nil, nil, e
				}
				return full, p, nil
			}
		}
	}
	return nil, nil, ErrNotFound
}
func topologyClock(o Object, key string) (time.Time, error) {
	v, e := time.Parse(time.RFC3339Nano, Str(o, key))
	if e != nil {
		return v, fmt.Errorf("invalid retained topology clock %s", key)
	}
	return v, nil
}

func (t *Tx) publishTopologyGeneration(ctx context.Context) error {
	rows, e := t.topologyLatestLinks(ctx)
	if e != nil {
		return e
	}
	latest := map[string]Object{}
	for _, r := range rows {
		key := Str(r, "profile_id") + "/" + Str(r, "source_row_id")
		old := latest[key]
		if old == nil {
			latest[key] = r
			continue
		}
		at, e := topologyClock(r, "observed_at")
		if e != nil {
			return e
		}
		before, e := topologyClock(old, "observed_at")
		if e != nil {
			return e
		}
		recv, e := topologyClock(r, "received_at")
		if e != nil {
			return e
		}
		prior, e := topologyClock(old, "received_at")
		if e != nil {
			return e
		}
		if at.After(before) || at.Equal(before) && (recv.After(prior) || recv.Equal(prior) && Str(r, "id") > Str(old, "id")) {
			latest[key] = r
		}
	}
	if len(latest) > 1000 {
		return errTopologyCapacity
	}
	ids := make([]string, 0, len(latest))
	for _, r := range latest {
		ids = append(ids, Str(r, "id"))
	}
	sort.Strings(ids)
	count, e := t.topologyCount(ctx, "topology_graph_generations", "")
	if e != nil {
		return e
	}
	if count >= topologyGenerationLimit {
		return errTopologyCapacity
	}
	rev, e := t.topologyRevision(ctx)
	if e != nil {
		return e
	}
	return t.topologyInsert(ctx, "topology_graph_generations", Object{"id": ID(), "revision": rev, "as_of": Stamp(t.now), "data": Object{"link_ids": ids}})
}
