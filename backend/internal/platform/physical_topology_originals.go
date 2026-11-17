package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// A canonical checkpoint sorts profile IDs; sorting alone must not mutate the
// original array or connector version. Only an actual governance change permits
// this exact overlay. The caller has already authenticated every checkpoint and
// checked the original baseline plan, current receipts and dependency bindings.
const physicalExpectedTopologyConnectorsSQL = `WITH proof AS (
 SELECT x.workspace_id,x.evidence,s.data
 FROM jsonb_to_recordset($1::jsonb) x(workspace_id uuid,payload jsonb,evidence jsonb)
 CROSS JOIN LATERAL jsonb_array_elements(x.payload->'topology_connectors') s(data)
 WHERE x.payload->>'schema_version'='2'
)
 SELECT raw FROM (SELECT (CASE WHEN p.data IS NOT NULL AND p.data->'profiles' IS DISTINCT FROM
 coalesce((SELECT jsonb_agg(value ORDER BY value->>'id' COLLATE "C")
 FROM jsonb_array_elements(coalesce(nullif(t.data->'topology_profiles','null'::jsonb),'[]'::jsonb))),'[]'::jsonb)
 THEN to_jsonb(t)||jsonb_build_object('version',t.version+1,'data',t.data||jsonb_build_object(
 'topology_profiles',p.data->'profiles','version',t.version+1,'updated_at',p.evidence->'created_at'))
 ELSE to_jsonb(t) END)::text AS raw
 FROM public.connectors t LEFT JOIN proof p ON p.workspace_id=t.workspace_id AND p.data->>'connector_id'=t.id::text) expected
 ORDER BY raw COLLATE "C"`

// Count imports from the actual original rows, independently of the carried
// receipt. Same-version differences and invalid history were refused by the
// original-baseline plan before this function is called.
func physicalTopologyImportCounts(ctx context.Context, reference pgx.Tx, ws string, p evidence.Payload, receipt Object) error {
	fields := []string{"topology_connectors_updated", "topology_profiles_imported", "topology_history_entries_imported"}
	if p.SchemaVersion == 1 {
		for _, field := range fields {
			if _, present := receipt[field]; present {
				return fmt.Errorf("legacy evidence receipt claims unsigned topology scope")
			}
		}
		return nil
	}
	if p.SchemaVersion != 2 || p.TopologyConnectors == nil {
		return fmt.Errorf("complete signed topology recovery census required")
	}
	counts := map[string]int64{}
	for _, c := range *p.TopologyConnectors {
		var raw []byte
		if err := reference.QueryRow(ctx, `SELECT coalesce(nullif(data->'topology_profiles','null'::jsonb),'[]'::jsonb)
 FROM public.connectors WHERE workspace_id=$1 AND id=$2`, ws, c.ConnectorID).Scan(&raw); err != nil {
			return fmt.Errorf("original topology connector required: %w", err)
		}
		var original []evidence.Record
		if err := json.Unmarshal(raw, &original); err != nil {
			return err
		}
		sort.Slice(original, func(i, j int) bool { return evidence.Text(original[i], "id") < evidence.Text(original[j], "id") })
		if !evidence.TopologyProfilesEqual(original, c.Profiles) {
			counts[fields[0]]++
		}
		old := map[string]evidence.Record{}
		for _, profile := range original {
			old[evidence.Text(profile, "id")] = profile
		}
		for _, profile := range c.Profiles {
			previous := old[evidence.Text(profile, "id")]
			if previous == nil || evidence.Number(previous, "version") < evidence.Number(profile, "version") {
				counts[fields[1]]++
				// Validated versions equal exact retained history lengths, including
				// both proposed→revoked and proposed→approved→revoked paths.
				counts[fields[2]] += evidence.Number(profile, "version") - evidence.Number(previous, "version")
			}
		}
	}
	for _, field := range fields {
		expected := counts[field]
		actual, err := reviewCount(receipt, field, expected)
		if err != nil || actual != expected {
			return fmt.Errorf("physical topology receipt %s differs from original baseline", field)
		}
	}
	return nil
}
