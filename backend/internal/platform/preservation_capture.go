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

func preservationCheckpoints(installation recovery.VerifiedInstallation, directory string, key ed25519.PublicKey) (recovery.InstallationSource, map[string]evidence.Verified, error) {
	i, err := installation.Authenticated()
	if err != nil {
		return i, nil, err
	}
	if directory == "" || len(key) != ed25519.PublicKeySize {
		return i, nil, fmt.Errorf("complete current checkpoint directory and independent public key required")
	}
	out := map[string]evidence.Verified{}
	total := 0
	for _, w := range i.Workspaces {
		if w.CheckpointKeyID != evidence.Hash(key) {
			return i, nil, fmt.Errorf("current-content checkpoint signing trust differs")
		}
		raw, err := evidence.Read(filepath.Join(directory, w.ID+".json"))
		if err != nil {
			return i, nil, err
		}
		total += len(raw)
		if total > recovery.MaxCheckpointBytes {
			return i, nil, fmt.Errorf("complete current-content checkpoint byte budget exceeded")
		}
		v, err := evidence.Verify(raw, key, w.CheckpointSHA256, time.Now())
		if err != nil {
			return i, nil, err
		}
		p := v.Payload
		if p.InstallationID != i.InstallationID || p.DatabaseSchema != dbschema.Current || p.Workspace.ID != w.ID || p.Workspace.Name != w.Name || p.Workspace.State != w.State || p.Workspace.Version != w.Version || !sameReviewTime(p.Workspace.ArchivedAt, w.ArchivedAt) || !sameReviewTime(p.Workspace.RetentionUntil, w.RetentionUntil) || p.CaptureID != w.CaptureID || p.CapturedAt != w.CapturedAt || p.SourceCursor != w.SourceCursor || v.PayloadSHA256 != w.PayloadSHA256 {
			return i, nil, fmt.Errorf("current-content indexed checkpoint/source binding differs")
		}
		out[w.ID] = v
	}
	return i, out, nil
}

// ValidatePreservationOrigins is suitable for offline signing. It checks the
// complete source/backup/installation/checkpoint signature chain without
// substituting target assertions for independent current trust.
func ValidatePreservationOrigins(source recovery.PreservationCapture, backup recovery.VerifiedBackup, installation recovery.VerifiedInstallation, directory string, key ed25519.PublicKey) error {
	if err := source.Matches(backup, installation); err != nil {
		return err
	}
	_, _, err := preservationCheckpoints(installation, directory, key)
	return err
}

// CapturePreservation performs complete current source validation in the same
// snapshot whose full schema/table data is fingerprinted and sent to pg_dump.
// All raw supported tables go into the archive; nothing is projected out of it.
func CapturePreservation(ctx context.Context, dsn string, o recovery.BackupOptions, installation recovery.VerifiedInstallation, directory string, key ed25519.PublicKey, reason string) (recovery.PreservationCapture, error) {
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return recovery.PreservationCapture{}, fmt.Errorf("current-content preservation reason requires 1–4000 bytes")
	}
	i, checkpoints, err := preservationCheckpoints(installation, directory, key)
	if err != nil {
		return recovery.PreservationCapture{}, err
	}
	inspect := func(ctx context.Context, tx pgx.Tx, b recovery.BackupSource) (recovery.PreservationContext, error) {
		return capturePreservationSnapshot(ctx, tx, b, i, checkpoints, installation.SHA256, reason)
	}
	return recovery.CapturePreservationBackup(ctx, dsn, o, inspect)
}

func capturePreservationSnapshot(ctx context.Context, tx pgx.Tx, b recovery.BackupSource, i recovery.InstallationSource, checkpoints map[string]evidence.Verified, installationDigest, reason string) (recovery.PreservationContext, error) {
	var out recovery.PreservationContext
	if b.InstallationID != i.InstallationID || b.DatabaseSchema != i.DatabaseSchema || len(b.Workspaces) != len(i.Workspaces) {
		return out, fmt.Errorf("current-content source archive/installation census differs")
	}
	out = recovery.PreservationContext{InstallationManifestSHA256: installationDigest, Reason: reason, Workspaces: []recovery.CurrentWorkspace{}}
	for n, w := range b.Workspaces {
		if w.ID != i.Workspaces[n].ID {
			return out, fmt.Errorf("current-content source has missing/extra workspace")
		}
		v := checkpoints[w.ID]
		witness, err := currentWorkspaceCaptureTx(ctx, tx, w, v, b.InstallationID, b.DatabaseSchema)
		if err != nil {
			return out, err
		}
		a, e1 := evidence.Canonical(witness)
		c, e2 := evidence.Canonical(i.Workspaces[n])
		if e1 != nil || e2 != nil || string(a) != string(c) {
			return out, fmt.Errorf("current-content workspace differs from independently signed installation")
		}
		target, err := inspectRecoveryTargetTx(ctx, tx, v.Payload)
		if err != nil {
			return out, err
		}
		if err = currentPreservationTargets(v.Payload, target); err != nil {
			return out, err
		}
		raw, err := json.Marshal(v.Payload)
		if err != nil {
			return out, err
		}
		for _, query := range []string{ReviewControlsSQL, ReviewDeletionSQL} {
			var mismatch bool
			if err = tx.QueryRow(ctx, query, w.ID, raw).Scan(&mismatch); err != nil {
				return out, err
			}
			if mismatch {
				return out, fmt.Errorf("current-content raw control/history/ledger/deletion source differs")
			}
		}
		out.Workspaces = append(out.Workspaces, witness)
	}
	return out, nil
}

func currentPreservationTargets(p evidence.Payload, t evidence.Target) error {
	if t.InstallationID != p.InstallationID || t.DatabaseSchema != dbschema.Current || t.WorkspaceID != p.Workspace.ID {
		return fmt.Errorf("current-content preservation target domain differs")
	}
	for _, h := range p.Holds {
		if evidence.Text(h, "state") == "released" || evidence.Text(h, "target_kind") == "workspace" {
			continue
		}
		found := false
		for _, id := range t.Targets[evidence.Text(h, "target_kind")] {
			if id == evidence.Text(h, "target_id") {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("current-content protected target is absent from source snapshot")
		}
	}
	return nil
}
