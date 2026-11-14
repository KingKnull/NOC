package logintel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func evidenceFixture(t *testing.T) (*Journal, JournalOptions, Scope, []string, AcquisitionMetadata) {
	t.Helper()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001", Sites: []string{"site-one"}}
	ids := []string{protectedTestID(2), protectedTestID(1)}
	for i, id := range ids {
		raw := []byte("exact original\r\n")
		if i == 0 {
			raw = []byte{0xff, 0x00, 0xfe, 'x', '\n'}
		}
		event := protectedTestEvent(t, id, scope.WorkspaceID, raw)
		if _, _, err := j.Put(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	metadata := AcquisitionMetadata{InstallationID: "test-installation", ActorID: "test-investigator", CaseID: "test-case", Reason: "Preserve selected incident evidence", CustodyReference: "local-custody-receipt", AcquiredAt: time.Date(2026, 11, 14, 12, 1, 0, 0, time.UTC), ExpectedEventIDs: ids}
	return j, opts, scope, ids, metadata
}
func copyEvidence(t *testing.T, bundle EvidenceBundle) EvidenceBundle {
	t.Helper()
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var copy EvidenceBundle
	if err = protectedJSON(raw, &copy); err != nil {
		t.Fatal(err)
	}
	return copy
}

func TestEvidencePreservesExactOriginalsAndSurvivesOrdinaryDeletion(t *testing.T) {
	j, opts, scope, ids, metadata := evidenceFixture(t)
	id := protectedTestID(100)
	bundle, err := j.Preserve(context.Background(), scope, id, ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Manifest.Completeness != "complete_frozen_census" || bundle.Manifest.EventCount != "2" || bundle.Manifest.Entries[0].EventID != protectedTestID(1) || len(bundle.Manifest.Custody) != 1 {
		t.Fatalf("incomplete/falsely ordered acquisition %+v", bundle.Manifest)
	}
	verified, err := VerifyEvidenceWithCensus(bundle, bundle.ManifestSHA256, ids)
	if err != nil || !verified.ContentIntegrity || !verified.OrderComplete || !verified.OriginalsComplete || !verified.InputCensusVerified || verified.SourceTruthVerified {
		t.Fatalf("verification claims wrong %+v %v", verified, err)
	}
	for _, eventID := range ids {
		if err = j.Delete(context.Background(), scope.WorkspaceID, eventID); err != nil {
			t.Fatal(err)
		}
	}
	reopened := protectedTestJournal(t, opts)
	retained, err := reopened.ReadEvidence(context.Background(), scope, id)
	if err != nil || !reflect.DeepEqual(bundle, retained) {
		t.Fatalf("retention deleted or changed preserved evidence %v", err)
	}
	for _, record := range retained.Records {
		original, err := base64.StdEncoding.DecodeString(record.OriginalBase64)
		if err != nil {
			t.Fatal(err)
		}
		if record.EventID == protectedTestID(2) && !bytes.Equal(original, []byte{0xff, 0, 0xfe, 'x', '\n'}) {
			t.Fatal("binary original was Unicode/newline normalized")
		}
	}
	usage, err := reopened.Usage(context.Background())
	if err != nil || usage.Events != 0 || usage.EvidenceEvents != 1 || usage.EvidenceBytes == 0 || usage.Bytes != usage.EvidenceBytes {
		t.Fatalf("evidence quota not separate %+v %v", usage, err)
	}
	path, _ := reopened.evidencePath(scope.WorkspaceID, id)
	ciphertext, err := os.ReadFile(path)
	if err != nil || bytes.Contains(ciphertext, []byte(metadata.Reason)) {
		t.Fatal("evidence snapshot is stored in plaintext")
	}
}

func TestEvidenceRetryIdentityAndCurrentScope(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	id := protectedTestID(100)
	bundle, err := j.Preserve(context.Background(), scope, id, ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	metadata.AcquiredAt = metadata.AcquiredAt.Add(time.Minute)
	retry, err := j.Preserve(context.Background(), scope, id, ids, metadata)
	if err != nil || !reflect.DeepEqual(bundle, retry) {
		t.Fatal("retry changed immutable acquisition", err)
	}
	changed := metadata
	changed.Reason = "different acquisition reason"
	if _, err = j.Preserve(context.Background(), scope, id, ids, changed); !errors.Is(err, ErrIdentityConflict) {
		t.Fatal("changed acquisition identity was accepted", err)
	}
	if _, err = j.ReadEvidence(context.Background(), Scope{WorkspaceID: scope.WorkspaceID, Sites: []string{"site-two"}}, id); !errors.Is(err, ErrEventNotFound) {
		t.Fatal("evidence disclosed other-site originals", err)
	}
	if _, err = j.ReadEvidence(context.Background(), Scope{WorkspaceID: "10000000-0000-4000-8000-000000000002"}, id); !errors.Is(err, ErrEventNotFound) {
		t.Fatal("cross-workspace evidence leaked", err)
	}
}

func TestEvidenceMissingInputAndCensusConflictPublishNothing(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	id := protectedTestID(100)
	missing := append(append([]string{}, ids...), protectedTestID(3))
	metadata.ExpectedEventIDs = missing
	if _, err := j.Preserve(context.Background(), scope, id, missing, metadata); !errors.Is(err, ErrEventNotFound) {
		t.Fatal("missing original falsely completed acquisition", err)
	}
	if _, err := j.ReadEvidence(context.Background(), scope, id); !errors.Is(err, ErrEventNotFound) {
		t.Fatal("partial evidence artifact was published")
	}
	metadata.ExpectedEventIDs = ids[:1]
	if _, err := j.Preserve(context.Background(), scope, id, ids, metadata); err == nil {
		t.Fatal("independent census mismatch accepted")
	}
	usage, err := j.Usage(context.Background())
	if err != nil || usage.EvidenceEvents != 0 {
		t.Fatal("failed input/census consumed evidence reservation", err)
	}
}

func TestEvidenceMissingReorderedChangedAndTruncatedRecordsFail(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	bundle, err := j.Preserve(context.Background(), scope, protectedTestID(100), ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"missing", "reordered", "duplicate", "original", "snapshot", "truncated", "manifest", "chain"} {
		t.Run(mutation, func(t *testing.T) {
			changed := copyEvidence(t, bundle)
			switch mutation {
			case "missing":
				changed.Records = changed.Records[:1]
			case "reordered":
				changed.Records[0], changed.Records[1] = changed.Records[1], changed.Records[0]
			case "duplicate":
				changed.Records[1] = changed.Records[0]
			case "original":
				changed.Records[0].OriginalBase64 = base64.StdEncoding.EncodeToString([]byte("tampered"))
			case "snapshot":
				changed.Records[0].NormalizedBase64 = base64.StdEncoding.EncodeToString([]byte("{}"))
			case "truncated":
				changed.Records[0].NormalizedBase64 = changed.Records[0].NormalizedBase64[:5]
			case "manifest":
				changed.Manifest.Reason = "rewritten"
			case "chain":
				changed.Manifest.Entries[1].PreviousHash = ""
			}
			if _, err := VerifyEvidence(changed, bundle.ManifestSHA256); err == nil {
				t.Fatal("changed artifact was verified")
			}
		})
	}
}

func TestEvidenceIndependentCensusDetectsSelfConsistentOmission(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	metadata.ExpectedEventIDs = nil
	bundle, err := j.Preserve(context.Background(), scope, protectedTestID(100), ids[:1], metadata)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyEvidence(bundle, bundle.ManifestSHA256)
	if err != nil || verified.InputCensusVerified || bundle.Manifest.Completeness != "selected_ids_only" {
		t.Fatal("manifest self-reported selection became independently complete", err)
	}
	if _, err := VerifyEvidenceWithCensus(bundle, bundle.ManifestSHA256, ids); err == nil {
		t.Fatal("self-consistent omission escaped independent census verification")
	}
}

func TestEvidenceOfflineSignatureTrustAndContext(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	bundle, err := j.Preserve(context.Background(), scope, protectedTestID(100), ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := metadata.AcquiredAt.Add(time.Hour)
	envelope, err := SealEvidence(bundle, private, now)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SignedEvidenceBytes(envelope)
	if err != nil {
		t.Fatal(err)
	}
	expected := evidenceHash(raw)
	verified, err := VerifySignedEvidence(envelope, public, expected, now)
	if err != nil || !verified.SignatureVerified || verified.InputCensusVerified || verified.SourceTruthVerified {
		t.Fatalf("signature trust result wrong %+v %v", verified, err)
	}
	wrongPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifySignedEvidence(envelope, wrongPublic, expected, now); err == nil {
		t.Fatal("bundled key identity overrode independent trusted key")
	}
	if _, err := VerifySignedEvidence(envelope, public, "", now); err == nil {
		t.Fatal("signature accepted without independently expected artifact digest")
	}
	changed := envelope
	changed.Context = "other/signing/purpose"
	changedRaw, _ := SignedEvidenceBytes(changed)
	if _, err := VerifySignedEvidence(changed, public, evidenceHash(changedRaw), now); err == nil {
		t.Fatal("signature purpose was not bound")
	}
	changed = envelope
	changed.Signature = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0}, ed25519.SignatureSize))
	changedRaw, _ = SignedEvidenceBytes(changed)
	if _, err := VerifySignedEvidence(changed, public, evidenceHash(changedRaw), now); err == nil {
		t.Fatal("tampered signature accepted")
	}
	parsed, err := ParseSignedEvidence(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = VerifySignedEvidence(parsed, public, expected, now); err != nil {
		t.Fatal("offline typed round trip altered signature", err)
	}
}

func TestEvidenceParserRejectsDuplicateKeysUnknownFieldsAndInvalidUTF8(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	bundle, err := j.Preserve(context.Background(), scope, protectedTestID(100), ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(bundle)
	duplicate := append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"manifest_sha256":"duplicate"}`)...)
	if _, err := ParseEvidence(duplicate); err == nil {
		t.Fatal("ambiguous evidence JSON was accepted")
	}
	unknown := append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"unknown":"field"}`)...)
	if _, err := ParseEvidence(unknown); err == nil {
		t.Fatal("unsupported evidence field accepted")
	}
	invalid := append(append([]byte{}, raw...), 0xff)
	if _, err := ParseEvidence(invalid); err == nil {
		t.Fatal("invalid UTF-8 evidence accepted")
	}
}

func TestEvidenceManifestJCSStringSubset(t *testing.T) {
	value := map[string]any{"\ue000": "BMP", "\U0001f600": "supplementary", "text": "<>&\u2028\u2029\n"}
	raw, err := canonicalLogJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"text\":\"<>&\u2028\u2029\\n\",\"😀\":\"supplementary\",\"\ue000\":\"BMP\"}"
	if string(raw) != want {
		t.Fatalf("JCS string/key ordering mismatch got=%q want=%q", raw, want)
	}
	if _, err := canonicalLogJSON(map[string]any{"count": 9007199254740993}); err == nil {
		t.Fatal("non-string quantity escaped exact metadata schema")
	}
	if _, err := canonicalLogJSON(map[string]any{"text": string([]byte{0xff})}); err == nil {
		t.Fatal("invalid source UTF-8 silently normalized in manifest")
	}
}

func TestEvidenceFrozenQueryRejectsOutOfScopeEvents(t *testing.T) {
	j, _, scope, ids, metadata := evidenceFixture(t)
	metadata.Query = "severity:critical"
	metadata.From = metadata.AcquiredAt.Add(-time.Hour)
	metadata.To = metadata.AcquiredAt.Add(time.Hour)
	metadata.AsOf = metadata.AcquiredAt
	if _, err := j.Preserve(context.Background(), scope, protectedTestID(100), ids, metadata); err == nil {
		t.Fatal("evidence manifest claimed a query its events did not match")
	}
}

func TestEvidenceProtectedSnapshotRetainsExactNumericOriginal(t *testing.T) {
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001", Sites: []string{"site-one"}}
	id := protectedTestID(1)
	raw := []byte(`{"message":"exact","counter":18446744073709551615}`)
	event := protectedTestEvent(t, id, scope.WorkspaceID, raw)
	if _, _, err := j.Put(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	metadata := AcquisitionMetadata{InstallationID: "installation", ActorID: "actor", Reason: "exact counter evidence", AcquiredAt: event.ReceivedTimestamp}
	bundle, err := j.Preserve(context.Background(), scope, protectedTestID(100), []string{id}, metadata)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := base64.StdEncoding.DecodeString(bundle.Records[0].NormalizedBase64)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(snapshot), "18446744073709551615") {
		t.Fatal("snapshot rounded uint64 counter")
	}
}
