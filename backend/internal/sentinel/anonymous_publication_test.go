package sentinel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestAnonymousPublicationExactPrivateAndConflictPreservation(t *testing.T) {
	dir, err := privateDirectory(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	raw := []byte{0xff, 'a', '\r', '\n'}
	if err = anonymousPrivateWrite(dir, "original", raw); err != nil {
		t.Fatal(err)
	}
	got, err := readPrivateAt(dir, "original", 100)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("anonymous publication changed original", err)
	}
	other := []byte("conflicting fully written candidate")
	if err = anonymousPrivateWrite(dir, "original", other); !errors.Is(err, syscall.EEXIST) {
		t.Fatal("exclusive publication replaced a destination", err)
	}
	entries, err := os.ReadDir(dir.Name())
	if err != nil {
		t.Fatal(err)
	}
	retained := 0
	for _, entry := range entries {
		content, err := readPrivateAt(dir, entry.Name(), 100)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(entry.Name(), ".state-") && bytes.Equal(content, other) {
			retained++
		} else if entry.Name() != "original" || !bytes.Equal(content, raw) {
			t.Fatal("conflict changed retained originals")
		}
	}
	if retained != 1 {
		t.Fatal("fully written conflicting candidate not preserved")
	}
}

func TestAnonymousPublicationRejectsUnsafeTargetsWithoutMutation(t *testing.T) {
	dir, err := privateDirectory(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	for _, name := range []string{"", ".", "..", "../outside", "/outside", "a\x00b", strings.Repeat("x", 256)} {
		if !errors.Is(anonymousPrivateWrite(dir, name, []byte("a")), ErrQueueIntegrity) {
			t.Fatalf("unsafe target admitted: %q", name)
		}
	}
	if !errors.Is(anonymousPrivateWrite(dir, "empty", nil), ErrQueueIntegrity) {
		t.Fatal("empty original admitted")
	}
	entries, err := os.ReadDir(dir.Name())
	if err != nil || len(entries) != 0 {
		t.Fatal("invalid publication mutated directory", err)
	}
}
