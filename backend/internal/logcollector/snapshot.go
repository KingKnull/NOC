package logcollector

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"syscall"

	"noc.local/platform/internal/spoolpublish"
)

type RetainedSnapshot struct {
	Format          string `json:"format"`
	SourceID        string `json:"source_id"`
	Events          int    `json:"events"`
	CiphertextBytes int64  `json:"ciphertext_bytes"`
	ManifestSHA256  string `json:"manifest_sha256"`
}

// SnapshotRetained authenticates a stopped queue without opening it for capture,
// saving state, advancing accounting or acknowledging any record. All records
// validate before the first callback. The existing lock is never created/reset.
func SnapshotRetained(ctx context.Context, directory, source string, maximum int, visit func(Event) error) (RetainedSnapshot, error) {
	result := RetainedSnapshot{Format: "aether/retained-log-snapshot/v1", SourceID: source}
	if !uuidPattern.MatchString(source) || maximum < 1 || maximum > 100000 {
		return result, ErrIntegrity
	}
	dir, err := OpenNoFollow(directory, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return result, err
	}
	defer dir.Close()
	info, err := dir.Stat()
	meta, ok := lockInfoSys(info)
	if err != nil || !ok || meta.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return result, ErrIntegrity
	}
	fd, err := syscall.Openat(int(dir.Fd()), ".collector.lock", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return result, err
	}
	lock := os.NewFile(uintptr(fd), "retained-queue-read-lock")
	defer lock.Close()
	li, err := lock.Stat()
	lm, ok := lockInfoSys(li)
	if err != nil || !ok || !li.Mode().IsRegular() || li.Mode().Perm()&0077 != 0 || lm.Uid != uint32(os.Geteuid()) || lm.Nlink != 1 {
		return result, ErrIntegrity
	}
	if err = syscall.Flock(fd, syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return result, ErrConcurrent
	}
	defer syscall.Flock(fd, syscall.LOCK_UN)
	s := &Store{directory: dir, opts: Options{SourceID: source}}
	key, err := s.readPrivate("buffer.key", 32)
	if err != nil || len(key) != 32 {
		return result, ErrIntegrity
	}
	raw, err := s.readPrivate("state.json", 1<<20)
	if err != nil || StrictJSON(raw, &s.state) != nil {
		return result, ErrIntegrity
	}
	if s.state.SentinelAgentID != "" {
		s.opts.Sentinel = &SentinelProvenance{AgentID: s.state.SentinelAgentID, CertificateSHA256: s.state.SentinelCertificateSHA256}
		s.opts.CaptureCertificates = append([]string(nil), s.captureHistory()...)
	}
	if !s.validState(s.state) {
		return result, ErrIntegrity
	}
	if err = spoolpublish.VerifyBootstrap(dir, s.bootstrapBinding(), key, ".collector.lock"); err != nil {
		return result, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return result, err
	}
	s.aead, err = cipher.NewGCM(block)
	if err != nil {
		return result, err
	}
	type entry struct{ id, at, digest string }
	entries := []entry{}
	err = s.walk(func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "state.json" || name == "buffer.key" || name == ".collector.lock" || name == spoolpublish.BootstrapComplete {
			return nil
		}
		if !strings.HasSuffix(name, ".event") {
			return ErrIntegrity
		}
		id := strings.TrimSuffix(name, ".event")
		if !uuidPattern.MatchString(id) || len(entries) >= maximum {
			return ErrIntegrity
		}
		e, err := s.readEvent(id)
		if err != nil {
			return err
		}
		ciphertext, err := s.readPrivate(name, MaxEventBytes*2+8192)
		if err != nil {
			return err
		}
		result.CiphertextBytes += int64(len(ciphertext))
		if result.CiphertextBytes > 1<<30 {
			return ErrCapacity
		}
		entries = append(entries, entry{id, e.ObservedAt, Hash(ciphertext)})
		return nil
	})
	if err != nil {
		return result, err
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].at != entries[j].at {
			return entries[i].at < entries[j].at
		}
		return entries[i].id < entries[j].id
	})
	h := sha256.New()
	for _, item := range entries {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		ciphertext, err := s.readPrivate(item.id+".event", MaxEventBytes*2+8192)
		if err != nil || Hash(ciphertext) != item.digest {
			return result, ErrIntegrity
		}
		e, err := s.readEvent(item.id)
		if err != nil {
			return result, err
		}
		encoded, err := json.Marshal(e)
		if err != nil {
			return result, err
		}
		h.Write(encoded)
		h.Write([]byte{'\n'})
		if visit != nil {
			if err = visit(e); err != nil {
				return result, err
			}
		}
	}
	current, err := s.readPrivate("state.json", 1<<20)
	if err != nil || Hash(current) != Hash(raw) {
		return result, fmt.Errorf("%w: retained checkpoint changed", ErrIntegrity)
	}
	result.Events = len(entries)
	result.ManifestSHA256 = hex.EncodeToString(h.Sum(nil))
	return result, nil
}
