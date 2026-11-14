package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinel"
)

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(diagnostics, "usage: aether-sentinel check-config|collect-once|observe|enroll|run --config PATH [--token-file PATH]")
		return 2
	}
	command := args[0]
	if command != "check-config" && command != "collect-once" && command != "observe" && command != "enroll" && command != "run" {
		fmt.Fprintln(diagnostics, "sentinel_command_invalid")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	path := flags.String("config", "", "Explicit versioned Sentinel YAML configuration")
	tokenFile := flags.String("token-file", "", "Protected one-use enrollment token file (enroll only)")
	hostname := flags.String("hostname", "", "Reported endpoint hostname (enroll only)")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *path == "" {
		fmt.Fprintln(diagnostics, "sentinel_requires_config")
		return 2
	}
	if command != "enroll" && (*tokenFile != "" || *hostname != "") {
		fmt.Fprintln(diagnostics, "sentinel_enrollment_flags_invalid")
		return 2
	}
	config, hash, err := sentinel.LoadConfig(*path)
	if err != nil {
		fmt.Fprintln(diagnostics, "sentinel_configuration_invalid")
		return 1
	}
	if command == "check-config" {
		identityState := "unenrolled"
		if config.ControlPlane != nil {
			identityState = "not_checked"
		}
		if json.NewEncoder(out).Encode(map[string]any{"schema_version": config.SchemaVersion, "revision": fmt.Sprint(config.Revision), "config_sha256": hash, "valid": true, "identity_state": identityState}) != nil {
			return 1
		}
		return 0
	}
	if command == "enroll" || command == "run" {
		if config.ControlPlane == nil || config.Queue == nil {
			fmt.Fprintln(diagnostics, "sentinel_enrolled_configuration_required")
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if command == "enroll" {
			if *tokenFile == "" {
				fmt.Fprintln(diagnostics, "sentinel_requires_token_file")
				return 2
			}
			if *hostname == "" {
				*hostname, err = sentinel.Hostname()
				if err != nil {
					fmt.Fprintln(diagnostics, "sentinel_hostname_unavailable")
					return 1
				}
			}
			response, err := sentinel.Enroll(ctx, *config.ControlPlane, *tokenFile, *hostname)
			if err != nil {
				fmt.Fprintf(diagnostics, "sentinel_enrollment_unconfirmed: %v\n", err)
				return 1
			}
			if json.NewEncoder(out).Encode(map[string]any{"identity_state": "enrolled", "agent_id": response.AgentID, "workspace_id": response.WorkspaceID, "expires_at": response.ExpiresAt}) != nil {
				return 1
			}
			return 0
		}
		var reportErr error
		err = sentinel.RunEnrolled(ctx, config, func(health sentinel.RuntimeHealth) {
			if reportErr != nil {
				return
			}
			raw, err := json.Marshal(health)
			if err == nil {
				publicationCtx, stop := context.WithTimeout(ctx, time.Second)
				err = publishRaw(publicationCtx, out, raw)
				stop()
			}
			if err != nil {
				reportErr = err
				cancel()
			}
		})
		if err != nil || reportErr != nil {
			fmt.Fprintf(diagnostics, "sentinel_enrolled_runtime_failed: %v\n", errors.Join(err, reportErr))
			return 1
		}
		return 0
	}
	if config.Logs != nil && config.Logs.Enabled {
		fmt.Fprintln(diagnostics, "sentinel_logs_require_enrolled_durable_runtime")
		return 1
	}
	schedules, closeCollectors, err := sentinel.BuildSchedules(config)
	if err != nil {
		fmt.Fprintln(diagnostics, "sentinel_collector_initialization_failed")
		return 1
	}
	defer closeCollectors()
	if len(schedules) == 0 {
		fmt.Fprintln(diagnostics, "sentinel_no_enabled_collectors")
		return 1
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var mu sync.Mutex
	var publicationError error
	runner := sentinel.Runner{Schedules: schedules, ConfigRevision: config.Revision, ConfigSHA256: hash, MaxConcurrent: 1, Sink: sentinel.SinkFunc(func(ctx context.Context, sample sentinel.Sample) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		if err := publishJSON(ctx, out, sample); err != nil {
			publicationError = err
			cancel()
			return err
		}
		return nil
	})}
	if command == "collect-once" {
		err = runner.CollectOnce(ctx)
	} else {
		err = runner.Run(ctx)
	}
	mu.Lock()
	if publicationError != nil {
		err = publicationError
	}
	mu.Unlock()
	if err != nil {
		fmt.Fprintln(diagnostics, "sentinel_collection_or_publication_failed")
		return 1
	}
	return 0
}

// A stalled pipe cannot hold the local observer indefinitely. One write may be
// outstanding; on timeout/cancellation run stops and returns failure. No new
// publication starts, and partial output is never an acknowledged delivery.
func publishJSON(ctx context.Context, out io.Writer, sample sentinel.Sample) error {
	raw, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	return publishRaw(ctx, out, raw)
}

func publishRaw(ctx context.Context, out io.Writer, raw []byte) error {
	raw = append(raw, '\n')
	if err := ctx.Err(); err != nil {
		return err
	}
	finished := make(chan error, 1)
	go func() {
		written, err := out.Write(raw)
		if err == nil && written != len(raw) {
			err = io.ErrShortWrite
		}
		finished <- err
	}()
	select {
	case err := <-finished:
		return err
	case <-ctx.Done():
		return errors.Join(errors.New("sentinel_publication_unconfirmed"), ctx.Err())
	}
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
