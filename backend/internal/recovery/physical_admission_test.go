package recovery

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func signAdmissionInputs(t *testing.T, base PhysicalBaseSource, archive PhysicalArchiveSource, reference PhysicalReferenceSource) PhysicalAdmissionInputs {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealPhysicalBase(base, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err := VerifyPhysicalBase(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	archive.BaseManifestSHA256, archive.WAL.BaseManifestSHA256 = b.SHA256, b.SHA256
	raw, err = SealPhysicalArchive(archive, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	a, err := VerifyPhysicalArchive(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, err = SealPhysicalReference(reference, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r, err := VerifyPhysicalReference(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	snapshot := reference.PhysicalSnapshot
	snapshot.Kind, snapshot.ID = "noc.physical-inspection-source", "40000000-0000-4000-8000-000000000701"
	snapshot.Directory, snapshot.Endpoint = PhysicalDirectory{Path: "/var/tmp/physical-admission-target", Device: 1, Inode: 22}, "127.0.0.1:35993"
	snapshot.PostmasterPID, snapshot.PostmasterStartTicks, snapshot.Log.StartupPID = 200, 45678, 201
	inspection := PhysicalInspectionSource{PhysicalSnapshot: snapshot, ReferenceID: r.Payload.ID, ReferenceSHA256: r.SHA256}
	raw, err = SealPhysicalInspection(inspection, r, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	i, err := VerifyPhysicalInspection(raw, pub, evidence.Hash(raw), r, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return PhysicalAdmissionInputs{Base: b, Archive: a, Reference: r, Inspection: i}
}

// Metadata/retained-byte fixture only: dummy ciphertext, PostgreSQL and log bytes
// never establish vendor verification, live target observation or qualification.
func physicalAdmissionFixture(t *testing.T) (PhysicalAdmissionInputs, PhysicalFiles) {
	t.Helper()
	dir, archive, b, _ := physicalArchiveFixture(t)
	bundle := bytes.Repeat([]byte{0x42}, int(archive.CiphertextBytes))
	archive.CiphertextSHA256 = evidence.Hash(bundle)
	inventory, err := evidence.Canonical(archive.Inventory)
	if err != nil {
		t.Fatal(err)
	}
	log := []byte("explicit retained-byte fixture only\n")
	s := physicalReferenceFixture()
	s.Directory.Inode = 21
	s.Origin, s.PostgreSQLVersion = b.Payload.Origin, b.Payload.PostgreSQLVersion
	s.Target.Timeline, s.ReplayLSN = b.Payload.WAL.Timeline, b.Payload.WAL.EndLSN
	s.BundleSHA256, s.BundleBytes = archive.CiphertextSHA256, archive.CiphertextBytes
	s.InventorySHA256, s.InventoryBytes = archive.InventorySHA256, int64(len(inventory))
	s.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	s.Log.SHA256, s.Log.Bytes = evidence.Hash(log), int64(len(log))
	files := PhysicalFiles{Bundle: filepath.Join(dir, "cipher"), Inventory: filepath.Join(dir, "inventory"), RecoveryLog: filepath.Join(dir, "log")}
	for path, raw := range map[string][]byte{files.Bundle: bundle, files.Inventory: inventory, files.RecoveryLog: log} {
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return signAdmissionInputs(t, b.Payload, archive, s), files
}

func TestPhysicalAdmissionRequiresFourAuthenticatedDomainsAndRetainedBytes(t *testing.T) {
	inputs, files := physicalAdmissionFixture(t)
	bound, err := BindPhysicalPublication(inputs)
	if err != nil || !bound.PublicationBound || bound.RetainedArtifactBytesVerified || !bound.FreshReviewRequired || bound.ReleaseSupported {
		t.Fatal("incorrect signature-only binding scope", bound, err)
	}
	checked, err := CheckPhysicalPublication(context.Background(), inputs, files, files)
	if err != nil || !checked.RetainedArtifactBytesVerified || checked.ArchiveManifestSHA256 != inputs.Archive.SHA256 || checked.BaseManifestSHA256 != inputs.Base.SHA256 || checked.ReferenceManifestSHA256 != inputs.Reference.SHA256 || checked.InspectionManifestSHA256 != inputs.Inspection.SHA256 || checked.ReleaseSupported || !checked.FreshReviewRequired {
		t.Fatal("complete publication binding failed", checked, err)
	}
	for _, domain := range []string{"base", "archive", "reference", "inspection"} {
		t.Run(domain, func(t *testing.T) {
			v := inputs
			switch domain {
			case "base":
				v.Base.raw = nil
			case "archive":
				v.Archive.raw = nil
			case "reference":
				v.Reference.raw = nil
			case "inspection":
				v.Inspection.raw = nil
			}
			if _, err := BindPhysicalPublication(v); err == nil {
				t.Fatal("fabricated/missing verified domain admitted")
			}
		})
	}
	v := inputs
	v.Archive.Payload.StorageKeyID = strings.Repeat("0", 64)
	if _, err := BindPhysicalPublication(v); err == nil {
		t.Fatal("mutated verified archive admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CheckPhysicalPublication(ctx, inputs, files, files); err == nil {
		t.Fatal("canceled check admitted")
	}
}

func TestPhysicalAdmissionRejectsSignedPublicationReplayAndIsolationMismatches(t *testing.T) {
	inputs, _ := physicalAdmissionFixture(t)
	for name, change := range map[string]func(*PhysicalBaseSource, *PhysicalArchiveSource, *PhysicalReferenceSource){
		"independent_base": func(b *PhysicalBaseSource, _ *PhysicalArchiveSource, _ *PhysicalReferenceSource) {
			b.Reason = "different independently signed base"
		},
		"ciphertext": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.BundleSHA256 = strings.Repeat("e", 64)
		},
		"ciphertext_size": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) { r.BundleBytes++ },
		"inventory": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.InventorySHA256 = strings.Repeat("e", 64)
		},
		"inventory_size": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) { r.InventoryBytes++ },
		"source": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.Origin.ClusterID = "87654321"
		},
		"version": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.PostgreSQLVersion++
		},
		"timeline": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) { r.Target.Timeline++ },
		"before_consistency": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.ReplayLSN = "0/1000028"
		},
		"after_retained_wal": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.ReplayLSN = "0/1200001"
		},
		"noncanonical_lsn": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.ReplayLSN = "0/01100000"
		},
		"predates_publication": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.CheckedAt = time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339Nano)
			r.PostmasterStartedAt = time.Now().UTC().Add(-11 * time.Minute).Format(time.RFC3339Nano)
			r.PostmasterFileStartedAt = time.Now().UTC().Add(-11 * time.Minute).Truncate(time.Second).Format(time.RFC3339Nano)
		},
		"source_inode": func(b *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.Directory.Device, r.Directory.Inode = b.SourceDirectory.Device, b.SourceDirectory.Inode
		},
		"source_descendant": func(b *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.Directory.Path = filepath.Join(b.SourceDirectory.Path, "clone")
		},
		"source_ancestor": func(b *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.Directory.Path = filepath.Dir(b.SourceDirectory.Path)
		},
		"reference_descendant": func(_ *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.Directory.Path = "/var/tmp/physical-admission-target/reference"
		},
		"source_process": func(b *PhysicalBaseSource, _ *PhysicalArchiveSource, r *PhysicalReferenceSource) {
			r.PostmasterBootID, r.PostmasterPID, r.PostmasterStartTicks = b.PostmasterBootID, b.PostmasterPID, b.PostmasterStartTicks
			r.Log.StartupPID = b.PostmasterPID + 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			b, a, r := inputs.Base.Payload, inputs.Archive.Payload, clonePhysicalFixture(t, inputs.Reference.Payload)
			change(&b, &a, &r)
			v := signAdmissionInputs(t, b, a, r)
			if _, err := BindPhysicalPublication(v); err == nil {
				t.Fatal("independently signed but mismatched publication admitted")
			}
		})
	}
	// The exclusive WAL end may equal the end of the last replayed record.
	r := clonePhysicalFixture(t, inputs.Reference.Payload)
	r.ReplayLSN = inputs.Archive.Payload.WAL.Range.EndLSN
	if _, err := BindPhysicalPublication(signAdmissionInputs(t, inputs.Base.Payload, inputs.Archive.Payload, r)); err != nil {
		t.Fatal("valid end-of-record boundary refused", err)
	}
}

func TestPhysicalAdmissionRechecksBothLogPrefixesAndPreservesInputs(t *testing.T) {
	inputs, files := physicalAdmissionFixture(t)
	other := files
	other.RecoveryLog = filepath.Join(filepath.Dir(files.RecoveryLog), "other-log")
	original, err := os.ReadFile(files.RecoveryLog)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(other.RecoveryLog, append(append([]byte{}, original...), []byte("later append\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = CheckPhysicalPublication(context.Background(), inputs, files, other); err != nil {
		t.Fatal("unchanged prefixes refused", err)
	}
	for _, path := range []string{other.RecoveryLog, files.RecoveryLog, files.Bundle, files.Inventory} {
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		changed := append([]byte{}, before...)
		changed[0] ^= 1
		if err = os.WriteFile(path, changed, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = CheckPhysicalPublication(context.Background(), inputs, files, other); err == nil {
			t.Fatal("changed retained input admitted", path)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, changed) {
			t.Fatal("failed check mutated retained input", path, err)
		}
		if err = os.WriteFile(path, before, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
