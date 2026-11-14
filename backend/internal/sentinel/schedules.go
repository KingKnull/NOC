package sentinel

import (
	"errors"
	"time"
)

// BuildSchedules is shared by local observation and enrolled operation, so an
// enabled collector always has an actual sampling/publication integration.
func BuildSchedules(cfg Config) ([]Schedule, func() error, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	var schedules []Schedule
	closeAll := func() error {
		var result error
		for _, s := range schedules {
			result = errors.Join(result, s.Collector.Close())
		}
		return result
	}
	add := func(c Collector, interval, timeout Duration) {
		schedules = append(schedules, Schedule{Collector: c, Interval: time.Duration(interval), Timeout: time.Duration(timeout)})
	}
	if cfg.System.Enabled {
		c, err := NewSystemCollector(cfg.System)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		add(c, cfg.System.Interval, cfg.System.Timeout)
	}
	if cfg.Processes != nil && cfg.Processes.Enabled {
		c, err := NewProcessCollector(*cfg.Processes)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		add(c, cfg.Processes.Interval, cfg.Processes.Timeout)
	}
	if cfg.Services != nil && cfg.Services.Enabled {
		c, err := NewServiceCollector(*cfg.Services)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		add(c, cfg.Services.Interval, cfg.Services.Timeout)
	}
	if cfg.Probes != nil && cfg.Probes.Enabled {
		c, err := NewProbeCollector(*cfg.Probes)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		add(c, cfg.Probes.Interval, cfg.Probes.Timeout)
	}
	return schedules, closeAll, nil
}
