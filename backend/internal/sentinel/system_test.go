package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const fixtureBoot = "10000000-0000-4000-8000-000000000001"

func writeFixture(t *testing.T, root, path, raw string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
}

func fixtureCollector(t *testing.T) (*SystemCollector, string, string) {
	t.Helper()
	proc, sys := t.TempDir(), t.TempDir()
	writeFixture(t, proc, "sys/kernel/random/boot_id", fixtureBoot+"\n")
	writeFixture(t, proc, "stat", "cpu 9007199254740993 0 10 200 0 0 0 0 0 0\ncpu0 9007199254740993 0 10 200 0 0 0 0 0 0\nctxt 19\nbtime 1794000000\nprocesses 200\nprocs_running 3\nprocs_blocked 0\n")
	writeFixture(t, proc, "meminfo", "MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 150 kB\nSwapTotal: 200 kB\nSwapFree: 0 kB\nBuffers: 1 kB\nCached: 2 kB\nDirty: 0 kB\nWriteback: 0 kB\n")
	writeFixture(t, proc, "loadavg", "0.00 1.25 2.50 3/100 101\n")
	writeFixture(t, proc, "uptime", "100.25 200.50\n")
	writeFixture(t, proc, "diskstats", "259 0 nvme0n1 1 2 9007199254740993 4 5 6 7 8 0 10 11 0 0 0 0 0 0\n")
	writeFixture(t, proc, "net/dev", "Inter-| Receive | Transmit\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n lo: 9007199254740993 2 0 0 0 0 0 0 9 10 0 0 0 0 0 0\n")
	writeFixture(t, sys, "class/net/lo/ifindex", "1\n")
	config := DefaultConfig().System
	config.ProcRoot = proc
	config.SysRoot = sys
	config.Filesystems = nil
	c, err := NewSystemCollector(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	})
	return c, proc, sys
}

func findMeasurement(t *testing.T, collection Collection, name string, labels map[string]string) Measurement {
	t.Helper()
	for _, metric := range collection.Measurements {
		if metric.Name != name {
			continue
		}
		match := true
		for key, value := range labels {
			if metric.Labels[key] != value {
				match = false
			}
		}
		if match {
			return metric
		}
	}
	t.Fatalf("measurement %s %v absent", name, labels)
	return Measurement{}
}

func findCapability(t *testing.T, collection Collection, name string) Capability {
	t.Helper()
	for _, cap := range collection.Capabilities {
		if cap.Source == name {
			return cap
		}
	}
	t.Fatalf("capability %s absent", name)
	return Capability{}
}

func TestNativeExactValuesAndCounterTransitions(t *testing.T) {
	c, proc, sys := fixtureCollector(t)
	at := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return at }
	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, cap := range first.Capabilities {
		if cap.Source == "cpu_utilization" {
			if cap.State != "unavailable" || cap.Code != "baseline" {
				t.Fatalf("invented CPU baseline: %+v", cap)
			}
			continue
		}
		if cap.State != "available" && cap.State != "disabled" {
			t.Fatalf("fixture source unexpectedly unavailable: %+v", cap)
		}
	}
	cpu := findMeasurement(t, first, "cpu.time", map[string]string{"cpu": "total", "mode": "user"})
	if cpu.Value != "9007199254740993" || cpu.CounterState != "baseline" || cpu.Unit != "ticks" || cpu.Delta != "" {
		t.Fatalf("inexact/baseless CPU: %+v", cpu)
	}
	if m := findMeasurement(t, first, "memory.total", nil); m.Value != "1024000" || m.Kind != "gauge" || m.Unit != "bytes" {
		t.Fatalf("memory unit wrong: %+v", m)
	}
	if m := findMeasurement(t, first, "memory.swap_free", nil); m.Value != "0" {
		t.Fatalf("zero treated as unknown: %+v", m)
	}
	if m := findMeasurement(t, first, "disk_io.read_sectors", nil); m.Value != "9007199254740993" || m.Unit != "512_byte_sectors" {
		t.Fatalf("disk counter rounded: %+v", m)
	}
	if m := findMeasurement(t, first, "network.rx_bytes", nil); m.Value != "9007199254740993" || m.Labels["if_index"] != "1" {
		t.Fatalf("network identity/value wrong: %+v", m)
	}
	raw, err := json.Marshal(first)
	if err != nil || !strings.Contains(string(raw), `"value":"9007199254740993"`) {
		t.Fatalf("JSON exact-string boundary lost: %s %v", raw, err)
	}
	stat, err := os.ReadFile(filepath.Join(proc, "stat"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, proc, "stat", strings.ReplaceAll(string(stat), "9007199254740993", "9007199254741000"))
	at = at.Add(2 * time.Second)
	second, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cpu = findMeasurement(t, second, "cpu.time", map[string]string{"cpu": "total", "mode": "user"})
	if cpu.CounterState != "continuous" || cpu.Delta != "7" || cpu.IntervalNanoseconds != "2000000000" {
		t.Fatalf("wrong exact delta: %+v", cpu)
	}
	writeFixture(t, proc, "stat", strings.ReplaceAll(string(stat), "9007199254740993", "2"))
	at = at.Add(time.Second)
	third, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cpu = findMeasurement(t, third, "cpu.time", map[string]string{"cpu": "total", "mode": "user"})
	if cpu.CounterState != "reset" || cpu.Delta != "" {
		t.Fatalf("reset became rate: %+v", cpu)
	}
	writeFixture(t, sys, "class/net/lo/ifindex", "2\n")
	at = at.Add(time.Second)
	replaced, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if net := findMeasurement(t, replaced, "network.rx_bytes", nil); net.CounterState != "baseline" {
		t.Fatalf("interface replacement inherited old counter: %+v", net)
	}
	writeFixture(t, proc, "sys/kernel/random/boot_id", "20000000-0000-4000-8000-000000000002\n")
	at = at.Add(time.Second)
	reboot, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cpu = findMeasurement(t, reboot, "cpu.time", map[string]string{"cpu": "total", "mode": "user"}); cpu.CounterState != "reset" || cpu.Delta != "" {
		t.Fatalf("boot change became continuity: %+v", cpu)
	}
}

func TestMissingMalformedAndBudgetSourcesDoNotFabricateHealth(t *testing.T) {
	c, proc, _ := fixtureCollector(t)
	at := time.Now()
	c.now = func() time.Time { return at }
	if _, err := c.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, proc, "stat", "cpu invalid\n")
	at = at.Add(time.Second)
	broken, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cap := findCapability(t, broken, "cpu_process"); cap.State != "unavailable" || cap.Code != "malformed" {
		t.Fatalf("broken source hidden: %+v", cap)
	}
	for _, metric := range broken.Measurements {
		if metric.Source == "cpu_process" {
			t.Fatal("fabricated values from broken CPU source")
		}
	}
	writeFixture(t, proc, "stat", "cpu 2 0 0 1\nbtime 1\nprocesses 2\nprocs_running 1\nprocs_blocked 0\n")
	at = at.Add(time.Second)
	recovered, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if metric := findMeasurement(t, recovered, "cpu.time", map[string]string{"mode": "user"}); metric.CounterState != "baseline" {
		t.Fatalf("gap inherited rate baseline: %+v", metric)
	}
	if err := os.Remove(filepath.Join(proc, "meminfo")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, proc, "diskstats", strings.Repeat("x", c.config.MaxReadBytes+1))
	at = at.Add(time.Second)
	limited, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cap := findCapability(t, limited, "memory"); cap.Code != "unavailable" {
		t.Fatalf("missing source hidden: %+v", cap)
	}
	if cap := findCapability(t, limited, "disk_io"); cap.Code != "budget_exceeded" {
		t.Fatalf("source budget hidden: %+v", cap)
	}
	writeFixture(t, proc, "sys/kernel/random/boot_id", "invalid")
	at = at.Add(time.Second)
	unknown, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range unknown.Measurements {
		if metric.Kind == "counter" && (metric.CounterState != "boot_unknown" || metric.Delta != "") {
			t.Fatalf("counter gained authority without boot: %+v", metric)
		}
	}
}

func TestReadSourceRejectsSpecialFilesAndEscapingSymlinks(t *testing.T) {
	c, proc, _ := fixtureCollector(t)
	fifo := filepath.Join(proc, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSource(context.Background(), c.proc, "fifo", 4096); err == nil {
		t.Fatal("accepted FIFO")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(proc, "escape")); err != nil {
		t.Fatal(err)
	}
	if _, err := readSource(context.Background(), c.proc, "escape", 4096); err == nil {
		t.Fatal("read escaping symlink")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("closed collector produced values")
	}
}

func TestParserLimitsAndOverflow(t *testing.T) {
	c, _, _ := fixtureCollector(t)
	badMemory := "MemTotal: " + strconv.FormatUint(^uint64(0), 10) + " kB\nMemFree: 0 kB\nMemAvailable: 0 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n"
	if _, err := parseMemory([]byte(badMemory)); err == nil {
		t.Fatal("kB overflow accepted")
	}
	if _, err := parseMemory([]byte("MemTotal: 0 kB\nMemTotal: 1 kB\n")); err == nil {
		t.Fatal("duplicate memory key accepted")
	}
	if _, err := parseLoad([]byte("NaN 0.00 0.00 1/2 3")); err == nil {
		t.Fatal("NaN load accepted")
	}
	if _, err := parseUptime([]byte("-1.00 0.00")); err == nil {
		t.Fatal("negative uptime accepted")
	}
	c.config.MaxCPUs = 1
	if _, err := c.parseStat([]byte("cpu 1 2 3 4\ncpu0 1 2 3 4\ncpu1 1 2 3 4\nbtime 1\nprocesses 1\nprocs_running 1\nprocs_blocked 0")); !errors.Is(err, errBudget) {
		t.Fatalf("CPU limit ignored: %v", err)
	}
	c.config.MaxDevices = 1
	if _, err := c.parseDisk([]byte("1 0 sda 1 2 3 4 5 6 7 8 9 10 11\n1 1 sdb 1 2 3 4 5 6 7 8 9 10 11\n")); !errors.Is(err, errBudget) {
		t.Fatalf("device limit ignored: %v", err)
	}
}
