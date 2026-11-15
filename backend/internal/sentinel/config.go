// Package sentinel implements native, bounded endpoint collection. It does not
// confer identity or operational authority; enrollment is a separate boundary.
package sentinel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/sentinelrecords"
)

const MaxConfigBytes = 64 << 10

type Duration time.Duration

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return errors.New("sentinel_duration_requires_unit")
	}
	value, err := time.ParseDuration(n.Value)
	if err != nil {
		return errors.New("sentinel_duration_invalid")
	}
	*d = Duration(value)
	return nil
}

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d Duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

type Config struct {
	SchemaVersion      int                      `yaml:"schema_version" json:"schema_version"`
	Revision           uint64                   `yaml:"revision" json:"revision"`
	System             SystemConfig             `yaml:"system" json:"system"`
	Processes          *ProcessConfig           `yaml:"processes,omitempty" json:"processes,omitempty"`
	Services           *ServiceConfig           `yaml:"services,omitempty" json:"services,omitempty"`
	Probes             *ProbeConfig             `yaml:"probes,omitempty" json:"probes,omitempty"`
	Logs               *LogsConfig              `yaml:"logs,omitempty" json:"logs,omitempty"`
	SoftwareInventory  *SoftwareInventoryConfig `yaml:"software_inventory,omitempty" json:"software_inventory,omitempty"`
	FileIntegrity      *FileIntegrityConfig     `yaml:"file_integrity,omitempty" json:"file_integrity,omitempty"`
	FileIntegrityPaths []string                 `yaml:"file_integrity_paths,omitempty" json:"-"`
	LogQueue           *QueueConfig             `yaml:"log_queue,omitempty" json:"-"`
	RecordsQueue       *QueueConfig             `yaml:"records_queue,omitempty" json:"-"`
	ControlPlane       *ControlPlaneConfig      `yaml:"control_plane,omitempty" json:"-"`
	Queue              *QueueConfig             `yaml:"queue,omitempty" json:"-"`
}

// Trust and storage are endpoint-owned. Managed revisions/hash cover only
// SchemaVersion, Revision, System and present optional collectors, never
// endpoints, CAs, keys or directories. Absent collectors retain legacy hashes.
type ControlPlaneConfig struct {
	Authentication    string   `yaml:"authentication,omitempty"`
	TokenFile         string   `yaml:"token_file,omitempty"`
	Origin            string   `yaml:"origin"`
	AllowedHosts      []string `yaml:"allowed_hosts"`
	WorkspaceID       string   `yaml:"workspace_id"`
	ServerCAFile      string   `yaml:"server_ca_file"`
	IdentityDirectory string   `yaml:"identity_directory"`
	RequestTimeout    Duration `yaml:"request_timeout"`
	MaxBytesPerSecond int64    `yaml:"max_bytes_per_second"`
}
type QueueConfig struct {
	Directory    string `yaml:"directory"`
	MaxBytes     int64  `yaml:"max_bytes"`
	MaxEvents    int    `yaml:"max_events"`
	ReserveBytes int64  `yaml:"reserve_bytes"`
}

type SystemConfig struct {
	Enabled         bool     `yaml:"enabled" json:"enabled"`
	Interval        Duration `yaml:"interval" json:"interval"`
	Timeout         Duration `yaml:"timeout" json:"timeout"`
	ProcRoot        string   `yaml:"proc_root" json:"proc_root"`
	SysRoot         string   `yaml:"sys_root" json:"sys_root"`
	MaxReadBytes    int      `yaml:"max_read_bytes" json:"max_read_bytes"`
	MaxCPUs         int      `yaml:"max_cpus" json:"max_cpus"`
	MaxDevices      int      `yaml:"max_devices" json:"max_devices"`
	MaxInterfaces   int      `yaml:"max_interfaces" json:"max_interfaces"`
	MaxMeasurements int      `yaml:"max_measurements" json:"max_measurements"`
	Filesystems     []string `yaml:"filesystems" json:"filesystems"`
}

func DefaultConfig() Config {
	return Config{System: SystemConfig{
		Interval: Duration(10 * time.Second), Timeout: Duration(5 * time.Second),
		ProcRoot: "/proc", SysRoot: "/sys", MaxReadBytes: 1 << 20,
		MaxCPUs: 128, MaxDevices: 128, MaxInterfaces: 128, MaxMeasurements: 4096,
		Filesystems: []string{"/"},
	}}
}

// ParseConfig supports one bounded YAML document. Anchors, aliases, merge keys,
// custom tags, duplicate keys and implicit scalar coercion are rejected.
func ParseConfig(raw []byte) (Config, string, error) {
	var empty Config
	if len(raw) == 0 || len(raw) > MaxConfigBytes {
		return empty, "", errors.New("sentinel_config_byte_limit")
	}
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&document); err != nil {
		return empty, "", errors.New("sentinel_config_yaml_invalid")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return empty, "", errors.New("sentinel_config_mapping_required")
	}
	if err := validateYAML(&document, 0); err != nil {
		return empty, "", err
	}
	if err := validateConfigTypes(document.Content[0], ""); err != nil {
		return empty, "", err
	}
	if decoder.Decode(&yaml.Node{}) != io.EOF {
		return empty, "", errors.New("sentinel_config_single_document_required")
	}
	cfg := DefaultConfig()
	for i := 0; i < len(document.Content[0].Content); i += 2 {
		switch document.Content[0].Content[i].Value {
		case "file_integrity":
			v := DefaultFileIntegrityConfig()
			cfg.FileIntegrity = &v
		case "software_inventory":
			v := DefaultSoftwareInventoryConfig()
			cfg.SoftwareInventory = &v
		case "logs":
			v := DefaultLogsConfig()
			cfg.Logs = &v
		case "processes":
			v := DefaultProcessConfig()
			cfg.Processes = &v
		case "services":
			v := DefaultServiceConfig()
			cfg.Services = &v
		case "probes":
			v := DefaultProbeConfig()
			cfg.Probes = &v
		}
	}
	decoder = yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return empty, "", errors.New("sentinel_config_field_or_type_invalid")
	}
	if cfg.Probes != nil {
		cfg.Probes.normalize()
	}
	if cfg.Logs != nil {
		for index := range cfg.Logs.Journals {
			input := &cfg.Logs.Journals[index]
			// New user-only profiles must retain the same effective JSON hash
			// when YAML emits an empty system-unit list. Preserve old profiles.
			if len(input.UserUnits) > 0 && input.Units == nil {
				input.Units = []string{}
			}
		}
	}
	if err := cfg.Validate(); err != nil {
		return empty, "", err
	}
	canonical, err := json.Marshal(cfg)
	if err != nil {
		return empty, "", errors.New("sentinel_config_canonicalization_failed")
	}
	digest := sha256.Sum256(canonical)
	return cfg, hex.EncodeToString(digest[:]), nil
}

func validateYAML(n *yaml.Node, depth int) error {
	if depth > 8 || n.Alias != nil || n.Kind == yaml.AliasNode || n.Anchor != "" {
		return errors.New("sentinel_config_yaml_structure_rejected")
	}
	switch n.Tag {
	case "", "!!map", "!!seq", "!!str", "!!int", "!!bool":
	default:
		return errors.New("sentinel_config_yaml_tag_rejected")
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Value == "<<" || seen[key.Value] {
				return errors.New("sentinel_config_duplicate_or_invalid_key")
			}
			seen[key.Value] = true
		}
	}
	for _, child := range n.Content {
		if err := validateYAML(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func validateConfigTypes(n *yaml.Node, prefix string) error {
	if n.Kind != yaml.MappingNode {
		return errors.New("sentinel_config_mapping_required")
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, value := prefix+n.Content[i].Value, n.Content[i+1]
		switch key {
		case "control_plane.authentication", "control_plane.token_file":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				return errors.New("sentinel_config_string_type_invalid")
			}
		case "schema_version", "revision", "system.max_read_bytes", "system.max_cpus", "system.max_devices", "system.max_interfaces", "system.max_measurements", "queue.max_bytes", "queue.max_events", "queue.reserve_bytes", "log_queue.max_bytes", "log_queue.max_events", "log_queue.reserve_bytes", "records_queue.max_bytes", "records_queue.max_events", "records_queue.reserve_bytes", "control_plane.max_bytes_per_second", "processes.max_read_bytes", "processes.max_enumerated", "processes.max_processes", "processes.max_measurements", "services.max_read_bytes", "services.max_units", "services.max_measurements", "software_inventory.max_source_bytes", "software_inventory.max_packages", "file_integrity.max_file_bytes", "file_integrity.max_total_bytes":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!int" || !allDigits(value.Value) || len(value.Value) > 1 && value.Value[0] == '0' {
				return errors.New("sentinel_config_integer_type_invalid")
			}
		case "system.enabled", "processes.enabled", "processes.all", "processes.include_command_line", "services.enabled", "software_inventory.enabled", "file_integrity.enabled":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!bool" || value.Value != "true" && value.Value != "false" {
				return errors.New("sentinel_config_boolean_type_invalid")
			}
		case "system.interval", "system.timeout", "system.proc_root", "system.sys_root", "queue.directory", "log_queue.directory", "records_queue.directory", "control_plane.origin", "control_plane.workspace_id", "control_plane.server_ca_file", "control_plane.identity_directory", "control_plane.request_timeout", "processes.interval", "processes.timeout", "processes.proc_root", "services.interval", "services.timeout", "software_inventory.manager", "software_inventory.interval", "software_inventory.timeout", "file_integrity.hash_algorithm", "file_integrity.interval", "file_integrity.timeout", "file_integrity.files.id", "file_integrity.files.path":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				return errors.New("sentinel_config_string_type_invalid")
			}
		case "system":
			if err := validateConfigTypes(value, "system."); err != nil {
				return err
			}
		case "logs":
			if err := validateLogsYAML(value); err != nil {
				return err
			}
		case "probes":
			if err := validateProbeYAML(value, false); err != nil {
				return err
			}
		case "queue", "log_queue", "records_queue", "control_plane", "processes", "services", "software_inventory", "file_integrity":
			if err := validateConfigTypes(value, key+"."); err != nil {
				return err
			}
		case "system.filesystems", "control_plane.allowed_hosts", "processes.names", "services.units", "file_integrity_paths":
			if value.Kind != yaml.SequenceNode {
				return errors.New("sentinel_config_filesystem_sequence_required")
			}
			for _, path := range value.Content {
				if path.Kind != yaml.ScalarNode || path.Tag != "!!str" {
					return errors.New("sentinel_config_filesystem_path_invalid")
				}
			}
		case "file_integrity.files":
			if value.Kind != yaml.SequenceNode {
				return errors.New("sentinel_config_file_integrity_files_required")
			}
			for _, file := range value.Content {
				if err := validateConfigTypes(file, "file_integrity.files."); err != nil {
					return err
				}
			}
		case "processes.pids", "processes.uids":
			if value.Kind != yaml.SequenceNode {
				return errors.New("sentinel_config_scope_sequence_required")
			}
			for _, v := range value.Content {
				if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || !allDigits(v.Value) || len(v.Value) > 1 && v.Value[0] == '0' {
					return errors.New("sentinel_config_scope_integer_invalid")
				}
			}
		}
	}
	return nil
}

func (c Config) Validate() error {
	if c.SchemaVersion != 1 || c.Revision == 0 {
		return errors.New("sentinel_config_version_invalid")
	}
	s := c.System
	if time.Duration(s.Interval) < time.Second || time.Duration(s.Interval) > time.Hour || time.Duration(s.Timeout) < 100*time.Millisecond || time.Duration(s.Timeout) > time.Duration(s.Interval) {
		return errors.New("sentinel_config_schedule_invalid")
	}
	if s.MaxReadBytes < 4096 || s.MaxReadBytes > 4<<20 || s.MaxCPUs < 1 || s.MaxCPUs > 1024 || s.MaxDevices < 1 || s.MaxDevices > 1024 || s.MaxInterfaces < 1 || s.MaxInterfaces > 1024 || s.MaxMeasurements < 32 || s.MaxMeasurements > 32768 {
		return errors.New("sentinel_config_collection_limit_invalid")
	}
	for _, path := range []string{s.ProcRoot, s.SysRoot} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n") {
			return errors.New("sentinel_config_root_invalid")
		}
	}
	if len(s.Filesystems) > 32 {
		return errors.New("sentinel_config_filesystem_limit_invalid")
	}
	seen := map[string]bool{}
	for _, path := range s.Filesystems {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n") || seen[path] {
			return errors.New("sentinel_config_filesystem_path_invalid")
		}
		seen[path] = true
	}
	if (c.ControlPlane == nil) != (c.Queue == nil) {
		return errors.New("sentinel_transport_and_queue_required_together")
	}
	if c.Processes != nil {
		if err := c.Processes.Validate(); err != nil {
			return err
		}
	}
	if c.Services != nil {
		if err := c.Services.Validate(); err != nil {
			return err
		}
	}
	if c.Probes != nil {
		if err := c.Probes.Validate(); err != nil {
			return err
		}
	}
	if c.Logs != nil {
		if err := c.Logs.Validate(); err != nil {
			return err
		}
	}
	if c.SoftwareInventory != nil {
		if err := c.SoftwareInventory.Validate(); err != nil {
			return err
		}
	}
	if c.FileIntegrity != nil {
		if err := c.FileIntegrity.Validate(); err != nil {
			return err
		}
	}
	if len(c.FileIntegrityPaths) > sentinelrecords.MaxFileIntegrityFiles {
		return errors.New("sentinel_file_integrity_local_path_limit")
	}
	localPaths := map[string]bool{}
	for _, path := range c.FileIntegrityPaths {
		if !sentinelrecords.ValidFileIntegrityPath(path) || localPaths[path] {
			return errors.New("sentinel_file_integrity_local_path_invalid")
		}
		localPaths[path] = true
	}
	if c.LogQueue != nil {
		q := c.LogQueue
		if c.ControlPlane == nil || !safeAbsolute(q.Directory) || pathsOverlap(q.Directory, c.ControlPlane.IdentityDirectory) || pathsOverlap(q.Directory, c.Queue.Directory) || q.MaxBytes < 8<<20 || q.MaxBytes > 16<<30 || q.MaxEvents < 1 || q.MaxEvents > 100000 || q.ReserveBytes < 1<<20 || q.ReserveBytes > 1<<40 {
			return errors.New("sentinel_log_queue_configuration_invalid")
		}
	}
	if c.RecordsQueue != nil {
		q := c.RecordsQueue
		if c.ControlPlane == nil || !safeAbsolute(q.Directory) || pathsOverlap(q.Directory, c.ControlPlane.IdentityDirectory) || pathsOverlap(q.Directory, c.Queue.Directory) || c.LogQueue != nil && pathsOverlap(q.Directory, c.LogQueue.Directory) || q.MaxBytes < 8<<20 || q.MaxBytes > 16<<30 || q.MaxEvents < 1 || q.MaxEvents > 100000 || q.ReserveBytes < 1<<20 || q.ReserveBytes > 1<<40 {
			return errors.New("sentinel_records_queue_configuration_invalid")
		}
	}
	if c.ControlPlane != nil {
		if err := c.ControlPlane.Validate(); err != nil {
			return err
		}
		q := c.Queue
		if !safeAbsolute(q.Directory) || q.Directory == c.ControlPlane.IdentityDirectory || q.MaxBytes < 8<<20 || q.MaxBytes > 16<<30 || q.MaxEvents < 1 || q.MaxEvents > 100000 || q.ReserveBytes < 1<<20 || q.ReserveBytes > 1<<40 {
			return errors.New("sentinel_queue_configuration_invalid")
		}
		if s.MaxMeasurements > MaxSampleMeasurements {
			return errors.New("sentinel_transport_measurement_limit")
		}
	}
	return nil
}

// ParseManagedConfig rejects local security settings even when valid locally.
func ParseManagedConfig(raw []byte) (Config, string, error) {
	c, hash, err := ParseConfig(raw)
	if err == nil && (c.ControlPlane != nil || c.Queue != nil || c.LogQueue != nil || c.RecordsQueue != nil || c.FileIntegrityPaths != nil) {
		err = errors.New("sentinel_managed_security_configuration_forbidden")
	}
	return c, hash, err
}

// LoadConfig refuses symlinks, special files and mutable configuration while
// reading. Parent directories and the endpoint administrator remain trusted.
func LoadConfig(path string) (Config, string, error) {
	var empty Config
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return empty, "", errors.New("sentinel_config_file_unavailable")
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Mode().Perm()&0022 != 0 || before.Size() > MaxConfigBytes {
		return empty, "", errors.New("sentinel_config_file_unsafe")
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
	if err != nil {
		return empty, "", errors.New("sentinel_config_file_unreadable")
	}
	after, err := f.Stat()
	if err != nil || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || len(raw) != int(before.Size()) {
		return empty, "", errors.New("sentinel_config_file_changed")
	}
	cfg, hash, err := ParseConfig(raw)
	if err != nil {
		return empty, "", fmt.Errorf("sentinel_configuration_invalid: %w", err)
	}
	return cfg, hash, nil
}

func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
