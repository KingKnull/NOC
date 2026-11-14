package sentinel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func processStatFixture(pid uint32, name, state, user, system, start, rss string) string {
	f := make([]string, 22)
	for i := range f {
		f[i] = "0"
	}
	f[0] = state
	f[11] = user
	f[12] = system
	f[17] = "3"
	f[19] = start
	f[21] = rss
	return fmt.Sprintf("%d (%s) %s\n", pid, name, strings.Join(f, " "))
}
func fixtureProcessCollector(t *testing.T) (*ProcessCollector, string) {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "sys/kernel/random/boot_id", fixtureBoot+"\n")
	writeFixture(t, root, "42/stat", processStatFixture(42, "database ) worker", "R", "9007199254740993", "9", "100", "5"))
	writeFixture(t, root, "42/status", "Name:\ttest-fixture\nUid:\t1000 1000 1000 1000\n")
	writeFixture(t, root, "42/cmdline", "fixture-database\x00--test-secret=fixture-only\x00")
	cfg := DefaultProcessConfig()
	cfg.Enabled = true
	cfg.PIDs = []uint32{42}
	cfg.ProcRoot = root
	c, err := NewProcessCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, root
}
func processCounter(t *testing.T, r Collection) Measurement {
	return findMeasurement(t, r, "process.cpu_user", map[string]string{"pid": "42"})
}
func TestProcessesExactCounterIdentityPrivacyAndGaps(t *testing.T) {
	c, root := fixtureProcessCollector(t)
	now := time.Now()
	c.now = func() time.Time { return now }
	originalRead := c.read
	c.read = func(ctx context.Context, root *os.Root, path string, limit int) ([]byte, error) {
		if path == "cmdline" {
			t.Fatal("default private command line read")
		}
		return originalRead(ctx, root, path, limit)
	}
	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := processCounter(t, first)
	if m.Value != "9007199254740993" || m.CounterState != "baseline" || m.Labels["start_ticks"] != "100" || m.Labels["uid"] != "1000" || m.Labels["name"] != "database ) worker" {
		t.Fatalf("process identity/value %+v", m)
	}
	rss := findMeasurement(t, first, "process.rss", nil)
	if rss.Value != strconv.Itoa(5*os.Getpagesize()) || rss.Labels["state"] != "R" {
		t.Fatalf("RSS/state %+v", rss)
	}
	if findCapability(t, first, "process_command_line").State != "disabled" {
		t.Fatal("privacy capability missing")
	}
	for _, m := range first.Measurements {
		if _, found := m.Labels["command_line"]; found {
			t.Fatal("command line leaked")
		}
	}
	now = now.Add(time.Second)
	writeFixture(t, root, "42/stat", processStatFixture(42, "database ) worker", "S", "9007199254740995", "9", "100", "7"))
	second, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m = processCounter(t, second)
	if m.CounterState != "continuous" || m.Delta != "2" || m.IntervalNanoseconds != "1000000000" {
		t.Fatalf("state change destroyed stable counter %+v", m)
	}
	now = now.Add(time.Second)
	writeFixture(t, root, "42/stat", processStatFixture(42, "database ) worker", "R", "1", "0", "200", "5"))
	r, err := c.Collect(context.Background())
	if err != nil || processCounter(t, r).CounterState != "baseline" {
		t.Fatal("PID reuse inherited previous rates")
	}
	writeFixture(t, root, "42/status", "Uid:\tbad\n")
	now = now.Add(time.Second)
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 0 || findCapability(t, r, "processes").State != "unavailable" {
		t.Fatalf("malformed status fabricated metrics %+v %v", r, err)
	}
	writeFixture(t, root, "42/status", "Uid:\t1000 1000 1000 1000\n")
	now = now.Add(time.Second)
	r, err = c.Collect(context.Background())
	if err != nil || processCounter(t, r).CounterState != "baseline" {
		t.Fatal("gap retained rate baseline")
	}
	writeFixture(t, root, "42/stat", processStatFixture(42, "database ) worker", "R", "0", "0", "200", "5"))
	now = now.Add(time.Second)
	r, err = c.Collect(context.Background())
	if err != nil || processCounter(t, r).CounterState != "reset" {
		t.Fatal("counter decrease not reset")
	}
}
func TestProcessExitPermissionAndReadRace(t *testing.T) {
	c, root := fixtureProcessCollector(t)
	original := c.read
	c.read = func(ctx context.Context, r *os.Root, path string, limit int) ([]byte, error) {
		if path == "status" {
			return nil, os.ErrPermission
		}
		return original(ctx, r, path, limit)
	}
	r, err := c.Collect(context.Background())
	if err != nil || len(r.Measurements) > 0 || findCapability(t, r, "processes").Code != "permission_denied" {
		t.Fatalf("permission fabricated %+v %v", r, err)
	}
	reads := 0
	c.read = func(ctx context.Context, r *os.Root, path string, limit int) ([]byte, error) {
		if path == "stat" {
			reads++
			if reads == 2 {
				return []byte(processStatFixture(42, "database ) worker", "R", "1", "1", "101", "5")), nil
			}
		}
		return original(ctx, r, path, limit)
	}
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) > 0 || findCapability(t, r, "processes").Code != "process_changed_or_exited" {
		t.Fatal("reused process read published inconsistent identity")
	}
	c.read = original
	if err = os.RemoveAll(filepath.Join(root, "42")); err != nil {
		t.Fatal(err)
	}
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) > 0 || findCapability(t, r, "processes").Code != "no_matching_process" {
		t.Fatal("process exit fabricated resource state")
	}
}
func TestProcessCardinalityAndExplicitCommandLineOptIn(t *testing.T) {
	c, root := fixtureProcessCollector(t)
	c.config.IncludeCommandLine = true
	r, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	rss := findMeasurement(t, r, "process.rss", nil)
	if !strings.Contains(rss.Labels["command_line"], "--test-secret=fixture-only") {
		t.Fatal("explicit fixture command line unavailable")
	}
	writeFixture(t, root, "42/cmdline", strings.Repeat("x", 2048))
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 4 || findCapability(t, r, "process_command_line").Code != "budget_exceeded" {
		t.Fatal("oversized command line bypassed bounds or suppressed resources")
	}
	c.config.All = true
	c.config.MaxProcesses = 1
	c.config.MaxEnumerated = 1
	writeFixture(t, root, "43/stat", processStatFixture(43, "other", "S", "1", "2", "101", "5"))
	writeFixture(t, root, "43/status", "Uid:\t1000 1000 1000 1000\n")
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) > 4 || findCapability(t, r, "processes").State == "available" {
		t.Fatal("enumeration/cardinality bound ignored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = c.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored")
	}
}
func TestProcessCurrentKernelAndEphemeralExit(t *testing.T) {
	cfg := DefaultProcessConfig()
	cfg.Enabled = true
	cfg.PIDs = []uint32{uint32(os.Getpid())}
	c, err := NewProcessCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	before, err := parseProcessStat(raw, uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := findMeasurement(t, r, "process.cpu_user", nil)
	if m.Labels["start_ticks"] != strconv.FormatUint(before.start, 10) || m.Labels["pid"] != strconv.Itoa(os.Getpid()) || m.Labels["uid"] != strconv.Itoa(os.Getuid()) {
		t.Fatalf("kernel identity mismatch %+v", m)
	}
	rss := findMeasurement(t, r, "process.rss", nil)
	n, err := strconv.ParseUint(rss.Value, 10, 64)
	if err != nil || n == 0 || n%uint64(os.Getpagesize()) != 0 {
		t.Fatal("kernel RSS not exact pages")
	}
	child := exec.Command("/usr/bin/sleep", "5")
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if child.ProcessState == nil {
			child.Process.Kill()
			child.Wait()
		}
	})
	c.config.PIDs = []uint32{uint32(child.Process.Pid)}
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 4 {
		t.Fatalf("live child not observed %+v %v", r, err)
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 0 {
		t.Fatal("exited child still measured")
	}
}
