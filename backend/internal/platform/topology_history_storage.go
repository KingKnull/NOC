package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"

	"noc.local/platform/internal/topology"
)

// History retains original-site evidence independently of current source
// usability. These are current visibility bindings, not acquisition approval.
type topologyHistoryBinding struct {
	Connector, Profile, Asset Object
}

func (t *Tx) topologyHistoryBindings(ctx context.Context, m Membership) (map[string]topologyHistoryBinding, error) {
	if m.ID != t.WS || m.State != "active" || !allowed(m, "read") {
		return nil, ErrNotFound
	}
	connectors, err := t.topologyConnectorRows(ctx)
	if err != nil {
		return nil, err
	}
	if len(connectors) > 1000 {
		return nil, errTopologyCapacity
	}
	bindings := map[string]topologyHistoryBinding{}
	retainedBytes := 0
	for _, connector := range connectors {
		profiles, err := topologyProfiles(connector)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			visible, err := t.topologyProfileHistory(ctx, connector, profile, m)
			if err != nil {
				return nil, err
			}
			if !visible {
				continue
			}
			id := Str(profile, "id")
			if !validID.MatchString(id) || Num(profile, "version") < 1 {
				return nil, topology.ErrInvalid
			}
			if _, duplicate := bindings[id]; duplicate {
				return nil, topology.ErrInvalid
			}
			asset, err := t.topologyAsset(ctx, Str(profile, "observer_asset_id"))
			if err != nil {
				return nil, err
			}
			binding := topologyHistoryBinding{
				Connector: Object{"id": connector["id"], "site": connector["site"], "state": connector["state"]},
				Profile:   Clone(profile), Asset: asset,
			}
			retainedBytes += len(Marshal(binding))
			if len(bindings) >= 1000 || retainedBytes > 16<<20 {
				return nil, errTopologyCapacity
			}
			bindings[id] = binding
		}
	}
	return bindings, nil
}

type topologyHistoryScope struct {
	ProfileID       string `json:"profile_id"`
	ConnectorID     string `json:"connector_id"`
	ObserverAssetID string `json:"observer_asset_id"`
	Site            string `json:"site"`
	ProfileHash     string `json:"profile_hash"`
}

func (t *Tx) topologyHistoryScopes(m Membership, bindings map[string]topologyHistoryBinding, site, connector string) ([]topologyHistoryScope, error) {
	if m.ID != t.WS || m.State != "active" || !allowed(m, "read") {
		return nil, ErrNotFound
	}
	if site != "" && !textBound(site, 128) || connector != "" && !validID.MatchString(connector) {
		return nil, topology.ErrInvalid
	}
	if len(bindings) > 1000 {
		return nil, errTopologyCapacity
	}
	scopes := []topologyHistoryScope{}
	for id, binding := range bindings {
		definition, err := topologyDefinition(binding.Profile)
		if err != nil || !validID.MatchString(id) || Str(binding.Profile, "id") != id || Str(binding.Connector, "id") != definition.ConnectorID || Str(binding.Asset, "id") != definition.ObserverAssetID || topologyHash(definition) != Str(binding.Profile, "profile_hash") {
			return nil, topology.ErrInvalid
		}
		if !visible(m, binding.Profile) || !visible(m, binding.Connector) || !visible(m, binding.Asset) || site != "" && definition.Site != site || connector != "" && definition.ConnectorID != connector {
			continue
		}
		scopes = append(scopes, topologyHistoryScope{id, definition.ConnectorID, definition.ObserverAssetID, definition.Site, Str(binding.Profile, "profile_hash")})
	}
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].ProfileID < scopes[j].ProfileID })
	return scopes, nil
}

// Authorize the publication origin before applying limits. resource_id is
// untrusted text, so it is compared to trusted UUID text without casting it.
// Recheck current original/profile/connector/observer visibility in SQL too.
const topologyHistoryOriginSQL = `WITH requested AS (
 SELECT * FROM jsonb_to_recordset($2::jsonb) AS p(profile_id uuid,connector_id uuid,observer_asset_id uuid,site text,profile_hash text)
), authorized AS (
 SELECT p.* FROM requested p
 JOIN connectors c ON c.workspace_id=$1 AND c.id=p.connector_id
 JOIN assets a ON a.workspace_id=$1 AND a.id=p.observer_asset_id
 WHERE (cardinality($3::text[])=0 OR (p.site=ANY($3::text[]) AND c.data->>'site'=ANY($3::text[]) AND a.data->>'site'=ANY($3::text[])))
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(c.data->'topology_profiles','[]'::jsonb)) actual
  WHERE actual->>'id'=p.profile_id::text AND actual->>'connector_id'=p.connector_id::text
   AND actual->>'observer_asset_id'=p.observer_asset_id::text AND actual->>'site'=p.site AND actual->>'profile_hash'=p.profile_hash)
)
 SELECT jsonb_build_object('id',g.id,'revision',g.revision,'as_of',g.as_of,'data',g.data,
 'origin',CASE WHEN jsonb_array_length(origin.items)=1 THEN origin.items->0
 ELSE jsonb_build_object('kind','ambiguous','resource_id',u.resource_id,'site',u.site) END)
 FROM topology_graph_generations g
 JOIN ui_changes u ON u.workspace_id=g.workspace_id AND u.cursor=g.revision AND u.kind='topology'
 JOIN LATERAL (
 SELECT jsonb_agg(item) AS items FROM (
  SELECT jsonb_build_object('kind','profile','resource_id',u.resource_id,'site',u.site) AS item
  FROM authorized p WHERE p.site=u.site AND p.profile_id::text=u.resource_id
  UNION ALL
  SELECT jsonb_build_object('kind','batch','resource_id',u.resource_id,'site',u.site)
  FROM topology_neighbor_batches b JOIN authorized p ON p.profile_id=b.profile_id
   AND p.connector_id=b.connector_id AND p.observer_asset_id=b.observer_asset_id AND p.site=b.site AND p.profile_hash=b.profile_hash
  WHERE b.workspace_id=g.workspace_id AND b.id::text=u.resource_id AND b.site=u.site
 ) permitted
 ) origin ON origin.items IS NOT NULL
 WHERE g.workspace_id=$1`

func (t *Tx) topologyHistoryRows(ctx context.Context, query string, maxRows int, args ...any) ([]Object, error) {
	rows, err := t.sql.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Object{}
	retainedBytes := 0
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		retainedBytes += len(raw)
		if len(out) >= maxRows || retainedBytes > 16<<20 {
			return nil, errTopologyCapacity
		}
		var row Object
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err = decoder.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func topologyHistoryOriginValid(row Object) error {
	var origin struct {
		Kind, ResourceID, Site string
	}
	var fields struct {
		Kind       string `json:"kind"`
		ResourceID string `json:"resource_id"`
		Site       string `json:"site"`
	}
	if json.Unmarshal(Marshal(row["origin"]), &fields) != nil {
		return topology.ErrInvalid
	}
	origin.Kind, origin.ResourceID, origin.Site = fields.Kind, fields.ResourceID, fields.Site
	if origin.Kind != "batch" && origin.Kind != "profile" || !validID.MatchString(origin.ResourceID) || !textBound(origin.Site, 128) || !validID.MatchString(Str(row, "id")) || Num(row, "revision") < 1 {
		return topology.ErrInvalid
	}
	if _, err := topologyClock(row, "as_of"); err != nil {
		return err
	}
	return nil
}

func (t *Tx) topologyHistoryMemoryOrigins(ctx context.Context, m Membership, scopes []topologyHistoryScope, generation Object) ([]Object, error) {
	origins := []Object{}
	for _, change := range t.mem.Changes[t.WS] {
		if change.Cursor != Num(generation, "revision") || change.Kind != "topology" {
			continue
		}
		for _, scope := range scopes {
			if scope.Site != change.Site {
				continue
			}
			connector, err := t.Get(ctx, "connectors", scope.ConnectorID)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			profiles, err := topologyProfiles(connector)
			if err != nil {
				return nil, err
			}
			current := false
			for _, profile := range profiles {
				if Str(profile, "id") != scope.ProfileID || Str(profile, "profile_hash") != scope.ProfileHash {
					continue
				}
				current, err = t.topologyProfileHistory(ctx, connector, profile, m)
				if err != nil {
					return nil, err
				}
			}
			if !current {
				continue
			}
			if change.ID == scope.ProfileID {
				origins = append(origins, Object{"kind": "profile", "resource_id": change.ID, "site": change.Site})
			}
			batch := t.mem.Rows[t.WS]["topology_neighbor_batches"][change.ID]
			if batch != nil && Str(batch, "profile_id") == scope.ProfileID && Str(batch, "connector_id") == scope.ConnectorID && Str(batch, "observer_asset_id") == scope.ObserverAssetID && Str(batch, "site") == scope.Site && Str(batch, "profile_hash") == scope.ProfileHash {
				origins = append(origins, Object{"kind": "batch", "resource_id": change.ID, "site": change.Site})
			}
		}
	}
	return origins, nil
}

func (t *Tx) topologyHistoryGenerationPage(ctx context.Context, m Membership, bindings map[string]topologyHistoryBinding, site, connector string, upper, before int64, limit int) ([]Object, error) {
	if upper < 0 || before < 0 || upper > 0 && before > upper || limit < 1 || limit > 101 {
		return nil, topology.ErrInvalid
	}
	scopes, err := t.topologyHistoryScopes(m, bindings, site, connector)
	if err != nil {
		return nil, err
	}
	if t.sql != nil {
		rows, err := t.topologyHistoryRows(ctx, topologyHistoryOriginSQL+`
 AND ($4::bigint=0 OR g.revision<=$4) AND ($5::bigint=0 OR g.revision<$5)
 ORDER BY g.revision DESC,g.id LIMIT $6`, limit, t.WS, Marshal(scopes), append([]string{}, m.Sites...), upper, before, limit)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if err = topologyHistoryOriginValid(row); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}
	out := []Object{}
	for _, generation := range t.mem.Rows[t.WS]["topology_graph_generations"] {
		revision := Num(generation, "revision")
		if upper > 0 && revision > upper || before > 0 && revision >= before {
			continue
		}
		origins, err := t.topologyHistoryMemoryOrigins(ctx, m, scopes, generation)
		if err != nil {
			return nil, err
		}
		if len(origins) == 0 {
			continue
		}
		if len(origins) != 1 {
			return nil, topology.ErrInvalid
		}
		row := Clone(generation)
		row["origin"] = origins[0]
		if err = topologyHistoryOriginValid(row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return Num(out[i], "revision") > Num(out[j], "revision") })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *Tx) topologyHistoryGenerationLookup(ctx context.Context, m Membership, bindings map[string]topologyHistoryBinding, site, connector, snapshotID string) (Object, error) {
	if !validID.MatchString(snapshotID) {
		return nil, ErrNotFound
	}
	scopes, err := t.topologyHistoryScopes(m, bindings, site, connector)
	if err != nil {
		return nil, err
	}
	if t.sql != nil {
		rows, err := t.topologyHistoryRows(ctx, topologyHistoryOriginSQL+" AND g.id=$4::uuid", 1, t.WS, Marshal(scopes), append([]string{}, m.Sites...), snapshotID)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, ErrNotFound
		}
		return rows[0], topologyHistoryOriginValid(rows[0])
	}
	generation, err := t.topologyGet(ctx, "topology_graph_generations", snapshotID)
	if err != nil {
		return nil, err
	}
	origins, err := t.topologyHistoryMemoryOrigins(ctx, m, scopes, generation)
	if err != nil {
		return nil, err
	}
	if len(origins) == 0 {
		return nil, ErrNotFound
	}
	if len(origins) != 1 {
		return nil, topology.ErrInvalid
	}
	generation["origin"] = origins[0]
	return generation, topologyHistoryOriginValid(generation)
}

func (t *Tx) topologyHistorySelectedLinks(ctx context.Context, ids []string) ([]Object, error) {
	if len(ids) > 1000 {
		return nil, errTopologyCapacity
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !validID.MatchString(id) || seen[id] {
			return nil, topology.ErrInvalid
		}
		seen[id] = true
	}
	if t.sql != nil {
		return t.topologyHistoryRows(ctx, `SELECT l.data||jsonb_build_object('profile_version',b.profile_version,'payload_hash',b.payload_hash,'original_observation',b.original->'observations'->l.item_ordinal)
 FROM topology_neighbor_links l JOIN topology_neighbor_batches b ON b.workspace_id=l.workspace_id AND b.id=l.batch_id
 WHERE l.workspace_id=$1 AND l.id=ANY($2::uuid[]) ORDER BY l.id`, 1000, t.WS, ids)
	}
	out := []Object{}
	retainedBytes := 0
	for _, id := range ids {
		link, err := t.topologyGet(ctx, "topology_neighbor_links", id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		batch, err := t.topologyGet(ctx, "topology_neighbor_batches", Str(link, "batch_id"))
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var original struct {
			Observations []Object `json:"observations"`
		}
		if json.Unmarshal(Marshal(batch["original"]), &original) != nil {
			return nil, topology.ErrInvalid
		}
		ordinal := Num(link, "item_ordinal")
		if ordinal < 0 || ordinal >= int64(len(original.Observations)) {
			return nil, topology.ErrInvalid
		}
		link["profile_version"], link["payload_hash"], link["original_observation"] = batch["profile_version"], batch["payload_hash"], original.Observations[ordinal]
		retainedBytes += len(Marshal(link))
		if retainedBytes > 16<<20 {
			return nil, errTopologyCapacity
		}
		out = append(out, link)
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	return out, nil
}
