package platform

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// Block only the search boundary, after the cycle captured configuration and
// baseline versions. No production hook or timing-based race oracle is needed.
type anomalyBlockedSearch struct {
	*logTestBackend
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (b *anomalyBlockedSearch) Search(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	b.once.Do(func() { close(b.started) })
	select {
	case <-b.release:
	case <-ctx.Done():
		return logintel.SearchResult{}, ctx.Err()
	}
	return b.logTestBackend.Search(ctx, req)
}

func anomalyStateSnapshot(t *testing.T, store *Store) string {
	t.Helper()
	state := Object{}
	if err := store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, kind := range []string{"anomaly", "baseline", "template", "investigation"} {
			rows, err := tx.logPage(context.Background(), kind, "", "", Membership{ID: CoreWorkspace}, 1001)
			if err != nil {
				return err
			}
			state[kind] = rows
		}
		alerts, err := tx.Page(context.Background(), "alerts", PageOptions{Limit: 100})
		state["alerts"] = alerts
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return string(Marshal(state))
}

func TestAnomalyCycleRejectsChangedAuthorityAndBaseline(t *testing.T) {
	for _, action := range []string{"disable", "edit", "retrain", "competing_cycle"} {
		t.Run(action, func(t *testing.T) {
			f, backend := newLogsFixture(t)
			source, _ := enabledLogSource(t, f)
			seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
			detector := enabledVolumeDetector(t, f)
			if _, err := f.s.RunAnomalyCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			blocked := &anomalyBlockedSearch{logTestBackend: backend, started: make(chan struct{}), release: make(chan struct{})}
			f.s.Logs.Backend = blocked
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace); done <- err }()
			select {
			case <-blocked.started:
			case <-ctx.Done():
				t.Fatal("cycle did not reach search")
			}
			if action == "competing_cycle" {
				other := &Server{Store: f.store, Logs: &LogRuntime{Backend: backend}}
				if _, err := other.RunAnomalyCycle(ctx, CoreWorkspace); err != nil {
					t.Fatal(err)
				}
			} else if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				if action == "retrain" {
					rows, err := tx.logPage(ctx, "baseline", "", "", Membership{ID: CoreWorkspace}, 100)
					if err != nil {
						return err
					}
					if len(rows) == 0 {
						t.Fatal("missing learned baseline")
					}
					row := rows[0]
					row["state"] = "learning"
					row["definition"] = detectorDefinitionFrom(logintel.Baseline{Key: Str(row, "key"), State: "learning", Superseded: true})
					return tx.logPut(ctx, "baseline", row, Num(row, "version"))
				}
				row, err := tx.logGet(ctx, "detector_config", Str(detector, "id"))
				if err != nil {
					return err
				}
				definition := detectorDefinitionFrom(row["definition"])
				if action == "disable" {
					row["state"] = "disabled"
					definition["enabled"] = false
				} else {
					definition["threshold"] = 99
				}
				row["definition"] = definition
				return tx.logPut(ctx, "detector_config", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
			expected := anomalyStateSnapshot(t, f.store)
			close(blocked.release)
			if err := <-done; !errors.Is(err, ErrConflict) {
				t.Fatalf("stale evaluation was not rejected: %v", err)
			}
			if actual := anomalyStateSnapshot(t, f.store); actual != expected {
				t.Fatal("stale evaluation changed metadata or alerts")
			}
		})
	}
}

func TestAnomalyBaselineIdentitySeparatesDefinitions(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	row := enabledVolumeDetector(t, f)
	ctx := context.Background()
	if _, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	var first []Object
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		first, err = tx.logPage(ctx, "baseline", "", "", Membership{ID: CoreWorkspace}, 100)
		if err != nil {
			return err
		}
		current, err := tx.logGet(ctx, "detector_config", Str(row, "id"))
		if err != nil {
			return err
		}
		cfg := detectorDefinitionFrom(current["definition"])
		cfg["window_seconds"] = 600
		current["definition"] = cfg
		return tx.logPut(ctx, "detector_config", current, Num(current, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(ctx, "baseline", "", "", Membership{ID: CoreWorkspace}, 100)
		if err != nil {
			return err
		}
		if len(rows) != 2 || len(first) != 1 {
			t.Fatalf("definitions shared or lost a baseline: %d / %d", len(rows), len(first))
		}
		for _, old := range first {
			preserved, err := tx.logGet(ctx, "baseline", Str(old, "id"))
			if err != nil {
				return err
			}
			if string(Marshal(old)) != string(Marshal(preserved)) {
				t.Fatal("new definition replaced old statistics")
			}
		}
		for _, baseline := range rows {
			if !strings.HasPrefix(Str(baseline, "key"), Str(row, "id")+"|") {
				t.Fatal("baseline has no detector binding")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAnomalyCycleRotatesBeyondDetectorBudget(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < maxDetectorRunsPerCycle+1; i++ {
			cfg := DefaultDetectorConfigs()[0]
			cfg.ID = ID()
			cfg.Enabled = true
			cfg.MinSamples = 4
			row := detectorObject(tx, "synthetic fixture", cfg, "enabled")
			row["id"] = cfg.ID
			if err := tx.logPut(ctx, "detector_config", row, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		stats, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace)
		if err != nil || stats.DetectorRuns != maxDetectorRunsPerCycle || stats.State != "partial" {
			t.Fatalf("bounded rotation: %+v %v", stats, err)
		}
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(ctx, "baseline", "", "", Membership{ID: CoreWorkspace}, 100)
		if err != nil {
			return err
		}
		if len(rows) != maxDetectorRunsPerCycle+1 {
			t.Fatalf("a detector was starved: %d baselines", len(rows))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAnomalyRetainedLegacyBaselinesDoNotCrowdOutCurrentDefinition(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	enabledVolumeDetector(t, f)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 1001; i++ {
			row := NewObject(tx.now, Object{"site": "", "key": "legacy-" + ID(), "state": "ready", "definition": Object{"key": "legacy"}})
			if err := tx.logPut(ctx, "baseline", row, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stats, err := f.s.RunAnomalyCycle(ctx, CoreWorkspace)
	if err != nil || stats.Baselines != 1 || stats.Emitted != 1 {
		t.Fatalf("legacy retention blocked current detection: %+v %v", stats, err)
	}
}

func TestAnomalyManualCycleRechecksSiteAccessBeforeCommit(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	seedAnomalyEvents(t, backend, Str(source, "site"), 20, 5)
	detector := enabledVolumeDetector(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, err := tx.logGet(ctx, "detector_config", Str(detector, "id"))
		if err != nil {
			return err
		}
		row["site"] = Str(source, "site")
		return tx.logPut(ctx, "detector_config", row, Num(row, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	actor, cookie := logsReviewer(t, f)
	f.auth.mu.Lock()
	f.auth.Memberships[actor.ID][0].Sites = []string{Str(source, "site")}
	f.auth.mu.Unlock()
	blocked := &anomalyBlockedSearch{logTestBackend: backend, started: make(chan struct{}), release: make(chan struct{})}
	f.s.Logs.Backend = blocked
	done := make(chan int, 1)
	go func() {
		done <- logDoAs(f, actor, cookie, "POST", "/api/v1/workspaces/"+CoreWorkspace+"/logs/detectors/"+Str(detector, "id")+"/evaluate", Object{}, 0).Code
	}()
	select {
	case <-blocked.started:
	case <-ctx.Done():
		t.Fatal("manual cycle did not reach search")
	}
	expected := anomalyStateSnapshot(t, f.store)
	f.auth.mu.Lock()
	f.auth.Memberships[actor.ID][0].Sites = []string{"foreign-site"}
	f.auth.mu.Unlock()
	close(blocked.release)
	select {
	case status := <-done:
		if status != 404 {
			t.Fatalf("revoked site access published results: %d", status)
		}
	case <-ctx.Done():
		t.Fatal("manual evaluation did not finish")
	}
	if actual := anomalyStateSnapshot(t, f.store); actual != expected {
		t.Fatal("revoked site evaluation changed retained state")
	}
}
