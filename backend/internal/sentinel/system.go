package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	uuid         = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	decimal      = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	deviceName   = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
	errMalformed = errors.New("malformed_source")
	errBudget    = errors.New("source_budget_exceeded")
)

type counterPrevious struct {
	value uint64
	at    time.Time
	boot  string
}

type SystemCollector struct {
	mu        sync.Mutex
	proc      *os.Root
	sys       *os.Root
	config    SystemConfig
	now       func() time.Time
	previous  map[string]counterPrevious
	cpuLayout string
	closed    bool
}

func NewSystemCollector(config SystemConfig) (*SystemCollector, error) {
	c := Config{SchemaVersion: 1, Revision: 1, System: config}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	proc, err := os.OpenRoot(config.ProcRoot)
	if err != nil {
		return nil, errors.New("sentinel_proc_root_unavailable")
	}
	// Sysfs absence is a reported source capability, not failed registration.
	sys, _ := os.OpenRoot(config.SysRoot)
	return &SystemCollector{proc: proc, sys: sys, config: config, now: time.Now, previous: map[string]counterPrevious{}}, nil
}

func (*SystemCollector) Name() string { return "system" }

func (c *SystemCollector) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	c.previous = nil
	c.cpuLayout = ""
	err := c.proc.Close()
	if c.sys != nil {
		return errors.Join(err, c.sys.Close())
	}
	return err
}

// A canceled or unconfirmed observation cannot supply the next published basis.
func (c *SystemCollector) resetCollectionBaselines() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.previous = map[string]counterPrevious{}
	c.cpuLayout = ""
}

func readSource(ctx context.Context, root *os.Root, path string, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, os.ErrNotExist
	}
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("source_not_regular")
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errBudget
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return raw, nil
}

func sourceCode(err error) string {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "collection_canceled"
	case errors.Is(err, errBudget):
		return "budget_exceeded"
	case errors.Is(err, errMalformed):
		return "malformed"
	case errors.Is(err, errUnsupportedFilesystem):
		return "unsupported_filesystem"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, os.ErrNotExist):
		return "unavailable"
	default:
		return "unreadable"
	}
}

func (c *SystemCollector) Collect(ctx context.Context) (Collection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return Collection{}, errors.New("sentinel_collector_closed")
	}
	completed := false
	defer func() {
		if !completed {
			c.previous = map[string]counterPrevious{}
			c.cpuLayout = ""
		}
	}()
	if err := ctx.Err(); err != nil {
		return Collection{}, err
	}
	collectedAt := c.now()
	result := Collection{ObservedAt: collectedAt.UTC(), Measurements: []Measurement{}, Capabilities: []Capability{}}
	boot, err := readSource(ctx, c.proc, "sys/kernel/random/boot_id", 128)
	if err == nil && !uuid.MatchString(strings.TrimSpace(string(boot))) {
		err = errMalformed
	}
	if err != nil {
		result.Capabilities = append(result.Capabilities, Capability{Source: "boot_identity", State: "unavailable", Code: sourceCode(err)})
	} else {
		result.BootID = strings.TrimSpace(string(boot))
		result.Capabilities = append(result.Capabilities, Capability{Source: "boot_identity", State: "available"})
	}
	sources := []struct {
		name, path string
		parse      func([]byte) ([]Measurement, error)
	}{
		{"cpu_process", "stat", c.parseStat},
		{"memory", "meminfo", parseMemory},
		{"load", "loadavg", parseLoad},
		{"uptime", "uptime", parseUptime},
		{"disk_io", "diskstats", c.parseDisk},
		{"network", "net/dev", c.parseNetwork},
	}
	if len(c.config.Filesystems) > 0 {
		sources = append(sources, struct {
			name, path string
			parse      func([]byte) ([]Measurement, error)
		}{"filesystem", "self/mountinfo", func(raw []byte) ([]Measurement, error) { return c.parseFilesystems(ctx, raw) }})
	} else {
		result.Capabilities = append(result.Capabilities, Capability{Source: "filesystem", State: "disabled", Code: "not_configured"})
	}
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return Collection{}, err
		}
		raw, err := readSource(ctx, c.proc, source.path, c.config.MaxReadBytes)
		var measurements []Measurement
		if err == nil {
			measurements, err = source.parse(raw)
		}
		if err == nil && source.name == "network" {
			err = c.networkIdentity(ctx, measurements)
		}
		if err == nil && len(result.Measurements)+len(measurements) > c.config.MaxMeasurements {
			err = errBudget
		}
		if err != nil {
			result.Capabilities = append(result.Capabilities, Capability{Source: source.name, State: "unavailable", Code: sourceCode(err)})
			continue
		}
		for i := range measurements {
			measurements[i].Source = source.name
		}
		result.Measurements = append(result.Measurements, measurements...)
		result.Capabilities = append(result.Capabilities, Capability{Source: source.name, State: "available"})
	}
	if err := ctx.Err(); err != nil {
		return Collection{}, err
	}
	current := map[string]counterPrevious{}
	for i := range result.Measurements {
		m := &result.Measurements[i]
		if m.Kind != "counter" {
			continue
		}
		key := seriesKey(*m)
		value, err := strconv.ParseUint(m.Value, 10, 64)
		if err != nil {
			return Collection{}, errors.New("sentinel_internal_counter_invalid")
		}
		m.CounterState = "baseline"
		if result.BootID == "" {
			m.CounterState = "boot_unknown"
			continue
		}
		if previous, ok := c.previous[key]; ok {
			switch {
			case previous.boot != result.BootID || value < previous.value:
				m.CounterState = "reset"
			case !result.ObservedAt.After(previous.at.UTC()):
				m.CounterState = "clock_unordered"
			default:
				m.CounterState = "continuous"
				m.Delta = strconv.FormatUint(value-previous.value, 10)
				m.IntervalNanoseconds = strconv.FormatInt(collectedAt.Sub(previous.at).Nanoseconds(), 10)
			}
		}
		current[key] = counterPrevious{value: value, at: collectedAt, boot: result.BootID}
	}
	// Sources omitted by failure/budget do not inherit an old rate baseline.
	c.addCPUUtilization(&result, collectedAt)
	c.previous = current
	completed = true
	return result, nil
}

func seriesKey(m Measurement) string {
	raw, _ := json.Marshal(struct {
		Source string
		Name   string
		Labels map[string]string
	}{m.Source, m.Name, m.Labels})
	return string(raw)
}

func integer(value string) (string, error) {
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return "", errMalformed
	}
	return strconv.FormatUint(n, 10), nil
}

func metric(name, kind, unit, value string, labels map[string]string) Measurement {
	return Measurement{Name: name, Kind: kind, Unit: unit, Value: value, Labels: labels}
}

func (c *SystemCollector) parseStat(raw []byte) ([]Measurement, error) {
	out := []Measurement{}
	seen := map[string]bool{}
	cores := 0
	modes := []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq", "steal", "guest", "guest_nice"}
	for _, line := range strings.Split(string(raw), "\n") {
		name, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		cpu := name == "cpu" || strings.HasPrefix(name, "cpu") && len(name) > 3 && allDigits(name[3:])
		known := name == "ctxt" || name == "processes" || name == "procs_running" || name == "procs_blocked" || name == "btime"
		if !cpu && !known {
			continue
		}
		fields := strings.Fields(line)
		if seen[fields[0]] {
			return nil, errMalformed
		}
		seen[fields[0]] = true
		if cpu {
			if len(fields) < 5 || len(fields) > 11 {
				return nil, errMalformed
			}
			label := "total"
			if name != "cpu" {
				label = name
				cores++
				if cores > c.config.MaxCPUs {
					return nil, errBudget
				}
			}
			for i, field := range fields[1:] {
				value, err := integer(field)
				if err != nil {
					return nil, err
				}
				out = append(out, metric("cpu.time", "counter", "ticks", value, map[string]string{"cpu": label, "mode": modes[i]}))
			}
			continue
		}
		if len(fields) != 2 {
			return nil, errMalformed
		}
		value, err := integer(fields[1])
		if err != nil {
			return nil, err
		}
		kind, unit := "counter", "count"
		if name == "procs_running" || name == "procs_blocked" {
			kind = "gauge"
		}
		if name == "btime" {
			kind = "gauge"
			unit = "unix_seconds"
		}
		out = append(out, metric("system."+name, kind, unit, value, nil))
	}
	if !seen["cpu"] || !seen["processes"] || !seen["procs_running"] || !seen["procs_blocked"] || !seen["btime"] {
		return nil, errMalformed
	}
	return out, nil
}

func allDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}

func parseMemory(raw []byte) ([]Measurement, error) {
	wanted := map[string]string{"MemTotal": "total", "MemFree": "free", "MemAvailable": "available", "Buffers": "buffers", "Cached": "cached", "SwapTotal": "swap_total", "SwapFree": "swap_free", "Dirty": "dirty", "Writeback": "writeback"}
	seen := map[string]bool{}
	out := []Measurement{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, rest, ok := strings.Cut(line, ":")
		name, want := wanted[key]
		if !ok || !want {
			continue
		}
		fields := strings.Fields(rest)
		if seen[key] || len(fields) != 2 || fields[1] != "kB" {
			return nil, errMalformed
		}
		seen[key] = true
		value, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil || value > ^uint64(0)/1024 {
			return nil, errMalformed
		}
		out = append(out, metric("memory."+name, "gauge", "bytes", strconv.FormatUint(value*1024, 10), nil))
	}
	for _, key := range []string{"MemTotal", "MemFree", "MemAvailable", "SwapTotal", "SwapFree"} {
		if !seen[key] {
			return nil, errMalformed
		}
	}
	return out, nil
}

func parseLoad(raw []byte) ([]Measurement, error) {
	fields := strings.Fields(string(raw))
	if len(fields) != 5 {
		return nil, errMalformed
	}
	out := []Measurement{}
	for i, name := range []string{"1m", "5m", "15m"} {
		if len(fields[i]) > 40 || !decimal.MatchString(fields[i]) {
			return nil, errMalformed
		}
		out = append(out, metric("system.load", "gauge", "load", fields[i], map[string]string{"window": name}))
	}
	running, total, ok := strings.Cut(fields[3], "/")
	if !ok {
		return nil, errMalformed
	}
	for _, item := range []struct{ name, value string }{{"runnable", running}, {"threads", total}} {
		value, err := integer(item.value)
		if err != nil {
			return nil, err
		}
		out = append(out, metric("system."+item.name, "gauge", "count", value, nil))
	}
	if _, err := integer(fields[4]); err != nil {
		return nil, err
	}
	return out, nil
}

func parseUptime(raw []byte) ([]Measurement, error) {
	fields := strings.Fields(string(raw))
	if len(fields) != 2 || len(fields[0]) > 40 || len(fields[1]) > 40 || !decimal.MatchString(fields[0]) || !decimal.MatchString(fields[1]) {
		return nil, errMalformed
	}
	return []Measurement{metric("system.uptime", "gauge", "seconds", fields[0], nil)}, nil
}

func (c *SystemCollector) parseDisk(raw []byte) ([]Measurement, error) {
	out := []Measurement{}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 14 || !deviceName.MatchString(fields[2]) {
			return nil, errMalformed
		}
		major, err := integer(fields[0])
		if err != nil {
			return nil, err
		}
		minor, err := integer(fields[1])
		if err != nil {
			return nil, err
		}
		key := major + ":" + minor
		if seen[key] || len(seen) >= c.config.MaxDevices {
			if seen[key] {
				return nil, errMalformed
			}
			return nil, errBudget
		}
		seen[key] = true
		names := []string{"reads", "reads_merged", "read_sectors", "read_time", "writes", "writes_merged", "write_sectors", "write_time", "in_progress", "io_time", "weighted_io_time"}
		for i, name := range names {
			value, err := integer(fields[3+i])
			if err != nil {
				return nil, err
			}
			kind, unit := "counter", "count"
			if strings.Contains(name, "sectors") {
				unit = "512_byte_sectors"
			}
			if strings.Contains(name, "time") {
				unit = "milliseconds"
			}
			if name == "in_progress" {
				kind = "gauge"
			}
			out = append(out, metric("disk_io."+name, kind, unit, value, map[string]string{"device": fields[2], "major_minor": key}))
		}
	}
	return out, nil
}

func (c *SystemCollector) parseNetwork(raw []byte) ([]Measurement, error) {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], "Receive") || !strings.Contains(lines[0], "Transmit") || !strings.Contains(lines[1], "bytes") {
		return nil, errMalformed
	}
	out := []Measurement{}
	seen := map[string]bool{}
	names := []string{"rx_bytes", "rx_packets", "rx_errors", "rx_drops", "rx_fifo", "rx_frame", "rx_compressed", "rx_multicast", "tx_bytes", "tx_packets", "tx_errors", "tx_drops", "tx_fifo", "tx_collisions", "tx_carrier", "tx_compressed"}
	for _, line := range lines[2:] {
		name, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || !deviceName.MatchString(name) || seen[name] {
			return nil, errMalformed
		}
		if len(seen) >= c.config.MaxInterfaces {
			return nil, errBudget
		}
		seen[name] = true
		fields := strings.Fields(rest)
		if len(fields) != 16 {
			return nil, errMalformed
		}
		for i, field := range fields {
			value, err := integer(field)
			if err != nil {
				return nil, err
			}
			unit := "count"
			if strings.HasSuffix(names[i], "bytes") {
				unit = "bytes"
			}
			out = append(out, metric("network."+names[i], "counter", unit, value, map[string]string{"interface": name}))
		}
	}
	return out, nil
}

// An interface name can be reused within a boot. Bind counter series to ifindex
// rather than manufacturing continuity across an interface replacement.
func (c *SystemCollector) networkIdentity(ctx context.Context, measurements []Measurement) error {
	indices := map[string]string{}
	for i := range measurements {
		name := measurements[i].Labels["interface"]
		index, exists := indices[name]
		if !exists {
			raw, err := readSource(ctx, c.sys, "class/net/"+name+"/ifindex", 64)
			if err != nil {
				return err
			}
			index, err = integer(strings.TrimSpace(string(raw)))
			if err != nil || index == "0" {
				return errMalformed
			}
			indices[name] = index
		}
		measurements[i].Labels["if_index"] = index
	}
	return nil
}
