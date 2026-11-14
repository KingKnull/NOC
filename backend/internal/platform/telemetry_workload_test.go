package platform

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func workloadFixture(t *testing.T) telemetryWorkload {
	t.Helper()
	raw, err := os.ReadFile("../../../deployment/telemetry-workload.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var input telemetryWorkload
	if err = json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	return input
}
func workloadRun(t *testing.T, input telemetryWorkload) Object {
	t.Helper()
	report, err := AnalyzeTelemetryWorkload(bytes.NewReader(Marshal(input)))
	if err != nil {
		t.Fatal(err)
	}
	return report
}
func workloadFirst(report Object) Object {
	return report["workspaces"].([]Object)[0]["profiles"].([]Object)[0]
}
func workloadExact(value any) string { return Str(value.(Object), "exact") }
func workloadConstraint(report Object, code, subject string) bool {
	for _, row := range report["constraints"].([]Object) {
		if Str(row, "code") == code && (subject == "" || Str(row, "subject") == subject) {
			return true
		}
	}
	return false
}

func TestTelemetryWorkloadExampleAndConservation(t *testing.T) {
	input := workloadFixture(t)
	report := workloadRun(t, input)
	if report["necessary_constraints_satisfied"] != true || report["production_ready"] != false || report["full_g1_accepted"] != false || report["enforces_quota"] != false {
		t.Fatal(report)
	}
	profile := workloadFirst(report)
	for key, want := range map[string]string{"outage_new_batches_per_collector": "60", "backlog_batches_per_collector": "60", "outage_wal_growth_per_collector": "1966080", "wal_after_outage_per_collector": "2031616", "net_backlog_clearance_per_collector": "59/60", "conditional_ideal_recovery_seconds_ceiling": "62"} {
		if got := workloadExact(profile[key]); got != want {
			t.Fatalf("%s = %s; want %s", key, got, want)
		}
	}
	fleet := report["fleet_totals"].(Object)
	if fleet["collectors"] != int64(10) || workloadExact(fleet["live_attempt_samples"]) != "25/3" || workloadExact(fleet["recovery_attempt_samples"]) != "500" {
		t.Fatal(fleet)
	}
	policy, err := parseTelemetryCapacity(bytes.NewReader(input.AdmissionPolicy))
	if err != nil || Str(report, "admission_policy_sha256") != policy.hash() || Str(report, "input_sha256") != HashToken(string(Marshal(input))) {
		t.Fatal(report, err)
	}
}

func TestTelemetryWorkloadExactCeilInitialBacklogAndLiveSubtraction(t *testing.T) {
	input := workloadFixture(t)
	input.OutageSeconds = 1
	p := &input.Workspaces[0].Profiles[0]
	p.Interval = 3000
	p.InitialBacklog = 1
	report := workloadRun(t, input)
	profile := workloadFirst(report)
	if workloadExact(profile["outage_new_batches_per_collector"]) != "1" || workloadExact(profile["backlog_batches_per_collector"]) != "2" || workloadExact(profile["net_backlog_clearance_per_collector"]) != "2/3" || workloadExact(profile["conditional_ideal_recovery_seconds_ceiling"]) != "3" {
		t.Fatal(profile)
	}
	if workloadExact(profile["per_collector"].(Object)["live_attempt_samples"]) != "50/3" {
		t.Fatal(profile)
	}
}

func TestTelemetryWorkloadCannotClearAtOrBelowLiveArrivalRate(t *testing.T) {
	for _, rate := range []int64{0, 999999, 1000000} {
		input := workloadFixture(t)
		input.Workspaces[0].Profiles[0].Interval = 1000
		input.Workspaces[0].Profiles[0].RecoveryRate = rate
		report := workloadRun(t, input)
		if !workloadConstraint(report, "recovery_not_faster_than_live", "") || workloadFirst(report)["conditional_ideal_recovery_seconds_ceiling"] != nil {
			t.Fatal(report)
		}
	}
}

func TestTelemetryWorkloadRetryCostsUseExactBoundary(t *testing.T) {
	input := workloadFixture(t)
	p := &input.Workspaces[0].Profiles[0]
	p.RecoveryRate = 2000000
	p.RecoveryAttempts = 5000000
	report := workloadRun(t, input)
	if workloadConstraint(report, "recovery_samples", "") {
		t.Fatal("exact rate boundary rejected", report)
	}
	p.RecoveryAttempts++
	report = workloadRun(t, input)
	if !workloadConstraint(report, "recovery_samples", input.Workspaces[0].ID+"/"+p.ID) || workloadExact(workloadFirst(report)["per_collector"].(Object)["recovery_attempt_samples"]) != "5000001/10000" {
		t.Fatal(report)
	}
}

func TestTelemetryWorkloadSharedFilesystemAcrossWorkspacesCountedOnce(t *testing.T) {
	input := workloadFixture(t)
	input.OutageSeconds = 1
	input.StorageDomains[0].Instances = 1
	input.StorageDomains[0].AvailableBytes = 3000
	input.StorageDomains[0].ReserveBytes = 512
	p := &input.Workspaces[0].Profiles[0]
	p.Interval, p.Metrics, p.Samples, p.WireBytes, p.BatchSeries, p.RetainedSeries = 1000, 1, 1, 1000, 1, 1
	p.InitialWAL, p.WALPerBatch, p.StorageBudget, p.StopHeadroom, p.RecoveryRate = 500, 1000, 4096, 512, 2000000
	input.Workspaces = append(input.Workspaces, telemetryWorkloadSpace{"10000000-0000-4000-8000-000000000002", append([]telemetryWorkloadProfile(nil), input.Workspaces[0].Profiles...)})
	report := workloadRun(t, input)
	domain := report["storage_domains"].([]Object)[0]
	if workloadExact(domain["outage_growth_per_instance"]) != "2000" || workloadExact(domain["available_growth_before_stop_per_instance"]) != "1976" || !workloadConstraint(report, "shared_filesystem_stop_headroom", "") || workloadConstraint(report, "collector_wal_stop_headroom", "") {
		t.Fatal(report)
	}
}

func TestTelemetryWorkloadPermanentEnvelopeAndRetainedSeriesConstraints(t *testing.T) {
	input := workloadFixture(t)
	p := &input.Workspaces[0].Profiles[0]
	p.Metrics, p.Samples, p.WireBytes, p.BatchSeries, p.RetainedSeries = 101, 2001, 262145, 2001, 300000
	report := workloadRun(t, input)
	for _, code := range []string{"protocol_metrics", "protocol_samples", "protocol_bytes", "retained_series"} {
		if !workloadConstraint(report, code, "") {
			t.Fatal("missing", code, report)
		}
	}
}

func TestTelemetryWorkloadBigTotalsCannotOverflow(t *testing.T) {
	input := workloadFixture(t)
	input.OutageSeconds = 604800
	input.StorageDomains[0].Instances = 1000000
	p := &input.Workspaces[0].Profiles[0]
	p.Interval, p.Metrics, p.Samples, p.WireBytes, p.RecoveryRate, p.RecoveryAttempts, p.WALPerBatch = 1, 1000000, 1000000, 64<<20, 1000000000000, 100000000, 1<<40
	report := workloadRun(t, input)
	want := new(big.Int).Mul(big.NewInt(64<<20), big.NewInt(100000000))
	want.Mul(want, big.NewInt(1000000))
	if workloadExact(report["fleet_totals"].(Object)["recovery_attempt_bytes"]) != want.String() {
		t.Fatal(report["fleet_totals"])
	}
}

func TestTelemetryWorkloadMalformedCompleteInputFailsClosed(t *testing.T) {
	raw := string(Marshal(workloadFixture(t)))
	cases := []string{"{}", raw + " {}", strings.Replace(raw, `"outage_seconds":3600`, `"outage_seconds":null`, 1),
		strings.Replace(raw, `"outage_seconds":3600`, `"Outage_seconds":3600`, 1), strings.Replace(raw, `"outage_seconds":3600`, `"outage_seconds":3600,"outage_seconds":3600`, 1),
		strings.Replace(raw, `"collectors_per_instance":1`, `"collectors_per_instance":true`, 1), strings.Replace(raw, `"collectors_per_instance":1`, `"collectors_per_instance":1.0`, 1),
		strings.Replace(raw, `"collectors_per_instance":1`, `"collectors_per_instance":1e0`, 1), strings.Replace(raw, `"initial_backlog_batches_per_collector":0`, `"initial_backlog_batches_per_collector":null`, 1),
		strings.Replace(raw, `"profile_id":"linux-host"`, `"profile_id":"linux-host","unknown":0`, 1),
		strings.Replace(raw, `"sample_burst":20000`, `"sample_burst":20000,"sample_burst":20000`, 1),
		raw + string([]byte{255}), strings.Repeat("[", 51) + strings.Repeat("]", 51)}
	for _, invalid := range cases {
		if report, err := AnalyzeTelemetryWorkload(strings.NewReader(invalid)); err == nil || report != nil {
			t.Fatal("malformed input accepted", invalid)
		}
	}
	reader := &capacityCountingReader{}
	if _, err := AnalyzeTelemetryWorkload(reader); err == nil || reader.read != MaxTelemetryWorkloadBytes+1 {
		t.Fatal(reader.read, err)
	}
	if _, err := AnalyzeTelemetryWorkload(workloadFailedReader{}); err == nil {
		t.Fatal("read error ignored")
	}
}

type workloadFailedReader struct{}

func (workloadFailedReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestTelemetryWorkloadPopulationAndReferencesAreExplicit(t *testing.T) {
	for name, edit := range map[string]func(*telemetryWorkload){
		"unknown disk": func(i *telemetryWorkload) { i.Workspaces[0].Profiles[0].Domain = "unknown" },
		"backlog without WAL": func(i *telemetryWorkload) {
			i.Workspaces[0].Profiles[0].InitialBacklog = 1
			i.Workspaces[0].Profiles[0].InitialWAL = 0
		},
		"duplicate disk":      func(i *telemetryWorkload) { i.StorageDomains = append(i.StorageDomains, i.StorageDomains[0]) },
		"duplicate workspace": func(i *telemetryWorkload) { i.Workspaces = append(i.Workspaces, i.Workspaces[0]) },
		"duplicate profile": func(i *telemetryWorkload) {
			i.Workspaces[0].Profiles = append(i.Workspaces[0].Profiles, i.Workspaces[0].Profiles[0])
		},
		"unused disk": func(i *telemetryWorkload) {
			d := i.StorageDomains[0]
			d.ID = "unused"
			i.StorageDomains = append(i.StorageDomains, d)
		},
		"population": func(i *telemetryWorkload) {
			i.StorageDomains[0].Instances = 1000000
			i.Workspaces[0].Profiles[0].Collectors = 2
		},
	} {
		t.Run(name, func(t *testing.T) {
			input := workloadFixture(t)
			edit(&input)
			if _, err := AnalyzeTelemetryWorkload(bytes.NewReader(Marshal(input))); err == nil {
				t.Fatal("invalid topology accepted")
			}
		})
	}
}

func TestTelemetryWorkloadSynchronizedBurstMatchesActualAdmission(t *testing.T) {
	input := workloadFixture(t)
	policy := defaultTelemetryCapacity()
	policy.Workspace.SampleBurst, policy.Collector.SampleBurst = 1000, 1000
	input.AdmissionPolicy = Marshal(policy)
	input.StorageDomains[0].Instances = 1
	p := &input.Workspaces[0].Profiles[0]
	p.Collectors, p.Metrics, p.Samples, p.BatchSeries = 2, 10, 1000, 1
	report := workloadRun(t, input)
	if !workloadConstraint(report, "synchronized_first_samples", input.Workspaces[0].ID) {
		t.Fatal(report)
	}
	store := NewMemory()
	store.Clock = func() time.Time { return time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC) }
	if err := capacityReserve(store, capacityCollector, policy, capacitySamples(1000, capacityCollector, false), 8192); err != nil {
		t.Fatal(err)
	}
	other := "30000000-0000-4000-8000-000000000062"
	var limited *telemetryCapacityError
	if err := capacityReserve(store, other, policy, capacitySamples(1000, other, false), 8192); !errors.As(err, &limited) {
		t.Fatal("actual whole-batch workspace burst was not exhausted", err)
	}
}

func TestTelemetryWorkloadByteRateConstraintMatchesActualDepletion(t *testing.T) {
	input := workloadFixture(t)
	policy := defaultTelemetryCapacity()
	policy.Workspace.BytesPerSecond, policy.Collector.BytesPerSecond, policy.Collector.ByteBurst = 1, 1, 262144
	input.AdmissionPolicy = Marshal(policy)
	input.StorageDomains[0].Instances = 1
	p := &input.Workspaces[0].Profiles[0]
	p.Interval, p.Samples, p.BatchSeries, p.WireBytes = 1000, 1, 1, 262144
	report := workloadRun(t, input)
	if !workloadConstraint(report, "live_bytes", input.Workspaces[0].ID+"/"+p.ID) {
		t.Fatal(report)
	}
	store := NewMemory()
	now := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	store.Clock = func() time.Time { return now }
	if err := capacityReserve(store, capacityCollector, policy, capacitySamples(1, capacityCollector, false), 262144); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	var limited *telemetryCapacityError
	if err := capacityReserve(store, capacityCollector, policy, capacitySamples(1, capacityCollector, false), 262144); !errors.As(err, &limited) || limited.Reason != "collector_byte_rate" {
		t.Fatal(err)
	}
}

func TestTelemetryWorkloadConcurrentAnalysisIsDeterministic(t *testing.T) {
	raw := Marshal(workloadFixture(t))
	first, err := AnalyzeTelemetryWorkload(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	expected := string(Marshal(first))
	var wait sync.WaitGroup
	for i := 0; i < 12; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			report, err := AnalyzeTelemetryWorkload(bytes.NewReader(raw))
			if err != nil || string(Marshal(report)) != expected {
				t.Error("analysis mutated shared state", err)
			}
		}()
	}
	wait.Wait()
}
