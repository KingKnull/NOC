package sentinel

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

const cpuUtilizationSource = "cpu_utilization"

var cpuModes = []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq", "steal", "guest", "guest_nice"}

type cpuCounterRows map[string]map[string]Measurement

func cpuRows(measurements []Measurement) (cpuCounterRows, error) {
	rows := cpuCounterRows{}
	for _, m := range measurements {
		if m.Name != "cpu.time" {
			continue
		}
		cpu, mode := m.Labels["cpu"], m.Labels["mode"]
		validCPU := cpu == "total" || len(cpu) <= 128 && strings.HasPrefix(cpu, "cpu") && allDigits(strings.TrimPrefix(cpu, "cpu"))
		if cpu != "total" && validCPU {
			index, e := strconv.ParseUint(cpu[3:], 10, 32)
			validCPU = e == nil && strconv.FormatUint(index, 10) == cpu[3:]
		}
		validMode := false
		for _, known := range cpuModes {
			validMode = validMode || mode == known
		}
		if !validCPU || !validMode || len(m.Labels) != 2 || m.Source != "cpu_process" || m.Kind != "counter" || m.Unit != "ticks" {
			return nil, errors.New("cpu_basis_invalid")
		}
		if rows[cpu] == nil {
			rows[cpu] = map[string]Measurement{}
		}
		if _, exists := rows[cpu][mode]; exists {
			return nil, errors.New("cpu_basis_duplicate")
		}
		rows[cpu][mode] = m
	}
	return rows, nil
}

func cpuLayout(rows cpuCounterRows) string {
	keys := make([]string, 0, len(rows))
	for cpu := range rows {
		keys = append(keys, cpu)
	}
	sort.Strings(keys)
	var shape strings.Builder
	for _, cpu := range keys {
		shape.WriteString(cpu)
		shape.WriteByte(':')
		for _, mode := range cpuModes {
			if _, ok := rows[cpu][mode]; ok {
				shape.WriteString(mode)
				shape.WriteByte(',')
			}
		}
		shape.WriteByte(';')
	}
	return shape.String()
}

// The final ratio alone is rounded, half-up at six decimal places. Source
// subtraction and the sum (up to eight uint64 deltas) never use float64.
func cpuPercentage(row map[string]Measurement) (string, string) {
	for _, mode := range cpuModes[:8] {
		if _, ok := row[mode]; !ok {
			return "", "incomplete_layout"
		}
	}
	if _, ok := row["guest_nice"]; ok {
		if _, ok = row["guest"]; !ok {
			return "", "incomplete_layout"
		}
	}
	interval := ""
	deltas := map[string]uint64{}
	for _, mode := range cpuModes {
		m, ok := row[mode]
		if !ok {
			continue
		}
		if m.CounterState != "continuous" {
			switch m.CounterState {
			case "reset":
				return "", "counter_reset"
			case "clock_unordered":
				return "", "clock_unordered"
			case "boot_unknown":
				return "", "boot_unknown"
			default:
				return "", "baseline"
			}
		}
		value, ve := strconv.ParseUint(m.Value, 10, 64)
		delta, de := strconv.ParseUint(m.Delta, 10, 64)
		if ve != nil || de != nil || delta > value || strconv.FormatUint(delta, 10) != m.Delta || !positiveInteger(m.IntervalNanoseconds) || interval != "" && interval != m.IntervalNanoseconds {
			return "", "interval_invalid"
		}
		interval = m.IntervalNanoseconds
		deltas[mode] = delta
	}
	for _, pair := range [][2]string{{"guest", "user"}, {"guest_nice", "nice"}} {
		if guest, ok := row[pair[0]]; ok {
			g, ge := strconv.ParseUint(guest.Value, 10, 64)
			u, ue := strconv.ParseUint(row[pair[1]].Value, 10, 64)
			if ge != nil || ue != nil || g > u || deltas[pair[0]] > deltas[pair[1]] || g-deltas[pair[0]] > u-deltas[pair[1]] {
				return "", "guest_basis_invalid"
			}
		}
	}
	total := new(big.Int)
	for _, mode := range cpuModes[:8] {
		total.Add(total, new(big.Int).SetUint64(deltas[mode]))
	}
	if total.Sign() == 0 {
		return "", "no_elapsed_ticks"
	}
	busy := new(big.Int).Sub(total, new(big.Int).SetUint64(deltas["idle"]))
	busy.Sub(busy, new(big.Int).SetUint64(deltas["iowait"]))
	numerator := new(big.Int).Mul(busy, big.NewInt(100000000))
	numerator.Add(numerator, new(big.Int).Quo(new(big.Int).Set(total), big.NewInt(2)))
	scaled := new(big.Int).Quo(numerator, total).Uint64()
	result := fmt.Sprintf("%d.%06d", scaled/1000000, scaled%1000000)
	return strings.TrimSuffix(strings.TrimRight(result, "0"), "."), ""
}

func (c *SystemCollector) addCPUUtilization(result *Collection, at time.Time) {
	cap := Capability{Source: cpuUtilizationSource, State: "unavailable", Code: "source_unavailable"}
	rows, err := cpuRows(result.Measurements)
	shape := cpuLayout(rows)
	oldShape := c.cpuLayout
	c.cpuLayout = shape
	defer func() { result.Capabilities = append(result.Capabilities, cap) }()
	if err != nil {
		cap.Code = "basis_invalid"
		return
	}
	if len(rows) == 0 {
		return
	}
	if oldShape != "" && oldShape != shape {
		cap.Code = "topology_or_layout_changed"
		return
	}
	keys := make([]string, 0, len(rows))
	for cpu := range rows {
		keys = append(keys, cpu)
	}
	sort.Strings(keys)
	derived := []Measurement{}
	for _, cpu := range keys {
		row := rows[cpu]
		value, code := cpuPercentage(row)
		if code == "" {
			previous, ok := c.previous[seriesKey(row["user"])]
			elapsed := at.Sub(previous.at)
			wall := at.UTC().Sub(previous.at.UTC())
			if !ok {
				code = "baseline"
			} else {
				code = cpuIntervalIssue(elapsed, wall, 2*time.Duration(c.config.Interval))
			}
		}
		if code != "" {
			cap.Code = code
			continue
		}
		m := metric("cpu.utilization", "gauge", "percent", value, map[string]string{"cpu": cpu})
		m.Source = cpuUtilizationSource
		derived = append(derived, m)
	}
	if len(derived) == 0 {
		return
	}
	if len(result.Measurements)+len(derived) > c.config.MaxMeasurements {
		cap.Code = "budget_exceeded"
		return
	}
	cap.State = "available"
	cap.Code = ""
	if len(derived) != len(rows) {
		cap.State = "partial"
		cap.Code = "interval_incomplete"
	}
	result.Measurements = append(result.Measurements, derived...)
}

func cpuIntervalIssue(elapsed, wall, maxInterval time.Duration) string {
	switch {
	case elapsed <= 0 || wall <= 0:
		return "clock_unordered"
	case elapsed > maxInterval || wall > maxInterval:
		return "interval_gap"
	case wall-elapsed > time.Second || elapsed-wall > time.Second:
		return "clock_discontinuity"
	default:
		return ""
	}
}

// ValidateCPUUtilization reserves the derived source/name and verifies each
// percentage against the exact complete counter basis in the same event. This
// is mathematical consistency, not proof of endpoint truth or inter-event time.
// A positive maxInterval additionally fences the approved collection schedule.
func ValidateCPUUtilization(s Sample, maxInterval time.Duration) error {
	var capability *Capability
	gauges := map[string]Measurement{}
	for i := range s.Capabilities {
		if s.Capabilities[i].Source == cpuUtilizationSource {
			capability = &s.Capabilities[i]
		}
	}
	for _, m := range s.Measurements {
		if m.Source != cpuUtilizationSource && m.Name != "cpu.utilization" {
			continue
		}
		cpu := m.Labels["cpu"]
		if m.Source != cpuUtilizationSource || m.Name != "cpu.utilization" || m.Kind != "gauge" || m.Unit != "percent" || len(m.Labels) != 1 || gauges[cpu].Name != "" {
			return errors.New("sentinel_cpu_utilization_invalid")
		}
		gauges[cpu] = m
	}
	if capability == nil {
		if len(gauges) != 0 {
			return errors.New("sentinel_cpu_capability_missing")
		}
		return nil
	}
	if len(gauges) == 0 {
		if capability.State == "available" || capability.State == "partial" {
			return errors.New("sentinel_cpu_capability_without_measurements")
		}
		return nil
	}
	rows, err := cpuRows(s.Measurements)
	if err != nil || s.BootID == "" || rows["total"] == nil {
		return errors.New("sentinel_cpu_basis_invalid")
	}
	for cpu, m := range gauges {
		row, ok := rows[cpu]
		if !ok {
			return errors.New("sentinel_cpu_basis_missing")
		}
		expected, code := cpuPercentage(row)
		if code != "" || m.Value != expected {
			return errors.New("sentinel_cpu_ratio_invalid")
		}
		if maxInterval > 0 {
			interval, err := strconv.ParseUint(row["user"].IntervalNanoseconds, 10, 64)
			if err != nil || interval > uint64(maxInterval) {
				return errors.New("sentinel_cpu_interval_invalid")
			}
		}
	}
	if capability.State == "available" && len(gauges) != len(rows) || capability.State == "partial" && len(gauges) >= len(rows) || capability.State != "available" && capability.State != "partial" {
		return errors.New("sentinel_cpu_coverage_invalid")
	}
	return nil
}
