package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func TestPreservationCurrentCheckpointAuthenticationBeforeConnectionAndArchive(t *testing.T) {
	_, inputs, dir, key := reviewOriginFixture(t)
	archive := filepath.Join(t.TempDir(), "current-content")
	if _, err := CapturePreservation(context.Background(), "invalid PostgreSQL DSN", recovery.BackupOptions{Directory: archive}, inputs.Installation, dir, key, "Current preservation"); err == nil {
		t.Fatal("invalid database connected")
	}
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Fatal("failed capture left partial bundle")
	}
	path := filepath.Join(dir, inputs.Installation.Payload.Workspaces[0].ID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(raw, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = CapturePreservation(context.Background(), "invalid PostgreSQL DSN", recovery.BackupOptions{Directory: archive}, inputs.Installation, dir, key, "Current preservation")
	if err == nil || err.Error() != "independently expected checkpoint digest mismatch" {
		t.Fatal("did not deny changed independent checkpoint first", err)
	}
	if _, err = os.Stat(archive); !os.IsNotExist(err) {
		t.Fatal("untrusted checkpoint reserved bundle")
	}
}
func TestPreservationPendingReleaseHoldAndCurrentTargetCompleteness(t *testing.T) {
	p := evidence.Payload{InstallationID: ID(), Workspace: evidence.Workspace{ID: CoreWorkspace}, Holds: []evidence.Record{{"state": "release_requested", "target_kind": "incident", "target_id": ID()}}}
	target := evidence.Target{InstallationID: p.InstallationID, DatabaseSchema: dbschema.Current, WorkspaceID: CoreWorkspace, Targets: map[string][]string{}}
	if currentPreservationTargets(p, target) == nil {
		t.Fatal("pending-release protected content absent")
	}
	target.Targets["incident"] = []string{evidence.Text(p.Holds[0], "target_id")}
	if err := currentPreservationTargets(p, target); err != nil {
		t.Fatal(err)
	}
	p.Holds[0]["state"] = "released"
	target.Targets = nil
	if err := currentPreservationTargets(p, target); err != nil {
		t.Fatal("released historic target required", err)
	}
	target.DatabaseSchema--
	if currentPreservationTargets(p, target) == nil {
		t.Fatal("obsolete schema accepted for current-content preservation")
	}
	target.DatabaseSchema = dbschema.Current
	target.InstallationID = ID()
	if currentPreservationTargets(p, target) == nil {
		t.Fatal("wrong protected source domain")
	}
}
