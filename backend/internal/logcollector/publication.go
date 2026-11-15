package logcollector

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/spoolpublish"
)

func lockInfoSys(info os.FileInfo) (*syscall.Stat_t, bool) {
	if info == nil {
		return nil, false
	}
	meta, ok := info.Sys().(*syscall.Stat_t)
	return meta, ok
}

func (s *Store) checkpointBinding() string {
	return "aether/logcollector/checkpoint/v1\x00" + s.state.SourceID + "\x00" + s.state.Namespace + "\x00" + s.state.SentinelAgentID
}
func (s *Store) readPrivate(name string, limit int) ([]byte, error) {
	raw, err := spoolpublish.ReadPrivate(s.directory, name, limit)
	if err != nil {
		return nil, errors.Join(ErrIntegrity, err)
	}
	return raw, nil
}
func (s *Store) walk(visit func(string) error) error {
	fd, err := syscall.Openat(int(s.directory.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "log-spool-scan")
	defer f.Close()
	for {
		entries, err := f.ReadDir(64)
		for _, entry := range entries {
			if err := visit(entry.Name()); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
func (s *Store) publishRecord(name string, raw []byte) error {
	if !strings.HasSuffix(name, ".event") || !uuidPattern.MatchString(strings.TrimSuffix(name, ".event")) || len(raw) == 0 {
		return ErrIntegrity
	}
	f, err := spoolpublish.OpenAnonymous(s.directory)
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
	if err = spoolpublish.LinkAnonymous(f, s.directory, name); err != nil {
		id, e := NewID()
		if e != nil {
			return errors.Join(err, e)
		}
		retain := spoolpublish.LinkAnonymous(f, s.directory, ".publish-conflict-"+id)
		return errors.Join(err, retain, s.directory.Sync())
	}
	if err = s.directory.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func hashField(hash string, bytes, max int) bool {
	return bytes >= 0 && bytes <= max && (bytes == 0 && hash == "" || bytes > 0 && len(hash) == 64 && strings.Trim(hash, "0123456789abcdef") == "")
}
func validPosition(p Position) bool {
	if !validInput(p.InputID) || !uuidPattern.MatchString(p.Generation) || p.Offset < 0 || len(p.Path) > 4096 || !utf8.ValidString(p.Path) || strings.ContainsRune(p.Path, 0) {
		return false
	}
	if p.Kind == "file" {
		return (p.Path == "" || filepath.IsAbs(p.Path) && filepath.Clean(p.Path) == p.Path) && p.Cursor == "" && p.BootID == "" && hashField(p.PrefixSHA256, p.PrefixBytes, 64) && hashField(p.AnchorSHA256, p.AnchorBytes, 64) && int64(p.AnchorBytes) <= p.Offset
	}
	return p.Kind == "journald" && p.Path == "" && p.Device == 0 && p.Inode == 0 && p.PrefixBytes == 0 && p.PrefixSHA256 == "" && p.AnchorBytes == 0 && p.AnchorSHA256 == "" && len(p.Cursor) <= 2048 && utf8.ValidString(p.Cursor) && !strings.ContainsRune(p.Cursor, 0) && len(p.BootID) <= 128 && utf8.ValidString(p.BootID) && !strings.ContainsRune(p.BootID, 0) && (p.Offset == 0 && p.Cursor == "" || p.Offset > 0 && p.Cursor != "")
}
func (s *Store) validState(state diskState) bool {
	if state.Format != "noc/log-collector-state/v1" && state.Format != "noc/log-collector-state/v2" || state.SourceID != s.opts.SourceID || !uuidPattern.MatchString(state.Namespace) || len(state.Positions) > MaxPositions || len(state.Active) > MaxPositions || state.Positions == nil || state.Active == nil {
		return false
	}
	owner := &Store{opts: s.opts, state: state}
	if s.opts.Sentinel == nil {
		if state.SentinelAgentID != "" || state.SentinelCertificateSHA256 != "" || len(state.CaptureCertificates) > 0 || state.Format != "noc/log-collector-state/v1" {
			return false
		}
	} else if state.SentinelAgentID != s.opts.Sentinel.AgentID || !owner.historyAllowed(s.opts) {
		return false
	}
	for generation, p := range state.Positions {
		if generation != p.Generation || !validPosition(p) {
			return false
		}
	}
	for input, generation := range state.Active {
		p, ok := state.Positions[generation]
		if !ok || !validInput(input) || p.InputID != input || p.Superseded {
			return false
		}
	}
	return true
}
func cloneState(state diskState) diskState {
	result := state
	result.CaptureCertificates = append([]string(nil), state.CaptureCertificates...)
	result.Positions = map[string]Position{}
	result.Active = map[string]string{}
	for k, v := range state.Positions {
		result.Positions[k] = v
	}
	for k, v := range state.Active {
		result.Active[k] = v
	}
	return result
}
func samePositionSource(a, b Position) bool {
	return a.InputID == b.InputID && a.Generation == b.Generation && a.Kind == b.Kind && a.Path == b.Path && a.Device == b.Device && a.Inode == b.Inode
}

// checkpointFollows validates domain progress without mutation. Position alone is
// never acknowledgment evidence; every retained original remains replayable.
func (s *Store) checkpointFollows(old, next diskState) bool {
	if !s.validState(next) || old.SourceID != next.SourceID || old.Namespace != next.Namespace || old.SentinelAgentID != next.SentinelAgentID || old.Format == "noc/log-collector-state/v2" && next.Format != "noc/log-collector-state/v2" {
		return false
	}
	prior, current := (&Store{state: old}).captureHistory(), (&Store{state: next}).captureHistory()
	if len(prior) > len(current) || !slices.Equal(prior, current[:len(prior)]) {
		return false
	}
	added := ""
	for generation := range next.Positions {
		if _, ok := old.Positions[generation]; !ok {
			if added != "" {
				return false
			}
			added = generation
		}
	}
	expectedActive := cloneState(old).Active
	if added != "" {
		p := next.Positions[added]
		if p.Superseded {
			return false
		}
		expectedActive[p.InputID] = added
		for _, e := range s.events {
			if e.Generation == added {
				return false
			}
		}
	}
	if !reflect.DeepEqual(expectedActive, next.Active) {
		return false
	}
	replay := &Store{state: cloneState(old)}
	for generation, p := range old.Positions {
		target, ok := next.Positions[generation]
		if !ok || !samePositionSource(p, target) || target.Offset < p.Offset || p.Superseded && !target.Superseded {
			return false
		}
		if p.Superseded != target.Superseded && (added == "" || next.Positions[added].InputID != p.InputID || old.Active[p.InputID] != generation || target.Offset != p.Offset) {
			return false
		}
	}
	for _, e := range s.ordered(s.opts.MaxEvents + 1) {
		p, ok := next.Positions[e.Generation]
		if !ok {
			return false
		}
		if _, ok = old.Positions[e.Generation]; ok && e.EndOffset <= p.Offset {
			if replay.advance(e) != nil {
				return false
			}
		}
	}
	for generation, p := range old.Positions {
		expected := replay.state.Positions[generation]
		target := next.Positions[generation]
		expected.Superseded = target.Superseded
		if expected != target {
			return false
		}
		// Begin and certificate-history updates are separate metadata operations.
		if added != "" && p.Offset != target.Offset {
			return false
		}
	}
	historyChanged := old.Format != next.Format || old.SentinelCertificateSHA256 != next.SentinelCertificateSHA256 || !slices.Equal(old.CaptureCertificates, next.CaptureCertificates)
	if historyChanged && (!reflect.DeepEqual(old.Positions, next.Positions) || !reflect.DeepEqual(old.Active, next.Active)) {
		return false
	}
	return true
}
func validObservedTime(value string) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && utc(t)
}
