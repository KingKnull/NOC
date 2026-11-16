package recovery

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"golang.org/x/crypto/hkdf"
	"io"
	"os"
	"regexp"
	"syscall"

	"noc.local/platform/internal/evidence"
)

var storagePassphrase = regexp.MustCompile(`^[a-f0-9]{64}\n?$`)

type StorageKey struct {
	id         string
	passphrase []byte
}

func (k StorageKey) ID() string { return k.id }

// DeriveKey reuses the protected storage-key provisioning workflow with explicit
// purpose separation. The base key never enters application logs or exports.
func (k StorageKey) DeriveKey(purpose string) ([]byte, error) {
	if err := k.authenticated(); err != nil {
		return nil, err
	}
	if purpose != "noc/log-journal/v1" && purpose != "noc/sentinel-sample-journal/v1" {
		return nil, fmt.Errorf("unsupported storage-key purpose")
	}
	raw, err := hex.DecodeString(string(k.passphrase[:64]))
	if err != nil {
		return nil, err
	}
	key := make([]byte, 32)
	_, err = io.ReadFull(hkdf.New(sha256.New, raw, nil, []byte(purpose)), key)
	return key, err
}
func keyID(passphrase []byte) (string, error) {
	if !storagePassphrase.Match(passphrase) {
		return "", fmt.Errorf("storage key must contain 64 lowercase hex characters from 256 random bits")
	}
	decoded, err := hex.DecodeString(string(passphrase[:64]))
	if err != nil {
		return "", err
	}
	return evidence.Hash(append([]byte("noc/backup-storage-key/v1\n"), decoded...)), nil
}

func GenerateStorageKey(path string) (string, error) {
	var entropy [32]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", err
	}
	encoded := append([]byte(hex.EncodeToString(entropy[:])), '\n')
	if err := evidence.Write(path, encoded); err != nil {
		return "", err
	}
	return keyID(encoded)
}

func ReadStorageKey(path string) (StorageKey, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return StorageKey{}, fmt.Errorf("cannot open protected storage key")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return StorageKey{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 64 || info.Size() > 65 {
		return StorageKey{}, fmt.Errorf("storage key must be a private bounded regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, 66))
	if err != nil {
		return StorageKey{}, err
	}
	id, err := keyID(raw)
	if err != nil {
		return StorageKey{}, err
	}
	return StorageKey{id: id, passphrase: append([]byte{}, raw...)}, nil
}

func (k StorageKey) authenticated() error {
	id, err := keyID(k.passphrase)
	if err != nil || id != k.id {
		return fmt.Errorf("independently provisioned storage key required")
	}
	return nil
}

// ParseStorageKey validates exact bytes already read from a protected descriptor.
// The caller owns filesystem privacy/identity checks; this avoids reopening a
// checked path when a command has already pinned its secret input.
func ParseStorageKey(raw []byte) (StorageKey, error) {
	id, err := keyID(raw)
	if err != nil {
		return StorageKey{}, err
	}
	return StorageKey{id: id, passphrase: append([]byte{}, raw...)}, nil
}
