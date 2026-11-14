package platform

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"noc.local/platform/internal/dbschema"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

// CaptureInstallation authenticates every indexed checkpoint before connecting,
// then establishes exact census and current access/control equality in one
// normal-installation snapshot. The index must come from independent custody.
func CaptureInstallation(ctx context.Context, dsn, directory string, index recovery.CheckpointIndex, key ed25519.PublicKey, reason string) (recovery.InstallationSource, error) {
	var out recovery.InstallationSource
	if directory == "" || strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return out, fmt.Errorf("checkpoint directory and capture reason required")
	}
	if err := index.Validate(); err != nil {
		return out, err
	}
	verified := map[string]evidence.Verified{}
	var totalBytes int
	for _, entry := range index.Workspaces {
		raw, err := evidence.Read(filepath.Join(directory, entry.WorkspaceID+".json"))
		if err != nil {
			return out, err
		}
		totalBytes += len(raw)
		if totalBytes > recovery.MaxCheckpointBytes {
			return out, fmt.Errorf("complete installation checkpoint byte budget exceeded; no partial census")
		}
		v, err := evidence.Verify(raw, key, entry.CheckpointSHA256, time.Now())
		if err != nil {
			return out, err
		}
		if v.Payload.Workspace.ID != entry.WorkspaceID {
			return out, fmt.Errorf("indexed checkpoint workspace differs")
		}
		verified[entry.WorkspaceID] = v
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return out, fmt.Errorf("installation capture connection failed; inspect protected local configuration")
	}
	defer conn.Close(ctx)
	// The normal-installation admission function takes a shared row lock, which
	// PostgreSQL forbids in a READ ONLY transaction. Capture executes no writes.
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = recovery.BackupIdentity(ctx, tx); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return out, fmt.Errorf("normal installation capture required")
	}
	out.SchemaVersion = 1
	out.Kind = "noc.installation-recovery-source"
	out.Reason = reason
	var at time.Time
	var count int
	if err = tx.QueryRow(ctx, `SELECT gen_random_uuid(),i.id,current_user,clock_timestamp(),(SELECT max(version) FROM schema_migrations),(SELECT count(*) FROM schema_migrations) FROM installation_identity i WHERE singleton`).Scan(&out.ID, &out.InstallationID, &out.CapturedBy, &at, &out.DatabaseSchema, &count); err != nil {
		return out, err
	}
	if out.DatabaseSchema != dbschema.Current || count != dbschema.Current {
		return out, fmt.Errorf("schema %03d installation required", dbschema.Current)
	}
	census, err := recovery.Census(ctx, tx)
	if err != nil {
		return out, err
	}
	if len(census) != len(verified) {
		return out, fmt.Errorf("checkpoint index differs from complete current workspace census")
	}
	for _, w := range census {
		v, ok := verified[w.ID]
		if !ok {
			return out, fmt.Errorf("current workspace has no independently verified checkpoint")
		}
		witness, err := currentWorkspaceCaptureTx(ctx, tx, w, v, out.InstallationID, out.DatabaseSchema)
		if err != nil {
			return out, err
		}
		out.Workspaces = append(out.Workspaces, witness)
	}
	// Capture time follows all checkpoint comparisons; data still comes from the
	// single transaction snapshot. A later control change requires recapture.
	out.CapturedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err = out.Validate(); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func currentWorkspaceCaptureTx(ctx context.Context, tx pgx.Tx, w recovery.WorkspaceProof, v evidence.Verified, installationID string, schema int) (recovery.CurrentWorkspace, error) {
	var out recovery.CurrentWorkspace
	var err error
	if _, err = v.AuthenticatedCheckpoint(); err != nil {
		return out, err
	}
	p := v.Payload
	if p.InstallationID != installationID || p.DatabaseSchema != schema {
		return out, fmt.Errorf("checkpoint installation/schema differs")
	}
	var storedRaw []byte
	var hash string
	var cursor int64
	var captured time.Time
	if err = tx.QueryRow(ctx, `SELECT data,payload_hash,source_cursor,captured_at FROM evidence_checkpoints WHERE workspace_id=$1 AND id=$2`, w.ID, p.CaptureID).Scan(&storedRaw, &hash, &cursor, &captured); err != nil {
		return out, err
	}
	stored, err := evidence.ParseSource(storedRaw)
	if err != nil {
		return out, err
	}
	pa, err := evidence.Canonical(p)
	if err != nil {
		return out, err
	}
	pb, err := evidence.Canonical(stored.Payload)
	if err != nil {
		return out, err
	}
	sourceAt, _ := time.Parse(time.RFC3339Nano, p.CapturedAt)
	if string(pa) != string(pb) || hash != v.PayloadSHA256 || stored.PayloadSHA256 != hash || cursor != p.SourceCursor || !captured.Equal(sourceAt) {
		return out, fmt.Errorf("checkpoint differs from original database capture")
	}
	target, err := inspectRecoveryTargetTx(ctx, tx, p)
	if err != nil {
		return out, err
	}
	if err = currentInstallationWorkspace(w, p, target); err != nil {
		return out, err
	}
	// Bind physical keys/versions/sequences independently of JSON projections.
	for _, table := range []string{"retention_policies", "retention_holds", "retention_runs", "retention_entries", "deletion_ledger"} {
		column := "version"
		if table == "retention_entries" || table == "deletion_ledger" {
			column = "sequence"
		}
		var mismatch bool
		sql := `SELECT EXISTS(SELECT 1 FROM ` + pgx.Identifier{table}.Sanitize() + ` WHERE workspace_id=$1 AND (data->>'id' IS DISTINCT FROM id::text OR (data->>` + "'" + column + "'" + `)::bigint IS DISTINCT FROM ` + column + `))`
		if err = tx.QueryRow(ctx, sql, w.ID).Scan(&mismatch); err != nil {
			return out, err
		}
		if mismatch {
			return out, fmt.Errorf("physical control identity/version/sequence differs")
		}
	}
	return recovery.CurrentWorkspace{WorkspaceProof: w, CheckpointSHA256: v.EnvelopeSHA256, PayloadSHA256: v.PayloadSHA256, CaptureID: p.CaptureID, CapturedAt: p.CapturedAt, CheckpointKeyID: v.KeyID, SourceCursor: p.SourceCursor}, nil
}

func currentInstallationWorkspace(w recovery.WorkspaceProof, p evidence.Payload, t evidence.Target) error {
	atEqual := func(a, b string) bool {
		if a == b {
			return true
		}
		aa, e1 := time.Parse(time.RFC3339Nano, a)
		bb, e2 := time.Parse(time.RFC3339Nano, b)
		return e1 == nil && e2 == nil && aa.Equal(bb)
	}
	if w.ID != p.Workspace.ID || w.Name != p.Workspace.Name || w.State != p.Workspace.State || w.Version != p.Workspace.Version || !atEqual(w.ArchivedAt, p.Workspace.ArchivedAt) || !atEqual(w.RetentionUntil, p.Workspace.RetentionUntil) || t.InstallationID != p.InstallationID || t.DatabaseSchema != p.DatabaseSchema || t.WorkspaceID != w.ID || t.WorkspaceState != w.State || t.Cursor < p.SourceCursor {
		return fmt.Errorf("checkpoint is not the current workspace baseline")
	}
	// Site sets are unordered in the SQL membership representation.
	t.Members = append([]evidence.Member{}, t.Members...)
	for i := range t.Members {
		t.Members[i].Sites = append([]string{}, t.Members[i].Sites...)
		sort.Strings(t.Members[i].Sites)
	}
	pairs := [][2]any{{p.Members, t.Members}, {p.Credentials, t.Credentials}, {p.Policies, t.Policies}, {p.Holds, t.Holds}, {p.Runs, t.Runs}, {p.History, t.History}, {p.Ledger, t.Ledger}}
	for _, pair := range pairs {
		a, e1 := evidence.Canonical(pair[0])
		b, e2 := evidence.Canonical(pair[1])
		if e1 != nil || e2 != nil || string(a) != string(b) {
			return fmt.Errorf("current access/retention/ledger differs; recapture the workspace checkpoint")
		}
	}
	return nil
}
