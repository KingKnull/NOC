package sentinel

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type ProcessCollector struct {
	mu       sync.Mutex
	proc     *os.Root
	config   ProcessConfig
	now      func() time.Time
	previous map[string]counterPrevious
	closed   bool
	read     func(context.Context, *os.Root, string, int) ([]byte, error)
}
type processStat struct {
	pid                               uint32
	name, state                       string
	user, system, start, rss, threads uint64
}

func NewProcessCollector(c ProcessConfig) (*ProcessCollector, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(c.ProcRoot)
	if err != nil {
		return nil, errors.New("sentinel_process_root_unavailable")
	}
	return &ProcessCollector{proc: root, config: c, now: time.Now, previous: map[string]counterPrevious{}, read: readSource}, nil
}
func (*ProcessCollector) Name() string { return "processes" }
func (c *ProcessCollector) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	c.previous = nil
	return c.proc.Close()
}

func parseProcessStat(raw []byte, pid uint32) (processStat, error) {
	var empty processStat
	left, right := strings.IndexByte(string(raw), '('), strings.LastIndexByte(string(raw), ')')
	if left < 2 || right <= left || right+2 >= len(raw) || strings.TrimSpace(string(raw[:left])) != strconv.FormatUint(uint64(pid), 10) {
		return empty, errMalformed
	}
	name := string(raw[left+1 : right])
	if name == "" || len(name) > 128 || !utf8.ValidString(name) || strings.ContainsAny(name, "\x00\r\n") {
		return empty, errMalformed
	}
	f := strings.Fields(string(raw[right+1:]))
	if len(f) < 22 || len(f[0]) != 1 || !strings.Contains("RSDZTtWXxKPI", f[0]) {
		return empty, errMalformed
	}
	values := make([]uint64, 5)
	for i, pos := range []int{11, 12, 19, 21, 17} {
		n, err := strconv.ParseUint(f[pos], 10, 64)
		if err != nil {
			return empty, errMalformed
		}
		values[i] = n
	}
	if values[3] > math.MaxUint64/uint64(os.Getpagesize()) {
		return empty, errMalformed
	}
	return processStat{pid: pid, name: name, state: f[0], user: values[0], system: values[1], start: values[2], rss: values[3] * uint64(os.Getpagesize()), threads: values[4]}, nil
}
func parseProcessUID(raw []byte) (uint32, error) {
	found := false
	var uid uint32
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "Uid:") {
			continue
		}
		if found {
			return 0, errMalformed
		}
		found = true
		f := strings.Fields(strings.TrimPrefix(line, "Uid:"))
		if len(f) != 4 {
			return 0, errMalformed
		}
		for i, s := range f {
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil {
				return 0, errMalformed
			}
			if i == 0 {
				uid = uint32(n)
			}
		}
	}
	if !found {
		return 0, errMalformed
	}
	return uid, nil
}
func (c *ProcessCollector) selected(p processStat, uid uint32) bool {
	if c.config.All {
		return true
	}
	for _, pid := range c.config.PIDs {
		if pid == p.pid {
			return true
		}
	}
	for _, name := range c.config.Names {
		if name == p.name {
			return true
		}
	}
	for _, id := range c.config.UIDs {
		if id == uid {
			return true
		}
	}
	return false
}
func copyLabels(m map[string]string) map[string]string {
	copy := make(map[string]string, len(m)+1)
	for k, v := range m {
		copy[k] = v
	}
	return copy
}

// Process observations are bounded snapshots, not inventory/exit-event records.
// A missing process is omitted with an explicit scope gap; no zero resource or
// exited-state observation is fabricated. PID start ticks guard reuse/races.
func (c *ProcessCollector) Collect(ctx context.Context) (Collection, error) {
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
	boot, err := c.read(ctx, c.proc, "sys/kernel/random/boot_id", 128)
	if err == nil && !IsUUID(strings.TrimSpace(string(boot))) {
		err = errMalformed
	}
	if err != nil {
		r.Capabilities = append(r.Capabilities, Capability{Source: "boot_identity", State: "unavailable", Code: sourceCode(err)})
	} else {
		r.BootID = strings.TrimSpace(string(boot))
		r.Capabilities = append(r.Capabilities, Capability{Source: "boot_identity", State: "available"})
	}
	dir, err := c.proc.OpenFile(".", os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		c.previous = map[string]counterPrevious{}
		r.Capabilities = append(r.Capabilities, Capability{Source: "processes", State: "unavailable", Code: sourceCode(err)})
		return r, nil
	}
	defer dir.Close()
	pids := make([]uint32, 0, min(64, c.config.MaxEnumerated))
	enumerated := 0
	gap := ""
	for {
		entries, err := dir.ReadDir(64)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return Collection{}, err
			}
			n, err := strconv.ParseUint(entry.Name(), 10, 31)
			if err != nil || n == 0 || strconv.FormatUint(n, 10) != entry.Name() {
				continue
			}
			enumerated++
			if enumerated > c.config.MaxEnumerated {
				gap = "enumeration_limit"
				break
			}
			pids = append(pids, uint32(n))
		}
		if gap != "" || err == io.EOF {
			break
		}
		if err != nil {
			gap = sourceCode(err)
			break
		}
	}
	sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
	matched := 0
	commandGap := ""
	commandObserved := 0
	for _, pid := range pids {
		if err := ctx.Err(); err != nil {
			return Collection{}, err
		}
		if !c.config.All && len(c.config.Names) == 0 && len(c.config.UIDs) == 0 {
			wanted := false
			for _, id := range c.config.PIDs {
				if id == pid {
					wanted = true
				}
			}
			if !wanted {
				continue
			}
		}
		// Pin the numeric proc directory. A process exit cannot redirect later
		// reads into a reused PID directory; reread stat still checks identity.
		root, err := c.proc.OpenRoot(strconv.FormatUint(uint64(pid), 10))
		if err != nil {
			gap = sourceCode(err)
			continue
		}
		statRaw, err := c.read(ctx, root, "stat", c.config.MaxReadBytes)
		var p processStat
		if err == nil {
			p, err = parseProcessStat(statRaw, pid)
		}
		var uid uint32
		if err == nil {
			raw, e := c.read(ctx, root, "status", c.config.MaxReadBytes)
			err = e
			if err == nil {
				uid, err = parseProcessUID(raw)
			}
		}
		if err != nil {
			root.Close()
			gap = sourceCode(err)
			continue
		}
		if !c.selected(p, uid) {
			root.Close()
			continue
		}
		if matched >= c.config.MaxProcesses || len(r.Measurements)+4 > c.config.MaxMeasurements {
			root.Close()
			gap = "cardinality_limit"
			break
		}
		labels := map[string]string{"pid": strconv.FormatUint(uint64(pid), 10), "start_ticks": strconv.FormatUint(p.start, 10), "name": p.name, "uid": strconv.FormatUint(uint64(uid), 10)}
		gaugeLabels := copyLabels(labels)
		gaugeLabels["state"] = p.state
		if c.config.IncludeCommandLine {
			raw, e := c.read(ctx, root, "cmdline", min(c.config.MaxReadBytes, 1024))
			if e != nil {
				commandGap = sourceCode(e)
			} else if !utf8.Valid(raw) || strings.ContainsAny(string(raw), "\r\n") {
				commandGap = "malformed"
			} else {
				commandObserved++
				gaugeLabels["command_line"] = strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))
			}
		}
		checkRaw, e := c.read(ctx, root, "stat", c.config.MaxReadBytes)
		root.Close()
		var check processStat
		if e == nil {
			check, e = parseProcessStat(checkRaw, pid)
		}
		if e != nil || check.start != p.start || check.name != p.name {
			gap = "process_changed_or_exited"
			continue
		}
		matched++
		for _, m := range []Measurement{metric("process.cpu_user", "counter", "ticks", strconv.FormatUint(p.user, 10), copyLabels(labels)), metric("process.cpu_system", "counter", "ticks", strconv.FormatUint(p.system, 10), copyLabels(labels)), metric("process.rss", "gauge", "bytes", strconv.FormatUint(p.rss, 10), copyLabels(gaugeLabels)), metric("process.threads", "gauge", "threads", strconv.FormatUint(p.threads, 10), copyLabels(gaugeLabels))} {
			m.Source = "processes"
			r.Measurements = append(r.Measurements, m)
		}
	}
	state := "available"
	if matched == 0 && gap == "" {
		gap = "no_matching_process"
	}
	if gap != "" {
		state = "partial"
		if len(r.Measurements) == 0 {
			state = "unavailable"
		}
	}
	r.Capabilities = append(r.Capabilities, Capability{Source: "processes", State: state, Code: gap})
	if c.config.IncludeCommandLine {
		state := "available"
		if commandGap != "" {
			state = "partial"
		}
		if commandObserved == 0 {
			state = "unavailable"
			if commandGap == "" {
				commandGap = "no_matching_process"
			}
		}
		r.Capabilities = append(r.Capabilities, Capability{Source: "process_command_line", State: state, Code: commandGap})
	} else {
		r.Capabilities = append(r.Capabilities, Capability{Source: "process_command_line", State: "disabled", Code: "privacy_default"})
	}
	applyCounterObservations(&r, at, c.previous)
	c.previous = counterSnapshot(r, at)
	return r, nil
}

func applyCounterObservations(r *Collection, at time.Time, previous map[string]counterPrevious) {
	for i := range r.Measurements {
		m := &r.Measurements[i]
		if m.Kind != "counter" {
			continue
		}
		value, _ := strconv.ParseUint(m.Value, 10, 64)
		m.CounterState = "baseline"
		if r.BootID == "" {
			m.CounterState = "boot_unknown"
			continue
		}
		if old, ok := previous[seriesKey(*m)]; ok {
			switch {
			case old.boot != r.BootID || value < old.value:
				m.CounterState = "reset"
			case !r.ObservedAt.After(old.at.UTC()):
				m.CounterState = "clock_unordered"
			default:
				m.CounterState = "continuous"
				m.Delta = strconv.FormatUint(value-old.value, 10)
				m.IntervalNanoseconds = strconv.FormatInt(at.Sub(old.at).Nanoseconds(), 10)
			}
		}
	}
}
func counterSnapshot(r Collection, at time.Time) map[string]counterPrevious {
	result := map[string]counterPrevious{}
	if r.BootID == "" {
		return result
	}
	for _, m := range r.Measurements {
		if m.Kind == "counter" {
			n, _ := strconv.ParseUint(m.Value, 10, 64)
			result[seriesKey(m)] = counterPrevious{value: n, at: at, boot: r.BootID}
		}
	}
	return result
}
