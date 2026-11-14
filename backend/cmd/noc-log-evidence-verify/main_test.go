package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

type verifierFixture struct {
	dir     string
	now     time.Time
	journal *logintel.Journal
	bundle  logintel.EvidenceBundle
	signed  logintel.SignedEvidence
	key     ed25519.PublicKey
	private ed25519.PrivateKey
	policy  trustPolicy
	census  census
	args    []string
}

func writeTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, complete bool) verifierFixture {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(dir, "journal"), Key: bytes.Repeat([]byte{0x33}, 32), MaxBytes: 8 << 20, MaxEvents: 100})
	if err != nil {
		t.Fatal(err)
	}
	ws := "10000000-0000-4000-8000-000000000001"
	ids := []string{"20000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000002"}
	for index, id := range ids {
		raw := []byte("private password=fixture-secret\r\n")
		if index == 1 {
			raw = []byte{0xff, 0x00, 0xfe, 'a', '\n'}
		}
		event, err := logintel.Normalize(raw, logintel.NormalizeOptions{EventID: id, WorkspaceID: ws, Site: "site-one", SourceID: "30000000-0000-4000-8000-000000000001", SourceName: "fixture-source", ReceivedAt: now.Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = journal.Put(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	metadata := logintel.AcquisitionMetadata{InstallationID: "fixture-installation", ActorID: "fixture-investigator", Reason: "Preserve approved acquisition", CaseID: "fixture-case", AcquiredAt: now.Add(-time.Second)}
	if complete {
		metadata.ExpectedEventIDs = ids
	}
	bundle, err := journal.Preserve(context.Background(), logintel.Scope{WorkspaceID: ws, Sites: []string{"site-one"}}, "40000000-0000-4000-8000-000000000001", ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := logintel.SealEvidence(bundle, private, now)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := logintel.SignedEvidenceBytes(signed)
	if err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(dir, "signed.json")
	if err = os.WriteFile(artifact, raw, 0600); err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "key.pem")
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	policy := trustPolicy{Format: "noc/log-evidence-trust/v1", Reference: "independent-key-review-001", KeySHA256: hash(public), InstallationID: metadata.InstallationID, WorkspaceID: ws, NotBefore: now.Add(-24 * time.Hour).Format(time.RFC3339Nano), NotAfter: now.Add(24 * time.Hour).Format(time.RFC3339Nano), BaselineAsOf: now.Add(-time.Minute).Format(time.RFC3339Nano), BaselineUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	policyFile := filepath.Join(dir, "policy.json")
	writeTestJSON(t, policyFile, policy)
	census := census{Format: "noc/log-evidence-census/v1", Reference: "independent-input-review-001", InstallationID: metadata.InstallationID, WorkspaceID: ws, AcquisitionID: bundle.Manifest.AcquisitionID, ManifestSHA256: bundle.ManifestSHA256, EventIDs: ids}
	censusFile := filepath.Join(dir, "census.json")
	writeTestJSON(t, censusFile, census)
	return verifierFixture{dir: dir, now: now, journal: journal, bundle: bundle, signed: signed, key: public, private: private, policy: policy, census: census, args: []string{"--input", artifact, "--expected-sha256", hash(raw), "--public-key", keyFile, "--trust-policy", policyFile, "--census", censusFile}}
}

func invoke(t *testing.T, args []string, now time.Time) (int, verificationOutput) {
	t.Helper()
	var output, diagnostics bytes.Buffer
	exit := run(args, &output, &diagnostics, now)
	var result verificationOutput
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("result is not a single JSON value: %q diagnostics=%q err=%v", output.String(), diagnostics.String(), err)
	}
	if strings.Contains(output.String(), "fixture-secret") || strings.Contains(diagnostics.String(), "fixture-secret") {
		t.Fatal("verification disclosed original content")
	}
	if result.SourceTruthVerified || result.Verification.SourceTruthVerified {
		t.Fatal("verifier manufactured source truth")
	}
	return exit, result
}

func TestOfflineVerifierSignedIndependentTrustAndCensus(t *testing.T) {
	f := fixture(t, true)
	exit, result := invoke(t, f.args, f.now)
	if exit != 0 || result.State != "signed_frozen_input_verified" || !result.CompleteFrozenInput || !result.Verification.SignatureVerified || !result.Verification.InputCensusVerified || !result.Verification.OriginalsComplete || result.Verification.EventCount != 2 {
		t.Fatalf("signed complete evidence not verified: exit=%d result=%+v", exit, result)
	}
	// Raw standard base64 is an explicitly supported independently provisioned key.
	if err := os.WriteFile(f.args[5], []byte(base64.StdEncoding.EncodeToString(f.key)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if exit, result := invoke(t, f.args, f.now); exit != 0 || !result.CompleteFrozenInput {
		t.Fatalf("base64 trust key failed: %d %+v", exit, result)
	}
}

func TestOfflineVerifierRequiresExternalTrustAndCompleteSelection(t *testing.T) {
	f := fixture(t, true)
	for _, missing := range []string{"--public-key", "--trust-policy", "--census", "--expected-sha256"} {
		t.Run(missing, func(t *testing.T) {
			args := []string{}
			for i := 0; i < len(f.args); i += 2 {
				if f.args[i] != missing {
					args = append(args, f.args[i:i+2]...)
				}
			}
			if exit, result := invoke(t, args, f.now); exit == 0 || result.CompleteFrozenInput {
				t.Fatalf("missing independent trust was accepted: %d %+v", exit, result)
			}
		})
	}
	selected := fixture(t, false)
	if exit, result := invoke(t, selected.args, selected.now); exit == 0 || result.CompleteFrozenInput {
		t.Fatalf("selected-only manifest was called complete: %d %+v", exit, result)
	}
}

func TestOfflineVerifierRejectsStaleRevokedOrWrongScopeTrust(t *testing.T) {
	for _, mutation := range []string{"expired_baseline", "future_baseline", "expired_signing_key", "revoked", "workspace", "installation", "wrong_key"} {
		t.Run(mutation, func(t *testing.T) {
			f := fixture(t, true)
			policy := f.policy
			switch mutation {
			case "expired_baseline":
				policy.BaselineUntil = f.now.Format(time.RFC3339Nano)
			case "future_baseline":
				policy.BaselineAsOf = f.now.Add(time.Second).Format(time.RFC3339Nano)
			case "expired_signing_key":
				policy.NotAfter = f.now.Format(time.RFC3339Nano)
			case "revoked":
				policy.RevokedAt = f.now.Add(time.Hour).Format(time.RFC3339Nano)
			case "workspace":
				policy.WorkspaceID = "10000000-0000-4000-8000-000000000002"
			case "installation":
				policy.InstallationID = "other-installation"
			case "wrong_key":
				public, _, err := ed25519.GenerateKey(rand.Reader)
				if err != nil {
					t.Fatal(err)
				}
				policy.KeySHA256 = hash(public)
				if err = os.WriteFile(f.args[5], []byte(base64.StdEncoding.EncodeToString(public)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeTestJSON(t, f.args[7], policy)
			if exit, result := invoke(t, f.args, f.now); exit == 0 || result.CompleteFrozenInput {
				t.Fatalf("invalid trust accepted: %d %+v", exit, result)
			}
		})
	}
}

func TestOfflineVerifierRejectsOmissionReorderTamperAndTruncation(t *testing.T) {
	for _, mutation := range []string{"record_missing", "record_reordered", "original_changed", "signature_changed", "truncated", "noncanonical", "duplicate_key", "unknown_field"} {
		t.Run(mutation, func(t *testing.T) {
			f := fixture(t, true)
			changed := f.signed
			raw, err := logintel.SignedEvidenceBytes(changed)
			if err != nil {
				t.Fatal(err)
			}
			switch mutation {
			case "record_missing":
				changed.Bundle.Records = changed.Bundle.Records[:1]
			case "record_reordered":
				changed.Bundle.Records[0], changed.Bundle.Records[1] = changed.Bundle.Records[1], changed.Bundle.Records[0]
			case "original_changed":
				changed.Bundle.Records[0].OriginalBase64 = base64.StdEncoding.EncodeToString([]byte("replaced"))
			case "signature_changed":
				changed.Signature = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0}, ed25519.SignatureSize))
			case "truncated":
				raw = raw[:len(raw)-1]
			case "noncanonical":
				raw = append(raw, '\n')
			case "duplicate_key":
				raw = append([]byte(`{"context":"duplicate",`), raw[1:]...)
			case "unknown_field":
				raw = append([]byte(`{"extra":"unknown",`), raw[1:]...)
			}
			if strings.HasPrefix(mutation, "record_") || mutation == "original_changed" || mutation == "signature_changed" {
				raw, err = logintel.SignedEvidenceBytes(changed)
				if err != nil {
					t.Fatal(err)
				}
			}
			// Even with an independently supplied digest for changed bytes, the
			// signature/content/inventory checks must not accept the altered set.
			args := append([]string{}, f.args...)
			args[3] = hash(raw)
			if err := os.WriteFile(args[1], raw, 0600); err != nil {
				t.Fatal(err)
			}
			if exit, result := invoke(t, args, f.now); exit == 0 || result.CompleteFrozenInput {
				t.Fatalf("altered artifact verified: %d %+v", exit, result)
			}
		})
	}
}

func TestOfflineVerifierIndependentCensusDetectsSelfConsistentOmission(t *testing.T) {
	f := fixture(t, true)
	for _, mutation := range []string{"missing", "extra", "duplicate", "digest", "acquisition"} {
		t.Run(mutation, func(t *testing.T) {
			c := f.census
			c.EventIDs = append([]string{}, c.EventIDs...)
			switch mutation {
			case "missing":
				c.EventIDs = c.EventIDs[:1]
			case "extra":
				c.EventIDs = append(c.EventIDs, "20000000-0000-4000-8000-000000000003")
			case "duplicate":
				c.EventIDs = append(c.EventIDs, c.EventIDs[0])
			case "digest":
				c.ManifestSHA256 = strings.Repeat("0", 64)
			case "acquisition":
				c.AcquisitionID = "40000000-0000-4000-8000-000000000002"
			}
			writeTestJSON(t, f.args[9], c)
			if exit, result := invoke(t, f.args, f.now); exit == 0 || result.CompleteFrozenInput {
				t.Fatalf("unmatched census accepted: %d %+v", exit, result)
			}
		})
	}
}

func TestOfflineVerifierRejectsValidlySignedReducedSelectionAgainstIndependentCensus(t *testing.T) {
	f := fixture(t, true)
	selected := f.census.EventIDs[:1]
	bundle, err := f.journal.Preserve(context.Background(), logintel.Scope{WorkspaceID: f.census.WorkspaceID, Sites: []string{"site-one"}}, "40000000-0000-4000-8000-000000000002", selected, logintel.AcquisitionMetadata{InstallationID: f.census.InstallationID, ActorID: "fixture-investigator", Reason: "Preserve approved acquisition", CaseID: "fixture-case", AcquiredAt: f.now.Add(-time.Second), ExpectedEventIDs: selected})
	if err != nil {
		t.Fatal(err)
	}
	signed, err := logintel.SealEvidence(bundle, f.private, f.now)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := logintel.SignedEvidenceBytes(signed)
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{}, f.args...)
	args[3] = hash(raw)
	if err = os.WriteFile(args[1], raw, 0600); err != nil {
		t.Fatal(err)
	}
	// The signer selected one event and produced a fully consistent valid
	// bundle. The independently expected acquisition still requires both.
	expected := f.census
	expected.AcquisitionID = bundle.Manifest.AcquisitionID
	expected.ManifestSHA256 = bundle.ManifestSHA256
	writeTestJSON(t, args[9], expected)
	if exit, result := invoke(t, args, f.now); exit == 0 || result.CompleteFrozenInput || result.FailureCode != "independent_census_incomplete_or_changed" {
		t.Fatalf("validly signed omission was accepted: %d %+v", exit, result)
	}
}

func TestOfflineVerifierUnsignedModeCannotClaimSignedCompleteness(t *testing.T) {
	f := fixture(t, true)
	path := filepath.Join(f.dir, "unsigned.json")
	writeTestJSON(t, path, f.bundle)
	args := []string{"--integrity-only", "--input", path, "--expected-sha256", f.bundle.ManifestSHA256}
	exit, result := invoke(t, args, f.now)
	if exit != 0 || result.State != "unsigned_selected_integrity_verified" || result.CompleteFrozenInput || result.Verification.SignatureVerified || result.Verification.InputCensusVerified {
		t.Fatalf("unsigned scope overclaimed: %d %+v", exit, result)
	}
	args = append(args, "--census", f.args[9])
	exit, result = invoke(t, args, f.now)
	if exit != 0 || !result.Verification.InputCensusVerified || result.CompleteFrozenInput || result.Verification.SignatureVerified {
		t.Fatalf("unsigned census became signature trust: %d %+v", exit, result)
	}
}

func TestOfflineVerifierRejectsSymlinkSpecialAndOversizedFiles(t *testing.T) {
	f := fixture(t, true)
	for _, kind := range []string{"symlink", "parent_symlink", "fifo", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(f.dir, kind)
			switch kind {
			case "symlink":
				if err := os.Symlink(f.args[1], path); err != nil {
					t.Fatal(err)
				}
			case "parent_symlink":
				if err := os.Symlink(f.dir, path); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(path, "signed.json")
			case "fifo":
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				file, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if err = file.Truncate(logintel.MaxEvidenceBytes + 1); err != nil {
					t.Fatal(err)
				}
				file.Close()
			}
			args := append([]string{}, f.args...)
			args[1] = path
			started := time.Now()
			if exit, result := invoke(t, args, f.now); exit == 0 || result.CompleteFrozenInput || time.Since(started) > time.Second {
				t.Fatalf("unsafe input accepted/blocked: %d %+v", exit, result)
			}
		})
	}
}

func TestOfflineVerifierBuiltExecutableUsesExitCodeAndJSON(t *testing.T) {
	f := fixture(t, true)
	binary := filepath.Join(f.dir, "noc-log-evidence-verify")
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-buildvcs=false", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("CLI build failed: %v %s", err, output)
	}
	command := exec.Command(binary, f.args...)
	output, err := command.Output()
	var result verificationOutput
	if err != nil || json.Unmarshal(output, &result) != nil || !result.CompleteFrozenInput {
		t.Fatalf("built CLI did not verify: %v %s", err, output)
	}
	command = exec.Command(binary, "--input", f.args[1], "--expected-sha256", f.args[3])
	output, err = command.Output()
	if err == nil || json.Unmarshal(output, &result) != nil || result.CompleteFrozenInput || result.State != "verification_failed" {
		t.Fatalf("built CLI accepted missing trust: %v %s", err, output)
	}
}
