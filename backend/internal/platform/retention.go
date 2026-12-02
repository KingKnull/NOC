package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Retention control tables deliberately stay outside generic operational collections.
func retentionTable(table string) bool {
	return table == "retention_policies" || table == "retention_holds" || table == "retention_runs" || table == "retention_entries" || table == "deletion_ledger"
}
func (t *Tx) retentionGet(ctx context.Context, table, id string) (Object, error) {
	if !retentionTable(table) || !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM "+table+" WHERE workspace_id=$1 AND id=$2", t.WS, id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var out Object
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	if row := t.mem.Rows[t.WS][table][id]; row != nil {
		return Clone(row), nil
	}
	return nil, ErrNotFound
}
func (t *Tx) retentionPut(ctx context.Context, table string, row Object, expected int64) error {
	if table != "retention_policies" && table != "retention_holds" && table != "retention_runs" {
		return ErrNotFound
	}
	row["version"], row["updated_at"] = expected+1, Stamp(t.now)
	if t.sql != nil {
		if expected == 0 {
			_, err := t.sql.Exec(ctx, "INSERT INTO "+table+"(workspace_id,id,data,version) VALUES($1,$2,$3,1)", t.WS, Str(row, "id"), Marshal(row))
			return err
		}
		tag, err := t.sql.Exec(ctx, "UPDATE "+table+" SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", t.WS, Str(row, "id"), Marshal(row), expected)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return err
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	previous := t.mem.Rows[t.WS][table][Str(row, "id")]
	if (expected == 0 && previous != nil) || (expected > 0 && (previous == nil || Num(previous, "version") != expected)) {
		return ErrConflict
	}
	t.mem.Rows[t.WS][table][Str(row, "id")] = Clone(row)
	return nil
}
func (t *Tx) retentionRows(ctx context.Context, table string, limit int, before int64, cursor string) ([]Object, error) {
	if !retentionTable(table) {
		return nil, ErrNotFound
	}
	out := []Object{}
	if t.sql != nil {
		query := "SELECT data FROM " + table + " WHERE workspace_id=$1 AND ($3='' OR id<NULLIF($3,'')::uuid) ORDER BY id DESC LIMIT $2"
		args := []any{t.WS, limit, cursor}
		if table == "retention_entries" || table == "deletion_ledger" {
			query = "SELECT data FROM " + table + " WHERE workspace_id=$1 AND ($3=0 OR sequence<$3) ORDER BY sequence DESC LIMIT $2"
			args = []any{t.WS, limit, before}
		}
		rows, err := t.sql.Query(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, row := range t.mem.Rows[t.WS][table] {
		if before > 0 && Num(row, "sequence") >= before {
			continue
		}
		if cursor != "" && Str(row, "id") >= cursor {
			continue
		}
		out = append(out, Clone(row))
	}
	sort.Slice(out, func(i, j int) bool {
		if table == "retention_entries" || table == "deletion_ledger" {
			return Num(out[i], "sequence") > Num(out[j], "sequence")
		}
		return Str(out[i], "id") > Str(out[j], "id")
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (t *Tx) retentionAuthority(ctx context.Context, actor string, write bool) error {
	roles := []string{"admin", "auditor"}
	if write {
		roles = []string{"admin"}
	}
	if t.sql != nil {
		var authorized bool
		err := t.sql.QueryRow(ctx, "SELECT authorize_retention_control($1,$2,$3)", t.WS, actor, write).Scan(&authorized)
		if err != nil {
			return err
		}
		if !authorized {
			return ErrNotFound
		}
		return nil
	}
	if t.identity == nil {
		return ErrNotFound
	}
	t.identity.mu.Lock()
	defer t.identity.mu.Unlock()
	if !t.identity.Users[actor].Active {
		return ErrNotFound
	}
	for _, m := range t.identity.Memberships[actor] {
		if m.ID == t.WS && len(m.Sites) == 0 {
			for _, role := range roles {
				if m.Role == role {
					return nil
				}
			}
		}
	}
	return ErrNotFound
}
func (t *Tx) appendRetention(ctx context.Context, p Principal, action string, row Object) error {
	entry := Object{"id": ID(), "actor_id": p.ID, "actor": p.Name, "action": action, "resource_id": Str(row, "id"), "resource_version": Num(row, "version"), "recorded_at": Stamp(t.now), "state": Str(row, "state")}
	for _, key := range []string{"definition_hash", "manifest_hash", "target_kind", "target_id", "reason", "release_reason", "review_reason", "execution_reason", "ledger_id"} {
		if v, ok := row[key]; ok {
			entry[key] = v
		}
	}
	if t.sql != nil {
		var seq int64
		if err := t.sql.QueryRow(ctx, "SELECT coalesce(max(sequence),0)+1 FROM retention_entries WHERE workspace_id=$1", t.WS).Scan(&seq); err != nil {
			return err
		}
		entry["sequence"] = seq
		if _, err := t.sql.Exec(ctx, "INSERT INTO retention_entries(workspace_id,id,sequence,data) VALUES($1,$2,$3,$4)", t.WS, Str(entry, "id"), seq, Marshal(entry)); err != nil {
			return err
		}
	} else {
		rows, _ := t.retentionRows(ctx, "retention_entries", 1, 0, "")
		seq := int64(1)
		if len(rows) > 0 {
			seq = Num(rows[0], "sequence") + 1
		}
		entry["sequence"] = seq
		if t.mem.Rows[t.WS]["retention_entries"] == nil {
			t.mem.Rows[t.WS]["retention_entries"] = map[string]Object{}
		}
		t.mem.Rows[t.WS]["retention_entries"][Str(entry, "id")] = Clone(entry)
	}
	if err := t.Audit(ctx, p.Name, "retention."+action, Str(row, "id"), entry); err != nil {
		return err
	}
	return t.Change(ctx, "retention", Str(row, "id"), "")
}
func (t *Tx) currentRetentionPolicy(ctx context.Context) (Object, error) {
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT data FROM retention_policies WHERE workspace_id=$1 AND data->>'state'='approved'", t.WS).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var out Object
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	for _, row := range t.mem.Rows[t.WS]["retention_policies"] {
		if Str(row, "state") == "approved" {
			return Clone(row), nil
		}
	}
	return nil, nil
}
func objectRows(o Object, key string) []Object {
	var out []Object
	_ = json.Unmarshal(Marshal(o[key]), &out)
	return out
}
func (t *Tx) createRetentionPolicy(ctx context.Context, p Principal, body Object) (Object, error) {
	fields, err := cleanFields(body, "name", "reason", "data_owner_id", "effective_at", "inventory_payload_days", "monitoring_evidence_days", "operational_evidence_days", "audit_days", "backup_days")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "name", "reason", "data_owner_id", "effective_at", "inventory_payload_days", "monitoring_evidence_days", "operational_evidence_days", "audit_days", "backup_days"); err != nil {
		return nil, err
	}
	if len(Str(fields, "name")) > 256 || len(Str(fields, "reason")) > 4000 {
		return nil, fmt.Errorf("invalid policy name/reason length")
	}
	if err = t.retentionAuthority(ctx, Str(fields, "data_owner_id"), true); err != nil {
		return nil, err
	}
	if Str(fields, "data_owner_id") == p.ID {
		return nil, ErrSeparation
	}
	start, err := time.Parse(time.RFC3339Nano, Str(fields, "effective_at"))
	if err != nil || start.Before(t.now.Add(-time.Minute)) || start.After(t.now.Add(366*24*time.Hour)) {
		return nil, fmt.Errorf("invalid future policy effective time")
	}
	def := Object{"data_owner_id": Str(fields, "data_owner_id"), "effective_at": Stamp(start)}
	for _, key := range []string{"inventory_payload_days", "monitoring_evidence_days", "operational_evidence_days", "audit_days", "backup_days"} {
		days, err := strconv.Atoi(Str(fields, key))
		if err != nil || days < 1 || days > 3650 {
			return nil, fmt.Errorf("invalid retention tier; days must be 1–3650")
		}
		def[key] = days
	}
	if Num(def, "audit_days") < Num(def, "operational_evidence_days") || Num(def, "monitoring_evidence_days") < Num(def, "inventory_payload_days") {
		return nil, fmt.Errorf("invalid tiers; audit must cover operational evidence and monitoring must cover inventory payload retention")
	}
	current, err := t.currentRetentionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return NewObject(t.now, Object{"name": Str(fields, "name"), "reason": Str(fields, "reason"), "definition": def, "definition_hash": HashToken(string(Marshal(def))), "base_policy_id": Str(current, "id"), "requester_id": p.ID, "state": "draft"}), nil
}
func (t *Tx) placeRetentionHold(ctx context.Context, p Principal, body Object) (Object, error) {
	fields, err := cleanFields(body, "target_kind", "target_id", "case_ref", "reason")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "target_kind", "target_id", "case_ref", "reason"); err != nil {
		return nil, err
	}
	if len(Str(fields, "case_ref")) > 256 || len(Str(fields, "reason")) > 4000 {
		return nil, fmt.Errorf("invalid hold reference/reason length")
	}
	id, kind := Str(fields, "target_id"), Str(fields, "target_kind")
	switch kind {
	case "workspace":
		if id != t.WS {
			return nil, ErrNotFound
		}
	case "asset", "incident", "problem":
		table := map[string]string{"asset": "assets", "incident": "incidents", "problem": "problems"}[kind]
		if _, err = t.Get(ctx, table, id); err != nil {
			return nil, err
		}
	case "inventory_snapshot":
		if _, err = t.inventorySnapshot(ctx, id); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("invalid hold target kind")
	}
	fields["state"], fields["placed_by"], fields["placed_at"] = "active", p.ID, Stamp(t.now)
	return NewObject(t.now, fields), nil
}
func (t *Tx) snapshotProtected(ctx context.Context, id string) (bool, error) {
	if t.sql != nil {
		var protected bool
		err := t.sql.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM retention_holds WHERE workspace_id=$1 AND data->>'state'<>'released' AND (target_kind<>'inventory_snapshot' OR target_id=$2::uuid)) OR EXISTS(SELECT 1 FROM connectors WHERE workspace_id=$1 AND data->>'inventory_snapshot_id'=$2) OR EXISTS(SELECT 1 FROM inventory_candidates WHERE workspace_id=$1 AND data->>'snapshot_id'=$2) OR EXISTS(SELECT 1 FROM assets WHERE workspace_id=$1 AND (data->>'snapshot_id'=$2 OR data->>'inventory_snapshot_id'=$2))`, t.WS, id).Scan(&protected)
		return protected, err
	}
	for _, hold := range t.mem.Rows[t.WS]["retention_holds"] {
		if Str(hold, "state") != "released" && (Str(hold, "target_kind") != "inventory_snapshot" || Str(hold, "target_id") == id) {
			return true, nil
		}
	}
	for _, table := range []string{"connectors", "inventory_candidates", "assets"} {
		for _, row := range t.mem.Rows[t.WS][table] {
			if Str(row, "snapshot_id") == id || Str(row, "inventory_snapshot_id") == id {
				return true, nil
			}
		}
	}
	return false, nil
}
func (t *Tx) retentionBatches(ctx context.Context, id string) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT batch_index,payload_hash,jsonb_array_length(items) FROM inventory_batches WHERE workspace_id=$1 AND snapshot_id=$2 AND compacted_at IS NULL ORDER BY batch_index", t.WS, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var index, count int
			var hash string
			if err = rows.Scan(&index, &hash, &count); err != nil {
				return nil, err
			}
			out = append(out, Object{"batch_index": index, "payload_hash": hash, "item_count": count})
		}
		return out, rows.Err()
	}
	for index, row := range t.mem.InventoryBatches[t.WS+":"+id] {
		if Str(row, "compacted_at") == "" {
			var items []InventoryItem
			_ = json.Unmarshal(Marshal(row["items"]), &items)
			out = append(out, Object{"batch_index": index, "payload_hash": Str(row, "payload_hash"), "item_count": len(items)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return Num(out[i], "batch_index") < Num(out[j], "batch_index") })
	return out, nil
}
func (t *Tx) retentionFloor(ctx context.Context) error {
	ws, err := t.Workspace(ctx)
	if err != nil {
		return err
	}
	if floor := Str(ws, "retention_until"); floor != "" {
		at, err := time.Parse(time.RFC3339Nano, floor)
		if err != nil || t.now.Before(at) {
			return ErrConflict
		}
	}
	return nil
}
func (t *Tx) retentionPolicyUsable(ctx context.Context, policy Object) error {
	def := monitoringProfile(policy, "definition")
	at, err := time.Parse(time.RFC3339Nano, Str(def, "effective_at"))
	if err != nil || t.now.Before(at) || Str(policy, "state") != "approved" || Str(policy, "definition_hash") != HashToken(string(Marshal(def))) {
		return ErrConflict
	}
	return t.retentionAuthority(ctx, Str(def, "data_owner_id"), true)
}
func (t *Tx) createRetentionRun(ctx context.Context, p Principal, body Object) (Object, error) {
	fields, err := cleanFields(body, "snapshot_ids_json", "reason")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "snapshot_ids_json", "reason"); err != nil {
		return nil, err
	}
	if len(Str(fields, "reason")) > 4000 {
		return nil, fmt.Errorf("invalid cleanup reason length")
	}
	var ids []string
	decoder := json.NewDecoder(strings.NewReader(Str(fields, "snapshot_ids_json")))
	if err = decoder.Decode(&ids); err != nil {
		return nil, fmt.Errorf("invalid snapshot ID array")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid trailing snapshot JSON")
	}
	if len(ids) < 1 || len(ids) > 10 {
		return nil, fmt.Errorf("invalid cleanup size; select 1–10 snapshots")
	}
	sort.Strings(ids)
	for i, id := range ids {
		if !validID.MatchString(id) || (i > 0 && ids[i-1] == id) {
			return nil, fmt.Errorf("invalid or duplicate snapshot ID")
		}
	}
	policy, err := t.currentRetentionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	if err = t.retentionPolicyUsable(ctx, policy); err != nil {
		return nil, err
	}
	if err = t.retentionFloor(ctx); err != nil {
		return nil, err
	}
	cutoff := t.now.Add(-time.Duration(Num(monitoringProfile(policy, "definition"), "inventory_payload_days")) * 24 * time.Hour)
	snapshots := []Object{}
	total := 0
	count := 0
	for _, id := range ids {
		snapshot, err := t.inventorySnapshot(ctx, id)
		if err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, Str(snapshot, "completed_at"))
		if err != nil || at.After(cutoff) || Str(snapshot, "state") == "collecting" {
			return nil, ErrConflict
		}
		protected, err := t.snapshotProtected(ctx, id)
		if err != nil {
			return nil, err
		}
		if protected {
			return nil, ErrConflict
		}
		batches, err := t.retentionBatches(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(batches) == 0 {
			return nil, ErrConflict
		}
		total += len(batches)
		if total > 1000 {
			return nil, fmt.Errorf("invalid cleanup size; at most 1000 batches")
		}
		for _, b := range batches {
			count += int(Num(b, "item_count"))
		}
		snapshots = append(snapshots, Object{"snapshot_id": id, "connector_id": Str(snapshot, "connector_id"), "state": Str(snapshot, "state"), "completed_at": Str(snapshot, "completed_at"), "batches": batches})
	}
	manifest := Object{"operation": "inventory_payload_compaction", "policy_id": Str(policy, "id"), "policy_version": Num(policy, "version"), "policy_definition_hash": Str(policy, "definition_hash"), "created_at": Stamp(t.now), "expires_at": Stamp(t.now.Add(30 * time.Minute)), "cutoff": Stamp(cutoff), "snapshots": snapshots, "batch_count": total, "item_count": count}
	return NewObject(t.now, Object{"state": "draft", "reason": Str(fields, "reason"), "requester_id": p.ID, "policy_id": Str(policy, "id"), "policy_version": Num(policy, "version"), "manifest": manifest, "manifest_hash": HashToken(string(Marshal(manifest)))}), nil
}
func (t *Tx) validateRetentionRun(ctx context.Context, row Object) error {
	manifest := monitoringProfile(row, "manifest")
	expires, err := time.Parse(time.RFC3339Nano, Str(manifest, "expires_at"))
	created, createdErr := time.Parse(time.RFC3339Nano, Str(manifest, "created_at"))
	cutoff, cutErr := time.Parse(time.RFC3339Nano, Str(manifest, "cutoff"))
	if err != nil || createdErr != nil || cutErr != nil || !t.now.Before(expires) || created.After(t.now) || Str(row, "manifest_hash") != HashToken(string(Marshal(manifest))) {
		return ErrConflict
	}
	policy, err := t.currentRetentionPolicy(ctx)
	if err != nil {
		return err
	}
	if Str(policy, "id") != Str(row, "policy_id") || Num(policy, "version") != Num(row, "policy_version") {
		return ErrConflict
	}
	if err = t.retentionPolicyUsable(ctx, policy); err != nil {
		return err
	}
	if err = t.retentionFloor(ctx); err != nil {
		return err
	}
	if err = t.retentionAuthority(ctx, Str(row, "requester_id"), true); err != nil {
		return err
	}
	for _, entry := range objectRows(manifest, "snapshots") {
		id := Str(entry, "snapshot_id")
		snapshot, err := t.inventorySnapshot(ctx, id)
		if err != nil {
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, Str(snapshot, "completed_at"))
		if err != nil || at.After(cutoff) || Str(snapshot, "state") == "collecting" || Str(snapshot, "state") != Str(entry, "state") {
			return ErrConflict
		}
		protected, err := t.snapshotProtected(ctx, id)
		if err != nil {
			return err
		}
		if protected {
			return ErrConflict
		}
		batches, err := t.retentionBatches(ctx, id)
		if err != nil {
			return err
		}
		if string(Marshal(batches)) != string(Marshal(entry["batches"])) {
			return ErrConflict
		}
	}
	return nil
}
func (t *Tx) executeRetentionRun(ctx context.Context, p Principal, row Object, reason string) (Object, error) {
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return nil, fmt.Errorf("invalid execution reason")
	}
	if Str(row, "state") != "approved" || Str(row, "approved_hash") != Str(row, "manifest_hash") {
		return nil, ErrConflict
	}
	if Str(row, "approved_by") != p.ID || Str(row, "requester_id") == p.ID {
		return nil, ErrSeparation
	}
	if err := t.validateRetentionRun(ctx, row); err != nil {
		return nil, err
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT execute_inventory_retention($1,$2,$3,$4,$5)", t.WS, p.ID, Str(row, "id"), Num(row, "version"), reason).Scan(&raw)
		if err != nil {
			return nil, lifecycleError(err)
		}
		var result Object
		err = json.Unmarshal(raw, &result)
		return result, err
	}
	manifest := monitoringProfile(row, "manifest")
	for _, snapshot := range objectRows(manifest, "snapshots") {
		for _, batch := range objectRows(snapshot, "batches") {
			stored := t.mem.InventoryBatches[t.WS+":"+Str(snapshot, "snapshot_id")][int(Num(batch, "batch_index"))]
			stored["original_item_count"], stored["items"], stored["compacted_at"], stored["cleanup_run_id"] = Num(batch, "item_count"), []InventoryItem{}, Stamp(t.now), Str(row, "id")
		}
	}
	previous := ""
	seq := int64(1)
	rows, _ := t.retentionRows(ctx, "deletion_ledger", 1, 0, "")
	if len(rows) > 0 {
		seq = Num(rows[0], "sequence") + 1
		previous = Str(rows[0], "ledger_hash")
	}
	hash := HashToken(fmt.Sprintf("%d:%s:%s:%s:%s:%s", seq, t.WS, Str(row, "id"), Str(row, "manifest_hash"), p.ID, previous))
	ledger := Object{"id": ID(), "sequence": seq, "run_id": Str(row, "id"), "manifest_hash": Str(row, "manifest_hash"), "executed_by": p.ID, "executed_at": Stamp(t.now), "batch_count": Num(manifest, "batch_count"), "item_count": Num(manifest, "item_count"), "previous_hash": previous, "ledger_hash": hash, "operation": "inventory_payload_compaction", "execution_reason": reason}
	if t.mem.Rows[t.WS]["deletion_ledger"] == nil {
		t.mem.Rows[t.WS]["deletion_ledger"] = map[string]Object{}
	}
	t.mem.Rows[t.WS]["deletion_ledger"][Str(ledger, "id")] = Clone(ledger)
	row["state"], row["executed_at"], row["ledger_id"], row["execution_reason"] = "executed", Stamp(t.now), Str(ledger, "id"), reason
	err := t.retentionPut(ctx, "retention_runs", row, Num(row, "version"))
	return row, err
}
func (t *Tx) retentionAction(ctx context.Context, p Principal, table string, row, body Object, action string) (Object, error) {
	if _, err := cleanFields(body, "reason", "review_hash"); err != nil {
		return nil, err
	}
	if len(Str(body, "reason")) > 4000 {
		return nil, fmt.Errorf("invalid review reason length")
	}
	if err := required(body, "reason"); err != nil {
		return nil, err
	}
	switch table {
	case "retention_policies":
		switch action {
		case "approve":
			if Str(row, "state") != "draft" {
				return nil, ErrConflict
			}
			def := monitoringProfile(row, "definition")
			if Str(row, "requester_id") == p.ID || Str(def, "data_owner_id") != p.ID {
				return nil, ErrSeparation
			}
			if Str(body, "review_hash") != Str(row, "definition_hash") || Str(row, "definition_hash") != HashToken(string(Marshal(def))) {
				return nil, ErrConflict
			}
			if err := t.retentionAuthority(ctx, Str(row, "requester_id"), true); err != nil {
				return nil, err
			}
			current, err := t.currentRetentionPolicy(ctx)
			if err != nil {
				return nil, err
			}
			if Str(current, "id") != Str(row, "base_policy_id") {
				return nil, ErrConflict
			}
			if current != nil {
				current["state"] = "superseded"
				if err = t.retentionPut(ctx, table, current, Num(current, "version")); err != nil {
					return nil, err
				}
				if err = t.appendRetention(ctx, p, "policy.superseded", current); err != nil {
					return nil, err
				}
			}
			row["state"], row["approved_by"], row["approved_at"] = "approved", p.ID, Stamp(t.now)
		case "withdraw":
			if Str(row, "state") != "draft" {
				return nil, ErrConflict
			}
			row["state"] = "withdrawn"
		default:
			return nil, ErrNotFound
		}
	case "retention_holds":
		switch action {
		case "request-release":
			if Str(row, "state") != "active" {
				return nil, ErrConflict
			}
			row["state"], row["release_reason"], row["release_requested_by"], row["release_requested_at"] = "release_requested", Str(body, "reason"), p.ID, Stamp(t.now)
			row["release_hash"] = HashToken(string(Marshal(Object{"hold_id": Str(row, "id"), "target_kind": Str(row, "target_kind"), "target_id": Str(row, "target_id"), "release_reason": Str(body, "reason"), "requester_id": p.ID})))
		case "release":
			if Str(row, "state") != "release_requested" || Str(body, "review_hash") != Str(row, "release_hash") {
				return nil, ErrConflict
			}
			if Str(row, "release_requested_by") == p.ID {
				return nil, ErrSeparation
			}
			if err := t.retentionAuthority(ctx, Str(row, "release_requested_by"), true); err != nil {
				return nil, err
			}
			row["state"], row["released_by"], row["released_at"] = "released", p.ID, Stamp(t.now)
		case "cancel-release":
			if Str(row, "state") != "release_requested" {
				return nil, ErrConflict
			}
			row["state"] = "active"
			delete(row, "release_hash")
		default:
			return nil, ErrNotFound
		}
	case "retention_runs":
		switch action {
		case "approve":
			if Str(row, "state") != "draft" || Str(body, "review_hash") != Str(row, "manifest_hash") {
				return nil, ErrConflict
			}
			if Str(row, "requester_id") == p.ID {
				return nil, ErrSeparation
			}
			if err := t.validateRetentionRun(ctx, row); err != nil {
				return nil, err
			}
			row["state"], row["approved_by"], row["approved_hash"], row["approved_at"] = "approved", p.ID, Str(row, "manifest_hash"), Stamp(t.now)
		case "execute":
			return t.executeRetentionRun(ctx, p, row, Str(body, "reason"))
		case "cancel":
			if Str(row, "state") != "draft" && Str(row, "state") != "approved" {
				return nil, ErrConflict
			}
			row["state"] = "cancelled"
		default:
			return nil, ErrNotFound
		}
	default:
		return nil, ErrNotFound
	}
	row["review_reason"] = Str(body, "reason")
	err := t.retentionPut(ctx, table, row, Num(row, "version"))
	return row, err
}

var retentionSections = map[string]string{"policies": "retention_policies", "holds": "retention_holds", "runs": "retention_runs", "history": "retention_entries", "ledger": "deletion_ledger"}

func (s *Server) retentionScope(w http.ResponseWriter, r *http.Request, write bool) (Principal, Membership, bool) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return p, Membership{}, false
	}
	m, ok := administrativeMembership(p, r.PathValue("ws"))
	if !ok {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return p, m, false
	}
	if len(m.Sites) > 0 || (m.Role != "admin" && (write || m.Role != "auditor")) {
		problem(w, 403, "forbidden", "Whole-workspace administration or audit access is required.")
		return p, m, false
	}
	if write && !s.csrf(w, r, p) {
		return p, m, false
	}
	// Dedicated control-plane access only. The transaction independently checks current enrollment.
	*r = *r.WithContext(context.WithValue(r.Context(), workspaceAccessKey{}, workspaceAccess{Membership: m, ReadOnly: true}))
	return p, m, true
}
func (s *Server) retentionMutation(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.retentionScope(w, r, true)
	if !ok {
		return
	}
	table := retentionSections[r.PathValue("section")]
	if table != "retention_policies" && table != "retention_holds" && table != "retention_runs" {
		problem(w, 404, "not_found", "The retention control is unavailable.")
		return
	}
	var body Object
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	expected := int64(0)
	id := r.PathValue("id")
	if id != "" {
		var err error
		expected, err = strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
		if err != nil || expected < 1 {
			problem(w, 428, "version_required", "Supply the current control version.")
			return
		}
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		problem(w, 400, "invalid_request", "Idempotency key is too long.")
		return
	}
	hash := HashToken(string(Marshal(body)) + r.Header.Get("If-Match"))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.retentionAuthority(r.Context(), p.ID, true); err != nil {
			return err
		}
		var row Object
		var err error
		if id != "" {
			row, err = t.retentionGet(r.Context(), table, id)
			if err != nil {
				return err
			}
			if r.PathValue("action") == "execute" && Str(row, "approved_by") != p.ID {
				return ErrSeparation
			}
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result = cached
			return nil
		}
		if id != "" {
			if Num(row, "version") != expected {
				return ErrConflict
			}
			result, err = t.retentionAction(r.Context(), p, table, row, body, r.PathValue("action"))
		} else {
			switch table {
			case "retention_policies":
				result, err = t.createRetentionPolicy(r.Context(), p, body)
			case "retention_holds":
				result, err = t.placeRetentionHold(r.Context(), p, body)
			case "retention_runs":
				result, err = t.createRetentionRun(r.Context(), p, body)
			}
			if err == nil {
				err = t.retentionPut(r.Context(), table, result, 0)
			}
		}
		if err != nil {
			return err
		}
		action := r.PathValue("section") + "." + r.PathValue("action")
		if id == "" {
			action = r.PathValue("section") + ".created"
		}
		if err = t.appendRetention(r.Context(), p, action, result); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if err == ErrNotFound || err == ErrConflict || err == ErrSeparation || err == ErrIdempotency {
			failure(w, err)
		} else {
			problem(w, 400, "invalid_request", err.Error())
		}
		return
	}
	respond(w, 200, result)
}
func (s *Server) retentionRead(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.retentionScope(w, r, false)
	if !ok {
		return
	}
	section := r.URL.Query().Get("section")
	if section == "" {
		section = "status"
	}
	table := retentionSections[section]
	if table == "" && section != "status" && section != "inventory" && section != "administrators" {
		problem(w, 400, "invalid_request", "Unknown retention section.")
		return
	}
	limit := 25
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			problem(w, 400, "invalid_request", "Limit must be 1–100.")
			return
		}
	}
	cursor := r.URL.Query().Get("cursor")
	before := int64(0)
	if cursor != "" {
		if section == "history" || section == "ledger" {
			before, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || before < 1 {
				problem(w, 400, "invalid_request", "Invalid sequence cursor.")
				return
			}
			cursor = ""
		} else if !validID.MatchString(cursor) {
			problem(w, 400, "invalid_request", "Invalid UUID cursor.")
			return
		}
	}
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if err := t.retentionAuthority(r.Context(), p.ID, false); err != nil {
			return err
		}
		if section == "status" {
			ws, err := t.Workspace(r.Context())
			if err != nil {
				return err
			}
			policy, err := t.currentRetentionPolicy(r.Context())
			if err != nil {
				return err
			}
			result = Object{"workspace_state": Str(ws, "state"), "retention_until": Str(ws, "retention_until"), "policy": policy, "as_of": Stamp(t.now), "enforced_cleanup": "inventory_payload_compaction", "telemetry_retention": s.telemetryRetentionState(), "other_evidence": "retained", "workspace_removal": "unimplemented", "restore_ledger_reapplication": "isolated_checkpoint_workflow", "recovery_release": "unimplemented"}
			return nil
		}
		var rows []Object
		var err error
		if section == "administrators" {
			rows, err = t.retentionAdministrators(r.Context(), limit+1, cursor)
		} else if section == "inventory" {
			rows, err = t.retentionInventory(r.Context(), limit+1, cursor)
		} else {
			rows, err = t.retentionRows(r.Context(), table, limit+1, before, cursor)
		}
		if err != nil {
			return err
		}
		result = Object{"items": rows, "as_of": Stamp(t.now)}
		if len(rows) > limit {
			rows = rows[:limit]
			result["items"] = rows
			if section == "history" || section == "ledger" {
				result["next_cursor"] = fmt.Sprint(Num(rows[len(rows)-1], "sequence"))
			} else {
				result["next_cursor"] = Str(rows[len(rows)-1], "id")
			}
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
func (t *Tx) retentionInventory(ctx context.Context, limit int, cursor string) ([]Object, error) {
	rows := []Object{}
	if t.sql != nil {
		q, err := t.sql.Query(ctx, `SELECT id,state,completed_at FROM inventory_snapshots s WHERE workspace_id=$1 AND state<>'collecting' AND ($3='' OR id<NULLIF($3,'')::uuid) AND EXISTS(SELECT 1 FROM inventory_batches b WHERE b.workspace_id=s.workspace_id AND b.snapshot_id=s.id AND b.compacted_at IS NULL) ORDER BY id DESC LIMIT $2`, t.WS, limit, cursor)
		if err != nil {
			return nil, err
		}
		for q.Next() {
			var id, state string
			var completed *time.Time
			if err = q.Scan(&id, &state, &completed); err != nil {
				q.Close()
				return nil, err
			}
			o := Object{"id": id, "state": state}
			if completed != nil {
				o["completed_at"] = Stamp(*completed)
			}
			rows = append(rows, o)
		}
		err = q.Err()
		q.Close()
		if err != nil {
			return nil, err
		}
	} else {
		for key, snapshot := range t.mem.InventorySnapshots {
			if !strings.HasPrefix(key, t.WS+":") || Str(snapshot, "state") == "collecting" || (cursor != "" && Str(snapshot, "id") >= cursor) {
				continue
			}
			batches, _ := t.retentionBatches(ctx, Str(snapshot, "id"))
			if len(batches) > 0 {
				rows = append(rows, Object{"id": Str(snapshot, "id"), "state": Str(snapshot, "state"), "completed_at": Str(snapshot, "completed_at")})
			}
		}
		sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") > Str(rows[j], "id") })
		if len(rows) > limit {
			rows = rows[:limit]
		}
	}
	policy, err := t.currentRetentionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	usable := t.retentionPolicyUsable(ctx, policy) == nil
	floorClear := t.retentionFloor(ctx) == nil
	cutoff := t.now.Add(-time.Duration(Num(monitoringProfile(policy, "definition"), "inventory_payload_days")) * 24 * time.Hour)
	for _, row := range rows {
		protected, err := t.snapshotProtected(ctx, Str(row, "id"))
		if err != nil {
			return nil, err
		}
		completed, err := time.Parse(time.RFC3339Nano, Str(row, "completed_at"))
		row["eligible"] = usable && floorClear && !protected && err == nil && !completed.After(cutoff)
		row["protected"] = protected
		row["policy_usable"], row["archive_floor_clear"] = usable, floorClear
	}
	return rows, nil
}

func (t *Tx) retentionAdministrators(ctx context.Context, limit int, cursor string) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, "SELECT u.id,u.name FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 AND u.active AND m.active AND m.role='admin' AND m.sites='[]'::jsonb AND ($3='' OR u.id<NULLIF($3,'')::uuid) ORDER BY u.id DESC LIMIT $2", t.WS, limit, cursor)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			if err = rows.Scan(&id, &name); err != nil {
				return nil, err
			}
			out = append(out, Object{"id": id, "name": name})
		}
		return out, rows.Err()
	}
	t.identity.mu.Lock()
	defer t.identity.mu.Unlock()
	for id, u := range t.identity.Users {
		if !u.Active || (cursor != "" && id >= cursor) {
			continue
		}
		for _, m := range t.identity.Memberships[id] {
			if m.ID == t.WS && m.Role == "admin" && len(m.Sites) == 0 {
				out = append(out, Object{"id": id, "name": u.Name})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") > Str(out[j], "id") })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
