package spoolpublish

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"syscall"

	"noc.local/platform/internal/spoolslot"
)

const BootstrapIntent = "bootstrap-pending-v1.json"
const BootstrapComplete = "bootstrap-complete-v1.json"
const bootstrapLimit = 64 << 10

// BootstrapFile holds exact initial bytes, including any private key. It must
// never be included in logs or exported diagnostic evidence.
type BootstrapFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

type bootstrapIntent struct {
	Format   int             `json:"format"`
	Binding  string          `json:"binding"`
	Files    []BootstrapFile `json:"files"`
	LockName string          `json:"lock_name,omitempty"`
	Locked   []byte          `json:"locked,omitempty"`
	MAC      string          `json:"mac"`
}
type bootstrapSeal struct {
	Format       int    `json:"format"`
	Binding      string `json:"binding"`
	IntentSHA256 string `json:"intent_sha256"`
	KeySHA256    string `json:"key_sha256"`
	LockName     string `json:"lock_name,omitempty"`
	LockedSHA256 string `json:"locked_sha256,omitempty"`
	MAC          string `json:"mac"`
}

// BootstrapValidator validates the owner's exact never-used state/identity and
// returns its key. The MAC detects corruption/domain mismatch; local key-owning
// administrators remain a trust boundary, as with the finished queue state.
type BootstrapValidator func([]BootstrapFile) ([]byte, error)
type LockedBootstrapValidator func([]BootstrapFile, []byte) ([]byte, error)

func bootstrapMAC(domain string, raw, key []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("aether/spool-bootstrap/v1\x00" + domain + "\x00"))
	m.Write(raw)
	return hex.EncodeToString(m.Sum(nil))
}

// Canonical byte equality also refuses duplicate/unknown JSON fields and
// alternate representations. Inputs are private writer records, not wire JSON.
func bootstrapDecode(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return ErrIntegrity
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return ErrIntegrity
	}
	canonical, err := json.Marshal(out)
	if err != nil || !bytes.Equal(raw, canonical) {
		return ErrIntegrity
	}
	return nil
}

func validateBootstrapFiles(files []BootstrapFile) error {
	if len(files) < 1 || len(files) > 3 {
		return ErrIntegrity
	}
	seen := map[string]bool{}
	for _, f := range files {
		if !targetName(f.Name) || f.Name == BootstrapIntent || f.Name == BootstrapComplete || seen[f.Name] || len(f.Data) == 0 || len(f.Data) > bootstrapLimit {
			return ErrIntegrity
		}
		seen[f.Name] = true
	}
	return nil
}

func intentKey(i bootstrapIntent, binding string, validate BootstrapValidator, lockedValidate LockedBootstrapValidator) ([]byte, error) {
	if i.Binding != binding || binding == "" || len(binding) > 512 || validateBootstrapFiles(i.Files) != nil {
		return nil, ErrIntegrity
	}
	var key []byte
	var err error
	switch i.Format {
	case 1:
		if i.LockName != "" || len(i.Locked) != 0 || validate == nil {
			return nil, ErrIntegrity
		}
		key, err = validate(i.Files)
	case 2:
		if !safeName(i.LockName, 255) || i.LockName == BootstrapIntent || i.LockName == BootstrapComplete || len(i.Locked) != spoolslot.FileBytes || lockedValidate == nil {
			return nil, ErrIntegrity
		}
		key, err = lockedValidate(i.Files, i.Locked)
	default:
		return nil, ErrIntegrity
	}
	if err != nil || len(key) != 32 {
		return nil, errors.Join(ErrIntegrity, err)
	}
	return key, nil
}

func sealedIntent(raw []byte, binding string, key []byte) []byte {
	s := bootstrapSeal{Format: 1, Binding: binding, IntentSHA256: hash(raw), KeySHA256: hash(key)}
	var i bootstrapIntent
	if bootstrapDecode(raw, &i) == nil && i.Format == 2 {
		s.Format, s.LockName, s.LockedSHA256 = 2, i.LockName, hash(i.Locked)
	}
	body, _ := json.Marshal(s)
	s.MAC = bootstrapMAC("complete", body, key)
	result, _ := json.Marshal(s)
	return result
}

// VerifyBootstrap accepts legacy queues without a seal. A present seal must
// authenticate with the current owner/key; it never authorizes recreating files.
func VerifyBootstrap(directory *os.File, binding string, key []byte, expectedLockName ...string) error {
	raw, err := read(directory, BootstrapComplete, bootstrapLimit)
	if errors.Is(err, syscall.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	var s bootstrapSeal
	if bootstrapDecode(raw, &s) != nil || s.Format != 1 && s.Format != 2 || s.Binding != binding || !digest(s.IntentSHA256) || s.KeySHA256 != hash(key) || len(key) != 32 {
		return ErrIntegrity
	}
	mac := s.MAC
	s.MAC = ""
	body, _ := json.Marshal(s)
	if !hmac.Equal([]byte(mac), []byte(bootstrapMAC("complete", body, key))) {
		return ErrIntegrity
	}
	if s.Format == 1 {
		if s.LockName != "" || s.LockedSHA256 != "" {
			return ErrIntegrity
		}
	} else {
		if len(expectedLockName) != 1 || s.LockName != expectedLockName[0] || !safeName(s.LockName, 255) || s.LockName == BootstrapComplete || s.LockName == BootstrapIntent || !digest(s.LockedSHA256) {
			return ErrIntegrity
		}
		// Never migrate a completed v2 missing/truncated ledger to a zero baseline.
		ledger, err := read(directory, s.LockName, spoolslot.FileBytes)
		if err != nil || len(ledger) != spoolslot.FileBytes {
			return errors.Join(ErrIntegrity, err)
		}
	}
	return nil
}

// bootstrapGuard inspects the entire directory and the exact locked inode
// before writing anything. A pending intent is authority only in an otherwise
// never-used directory: no originals, checkpoints, accounting or unknown files.
func bootstrapGuard(directory, lock *os.File, lockName string, files []BootstrapFile, intent, seal, locked []byte) ([]BootstrapFile, error) {
	if !safeName(lockName, 255) || lockName == BootstrapIntent || lockName == BootstrapComplete {
		return nil, ErrIntegrity
	}
	for _, file := range files {
		if file.Name == lockName {
			return nil, ErrIntegrity
		}
	}
	fd, err := syscall.Openat(int(directory.Fd()), lockName, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "bootstrap-lock-inspection")
	defer f.Close()
	info, err := f.Stat()
	owned, e := lock.Stat()
	if err != nil || e != nil || !os.SameFile(info, owned) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 0 || info.Size() > int64(len(locked)) {
		return nil, ErrIntegrity
	}
	meta, ok := info.Sys().(*syscall.Stat_t)
	if !ok || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 {
		return nil, ErrIntegrity
	}
	prior := make([]byte, info.Size())
	if len(prior) > 0 {
		n, err := f.ReadAt(prior, 0)
		if err != nil || n != len(prior) || !bytes.Equal(prior, locked[:len(prior)]) {
			return nil, errors.Join(ErrIntegrity, err)
		}
	}
	expected := map[string][]byte{}
	for _, file := range files {
		expected[file.Name] = file.Data
	}
	if intent != nil {
		expected[BootstrapIntent] = intent
	}
	if seal != nil {
		expected[BootstrapComplete] = seal
	}
	scanFD, err := syscall.Openat(int(directory.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	scan := os.NewFile(uintptr(scanFD), "bootstrap-directory-inspection")
	defer scan.Close()
	seen := map[string]bool{}
	for {
		entries, err := scan.ReadDir(64)
		for _, entry := range entries {
			name := entry.Name()
			if name == lockName {
				continue
			}
			want, ok := expected[name]
			if !ok {
				return nil, ErrIntegrity
			}
			got, err := read(directory, name, bootstrapLimit)
			if err != nil || !bytes.Equal(got, want) {
				return nil, errors.Join(ErrIntegrity, err)
			}
			seen[name] = true
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if intent != nil && !seen[BootstrapIntent] {
		return nil, ErrIntegrity
	}
	var missing []BootstrapFile
	for _, file := range files {
		if !seen[file.Name] {
			missing = append(missing, file)
		}
	}
	// Once complete is visible, missing files are damage, never initialization.
	if seen[BootstrapComplete] && (len(missing) != 0 || info.Size() != int64(len(locked))) {
		return nil, ErrIntegrity
	}
	return missing, nil
}

func publishBootstrapFile(directory *os.File, name string, raw []byte) error {
	f, err := OpenAnonymous(directory)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := f.Write(raw)
	if err != nil || n != len(raw) {
		return errors.Join(err, io.ErrShortWrite)
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = LinkAnonymous(f, directory, name); err != nil {
		return err
	}
	if err = directory.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// BeginBootstrap publishes the whole initial bundle before any initial file.
// Caller holds its existing lifetime lock. No visible incomplete file or unsafe
// fallback is used; errors preserve already-published initialization evidence.
func BeginBootstrap(directory, lock *os.File, lockName, binding string, files []BootstrapFile, validate BootstrapValidator) error {
	return beginBootstrap(directory, lock, lockName, binding, files, nil, validate, nil)
}

// BeginLockedBootstrap includes the exact inactive initial accounting slots in
// the intent before any initial write. Owner validation supplies their authority.
func BeginLockedBootstrap(directory, lock *os.File, lockName, binding string, files []BootstrapFile, locked []byte, validate LockedBootstrapValidator) error {
	return beginBootstrap(directory, lock, lockName, binding, files, locked, nil, validate)
}
func beginBootstrap(directory, lock *os.File, lockName, binding string, files []BootstrapFile, locked []byte, validate BootstrapValidator, lockedValidate LockedBootstrapValidator) error {
	i := bootstrapIntent{Format: 1, Binding: binding, Files: files}
	if lockedValidate != nil {
		i.Format, i.LockName, i.Locked = 2, lockName, locked
	}
	key, err := intentKey(i, binding, validate, lockedValidate)
	if err != nil {
		return err
	}
	body, err := json.Marshal(i)
	if err != nil {
		return err
	}
	i.MAC = bootstrapMAC("pending", body, key)
	raw, err := json.Marshal(i)
	if err != nil || len(raw) > bootstrapLimit {
		return ErrIntegrity
	}
	for _, file := range files {
		if file.Name == lockName {
			return ErrIntegrity
		}
	}
	if _, err = bootstrapGuard(directory, lock, lockName, nil, nil, nil, nil); err != nil {
		return err
	}
	if err = publishBootstrapFile(directory, BootstrapIntent, raw); err != nil {
		return err
	}
	_, err = ResumeLockedBootstrap(directory, lock, lockName, binding, validate, lockedValidate)
	return err
}

// ResumeBootstrap inspects/authenticates all retained state before mutation. It
// can recreate ONLY exact never-used initial bytes named by a pending intent.
// Completion is fsynced before the intent is removed, and intent removal is
// fsynced before returning to accounting/collection. It never removes telemetry.
func ResumeBootstrap(directory, lock *os.File, lockName, binding string, validate BootstrapValidator) (bool, error) {
	return ResumeLockedBootstrap(directory, lock, lockName, binding, validate, nil)
}

// Version1 file-only intents retain their empty-lock restriction. Version2 may
// finish only an exact authenticated initial prefix in the same locked inode.
func ResumeLockedBootstrap(directory, lock *os.File, lockName, binding string, validate BootstrapValidator, lockedValidate LockedBootstrapValidator) (bool, error) {
	raw, err := read(directory, BootstrapIntent, bootstrapLimit)
	if errors.Is(err, syscall.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var i bootstrapIntent
	if bootstrapDecode(raw, &i) != nil {
		return false, ErrIntegrity
	}
	if i.Format == 2 && i.LockName != lockName {
		return false, ErrIntegrity
	}
	key, err := intentKey(i, binding, validate, lockedValidate)
	if err != nil {
		return false, err
	}
	mac := i.MAC
	i.MAC = ""
	body, _ := json.Marshal(i)
	if !hmac.Equal([]byte(mac), []byte(bootstrapMAC("pending", body, key))) {
		return false, ErrIntegrity
	}
	seal := sealedIntent(raw, binding, key)
	missing, err := bootstrapGuard(directory, lock, lockName, i.Files, raw, seal, i.Locked)
	if err != nil {
		return false, err
	}
	for _, file := range missing {
		if _, err = bootstrapGuard(directory, lock, lockName, i.Files, raw, seal, i.Locked); err != nil {
			return false, err
		}
		if err = publishBootstrapFile(directory, file.Name, file.Data); err != nil {
			return false, err
		}
	}
	missing, err = bootstrapGuard(directory, lock, lockName, i.Files, raw, seal, i.Locked)
	if err != nil || len(missing) != 0 {
		return false, errors.Join(ErrIntegrity, err)
	}
	if i.Format == 2 {
		info, err := lock.Stat()
		if err != nil {
			return false, err
		}
		if info.Size() < 0 || info.Size() > int64(len(i.Locked)) {
			return false, ErrIntegrity
		}
		prior := make([]byte, info.Size())
		if len(prior) > 0 {
			n, e := lock.ReadAt(prior, 0)
			if e != nil || n != len(prior) {
				return false, errors.Join(ErrIntegrity, e)
			}
		}
		if err = appendBootstrapLocked(lock, prior, i.Locked); err != nil {
			return false, err
		}
		if _, err = bootstrapGuard(directory, lock, lockName, i.Files, raw, seal, i.Locked); err != nil {
			return false, err
		}
	}
	current, err := read(directory, BootstrapComplete, bootstrapLimit)
	if errors.Is(err, syscall.ENOENT) {
		if err = publishBootstrapFile(directory, BootstrapComplete, seal); err != nil {
			return false, err
		}
	} else if err != nil || !bytes.Equal(current, seal) {
		return false, errors.Join(ErrIntegrity, err)
	}
	if _, err = bootstrapGuard(directory, lock, lockName, i.Files, raw, seal, i.Locked); err != nil {
		return false, err
	}
	if err = syscall.Unlinkat(int(directory.Fd()), BootstrapIntent); err != nil {
		return false, err
	}
	if err = directory.Sync(); err != nil {
		return false, err
	}
	return true, nil
}

// Append only the missing suffix; never truncate, replace the flocked inode or
// overwrite an existing byte. A failed write retains the authenticated prefix.
func appendBootstrapLocked(lock *os.File, prior, raw []byte) error {
	if len(raw) != spoolslot.FileBytes || len(prior) > len(raw) || !bytes.Equal(prior, raw[:len(prior)]) {
		return ErrIntegrity
	}
	n, err := lock.WriteAt(raw[len(prior):], int64(len(prior)))
	if err != nil || n != len(raw)-len(prior) {
		return errors.Join(err, io.ErrShortWrite)
	}
	return lock.Sync()
}
