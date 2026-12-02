// Package supervisor owns one Telegraf runtime; it does not schedule collection.
package supervisor

import (
	"context"
	"errors"
	"os"
	"runtime"
	"time"

	"github.com/influxdata/telegraf/internal/aether/state"
)

type Collector struct {
	Plugin             string     `json:"plugin"`
	ID                 string     `json:"id"`
	Metrics            int64      `json:"metrics"`
	Errors             int64      `json:"errors"`
	Timeouts           int64      `json:"timeouts"`
	DurationNS         *int64     `json:"duration_ns"`
	StartupErrors      int64      `json:"startup_errors"`
	QueuedMetrics      int64      `json:"queued_metrics"`
	DroppedMetrics     int64      `json:"dropped_metrics"`
	LastAcknowledgedAt *time.Time `json:"last_acknowledged_at,omitempty"`
	BackoffUntil       *time.Time `json:"backoff_until,omitempty"`
	WireAttempts       uint64     `json:"wire_attempts"`
	LastHTTPStatus     int        `json:"last_http_status"`
	DeliveryOutcome    string     `json:"delivery_outcome,omitempty"`
	ExportLatencyNS    int64      `json:"export_latency_ns"`
}

type Stats struct {
	Inputs  []Collector `json:"inputs"`
	Outputs []Collector `json:"outputs"`
}

type Runtime interface {
	Run(context.Context) error
	Stats() Stats
}

type Health struct {
	SchemaVersion        int        `json:"schema_version"`
	ProducerID           string     `json:"producer_id"`
	Version              string     `json:"version"`
	OperatingSystem      string     `json:"operating_system"`
	Architecture         string     `json:"architecture"`
	State                string     `json:"state"`
	Readiness            string     `json:"readiness"`
	Enrollment           string     `json:"enrollment"`
	StartedAt            time.Time  `json:"started_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	StoppedAt            *time.Time `json:"stopped_at,omitempty"`
	LastSuccessfulExport *time.Time `json:"last_successful_export"`
	HeapAllocBytes       uint64     `json:"heap_alloc_bytes"`
	Stats                Stats      `json:"stats"`
}

type Supervisor struct {
	Store    *state.Store
	Factory  func() (Runtime, error)
	Version  string
	Interval time.Duration
}

func (s *Supervisor) Run(ctx context.Context) error {
	if s.Store == nil || s.Factory == nil {
		return errors.New("state and runtime factory are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	lease, err := s.Store.Acquire()
	if err != nil {
		return err
	}
	defer lease.Close()
	producer, err := s.Store.Producer()
	if err != nil {
		return err
	}
	health := Health{SchemaVersion: 1, ProducerID: producer.ProducerID, Version: s.Version, OperatingSystem: runtime.GOOS, Architecture: runtime.GOARCH, State: "starting", Readiness: "unknown", Enrollment: "not_enrolled", StartedAt: time.Now().UTC()}
	var previous Health
	if err = s.Store.ReadHealth(&previous); err == nil {
		if previous.SchemaVersion != health.SchemaVersion || previous.ProducerID != producer.ProducerID {
			return errors.New("retained health identity does not match this producer")
		}
		if previous.LastSuccessfulExport != nil {
			acknowledged := *previous.LastSuccessfulExport
			health.LastSuccessfulExport = &acknowledged
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("retained health evidence is invalid; preserve it for reviewed recovery")
	}
	var runner Runtime
	publish := func(status string) error {
		health.State, health.UpdatedAt = status, time.Now().UTC()
		if status == "stopped" || status == "failed" {
			health.StoppedAt = &health.UpdatedAt
		}
		if runner != nil {
			health.Stats = runner.Stats()
			for _, output := range health.Stats.Outputs {
				if output.LastAcknowledgedAt != nil && (health.LastSuccessfulExport == nil || output.LastAcknowledgedAt.After(*health.LastSuccessfulExport)) {
					at := *output.LastAcknowledgedAt
					health.LastSuccessfulExport = &at
				}
			}
		}
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		health.HeapAllocBytes = mem.HeapAlloc
		return s.Store.WriteHealth(health)
	}
	if err = publish("starting"); err != nil {
		return err
	}
	candidate, err := s.Factory()
	if err != nil {
		return errors.Join(err, publish("failed"))
	}
	runner = candidate
	if runner == nil {
		return errors.Join(errors.New("runtime factory returned no runtime"), publish("failed"))
	}
	interval := s.Interval
	if interval == 0 {
		interval = 5 * time.Second
	}
	if interval < 10*time.Millisecond || interval > time.Minute {
		return errors.Join(errors.New("health interval must be 10ms–1m"), publish("failed"))
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runner.Run(runCtx) }()
	// Running is process lifecycle only: readiness/export/central authority remain unknown.
	var persistenceErr error
	if err = publish("running"); err != nil {
		persistenceErr = err
		cancel()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	ticks := ticker.C
	if persistenceErr != nil {
		ticks = nil
	}
	cancelled := ctx.Done()
	for {
		select {
		case err = <-done:
			status := "stopped"
			if err == nil && runCtx.Err() == nil {
				err = errors.New("runtime exited without a shutdown request")
			}
			if err != nil && !(errors.Is(err, context.Canceled) && runCtx.Err() != nil) {
				status = "failed"
			} else {
				err = nil
			}
			if persistenceErr != nil {
				status = "failed"
			}
			return errors.Join(err, persistenceErr, publish(status))
		case <-cancelled:
			cancelled = nil
			if e := publish("stopping"); e != nil {
				persistenceErr = errors.Join(persistenceErr, e)
			}
		case <-ticks:
			if e := publish(health.State); e != nil {
				if persistenceErr == nil {
					persistenceErr = e
				}
				ticks = nil
				cancel()
			}
		}
	}
}
