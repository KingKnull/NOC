package recovery

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Explicit SQL fixtures exercise archive/history integrity, not usable endpoint
// credentials, authenticated issuance, or restoration of external originals.
type nativeBackupHistory struct {
	workspace, agent, source, asset, enrollment, producer, event string
	oldFingerprint, currentFingerprint, pendingFingerprint       string
	observed, retirement                                         time.Time
	rows                                                         map[string]string
}

func seedNativeBackupHistory(t *testing.T, ctx context.Context, conn *pgx.Conn, workspace string) nativeBackupHistory {
	t.Helper()
	n := nativeBackupHistory{workspace: workspace, agent: "50000000-0000-4000-8000-000000000001", source: "50000000-0000-4000-8000-000000000002", asset: "50000000-0000-4000-8000-000000000003", enrollment: "50000000-0000-4000-8000-000000000004", producer: "50000000-0000-4000-8000-000000000005", event: "50000000-0000-4000-8000-000000000006", oldFingerprint: strings.Repeat("1", 64), currentFingerprint: strings.Repeat("2", 64), pendingFingerprint: strings.Repeat("3", 64), rows: map[string]string{}}
	now := time.Now().UTC().Truncate(time.Second)
	n.observed, n.retirement = now.Add(-3*time.Hour), now.Add(-time.Hour)
	stamp := func(at time.Time) string { return at.Format(time.RFC3339Nano) }
	author := "50000000-0000-4000-8000-000000000007"
	configuration := "50000000-0000-4000-8000-000000000008"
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
	exec("INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'native-backup-fixture','Explicit native backup fixture','local','native-backup-fixture')", author)
	exec("INSERT INTO memberships(workspace_id,user_id,role) VALUES($1,$2,'engineer')", workspace, author)
	row := func(table, id string, fields map[string]any) {
		t.Helper()
		fields["id"], fields["workspace_id"], fields["version"], fields["site"] = id, workspace, 1, "Explicit native backup fixture"
		if _, exists := fields["created_at"]; !exists {
			fields["created_at"] = stamp(now.Add(-24 * time.Hour))
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO "+pgx.Identifier{table}.Sanitize()+"(workspace_id,id,data,version) VALUES($1,$2,$3::jsonb,1)", workspace, id, string(raw))
	}
	row("connectors", n.source, map[string]any{"name": "Native backup fixture", "kind": "native_sentinel", "state": "active", "asset_id": n.asset, "sentinel_agent_id": n.agent})
	row("assets", n.asset, map[string]any{"name": "Native backup fixture", "connector_id": n.source, "source_id": "fixture:native-backup", "type": "server", "state": "unknown"})
	yaml := "schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n"
	row("sentinel_enrollments", n.enrollment, map[string]any{"asset_id": n.asset, "hostname": "native-backup-fixture", "proposed_by": author, "configuration_yaml": yaml, "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "state": "proposed"})
	pem := "Explicit SQL backup fixture; not a usable certificate"
	row("sentinel_agents", n.agent, map[string]any{"asset_id": n.asset, "source_id": n.source, "hostname": "native-backup-fixture", "enrollment_id": n.enrollment, "state": "active", "source_state": "active", "certificate_generation": "1", "certificate_sha256": n.oldFingerprint, "certificate_not_before": stamp(now.Add(-24*time.Hour - time.Minute)), "certificate_expires_at": stamp(now.Add(28 * 24 * time.Hour)), "_certificate_pem": pem, "_csr_sha256": strings.Repeat("b", 64), "desired_config_revision": "1", "desired_config_sha256": strings.Repeat("a", 64), "applied_config_revision": "", "applied_config_sha256": "", "producer_id": n.producer})
	row("sentinel_certificates", n.agent, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "generation": "1", "state": "active", "certificate_sha256": n.oldFingerprint, "previous_sha256": "", "certificate_not_before": stamp(now.Add(-24*time.Hour - time.Minute)), "certificate_expires_at": stamp(now.Add(28 * 24 * time.Hour)), "_certificate_pem": pem, "_csr_sha256": strings.Repeat("b", 64), "activated_at": stamp(now.Add(-24 * time.Hour))})
	row("sentinel_configurations", configuration, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "revision": "1", "sha256": strings.Repeat("a", 64), "configuration_yaml": yaml, "state": "proposed", "proposed_by": author})
	row("sentinel_certificates", "50000000-0000-4000-8000-000000000009", map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "generation": "2", "state": "pending", "certificate_sha256": n.currentFingerprint, "previous_sha256": n.oldFingerprint, "certificate_not_before": stamp(now.Add(-2 * time.Hour)), "certificate_expires_at": stamp(now.Add(29 * 24 * time.Hour)), "_certificate_pem": pem + " generation 2", "_csr_sha256": strings.Repeat("c", 64), "created_at": stamp(now.Add(-2 * time.Hour))})
	activateNativeBackupCertificate(t, ctx, tx, n, 2, n.retirement)
	row("sentinel_certificates", "50000000-0000-4000-8000-00000000000a", map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "generation": "3", "state": "pending", "certificate_sha256": n.pendingFingerprint, "previous_sha256": n.currentFingerprint, "certificate_not_before": stamp(now.Add(-time.Minute)), "certificate_expires_at": stamp(now.Add(29 * 24 * time.Hour)), "_certificate_pem": pem + " generation 3", "_csr_sha256": strings.Repeat("d", 64), "created_at": stamp(now)})
	row("sentinel_samples", n.event, map[string]any{"receipt_id": n.event, "agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "producer_id": n.producer, "sequence": "9007199254740993", "certificate_sha256": n.oldFingerprint, "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "collector": "system", "sha256": strings.Repeat("e", 64), "journal_key": strings.Repeat("f", 64), "received_at": stamp(now), "observed_at": stamp(n.observed), "measurements": 1, "state": "accepted", "projection_offset": 0, "projection_attempts": 0, "generation": 0})
	// Schema029 database metadata only: explicitly unusable original references.
	// These rows cannot certify actual software packages or key/journal recovery.
	typed := "50000000-0000-4000-8000-00000000000b"
	reviewer := "50000000-0000-4000-8000-00000000000c"
	approver := "50000000-0000-4000-8000-00000000000d"
	exec("INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,'Typed backup fixture reviewer','local',$2)", reviewer, reviewer)
	exec("INSERT INTO memberships(workspace_id,user_id,role) VALUES($1,$2,'lead')", workspace, reviewer)
	row("sentinel_records", typed, map[string]any{"receipt_id": typed, "agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "producer_id": n.producer, "sequence": "9007199254740993", "format": "aether/sentinel-record/v1", "category": "software_inventory", "stream": "events", "certificate_sha256": n.oldFingerprint, "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "sha256": strings.Repeat("e", 64), "journal_key": strings.Repeat("f", 64), "received_at": stamp(now), "observed_at": stamp(n.observed), "state": "accepted"})
	row("sentinel_software_snapshots", typed, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "sha256": strings.Repeat("e", 64), "observed_at": stamp(n.observed), "received_at": stamp(now), "manager": "dpkg", "source_generation": strings.Repeat("8", 64), "scope_sha256": strings.Repeat("9", 64), "collection_state": "complete", "package_count": 2, "state": "pending", "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "configuration_proposed_by": author, "configuration_approved_by": approver})
	exec(`UPDATE sentinel_software_snapshots SET version=2,data=data||jsonb_build_object('version',2,'state','published','reviewed_by',$3::text,'reviewed_at',$4::text,'review_reason','Explicit SQL archive fixture only','basis_snapshot_id','') WHERE workspace_id=$1 AND id=$2`, workspace, typed, reviewer, stamp(now))
	row("sentinel_software_publications", n.agent, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "snapshot_id": typed, "observed_at": stamp(n.observed), "scope_sha256": strings.Repeat("9", 64), "reviewed_by": reviewer, "reviewed_at": stamp(now)})
	// Schema030 SQL metadata only; unusable FIM original/key references remain
	// explicit fixtures and cannot qualify actual endpoint/original restoration.
	fim := "50000000-0000-4000-8000-00000000000e"
	row("sentinel_records", fim, map[string]any{"receipt_id": fim, "agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "producer_id": n.producer, "sequence": "9007199254740994", "format": "aether/sentinel-record/v1", "category": "file_integrity", "stream": "events", "certificate_sha256": n.oldFingerprint, "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "sha256": strings.Repeat("2", 64), "journal_key": strings.Repeat("3", 64), "received_at": stamp(now), "observed_at": stamp(n.observed), "state": "accepted"})
	row("sentinel_fim_snapshots", fim, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "sha256": strings.Repeat("2", 64), "observed_at": stamp(n.observed), "received_at": stamp(now), "hash_algorithm": "sha256", "source_generation": strings.Repeat("4", 64), "policy_sha256": strings.Repeat("5", 64), "collection_state": "complete", "file_count": 2, "state": "pending", "config_revision": "1", "config_sha256": strings.Repeat("a", 64), "configuration_proposed_by": author, "configuration_approved_by": approver})
	exec(`UPDATE sentinel_fim_snapshots SET version=2,data=data||jsonb_build_object('version',2,'state','baselined','reviewed_by',$3::text,'reviewed_at',$4::text,'review_reason','Explicit SQL FIM archive fixture only','basis_snapshot_id','') WHERE workspace_id=$1 AND id=$2`, workspace, fim, reviewer, stamp(now))
	row("sentinel_fim_baselines", n.agent, map[string]any{"agent_id": n.agent, "asset_id": n.asset, "source_id": n.source, "snapshot_id": fim, "observed_at": stamp(n.observed), "policy_sha256": strings.Repeat("5", 64), "reviewed_by": reviewer, "reviewed_at": stamp(now)})

	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sentinel_agents", "sentinel_enrollments", "sentinel_configurations", "sentinel_certificates", "sentinel_samples", "sentinel_records", "sentinel_software_snapshots", "sentinel_software_publications", "sentinel_fim_snapshots", "sentinel_fim_baselines"} {
		var raw string
		if err = conn.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(t) ORDER BY id)::text FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE workspace_id=$1", workspace).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		n.rows[table] = raw
	}
	return n
}

func activateNativeBackupCertificate(t *testing.T, ctx context.Context, tx pgx.Tx, n nativeBackupHistory, generation int, at time.Time) {
	t.Helper()
	// The real deferred SQL selection fences require all three updates together.
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE sentinel_certificates SET version=version+1,data=data||jsonb_build_object('version',version+1,'state','active','activated_at',$4::text) WHERE workspace_id=$1 AND agent_id=$2 AND generation=$3`, []any{n.workspace, n.agent, generation, at.Format(time.RFC3339Nano)}},
		{`UPDATE sentinel_certificates SET version=version+1,data=data||jsonb_build_object('version',version+1,'state','retired','retired_at',$4::text) WHERE workspace_id=$1 AND agent_id=$2 AND generation=$3`, []any{n.workspace, n.agent, generation - 1, at.Format(time.RFC3339Nano)}},
		{`UPDATE sentinel_agents a SET version=a.version+1,data=a.data||(SELECT c.data-ARRAY['id','workspace_id','version','agent_id','generation','state','previous_sha256','created_at','activated_at'] FROM sentinel_certificates c WHERE c.workspace_id=$1 AND c.agent_id=$2 AND c.generation=$3)||jsonb_build_object('version',a.version+1,'certificate_generation',$3::integer::text) WHERE a.workspace_id=$1 AND a.id=$2`, []any{n.workspace, n.agent, generation}},
	} {
		if tag, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil || tag.RowsAffected() != 1 {
			t.Fatal("native fixture activation did not update exactly one row", err)
		}
	}
}

func (n nativeBackupHistory) checkRestored(t *testing.T, ctx context.Context, conn *pgx.Conn) {
	t.Helper()
	if _, err := conn.Exec(ctx, "SELECT set_config('app.workspace_id',$1,false)", n.workspace); err != nil {
		t.Fatal(err)
	}
	for table, expected := range n.rows {
		var raw string
		if err := conn.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(t) ORDER BY id)::text FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE workspace_id=$1", n.workspace).Scan(&raw); err != nil || raw != expected {
			t.Fatalf("restored native %s changed original metadata or generated fields: %v", table, err)
		}
	}
	for _, capture := range []struct {
		fingerprint string
		at          time.Time
		allowed     bool
	}{{n.oldFingerprint, n.observed, true}, {n.oldFingerprint, n.retirement.Add(time.Second), false}, {n.currentFingerprint, n.retirement, true}, {n.pendingFingerprint, time.Now(), false}} {
		var allowed bool
		if err := conn.QueryRow(ctx, "SELECT sentinel_capture_authorized($1,$2,$3,$4)", n.workspace, n.agent, capture.fingerprint, capture.at).Scan(&allowed); err != nil || allowed != capture.allowed {
			t.Fatal("restored native capture-history admission differs", err)
		}
	}
}

func (n nativeBackupHistory) checkFencesAndAdvance(t *testing.T, ctx context.Context, conn *pgx.Conn, dsn string, backup VerifiedBackup) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE sentinel_certificates SET version=version+1,data=data||jsonb_build_object('version',version+1,'_csr_sha256',repeat('9',64)) WHERE workspace_id=$1 AND agent_id=$2 AND generation=1`,
		`DELETE FROM sentinel_certificates WHERE workspace_id=$1 AND agent_id=$2 AND generation=1`,
		`UPDATE sentinel_samples SET version=version+1,data=data||jsonb_build_object('version',version+1,'sha256',repeat('9',64)) WHERE workspace_id=$1 AND agent_id=$2`,
		`UPDATE sentinel_records SET data=data||jsonb_build_object('sha256',repeat('9',64)) WHERE workspace_id=$1 AND agent_id=$2`,
		`DELETE FROM sentinel_records WHERE workspace_id=$1 AND agent_id=$2`,
		`UPDATE sentinel_software_snapshots SET version=version+1,data=data||jsonb_build_object('version',version+1,'review_reason','Changed archived review') WHERE workspace_id=$1 AND agent_id=$2`,
		`UPDATE sentinel_fim_snapshots SET version=version+1,data=data||jsonb_build_object('version',version+1,'review_reason','Changed archived review') WHERE workspace_id=$1 AND agent_id=$2`,
		`DELETE FROM sentinel_fim_snapshots WHERE workspace_id=$1 AND agent_id=$2`,
	} {
		_, err := conn.Exec(ctx, sql, n.workspace, n.agent)
		pg, ok := err.(*pgconn.PgError)
		if !ok || pg.Code != "42501" {
			t.Fatal("restored native immutable-history/receipt fence did not reject write", err)
		}
	}
	if _, err := InspectRestoredBackup(ctx, dsn, backup); err != nil {
		t.Fatal("rejected native tamper changed restored snapshot", err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	activateNativeBackupCertificate(t, ctx, tx, n, 3, time.Now().UTC())
	if err = tx.Commit(ctx); err != nil {
		t.Fatal("restored pending native certificate could not complete SQL activation", err)
	}
	if _, err = InspectRestoredBackup(ctx, dsn, backup); err == nil {
		t.Fatal("post-restore authority change passed original signed archive inspection")
	}
}
