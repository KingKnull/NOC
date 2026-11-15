package logcollector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

type FileInput struct {
	ID                     string `json:"id" yaml:"id"`
	Path                   string `json:"path" yaml:"path"`
	StartPattern           string `json:"start_pattern,omitempty" yaml:"start_pattern,omitempty"`
	MaxLines               int    `json:"max_lines" yaml:"max_lines"`
	AssemblyTimeoutSeconds int    `json:"assembly_timeout_seconds" yaml:"assembly_timeout_seconds"`
	Mode                   string `json:"mode" yaml:"mode"`
	InitialOffset          int64  `json:"initial_offset,omitempty" yaml:"initial_offset,omitempty"`
	InitialSHA256          string `json:"initial_sha256,omitempty" yaml:"initial_sha256,omitempty"`
}
type FileReader struct {
	Input   FileInput
	Store   *Store
	pattern *regexp.Regexp
	handles map[string]*os.File
	waiting map[string]time.Time
}

func NewFileReader(store *Store, input FileInput) (*FileReader, error) {
	if input.ID == "" || len(input.ID) > 128 || !filepath.IsAbs(input.Path) || filepath.Clean(input.Path) != input.Path || input.MaxLines < 1 || input.MaxLines > 256 || input.AssemblyTimeoutSeconds < 1 || input.AssemblyTimeoutSeconds > 300 || input.Mode != "backfill" && input.Mode != "live_recovery" || len(input.StartPattern) > 1024 {
		return nil, errors.New("invalid_file_input")
	}
	if input.InitialOffset < 0 || input.InitialOffset > 1<<30 || input.InitialOffset == 0 && input.InitialSHA256 != "" || input.InitialOffset > 0 && !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(input.InitialSHA256) {
		return nil, errors.New("invalid_file_initial_boundary")
	}
	var pattern *regexp.Regexp
	var err error
	if input.StartPattern != "" {
		pattern, err = regexp.Compile(input.StartPattern)
		if err != nil {
			return nil, errors.New("invalid_multiline_pattern")
		}
	}
	return &FileReader{Input: input, Store: store, pattern: pattern, handles: map[string]*os.File{}, waiting: map[string]time.Time{}}, nil
}
func (r *FileReader) Close() {
	for _, f := range r.handles {
		f.Close()
	}
	r.handles = map[string]*os.File{}
}
func fileIdentity(f *os.File) (uint64, uint64, int64, error) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return 0, 0, 0, ErrInputGap
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0, ErrInputGap
	}
	return uint64(stat.Dev), uint64(stat.Ino), info.Size(), nil
}
func fingerprint(f *os.File, offset int64, length int) (string, int, error) {
	if length == 0 {
		return "", 0, nil
	}
	raw := make([]byte, length)
	n, err := f.ReadAt(raw, offset)
	if err != nil && err != io.EOF {
		return "", 0, err
	}
	return Hash(raw[:n]), n, nil
}
func matchesPosition(f *os.File, p Position) bool {
	device, inode, size, err := fileIdentity(f)
	if err != nil || device != p.Device || inode != p.Inode || size < p.Offset {
		return false
	}
	if p.PrefixBytes > 0 {
		hash, n, err := fingerprint(f, 0, p.PrefixBytes)
		if err != nil || n != p.PrefixBytes || hash != p.PrefixSHA256 {
			return false
		}
	}
	if p.AnchorBytes > 0 {
		hash, n, err := fingerprint(f, p.Offset-int64(p.AnchorBytes), p.AnchorBytes)
		if err != nil || n != p.AnchorBytes || hash != p.AnchorSHA256 {
			return false
		}
	}
	return true
}
func updateFingerprint(f *os.File, p *Position) error {
	if p.PrefixBytes == 0 {
		_, _, size, err := fileIdentity(f)
		if err != nil {
			return err
		}
		p.PrefixSHA256, p.PrefixBytes, err = fingerprint(f, 0, int(min(64, size)))
		if err != nil {
			return err
		}
	}
	var err error
	p.AnchorSHA256, p.AnchorBytes, err = fingerprint(f, max(0, p.Offset-64), int(min(int64(64), p.Offset)))
	return err
}
func (r *FileReader) find(p Position) (*os.File, error) {
	if f := r.handles[p.Generation]; f != nil {
		return f, nil
	}
	if f, err := OpenNoFollow(p.Path, syscall.O_RDONLY, 0); err == nil {
		if matchesPosition(f, p) {
			r.handles[p.Generation] = f
			return f, nil
		}
		f.Close()
	}
	dir, err := OpenNoFollow(filepath.Dir(r.Input.Path), syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, ErrInputGap
	}
	defer dir.Close()
	entries, err := dir.ReadDir(4097)
	if err != nil && err != io.EOF {
		return nil, ErrInputGap
	}
	if len(entries) > 4096 {
		return nil, errors.New("rotation_directory_budget_exceeded")
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		f, err := OpenNoFollow(filepath.Join(filepath.Dir(r.Input.Path), entry.Name()), syscall.O_RDONLY, 0)
		if err != nil {
			continue
		}
		if matchesPosition(f, p) {
			r.handles[p.Generation] = f
			return f, nil
		}
		f.Close()
	}
	return nil, ErrInputGap
}

// Poll drains retained renamed generations and the current path independently.
// Checkpoints advance only after Store.Enqueue has durably published an event.
func (r *FileReader) Poll(ctx context.Context, now time.Time, budget int) (count int, pollErr error) {
	if budget < 1 || budget > 256 {
		return 0, errors.New("invalid_file_poll_budget")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	issueRecorded := false
	recordIssue := func(issue error, p *Position) error {
		code := "file_checkpoint_or_source_unavailable"
		oversized := errors.Is(issue, ErrOversized)
		if oversized {
			code = "oversized_record"
		} else if issue.Error() == "rotation_directory_budget_exceeded" {
			code = "file_rotation_scan_limit"
		} else if errors.Is(issue, ErrRewriteGap) {
			code = "copytruncate_or_rewrite"
		}
		err := r.Store.observeIssueAt(r.Input.ID, "file", code, oversized, p)
		issueRecorded = true
		return errors.Join(issue, err)
	}
	defer func() {
		if pollErr == nil || issueRecorded || ctx.Err() != nil || errors.Is(pollErr, ErrCapacity) || errors.Is(pollErr, ErrIntegrity) {
			return
		}
		pollErr = recordIssue(pollErr, nil)
	}()
	current, err := OpenNoFollow(r.Input.Path, syscall.O_RDONLY, 0)
	if err != nil {
		return 0, ErrInputGap
	}
	device, inode, size, err := fileIdentity(current)
	if err != nil {
		current.Close()
		return 0, err
	}
	positions := r.Store.Positions(r.Input.ID)
	active := r.Store.Active(r.Input.ID)
	var old Position
	for _, p := range positions {
		if p.Generation == active {
			old = p
		}
	}
	var gap error
	if active == "" || !matchesPosition(current, old) {
		generation, err := NewID()
		if err != nil {
			current.Close()
			return 0, err
		}
		p := Position{InputID: r.Input.ID, Generation: generation, Kind: "file", Path: r.Input.Path, Device: device, Inode: inode}
		// A reviewed archived prefix may fence the first capture. Never apply
		// this offset again to a rotated generation or an existing checkpoint.
		if len(positions) == 0 && r.Input.InitialOffset > 0 {
			if size < r.Input.InitialOffset {
				current.Close()
				return 0, ErrInputGap
			}
			hash := sha256.New()
			if _, err := io.Copy(hash, io.NewSectionReader(current, 0, r.Input.InitialOffset)); err != nil || hex.EncodeToString(hash.Sum(nil)) != r.Input.InitialSHA256 {
				current.Close()
				return 0, ErrInputGap
			}
			p.Offset = r.Input.InitialOffset
			if err := updateFingerprint(current, &p); err != nil {
				current.Close()
				return 0, err
			}
		}
		p.PrefixSHA256, p.PrefixBytes, err = fingerprint(current, 0, int(min(64, size)))
		if err != nil {
			current.Close()
			return 0, err
		}
		samePhysical := active != "" && device == old.Device && inode == old.Inode
		if samePhysical {
			gap = ErrRewriteGap
			if err = r.Store.observeIssue(r.Input.ID, "file", "copytruncate_or_rewrite", false); err != nil {
				current.Close()
				return 0, err
			}
			issueRecorded = true
		}
		if err = r.Store.Begin(p, samePhysical); err != nil {
			current.Close()
			return 0, err
		}
		r.handles[generation] = current
		if samePhysical {
			if f := r.handles[old.Generation]; f != nil {
				f.Close()
				delete(r.handles, old.Generation)
			}
		}
	} else {
		if f := r.handles[active]; f == nil {
			r.handles[active] = current
		} else {
			current.Close()
		}
	}
	positions = r.Store.Positions(r.Input.ID)
	for _, p := range positions {
		if p.Superseded {
			continue
		}
		if count >= budget {
			break
		}
		f, err := r.find(p)
		if err != nil {
			gap = errors.Join(gap, recordIssue(err, &p))
			if errors.Is(gap, ErrIntegrity) {
				return count, gap
			}
			continue
		}
		for count < budget {
			if err = ctx.Err(); err != nil {
				return count, err
			}
			if !matchesPosition(f, p) {
				gap = errors.Join(gap, recordIssue(ErrInputGap, &p))
				if errors.Is(gap, ErrIntegrity) {
					return count, gap
				}
				break
			}
			raw, end, incomplete, reason, wait, err := r.record(f, p, now)
			if err != nil {
				gap = errors.Join(gap, recordIssue(err, &p))
				if errors.Is(gap, ErrIntegrity) {
					return count, gap
				}
				break
			}
			if wait || len(raw) == 0 {
				break
			}
			next := p
			next.Offset = end
			if err = updateFingerprint(f, &next); err != nil {
				return count, err
			}
			if _, err = r.Store.Enqueue(ctx, raw, next, p.Offset, incomplete, reason, r.Input.Mode); err != nil {
				return count, err
			}
			delete(r.waiting, p.Generation)
			p = next
			count++
		}
	}
	return count, gap
}

func (r *FileReader) record(f *os.File, p Position, now time.Time) ([]byte, int64, bool, string, bool, error) {
	buffer := make([]byte, MaxEventBytes+1)
	n, err := f.ReadAt(buffer, p.Offset)
	if err != nil && err != io.EOF {
		return nil, 0, false, "", false, ErrInputGap
	}
	buffer = buffer[:n]
	if n == 0 {
		return nil, p.Offset, false, "", true, nil
	}
	end := 0
	lines := 0
	incomplete := false
	reason := ""
	for end < len(buffer) {
		relative := bytes.IndexByte(buffer[end:], '\n')
		lineEnd := len(buffer)
		completeLine := relative >= 0
		if completeLine {
			lineEnd = end + relative + 1
		}
		line := buffer[end:lineEnd]
		if end > 0 && r.pattern != nil && r.pattern.Match(bytes.TrimSuffix(line, []byte{'\n'})) {
			return buffer[:end], p.Offset + int64(end), false, "", false, nil
		}
		if lines >= r.Input.MaxLines || lineEnd > MaxEventBytes {
			return nil, 0, false, "", false, ErrOversized
		}
		end = lineEnd
		lines++
		if r.pattern == nil && completeLine {
			return buffer[:end], p.Offset + int64(end), false, "", false, nil
		}
		if !completeLine {
			incomplete = true
			reason = "unterminated_line"
			break
		}
	}
	if len(buffer) > MaxEventBytes {
		return nil, 0, false, "", false, ErrOversized
	}
	first, ok := r.waiting[p.Generation]
	if !ok {
		r.waiting[p.Generation] = now
		return nil, 0, false, "", true, nil
	}
	if now.Sub(first) < time.Duration(r.Input.AssemblyTimeoutSeconds)*time.Second {
		return nil, 0, false, "", true, nil
	}
	if r.pattern != nil {
		incomplete = true
		reason = "multiline_deadline"
	}
	return buffer[:end], p.Offset + int64(end), incomplete, reason, false, nil
}

func (r *FileReader) String() string { return fmt.Sprintf("file_input:%s", r.Input.ID) }
