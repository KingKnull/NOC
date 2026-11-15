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
	"runtime"
	"sync"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinel"
)

// Set by the offline release build; ordinary development builds remain explicit.
var buildVersion = "development"

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		if len(args) != 1 {
			return 2
		}
		if json.NewEncoder(out).Encode(map[string]string{"format": "aether/sentinel-build/v1", "version": buildVersion, "state_contract": sentinel.LocalStateContract, "os": runtime.GOOS, "architecture": runtime.GOARCH}) != nil {
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "generate-transport-token" {
		flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
		flags.SetOutput(diagnostics)
		path := flags.String("transport-token-file", "", "New private HTTPS transport token file; never overwritten")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *path == "" {
			return 2
		}
		fingerprint, err := sentinel.GenerateTransportToken(*path)
		if err != nil {
			fmt.Fprintln(diagnostics, err)
			return 1
		}
		if json.NewEncoder(out).Encode(map[string]string{"token_sha256": fingerprint}) != nil {
			return 1
		}
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(diagnostics, "usage: aether-sentinel version; check-config|inspect-installation|collect-once|observe|enroll|renew|recovery-request|recover-renewal|run --config PATH [--token-file PATH] [--issuance-file PATH]; generate-transport-token --transport-token-file PATH")
		return 2
	}
	command := args[0]
	if command != "check-config" && command != "inspect-installation" && command != "collect-once" && command != "observe" && command != "enroll" && command != "renew" && command != "recovery-request" && command != "recover-renewal" && command != "run" {
		fmt.Fprintln(diagnostics, "sentinel_command_invalid")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	path := flags.String("config", "", "Explicit versioned Sentinel YAML configuration")
	tokenFile := flags.String("token-file", "", "Protected one-use enrollment token file (enroll only)")
	hostname := flags.String("hostname", "", "Reported endpoint hostname (enroll only)")
	issuanceFile := flags.String("issuance-file", "", "Protected approved existing issuance JSON (recover-renewal only)")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *path == "" {
		fmt.Fprintln(diagnostics, "sentinel_requires_config")
		return 2
	}
	if command != "enroll" && (*tokenFile != "" || *hostname != "") {
		fmt.Fprintln(diagnostics, "sentinel_enrollment_flags_invalid")
		return 2
	}
	if command != "recover-renewal" && *issuanceFile != "" || command == "recover-renewal" && *issuanceFile == "" {
		fmt.Fprintln(diagnostics, "sentinel_recovery_issuance_file_required_only_for_recovery")
		return 2
	}
	config, hash, err := sentinel.LoadConfig(*path)
	if err != nil {
		fmt.Fprintf(diagnostics, "sentinel_configuration_invalid: %v\n", err)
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
	if command == "inspect-installation" {
		view, err := sentinel.InspectInstallationConfig(config)
		if err != nil {
			fmt.Fprintln(diagnostics, err)
			return 1
		}
		if json.NewEncoder(out).Encode(view) != nil {
			return 1
		}
		return 0
	}
	if command == "enroll" || command == "renew" || command == "run" || command == "recovery-request" || command == "recover-renewal" {
		if config.ControlPlane == nil || config.Queue == nil {
			fmt.Fprintln(diagnostics, "sentinel_enrolled_configuration_required")
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if command == "recovery-request" || command == "recover-renewal" {
			var result any
			if command == "recovery-request" {
				result, err = sentinel.InspectRenewalRecovery(*config.ControlPlane)
			} else {
				result, err = sentinel.RecoverRenewal(ctx, *config.ControlPlane, *issuanceFile)
			}
			if err != nil {
				fmt.Fprintln(diagnostics, "sentinel_recovery_unconfirmed_preserve_identity_and_pending_state")
				return 1
			}
			if json.NewEncoder(out).Encode(result) != nil {
				return 1
			}
			return 0
		}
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
		if command == "renew" {
			identity, err := sentinel.LoadIdentity(*config.ControlPlane)
			if err != nil {
				fmt.Fprintln(diagnostics, "sentinel_renewal_identity_unavailable")
				return 1
			}
			defer identity.Close()
			client, err := sentinel.NewClient(*config.ControlPlane, identity)
			if err != nil {
				fmt.Fprintln(diagnostics, "sentinel_renewal_transport_unavailable")
				return 1
			}
			defer client.Close()
			changed, err := client.Renew(ctx, true)
			if err != nil {
				fmt.Fprintln(diagnostics, "sentinel_renewal_unconfirmed_pending_state_retained")
				return 1
			}
			if json.NewEncoder(out).Encode(map[string]any{"state": "active", "changed": changed, "agent_id": identity.Enrollment.AgentID, "certificate_generation": identity.Generation(), "certificate_sha256": identity.CertificateSHA256, "expires_at": identity.Enrollment.ExpiresAt}) != nil {
				return 1
			}
			return 0
		}
		var reportErr error
		err = sentinel.RunEnrolled(ctx, config, func(health sentinel.RuntimeHealth) {
			if reportErr != nil {
				return
			}
			err := publishRuntimeHealth(ctx, out, health)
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

func publishRuntimeHealth(ctx context.Context, out io.Writer, health sentinel.RuntimeHealth) error {
	if ctx.Err() != nil {
		return nil
	}
	raw, err := json.Marshal(health)
	if err != nil {
		return err
	}
	// A status write already started may finish within its existing one-second
	// bound after SIGTERM. Shutdown does not start another write. This affects
	// diagnostic output only; telemetry and source collection remain cancellable.
	publicationCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer stop()
	return publishRaw(publicationCtx, out, raw)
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
