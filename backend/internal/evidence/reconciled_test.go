package evidence

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"noc.local/platform/internal/dbschema"
	"testing"
	"time"
)

func reconciledFixture(t *testing.T) (Verified, Target, map[string]bool) {
	t.Helper()
	p := fixturePayload(t)
	p.DatabaseSchema = dbschema.Current
	p.CapturedBy = eid(2)
	p.Members[0].Role = "operator"
	p.Members[0].Sites = []string{"Tripoli DC"}
	p.Holds = []Record{{"id": eid(11), "version": 1, "created_at": p.CapturedAt, "updated_at": p.CapturedAt, "target_kind": "asset", "target_id": eid(12), "case_ref": "LOCAL-20", "reason": "Protected investigation", "state": "active", "placed_by": eid(1), "placed_at": p.CapturedAt}}
	source, err := NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := Verify(raw, pub, Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	batches, err := DeletedBatches(p)
	if err != nil {
		t.Fatal(err)
	}
	target := Target{DatabaseSchema: dbschema.Current, InstallationID: p.InstallationID, WorkspaceID: p.Workspace.ID, WorkspaceState: "suspended", Cursor: p.SourceCursor, Members: p.Members, Credentials: p.Credentials, Policies: p.Policies, Holds: p.Holds, Runs: p.Runs, History: p.History, Ledger: p.Ledger, Batches: batches, Targets: map[string][]string{"asset": {eid(12)}}}
	flags := map[string]bool{eid(1): true, eid(2): true}
	return v, target, flags
}
func TestReconciledMetadataChecksPhysicalRevocationAndRestrictiveRoleSiteAuthority(t *testing.T) {
	v, target, flags := reconciledFixture(t)
	if err := ReconciledMetadata(v, target, flags); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Target, map[string]bool){
		"role expansion":                       func(t *Target, _ map[string]bool) { t.Members[0].Role = "admin" },
		"site expansion":                       func(t *Target, _ map[string]bool) { t.Members[0].Sites = []string{"Tripoli DC", "Benghazi"} },
		"unlimited scope":                      func(t *Target, _ map[string]bool) { t.Members[0].Sites = []string{} },
		"duplicate site":                       func(t *Target, _ map[string]bool) { t.Members[0].Sites = []string{"Tripoli DC", "Tripoli DC"} },
		"changed identity":                     func(t *Target, _ map[string]bool) { t.Members[0].IdentityHash = Hash([]byte("new identity")) },
		"inactive identity enabled membership": func(t *Target, _ map[string]bool) { t.Members[0].Active = false },
		"active identity disabled membership":  func(_ *Target, f map[string]bool) { f[eid(1)] = false },
		"missing physical row":                 func(_ *Target, f map[string]bool) { delete(f, eid(1)) },
		"extra physical row":                   func(_ *Target, f map[string]bool) { f[eid(90)] = false },
		"unknown active member": func(t *Target, f map[string]bool) {
			t.Members[0].UserID = eid(90)
			delete(f, eid(1))
			f[eid(90)] = true
		},
		"active credential": func(t *Target, _ map[string]bool) { t.Credentials[0].Active = true },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(target)
			var changed Target
			if err := Strict(raw, &changed); err != nil {
				t.Fatal(err)
			}
			f := map[string]bool{}
			for k, v := range flags {
				f[k] = v
			}
			edit(&changed, f)
			if ReconciledMetadata(v, changed, f) == nil {
				t.Fatal("authority drift accepted")
			}
		})
	}
	// Revoked identities may remain linked to operational history, but their
	// membership must also be physically disabled.
	raw, _ := json.Marshal(target)
	var revoked Target
	Strict(raw, &revoked)
	revoked.Members[0].Active = false
	flags[eid(1)] = false
	if err := ReconciledMetadata(v, revoked, flags); err != nil {
		t.Fatal("retained inactive relationship rejected", err)
	}
	revoked.Members[0].UserID = eid(90)
	delete(flags, eid(1))
	flags[eid(90)] = false
	if err := ReconciledMetadata(v, revoked, flags); err != nil {
		t.Fatal("revoked uncaptured relationship rejected", err)
	}
}
func TestReconciledMetadataRejectsChangedRetentionMissingHoldAndCompactionProof(t *testing.T) {
	v, target, flags := reconciledFixture(t)
	for name, edit := range map[string]func(*Target){
		"installation":             func(t *Target) { t.InstallationID = eid(90) },
		"newer cursor":             func(t *Target) { t.Cursor++ },
		"active workspace":         func(t *Target) { t.WorkspaceState = "active" },
		"policy changed":           func(t *Target) { t.Policies[0]["version"] = 9 },
		"hold missing":             func(t *Target) { t.Holds = nil },
		"ledger missing":           func(t *Target) { t.Ledger = nil },
		"protected content absent": func(t *Target) { t.Targets = nil },
		"new history":              func(t *Target) { t.History = []Record{{"id": eid(90)}} },
		"wrong compaction":         func(t *Target) { t.Batches[0].CompactedRunID = eid(90) },
		"changed body hash":        func(t *Target) { t.Batches[0].PayloadHash = Hash([]byte("changed")) },
		"changed original count":   func(t *Target) { t.Batches[0].ItemCount++ },
		"duplicate batch":          func(t *Target) { t.Batches = append(t.Batches, t.Batches[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(target)
			var changed Target
			Strict(raw, &changed)
			edit(&changed)
			if ReconciledMetadata(v, changed, flags) == nil {
				t.Fatal("changed metadata accepted")
			}
		})
	}
	// A historically deleted batch may have been absent from the older backup.
	target.Batches = nil
	if err := ReconciledMetadata(v, target, flags); err != nil {
		t.Fatal("authorized absent batch rejected", err)
	}
	v.Payload.Policies[0]["name"] = "tampered"
	if ReconciledMetadata(v, target, flags) == nil {
		t.Fatal("mutated provenance accepted")
	}
}
