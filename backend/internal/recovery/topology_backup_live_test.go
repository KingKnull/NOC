package recovery

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/topology"
)

// Explicit reported-neighbor SQL fixtures prove preservation of nonempty
// topology originals. They are not native LLDP/CDP acquisition. The separately
// captured schema2 checkpoint supplies the current signed governance census.
type topologyBackupHistory struct {
	workspace, connector string
	rows                 map[string]string
	profile              string
}

func seedTopologyBackupHistory(t *testing.T, ctx context.Context, conn *pgx.Conn, workspace string) topologyBackupHistory {
	t.Helper()
	id := func() string {
		t.Helper()
		v, err := artifactID()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	n := topologyBackupHistory{workspace: workspace, connector: id(), rows: map[string]string{}}
	asset, profile, requester, approver, batch, link, generation := id(), id(), id(), id(), id(), id(), id()
	at := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339Nano)
	definition := topology.Definition{SchemaVersion: 1, ConnectorID: n.connector, ObserverAssetID: asset,
		Site: "East", LocalChassis: []topology.Identity{{Kind: "local", Value: "original-chassis"}},
		Protocols: []string{"lldp"}, FreshnessSeconds: 300, MaxObservationAgeSeconds: 86400}
	canonical, err := evidence.Canonical(definition)
	if err != nil {
		t.Fatal(err)
	}
	hash := evidence.Hash(canonical)
	raw := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("SELECT set_config('app.workspace_id',$1,true)", workspace)
	for i, user := range []string{requester, approver} {
		exec("INSERT INTO users(id,username,name,issuer,subject) VALUES($1::uuid,$1::uuid::text,'Topology original fixture reviewer','topology-original-fixture',$1::uuid::text)", user)
		role := "engineer"
		if i == 1 {
			role = "lead"
		}
		exec("INSERT INTO memberships(workspace_id,user_id,role,sites) VALUES($1,$2,$3,'[\"East\"]')", workspace, user, role)
	}
	exec("INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,$3::jsonb,1)", workspace, n.connector, raw(map[string]any{"id": n.connector, "name": "Explicit reported-neighbor original fixture", "site": "East", "state": "awaiting_events"}))
	exec("INSERT INTO connector_credentials(workspace_id,connector_id,token_hash) VALUES($1,$2,$3)", workspace, n.connector, evidence.Hash([]byte("Disposable topology backup fixture token")))
	exec("INSERT INTO assets(workspace_id,id,data,version) VALUES($1,$2,$3::jsonb,1)", workspace, asset, raw(map[string]any{"id": asset, "connector_id": n.connector, "source_id": "topology-original-observer", "site": "East", "state": "critical"}))
	p := map[string]any{"id": profile, "schema_version": 1, "connector_id": n.connector, "observer_asset_id": asset, "site": "East", "name": "Retained topology profile fixture", "reason": "Original reported-neighbor fixture only", "local_chassis": []map[string]any{{"kind": "local", "value": "original-chassis"}}, "protocols": []string{"lldp"}, "freshness_seconds": 300, "max_observation_age_seconds": 86400, "profile_hash": hash, "state": "proposed", "version": 1, "requested_by": requester, "created_at": at, "history": []map[string]any{{"action": "proposed", "actor_id": requester, "at": at, "reason": "Original reported-neighbor fixture only"}}}
	exec("UPDATE connectors SET version=version+1,data=data||jsonb_build_object('topology_profiles',$3::jsonb) WHERE workspace_id=$1 AND id=$2", workspace, n.connector, raw([]map[string]any{p}))
	p["approved_by"], p["approved_at"], p["state"], p["version"] = approver, at, "approved", 2
	p["history"] = append(p["history"].([]map[string]any), map[string]any{"action": "approved", "actor_id": approver, "at": at, "reason": "Independent original fixture approval"})
	exec("UPDATE connectors SET version=version+1,data=data||jsonb_build_object('topology_profiles',$3::jsonb) WHERE workspace_id=$1 AND id=$2", workspace, n.connector, raw([]map[string]any{p}))
	observation := map[string]any{"source_row_id": "original-neighbor-row", "protocol": "lldp", "local_chassis": map[string]any{"kind": "local", "value": "original-chassis"}, "local_port": map[string]any{"kind": "interface_name", "value": "eth0"}, "remote_chassis": map[string]any{"kind": "local", "value": "unresolved-original-peer"}, "remote_port": map[string]any{"kind": "interface_name", "value": "eth1"}}
	original := map[string]any{"schema_version": 1, "batch_id": batch, "profile_hash": hash, "observed_at": at, "complete": false, "observations": []map[string]any{observation}}
	originalRaw := raw(original)
	payloadHash := evidence.Hash([]byte(originalRaw))
	receipt := map[string]any{"batch_id": batch, "received_at": at, "accepted_count": 1, "profile_hash": hash, "payload_hash": payloadHash}
	exec(`INSERT INTO topology_neighbor_batches(workspace_id,id,connector_id,observer_asset_id,site,profile_id,profile_version,profile_hash,payload_hash,observed_at,received_at,complete,item_count,original,raw_payload,receipt)
	  VALUES($1,$2,$3,$4,'East',$5,2,$6,$7,$8::timestamptz,$8::timestamptz,false,1,$9::text::jsonb,$9::text,$10::jsonb)`, workspace, batch, n.connector, asset, profile, hash, payloadHash, at, originalRaw, raw(receipt))
	projection := map[string]any{}
	for key, value := range observation {
		projection[key] = value
	}
	for key, value := range map[string]any{"id": link, "connector_id": n.connector, "observer_asset_id": asset, "profile_id": profile, "profile_hash": hash, "batch_id": batch, "item_ordinal": 0, "site": "East", "observed_at": at, "received_at": at, "complete": false} {
		projection[key] = value
	}
	exec(`INSERT INTO topology_neighbor_links(workspace_id,id,connector_id,observer_asset_id,site,batch_id,item_ordinal,profile_id,profile_hash,observed_at,received_at,data)
  VALUES($1,$2,$3,$4,'East',$5,0,$6,$7,$8::timestamptz,$8::timestamptz,$9::jsonb)`, workspace, link, n.connector, asset, batch, profile, hash, at, raw(projection))
	// Use the existing workspace change cursor; an unrelated cursor is not a
	// topology generation. Cohort SQL validates exact original link references.
	exec("UPDATE ui_cursors SET cursor=cursor+1 WHERE workspace_id=$1", workspace)
	exec("INSERT INTO ui_changes(workspace_id,cursor,kind,resource_id,site) SELECT workspace_id,cursor,'topology',$2,'East' FROM ui_cursors WHERE workspace_id=$1", workspace, generation)
	exec(`INSERT INTO topology_graph_generations(workspace_id,id,revision,as_of,data) SELECT $1::uuid,$2::uuid,cursor,$3::timestamptz,jsonb_build_object('link_ids',jsonb_build_array($4::uuid)) FROM ui_cursors WHERE workspace_id=$1`, workspace, generation, at, link)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"topology_neighbor_batches", "topology_neighbor_links", "topology_graph_generations"} {
		var snapshot string
		if err := conn.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(t) ORDER BY id)::text FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE workspace_id=$1", workspace).Scan(&snapshot); err != nil {
			t.Fatal(err)
		}
		n.rows[table] = snapshot
	}
	if err := conn.QueryRow(ctx, "SELECT (data->'topology_profiles')::text FROM connectors WHERE workspace_id=$1 AND id=$2", workspace, n.connector).Scan(&n.profile); err != nil {
		t.Fatal(err)
	}
	return n
}

func (n topologyBackupHistory) checkRestored(t *testing.T, ctx context.Context, conn *pgx.Conn, governance ...[]evidence.TopologyConnector) {
	t.Helper()
	for table, expected := range n.rows {
		var actual string
		if err := conn.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(t) ORDER BY id)::text FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE workspace_id=$1", n.workspace).Scan(&actual); err != nil || actual != expected {
			t.Fatalf("restored/quarantined topology %s original differs: %v", table, err)
		}
	}
	var actual string
	if err := conn.QueryRow(ctx, "SELECT (data->'topology_profiles')::text FROM connectors WHERE workspace_id=$1 AND id=$2", n.workspace, n.connector).Scan(&actual); err != nil {
		t.Fatal("retained topology profile/history could not be read", err)
	}
	if len(governance) == 0 {
		if actual != n.profile {
			t.Fatal("retained topology profile/history differs")
		}
		return
	}
	var profiles []evidence.Record
	if err := evidence.Strict([]byte(actual), &profiles); err != nil {
		t.Fatal(err)
	}
	for _, c := range governance[0] {
		if c.ConnectorID == n.connector {
			if !evidence.TopologyProfilesEqual(profiles, c.Profiles) {
				t.Fatal("current signed topology profile governance differs after physical recovery")
			}
			return
		}
	}
	t.Fatal("current signed connector census omitted retained topology connector")
}
