package recovery

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func TestPhysicalReviewIndependentProofAndNoRelease(t *testing.T) {
	publication, files := physicalAdmissionFixture(t)
	w := publication.Reference.Payload.Workspaces[0]
	p := physicalAuthorityPayload(t, publication.Reference.Payload.Origin.InstallationID, w)
	p.Members = []evidence.Member{{UserID: p.CapturedBy, IdentityHash: evidence.Hash([]byte("unit inspector")), Active: true, Role: "admin", Sites: []string{}}}
	inputs, _, _, _ := signPhysicalCurrentAuthority(t, publication, []evidence.Payload{p})
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil {
		t.Fatal(err)
	}
	bound.Publication, err = CheckPhysicalPublication(context.Background(), publication, files, files)
	if err != nil {
		t.Fatal(err)
	}
	s := PhysicalReviewSource{SchemaVersion: 1, Kind: "noc.physical-recovery-review-source", ID: p.CaptureID, Scope: PhysicalReviewScope, Binding: bound, RecoveryID: p.CaptureID, RecoveryStartedAt: time.Now().UTC().Format(time.RFC3339Nano), GateReceiptSHA256: evidence.Hash([]byte("explicit metadata fixture")), Workspaces: []WorkspaceProof{w}, Data: publication.Reference.Payload.Data, OriginalTables: len(publication.Reference.Payload.Data.Tables), Prefixes: []RetainedPrefix{}, CapturedAt: time.Now().UTC().Format(time.RFC3339Nano), CapturedBy: "unit inspector", Reason: "metadata signatures only; no live recovery", ReferenceVerified: true, OriginalRowsVerified: true}
	if w.State == "active" {
		s.Workspaces[0].State = "suspended"
		s.Workspaces[0].Version++
	}
	for _, table := range s.Data.Tables {
		s.OriginalRows += table.Rows
		if prefixTable(table.Name) {
			s.Prefixes = append(s.Prefixes, RetainedPrefix{Name: table.Name, Rows: table.Rows})
		}
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealPhysicalReview(s, inputs, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPhysicalReview(raw, pub, evidence.Hash(raw), inputs, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(inputs); err != nil {
		t.Fatal(err)
	}
	if _, err = (VerifiedPhysicalReview{Payload: v.Payload, SHA256: v.SHA256}).Authenticated(inputs); err == nil {
		t.Fatal("public proof wrapper became authority")
	}
	if _, err = VerifyPhysicalReference(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("physical review accepted as a reference")
	}
	for name, mutate := range map[string]func(*PhysicalReviewSource){
		"release":         func(s *PhysicalReviewSource) { s.ReleaseSupported = true },
		"false-originals": func(s *PhysicalReviewSource) { s.OriginalRowsVerified = false },
		"false-reference": func(s *PhysicalReviewSource) { s.ReferenceVerified = false },
		"legacy-domain":   func(s *PhysicalReviewSource) { s.Kind = "noc.recovery-review-source"; s.SchemaVersion = 3 },
		"row-census":      func(s *PhysicalReviewSource) { s.OriginalRows++ },
		"publication":     func(s *PhysicalReviewSource) { s.Binding.Publication.BaseManifestSHA256 = strings.Repeat("f", 64) },
		"session":         func(s *PhysicalReviewSource) { s.Fence.Sessions = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			changed := s
			mutate(&changed)
			if _, err := SealPhysicalReview(changed, inputs, priv, time.Now()); err == nil {
				t.Fatal("invalid complete review signed")
			}
		})
	}
	if err := WithPhysicalReviewSnapshots(context.Background(), "invalid target", "invalid reference", PhysicalQuarantineInputs{}, PhysicalFiles{}, PhysicalFiles{}, nil); err == nil || strings.Contains(err.Error(), "connection") {
		t.Fatal("authority did not precede connection", err)
	}
}
