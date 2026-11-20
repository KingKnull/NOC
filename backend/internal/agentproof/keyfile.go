package agentproof

// Private key files for the agent and sensor binaries (TEL-023, TEL-024).
//
// Both binaries generate and load keys the same way, and getting it wrong is a
// silent, permanent mistake: overwriting a key file orphans every sequence in
// flight, and a key readable by another user is a forged-evidence path. That
// logic therefore lives in one place rather than in each command.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"
)

// ErrKeyFile is returned when a key file cannot be used. The caller reports it
// without detail: which half of a key was wrong is not useful to an operator and
// is useful to an attacker.
var ErrKeyFile = errors.New("unusable private key file")

// WriteNewKey writes a fresh Ed25519 seed to path at mode 0600 and returns the
// public half.
//
// It refuses to replace an existing file. Replacing a key in place would orphan
// every envelope already accepted in the old sequence, and an operator who lost
// the key must enroll a new key id rather than resurrect the old one. O_EXCL
// closes the race between the check and the write.
func WriteNewKey(path string) (ed25519.PublicKey, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrKeyFile
	}
	if _, err := os.Stat(path); err == nil {
		return nil, ErrKeyFile
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, ErrKeyFile
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, ErrKeyFile
	}
	if _, err := file.WriteString(base64.StdEncoding.EncodeToString(private.Seed()) + "\n"); err != nil {
		file.Close()
		return nil, ErrKeyFile
	}
	if err := file.Close(); err != nil {
		return nil, ErrKeyFile
	}
	return public, nil
}

// LoadKeyFile reads an Ed25519 private key written by WriteNewKey.
//
// A group- or world-readable file is refused rather than warned about, and a
// short or non-base64 value is refused rather than padded or truncated: a
// mangled key must fail to start, never start under a different key.
func LoadKeyFile(path string) (ed25519.PrivateKey, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, ErrKeyFile
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, ErrKeyFile
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, ErrKeyFile
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, ErrKeyFile
	}
	switch len(decoded) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(decoded), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(decoded), nil
	default:
		return nil, ErrKeyFile
	}
}
