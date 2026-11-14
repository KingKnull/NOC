package sentinel

import (
	"strings"
	"testing"
)

const validLogs = `logs:
  enabled: true
  poll_milliseconds: 100
  files:
    - id: auth
      path: /var/log/auth.log
      max_lines: 1
      assembly_timeout_seconds: 1
      mode: live_recovery
  journals:
    - id: ssh-journal
      units: [sshd.service]
      since: "2026-11-14T00:00:00Z"
      mode: live_recovery
      journalctl_path: /usr/bin/journalctl
`

func TestManagedLogsExplicitScopeTypesHashAndEvolution(t *testing.T) {
	cfg, hash, err := ParseManagedConfig([]byte(minimalConfig + validLogs))
	if err != nil || cfg.Logs == nil || !cfg.Logs.Enabled {
		t.Fatal(err)
	}
	exported, err := ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, again, err := ParseManagedConfig(exported)
	if err != nil || hash != again {
		t.Fatal("canonical hash changed", err)
	}
	for _, raw := range []string{
		strings.Replace(validLogs, "enabled: true", "enabled: 'true'", 1),
		strings.Replace(validLogs, "max_lines: 1", "max_lines: '1'", 1),
		strings.Replace(validLogs, "path: /var/log/auth.log", "path: 12", 1),
		strings.Replace(validLogs, "id: ssh-journal", "id: auth", 1),
		strings.Replace(validLogs, "/usr/bin/journalctl", "/tmp/unapproved", 1),
		strings.Replace(validLogs, "units: [sshd.service]", "units: []", 1),
		"logs: {enabled: true}\n",
	} {
		if _, _, err := ParseManagedConfig([]byte(minimalConfig + raw)); err == nil {
			t.Fatalf("unsafe logs accepted: %s", raw)
		}
	}
	changed := cfg
	copy := *cfg.Logs
	copy.Files = append(copy.Files[:0:0], cfg.Logs.Files...)
	copy.Files[0].Path = "/var/log/other.log"
	changed.Logs = &copy
	if ValidateLogScopeEvolution(cfg, changed) == nil {
		t.Fatal("checkpoint scope silently changed")
	}
	changed.Logs.Files[0].ID = "other"
	if err := ValidateLogScopeEvolution(cfg, changed); err != nil {
		t.Fatal(err)
	}
	cfg.LogQueue = &QueueConfig{Directory: "/var/lib/aether/logs", MaxBytes: 8 << 20, MaxEvents: 10, ReserveBytes: 1 << 20}
	exported, err = ManagedYAML(cfg)
	if err != nil || strings.Contains(string(exported), "log_queue") {
		t.Fatal("local storage leaked", err)
	}
	if _, _, err := ParseManagedConfig([]byte(minimalConfig + "log_queue: {directory: /tmp/logs, max_bytes: 8388608, max_events: 10, reserve_bytes: 1048576}\n")); err == nil {
		t.Fatal("managed local queue accepted")
	}
}
