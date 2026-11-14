package sentinel

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const systemctlPath = "/usr/bin/systemctl"
const serviceProperties = "Id,LoadState,ActiveState,SubState,Result,NRestarts,ActiveEnterTimestampMonotonic,StateChangeTimestampMonotonic,InvocationID"

type ServiceCollector struct {
	mu          sync.Mutex
	config      ServiceConfig
	proc        *os.Root
	binary      *os.File
	helperError error
	now         func() time.Time
	monotonic   func() (uint64, error)
	detect      func(context.Context) error
	show        func(context.Context, string) ([]byte, error)
	previous    map[string]counterPrevious
	closed      bool
}

func trustedSystemctl() (*os.File, error) {
	// Descriptor execution pins the verified binary across rename/replacement.
	for _, path := range []string{"/usr", "/usr/bin"} {
		f, err := openPath(path, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		f.Close()
		if err != nil {
			return nil, err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 {
			return nil, errors.New("systemctl_path_untrusted")
		}
	}
	f, err := openPath(systemctlPath, syscall.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 {
		f.Close()
		return nil, errors.New("systemctl_binary_untrusted")
	}
	var magic [4]byte
	if _, err = f.ReadAt(magic[:], 0); err != nil || !bytes.Equal(magic[:], []byte{127, 'E', 'L', 'F'}) {
		f.Close()
		return nil, errors.New("systemctl_binary_not_elf")
	}
	return f, nil
}
func NewServiceCollector(cfg ServiceConfig) (*ServiceCollector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	proc, _ := os.OpenRoot("/proc")
	c := &ServiceCollector{config: cfg, proc: proc, now: time.Now, monotonic: monotonicMicroseconds, previous: map[string]counterPrevious{}}
	c.binary, c.helperError = trustedSystemctl()
	c.show = c.showUnit
	c.detect = func(ctx context.Context) error {
		raw, err := readSource(ctx, c.proc, "1/comm", 128)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(raw)) != "systemd" {
			return errors.New("non_systemd")
		}
		f, err := openPath("/run/systemd/system", syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
		if err != nil {
			return errors.New("systemd_runtime_unavailable")
		}
		return f.Close()
	}
	return c, nil
}
func (*ServiceCollector) Name() string { return "services" }
func (c *ServiceCollector) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	c.previous = nil
	var a, b error
	if c.proc != nil {
		a = c.proc.Close()
	}
	if c.binary != nil {
		b = c.binary.Close()
	}
	return errors.Join(a, b)
}

type boundedCommandOutput struct {
	mu       sync.Mutex
	data     []byte
	limit    int
	exceeded bool
}

func (b *boundedCommandOutput) Write(raw []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.limit - len(b.data)
	if len(raw) > remaining {
		b.data = append(b.data, raw[:remaining]...)
		b.exceeded = true
		return remaining, errBudget
	}
	b.data = append(b.data, raw...)
	return len(raw), nil
}
func (c *ServiceCollector) showUnit(ctx context.Context, unit string) ([]byte, error) {
	if !serviceUnitName.MatchString(unit) {
		return nil, errors.New("systemctl_unit_forbidden")
	}
	allowed := false
	for _, u := range c.config.Units {
		if u == unit {
			allowed = true
		}
	}
	if !allowed || c.binary == nil {
		return nil, errors.New("systemctl_unit_or_helper_unavailable")
	}
	command := exec.CommandContext(ctx, "/proc/self/fd/3", "show", "--no-pager", "--no-ask-password", "--property="+serviceProperties, "--", unit)
	command.Args[0] = systemctlPath
	command.ExtraFiles = []*os.File{c.binary}
	command.Env = []string{"LANG=C", "LC_ALL=C", "SYSTEMD_COLORS=0", "SYSTEMD_PAGER="}
	return runBoundedCommand(ctx, command, c.config.MaxReadBytes)
}

func runBoundedCommand(ctx context.Context, command *exec.Cmd, limit int) ([]byte, error) {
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
	output := &boundedCommandOutput{limit: limit}
	// stderr shares the same byte budget but is never treated as source data.
	command.Stdout = output
	command.Stderr = output
	err := command.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if output.exceeded {
		return nil, errBudget
	}
	if err != nil {
		message := strings.ToLower(string(output.data))
		if strings.Contains(message, "permission denied") || strings.Contains(message, "access denied") || strings.Contains(message, "not authorized") {
			return nil, os.ErrPermission
		}
		return nil, errors.New("systemctl_read_failed")
	}
	return output.data, nil
}

type serviceObservation struct {
	unit, load, active, sub, result, invocation string
	restarts, entered, changed                  uint64
}

func parseServiceObservation(raw []byte, unit string) (serviceObservation, error) {
	var empty serviceObservation
	values := map[string]string{}
	allowed := map[string]bool{}
	for _, key := range strings.Split(serviceProperties, ",") {
		allowed[key] = true
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !allowed[key] || len(value) > 128 || strings.ContainsAny(value, "\x00\r") {
			return empty, errMalformed
		}
		if _, found := values[key]; found {
			return empty, errMalformed
		}
		values[key] = value
	}
	if len(values) != len(allowed) || values["Id"] != unit || !serviceUnitName.MatchString(unit) {
		return empty, errMalformed
	}
	if values["LoadState"] != "loaded" {
		return empty, errors.New("systemd_unit_not_loaded")
	}
	for _, key := range []string{"ActiveState", "SubState", "Result"} {
		if !deviceName.MatchString(values[key]) {
			return empty, errMalformed
		}
	}
	switch values["ActiveState"] {
	case "active", "inactive", "failed", "activating", "deactivating", "reloading", "maintenance", "refreshing":
	default:
		return empty, errors.New("systemd_state_unknown")
	}
	invocation := values["InvocationID"]
	if invocation != "" {
		if len(invocation) != 32 || !allHex(invocation) {
			return empty, errMalformed
		}
	}
	var numbers [3]uint64
	for i, key := range []string{"NRestarts", "ActiveEnterTimestampMonotonic", "StateChangeTimestampMonotonic"} {
		n, err := strconv.ParseUint(values[key], 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != values[key] {
			return empty, errMalformed
		}
		numbers[i] = n
	}
	return serviceObservation{unit: unit, load: values["LoadState"], active: values["ActiveState"], sub: values["SubState"], result: values["Result"], invocation: invocation, restarts: numbers[0], entered: numbers[1], changed: numbers[2]}, nil
}
func allHex(value string) bool {
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
func monotonicMicroseconds() (uint64, error) {
	var ts syscall.Timespec
	// systemd's *TimestampMonotonic properties use CLOCK_MONOTONIC, not
	// /proc/uptime CLOCK_BOOTTIME (which includes suspension).
	if err := clockMonotonic(&ts); err != nil {
		return 0, err
	}
	if ts.Sec < 0 || ts.Nsec < 0 || ts.Nsec >= 1000000000 || uint64(ts.Sec) > (math.MaxUint64-999999)/1000000 {
		return 0, errMalformed
	}
	return uint64(ts.Sec)*1000000 + uint64(ts.Nsec)/1000, nil
}
func (c *ServiceCollector) Collect(ctx context.Context) (Collection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return Collection{}, errors.New("sentinel_collector_closed")
	}
	if err := ctx.Err(); err != nil {
		return Collection{}, err
	}
	at := c.now()
	r := Collection{ObservedAt: at.UTC(), Measurements: []Measurement{}, Capabilities: []Capability{}}
	boot, err := readSource(ctx, c.proc, "sys/kernel/random/boot_id", 128)
	if err == nil && !IsUUID(strings.TrimSpace(string(boot))) {
		err = errMalformed
	}
	if err == nil {
		r.BootID = strings.TrimSpace(string(boot))
		r.Capabilities = append(r.Capabilities, Capability{Source: "boot_identity", State: "available"})
	} else {
		r.Capabilities = append(r.Capabilities, Capability{Source: "boot_identity", State: "unavailable", Code: sourceCode(err)})
	}
	if err = c.detect(ctx); err != nil {
		if ctx.Err() != nil {
			return Collection{}, ctx.Err()
		}
		c.previous = map[string]counterPrevious{}
		code := "non_systemd_or_runtime_unavailable"
		if errors.Is(err, os.ErrPermission) {
			code = "permission_denied"
		}
		r.Capabilities = append(r.Capabilities, Capability{Source: "services", State: "unavailable", Code: code})
		return r, nil
	}
	if c.helperError != nil {
		c.previous = map[string]counterPrevious{}
		r.Capabilities = append(r.Capabilities, Capability{Source: "services", State: "unavailable", Code: "systemctl_untrusted_or_unavailable"})
		return r, nil
	}
	gap := ""
	for _, unit := range c.config.Units {
		if err := ctx.Err(); err != nil {
			return Collection{}, err
		}
		if len(r.Measurements)+6 > c.config.MaxMeasurements {
			gap = "cardinality_limit"
			break
		}
		raw, err := c.show(ctx, unit)
		var service serviceObservation
		if err == nil {
			service, err = parseServiceObservation(raw, unit)
		}
		source := "service_unit." + PayloadSHA256([]byte(unit))[:16]
		if err != nil {
			gap = sourceCode(err)
			if err.Error() == "systemd_unit_not_loaded" {
				gap = "unit_not_loaded"
			}
			if err.Error() == "systemd_state_unknown" {
				gap = "state_unknown"
			}
			r.Capabilities = append(r.Capabilities, Capability{Source: source, State: "unavailable", Code: gap})
			continue
		}
		labels := map[string]string{"unit": unit, "active_state": service.active, "sub_state": service.sub, "result": service.result}
		if service.invocation != "" {
			labels["invocation_id"] = service.invocation
		}
		active, failed := "0", "0"
		if service.active == "active" {
			active = "1"
		}
		if service.active == "failed" {
			failed = "1"
		}
		metrics := []Measurement{metric("service.active", "gauge", "boolean", active, copyLabels(labels)), metric("service.failed", "gauge", "boolean", failed, copyLabels(labels)), metric("service.restarts", "counter", "restarts", strconv.FormatUint(service.restarts, 10), map[string]string{"unit": unit}), metric("service.state_change_monotonic", "gauge", "microseconds", strconv.FormatUint(service.changed, 10), copyLabels(labels))}
		unitState, unitCode := "available", ""
		if service.active == "active" && service.entered == 0 {
			gap = "activation_time_unavailable"
			unitState = "partial"
			unitCode = gap
		}
		if service.active == "active" && service.entered != 0 {
			now, err := c.monotonic()
			if err != nil || now < service.entered {
				gap = "monotonic_clock_unavailable"
				unitState = "partial"
				unitCode = gap
			} else {
				metrics = append(metrics, metric("service.active_uptime", "gauge", "microseconds", strconv.FormatUint(now-service.entered, 10), copyLabels(labels)))
			}
		}
		for _, m := range metrics {
			m.Source = source
			r.Measurements = append(r.Measurements, m)
		}
		r.Capabilities = append(r.Capabilities, Capability{Source: source, State: unitState, Code: unitCode})
	}
	if ctx.Err() != nil {
		return Collection{}, ctx.Err()
	}
	state := "available"
	if gap != "" {
		state = "partial"
		if len(r.Measurements) == 0 {
			state = "unavailable"
		}
	}
	r.Capabilities = append(r.Capabilities, Capability{Source: "services", State: state, Code: gap})
	applyCounterObservations(&r, at, c.previous)
	c.previous = counterSnapshot(r, at)
	return r, nil
}
