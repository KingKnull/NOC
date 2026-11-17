package platform

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

// ReviewFenceSQL checks installation-wide restored authority with a complete
// inspection identity. It does not rely on only the initial checkpoint domain.
const ReviewFenceSQL = `SELECT
 (SELECT count(*) FROM sessions), (SELECT count(*) FROM oidc_states),
 (SELECT count(*) FROM connector_credentials WHERE active),
 (SELECT count(*) FROM workspaces WHERE state='active'),
 (SELECT count(*) FROM jobs WHERE state<>'done' AND (state<>'pending' OR owner<>'' OR lease_until IS NOT NULL OR generation<1)),
 (SELECT count(*) FROM notifications WHERE data->>'state' IN ('pending','retry','dispatching','suppressed','gateway_accepted','dead_letter'))`

// Compare physical identity/version/sequence and exact JSON, including extras,
// and refuse either missing or additional current controls/history/ledger.
const ReviewControlsSQL = `WITH actual(section,id,position,parent_id,data) AS (
 SELECT 'policies',id,version,NULL::uuid,data FROM retention_policies WHERE workspace_id=$1
 UNION ALL SELECT 'holds',id,version,NULL::uuid,data FROM retention_holds WHERE workspace_id=$1
 UNION ALL SELECT 'runs',id,version,NULL::uuid,data FROM retention_runs WHERE workspace_id=$1
 UNION ALL SELECT 'history',id,sequence,NULL::uuid,data FROM retention_entries WHERE workspace_id=$1
 UNION ALL SELECT 'ledger',id,sequence,run_id,data FROM deletion_ledger WHERE workspace_id=$1
), expected(section,data) AS (
 SELECT s.section,x.data FROM (VALUES('policies'),('holds'),('runs'),('history'),('ledger')) AS s(section)
 CROSS JOIN LATERAL jsonb_array_elements(($2::jsonb)->s.section) AS x(data)
)
 SELECT EXISTS(SELECT 1 FROM actual a LEFT JOIN expected e ON e.section=a.section AND e.data->>'id'=a.id::text
 WHERE e.data IS NULL OR a.data IS DISTINCT FROM e.data OR a.position IS DISTINCT FROM
 (e.data->>CASE WHEN a.section IN ('history','ledger') THEN 'sequence' ELSE 'version' END)::bigint
 OR (a.section='ledger' AND a.parent_id::text IS DISTINCT FROM e.data->>'run_id'))
 OR EXISTS(SELECT 1 FROM expected e LEFT JOIN actual a ON a.section=e.section AND a.id::text=e.data->>'id' WHERE a.id IS NULL)`

// Absent historical batches remain absent. Any surviving authorized batch must
// retain the exact signed marker/provenance and empty body. No uncaptured
// compaction is allowed to hide behind an existing run's foreign key.
const ReviewDeletionSQL = `WITH proof AS (
 SELECT r.data AS run,s.data AS snapshot,b.data AS batch
 FROM jsonb_array_elements(($2::jsonb)->'runs') r(data)
 CROSS JOIN LATERAL jsonb_array_elements(r.data->'manifest'->'snapshots') s(data)
 CROSS JOIN LATERAL jsonb_array_elements(s.data->'batches') b(data)
 WHERE r.data->>'state'='executed'
)
 SELECT EXISTS(SELECT 1 FROM proof p JOIN inventory_batches b ON b.workspace_id=$1
 AND b.snapshot_id::text=p.snapshot->>'snapshot_id' AND b.batch_index=(p.batch->>'batch_index')::integer
 LEFT JOIN inventory_snapshots s ON s.workspace_id=b.workspace_id AND s.id=b.snapshot_id
 WHERE s.id IS NULL OR b.connector_id::text IS DISTINCT FROM p.snapshot->>'connector_id'
 OR s.connector_id IS DISTINCT FROM b.connector_id OR s.state IS DISTINCT FROM p.snapshot->>'state'
 OR s.completed_at IS DISTINCT FROM (p.snapshot->>'completed_at')::timestamptz
 OR b.payload_hash IS DISTINCT FROM p.batch->>'payload_hash'
 OR b.original_item_count IS DISTINCT FROM (p.batch->>'item_count')::integer
 OR b.items IS DISTINCT FROM '[]'::jsonb OR b.cleanup_run_id::text IS DISTINCT FROM p.run->>'id'
 OR b.compacted_at IS DISTINCT FROM (p.run->>'executed_at')::timestamptz)
 OR EXISTS(SELECT 1 FROM inventory_batches b WHERE b.workspace_id=$1 AND b.compacted_at IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM proof p WHERE b.snapshot_id::text=p.snapshot->>'snapshot_id'
 AND b.batch_index=(p.batch->>'batch_index')::integer))`

type ReviewInputs struct {
	Backup              recovery.VerifiedBackup
	Installation        recovery.VerifiedInstallation
	Restore             recovery.VerifiedRestore
	Storage             recovery.VerifiedStorage
	Preservation        recovery.VerifiedPreservation
	PreservationRestore recovery.VerifiedPreservationInspection
	ReferenceDSN        string
}
type checkedReviewInputs struct {
	backup              recovery.BackupSource
	installation        recovery.InstallationSource
	restore             recovery.RestoreCheck
	storage             recovery.StorageSource
	preservation        recovery.PreservationSource
	preservationRestore recovery.PreservationInspection
	checkpoints         map[string]evidence.Verified
}

func authenticateReviewInputs(inputs ReviewInputs, directory string, key ed25519.PublicKey) (checkedReviewInputs, error) {
	var out checkedReviewInputs
	var err error
	out.backup, err = inputs.Backup.Authenticated()
	if err != nil {
		return out, err
	}
	out.installation, err = inputs.Installation.Authenticated()
	if err != nil {
		return out, err
	}
	out.restore, err = inputs.Restore.Authenticated(inputs.Backup)
	if err != nil {
		return out, err
	}
	out.storage, err = inputs.Storage.Authenticated()
	if err != nil {
		return out, err
	}
	out.preservation, err = inputs.Preservation.Authenticated(inputs.Backup, inputs.Installation)
	if err != nil {
		return out, fmt.Errorf("authenticated complete current-content archive origin required: %w", err)
	}
	out.preservationRestore, err = inputs.PreservationRestore.Authenticated(inputs.Preservation, inputs.Backup, inputs.Installation)
	if err != nil {
		return out, fmt.Errorf("authenticated complete current-content restore inspection required: %w", err)
	}
	// Both independently signed inspection origins must describe the exact same
	// actual pre-quarantine inspection, including its identity, target and clock.
	a, e1 := evidence.Canonical(out.restore)
	b, e2 := evidence.Canonical(out.preservationRestore.Inspection)
	if e1 != nil || e2 != nil || string(a) != string(b) {
		return out, fmt.Errorf("original/current-content signed restore inspections differ")
	}
	if out.installation.InstallationID != out.backup.InstallationID || out.storage.InstallationID != out.backup.InstallationID || out.storage.BackupID != out.backup.ID || out.storage.BackupManifestSHA256 != inputs.Backup.SHA256 || out.storage.ArchiveSHA256 != out.backup.ArchiveSHA256 || out.storage.ArchiveSize != out.backup.ArchiveSize {
		return out, fmt.Errorf("review origin installation/storage/backup binding differs")
	}
	protectedAt, _ := time.Parse(time.RFC3339Nano, out.storage.ProtectedAt)
	completedAt, _ := time.Parse(time.RFC3339Nano, out.backup.CompletedAt)
	if completedAt.After(protectedAt.Add(5 * time.Minute)) {
		return out, fmt.Errorf("signed storage protection precedes original backup completion")
	}
	if directory == "" || len(key) != ed25519.PublicKeySize || len(out.backup.Workspaces) != len(out.installation.Workspaces) {
		return out, fmt.Errorf("complete backup/current workspace census and independent checkpoint trust required")
	}
	out.checkpoints = map[string]evidence.Verified{}
	total := 0
	for i, w := range out.installation.Workspaces {
		if out.backup.Workspaces[i].ID != w.ID || w.CheckpointKeyID != evidence.Hash(key) {
			return out, fmt.Errorf("backup/current/checkpoint domain census differs")
		}
		raw, err := evidence.Read(filepath.Join(directory, w.ID+".json"))
		if err != nil {
			return out, err
		}
		total += len(raw)
		if total > recovery.MaxCheckpointBytes {
			return out, fmt.Errorf("complete review checkpoint byte budget exceeded")
		}
		v, err := evidence.Verify(raw, key, w.CheckpointSHA256, time.Now())
		if err != nil {
			return out, err
		}
		p := v.Payload
		if p.InstallationID != out.installation.InstallationID || p.DatabaseSchema != dbschema.Current || p.Workspace.ID != w.ID || p.Workspace.Name != w.Name || p.Workspace.State != w.State || p.Workspace.Version != w.Version || !sameReviewTime(p.Workspace.ArchivedAt, w.ArchivedAt) || !sameReviewTime(p.Workspace.RetentionUntil, w.RetentionUntil) || p.CaptureID != w.CaptureID || p.CapturedAt != w.CapturedAt || p.SourceCursor != w.SourceCursor || v.PayloadSHA256 != w.PayloadSHA256 {
			return out, fmt.Errorf("current installation binding differs from independently verified checkpoint")
		}
		out.checkpoints[w.ID] = v
	}
	return out, nil
}

func sameReviewTime(a, b string) bool {
	if a == b {
		return true
	}
	x, e1 := time.Parse(time.RFC3339Nano, a)
	y, e2 := time.Parse(time.RFC3339Nano, b)
	return e1 == nil && e2 == nil && x.Equal(y)
}
func greatestReviewTime(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	x, _ := time.Parse(time.RFC3339Nano, a)
	y, _ := time.Parse(time.RFC3339Nano, b)
	if y.After(x) {
		return b
	}
	return a
}

// ValidateReviewOrigins re-authenticates all source artifacts for offline
// signing/checking. A self-declared complete review is never its own trust root.
func ValidateReviewOrigins(source recovery.ReviewSource, inputs ReviewInputs, directory string, key ed25519.PublicKey) error {
	checked, err := authenticateReviewInputs(inputs, directory, key)
	if err != nil {
		return err
	}
	return reviewOriginsMatch(source, inputs, checked)
}
func reviewOriginsMatch(source recovery.ReviewSource, inputs ReviewInputs, checked checkedReviewInputs) error {
	if err := source.Validate(); err != nil {
		return err
	}
	if err := source.OriginalRows.MatchesBackup(inputs.Backup); err != nil {
		return err
	}
	if source.PreservationManifestSHA256 != inputs.Preservation.SHA256 || source.PreservationRestoreSHA256 != inputs.PreservationRestore.SHA256 {
		return fmt.Errorf("review current-content archive/inspection origin differs")
	}
	if source.InstallationID != checked.installation.InstallationID || source.BackupID != checked.backup.ID || source.BackupSHA256 != inputs.Backup.SHA256 || source.InstallationManifestSHA256 != inputs.Installation.SHA256 || source.RestoreID != checked.restore.ID || source.RestoreManifestSHA256 != inputs.Restore.SHA256 || source.StorageID != checked.storage.ID || source.StorageManifestSHA256 != inputs.Storage.SHA256 || source.StorageKeyID != checked.storage.StorageKeyID || source.TargetDatabase != checked.restore.TargetDatabase || source.TargetClusterID != checked.restore.TargetClusterID || source.Data.SchemaSHA256 != checked.backup.Data.SchemaSHA256 || len(source.Workspaces) != len(checked.installation.Workspaces) {
		return fmt.Errorf("review source origin/snapshot/census differs")
	}
	for i, w := range source.Workspaces {
		a, e1 := evidence.Canonical(w.CurrentWorkspace)
		b, e2 := evidence.Canonical(checked.installation.Workspaces[i])
		if e1 != nil || e2 != nil || string(a) != string(b) {
			return fmt.Errorf("review source has missing/changed current workspace binding")
		}
		target := w.WorkspaceProof
		target.State, target.Version = w.TargetState, w.TargetVersion
		target.ArchivedAt = checked.backup.Workspaces[i].ArchivedAt
		if target.ArchivedAt == "" {
			target.ArchivedAt = w.ArchivedAt
		}
		target.RetentionUntil = greatestReviewTime(checked.backup.Workspaces[i].RetentionUntil, w.RetentionUntil)
		if _, _, err := reviewWorkspaceBaseline(target, checked.backup.Workspaces[i], checked.checkpoints[w.ID].Payload.Workspace); err != nil {
			return err
		}
	}
	originalAt, _ := time.Parse(time.RFC3339Nano, checked.restore.CheckedAt)
	started, _ := time.Parse(time.RFC3339Nano, source.RecoveryStartedAt)
	if originalAt.After(started.Add(5 * time.Minute)) {
		return fmt.Errorf("original signed restore check must precede quarantine")
	}
	capturedAt, _ := time.Parse(time.RFC3339Nano, source.CapturedAt)
	for _, clock := range []string{checked.installation.CapturedAt, checked.storage.ProtectedAt} {
		at, _ := time.Parse(time.RFC3339Nano, clock)
		if at.After(capturedAt.Add(5 * time.Minute)) {
			return fmt.Errorf("review predates independently signed origin evidence")
		}
	}
	return reviewStableTables(checked.backup.Data, source.Data)
}

// CaptureRecoveryReview performs no writes and checks every workspace in a
// single read-only repeatable-read snapshot. Its output never releases runtime.
func CaptureRecoveryReview(ctx context.Context, dsn string, inputs ReviewInputs, directory string, key ed25519.PublicKey, reason string) (recovery.ReviewSource, error) {
	var out recovery.ReviewSource
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return out, fmt.Errorf("recovery review reason requires 1–4000 bytes")
	}
	checked, err := authenticateReviewInputs(inputs, directory, key)
	if err != nil {
		return out, err
	}
	if inputs.ReferenceDSN == "" {
		return out, fmt.Errorf("separate isolated original reference connection required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return out, fmt.Errorf("isolated recovery review connection failed; inspect protected configuration")
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = recovery.BackupIdentity(ctx, tx); err != nil {
		return out, err
	}
	var owner bool
	if err = tx.QueryRow(ctx, "SELECT pg_has_role(current_user,relowner,'MEMBER') FROM pg_class WHERE oid='public.workspaces'::regclass").Scan(&owner); err != nil || !owner {
		return out, fmt.Errorf("trusted complete recovery owner required")
	}
	var schema, count, pgVersion int
	var iid, db, cluster, actor string
	var stamp time.Time
	if err = tx.QueryRow(ctx, `SELECT i.id,current_database(),current_user,clock_timestamp(),(SELECT max(version) FROM schema_migrations),(SELECT count(*) FROM schema_migrations),current_setting('server_version_num')::integer FROM installation_identity i WHERE singleton`).Scan(&iid, &db, &actor, &stamp, &schema, &count, &pgVersion); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT system_identifier::text FROM pg_control_system()`).Scan(&cluster); err != nil {
		return out, err
	}
	if iid != checked.installation.InstallationID || schema != dbschema.Current || count != dbschema.Current || pgVersion < 170000 || pgVersion >= 180000 || db != checked.restore.TargetDatabase || cluster != checked.restore.TargetClusterID {
		return out, fmt.Errorf("review target differs from original signed isolated restore")
	}
	var state, rid, gateInstallation, initialWorkspace, initialHash, gateReason string
	var started time.Time
	var gateRaw []byte
	if err = tx.QueryRow(ctx, `SELECT state,coalesce(recovery_id::text,''),coalesce(installation_id::text,''),coalesce(workspace_id::text,''),coalesce(checkpoint_hash,''),coalesce(reason,''),started_at,receipt FROM installation_recovery WHERE singleton`).Scan(&state, &rid, &gateInstallation, &initialWorkspace, &initialHash, &gateReason, &started, &gateRaw); err != nil {
		return out, err
	}
	if state != "quarantined" || gateInstallation != iid || !validID.MatchString(rid) || checked.checkpoints[initialWorkspace].EnvelopeSHA256 != initialHash {
		return out, fmt.Errorf("matching all-workspace durable quarantine required")
	}
	originalAt, _ := time.Parse(time.RFC3339Nano, checked.restore.CheckedAt)
	if originalAt.After(started.Add(5 * time.Minute)) {
		return out, fmt.Errorf("original signed restore check must precede quarantine")
	}
	var gate Object
	if err = evidence.Strict(gateRaw, &gate); err != nil {
		return out, err
	}
	gateVersion, versionErr := reviewCount(gate, "schema_version", 1)
	gateCount, countErr := reviewCount(gate, "workspaces", recovery.MaxWorkspaces)
	if versionErr != nil || countErr != nil || gateVersion != 1 || Str(gate, "state") != "quarantined" || Str(gate, "recovery_id") != rid || Str(gate, "installation_id") != iid || Str(gate, "workspace_id") != initialWorkspace || Str(gate, "checkpoint_hash") != initialHash || gateCount != int64(len(checked.installation.Workspaces)) || gate["release_supported"] != false || !sameReviewTime(Str(gate, "started_at"), started.UTC().Format(time.RFC3339Nano)) {
		return out, fmt.Errorf("physical quarantine receipt/identity/census differs")
	}
	census, err := recovery.Census(ctx, tx)
	if err != nil {
		return out, err
	}
	if len(census) != len(checked.installation.Workspaces) {
		return out, fmt.Errorf("restored/current complete workspace census differs")
	}
	out = recovery.ReviewSource{SchemaVersion: 3, Kind: "noc.recovery-review-source", ID: ID(), Scope: recovery.ReviewScope, InstallationID: iid, DatabaseSchema: dbschema.Current, RecoveryID: rid, RecoveryStartedAt: started.UTC().Format(time.RFC3339Nano), BackupID: checked.backup.ID, BackupSHA256: inputs.Backup.SHA256, InstallationManifestSHA256: inputs.Installation.SHA256, RestoreID: checked.restore.ID, RestoreManifestSHA256: inputs.Restore.SHA256, PreservationManifestSHA256: inputs.Preservation.SHA256, PreservationRestoreSHA256: inputs.PreservationRestore.SHA256, CurrentSnapshotVerified: true, StorageID: checked.storage.ID, StorageManifestSHA256: inputs.Storage.SHA256, StorageKeyID: checked.storage.StorageKeyID, TargetDatabase: db, TargetClusterID: cluster, CapturedBy: actor, Reason: reason, ReleaseSupported: false}
	gateCanonical, err := evidence.Canonical(gate)
	if err != nil {
		return out, err
	}
	out.GateReceiptSHA256 = evidence.Hash(gateCanonical)
	if err = tx.QueryRow(ctx, ReviewFenceSQL).Scan(&out.Fence.Sessions, &out.Fence.OIDCStates, &out.Fence.ActiveCredentials, &out.Fence.ActiveWorkspaces, &out.Fence.UnfencedJobs, &out.Fence.LivePagingIntents); err != nil {
		return out, err
	}
	if err = out.Fence.Validate(); err != nil {
		return out, err
	}
	for i, w := range census {
		current := checked.installation.Workspaces[i]
		if w.ID != current.ID {
			return out, fmt.Errorf("restored/current workspace census has missing or extra domain")
		}
		v := checked.checkpoints[w.ID]
		expectedVersion, changed, err := reviewWorkspaceBaseline(w, checked.backup.Workspaces[i], v.Payload.Workspace)
		if err != nil {
			return out, err
		}
		if err = reviewLifecycle(ctx, tx, w, checked.backup.Workspaces[i], expectedVersion, changed); err != nil {
			return out, err
		}
		target, err := inspectRecoveryTargetTx(ctx, tx, v.Payload)
		if err != nil {
			return out, err
		}
		flags := map[string]bool{}
		rows, err := tx.Query(ctx, `SELECT user_id,active FROM memberships WHERE workspace_id=$1 ORDER BY user_id LIMIT 20001`, w.ID)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var id string
			var enabled bool
			if err = rows.Scan(&id, &enabled); err != nil {
				rows.Close()
				return out, err
			}
			flags[id] = enabled
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		if len(flags) > evidence.MaxRecords {
			return out, fmt.Errorf("complete review membership budget exceeded")
		}
		if err = evidence.ReconciledMetadata(v, target, flags); err != nil {
			return out, err
		}
		for _, query := range []string{ReviewControlsSQL, ReviewDeletionSQL} {
			var mismatch bool
			if err = tx.QueryRow(ctx, query, w.ID, Marshal(v.Payload)).Scan(&mismatch); err != nil {
				return out, err
			}
			if mismatch {
				return out, fmt.Errorf("current physical retention/deletion evidence differs from signed source")
			}
		}
		a, e, err := reviewReceipts(ctx, tx, w.ID, rid, v, started, stamp, target.Cursor)
		if err != nil {
			return out, err
		}
		if err = reviewAudit(ctx, tx, w.ID, rid, initialHash, gateReason, a, e); err != nil {
			return out, err
		}
		accessHash, err := reviewReceiptHash(a)
		if err != nil {
			return out, err
		}
		evidenceHash, err := reviewReceiptHash(e)
		if err != nil {
			return out, err
		}
		out.Workspaces = append(out.Workspaces, recovery.ReviewedWorkspace{CurrentWorkspace: current, TargetState: w.State, TargetVersion: w.Version, TargetCursor: target.Cursor, AccessReceiptID: Str(a, "id"), AccessReceiptSHA256: accessHash, EvidenceReceiptID: Str(e, "id"), EvidenceReceiptSHA256: evidenceHash})
	}
	ref, err := pgx.Connect(ctx, inputs.ReferenceDSN)
	if err != nil {
		return out, fmt.Errorf("original reference connection failed; inspect protected configuration")
	}
	defer ref.Close(ctx)
	refTx, err := ref.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer refTx.Rollback(ctx)
	out.OriginalRows, out.Data, err = recovery.InspectOriginalRows(ctx, refTx, tx, inputs.Backup, []any{rid, iid, initialWorkspace, initialHash, gateReason, started, gateRaw})
	if err != nil {
		return out, err
	}
	if err = refTx.Commit(ctx); err != nil {
		return out, err
	}
	out.CapturedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err = reviewOriginsMatch(out, inputs, checked); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func reviewReceiptHash(v Object) (string, error) {
	raw, err := evidence.Canonical(v)
	if err != nil {
		return "", err
	}
	return evidence.Hash(raw), nil
}

func reviewWorkspaceBaseline(w, base recovery.WorkspaceProof, current evidence.Workspace) (int64, bool, error) {
	if w.ID != base.ID || w.ID != current.ID || w.Name != current.Name || w.Name != base.Name || base.Version > current.Version || (base.Version == current.Version && base.State != current.State) {
		return 0, false, fmt.Errorf("restored workspace identity/name/lifecycle baseline differs")
	}
	state := base.State
	version := base.Version
	if state == "active" {
		state = "suspended"
		version++
	}
	next := state
	if current.State == "archived" {
		next = "archived"
	}
	if (current.State != "archived" && next != "suspended") || w.State != next {
		return 0, false, fmt.Errorf("restored current workspace state differs")
	}
	floor := greatestReviewTime(base.RetentionUntil, current.RetentionUntil)
	archive := base.ArchivedAt
	if archive == "" {
		archive = current.ArchivedAt
	}
	changed := state != next || !sameReviewTime(floor, base.RetentionUntil) || !sameReviewTime(archive, base.ArchivedAt)
	if changed {
		version++
	}
	if w.Version != version || !sameReviewTime(w.RetentionUntil, floor) || !sameReviewTime(w.ArchivedAt, archive) {
		return 0, false, fmt.Errorf("restored workspace version/archive floor differs from authorized recovery changes")
	}
	return version, changed, nil
}

func reviewLifecycle(ctx context.Context, tx pgx.Tx, w, base recovery.WorkspaceProof, version int64, changed bool) error {
	expected := int64(0)
	state := base.State
	qVersion := base.Version
	if base.State == "active" {
		expected++
		qVersion++
		state = "suspended"
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_lifecycle WHERE workspace_id=$1 AND version=$2 AND previous_state='active' AND next_state='suspended' AND reason='Recovery quarantine')`, w.ID, qVersion).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("original quarantine lifecycle proof missing")
		}
	}
	if changed {
		expected++
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_lifecycle WHERE workspace_id=$1 AND version=$2 AND previous_state=$3 AND next_state=$4 AND reason='Recovery retained evidence reconciliation')`, w.ID, version, state, w.State).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("original evidence lifecycle proof missing")
		}
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM workspace_lifecycle WHERE workspace_id=$1 AND version>$2`, w.ID, base.Version).Scan(&count); err != nil {
		return err
	}
	if count != expected {
		return fmt.Errorf("additional uncaptured recovery lifecycle changes")
	}
	return nil
}

func reviewReceipts(ctx context.Context, tx pgx.Tx, ws, rid string, v evidence.Verified, started, captured time.Time, cursor int64) (Object, Object, error) {
	var aid, hash, payload, eid, eAccess, eHash string
	var checkpoint, source, planRaw, aRaw, eRaw []byte
	var aCreated, eCreated time.Time
	if err := tx.QueryRow(ctx, `SELECT id,checkpoint_hash,payload_hash,checkpoint,source,plan,receipt,created_at FROM recovery_access_receipts WHERE workspace_id=$1 AND recovery_id=$2`, ws, rid).Scan(&aid, &hash, &payload, &checkpoint, &source, &planRaw, &aRaw, &aCreated); err != nil {
		return nil, nil, fmt.Errorf("matching current workspace access receipt required: %w", err)
	}
	exact, err := v.AuthenticatedCheckpoint()
	if err != nil {
		return nil, nil, err
	}
	expectedSource, err := evidence.Canonical(v)
	if err != nil {
		return nil, nil, err
	}
	var decoded any
	if err = evidence.Strict(source, &decoded); err != nil {
		return nil, nil, err
	}
	actualSource, err := evidence.Canonical(decoded)
	if err != nil {
		return nil, nil, err
	}
	if hash != v.EnvelopeSHA256 || payload != v.PayloadSHA256 || string(checkpoint) != string(exact) || string(actualSource) != string(expectedSource) {
		return nil, nil, fmt.Errorf("carried signed access checkpoint/source differs")
	}
	var plan evidence.Plan
	if err = evidence.Strict(planRaw, &plan); err != nil {
		return nil, nil, err
	}
	if plan.SchemaVersion != 1 || plan.Mode != "dry_run_only" || plan.ApplySupported || !plan.Compatible || len(plan.Blockers) != 0 || plan.CheckpointHash != hash || plan.PayloadHash != payload || plan.CaptureID != v.Payload.CaptureID || plan.InstallationID != v.Payload.InstallationID || plan.WorkspaceID != ws || plan.TargetCursor != cursor {
		return nil, nil, fmt.Errorf("original applied access plan binding/cursor differs")
	}
	if err = tx.QueryRow(ctx, `SELECT id,access_id,checkpoint_hash,receipt,created_at FROM recovery_evidence_receipts WHERE workspace_id=$1 AND recovery_id=$2`, ws, rid).Scan(&eid, &eAccess, &eHash, &eRaw, &eCreated); err != nil {
		return nil, nil, fmt.Errorf("matching current workspace evidence receipt required: %w", err)
	}
	if eAccess != aid || eHash != hash {
		return nil, nil, fmt.Errorf("physical evidence/access receipt linkage differs")
	}
	var a, e Object
	if err = evidence.Strict(aRaw, &a); err != nil {
		return nil, nil, err
	}
	if err = evidence.Strict(eRaw, &e); err != nil {
		return nil, nil, err
	}
	for _, entry := range []struct {
		row       Object
		id, state string
		created   time.Time
	}{{a, aid, "access_reconciled", aCreated}, {e, eid, "evidence_reconciled", eCreated}} {
		r := entry.row
		at, timeErr := time.Parse(time.RFC3339Nano, Str(r, "created_at"))
		version, versionErr := reviewCount(r, "schema_version", 1)
		if versionErr != nil || version != 1 || Str(r, "id") != entry.id || Str(r, "state") != entry.state || Str(r, "workspace_id") != ws || Str(r, "recovery_id") != rid || Str(r, "checkpoint_hash") != hash || r["release_supported"] != false || strings.TrimSpace(Str(r, "reason")) == "" || len(Str(r, "reason")) > 4000 || timeErr != nil || at.Before(started.Add(-5*time.Minute)) || at.After(captured.Add(5*time.Minute)) || entry.created.Before(started.Add(-5*time.Minute)) || entry.created.After(captured.Add(5*time.Minute)) || at.Before(entry.created.Add(-5*time.Minute)) {
			return nil, nil, fmt.Errorf("workspace receipt metadata/time differs")
		}
	}
	receiptCursor, cursorErr := reviewCount(a, "target_cursor", v.Payload.SourceCursor)
	if cursorErr != nil || Str(a, "installation_id") != v.Payload.InstallationID || Str(a, "payload_hash") != payload || receiptCursor != cursor || Str(e, "access_id") != aid {
		return nil, nil, fmt.Errorf("workspace receipt source/access/cursor differs")
	}
	accessAt, _ := time.Parse(time.RFC3339Nano, Str(a, "created_at"))
	evidenceAt, _ := time.Parse(time.RFC3339Nano, Str(e, "created_at"))
	if evidenceAt.Before(accessAt.Add(-5*time.Minute)) || eCreated.Before(aCreated.Add(-5*time.Minute)) {
		return nil, nil, fmt.Errorf("evidence receipt precedes access reconciliation")
	}
	if err = reviewReceiptCounts(a, e, plan, v.Payload); err != nil {
		return nil, nil, err
	}
	return a, e, nil
}

func reviewAudit(ctx context.Context, tx pgx.Tx, ws, rid, hash, reason string, a, e Object) error {
	var qCount, aCount, eCount int64
	if err := tx.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND action='recovery.quarantined' AND resource_id=$2 AND data=jsonb_build_object('recovery_id',$2::text,'checkpoint_hash',$3::text,'reason',$4::text)),
 (SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND action='recovery.access_reconciled' AND resource_id=$5 AND data=$6::jsonb),
 (SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND action='recovery.evidence_reconciled' AND resource_id=$7 AND data=$8::jsonb)`, ws, rid, hash, reason, Str(a, "id"), Marshal(a), Str(e, "id"), Marshal(e)).Scan(&qCount, &aCount, &eCount); err != nil {
		return err
	}
	if qCount != 1 || aCount != 1 || eCount != 1 {
		return fmt.Errorf("exact original quarantine/access/evidence audit linkage missing or duplicated")
	}
	return nil
}

func reviewCount(row Object, field string, maximum int64) (int64, error) {
	raw, err := json.Marshal(row[field])
	if err != nil {
		return 0, err
	}
	if len(raw) == 0 || raw[0] == '"' {
		return 0, fmt.Errorf("invalid receipt count %s", field)
	}
	var n json.Number
	if err = json.Unmarshal(raw, &n); err != nil {
		return 0, fmt.Errorf("invalid receipt count %s", field)
	}
	value, err := n.Int64()
	if err != nil || value < 0 || value > maximum {
		return 0, fmt.Errorf("invalid/out-of-bounds receipt count %s", field)
	}
	return value, nil
}

func reviewReceiptCounts(a, e Object, plan evidence.Plan, p evidence.Payload) error {
	if a["evidence_reconciled"] != false {
		return fmt.Errorf("access receipt misstates its evidence scope")
	}
	for field, kind := range map[string]string{"memberships_revoked": "revoke_membership", "memberships_restricted": "restrict_membership"} {
		expected := int64(0)
		for _, action := range plan.Actions {
			if action.Kind == kind {
				expected++
			}
		}
		count, err := reviewCount(a, field, int64(evidence.MaxRecords))
		if err != nil {
			return err
		}
		if count != expected {
			return fmt.Errorf("access receipt count differs from original plan")
		}
	}
	for field, max := range map[string]int64{"controls_imported": int64(len(p.Policies) + len(p.Holds) + len(p.Runs)), "history_entries_imported": int64(len(p.History)), "ledger_entries_imported": int64(len(p.Ledger))} {
		if _, err := reviewCount(e, field, max); err != nil {
			return err
		}
	}
	if p.SchemaVersion == 2 {
		connectors := map[string]bool{}
		profiles := int64(0)
		for _, action := range plan.Actions {
			if action.Kind == "import_topology_profile" {
				connectors[action.ConnectorID] = true
				profiles++
			}
		}
		for field, expected := range map[string]int64{"topology_connectors_updated": int64(len(connectors)), "topology_profiles_imported": profiles} {
			count, err := reviewCount(e, field, int64(evidence.MaxRecords))
			if err != nil || count != expected {
				return fmt.Errorf("topology receipt count differs from original plan: %s", field)
			}
		}
		history, err := reviewCount(e, "topology_history_entries_imported", profiles*3)
		if err != nil || history < profiles {
			return fmt.Errorf("topology receipt history count differs from imported profiles")
		}
	} else {
		for _, field := range []string{"topology_connectors_updated", "topology_profiles_imported", "topology_history_entries_imported"} {
			if _, exists := e[field]; exists {
				return fmt.Errorf("legacy evidence receipt misstates topology scope")
			}
		}
	}
	batches, err := evidence.DeletedBatches(p)
	if err != nil {
		return err
	}
	total, items := int64(0), int64(0)
	for _, batch := range batches {
		items += batch.ItemCount
	}
	for _, field := range []string{"batches_replayed", "batches_absent", "batches_already_compacted"} {
		count, err := reviewCount(e, field, int64(len(batches)))
		if err != nil {
			return err
		}
		total += count
	}
	if total != int64(len(batches)) {
		return fmt.Errorf("evidence receipt deletion census differs")
	}
	if _, err := reviewCount(e, "items_compacted", items); err != nil {
		return err
	}
	return nil
}

// The supported recovery functions mutate a fixed set of tables. Every other
// complete table fingerprint must equal the originally verified snapshot.
func reviewStableTables(original, current recovery.DatabaseProof) error {
	if err := original.Validate(); err != nil {
		return err
	}
	if err := current.Validate(); err != nil {
		return err
	}
	if original.SchemaSHA256 != current.SchemaSHA256 || len(original.Tables) != len(current.Tables) {
		return fmt.Errorf("review schema/table census differs from original signed snapshot")
	}
	exactCount := map[string]bool{"installation_recovery": true, "workspaces": true, "memberships": true, "connector_credentials": true, "jobs": true, "notifications": true, "inventory_batches": true}
	appendOnly := map[string]bool{"audit_records": true, "workspace_lifecycle": true, "recovery_access_receipts": true, "recovery_evidence_receipts": true, "retention_policies": true, "retention_holds": true, "retention_runs": true, "retention_entries": true, "deletion_ledger": true}
	for i, old := range original.Tables {
		now := current.Tables[i]
		if old.Name != now.Name {
			return fmt.Errorf("review table census differs")
		}
		if old.Name == "sessions" || old.Name == "oidc_states" {
			if now.Rows != 0 {
				return fmt.Errorf("restored sign-in state remains")
			}
			continue
		}
		if exactCount[old.Name] {
			if old.Rows != now.Rows {
				return fmt.Errorf("recovery changed retained row count for %s", old.Name)
			}
			continue
		}
		if appendOnly[old.Name] {
			if now.Rows < old.Rows {
				return fmt.Errorf("recovery removed retained rows from %s", old.Name)
			}
			continue
		}
		if old != now {
			return fmt.Errorf("unaffected table %s differs from the original signed snapshot", old.Name)
		}
	}
	return nil
}

type ReviewCheck struct {
	ReviewSHA256          string `json:"review_sha256"`
	RecoveryID            string `json:"recovery_id"`
	InstallationID        string `json:"installation_id"`
	CheckedAt             string `json:"checked_at"`
	TargetSnapshotMatches bool   `json:"target_snapshot_matches"`
	ReleaseSupported      bool   `json:"release_supported"`
}

func CheckRecoveryReview(ctx context.Context, dsn string, review recovery.VerifiedReview, inputs ReviewInputs, directory string, key ed25519.PublicKey) (ReviewCheck, error) {
	var out ReviewCheck
	source, err := review.Authenticated()
	if err != nil {
		return out, err
	}
	if err = ValidateReviewOrigins(source, inputs, directory, key); err != nil {
		return out, err
	}
	current, err := CaptureRecoveryReview(ctx, dsn, inputs, directory, key, "Fresh independently signed review snapshot check")
	if err != nil {
		return out, err
	}
	if source.OriginalRows.Reference.TargetDatabase != current.OriginalRows.Reference.TargetDatabase || source.OriginalRows.Reference.TargetClusterID != current.OriginalRows.Reference.TargetClusterID {
		return out, fmt.Errorf("original reference identity changed since signed review")
	}
	// Capture identity/actor/clock/reason vary; every authority/content fingerprint
	// and exact carried origin/receipt/census remains bound to the signed review.
	originalData, err := evidence.Canonical(source.Data)
	if err != nil {
		return out, err
	}
	currentData, err := evidence.Canonical(current.Data)
	if err != nil {
		return out, err
	}
	originalWS, err := evidence.Canonical(source.Workspaces)
	if err != nil {
		return out, err
	}
	currentWS, err := evidence.Canonical(current.Workspaces)
	if err != nil {
		return out, err
	}
	if source.RecoveryID != current.RecoveryID || source.GateReceiptSHA256 != current.GateReceiptSHA256 || source.TargetDatabase != current.TargetDatabase || source.TargetClusterID != current.TargetClusterID || string(originalData) != string(currentData) || string(originalWS) != string(currentWS) {
		return out, fmt.Errorf("target changed since independently signed recovery review")
	}
	return ReviewCheck{ReviewSHA256: review.SHA256, RecoveryID: current.RecoveryID, InstallationID: current.InstallationID, CheckedAt: current.CapturedAt, TargetSnapshotMatches: true, ReleaseSupported: false}, nil
}
