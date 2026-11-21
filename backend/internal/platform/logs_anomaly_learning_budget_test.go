package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// An exact oversized day is cheap to identify, but paging it cannot finish in
// the worker slice. Fail deterministically if a second day page is attempted;
// the smaller retained window is backed by the ordinary fixture's real events.
type anomalyOversizedLearningBackend struct {
	*logTestBackend
	requests []logintel.SearchRequest
}

func (b *anomalyOversizedLearningBackend) Search(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	b.requests = append(b.requests, req)
	if req.To.Sub(req.From) > time.Hour {
		if req.Cursor != "" {
			return logintel.SearchResult{}, context.DeadlineExceeded
		}
		return logintel.SearchResult{Events: []logintel.Event{}, Count: logintel.MaxAnomalyEvents + 1, CountExact: true, Complete: false, NextCursor: "slow-full-history", AsOf: req.AsOf}, nil
	}
	return b.logTestBackend.Search(ctx, req)
}

func TestAnomalyOversizedColdStartFallsBackBeforePagingAndPersistsProgress(t *testing.T) {
	f, backend := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	detector := enabledVolumeDetector(t, f)
	// Keep the operating defaults' twenty-sample prerequisite. The first
	// truncated hour cannot become a ready twenty-bucket baseline.
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.logGet(context.Background(), "detector_config", Str(detector, "id"))
		if err != nil {
			return err
		}
		definition := detectorDefinitionFrom(row["definition"])
		definition["min_samples"] = 20
		row["definition"] = definition
		return tx.logPut(context.Background(), "detector_config", row, Num(row, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	wrapped := &anomalyOversizedLearningBackend{logTestBackend: backend}
	f.s.Logs.Backend = wrapped
	stats, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace)
	if err != nil {
		t.Fatalf("oversized cold start never reached its bounded fallback: %+v / %v", stats, err)
	}
	if stats.Baselines != 1 || stats.Emitted != 0 || stats.State != "learning" || !strings.Contains(stats.Detail, "learning window truncated to 3600s") {
		t.Fatalf("truncated learning invented readiness or lost progress: %+v", stats)
	}
	if len(wrapped.requests) < 2 || wrapped.requests[0].To.Sub(wrapped.requests[0].From) != 24*time.Hour || wrapped.requests[1].To.Sub(wrapped.requests[1].From) != time.Hour {
		t.Fatalf("wrong cold-start/fallback intervals: %+v", wrapped.requests)
	}
	for _, req := range wrapped.requests {
		if req.To.Sub(req.From) > time.Hour && req.Cursor != "" {
			t.Fatal("paged a history known to exceed the detector cap")
		}
		if req.Scope.WorkspaceID != CoreWorkspace || !req.AsOf.Equal(req.To) {
			t.Fatal("changed scope or receipt cutoff")
		}
	}
	var beforeSamples int64
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(context.Background(), "baseline", "", "", Membership{ID: CoreWorkspace}, 10)
		if err != nil {
			return err
		}
		if len(rows) != 1 || Num(rows[0], "sample_count") == 0 {
			t.Fatal("no actual baseline samples persisted")
		}
		beforeSamples = Num(rows[0], "sample_count")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wrapped.requests = nil
	if _, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if len(wrapped.requests) == 0 || wrapped.requests[0].To.Sub(wrapped.requests[0].From) != 10*time.Minute {
		t.Fatal("follow-up re-read the cold-start day rather than using retained baseline history")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(context.Background(), "baseline", "", "", Membership{ID: CoreWorkspace}, 10)
		if err == nil && (len(rows) != 1 || Num(rows[0], "sample_count") != beforeSamples) {
			t.Fatal("repeated evidence changed retained sample count")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBoundedLogWindowKeepsHardCapAndExactBoundaryWithoutSampling(t *testing.T) {
	for _, tc := range []struct {
		name       string
		count      int
		exact      bool
		returned   int
		budget     int
		wantBudget bool
	}{
		{"exact boundary", 2, true, 2, 2, false},
		{"exact oversized", 3, true, 2, 2, true},
		{"unknown count at boundary", 999999, false, 2, 2, false},
		{"unknown count cannot bypass cap", 0, false, 3, 2, true},
		{"invalid zero budget", 0, true, 0, 0, true},
		{"budget cannot exceed rule cap", 0, true, 0, logintel.MaxRuleEvents + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, base := newLogsFixture(t)
			now := f.store.Clock().UTC()
			f.s.Logs.Backend = &boundedWindowResponseBackend{logTestBackend: base, response: func(req logintel.SearchRequest) (logintel.SearchResult, error) {
				events := []logintel.Event{}
				for i := 0; i < tc.returned; i++ {
					events = append(events, logintel.Event{EventID: ID(), WorkspaceID: CoreWorkspace, Site: "fixture-site", Timestamp: now.Add(-time.Minute), Message: "labelled bounded-window fixture"})
				}
				return logintel.SearchResult{Events: events, Count: tc.count, CountExact: tc.exact, Complete: true, AsOf: req.AsOf}, nil
			}}
			rows, err := f.s.logWindowAtBounded(context.Background(), Membership{ID: CoreWorkspace}, now.Add(-time.Hour), now, now, tc.budget)
			if tc.wantBudget {
				if !errors.Is(err, logintel.ErrRuleBudget) || rows != nil {
					t.Fatalf("oversized window exposed partial evidence: rows=%d error=%v", len(rows), err)
				}
			} else if err != nil || len(rows) != tc.returned {
				t.Fatalf("valid complete window lost: rows=%d error=%v", len(rows), err)
			}
		})
	}
}

func TestBoundedLogWindowDoesNotHideForeignEvidenceOrChangedCutoffBehindCount(t *testing.T) {
	for _, failure := range []string{"workspace", "site", "clock", "snapshot"} {
		t.Run(failure, func(t *testing.T) {
			f, base := newLogsFixture(t)
			now := f.store.Clock().UTC()
			f.s.Logs.Backend = &boundedWindowResponseBackend{logTestBackend: base, response: func(req logintel.SearchRequest) (logintel.SearchResult, error) {
				event := logintel.Event{EventID: ID(), WorkspaceID: CoreWorkspace, Site: "allowed", Timestamp: now.Add(-time.Minute)}
				cutoff := req.AsOf
				switch failure {
				case "workspace":
					event.WorkspaceID = ID()
				case "site":
					event.Site = "foreign"
				case "clock":
					event.Timestamp = now
				case "snapshot":
					cutoff = cutoff.Add(time.Second)
				}
				return logintel.SearchResult{Events: []logintel.Event{event}, Count: logintel.MaxAnomalyEvents + 1, CountExact: true, Complete: false, NextCursor: "next", AsOf: cutoff}, nil
			}}
			rows, err := f.s.logWindowAtBounded(context.Background(), Membership{ID: CoreWorkspace, Sites: []string{"allowed"}}, now.Add(-time.Hour), now, now, logintel.MaxAnomalyEvents)
			if err == nil || errors.Is(err, logintel.ErrRuleBudget) || rows != nil {
				t.Fatalf("invalid evidence hidden behind budget: %v", err)
			}
		})
	}
}

func TestAnomalyColdStartDoesNotShrinkOnTransportFailureOrCancellation(t *testing.T) {
	for _, failure := range []error{errors.New("labelled transport fixture outage"), context.Canceled, context.DeadlineExceeded} {
		t.Run(failure.Error(), func(t *testing.T) {
			f, base := newLogsFixture(t)
			enabledVolumeDetector(t, f)
			before := anomalyStateSnapshot(t, f.store)
			calls := 0
			f.s.Logs.Backend = &boundedWindowResponseBackend{logTestBackend: base, response: func(logintel.SearchRequest) (logintel.SearchResult, error) {
				calls++
				return logintel.SearchResult{}, failure
			}}
			_, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace)
			if !errors.Is(err, failure) || calls != 1 {
				t.Fatalf("retried/shrank an unavailable window: calls=%d err=%v", calls, err)
			}
			if anomalyStateSnapshot(t, f.store) != before {
				t.Fatal("failed evidence read changed baselines, detections or alerts")
			}
		})
	}
}

type boundedWindowResponseBackend struct {
	*logTestBackend
	response func(logintel.SearchRequest) (logintel.SearchResult, error)
}

func (b *boundedWindowResponseBackend) Search(_ context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	return b.response(req)
}

func TestLogWindowRejectsExactOversizedCountWithoutFollowingCursor(t *testing.T) {
	for _, exact := range []bool{true, false} {
		t.Run(map[bool]string{true: "exact", false: "unmeasured"}[exact], func(t *testing.T) {
			f, base := newLogsFixture(t)
			calls := 0
			f.s.Logs.Backend = &boundedWindowResponseBackend{logTestBackend: base, response: func(req logintel.SearchRequest) (logintel.SearchResult, error) {
				calls++
				if req.Cursor != "" {
					return logintel.SearchResult{Events: []logintel.Event{}, Complete: true, Count: logintel.MaxRuleEvents + 1, CountExact: exact, AsOf: req.AsOf}, nil
				}
				return logintel.SearchResult{Events: []logintel.Event{}, Complete: false, Count: logintel.MaxRuleEvents + 1, CountExact: exact, NextCursor: "next", AsOf: req.AsOf}, nil
			}}
			now := f.store.Clock().UTC()
			_, err := f.s.logWindowAt(context.Background(), Membership{ID: CoreWorkspace}, now.Add(-time.Hour), now, now)
			if exact && (!errors.Is(err, logintel.ErrRuleBudget) || calls != 1) {
				t.Fatalf("exact oversized window was paged: calls=%d error=%v", calls, err)
			}
			if !exact && (err != nil || calls != 2) {
				t.Fatalf("unmeasured count treated as exact: calls=%d error=%v", calls, err)
			}
		})
	}
}
