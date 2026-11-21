package logcollector

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func snapshotFixture(t *testing.T) (Options, *Store, []Event) {
	t.Helper()
	opts := testOptions(t)
	s := testStore(t, opts)
	path := filepath.Join(t.TempDir(), "fixture.log")
	write(t, path, []byte("first\nsecond\xff\n"))
	r := testReader(t, s, path)
	if n, err := r.Poll(context.Background(), time.Now(), 10); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	return opts, s, pending(t, s)
}
func snapshotHashes(t *testing.T, directory string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(directory, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = Hash(raw)
	}
	return out
}
func TestRetainedSnapshotDoesNotMutateOrAcknowledge(t *testing.T) {
	opts, s, want := snapshotFixture(t)
	s.Close()
	before := snapshotHashes(t, opts.Directory)
	got := []Event{}
	proof, err := SnapshotRetained(context.Background(), opts.Directory, opts.SourceID, 10, func(e Event) error { got = append(got, e); return nil })
	if err != nil || proof.Events != 2 || proof.ManifestSHA256 == "" || len(got) != 2 {
		t.Fatal(proof, err)
	}
	byID := map[string]Event{}
	for _, e := range got {
		byID[e.EventID] = e
	}
	for _, e := range want {
		if !reflect.DeepEqual(byID[e.EventID], e) {
			t.Fatal("original/provenance changed")
		}
	}
	if !reflect.DeepEqual(before, snapshotHashes(t, opts.Directory)) {
		t.Fatal("retained files changed")
	}
	second, err := SnapshotRetained(context.Background(), opts.Directory, opts.SourceID, 10, nil)
	if err != nil || second != proof {
		t.Fatal("snapshot is not reproducible", second, err)
	}
}
func TestRetainedSnapshotRefusesLiveOwnerAndValidatesBeforeEmitting(t *testing.T) {
	opts, s, events := snapshotFixture(t)
	called := 0
	visit := func(Event) error { called++; return nil }
	if _, err := SnapshotRetained(context.Background(), opts.Directory, opts.SourceID, 10, visit); !errors.Is(err, ErrConcurrent) {
		t.Fatal("active owner admitted", err)
	}
	s.Close()
	p := filepath.Join(opts.Directory, events[len(events)-1].EventID+".event")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	write(t, p, raw)
	if _, err := SnapshotRetained(context.Background(), opts.Directory, opts.SourceID, 10, visit); err == nil || called != 0 {
		t.Fatal("partial/corrupt export admitted", called, err)
	}
}
func TestRetainedSnapshotMissingKeyWrongScopeAndBudgetFailClosed(t *testing.T) {
	opts, s, _ := snapshotFixture(t)
	s.Close()
	for _, tc := range []struct {
		source string
		limit  int
	}{{"20000000-0000-4000-8000-000000000001", 10}, {opts.SourceID, 1}} {
		if _, err := SnapshotRetained(context.Background(), opts.Directory, tc.source, tc.limit, nil); err == nil {
			t.Fatal("scope/budget admitted")
		}
	}
	p := filepath.Join(opts.Directory, "buffer.key")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotRetained(context.Background(), opts.Directory, opts.SourceID, 10, nil); err == nil {
		t.Fatal("missing key admitted")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("key regenerated")
	}
}
