//go:build linux

package state

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func openTest(t *testing.T, dir string) *Store {
	t.Helper()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestConcurrentProducerPublicationAndRestart(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const workers = 24
	results := make(chan Producer, workers)
	failures := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := Open(dir, true)
			if err != nil {
				failures <- err
				return
			}
			defer s.Close()
			p, err := s.Producer()
			if err != nil {
				failures <- err
				return
			}
			results <- p
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	var expected Producer
	count := 0
	for producer := range results {
		count++
		if expected.ProducerID == "" {
			expected = producer
		}
		if producer != expected || !uuidPattern.MatchString(producer.ProducerID) {
			t.Errorf("identity changed: %+v / %+v", expected, producer)
		}
	}
	if count != workers {
		t.Fatalf("%d creators succeeded; expected %d", count, workers)
	}
	reopened := openTest(t, dir)
	got, err := reopened.ReadProducer()
	if err != nil || got != expected {
		t.Fatalf("reopened identity: %+v / %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "producer.json" {
		t.Fatalf("unexpected retained staging artifacts: %v", entries)
	}
}

func TestUnsafeStatePathsFailWithoutRepair(t *testing.T) {
	base := t.TempDir()
	public := filepath.Join(base, "public")
	if err := os.Mkdir(public, 0755); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(base, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{public, link, filepath.Join(link, "nested")} {
		if s, err := Open(path, true); err == nil {
			s.Close()
			t.Errorf("accepted unsafe path %s", path)
		}
	}
	info, _ := os.Stat(public)
	if info.Mode().Perm() != 0755 {
		t.Fatal("silently repaired an unsafe directory")
	}
	if _, err := os.Stat(filepath.Join(private, "nested")); !os.IsNotExist(err) {
		t.Fatal("created data through a symlink")
	}
	missing := filepath.Join(base, "absent")
	if _, err := Open(missing, false); !os.IsNotExist(err) {
		t.Fatalf("read-only missing open: %v", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("read-only open created a directory")
	}
}

func TestInvalidIdentityIsPreserved(t *testing.T) {
	for name, raw := range map[string][]byte{
		"corrupt":      []byte("unfinished"),
		"version":      []byte(`{"schema_version":2,"producer_id":"89e421cf-c4e1-40f9-8d94-09e6c3ee669f"}`),
		"unknown":      []byte(`{"schema_version":1,"producer_id":"89e421cf-c4e1-40f9-8d94-09e6c3ee669f","agent_id":"forged"}`),
		"duplicate":    []byte(`{"schema_version":2,"schema_version":1,"producer_id":"89e421cf-c4e1-40f9-8d94-09e6c3ee669f"}`),
		"invalid_uuid": []byte(`{"schema_version":1,"producer_id":"an-ip-is-not-an-identity"}`),
		"oversized":    bytes.Repeat([]byte("x"), maxRecordBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s := openTest(t, dir)
			path := filepath.Join(dir, "producer.json")
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Producer(); err == nil {
				t.Fatal("accepted invalid identity")
			}
			actual, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(raw, actual) {
				t.Fatal("replaced corrupt or unsupported identity")
			}
		})
	}
}

func TestIdentityPermissionsAndSymlink(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, dir)
	if _, err := s.Producer(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "producer.json")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Producer(); err == nil {
		t.Fatal("accepted public identity")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external")
	if err := os.WriteFile(external, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Producer(); err == nil {
		t.Fatal("accepted symlink identity")
	}
	data, _ := os.ReadFile(external)
	if string(data) != "preserve" {
		t.Fatal("modified symlink target")
	}
}

func TestKernelLeaseAndReadOnlyObservation(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, dir)
	if _, err := s.LeaseHeld(); !os.IsNotExist(err) {
		t.Fatalf("missing lease observation must fail: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("lease observation created a file")
	}
	lease, err := s.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	second := openTest(t, dir)
	if held, err := second.LeaseHeld(); err != nil || !held {
		t.Fatalf("lease not observed: %v / %v", held, err)
	}
	if another, err := second.Acquire(); err != ErrInUse {
		if another != nil {
			another.Close()
		}
		t.Fatalf("duplicate process admitted: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if held, err := second.LeaseHeld(); err != nil || held {
		t.Fatalf("stale lease reported as live: %v / %v", held, err)
	}
}

func TestPrivateHealthAtomicReadAndBounds(t *testing.T) {
	s := openTest(t, t.TempDir())
	want := Producer{SchemaVersion: 1, ProducerID: "89e421cf-c4e1-40f9-8d94-09e6c3ee669f"}
	if err := s.WriteHealth(want); err != nil {
		t.Fatal(err)
	}
	var got Producer
	if err := s.ReadHealth(&got); err != nil || got != want {
		t.Fatalf("health read: %+v / %v", got, err)
	}
	if err := s.WriteHealth(string(bytes.Repeat([]byte("a"), maxRecordBytes))); err == nil {
		t.Fatal("accepted unbounded health")
	}
	if err := s.ReadHealth(&got); err != nil || got != want {
		t.Fatal("failed write replaced previous health")
	}
}
