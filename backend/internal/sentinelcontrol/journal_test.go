package sentinelcontrol

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"noc.local/platform/internal/sentinel"
)

const journalTestWS = "10000000-0000-4000-8000-000000000001"
const journalTestAgent = "20000000-0000-4000-8000-000000000001"
const journalTestEvent = "30000000-0000-4000-8000-000000000001"

func TestJournalDurableLargeExactOriginalConcurrentRetryCapacityAndAuthentication(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	key := bytes.Repeat([]byte{23}, 32)
	journal, err := NewJournal(dir, key, 8<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(strings.Repeat("exact9007199254740993\n", 100000))
	if len(raw) <= 1<<20 {
		t.Fatal("test no longer exercises larger-than-log-event original")
	}
	hash := sentinel.PayloadSHA256(raw)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := journal.Put(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, raw)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	restarted, err := NewJournal(dir, key, 8<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := restarted.Get(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, hash)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("restart original differs", err)
	}
	if _, err = journal.Put(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, []byte("changed")); !errors.Is(err, ErrConflict) {
		t.Fatal("changed identity accepted", err)
	}
	if _, err = journal.Put(context.Background(), journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", []byte("another")); !errors.Is(err, ErrCapacity) {
		t.Fatal("retained count limit ignored", err)
	}
	pathKey, _ := originalKey(journalTestWS, journalTestAgent, journalTestEvent)
	ciphertext, err := os.ReadFile(filepath.Join(dir, pathKey+".enc"))
	if err != nil || bytes.Contains(ciphertext, []byte("9007199254740993")) {
		t.Fatal("plaintext original exposed", err)
	}
	wrong, err := NewJournal(dir, bytes.Repeat([]byte{24}, 32), 8<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = wrong.Get(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, hash); err == nil {
		t.Fatal("wrong key accepted")
	}
	ciphertext[len(ciphertext)-1] ^= 1
	if err = os.WriteFile(filepath.Join(dir, pathKey+".enc"), ciphertext, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = journal.Get(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, hash); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}
func TestJournalAndProvisionedReadersRejectSymlinkFIFOAndPublicFiles(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := protectedRead(fifo, true); err == nil {
		t.Fatal("FIFO CA key accepted")
	}
	public := filepath.Join(dir, "public")
	if err := os.WriteFile(public, []byte("unsafe"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := protectedRead(public, true); err == nil {
		t.Fatal("public private-key file accepted")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(public, link); err != nil {
		t.Fatal(err)
	}
	if _, err := protectedRead(link, false); err == nil {
		t.Fatal("symlink CA accepted")
	}
	journalDir := filepath.Join(dir, "real")
	if err := os.Mkdir(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	journalLink := filepath.Join(dir, "alias")
	if err := os.Symlink(journalDir, journalLink); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJournal(journalLink, bytes.Repeat([]byte{1}, 32), 8<<20, 1); err == nil {
		t.Fatal("symlink original directory accepted")
	}
}
