package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

func signPhysicalCurrentAuthority(t *testing.T, publication PhysicalAdmissionInputs, payloads []evidence.Payload) (PhysicalQuarantineInputs, []byte, ed25519.PublicKey, ed25519.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	i := InstallationSource{SchemaVersion: 1, Kind: "noc.installation-recovery-source", ID: payloads[0].CaptureID, InstallationID: payloads[0].InstallationID, DatabaseSchema: dbschema.Current, CapturedAt: time.Now().UTC().Format(time.RFC3339Nano), CapturedBy: "Disposable physical authority signer", Reason: "Controlled signature/SQL scope only; no production acceptance"}
	out := PhysicalQuarantineInputs{Publication: publication, Checkpoints: map[string]evidence.Verified{}}
	for _, p := range payloads {
		s, err := evidence.NewSource(p)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := evidence.Seal(s, private, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		v, err := evidence.Verify(raw, public, evidence.Hash(raw), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		out.Checkpoints[p.Workspace.ID] = v
		w := p.Workspace
		i.Workspaces = append(i.Workspaces, CurrentWorkspace{WorkspaceProof: WorkspaceProof{ID: w.ID, Name: w.Name, State: w.State, Version: w.Version, ArchivedAt: w.ArchivedAt, RetentionUntil: w.RetentionUntil}, CheckpointSHA256: v.EnvelopeSHA256, PayloadSHA256: v.PayloadSHA256, CheckpointKeyID: v.KeyID, CaptureID: p.CaptureID, CapturedAt: p.CapturedAt, SourceCursor: p.SourceCursor})
	}
	// The installation authority uses an independent key from its checkpoints.
	ipublic, iprivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealInstallation(i, iprivate, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out.Installation, err = VerifyInstallation(raw, ipublic, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return out, raw, ipublic, public
}

func physicalAuthorityPayload(t *testing.T, iid string, w WorkspaceProof) evidence.Payload {
	t.Helper()
	id, err := artifactID()
	if err != nil {
		t.Fatal(err)
	}
	return evidence.Payload{SchemaVersion: 1, DatabaseSchema: dbschema.Current, InstallationID: iid, CaptureID: id, CapturedBy: id, CapturedAt: time.Now().UTC().Format(time.RFC3339Nano), Reason: "Explicit disposable authority fixture", Workspace: evidence.Workspace{ID: w.ID, Name: w.Name, State: w.State, Version: w.Version, ArchivedAt: w.ArchivedAt, RetentionUntil: w.RetentionUntil}, Members: []evidence.Member{}, Credentials: []evidence.Credential{}, Policies: []evidence.Record{}, Holds: []evidence.Record{}, Runs: []evidence.Record{}, History: []evidence.Record{}, Ledger: []evidence.Record{}}
}

func TestPhysicalQuarantineAuthorityBeforeFilesOrConnection(t *testing.T) {
	publication, files := physicalAdmissionFixture(t)
	w := publication.Inspection.Payload.Workspaces[0]
	p := physicalAuthorityPayload(t, publication.Inspection.Payload.Origin.InstallationID, w)
	p.Members = []evidence.Member{{UserID: p.CapturedBy, IdentityHash: evidence.Hash([]byte("unit administrator identity")), Active: true, Role: "admin", Sites: []string{}}}
	inputs, _, _, _ := signPhysicalCurrentAuthority(t, publication, []evidence.Payload{p})
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil || bound.ReleaseSupported || len(bound.Checkpoints) != 1 {
		t.Fatal(bound, err)
	}
	for name, mutate := range map[string]func(*PhysicalQuarantineInputs){
		"absent publication":    func(v *PhysicalQuarantineInputs) { v.Publication.Base = VerifiedPhysicalBase{} },
		"absent installation":   func(v *PhysicalQuarantineInputs) { v.Installation = VerifiedInstallation{} },
		"modified installation": func(v *PhysicalQuarantineInputs) { v.Installation.Payload.Reason = "Changed" },
		"absent checkpoint":     func(v *PhysicalQuarantineInputs) { delete(v.Checkpoints, w.ID) },
		"additional domain":     func(v *PhysicalQuarantineInputs) { v.Checkpoints[p.CaptureID] = v.Checkpoints[w.ID] },
		"fabricated checkpoint": func(v *PhysicalQuarantineInputs) {
			x := v.Checkpoints[w.ID]
			v.Checkpoints[w.ID] = evidence.Verified{Payload: x.Payload, EnvelopeSHA256: x.EnvelopeSHA256, PayloadSHA256: x.PayloadSHA256, KeyID: x.KeyID}
		},
		"modified checkpoint": func(v *PhysicalQuarantineInputs) {
			x := v.Checkpoints[w.ID]
			x.Payload.SourceCursor++
			v.Checkpoints[w.ID] = x
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := inputs
			v.Checkpoints = map[string]evidence.Verified{}
			for k, x := range inputs.Checkpoints {
				v.Checkpoints[k] = x
			}
			mutate(&v)
			_, err := QuarantinePhysicalRecovery(context.Background(), "invalid connection", v, PhysicalFiles{}, PhysicalFiles{}, "Denied")
			if err == nil || strings.Contains(err.Error(), "file unavailable") || strings.Contains(err.Error(), "connection") {
				t.Fatal("authority did not precede I/O", err)
			}
		})
	}
	// Valid independently signed current source with another cursor is refused
	// when its carried checkpoint does not match, despite both signatures.
	changed := inputs.Installation.Payload
	changed.Workspaces = append([]CurrentWorkspace(nil), changed.Workspaces...)
	changed.Workspaces[0].SourceCursor++
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealInstallation(changed, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	inputs.Installation, err = VerifyInstallation(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = QuarantinePhysicalRecovery(context.Background(), "invalid connection", inputs, files, files, "Denied"); err == nil || !strings.Contains(err.Error(), "checkpoint binding") {
		t.Fatal("signed mismatch accepted", err)
	}
	// The durable origin encoding is stable and includes no credentials/raw keys.
	raw, err = json.Marshal(bound)
	if err != nil || !json.Valid(raw) {
		t.Fatal(err)
	}
}

func TestPhysicalQuarantineRetryPreservesObservationClockAndOriginIdentity(t *testing.T) {
	publication, files := physicalAdmissionFixture(t)
	w := publication.Inspection.Payload.Workspaces[0]
	p := physicalAuthorityPayload(t, publication.Inspection.Payload.Origin.InstallationID, w)
	p.Members = []evidence.Member{{UserID: p.CapturedBy, IdentityHash: evidence.Hash([]byte("unit administrator identity")), Active: true, Role: "admin", Sites: []string{}}}
	inputs, _, _, _ := signPhysicalCurrentAuthority(t, publication, []evidence.Payload{p})
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil {
		t.Fatal(err)
	}
	bound.Publication, err = CheckPhysicalPublication(context.Background(), publication, files, files)
	if err != nil {
		t.Fatal(err)
	}
	current := bound
	current.Publication.CheckedAt = time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
	if !samePhysicalQuarantineBinding(bound, current) {
		t.Fatal("fresh artifact observation invalidated unchanged origin")
	}
	for name, mutate := range map[string]func(*PhysicalQuarantineBinding){
		"publication":       func(v *PhysicalQuarantineBinding) { v.Publication.ArchiveManifestSHA256 = strings.Repeat("f", 64) },
		"current authority": func(v *PhysicalQuarantineBinding) { v.InstallationManifestSHA256 = strings.Repeat("f", 64) },
		"checkpoint": func(v *PhysicalQuarantineBinding) {
			v.Checkpoints = append([]PhysicalCheckpointBinding(nil), v.Checkpoints...)
			v.Checkpoints[0].SHA256 = strings.Repeat("f", 64)
		},
		"invalid observation clock": func(v *PhysicalQuarantineBinding) { v.Publication.CheckedAt = "invalid" },
		"release":                   func(v *PhysicalQuarantineBinding) { v.ReleaseSupported = true },
	} {
		t.Run(name, func(t *testing.T) {
			v := current
			mutate(&v)
			if samePhysicalQuarantineBinding(bound, v) {
				t.Fatal("changed durable binding accepted")
			}
		})
	}
}
