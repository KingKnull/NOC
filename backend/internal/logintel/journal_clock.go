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
	"time"
)

func journalRetry() <-chan time.Time { return time.After(10 * time.Millisecond) }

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
	return protectedJSONLimit(raw,value,200000)
}
func protectedJSONLimit(raw []byte, value any,tokenLimit int) error {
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

type quotaUsage struct {
	Bytes            int64 `json:"bytes"`
	Events           int   `json:"events"`
	EvidenceBytes    int64 `json:"evidence_bytes"`
	EvidenceEvents   int   `json:"evidence_events"`
	UnconfirmedFiles int   `json:"unconfirmed_files"`
}
type journalQuota struct {
	Format     string                `json:"format"`
	Usage      quotaUsage            `json:"usage"`
	Workspaces map[string]quotaUsage `json:"workspaces"`
}

func addQuota(q *quotaUsage, cost int64, evidence, unconfirmed bool) {
	q.Bytes += cost
	if evidence {
		q.EvidenceBytes += cost
		q.EvidenceEvents++
	} else {
		q.Events++
	}
	if unconfirmed {
		q.UnconfirmedFiles++
	}
}
func (j *Journal) readQuota(ctx context.Context) (journalQuota, error) {
	raw, err := privateReadContext(ctx, filepath.Join(j.opts.Directory, ".quota"), 2<<20)
	if err != nil {
		return journalQuota{}, err
	}
	plain, err := j.decryptProtected(raw, "noc/log-journal-quota/v1")
	if err != nil {
		return journalQuota{}, err
	}
	var q journalQuota
	if err = protectedJSON(plain, &q); err != nil {
		return q, err
	}
	if q.Format != "noc/log-journal-quota/v1" || q.Workspaces == nil || len(q.Workspaces) > 10000 || q.Usage.Bytes < 0 || q.Usage.Events < 0 {
		return q, fmt.Errorf("invalid protected quota state")
	}
	return q, nil
}
func (j *Journal) writeQuota(q journalQuota) error {
	plain, err := json.Marshal(q)
	if err != nil || len(plain) > 1<<20 {
		return ErrCapacity
	}
	raw, err := j.encryptProtected(plain, "noc/log-journal-quota/v1")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(j.opts.Directory, ".quota-publish-")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(temp, filepath.Join(j.opts.Directory, ".quota")); err != nil {
		return err
	}
	return syncDirectory(j.opts.Directory)
}
func (j *Journal) initializeQuota(ctx context.Context) error {
	if _, err := j.readQuota(ctx); err != nil && !errors.Is(err, ErrEventNotFound) {
		return err
	}
	return j.scanQuota(ctx)
}
func (j *Journal) scanQuota(ctx context.Context) error {
	q := journalQuota{Format: "noc/log-journal-quota/v1", Workspaces: map[string]quotaUsage{}}
	seen := map[string]bool{}
	files := 0
	err := filepath.WalkDir(j.opts.Directory, func(path string, d os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in protected journal")
		}
		rel, _ := filepath.Rel(j.opts.Directory, path)
		parts := strings.Split(rel, string(filepath.Separator))
		if d.IsDir() {
			if path == j.opts.Directory {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.Mode().Perm()&0077 != 0 || len(parts) > 2 || parts[0] != ".evidence" && !journalID.MatchString(parts[0]) || len(parts) == 2 && (parts[0] != ".evidence" || !journalID.MatchString(parts[1])) {
				return fmt.Errorf("invalid protected namespace")
			}
			return nil
		}
		files++
		if files > j.opts.MaxEvents+j.opts.MaxEvidenceEvents+10000 {
			return ErrCapacity
		}
		name := d.Name()
		if name == ".lock" || name == ".quota" {
			return nil
		}
		if strings.HasPrefix(name, ".quota-publish-") {
			if err := os.Remove(path); err != nil {
				return err
			}
			return syncDirectory(filepath.Dir(path))
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("unsafe protected file")
		}
		evidence := len(parts) == 3 && parts[0] == ".evidence"
		ws := ""
		if evidence {
			ws = parts[1]
		} else if len(parts) == 2 && journalID.MatchString(parts[0]) {
			ws = parts[0]
		}
		if ws == "" {
			return fmt.Errorf("unknown protected root file")
		}
		unconfirmed := strings.HasPrefix(name, ".publish-")
		id := strings.TrimSuffix(name, filepath.Ext(name))
		if unconfirmed {
			prefix := strings.TrimPrefix(name, ".publish-")
			if len(prefix) > 37 && journalID.MatchString(prefix[:36]) && prefix[36] == '-' {
				id = prefix[:36]
				extension := ".log"
				if evidence {
					extension = ".evidence"
				}
				final := filepath.Join(filepath.Dir(path), id+extension)
				raw, err := privateReadContext(ctx, path, MaxEvidenceBytes+1024)
				if err != nil {
					return err
				}
				existing, err := privateReadContext(ctx, final, MaxEvidenceBytes+1024)
				if errors.Is(err, ErrEventNotFound) {
					if err = os.Link(path, final); err != nil {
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
				if evidence {
					if _, err = j.readEvidenceFile(ctx, ws, id); err != nil {
						return err
					}
				} else {
					if _, err = j.getContext(ctx, ws, id); err != nil {
						return err
					}
				}
				if err = os.Remove(path); err != nil {
					return err
				}
				if err = syncDirectory(filepath.Dir(path)); err != nil {
					return err
				}
				path = final
				unconfirmed = false
			}
		} else if !journalID.MatchString(id) || (!evidence && filepath.Ext(name) != ".log") || (evidence && filepath.Ext(name) != ".evidence") {
			return fmt.Errorf("invalid protected filename")
		}
		if !unconfirmed {
			if evidence {
				if _, err = j.readEvidenceFile(ctx, ws, id); err != nil {
					return err
				}
			} else {
				if _, err = j.getContext(ctx, ws, id); err != nil {
					return err
				}
			}
		}
		if seen[path] {
			return nil
		}
		seen[path] = true
		addQuota(&q.Usage, info.Size(), evidence, unconfirmed)
		usage := q.Workspaces[ws]
		addQuota(&usage, info.Size(), evidence, unconfirmed)
		q.Workspaces[ws] = usage
		return nil
	})
	if err != nil {
		return err
	}
	return j.writeQuota(q)
}
func (j *Journal) Reconcile(ctx context.Context) error {
	return j.withLock(ctx, func() error {
		if _, err := j.readQuota(ctx); err != nil {
			return err
		}
		return j.scanQuota(ctx)
	})
}
func quotaPresentation(q quotaUsage, maxBytes int64, maxEvents int) JournalUsage {
	return JournalUsage{Bytes: q.Bytes, Events: q.Events, MaxBytes: maxBytes, MaxEvents: maxEvents, EvidenceBytes: q.EvidenceBytes, EvidenceEvents: q.EvidenceEvents, UnconfirmedFiles: q.UnconfirmedFiles}
}
func (j *Journal) WorkspaceUsage(ctx context.Context, ws string) (JournalUsage, error) {
	var out JournalUsage
	if !journalID.MatchString(ws) {
		return out, ErrEventNotFound
	}
	err := j.withLock(ctx, func() error {
		q, err := j.readQuota(ctx)
		out = quotaPresentation(q.Workspaces[ws], j.opts.MaxWorkspaceBytes, j.opts.MaxWorkspaceEvents)
		return err
	})
	return out, err
}
func (j *Journal) reserveQuota(ctx context.Context, ws string, cost int64, evidence bool) error {
	q, err := j.readQuota(ctx)
	if err != nil {
		return err
	}
	scope := q.Workspaces[ws]
	if cost < 1 || q.Usage.Bytes > j.opts.MaxBytes-cost || scope.Bytes > j.opts.MaxWorkspaceBytes-cost || !evidence && (q.Usage.Events >= j.opts.MaxEvents || scope.Events >= j.opts.MaxWorkspaceEvents) || evidence && (q.Usage.EvidenceEvents >= j.opts.MaxEvidenceEvents || q.Usage.EvidenceBytes > j.opts.MaxEvidenceBytes-cost) {
		return ErrCapacity
	}
	if _, ok := q.Workspaces[ws]; !ok && len(q.Workspaces) >= 10000 {
		return ErrCapacity
	}
	var fs syscall.Statfs_t
	if err = syscall.Statfs(j.opts.Directory, &fs); err != nil {
		return err
	}
	if fs.Bsize <= 0 || fs.Bavail > ^uint64(0)/uint64(fs.Bsize) {
		return ErrCapacity
	}
	available := fs.Bavail * uint64(fs.Bsize)
	required := uint64(cost) + 3*uint64(fs.Bsize)
	if available < j.opts.ReserveBytes || available-j.opts.ReserveBytes < required {
		return ErrCapacity
	}
	addQuota(&q.Usage, cost, evidence, false)
	addQuota(&scope, cost, evidence, false)
	q.Workspaces[ws] = scope
	return j.writeQuota(q)
}
