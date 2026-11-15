package sentinel

import (
	"errors"
	"math"
	"strconv"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

const typedCapacityScope = "typed_snapshots"

// TypedCapacityAccounting counts refused snapshot attempts, never distinct
// source changes, packages/files lost, or observations during downtime.
type TypedCapacityAccounting struct {
	Format                                   int        `json:"format"`
	Scope                                    string     `json:"scope"`
	Since                                    time.Time  `json:"since"`
	RejectedSoftwareSnapshotsLowerBound      string     `json:"rejected_software_snapshots_lower_bound"`
	RejectedFileIntegritySnapshotsLowerBound string     `json:"rejected_file_integrity_snapshots_lower_bound"`
	UncleanRestarts                          string     `json:"unclean_restarts"`
	Uncertain                                bool       `json:"uncertain"`
	LastRejectionAt                          *time.Time `json:"last_rejection_at,omitempty"`
}

func (a TypedCapacityAccounting) Validate() error {
	s, sok := canonicalUint(a.RejectedSoftwareSnapshotsLowerBound)
	f, fok := canonicalUint(a.RejectedFileIntegritySnapshotsLowerBound)
	u, uok := canonicalUint(a.UncleanRestarts)
	if a.Format != 1 || a.Scope != typedCapacityScope || !utcTime(a.Since) || !sok || !fok || !uok || u > 0 && !a.Uncertain || (s != 0 || f != 0) != (a.LastRejectionAt != nil) || a.LastRejectionAt != nil && !utcTime(*a.LastRejectionAt) {
		return errors.New("sentinel_typed_capacity_accounting_invalid")
	}
	return nil
}

func (a TypedCapacityAccounting) Follows(previous TypedCapacityAccounting) bool {
	if a.Validate() != nil || previous.Validate() != nil {
		return false
	}
	if !a.Since.Equal(previous.Since) {
		return a.Uncertain
	}
	s, _ := canonicalUint(a.RejectedSoftwareSnapshotsLowerBound)
	ps, _ := canonicalUint(previous.RejectedSoftwareSnapshotsLowerBound)
	f, _ := canonicalUint(a.RejectedFileIntegritySnapshotsLowerBound)
	pf, _ := canonicalUint(previous.RejectedFileIntegritySnapshotsLowerBound)
	u, _ := canonicalUint(a.UncleanRestarts)
	pu, _ := canonicalUint(previous.UncleanRestarts)
	return s >= ps && f >= pf && u >= pu && (!previous.Uncertain || a.Uncertain) && (previous.LastRejectionAt == nil || a.LastRejectionAt != nil && !a.LastRejectionAt.Before(*previous.LastRejectionAt))
}

func (s capacityState) typedReport() TypedCapacityAccounting {
	var last *time.Time
	if s.LastRejectionAt != nil {
		copy := *s.LastRejectionAt
		last = &copy
	}
	return TypedCapacityAccounting{1, typedCapacityScope, s.Since, strconv.FormatUint(s.RejectedSoftware, 10), strconv.FormatUint(s.RejectedFIM, 10), strconv.FormatUint(s.UncleanRestarts, 10), s.Uncertain, last}
}

// An empty scope preserves the original metric slot representation.
func (s capacityState) validate(scope string) error {
	if s.Scope != scope {
		return ErrQueueIntegrity
	}
	if scope == typedCapacityScope {
		if s.RejectedSamples != 0 || s.RejectedValues != 0 {
			return ErrQueueIntegrity
		}
		return s.typedReport().Validate()
	}
	if scope != "" || s.RejectedSoftware != 0 || s.RejectedFIM != 0 {
		return ErrQueueIntegrity
	}
	return s.report().Validate()
}

func (s capacityState) follows(previous capacityState) bool {
	if s.Scope != previous.Scope {
		return false
	}
	if s.Scope == typedCapacityScope {
		return s.typedReport().Follows(previous.typedReport())
	}
	return s.report().Follows(previous.report())
}

func (l *capacityLedger) rejectTyped(category string) error {
	state := l.state
	if l.scope != typedCapacityScope {
		return ErrQueueIntegrity
	}
	switch category {
	case sentinelrecords.CategorySoftware:
		if state.RejectedSoftware == math.MaxUint64 {
			return ErrQueueIntegrity
		}
		state.RejectedSoftware++
	case sentinelrecords.CategoryFIM:
		if state.RejectedFIM == math.MaxUint64 {
			return ErrQueueIntegrity
		}
		state.RejectedFIM++
	default:
		return ErrQueueIntegrity
	}
	at := time.Now().UTC()
	// Wall-clock rollback must not permanently wedge monotonic reporting.
	if state.LastRejectionAt != nil && at.Before(*state.LastRejectionAt) {
		state.Uncertain = true
		at = *state.LastRejectionAt
	}
	state.LastRejectionAt = &at
	return l.commit(state)
}

// Collector queue views omit shared accounting: the heartbeat reports it once.
func (q *RecordOutbox) collectorStats() QueueStats {
	stats := q.Stats()
	stats.TypedCapacityAccounting = nil
	return stats
}
