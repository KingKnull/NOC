package agentproof

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNewKeyIsOwnerOnlyAndNeverReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.key")
	public, err := WriteNewKey(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("a private key must be owner-only: %v", info.Mode().Perm())
	}
	loaded, err := LoadKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Public().(ed25519.PublicKey).Equal(public) {
		t.Fatal("the returned public key must match the written private key")
	}
	// Refusing to replace is the whole point: a second call must not orphan the
	// sequence already accepted under the first key.
	if _, err := WriteNewKey(path); err == nil {
		t.Fatal("an existing key must never be replaced")
	}
	if _, err := WriteNewKey("  "); err == nil {
		t.Fatal("an empty path must be refused")
	}
}

func TestLoadKeyFileRefusesUnsafeAndMalformedFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "key")
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = public
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(private.Seed())), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeyFile(path); err == nil {
		t.Fatal("a world-readable key must be refused")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeyFile(path); err != nil {
		t.Fatal(err)
	}
	// A full private key also loads, so an operator can bring their own.
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(private)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeyFile(path); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"short":      base64.StdEncoding.EncodeToString([]byte("too short")),
		"not base64": "not base64 !!!",
		"empty":      "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeyFile(path); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
	if _, err := LoadKeyFile(filepath.Join(dir, "absent")); err == nil {
		t.Fatal("a missing key file must be refused")
	}
}
