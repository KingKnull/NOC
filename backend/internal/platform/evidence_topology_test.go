package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

func TestEvidenceTopologyCaptureRealGovernedProfilesLaterRevocationAndNoSourceMutation(t *testing.T) {
	f := newTopologyFixture(t)
	f.evidenceBaseline(t)
	ctx := context.Background()
	var before []byte
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		c, err := tx.Get(ctx, "connectors", f.connector)
		if err != nil {
			return err
		}
		c["unknown_preserved"] = Object{"nested": "private original retained"}
		if err = tx.Put(ctx, "connectors", c, Num(c, "version")); err != nil {
			return err
		}
		c, err = tx.Get(ctx, "connectors", f.connector)
		before = Marshal(c)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Exact governance before revocation"}, 0, ID()))
	if source.Payload.SchemaVersion != 2 || source.Payload.TopologyConnectors == nil {
		t.Fatal("capture omitted schema2 vector")
	}
	var captured evidence.TopologyConnector
	for _, c := range *source.Payload.TopologyConnectors {
		if c.ConnectorID == f.connector {
			captured = c
		}
	}
	if len(captured.Profiles) != 1 || evidence.Text(captured.Profiles[0], "state") != "approved" || evidence.Number(captured.Profiles[0], "version") != 2 {
		t.Fatal("actual governed profile not captured", captured)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		c, err := tx.Get(ctx, "connectors", f.connector)
		if string(Marshal(c)) != string(before) {
			t.Fatal("capture changed complete connector original")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	restore := f.asUser(t, Str(f.Profile, "approved_by"))
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/topology/profiles/"+Str(f.Profile, "id")+"/revoke", Object{"reason": "Later original observer revocation"}, Num(f.Profile, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	current := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Carry later revocation"}, 0, ID()))
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := evidence.Seal(current, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := evidence.Verify(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = verifiedRecovery(v); err != nil {
		t.Fatal("valid schema2 provenance rejected before real target inspection", err)
	}
	target := evidence.Target{DatabaseSchema: dbschema.Current, InstallationID: current.Payload.InstallationID, WorkspaceID: CoreWorkspace, WorkspaceState: "suspended", Cursor: source.Payload.SourceCursor, Members: source.Payload.Members, TopologyConnectors: *source.Payload.TopologyConnectors, TopologyObservers: []evidence.TopologyObserver{{AssetID: f.Observer, ConnectorID: f.connector, Site: captured.Site}}, Targets: map[string][]string{}}
	plan, err := evidence.BuildPlan(v, target)
	if err != nil || !plan.Compatible {
		t.Fatal("later real API revocation did not extend restored authority", err, plan)
	}
	found := false
	for _, a := range plan.Actions {
		if a.Kind == "import_topology_profile" && a.ID == Str(f.Profile, "id") {
			found = true
		}
	}
	if !found {
		t.Fatal("later revocation import action missing")
	}
}

func TestEvidenceTopologyCaptureRejectsInvalidOriginalWithoutCheckpointAuditOrCache(t *testing.T) {
	f := newTopologyFixture(t)
	f.evidenceBaseline(t)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		c, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		profiles, err := topologyProfiles(c)
		if err != nil {
			return err
		}
		profiles[0]["profile_hash"] = evidence.Hash([]byte("invalid immutable definition hash"))
		c["topology_profiles"] = profiles
		// Direct harness corruption represents a restored invalid original; normal
		// governance APIs cannot modify this immutable definition.
		tx.mem.Rows[CoreWorkspace]["connectors"][f.connector] = c
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	audit, cache := len(f.store.mem.Audit[CoreWorkspace]), len(f.store.mem.Mutations)
	f.store.mu.Unlock()
	r := f.keyed(retentionPath("checkpoints"), Object{"reason": "Invalid originals cannot be signed"}, 0, ID())
	if r.Code != 400 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.store.mu.Lock()
	defer f.store.mu.Unlock()
	if len(f.store.mem.EvidenceCheckpoints) != 0 || len(f.store.mem.Audit[CoreWorkspace]) != audit || len(f.store.mem.Mutations) != cache {
		t.Fatal("failed governance capture committed source/audit/cache")
	}
}
