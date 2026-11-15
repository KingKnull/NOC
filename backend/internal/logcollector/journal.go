package logcollector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"noc.local/platform/internal/localexec"
)

type JournalInput struct {
	ID             string   `json:"id" yaml:"id"`
	Units          []string `json:"units" yaml:"units"`
	UserUnits      []string `json:"user_units,omitempty" yaml:"user_units,omitempty"`
	AllUnits       bool     `json:"all_units,omitempty" yaml:"all_units,omitempty"`
	Since          string   `json:"since" yaml:"since"`
	Mode           string   `json:"mode" yaml:"mode"`
	JournalctlPath string   `json:"journalctl_path" yaml:"journalctl_path"`
}
type JournalReader struct {
	Input   JournalInput
	Store   *Store
	command func(context.Context, []string) (*exec.Cmd, io.Closer, error)
}

var unitPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]{1,256}$`)

func NewJournalReader(store *Store, input JournalInput) (*JournalReader, error) {
	if input.ID == "" || len(input.ID) > 128 || len(input.Units)+len(input.UserUnits) > 32 || input.Mode != "backfill" && input.Mode != "live_recovery" || !filepath.IsAbs(input.JournalctlPath) || filepath.Clean(input.JournalctlPath) != input.JournalctlPath || input.AllUnits && len(input.Units)+len(input.UserUnits) > 0 {
		return nil, errors.New("invalid_journal_input")
	}
	if _, err := time.Parse(time.RFC3339Nano, input.Since); err != nil {
		return nil, errors.New("journal_requires_fixed_initial_since")
	}
	for _, unit := range append(append([]string(nil), input.Units...), input.UserUnits...) {
		if !unitPattern.MatchString(unit) {
			return nil, errors.New("journal_unit_invalid")
		}
	}
	r := &JournalReader{Input: input, Store: store}
	r.command = func(ctx context.Context, args []string) (*exec.Cmd, io.Closer, error) {
		file, err := localexec.OpenTrustedELF(r.Input.JournalctlPath)
		if err != nil {
			return nil, nil, err
		}
		command := exec.CommandContext(ctx, "/proc/self/fd/3", args...)
		command.Args[0] = r.Input.JournalctlPath
		command.ExtraFiles = []*os.File{file}
		return command, file, nil
	}
	return r, nil
}

func (r *JournalReader) Poll(ctx context.Context, budget int) (count int, pollErr error) {
	if budget < 1 || budget > 256 {
		return 0, errors.New("invalid_journal_poll_budget")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	defer func() {
		if pollErr != nil && ctx.Err() != nil && !errors.Is(pollErr, ErrIntegrity) && !errors.Is(pollErr, ErrCapacity) {
			pollErr = ctx.Err()
		}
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
	for _, unit := range r.Input.UserUnits {
		args = append(args, "--user-unit="+unit)
	}
	if p.Cursor != "" {
		args = append(args, "--after-cursor="+p.Cursor)
	} else {
		args = append(args, "--since="+r.Input.Since)
	}
	processCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	command, helper, err := r.command(processCtx, args)
	if err != nil {
		return 0, journalSourceFailure("journal_helper_untrusted_or_unavailable")
	}
	defer helper.Close()
	command.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0"}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	command.WaitDelay = 200 * time.Millisecond
	stdout, err := command.StdoutPipe()
	if err != nil {
		return 0, journalSourceFailure("journal_process_unavailable")
	}
	command.Stderr = io.Discard
	if err = command.Start(); err != nil {
		return 0, journalSourceFailure("journal_process_unavailable")
	}
	defer func() {
		if command.ProcessState == nil {
			stopJournal(command)
		}
	}()
	// Bound even blank-line output independently of the number of events.
	stream := &io.LimitedReader{R: stdout, N: int64((MaxEventBytes + 1) * (budget + 1))}
	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 4096), MaxEventBytes+1)
	for count < budget && scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		if len(line)+1 > MaxEventBytes {
			stopJournal(command)
			return count, ErrOversized
		}
		var record map[string]json.RawMessage
		if err = StrictJSON(line, &record); err != nil {
			stopJournal(command)
			return count, journalSourceFailure("journal_record_invalid")
		}
		var cursor, boot string
		if json.Unmarshal(record["__CURSOR"], &cursor) != nil || cursor == "" || len(cursor) > 2048 || json.Unmarshal(record["_BOOT_ID"], &boot) != nil || len(boot) > 128 {
			stopJournal(command)
			return count, journalSourceFailure("journal_cursor_or_boot_unavailable")
		}
		if cursor == p.Cursor {
			stopJournal(command)
			return count, journalSourceFailure("journal_cursor_not_advancing")
		}
		next := p
		next.Cursor = cursor
		next.BootID = boot
		next.Offset++
		raw := append(append([]byte{}, line...), '\n')
		if _, err = r.Store.Enqueue(ctx, raw, next, p.Offset, false, "", r.Input.Mode); err != nil {
			stopJournal(command)
			return count, err
		}
		p = next
		count++
	}
	if count == budget {
		stopJournal(command)
		return count, nil
	}
	if err = scanner.Err(); err != nil {
		stopJournal(command)
		if errors.Is(err, bufio.ErrTooLong) {
			return count, ErrOversized
		}
		return count, journalSourceFailure("journal_stream_incomplete")
	}
	if stream.N == 0 {
		stopJournal(command)
		return count, journalSourceFailure("journal_stream_byte_limit")
	}
	if err = command.Wait(); err != nil {
		return count, journalSourceFailure("journal_cursor_unavailable_or_collection_denied")
	}
	return count, nil
}

func stopJournal(command *exec.Cmd) {
	if command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		_ = command.Wait()
	}
}
