//go:build linux

package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/influxdata/telegraf/internal/aether/state"
)

type testRuntime struct {
	entered chan struct{}
	err     error
	exit    bool
}

type acknowledgementRuntime struct {
	entered chan struct{}
	stats   Stats
}

func (r *acknowledgementRuntime) Run(ctx context.Context) error {
	close(r.entered)
	<-ctx.Done()
	return ctx.Err()
}

func (r *acknowledgementRuntime) Stats() Stats { return r.stats }

func (r *testRuntime) Run(ctx context.Context) error {
	if r.entered != nil {
		close(r.entered)
	}
	if r.exit {
		return r.err
	}
	<-ctx.Done()
	return ctx.Err()
}

func (*testRuntime) Stats() Stats {
	return Stats{Inputs: []Collector{{Plugin: "fixture", Errors: 2}}, Outputs: []Collector{{Plugin: "fixture", QueuedMetrics: 3}}}
}

func storeForTest(t *testing.T) (*state.Store, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := state.Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func TestCancellationWaitsForRuntimeAndRetainsHonestHealth(t *testing.T) {
	store, _ := storeForTest(t)
	runner := &testRuntime{entered: make(chan struct{})}
	s := Supervisor{Store: store, Factory: func() (Runtime, error) { return runner, nil }, Version: "fixture", Interval: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-runner.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("runtime did not enter")
	}
	if held, err := store.LeaseHeld(); err != nil || !held {
		t.Fatalf("runtime lease: %v/%v", held, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runtime did not stop")
	}
	var health Health
	if err := store.ReadHealth(&health); err != nil {
		t.Fatal(err)
	}
	if health.State != "stopped" || health.StoppedAt == nil || health.ProducerID == "" || health.Readiness != "unknown" || health.Enrollment != "not_enrolled" || health.LastSuccessfulExport != nil {
		t.Fatalf("dishonest health: %+v", health)
	}
	if health.Stats.Inputs[0].Errors != 2 || health.Stats.Outputs[0].QueuedMetrics != 3 {
		t.Fatal("lost runtime measurements")
	}
	if held, err := store.LeaseHeld(); err != nil || held {
		t.Fatalf("runtime lease retained: %v/%v", held, err)
	}
}

func TestLastAcknowledgedExportSurvivesRuntimeRestart(t *testing.T) {
	store, _ := storeForTest(t)
	acknowledged := time.Date(2026, time.December, 2, 12, 30, 0, 0, time.UTC)

	run := func(stats Stats) {
		runner := &acknowledgementRuntime{entered: make(chan struct{}), stats: stats}
		s := Supervisor{Store: store, Factory: func() (Runtime, error) { return runner, nil }, Version: "fixture", Interval: 10 * time.Millisecond}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		select {
		case <-runner.entered:
		case <-time.After(3 * time.Second):
			cancel()
			t.Fatal("runtime did not enter")
		}
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("runtime did not stop")
		}
	}

	run(Stats{Outputs: []Collector{{Plugin: "fixture", LastAcknowledgedAt: &acknowledged}}})
	run(Stats{Outputs: []Collector{{Plugin: "fixture"}}})

	var health Health
	if err := store.ReadHealth(&health); err != nil {
		t.Fatal(err)
	}
	if health.State != "stopped" || health.LastSuccessfulExport == nil || !health.LastSuccessfulExport.Equal(acknowledged) {
		t.Fatalf("last confirmed export was lost across restart: %+v", health)
	}
}

func TestRuntimeAndFactoryFailuresPublishFailureWithoutPrivateError(t *testing.T) {
	for _, factoryFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "runtime", true: "factory"}[factoryFailure], func(t *testing.T) {
			store, dir := storeForTest(t)
			s := Supervisor{Store: store, Factory: func() (Runtime, error) {
				if factoryFailure {
					var typedNil *testRuntime
					return typedNil, errors.New("private-credential-value")
				}
				return &testRuntime{exit: true, err: errors.New("private-credential-value")}, nil
			}}
			if err := s.Run(context.Background()); err == nil {
				t.Fatal("reported failed runtime as success")
			}
			var health Health
			if err := store.ReadHealth(&health); err != nil || health.State != "failed" {
				t.Fatalf("failure evidence: %+v/%v", health, err)
			}
			raw, _ := os.ReadFile(filepath.Join(dir, "health.json"))
			if strings.Contains(string(raw), "private-credential-value") {
				t.Fatal("private failure leaked to health")
			}
		})
	}
}

func TestDuplicateRuntimeDoesNotConstructSecondCollector(t *testing.T) {
	store, _ := storeForTest(t)
	lease, err := store.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	called := false
	s := Supervisor{Store: store, Factory: func() (Runtime, error) { called = true; return &testRuntime{exit: true}, nil }}
	if err := s.Run(context.Background()); !errors.Is(err, state.ErrInUse) || called {
		t.Fatalf("second runtime constructed: %v/%v", called, err)
	}
}

func TestUnexpectedRuntimeExitIsNotSuccessfulStop(t *testing.T) {
	store, _ := storeForTest(t)
	s := Supervisor{Store: store, Factory: func() (Runtime, error) { return &testRuntime{exit: true}, nil }}
	if err := s.Run(context.Background()); err == nil {
		t.Fatal("unexpected exit was successful")
	}
	var health Health
	if err := store.ReadHealth(&health); err != nil || health.State != "failed" {
		t.Fatalf("unexpected exit evidence: %+v/%v", health, err)
	}
}

func TestHealthFailurePreventsCollectorConstruction(t *testing.T) {
	store, dir := storeForTest(t)
	if err := os.Mkdir(filepath.Join(dir, "health.json"), 0700); err != nil {
		t.Fatal(err)
	}
	called := false
	s := Supervisor{Store: store, Factory: func() (Runtime, error) { called = true; return &testRuntime{exit: true}, nil }}
	if err := s.Run(context.Background()); err == nil || called {
		t.Fatalf("started without health persistence: %v/%v", called, err)
	}
}

func TestCancelledContextDoesNotStartRuntime(t *testing.T) {
	store, dir := storeForTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	s := Supervisor{Store: store, Factory: func() (Runtime, error) { called = true; return &testRuntime{exit: true}, nil }}
	if err := s.Run(ctx); !errors.Is(err, context.Canceled) || called {
		t.Fatalf("cancelled startup: %v/%v", called, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("cancelled startup wrote state")
	}
}
