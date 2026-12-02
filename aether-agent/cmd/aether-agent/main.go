// Aether Atlas NOC Agent is an independent Telegraf-based distribution.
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
	"sort"
	"syscall"
	"time"

	"github.com/awnumar/memguard"

	"github.com/influxdata/telegraf/internal"
	"github.com/influxdata/telegraf/internal/aether/state"
	"github.com/influxdata/telegraf/internal/aether/supervisor"
	aetherruntime "github.com/influxdata/telegraf/internal/aether/telegraf"
	"github.com/influxdata/telegraf/logger"
	"github.com/influxdata/telegraf/plugins/aggregators"
	_ "github.com/influxdata/telegraf/plugins/aggregators/all"
	"github.com/influxdata/telegraf/plugins/inputs"
	_ "github.com/influxdata/telegraf/plugins/inputs/all"
	"github.com/influxdata/telegraf/plugins/outputs"
	_ "github.com/influxdata/telegraf/plugins/outputs/all"
	_ "github.com/influxdata/telegraf/plugins/parsers/all"
	"github.com/influxdata/telegraf/plugins/processors"
	_ "github.com/influxdata/telegraf/plugins/processors/all"
	"github.com/influxdata/telegraf/plugins/secretstores"
	_ "github.com/influxdata/telegraf/plugins/secretstores/all"
	_ "github.com/influxdata/telegraf/plugins/serializers/all"
)

var version = "0.1.0-dev"
var upstreamVersion = "unknown"
var upstreamCommit = "unknown"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	logger.CloseLogging()
	memguard.Purge()
	if err != nil {
		// Runtime/plugin failures may contain private configuration or endpoints.
		fmt.Fprintln(os.Stderr, "aether-agent: command failed; inspect private lifecycle evidence and configured runtime logs")
		os.Exit(1)
	}
}

func execute(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("expected version, run, validate, status or collectors list")
	}
	encode := func(value any) error { return json.NewEncoder(stdout).Encode(value) }
	switch args[0] {
	case "help", "-h", "--help":
		_, err := fmt.Fprintln(stdout, "Aether Atlas NOC Agent (foundation)\nCommands: version | collectors list | validate --config FILE | run --config FILE --state-dir DIRECTORY | status --state-dir DIRECTORY\nConfiguration parsing is not operational validation. Enrollment, remote configuration and upgrades are not implemented by this command.")
		return err
	case "version":
		if len(args) != 1 {
			return errors.New("version takes no arguments")
		}
		provenance := "unverified imported snapshot"
		if upstreamCommit != "unknown" {
			provenance = "declared pinned upstream commit; verify against source comparison evidence"
		}
		return encode(map[string]string{"product": "Aether Atlas NOC Agent", "version": version, "upstream_source_marker": upstreamVersion, "runtime_telegraf_version": internal.Version, "upstream_commit": upstreamCommit, "upstream_provenance": provenance, "go_version": runtime.Version()})
	case "collectors":
		if len(args) != 2 || args[1] != "list" {
			return errors.New("expected collectors list")
		}
		return encode(map[string][]string{"inputs": names(inputs.Inputs), "outputs": names(outputs.Outputs), "processors": names(processors.Processors), "aggregators": names(aggregators.Aggregators), "secretstores": names(secretstores.SecretStores)})
	case "run", "validate", "status":
	default:
		return errors.New("unknown command")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	var configPath, statePath string
	if args[0] != "status" {
		flags.StringVar(&configPath, "config", "", "explicit local Telegraf TOML configuration")
	}
	if args[0] != "validate" {
		flags.StringVar(&statePath, "state-dir", "", "private installation state directory")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if args[0] == "status" {
		store, err := state.Open(statePath, false)
		if err != nil {
			return err
		}
		defer store.Close()
		var health supervisor.Health
		if err = store.ReadHealth(&health); err != nil {
			return err
		}
		producer, err := store.ReadProducer()
		if err != nil || health.SchemaVersion != 1 || health.ProducerID != producer.ProducerID || health.UpdatedAt.IsZero() {
			return errors.New("local health and producer evidence do not match")
		}
		held, err := store.LeaseHeld()
		if err != nil {
			return err
		}
		return encode(struct {
			Health        supervisor.Health `json:"retained_health"`
			LeaseHeld     bool              `json:"runtime_lease_held"`
			SnapshotFresh bool              `json:"snapshot_fresh"`
		}{health, held, time.Since(health.UpdatedAt) >= 0 && time.Since(health.UpdatedAt) <= 15*time.Second})
	}
	data, err := aetherruntime.ReadConfig(configPath)
	if err != nil {
		return err
	}
	if err = aetherruntime.Validate(data); err != nil {
		return err
	}
	if args[0] == "validate" {
		return encode(map[string]string{"configuration": "parsed", "operational_validation": "not_run"})
	}
	store, err := state.Open(statePath, true)
	if err != nil {
		return err
	}
	defer store.Close()
	s := supervisor.Supervisor{Store: store, Version: version, Factory: func() (supervisor.Runtime, error) { return aetherruntime.New(data) }}
	return s.Run(ctx)
}

func names[T any](registry map[string]T) []string {
	result := make([]string, 0, len(registry))
	for name := range registry {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}
