package recovery

import (
	"crypto/ed25519"
	"fmt"
	"reflect"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

const PhysicalReviewScope = "complete_postgresql_physical_reconciliation_with_verified_original_rows"

// This separate physical proof never converts a physical clone into a logical
// backup/restore identity. Offline signatures authenticate the inspector's
// assertion; only capture/fresh checking execute the actual database inspection.
type PhysicalReviewSource struct {
	SchemaVersion        int                       `json:"schema_version"`
	Kind                 string                    `json:"kind"`
	ID                   string                    `json:"id"`
	Scope                string                    `json:"scope"`
	Binding              PhysicalQuarantineBinding `json:"origins"`
	RecoveryID           string                    `json:"recovery_id"`
	RecoveryStartedAt    string                    `json:"recovery_started_at"`
	GateReceiptSHA256    string                    `json:"gate_receipt_sha256"`
	Workspaces           []WorkspaceProof          `json:"workspaces"`
	Data                 DatabaseProof             `json:"data"`
	OriginalTables       int                       `json:"original_tables"`
	OriginalRows         int64                     `json:"original_rows"`
	Prefixes             []RetainedPrefix          `json:"retained_prefixes"`
	Fence                FenceProof                `json:"fence"`
	CapturedAt           string                    `json:"captured_at"`
	CapturedBy           string                    `json:"captured_by"`
	Reason               string                    `json:"reason"`
	ReferenceVerified    bool                      `json:"fresh_reference_verified"`
	OriginalRowsVerified bool                      `json:"original_rows_verified"`
	ReleaseSupported     bool                      `json:"release_supported"`
}

func (s PhysicalReviewSource) Matches(inputs PhysicalQuarantineInputs) error {
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil {
		return err
	}
	bound.Publication.RetainedArtifactBytesVerified = true
	if !samePhysicalQuarantineBinding(s.Binding, bound) || !s.Binding.Publication.RetainedArtifactBytesVerified || s.SchemaVersion != 1 || s.Kind != "noc.physical-recovery-review-source" || s.Scope != PhysicalReviewScope || !evidence.UUID.MatchString(s.ID) || !evidence.UUID.MatchString(s.RecoveryID) || !digest.MatchString(s.GateReceiptSHA256) || !validClock(s.RecoveryStartedAt) || !validClock(s.CapturedAt) || strings.TrimSpace(s.CapturedBy) == "" || len(s.CapturedBy) > 256 || strings.TrimSpace(s.Reason) == "" || len(s.Reason) > 4000 || !s.ReferenceVerified || !s.OriginalRowsVerified || s.ReleaseSupported {
		return fmt.Errorf("invalid complete physical original review/origin assertion")
	}
	if err = s.Fence.Validate(); err != nil {
		return err
	}
	if err = s.Data.Validate(); err != nil {
		return err
	}
	original := inputs.Publication.Reference.Payload.Data
	if s.OriginalTables != len(original.Tables) || s.Data.SchemaSHA256 != original.SchemaSHA256 || len(s.Data.Tables) != len(original.Tables) || len(s.Workspaces) != len(inputs.Checkpoints) {
		return fmt.Errorf("physical review original/current census differs")
	}
	var rows int64
	prefixIndex := 0
	for i, t := range original.Tables {
		rows += t.Rows
		if s.Data.Tables[i].Name != t.Name {
			return fmt.Errorf("physical review table domain differs")
		}
		if prefixTable(t.Name) {
			if prefixIndex >= len(s.Prefixes) {
				return fmt.Errorf("complete physical prefix census required")
			}
			p := s.Prefixes[prefixIndex]
			prefixIndex++
			if p.Name != t.Name || p.Rows != t.Rows || (p.Rows == 0 && p.Through != "") || (p.Rows > 0 && !validClock(p.Through)) {
				return fmt.Errorf("physical review prefix binding differs")
			}
		}
	}
	if rows != s.OriginalRows || prefixIndex != len(s.Prefixes) {
		return fmt.Errorf("physical review original row census differs")
	}
	for i, w := range s.Workspaces {
		if !validWorkspace(w) || w.ID != bound.Checkpoints[i].WorkspaceID || w.State == "active" {
			return fmt.Errorf("physical review current workspace differs")
		}
		base := inputs.Publication.Reference.Payload.Workspaces[i]
		current := inputs.Checkpoints[w.ID].Payload.Workspace
		if base.Name != current.Name || w.Name != base.Name || base.Version > current.Version || (base.Version == current.Version && base.State != current.State) {
			return fmt.Errorf("physical reviewed workspace original/current identity differs")
		}
		state, version := base.State, base.Version
		if state == "active" {
			state = "suspended"
			version++
		}
		next := state
		if current.State == "archived" {
			next = "archived"
		}
		floor := base.RetentionUntil
		if floor == "" {
			floor = current.RetentionUntil
		} else if current.RetentionUntil != "" {
			a, _ := time.Parse(time.RFC3339Nano, floor)
			b, _ := time.Parse(time.RFC3339Nano, current.RetentionUntil)
			if b.After(a) {
				floor = current.RetentionUntil
			}
		}
		archive := base.ArchivedAt
		if archive == "" {
			archive = current.ArchivedAt
		}
		if next != state || !physicalSameClock(floor, base.RetentionUntil) || !physicalSameClock(archive, base.ArchivedAt) {
			version++
		}
		if w.State != next || w.Version != version || !physicalSameClock(w.RetentionUntil, floor) || !physicalSameClock(w.ArchivedAt, archive) {
			return fmt.Errorf("physical reviewed workspace authorized transformation differs")
		}
	}
	started, _ := time.Parse(time.RFC3339Nano, s.RecoveryStartedAt)
	captured, _ := time.Parse(time.RFC3339Nano, s.CapturedAt)
	admitted, _ := time.Parse(time.RFC3339Nano, s.Binding.Publication.CheckedAt)
	if admitted.After(started) || started.After(captured) || captured.After(time.Now().Add(5*time.Minute)) {
		return fmt.Errorf("physical review clocks differ")
	}
	return nil
}

func physicalSameClock(a, b string) bool {
	if a == b {
		return true
	}
	x, e1 := time.Parse(time.RFC3339Nano, a)
	y, e2 := time.Parse(time.RFC3339Nano, b)
	return e1 == nil && e2 == nil && x.Equal(y)
}

type VerifiedPhysicalReview struct {
	Payload PhysicalReviewSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealPhysicalReview(s PhysicalReviewSource, inputs PhysicalQuarantineInputs, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Matches(inputs); err != nil {
		return nil, err
	}
	return seal("noc.physical-recovery-review-manifest", s, key, now)
}
func VerifyPhysicalReview(raw []byte, key ed25519.PublicKey, expected string, inputs PhysicalQuarantineInputs, now time.Time) (VerifiedPhysicalReview, error) {
	var s PhysicalReviewSource
	if err := verify("noc.physical-recovery-review-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPhysicalReview{}, err
	}
	if err := s.Matches(inputs); err != nil {
		return VerifiedPhysicalReview{}, err
	}
	return VerifiedPhysicalReview{s, expected, append([]byte(nil), raw...), append(ed25519.PublicKey(nil), key...)}, nil
}
func (v VerifiedPhysicalReview) Authenticated(inputs PhysicalQuarantineInputs) (PhysicalReviewSource, error) {
	checked, err := VerifyPhysicalReview(v.raw, v.key, v.SHA256, inputs, time.Now())
	if err != nil {
		return PhysicalReviewSource{}, err
	}
	if !reflect.DeepEqual(v.Payload, checked.Payload) {
		return PhysicalReviewSource{}, fmt.Errorf("verified physical review metadata changed")
	}
	return checked.Payload, nil
}
