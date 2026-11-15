package logcollector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

type JournalInput struct {
	ID             string   `json:"id" yaml:"id"`
	Units          []string `json:"units" yaml:"units"`
	AllUnits       bool     `json:"all_units,omitempty" yaml:"all_units,omitempty"`
	Since          string   `json:"since" yaml:"since"`
	Mode           string   `json:"mode" yaml:"mode"`
	JournalctlPath string   `json:"journalctl_path" yaml:"journalctl_path"`
}
type JournalReader struct {
	Input JournalInput
	Store *Store
}

var unitPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]{1,256}$`)

func NewJournalReader(store *Store, input JournalInput) (*JournalReader, error) {
	if input.ID == "" || len(input.ID) > 128 || len(input.Units) > 32 || input.Mode != "backfill" && input.Mode != "live_recovery" || !filepath.IsAbs(input.JournalctlPath) || filepath.Clean(input.JournalctlPath) != input.JournalctlPath {
		return nil, errors.New("invalid_journal_input")
	}
	if _, err := time.Parse(time.RFC3339Nano, input.Since); err != nil {
		return nil, errors.New("journal_requires_fixed_initial_since")
	}
	for _, unit := range input.Units {
		if !unitPattern.MatchString(unit) {
			return nil, errors.New("journal_unit_invalid")
		}
	}
	return &JournalReader{Input: input, Store: store}, nil
}

func (r *JournalReader) Poll(ctx context.Context, budget int) (count int, pollErr error) {
	if budget < 1 || budget > 256 {
		return 0, errors.New("invalid_journal_poll_budget")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	defer func() {
		if pollErr == nil || ctx.Err() != nil || errors.Is(pollErr, ErrCapacity) || errors.Is(pollErr, ErrIntegrity) {
			return
		}
		code := "journal_cursor_or_access_unavailable"
		oversized := errors.Is(pollErr, ErrOversized)
		if oversized {
			code = "oversized_record"
		}
		pollErr = errors.Join(pollErr, r.Store.observeIssue(r.Input.ID, "journald", code, oversized))
	}()
	var p Position
	for _, position := range r.Store.Positions(r.Input.ID) {
		if position.Generation == r.Store.Active(r.Input.ID) {
			p = position
		}
	}
	if p.Generation == "" {
		generation, err := NewID()
		if err != nil {
			return 0, err
		}
		p = Position{InputID: r.Input.ID, Generation: generation, Kind: "journald"}
		if err = r.Store.Begin(p, false); err != nil {
			return 0, err
		}
	}
	args := []string{"--no-pager", "--output=json", "--all"}
	for _, unit := range r.Input.Units {
		args = append(args, "--unit="+unit)
	}
	if p.Cursor != "" {
		args = append(args, "--after-cursor="+p.Cursor)
	} else {
		args = append(args, "--since="+r.Input.Since)
	}
	processCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	command := exec.CommandContext(processCtx, r.Input.JournalctlPath, args...)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return 0, errors.New("journal_process_unavailable")
	}
	command.Stderr = io.Discard
	if err = command.Start(); err != nil {
		return 0, errors.New("journal_process_unavailable")
	}
	defer func() {
		if command.Process != nil {
			command.Process.Kill()
		}
	}()
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), MaxEventBytes+1)
	for count < budget && scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		if len(line)+1 > MaxEventBytes {
			command.Process.Kill()
			command.Wait()
			return count, ErrOversized
		}
		var record map[string]json.RawMessage
		if err = StrictJSON(line, &record); err != nil {
			command.Process.Kill()
			command.Wait()
			return count, errors.New("journal_record_invalid")
		}
		var cursor, boot string
		if json.Unmarshal(record["__CURSOR"], &cursor) != nil || cursor == "" || len(cursor) > 2048 || json.Unmarshal(record["_BOOT_ID"], &boot) != nil || len(boot) > 128 {
			command.Process.Kill()
			command.Wait()
			return count, errors.New("journal_cursor_or_boot_unavailable")
		}
		if cursor == p.Cursor {
			command.Process.Kill()
			command.Wait()
			return count, errors.New("journal_cursor_not_advancing")
		}
		next := p
		next.Cursor = cursor
		next.BootID = boot
		next.Offset++
		raw := append(append([]byte{}, line...), '\n')
		if _, err = r.Store.Enqueue(ctx, raw, next, p.Offset, false, "", r.Input.Mode); err != nil {
			command.Process.Kill()
			command.Wait()
			return count, err
		}
		p = next
		count++
	}
	if count == budget {
		command.Process.Kill()
		command.Wait()
		return count, nil
	}
	if err = scanner.Err(); err != nil {
		command.Process.Kill()
		command.Wait()
		if errors.Is(err, bufio.ErrTooLong) {
			return count, ErrOversized
		}
		return count, errors.New("journal_stream_incomplete")
	}
	if err = command.Wait(); err != nil {
		return count, errors.New("journal_cursor_unavailable_or_collection_denied")
	}
	return count, nil
}
