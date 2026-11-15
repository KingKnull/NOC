package sentinel

import (
	"context"
	"encoding/json"
	"net/http"
	"noc.local/platform/internal/logcollector"
	"path/filepath"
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

func TestWholeJournalRequiresExplicitApprovalAndNewInputIdentity(t *testing.T) {
	whole := strings.Replace(validLogs, "units: [sshd.service]", "units: []\n      all_units: true", 1)
	previous, _, err := ParseManagedConfig([]byte(minimalConfig + validLogs))
	if err != nil {
		t.Fatal(err)
	}
	next, hash, err := ParseManagedConfig([]byte(minimalConfig + whole))
	if err != nil {
		t.Fatal(err)
	}
	if ValidateLogScopeEvolution(previous, next) == nil {
		t.Fatal("widened journal reused its checkpoint")
	}
	next.Logs.Journals[0].ID = "host-journal-v1"
	if err := ValidateLogScopeEvolution(previous, next); err != nil {
		t.Fatal(err)
	}
	raw, err := ManagedYAML(next)
	if err != nil {
		t.Fatal(err)
	}
	_, roundtrip, err := ParseManagedConfig(raw)
	// ID changed above, so compare the canonical hash after that change.
	_, hash, _ = ParseManagedConfig([]byte(strings.Replace(whole, "ssh-journal", "host-journal-v1", 1) + minimalConfig))
	if err != nil || hash != roundtrip {
		t.Fatal("whole-journal canonical hash", err)
	}
	for _, unsafe := range []string{
		strings.Replace(whole, "all_units: true", "all_units: 'true'", 1),
		strings.Replace(validLogs, "units: [sshd.service]", "units: [sshd.service]\n      all_units: true", 1),
	} {
		if _, _, err := ParseManagedConfig([]byte(minimalConfig + unsafe)); err == nil {
			t.Fatal("ambiguous journal scope accepted")
		}
	}
}

func TestUserJournalScopeIsExplicitBoundedAndCannotReuseSystemCursor(t *testing.T) {
	previous, oldHash, err := ParseManagedConfig([]byte(minimalConfig + validLogs))
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(validLogs, "units: [sshd.service]", "user_units: [owned.service]", 1)
	next, userHash, err := ParseManagedConfig([]byte(minimalConfig + raw))
	if err != nil || len(next.Logs.Journals[0].UserUnits) != 1 || userHash == oldHash {
		t.Fatal("user scope missing from approval hash", err)
	}
	if ValidateLogScopeEvolution(previous, next) == nil {
		t.Fatal("system/user selector change reused cursor identity")
	}
	exported, err := ManagedYAML(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, hash, err := ParseManagedConfig(exported); err != nil || hash != userHash {
		t.Fatal("user journal approval roundtrip", err)
	}
	for _, unsafe := range []string{
		strings.Replace(raw, "user_units: [owned.service]", "user_units: [12]", 1),
		strings.Replace(raw, "user_units: [owned.service]", "user_units: [../owned.service]", 1),
		strings.Replace(raw, "user_units: [owned.service]", "user_units: [owned.service]\n      all_units: true", 1),
		strings.Replace(raw, "user_units: [owned.service]", "user_units: ["+strings.Repeat("owned.service,", 33)+"]", 1),
	} {
		if _, _, err := ParseManagedConfig([]byte(minimalConfig + unsafe)); err == nil {
			t.Fatal("unsafe user journal selector accepted")
		}
	}
}

func TestEnrolledLogClientRejectsAmbiguousReceiptsAndAcknowledgesPartialBatch(t *testing.T) {
	f := newTLSFixture(t)
	f.setMode("good")
	f.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/logs") {
			f.handle(w, r)
			return
		}
		var body struct {
			SourceID string `json:"source_id"`
			Events   []struct {
				EventID string `json:"event_id"`
			} `json:"events"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Events) != 2 {
			t.Error("bad native batch")
			w.WriteHeader(400)
			return
		}
		items := []map[string]any{{"index": 0, "state": "accepted", "event_id": logcollector.ReceiptID(testWorkspace, body.SourceID, body.Events[0].EventID), "receipt_id": logcollector.ReceiptID(testWorkspace, body.SourceID, body.Events[0].EventID)}, {"index": 1, "state": "unconfirmed", "code": "storage_unavailable", "retryable": true}}
		count := 1
		f.mu.Lock()
		mode := f.mode
		f.mu.Unlock()
		switch mode {
		case "bad-id":
			items[0]["receipt_id"] = testAgent
		case "duplicate-index":
			items[1]["index"] = 0
		case "bad-count":
			count = 2
		case "unknown-state":
			items[1]["state"] = "queued"
		case "unknown-field":
			items[0]["unexpected"] = true
		case "truncated":
			w.WriteHeader(202)
			w.Write([]byte("{"))
			return
		}
		w.WriteHeader(207)
		json.NewEncoder(w).Encode(map[string]any{"items": items, "accepted": count, "rejected": 2 - count, "acceptance": "explicit receipt fixture"})
	})
	client, identity := f.enrolledClient(t)
	defer client.Close()
	defer identity.Close()
	opts := logcollector.Options{Directory: filepath.Join(t.TempDir(), "logs"), SourceID: identity.Enrollment.SourceID, MaxBytes: 8 << 20, MaxEvents: 10, Sentinel: &logcollector.SentinelProvenance{AgentID: identity.Enrollment.AgentID, CertificateSHA256: identity.CertificateSHA256, ConfigRevision: "1", ConfigSHA256: f.managedHash}}
	q, err := logcollector.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	generation, _ := logcollector.NewID()
	p := logcollector.Position{InputID: "auth", Kind: "file", Generation: generation, Path: "/var/log/auth.log"}
	if err = q.Begin(p, false); err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 2; i++ {
		p.Offset = i + 1
		if _, err = q.Enqueue(context.Background(), []byte{'x'}, p, i, false, "", "live_recovery"); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"bad-id", "duplicate-index", "bad-count", "unknown-state", "unknown-field", "truncated"} {
		f.setMode(value)
		if n, err := client.DeliverLogs(context.Background(), q); err == nil || n != 0 || q.Stats().QueuedEvents != 2 {
			t.Fatalf("ambiguous receipt removed data: %s %d %v", value, n, err)
		}
	}
	f.setMode("good")
	if n, err := client.DeliverLogs(context.Background(), q); err != nil || n != 1 || q.Stats().QueuedEvents != 1 {
		t.Fatal("partial receipt did not acknowledge only confirmed item", n, err)
	}
}
