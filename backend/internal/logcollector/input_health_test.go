package logcollector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInputPollObservationsPreserveKnownCausesAndHideErrorText(t *testing.T) {
	at := time.Now().UTC()
	for _, item := range []struct {
		err  error
		want string
	}{
		{ErrCapacity, "admission_backpressure"}, {ErrIntegrity, "spool_integrity_failure"},
		{ErrInputGap, "file_checkpoint_or_source_unavailable"}, {ErrRewriteGap, "copytruncate_or_rewrite"},
		{ErrRotationScanLimit, "file_rotation_scan_limit"}, {ErrOversized, "oversized_record"},
		{journalSourceFailure("journal_cursor_unavailable_or_collection_denied"), "journal_cursor_or_access_unavailable"},
		{errors.New("private /secret/path and external log bytes"), "collection_unconfirmed"},
		{context.Canceled, "collection_unconfirmed"},
	} {
		o := CompletedInputPoll(at, item.err)
		if o.Validate() != nil || o.State != "attention" || len(o.Issues) != 1 || o.Issues[0] != item.want || !o.ObservedAt.Equal(at) {
			t.Fatal(o)
		}
		raw, _ := json.Marshal(o)
		if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "external log") {
			t.Fatal("diagnostic leaked", string(raw))
		}
	}
	if o := CompletedInputPoll(at, errors.Join(ErrCapacity, ErrRewriteGap)); o.Validate() != nil || strings.Join(o.Issues, ",") != "admission_backpressure,copytruncate_or_rewrite" {
		t.Fatal("simultaneous issues collapsed", o)
	}
	if o := CompletedInputPoll(at, fmt.Errorf("wrapped: %w", errors.Join(ErrCapacity, errors.New("private unknown failure"), ErrCapacity))); o.Validate() != nil || strings.Join(o.Issues, ",") != "admission_backpressure,collection_unconfirmed" {
		t.Fatal("unknown joined cause hidden or repeated", o)
	}
	o := CompletedInputPoll(at, nil)
	if o.Validate() != nil || o.State != "available" || len(o.Issues) != 0 || (InputObservation{State: "pending"}).Validate() != nil {
		t.Fatal("poll or pending provenance invalid", o)
	}
	copy := o.Clone()
	*copy.ObservedAt = at.Add(time.Second)
	if !o.ObservedAt.Equal(at) {
		t.Fatal("observer changed runtime clock")
	}
	for _, invalid := range []InputObservation{
		{State: "pending", ObservedAt: &at}, {State: "available"},
		{State: "attention", ObservedAt: &at}, {State: "available", ObservedAt: &at, Issues: []string{"admission_backpressure"}},
		{State: "attention", ObservedAt: &at, Issues: []string{"private path"}},
		{State: "attention", ObservedAt: &at, Issues: []string{"admission_backpressure", "admission_backpressure"}},
	} {
		if invalid.Validate() == nil {
			t.Fatal("invalid observation accepted", invalid)
		}
	}
}

func TestCopytruncateAndCapacityRemainSeparateWithOriginalPreserved(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source")
	if err := os.WriteFile(path, []byte("original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := testOptions(t)
	opts.Directory = filepath.Join(root, "queue")
	opts.MaxEvents = 1
	s := testStore(t, opts)
	defer s.Close()
	r, err := NewFileReader(s, FileInput{ID: "source", Path: path, MaxLines: 1, AssemblyTimeoutSeconds: 1, Mode: "live_recovery"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if n, err := r.Poll(context.Background(), time.Now(), 8); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	original := pending(t, s)[0]
	if err := os.WriteFile(path, []byte("changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	n, err := r.Poll(context.Background(), time.Now(), 8)
	if n != 0 || !errors.Is(err, ErrCapacity) || !errors.Is(err, ErrRewriteGap) {
		t.Fatal("lost concurrent cause", n, err)
	}
	observation := CompletedInputPoll(time.Now(), err)
	if strings.Join(observation.Issues, ",") != "admission_backpressure,copytruncate_or_rewrite" {
		t.Fatal(observation)
	}
	still := pending(t, s)
	if len(still) != 1 || still[0].EventID != original.EventID || still[0].RawSHA256 != original.RawSHA256 || still[0].RawBase64 != original.RawBase64 {
		t.Fatal("original replaced", still)
	}
	a := s.Stats().Accounting
	if a == nil || a.SourceGapObservationsLowerBound != "1" || a.AdmissionBlocksLowerBound != "1" {
		t.Fatal("independent accounting lost", a)
	}
}
