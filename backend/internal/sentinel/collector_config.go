package sentinel

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type ProcessConfig struct {
	Enabled            bool     `yaml:"enabled" json:"enabled"`
	Interval           Duration `yaml:"interval" json:"interval"`
	Timeout            Duration `yaml:"timeout" json:"timeout"`
	ProcRoot           string   `yaml:"proc_root" json:"proc_root"`
	All                bool     `yaml:"all" json:"all"`
	Names              []string `yaml:"names" json:"names"`
	PIDs               []uint32 `yaml:"pids" json:"pids"`
	UIDs               []uint32 `yaml:"uids" json:"uids"`
	IncludeCommandLine bool     `yaml:"include_command_line" json:"include_command_line"`
	MaxReadBytes       int      `yaml:"max_read_bytes" json:"max_read_bytes"`
	MaxEnumerated      int      `yaml:"max_enumerated" json:"max_enumerated"`
	MaxProcesses       int      `yaml:"max_processes" json:"max_processes"`
	MaxMeasurements    int      `yaml:"max_measurements" json:"max_measurements"`
}
type ServiceConfig struct {
	Enabled         bool     `yaml:"enabled" json:"enabled"`
	Interval        Duration `yaml:"interval" json:"interval"`
	Timeout         Duration `yaml:"timeout" json:"timeout"`
	Units           []string `yaml:"units" json:"units"`
	MaxReadBytes    int      `yaml:"max_read_bytes" json:"max_read_bytes"`
	MaxUnits        int      `yaml:"max_units" json:"max_units"`
	MaxMeasurements int      `yaml:"max_measurements" json:"max_measurements"`
}

func DefaultProcessConfig() ProcessConfig {
	return ProcessConfig{Interval: Duration(10 * time.Second), Timeout: Duration(5 * time.Second), ProcRoot: "/proc", MaxReadBytes: 64 << 10, MaxEnumerated: 4096, MaxProcesses: 128, MaxMeasurements: 4096, Names: []string{}, PIDs: []uint32{}, UIDs: []uint32{}}
}
func DefaultServiceConfig() ServiceConfig {
	return ServiceConfig{Interval: Duration(10 * time.Second), Timeout: Duration(5 * time.Second), MaxReadBytes: 64 << 10, MaxUnits: 16, MaxMeasurements: 4096, Units: []string{}}
}
func validSchedule(interval, timeout Duration) bool {
	return time.Duration(interval) >= time.Second && time.Duration(interval) <= time.Hour && time.Duration(timeout) >= 100*time.Millisecond && timeout <= interval
}
func (c ProcessConfig) Validate() error {
	if !validSchedule(c.Interval, c.Timeout) || !safeAbsolute(c.ProcRoot) || c.MaxReadBytes < 4096 || c.MaxReadBytes > 256<<10 || c.MaxEnumerated < 1 || c.MaxEnumerated > 65536 || c.MaxProcesses < 1 || c.MaxProcesses > 512 || c.MaxProcesses > c.MaxEnumerated || c.MaxMeasurements < 8 || c.MaxMeasurements > MaxSampleMeasurements || len(c.Names) > 128 || len(c.PIDs) > 128 || len(c.UIDs) > 128 {
		return errors.New("sentinel_process_configuration_invalid")
	}
	if c.Enabled && !c.All && len(c.Names)+len(c.PIDs)+len(c.UIDs) == 0 {
		return errors.New("sentinel_process_scope_required")
	}
	seen := map[string]bool{}
	for _, name := range c.Names {
		if name == "" || len(name) > 128 || !utf8.ValidString(name) || strings.ContainsAny(name, "\x00\r\n") || seen[name] {
			return errors.New("sentinel_process_name_invalid")
		}
		seen[name] = true
	}
	ids := map[uint32]bool{}
	for _, pid := range c.PIDs {
		if pid == 0 || pid > 2147483647 || ids[pid] {
			return errors.New("sentinel_process_pid_invalid")
		}
		ids[pid] = true
	}
	ids = map[uint32]bool{}
	for _, uid := range c.UIDs {
		if ids[uid] {
			return errors.New("sentinel_process_uid_invalid")
		}
		ids[uid] = true
	}
	return nil
}

var serviceUnitName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:@-]{0,118}\.service$`)

func (c ServiceConfig) Validate() error {
	if !validSchedule(c.Interval, c.Timeout) || c.MaxReadBytes < 4096 || c.MaxReadBytes > 256<<10 || c.MaxUnits < 1 || c.MaxUnits > 16 || len(c.Units) > c.MaxUnits || c.MaxMeasurements < 8 || c.MaxMeasurements > MaxSampleMeasurements || c.Enabled && len(c.Units) == 0 {
		return errors.New("sentinel_service_configuration_invalid")
	}
	seen := map[string]bool{}
	for _, unit := range c.Units {
		if !serviceUnitName.MatchString(unit) || strings.Contains(unit, "..") || seen[unit] {
			return errors.New("sentinel_service_unit_invalid")
		}
		seen[unit] = true
	}
	return nil
}
