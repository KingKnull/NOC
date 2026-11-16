package logcollector

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPendingFairReplenishmentOrderingReopenAndCorruption(t *testing.T) {
	opts := testOptions(t)
	s := testStore(t, opts)
	for idx, id := range []string{"a-hot", "z-late"} {
		for _, g := range []string{"20000000-0000-4000-8000-000000000002", "20000000-0000-4000-8000-000000000001"} {
			if idx == 1 {
				g = "3" + g[1:]
			}
			p := Position{InputID: id, Generation: g, Kind: "file", Path: "/lab/" + id}
			if err := s.Begin(p, false); err != nil {
				t.Fatal(err)
			}
			for n := 0; n < 2; n++ {
				p.Offset = int64(n + 1)
				if _, err := s.Enqueue(context.Background(), []byte("x"), p, int64(n), false, "", "live_recovery"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	before := pending(t, s)
	positions := fmt.Sprint(s.Positions("a-hot"), s.Positions("z-late"))
	for _, limit := range []int{0, 257} {
		if _, err := s.PendingFair(limit); !errors.Is(err, ErrCapacity) {
			t.Fatal("invalid bound", err)
		}
	}
	for attempt := 0; attempt < 8; attempt++ {
		items, err := s.PendingFair(1)
		if err != nil || len(items) != 1 {
			t.Fatal(items, err)
		}
		want := "a-hot"
		if attempt%2 == 1 {
			want = "z-late"
		}
		wantGeneration := "20000000-0000-4000-8000-000000000001"
		if want == "z-late" {
			wantGeneration = "3" + wantGeneration[1:]
		}
		if items[0].InputID != want || items[0].Generation != wantGeneration || items[0].StartOffset != 0 {
			t.Fatal("attempt precedence", items)
		}
		// Replenish a different late generation without accepting the head.
		if attempt == 0 {
			p := Position{InputID: "a-hot", Generation: "20000000-0000-4000-8000-000000000003", Kind: "file", Path: "/lab/a-hot", Offset: 1}
			if err := s.Begin(p, false); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Enqueue(context.Background(), []byte("y"), p, 0, false, "", "live_recovery"); err != nil {
				t.Fatal(err)
			}
		}
	}
	positions = fmt.Sprint(s.Positions("a-hot"), s.Positions("z-late"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = testStore(t, opts)
	if fmt.Sprint(s.Positions("a-hot"), s.Positions("z-late")) != positions {
		t.Fatal("checkpoint lost")
	}
	after := pending(t, s)
	for _, e := range before {
		found := false
		for _, a := range after {
			if e.EventID == a.EventID && string(original(t, e)) == string(original(t, a)) && e.Checkpoint == a.Checkpoint {
				found = true
			}
		}
		if !found {
			t.Fatal("reopen changed original/checkpoint", e.EventID)
		}
	}
	items, err := s.PendingFair(8)
	if err != nil {
		t.Fatal(err)
	}
	last := map[string]Event{}
	for _, e := range items {
		if old, ok := last[e.InputID]; ok && !deliveryBefore(old, e) {
			t.Fatal("input order", items)
		}
		last[e.InputID] = e
	}
	if err := os.WriteFile(filepath.Join(opts.Directory, before[0].EventID+".event"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PendingFair(256); !errors.Is(err, ErrIntegrity) {
		t.Fatal("selected corruption allowed", err)
	}
	if s.Stats().QueuedEvents != 9 || s.Stats().State != "integrity_failure" {
		t.Fatal("corruption erased originals", s.Stats())
	}
}

// Retain an early input's rejected originals while acknowledging every other
// attempted input. More inputs than the wire batch must receive service.
func TestPendingDeliveryDoesNotStarveOtherInputs(t *testing.T) {
	s := testStore(t, testOptions(t))
	for i := 0; i < 23; i++ {
		id := fmt.Sprintf("input-%02d", i)
		g, _ := NewID()
		p := Position{InputID: id, Generation: g, Kind: "file", Path: "/lab/" + id}
		if err := s.Begin(p, false); err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 8; n++ {
			if i != 0 && n > 0 {
				break
			}
			p.Offset = int64(n + 1)
			if _, err := s.Enqueue(context.Background(), []byte("x"), p, int64(n), false, "", "live_recovery"); err != nil {
				t.Fatal(err)
			}
		}
	}
	seen := map[string]bool{}
	for attempt := 0; attempt < 3; attempt++ {
		items, err := s.PendingFair(8)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range items {
			seen[e.InputID] = true
			if e.InputID != "input-00" {
				if err := s.Acknowledge(e.EventID); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if len(seen) != 23 {
		t.Fatalf("only %d/23 inputs attempted with rejected early input retained", len(seen))
	}
	if s.Stats().QueuedEvents != 8 {
		t.Fatal("rejected originals removed", s.Stats())
	}
}

func BenchmarkLogSelection10000(b *testing.B) {
	s := &Store{events: map[string]Event{}}
	for i := 0; i < 10000; i++ {
		id := fmt.Sprintf("event-%05d", i)
		s.events[id] = Event{EventID: id, InputID: fmt.Sprintf("input-%02d", i%23), Generation: "generation", StartOffset: int64(i), EndOffset: int64(i + 1)}
	}
	b.Run("ordered", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = s.ordered(8)
		}
	})
	b.Run("fair", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			events := s.fairCandidates(8)
			s.deliveryAfter = events[len(events)-1].InputID
		}
	})
}

func TestPendingFairEmptyQueue(t *testing.T) {
	s := testStore(t, testOptions(t))
	items, err := s.PendingFair(8)
	if err != nil || len(items) != 0 || s.Stats().QueuedEvents != 0 {
		t.Fatal(items, err, s.Stats())
	}
}

// Actual filesystem timing, separate from metadata selection. Capture/setup is
// outside the timer; every removal retains the existing checkpoint/fsync path.
func BenchmarkLogAcknowledgement8(b *testing.B) {
	opts := Options{Directory: filepath.Join(b.TempDir(), "queue"), SourceID: testSource, MaxBytes: 8 << 20, MaxEvents: 100}
	s, err := Open(opts)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	g, _ := NewID()
	p := Position{InputID: "bench", Generation: g, Kind: "file", Path: "/lab/bench"}
	if err := s.Begin(p, false); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		b.StopTimer()
		ids := []string{}
		for i := 0; i < 8; i++ {
			start := p.Offset
			p.Offset++
			e, err := s.Enqueue(context.Background(), []byte("x"), p, start, false, "", "live_recovery")
			if err != nil {
				b.Fatal(err)
			}
			ids = append(ids, e.EventID)
		}
		b.StartTimer()
		for _, id := range ids {
			if err := s.Acknowledge(id); err != nil {
				b.Fatal(err)
			}
		}
	}
}
