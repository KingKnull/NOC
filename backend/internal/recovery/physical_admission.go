package recovery

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

// PhysicalAdmissionInputs carries independently authenticated publication and
// both target observations. A receipt, unsigned source or public wrapper alone
// cannot substitute for these artifacts. Logical admission remains separate.
type PhysicalAdmissionInputs struct {
	Base       VerifiedPhysicalBase
	Archive    VerifiedPhysicalArchive
	Reference  VerifiedPhysicalReference
	Inspection VerifiedPhysicalInspection
}

// PhysicalPublicationCheck binds retained observations, not current database
// state, source fencing or organizational custody. It never releases quarantine.
type PhysicalPublicationCheck struct {
	SchemaVersion                 int              `json:"schema_version"`
	Kind                          string           `json:"kind"`
	BaseID                        string           `json:"base_id"`
	BaseManifestSHA256            string           `json:"base_manifest_sha256"`
	ArchiveID                     string           `json:"archive_id"`
	ArchiveManifestSHA256         string           `json:"archive_manifest_sha256"`
	ReferenceID                   string           `json:"reference_id"`
	ReferenceManifestSHA256       string           `json:"reference_manifest_sha256"`
	InspectionID                  string           `json:"inspection_id"`
	InspectionManifestSHA256      string           `json:"inspection_manifest_sha256"`
	Origin                        PhysicalOrigin   `json:"origin"`
	Target                        PhysicalTarget   `json:"target"`
	BackupRequiredWAL             PhysicalWALRange `json:"backup_required_wal"`
	RetainedWAL                   PhysicalWALRange `json:"retained_wal"`
	ReplayLSN                     string           `json:"replay_lsn"`
	StorageKeyID                  string           `json:"storage_key_id"`
	CiphertextSHA256              string           `json:"ciphertext_sha256"`
	InventorySHA256               string           `json:"inventory_sha256"`
	CheckedAt                     string           `json:"checked_at"`
	PublicationBound              bool             `json:"publication_bound"`
	RetainedArtifactBytesVerified bool             `json:"retained_artifact_bytes_verified"`
	FreshReviewRequired           bool             `json:"fresh_review_required"`
	ReleaseSupported              bool             `json:"release_supported"`
}

// disjointPhysicalPaths compares canonical declarations only. Actual filesystem
// and live process identities are checked during capture; this is no new probe.
func disjointPhysicalPaths(a, b string) bool {
	outside := func(parent, child string) bool {
		relative, err := filepath.Rel(parent, child)
		return err == nil && (relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)))
	}
	return physicalPath(a) && physicalPath(b) && outside(a, b) && outside(b, a)
}

// BindPhysicalPublication re-authenticates all four domains and requires exact
// base, origin, artifact sizes, native version, timeline and replay coverage.
// It does not read retained bytes or connect to a server. Subsequent review must
// call this again with the carried inputs, never trust this unsigned result.
func BindPhysicalPublication(inputs PhysicalAdmissionInputs) (PhysicalPublicationCheck, error) {
	var out PhysicalPublicationCheck
	base, err := inputs.Base.Authenticated()
	if err != nil {
		return out, fmt.Errorf("authenticated physical base required: %w", err)
	}
	archive, err := inputs.Archive.Authenticated()
	if err != nil {
		return out, fmt.Errorf("authenticated physical publication required: %w", err)
	}
	a, e1 := evidence.Canonical(base)
	b, e2 := evidence.Canonical(archive.Base)
	if e1 != nil || e2 != nil || string(a) != string(b) || archive.BaseManifestSHA256 != inputs.Base.SHA256 {
		return out, fmt.Errorf("physical publication differs from independently authenticated base")
	}
	reference, err := inputs.Reference.Authenticated()
	if err != nil {
		return out, err
	}
	inspection, err := inputs.Inspection.Authenticated(inputs.Reference)
	if err != nil {
		return out, err
	}
	inventory, err := evidence.Canonical(archive.Inventory)
	if err != nil {
		return out, err
	}
	baseEnd, _ := physicalLSN(base.WAL.EndLSN)
	walEnd, _ := physicalLSN(archive.WAL.Range.EndLSN)
	protectedAt, _ := time.Parse(time.RFC3339Nano, archive.ProtectedAt)
	now := time.Now().UTC()
	for _, s := range []PhysicalSnapshot{reference.PhysicalSnapshot, inspection.PhysicalSnapshot} {
		if s.Origin != base.Origin || s.DatabaseSchema != base.DatabaseSchema || s.PostgreSQLVersion != base.PostgreSQLVersion || s.Target.Timeline != base.WAL.Timeline || s.BundleSHA256 != archive.CiphertextSHA256 || s.BundleBytes != archive.CiphertextBytes || s.InventorySHA256 != archive.InventorySHA256 || s.InventoryBytes != int64(len(inventory)) {
			return out, fmt.Errorf("physical snapshot publication/source/version/artifact binding differs")
		}
		// ReplayLSN is the end of the last replayed record. The archive interval
		// is exclusive for record starts, so its end may equal this replay point.
		replay, err := physicalLSN(s.ReplayLSN)
		if err != nil || replay < baseEnd || replay > walEnd {
			return out, fmt.Errorf("physical replay point is outside backup consistency/retained WAL bounds")
		}
		checkedAt, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
		if protectedAt.After(checkedAt.Add(5*time.Minute)) || checkedAt.After(now.Add(5*time.Minute)) {
			return out, fmt.Errorf("physical inspection clock precedes publication or is from the future")
		}
		if !disjointPhysicalPaths(s.Directory.Path, base.SourceDirectory.Path) || (s.Directory.Device == base.SourceDirectory.Device && s.Directory.Inode == base.SourceDirectory.Inode) || (s.PostmasterBootID == base.PostmasterBootID && s.PostmasterPID == base.PostmasterPID && s.PostmasterStartTicks == base.PostmasterStartTicks) {
			return out, fmt.Errorf("physical snapshot must be isolated from captured source directory/process")
		}
	}
	if !disjointPhysicalPaths(reference.Directory.Path, inspection.Directory.Path) {
		return out, fmt.Errorf("physical reference and inspection directories overlap")
	}
	return PhysicalPublicationCheck{
		SchemaVersion: 1, Kind: "noc.physical-publication-check", BaseID: base.ID, BaseManifestSHA256: inputs.Base.SHA256,
		ArchiveID: archive.ID, ArchiveManifestSHA256: inputs.Archive.SHA256, ReferenceID: reference.ID, ReferenceManifestSHA256: inputs.Reference.SHA256,
		InspectionID: inspection.ID, InspectionManifestSHA256: inputs.Inspection.SHA256, Origin: base.Origin, Target: reference.Target,
		BackupRequiredWAL: base.WAL, RetainedWAL: archive.WAL.Range, ReplayLSN: inspection.ReplayLSN,
		StorageKeyID: archive.StorageKeyID, CiphertextSHA256: archive.CiphertextSHA256, InventorySHA256: archive.InventorySHA256,
		CheckedAt: now.Format(time.RFC3339Nano), PublicationBound: true, FreshReviewRequired: true, ReleaseSupported: false,
	}, nil
}

// CheckPhysicalPublication also verifies both retained bundle/inventory/log
// observations. No credential, private signing/storage key, decryption, service
// operation or SQL mutation is involved. It cannot replace fresh physical review.
func CheckPhysicalPublication(ctx context.Context, inputs PhysicalAdmissionInputs, referenceFiles, inspectionFiles PhysicalFiles) (PhysicalPublicationCheck, error) {
	if err := ctx.Err(); err != nil {
		return PhysicalPublicationCheck{}, err
	}
	out, err := BindPhysicalPublication(inputs)
	if err != nil {
		return PhysicalPublicationCheck{}, err
	}
	if err = CheckPhysicalArtifacts(ctx, inputs.Reference.Payload.PhysicalSnapshot, referenceFiles); err != nil {
		return PhysicalPublicationCheck{}, err
	}
	if err = CheckPhysicalArtifacts(ctx, inputs.Inspection.Payload.PhysicalSnapshot, inspectionFiles); err != nil {
		return PhysicalPublicationCheck{}, err
	}
	out.RetainedArtifactBytesVerified = true
	out.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return out, nil
}
