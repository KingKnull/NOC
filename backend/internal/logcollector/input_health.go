package logcollector

import (
	"context"
	"errors"
	"sort"
	"time"
)

// These codes are observations, not assertions of exact source loss or a
// particular permission failure. Error text and paths never enter this view.
var inputIssueCodes = map[string]bool{
	"admission_backpressure": true, "spool_integrity_failure": true,
	"oversized_record": true, "copytruncate_or_rewrite": true,
	"file_checkpoint_or_source_unavailable": true, "file_rotation_scan_limit": true,
	"journal_cursor_or_access_unavailable": true, "collection_unconfirmed": true,
}

type InputObservation struct {
	State      string     `json:"state"`
	ObservedAt *time.Time `json:"observed_at,omitempty"`
	Issues     []string   `json:"issues,omitempty"`
}

func (o InputObservation) Validate() error {
	if o.State == "pending" {
		if o.ObservedAt == nil && len(o.Issues) == 0 {
			return nil
		}
		return errors.New("collector_input_observation_invalid")
	}
	if o.ObservedAt == nil || o.ObservedAt.IsZero() || o.ObservedAt.Location() == nil {
		return errors.New("collector_input_observation_invalid")
	}
	_, offset := o.ObservedAt.Zone()
	if offset != 0 || o.State != "available" && o.State != "attention" || o.State == "available" && len(o.Issues) != 0 || o.State == "attention" && (len(o.Issues) < 1 || len(o.Issues) > len(inputIssueCodes)) {
		return errors.New("collector_input_observation_invalid")
	}
	for i, code := range o.Issues {
		if !inputIssueCodes[code] || i > 0 && code <= o.Issues[i-1] {
			return errors.New("collector_input_observation_invalid")
		}
	}
	return nil
}

func (o InputObservation) Clone() InputObservation {
	o.Issues = append([]string(nil), o.Issues...)
	if o.ObservedAt != nil {
		at := *o.ObservedAt
		o.ObservedAt = &at
	}
	return o
}

// CompletedInputPoll classifies known typed causes only. Unknown failures and
// cancellation remain unconfirmed; success means one completed poll, not full
// collection coverage, receipt confirmation, or absence of historical gaps.
func CompletedInputPoll(at time.Time, err error) InputObservation {
	at = at.UTC()
	o := InputObservation{State: "available", ObservedAt: &at}
	if err == nil {
		return o
	}
	o.State = "attention"
	causes := []struct {
		cause error
		code  string
	}{
		{ErrCapacity, "admission_backpressure"}, {ErrIntegrity, "spool_integrity_failure"},
		{ErrOversized, "oversized_record"}, {ErrRewriteGap, "copytruncate_or_rewrite"},
		{ErrInputGap, "file_checkpoint_or_source_unavailable"}, {ErrRotationScanLimit, "file_rotation_scan_limit"},
		{ErrJournalSource, "journal_cursor_or_access_unavailable"},
	}
	seen := map[string]bool{}
	var classify func(error)
	classify = func(cause error) {
		if cause == nil {
			return
		}
		if joined, ok := cause.(interface{ Unwrap() []error }); ok {
			for _, child := range joined.Unwrap() {
				classify(child)
			}
			return
		}
		for _, item := range causes {
			match := cause == item.cause
			if typed, ok := cause.(interface{ Is(error) bool }); ok {
				match = match || typed.Is(item.cause)
			}
			if match {
				seen[item.code] = true
				return
			}
		}
		if wrapped, ok := cause.(interface{ Unwrap() error }); ok {
			classify(wrapped.Unwrap())
			return
		}
		seen["collection_unconfirmed"] = true
	}
	classify(err)
	if len(seen) == 0 || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		seen["collection_unconfirmed"] = true
	}
	for code := range seen {
		o.Issues = append(o.Issues, code)
	}
	sort.Strings(o.Issues)
	return o
}

// Keep the original local diagnostic while exposing an explicit typed category.
type journalSourceError struct{ cause error }

func (e journalSourceError) Error() string        { return e.cause.Error() }
func (e journalSourceError) Unwrap() error        { return e.cause }
func (e journalSourceError) Is(target error) bool { return target == ErrJournalSource }

func journalSourceFailure(code string) error {
	return journalSourceError{errors.New(code)}
}
