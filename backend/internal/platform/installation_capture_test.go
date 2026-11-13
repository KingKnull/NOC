package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func TestInstallationCurrentWorkspaceRejectsAccessControlFloorAndCensusDrift(t *testing.T) {
	f := newFixture(t)
	f.evidenceBaseline(t)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Current installation trust"}, 0, ID()))
	p := source.Payload
	p.DatabaseSchema = 20
	w := recovery.WorkspaceProof{ID: p.Workspace.ID, Name: p.Workspace.Name, State: p.Workspace.State, Version: p.Workspace.Version, ArchivedAt: p.Workspace.ArchivedAt, RetentionUntil: p.Workspace.RetentionUntil}
	target := evidence.Target{DatabaseSchema: p.DatabaseSchema, InstallationID: p.InstallationID, WorkspaceID: w.ID, WorkspaceState: w.State, Cursor: p.SourceCursor + 20, Members: p.Members, Credentials: p.Credentials, Policies: p.Policies, Holds: p.Holds, Runs: p.Runs, History: p.History, Ledger: p.Ledger}
	if err := currentInstallationWorkspace(w, p, target); err != nil {
		t.Fatal("unrelated traffic invalidated current controls", err)
	}
	edits := map[string]func(*recovery.WorkspaceProof, *evidence.Target){
		"name":    func(w *recovery.WorkspaceProof, _ *evidence.Target) { w.Name = "Renamed" },
		"state":   func(w *recovery.WorkspaceProof, _ *evidence.Target) { w.State = "suspended" },
		"version": func(w *recovery.WorkspaceProof, _ *evidence.Target) { w.Version++ },
		"floor": func(w *recovery.WorkspaceProof, _ *evidence.Target) {
			w.RetentionUntil = time.Now().Format(time.RFC3339Nano)
		},
		"future checkpoint": func(_ *recovery.WorkspaceProof, t *evidence.Target) { t.Cursor = p.SourceCursor - 1 },
		"installation":      func(_ *recovery.WorkspaceProof, t *evidence.Target) { t.InstallationID = ID() },
		"schema":            func(_ *recovery.WorkspaceProof, t *evidence.Target) { t.DatabaseSchema = 19 },
		"members":           func(_ *recovery.WorkspaceProof, t *evidence.Target) { t.Members = nil },
		"credentials":       func(_ *recovery.WorkspaceProof, t *evidence.Target) { t.Credentials = nil },
		"holds": func(_ *recovery.WorkspaceProof, t *evidence.Target) {
			t.Holds = append(t.Holds, evidence.Record{"id": ID()})
		},
		"ledger": func(_ *recovery.WorkspaceProof, t *evidence.Target) {
			t.Ledger = append(t.Ledger, evidence.Record{"id": ID()})
		},
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			ww, tt := w, target
			edit(&ww, &tt)
			if err := currentInstallationWorkspace(ww, p, tt); err == nil {
				t.Fatal("stale checkpoint accepted")
			}
		})
	}
}
func TestInstallationCaptureRequiresIndependentlyVerifiedIndexBeforeDatabaseConnection(t *testing.T) {
	f := newFixture(t)
	f.evidenceBaseline(t)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Independent index binding"}, 0, ID()))
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := evidence.Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, source.Payload.Workspace.ID+".json")
	if err = evidence.Write(path, raw); err != nil {
		t.Fatal(err)
	}
	index := recovery.CheckpointIndex{SchemaVersion: 1, Workspaces: []recovery.IndexEntry{{WorkspaceID: source.Payload.Workspace.ID, CheckpointSHA256: evidence.Hash([]byte("old checkpoint"))}}}
	_, err = CaptureInstallation(context.Background(), "invalid DSN", root, index, pub, "Review")
	if err == nil || err.Error() != "independently expected checkpoint digest mismatch" {
		t.Fatal("did not reject independent digest before database connection", err)
	}
	// Strict index decoding prevents ambiguous duplicate fields.
	var parsed recovery.CheckpointIndex
	jsonRaw, _ := json.Marshal(index)
	jsonRaw = append([]byte(`{"schema_version":1,`), jsonRaw[1:]...)
	if err = evidence.Strict(jsonRaw, &parsed); err == nil {
		t.Fatal("duplicate-key index accepted")
	}
}
