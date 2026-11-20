package agentproof

import (
	"testing"
	"time"
)

func sampleEvidence() Evidence {
	e := NewEvidence("noc-osquery-agent", "0.1.0", "linux", "amd64",
		time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC))
	e.Checks = []Check{{Name: "configuration", Pass: true}, {Name: "envelope", Pass: true}}
	return e
}

func TestEvidenceIsSealedAndCannotBeEdited(t *testing.T) {
	sealed, err := sampleEvidence().Sealed()
	if err != nil {
		t.Fatal(err)
	}
	if sealed.Digest == "" || sealed.Passed != 2 || sealed.Failed != 0 {
		t.Fatalf("sealed record: %+v", sealed)
	}
	if !VerifyEvidenceDigest(sealed) {
		t.Fatal("a freshly sealed record must verify")
	}
	// Flipping one check must invalidate the record, or the digest proves nothing.
	edited := sealed
	edited.Checks = []Check{{Name: "configuration", Pass: true}, {Name: "envelope", Pass: false}}
	if VerifyEvidenceDigest(edited) {
		t.Fatal("an edited record must not verify")
	}
	// So must adding a check that was never run.
	grown := sealed
	grown.Checks = append(append([]Check{}, sealed.Checks...), Check{Name: "transport", Pass: true})
	if VerifyEvidenceDigest(grown) {
		t.Fatal("a record with an added check must not verify")
	}
	// And so must claiming a different version.
	relabelled := sealed
	relabelled.Version = "9.9.9"
	if VerifyEvidenceDigest(relabelled) {
		t.Fatal("a relabelled record must not verify")
	}
}

func TestEvidenceScopeIsFixedAndBounded(t *testing.T) {
	e := NewEvidence("noc-zeek-sensor", "0.1.0", "linux", "amd64", time.Now())
	// The scope text is not operator-supplied, so a record cannot be made to claim
	// more than the harness proved.
	if len(e.Proves) == 0 || len(e.DoesNotProve) < 3 {
		t.Fatalf("scope must be stated in both directions: %+v", e)
	}
	sealed, err := e.Sealed()
	if err != nil {
		t.Fatal(err)
	}
	if sealed.Failed != 0 || sealed.Passed != 0 {
		t.Fatalf("no checks means no passes, never a silent success: %+v", sealed)
	}
	// Checks are ordered so two runs of the same host produce comparable records.
	e.Checks = []Check{{Name: "zeta", Pass: true}, {Name: "alpha", Pass: true}}
	ordered, err := e.Sealed()
	if err != nil {
		t.Fatal(err)
	}
	if ordered.Checks[0].Name != "alpha" {
		t.Fatalf("checks must be ordered: %+v", ordered.Checks)
	}
}
