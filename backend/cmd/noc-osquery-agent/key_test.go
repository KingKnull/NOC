package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func newTestKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return private
}

func TestLoadKeyRefusesLooseFilesAndWrongSizes(t *testing.T) {
	dir := t.TempDir()
	private := newTestKey(t)
	seed := filepath.Join(dir, "seed")
	if err := os.WriteFile(seed, []byte(base64.StdEncoding.EncodeToString(private.Seed())), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadKey(seed)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Equal(private) {
		t.Fatal("a seed must round-trip to the same key")
	}
	// Group/world readable is refused.
	if err := os.Chmod(seed, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(seed); err == nil {
		t.Fatal("a world-readable private key must be refused")
	}
	// Wrong length is refused rather than padded or truncated.
	short := filepath.Join(dir, "short")
	if err := os.WriteFile(short, []byte(base64.StdEncoding.EncodeToString([]byte("too short"))), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(short); err == nil {
		t.Fatal("a short key must be refused")
	}
	// Not base64 is refused.
	junk := filepath.Join(dir, "junk")
	if err := os.WriteFile(junk, []byte("not base64 !!!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(junk); err == nil {
		t.Fatal("a non-base64 key file must be refused")
	}
}
