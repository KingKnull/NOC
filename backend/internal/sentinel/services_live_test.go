package sentinel

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestServiceInstalledSystemManagerReadOnly(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_SYSTEMD") != "disposable-user-unit" {
		t.Skip("requires an explicitly selected non-root systemd lab")
	}
	if os.Geteuid() == 0 {
		t.Fatal("non-root read-only manager acceptance required")
	}
	cfg := DefaultServiceConfig()
	cfg.Enabled = true
	unit := fmt.Sprintf("user@%d.service", os.Geteuid())
	cfg.Units = []string{unit}
	c, err := NewServiceCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before, err := monotonicMicroseconds()
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Collect(ctx)
	if err != nil || findCapability(t, r, "services").State != "available" || !IsUUID(r.BootID) {
		t.Fatal("actual system manager collection unavailable", err)
	}
	// Read the same real manager independently through the pinned helper. No
	// injected observation, fake source, or lifecycle operation is used here.
	raw, err := c.showUnit(ctx, unit)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := parseServiceObservation(raw, unit)
	if err != nil || observation.active != "active" || observation.entered == 0 {
		t.Fatal("current user manager is not an active service", err)
	}
	after, err := monotonicMicroseconds()
	if err != nil || observation.entered > before {
		t.Fatal("manager activation baseline changed during acceptance", err)
	}
	labels := map[string]string{"unit": unit}
	if findMeasurement(t, r, "service.active", labels).Value != "1" || findMeasurement(t, r, "service.failed", labels).Value != "0" || findMeasurement(t, r, "service.restarts", labels).Value != strconv.FormatUint(observation.restarts, 10) || findMeasurement(t, r, "service.state_change_monotonic", labels).Value != strconv.FormatUint(observation.changed, 10) {
		t.Fatal("actual system manager measurements disagree")
	}
	uptime, err := strconv.ParseUint(findMeasurement(t, r, "service.active_uptime", labels).Value, 10, 64)
	if err != nil || uptime < before-observation.entered || uptime > after-observation.entered {
		t.Fatal("manager uptime is outside the actual monotonic interval", err)
	}
	t.Logf("actual system manager unit %s: active, exact restarts/state change and bounded CLOCK_MONOTONIC uptime", unit)
}
