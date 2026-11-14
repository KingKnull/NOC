package logintel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// Every pathname component is opened relative to a real directory descriptor.
// O_NONBLOCK prevents special-file inputs such as FIFOs from blocking Stat.
func openNoFollow(path string, flags int, mode uint32) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, fmt.Errorf("protected path must be absolute and clean")
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return nil, fmt.Errorf("invalid protected path")
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts[:len(parts)-1] {
		next, err := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	fileFD, err := syscall.Openat(fd, parts[len(parts)-1], flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, mode)
	syscall.Close(fd)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fileFD), path), nil
}
func syncDirectory(dir string) error {
	f, err := openNoFollow(dir, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// Synchronize each newly created directory's parent entry, including a fresh
// workspace/evidence namespace. A containing-file fsync alone is insufficient.
func ensurePrivateDirectory(dir string) error {
	missing := []string{}
	current := dir
	for {
		info, err := os.Lstat(current)
		if err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("protected parent is not a real directory")
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		missing = append(missing, current)
		next := filepath.Dir(current)
		if next == current {
			return err
		}
		current = next
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := syncDirectory(filepath.Dir(missing[i])); err != nil {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("protected directory must be private")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("protected directory belongs to another user")
	}
	return nil
}

func protectedJSON(raw []byte, value any) error {
	return protectedJSONLimit(raw, value, 200000)
}
func protectedJSONLimit(raw []byte, value any, tokenLimit int) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	count := 0
	var visit func(int) error
	visit = func(depth int) error {
		count++
		if depth > 20 || count > tokenLimit {
			return fmt.Errorf("protected JSON structure exceeds bound")
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'):
			keys := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || keys[name] {
					return fmt.Errorf("duplicate protected JSON key")
				}
				keys[name] = true
				if err = visit(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim('}') {
				return fmt.Errorf("invalid protected JSON object")
			}
		case json.Delim('['):
			for d.More() {
				if err := visit(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim(']') {
				return fmt.Errorf("invalid protected JSON array")
			}
		case json.Delim('}'), json.Delim(']'):
			return fmt.Errorf("invalid protected JSON delimiter")
		}
		return nil
	}
	if err := visit(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("protected JSON contains extra values")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	d.DisallowUnknownFields()
	return d.Decode(value)
}
func validateJournalEvent(e Event) error {
	if e.SchemaVersion != 1 || !journalID.MatchString(e.WorkspaceID) || !journalID.MatchString(e.EventID) || e.SourceID == "" || len(e.SourceID) > 256 || len(e.Site) > 256 || e.Timestamp.IsZero() || e.ReceivedTimestamp.IsZero() {
		return fmt.Errorf("invalid protected event identity/provenance")
	}
	raw, err := base64.StdEncoding.DecodeString(e.RawBase64)
	if err != nil || len(raw) == 0 || len(raw) > MaxEventBytes {
		return fmt.Errorf("invalid protected original encoding")
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != e.RawSHA256 {
		return fmt.Errorf("protected original hash mismatch")
	}
	return nil
}

func scopedEvent(scope Scope, event Event) bool {
	if scope.WorkspaceID != event.WorkspaceID {
		return false
	}
	if len(scope.Sites) == 0 {
		return true
	}
	for _, site := range scope.Sites {
		if site == event.Site {
			return true
		}
	}
	return false
}
func (j *Journal) encryptProtected(plain []byte, aad string) ([]byte, error) {
	nonce := make([]byte, j.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return j.aead.Seal(nonce, nonce, plain, []byte(aad)), nil
}
func (j *Journal) decryptProtected(raw []byte, aad string) ([]byte, error) {
	n := j.aead.NonceSize()
	if len(raw) < n+j.aead.Overhead() {
		return nil, fmt.Errorf("truncated protected envelope")
	}
	plain, err := j.aead.Open(nil, raw[:n], raw[n:], []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("protected envelope integrity failure")
	}
	return plain, nil
}

// Recover the deterministic UUID pending name before allocating another retry
// reservation. This preserves the first synchronized interpretation/provenance.
func (j *Journal) recoverPending(ctx context.Context, ws, id string, evidence bool) error {
	final, err := j.path(ws, id)
	if evidence {
		final, err = j.evidencePath(ws, id)
	}
	if err != nil {
		return err
	}
	temporary := filepath.Join(filepath.Dir(final), ".publish-"+id)
	raw, err := privateReadContext(ctx, temporary, MaxEvidenceBytes+1024)
	if errors.Is(err, ErrEventNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	aad := ws + "/" + id
	if evidence {
		aad = evidenceFormat + "/" + ws + "/" + id
	}
	plain, err := j.decryptProtected(raw, aad)
	if err != nil {
		return err
	}
	if evidence {
		bundle, err := ParseEvidence(plain)
		if err != nil {
			return err
		}
		if bundle.Manifest.WorkspaceID != ws || bundle.Manifest.AcquisitionID != id {
			return fmt.Errorf("pending evidence scope mismatch")
		}
	} else {
		var event Event
		if err = protectedJSON(plain, &event); err != nil {
			return err
		}
		if err = validateJournalEvent(event); err != nil {
			return err
		}
		if event.WorkspaceID != ws || event.EventID != id {
			return fmt.Errorf("pending original scope mismatch")
		}
	}
	existing, err := privateReadContext(ctx, final, MaxEvidenceBytes+1024)
	if errors.Is(err, ErrEventNotFound) {
		if err = os.Link(temporary, final); err != nil {
			return err
		}
		if err = syncDirectory(filepath.Dir(final)); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if !bytes.Equal(existing, raw) {
		return ErrIdentityConflict
	}
	if err = os.Remove(temporary); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(final))
}
