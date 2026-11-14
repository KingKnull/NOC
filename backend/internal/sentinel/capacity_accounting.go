package sentinel

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"syscall"
	"time"
)

const capacitySlotBytes = 2048
const capacityFileBytes = 2 * capacitySlotBytes
const capacityHeaderBytes = 20

// CapacityAccounting counts admission refusals, not distinct lost source events.
// Counters are lower bounds; unclean sessions and recovered slots disclose gaps.
type CapacityAccounting struct {
	Format                    int        `json:"format"`
	Scope                     string     `json:"scope"`
	Since                     time.Time  `json:"since"`
	RejectedSamplesLowerBound string     `json:"rejected_samples_lower_bound"`
	RejectedValuesLowerBound  string     `json:"rejected_measurements_lower_bound"`
	UncleanRestarts           string     `json:"unclean_restarts"`
	Uncertain                 bool       `json:"uncertain"`
	LastRejectionAt           *time.Time `json:"last_rejection_at,omitempty"`
}

func canonicalUint(value string) (uint64, bool) {
	n, err := strconv.ParseUint(value, 10, 64)
	return n, err == nil && strconv.FormatUint(n, 10) == value
}
func (a CapacityAccounting) Validate() error {
	samples, s := canonicalUint(a.RejectedSamplesLowerBound)
	values, v := canonicalUint(a.RejectedValuesLowerBound)
	unclean, u := canonicalUint(a.UncleanRestarts)
	if a.Format != 1 || a.Scope != "metric_samples" || !utcTime(a.Since) || !s || !v || !u || unclean > 0 && !a.Uncertain || samples > 0 && a.LastRejectionAt == nil || samples == 0 && (a.LastRejectionAt != nil || values != 0) || samples <= math.MaxUint64/MaxSampleMeasurements && values > samples*MaxSampleMeasurements || a.LastRejectionAt != nil && !utcTime(*a.LastRejectionAt) {
		return errors.New("sentinel_capacity_accounting_invalid")
	}
	return nil
}

// Same-baseline reports may not erase a previously disclosed count or gap.
// A new baseline is accepted only with explicit uncertainty.
func (a CapacityAccounting) Follows(previous CapacityAccounting) bool {
	if a.Validate() != nil || previous.Validate() != nil {
		return false
	}
	if !a.Since.Equal(previous.Since) {
		return a.Uncertain
	}
	as, _ := canonicalUint(a.RejectedSamplesLowerBound)
	ps, _ := canonicalUint(previous.RejectedSamplesLowerBound)
	av, _ := canonicalUint(a.RejectedValuesLowerBound)
	pv, _ := canonicalUint(previous.RejectedValuesLowerBound)
	au, _ := canonicalUint(a.UncleanRestarts)
	pu, _ := canonicalUint(previous.UncleanRestarts)
	return as >= ps && av >= pv && au >= pu && (!previous.Uncertain || a.Uncertain)
}

type capacityState struct {
	Since           time.Time  `json:"since"`
	RejectedSamples uint64     `json:"rejected_samples"`
	RejectedValues  uint64     `json:"rejected_measurements"`
	UncleanRestarts uint64     `json:"unclean_restarts"`
	Uncertain       bool       `json:"uncertain"`
	Active          bool       `json:"active"`
	LastRejectionAt *time.Time `json:"last_rejection_at,omitempty"`
}

func (s capacityState) report() CapacityAccounting {
	var last *time.Time
	if s.LastRejectionAt != nil {
		copy := *s.LastRejectionAt
		last = &copy
	}
	return CapacityAccounting{1, "metric_samples", s.Since, strconv.FormatUint(s.RejectedSamples, 10), strconv.FormatUint(s.RejectedValues, 10), strconv.FormatUint(s.UncleanRestarts, 10), s.Uncertain, last}
}

type capacityIO interface {
	io.WriterAt
	Sync() error
}
type capacityLedger struct {
	file     capacityIO
	key      []byte
	binding  string
	revision uint64
	state    capacityState
}

func (l *capacityLedger) slot(state capacityState, revision uint64) ([]byte, error) {
	if revision == 0 || state.report().Validate() != nil {
		return nil, ErrQueueIntegrity
	}
	payload, err := json.Marshal(state)
	if err != nil || len(payload) > capacitySlotBytes-capacityHeaderBytes-sha256.Size {
		return nil, ErrQueueIntegrity
	}
	raw := make([]byte, capacitySlotBytes)
	copy(raw, "ASLOSS01")
	binary.BigEndian.PutUint64(raw[8:16], revision)
	binary.BigEndian.PutUint32(raw[16:20], uint32(len(payload)))
	copy(raw[capacityHeaderBytes:], payload)
	mac := hmac.New(sha256.New, l.key)
	mac.Write([]byte(l.binding))
	mac.Write(raw[:capacitySlotBytes-sha256.Size])
	copy(raw[capacitySlotBytes-sha256.Size:], mac.Sum(nil))
	return raw, nil
}
func (l *capacityLedger) readSlot(raw []byte) (capacityState, uint64, bool) {
	var state capacityState
	if len(raw) != capacitySlotBytes || string(raw[:8]) != "ASLOSS01" {
		return state, 0, false
	}
	n := int(binary.BigEndian.Uint32(raw[16:20]))
	revision := binary.BigEndian.Uint64(raw[8:16])
	if revision == 0 || n < 1 || n > capacitySlotBytes-capacityHeaderBytes-sha256.Size {
		return state, 0, false
	}
	mac := hmac.New(sha256.New, l.key)
	mac.Write([]byte(l.binding))
	mac.Write(raw[:capacitySlotBytes-sha256.Size])
	if !hmac.Equal(mac.Sum(nil), raw[capacitySlotBytes-sha256.Size:]) || DecodeStrictJSON(raw[capacityHeaderBytes:capacityHeaderBytes+n], &state, capacitySlotBytes) != nil || state.report().Validate() != nil {
		return capacityState{}, 0, false
	}
	return state, revision, true
}

// Commit only advances the in-memory lower bound after full write and fsync.
// A failed overwrite leaves the other slot intact; callers must fail closed.
func (l *capacityLedger) commit(state capacityState) error {
	if l.revision == math.MaxUint64 {
		return ErrQueueIntegrity
	}
	revision := l.revision + 1
	raw, err := l.slot(state, revision)
	if err != nil {
		return err
	}
	n, err := l.file.WriteAt(raw, int64(revision%2*capacitySlotBytes))
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return err
	}
	if err = l.file.Sync(); err != nil {
		return err
	}
	l.state, l.revision = state, revision
	return nil
}

func openCapacityLedger(f *os.File, key []byte, agent, producer string, existing bool) (*capacityLedger, error) {
	l := &capacityLedger{file: f, key: key, binding: "aether/sentinel/capacity/v1\x00" + agent + "\x00" + producer}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 || info.Size() != 0 && info.Size() != capacityFileBytes {
		return nil, ErrQueueIntegrity
	}
	if info.Size() == 0 {
		l.state = capacityState{Since: time.Now().UTC(), Uncertain: existing}
		// Populate both slots so restart never mistakes a partial initial file
		// for a new accounting baseline. This allocates before collection.
		first, err := l.slot(l.state, 2)
		if err != nil {
			return nil, err
		}
		second, err := l.slot(l.state, 1)
		if err != nil {
			return nil, err
		}
		raw := append(first, second...)
		n, err := f.WriteAt(raw, 0)
		if err != nil || n != len(raw) {
			return nil, errors.Join(err, io.ErrShortWrite)
		}
		if err = f.Sync(); err != nil {
			return nil, err
		}
		l.revision = 2
	} else {
		raw := make([]byte, capacityFileBytes)
		if n, err := f.ReadAt(raw, 0); err != nil || n != len(raw) {
			return nil, ErrQueueIntegrity
		}
		a, ar, av := l.readSlot(raw[:capacitySlotBytes])
		b, br, bv := l.readSlot(raw[capacitySlotBytes:])
		if !av && !bv {
			return nil, ErrQueueIntegrity
		}
		if bv && (!av || br > ar) {
			a, b, ar, br, av, bv = b, a, br, ar, bv, av
		}
		if av && bv && (ar-br != 1 || !a.Since.Equal(b.Since) || !a.report().Follows(b.report())) {
			return nil, ErrQueueIntegrity
		}
		l.state, l.revision = a, ar
		if !av || !bv {
			l.state.Uncertain = true
		}
	}
	state := l.state
	if state.Active {
		if state.UncleanRestarts == math.MaxUint64 {
			return nil, ErrQueueIntegrity
		}
		state.UncleanRestarts++
		state.Uncertain = true
	}
	state.Active = true
	if err = l.commit(state); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *capacityLedger) reject(values int) error {
	state := l.state
	if values < 0 || values > MaxSampleMeasurements || state.RejectedSamples == math.MaxUint64 || uint64(values) > math.MaxUint64-state.RejectedValues {
		return ErrQueueIntegrity
	}
	state.RejectedSamples++
	state.RejectedValues += uint64(values)
	at := time.Now().UTC()
	state.LastRejectionAt = &at
	return l.commit(state)
}
