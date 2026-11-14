package collectorauth

import (
	"crypto/ed25519"
	"encoding/json"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fixtureSource(t *testing.T) (Source, []byte, ed25519.PrivateKey, time.Time) {
	t.Helper()
	now := time.Now().UTC()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	id := "10000000-0000-4000-8000-000000000001"
	other := "20000000-0000-4000-8000-000000000002"
	hash := strings.Repeat("a", 64)
	plan, _ := json.Marshal(Plan{Format: "collector-quarantine-plan-v1", ArchiveSHA256: hash, ManifestSHA256: hash, ConfigurationSHA256: hash, LocalFenceSHA256: hash, SelectionSHA256: hash, NativeRecordCount: 2, QuarantineRecordCount: 1, ReplayRecordCount: 1, Disposition: "quarantine_selected", CustodyReference: "fixture only"})
	challenge, _ := json.Marshal(Challenge{Format: "collector-host-challenge-v1", ID: id, Operation: "quarantine", CollectorID: id, Revision: hash, ConfigurationSHA256: hash, BinarySHA256: hash, RepairID: id, FenceNonce: id, FenceSHA256: hash, FenceObservationSHA256: hash, BootID: id, Locks: Locks{Coordination: [2]uint64{5, 1}, Lease: [2]uint64{5, 2}}, CreatedAt: now.Format(time.RFC3339Nano), ExpiresAt: now.Add(Lifetime).Format(time.RFC3339Nano)})
	binding := Binding{WorkspaceID: id, CollectorID: id, Site: "Tripoli", AssetID: id, SourceAssetID: "host-1", DefinitionSHA256: hash, CredentialFingerprint: hash, ProfileSHA256: hash}
	b, _ := json.Marshal(binding)
	source := Source{Kind: SourceKind, ID: id, InstallationID: id, DatabaseSchema: dbschema.Current, Operation: "quarantine", RepairID: id, SourceVersion: 3, RepairGeneration: 1, Binding: binding, BindingSHA256: evidence.Hash(b), PlanJSON: string(plan), PlanSHA256: evidence.Hash(plan), ChallengeJSON: string(challenge), ChallengeSHA256: evidence.Hash(challenge), RequestedBy: id, ProposerID: id, ApproverID: other, ApprovedAt: now.Add(-time.Minute).Format(time.RFC3339Nano), ApprovalExpiresAt: now.Add(time.Hour - time.Minute).Format(time.RFC3339Nano), CapturedAt: now.Format(time.RFC3339Nano), ExpiresAt: now.Add(Lifetime).Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(source)
	if _, err := ParseSource(raw, now); err != nil {
		t.Fatal(err)
	}
	return source, raw, key, now
}

func TestCollectorAuthoritySignaturePreservesExactPayloadAndRequiresCurrentClaim(t *testing.T) {
	source, raw, key, now := fixtureSource(t)
	raw = append([]byte(" \n"), raw...)
	sealed, err := Seal(raw, key, now)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(sealed, key.Public().(ed25519.PublicKey), evidence.Hash(sealed), now)
	if err != nil {
		t.Fatal(err)
	}
	if verified.Source.PlanJSON != source.PlanJSON || verified.Source.ChallengeJSON != source.ChallengeJSON || !verified.CurrentAuthorityClaimRequired {
		t.Fatal("bytes or current-claim requirement lost")
	}
	var envelope envelope
	_ = json.Unmarshal(sealed, &envelope)
	envelope.Kind = "noc.retention-checkpoint"
	changed, _ := json.Marshal(envelope)
	if _, err := Verify(changed, key.Public().(ed25519.PublicKey), evidence.Hash(changed), now); err == nil {
		t.Fatal("foreign signing domain accepted")
	}
}
func TestCollectorAuthorityRejectsTamperWrongKeyAndEnvelopeDigest(t *testing.T) {
	_, raw, key, now := fixtureSource(t)
	sealed, _ := Seal(raw, key, now)
	public := key.Public().(ed25519.PublicKey)
	wrong, _, _ := ed25519.GenerateKey(nil)
	for _, test := range []struct {
		raw  []byte
		key  ed25519.PublicKey
		hash string
	}{{sealed, wrong, evidence.Hash(sealed)}, {sealed, public, strings.Repeat("f", 64)}, {[]byte(strings.Replace(string(sealed), "\"signature\":\"", "\"signature\":\"A", 1)), public, ""}} {
		if test.hash == "" {
			test.hash = evidence.Hash(test.raw)
		}
		if _, err := Verify(test.raw, test.key, test.hash, now); err == nil {
			t.Fatal("changed identity accepted")
		}
	}
}
func TestCollectorAuthorityRejectsMissingNullAliasDuplicateAndNestedShape(t *testing.T) {
	_, raw, _, now := fixtureSource(t)
	schemaField := "\"database_schema\":" + strconv.Itoa(dbschema.Current)
	for _, changed := range []string{strings.Replace(string(raw), schemaField+",", "", 1), strings.Replace(string(raw), schemaField, "\"database_schema\":null", 1), strings.Replace(string(raw), schemaField, "\"Database_Schema\":"+strconv.Itoa(dbschema.Current), 1), strings.Replace(string(raw), schemaField, schemaField+","+schemaField, 1), strings.Replace(string(raw), "\"credential_generation\":0", "\"Credential_Generation\":0", 1), string(raw) + "{}"} {
		if changed == string(raw) {
			t.Fatal("malformed fixture did not change its source")
		}
		if _, err := ParseSource([]byte(changed), now); err == nil {
			t.Fatal("ambiguous authority accepted", changed)
		}
	}
}
func TestCollectorAuthorityRejectsExpiredFutureAndOverlongClocks(t *testing.T) {
	source, raw, key, now := fixtureSource(t)
	sealed, _ := Seal(raw, key, now)
	if _, err := Verify(sealed, key.Public().(ed25519.PublicKey), evidence.Hash(sealed), now.Add(Lifetime)); err == nil {
		t.Fatal("expired signed source accepted")
	}
	for _, field := range []string{"capture", "expiry", "approval", "signature"} {
		changed := source
		switch field {
		case "capture":
			changed.CapturedAt = now.Add(time.Second).Format(time.RFC3339Nano)
		case "expiry":
			changed.ExpiresAt = now.Add(Lifetime + time.Second).Format(time.RFC3339Nano)
		case "approval":
			changed.ApprovalExpiresAt = now.Format(time.RFC3339Nano)
		case "signature":
			signed, _ := Seal(raw, key, now.Add(time.Second))
			if _, err := Verify(signed, key.Public().(ed25519.PublicKey), evidence.Hash(signed), now); err == nil {
				t.Fatal("future signature")
			}
			continue
		}
		raw, _ := json.Marshal(changed)
		if _, err := Seal(raw, key, now); err == nil {
			t.Fatal("invalid clock", field)
		}
	}
}
func TestCollectorAuthorityChallengeAndPlanBindingsCannotBeSubstituted(t *testing.T) {
	source, _, key, now := fixtureSource(t)
	for _, field := range []string{"plan", "challenge", "revision", "nonce", "locks", "configuration", "proposer", "reported"} {
		changed := source
		var challenge Challenge
		_ = json.Unmarshal([]byte(changed.ChallengeJSON), &challenge)
		switch field {
		case "plan":
			changed.PlanJSON += " "
		case "challenge":
			changed.ChallengeJSON += " "
		case "revision":
			challenge.Revision = strings.Repeat("b", 64)
		case "nonce":
			challenge.FenceNonce = "bad"
		case "locks":
			challenge.Locks.Lease = challenge.Locks.Coordination
		case "configuration":
			challenge.ConfigurationSHA256 = strings.Repeat("b", 64)
		case "proposer":
			changed.ProposerID = changed.ApproverID
		case "reported":
			changed.ExecutionSHA256 = strings.Repeat("a", 64)
		}
		if field != "challenge" {
			c, _ := json.Marshal(challenge)
			changed.ChallengeJSON = string(c)
			changed.ChallengeSHA256 = evidence.Hash(c)
		}
		raw, _ := json.Marshal(changed)
		if _, err := Seal(raw, key, now); err == nil {
			t.Fatal("substituted binding", field)
		}
	}
}
func TestCollectorAuthorityReleaseRequiresIndependentCurrentReviewer(t *testing.T) {
	source, _, key, now := fixtureSource(t)
	source.Operation = "release"
	source.RequestedBy = source.ApproverID
	source.ReleasedBy = source.ApproverID
	source.ExecutorID = source.ProposerID
	source.ExecutionSHA256 = strings.Repeat("f", 64)
	source.ReleasedAt = now.Format(time.RFC3339Nano)
	var challenge Challenge
	_ = json.Unmarshal([]byte(source.ChallengeJSON), &challenge)
	challenge.Operation = "release"
	c, _ := json.Marshal(challenge)
	source.ChallengeJSON = string(c)
	source.ChallengeSHA256 = evidence.Hash(c)
	raw, _ := json.Marshal(source)
	if _, err := Seal(raw, key, now); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{source.ProposerID, source.ExecutorID} {
		changed := source
		changed.ReleasedBy = actor
		changed.RequestedBy = actor
		raw, _ := json.Marshal(changed)
		if _, err := Seal(raw, key, now); err == nil {
			t.Fatal("self release signed")
		}
	}
}

func TestCollectorAuthorityReleasePreservesOriginalPlanWithFreshObservation(t *testing.T) {
	source, _, key, initial := fixtureSource(t)
	now := initial.Add(10 * time.Minute)
	source.Operation = "release"
	source.RequestedBy, source.ReleasedBy = source.ApproverID, source.ApproverID
	source.ExecutorID = source.ProposerID
	source.ExecutionSHA256 = strings.Repeat("f", 64)
	source.ReleasedAt, source.CapturedAt = now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano)
	source.ExpiresAt = now.Add(Lifetime).Format(time.RFC3339Nano)
	var challenge Challenge
	_ = json.Unmarshal([]byte(source.ChallengeJSON), &challenge)
	challenge.Operation = "release"
	challenge.FenceObservationSHA256 = strings.Repeat("b", 64)
	challenge.CreatedAt, challenge.ExpiresAt = source.CapturedAt, source.ExpiresAt
	c, _ := json.Marshal(challenge)
	source.ChallengeJSON, source.ChallengeSHA256 = string(c), evidence.Hash(c)
	raw, _ := json.Marshal(source)
	sealed, err := Seal(raw, key, now)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(sealed, key.Public().(ed25519.PublicKey), evidence.Hash(sealed), now)
	if err != nil || verified.Source.PlanSHA256 != source.PlanSHA256 || verified.Source.PlanJSON != source.PlanJSON || !verified.CurrentAuthorityClaimRequired {
		t.Fatal("fresh release observation lost original plan/current claim", err)
	}
	for _, scenario := range []string{"quarantine", "expired", "repair", "plan", "missing_report"} {
		changed := source
		ch := challenge
		switch scenario {
		case "quarantine":
			changed.Operation, ch.Operation = "quarantine", "quarantine"
			changed.RequestedBy = changed.ProposerID
			changed.ExecutionSHA256, changed.ExecutorID, changed.ReleasedBy, changed.ReleasedAt = "", "", "", ""
		case "expired":
			ch.CreatedAt, ch.ExpiresAt = initial.Format(time.RFC3339Nano), initial.Add(Lifetime).Format(time.RFC3339Nano)
		case "repair":
			ch.RepairID = changed.ApproverID
		case "plan":
			changed.PlanJSON += " "
		case "missing_report":
			changed.ExecutionSHA256 = ""
		}
		c, _ := json.Marshal(ch)
		changed.ChallengeJSON, changed.ChallengeSHA256 = string(c), evidence.Hash(c)
		raw, _ := json.Marshal(changed)
		if _, err := Seal(raw, key, now); err == nil {
			t.Fatal("invalid release/quarantine evidence", scenario)
		}
	}
}
