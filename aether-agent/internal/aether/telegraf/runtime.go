// Package telegraf adapts the existing runtime without implementing collectors.
package telegraf

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/influxdata/telegraf/agent"
	"github.com/influxdata/telegraf/config"
	"github.com/influxdata/telegraf/internal/aether/supervisor"
	"github.com/influxdata/telegraf/internal/aether/transport"
	"github.com/influxdata/telegraf/logger"
	"github.com/influxdata/telegraf/selfstat"
)

const MaxConfigBytes = 4 * 1024 * 1024

// ReadConfig reads one bounded local file once. Runtime and validation use the
// same immutable bytes, not two reads across a configuration replacement.
func ReadConfig(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("explicit local configuration file is required")
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errors.New("configuration must be a local regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open configuration file")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) || info.Size() > MaxConfigBytes {
		return nil, errors.New("configuration must be a regular file of at most 4MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
	if err != nil || len(data) > MaxConfigBytes {
		return nil, errors.New("cannot read configuration within budget")
	}
	return data, nil
}

func load(data []byte, testMode bool) (*config.Config, error) {
	if len(data) == 0 || len(data) > MaxConfigBytes {
		return nil, errors.New("configuration must contain 1 byte–4MiB")
	}
	cfg := config.NewConfig()
	cfg.TestMode = testMode
	if err := cfg.LoadConfigData(data, ""); err != nil {
		// TOML/plugin errors can echo credential-bearing values; never print them.
		return nil, errors.New("Telegraf configuration parsing failed (values withheld)")
	}
	if err := cfg.LoadAll(); err != nil {
		return nil, errors.New("Telegraf configuration linking failed (values withheld)")
	}
	if len(cfg.Inputs) == 0 || len(cfg.Outputs) == 0 {
		return nil, errors.New("at least one registered input and output are required")
	}
	if len(cfg.Inputs)+len(cfg.Outputs)+len(cfg.Processors)+len(cfg.Aggregators) > 512 {
		return nil, errors.New("configuration exceeds the 512-plugin foundation budget")
	}
	if cfg.Agent.Interval <= 0 || cfg.Agent.FlushInterval <= 0 {
		return nil, errors.New("collection and flush intervals must be positive")
	}
	for _, output := range cfg.Outputs {
		if validator, ok := output.Output.(interface{ ValidateConfiguration() error }); ok {
			if err := validator.ValidateConfiguration(); err != nil {
				return nil, err
			}
		}
	}
	return cfg, nil
}

// Validate parses/links plugins without Init/Connect/Gather or live output WAL.
func Validate(data []byte) error {
	_, err := load(data, true)
	return err
}

type Runtime struct {
	agent        *agent.Agent
	cfg          *config.Config
	inputTiming  []*observedTiming
	outputTiming []*observedTiming
}

// observedTiming forwards every native statistic operation unchanged. Its
// independent last-observation cache never consumes Telegraf's averaging window.
// In particular, timingStat.Get resets that window and is not a safe peek.
type observedTiming struct {
	selfstat.Stat
	latest   atomic.Int64
	observed atomic.Bool
}

func (s *observedTiming) Incr(value int64) {
	s.Stat.Incr(value)
	s.latest.Store(value)
	s.observed.Store(true)
}

func (s *observedTiming) Set(value int64) {
	s.Stat.Set(value)
	s.latest.Store(value)
	s.observed.Store(true)
}

func (s *observedTiming) peek() *int64 {
	if !s.observed.Load() {
		return nil
	}
	value := s.latest.Load()
	return &value
}

// New must run under the installation lease: real output loading opens WALs.
func New(data []byte) (*Runtime, error) {
	cfg, err := load(data, false)
	if err != nil {
		return nil, err
	}
	r := &Runtime{agent: agent.NewAgent(cfg), cfg: cfg}
	for _, input := range cfg.Inputs {
		timing := &observedTiming{Stat: input.GatherTime}
		input.GatherTime = timing
		r.inputTiming = append(r.inputTiming, timing)
	}
	for _, output := range cfg.Outputs {
		timing := &observedTiming{Stat: output.WriteTime}
		output.WriteTime = timing
		r.outputTiming = append(r.outputTiming, timing)
		// The native disk constructor does not seed its atomic size gauge from
		// recovered WAL. Read length here, before any runtime/close concurrency.
		tags := map[string]string{"_id": output.Config.ID, "output": output.Config.Name}
		if output.Config.Alias != "" {
			tags["alias"] = output.Config.Alias
		}
		selfstat.Register("write", "buffer_size", tags).Set(int64(output.BufferLength()))
	}
	return r, nil
}

func (r *Runtime) Run(ctx context.Context) error {
	a := r.cfg.Agent
	if err := logger.SetupLogging(&logger.Config{Debug: a.Debug, Quiet: a.Quiet, LogTarget: a.LogTarget, LogFormat: a.LogFormat, Logfile: a.Logfile, StructuredLogMessageKey: a.StructuredLogMessageKey, LogWithTimezone: a.LogWithTimezone, RotationInterval: time.Duration(a.LogfileRotationInterval), RotationMaxSize: int64(a.LogfileRotationMaxSize), RotationMaxArchives: a.LogfileRotationMaxArchives}); err != nil {
		return errors.New("cannot initialize configured runtime logging")
	}
	return r.agent.Run(ctx)
}

func (r *Runtime) Stats() supervisor.Stats {
	result := supervisor.Stats{Inputs: make([]supervisor.Collector, 0, len(r.cfg.Inputs)), Outputs: make([]supervisor.Collector, 0, len(r.cfg.Outputs))}
	for index, input := range r.cfg.Inputs {
		result.Inputs = append(result.Inputs, supervisor.Collector{Plugin: input.Config.Name, ID: input.Config.ID, Metrics: input.MetricsGathered.Get(), Errors: input.GatherErrors.Get(), Timeouts: input.GatherTimeouts.Get(), DurationNS: r.inputTiming[index].peek(), StartupErrors: input.StartupErrors.Get()})
	}
	for index, output := range r.cfg.Outputs {
		tags := map[string]string{"_id": output.Config.ID, "output": output.Config.Name}
		if output.Config.Alias != "" {
			tags["alias"] = output.Config.Alias
		}
		item := supervisor.Collector{Plugin: output.Config.Name, ID: output.Config.ID, Metrics: selfstat.Register("write", "metrics_written", tags).Get(), QueuedMetrics: selfstat.Register("write", "buffer_size", tags).Get(), DroppedMetrics: selfstat.Register("write", "metrics_dropped", tags).Get(), Errors: output.WriteErrors.Get(), DurationNS: r.outputTiming[index].peek(), StartupErrors: output.StartupErrors.Get()}
		if observed, ok := output.Output.(interface{ DeliveryStatus() transport.Report }); ok {
			report := observed.DeliveryStatus()
			item.LastAcknowledgedAt, item.BackoffUntil = report.LastAcknowledgedAt, report.NextAttemptAt
			item.WireAttempts, item.LastHTTPStatus, item.DeliveryOutcome, item.ExportLatencyNS = report.AttemptedBatches, report.HTTPStatus, report.Outcome, report.LatencyNS
		}
		result.Outputs = append(result.Outputs, item)
	}
	return result
}
