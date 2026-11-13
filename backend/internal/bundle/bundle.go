// Package bundle authenticates offline release directories before image loading.
package bundle

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Entry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type Manifest struct {
	SchemaVersion int     `json:"schema_version"`
	Release       string  `json:"release"`
	CreatedAt     string  `json:"created_at"`
	Files         []Entry `json:"files"`
}

func Keygen(privatePath, publicPath string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	publicDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return err
	}
	if err = exclusiveWrite(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER}), 0600); err != nil {
		return err
	}
	return exclusiveWrite(publicPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}), 0644)
}
func exclusiveWrite(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}
func readKey(path string, private bool) (any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(raw)
	if block == nil || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("invalid PEM key")
	}
	if private {
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		if _, ok := key.(ed25519.PrivateKey); !ok {
			return nil, fmt.Errorf("Ed25519 private key required")
		}
		return key, nil
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	if _, ok := key.(ed25519.PublicKey); !ok {
		return nil, fmt.Errorf("Ed25519 public key required")
	}
	return key, nil
}
func digest(root, path string) (Entry, error) {
	if path == "" || filepath.IsAbs(path) || path != filepath.ToSlash(filepath.Clean(path)) || path == ".." || strings.HasPrefix(path, "../") || strings.Contains(path, "\\") {
		return Entry{}, fmt.Errorf("unsafe bundle path")
	}
	cursor := root
	for _, part := range strings.Split(path, "/") {
		cursor = filepath.Join(cursor, part)
		info, err := os.Lstat(cursor)
		if err != nil {
			return Entry{}, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return Entry{}, fmt.Errorf("bundle symlinks are forbidden")
		}
	}
	info, err := os.Stat(cursor)
	if err != nil {
		return Entry{}, err
	}
	if !info.Mode().IsRegular() {
		return Entry{}, fmt.Errorf("bundle file must be regular")
	}
	f, err := os.Open(cursor)
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, f)
	if err != nil {
		return Entry{}, err
	}
	return Entry{path, hex.EncodeToString(hash.Sum(nil)), size}, nil
}
func contents(root string) ([]Entry, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("bundle root must be a real directory")
	}
	entries := []Entry{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("bundle symlinks are forbidden")
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "manifest.json" || rel == "manifest.sig" {
			return nil
		}
		entry, err := digest(root, rel)
		if err != nil {
			return err
		}
		entries = append(entries, entry)
		return nil
	})
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, err
}
func Seal(root, release, privateKeyPath string) error {
	if len(release) == 0 || len(release) > 128 {
		return fmt.Errorf("release identifier required")
	}
	key, err := readKey(privateKeyPath, true)
	if err != nil {
		return err
	}
	entries, err := contents(root)
	if err != nil {
		return err
	}
	if len(entries) == 0 || len(entries) > 4096 {
		return fmt.Errorf("bundle requires 1–4096 files")
	}
	raw, err := json.MarshalIndent(Manifest{1, release, time.Now().UTC().Format(time.RFC3339), entries}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	signature := ed25519.Sign(key.(ed25519.PrivateKey), raw)
	if err = exclusiveWrite(filepath.Join(root, "manifest.json"), raw, 0644); err != nil {
		return err
	}
	return exclusiveWrite(filepath.Join(root, "manifest.sig"), []byte(base64.StdEncoding.EncodeToString(signature)+"\n"), 0644)
}
func Verify(root, publicKeyPath string) (Manifest, error) {
	var manifest Manifest
	key, err := readKey(publicKeyPath, false)
	if err != nil {
		return manifest, err
	}
	for _, name := range []string{"manifest.json", "manifest.sig"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			return manifest, err
		}
		if !info.Mode().IsRegular() || info.Size() > 1048576 {
			return manifest, fmt.Errorf("invalid manifest file")
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return manifest, err
	}
	encoded, err := os.ReadFile(filepath.Join(root, "manifest.sig"))
	if err != nil {
		return manifest, err
	}
	signature, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || !ed25519.Verify(key.(ed25519.PublicKey), raw, signature) {
		return manifest, fmt.Errorf("release signature verification failed")
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&manifest); err != nil {
		return manifest, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return manifest, fmt.Errorf("invalid manifest JSON")
	}
	if manifest.SchemaVersion != 1 || manifest.Release == "" || len(manifest.Files) == 0 || len(manifest.Files) > 4096 {
		return manifest, fmt.Errorf("unsupported bundle manifest")
	}
	actual, err := contents(root)
	if err != nil {
		return manifest, err
	}
	if len(actual) != len(manifest.Files) {
		return manifest, fmt.Errorf("bundle contains missing or undeclared files")
	}
	expected := map[string]Entry{}
	for _, entry := range manifest.Files {
		if _, exists := expected[entry.Path]; exists {
			return manifest, fmt.Errorf("duplicate manifest path")
		}
		expected[entry.Path] = entry
	}
	for _, entry := range actual {
		if want, ok := expected[entry.Path]; !ok || want.SHA256 != entry.SHA256 || want.Size != entry.Size {
			return manifest, fmt.Errorf("bundle content mismatch: %s", entry.Path)
		}
	}
	return manifest, nil
}
