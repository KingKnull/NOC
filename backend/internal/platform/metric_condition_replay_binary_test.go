//go:build linux

package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Linux amd64 Telegraf 1.40.3 from docs/reports/ROADMAP-INSTALLED-LOOP.md.
const tel021PilotBinarySHA256 = "a2654e3fa00b96700c95ef909b0b0ace30f442c371c34e5eab4ef76c1f164964"

// Only execute the private copy whose bytes were hashed, not a source path
// that might be replaced between the version probe and the two collector runs.
func stageTEL021Binary(source, dir, expected string) (string, error) {
	if !filepath.IsAbs(source) {
		return "", fmt.Errorf("NOC_TEST_TELEGRAF must be an absolute path")
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("Telegraf source is not a regular file")
	}
	src, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer src.Close()
	path := filepath.Join(dir, "telegraf")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, hash), src)
	closeErr := out.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return "", fmt.Errorf("Telegraf SHA-256 does not match the reviewed build")
	}
	if err := os.Chmod(path, 0500); err != nil {
		return "", err
	}
	return path, nil
}

func TestTEL021BinaryIdentity(t *testing.T) {
	source := filepath.Join(t.TempDir(), "fixture")
	data := []byte("nonexecutable fixture, not Telegraf")
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := stageTEL021Binary(source, dir, tel021PilotBinarySHA256); err == nil {
		t.Fatal("unreviewed binary accepted")
	}
	info, err := os.Stat(filepath.Join(dir, "telegraf"))
	if err != nil || info.Mode().Perm()&0111 != 0 {
		t.Fatal("rejected copy must not be executable", err)
	}
	sum := sha256.Sum256(data)
	staged, err := stageTEL021Binary(source, t.TempDir(), hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(staged)
	if err != nil || string(got) != string(data) {
		t.Fatal("staged bytes followed the replacement", err)
	}
}
