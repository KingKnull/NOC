package logcollector

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"noc.local/platform/internal/spoolslot"
)

type BlockBoundary struct {
	At          time.Time `json:"at"`
	InputID     string    `json:"input_id"`
	Generation  string    `json:"generation"`
	Kind        string    `json:"kind"`
	StartOffset string    `json:"start_offset"`
	EndOffset   string    `json:"end_offset"`
}
type InputIssue struct {
	At               time.Time `json:"at"`
	InputID          string    `json:"input_id"`
	Generation       string    `json:"generation,omitempty"`
	Kind             string    `json:"kind"`
	CheckpointOffset string    `json:"checkpoint_offset"`
	Code             string    `json:"code"`
}

// Accounting describes observed refusal/gap attempts; retryable unread source
// bytes and repeated gap checks are never counted as distinct lost events.
type Accounting struct {
	Format                          int            `json:"format"`
	Scope                           string         `json:"scope"`
	Since                           time.Time      `json:"since"`
	AdmissionBlocksLowerBound       string         `json:"admission_blocks_lower_bound"`
	AdmissionBytesLowerBound        string         `json:"admission_bytes_lower_bound"`
	SourceGapObservationsLowerBound string         `json:"source_gap_observations_lower_bound"`
	OversizedObservationsLowerBound string         `json:"oversized_observations_lower_bound"`
	UncleanRestarts                 string         `json:"unclean_restarts"`
	Uncertain                       bool           `json:"uncertain"`
	LastBlock                       *BlockBoundary `json:"last_block,omitempty"`
	LastGap                         *InputIssue    `json:"last_gap,omitempty"`
	LastOversized                   *InputIssue    `json:"last_oversized,omitempty"`
}

func unsigned(value string) (uint64, bool) {
	n, err := strconv.ParseUint(value, 10, 64)
	return n, err == nil && strconv.FormatUint(n, 10) == value
}
func utc(t time.Time) bool { _, offset := t.Zone(); return !t.IsZero() && offset == 0 }
func validInput(id string) bool {
	return id != "" && len(id) <= 128 && utf8.ValidString(id) && strings.IndexFunc(id, unicode.IsControl) == -1
}
func boundaryOffset(v string) (uint64, bool) {
	n, ok := unsigned(v)
	return n, ok && n <= math.MaxInt64
}
func (i InputIssue) valid(oversized bool) bool {
	_, offset := boundaryOffset(i.CheckpointOffset)
	if !utc(i.At) || !validInput(i.InputID) || i.Generation != "" && !uuidPattern.MatchString(i.Generation) || i.Kind != "file" && i.Kind != "journald" || !offset {
		return false
	}
	if oversized {
		return i.Code == "oversized_record"
	}
	switch i.Code {
	case "copytruncate_or_rewrite", "file_checkpoint_or_source_unavailable", "file_rotation_scan_limit", "journal_cursor_or_access_unavailable":
		return true
	}
	return false
}
func (a Accounting) Validate() error {
	b, bok := unsigned(a.AdmissionBlocksLowerBound)
	bytes, bytesok := unsigned(a.AdmissionBytesLowerBound)
	g, gok := unsigned(a.SourceGapObservationsLowerBound)
	o, ook := unsigned(a.OversizedObservationsLowerBound)
	u, uok := unsigned(a.UncleanRestarts)
	if a.Format != 1 || a.Scope != "log_inputs" || !utc(a.Since) || !bok || !bytesok || !gok || !ook || !uok || (u > 0 || g > 0) && !a.Uncertain || b <= math.MaxUint64/MaxEventBytes && bytes > b*MaxEventBytes || b == 0 && bytes != 0 || (b > 0) != (a.LastBlock != nil) || (g > 0) != (a.LastGap != nil) || (o > 0) != (a.LastOversized != nil) {
		return ErrIntegrity
	}
	if a.LastBlock != nil {
		v := a.LastBlock
		s, sok := boundaryOffset(v.StartOffset)
		e, eok := boundaryOffset(v.EndOffset)
		if !utc(v.At) || !validInput(v.InputID) || !uuidPattern.MatchString(v.Generation) || !sok || !eok || e < s || v.Kind != "file" && v.Kind != "journald" || v.Kind == "file" && (e == s || e-s > MaxEventBytes) || v.Kind == "journald" && e-s != 1 {
			return ErrIntegrity
		}
	}
	if a.LastGap != nil && !a.LastGap.valid(false) || a.LastOversized != nil && !a.LastOversized.valid(true) {
		return ErrIntegrity
	}
	return nil
}
func (a Accounting) Follows(previous Accounting) bool {
	if a.Validate() != nil || previous.Validate() != nil {
		return false
	}
	if !a.Since.Equal(previous.Since) {
		return a.Uncertain
	}
	for _, pair := range [][2]string{{a.AdmissionBlocksLowerBound, previous.AdmissionBlocksLowerBound}, {a.AdmissionBytesLowerBound, previous.AdmissionBytesLowerBound}, {a.SourceGapObservationsLowerBound, previous.SourceGapObservationsLowerBound}, {a.OversizedObservationsLowerBound, previous.OversizedObservationsLowerBound}, {a.UncleanRestarts, previous.UncleanRestarts}} {
		n, _ := unsigned(pair[0])
		p, _ := unsigned(pair[1])
		if n < p {
			return false
		}
	}
	if previous.Uncertain && !a.Uncertain {
		return false
	}
	return (previous.LastBlock == nil || a.LastBlock != nil && !a.LastBlock.At.Before(previous.LastBlock.At)) && (previous.LastGap == nil || a.LastGap != nil && !a.LastGap.At.Before(previous.LastGap.At)) && (previous.LastOversized == nil || a.LastOversized != nil && !a.LastOversized.At.Before(previous.LastOversized.At))
}
func (a Accounting) clone() Accounting {
	if a.LastBlock != nil {
		v := *a.LastBlock
		a.LastBlock = &v
	}
	if a.LastGap != nil {
		v := *a.LastGap
		a.LastGap = &v
	}
	if a.LastOversized != nil {
		v := *a.LastOversized
		a.LastOversized = &v
	}
	return a
}

type accountingState struct {
	Report Accounting `json:"report"`
	Active bool       `json:"active"`
}
type accountingLedger struct {
	file     spoolslot.Writer
	key      []byte
	binding  string
	revision uint64
	state    accountingState
}

func (l *accountingLedger) encode(s accountingState, revision uint64) ([]byte, error) {
	if s.Report.Validate() != nil {
		return nil, ErrIntegrity
	}
	// Input IDs may contain HTML metacharacters. Escaping those characters
	// would exceed the fixed slot despite a valid bounded report.
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(s); err != nil {
		return nil, err
	}
	return spoolslot.Encode(buffer.Bytes(), l.key, l.binding, revision)
}
func (l *accountingLedger) decode(raw []byte) (accountingState, uint64, bool) {
	var s accountingState
	p, revision, err := spoolslot.Decode(raw, l.key, l.binding)
	if err != nil || StrictJSON(p, &s) != nil || s.Report.Validate() != nil {
		return s, 0, false
	}
	return s, revision, true
}
func (l *accountingLedger) commit(s accountingState) error {
	if l.revision == math.MaxUint64 {
		return ErrIntegrity
	}
	revision := l.revision + 1
	raw, err := l.encode(s, revision)
	if err != nil {
		return err
	}
	if err = spoolslot.Write(l.file, raw, int64(revision%2*spoolslot.Bytes)); err != nil {
		return err
	}
	l.state, l.revision = s, revision
	return nil
}
func openAccounting(file *os.File, key []byte, source, namespace, agent string, existing bool) (*accountingLedger, error) {
	l := &accountingLedger{file: file, key: key, binding: logAccountingBinding(source, namespace, agent)}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || stat.Uid != uint32(os.Geteuid()) || info.Size() != 0 && info.Size() != spoolslot.FileBytes {
		return nil, ErrIntegrity
	}
	if info.Size() == 0 {
		l.state = accountingState{Report: Accounting{Format: 1, Scope: "log_inputs", Since: time.Now().UTC(), AdmissionBlocksLowerBound: "0", AdmissionBytesLowerBound: "0", SourceGapObservationsLowerBound: "0", OversizedObservationsLowerBound: "0", UncleanRestarts: "0", Uncertain: existing}}
		a, err := l.encode(l.state, 2)
		if err != nil {
			return nil, err
		}
		b, err := l.encode(l.state, 1)
		if err != nil {
			return nil, err
		}
		if err = spoolslot.Write(file, append(a, b...), 0); err != nil {
			return nil, err
		}
		l.revision = 2
	} else {
		raw := make([]byte, spoolslot.FileBytes)
		if n, err := file.ReadAt(raw, 0); err != nil || n != len(raw) {
			return nil, ErrIntegrity
		}
		a, ar, av := l.decode(raw[:spoolslot.Bytes])
		b, br, bv := l.decode(raw[spoolslot.Bytes:])
		if !av && !bv {
			return nil, ErrIntegrity
		}
		if bv && (!av || br > ar) {
			a, b, ar, br, av, bv = b, a, br, ar, bv, av
		}
		if av && bv && (ar-br != 1 || !a.Report.Follows(b.Report)) {
			return nil, ErrIntegrity
		}
		l.state, l.revision = a, ar
		if !av || !bv {
			l.state.Report.Uncertain = true
			l.state.Report.Since = time.Now().UTC()
		}
	}
	s := l.state
	if s.Active {
		n, _ := unsigned(s.Report.UncleanRestarts)
		if n == math.MaxUint64 {
			return nil, ErrIntegrity
		}
		s.Report.UncleanRestarts = strconv.FormatUint(n+1, 10)
		s.Report.Uncertain = true
	}
	s.Active = true
	if err = l.commit(s); err != nil {
		return nil, err
	}
	return l, nil
}

func increment(value string, by uint64) (string, error) {
	n, ok := unsigned(value)
	if !ok || by > math.MaxUint64-n {
		return "", ErrIntegrity
	}
	return strconv.FormatUint(n+by, 10), nil
}
func accountedTime(now time.Time, previous *time.Time, s *accountingState) time.Time {
	if previous != nil && now.Before(*previous) {
		s.Report.Uncertain = true
		return *previous
	}
	return now
}
func (l *accountingLedger) block(e Event, bytes int) error {
	s := l.state
	var err error
	if s.Report.AdmissionBlocksLowerBound, err = increment(s.Report.AdmissionBlocksLowerBound, 1); err != nil {
		return err
	}
	if s.Report.AdmissionBytesLowerBound, err = increment(s.Report.AdmissionBytesLowerBound, uint64(bytes)); err != nil {
		return err
	}
	var previous *time.Time
	if s.Report.LastBlock != nil {
		previous = &s.Report.LastBlock.At
	}
	at := accountedTime(time.Now().UTC(), previous, &s)
	s.Report.LastBlock = &BlockBoundary{at, e.InputID, e.Generation, e.Checkpoint.Kind, strconv.FormatInt(e.StartOffset, 10), strconv.FormatInt(e.EndOffset, 10)}
	return l.commit(s)
}
func (s *Store) observeIssue(input, kind, code string, oversized bool) error {
	return s.observeIssueAt(input, kind, code, oversized, nil)
}
func (s *Store) observeIssueAt(input, kind, code string, oversized bool, checkpoint *Position) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return err
	}
	state := s.accounting.state
	position := s.state.Positions[s.state.Active[input]]
	if checkpoint != nil {
		position = *checkpoint
	}
	i := InputIssue{At: time.Now().UTC(), InputID: input, Kind: kind, Generation: position.Generation, CheckpointOffset: strconv.FormatInt(position.Offset, 10), Code: code}
	var err error
	if oversized {
		state.Report.OversizedObservationsLowerBound, err = increment(state.Report.OversizedObservationsLowerBound, 1)
		if state.Report.LastOversized != nil {
			i.At = accountedTime(i.At, &state.Report.LastOversized.At, &state)
		}
		state.Report.LastOversized = &i
	} else {
		state.Report.SourceGapObservationsLowerBound, err = increment(state.Report.SourceGapObservationsLowerBound, 1)
		if state.Report.LastGap != nil {
			i.At = accountedTime(i.At, &state.Report.LastGap.At, &state)
		}
		state.Report.LastGap = &i
		state.Report.Uncertain = true
	}
	if err == nil {
		err = s.accounting.commit(state)
	}
	if err != nil {
		return s.poison(err)
	}
	return nil
}
func (s *Store) check() error {
	if s.closed {
		return os.ErrClosed
	}
	return s.fault
}
func (s *Store) poison(err error) error {
	s.fault = errors.Join(ErrIntegrity, err)
	if s.accounting != nil {
		state := s.accounting.state
		state.Report.Uncertain = true
		s.fault = errors.Join(s.fault, s.accounting.commit(state))
		s.accounting.state.Report.Uncertain = true
	}
	return s.fault
}
