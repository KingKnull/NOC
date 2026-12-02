package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNativeCapacityMetricsAuthenticationObservationAndUnknown(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	token := "private-native-capacity-metrics-identity"
	t.Setenv("NOC_METRICS_TOKEN", token)
	j := trust.runtime.Journal
	raw := []byte("private-native-original-marker")
	if _, err := j.Put(context.Background(), CoreWorkspace, ID(), ID(), raw); err != nil {
		t.Fatal(err)
	}
	observation := j.CapacityObservation()
	if response := f.scrape("wrong"); response.Code != 401 || strings.Contains(response.Body.String(), "noc_sentinel_journal") {
		t.Fatal("native observation leaked without metrics identity")
	}
	lock, err := os.OpenFile(filepath.Join(trust.cfg.JournalDirectory, ".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	release := func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); _ = lock.Close() }
	defer release()
	finished := make(chan string, 1)
	go func() { finished <- f.scrape(token).Body.String() }()
	var text string
	select {
	case text = <-finished:
	case <-time.After(time.Second):
		t.Fatal("metrics waited for the journal lock")
	}
	release()
	for _, line := range []string{"noc_sentinel_journal_configured 1", "noc_sentinel_journal_observation_valid 1", "noc_sentinel_journal_observed_files 1", "noc_sentinel_journal_observed_pending_files 0", "noc_sentinel_journal_observation_age_seconds", "noc_sentinel_journal_observation_timestamp_seconds"} {
		if !strings.Contains(text, line) {
			t.Fatal("native observation series missing", line)
		}
	}
	for _, private := range []string{token, string(raw), CoreWorkspace, trust.cfg.JournalDirectory} {
		if strings.Contains(text, private) {
			t.Fatal("private native storage identity/content leaked")
		}
	}
	if j.CapacityObservation() != observation {
		t.Fatal("scrape fabricated a new observation timestamp")
	}
	unknown := filepath.Join(trust.cfg.JournalDirectory, "unrecognized-fixture")
	if err := os.WriteFile(unknown, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Put(context.Background(), CoreWorkspace, ID(), ID(), raw); err == nil {
		t.Fatal("unsafe scan accepted")
	}
	response := f.scrape(token)
	text = response.Body.String()
	if response.Code != 200 || !strings.Contains(text, "noc_sentinel_journal_observation_valid 0") || strings.Contains(text, "noc_sentinel_journal_observed_files ") || strings.Contains(text, "noc_sentinel_journal_observed_bytes ") || !strings.Contains(text, "noc_sentinel_journal_capacity_files 100") || !strings.Contains(text, "noc_sentinel_journal_observation_timestamp_seconds") {
		t.Fatal("unknown scan became empty/fresh usage or hid configured limits")
	}
	if got, err := os.ReadFile(unknown); err != nil || string(got) != "preserve" {
		t.Fatal("metrics removed unknown state", err)
	}
	f.s.Sentinel = nil
	text = f.scrape(token).Body.String()
	if !strings.Contains(text, "noc_sentinel_journal_configured 0") || strings.Contains(text, "noc_sentinel_journal_observation_valid ") {
		t.Fatal("unconfigured native runtime fabricated an observation")
	}
}
