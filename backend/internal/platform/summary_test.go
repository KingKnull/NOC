package platform

import (
	"context"
	"testing"
)

// A state-less incident is open. That is not a preference expressed here: the
// memory branch of SummaryCounts, ArchiveReadiness, the workspace-lifecycle
// constraint in migration 006 and the /summary completeness guard all already
// treat a missing state as open. The SQL branch of SummaryCounts did not, so the
// same retained row was counted as open or as closed depending only on whether
// the process happened to be running against PostgreSQL or memory.
//
// The row shape is real rather than invented: recovery/physical_backup_live_test.go
// and platform/preservation_live_test.go both insert incidents carrying a summary
// and no state.
func TestSummaryCountsTreatsMissingIncidentStateAsOpen(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()
	rows := map[string]Object{
		"incident-open":        {"id": ID(), "summary": "explicit open", "state": "open"},
		"incident-stateless":   {"id": ID(), "summary": "no state recorded"},
		"incident-resolved":    {"id": ID(), "summary": "explicitly done", "state": "resolved"},
		"incident-closed":      {"id": ID(), "summary": "explicitly done", "state": "closed"},
		"incident-raw-import":  {"id": ID(), "summary": "restored original", "status": "in_progress"},
		"incident-empty-state": {"id": ID(), "summary": "blank state", "state": ""},
	}
	for _, row := range rows {
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.Put(ctx, "incidents", row, 0)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var open int64
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		counts, err := tx.SummaryCounts(ctx, nil)
		open = Num(counts, "open_incidents")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// open, stateless, raw-import and empty-state are all open; resolved and
	// closed are not.
	if open != 4 {
		t.Fatalf("open_incidents = %d, want 4: a state-less incident must not be reported closed", open)
	}
}

// An acknowledgement that is missing or not the literal string "true" is not an
// acknowledgement. ArchiveReadiness and the Command Center ack tracker both use
// `coalesce(acknowledged,'false')<>'true'`; the memory branch required the Go
// boolean false, so an alert carrying "false" as a string counted as acknowledged.
func TestSummaryCountsTreatsNonTrueAcknowledgementAsUnacknowledged(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()
	rows := []Object{
		{"id": ID(), "summary": "absent", "state": "firing"},
		{"id": ID(), "summary": "bool false", "state": "firing", "acknowledged": false},
		{"id": ID(), "summary": "string false", "state": "firing", "acknowledged": "false"},
		{"id": ID(), "summary": "bool true", "state": "firing", "acknowledged": true},
		{"id": ID(), "summary": "string true", "state": "firing", "acknowledged": "true"},
	}
	for _, row := range rows {
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			return tx.Put(ctx, "alerts", row, 0)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var unacked, active int64
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		counts, err := tx.SummaryCounts(ctx, nil)
		unacked, active = Num(counts, "unacknowledged_alerts"), Num(counts, "active_alerts")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if active != 5 {
		t.Fatalf("active_alerts = %d, want 5", active)
	}
	if unacked != 3 {
		t.Fatalf("unacknowledged_alerts = %d, want 3: absent and non-true acknowledgements are unacknowledged", unacked)
	}
}
