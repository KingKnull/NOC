package sentinel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func serviceFixture(unit, active, result string, restarts, changed uint64) string {
	return fmt.Sprintf("Id=%s\nLoadState=loaded\nActiveState=%s\nSubState=running\nResult=%s\nNRestarts=%d\nActiveEnterTimestampMonotonic=5000000\nStateChangeTimestampMonotonic=%d\nInvocationID=11111111111111111111111111111111\n", unit, active, result, restarts, changed)
}
func fixtureServiceCollector(t *testing.T) *ServiceCollector {
	t.Helper()
	cfg := DefaultServiceConfig()
	cfg.Enabled = true
	cfg.Units = []string{"fixture-database.service"}
	c, err := NewServiceCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.helperError = nil
	c.detect = func(context.Context) error { return nil }
	c.monotonic = func() (uint64, error) { return 10000000, nil }
	c.show = func(context.Context, string) ([]byte, error) {
		return []byte(serviceFixture("fixture-database.service", "active", "success", 3, 1000)), nil
	}
	return c
}
func TestServiceActualStateRestartTransitionUptime(t *testing.T) {
	c := fixtureServiceCollector(t)
	at := time.Now()
	c.now = func() time.Time { return at }
	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m := findMeasurement(t, first, "service.active_uptime", nil); m.Value != "5000000" {
		t.Fatalf("monotonic uptime %v", m)
	}
	if findMeasurement(t, first, "service.active", nil).Value != "1" || findMeasurement(t, first, "service.failed", nil).Value != "0" {
		t.Fatal("systemd state mapping wrong")
	}
	if findMeasurement(t, first, "service.restarts", nil).CounterState != "baseline" {
		t.Fatal("initial restarts not baseline")
	}
	at = at.Add(time.Second)
	c.show = func(context.Context, string) ([]byte, error) {
		return []byte(serviceFixture("fixture-database.service", "failed", "exit-code", 4, 2000)), nil
	}
	r, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := findMeasurement(t, r, "service.restarts", nil)
	if m.Value != "4" || m.Delta != "1" || m.CounterState != "continuous" {
		t.Fatalf("restart deltas %+v", m)
	}
	if findMeasurement(t, r, "service.failed", nil).Value != "1" || findMeasurement(t, r, "service.active", nil).Value != "0" || findMeasurement(t, r, "service.state_change_monotonic", nil).Value != "2000" {
		t.Fatal("failure/transition state fabricated")
	}
	for _, m := range r.Measurements {
		if m.Name == "service.active_uptime" {
			t.Fatal("failed unit had invented active uptime")
		}
	}
	at = at.Add(time.Second)
	c.show = func(context.Context, string) ([]byte, error) {
		return []byte(serviceFixture("fixture-database.service", "active", "success", 0, 3000)), nil
	}
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "service.restarts", nil).CounterState != "reset" {
		t.Fatal("restart counter reset missed")
	}
}
func TestServiceDeniedMalformedScopeAndNonSystemd(t *testing.T) {
	c := fixtureServiceCollector(t)
	for _, failure := range []struct {
		raw  string
		err  error
		code string
	}{
		{"", os.ErrPermission, "permission_denied"},
		{serviceFixture("different.service", "active", "success", 1, 1), nil, "malformed"},
		{serviceFixture("fixture-database.service", "active", "success", 1, 1) + "NRestarts=2\n", nil, "malformed"},
		{strings.ReplaceAll(serviceFixture("fixture-database.service", "active", "success", 1, 1), "LoadState=loaded", "LoadState=not-found"), nil, "unit_not_loaded"},
		{serviceFixture("fixture-database.service", "alien", "success", 1, 1), nil, "state_unknown"},
	} {
		c.show = func(context.Context, string) ([]byte, error) { return []byte(failure.raw), failure.err }
		r, err := c.Collect(context.Background())
		if err != nil || len(r.Measurements) != 0 || findCapability(t, r, "services").Code != failure.code {
			t.Fatalf("failure not explicit %+v %v", r, err)
		}
	}
	c.detect = func(context.Context) error { return errors.New("non_systemd") }
	c.show = func(context.Context, string) ([]byte, error) { t.Fatal("non-systemd helper executed"); return nil, nil }
	r, err := c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 0 || findCapability(t, r, "services").State != "unavailable" {
		t.Fatal("non-systemd faked state")
	}
	for _, unit := range []string{"--all", "../foo.service", "unit;touch-pwn.service", "unit*.service", "unit.service --all", "sshd.socket", "-option.service", "foo\n.service"} {
		cfg := DefaultServiceConfig()
		cfg.Enabled = true
		cfg.Units = []string{unit}
		if cfg.Validate() == nil {
			t.Fatalf("unsafe unit allowed %q", unit)
		}
		if _, err = c.showUnit(context.Background(), unit); err == nil {
			t.Fatalf("unsafe helper args %q", unit)
		}
	}
	if _, err = c.showUnit(context.Background(), "unconfigured.service"); err == nil {
		t.Fatal("unallowlisted unit helper executed")
	}
}
func TestServicePerUnitGapsAndBounds(t *testing.T) {
	c := fixtureServiceCollector(t)
	c.config.Units = []string{"fixture-database.service", "missing.service"}
	c.show = func(_ context.Context, unit string) ([]byte, error) {
		if unit == "missing.service" {
			return nil, os.ErrPermission
		}
		return []byte(serviceFixture(unit, "active", "success", 1, 1)), nil
	}
	r, err := c.Collect(context.Background())
	if err != nil || len(r.Measurements) != 5 || findCapability(t, r, "services").State != "partial" {
		t.Fatal("partial scope not shown")
	}
	missing := "service_unit." + PayloadSHA256([]byte("missing.service"))[:16]
	if findCapability(t, r, missing).Code != "permission_denied" {
		t.Fatal("specific missing unit not disclosed")
	}
	c.config.MaxMeasurements = 8
	c.config.Units = []string{"fixture-database.service", "other.service"}
	r, err = c.Collect(context.Background())
	if err != nil || len(r.Measurements) > 8 || findCapability(t, r, "services").Code != "cardinality_limit" {
		t.Fatal("unit measurement bound ignored")
	}
}

func TestSentinelReadOnlyHelperFixtureProcess(t *testing.T) {
	switch os.Getenv("SENTINEL_TEST_HELPER_MODE") {
	case "stall":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "flood":
		os.Stdout.Write([]byte(strings.Repeat("test-fixture-only", 10000)))
		os.Exit(0)
	}
}
func TestReadOnlyHelperTimeoutAndOutputBound(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"stall", "flood"} {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSentinelReadOnlyHelperFixtureProcess$")
		cmd.Env = []string{"SENTINEL_TEST_HELPER_MODE=" + mode}
		started := time.Now()
		raw, err := runBoundedCommand(ctx, cmd, 4096)
		cancel()
		if err == nil || len(raw) > 4096 || time.Since(started) > time.Second {
			t.Fatalf("helper bound %s %d %v %s", mode, len(raw), err, time.Since(started))
		}
	}
}
func TestInstalledHelperTrustOrHonestFallback(t *testing.T) {
	cfg := DefaultServiceConfig()
	cfg.Enabled = true
	cfg.Units = []string{"systemd-journald.service"}
	c, err := NewServiceCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, err := c.Collect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Capabilities) < 2 {
		t.Fatal("missing environment disclosure")
	}
	if c.helperError != nil {
		if f, err := trustedSystemctl(); err == nil {
			f.Close()
			t.Fatal("helper trust inconsistency")
		}
	}
	if findCapability(t, r, "services").State == "unavailable" && len(r.Measurements) > 0 {
		t.Fatal("unavailable systemd fabricated metrics")
	}
}
