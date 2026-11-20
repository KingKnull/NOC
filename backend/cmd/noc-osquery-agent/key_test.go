package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestGenerateKeyWritesOnceAndPrintsOnlyThePublicHalf(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.key")
	var out, diagnostics bytes.Buffer
	if code := run([]string{"generate-key", "--out", path}, &out, &diagnostics); code != 0 {
		t.Fatalf("generate-key must succeed: %d %s", code, diagnostics.String())
	}
	// The printed record is what an operator enrolls: a public key and nothing
	// secret. The private key must never appear on stdout or stderr.
	var printed map[string]any
	if err := json.Unmarshal(out.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	publicText, _ := printed["public_key"].(string)
	if publicText == "" || printed["algorithm"] != "ed25519" {
		t.Fatalf("generated record: %v", printed)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("a private key must be owner-only: %v", info.Mode().Perm())
	}
	secret, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), strings.TrimSpace(string(secret))) ||
		strings.Contains(diagnostics.String(), strings.TrimSpace(string(secret))) {
		t.Fatal("the private key must never be printed")
	}
	// The file loads back as the same key whose public half was printed.
	loaded, err := loadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if base64.StdEncoding.EncodeToString(loaded.Public().(ed25519.PublicKey)) != publicText {
		t.Fatal("the printed public key must match the written private key")
	}
	// A second run refuses: replacing a key in place would orphan the old
	// sequence, and an operator who lost the file must enroll a new key id.
	out.Reset()
	diagnostics.Reset()
	if code := run([]string{"generate-key", "--out", path}, &out, &diagnostics); code != 1 {
		t.Fatal("generate-key must refuse to overwrite an existing key")
	}
	out.Reset()
	if code := run([]string{"generate-key"}, &out, &diagnostics); code != 2 {
		t.Fatal("generate-key without --out must be a usage error")
	}
}
