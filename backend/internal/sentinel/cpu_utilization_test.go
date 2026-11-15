package sentinel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func writeCPURows(t *testing.T, proc string, rows map[string][]uint64) {
	t.Helper()
	raw := ""
	for _, cpu := range []string{"total", "cpu0", "cpu1"} {
		values, ok := rows[cpu]
		if !ok {
			continue
		}
		name := cpu
		if cpu == "total" {
			name = "cpu"
		}
		raw += name
		for _, value := range values {
			raw += " " + strconv.FormatUint(value, 10)
		}
		raw += "\n"
	}
	raw += "btime 1794000000\nctxt 10\nprocesses 20\nprocs_running 2\nprocs_blocked 0\n"
	writeFixture(t, proc, "stat", raw)
}
func cpuGauges(c Collection) map[string]string {
	out := map[string]string{}
	for _, m := range c.Measurements {
		if m.Name == "cpu.utilization" {
			out[m.Labels["cpu"]] = m.Value
		}
	}
	return out
}
func cpuFixtureRow(base uint64) []uint64 {
	return []uint64{base, base, base, base, base, base, base, base, 0, 0}
}
func addCPUDeltas(before, deltas []uint64) []uint64 {
	after := append([]uint64(nil), before...)
	for i, d := range deltas {
		after[i] += d
	}
	return after
}

func TestCPUUtilizationExactBasisGuestAndIdle(t *testing.T) {
	c, proc, _ := fixtureCollector(t)
	at := time.Now()
	c.now = func() time.Time { return at }
	base := cpuFixtureRow(1<<53 + 1)
	before := map[string][]uint64{"total": base, "cpu0": base}
	writeCPURows(t, proc, before)
	first, e := c.Collect(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(cpuGauges(first)) != 0 || findCapability(t, first, cpuUtilizationSource).Code != "baseline" {
		t.Fatal("baseline fabricated utilization")
	}
	delta := []uint64{30, 10, 10, 40, 5, 2, 1, 2, 20, 5}
	after := addCPUDeltas(base, delta)
	writeCPURows(t, proc, map[string][]uint64{"total": after, "cpu0": after})
	at = at.Add(time.Second)
	second, e := c.Collect(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	for _, cpu := range []string{"total", "cpu0"} {
		m := findMeasurement(t, second, "cpu.utilization", map[string]string{"cpu": cpu})
		if m.Value != "55" || m.Unit != "percent" || m.Kind != "gauge" || m.Source != cpuUtilizationSource {
			t.Fatal("guest/idle policy lost", m)
		}
		raw := findMeasurement(t, second, "cpu.time", map[string]string{"cpu": cpu, "mode": "user"})
		if raw.Value != strconv.FormatUint((1<<53+1)+30, 10) || raw.Delta != "30" {
			t.Fatal("raw source rounded", raw)
		}
	}
	if e = ValidateCPUUtilization(Sample{Collection: second}, 2*time.Second); e != nil {
		t.Fatal("valid exact basis rejected", e)
	}
	second.Measurements[len(second.Measurements)-1].Value = "54"
	if ValidateCPUUtilization(Sample{Collection: second}, 2*time.Second) == nil {
		t.Fatal("inconsistent gauge accepted")
	}
}

func TestCPUUtilizationRoundingAndSumBeyondUint64(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta []uint64
		want  string
	}{
		{"one_third", []uint64{1, 0, 0, 2, 0, 0, 0, 0, 0, 0}, "33.333333"},
		{"two_thirds", []uint64{2, 0, 0, 1, 0, 0, 0, 0, 0, 0}, "66.666667"},
		{"idle", []uint64{0, 0, 0, 1, 0, 0, 0, 0, 0, 0}, "0"},
		{"iowait", []uint64{0, 0, 0, 0, 1, 0, 0, 0, 0, 0}, "0"},
		{"steal_nonidle", []uint64{0, 0, 0, 0, 0, 0, 0, 1, 0, 0}, "100"},
		{"uint64_sum", []uint64{math.MaxUint64, 0, 0, math.MaxUint64, 0, 0, 0, 0, 0, 0}, "50"},
		{"half_up", []uint64{1, 0, 0, 199999999, 0, 0, 0, 0, 0, 0}, "0.000001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := map[string]Measurement{}
			for i, mode := range cpuModes {
				row[mode] = Measurement{Value: strconv.FormatUint(tc.delta[i], 10), Delta: strconv.FormatUint(tc.delta[i], 10), IntervalNanoseconds: "1000000000", CounterState: "continuous"}
			}
			v, code := cpuPercentage(row)
			if code != "" || v != tc.want {
				t.Fatal(v, code, tc.want)
			}
		})
	}
}

func TestCPUUtilizationGapsTopologyLayoutsAndRecovery(t *testing.T) {
	for _, scenario := range []string{"reset", "boot", "source", "cancellation", "long_interval", "unordered", "layout", "topology", "zero_ticks", "guest_nested"} {
		t.Run(scenario, func(t *testing.T) {
			c, proc, _ := fixtureCollector(t)
			c.config.Interval = Duration(time.Second)
			at := time.Now()
			c.now = func() time.Time { return at }
			base := cpuFixtureRow(100)
			writeCPURows(t, proc, map[string][]uint64{"total": base, "cpu0": base})
			if _, e := c.Collect(context.Background()); e != nil {
				t.Fatal(e)
			}
			after := addCPUDeltas(base, []uint64{10, 0, 0, 10, 0, 0, 0, 0, 0, 0})
			at = at.Add(time.Second)
			rows := map[string][]uint64{"total": after, "cpu0": after}
			switch scenario {
			case "reset":
				rows["total"] = cpuFixtureRow(1)
				rows["cpu0"] = cpuFixtureRow(1)
			case "boot":
				writeFixture(t, proc, "sys/kernel/random/boot_id", "20000000-0000-4000-8000-000000000002")
			case "source":
				writeFixture(t, proc, "stat", "cpu bad")
				if _, e := c.Collect(context.Background()); e != nil {
					t.Fatal(e)
				}
				at = at.Add(time.Second)
			case "cancellation":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				if _, e := c.Collect(ctx); !errors.Is(e, context.Canceled) {
					t.Fatal(e)
				}
				at = at.Add(time.Second)
			case "long_interval":
				at = at.Add(2 * time.Second)
			case "unordered":
				at = at.Add(-time.Second)
			case "layout":
				rows["total"] = after[:8]
				rows["cpu0"] = after[:8]
			case "topology":
				rows["cpu1"] = after
			case "zero_ticks":
				rows["total"] = base
				rows["cpu0"] = base
			case "guest_nested":
				rows["total"] = addCPUDeltas(after, []uint64{0, 0, 0, 0, 0, 0, 0, 0, 11, 0})
				rows["cpu0"] = rows["total"]
			}
			writeCPURows(t, proc, rows)
			bad, e := c.Collect(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			if len(cpuGauges(bad)) != 0 || findCapability(t, bad, cpuUtilizationSource).State == "available" {
				t.Fatal("invalid interval advertised", scenario, cpuGauges(bad))
			}
			for cpu, row := range rows {
				rows[cpu] = addCPUDeltas(row, []uint64{10, 0, 0, 10, 0, 0, 0, 0}[:min(8, len(row))])
			}
			at = at.Add(time.Second)
			writeCPURows(t, proc, rows)
			recovered, e := c.Collect(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			if len(cpuGauges(recovered)) != len(rows) {
				t.Fatal("valid next interval failed recovery", scenario, findCapability(t, recovered, cpuUtilizationSource))
			}
		})
	}
}

func TestCPUUtilizationPublicationFailureAndBudget(t *testing.T) {
	c, proc, _ := fixtureCollector(t)
	at := time.Now()
	c.now = func() time.Time { return at }
	base := cpuFixtureRow(100)
	writeCPURows(t, proc, map[string][]uint64{"total": base, "cpu0": base})
	fail := false
	published := Collection{}
	r := Runner{Schedules: []Schedule{{Collector: c, Interval: time.Second, Timeout: time.Second}}, ConfigRevision: 1, ConfigSHA256: strings.Repeat("a", 64), MaxConcurrent: 1, Sink: SinkFunc(func(_ context.Context, s Sample) error {
		if fail {
			return errors.New("durable_admission_refused")
		}
		published = s.Collection
		return nil
	})}
	if e := r.CollectOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	base = addCPUDeltas(base, []uint64{1, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	writeCPURows(t, proc, map[string][]uint64{"total": base, "cpu0": base})
	at = at.Add(time.Second)
	fail = true
	if e := r.CollectOnce(context.Background()); e == nil {
		t.Fatal("publication failure hidden")
	}
	fail = false
	at = at.Add(time.Second)
	if e := r.CollectOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(cpuGauges(published)) != 0 {
		t.Fatal("unpublished basis reused")
	}
	c.config.MaxMeasurements = len(published.Measurements)
	base = addCPUDeltas(base, []uint64{1, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	writeCPURows(t, proc, map[string][]uint64{"total": base, "cpu0": base})
	at = at.Add(time.Second)
	if e := r.CollectOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(cpuGauges(published)) != 0 || findCapability(t, published, cpuUtilizationSource).Code != "budget_exceeded" || findCapability(t, published, "cpu_process").State != "available" {
		t.Fatal("derived gauge evicted raw basis")
	}
}

func TestCPUUtilizationPartialAndClockQuality(t *testing.T) {
	c, proc, _ := fixtureCollector(t)
	at := time.Now()
	c.now = func() time.Time { return at }
	base := cpuFixtureRow(100)
	writeCPURows(t, proc, map[string][]uint64{"total": base, "cpu0": base, "cpu1": base})
	c.Collect(context.Background())
	after := addCPUDeltas(base, []uint64{1, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	at = at.Add(time.Second)
	writeCPURows(t, proc, map[string][]uint64{"total": after, "cpu0": after, "cpu1": cpuFixtureRow(1)})
	result, e := c.Collect(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(cpuGauges(result)) != 2 || findCapability(t, result, cpuUtilizationSource).State != "partial" || ValidateCPUUtilization(Sample{Collection: result}, 2*time.Second) != nil {
		t.Fatal("partial valid CPUs lost", cpuGauges(result))
	}
	for _, tc := range []struct {
		elapsed, wall time.Duration
		want          string
	}{{time.Second, 0, "clock_unordered"}, {time.Second, 3 * time.Second, "clock_discontinuity"}, {4 * time.Second, 4 * time.Second, "interval_gap"}, {time.Second, time.Second, ""}} {
		if got := cpuIntervalIssue(tc.elapsed, tc.wall, 3*time.Second); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
}

func TestCPUUtilizationActualKernel(t *testing.T) {
	cfg := DefaultConfig().System
	cfg.MaxCPUs = 1024
	cfg.MaxReadBytes = 4 << 20
	cfg.MaxMeasurements = 32768
	cfg.Filesystems = nil
	c, e := NewSystemCollector(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	first, e := c.Collect(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if findCapability(t, first, "cpu_process").State != "available" || len(cpuGauges(first)) != 0 {
		t.Fatal("actual kernel baseline unavailable or fabricated")
	}
	time.Sleep(50 * time.Millisecond)
	second, e := c.Collect(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(cpuGauges(second)) < 2 || findCapability(t, second, cpuUtilizationSource).State != "available" || ValidateCPUUtilization(Sample{Collection: second}, 2*time.Duration(cfg.Interval)) != nil {
		t.Fatal("actual aggregate/core interval unavailable", findCapability(t, second, cpuUtilizationSource))
	}
	raw, e := os.ReadFile(filepath.Join(cfg.ProcRoot, "stat"))
	if e != nil || !strings.Contains(string(raw), "cpu0 ") {
		t.Fatal("actual kernel core source missing", e)
	}
	t.Log(fmt.Sprintf("actual kernel utilization CPUs=%d; exact raw basis retained", len(cpuGauges(second))))
}
