package sentinel

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testCollector struct {
	name    string
	collect func(context.Context) (Collection, error)
}

func (c *testCollector) Name() string                                    { return c.name }
func (c *testCollector) Collect(ctx context.Context) (Collection, error) { return c.collect(ctx) }
func (*testCollector) Close() error                                      { return nil }

func TestRunnerContextDeadlineAndLocalIdentity(t *testing.T) {
	collector := &testCollector{name: "fixture", collect: func(ctx context.Context) (Collection, error) {
		return Collection{ObservedAt: time.Now().UTC(), Capabilities: []Capability{{Source: "fixture", State: "available"}}}, nil
	}}
	var published []Sample
	runner := Runner{Schedules: []Schedule{{collector, time.Second, 100 * time.Millisecond}}, ConfigRevision: 1, ConfigSHA256: strings.Repeat("a", 64), MaxConcurrent: 1, Sink: SinkFunc(func(ctx context.Context, sample Sample) error { published = append(published, sample); return nil })}
	if err := runner.CollectOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 || published[0].IdentityState != "unenrolled" || published[0].Sequence != "1" || published[0].ConfigRevision != "1" || published[0].Format != SampleFormat {
		t.Fatalf("wrong local provenance: %+v", published)
	}
	collector.collect = func(ctx context.Context) (Collection, error) { <-ctx.Done(); return Collection{}, ctx.Err() }
	started := time.Now()
	if err := runner.CollectOnce(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline hidden: %v", err)
	}
	if time.Since(started) > time.Second || len(published) != 1 {
		t.Fatalf("timed out source was published or stalled: %+v", published)
	}
}

func TestRunnerPreservesPublicationFailure(t *testing.T) {
	collector := &testCollector{name: "fixture", collect: func(context.Context) (Collection, error) { return Collection{ObservedAt: time.Now()}, nil }}
	want := errors.New("fixture output full")
	var health CollectorHealth
	runner := Runner{Schedules: []Schedule{{collector, time.Second, time.Second}}, ConfigRevision: 1, ConfigSHA256: strings.Repeat("b", 64), MaxConcurrent: 1, Sink: SinkFunc(func(context.Context, Sample) error { return want }), Report: func(h CollectorHealth) { health = h }}
	if err := runner.CollectOnce(context.Background()); !errors.Is(err, want) {
		t.Fatalf("publication became success: %v", err)
	}
	if health.State != "unavailable" || health.Code != "publication_unconfirmed" {
		t.Fatalf("health invented publication: %+v", health)
	}
}

func TestRunnerBoundsConcurrencyAndStopsWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var active, maxActive, calls atomic.Int32
	entered := make(chan struct{}, 2)
	collect := func(ctx context.Context) (Collection, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			old := maxActive.Load()
			if n <= old || maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		calls.Add(1)
		entered <- struct{}{}
		<-ctx.Done()
		return Collection{}, ctx.Err()
	}
	runner := Runner{Schedules: []Schedule{{&testCollector{"one", collect}, time.Second, time.Second}, {&testCollector{"two", collect}, time.Second, time.Second}}, ConfigRevision: 1, ConfigSHA256: strings.Repeat("c", 64), MaxConcurrent: 1, Sink: SinkFunc(func(context.Context, Sample) error { return nil })}
	finished := make(chan error, 1)
	go func() { finished <- runner.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not collect")
	}
	if err := runner.CollectOnce(context.Background()); err == nil {
		t.Fatal("runner allowed simultaneous lifecycle")
	}
	cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("collector workers leaked on cancellation")
	}
	if maxActive.Load() != 1 || active.Load() != 0 || calls.Load() < 1 {
		t.Fatalf("concurrency bounds ignored: active=%d max=%d calls=%d", active.Load(), maxActive.Load(), calls.Load())
	}
}

func TestRunnerSerializesHealthCallbacks(t *testing.T) {
	var mu sync.Mutex
	count := 0
	collector := &testCollector{name: "fixture", collect: func(context.Context) (Collection, error) {
		return Collection{ObservedAt: time.Now(), Capabilities: []Capability{{Source: "fixture", State: "unavailable", Code: "permission_denied"}}}, nil
	}}
	runner := Runner{Schedules: []Schedule{{collector, time.Second, time.Second}}, ConfigRevision: 1, ConfigSHA256: strings.Repeat("d", 64), MaxConcurrent: 1, Sink: SinkFunc(func(context.Context, Sample) error { return nil }), Report: func(h CollectorHealth) {
		mu.Lock()
		defer mu.Unlock()
		count++
		if h.State != "partial" {
			t.Errorf("missing capability became healthy: %+v", h)
		}
	}}
	if err := runner.CollectOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("missing health: %d", count)
	}
}
