package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const inventoryLimit = 25000

var inventoryHash = regexp.MustCompile(`^[a-f0-9]{64}$`)
var errInventoryBudget = errors.New("inventory synchronous or retained-record budget exceeded")

type InventoryItem struct {
	SourceAssetID string `json:"source_asset_id"`
	Name          string `json:"name"`
	IP            string `json:"ip"`
	Type          string `json:"type"`
	Manufacturer  string `json:"manufacturer,omitempty"`
	Model         string `json:"model,omitempty"`
	SourceStatus  string `json:"source_status"`
}
type InventoryBatch struct {
	SchemaVersion int             `json:"schema_version"`
	SnapshotID    string          `json:"snapshot_id"`
	ScopeHash     string          `json:"scope_hash"`
	ObservedAt    time.Time       `json:"observed_at"`
	ExpectedCount int             `json:"expected_count"`
	BatchIndex    int             `json:"batch_index"`
	Items         []InventoryItem `json:"items"`
}

func (batch *InventoryBatch) UnmarshalJSON(raw []byte) error {
	type plain InventoryBatch
	var decoded plain
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, key := range []string{"schema_version", "snapshot_id", "scope_hash", "observed_at", "expected_count", "batch_index", "items"} {
		if value, ok := fields[key]; !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("invalid missing inventory header field")
		}
	}
	*batch = InventoryBatch(decoded)
	return nil
}

func inventoryBatchCount(count int) int {
	if count == 0 {
		return 1
	}
	return (count + 99) / 100
}
func validateInventory(batch InventoryBatch) error {
	if batch.SchemaVersion != 1 || !validID.MatchString(batch.SnapshotID) || !inventoryHash.MatchString(batch.ScopeHash) || batch.ObservedAt.IsZero() || batch.Items == nil || batch.ExpectedCount < 0 || batch.ExpectedCount > inventoryLimit || batch.BatchIndex < 0 || batch.BatchIndex >= inventoryBatchCount(batch.ExpectedCount) {
		return fmt.Errorf("invalid inventory snapshot header")
	}
	expected := batch.ExpectedCount - batch.BatchIndex*100
	if expected > 100 {
		expected = 100
	}
	if len(batch.Items) != expected {
		return fmt.Errorf("invalid inventory batch length")
	}
	seen := map[string]bool{}
	for _, item := range batch.Items {
		for _, value := range []string{item.Name, item.Type, item.Manufacturer, item.Model} {
			if strings.ContainsRune(value, 0) {
				return fmt.Errorf("invalid source inventory metadata")
			}
		}
		if !checkIdentity.MatchString(item.SourceAssetID) || seen[item.SourceAssetID] || item.Name == "" || len(item.Name) > 256 || len(item.Type) > 128 || len(item.Manufacturer) > 128 || len(item.Model) > 128 || (item.IP != "" && net.ParseIP(item.IP) == nil) || (item.SourceStatus != "present" && item.SourceStatus != "disabled") {
			return fmt.Errorf("invalid source inventory metadata or duplicate identity")
		}
		seen[item.SourceAssetID] = true
	}
	return nil
}

func (t *Tx) inventorySnapshot(ctx context.Context, id string) (Object, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var connector, hash, state, at string
		var count int
		var created time.Time
		var completed *time.Time
		err := t.sql.QueryRow(ctx, "SELECT connector_id,scope_hash,observed_at,expected_count,state,created_at,completed_at FROM inventory_snapshots WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&connector, &hash, &at, &count, &state, &created, &completed)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		out := Object{"id": id, "connector_id": connector, "scope_hash": hash, "observed_at": at, "expected_count": count, "state": state, "created_at": Stamp(created)}
		if completed != nil {
			out["completed_at"] = Stamp(*completed)
		}
		return out, nil
	}
	row := t.mem.InventorySnapshots[t.WS+":"+id]
	if row == nil {
		return nil, ErrNotFound
	}
	return Clone(row), nil
}
func (t *Tx) inventoryBatches(ctx context.Context, id string) (map[int]Object, error) {
	out := map[int]Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT batch_index,payload_hash,items FROM inventory_batches WHERE workspace_id=$1 AND snapshot_id=$2 ORDER BY batch_index", t.WS, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var index int
			var hash string
			var raw []byte
			if err = rows.Scan(&index, &hash, &raw); err != nil {
				return nil, err
			}
			var items []InventoryItem
			if err = json.Unmarshal(raw, &items); err != nil {
				return nil, err
			}
			out[index] = Object{"payload_hash": hash, "items": items}
		}
		return out, rows.Err()
	}
	for index, row := range t.mem.InventoryBatches[t.WS+":"+id] {
		out[index] = Clone(row)
	}
	return out, nil
}
func (t *Tx) inventoryRows(ctx context.Context, table, connector string) ([]Object, error) {
	if table != "assets" && table != "inventory_candidates" {
		return nil, ErrNotFound
	}
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND connector_id=$2 ORDER BY id LIMIT $3", t.WS, connector, inventoryLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row Object
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for _, row := range t.mem.Rows[t.WS][table] {
			if Str(row, "connector_id") == connector {
				out = append(out, Clone(row))
				if len(out) > inventoryLimit {
					break
				}
			}
		}
	}
	if len(out) > inventoryLimit {
		return nil, errInventoryBudget
	}
	return out, nil
}
func inventoryDrift(asset Object, item InventoryItem) []string {
	drift := []string{}
	for key, value := range map[string]string{"name": item.Name, "ip": item.IP, "type": item.Type} {
		if value != "" && Str(asset, key) != value {
			drift = append(drift, key)
		}
	}
	sort.Strings(drift)
	return drift
}

// Publish only a complete scoped snapshot. Configured asset fields never change here.
func (t *Tx) publishInventory(ctx context.Context, connection, snapshot Object, items []InventoryItem) error {
	connector := Str(connection, "id")
	candidates, err := t.inventoryRows(ctx, "inventory_candidates", connector)
	if err != nil {
		return err
	}
	assets, err := t.inventoryRows(ctx, "assets", connector)
	if err != nil {
		return err
	}
	existing := map[string]Object{}
	bound := map[string]Object{}
	for _, row := range candidates {
		existing[Str(row, "source_id")] = row
	}
	for _, row := range assets {
		bound[Str(row, "source_id")] = row
	}
	incoming := map[string]bool{}
	changes := []Object{}
	driftCount, absent := 0, 0
	for _, item := range items {
		if incoming[item.SourceAssetID] {
			return fmt.Errorf("invalid duplicate identity across inventory batches")
		}
		incoming[item.SourceAssetID] = true
		candidate := existing[item.SourceAssetID]
		expected := Num(candidate, "version")
		if candidate == nil {
			candidate = NewObject(t.now, Object{"connector_id": connector, "source_id": item.SourceAssetID, "state": "awaiting_review"})
		}
		candidate["name"], candidate["source_name"], candidate["source_ip"], candidate["source_type"] = item.Name, item.Name, item.IP, item.Type
		candidate["source_manufacturer"], candidate["source_model"], candidate["source_status"] = item.Manufacturer, item.Model, item.SourceStatus
		candidate["site"], candidate["scope_hash"], candidate["snapshot_id"], candidate["observed_at"] = Str(connection, "site"), snapshot["scope_hash"], snapshot["id"], snapshot["observed_at"]
		candidate["binding_status"] = "unbound"
		candidate["drift_fields"] = []string{}
		if asset := bound[item.SourceAssetID]; asset != nil {
			if Str(asset, "site") != Str(connection, "site") {
				candidate["binding_status"] = "site_conflict"
				for _, key := range []string{"asset_id", "configured_name", "configured_ip", "configured_type"} {
					delete(candidate, key)
				}
				if Str(candidate, "state") != "ignored" {
					candidate["state"] = "mapping_conflict"
				}
				candidate["updated_at"], candidate["version"] = Stamp(t.now), expected+1
				changes = append(changes, Object{"id": candidate["id"], "data": candidate, "expected_version": expected})
				continue
			}
			candidate["asset_id"], candidate["binding_status"] = Str(asset, "id"), "matched"
			candidate["configured_name"], candidate["configured_ip"], candidate["configured_type"] = asset["name"], asset["ip"], asset["type"]
			drift := inventoryDrift(asset, item)
			candidate["drift_fields"] = drift
			if len(drift) > 0 {
				driftCount++
			}
			if Str(candidate, "state") == "awaiting_review" {
				candidate["state"] = "matched"
			}
		}
		candidate["updated_at"], candidate["version"] = Stamp(t.now), expected+1
		changes = append(changes, Object{"id": candidate["id"], "data": candidate, "expected_version": expected})
	}
	if len(existing)+len(items) > inventoryLimit {
		newCount := 0
		for id := range incoming {
			if existing[id] == nil {
				newCount++
			}
		}
		if len(existing)+newCount > inventoryLimit {
			return errInventoryBudget
		}
	}
	for source, candidate := range existing {
		if incoming[source] || Str(candidate, "scope_hash") != Str(snapshot, "scope_hash") {
			continue
		}
		expected := Num(candidate, "version")
		candidate["source_status"], candidate["snapshot_id"], candidate["observed_at"], candidate["updated_at"], candidate["version"] = "absent", snapshot["id"], snapshot["observed_at"], Stamp(t.now), expected+1
		absent++
		changes = append(changes, Object{"id": candidate["id"], "data": candidate, "expected_version": expected})
	}
	if t.sql != nil && len(changes) > 0 {
		tag, err := t.sql.Exec(ctx, `INSERT INTO inventory_candidates(workspace_id,id,data,version) SELECT $1,v.id,v.data,v.expected_version+1 FROM jsonb_to_recordset($2::jsonb) AS v(id uuid,data jsonb,expected_version bigint) ON CONFLICT(workspace_id,id) DO UPDATE SET data=EXCLUDED.data,version=EXCLUDED.version WHERE inventory_candidates.version=EXCLUDED.version-1`, t.WS, Marshal(changes))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(changes)) {
			return ErrConflict
		}
	} else {
		for _, change := range changes {
			data := monitoringProfile(change, "data")
			if err = t.Put(ctx, "inventory_candidates", data, Num(change, "expected_version")); err != nil {
				return err
			}
		}
	}
	connection["inventory_observed_at"], connection["inventory_snapshot_id"], connection["inventory_records"], connection["inventory_absent_records"], connection["inventory_drift_records"] = snapshot["observed_at"], snapshot["id"], len(items), absent, driftCount
	if err = t.Put(ctx, "connectors", connection, Num(connection, "version")); err != nil {
		return err
	}
	auditData := Object{"scope_hash": snapshot["scope_hash"], "observed_at": snapshot["observed_at"], "source_records": len(items), "absent_records": absent, "drift_records": driftCount}
	if complete, explicit := snapshot["census_complete"].(bool); explicit && !complete {
		positive, carried := Num(snapshot, "positive_observations"), Num(snapshot, "carried_observations")
		if positive < 0 || carried < 0 || positive+carried != int64(len(items)) || absent != 0 {
			return fmt.Errorf("invalid partial inventory observation accounting")
		}
		auditData["source_records"], auditData["positive_observations"] = positive, positive
		auditData["carried_observations"], auditData["census_complete"] = carried, false
	}
	if err = t.Audit(ctx, "connector:"+connector, "inventory.published", Str(snapshot, "id"), auditData); err != nil {
		return err
	}
	return t.Change(ctx, "inventory_candidates", Str(snapshot, "id"), Str(connection, "site"))
}

func (s *Store) AcceptInventory(ctx context.Context, ws, connector string, batch InventoryBatch) (Object, error) {
	if err := validateInventory(batch); err != nil {
		return nil, err
	}
	batch.ObservedAt = batch.ObservedAt.UTC()
	hash := HashToken(string(Marshal(batch)))
	var result Object
	err := s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		connection, err := t.Get(ctx, "connectors", connector)
		if err != nil {
			return err
		}
		if Str(connection, "state") == "disabled" || Str(connection, "site") == "" || Str(connection, "inventory_scope_hash") != batch.ScopeHash {
			return ErrNotFound
		}
		if batch.ObservedAt.After(t.now.Add(time.Minute)) {
			return fmt.Errorf("invalid source inventory clock")
		}
		snapshot, err := t.inventorySnapshot(ctx, batch.SnapshotID)
		if err == ErrNotFound {
			pending := 0
			if t.sql != nil {
				if err = t.sql.QueryRow(ctx, "SELECT count(*) FROM inventory_snapshots WHERE workspace_id=$1 AND connector_id=$2 AND state='collecting'", ws, connector).Scan(&pending); err != nil {
					return err
				}
			} else {
				for _, row := range t.mem.InventorySnapshots {
					if Str(row, "workspace_id") == ws && Str(row, "connector_id") == connector && Str(row, "state") == "collecting" {
						pending++
					}
				}
			}
			if pending >= 3 {
				return errInventoryBudget
			}
			snapshot = Object{"id": batch.SnapshotID, "workspace_id": ws, "connector_id": connector, "scope_hash": batch.ScopeHash, "observed_at": Stamp(batch.ObservedAt), "expected_count": batch.ExpectedCount, "state": "collecting", "created_at": Stamp(t.now)}
			if t.sql != nil {
				_, err = t.sql.Exec(ctx, "INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count) VALUES($1,$2,$3,$4,$5,$6)", ws, batch.SnapshotID, connector, batch.ScopeHash, Stamp(batch.ObservedAt), batch.ExpectedCount)
				if err != nil {
					return err
				}
			} else {
				if t.mem.InventorySnapshots == nil {
					t.mem.InventorySnapshots = map[string]Object{}
				}
				t.mem.InventorySnapshots[ws+":"+batch.SnapshotID] = Clone(snapshot)
			}
		} else if err != nil {
			return err
		}
		if Str(snapshot, "connector_id") != connector || Str(snapshot, "scope_hash") != batch.ScopeHash || Str(snapshot, "observed_at") != Stamp(batch.ObservedAt) || Num(snapshot, "expected_count") != int64(batch.ExpectedCount) {
			return ErrIdempotency
		}
		batches, err := t.inventoryBatches(ctx, batch.SnapshotID)
		if err != nil {
			return err
		}
		duplicate := false
		if previous := batches[batch.BatchIndex]; previous != nil {
			if Str(previous, "payload_hash") != hash {
				return ErrIdempotency
			}
			duplicate = true
		} else {
			if Str(snapshot, "state") != "collecting" {
				return ErrConflict
			}
			entry := Object{"payload_hash": hash, "items": batch.Items}
			batches[batch.BatchIndex] = entry
			if t.sql != nil {
				_, err = t.sql.Exec(ctx, "INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES($1,$2,$3,$4,$5,$6)", ws, batch.SnapshotID, connector, batch.BatchIndex, hash, Marshal(batch.Items))
				if err != nil {
					return err
				}
			} else {
				if t.mem.InventoryBatches == nil {
					t.mem.InventoryBatches = map[string]map[int]Object{}
				}
				if t.mem.InventoryBatches[ws+":"+batch.SnapshotID] == nil {
					t.mem.InventoryBatches[ws+":"+batch.SnapshotID] = map[int]Object{}
				}
				t.mem.InventoryBatches[ws+":"+batch.SnapshotID][batch.BatchIndex] = Clone(entry)
			}
		}
		if Str(snapshot, "state") == "collecting" && len(batches) == inventoryBatchCount(batch.ExpectedCount) {
			items := []InventoryItem{}
			for index := 0; index < len(batches); index++ {
				var part []InventoryItem
				if err = json.Unmarshal(Marshal(batches[index]["items"]), &part); err != nil {
					return err
				}
				items = append(items, part...)
			}
			if len(items) != batch.ExpectedCount {
				return ErrConflict
			}
			seenSource := map[string]bool{}
			for _, item := range items {
				if seenSource[item.SourceAssetID] {
					return fmt.Errorf("invalid duplicate identity across inventory batches")
				}
				seenSource[item.SourceAssetID] = true
			}
			state := "completed"
			last, err := time.Parse(time.RFC3339Nano, Str(connection, "inventory_observed_at"))
			if err == nil && !batch.ObservedAt.After(last) {
				state = "stale"
			} else if err = t.publishInventory(ctx, connection, snapshot, items); err != nil {
				return err
			}
			if t.sql != nil {
				_, err = t.sql.Exec(ctx, "UPDATE inventory_snapshots SET state=$3,completed_at=$4 WHERE workspace_id=$1 AND id=$2", ws, batch.SnapshotID, state, t.now)
				if err != nil {
					return err
				}
			} else {
				t.mem.InventorySnapshots[ws+":"+batch.SnapshotID]["state"] = state
				t.mem.InventorySnapshots[ws+":"+batch.SnapshotID]["completed_at"] = Stamp(t.now)
			}
			snapshot["state"] = state
		}
		disposition := "staged"
		if Str(snapshot, "state") == "completed" {
			disposition = "accepted"
		}
		if Str(snapshot, "state") == "stale" {
			disposition = "stale"
		}
		if duplicate {
			disposition = "duplicate"
		}
		result = Object{"snapshot_id": batch.SnapshotID, "batch_index": batch.BatchIndex, "disposition": disposition, "snapshot_state": snapshot["state"], "received_batches": len(batches), "expected_batches": inventoryBatchCount(batch.ExpectedCount)}
		return nil
	})
	return result, err
}
func (s *Server) ingestInventory(w http.ResponseWriter, r *http.Request, ws, connector string) {
	var batch InventoryBatch
	if err := decode(r, &batch); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	if err := validateInventory(batch); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	result, err := s.Store.AcceptInventory(r.Context(), ws, connector, batch)
	if errors.Is(err, errInventoryBudget) {
		problem(w, 413, "inventory_budget", "Inventory exceeds 25,000 source/retained records per connector or three unfinished snapshots. Narrow the commissioned scope or abandon an unfinished snapshot. No partial publication occurred.")
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_inventory", err.Error())
			return
		}
		if errors.Is(err, ErrIdempotency) {
			problem(w, 409, "inventory_conflict", "Snapshot or batch identity was reused with changed source content.")
		} else {
			failure(w, err)
		}
		return
	}
	respond(w, 202, result)
}

func (t *Tx) reviewInventory(ctx context.Context, candidate Object, p Principal, m Membership, action string, body Object) error {
	if action == "ignore-inventory" || action == "reopen-inventory" {
		if required(body, "reason") != nil {
			return fmt.Errorf("review reason is required")
		}
		if action == "ignore-inventory" {
			candidate["state"] = "ignored"
		} else {
			if Str(candidate, "asset_id") != "" {
				candidate["state"] = "matched"
			} else {
				candidate["state"] = "awaiting_review"
			}
		}
		candidate["review_reason"], candidate["reviewed_by"], candidate["reviewed_at"] = Str(body, "reason"), p.ID, Stamp(t.now)
		return nil
	}
	if Str(candidate, "asset_id") != "" || Str(candidate, "state") != "awaiting_review" || Str(candidate, "source_status") != "present" {
		return ErrConflict
	}
	connection, err := t.Get(ctx, "connectors", Str(candidate, "connector_id"))
	if err != nil {
		return err
	}
	if !visible(m, connection) || Str(connection, "site") != Str(candidate, "site") || Str(connection, "state") == "disabled" || Str(connection, "inventory_scope_hash") != Str(candidate, "scope_hash") {
		return ErrNotFound
	}
	if err = validateReviewedAsset(body); err != nil {
		return err
	}
	if _, err = t.Find(ctx, "assets", Object{"connector_id": Str(candidate, "connector_id"), "source_id": Str(candidate, "source_id")}); err == nil {
		return ErrConflict
	} else if err != ErrNotFound {
		return err
	}
	asset := NewObject(t.now, Object{"name": Str(body, "name"), "type": Str(body, "type"), "ip": Str(body, "ip"), "owner": Str(body, "owner"), "service": Str(body, "service"), "source_id": Str(candidate, "source_id"), "connector_id": Str(candidate, "connector_id"), "site": Str(candidate, "site"), "state": "unknown", "last_seen": "", "inventory_candidate_id": Str(candidate, "id"), "provenance": Object{"configured_by": p.ID, "configured_at": Stamp(t.now), "source_snapshot_id": Str(candidate, "snapshot_id"), "source_observed_at": Str(candidate, "observed_at"), "source_authority": "reviewed-local-inventory"}})
	if err = t.Put(ctx, "assets", asset, 0); err != nil {
		return err
	}
	candidate["asset_id"], candidate["state"], candidate["binding_status"] = Str(asset, "id"), "imported", "matched"
	candidate["configured_name"], candidate["configured_ip"], candidate["configured_type"], candidate["drift_fields"] = asset["name"], asset["ip"], asset["type"], inventoryDrift(asset, InventoryItem{Name: Str(candidate, "source_name"), IP: Str(candidate, "source_ip"), Type: Str(candidate, "source_type")})
	candidate["review_reason"], candidate["reviewed_by"], candidate["reviewed_at"] = Str(body, "reason"), p.ID, Stamp(t.now)
	if err = t.Audit(ctx, p.Name, "asset.inventory_imported", Str(asset, "id"), Object{"candidate_id": candidate["id"], "source_snapshot_id": candidate["snapshot_id"], "source_observed_at": candidate["observed_at"]}); err != nil {
		return err
	}
	return t.Change(ctx, "assets", Str(asset, "id"), Str(asset, "site"))
}

func (t *Tx) abandonInventory(ctx context.Context, connector string, p Principal, body Object) error {
	if required(body, "snapshot_id", "reason") != nil {
		return fmt.Errorf("snapshot_id and reason are required")
	}
	snapshot, err := t.inventorySnapshot(ctx, Str(body, "snapshot_id"))
	if err != nil {
		return err
	}
	if Str(snapshot, "connector_id") != connector || Str(snapshot, "state") != "collecting" {
		return ErrConflict
	}
	if t.sql != nil {
		_, err = t.sql.Exec(ctx, "UPDATE inventory_snapshots SET state='abandoned',completed_at=$3 WHERE workspace_id=$1 AND id=$2", t.WS, Str(snapshot, "id"), t.now)
		if err != nil {
			return err
		}
	} else {
		t.mem.InventorySnapshots[t.WS+":"+Str(snapshot, "id")]["state"] = "abandoned"
		t.mem.InventorySnapshots[t.WS+":"+Str(snapshot, "id")]["completed_at"] = Stamp(t.now)
	}
	return t.Audit(ctx, p.Name, "inventory.abandoned", Str(snapshot, "id"), Object{"reason": Str(body, "reason"), "connector_id": connector})
}

func (s *Server) connectorInventory(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		connector, err := t.Get(r.Context(), "connectors", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, connector) {
			return ErrNotFound
		}
		snapshots := []Object{}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT id,state,observed_at,expected_count,created_at FROM inventory_snapshots WHERE workspace_id=$1 AND connector_id=$2 ORDER BY created_at DESC,id LIMIT 20", m.ID, Str(connector, "id"))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, state, observed string
				var count int
				var created time.Time
				if err = rows.Scan(&id, &state, &observed, &count, &created); err != nil {
					return err
				}
				snapshots = append(snapshots, Object{"id": id, "state": state, "observed_at": observed, "expected_count": count, "created_at": Stamp(created)})
			}
			if err = rows.Err(); err != nil {
				return err
			}
		} else {
			for _, row := range t.mem.InventorySnapshots {
				if Str(row, "workspace_id") == m.ID && Str(row, "connector_id") == Str(connector, "id") {
					snapshots = append(snapshots, Clone(row))
				}
			}
			sort.Slice(snapshots, func(i, j int) bool {
				if Str(snapshots[i], "created_at") == Str(snapshots[j], "created_at") {
					return Str(snapshots[i], "id") < Str(snapshots[j], "id")
				}
				return Str(snapshots[i], "created_at") > Str(snapshots[j], "created_at")
			})
			if len(snapshots) > 20 {
				snapshots = snapshots[:20]
			}
		}
		result = Object{"connector_id": connector["id"], "scope_hash": connector["inventory_scope_hash"], "snapshots": snapshots, "as_of": Stamp(t.now)}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
