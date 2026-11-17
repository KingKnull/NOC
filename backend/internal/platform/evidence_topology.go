package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// readTopologyGovernance captures every connector, including topology-free
// sources. It canonicalizes the signed vector without changing stored arrays.
func (t *Tx) readTopologyGovernance(ctx context.Context) ([]evidence.TopologyConnector, error) {
	out := []evidence.TopologyConnector{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT id,coalesce(data->>'site',''),coalesce(data->>'state',''),
 CASE WHEN data->'topology_profiles' IS NULL OR data->'topology_profiles'='null'::jsonb THEN '[]'::jsonb ELSE data->'topology_profiles' END
 FROM public.connectors WHERE workspace_id=$1 ORDER BY id LIMIT 20001`, t.WS)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		bytes := 0
		for rows.Next() {
			var c evidence.TopologyConnector
			var raw []byte
			if err = rows.Scan(&c.ConnectorID, &c.Site, &c.State, &raw); err != nil {
				return nil, err
			}
			bytes += len(raw) + len(c.ConnectorID) + len(c.Site) + len(c.State)
			if bytes > evidence.MaxBytes {
				return nil, fmt.Errorf("complete topology governance exceeds artifact bound")
			}
			if err = evidence.Strict(raw, &c.Profiles); err != nil || c.Profiles == nil {
				return nil, fmt.Errorf("invalid retained topology profile array")
			}
			sort.Slice(c.Profiles, func(i, j int) bool { return evidence.Text(c.Profiles[i], "id") < evidence.Text(c.Profiles[j], "id") })
			out = append(out, c)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		rows, err := t.All(ctx, "connectors")
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			profiles, err := topologyProfiles(row)
			if err != nil {
				return nil, err
			}
			c := evidence.TopologyConnector{ConnectorID: Str(row, "id"), Site: Str(row, "site"), State: Str(row, "state"), Profiles: []evidence.Record{}}
			for _, p := range profiles {
				c.Profiles = append(c.Profiles, evidence.Record(p))
			}
			sort.Slice(c.Profiles, func(i, j int) bool { return evidence.Text(c.Profiles[i], "id") < evidence.Text(c.Profiles[j], "id") })
			out = append(out, c)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ConnectorID < out[j].ConnectorID })
	}
	if evidence.TopologyRecordCount(&out) > evidence.MaxRecords {
		return nil, fmt.Errorf("complete topology governance exceeds record bound")
	}
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > evidence.MaxBytes {
		return nil, fmt.Errorf("complete topology governance exceeds artifact bound")
	}
	return out, nil
}

func readRecoveryTopologyObservers(ctx context.Context, tx pgx.Tx, workspace string, source evidence.Payload, current []evidence.TopologyConnector) ([]evidence.TopologyObserver, error) {
	ids, seen := []string{}, map[string]bool{}
	all := append([]evidence.TopologyConnector{}, current...)
	if source.TopologyConnectors != nil {
		all = append(all, (*source.TopologyConnectors)...)
	}
	for _, c := range all {
		for _, p := range c.Profiles {
			id := evidence.Text(p, "observer_asset_id")
			if !validID.MatchString(id) {
				return nil, fmt.Errorf("invalid retained topology observer identity")
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	out := []evidence.TopologyObserver{}
	rows, err := tx.Query(ctx, `SELECT id,coalesce(data->>'connector_id',''),coalesce(data->>'site','') FROM public.assets WHERE workspace_id=$1 AND id=ANY($2::uuid[]) ORDER BY id`, workspace, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o evidence.TopologyObserver
		if err = rows.Scan(&o.AssetID, &o.ConnectorID, &o.Site); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
