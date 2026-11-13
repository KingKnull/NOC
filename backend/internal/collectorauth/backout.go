package collectorauth

import (
	"fmt"
	"strings"

	"noc.local/platform/internal/evidence"
)

// Backout restores the original directory but grants no admission/restart.
// Both the original and the actual CURRENT spool are independently bound.
type BackoutPlan struct {
	Format                  string    `json:"format"`
	QuarantineAuthorityID   string    `json:"quarantine_authority_id"`
	RepairID                string    `json:"repair_id"`
	QuarantinePlanSHA256    string    `json:"quarantine_plan_sha256"`
	QuarantineJournalSHA256 string    `json:"quarantine_journal_sha256"`
	QuarantineReportSHA256  string    `json:"quarantine_report_sha256"`
	ArchiveSHA256           string    `json:"archive_sha256"`
	ManifestSHA256          string    `json:"manifest_sha256"`
	SelectionSHA256         string    `json:"selection_sha256"`
	ConfigurationSHA256     string    `json:"configuration_sha256"`
	FenceNonce              string    `json:"fence_nonce"`
	FenceSHA256             string    `json:"fence_sha256"`
	OriginalInode           [2]uint64 `json:"original_inode"`
	CurrentInode            [2]uint64 `json:"current_inode"`
	OriginalNativeSHA256    string    `json:"original_native_sha256"`
	CurrentTreeSHA256       string    `json:"current_tree_sha256"`
	CurrentSnapshotSHA256   string    `json:"current_snapshot_sha256"`
	RestoreAction           string    `json:"restore_action"`
	DuplicateDeliveryStatus string    `json:"duplicate_delivery_status"`
	CustodyReference        string    `json:"custody_reference"`
}

func ParseBackoutPlan(raw string) (BackoutPlan, error) {
	var p BackoutPlan
	if len(raw) > 16000 || Exact([]byte(raw), &p) != nil {
		return p, fmt.Errorf("invalid exact backout plan")
	}
	for _, id := range []string{p.QuarantineAuthorityID, p.RepairID, p.FenceNonce} {
		if !evidence.UUID.MatchString(id) {
			return p, fmt.Errorf("invalid backout UUID")
		}
	}
	for _, digest := range []string{p.QuarantinePlanSHA256, p.QuarantineJournalSHA256, p.QuarantineReportSHA256, p.ArchiveSHA256, p.ManifestSHA256, p.SelectionSHA256, p.ConfigurationSHA256, p.FenceSHA256, p.OriginalNativeSHA256, p.CurrentTreeSHA256, p.CurrentSnapshotSHA256} {
		if !Digest(digest) {
			return p, fmt.Errorf("invalid backout evidence digest")
		}
	}
	if p.Format != "collector-backout-plan-v1" || p.OriginalInode[1] == 0 || p.CurrentInode[1] == 0 || p.OriginalInode == p.CurrentInode || p.OriginalInode[0] != p.CurrentInode[0] || p.RestoreAction != "restore_original_keep_fenced" || p.DuplicateDeliveryStatus != "unverified" || !text(p.CustodyReference, 512) || strings.TrimSpace(p.CustodyReference) == "" {
		return p, fmt.Errorf("invalid backout action/inode/custody")
	}
	return p, nil
}
